package httpapi

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
)

const (
	DocStructureOK = "structured_ok"
)

var versionOrYearTokenRe = regexp.MustCompile(`^(v\d+|\d{2,4}|ver\d+|bản|ban|phien|phiên|mới|moi|cũ|cu|old|new|final|draft)$`)

func assessDocumentStructure(_ documents.Document) (status, advice string) {
	return DocStructureOK, ""
}

func normalizedTitleTokens(title string) map[string]struct{} {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, title)
	out := map[string]struct{}{}
	for _, tok := range strings.Fields(cleaned) {
		if utf8.RuneCountInString(tok) < 2 || versionOrYearTokenRe.MatchString(tok) {
			continue
		}
		out[tok] = struct{}{}
	}
	return out
}

func titleJaccard(a, b map[string]struct{}) float64 {
	if len(a) < 2 || len(b) < 2 {
		return 0
	}
	inter := 0
	for k := range a {
		if _, ok := b[k]; ok {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func detectNearDuplicateTitles(items []documentListItem) {
	detectNearDuplicates(items, nil)
}

func contentTokenSignature(body string) map[string]struct{} {
	sample := body
	if r := []rune(sample); len(r) > 3000 {
		sample = string(r[:3000])
	}
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsSpace(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, sample)
	out := map[string]struct{}{}
	for _, tok := range strings.Fields(cleaned) {
		if utf8.RuneCountInString(tok) < 3 || versionOrYearTokenRe.MatchString(tok) {
			continue
		}
		out[tok] = struct{}{}
		if len(out) >= 180 {
			break
		}
	}
	return out
}

func tokenJaccard(a, b map[string]struct{}, minTokens int) float64 {
	if len(a) < minTokens || len(b) < minTokens {
		return 0
	}
	inter := 0
	for k := range a {
		if _, ok := b[k]; ok {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func detectNearDuplicates(items []documentListItem, contentSigs []map[string]struct{}) {
	if len(items) < 2 {
		return
	}
	tokens := make([]map[string]struct{}, len(items))
	for i, it := range items {
		tokens[i] = normalizedTitleTokens(it.Title)
	}
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[i].WorkspaceID != items[j].WorkspaceID || items[i].AgentID != items[j].AgentID {
				continue
			}
			dup := titleJaccard(tokens[i], tokens[j]) >= 0.65
			if !dup && len(contentSigs) == len(items) {
				dup = tokenJaccard(contentSigs[i], contentSigs[j], 12) >= 0.55
			}
			if dup {
				if items[i].NearDuplicateOf == "" {
					items[i].NearDuplicateOf = items[j].Title
					items[i].NearDuplicateID = items[j].ID
				}
				if items[j].NearDuplicateOf == "" {
					items[j].NearDuplicateOf = items[i].Title
					items[j].NearDuplicateID = items[i].ID
				}
			}
		}
	}
}

type suspectedDuplicate struct {
	DocumentID string  `json:"document_id"`
	Title      string  `json:"title"`
	Reason     string  `json:"reason"`
	Score      float64 `json:"score"`
}

func (s *server) findSuspectedUploadDuplicates(ctx context.Context, pr contracts.Principal, title, body, wsID, agentID, skipDocID string) []suspectedDuplicate {
	dl, okL := any(s.st).(documentLister)
	if !okL {
		return nil
	}
	tctx := contracts.WithTenant(ctx, pr.TenantID)
	docs, err := dl.ListDocuments(tctx)
	if err != nil || len(docs) == 0 {
		return nil
	}
	inspector, hasInspector := any(s.st).(documentInspectorStore)
	newTitleToks := normalizedTitleTokens(title)
	newBodyToks := contentTokenSignature(body)
	var out []suspectedDuplicate
	for _, d := range docs {
		if d.ID == skipDocID {
			continue
		}
		item := enrichDocumentItem(d)
		if item.WorkspaceID != wsID || item.AgentID != agentID {
			continue
		}
		tScore := titleJaccard(newTitleToks, normalizedTitleTokens(d.Title))
		if tScore >= 0.65 {
			out = append(out, suspectedDuplicate{DocumentID: d.ID, Title: d.Title, Reason: "title", Score: tScore})
			continue
		}
		if hasInspector && len(out) < 5 {
			if adv, okAdv := loadOrComputeDocAdvisory(tctx, inspector, pr.TenantID, d); okAdv {
				if cScore := tokenJaccard(newBodyToks, adv.contentTokens, 12); cScore >= 0.55 {
					out = append(out, suspectedDuplicate{DocumentID: d.ID, Title: d.Title, Reason: "content", Score: cScore})
				}
			}
		}
	}
	return out
}
