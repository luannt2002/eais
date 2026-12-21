package packloader

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
)

type stubConfigSyncStore struct {
	snaps map[contracts.TenantID]overlay.VersionSnapshot
}

func (s *stubConfigSyncStore) SyncPackBundle(_ context.Context, tid contracts.TenantID, b overlay.ConfigBundle, src string) (overlay.VersionSnapshot, bool, error) {
	if s.snaps == nil {
		s.snaps = make(map[contracts.TenantID]overlay.VersionSnapshot)
	}
	if cur, ok := s.snaps[tid]; ok && cur.Bundle.Instructions == b.Instructions {
		return cur, false, nil
	}
	next := overlay.VersionSnapshot{
		Version:   s.snaps[tid].Version + 1,
		Source:    src,
		Bundle:    b.Clone(),
		CreatedAt: time.Now().UTC(),
	}
	s.snaps[tid] = next
	return next, true, nil
}

func (s *stubConfigSyncStore) LatestConfigVersion(_ context.Context, tid contracts.TenantID) (overlay.VersionSnapshot, bool, error) {
	snap, ok := s.snaps[tid]
	return snap, ok, nil
}

func TestTenantRegistryLoadSyncAndIdempotentReload(t *testing.T) {
	packDir := filepath.Join("..", "..", "internal", "testkit", "kb", "pack")
	reg := NewTenantRegistry()
	store := &stubConfigSyncStore{}

	rt, snap1, changed1, err := reg.LoadAndSync(context.Background(), packDir, store)
	if err != nil {
		t.Fatalf("LoadAndSync failed: %v", err)
	}
	if !changed1 || snap1.Version != 1 || rt.Meta.Tenant == "" {
		t.Fatalf("expected initial sync version 1, got changed=%v snap=%+v", changed1, snap1)
	}
	got, ok := reg.Get(contracts.TenantID(rt.Meta.Tenant))
	if !ok || got.PackVersion != rt.PackVersion {
		t.Fatalf("expected registered runtime for %q", rt.Meta.Tenant)
	}
	if len(reg.TenantIDs()) != 1 {
		t.Fatalf("expected 1 tenant id, got %v", reg.TenantIDs())
	}

	_, snap2, changed2, err := reg.Reload(context.Background(), contracts.TenantID(rt.Meta.Tenant), store)
	if err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	if changed2 || snap2.Version != 1 {
		t.Fatalf("idempotent reload should not bump version, got changed=%v ver=%d", changed2, snap2.Version)
	}
}
