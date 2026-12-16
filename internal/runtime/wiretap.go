package runtime

import (
	"net/http"
	"os"
	"strings"

	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/observability/traces"
)

func DevWireTapEnabled() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("EAIS_ENV")))
	if env != "dev" && env != "local" {
		return false
	}
	flag := strings.ToLower(strings.TrimSpace(os.Getenv("EAIS_DEV_WIRETAP")))
	return flag == "true" || flag == "1"
}

func ConfigureDevWireTap() bool {
	if !DevWireTapEnabled() {
		models.SetEgressTransportWrapper(nil)
		return false
	}
	dir := strings.TrimSpace(os.Getenv("EAIS_DEV_WIRETAP_DIR"))
	if dir == "" {
		dir = ".traces/dev"
	}
	models.SetEgressTransportWrapper(func(base http.RoundTripper) http.RoundTripper {
		return traces.NewWireTapTransport(base, traces.WireTapConfig{Dir: dir})
	})
	return true
}
