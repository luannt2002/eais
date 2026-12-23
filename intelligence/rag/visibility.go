package rag

import (
	"context"
	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
)

func NewMemoryIndex(tenant string, docs []Document) *MemoryIndex {
	ix := &MemoryIndex{
		tenant:    tenant,
		docsByID:  make(map[string][]*Document, len(docs)),
		aclSet:    make(map[*Document]map[string]struct{}, len(docs)),
		docChunks: make(map[*Document]int, len(docs)),
		docLens:   make(map[*Document]int, len(docs)),
		postings:  make(map[string][]int),
		MinScore:  2.0,
		vocab:     &lazyVocab{},
		sections:  &lazySections{},
	}
	for i := range docs {
		docCopy := docs[i]
		d := &docCopy
		if d.Tenant != tenant {
			continue
		}
		ix.docs = append(ix.docs, d)
		ix.docsByID[d.ID] = append(ix.docsByID[d.ID], d)
		acl := make(map[string]struct{}, len(d.ACL))
		for _, r := range d.ACL {
			acl[r] = struct{}{}
		}
		ix.aclSet[d] = acl

		titlePrefix := d.Title
		if s := strings.TrimSpace(d.Summary); s != "" {
			titlePrefix += " " + s
		}
		items := ragchunk.ParseBody(d.Body)
		seenKeys := make(map[string]struct{})
		dedupText := len(items) > 10
		add := func(seq int, text, scored string, whole *wholeTable, path, label string, isTable bool) {
			terms, docLen := indexTerms(titlePrefix + " " + scored)
			pos := len(ix.chunks)
			c := chunk{doc: d, seq: seq, text: text, terms: terms, docLen: docLen, whole: whole, pos: pos, path: path, label: label, table: isTable}
			c.key = EmbedKey(embedText(&c))
			if dedupText && !isTable {
				if _, dup := seenKeys[c.key]; dup {
					return
				}
				seenKeys[c.key] = struct{}{}
			}
			ix.chunks = append(ix.chunks, c)
			ix.docChunks[d]++
			ix.docLens[d] += max(1, docLen)
			for t := range terms {
				ix.postings[t] = append(ix.postings[t], pos)
			}
		}
		tables := map[int]*wholeTable{}
		for _, it := range items {
			if it.Table && it.Text != "" {
				t := tables[it.HSeq]
				if t == nil {
					t = &wholeTable{seq: it.HSeq, text: pathLine(it.Path) + it.Header}
					tables[it.HSeq] = t
				}
				t.text += "\n" + it.Text
				t.rows++
			}
		}
		for _, it := range items {
			if t := tables[it.HSeq]; it.Tail != "" && t != nil {
				t.seq, t.text = it.Seq, pathLine(it.Path)+it.Text+it.Tail
			}
		}
		for _, t := range tables {
			if t.runes = utf8.RuneCountInString(t.text); t.rows > ragchunk.MaxTableRows || t.runes > ragchunk.MaxTableRunes {
				t.text = ""
			}
		}
		for _, it := range items {
			if !it.Table && it.Path == "" && it.Tail == "" && len(items) > 1 && strings.EqualFold(strings.TrimSpace(it.Text), strings.TrimSpace(d.Title)) {
				continue
			}

			pre := pathLine(it.Path)
			switch {
			case !it.Table:
				var whole *wholeTable
				if it.Tail != "" {
					whole = tables[it.HSeq]
				}
				add(it.Seq, pre+it.Text+it.Tail, it.Path+" "+it.Text, whole, it.Path, "", false)
			case it.Text == "":
				add(it.Seq, pre+it.Header, it.Path+" "+it.Header, nil, it.Path, "", false)
			default:

				add(it.Seq, pre+it.Header+"\n"+it.Text, it.Text, tables[it.HSeq], it.Path, ragchunk.Cells(it.Text)[0], true)
			}
		}
	}
	return ix
}

