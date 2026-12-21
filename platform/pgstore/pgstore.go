package pgstore

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
	"golang.org/x/sync/singleflight"
)

type Store struct {
	pool       *pgxpool.Pool
	mu         sync.Mutex
	knowFlight singleflight.Group

	know      map[contracts.TenantID]knowledgeEntry
	tenantRAG map[contracts.TenantID]TenantRAGConfig

	Semantic      *rag.Semantic
	LexicalScorer rag.LexicalScorer
	Booster       *retrieve.BoostEngine
	Cache         *retrieve.RetrievalCache
	VectorBackend VectorBackend
	tablePrefix   string
}

type knowledgeEntry struct {
	mark string
	ix   *rag.MemoryIndex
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
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func tenantOf(ctx context.Context) (contracts.TenantID, error) {
	t, ok := contracts.TenantFrom(ctx)
	if !ok {
		return "", contracts.Errorf(contracts.FaultPolicy, "truy vấn không mang tenant trong ngữ cảnh")
	}
	return t, nil
}

func (s *Store) inTenant(ctx context.Context, tenant contracts.TenantID, fn func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('eais.tenant_id', $1, true)", string(tenant)); err != nil {
			return err
		}
		return fn(tx)
	})
	return classifyPGError(err)
}

func (s *Store) Setting(ctx context.Context) (string, error) {
	tenant, err := tenantOf(ctx)
	if err != nil {
		return "", err
	}
	var v string
	err = s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT current_setting('eais.tenant_id', true)").Scan(&v)
	})
	return v, err
}

func (s *Store) Facts(ctx context.Context, metric string, entityIDs []string, from, to time.Time) ([]sourceoftruth.Fact, error) {
	tenant, err := tenantOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []sourceoftruth.Fact
	err = s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, entity_id, occurred_on, value::text, unit, approx, source_type, source_ref, raw, observed_at, reported_by, coalesce(note, '')
			FROM eais_facts
			WHERE metric = $1 AND (coalesce(cardinality($2::text[]), 0) = 0 OR entity_id = ANY($2))
			  AND occurred_on BETWEEN $3::date AND $4::date
			ORDER BY ord`, metric, entityIDs, from.Format(time.DateOnly), to.Format(time.DateOnly))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			f := sourceoftruth.Fact{Metric: metric, Value: contracts.Value{Kind: contracts.ValueQuantity}}
			var on time.Time
			var observed *time.Time
			if err := rows.Scan(&f.ID, &f.EntityID, &on, &f.Value.Number, &f.Value.Unit, &f.Value.Approx,
				&f.Source.SourceType, &f.Source.SourceRef, &f.Source.Raw, &observed, &f.Source.ReportedBy, &f.Source.Note); err != nil {
				return err
			}

			f.OccurredOn = time.Date(on.Year(), on.Month(), on.Day(), 0, 0, 0, 0, from.Location())
			f.Source.ID = f.ID
			if observed != nil {
				f.Source.ObservedAt = *observed
			}
			out = append(out, f)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) Entities(ctx context.Context, types ...string) ([]entityresolution.Entity, error) {
	tenant, err := tenantOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []entityresolution.Entity
	err = s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT e.id, e.type, e.key, e.name, coalesce(e.parent_id, ''),
			       coalesce(array_agg(a.alias ORDER BY a.ord) FILTER (WHERE a.alias IS NOT NULL), '{}'),
			       coalesce(array_agg(a.source ORDER BY a.ord) FILTER (WHERE a.alias IS NOT NULL), '{}')
			FROM eais_entities e
			LEFT JOIN eais_entity_aliases a ON a.tenant_id = e.tenant_id AND a.entity_id = e.id
			WHERE coalesce(cardinality($1::text[]), 0) = 0 OR e.type = ANY($1) -- slice nil tới DB là NULL
			GROUP BY e.tenant_id, e.id
			ORDER BY min(e.ord)`, types)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e entityresolution.Entity
			var aliases, sources []string
			if err := rows.Scan(&e.ID, &e.Type, &e.Key, &e.Name, &e.Parent, &aliases, &sources); err != nil {
				return err
			}
			for i, a := range aliases {
				e.Aliases = append(e.Aliases, entityresolution.Alias{Text: a, Source: sources[i]})
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
	if t, ok := contracts.TenantFrom(ctx); ok && t != pr.TenantID {
		return nil, contracts.Errorf(contracts.FaultPolicy, "principal không khớp tenant của ngữ cảnh")
	}
	if pr.TenantID == "" {
		return nil, contracts.Errorf(contracts.FaultPolicy, "principal không mang tenant")
	}
	ix, err := s.knowledgeIndex(ctx, pr.TenantID)
	if err != nil {
		return nil, err
	}
	return ix.Retrieve(ctx, pr, query, k)
}

