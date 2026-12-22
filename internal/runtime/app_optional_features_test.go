package runtime

import (
	"strings"
	"testing"

	"github.com/luannt2002/eais/pkg/guardrails"
)

func TestOptionalFeaturesTelemetryScrubAndProviderHost(t *testing.T) {
	if got := providerHost("https://api.example.com/v1/chat"); got != "api.example.com" {
		t.Fatalf("providerHost valid = %q", got)
	}
	if got := providerHost("://bad-url"); got != "" {
		t.Fatalf("providerHost invalid = %q", got)
	}

	dlp, err := guardrails.NewDLPGuard(guardrails.DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatal(err)
	}
	app := &App{DLP: dlp}
	scrubbed := app.telemetryScrub("liên hệ 0912345678")
	if strings.Contains(scrubbed, "0912345678") {
		t.Fatalf("telemetryScrub leaked phone number: %q", scrubbed)
	}
}
