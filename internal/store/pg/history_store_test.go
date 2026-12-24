package pg

import (
	"context"
	pgrag "github.com/luannt2002/eais/internal/store/pg/knowledge"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
)

type rlsHistoryRow struct {
	seq            int
	tenant         contracts.TenantID
	principalID    string
	conversationID string
	turn           models.Turn
}

type fakeRLSHistoryBackend struct {
	mu   sync.Mutex
	rows []rlsHistoryRow
}

func (f *fakeRLSHistoryBackend) AppendTurn(_ context.Context, tenant contracts.TenantID, principalID, conversationID, question, answer string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rows = append(f.rows, rlsHistoryRow{
		seq:            len(f.rows) + 1,
		tenant:         tenant,
		principalID:    principalID,
		conversationID: conversationID,
		turn:           models.Turn{Question: question, Answer: answer},
	})
	return nil
}

func (f *fakeRLSHistoryBackend) RecentTurns(_ context.Context, tenant contracts.TenantID, principalID, conversationID string, n int) ([]models.Turn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var matched []models.Turn
	for i := len(f.rows) - 1; i >= 0 && len(matched) < n; i-- {
		r := f.rows[i]
		if r.tenant == tenant && r.principalID == principalID && r.conversationID == conversationID {
			matched = append(matched, r.turn)
		}
	}
	slices.Reverse(matched)
	return matched, nil
}

func TestPGConversationHistoryValidation(t *testing.T) {
	if _, err := NewPGConversationHistory(nil); err == nil {
		t.Fatal("expected error for nil store")
	}
	if _, err := NewPGConversationHistory(&Store{}); err == nil {
		t.Fatal("expected error for uninitialized pool")
	}

	h := pgrag.NewPGConversationHistoryWithBackend(&fakeRLSHistoryBackend{}, 10)
	ctx := context.Background()
	cases := []struct {
		name           string
		tenant         contracts.TenantID
		principalID    string
		conversationID string
	}{
		{"missing tenant", "", "u-1", "c-1"},
		{"missing principal", "t-a", "", "c-1"},
		{"missing conversation", "t-a", "u-1", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := h.Append(ctx, tc.tenant, tc.principalID, tc.conversationID, models.Turn{Question: "q", Answer: "a"}); err == nil {
				t.Errorf("Append(%s): expected validation error", tc.name)
			}
			if _, err := h.Recent(ctx, tc.tenant, tc.principalID, tc.conversationID, 3); err == nil {
				t.Errorf("Recent(%s): expected validation error", tc.name)
			}
		})
	}
	if got, err := h.Recent(ctx, "t-a", "u-1", "c-1", 0); err != nil || len(got) != 0 {
		t.Fatalf("Recent(n=0) = %v, %v; want nil, nil", got, err)
	}
}

