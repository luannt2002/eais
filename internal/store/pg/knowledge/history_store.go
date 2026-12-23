package knowledge

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
)

const maxHistoryRunes = 1000

type HistoryBackend interface {
	AppendTurn(ctx context.Context, tenant contracts.TenantID, principalID, conversationID, question, answer string) error
	RecentTurns(ctx context.Context, tenant contracts.TenantID, principalID, conversationID string, n int) ([]models.Turn, error)
}

type pgHistoryBackend struct {
	db *pgtx.DB
}

func (b pgHistoryBackend) AppendTurn(ctx context.Context, tenant contracts.TenantID, principalID, conversationID, question, answer string) error {
	return b.db.RunTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_conversation_history (tenant_id, principal_id, conversation_id, question, answer)
			VALUES ($1, $2, $3, $4, $5)`,
			string(tenant), principalID, conversationID, question, answer,
		)
		return err
	})
}

func (b pgHistoryBackend) RecentTurns(ctx context.Context, tenant contracts.TenantID, principalID, conversationID string, n int) ([]models.Turn, error) {
	var turns []models.Turn
	err := b.db.RunTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		rows, qErr := tx.Query(ctx, `
			SELECT question, answer
			FROM (
				SELECT seq, created_at, question, answer
				FROM eais_conversation_history
				WHERE tenant_id = $1 AND principal_id = $2 AND conversation_id = $3
				ORDER BY created_at DESC, seq DESC
				LIMIT $4
			) sub
			ORDER BY created_at ASC, seq ASC`,
			string(tenant), principalID, conversationID, n,
		)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var turn models.Turn
			if sErr := rows.Scan(&turn.Question, &turn.Answer); sErr != nil {
				return sErr
			}
			turns = append(turns, turn)
		}
		return rows.Err()
	})
	return turns, err
}

type PGConversationHistory struct {
	backend  HistoryBackend
	maxRunes int
}

func NewPGConversationHistory(db *pgtx.DB) (*PGConversationHistory, error) {
	if !db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	return &PGConversationHistory{
		backend:  pgHistoryBackend{db: db},
		maxRunes: maxHistoryRunes,
	}, nil
}

func NewPGConversationHistoryWithBackend(b HistoryBackend, maxRunes int) *PGConversationHistory {
	if maxRunes <= 0 {
		maxRunes = maxHistoryRunes
	}
	return &PGConversationHistory{backend: b, maxRunes: maxRunes}
}

func (h *PGConversationHistory) Append(ctx context.Context, tenant contracts.TenantID, principalID, conversationID string, t models.Turn) error {
	if h == nil || h.backend == nil {
		return fmt.Errorf("pgstore: conversation history is not initialized")
	}
	if err := validateHistoryKey(tenant, principalID, conversationID); err != nil {
		return err
	}
	return h.backend.AppendTurn(ctx, tenant, principalID, conversationID, clipHistoryText(t.Question, h.maxRunes), clipHistoryText(t.Answer, h.maxRunes))
}

func (h *PGConversationHistory) Recent(ctx context.Context, tenant contracts.TenantID, principalID, conversationID string, n int) ([]models.Turn, error) {
	if h == nil || h.backend == nil {
		return nil, fmt.Errorf("pgstore: conversation history is not initialized")
	}
	if n <= 0 {
		return nil, nil
	}
	if err := validateHistoryKey(tenant, principalID, conversationID); err != nil {
		return nil, err
	}
	return h.backend.RecentTurns(ctx, tenant, principalID, conversationID, n)
}

func validateHistoryKey(tenant contracts.TenantID, principalID, conversationID string) error {
	if strings.TrimSpace(string(tenant)) == "" {
		return fmt.Errorf("pgstore: tenant_id is required")
	}
	if strings.TrimSpace(principalID) == "" {
		return fmt.Errorf("pgstore: principal_id is required")
	}
	if strings.TrimSpace(conversationID) == "" {
		return fmt.Errorf("pgstore: conversation_id is required")
	}
	return nil
}

func clipHistoryText(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return s
	}
	if r := []rune(s); len(r) > maxRunes {
		return string(r[:maxRunes])
	}
	return s
}
