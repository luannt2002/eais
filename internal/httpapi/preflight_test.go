package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luannt2002/eais/internal/config"
)

func TestCheckProdPreflightDevNoOp(t *testing.T) {
	cfg := config.Config{
		Env:      "dev",
		Features: config.FeatureConfig{QAControls: true},
	}
	if err := checkProdPreflight(cfg, nil, nil); err != nil {
		t.Fatalf("expected nil in dev mode, got %v", err)
	}
}

func TestCheckProdPreflightFailsMissingSecretsAndQAControls(t *testing.T) {
	secret := strings.Repeat("a", 32)
	cases := []struct {
		name string
		cfg  config.Config
		want string
	}{
		{
			name: "missing confirm secret",
			cfg: config.Config{
				Env:     "prod",
				Secrets: config.SecretConfig{BYOKKEK: secret},
			},
			want: "EAIS_CONFIRM_TOKEN_SECRET",
		},
		{
			name: "missing byok kek",
			cfg: config.Config{
				Env:     "production",
				Secrets: config.SecretConfig{ConfirmTokenSecret: secret},
			},
			want: "EAIS_BYOK_KEK",
		},
		{
			name: "qa controls enabled in prod",
			cfg: config.Config{
				Env:      "prod",
				HTTP:     config.HTTPConfig{MaxAskMediaConcurrency: 4},
				Secrets:  config.SecretConfig{ConfirmTokenSecret: secret, BYOKKEK: secret},
				Features: config.FeatureConfig{QAControls: true},
			},
			want: "EAIS_QA_CONTROLS",
		},
		{
			name: "zero media concurrency in prod",
			cfg: config.Config{
				Env:     "prod",
				HTTP:    config.HTTPConfig{MaxAskMediaConcurrency: 0},
				Secrets: config.SecretConfig{ConfirmTokenSecret: secret, BYOKKEK: secret},
			},
			want: "EAIS_MAX_ASK_MEDIA_CONCURRENCY",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkProdPreflight(tc.cfg, func(string) (string, error) { return "/usr/bin/pdftotext", nil }, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
	t.Run("require pdftotext fail-fast", func(t *testing.T) {
		cfg := config.Config{
			Env:      "prod",
			HTTP:     config.HTTPConfig{MaxAskMediaConcurrency: 4},
			Secrets:  config.SecretConfig{ConfirmTokenSecret: secret, BYOKKEK: secret},
			Features: config.FeatureConfig{RequirePdftotext: true},
		}
		err := checkProdPreflight(cfg, func(string) (string, error) { return "", errors.New("missing") }, nil)
		if err == nil || !strings.Contains(err.Error(), "pdftotext") {
			t.Fatalf("expected pdftotext fail-fast, got %v", err)
		}
	})
}

func TestCheckProdPreflightPassesAndWarns(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	secret := strings.Repeat("k", 32)
	cfg := config.Config{
		Env:     "prod",
		HTTP:    config.HTTPConfig{AskTimeout: 660 * time.Second, MaxAskMediaConcurrency: 4},
		Secrets: config.SecretConfig{ConfirmTokenSecret: secret, BYOKKEK: secret},
	}
	err := checkProdPreflight(cfg, func(string) (string, error) { return "", errors.New("not found") }, log)
	if err != nil {
		t.Fatalf("expected preflight pass with warnings, got %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "pdftotext") {
		t.Errorf("expected pdftotext warning in log, got %s", out)
	}
	if !strings.Contains(out, "EAIS_ASK_TIMEOUT_SECONDS") {
		t.Errorf("expected ask timeout warning in log, got %s", out)
	}
}

func TestCheckProdMultiPodStores(t *testing.T) {
	cfg := config.Config{
		Env:       "prod",
		Features:  config.FeatureConfig{MultiPod: true},
		RateLimit: config.RateLimitConfig{Distributed: true},
	}
	if err := checkProdMultiPodStores(cfg, true, true); err != nil {
		t.Fatalf("expected pass when PG stores and distributed ratelimit active, got %v", err)
	}
	if err := checkProdMultiPodStores(cfg, false, true); err == nil || !strings.Contains(err.Error(), "TokenMemoryStore") {
		t.Fatalf("expected TokenMemoryStore error, got %v", err)
	}
	if err := checkProdMultiPodStores(cfg, true, false); err == nil || !strings.Contains(err.Error(), "FileJobStore") {
		t.Fatalf("expected FileJobStore error, got %v", err)
	}
	cfgLocalRL := cfg
	cfgLocalRL.RateLimit.Distributed = false
	if err := checkProdMultiPodStores(cfgLocalRL, true, true); err == nil || !strings.Contains(err.Error(), "EAIS_DISTRIBUTED_RATELIMIT") {
		t.Fatalf("expected EAIS_DISTRIBUTED_RATELIMIT error, got %v", err)
	}
}

func TestAcquireMediaSlotBoundsConcurrency(t *testing.T) {
	s := &server{runtimeState: runtimeState{mediaSem: make(chan struct{}, 1)}}
	smallReq := httptest.NewRequest(http.MethodPost, "/v1/ask", strings.NewReader(`{"text":"hi"}`))
	relSmall, ok := s.acquireMediaSlot(context.Background(), smallReq, 10*time.Millisecond)
	if !ok {
		t.Fatal("small text request must bypass media semaphore")
	}
	relSmall()

	largeReq := httptest.NewRequest(http.MethodPost, "/v1/ask", strings.NewReader(strings.Repeat("x", maxAskBody+10)))
	rel1, ok1 := s.acquireMediaSlot(context.Background(), largeReq, 10*time.Millisecond)
	if !ok1 {
		t.Fatal("first media request must acquire slot")
	}
	defer rel1()
	if _, ok2 := s.acquireMediaSlot(context.Background(), largeReq, 15*time.Millisecond); ok2 {
		t.Fatal("second concurrent media request must be rejected when semaphore is full")
	}
}

func TestShutdownCtxAndWaitBackground(t *testing.T) {
	base, cancel := context.WithCancel(context.Background())
	s := &server{runtimeState: runtimeState{baseCtx: base}}
	done := make(chan struct{})
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		<-s.shutdownCtx().Done()
		close(done)
	}()
	cancel()
	shutCtx, shutCancel := context.WithTimeout(context.Background(), time.Second)
	defer shutCancel()
	s.waitBackground(shutCtx)
	select {
	case <-done:
	default:
		t.Fatal("expected background goroutine to finish cleanly on shutdownCtx cancel")
	}
}

func TestStudyCase_ConcurrentMediaAsksBeyondCap_ExtraRequestsGet503RetryAfter2(t *testing.T) {
	e := newEnv(t, newMemStore())
	capacity := cap(e.srv.mediaSem)
	if capacity != 4 {
		t.Fatalf("default media concurrency = %d, want 4", capacity)
	}
	type pending struct {
		w    *io.PipeWriter
		done chan reply
	}
	start := func() pending {
		pr, pw := io.Pipe()
		req, err := http.NewRequest(http.MethodPost, e.ts.URL+"/v1/ask", pr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tokDirector)
		req.Header.Set("Content-Type", "application/json")
		done := make(chan reply, 1)
		go func() {
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				done <- reply{status: -1, body: []byte(err.Error())}
				return
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			done <- reply{res.StatusCode, b, res.Header}
		}()
		return pending{w: pw, done: done}
	}
	holders := make([]pending, 0, capacity)
	for i := 0; i < capacity; i++ {
		holders = append(holders, start())
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(e.srv.mediaSem) < capacity {
		if time.Now().After(deadline) {
			t.Fatalf("only %d of %d media requests reached the semaphore", len(e.srv.mediaSem), capacity)
		}
		time.Sleep(time.Millisecond)
	}

	oversized := askBodyWithPayload(maxAskBody + 10)
	overflow := make(chan reply, 2)
	for i := 0; i < 2; i++ {
		go func() {
			req, err := http.NewRequest(http.MethodPost, e.ts.URL+"/v1/ask", strings.NewReader(oversized))
			if err != nil {
				overflow <- reply{status: -1, body: []byte(err.Error())}
				return
			}
			req.Header.Set("Authorization", "Bearer "+tokDirector)
			req.Header.Set("Content-Type", "application/json")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				overflow <- reply{status: -1, body: []byte(err.Error())}
				return
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			overflow <- reply{res.StatusCode, b, res.Header}
		}()
	}
	for i := 0; i < 2; i++ {
		r := <-overflow
		if r.status != http.StatusServiceUnavailable {
			t.Fatalf("overflow request %d: status %d body %s, want 503", i, r.status, r.body)
		}
		if got := r.header.Get("Retry-After"); got != "2" {
			t.Errorf("overflow request %d: Retry-After = %q, want 2", i, got)
		}
		if !strings.Contains(string(r.body), "quá nhiều tệp") || !strings.Contains(string(r.body), "policy") {
			t.Errorf("overflow request %d: body %s", i, r.body)
		}
	}
	if len(e.srv.mediaSem) != capacity {
		t.Errorf("rejected requests must not steal or leak slots, in use = %d", len(e.srv.mediaSem))
	}

	var wg sync.WaitGroup
	results := make([]reply, len(holders))
	for i, h := range holders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = io.WriteString(h.w, `{"text":"doanh thu chi nhanh thang nay"}`)
			h.w.Close()
			results[i] = <-h.done
		}()
	}
	wg.Wait()
	for i, r := range results {
		if r.status == http.StatusServiceUnavailable || r.status < 0 {
			t.Errorf("slot holder %d must be served, got %d %s", i, r.status, r.body)
		}
	}
	if len(e.srv.mediaSem) != 0 {
		t.Errorf("all media slots must be released, in use = %d", len(e.srv.mediaSem))
	}
}
