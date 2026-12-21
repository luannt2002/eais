package packloader

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
)

type ConfigSyncStore interface {
	SyncPackBundle(ctx context.Context, tenantID contracts.TenantID, bundle overlay.ConfigBundle, source string) (overlay.VersionSnapshot, bool, error)
	LatestConfigVersion(ctx context.Context, tenantID contracts.TenantID) (overlay.VersionSnapshot, bool, error)
}

type ActiveTenantLister interface {
	ListActiveTenants(ctx context.Context) ([]contracts.TenantID, error)
}

type TenantRegistry struct {
	mu       sync.RWMutex
	runtimes map[contracts.TenantID]*Runtime
	dirs     map[contracts.TenantID]string
}

func NewTenantRegistry() *TenantRegistry {
	return &TenantRegistry{
		runtimes: make(map[contracts.TenantID]*Runtime),
		dirs:     make(map[contracts.TenantID]string),
	}
}

func (r *TenantRegistry) Register(rt *Runtime, packDir string) error {
	if r == nil || rt == nil {
		return fmt.Errorf("tenant registry: runtime is required")
	}
	tid := contracts.TenantID(strings.TrimSpace(rt.Meta.Tenant))
	if tid == "" {
		return fmt.Errorf("tenant registry: runtime has empty tenant id")
	}
	r.mu.Lock()
	r.runtimes[tid] = rt
	if strings.TrimSpace(packDir) != "" {
		r.dirs[tid] = packDir
	}
	r.mu.Unlock()
	return nil
}

func (r *TenantRegistry) Get(tenantID contracts.TenantID) (*Runtime, bool) {
	if r == nil || tenantID == "" {
		return nil, false
	}
	r.mu.RLock()
	rt, ok := r.runtimes[tenantID]
	r.mu.RUnlock()
	return rt, ok
}

func (r *TenantRegistry) TenantIDs() []contracts.TenantID {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	out := make([]contracts.TenantID, 0, len(r.runtimes))
	for tid := range r.runtimes {
		out = append(out, tid)
	}
	r.mu.RUnlock()
	slices.Sort(out)
	return out
}

func (r *TenantRegistry) LoadAndSync(ctx context.Context, packDir string, store ConfigSyncStore) (*Runtime, overlay.VersionSnapshot, bool, error) {
	packFiles, err := ReadPackFiles(packDir)
	if err != nil {
		return nil, overlay.VersionSnapshot{}, false, err
	}
	rt, err := LoadFS(newMemoryPackFS(packFiles), packDir)
	if err != nil {
		return nil, overlay.VersionSnapshot{}, false, err
	}
	if err := r.Register(rt, packDir); err != nil {
		return nil, overlay.VersionSnapshot{}, false, err
	}
	if store == nil {
		return rt, overlay.VersionSnapshot{}, false, nil
	}
	tid := contracts.TenantID(rt.Meta.Tenant)
	bundle := BuildFullConfigBundle(rt, packFiles)
	snap, changed, err := store.SyncPackBundle(ctx, tid, bundle, "yaml_sync")
	if err != nil {
		return rt, overlay.VersionSnapshot{}, false, err
	}
	return rt, snap, changed, nil
}

func (r *TenantRegistry) LoadFromStore(ctx context.Context, tenantID contracts.TenantID, store ConfigSyncStore) (*Runtime, overlay.VersionSnapshot, error) {
	if store == nil {
		return nil, overlay.VersionSnapshot{}, fmt.Errorf("tenant registry: config store is required")
	}
	snap, ok, err := store.LatestConfigVersion(ctx, tenantID)
	if err != nil {
		return nil, overlay.VersionSnapshot{}, err
	}
	if !ok {
		return nil, overlay.VersionSnapshot{}, fmt.Errorf("tenant registry: no config version found for %q", tenantID)
	}
	rt, err := LoadFromBundle(snap.Bundle, string(tenantID))
	if err != nil {
		return nil, overlay.VersionSnapshot{}, err
	}
	if err := r.Register(rt, ""); err != nil {
		return nil, overlay.VersionSnapshot{}, err
	}
	return rt, snap, nil
}

func (r *TenantRegistry) Reload(ctx context.Context, tenantID contracts.TenantID, store ConfigSyncStore) (*Runtime, overlay.VersionSnapshot, bool, error) {
	r.mu.RLock()
	dir := r.dirs[tenantID]
	r.mu.RUnlock()
	if dir == "" {
		return nil, overlay.VersionSnapshot{}, false, fmt.Errorf("tenant registry: no pack directory recorded for %q", tenantID)
	}
	return r.LoadAndSync(ctx, dir, store)
}

func BuildConfigBundle(rt *Runtime) overlay.ConfigBundle {
	if rt == nil {
		return overlay.ConfigBundle{}
	}
	roles := rt.Policy.RoleNames()
	return overlay.ConfigBundle{
		Instructions: fmt.Sprintf("tenant=%s pack_version=%s", rt.Meta.Tenant, rt.PackVersion),
		Extra: map[string]any{
			"tenant":       rt.Meta.Tenant,
			"pack_version": rt.PackVersion,
			"roles":        roles,
		},
	}
}
