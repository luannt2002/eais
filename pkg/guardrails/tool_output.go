package guardrails

import (
	"strings"

	"github.com/luannt2002/eais/pkg/guardrails/rolemask"
)

type ToolOutputCheck struct {
	Clean    string
	Blocked  bool
	Redacted bool
	Reason   string
}

func InspectToolOutput(raw string, dlp *DLPGuard) ToolOutputCheck {
	if strings.TrimSpace(raw) != "" && IsPromptInjection(raw) {
		return ToolOutputCheck{
			Clean:   "",
			Blocked: true,
			Reason:  "TOOL_OUTPUT_PROMPT_INJECTION",
		}
	}
	clean := raw
	redacted := false
	if dlp != nil && clean != "" {
		if scrubbed, changed := dlp.Scrub(clean); changed {
			clean = scrubbed
			redacted = true
		}
	}
	if clean != "" {
		if masked := rolemask.Mask(clean, false); masked != clean {
			clean = masked
			redacted = true
		}
	}
	return ToolOutputCheck{
		Clean:    clean,
		Blocked:  false,
		Redacted: redacted,
	}
}
