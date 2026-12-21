package pipeline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func attachmentEvidence(obs []contracts.MediaObservation, now time.Time) []contracts.Evidence {
	if len(obs) == 0 {
		return nil
	}
	out := make([]contracts.Evidence, 0, len(obs))
	for i, o := range obs {
		if o.Blocked {
			continue
		}
		text := formatSingleObservationText(o)
		if text == "" {
			continue
		}
		prefix := "Tệp đính kèm"
		switch o.Kind {
		case contracts.MediaImage:
			prefix = "Ảnh đính kèm"
		case contracts.MediaAudio:
			prefix = "Âm thanh đính kèm"
		}
		name := prefix
		if strings.TrimSpace(o.Name) != "" {
			name = prefix + ": " + strings.TrimSpace(o.Name)
		}
		docID := fmt.Sprintf("attachment-%d", i+1)
		out = append(out, contracts.Evidence{
			ID:         fmt.Sprintf("attachment#%d", i+1),
			Kind:       contracts.EvidencePassage,
			Text:       text,
			Authority:  1,
			Confidence: 1.0,
			ObservedAt: now,
			Source: contracts.SourceRef{
				SourceType: "attachment",
				Name:       name,
				DocumentID: docID,
			},
		})
	}
	return out
}

func formatSingleObservationText(o contracts.MediaObservation) string {
	var b strings.Builder
	if s := strings.TrimSpace(o.VisualSummary); s != "" {
		b.WriteString("Mô tả: ")
		b.WriteString(s)
		b.WriteByte('\n')
	}
	if s := strings.TrimSpace(o.OCRText); s != "" {
		b.WriteString("Nội dung đọc được: ")
		b.WriteString(s)
		b.WriteByte('\n')
	}
	if len(o.Fields) > 0 {
		for _, k := range slices.Sorted(maps.Keys(o.Fields)) {
			fmt.Fprintf(&b, "- %s: %s\n", k, o.Fields[k])
		}
	}
	return strings.TrimSpace(b.String())
}
