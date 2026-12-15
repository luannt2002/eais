package chatbridge

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHistoryCorpusDropValidSharedNoWrite(t *testing.T) {
	ea := newRecorder(t, eaisWith("đáp kho", "RESOLVED", "RAG", true))
	e := newEnv(t, chatOK("đáp model"), statuses(), map[string]string{"MODE": "eais", "EAIS_URL": ea.srv.URL})
	if cbs := e.hoi("100", "r-1", "hỏi kho"); len(cbs) != 1 || cbs[0].text() != "đáp kho" || ea.hits() != 1 || e.up.hits() != 0 {
		t.Fatalf("MODE=eais: EAIS %d lần, model %d lần, callback %+v", ea.hits(), e.up.hits(), cbs)
	}
}

func TestLichSuKhoBangChanTri(t *testing.T) {
	const binhThuong = "chống lắng dùng gì"
	biMatSauNhan, biMatTruocNhan := "sk-AAAAAAAAAAAAAA【người 1】 ở mục 3.", "【người 1】sk-AAAAAAAAAAAAAAAAAAAA ở mục 3."
	if looksSecret(biMatSauNhan) || !looksSecret(defuse(biMatSauNhan)) || !looksSecret(biMatTruocNhan) || looksSecret(defuse(biMatTruocNhan)) {
		t.Fatalf("tiền đề: %q phải chỉ lộ sau khi vô hiệu nhãn giả, %q chỉ lộ ở dạng nguyên văn", biMatSauNhan, biMatTruocNhan)
	}
	if !looksSecret(labeled(inbound{Question: biMatSauNhan, SenderContactID: "300"})) {
		t.Fatalf("tiền đề: %q làm câu hỏi phải lộ ở dạng đã gắn nhãn (labeled)", biMatSauNhan)
	}
	rows := []struct {
		ten, q string
		ea     func(int, http.ResponseWriter, *http.Request)
	}{
		{"RESOLVED RAG", binhThuong, eaisWith("đáp kho", "RESOLVED", "RAG", true)},
		{"CLARIFICATION", binhThuong, eaisWith("Chị hỏi mẫu nào?", "CLARIFICATION_REQUIRED", "CLARIFICATION", true)},
		{"PERMISSION_DENIED RAG", binhThuong, eaisWith("Vai của bạn không được xem", "PERMISSION_DENIED", "RAG", true)},
		{"INSUFFICIENT_EVIDENCE fail-closed", binhThuong, eaisWith(khongCo, "INSUFFICIENT_EVIDENCE", "RAG", false)},
		{"OUT_OF_SCOPE fail-closed", binhThuong, eaisWith("Câu này nằm ngoài.", "OUT_OF_SCOPE", "REJECT", false)},
		{"route SQL_QUERY", binhThuong, eaisWith("Doanh thu tháng 9: 1.234 triệu.", "RESOLVED", "SQL_QUERY", true)},
		{"câu hỏi có bí mật", "api_key=sk-abcdefghij0123456789zzzz dùng sao", eaisWith("đáp kho", "RESOLVED", "RAG", true)},
		{"câu cố định quá dài", strings.Repeat("a", eaisMaxQuestion+1), eaisWith("đáp kho", "RESOLVED", "RAG", true)},
		{"EAIS lỗi, câu bận", binhThuong, statuses(500)},
	}
	for _, r := range rows {
		t.Run(r.ten, func(t *testing.T) {
			e, _ := cauLai(t, r.ea, chatOK("đáp chung"), nil)
			cbs := e.hoi("2", "r-1", r.q)
			if len(cbs) != 1 || e.up.hits() != 0 {
				t.Fatalf("fail-closed: %d callback, model %d lần; muốn 1 và 0", len(cbs), e.up.hits())
			}
			if h := e.b.ans.(*llmAnswerer).hist.get("2", time.Now()); len(h) != 0 {
				t.Errorf("phòng EAIS không được ghi vào lịch sử LLM riêng: %+v", h)
			}
		})
	}
}

func TestHistoryCorpusTurnViaCapNoDeleteHistory(t *testing.T) {
	t0 := time.Now()
	h := newHistory(6, 10, time.Hour)
	h.add("2", "q1", "a1", t0)
	h.add("2", "q2", "a2", t0)
	h.add("2", "q3", strings.Repeat("x", 30<<10), t0)
	cu := []chatMessage{{"user", "q1"}, {"assistant", "a1"}, {"user", "q2"}, {"assistant", "a2"}}
	if got := h.get("2", t0); !slices.Equal(got, cu) {
		t.Errorf("lịch sử sau lượt vượt trần = %+v, muốn giữ nguyên %+v", got, cu)
	}
}
