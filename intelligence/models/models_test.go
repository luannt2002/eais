package models

import (
	"context"
	"encoding/json"
	"github.com/luannt2002/eais/core/contracts"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
)

func TestExtractive(t *testing.T) {
	m := &Extractive{}
	ctx := context.Background()
	ev := []contracts.Evidence{{ID: "D#0", Text: "bước một"}, {ID: "D#1", Text: "bước hai"}}
	d, err := m.Generate(ctx, Request{Question: "hỏi", Evidence: ev})
	if err != nil || d.Text != "bước một" {
		t.Fatalf("muốn đoạn đầu, được %q (lỗi %v)", d.Text, err)
	}
	if len(d.Claims) != 1 || len(d.Claims[0].EvidenceIDs) != 1 || d.Claims[0].EvidenceIDs[0] != "D#0" {
		t.Errorf("claim phải trỏ đúng bằng chứng đã dùng: %+v", d.Claims)
	}
	if d, _ := m.Generate(ctx, Request{Question: "hỏi"}); d.Text != "" || len(d.Claims) != 0 {
		t.Errorf("không bằng chứng: muốn bản nháp rỗng không claim, được %+v", d)
	}
	if m.Calls() != 2 {
		t.Errorf("Calls = %d, muốn 2", m.Calls())
	}
	if m.Reset(); m.Calls() != 0 {
		t.Errorf("sau Reset: Calls = %d, muốn 0", m.Calls())
	}
}

func TestFromConfig(t *testing.T) {
	for _, p := range []string{"", "extractive"} {
		if g, err := FromConfig(p); err != nil || g == nil {
			t.Errorf("provider %q: muốn gateway, được %v / %v", p, g, err)
		}
	}
	if _, err := FromConfig("provider-chua-co"); contracts.FaultOf(err) != contracts.FaultCode {
		t.Errorf("provider lạ: muốn lỗi %s (chặn lúc khởi động), được %v", contracts.FaultCode, err)
	}
}

func TestExtractiveNoiChunkSameSection(t *testing.T) {
	src := contracts.SourceRef{SourceType: "document", Name: "TT09", DocumentID: "TT09", DocumentVersion: 1}
	dan := "Chương I › Điều 2. Giải thích từ ngữ\nTrong Thông tư này, các từ ngữ dưới đây được hiểu như sau:\n"
	e1 := contracts.Evidence{ID: "TT09@v1#33", Text: dan + "1. Rủi ro công nghệ thông tin là khả năng xảy ra tổn thất.", Source: src, Confidence: 14.2}
	e2 := contracts.Evidence{ID: "TT09@v1#44", Text: dan + "14. Xác thực đa yếu tố là phương pháp xác thực yêu cầu tối thiểu hai yếu tố.", Source: src, Confidence: 0.5 * 14.2}
	d, err := (&Extractive{}).Generate(context.Background(), Request{Question: "Điều 2 có bao nhiêu định nghĩa?", Evidence: []contracts.Evidence{e1, e2}})
	want := e1.Text + "\n14. Xác thực đa yếu tố là phương pháp xác thực yêu cầu tối thiểu hai yếu tố."
	if err != nil || d.Text != want || len(d.Claims) != 2 || d.Claims[1].EvidenceIDs[0] != e2.ID || !strings.Contains(e2.Text, d.Claims[1].Text) {
		t.Fatalf("nối phần tiếp của câu dẫn: muốn %q với 2 claim nguyên văn, được %q %+v %v", want, d.Text, d.Claims, err)
	}
	khac := func(f func(*contracts.Evidence)) contracts.Evidence {
		x := e2
		f(&x)
		return x
	}
	sop := "Điều 3. Kiểm kê kho nhiên liệu\n"
	k1 := contracts.Evidence{ID: "SOP@v1#1", Text: sop + "1. Tổ trưởng kho kiểm kê kho nhiên liệu cuối mỗi tuần và lập biên bản kiểm kê kho.", Source: src, Confidence: 9}
	for name, c := range map[string][2]contracts.Evidence{
		"khác mục": {e1, khac(func(x *contracts.Evidence) {
			x.Text = "Chương I › Điều 3. Nguyên tắc chung\n1. Bảo đảm an toàn."
		})},
		"khác tài liệu": {e1, khac(func(x *contracts.Evidence) { x.Source.DocumentID = "TT18" })},
		"khác bản":      {e1, khac(func(x *contracts.Evidence) { x.Source.DocumentVersion = 2 })},
		"trùng cả đoạn": {e1, khac(func(x *contracts.Evidence) { x.Text = dan })},
		"hai khoản chung đường dẫn, không chung câu dẫn": {k1, {ID: "SOP@v1#2", Source: src, Confidence: 9,
			Text: sop + "2. Tổ trưởng kho kiểm kê kho nhiên liệu khi tồn kho dưới 500 lít và lập biên bản kiểm kê kho."}},
	} {
		if d, _ := (&Extractive{}).Generate(context.Background(), Request{Evidence: c[:]}); d.Text != c[0].Text || len(d.Claims) != 1 {
			t.Errorf("%s: không được nối, được %q", name, d.Text)
		}
	}

	for _, v := range []contracts.Value{{Kind: contracts.ValueQuantity, Number: "500", Unit: "L"}, {Kind: contracts.ValueMoney, Number: "5000000", Unit: "VND"}} {
		x := khac(func(x *contracts.Evidence) { x.Values = []contracts.Value{v} })
		d, _ := (&Extractive{}).Generate(context.Background(), Request{Evidence: []contracts.Evidence{e1, x}})
		if d.Text != e1.Text+"\n"+skippedNote || len(d.Claims) != 1 || strings.ContainsFunc(skippedNote, unicode.IsDigit) {
			t.Errorf("phần tiếp mang %s: muốn đoạn đầu + câu báo còn mục bị bỏ (không số), được %q %d claim", v.Kind, d.Text, len(d.Claims))
		}
	}
}

