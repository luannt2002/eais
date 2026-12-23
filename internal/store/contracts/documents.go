package contracts

import (
	"context"

	"github.com/luannt2002/eais/intelligence/rag"
)

type DocumentSummary struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Version       int      `json:"version"`
	Status        string   `json:"status"`
	EffectiveFrom string   `json:"effective_from,omitempty"`
	ACL           []string `json:"acl,omitempty"`
	Scope         []string `json:"scope,omitempty"`
}

type VectorSpaceStats struct {
	Space      string `json:"space"`
	VectorRows int    `json:"vector_rows"`
	MinDim     int    `json:"min_dim"`
	MaxDim     int    `json:"max_dim"`
}

type DocumentLister interface {
	ListDocuments(ctx context.Context) ([]DocumentSummary, error)
}

type DocumentDeleter interface {
	DeleteDocument(ctx context.Context, docID string) (int64, error)
}

type DocumentInspectorStore interface {
	GetDocument(ctx context.Context, docID string) (rag.Document, bool, error)
	ListVectorStats(ctx context.Context) ([]VectorSpaceStats, error)
}