func pathLine(path string) string {
	if path == "" {
		return ""
	}
	return path + "\n"
}

func (ix *MemoryIndex) docHasRole(d *Document, role string) bool {
	if acl := ix.aclSet[d]; acl != nil {
		_, ok := acl[role]
		return ok
	}
	return slices.Contains(d.ACL, role)
}

const (
	WorkspaceScopePrefix = "ws:"
	BotScopePrefix       = "bot:"
	URLScopePrefix       = "url:"
	FileScopePrefix      = "file:"
)

type agentIDCtxKey struct{}

func WithAgentID(ctx context.Context, agentID string) context.Context {
	id := strings.TrimSpace(agentID)
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, agentIDCtxKey{}, id)
}

func AgentIDFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(agentIDCtxKey{}).(string)
	return strings.TrimSpace(id)
}

func (ix *MemoryIndex) visibleForCtx(ctx context.Context, d *Document, pr contracts.Principal) bool {
	if wantBot := AgentIDFrom(ctx); wantBot != "" {
		var botScopes []string
		for _, sc := range d.Scope {
			if b, ok := strings.CutPrefix(sc, BotScopePrefix); ok && strings.TrimSpace(b) != "" {
				botScopes = append(botScopes, strings.TrimSpace(b))
			}
		}
		if len(botScopes) > 0 && !slices.Contains(botScopes, wantBot) {
			return false
		}
	}
	return ix.visible(d, pr)
}

func (ix *MemoryIndex) visible(d *Document, pr contracts.Principal) bool {
	var wsScopes, entityScopes []string
	for _, sc := range d.Scope {
		if ws, ok := strings.CutPrefix(sc, WorkspaceScopePrefix); ok {
			if ws = strings.TrimSpace(ws); ws != "" {
				wsScopes = append(wsScopes, ws)
			}
			continue
		}
		if strings.HasPrefix(sc, BotScopePrefix) || strings.HasPrefix(sc, URLScopePrefix) || strings.HasPrefix(sc, FileScopePrefix) {
			continue
		}
		entityScopes = append(entityScopes, sc)
	}
	if len(wsScopes) > 0 && strings.TrimSpace(string(pr.WorkspaceID)) != "" {
		if !slices.Contains(wsScopes, strings.TrimSpace(string(pr.WorkspaceID))) {
			return false
		}
	}
	if len(entityScopes) == 0 {
		for _, r := range pr.Roles {
			if ix.docHasRole(d, r) {
				return true
			}
		}
		return false
	}
	for _, r := range pr.Roles {
		if !ix.docHasRole(d, r) {
			continue
		}
		one := pr
		one.Roles = []string{r}
		if ix.InScope != nil && ix.InScope(one, entityScopes) {
			return true
		}
	}
	return false
}

func servable(d *Document, today string) bool {
	return (d.Status == "" || d.Status == StatusApproved) &&
		(d.EffectiveFrom == "" || today >= d.EffectiveFrom) && (d.EffectiveTo == "" || today < d.EffectiveTo)
}

func (ix *MemoryIndex) today() string {
	if ix.Now != nil {
		return ix.Now().Format(dateLayout)
	}

	return time.Now().Format(dateLayout)
}

func (ix *MemoryIndex) notice(id string, kind NoticeKind, pr contracts.Principal) *VersionNotice {
	n := &VersionNotice{Kind: kind, DocumentID: id}
	top := -1
	for _, d := range ix.docsByID[id] {
		if ix.visible(d, pr) {
			if d.Version > top {
				n.Title, top = d.Title, d.Version
			}
			n.Versions = append(n.Versions, VersionInfo{Version: d.Version, Status: d.Status, EffectiveFrom: d.EffectiveFrom, EffectiveTo: d.EffectiveTo, Hold: d.Hold})
		}
	}
	slices.SortFunc(n.Versions, func(a, b VersionInfo) int { return a.Version - b.Version })
	return n
}
