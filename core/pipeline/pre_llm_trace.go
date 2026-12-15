package pipeline

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

func notePreLLMPayload(
	why *traces.Why,
	prefix string,
	question string,
	ev []contracts.Evidence,
	role string,
	temp *float64,
	maxTokens int,
) {
	if why == nil {
		return
	}
	scores := make([]string, 0, len(ev))
	totalRunes := 0
	var digestBuf strings.Builder
	digestBuf.WriteString(role)
	digestBuf.WriteByte('\n')
	digestBuf.WriteString(question)
	for _, e := range ev {
		totalRunes += utf8.RuneCountInString(e.Text)
		digestBuf.WriteByte('\n')
		digestBuf.WriteString(e.ID)
		digestBuf.WriteByte(':')
		digestBuf.WriteString(e.Text)
		if e.Confidence > 0 {
			scores = append(scores, fmt.Sprintf("%.3f", e.Confidence))
		}
	}
	_, payloadHash := textDigest(digestBuf.String())
	tempStr := "default"
	if temp != nil {
		tempStr = fmt.Sprintf("%.2f", *temp)
	}
	tokStr := "default"
	if maxTokens > 0 {
		tokStr = fmt.Sprintf("%d", maxTokens)
	}
	scorePart := "n/a"
	if len(scores) > 0 {
		scorePart = strings.Join(scores, ",")
	}
	why.Generate.Reason(
		"%sPRE_LLM_PAYLOAD: chunks=%d (%d ký tự) | scores=[%s] | role=%d ký tự | temp=%s | max_out=%s | payload_hash=%s | question=%s",
		prefix,
		len(ev),
		totalRunes,
		scorePart,
		utf8.RuneCountInString(role),
		tempStr,
		tokStr,
		payloadHash,
		contracts.Quote(question),
	)
}
