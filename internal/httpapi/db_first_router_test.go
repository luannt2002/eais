package httpapi

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

type fakeDBPackStore struct {
	tenants []contracts.TenantID
	bundles map[contracts.TenantID]overlay.VersionSnapshot
}

func (f *fakeDBPackStore) ListActiveTenants(context.Context) ([]contracts.TenantID, error) {
	return f.tenants, nil
}

func (f *fakeDBPackStore) SyncPackBundle(_ context.Context, tid contracts.TenantID, b overlay.ConfigBundle, src string) (overlay.VersionSnapshot, bool, error) {
	if f.bundles == nil {
		f.bundles = map[contracts.TenantID]overlay.VersionSnapshot{}
	}
	snap := overlay.VersionSnapshot{Version: 1, Source: src, Bundle: b.Clone()}
	f.bundles[tid] = snap
	return snap, true, nil
}

func (f *fakeDBPackStore) LatestConfigVersion(_ context.Context, tid contracts.TenantID) (overlay.VersionSnapshot, bool, error) {
	snap, ok := f.bundles[tid]
	return snap, ok, nil
}

func TestLoadDBTenantsBootsMultipleTenantsWithoutDiskPack(t *testing.T) {
	baseDir := repoPath("internal/testkit/pack")
	baseRT, err := packloader.Load(baseDir)
	if err != nil {
		t.Fatalf("Load(%s): %v", baseDir, err)
	}
	baseFiles, err := packloader.ReadPackFiles(baseDir)
	if err != nil {
		t.Fatalf("ReadPackFiles(%s): %v", baseDir, err)
	}
	secondFiles := maps.Clone(baseFiles)
	secondFiles["pack.json"] = strings.Replace(secondFiles["pack.json"], `"tenant": "abc-infra"`, `"tenant": "acme-beta"`, 1)

	dbStore := &fakeDBPackStore{
		tenants: []contracts.TenantID{"abc-infra", "acme-beta"},
		bundles: map[contracts.TenantID]overlay.VersionSnapshot{
			"abc-infra": {Version: 1, Source: "seed", Bundle: packloader.BuildFullConfigBundle(baseRT, baseFiles)},
			"acme-beta": {Version: 1, Source: "seed", Bundle: overlay.ConfigBundle{PackFiles: secondFiles}},
		},
	}

	router := newTenantRouter(nil)
	memStore := newMemStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	apps, err := loadDBTenants(context.Background(), runtime.Config{}, memStore, dbStore, dbStore, log, router)
	if err != nil {
		t.Fatalf("loadDBTenants: %v", err)
	}
	if len(apps) != 2 {
		t.Fatalf("expected 2 DB-loaded tenant apps, got %d", len(apps))
	}
	for _, want := range []contracts.TenantID{"abc-infra", "acme-beta"} {
		a, ok := router.ForTenant(want)
		if !ok || a == nil {
			t.Fatalf("tenant %q not registered in router", want)
		}
		if a.TenantID() != string(want) {
			t.Fatalf("router mismatch: got %q want %q", a.TenantID(), want)
		}
	}
}
