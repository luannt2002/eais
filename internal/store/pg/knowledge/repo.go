package knowledge

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"golang.org/x/sync/singleflight"
)

type KnowledgeRepo struct {
	db         *pgtx.DB
	mu         sync.Mutex
	knowFlight singleflight.Group
	know       map[contracts.TenantID]knowledgeEntry
}

type knowledgeEntry struct {
	mark string
	ix   *documents.CorpusIndex
}

func New(db *pgtx.DB) KnowledgeRepo {
	return KnowledgeRepo{db: db}
}

func (s *KnowledgeRepo) Facts(ctx context.Context, metric string, entityIDs []string, from, to time.Time) ([]sourceoftruth.Fact, error) {
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []sourceoftruth.Fact
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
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

func (s *KnowledgeRepo) Entities(ctx context.Context, types ...string) ([]entityresolution.Entity, error) {
	tenant, err := pgtx.TenantOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []entityresolution.Entity
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT e.id, e.type, e.key, e.name, coalesce(e.parent_id, ''),
			       coalesce(array_agg(a.alias ORDER BY a.ord) FILTER (WHERE a.alias IS NOT NULL), '{}'),
			       coalesce(array_agg(a.source ORDER BY a.ord) FILTER (WHERE a.alias IS NOT NULL), '{}')
			FROM eais_entities e
			LEFT JOIN eais_entity_aliases a ON a.tenant_id = e.tenant_id AND a.entity_id = e.id
			WHERE coalesce(cardinality($1::text[]), 0) = 0 OR e.type = ANY($1)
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

func (s *KnowledgeRepo) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
	if t, ok := contracts.TenantFrom(ctx); ok && t != pr.TenantID {
		return nil, contracts.Errorf(contracts.FaultPolicy, "principal không khớp tenant của ngữ cảnh")
	}
	if pr.TenantID == "" {
		return nil, contracts.Errorf(contracts.FaultPolicy, "principal không mang tenant")
	}
	ix, err := s.CorpusIndex(ctx, pr.TenantID)
	if err != nil {
		return nil, err
	}
	return ix.Retrieve(ctx, pr, query, k)
}

func (s *KnowledgeRepo) CorpusIndex(ctx context.Context, tenant contracts.TenantID) (*documents.CorpusIndex, error) {
	var mark string
	if err := s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT coalesce(string_agg(DISTINCT xmin::text COLLATE "C", ',' ORDER BY xmin::text COLLATE "C"), '') || '/' || count(*)
			FROM eais_documents`).Scan(&mark)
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
		var docs []documents.Document
		xmins := map[string]bool{}
		err := s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
			var err error
			docs, err = readDocuments(ctx, tx, tenant, xmins)
			return err
		})
		if err != nil {
			return nil, err
		}
		builtMark := strings.Join(slices.Sorted(maps.Keys(xmins)), ",") + "/" + strconv.Itoa(len(docs))
		ix := documents.NewCorpusIndex(string(tenant), docs)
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
	return v.(*documents.CorpusIndex), nil
}

func readDocuments(ctx context.Context, tx pgx.Tx, tenant contracts.TenantID, xmins map[string]bool) ([]documents.Document, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, title, body, acl, version, status, effective_from, effective_to, scope, hold, xmin::text FROM eais_documents
		ORDER BY id COLLATE "C", version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []documents.Document
	for rows.Next() {
		d := documents.Document{Tenant: string(tenant)}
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
