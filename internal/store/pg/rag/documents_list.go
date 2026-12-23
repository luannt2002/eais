package rag

import (
	"context"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type DocumentSummary = storecontracts.DocumentSummary

func (s *RAGRepo) ListDocuments(ctx context.Context) ([]DocumentSummary, error) {
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []DocumentSummary
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, title, version, status, effective_from, acl, scope
			FROM eais_documents
			ORDER BY id ASC, version DESC
			LIMIT 200`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d DocumentSummary
			if err := rows.Scan(&d.ID, &d.Title, &d.Version, &d.Status, &d.EffectiveFrom, &d.ACL, &d.Scope); err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

func (s *RAGRepo) DeleteDocument(ctx context.Context, docID string) (int64, error) {
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return 0, contracts.Errorf(contracts.FaultInput, "document_id không được rỗng")
	}
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return 0, err
	}
	var deleted int64
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", loadLockKey(tenant)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM eais_documents WHERE id = $1`, docID)
		if err != nil {
			return err
		}
		deleted = tag.RowsAffected()
		return nil
	})
	return deleted, err
}

func (s *RAGRepo) UpsertDocument(ctx context.Context, info LoadInfo, d rag.Document) error {
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return err
	}
	return s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", loadLockKey(tenant)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM eais_documents WHERE id = $1`, d.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO eais_documents (tenant_id, id, title, body, acl, version, status, effective_from, effective_to, scope, hold)
			VALUES (current_setting('eais.tenant_id'), $1, $2, $3, COALESCE($4::text[], '{}'), $5, $6, $7, $8, COALESCE($9::text[], '{}'), $10)`,
			d.ID, d.Title, d.Body, d.ACL, d.Version, d.Status, d.EffectiveFrom, d.EffectiveTo, d.Scope, d.Hold); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO eais_load_records (tenant_id, load_id, data_version) VALUES (current_setting('eais.tenant_id'), $1, $2) ON CONFLICT DO NOTHING`, info.LoadID, info.DataVersion)
		return err
	})
}

type VectorSpaceStats = storecontracts.VectorSpaceStats

func (s *RAGRepo) GetDocument(ctx context.Context, docID string) (rag.Document, bool, error) {
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return rag.Document{}, false, contracts.Errorf(contracts.FaultInput, "document_id không được rỗng")
	}
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return rag.Document{}, false, err
	}
	var doc rag.Document
	var found bool
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT id, title, body, acl, version, status, effective_from, effective_to, scope, hold
			FROM eais_documents
			WHERE id = $1
			ORDER BY version DESC
			LIMIT 1`, docID).Scan(
			&doc.ID, &doc.Title, &doc.Body, &doc.ACL, &doc.Version, &doc.Status,
			&doc.EffectiveFrom, &doc.EffectiveTo, &doc.Scope, &doc.Hold,
		)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		doc.Tenant = string(tenant)
		found = true
		return nil
	})
	return doc, found, err
}

func (s *RAGRepo) ListVectorStats(ctx context.Context) ([]VectorSpaceStats, error) {
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []VectorSpaceStats
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT space, count(*)::int, COALESCE(min(array_length(vec, 1)), 0)::int, COALESCE(max(array_length(vec, 1)), 0)::int
			FROM eais_document_vectors
			GROUP BY space
			ORDER BY space ASC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var st VectorSpaceStats
			if err := rows.Scan(&st.Space, &st.VectorRows, &st.MinDim, &st.MaxDim); err != nil {
				return err
			}
			out = append(out, st)
		}
		return rows.Err()
	})
	return out, err
}
