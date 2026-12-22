package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/brief"
)

type briefCapableStore struct {
	*memStore
	b *brief.Store
}

func (s briefCapableStore) BriefStore() brief.Persistence { return s.b }

func newBriefEnv(t *testing.T) *env {
	t.Helper()
	t.Setenv("EAIS_ENABLE_WORKING_BRIEF", "true")
	t.Setenv("EAIS_CONFIRM_TOKEN_SECRET", strings.Repeat("k", 40))
	return newEnv(t, briefCapableStore{newMemStore(), brief.NewStore()})
}

func (e *env) req(method, path, token string, body any) reply {
	e.t.Helper()
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	return e.do(method, path, token, "application/json", b)
}

func TestBriefAPIDisabledByDefault(t *testing.T) {
	e := newEnv(t, newMemStore())
	if r := e.req(http.MethodGet, "/v1/brief", tokDirector, nil); r.status != http.StatusNotFound {
		t.Fatalf("flag tắt phải 404, got %d %s", r.status, r.body)
	}
	if r := e.req(http.MethodPost, "/v1/confirm/issue", tokDirector, map[string]any{"action": "a"}); r.status != http.StatusNotFound {
		t.Fatalf("confirm tắt phải 404, got %d", r.status)
	}
}

func TestBriefPipelineAndAPIEndToEnd(t *testing.T) {
	e := newBriefEnv(t)
	if r := e.ask(tokDirector, "ngân sách 10 triệu"); r.status != http.StatusOK {
		t.Fatalf("ask: %d %s", r.status, r.body)
	}
	type view struct {
		Slots []struct{ Key, Value, Status string } `json:"slots"`
	}
	v := decodeAs[view](t, e.req(http.MethodGet, "/v1/brief", tokDirector, nil))
	if len(v.Slots) != 1 || v.Slots[0].Key != "amount_vnd" || v.Slots[0].Value != "10000000" {
		t.Fatalf("pipeline phải ghi brief: %+v", v)
	}
	other := decodeAs[view](t, e.req(http.MethodGet, "/v1/brief", tokAccountant, nil))
	if len(other.Slots) != 0 {
		t.Fatalf("người dùng khác cùng tenant không được thấy brief: %+v", other)
	}

	r := e.ask(tokDirector, "ngân sách 12 triệu")
	resp := decodeAs[contracts.AskResponse](t, r)
	if resp.Outcome != contracts.OutcomeClarificationRequired || resp.Route != contracts.RouteClarification || !strings.Contains(resp.Answer, "12000000") {
		t.Fatalf("conflict phải hỏi lại đúng 1 câu: %+v", resp)
	}
	if res := e.req(http.MethodPost, "/v1/brief/conflicts/amount_vnd/resolve", tokDirector, map[string]bool{"use_new": true}); res.status != http.StatusNoContent {
		t.Fatalf("resolve: %d %s", res.status, res.body)
	}
	v = decodeAs[view](t, e.req(http.MethodGet, "/v1/brief", tokDirector, nil))
	if v.Slots[0].Value != "12000000" {
		t.Fatalf("resolve use_new phải ghi giá trị mới: %+v", v)
	}
	if res := e.req(http.MethodPost, "/v1/brief/conflicts/amount_vnd/resolve", tokDirector, map[string]bool{"use_new": true}); res.status != http.StatusNotFound {
		t.Fatalf("resolve lần hai phải 404, got %d", res.status)
	}
}

