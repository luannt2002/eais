package pgstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
)

const AgentKeyPrefix = "eais_ak_"

type AgentKeyMeta struct {
	ID          string             `json:"id"`
	TenantID    contracts.TenantID `json:"tenant_id"`
	WorkspaceID string             `json:"workspace_id,omitempty"`
	AgentID     string             `json:"agent_id,omitempty"`
	OwnerSub    string             `json:"owner_sub"`
	Name        string             `json:"name"`
	KeyPrefix   string             `json:"key_prefix"`
	Scopes      []string           `json:"scopes"`
	CreatedAt   time.Time          `json:"created_at"`
	LastUsedAt  *time.Time         `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time         `json:"revoked_at,omitempty"`
}

type CreatedAgentKey struct {
	AgentKeyMeta
	PlaintextKey string `json:"api_key"`
}

func hashAgentKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateAgentKey(ctx context.Context, tenantID contracts.TenantID, ownerSub, name string, scopes []string) (CreatedAgentKey, error) {
	if s == nil || s.pool == nil {
		return CreatedAgentKey{}, fmt.Errorf("pgstore: store is not initialized")
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return CreatedAgentKey{}, contracts.Errorf(contracts.FaultInput, "tên khóa Agent không được rỗng")
	}
	normScopes := contracts.NormalizeScopes(scopes)
	if len(normScopes) == 0 {
		return CreatedAgentKey{}, contracts.Errorf(contracts.FaultInput, "cần ít nhất 1 quyền (scopes) hợp lệ")
	}
	for _, sc := range normScopes {
		if sc == "*" || strings.Contains(sc, "*") {
			return CreatedAgentKey{}, contracts.Errorf(contracts.FaultPolicy, "cấm cấp quyền wildcard '*' cho khóa Agent")
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return CreatedAgentKey{}, err
	}
	plain := AgentKeyPrefix + base64.RawURLEncoding.EncodeToString(buf)
	prefix := plain[:14]
	hash := hashAgentKey(plain)
	id := "ak-" + uuid.NewString()[:8]
	rawScopes, err := json.Marshal(normScopes)
	if err != nil {
		return CreatedAgentKey{}, err
	}
	var createdAt time.Time
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_agent_keys (id, tenant_id, owner_sub, name, key_prefix, key_hash, scopes)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
			RETURNING created_at`,
			id, string(tenantID), strings.TrimSpace(ownerSub), cleanName, prefix, hash, string(rawScopes)).Scan(&createdAt)
	})
	if err != nil {
		return CreatedAgentKey{}, err
	}
	return CreatedAgentKey{
		AgentKeyMeta: AgentKeyMeta{
			ID:        id,
			TenantID:  tenantID,
			OwnerSub:  strings.TrimSpace(ownerSub),
			Name:      cleanName,
			KeyPrefix: prefix,
			Scopes:    normScopes,
			CreatedAt: createdAt,
		},
		PlaintextKey: plain,
	}, nil
}

