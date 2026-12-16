package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/sqlguard"
)

func TestRoomContextWindowAndResetIsolation(t *testing.T) {
	rc := newRoomContextStore(32, 4)
	now := time.Now()
	rc.AppendTurn("t1", "t1:web:user:r1", "Q1", "A1", "tr1", now)
	rc.AppendTurn("t1", "t1:web:user:r1", "Q2", "A2", "tr2", now.Add(time.Second))
	rc.AppendTurn("t1", "t1:web:user:r1", "Q3", "A3", "tr3", now.Add(2*time.Second))

	snap := rc.Snapshot("t1", "t1:web:user:r1")
	if len(snap.Messages) != 4 || snap.Messages[0].Text != "Q2" || snap.Messages[3].Text != "A3" {
		t.Fatalf("expected 4-msg sliding window [Q2,A2,Q3,A3], got %+v", snap.Messages)
	}
	turns, err := rc.Recent(context.Background(), "t1", "u1", "t1:web:user:r1", 5)
	if err != nil || len(turns) != 2 || turns[1].Question != "Q3" {
		t.Fatalf("unexpected Recent turns: %+v err=%v", turns, err)
	}

	other := rc.Snapshot("t2", "t1:web:user:r1")
	if len(other.Messages) != 0 {
		t.Fatalf("cross-tenant room context leak: %+v", other.Messages)
	}

	afterReset := rc.Reset("t1", "t1:web:user:r1", now.Add(3*time.Second))
	if len(afterReset.Messages) != 0 || afterReset.ResetCount != 1 {
		t.Fatalf("expected clean reset, got %+v", afterReset)
	}
}

func TestRoomContextHTTPEndpoints(t *testing.T) {
	e := newEnv(t, newMemStore())
	tenant := e.srv.app.RT.Meta.Tenant
	e.srv.roomContext.AppendTurn(contracts.TenantID(tenant), "room-demo", "Hello", "Hi", "tr-1", time.Now())
	e.srv.sqlSessions.Save(sqlguard.ScopeKey(tenant, ""), sqlguard.SQLSessionState{SessionID: "room-demo", LastQuestion: "old", TimeText: "30 ngày"})

	getRep := e.do(http.MethodGet, "/v1/rooms/room-demo/context", tokDirector, "", nil)
	if getRep.status != http.StatusOK {
		t.Fatalf("GET context status=%d: %s", getRep.status, string(getRep.body))
	}
	snap := decodeAs[RoomContextSnapshot](t, getRep)
	if len(snap.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %+v", snap)
	}

	delRep := e.do(http.MethodDelete, "/v1/rooms/room-demo/context", tokDirector, "", nil)
	if delRep.status != http.StatusOK {
		t.Fatalf("DELETE context status=%d: %s", delRep.status, string(delRep.body))
	}
	after := decodeAs[RoomContextSnapshot](t, delRep)
	if len(after.Messages) != 0 || after.ResetCount != 1 {
		t.Fatalf("expected reset snapshot, got %+v", after)
	}
	if _, stillExists := e.srv.sqlSessions.Get(sqlguard.ScopeKey(tenant, ""), "room-demo"); stillExists {
		t.Fatal("expected SQL session for room-demo to be cleared on room reset")
	}
}
