package chatbridge

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
)

const khongCo = "Chưa có tài liệu nào trong kho trả lời được câu này."

func eaisWith(answer, outcome, route string, pass bool) func(int, http.ResponseWriter, *http.Request) {
	return func(n int, w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"answer": answer, "trace_id": fmt.Sprintf("tr-%d", n), "outcome": outcome, "route": route,
			"verdict": map[string]any{"pass": pass}})
	}
}

func cauLai(t *testing.T, ea, model func(int, http.ResponseWriter, *http.Request), env map[string]string) (*tenv, *recorder) {
	t.Helper()
	r := newRecorder(t, ea)
	vars := map[string]string{"EAIS_ROOMS": "2", "EAIS_URL": r.srv.URL}
	for k, v := range env {
		vars[k] = v
	}
	return newEnv(t, model, statuses(), vars), r
}

func (e *tenv) hoi(room, reqID, q string) []callbackBody {
	e.t.Helper()
	before := e.chat.hits()
	if c := e.post(e.body(map[string]any{"conversation_id": room, "request_id": reqID, "question": q})); c != http.StatusAccepted {
		e.t.Fatalf("phòng %s: webhook %d", room, c)
	}
	e.b.wg.Wait()
	var out []callbackBody
	for i := before; i < e.chat.hits(); i++ {
		out = append(out, e.callbackN(i))
	}
	return out
}

func TestEAISFailClosedNeverCallsFallbackLLM(t *testing.T) {
	rows := []struct {
		name      string
		question  string
		ea        func(int, http.ResponseWriter, *http.Request)
		wantReply string
	}{
		{"INSUFFICIENT_EVIDENCE stays EAIS", "hỏi ngoài kho", eaisWith(khongCo, "INSUFFICIENT_EVIDENCE", "RAG", true), khongCo},
		{"OUT_OF_SCOPE stays EAIS", "hỏi ngoài phạm vi", eaisWith("Ngoài phạm vi.", "OUT_OF_SCOPE", "REJECT", true), "Ngoài phạm vi."},
		{"RESOLVED returns EAIS", "giá dịch vụ", eaisWith("Theo bảng giá: 100k.", "RESOLVED", "RAG", true), "Theo bảng giá: 100k."},
		{"PERMISSION_DENIED stays EAIS", "xem lương", eaisWith("Không đủ quyền.", "PERMISSION_DENIED", "RAG", true), "Không đủ quyền."},
		{"S9 fail stays EAIS", "số liệu lỗi", eaisWith(khongCo, "INSUFFICIENT_EVIDENCE", "RAG", false), khongCo},
		{"EAIS 500 returns busyAnswer", "hỏi khi EAIS lỗi", statuses(500), busyAnswer},
		{"Oversized question returns tooLongAnswer", strings.Repeat("a", eaisMaxQuestion+1), eaisWith("đáp kho", "RESOLVED", "RAG", true), tooLongAnswer},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			e, _ := cauLai(t, r.ea, chatOK("đáp model ngoài hệ"), nil)
			cbs := e.hoi("2", "r-1", r.question)
			if e.up.hits() != 0 {
				t.Fatalf("single-brain violation: external LLM called %d times on EAIS room", e.up.hits())
			}
			if len(cbs) != 1 || cbs[0].text() != r.wantReply {
				t.Fatalf("reply = %+v, want %q", cbs, r.wantReply)
			}
		})
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := "http://" + ln.Addr().String()
	ln.Close()
	e := newEnv(t, chatOK("đáp model ngoài hệ"), statuses(), map[string]string{"EAIS_ROOMS": "2", "EAIS_URL": dead})
	cbs := e.hoi("2", "r-dead", "hỏi khi EAIS chết")
	if e.up.hits() != 0 || len(cbs) != 1 || cbs[0].text() != busyAnswer {
		t.Fatalf("EAIS unreachable must fail-closed: llm=%d cbs=%+v", e.up.hits(), cbs)
	}
}

func TestEAISFallbackLLMConfigRejected(t *testing.T) {
	base := func() map[string]string {
		return map[string]string{
			"KEY": "k", "CALLBACK_HOSTS": "c.example:443", "LLM_BASE_URL": "http://llm.example", "LLM_MODEL": "m",
			"EAIS_ROOMS": "2", "EAIS_URL": "http://eais.example", "EAIS_TOKEN": "t",
		}
	}
	load := func(vars map[string]string) (config, error) {
		return loadConfig(func(k string) string { return vars[strings.TrimPrefix(k, envPrefix)] })
	}
	if _, err := load(base()); err != nil {
		t.Fatalf("default config without EAIS_FALLBACK_LLM should pass: %v", err)
	}
	v0 := base()
	v0["EAIS_FALLBACK_LLM"] = "0"
	if _, err := load(v0); err != nil {
		t.Fatalf("EAIS_FALLBACK_LLM=0 should pass: %v", err)
	}
	for _, bad := range []string{"1", "true", "yes"} {
		v := base()
		v["EAIS_FALLBACK_LLM"] = bad
		if _, err := load(v); err == nil || !strings.Contains(err.Error(), "EAIS_FALLBACK_LLM") {
			t.Errorf("EAIS_FALLBACK_LLM=%q must be rejected fail-closed, got err=%v", bad, err)
		}
	}
}

func TestEAISRoomIsolationFromLLMRoom(t *testing.T) {
	e, ea := cauLai(t, eaisWith(khongCo, "INSUFFICIENT_EVIDENCE", "RAG", true), chatOK("đáp model"), nil)
	cbsEAIS := e.hoi("2", "r-1", "hỏi phòng EAIS")
	if ea.hits() != 1 || e.up.hits() != 0 || len(cbsEAIS) != 1 || cbsEAIS[0].text() != khongCo {
		t.Fatalf("EAIS room must stay fail-closed: ea=%d llm=%d cbs=%+v", ea.hits(), e.up.hits(), cbsEAIS)
	}
	cbsLLM := e.hoi("9", "r-2", "hỏi phòng thường")
	if ea.hits() != 1 || e.up.hits() != 1 || len(cbsLLM) != 1 || cbsLLM[0].text() != "đáp model" {
		t.Fatalf("non-EAIS room must still work: ea=%d llm=%d cbs=%+v", ea.hits(), e.up.hits(), cbsLLM)
	}
}
