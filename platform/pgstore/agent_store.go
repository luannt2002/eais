package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

type AgentHarnessConfig struct {
	ModelTier          string   `json:"model_tier"`
	MaxRows            int      `json:"max_rows"`
	TimeoutMs          int      `json:"timeout_ms"`
	RequireApprovalFor []string `json:"require_approval_for"`
}

type AgentRow struct {
	TenantID       contracts.TenantID `json:"tenant_id"`
	WorkspaceID    string             `json:"workspace_id"`
	AgentID        string             `json:"agent_id"`
	Name           string             `json:"name"`
	Description    string             `json:"description,omitempty"`
	AgentType      string             `json:"agent_type"`
	SystemPrompt   string             `json:"system_prompt,omitempty"`
	HarnessConfig  AgentHarnessConfig `json:"harness_config"`
	CRUDRights     []string           `json:"crud_rights"`
	Status         string             `json:"status"`
	OwnerSub       string             `json:"owner_sub"`
	OwnerRoleLevel int                `json:"owner_role_level"`
	GrantedBy      string             `json:"granted_by,omitempty"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
}

const (
	DefaultHarnessMaxRows   = 100
	MaxHarnessMaxRows       = 5000
	DefaultHarnessTimeoutMs = 10000
	MaxHarnessTimeoutMs     = 60000
)

func normalizeHarnessConfig(cfg AgentHarnessConfig) (AgentHarnessConfig, error) {
	tier := strings.ToLower(strings.TrimSpace(cfg.ModelTier))
	switch tier {
	case "", "auto":
		tier = "auto"
	case "fast", "strong":
	default:
		return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, "model_tier không hợp lệ (auto, fast, strong)")
	}
	maxRows := cfg.MaxRows
	if maxRows <= 0 {
		maxRows = DefaultHarnessMaxRows
	}
	if maxRows > MaxHarnessMaxRows {
		maxRows = MaxHarnessMaxRows
	}
	timeoutMs := cfg.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = DefaultHarnessTimeoutMs
	}
	if timeoutMs > MaxHarnessTimeoutMs {
		timeoutMs = MaxHarnessTimeoutMs
	}
	reqApproval := cfg.RequireApprovalFor
	if reqApproval == nil {
		reqApproval = []string{"create", "update", "delete"}
	} else if len(reqApproval) > 0 {
		validated, err := policy.ValidateCRUDRights(reqApproval)
		if err != nil {
			return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, err.Error())
		}
		reqApproval = validated
	}
	return AgentHarnessConfig{
		ModelTier:          tier,
		MaxRows:            maxRows,
		TimeoutMs:          timeoutMs,
		RequireApprovalFor: reqApproval,
	}, nil
}

func (s *Store) ListVisibleAgents(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string, actorRoleLevel int, fullScope bool) ([]AgentRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	sub := strings.TrimSpace(subject)
	out := []AgentRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT
				a.tenant_id, a.workspace_id, a.agent_id, a.name, a.description, a.agent_type,
				a.system_prompt, a.harness_config, a.crud_rights, a.status,
				a.owner_sub, a.owner_role_level, a.created_at, a.updated_at,
				CASE
					WHEN $3 = true THEN 'SCOPE_ALL'
					WHEN a.owner_sub = $4 THEN 'OWNER'
					WHEN $5 > a.owner_role_level THEN 'ROLE_LEVEL_HIERARCHY'
					ELSE 'WORKSPACE_MEMBER'
				END AS granted_by
			FROM eais_agents a
			WHERE a.tenant_id = $1 AND a.workspace_id = $2
			  AND (
				$3 = true
				OR a.owner_sub = $4
				OR $5 > a.owner_role_level
				OR EXISTS (
					SELECT 1 FROM eais_workspace_members wm
					WHERE wm.tenant_id = a.tenant_id AND wm.workspace_id = a.workspace_id
					  AND wm.sso_sub = $4 AND wm.status = 'active'
				)
			  )
			ORDER BY a.updated_at DESC, a.agent_id ASC`, string(tenantID), wid, fullScope, sub, actorRoleLevel)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r AgentRow
			var rawHarness, rawCRUD []byte
			if err := rows.Scan(
				&r.TenantID, &r.WorkspaceID, &r.AgentID, &r.Name, &r.Description, &r.AgentType,
				&r.SystemPrompt, &rawHarness, &rawCRUD, &r.Status,
				&r.OwnerSub, &r.OwnerRoleLevel, &r.CreatedAt, &r.UpdatedAt, &r.GrantedBy,
			); err != nil {
				return err
			}
			_ = json.Unmarshal(rawHarness, &r.HarnessConfig)
			_ = json.Unmarshal(rawCRUD, &r.CRUDRights)
			if r.CRUDRights == nil {
				r.CRUDRights = []string{"read"}
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) GetAgent(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) (AgentRow, bool, error) {
	if s == nil || s.pool == nil {
		return AgentRow{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var (
		r          AgentRow
		rawHarness []byte
		rawCRUD    []byte
		found      bool
	)
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT tenant_id, workspace_id, agent_id, name, description, agent_type,
			       system_prompt, harness_config, crud_rights, status,
			       owner_sub, owner_role_level, created_at, updated_at
			FROM eais_agents
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3`,
			string(tenantID), strings.ToLower(strings.TrimSpace(workspaceID)), strings.ToLower(strings.TrimSpace(agentID))).
			Scan(
				&r.TenantID, &r.WorkspaceID, &r.AgentID, &r.Name, &r.Description, &r.AgentType,
				&r.SystemPrompt, &rawHarness, &rawCRUD, &r.Status,
				&r.OwnerSub, &r.OwnerRoleLevel, &r.CreatedAt, &r.UpdatedAt,
			)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		_ = json.Unmarshal(rawHarness, &r.HarnessConfig)
		_ = json.Unmarshal(rawCRUD, &r.CRUDRights)
		if r.CRUDRights == nil {
			r.CRUDRights = []string{"read"}
		}
		return nil
	})
	return r, found, err
}

func (s *Store) UpsertAgent(ctx context.Context, tenantID contracts.TenantID, a AgentRow) (AgentRow, error) {
	if s == nil || s.pool == nil {
		return AgentRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(a.WorkspaceID))
	aid := strings.ToLower(strings.TrimSpace(a.AgentID))
	if !isValidWorkspaceSlug(wid) || !isValidWorkspaceSlug(aid) {
		return AgentRow{}, contracts.Errorf(contracts.FaultInput, "workspace_id và agent_id phải gồm chữ thường, số, gạch ngang hoặc gạch dưới (3-50 ký tự)")
	}
	name := strings.TrimSpace(a.Name)
	if name == "" {
		return AgentRow{}, contracts.Errorf(contracts.FaultInput, "tên Bot không được rỗng")
	}
	atype, ok := policy.ParseAgentType(a.AgentType)
	if !ok {
		return AgentRow{}, contracts.Errorf(contracts.FaultInput, "agent_type không hợp lệ (chỉ hỗ trợ rag_chatbot, db_analyst)")
	}
	status := string(policy.AgentStatusDraft)
	if strings.TrimSpace(a.Status) != "" {
		parsedStatus, okStatus := policy.ParseAgentStatus(a.Status)
		if !okStatus {
			return AgentRow{}, contracts.Errorf(contracts.FaultInput, "trạng thái Bot không hợp lệ (draft, active, paused, archived)")
		}
		status = string(parsedStatus)
	}
	crudRights, err := policy.ValidateCRUDRights(a.CRUDRights)
	if err != nil {
		return AgentRow{}, contracts.Errorf(contracts.FaultInput, err.Error())
	}
	harnessCfg, err := normalizeHarnessConfig(a.HarnessConfig)
	if err != nil {
		return AgentRow{}, err
	}
	ownerLevel := a.OwnerRoleLevel
	if ownerLevel <= 0 {
		ownerLevel = policy.DefaultRoleLevel
	}
	rawHarness, err := json.Marshal(harnessCfg)
	if err != nil {
		return AgentRow{}, err
	}
	rawCRUD, err := json.Marshal(crudRights)
	if err != nil {
		return AgentRow{}, err
	}
	var createdAt, updatedAt time.Time
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_agents (
				tenant_id, workspace_id, agent_id, name, description, agent_type,
				system_prompt, harness_config, crud_rights, status,
				owner_sub, owner_role_level, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10, $11, $12, now(), now())
			ON CONFLICT (tenant_id, workspace_id, agent_id) DO UPDATE
			SET name = EXCLUDED.name,
			    description = EXCLUDED.description,
			    system_prompt = EXCLUDED.system_prompt,
			    harness_config = EXCLUDED.harness_config,
			    crud_rights = EXCLUDED.crud_rights,
			    status = EXCLUDED.status,
			    updated_at = now()
			RETURNING created_at, updated_at`,
			string(tenantID), wid, aid, name, strings.TrimSpace(a.Description), string(atype),
			a.SystemPrompt, string(rawHarness), string(rawCRUD), status,
			strings.TrimSpace(a.OwnerSub), ownerLevel,
		).Scan(&createdAt, &updatedAt)
	})
	if err != nil {
		return AgentRow{}, err
	}
	a.TenantID = tenantID
	a.WorkspaceID = wid
	a.AgentID = aid
	a.Name = name
	a.AgentType = string(atype)
	a.HarnessConfig = harnessCfg
	a.CRUDRights = crudRights
	a.Status = status
	a.OwnerRoleLevel = ownerLevel
	a.CreatedAt = createdAt
	a.UpdatedAt = updatedAt
	return a, nil
}

func (s *Store) DeleteAgent(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM eais_agents
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3`,
			string(tenantID), strings.ToLower(strings.TrimSpace(workspaceID)), strings.ToLower(strings.TrimSpace(agentID)))
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}
