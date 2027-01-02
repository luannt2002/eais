package discrepancy

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
)

type PGTicketTestStore interface {
	Store
	SetBeforeAuditInsert(fn func() error)
}

type PGAppTestStore interface {
	sourceoftruth.Store
	entityresolution.Directory
	Load(ctx context.Context, entities []entityresolution.Entity, facts []sourceoftruth.Fact, docs []documents.Document) error
	QueryTicketCount(ctx context.Context, id string) (int, error)
	CrossRows(ctx context.Context) (int, error)
}

type PGRowScanner interface {
	Scan(dest ...any) error
}

type PGRowsIter interface {
	Next() bool
	Scan(dest ...any) error
	Close()
	Err() error
}

type PGAdminTestDB interface {
	Exec(ctx context.Context, sql string, args ...any) (any, error)
	QueryRow(ctx context.Context, sql string, args ...any) PGRowScanner
	Query(ctx context.Context, sql string, args ...any) (PGRowsIter, error)
}

type pgStoreWrapper struct {
	PGTicketTestStore
}

func (w pgStoreWrapper) failAuditInsertTimes(n int) {
	var left atomic.Int32
	left.Store(int32(n))
	w.SetBeforeAuditInsert(func() error {
		if left.Add(-1) >= 0 {
			return fmt.Errorf("F2: INSERT audit bị từ chối giữa giao dịch")
		}
		return nil
	})
}

type pgEnv struct {
	t     *testing.T
	admin PGAdminTestDB
	store PGAppTestStore
	pg    pgStoreWrapper
	mu    sync.Mutex
	owned []string
	newID func(prefix string) contracts.TenantID
}

var (
	pgEnvOpener        func(t *testing.T) (PGAdminTestDB, PGAppTestStore, PGTicketTestStore, func(string) contracts.TenantID)
	pgScratchEnvOpener func(t *testing.T, tag string) (PGAdminTestDB, PGAppTestStore, PGTicketTestStore, func(string) contracts.TenantID)
)

func RegisterPGTestOpeners(
	open func(t *testing.T) (PGAdminTestDB, PGAppTestStore, PGTicketTestStore, func(string) contracts.TenantID),
	scratch func(t *testing.T, tag string) (PGAdminTestDB, PGAppTestStore, PGTicketTestStore, func(string) contracts.TenantID),
) {
	pgEnvOpener = open
	pgScratchEnvOpener = scratch
}

func newPGEnv(t *testing.T) *pgEnv {
	t.Helper()
	admin, st, pg, newID := pgEnvOpener(t)
	return &pgEnv{t: t, admin: admin, store: st, pg: pgStoreWrapper{pg}, newID: newID}
}

func newScratchEnv(t *testing.T, tag string) *pgEnv {
	t.Helper()
	admin, st, pg, newID := pgScratchEnvOpener(t, tag)
	return &pgEnv{t: t, admin: admin, store: st, pg: pgStoreWrapper{pg}, newID: newID}
}

func (e *pgEnv) tenant(prefix string) contracts.TenantID { return e.newID(prefix) }

func ctxOf(tn contracts.TenantID) context.Context {
	return contracts.WithTenant(context.Background(), tn)
}

