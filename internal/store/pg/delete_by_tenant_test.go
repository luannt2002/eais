package pg

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/internal/store/pg/knowledge"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
)

func TestDeleteOnlyLineOfTenantWhenExceedRLS(t *testing.T) {
	admin, app := EnvDSN()
	if admin == "" || app == "" {
		t.Skip("chưa có EAIS_PG_ADMIN_DSN / EAIS_PG_DSN — xem deploy/docker-compose.yml")
	}
	ctx := context.Background()
	if err := Migrate(ctx, admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	db := pgtx.New(pool)
	su := &Store{db: db, KnowledgeRepo: knowledge.New(db)}
	n := time.Now().UnixNano()
	a, b := contracts.TenantID(fmt.Sprintf("xoa-a-%d", n)), contracts.TenantID(fmt.Sprintf("xoa-b-%d", n))
	actx, bctx := contracts.WithTenant(ctx, a), contracts.WithTenant(ctx, b)
	es := []entityresolution.Entity{{ID: "E-1", Type: "loai", Key: "E-1", Name: "Thực thể 1", Aliases: []entityresolution.Alias{{Text: "số 1", Source: "manual"}}}}
	fs := []sourceoftruth.Fact{{ID: "R-1", Metric: "chi_so", EntityID: "E-1", OccurredOn: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		Value: contracts.Value{Kind: contracts.ValueQuantity, Number: "7", Unit: "đv"}, Source: sourceoftruth.Observation{ID: "R-1", SourceType: "phieu", SourceRef: "R-1"}}}
	ds := []documents.Document{{ID: "QT", Title: "Quy trình", ACL: []string{"r"}, Body: "1. Bước một."}}
	t.Cleanup(func() {
		for _, c := range []context.Context{actx, bctx} {
			_ = su.Load(c, nil, nil, nil)
		}
	})
	if err := su.Load(bctx, es, fs, ds); err != nil {
		t.Fatal(err)
	}
	dem := func() map[string]int {
		out := map[string]int{}
		for _, tb := range []string{"eais_entities", "eais_entity_aliases", "eais_facts", "eais_documents"} {
			var c int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+tb+" WHERE tenant_id = $1", string(b)).Scan(&c); err != nil {
				t.Fatal(err)
			}
			out[tb] = c
		}
		return out
	}
	truoc := dem()
	for tb, c := range truoc {
		if c == 0 {
			t.Fatalf("tiền đề: tenant B phải có dòng ở %s", tb)
		}
	}
	if err := su.Load(actx, nil, nil, ds); err != nil {
		t.Fatal(err)
	}
	if err := su.LoadDocuments(actx, LoadInfo{}, nil); err != nil {
		t.Fatal(err)
	}
	if sau := dem(); fmt.Sprint(sau) != fmt.Sprint(truoc) {
		t.Errorf("nạp tenant A bằng vai vượt RLS đã xoá dòng của tenant B: trước %v, sau %v", truoc, sau)
	}
}
