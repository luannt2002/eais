package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func TestRoomContextFoldsEvictedCustomerStatementsIntoSummary(t *testing.T) {
	rc := newRoomContextStore(32, 10)
	room := "t1:web:user:r1"
	now := time.Now()
	for i := 1; i <= 12; i++ {
		rc.AppendTurn("t1", room, fmt.Sprintf("Khách nói điều số %02d về nhu cầu", i), fmt.Sprintf("Bot trả lời giá %d000đ", i), "tr", now.Add(time.Duration(i)*time.Second))
	}
	snap := rc.Snapshot("t1", room)
	if snap.Summary == "" || snap.SummarizedMessages == 0 {
		t.Fatalf("expected persisted summary after overflow, got %+v", snap)
	}
	if !strings.Contains(snap.Summary, "số 01") {
		t.Fatalf("expected earliest customer statement in summary, got %q", snap.Summary)
	}
	if strings.Contains(snap.Summary, "000đ") {
		t.Fatalf("bot answers must never enter the summary, got %q", snap.Summary)
	}
	if len(snap.Messages) > 10 {
		t.Fatalf("window must stay bounded, got %d", len(snap.Messages))
	}
	if snap.Messages[0].Role != "user" {
		t.Fatalf("window must start at a customer message, got %+v", snap.Messages[0])
	}
	turns, err := rc.Recent(context.Background(), "t1", "", room, 20)
	if err != nil || len(turns) == 0 || turns[len(turns)-1].Question != "Khách nói điều số 12 về nhu cầu" {
		t.Fatalf("unexpected recent turns: %+v err=%v", turns, err)
	}
	cleared := rc.Reset("t1", room, now.Add(time.Hour))
	if cleared.Summary != "" || cleared.SummarizedMessages != 0 {
		t.Fatalf("reset must clear summary, got %+v", cleared)
	}
}

func TestRoomContextCompactNowFoldsOlderMessages(t *testing.T) {
	rc := newRoomContextStore(32, 40)
	room := "t1:web:user:r2"
	now := time.Now()
	for i := 1; i <= 8; i++ {
		rc.AppendTurn("t1", room, fmt.Sprintf("Yêu cầu riêng số %d của khách", i), "ok", "tr", now.Add(time.Duration(i)*time.Second))
	}
	if rc.Snapshot("t1", room).Summary != "" {
		t.Fatal("no summary expected before overflow")
	}
	snap := rc.Compact("t1", room, 6, now.Add(time.Minute))
	if snap.Summary == "" || len(snap.Messages) > 6 {
		t.Fatalf("expected compaction down to 6 messages with summary, got %+v", snap)
	}
	if !strings.Contains(snap.Summary, "số 1 ") {
		t.Fatalf("expected first statement summarized, got %q", snap.Summary)
	}
}

func TestRoomSummarizeEndpointRequiresRoomAccess(t *testing.T) {
	s := &server{}
	s.roomContext = newRoomContextStore(8, 40)
	s.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	pr := contracts.Principal{ID: "u1", TenantID: "t1", Kind: contracts.PrincipalUser}
	req := httptest.NewRequest(http.MethodPost, "/v1/rooms/t1:web:user:other/summarize", nil)
	req.SetPathValue("room_id", "t1:web:user:other")
	rec := httptest.NewRecorder()
	s.roomSummarize(rec, req, pr)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for another user's room, got %d", rec.Code)
	}
	own := "t1:web:user:u1"
	for i := 1; i <= 6; i++ {
		s.roomContext.AppendTurn("t1", own, fmt.Sprintf("Điều khách cần số %d ạ", i), "ok", "tr", time.Now())
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/rooms/"+own+"/summarize", nil)
	req.SetPathValue("room_id", own)
	rec = httptest.NewRecorder()
	s.roomSummarize(rec, req, pr)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "summary") {
		t.Fatalf("expected summarized snapshot, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRoomSummaryPGLifecycle(t *testing.T) {
	st, _ := openPG(t)
	tn := contracts.TenantID(uniqTenant("room-summary"))
	room := string(tn) + ":web:user:u1"
	ctx := context.Background()
	for i := 1; i <= 12; i++ {
		q := fmt.Sprintf("Khách cần điều số %02d cho gia đình", i)
		if err := st.AppendRoomTurn(ctx, tn, room, q, "Bot đáp", "tr", 10); err != nil {
			t.Fatal(err)
		}
	}
	row, err := st.GetRoomContext(ctx, tn, room, 10)
	if err != nil {
		t.Fatal(err)
	}
	if row.Summary == "" || row.SummarizedMessages == 0 || row.SummaryUpdatedAt == "" || len(row.Messages) > 10 {
		t.Fatalf("expected bounded window with persisted summary, got %+v", row)
	}
	if !strings.Contains(row.Summary, "số 01") || strings.Contains(row.Summary, "Bot đáp") {
		t.Fatalf("summary must keep customer statements only, got %q", row.Summary)
	}
	before := row.SummarizedMessages
	row, err = st.CompactRoomContext(ctx, tn, room, 4, 10)
	if err != nil || len(row.Messages) > 4 || row.SummarizedMessages <= before {
		t.Fatalf("expected forced compaction, got %+v err=%v", row, err)
	}
	if n, err := st.PruneIdleRoomContexts(ctx, tn, time.Hour); err != nil || n != 0 {
		t.Fatalf("active room must not be pruned, got n=%d err=%v", n, err)
	}
	row, err = st.ResetRoomContext(ctx, tn, room, 10)
	if err != nil || row.Summary != "" || row.SummarizedMessages != 0 {
		t.Fatalf("reset must clear summary, got %+v err=%v", row, err)
	}
}
