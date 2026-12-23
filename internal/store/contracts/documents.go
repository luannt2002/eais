package contracts

import (
	"context"

	"github.com/luannt2002/eais/data/documents"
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

type DocumentLister interface {
	ListDocuments(ctx context.Context) ([]DocumentSummary, error)
}

type DocumentDeleter interface {
	DeleteDocument(ctx context.Context, docID string) (int64, error)
}

type DocumentInspectorStore interface {
	GetDocument(ctx context.Context, docID string) (documents.Document, bool, error)
}