func TestBriefAPIPatchDeleteResetAndPII(t *testing.T) {
	e := newBriefEnv(t)
	if r := e.req(http.MethodPatch, "/v1/brief", tokDirector, map[string]any{"key": "region", "value": "Bình Thạnh"}); r.status != http.StatusOK {
		t.Fatalf("patch: %d %s", r.status, r.body)
	}
	if r := e.req(http.MethodPatch, "/v1/brief", tokDirector, map[string]any{"key": "contact", "value": "liên hệ 0901234567 hoặc a@b.com"}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("PII phải 422, got %d %s", r.status, r.body)
	}
	if r := e.req(http.MethodPatch, "/v1/brief", tokDirector, map[string]any{"key": "", "value": "x"}); r.status != http.StatusBadRequest {
		t.Fatalf("thiếu key phải 400, got %d", r.status)
	}
	if r := e.req(http.MethodPatch, "/v1/brief", tokDirector, map[string]any{"key": "k", "value": "v", "ttl_seconds": -5}); r.status != http.StatusBadRequest {
		t.Fatalf("ttl âm phải 400, got %d", r.status)
	}
	if r := e.req(http.MethodDelete, "/v1/brief/region", tokDirector, nil); r.status != http.StatusNoContent {
		t.Fatalf("delete key: %d", r.status)
	}
	e.req(http.MethodPatch, "/v1/brief", tokDirector, map[string]any{"key": "region", "value": "Phú Nhuận"})
	if r := e.req(http.MethodDelete, "/v1/brief", tokDirector, nil); r.status != http.StatusNoContent {
		t.Fatalf("reset: %d", r.status)
	}
	var v struct {
		Slots []any `json:"slots"`
	}
	json.Unmarshal(e.req(http.MethodGet, "/v1/brief", tokDirector, nil).body, &v)
	if len(v.Slots) != 0 {
		t.Fatal("reset phải xóa sạch")
	}
	if r := e.req(http.MethodGet, "/v1/brief", "", nil); r.status != http.StatusUnauthorized {
		t.Fatalf("không token phải 401, got %d", r.status)
	}
	if r := e.req(http.MethodGet, "/v1/brief", tokDirectorB, nil); r.status == http.StatusOK {
		t.Fatalf("tenant chưa nạp không được truy cập: %d", r.status)
	}
}

func TestConfirmTokenHTTPFlow(t *testing.T) {
	e := newBriefEnv(t)
	params := map[string]any{"listing": "L1", "slot": "09:00"}
	issue := e.req(http.MethodPost, "/v1/confirm/issue", tokDirector, map[string]any{"action": "book", "params": params})
	if issue.status != http.StatusOK {
		t.Fatalf("issue: %d %s", issue.status, issue.body)
	}
	tok := decodeAs[struct{ Token string }](t, issue).Token
	redeem := func(token, user string, p map[string]any) int {
		return e.req(http.MethodPost, "/v1/confirm/redeem", user, map[string]any{"token": token, "action": "book", "params": p}).status
	}
	if st := redeem(tok, tokDirector, map[string]any{"listing": "L1", "slot": "15:00"}); st != http.StatusConflict {
		t.Fatalf("sửa tham số phải 409, got %d", st)
	}
	if st := redeem(tok, tokDirector, params); st != http.StatusNotFound {
		t.Fatalf("token đã bị hủy phải 404, got %d", st)
	}
	tok2 := decodeAs[struct{ Token string }](t, e.req(http.MethodPost, "/v1/confirm/issue", tokDirector, map[string]any{"action": "book", "params": params})).Token
	if st := redeem(tok2, tokAccountant, params); st == http.StatusOK {
		t.Fatal("người khác không được dùng token")
	}
	tok3 := decodeAs[struct{ Token string }](t, e.req(http.MethodPost, "/v1/confirm/issue", tokDirector, map[string]any{"action": "book", "params": params})).Token
	if st := redeem(tok3, tokDirector, params); st != http.StatusOK {
		t.Fatalf("redeem hợp lệ phải 200, got %d", st)
	}
	if st := redeem(tok3, tokDirector, params); st != http.StatusNotFound {
		t.Fatalf("replay phải 404, got %d", st)
	}
	if st := redeem("rác", tokDirector, params); st != http.StatusBadRequest {
		t.Fatalf("token rác phải 400, got %d", st)
	}
}

func g3BriefSlotCount(t *testing.T, e *env) int {
	t.Helper()
	r := e.req(http.MethodGet, "/v1/brief", tokDirector, nil)
	if r.status != http.StatusOK {
		t.Fatalf("get brief: %d %s", r.status, r.body)
	}
	return len(decodeAs[struct {
		Slots []json.RawMessage `json:"slots"`
	}](t, r).Slots)
}

func TestStudyCase_PhoneOrCCCDInBriefKeyOrValue_Returns422(t *testing.T) {
	pii := []string{
		"0912345678", "0912.345.678", "0912 345 678", "0912-345-678",
		"+84 912 345 678", "+84912345678", "84912345678",
		"012345678901", "079203001234", "gọi 0912345678 nhé",
	}
	for _, p := range pii {
		for _, where := range []string{"value", "key"} {
			t.Run(where+"/"+p, func(t *testing.T) {
				e := newBriefEnv(t)
				body := map[string]any{"key": "contact", "value": "ok"}
				body[where] = p
				r := e.req(http.MethodPatch, "/v1/brief", tokDirector, body)
				if r.status != http.StatusUnprocessableEntity {
					t.Fatalf("status %d body %s", r.status, r.body)
				}
				if !strings.Contains(string(r.body), `"rejected_pii"`) {
					t.Fatalf("body must carry rejected_pii outcome: %s", r.body)
				}
				for _, bad := range []string{p, "912345678", "012345678901", "079203001234"} {
					if strings.Contains(string(r.body), bad) {
						t.Fatalf("response echoes PII %q: %s", bad, r.body)
					}
				}
				if n := g3BriefSlotCount(t, e); n != 0 {
					t.Fatalf("PII leaked into brief: %d slots", n)
				}
			})
		}
	}
}