type hardeningStubGateway struct {
	name  string
	delay time.Duration
	draft contracts.Draft
	err   error
}

func (s hardeningStubGateway) Name() string { return s.name }
func (s hardeningStubGateway) Generate(ctx context.Context, _ Request) (contracts.Draft, error) {
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return contracts.Draft{}, ctx.Err()
		}
	}
	return s.draft, s.err
}

func TestModelsHardeningPromptCacheHedgedFailoverAndRefusal(t *testing.T) {
	stripped := StripCacheMarker("static" + CacheBreakMarker + "dynamic")
	if stripped != "static\n\ndynamic" {
		t.Fatalf("StripCacheMarker = %q", stripped)
	}
	singleMsg := []PromptMessage{{Role: "system", Content: "static" + CacheBreakMarker + "dynamic"}}
	split := SplitDynamicAfterHistory(singleMsg, 0)
	if len(split) != 2 || split[0].Content != "static" || split[1].Content != "dynamic" {
		t.Fatalf("SplitDynamicAfterHistory single msg = %+v", split)
	}

	if isGatewayOutage(contracts.Errorf(contracts.ThirdParty("p", contracts.KindBadResponse), "bad json")) {
		t.Fatal("KindBadResponse must NOT trip gateway outage circuit breaker")
	}
	if !isGatewayOutage(contracts.Errorf(contracts.ThirdParty("p", contracts.KindRateLimit), "429")) {
		t.Fatal("KindRateLimit must be treated as gateway outage")
	}
	if !IsQuickRetryable(503, "") || IsQuickRetryable(400, "") {
		t.Fatal("IsQuickRetryable mismatch")
	}

	hedged := &HedgedGateway{
		Primary:    hardeningStubGateway{name: "p", err: contracts.Errorf(contracts.ThirdParty("p", contracts.KindBadResponse), "bad")},
		Backup:     hardeningStubGateway{name: "b", draft: contracts.Draft{Text: "backup"}},
		HedgeDelay: 50 * time.Millisecond,
	}
	if _, err := hedged.Generate(context.Background(), Request{}); err == nil {
		t.Fatal("HedgedGateway must not early-failover to backup on non-outage KindBadResponse")
	}

	hedgedSlow := &HedgedGateway{
		Primary:    hardeningStubGateway{name: "p", delay: 80 * time.Millisecond, draft: contracts.Draft{Text: "slow"}},
		Backup:     hardeningStubGateway{name: "b", delay: 5 * time.Millisecond, draft: contracts.Draft{Text: "fast-backup"}},
		HedgeDelay: 10 * time.Millisecond,
	}
	d, err := hedgedSlow.Generate(context.Background(), Request{})
	if err != nil || d.Text != "fast-backup" {
		t.Fatalf("HedgedGateway expected fast-backup, got %+v, err=%v", d, err)
	}

	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := hedgedSlow.Generate(cctx, Request{}); err == nil {
		t.Fatal("HedgedGateway must respect canceled context")
	}

	cb := NewProviderCircuitBreaker(time.Minute)
	fg := &FailoverGateway{
		Backends: []ProviderBackend{{Provider: "p1", Gateway: hardeningStubGateway{name: "p1", draft: contracts.Draft{Text: "ok"}}}},
		Breaker:  cb,
	}
	if fg.Name() != "p1" {
		t.Fatalf("FailoverGateway.Name = %q, want p1", fg.Name())
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cb.Trip("p-conc")
			_ = cb.IsOpen("p-conc")
			cb.Reset("p-conc")
		}()
	}
	wg.Wait()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content":     []map[string]any{{"type": "text", "text": `{"answer":"","evidence_ids":[]}`}},
			"stop_reason": "end_turn",
		})
	}))
	defer srv.Close()

	if SystemPrompt() == "" {
		t.Fatal("SystemPrompt must be non-empty")
	}
	m := &Messages{Provider: "test", BaseURL: srv.URL, Model: "m1", MaxTokens: 64, Client: srv.Client()}
	refusedDraft, err := m.Generate(context.Background(), Request{Question: "q"})
	if err != nil || !refusedDraft.Refused {
		t.Fatalf("Messages.Generate empty JSON answer must set Draft.Refused=true, got %+v, err=%v", refusedDraft, err)
	}
	m.Reset()
}

