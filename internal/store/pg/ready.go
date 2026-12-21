package pg

import (
	"context"
	"fmt"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

var readyNeeds = []struct {
	table        string
	privs        []string
	selectCols   []string
	noSelectCols []string
}{
	{"eais_entities", []string{"SELECT", "INSERT", "DELETE"}, nil, nil},
	{"eais_entity_aliases", []string{"SELECT", "INSERT", "DELETE"}, nil, nil},
	{"eais_facts", []string{"SELECT", "INSERT", "DELETE"}, nil, nil},
	{"eais_documents", []string{"SELECT", "INSERT", "DELETE"}, nil, nil},
	{"eais_decision_records", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_quarantine_records", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_usage_records", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_discrepancy_tickets", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_commands", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_audit_log", []string{"INSERT"}, []string{"tenant_id", "id", "at", "outcome", "reason_code", "caller_id", "caller_roles", "entity_scope",
		"command_id", "action", "subject_key", "metric", "day", "ticket_id", "fingerprint", "pack_version", "code_version", "trace_id"},
		[]string{"reason_detail"}},
	{"eais_load_records", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_config_versions", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_approvals", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_audit_chain", []string{"SELECT", "INSERT"}, nil, nil},
	{"eais_conversation_history", []string{"SELECT", "INSERT"}, nil, nil},
}

var readyColumns = []struct{ table, column, migration string }{
	{"eais_documents", "version", "0007"},
	{"eais_facts", "note", "0011"},
}

type tableReadyMeta struct {
	exists         bool
	rls            bool
	force          bool
	tenantPolicies int
	openPolicies   []string
}

func (s *Store) Ping(ctx context.Context) error {
	if err := s.db.Pool().Ping(ctx); err != nil {
		return contracts.Label(contracts.Infra("postgres"), err)
	}
	return nil
}

func (s *Store) fetchTableReadyMeta(ctx context.Context, tables []string) (map[string]tableReadyMeta, error) {
	rows, err := s.db.Pool().Query(ctx, `
		SELECT
			t.name,
			c.oid IS NOT NULL AS exists,
			COALESCE(c.relrowsecurity, false),
			COALESCE(c.relforcerowsecurity, false),
			COUNT(p.policyname) FILTER (WHERE p.permissive = 'PERMISSIVE' AND p.cmd = 'ALL' AND strpos(p.qual, 'eais.tenant_id') > 0)::int,
			COALESCE(array_agg(p.policyname ORDER BY p.policyname) FILTER (
				WHERE p.permissive = 'PERMISSIVE' AND (
					strpos(COALESCE(p.qual, 'eais.tenant_id'), 'eais.tenant_id') = 0
					OR strpos(COALESCE(p.with_check, 'eais.tenant_id'), 'eais.tenant_id') = 0
				)
			), '{}')
		FROM unnest($1::text[]) AS t(name)
		LEFT JOIN pg_class c ON c.oid = to_regclass(t.name)
		LEFT JOIN pg_policies p ON c.oid IS NOT NULL AND p.schemaname = current_schema() AND p.tablename = c.relname
		GROUP BY t.name, c.oid, c.relrowsecurity, c.relforcerowsecurity`, tables)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	defer rows.Close()
	out := make(map[string]tableReadyMeta, len(tables))
	for rows.Next() {
		var name string
		var m tableReadyMeta
		if err := rows.Scan(&name, &m.exists, &m.rls, &m.force, &m.tenantPolicies, &m.openPolicies); err != nil {
			return nil, contracts.Label(contracts.Infra("postgres"), err)
		}
		out[name] = m
	}
	return out, rows.Err()
}

func (s *Store) fetchTablePrivs(ctx context.Context, tbls, privs []string) (map[string]bool, error) {
	if len(tbls) == 0 {
		return map[string]bool{}, nil
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT t, p, has_table_privilege(current_user, t, p)
		FROM unnest($1::text[], $2::text[]) AS x(t, p)`, tbls, privs)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	defer rows.Close()
	out := make(map[string]bool, len(tbls))
	for rows.Next() {
		var t, p string
		var ok bool
		if err := rows.Scan(&t, &p, &ok); err != nil {
			return nil, contracts.Label(contracts.Infra("postgres"), err)
		}
		out[t+":"+p] = ok
	}
	return out, rows.Err()
}

func (s *Store) fetchColSelectPrivs(ctx context.Context, tbls, cols []string) (map[string]bool, error) {
	if len(tbls) == 0 {
		return map[string]bool{}, nil
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT t, c, has_column_privilege(current_user, t, c, 'SELECT')
		FROM unnest($1::text[], $2::text[]) AS x(t, c)`, tbls, cols)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	defer rows.Close()
	out := make(map[string]bool, len(tbls))
	for rows.Next() {
		var t, c string
		var ok bool
		if err := rows.Scan(&t, &c, &ok); err != nil {
			return nil, contracts.Label(contracts.Infra("postgres"), err)
		}
		out[t+"."+c] = ok
	}
	return out, rows.Err()
}

func (s *Store) fetchExistingCols(ctx context.Context, tbls, cols []string) (map[string]bool, error) {
	rows, err := s.db.Pool().Query(ctx, `
		SELECT x.t, x.c, EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = x.t AND column_name = x.c
		)
		FROM unnest($1::text[], $2::text[]) AS x(t, c)`, tbls, cols)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	defer rows.Close()
	out := make(map[string]bool, len(tbls))
	for rows.Next() {
		var t, c string
		var ok bool
		if err := rows.Scan(&t, &c, &ok); err != nil {
			return nil, contracts.Label(contracts.Infra("postgres"), err)
		}
		out[t+"."+c] = ok
	}
	return out, rows.Err()
}

func (s *Store) Ready(ctx context.Context) error {
	allTables := make([]string, len(readyNeeds))
	for i, n := range readyNeeds {
		allTables[i] = n.table
	}
	metaMap, err := s.fetchTableReadyMeta(ctx, allTables)
	if err != nil {
		return err
	}

	var privTbls, privNames, colTbls, colNames []string
	for _, n := range readyNeeds {
		if !metaMap[n.table].exists {
			continue
		}
		for _, p := range n.privs {
			privTbls, privNames = append(privTbls, n.table), append(privNames, p)
		}
		for _, c := range n.selectCols {
			colTbls, colNames = append(colTbls, n.table), append(colNames, c)
		}
		for _, c := range n.noSelectCols {
			colTbls, colNames = append(colTbls, n.table), append(colNames, c)
		}
	}
	privMap, err := s.fetchTablePrivs(ctx, privTbls, privNames)
	if err != nil {
		return err
	}
	colPrivMap, err := s.fetchColSelectPrivs(ctx, colTbls, colNames)
	if err != nil {
		return err
	}

	reqColTbls, reqColNames := make([]string, len(readyColumns)), make([]string, len(readyColumns))
	for i, c := range readyColumns {
		reqColTbls[i], reqColNames[i] = c.table, c.column
	}
	existingCols, err := s.fetchExistingCols(ctx, reqColTbls, reqColNames)
	if err != nil {
		return err
	}

	var missing []string
	for _, n := range readyNeeds {
		m := metaMap[n.table]
		if !m.exists {
			missing = append(missing, "bảng "+n.table+" chưa có")
			continue
		}
		for _, p := range n.privs {
			if !privMap[n.table+":"+p] {
				missing = append(missing, fmt.Sprintf("vai ứng dụng thiếu quyền %s trên %s", p, n.table))
			}
		}
		if !m.rls {
			missing = append(missing, fmt.Sprintf("RLS trên %s đang tắt (ALTER TABLE %s ENABLE ROW LEVEL SECURITY)", n.table, n.table))
		}
		if !m.force {
			missing = append(missing, fmt.Sprintf("RLS trên %s không FORCE (ALTER TABLE %s FORCE ROW LEVEL SECURITY)", n.table, n.table))
		}
		if m.tenantPolicies == 0 {
			missing = append(missing, fmt.Sprintf("%s không có chính sách tenant (FOR ALL, lọc theo eais.tenant_id)", n.table))
		}
		if len(m.openPolicies) > 0 {
			missing = append(missing, fmt.Sprintf("%s có chính sách không lọc tenant: %s", n.table, strings.Join(m.openPolicies, ", ")))
		}
		for _, c := range n.selectCols {
			if !colPrivMap[n.table+"."+c] {
				missing = append(missing, fmt.Sprintf("vai ứng dụng thiếu quyền SELECT trên %s.%s", n.table, c))
			}
		}
		for _, c := range n.noSelectCols {
			if colPrivMap[n.table+"."+c] {
				missing = append(missing, fmt.Sprintf("vai ứng dụng ĐỌC ĐƯỢC %s.%s (cột chỉ được ghi — migration 0005)", n.table, c))
			}
		}
	}
	for _, c := range readyColumns {
		if !existingCols[c.table+"."+c.column] {
			missing = append(missing, fmt.Sprintf("cột %s.%s chưa có (migration %s)", c.table, c.column, c.migration))
		}
	}
	if len(missing) > 0 {
		return contracts.Errorf(contracts.Infra("postgres"), "kho chưa sẵn sàng (chạy `eais migrate` bằng vai quản trị): "+strings.Join(missing, "; "))
	}
	return nil
}
