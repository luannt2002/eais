package rag

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
	"strings"
	"time"
	"unicode"
)

const (
	StatusApproved    = "approved"
	StatusDraft       = "draft"
	StatusNeedsReview = "needs_review"
	StatusSuperseded  = "superseded"
)

type Document struct {
	ID, Tenant, Title, Summary, Body string
	ACL                              []string

	Version int

	Status string

	EffectiveFrom, EffectiveTo string

	Scope []string

	Hold string

	RemovedColumns []string

	Dropped []string
}

type (
	NoticeKind    = contracts.KnowledgeNoticeKind
	VersionInfo   = contracts.DocumentVersionInfo
	VersionNotice = contracts.KnowledgeNotice
)

const (
	NoticeConflict    = contracts.NoticeVersionConflict
	NoticeNoEffective = contracts.NoticeNoEffectiveVersion
)

type chunk struct {
	doc    *Document
	seq    int
	text   string
	terms  map[string]int
	docLen int
	key    string

	whole *wholeTable

	pos         int
	path, label string
	table       bool
}

type wholeTable struct {
	seq, rows, runes int
	text             string
}

type MemoryIndex struct {
	tenant    string
	docs      []*Document
	docsByID  map[string][]*Document
	aclSet    map[*Document]map[string]struct{}
	docChunks map[*Document]int
	docLens   map[*Document]int
	postings  map[string][]int
	chunks    []chunk

	MinScore float64

	Now func() time.Time

	Glossary *retrieve.WorkspaceGlossary

	InScope func(pr contracts.Principal, keys []string) bool

	Semantic      *Semantic
	LexicalScorer LexicalScorer
	Booster       *retrieve.BoostEngine
	Cache         *retrieve.RetrievalCache
	Flight        *retrieve.RetrievalFlight
	vocab         *lazyVocab
	sections      *lazySections
}

var stopWords = []string{"là", "gì", "của", "và", "thì", "có", "không", "nào", "trong", "cho", "để", "theo", "khi",
	"phải", "được", "các", "một", "những", "với", "ở", "từ", "đến", "sau", "bao", "nhiêu"}

var questionPhrases = []string{"làm gì", "là gì", "như thế nào", "thế nào", "ra sao", "bao lâu", "bao nhiêu", "ở đâu", "khi nào"}

var stopTone, stopFold = func() (map[string]struct{}, map[string]struct{}) {
	tone, fold := map[string]struct{}{}, map[string]struct{}{}
	for _, w := range stopWords {
		tone[normalization.ToneKey(w)], fold[normalization.Fold(w)] = struct{}{}, struct{}{}
	}
	return tone, fold
}()

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(normalization.NFC(s)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func indexTerms(s string) (map[string]int, int) {
	out := map[string]int{}
	docLen := 0
	for _, w := range words(s) {
		f, k := normalization.Fold(w), normalization.ToneKey(w)
		_, isFold := stopFold[f]
		_, isTone := stopTone[k]
		if isFold && (f == w || isTone) {
			continue
		}
		out["="+k]++
		out["~"+f]++
		docLen++
	}
	return out, docLen
}

func queryTerms(s string) map[string]struct{} {
	s = normalization.NFC(s)
	for _, p := range questionPhrases {
		for _, sp := range normalization.PhraseSpans(s, p) {
			s = s[:sp[0]] + strings.Repeat(" ", sp[1]-sp[0]) + s[sp[1]:]
		}
	}
	out := map[string]struct{}{}
	for _, w := range words(s) {
		f, k := normalization.Fold(w), normalization.ToneKey(w)
		switch {
		case f == w:
			if _, stop := stopFold[f]; !stop {
				out["~"+f] = struct{}{}
			}
		default:
			if _, stop := stopTone[k]; !stop {
				out["="+k] = struct{}{}
			}
		}
	}
	return out
}