func (s *Store) ListAgentKeys(ctx context.Context, tenantID contracts.TenantID) ([]AgentKeyMeta, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := []AgentKeyMeta{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, owner_sub, name, key_prefix, scopes, created_at, last_used_at, revoked_at
			FROM eais_agent_keys
			WHERE tenant_id = $1
			ORDER BY created_at DESC
			LIMIT 100`, string(tenantID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k AgentKeyMeta
			var rawScopes []byte
			if err := rows.Scan(&k.ID, &k.TenantID, &k.OwnerSub, &k.Name, &k.KeyPrefix, &rawScopes, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(rawScopes, &k.Scopes)
			if k.Scopes == nil {
				k.Scopes = []string{}
			}
			out = append(out, k)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) RevokeAgentKey(ctx context.Context, tenantID contracts.TenantID, id string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return 0, contracts.Errorf(contracts.FaultInput, "thiếu mã khóa Agent")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE eais_agent_keys SET revoked_at = now()
			WHERE tenant_id = $1 AND id = $2 AND revoked_at IS NULL`, string(tenantID), cleanID)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func (s *Store) CreateScopedAgentKey(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, ownerSub, name string, scopes []string) (CreatedAgentKey, error) {
	if s == nil || s.pool == nil {
		return CreatedAgentKey{}, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	if !isValidWorkspaceSlug(wid) {
		return CreatedAgentKey{}, contracts.Errorf(contracts.FaultInput, "mã workspace không hợp lệ")
	}
	aid := strings.ToLower(strings.TrimSpace(agentID))
	if !isValidWorkspaceSlug(aid) {
		return CreatedAgentKey{}, contracts.Errorf(contracts.FaultInput, "mã Bot không hợp lệ")
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return CreatedAgentKey{}, contracts.Errorf(contracts.FaultInput, "tên khóa API không được rỗng")
	}
	normScopes := contracts.NormalizeScopes(scopes)
	if len(normScopes) == 0 {
		return CreatedAgentKey{}, contracts.Errorf(contracts.FaultInput, "cần ít nhất 1 quyền (scopes) hợp lệ")
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return CreatedAgentKey{}, err
	}
	plain := AgentKeyPrefix + base64.RawURLEncoding.EncodeToString(buf)
	prefix := plain[:14]
	hash := hashAgentKey(plain)
	id := "ak-" + uuid.NewString()[:8]
	rawScopes, err := json.Marshal(normScopes)
	if err != nil {
		return CreatedAgentKey{}, err
	}
	var createdAt time.Time
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_agent_keys (id, tenant_id, workspace_id, agent_id, owner_sub, name, key_prefix, key_hash, scopes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb)
			RETURNING created_at`,
			id, string(tenantID), wid, aid, strings.TrimSpace(ownerSub), cleanName, prefix, hash, string(rawScopes)).Scan(&createdAt)
	})
	if err != nil {
		return CreatedAgentKey{}, err
	}
	return CreatedAgentKey{
		AgentKeyMeta: AgentKeyMeta{
			ID:          id,
			TenantID:    tenantID,
			WorkspaceID: wid,
			AgentID:     aid,
			OwnerSub:    strings.TrimSpace(ownerSub),
			Name:        cleanName,
			KeyPrefix:   prefix,
			Scopes:      normScopes,
			CreatedAt:   createdAt,
		},
		PlaintextKey: plain,
	}, nil
}

func (s *Store) ListScopedAgentKeys(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) ([]AgentKeyMeta, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	out := []AgentKeyMeta{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, workspace_id, agent_id, owner_sub, name, key_prefix, scopes, created_at, last_used_at, revoked_at
			FROM eais_agent_keys
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3
			ORDER BY created_at DESC
			LIMIT 100`, string(tenantID), wid, aid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k AgentKeyMeta
			var rawScopes []byte
			if err := rows.Scan(&k.ID, &k.TenantID, &k.WorkspaceID, &k.AgentID, &k.OwnerSub, &k.Name, &k.KeyPrefix, &rawScopes, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(rawScopes, &k.Scopes)
			if k.Scopes == nil {
				k.Scopes = []string{}
			}
			out = append(out, k)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) RevokeScopedAgentKey(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, keyID string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	kid := strings.TrimSpace(keyID)
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE eais_agent_keys SET revoked_at = now()
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3 AND id = $4 AND revoked_at IS NULL`,
			string(tenantID), wid, aid, kid)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func (s *Store) AuthenticateAgentKey(ctx context.Context, rawKey string) (contracts.Principal, error) {
	if s == nil || s.pool == nil || !strings.HasPrefix(rawKey, AgentKeyPrefix) {
		return contracts.Principal{}, auth.ErrUnauthenticated
	}
	var (
		keyID       string
		tid         string
		workspaceID string
		agentID     string
		ownerSub    string
		name        string
		rawScopes   []byte
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, tenant_id, workspace_id, agent_id, owner_sub, name, scopes
		FROM public.eais_lookup_agent_key($1)`, hashAgentKey(rawKey)).Scan(&keyID, &tid, &workspaceID, &agentID, &ownerSub, &name, &rawScopes)
	if errors.Is(err, pgx.ErrNoRows) {
		return contracts.Principal{}, auth.ErrUnauthenticated
	}
	if err != nil {
		return contracts.Principal{}, classifyPGError(err)
	}
	member, ok, err := s.LookupMember(ctx, ownerSub, contracts.TenantID(tid))
	if err != nil || !ok || !member.Active {
		return contracts.Principal{}, fmt.Errorf("%w: agent key owner is no longer active in tenant", auth.ErrUnauthenticated)
	}
	active, err := s.TenantActive(ctx, member.TenantID)
	if err != nil || !active {
		return contracts.Principal{}, fmt.Errorf("%w: tenant is suspended", auth.ErrUnauthenticated)
	}
	var scopes []string
	_ = json.Unmarshal(rawScopes, &scopes)
	ws := member.WorkspaceID
	if strings.TrimSpace(workspaceID) != "" {
		ws = contracts.WorkspaceID(strings.TrimSpace(workspaceID))
	}
	if ws == "" {
		ws = contracts.DefaultWorkspaceID
	}
	pr := contracts.Principal{
		ID:          member.Subject,
		TenantID:    member.TenantID,
		WorkspaceID: ws,
		Kind:        contracts.PrincipalUser,
		Roles:       append([]string(nil), member.Roles...),
		ActedBy: &contracts.Actor{
			ID:           "apikey:" + keyID,
			Kind:         contracts.PrincipalAgent,
			DelegationID: keyID,
			Scopes:       contracts.NormalizeScopes(scopes),
		},
	}
	attrs := make(map[string]string)
	if member.EntityScope != "" {
		attrs["entity_scope"] = member.EntityScope
	}
	if strings.TrimSpace(workspaceID) != "" {
		attrs["scoped_workspace_id"] = strings.TrimSpace(workspaceID)
	}
	if strings.TrimSpace(agentID) != "" {
		attrs["scoped_agent_id"] = strings.TrimSpace(agentID)
	}
	if len(attrs) > 0 {
		pr.Attributes = attrs
	}
	if err := pr.Validate(); err != nil {
		return contracts.Principal{}, err
	}
	return pr.Clone(), nil
}
