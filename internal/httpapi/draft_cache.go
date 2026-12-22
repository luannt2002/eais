package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

type cachedDraftEntry struct {
	updatedAt time.Time
	app       *runtime.App
}

type draftAppCache struct {
	mu      sync.RWMutex
	entries map[contracts.TenantID]cachedDraftEntry
	group   singleflight.Group
}

func newDraftAppCache() *draftAppCache {
	return &draftAppCache{
		entries: make(map[contracts.TenantID]cachedDraftEntry),
	}
}

func (c *draftAppCache) GetOrCompile(
	tid contracts.TenantID,
	updatedAt time.Time,
	compile func() (*runtime.App, error),
) (*runtime.App, error) {
	if c == nil {
		return compile()
	}
	c.mu.RLock()
	if ent, ok := c.entries[tid]; ok && ent.updatedAt.Equal(updatedAt) && ent.app != nil {
		c.mu.RUnlock()
		return ent.app, nil
	}
	c.mu.RUnlock()

	key := string(tid) + "@" + updatedAt.UTC().Format(time.RFC3339Nano)
	v, err, _ := c.group.Do(key, func() (any, error) {
		c.mu.RLock()
		if ent, ok := c.entries[tid]; ok && ent.updatedAt.Equal(updatedAt) && ent.app != nil {
			c.mu.RUnlock()
			return ent.app, nil
		}
		c.mu.RUnlock()

		app, cerr := compile()
		if cerr != nil {
			return nil, cerr
		}
		c.mu.Lock()
		c.entries[tid] = cachedDraftEntry{updatedAt: updatedAt, app: app}
		c.mu.Unlock()
		return app, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*runtime.App), nil
}

func (c *draftAppCache) Invalidate(tid contracts.TenantID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.entries, tid)
	c.mu.Unlock()
}

func mergeDraftPackFiles(draft overlay.ConfigBundle, livePackFiles map[string]string) overlay.ConfigBundle {
	merged := draft.Clone()
	if len(merged.PackFiles) == 0 && len(livePackFiles) > 0 {
		pf := make(map[string]string, len(livePackFiles))
		for k, v := range livePackFiles {
			pf[k] = v
		}
		merged.PackFiles = pf
	}
	return merged
}

func (s *server) resolveAskAppStrict(ctx context.Context, r *http.Request, pr contracts.Principal) (*runtime.App, int, error) {
	targetApp, ok := s.appFor(pr)
	if !ok {
		return nil, http.StatusForbidden, contracts.Errorf(contracts.FaultPolicy, "tenant không thuộc danh mục máy chủ hỗ trợ")
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-EAIS-Use-Draft")), "true") {
		return targetApp, http.StatusOK, nil
	}
	if !s.fullAccess(pr) {
		return nil, http.StatusForbidden, contracts.Errorf(contracts.FaultPolicy, "chỉ quản trị viên toàn phạm vi mới được thử bản nháp cấu hình")
	}
	ds, ok := any(s.st).(configDraftStore)
	if !ok {
		return nil, http.StatusNotImplemented, contracts.Errorf(contracts.FaultCode, "kho lưu trữ chưa hỗ trợ chạy thử bản nháp")
	}
	draftRec, found, derr := ds.GetConfigDraft(ctx, pr.TenantID)
	if derr != nil {
		return nil, http.StatusInternalServerError, derr
	}
	if !found {
		return nil, http.StatusNotFound, errors.New("chưa có bản nháp cấu hình để chạy thử (Use draft)")
	}
	bundle := draftRec.Bundle
	if len(bundle.PackFiles) == 0 {
		if cs, ok := any(s.st).(packloader.ConfigSyncStore); ok {
			if liveSnap, okLive, lerr := cs.LatestConfigVersion(ctx, pr.TenantID); lerr == nil && okLive {
				bundle = mergeDraftPackFiles(bundle, liveSnap.Bundle.PackFiles)
			}
		}
	}
	if len(bundle.PackFiles) == 0 {
		return nil, http.StatusUnprocessableEntity, errors.New("bản nháp thiếu pack_files và không tìm thấy bản chạy hiện hành để kế thừa")
	}
	draftApp, aerr := s.draftCache.GetOrCompile(pr.TenantID, draftRec.UpdatedAt, func() (*runtime.App, error) {
		return runtime.NewAppFromBundle(runtime.Config{Answer: true}, bundle, "draft:"+string(pr.TenantID), s.st, s.log)
	})
	if aerr != nil || draftApp == nil {
		if aerr == nil {
			aerr = errors.New("không thể biên dịch bản nháp cấu hình")
		}
		return nil, http.StatusUnprocessableEntity, aerr
	}
	return draftApp, http.StatusOK, nil
}

func (s *server) resolveAskApp(ctx context.Context, r *http.Request, pr contracts.Principal) (*runtime.App, bool) {
	app, _, err := s.resolveAskAppStrict(ctx, r, pr)
	if err != nil {
		return nil, false
	}
	return app, true
}
