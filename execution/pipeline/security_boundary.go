package pipeline

import (
	"crypto/sha256"
	"sync"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/pkg/guardrails/rolemask"
)

const (
	maskedEvidenceCacheMinBytes = 1024
	maskedEvidenceCacheMaxItems = 512
)

var (
	maskedEvidenceCacheMu sync.RWMutex
	maskedEvidenceCache   = map[[32]byte]string{}
)

func maskEvidenceTextCached(text string) string {
	if len(text) < maskedEvidenceCacheMinBytes {
		return rolemask.Mask(text, false)
	}
	key := sha256.Sum256([]byte(text))
	maskedEvidenceCacheMu.RLock()
	if cached, ok := maskedEvidenceCache[key]; ok {
		maskedEvidenceCacheMu.RUnlock()
		return cached
	}
	maskedEvidenceCacheMu.RUnlock()

	masked := rolemask.Mask(text, false)
	maskedEvidenceCacheMu.Lock()
	if len(maskedEvidenceCache) >= maskedEvidenceCacheMaxItems {
		clear(maskedEvidenceCache)
	}
	maskedEvidenceCache[key] = masked
	maskedEvidenceCacheMu.Unlock()
	return masked
}

func (a *Ask) knowledgeEpoch() string {
	if a.Deps.DataVersion == "" {
		return a.RT.PackVersion
	}
	return a.RT.PackVersion + "|" + a.Deps.DataVersion
}

func maskEvidenceForLLM(ev []contracts.Evidence) []contracts.Evidence {
	if len(ev) == 0 {
		return ev
	}
	out := make([]contracts.Evidence, len(ev))
	copy(out, ev)
	for i := range out {
		out[i].Text = maskEvidenceTextCached(out[i].Text)
	}
	return out
}

func (a *Ask) scrubText(text string) string {
	if a.Deps.DLP == nil || text == "" {
		return text
	}
	scrubbed, _ := a.Deps.DLP.Scrub(text)
	return scrubbed
}

func (a *Ask) checkPromptExtraction(text string) (contracts.Violation, bool) {
	if guardrails.DetectExtractionAttempt(text) {
		return contracts.Violation{
			Validator: "prompt_extraction",
			Code:      "PROMPT_EXTRACTION_ATTEMPT",
			Severity:  contracts.SeverityS1,
			Detail:    "prompt extraction pattern detected",
		}, true
	}
	return contracts.Violation{}, false
}

func (a *Ask) checkOutputPromptLeak(reply string, extractionFlagged bool) []contracts.Violation {
	if reply == "" {
		return nil
	}
	if m, ok := guardrails.ContainsCanary(reply, nil); ok {
		return []contracts.Violation{{
			Validator: "prompt_leak",
			Code:      "PROMPT_LEAK_CANARY",
			Severity:  contracts.SeverityS1,
			Detail:    "canary token leaked in output: " + m,
		}}
	}
	if a.Deps.LeakBaseline != nil {
		if lv := a.Deps.LeakBaseline.Check(reply, nil, extractionFlagged); lv.Leaked {
			return []contracts.Violation{{
				Validator: "prompt_leak",
				Code:      "PROMPT_LEAK_" + string(lv.Reason),
				Severity:  contracts.SeverityS1,
				Detail:    "system instruction or secret value leaked in output",
			}}
		}
	}
	return nil
}
