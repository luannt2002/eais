package governance

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/brief"
)

type briefPG struct{ s *GovRepo }
type confirmPG struct{ s *GovRepo }

var _ brief.Persistence = briefPG{}
var _ approvals.TokenStore = confirmPG{}

func (s *GovRepo) BriefStore() brief.Persistence { return briefPG{s} }

func (s *GovRepo) ConfirmTokenStore() approvals.TokenStore {
	if s == nil || !s.db.Ready() {
		return nil
	}
	return confirmPG{s}
}

func briefLockKey(k brief.Key) string { return k.Tenant + "\x1f" + k.Workspace + "\x1f" + k.User }

func (p briefPG) Update(ctx context.Context, k brief.Key, fn func(*brief.Brief) error) error {
	s := p.s
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if k.Tenant == "" || k.User == "" {
		return brief.ErrBadKey
	}
	return s.db.RunTenantTx(ctx, contracts.TenantID(k.Tenant), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", briefLockKey(k)); err != nil {
			return err
		}
		b, err := loadBrief(ctx, tx, k)
		if err != nil {
			return err
		}
		if err := fn(b); err != nil {
			return err
		}
		return saveBrief(ctx, tx, k, b)
	})
}

func (p briefPG) View(ctx context.Context, k brief.Key) (*brief.Brief, error) {
	s := p.s
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if k.Tenant == "" || k.User == "" {
		return nil, brief.ErrBadKey
	}
	var out *brief.Brief
	err := s.db.RunTenantTx(ctx, contracts.TenantID(k.Tenant), func(tx pgx.Tx) error {
		b, err := loadBrief(ctx, tx, k)
		out = b
		return err
	})
	return out, err
}

func (p briefPG) Remove(ctx context.Context, k brief.Key) error {
	s := p.s
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if k.Tenant == "" || k.User == "" {
		return brief.ErrBadKey
	}
	return s.db.RunTenantTx(ctx, contracts.TenantID(k.Tenant), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM eais_working_briefs WHERE tenant_id = $1 AND workspace_id = $2 AND user_id = $3`,
			k.Tenant, k.Workspace, k.User)
		return err
	})
}

func loadBrief(ctx context.Context, tx pgx.Tx, k brief.Key) (*brief.Brief, error) {
	var slots, conflicts, refs []byte
	err := tx.QueryRow(ctx, `SELECT slots, conflicts, result_refs FROM eais_working_briefs
		WHERE tenant_id = $1 AND workspace_id = $2 AND user_id = $3`, k.Tenant, k.Workspace, k.User).Scan(&slots, &conflicts, &refs)
	if err == pgx.ErrNoRows {
		return brief.New(), nil
	}
	if err != nil {
		return nil, err
	}
	b := brief.New()
	if err := json.Unmarshal(slots, &b.Slots); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(conflicts, &b.Conflicts); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(refs, &b.LastResultRefs); err != nil {
		return nil, err
	}
	if b.Slots == nil {
		b.Slots = map[string]*brief.Slot{}
	}
	if b.Conflicts == nil {
		b.Conflicts = map[string]*brief.Conflict{}
	}
	return b, nil
}

func saveBrief(ctx context.Context, tx pgx.Tx, k brief.Key, b *brief.Brief) error {
	slots, err := json.Marshal(b.Slots)
	if err != nil {
		return err
	}
	conflicts, err := json.Marshal(b.Conflicts)
	if err != nil {
		return err
	}
	refs, err := json.Marshal(b.LastResultRefs)
	if err != nil {
		return err
	}
	if string(refs) == "null" {
		refs = []byte("[]")
	}
	_, err = tx.Exec(ctx, `INSERT INTO eais_working_briefs (tenant_id, workspace_id, user_id, slots, conflicts, result_refs, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())
		ON CONFLICT (tenant_id, workspace_id, user_id)
		DO UPDATE SET slots = EXCLUDED.slots, conflicts = EXCLUDED.conflicts, result_refs = EXCLUDED.result_refs, updated_at = now()`,
		k.Tenant, k.Workspace, k.User, slots, conflicts, refs)
	return err
}

func (p confirmPG) Put(ctx context.Context, rec approvals.TokenRecord) error {
	s := p.s
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.db.RunTenantTx(ctx, contracts.TenantID(rec.Tenant), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eais_confirm_tokens (tenant_id, nonce, user_id, action, expires_at)
			VALUES ($1, $2, $3, $4, $5)`, rec.Tenant, rec.Nonce, rec.User, rec.Action, rec.Expires)
		return err
	})
}

func (p confirmPG) Consume(ctx context.Context, tenant, nonce string) (approvals.TokenRecord, error) {
	s := p.s
	if s == nil || !s.db.Ready() {
		return approvals.TokenRecord{}, fmt.Errorf("pgstore: store is not initialized")
	}
	if tenant == "" {
		return approvals.TokenRecord{}, approvals.ErrUnknown
	}
	rec := approvals.TokenRecord{Tenant: tenant, Nonce: nonce}
	var exp time.Time
	found := false
	err := s.db.RunTenantTx(ctx, contracts.TenantID(tenant), func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE eais_confirm_tokens SET used_at = now()
			WHERE tenant_id = $1 AND nonce = $2 AND used_at IS NULL
			RETURNING user_id, action, expires_at`, tenant, nonce).Scan(&rec.User, &rec.Action, &exp)
		if err == pgx.ErrNoRows {
			return nil
		}
		found = err == nil
		return err
	})
	if err != nil {
		return approvals.TokenRecord{}, err
	}
	if !found {
		return approvals.TokenRecord{}, approvals.ErrUnknown
	}
	rec.Expires = exp
	return rec, nil
}
