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
	if len(missing) > 0 {
		return fmt.Errorf("prod preflight failed: %s", strings.Join(missing, "; "))
	}
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if log != nil {
		if _, err := lookPath("pdftotext"); err != nil {
			log.Warn("prod preflight: pdftotext binary not found in PATH; PDF extraction will fall back to limited local parser")
		}
		if cfg.HTTP.AskTimeout > prodAskTimeoutWarnThreshold {
			log.Warn("prod preflight: EAIS_ASK_TIMEOUT_SECONDS exceeds recommended 300s ceiling", "ask_timeout", cfg.HTTP.AskTimeout.String())
		}
	}
	return nil
}
