package rag

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag"
)

func (s *RAGRepo) EmbedKnowledge(ctx context.Context, tenant contracts.TenantID) (added, removed int, err error) {
	sem := s.TenantRAG(tenant).Semantic
	if sem == nil || sem.Embedder == nil {
		return 0, 0, contracts.Errorf(contracts.FaultCode, "chưa cấu hình embedding (Store.Semantic)")
	}
	space := sem.Embedder.Name()
	ix, err := s.KnowledgeIndex(ctx, tenant)
	if err != nil {
		return 0, 0, err
	}
	var have map[string]bool
	if err := s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		var hErr error
		have, hErr = s.vectors().ExistingHashes(ctx, tx, space)
		return hErr
	}); err != nil {
		return 0, 0, err
	}
	var todo []string
	for _, t := range ix.EmbedTexts() {
		if !have[rag.EmbedKey(t)] {
			todo = append(todo, t)
		}
	}

	for i := 0; i < len(todo); i += EmbedPart {
		part := todo[i:min(i+EmbedPart, len(todo))]
		vecs, err := sem.Embedder.Embed(ctx, part, false)
		if err != nil {
			return added, 0, err
		}
		if len(vecs) != len(part) {
			return added, 0, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("embedder trả %d vector cho %d chữ", len(vecs), len(part)))
		}
		if err := s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
			recs := make([]VectorRecord, len(part))
			for j, t := range part {
				recs[j] = VectorRecord{TextHash: rag.EmbedKey(t), Vector: vecs[j]}
			}
			return s.vectors().Upsert(ctx, tx, tenant, space, recs)
		}); err != nil {
			return added, 0, err
		}
		added += len(part)
	}
	err = s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {

		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", loadLockKey(tenant)); err != nil {
			return err
		}
		docs, err := readDocuments(ctx, tx, tenant, nil)
		if err != nil {
			return err
		}
		keep := []string{}
		for _, t := range rag.NewMemoryIndex(string(tenant), docs).EmbedTexts() {
			keep = append(keep, rag.EmbedKey(t))
		}

		removed, err = s.vectors().PruneUnused(ctx, tx, tenant, space, keep)
		return err
	})
	if err != nil {
		return added, 0, err
	}
	return added, removed, nil
}

var EmbedPart = 200

func (s *RAGRepo) PruneVectorSpaces(ctx context.Context, tenant contracts.TenantID, keep string) (int, error) {
	if keep == "" {
		return 0, contracts.Errorf(contracts.FaultInput, "dọn vector cần không gian giữ lại (Embedder.Name() hiện tại)")
	}
	var n int
	err := s.db.InTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", loadLockKey(tenant)); err != nil {
			return err
		}
		var err error
		n, err = s.vectors().PruneOtherSpaces(ctx, tx, tenant, keep)
		return err
	})
	return n, err
}
