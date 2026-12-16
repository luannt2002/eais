package validation

import "strings"

type ToolOutputCheck struct {
	Clean    string
	Blocked  bool
	Redacted bool
	Reason   string
}

func InspectToolOutput(raw string, dlp *DLPGuard) ToolOutputCheck {
	clean := raw
	redacted := false
	if dlp != nil && clean != "" {
		if scrubbed, changed := dlp.Scrub(clean); changed {
			clean = scrubbed
			redacted = true
		}
	}
	if strings.TrimSpace(raw) != "" && IsPromptInjection(raw) {
		return ToolOutputCheck{
			Clean:    "",
			Blocked:  true,
			Redacted: redacted,
			Reason:   "TOOL_OUTPUT_PROMPT_INJECTION",
		}
	}
	return ToolOutputCheck{
		Clean:    clean,
		Blocked:  false,
		Redacted: redacted,
	}
}
