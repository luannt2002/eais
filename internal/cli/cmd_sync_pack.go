package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
)

func cmdSyncPack(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := NewFlags("sync-pack", stderr)
	packsCSV := fs.String("pack", "", "thư mục pack hoặc danh sách phân tách bằng dấu phẩy để đồng bộ vào PostgreSQL")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*packsCSV) == "" {
		fmt.Fprintln(stderr, "sync-pack: cần -pack <thư-mục>[,<thư-mục-2>...]")
		return 2
	}
	st, ok := runtime.OpenStore(ctx, stderr)
	if !ok {
		return 1
	}
	defer st.Close()
	reg := packloader.NewTenantRegistry()
	for _, raw := range strings.Split(*packsCSV, ",") {
		dir := strings.TrimSpace(raw)
		if dir == "" {
			continue
		}
		rt, snap, changed, err := reg.LoadAndSync(ctx, dir, st)
		if err != nil {
			fmt.Fprintf(stderr, "sync-pack %s lỗi: %s\n", dir, traces.Sanitize(err.Error()))
			return 1
		}
		status := "unchanged"
		if changed {
			status = "synced"
		}
		fmt.Fprintf(stdout, "SYNC %s (%s): version=%d pack_version=%s status=%s\n",
			contracts.TenantID(rt.Meta.Tenant), dir, snap.Version, rt.PackVersion, status)
	}
	return 0
}
