package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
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
				Secrets:  config.SecretConfig{ConfirmTokenSecret: secret, BYOKKEK: secret},
				Features: config.FeatureConfig{QAControls: true},
			},
			want: "EAIS_QA_CONTROLS",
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
}

func TestCheckProdPreflightPassesAndWarns(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	secret := strings.Repeat("k", 32)
	cfg := config.Config{
		Env:     "prod",
		HTTP:    config.HTTPConfig{AskTimeout: 660 * time.Second},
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