func TestPGConversationHistoryAppendRecentOrderAndTenantIsolation(t *testing.T) {
	h := pgrag.NewPGConversationHistoryWithBackend(&fakeRLSHistoryBackend{}, 12)
	ctx := context.Background()

	seed := []struct {
		tenant contracts.TenantID
		user   string
		conv   string
		turn   models.Turn
	}{
		{"tenant-a", "u-1", "conv-1", models.Turn{Question: "Q1", Answer: "A1"}},
		{"tenant-b", "u-1", "conv-1", models.Turn{Question: "B-secret", Answer: "B-ans"}},
		{"tenant-a", "u-2", "conv-1", models.Turn{Question: "U2-q", Answer: "U2-a"}},
		{"tenant-a", "u-1", "conv-1", models.Turn{Question: "Q2", Answer: "A2"}},
		{"tenant-a", "u-1", "conv-1", models.Turn{Question: "Q3", Answer: "A3"}},
		{"tenant-a", "u-1", "conv-1", models.Turn{Question: "0123456789ABCDEF", Answer: "A4"}},
	}
	for _, s := range seed {
		if err := h.Append(ctx, s.tenant, s.user, s.conv, s.turn); err != nil {
			t.Fatalf("Append(%s/%s/%s): %v", s.tenant, s.user, s.conv, err)
		}
	}

	tests := []struct {
		name   string
		tenant contracts.TenantID
		user   string
		conv   string
		limit  int
		want   []models.Turn
	}{
		{
			name:   "recent 2 preserves chronological order and clips runes",
			tenant: "tenant-a",
			user:   "u-1",
			conv:   "conv-1",
			limit:  2,
			want: []models.Turn{
				{Question: "Q3", Answer: "A3"},
				{Question: "0123456789AB", Answer: "A4"},
			},
		},
		{
			name:   "tenant-b isolated from tenant-a with same principal and conversation",
			tenant: "tenant-b",
			user:   "u-1",
			conv:   "conv-1",
			limit:  5,
			want: []models.Turn{
				{Question: "B-secret", Answer: "B-ans"},
			},
		},
		{
			name:   "principal u-2 isolated within same tenant and conversation",
			tenant: "tenant-a",
			user:   "u-2",
			conv:   "conv-1",
			limit:  5,
			want: []models.Turn{
				{Question: "U2-q", Answer: "U2-a"},
			},
		},
		{
			name:   "unknown tenant sees empty history",
			tenant: "tenant-c",
			user:   "u-1",
			conv:   "conv-1",
			limit:  5,
			want:   nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := h.Recent(ctx, tc.tenant, tc.user, tc.conv, tc.limit)
			if err != nil {
				t.Fatalf("Recent: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestMigration0021ConversationHistoryRLSSchemaContract(t *testing.T) {
	path := filepath.Join("..", "..", "..", "db", "migrations", "0001_schema.sql")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sql := string(raw)
	required := []string{
		"CREATE TABLE IF NOT EXISTS eais_conversation_history",
		"CREATE INDEX IF NOT EXISTS idx_eais_conversation_history_recent",
		"ALTER TABLE eais_conversation_history ENABLE ROW LEVEL SECURITY",
		"ALTER TABLE eais_conversation_history FORCE ROW LEVEL SECURITY",
		"current_setting('eais.tenant_id'::text, true)",
		"ON TABLE eais_conversation_history TO eais_app",
	}
	for _, needle := range required {
		if !strings.Contains(sql, needle) {
			t.Errorf("migration 0021 missing required clause %q", needle)
		}
	}
}

func TestMigration0021ConversationHistoryRLSLivePG(t *testing.T) {
	admin, app := EnvDSN()
	if admin == "" || app == "" {
		t.Skip("chưa có EAIS_PG_ADMIN_DSN / EAIS_PG_DSN — xem deploy/docker-compose.yml")
	}
	ctx := context.Background()
	if err := Migrate(ctx, admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st, err := Open(ctx, app)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()
	pgHist, err := NewPGConversationHistory(st)
	if err != nil {
		t.Fatalf("NewPGConversationHistory: %v", err)
	}
	tA, tB := contracts.TenantID("hist-rls-a"), contracts.TenantID("hist-rls-b")
	if err := pgHist.Append(ctx, tA, "u-1", "c-rls", models.Turn{Question: "hello-a", Answer: "world-a"}); err != nil {
		t.Fatalf("append tenant A: %v", err)
	}
	if err := pgHist.Append(ctx, tB, "u-1", "c-rls", models.Turn{Question: "hello-b", Answer: "world-b"}); err != nil {
		t.Fatalf("append tenant B: %v", err)
	}
	gotA, err := pgHist.Recent(ctx, tA, "u-1", "c-rls", 1)
	if err != nil || len(gotA) != 1 || gotA[0].Question != "hello-a" {
		t.Fatalf("tenant A RLS recent = %+v, %v", gotA, err)
	}
	gotB, err := pgHist.Recent(ctx, tB, "u-1", "c-rls", 1)
	if err != nil || len(gotB) != 1 || gotB[0].Question != "hello-b" {
		t.Fatalf("tenant B RLS recent = %+v, %v", gotB, err)
	}
}