func TestMain(m *testing.M) {
	if os.Getenv("EAIS_EGRESS_SSRF_GUARD") == "" {
		_ = os.Setenv("EAIS_EGRESS_SSRF_GUARD", "0")
	}
	os.Exit(m.Run())
}

func TestDefaultEgressClientReuseAndNilGatewayGuards(t *testing.T) {
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "")
	if !ssrfGuardEnabled() || defaultEgressClient(60*time.Second) != sharedSafeClient {
		t.Fatal("EAIS_EGRESS_SSRF_GUARD must default to fail-closed (enabled)")
	}
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "false")
	if ssrfGuardEnabled() {
		t.Fatal("EAIS_EGRESS_SSRF_GUARD=false must disable guard")
	}
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "0")
	if a, b := defaultEgressClient(600*time.Second), defaultEgressClient(600*time.Second); a != b {
		t.Fatal("defaultEgressClient(600s) plain must reuse shared client")
	}
	t.Setenv("EAIS_EGRESS_SSRF_GUARD", "1")
	if a, b := defaultEgressClient(600*time.Second), defaultEgressClient(600*time.Second); a != b {
		t.Fatal("defaultEgressClient(600s) safe must reuse shared client")
	}

	var nilFailover *FailoverGateway
	if nilFailover.Name() != "" {
		t.Fatalf("nil FailoverGateway.Name = %q", nilFailover.Name())
	}
	if _, err := nilFailover.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("nil FailoverGateway.Generate err = %v", err)
	}
	strictNil := &FailoverGateway{Backends: []ProviderBackend{{Provider: "p1"}}, BYOKStrict: true}
	if _, err := strictNil.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("BYOKStrict nil backend err = %v", err)
	}
	skipNil := &FailoverGateway{
		Backends: []ProviderBackend{
			{Provider: "p0"},
			{Provider: "p1", Gateway: hardeningStubGateway{name: "p1", draft: contracts.Draft{Text: "ok"}}},
		},
	}
	if d, err := skipNil.Generate(context.Background(), Request{}); err != nil || d.Text != "ok" {
		t.Fatalf("skip nil backend = %+v, err=%v", d, err)
	}
	allNil := &FailoverGateway{Backends: []ProviderBackend{{Provider: "p0"}}}
	if _, err := allNil.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("all nil backends err = %v", err)
	}
	var nilHedged *HedgedGateway
	if _, err := nilHedged.Generate(context.Background(), Request{}); contracts.FaultOf(err) != contracts.FaultCode {
		t.Fatalf("nil HedgedGateway.Generate err = %v", err)
	}
}
