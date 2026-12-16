package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/luannt2002/eais/execution/sqlguard"
)

func cmdPack(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "apply" {
		fmt.Fprintln(stderr, "pack: dùng `eais pack apply -file <pack.json> [-url http://127.0.0.1:8080] [-token <jwt>] [-dry-run]`")
		return 2
	}
	return cmdPackApply(ctx, args[1:], stdout, stderr)
}

func cmdPackApply(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := NewFlags("pack apply", stderr)
	filePath := fs.String("file", "", "đường dẫn tệp cấu hình JSON")
	apiURL := fs.String("url", strings.TrimSpace(os.Getenv("EAIS_API_URL")), "địa chỉ máy chủ EAIS (mặc định http://127.0.0.1:8080)")
	token := fs.String("token", strings.TrimSpace(os.Getenv("EAIS_ADMIN_TOKEN")), "Bearer token quản trị viên")
	dryRun := fs.Bool("dry-run", false, "chỉ kiểm tra cấu trúc pack mà không gửi lên máy chủ")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*filePath) == "" {
		fmt.Fprintln(stderr, "pack apply: cần -file <pack.json>")
		return 2
	}
	raw, err := os.ReadFile(strings.TrimSpace(*filePath))
	if err != nil {
		fmt.Fprintf(stderr, "pack apply: không đọc được tệp %s: %v\n", *filePath, err)
		return 1
	}
	var pack sqlguard.SQLPack
	if err := json.Unmarshal(raw, &pack); err != nil {
		fmt.Fprintf(stderr, "pack apply: JSON không hợp lệ: %v\n", err)
		return 1
	}
	if err := pack.Validate(); err != nil {
		fmt.Fprintf(stderr, "pack apply: cấu hình không hợp lệ: %v\n", err)
		return 1
	}
	if *dryRun {
		out, _ := json.Marshal(map[string]any{
			"ok":             true,
			"dry_run":        true,
			"tenant":         pack.Tenant,
			"allowed_tables": len(pack.AllowedTables),
			"templates":      len(pack.SQLTemplates),
		})
		fmt.Fprintln(stdout, string(out))
		return 0
	}
	base := strings.TrimRight(strings.TrimSpace(*apiURL), "/")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	if strings.TrimSpace(*token) == "" {
		fmt.Fprintln(stderr, "pack apply: cần -token <jwt> hoặc EAIS_ADMIN_TOKEN khi chạy thật")
		return 2
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/tools/sql/pack", bytes.NewReader(raw))
	if err != nil {
		fmt.Fprintf(stderr, "pack apply: URL không hợp lệ: %v\n", err)
		return 1
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(*token))
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(stderr, "pack apply: lỗi kết nối máy chủ: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	fmt.Fprintln(stdout, strings.TrimSpace(string(body)))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 1
	}
	return 0
}
