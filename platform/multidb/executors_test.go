package multidb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/dataguard/mongodb"
	"github.com/luannt2002/eais/execution/dataguard/mysql"
)

type stubSQLDriver struct{}
type stubSQLConn struct{}
type stubSQLTx struct{}
type stubSQLRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (stubSQLDriver) Open(string) (driver.Conn, error) { return stubSQLConn{}, nil }
func (stubSQLConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unused")
}
func (stubSQLConn) Close() error              { return nil }
func (stubSQLConn) Begin() (driver.Tx, error) { return stubSQLTx{}, nil }
func (stubSQLConn) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if !opts.ReadOnly {
		return nil, errors.New("expected read-only tx")
	}
	return stubSQLTx{}, nil
}
func (stubSQLConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(query)), "EXPLAIN ") {
		return &stubSQLRows{
			cols: []string{"plan"},
			data: [][]driver.Value{{"SIMPLE deals index idx_stage"}},
		}, nil
	}
	return &stubSQLRows{
		cols: []string{"id", "stage"},
		data: [][]driver.Value{{int64(1), "won"}, {int64(2), "won"}, {int64(3), "open"}},
	}, nil
}
func (stubSQLTx) Commit() error          { return nil }
func (stubSQLTx) Rollback() error        { return nil }
func (r *stubSQLRows) Columns() []string { return r.cols }
func (r *stubSQLRows) Close() error      { return nil }
func (r *stubSQLRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

var registerStubOnce sync.Once

func openStubMySQLDB(t *testing.T) *sql.DB {
	t.Helper()
	registerStubOnce.Do(func() {
		sql.Register("eais_stub_mysql", stubSQLDriver{})
	})
	db, err := sql.Open("eais_stub_mysql", "")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type stubMongoRunner struct{}

func (stubMongoRunner) ExplainPipeline(_ context.Context, _ string) (string, error) {
	return "COLLSCAN->MATCH->LIMIT", nil
}
func (stubMongoRunner) Aggregate(_ context.Context, _ string, _ int) ([]map[string]any, error) {
	return []map[string]any{
		{"_id": "1", "module_code": "deals", "stage": "won"},
		{"_id": "2", "module_code": "deals", "stage": "won"},
		{"_id": "3", "module_code": "deals", "stage": "open"},
	}, nil
}

func TestMySQLAndMongoExecutorsHappyCaseAndWriteGuard(t *testing.T) {
	db := openStubMySQLDB(t)
	mysqlDrv := mysql.NewDriver(&SQLReadOnlyExecutor{DB: db, DefaultMaxRows: 10})
	guardRes, err := mysqlDrv.ValidateQuery("SELECT id, stage FROM deals LIMIT 10", dataguard.QueryPolicy{DefaultLimit: 10, MaxLimit: 100})
	if err != nil || !guardRes.Allowed {
		t.Fatalf("mysql validate happy case failed: res=%+v err=%v", guardRes, err)
	}
	dry, err := mysqlDrv.DryRun(context.Background(), guardRes.NormalizedQuery)
	if err != nil || !dry.Valid || !strings.Contains(dry.Plan, "SIMPLE") {
		t.Fatalf("mysql dryrun failed: %+v err=%v", dry, err)
	}
	execRes, err := mysqlDrv.ExecuteReadOnly(context.Background(), guardRes.NormalizedQuery, dataguard.QueryLimits{MaxRows: 2})
	if err != nil || execRes.RowCount != 2 || !execRes.Truncated {
		t.Fatalf("mysql execute happy case failed: %+v err=%v", execRes, err)
	}

	mongoDrv := mongodb.NewDriver(&MongoReadOnlyExecutor{Runner: stubMongoRunner{}, DefaultMaxRows: 10})
	pipe := `[{"$match":{"module_code":"deals"}},{"$limit":10}]`
	mGuard, err := mongoDrv.ValidateQuery(pipe, dataguard.QueryPolicy{
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "module_code", Value: "deals"}},
	})
	if err != nil || !mGuard.Allowed {
		t.Fatalf("mongo validate happy case failed: %+v err=%v", mGuard, err)
	}
	mDry, err := mongoDrv.DryRun(context.Background(), mGuard.NormalizedQuery)
	if err != nil || !mDry.Valid {
		t.Fatalf("mongo dryrun failed: %+v err=%v", mDry, err)
	}
	mExec, err := mongoDrv.ExecuteReadOnly(context.Background(), mGuard.NormalizedQuery, dataguard.QueryLimits{MaxRows: 2})
	if err != nil || mExec.RowCount != 2 || !mExec.Truncated {
		t.Fatalf("mongo execute happy case failed: %+v err=%v", mExec, err)
	}

	pgWrite, err := dataguard.ValidateWritePlan(dataguard.WritePlan{
		Engine:   dataguard.EnginePostgres,
		Op:       dataguard.WriteUpdate,
		Target:   "deals",
		RawQuery: "UPDATE deals SET stage = $1 WHERE id = $2",
	}, []string{"read", "update"}, []string{"update"})
	if err != nil || !pgWrite.Allowed || !pgWrite.RequiresFourEyes {
		t.Fatalf("postgres write happy case failed: %+v err=%v", pgWrite, err)
	}

	mysqlWrite, err := dataguard.ValidateWritePlan(dataguard.WritePlan{
		Engine:   dataguard.EngineMySQL,
		Op:       dataguard.WriteCreate,
		Target:   "deals",
		RawQuery: "INSERT INTO deals (stage) VALUES (?)",
	}, []string{"read", "create"}, []string{"create"})
	if err != nil || !mysqlWrite.Allowed || !mysqlWrite.RequiresFourEyes {
		t.Fatalf("mysql write happy case failed: %+v err=%v", mysqlWrite, err)
	}

	mongoWrite, err := dataguard.ValidateWritePlan(dataguard.WritePlan{
		Engine:   dataguard.EngineMongoDB,
		Op:       dataguard.WriteUpdate,
		Target:   "deals",
		RawQuery: `{"filter":{"_id":"1"},"update":{"$set":{"stage":"won"}}}`,
	}, []string{"read", "update"}, []string{"update"})
	if err != nil || !mongoWrite.Allowed || !mongoWrite.RequiresFourEyes {
		t.Fatalf("mongo write happy case failed: %+v err=%v", mongoWrite, err)
	}

	if _, err := dataguard.ValidateWritePlan(dataguard.WritePlan{
		Engine:   dataguard.EngineMySQL,
		Op:       dataguard.WriteDelete,
		Target:   "deals",
		RawQuery: "DELETE FROM deals",
	}, []string{"delete"}, nil); !errors.Is(err, dataguard.ErrUnscopedMutation) {
		t.Fatalf("expected unscoped delete to be blocked, got %v", err)
	}
}
