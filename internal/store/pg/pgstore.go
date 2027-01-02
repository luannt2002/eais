package pg

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/internal/store/pg/auth"
	"github.com/luannt2002/eais/internal/store/pg/governance"
	"github.com/luannt2002/eais/internal/store/pg/knowledge"
	"github.com/luannt2002/eais/internal/store/pg/obs"
	"github.com/luannt2002/eais/internal/store/pg/org"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"github.com/luannt2002/eais/internal/store/pg/reports"
	"github.com/luannt2002/eais/internal/store/pg/sqlagent"
)

type Store struct {
	db *pgtx.DB
	auth.AuthRepo
	org.OrgRepo
	knowledge.KnowledgeRepo
	sqlagent.SQLRepo
	governance.GovRepo
	obs.ObsRepo
	reports.ReportRepo
}

func (s *Store) TenantRunner() module.TenantTxRunner {
	if s == nil || s.db == nil {
		return nil
	}
	return pgtx.NewTenantRunner(s.db)
}

type PoolOptions struct {
	MaxConns        int32
	MinConns        int32
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	return OpenWithOptions(ctx, dsn, PoolOptions{})
}

func OpenWithOptions(ctx context.Context, dsn string, opts PoolOptions) (*Store, error) {
	pcfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if opts.MaxConns > 0 {
		pcfg.MaxConns = opts.MaxConns
	}
	if opts.MinConns > 0 {
		pcfg.MinConns = opts.MinConns
	}
	if opts.ConnMaxLifetime > 0 {
		pcfg.MaxConnLifetime = opts.ConnMaxLifetime
	}
	if opts.ConnMaxIdleTime > 0 {
		pcfg.MaxConnIdleTime = opts.ConnMaxIdleTime
	}
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	var role string
	var super, bypass bool
	if err := pool.QueryRow(ctx, "SELECT rolname, rolsuper, rolbypassrls FROM pg_catalog.pg_roles WHERE rolname = current_user").Scan(&role, &super, &bypass); err != nil {
		pool.Close()
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if super || bypass {
		pool.Close()
		return nil, contracts.Errorf(contracts.FaultPolicy, "vai "+role+" vượt RLS (superuser hoặc BYPASSRLS): Store chỉ chạy bằng vai mà RLS chặn được (vd eais_app)")
	}
	db := pgtx.New(pool)
	return &Store{
		db:            db,
		AuthRepo:      auth.New(db),
		OrgRepo:       org.New(db),
		KnowledgeRepo: knowledge.New(db),
		SQLRepo:       sqlagent.New(db),
		GovRepo:       governance.New(db),
		ObsRepo:       obs.New(db),
		ReportRepo:    reports.New(db),
	}, nil
}

func (s *Store) Close() {
	if s != nil {
		s.db.Close()
	}
}

func (s *Store) DB() *pgtx.DB {
	if s == nil {
		return nil
	}
	return s.db
}

func (s *Store) Setting(ctx context.Context) (string, error) {
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return "", err
	}
	var v string
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT current_setting('eais.tenant_id', true)").Scan(&v)
	})
	return v, err
}