func (s *Store) knowledgeIndex(ctx context.Context, tenant contracts.TenantID) (*rag.MemoryIndex, error) {
	ragCfg := s.ragConfigFor(tenant)
	var mark string
	if err := s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT coalesce(string_agg(DISTINCT xmin::text COLLATE "C", ',' ORDER BY xmin::text COLLATE "C"), '') || '/' || count(*)
			FROM eais_documents`).Scan(&mark); err != nil || ragCfg.Semantic == nil {
			return err
		}

		vm, err := s.vectors().Mark(ctx, tx, ragCfg.Semantic.Embedder.Name())
		mark += "|" + vm
		return err
	}); err != nil {
		return nil, err
	}
	s.mu.Lock()
	e, ok := s.know[tenant]
	s.mu.Unlock()
	if ok && e.mark == mark {
		return e.ix, nil
	}
	v, err, _ := s.knowFlight.Do(string(tenant)+"|"+mark, func() (any, error) {
		var docs []rag.Document
		var vecs map[string][]float32
		var vxmins []string
		xmins := map[string]bool{}
		err := s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
			var err error
			if docs, err = readDocuments(ctx, tx, tenant, xmins); err != nil || ragCfg.Semantic == nil {
				return err
			}
			vecs, vxmins, err = s.vectors().Load(ctx, tx, ragCfg.Semantic.Embedder.Name())
			return err
		})
		if err != nil {
			return nil, err
		}

		builtMark := strings.Join(slices.Sorted(maps.Keys(xmins)), ",") + "/" + strconv.Itoa(len(docs))
		ix := rag.NewMemoryIndex(string(tenant), docs)
		ix.LexicalScorer = ragCfg.LexicalScorer
		ix.Booster = ragCfg.Booster
		ix.Cache = ragCfg.Cache
		if ragCfg.Cache != nil {
			ragCfg.Cache.InvalidateTenant(tenant)
		}
		if ragCfg.Semantic != nil {
			slices.Sort(vxmins)
			builtMark += "|" + ragCfg.Semantic.Embedder.Name() + ":" + strings.Join(slices.Compact(vxmins), ",") + "/" + strconv.Itoa(len(vecs))
			sem := *ragCfg.Semantic
			sem.Vectors = vecs
			ix.Semantic = &sem
		}
		s.mu.Lock()
		if s.know == nil {
			s.know = map[contracts.TenantID]knowledgeEntry{}
		}
		s.know[tenant] = knowledgeEntry{mark: builtMark, ix: ix}
		s.mu.Unlock()
		return ix, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*rag.MemoryIndex), nil
}

func readDocuments(ctx context.Context, tx pgx.Tx, tenant contracts.TenantID, xmins map[string]bool) ([]rag.Document, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, title, body, acl, version, status, effective_from, effective_to, scope, hold, xmin::text FROM eais_documents
		ORDER BY id COLLATE "C", version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []rag.Document
	for rows.Next() {
		d := rag.Document{Tenant: string(tenant)}
		var xmin string
		if err := rows.Scan(&d.ID, &d.Title, &d.Body, &d.ACL, &d.Version, &d.Status, &d.EffectiveFrom, &d.EffectiveTo, &d.Scope, &d.Hold, &xmin); err != nil {
			return nil, err
		}
		if xmins != nil {
			xmins[xmin] = true
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}
