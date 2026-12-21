package httpapi

import (
	"context"
	"encoding/json"
	"github.com/luannt2002/eais/internal/runtime"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/models"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
)

func mayVietLaiGia(t *testing.T, cauMoi string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		b, _ := json.Marshal(map[string][]string{"cau_hoi": {cauMoi}})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": string(b)}}}})
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func TestRewriteOnByEachField(t *testing.T) {
	srv, _ := mayVietLaiGia(t, "x")
	t.Setenv("EAIS_REWRITE_PROVIDER", "")
	if e := newEnv(t, newMemStore()); e.app.Rewriter != nil || e.app.History != nil || e.app.Ask().Deps.Rewriter != nil {
		t.Fatal("EAIS_REWRITE_PROVIDER trống: lớp viết lại phải tắt")
	}
	t.Setenv("EAIS_REWRITE_PROVIDER", "chat_completions")
	t.Setenv("EAIS_REWRITE_BASE_URL", srv.URL)
	t.Setenv("EAIS_REWRITE_MODEL", "m")
	t.Setenv("EAIS_REWRITE_API_KEY", "k")

	if e := newEnv(t, newMemStore()); e.app.Ask().Deps.Rewriter != nil {
		t.Fatal("pack không bật knowledge_fallback: lớp viết lại phải tắt dù EAIS_REWRITE_* đặt")
	}
	batTriThuc := func(packDir string) {
		p := filepath.Join(packDir, "intents.json")
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out := strings.Replace(string(b), "{", `{"knowledge_fallback": "sop_question", `, 1)
		if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packDir, dataRoot := tenantFixtures(t, uniqTenant("vl"))
	batTriThuc(packDir)
	a, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: clockForTest}, newMemStore(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if a.Ask().Deps.Rewriter == nil || a.Ask().Deps.History == nil {
		t.Fatal("pack bật knowledge_fallback + EAIS_REWRITE_* đủ: luồng hỏi phải có lớp viết lại + lịch sử")
	}
	t.Setenv("EAIS_REWRITE_PROVIDER", "giao-thuc-la")
	if _, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: clockForTest}, newMemStore(), slog.New(slog.DiscardHandler)); err == nil || !strings.Contains(err.Error(), "EAIS_REWRITE") {
		t.Fatalf("giao thức lạ phải làm newApp lỗi, được %v", err)
	}
}

func TestRewriteViaApp(t *testing.T) {
	const tn = "so-tay-vl"
	srv, n := mayVietLaiGia(t, "Theo quy trình nghỉ phép, nhân viên phải gửi đơn trước mấy ngày?")
	r, err := models.NewRewriter(models.ServiceConfig{Provider: models.ProtocolChat, BaseURL: srv.URL, Model: "m", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	a := exampleApp(t, newMemStore(), loadExamplePack(t, tn), repoPath("internal/testkit/kb/docs"))
	a.Rewriter, a.History = runtime.MeteredRewriter{Inner: r}, pipeline.NewMemoryHistory(runtime.RewriteTurns)
	a.SetAsk("v-test")
	ctx, acc := runtime.WithUsage(context.Background())
	pr := contracts.Principal{ID: "u-nv", TenantID: tn, Kind: contracts.PrincipalUser, Roles: []string{"nhan-vien"}}
	out, err := a.AskFor(a.DataVersionNow()).Handle(ctx, pr, contracts.AskRequest{ConversationID: "c", MessageID: "m", Text: "Muốn nghỉ 3 ngày thì phải báo trước mấy hôm?"})
	if err != nil {
		t.Fatal(err)
	}
	if r := out.Response; r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "5 ngày làm việc") || len(r.Citations) == 0 {
		t.Fatalf("muốn RESOLVED từ QT-NGHI-PHEP bản 2, được %s %q", r.Outcome, r.Answer)
	}

	if n.Load() != 1 || acc.Record("t", "x").Calls != 2 {
		t.Errorf("muốn đúng 1 lời gọi viết lại, tính vào usage của lượt cùng lời gọi S8: máy giả %d, usage %d (muốn 2)", n.Load(), acc.Record("t", "x").Calls)
	}
}

func TestNewConversationHistoryNoSilentPGFallback(t *testing.T) {
	if _, err := runtime.NewConversationHistory(&pgstore.Store{}); err == nil {
		t.Fatal("expected error for uninitialized pgstore.Store instead of silent memory fallback")
	}
	h, err := runtime.NewConversationHistory(newMemStore())
	if err != nil {
		t.Fatalf("runtime.NewConversationHistory(memStore): %v", err)
	}
	if _, ok := h.(*pipeline.MemoryHistory); !ok {
		t.Fatalf("expected *pipeline.MemoryHistory for memStore, got %T", h)
	}
}
