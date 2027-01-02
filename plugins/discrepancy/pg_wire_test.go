package discrepancy_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/luannt2002/eais/core/contracts"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	reconcilestore "github.com/luannt2002/eais/modules/reconcile/store"
	"github.com/luannt2002/eais/plugins/discrepancy"
)

type f2Tx struct {
	pgx.Tx
	hook func() error
}

func (t f2Tx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if t.hook != nil && strings.Contains(sql, "INSERT INTO eais_audit_log") {
		if err := t.hook(); err != nil {
			return pgconn.CommandTag{}, err
		}
	}
	return t.Tx.Exec(ctx, sql, args...)
}

type f2TicketAdapter struct {
	*reconcilestore.PGTicketStore
	mu   sync.Mutex
	hook func() error
}

func newF2TicketAdapter(db pgstore.TenantTxBeginner) *f2TicketAdapter {
	a := &f2TicketAdapter{}
	a.PGTicketStore = reconcilestore.NewPGTicketStore(f2Beginner{db: db, a: a})
	return a
}

func (a *f2TicketAdapter) SetBeforeAuditInsert(fn func() error) {
	a.mu.Lock()
	a.hook = fn
	a.mu.Unlock()
}

type f2Beginner struct {
	db pgstore.TenantTxBeginner
	a  *f2TicketAdapter
}

func (b f2Beginner) BeginTenantTx(ctx context.Context) (pgx.Tx, error) {
	tx, err := b.db.BeginTenantTx(ctx)
	if err != nil {
		return nil, err
	}
	b.a.mu.Lock()
	h := b.a.hook
	b.a.mu.Unlock()
	if h == nil {
		return tx, nil
	}
	return f2Tx{Tx: tx, hook: h}, nil
}

var wireTenantSeq atomic.Int64

type adminPoolAdapter struct{ pool *pgxpool.Pool }

func (a adminPoolAdapter) Exec(ctx context.Context, sql string, args ...any) (any, error) {
	return a.pool.Exec(ctx, sql, args...)
}

func (a adminPoolAdapter) QueryRow(ctx context.Context, sql string, args ...any) discrepancy.PGRowScanner {
	return a.pool.QueryRow(ctx, sql, args...)
}

func (a adminPoolAdapter) Query(ctx context.Context, sql string, args ...any) (discrepancy.PGRowsIter, error) {
	return a.pool.Query(ctx, sql, args...)
}

type appStoreAdapter struct{ *pgstore.Store }

func (a appStoreAdapter) QueryTicketCount(ctx context.Context, id string) (int, error) {
	tx, err := a.BeginTenantTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var n int
	err = tx.QueryRow(ctx, `SELECT count(*) FROM eais_discrepancy_tickets WHERE id = $1`, id).Scan(&n)
	return n, err
}

func (a appStoreAdapter) CrossRows(ctx context.Context) (int, error) {
	tx, err := a.BeginTenantTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	total := 0
	for _, table := range []string{"eais_discrepancy_tickets", "eais_commands", "eais_audit_log"} {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE tenant_id <> current_setting('eais.tenant_id')").Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func init() {
	discrepancy.RegisterPGTestOpeners(openSharedPG, openScratchPG)
}

func openSharedPG(t *testing.T) (discrepancy.PGAdminTestDB, discrepancy.PGAppTestStore, discrepancy.PGTicketTestStore, func(string) contracts.TenantID) {
	t.Helper()
	adminDSN, appDSN := pgstore.EnvDSN()
	if adminDSN == "" || appDSN == "" {
		t.Skip("chưa có EAIS_PG_ADMIN_DSN / EAIS_PG_DSN — xem deploy/docker-compose.yml")
	}
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, adminDSN); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatalf("mở admin pool: %v", err)
	}
	st, err := pgstore.Open(ctx, appDSN)
	if err != nil {
		admin.Close()
		t.Fatalf("mở store: %v", err)
	}
	var mu sync.Mutex
	var owned []string
	t.Cleanup(func() {
		mu.Lock()
		list := append([]string(nil), owned...)
		mu.Unlock()
		if len(list) > 0 {
			c := context.Background()
			for _, tbl := range []string{"eais_audit_log", "eais_commands", "eais_discrepancy_tickets"} {
				_, _ = admin.Exec(c, "DELETE FROM "+tbl+" WHERE tenant_id = ANY($1)", list)
			}
		}
		st.Close()
		admin.Close()
	})
	newID := func(prefix string) contracts.TenantID {
		id := fmt.Sprintf("cmd-%s-%d-%d", prefix, os.Getpid(), wireTenantSeq.Add(1))
		mu.Lock()
		owned = append(owned, id)
		mu.Unlock()
		return contracts.TenantID(id)
	}
	return adminPoolAdapter{admin}, appStoreAdapter{st}, newF2TicketAdapter(st), newID
}

func openScratchPG(t *testing.T, tag string) (discrepancy.PGAdminTestDB, discrepancy.PGAppTestStore, discrepancy.PGTicketTestStore, func(string) contracts.TenantID) {
	t.Helper()
	adminDSN, appDSN := pgstore.EnvDSN()
	if adminDSN == "" || appDSN == "" {
		t.Skip("chưa có EAIS_PG_ADMIN_DSN / EAIS_PG_DSN — xem deploy/docker-compose.yml")
	}
	ctx := context.Background()
	dbName := fmt.Sprintf("eais_k2_%s_%d_%d", tag, os.Getpid(), wireTenantSeq.Add(1))
	ctl, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatalf("kết nối tạo DB nháp: %v", err)
	}
	if _, err := ctl.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		ctl.Close(ctx)
		t.Fatalf("CREATE DATABASE %s: %v", dbName, err)
	}
	ctl.Close(ctx)
	sAdmin, sApp := replaceDBName(t, adminDSN, dbName), replaceDBName(t, appDSN, dbName)
	drop := func() {
		c, err := pgx.Connect(context.Background(), adminDSN)
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		_, _ = c.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)")
	}
	if err := pgstore.Migrate(ctx, sAdmin); err != nil {
		drop()
		t.Fatalf("migrate %s: %v", dbName, err)
	}
	admin, err := pgxpool.New(ctx, sAdmin)
	if err != nil {
		drop()
		t.Fatalf("mở admin pool %s: %v", dbName, err)
	}
	st, err := pgstore.Open(ctx, sApp)
	if err != nil {
		admin.Close()
		drop()
		t.Fatalf("mở store %s: %v", dbName, err)
	}
	t.Cleanup(func() {
		st.Close()
		admin.Close()
		drop()
	})
	newID := func(prefix string) contracts.TenantID {
		return contracts.TenantID(fmt.Sprintf("cmd-%s-%s-%d", prefix, strconv.Itoa(os.Getpid()), wireTenantSeq.Add(1)))
	}
	return adminPoolAdapter{admin}, appStoreAdapter{st}, newF2TicketAdapter(st), newID
}

func replaceDBName(t *testing.T, dsn, name string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("phân tích DSN: %v", err)
	}
	u.Path = "/" + strings.TrimPrefix(name, "/")
	return u.String()
}

var _ = time.Second