func (e *pgEnv) countWhere(table string, tn contracts.TenantID, where string, extra ...any) int {
	e.t.Helper()
	q := "SELECT count(*) FROM " + table + " WHERE tenant_id = $1"
	if where != "" {
		q += " AND " + where
	}
	args := append([]any{string(tn)}, extra...)
	var n int
	if err := e.admin.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		e.t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func (e *pgEnv) openTickets(tn contracts.TenantID) int {
	return e.countWhere("eais_discrepancy_tickets", tn, "status = 'OPEN'")
}

func (e *pgEnv) ledgerRows(tn contracts.TenantID) int { return e.countWhere("eais_commands", tn, "") }

func (e *pgEnv) auditRows(tn contracts.TenantID, outcome AuditOutcome, code ReasonCode, caller string) int {
	w := "outcome = $2"
	args := []any{string(outcome)}
	if code != "" {
		args = append(args, string(code))
		w += fmt.Sprintf(" AND reason_code = $%d", len(args)+1)
	}
	if caller != "" {
		args = append(args, caller)
		w += fmt.Sprintf(" AND caller_id = $%d", len(args)+1)
	}
	return e.countWhere("eais_audit_log", tn, w, args...)
}

func (e *pgEnv) ticketIDs(tn contracts.TenantID) []string {
	e.t.Helper()
	rows, err := e.admin.Query(context.Background(), "SELECT id FROM eais_discrepancy_tickets WHERE tenant_id = $1 ORDER BY id", string(tn))
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func richUnit(cmd int, caller, key string) WriteUnit {
	r := req(cmd, key, day1)
	tid := uuid.NewString()
	fp := fingerprint(r)
	tk := TicketRecord{
		ID: tid, Status: TicketOpen, EntityID: "g7-" + key, SubjectKey: key, Metric: r.Metric, Day: r.Day,
		Left:      Operand{Metric: "issued_fuel", Value: "123456789012345678901234567890.123456789012345678", Unit: "L"},
		Right:     Operand{Metric: "measured_consumption", Value: "0.10", Unit: "L"},
		Diff:      "123456789012345678901234567890.023456789012345678",
		Approx:    true,
		Formula:   "issued_fuel − measured_consumption (đơn vị L)",
		CreatedBy: caller, PackVersion: "pack-ké", CodeVersion: "code-ü", CommandID: r.CommandID,
	}
	return WriteUnit{
		Ticket: tk,
		Ledger: LedgerRecord{Caller: caller, CommandID: r.CommandID, Fingerprint: fp, TicketID: tid},
		Audit: Audit{
			Outcome: AuditExecuted, Caller: Caller{ID: caller, Roles: []string{"director", "accountant"}, EntityScope: "PRJ-A"},
			CommandID: r.CommandID, Action: CommandOpenDiscrepancyTicket, SubjectKey: key, Metric: r.Metric, Day: r.Day,
			TicketID: tid, Fingerprint: fp, PackVersion: "pack-ké", CodeVersion: "code-ü", TraceID: "trace-" + tid[:8],
		},
	}
}

func mustWrite(t *testing.T, e *pgEnv, tn contracts.TenantID, u WriteUnit) {
	t.Helper()
	if err := e.pg.WriteTicket(ctxOf(tn), u); err != nil {
		t.Fatalf("WriteTicket: %v", err)
	}
}

type pgWorld struct {
	t      *testing.T
	env    *pgEnv
	tenant contracts.TenantID
	probe  *probe
	data   *mutableData
	deps   Deps
	pipe   *Pipeline
}

func newPGWorld(t *testing.T, opts ...func(*Deps)) *pgWorld {
	t.Helper()
	env := newPGEnv(t)
	return env.newWorld(opts...)
}

func (e *pgEnv) newWorld(opts ...func(*Deps)) *pgWorld {
	e.t.Helper()
	tn := e.tenant("w")
	pb := &probe{inner: e.pg}
	data := &mutableData{facts: buildFacts(1), dir: buildDirectory(1)}
	deps := Deps{
		Tenant: string(tn), Location: ict, Tool: testTool(), Policy: testPolicy(), Catalog: testCatalog(e.t),
		Facts: data, Directory: data, Store: pb, PackVersion: "pack-test", CodeVersion: "code-test",
		Now: func() time.Time { return fixedNow },
	}
	for _, o := range opts {
		o(&deps)
	}
	w := &pgWorld{t: e.t, env: e, tenant: tn, probe: pb, data: data, deps: deps}
	w.restart()
	return w
}

func (w *pgWorld) user(id, role, scope string) contracts.Principal {
	p := contracts.Principal{ID: id, TenantID: w.tenant, Kind: contracts.PrincipalUser, Roles: []string{role}}
	if scope != "" {
		p.Attributes = map[string]string{"entity_scope": scope}
	}
	return p
}

func (w *pgWorld) restart() {
	w.t.Helper()
	p, err := New(w.deps)
	if err != nil {
		w.t.Fatal(err)
	}
	w.pipe = p
}

func (w *pgWorld) other() (contracts.TenantID, *Pipeline) {
	w.t.Helper()
	tn := w.env.tenant("o")
	d := w.deps
	d.Tenant = string(tn)
	data := &mutableData{facts: buildFacts(1), dir: buildDirectory(1)}
	d.Facts, d.Directory = data, data
	p, err := New(d)
	if err != nil {
		w.t.Fatal(err)
	}
	return tn, p
}

func (w *pgWorld) run(pr contracts.Principal, r Request) Outcome {
	return w.pipe.Run(context.Background(), pr, r)
}

func (w *pgWorld) race(prs []contracts.Principal, reqs []Request) []Outcome {
	w.t.Helper()
	bar := newBarrier(len(reqs))
	w.probe.mu.Lock()
	w.probe.bar = bar
	w.probe.mu.Unlock()
	out := make([]Outcome, len(reqs))
	var wg sync.WaitGroup
	for i := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = w.pipe.Run(context.Background(), prs[i], reqs[i])
		}()
	}
	wg.Wait()
	if bar.timedOut.Load() {
		w.t.Fatalf("F7: không đủ %d lần tới rào trong hạn (ca ĐỎ, không được bỏ qua)", len(reqs))
	}
	w.probe.mu.Lock()
	w.probe.bar = nil
	w.probe.mu.Unlock()
	return out
}

func (w *pgWorld) check(tn contracts.TenantID, c want) {
	w.t.Helper()
	e := w.env
	got := want{
		tickets: e.openTickets(tn), ledger: e.ledgerRows(tn),
		executed:     e.auditRows(tn, AuditExecuted, "", ""),
		replayed:     e.auditRows(tn, AuditReplayed, "", ""),
		refused:      e.auditRows(tn, AuditRefused, "", ""),
		verifyFailed: e.auditRows(tn, AuditVerifyFailed, "", ""),
	}
	if got != c {
		w.t.Fatalf("số đếm ở PG (tenant %s): được %+v, muốn %+v", tn, got, c)
	}
}

func (w *pgWorld) counters(wantWrite, wantAudit int) {
	w.t.Helper()
	wr, au := w.probe.counters()
	if wr != wantWrite || au != wantAudit {
		w.t.Fatalf("bộ đếm lớp bọc: write_unit_calls=%d audit_writes=%d, muốn %d và %d", wr, au, wantWrite, wantAudit)
	}
}

func (w *pgWorld) onlyTicketID() string {
	w.t.Helper()
	ids := w.env.ticketIDs(w.tenant)
	if len(ids) != 1 {
		w.t.Fatalf("muốn đúng 1 phiếu ở PG, có %d", len(ids))
	}
	return ids[0]
}