type g3BriefView struct {
	Slots []struct {
		Key, Value, Status string
	} `json:"slots"`
	LastResultRefs []string `json:"last_result_refs"`
}

type g3ConflictView struct {
	Conflicts []struct {
		Key      string `json:"key"`
		OldValue string `json:"old_value"`
		NewValue string `json:"new_value"`
	} `json:"conflicts"`
}

func TestStudyCase_FourTurnBudgetFlow_500to700ThenKeepOld(t *testing.T) {
	t.Setenv("EAIS_ENABLE_WORKING_BRIEF", "true")
	t.Setenv("EAIS_CONFIRM_TOKEN_SECRET", strings.Repeat("k", 40))
	bs := brief.NewStore()
	e := newEnv(t, briefCapableStore{newMemStore(), bs})
	refs := []string{"L1", "L2", "L3"}
	view := func() (g3BriefView, g3ConflictView) {
		r := e.req(http.MethodGet, "/v1/brief", tokDirector, nil)
		if r.status != http.StatusOK {
			t.Fatalf("get brief: %d %s", r.status, r.body)
		}
		return decodeAs[g3BriefView](t, r), decodeAs[g3ConflictView](t, r)
	}
	amount := func(v g3BriefView) string {
		for _, s := range v.Slots {
			if s.Key == "amount_vnd" {
				return s.Value
			}
		}
		return ""
	}

	if r := e.ask(tokDirector, "dưới 500 triệu"); r.status != http.StatusOK {
		t.Fatalf("turn1: %d %s", r.status, r.body)
	}
	v, c := view()
	if amount(v) != "500000000" || len(c.Conflicts) != 0 {
		t.Fatalf("turn1 state: %+v %+v", v, c)
	}

	key := brief.Key{Tenant: string(e.tenantA), User: "u-director"}
	if err := bs.Update(context.Background(), key, func(b *brief.Brief) error { b.SetResultRefs(refs); return nil }); err != nil {
		t.Fatal(err)
	}
	if r := e.ask(tokDirector, "cái thứ 2"); r.status != http.StatusOK {
		t.Fatalf("turn2: %d %s", r.status, r.body)
	}
	v, c = view()
	if amount(v) != "500000000" || len(c.Conflicts) != 0 || strings.Join(v.LastResultRefs, ",") != "L1,L2,L3" {
		t.Fatalf("turn2 must not change budget or refs: %+v %+v", v, c)
	}

	r := e.ask(tokDirector, "nâng lên 700 triệu")
	resp := decodeAs[contracts.AskResponse](t, r)
	if r.status != http.StatusOK || resp.Outcome != contracts.OutcomeClarificationRequired || resp.Route != contracts.RouteClarification {
		t.Fatalf("turn3 must ask to resolve conflict: %d %s", r.status, r.body)
	}
	if !strings.Contains(resp.Answer, "500000000") || !strings.Contains(resp.Answer, "700000000") {
		t.Fatalf("turn3 question must name both values: %q", resp.Answer)
	}
	v, c = view()
	if amount(v) != "500000000" {
		t.Fatalf("turn3 silent overwrite: %+v", v)
	}
	if len(c.Conflicts) != 1 || c.Conflicts[0].OldValue != "500000000" || c.Conflicts[0].NewValue != "700000000" {
		t.Fatalf("turn3 conflict: %+v", c)
	}

	if r := e.ask(tokDirector, "à thôi giữ mức cũ"); r.status != http.StatusOK {
		t.Fatalf("turn4: %d %s", r.status, r.body)
	}
	v, c = view()
	if amount(v) != "500000000" {
		t.Fatalf("turn4 must keep old budget: %+v", v)
	}
	if len(c.Conflicts) != 0 {
		t.Fatalf("turn4 keep-old must clear the pending conflict, got %+v", c)
	}
}
