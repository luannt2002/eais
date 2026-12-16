package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/luannt2002/eais/internal/httpapi"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
)

const usageText = `eais — ứng dụng EAIS (Enterprise AI Integration Reference Architecture)

  eais migrate                                 áp migration (cần EAIS_PG_ADMIN_DSN)
  eais sync-pack -pack P[,P2...]               đồng bộ pack YAML vào PostgreSQL eais_config_versions (cần EAIS_PG_DSN)
  eais ingest -pack P -data D                  nạp dữ liệu nguồn của tenant của pack (cần EAIS_PG_DSN)
  eais serve [-addr A] [-now T]                chạy HTTP 100% DB-first từ PostgreSQL (cần EAIS_PG_DSN + EAIS_SSO_*)
  eais trace -tenant T <trace_id>              in bảng vết S0→S10 của một lượt
  eais trace diff -tenant T <id1> <id2>        bước đầu tiên hai lượt cho kết quả khác nhau
  eais quarantine -tenant T <mã lần nạp>       báo cáo bản ghi cách ly của một lần nạp
  eais gaps -tenant T                          báo cáo lỗ hổng kho (INSUFFICIENT_EVIDENCE / OUT_OF_SCOPE / SOURCE_CONFLICT, bản bị cổng nạp giữ)
  eais eval-report -input P -out R.html        chạy X-Ray 5 chặng trên thư mục/tệp tài liệu và xuất báo cáo HTML trực quan
  eais verify-release -input P -probes Q.json  chạy cổng phát hành 5 chặng, xuất HTML/JSON và chứng chỉ SHA-256

Cờ đứng trước đối số. DSN: EAIS_PG_ADMIN_DSN (vai quản trị, chỉ cho migrate), EAIS_PG_DSN (vai ứng dụng eais_app, cho mọi lệnh khác).
`

func Run(args []string, stdout, stderr io.Writer) int {
	return RunCtx(context.Background(), args, stdout, stderr)
}

func RunCtx(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "migrate":
		return CmdMigrate(ctx, args[1:], stdout, stderr)
	case "sync-pack":
		return cmdSyncPack(ctx, args[1:], stdout, stderr)
	case "pack":
		return cmdPack(ctx, args[1:], stdout, stderr)
	case "ingest":
		return cmdIngest(ctx, args[1:], stdout, stderr)
	case "serve":
		return cmdServe(ctx, args[1:], stdout, stderr)
	case "trace":
		if len(args) > 1 && args[1] == "diff" {
			return CmdTraceDiff(ctx, args[2:], stdout, stderr)
		}
		return CmdTrace(ctx, args[1:], stdout, stderr)
	case "quarantine":
		return CmdQuarantine(ctx, args[1:], stdout, stderr)
	case "gaps":
		return CmdGaps(ctx, args[1:], stdout, stderr)
	case "eval-report":
		return CmdEvalReport(ctx, args[1:], stdout, stderr)
	case "verify-release":
		return CmdVerifyRelease(ctx, args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return 0
	}
	fmt.Fprintf(stderr, "lệnh lạ %q\n\n%s", args[0], usageText)
	return 2
}

func cmdIngest(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := NewFlags("ingest", stderr)
	var cfg runtime.Config
	fs.StringVar(&cfg.Pack, "pack", "", "thư mục pack của tenant (bắt buộc)")
	fs.StringVar(&cfg.Data, "data", "", "thư mục gốc dữ liệu, chứa <tenant>/ (bắt buộc)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if cfg.Pack == "" || cfg.Data == "" || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "ingest: cần -pack và -data, không có đối số thừa")
		return 2
	}
	st, ok := runtime.OpenStore(ctx, stderr)
	if !ok {
		return 1
	}
	defer st.Close()
	a, err := runtime.NewApp(cfg, st, slog.New(slog.NewTextHandler(stderr, nil)))
	if err != nil {
		fmt.Fprintln(stderr, "ingest:", traces.Sanitize(err.Error()))
		return 1
	}
	rep, err := a.Ingest(ctx)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		fmt.Fprintf(stderr, "ingest lỗi (%s): %s\n", fault, msg)
		if rep.LoadID != "" {
			fmt.Fprintf(stderr, "(bản ghi cách ly của lần nạp %s có thể đã lưu; chạy lại là an toàn — cùng mã, không nhân đôi)\n", rep.LoadID)
		}
		return 1
	}
	fmt.Fprintf(stdout, "NẠP %s: %d quan sát, %d cách ly (%d ghi mới, %d đã có từ lần nạp cùng mã), %d bản tài liệu bị giữ (không công bố), %d bản giữ nguyên công bố\n",
		a.TenantID(), rep.Observations, rep.Quarantined, rep.NewQuarantine, rep.Quarantined-rep.NewQuarantine, rep.Held, len(rep.KeptPublished))
	fmt.Fprintf(stdout, "tài liệu đã nạp: %d bản\nmã lần nạp: %s\nphiên bản dữ liệu: %s\nphiên bản pack: %s\nthời gian: %d ms\nxem cách ly: eais quarantine -tenant %s %s\n",
		rep.Documents, rep.LoadID, rep.DataVersion, rep.PackVersion, rep.ElapsedMs, a.TenantID(), rep.LoadID)
	if rep.Vectors != "" {
		fmt.Fprintln(stdout, "vector:", rep.Vectors)
	}
	return 0
}

func cmdServe(parent context.Context, args []string, stdout, stderr io.Writer) int {
	fs := NewFlags("serve", stderr)
	var cfg runtime.Config
	addr := fs.String("addr", "", "địa chỉ nghe (mặc định EAIS_LISTEN hoặc :8080)")
	fs.StringVar(&cfg.Now, "now", "", `đồng hồ: rỗng = thật · hoặc RFC3339`)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "serve: không có đối số thừa")
		return 2
	}
	return httpapi.Serve(parent, cfg, httpapi.ServeOptions{Addr: *addr}, stdout, stderr)
}
