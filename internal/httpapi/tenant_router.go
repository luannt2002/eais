package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

type tenantRouter struct {
	mu   sync.RWMutex
	apps map[contracts.TenantID]*runtime.App
}

func newTenantRouter(primary *runtime.App) *tenantRouter {
	r := &tenantRouter{apps: make(map[contracts.TenantID]*runtime.App)}
	if primary != nil {
		_ = r.Register(primary)
	}
	return r
}

func (r *tenantRouter) Register(a *runtime.App) error {
	if r == nil || a == nil || a.RT == nil {
		return fmt.Errorf("tenant router: app and runtime are required")
	}
	tid := contracts.TenantID(strings.TrimSpace(a.TenantID()))
	if tid == "" {
		return fmt.Errorf("tenant router: empty tenant id")
	}
	r.mu.Lock()
	r.apps[tid] = a
	r.mu.Unlock()
	return nil
}

func (r *tenantRouter) ForTenant(tid contracts.TenantID) (*runtime.App, bool) {
	if r == nil || tid == "" {
		return nil, false
	}
	r.mu.RLock()
	a, ok := r.apps[tid]
	r.mu.RUnlock()
	return a, ok
}

func (r *tenantRouter) TenantIDs() []contracts.TenantID {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	out := make([]contracts.TenantID, 0, len(r.apps))
	for tid := range r.apps {
		out = append(out, tid)
	}
	r.mu.RUnlock()
	slices.Sort(out)
	return out
}

func loadDBTenants(ctx context.Context, baseCfg runtime.Config, st runtime.Store, lister packloader.ActiveTenantLister, syncStore packloader.ConfigSyncStore, log *slog.Logger, router *tenantRouter) ([]*runtime.App, error) {
	if lister == nil || syncStore == nil {
		return nil, nil
	}
	tids, err := lister.ListActiveTenants(ctx)
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách tenant active từ DB thất bại: %w", err)
	}
	var loaded []*runtime.App
	for _, tid := range tids {
		if _, exists := router.ForTenant(tid); exists {
			continue
		}
		snap, ok, err := syncStore.LatestConfigVersion(ctx, tid)
		if err != nil {
			return nil, fmt.Errorf("đọc cấu hình tenant %q từ DB thất bại: %w", tid, err)
		}
		if !ok || len(snap.Bundle.PackFiles) == 0 {
			continue
		}
		a, err := runtime.NewAppFromBundle(baseCfg, snap.Bundle, "db:"+string(tid), st, log)
		if err != nil {
			return nil, fmt.Errorf("khởi tạo tenant %q từ DB thất bại: %w", tid, err)
		}
		if err := router.Register(a); err != nil {
			return nil, err
		}
		loaded = append(loaded, a)
		log.Info("đã nạp tenant từ PostgreSQL (DB-First)", "tenant", tid, "version", snap.Version, "pack_version", a.RT.PackVersion)
	}
	return loaded, nil
}
