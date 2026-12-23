package org

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type QAFeedbackRow = storecontracts.QAFeedbackRow
type QAFeedbackPatch = storecontracts.QAFeedbackPatch

func (s *OrgRepo) ListQAFeedback(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, status string) ([]QAFeedbackRow, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	st := strings.ToLower(strings.TrimSpace(status))
	out := []QAFeedbackRow{}
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tenant_id, feedback_id, workspace_id, agent_id, trace_id, conversation_id,
			       question, answer, outcome, verdict, category, severity, comment, status,
			       handler_note, created_by, updated_by, created_at, updated_at
			FROM eais_qa_feedback
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3
			  AND ($4 = '' OR status = $4)
			ORDER BY created_at DESC, feedback_id DESC
			LIMIT 200`, string(tenantID), wid, aid, st)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r QAFeedbackRow
			if err := rows.Scan(
				&r.TenantID, &r.FeedbackID, &r.WorkspaceID, &r.AgentID, &r.TraceID, &r.ConversationID,
				&r.Question, &r.Answer, &r.Outcome, &r.Verdict, &r.Category, &r.Severity, &r.Comment, &r.Status,
				&r.HandlerNote, &r.CreatedBy, &r.UpdatedBy, &r.CreatedAt, &r.UpdatedAt,
			); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *OrgRepo) CreateQAFeedback(ctx context.Context, tenantID contracts.TenantID, row QAFeedbackRow) (QAFeedbackRow, error) {
	if s == nil || !s.db.Ready() {
		return QAFeedbackRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(row.FeedbackID) == "" {
		id, err := uuid.NewV7()
		if err != nil {
			return QAFeedbackRow{}, err
		}
		row.FeedbackID = id.String()
	}
	row.TenantID = string(tenantID)
	row.WorkspaceID = strings.ToLower(strings.TrimSpace(row.WorkspaceID))
	row.AgentID = strings.ToLower(strings.TrimSpace(row.AgentID))
	var created QAFeedbackRow
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_qa_feedback (
				tenant_id, feedback_id, workspace_id, agent_id, trace_id, conversation_id,
				question, answer, outcome, verdict, category, severity, comment, status,
				handler_note, created_by, updated_by
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
			RETURNING tenant_id, feedback_id, workspace_id, agent_id, trace_id, conversation_id,
			          question, answer, outcome, verdict, category, severity, comment, status,
			          handler_note, created_by, updated_by, created_at, updated_at`,
			row.TenantID, row.FeedbackID, row.WorkspaceID, row.AgentID, row.TraceID, row.ConversationID,
			row.Question, row.Answer, row.Outcome, row.Verdict, row.Category, row.Severity, row.Comment, row.Status,
			row.HandlerNote, row.CreatedBy, row.UpdatedBy,
		).Scan(
			&created.TenantID, &created.FeedbackID, &created.WorkspaceID, &created.AgentID, &created.TraceID, &created.ConversationID,
			&created.Question, &created.Answer, &created.Outcome, &created.Verdict, &created.Category, &created.Severity, &created.Comment, &created.Status,
			&created.HandlerNote, &created.CreatedBy, &created.UpdatedBy, &created.CreatedAt, &created.UpdatedAt,
		)
	})
	return created, err
}

func (s *OrgRepo) UpdateQAFeedback(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, feedbackID string, patch QAFeedbackPatch) (QAFeedbackRow, bool, error) {
	if s == nil || !s.db.Ready() {
		return QAFeedbackRow{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	fid := strings.TrimSpace(feedbackID)
	var updated QAFeedbackRow
	found := false
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var cur QAFeedbackRow
		err := tx.QueryRow(ctx, `
			SELECT tenant_id, feedback_id, workspace_id, agent_id, trace_id, conversation_id,
			       question, answer, outcome, verdict, category, severity, comment, status,
			       handler_note, created_by, updated_by, created_at, updated_at
			FROM eais_qa_feedback
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3 AND feedback_id = $4`,
			string(tenantID), wid, aid, fid,
		).Scan(
			&cur.TenantID, &cur.FeedbackID, &cur.WorkspaceID, &cur.AgentID, &cur.TraceID, &cur.ConversationID,
			&cur.Question, &cur.Answer, &cur.Outcome, &cur.Verdict, &cur.Category, &cur.Severity, &cur.Comment, &cur.Status,
			&cur.HandlerNote, &cur.CreatedBy, &cur.UpdatedBy, &cur.CreatedAt, &cur.UpdatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		if patch.Verdict != nil {
			cur.Verdict = *patch.Verdict
		}
		if patch.Category != nil {
			cur.Category = *patch.Category
		}
		if patch.Severity != nil {
			cur.Severity = *patch.Severity
		}
		if patch.Comment != nil {
			cur.Comment = *patch.Comment
		}
		if patch.Status != nil {
			cur.Status = *patch.Status
		}
		if patch.HandlerNote != nil {
			cur.HandlerNote = *patch.HandlerNote
		}
		cur.UpdatedBy = patch.UpdatedBy
		return tx.QueryRow(ctx, `
			UPDATE eais_qa_feedback
			SET verdict = $5, category = $6, severity = $7, comment = $8,
			    status = $9, handler_note = $10, updated_by = $11, updated_at = now()
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3 AND feedback_id = $4
			RETURNING tenant_id, feedback_id, workspace_id, agent_id, trace_id, conversation_id,
			          question, answer, outcome, verdict, category, severity, comment, status,
			          handler_note, created_by, updated_by, created_at, updated_at`,
			string(tenantID), wid, aid, fid,
			cur.Verdict, cur.Category, cur.Severity, cur.Comment,
			cur.Status, cur.HandlerNote, cur.UpdatedBy,
		).Scan(
			&updated.TenantID, &updated.FeedbackID, &updated.WorkspaceID, &updated.AgentID, &updated.TraceID, &updated.ConversationID,
			&updated.Question, &updated.Answer, &updated.Outcome, &updated.Verdict, &updated.Category, &updated.Severity, &updated.Comment, &updated.Status,
			&updated.HandlerNote, &updated.CreatedBy, &updated.UpdatedBy, &updated.CreatedAt, &updated.UpdatedAt,
		)
	})
	return updated, found, err
}

func (s *OrgRepo) DeleteQAFeedback(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, feedbackID string) (int64, error) {
	if s == nil || !s.db.Ready() {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	fid := strings.TrimSpace(feedbackID)
	var affected int64
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM eais_qa_feedback
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3 AND feedback_id = $4`,
			string(tenantID), wid, aid, fid)
		if err != nil {
			return err
		}
		affected = tag.RowsAffected()
		return nil
	})
	return affected, err
}
