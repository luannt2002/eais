package tenant

import (
	"context"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
)

func TestLoadFromBundleParityWithDiskLoad(t *testing.T) {
	cases := []struct {
		name     string
		packDir  string
		tenantID string
	}{
		{name: "construction", packDir: "../../internal/testkit/pack", tenantID: "abc-infra"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diskRT, err := Load(tc.packDir)
			if err != nil {
				t.Fatalf("Load(%s): %v", tc.packDir, err)
			}
			files, err := ReadPackFiles(tc.packDir)
			if err != nil {
				t.Fatalf("ReadPackFiles(%s): %v", tc.packDir, err)
			}
			bundle := BuildFullConfigBundle(diskRT, files)
			memRT, err := LoadFromBundle(bundle, "db:"+tc.tenantID)
			if err != nil {
				t.Fatalf("LoadFromBundle(%s): %v", tc.tenantID, err)
			}
			if memRT.Meta.Tenant != tc.tenantID {
				t.Fatalf("tenant mismatch: got %q want %q", memRT.Meta.Tenant, tc.tenantID)
			}
			if memRT.PackVersion != diskRT.PackVersion {
				t.Fatalf("pack_version mismatch: got %q want %q", memRT.PackVersion, diskRT.PackVersion)
			}
			if len(memRT.Policy.RoleNames()) != len(diskRT.Policy.RoleNames()) {
				t.Fatalf("role count mismatch: got %d want %d", len(memRT.Policy.RoleNames()), len(diskRT.Policy.RoleNames()))
			}
			if len(memRT.Templates) != len(diskRT.Templates) {
				t.Fatalf("templates count mismatch: got %d want %d", len(memRT.Templates), len(diskRT.Templates))
			}
		})
	}
}

func TestLoadFromBundleRejectsEmptyPackFiles(t *testing.T) {
	if _, err := LoadFromBundle(overlay.ConfigBundle{}, "db:empty"); err == nil {
		t.Fatal("expected error for empty pack_files bundle")
	}
}

func TestTenantRegistryLoadAndSyncThenLoadFromStore(t *testing.T) {
	st := &stubConfigSyncStore{}
	reg1 := NewTenantRegistry()
	rt1, snap1, changed, err := reg1.LoadAndSync(context.Background(), "../../internal/testkit/pack", st)
	if err != nil {
		t.Fatalf("LoadAndSync: %v", err)
	}
	if !changed || snap1.Version != 1 || len(snap1.Bundle.PackFiles) == 0 {
		t.Fatalf("unexpected sync result: changed=%v version=%d files=%d", changed, snap1.Version, len(snap1.Bundle.PackFiles))
	}

	reg2 := NewTenantRegistry()
	rt2, snap2, err := reg2.LoadFromStore(context.Background(), contracts.TenantID(rt1.Meta.Tenant), st)
	if err != nil {
		t.Fatalf("LoadFromStore: %v", err)
	}
	if rt2.PackVersion != rt1.PackVersion || snap2.Version != 1 {
		t.Fatalf("store reload mismatch: pack=%q vs %q ver=%d", rt2.PackVersion, rt1.PackVersion, snap2.Version)
	}
}
