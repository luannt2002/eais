package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
)

func NewFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func CmdMigrate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if err := NewFlags("migrate", stderr).Parse(args); err != nil {
		return 2
	}
	admin, _ := pgstore.EnvDSN()
	if admin == "" {
		fmt.Fprintln(stderr, "thiếu EAIS_PG_ADMIN_DSN (vai quản trị; xem deploy/docker-compose.yml)")
		return 2
	}
	if err := pgstore.Migrate(ctx, admin); err != nil {
		fmt.Fprintln(stderr, "migrate lỗi:", traces.Sanitize(err.Error()))
		return 1
	}
	fmt.Fprintln(stdout, "migration đã áp (các tệp đã áp trước đó được bỏ qua)")
	return 0
}

func formatUsage(usage []pgstore.UsageRecord) string {
	var b strings.Builder
	b.WriteString("\nUSAGE MODEL\n")
	if len(usage) == 0 {
		b.WriteString("  (chưa có bản ghi)\n")
	}
	for _, u := range usage {
		fmt.Fprintf(&b, "  %s: %d lời gọi, %d token vào, %d token ra\n", u.Model, u.Calls, u.Tokens.InputTokens, u.Tokens.OutputTokens)
	}
	return b.String()
}
