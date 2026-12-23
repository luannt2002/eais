package pipeline

import (
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

func pinCatalogEvidence(ev []contracts.Evidence, catalog string) []contracts.Evidence {
	cat := strings.TrimSpace(catalog)
	if cat == "" {
		return ev
	}
	for _, e := range ev {
		if e.Source.DocumentID == "catalog:index" {
			return ev
		}
	}
	pinned := contracts.Evidence{
		ID:         "catalog:index",
		Kind:       contracts.EvidencePassage,
		Text:       cat,
		Confidence: 1.0,
		Source: contracts.SourceRef{
			DocumentID: "catalog:index",
			Name:       "Mục lục tổng hợp tài liệu",
			SourceType: "catalog",
		},
	}
	out := make([]contracts.Evidence, 0, len(ev)+1)
	out = append(out, pinned)
	out = append(out, ev...)
	return out
}
