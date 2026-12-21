package evidence

import (
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

const ReferenceLabel = "TÀI LIỆU THAM KHẢO, không phải của người hỏi — "

func IsReference(prefixes []string, docID string) bool {
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(docID, p) {
			return true
		}
	}
	return false
}

func LabelReferences(prefixes []string, ev []contracts.Evidence) []contracts.Evidence {
	if len(prefixes) == 0 || len(ev) == 0 {
		return ev
	}
	out := make([]contracts.Evidence, len(ev))
	for i, e := range ev {
		if IsReference(prefixes, e.Source.DocumentID) && !strings.HasPrefix(e.Source.Name, ReferenceLabel) {
			e.Source.Name = ReferenceLabel + e.Source.Name
		}
		out[i] = e
	}
	return out
}
