package httpapi

import (
	"testing"

	"github.com/luannt2002/eais/internal/packloader"
)

func TestBuildJSONTenantBundleLoadsWithMinimalInput(t *testing.T) {
	bundle, err := buildJSONTenantBundle("minimal-tenant", "docs_only", "Chỉ trả lời theo tài liệu.", nil)
	if err != nil {
		t.Fatalf("build bundle: %v", err)
	}
	if _, err := packloader.LoadFromBundle(bundle, "db:minimal-tenant"); err != nil {
		t.Fatalf("minimal provisioned tenant must load: %v", err)
	}
}
