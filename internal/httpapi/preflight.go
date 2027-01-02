package httpapi

import (
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"github.com/luannt2002/eais/internal/config"
)

const prodAskTimeoutWarnThreshold = 300 * time.Second

func checkProdPreflight(cfg config.Config, lookPath func(string) (string, error), log *slog.Logger) error {
	if !cfg.IsProd() {
		return nil
	}
	var missing []string
	if strings.TrimSpace(cfg.Secrets.ConfirmTokenSecret) == "" {
		missing = append(missing, "EAIS_CONFIRM_TOKEN_SECRET (>= 32 bytes)")
	}
	if strings.TrimSpace(cfg.Secrets.BYOKKEK) == "" {
		missing = append(missing, "EAIS_BYOK_KEK (>= 32 bytes)")
	}
	if cfg.Features.QAControls {
		missing = append(missing, "EAIS_QA_CONTROLS must be false in prod")
	}
	if cfg.Features.QuickLogin {
		missing = append(missing, "EAIS_QUICK_LOGIN must be false in prod")
	}
	if cfg.HTTP.MaxAskMediaConcurrency <= 0 {
		missing = append(missing, "EAIS_MAX_ASK_MEDIA_CONCURRENCY must be > 0 in prod")
	}
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	_, pdfErr := lookPath("pdftotext")
	if pdfErr != nil && cfg.Features.RequirePdftotext {
		missing = append(missing, "pdftotext binary not found in PATH (EAIS_REQUIRE_PDFTOTEXT=true)")
	}
	if len(missing) > 0 {
		return fmt.Errorf("prod preflight failed: %s", strings.Join(missing, "; "))
	}
	if log != nil {
		if pdfErr != nil {
			log.Warn("prod preflight: pdftotext binary not found in PATH; PDF extraction will fall back to limited local parser")
		}
		if cfg.HTTP.AskTimeout > prodAskTimeoutWarnThreshold {
			log.Warn("prod preflight: EAIS_ASK_TIMEOUT_SECONDS exceeds recommended 300s ceiling", "ask_timeout", cfg.HTTP.AskTimeout.String())
		}
	}
	return nil
}

func checkProdMultiPodStores(cfg config.Config, hasPGConfirm, hasPGJobs bool) error {
	if !cfg.IsProd() || !cfg.Features.MultiPod {
		return nil
	}
	var missing []string
	if !hasPGConfirm {
		missing = append(missing, "confirm token store must use PostgreSQL (not TokenMemoryStore) when EAIS_MULTI_POD=true")
	}
	if !hasPGJobs {
		missing = append(missing, "ingest job store must use PostgreSQL (not FileJobStore) when EAIS_MULTI_POD=true")
	}
	if !cfg.RateLimit.Distributed {
		missing = append(missing, "EAIS_DISTRIBUTED_RATELIMIT must be true when EAIS_MULTI_POD=true")
	}
	if len(missing) > 0 {
		return fmt.Errorf("prod multi-pod preflight failed: %s", strings.Join(missing, "; "))
	}
	return nil
}
