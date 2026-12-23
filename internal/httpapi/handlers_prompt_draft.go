package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/observability/traces"
)

const promptDraftMetaRole = `Bạn là kiến trúc sư viết System Prompt chuẩn Full-Text Prompt Cache (Single Source of Truth) cho nền tảng EAIS.
Hãy đọc kỹ tên Bot, mô tả và nội dung tài liệu THẬT của Bot dưới đây để viết một System Prompt tiếng Việt sẵn sàng chạy Production.

RÀNG BUỘC BẮT BUỘC:
1. Độ dài tối ưu: 700 đến 1.400 ký tự. TUYỆT ĐỐI KHÔNG hardcode danh sách sản phẩm/gói dịch vụ/bảng giá vào System Prompt — toàn bộ dữ liệu đã được nạp nguyên văn trong thẻ <bang_chung> (Single Source of Truth).
2. Cấu trúc 4 phần rõ ràng:
   - Vai trò & giọng điệu (xưng hô tự nhiên, đúng ngành nghề từ tài liệu thật).
   - Cổng nghiệp vụ (CHỈ đọc từ <bang_chung>):
     + Chào hỏi mở đầu / nói chung chung (vd: "hi", "xin chào", "alo", "tư vấn giúp mình"): trả action "clarify", chào lại thân thiện ĐỒNG THỜI tự đọc <bang_chung> để giới thiệu gọn các nhóm dịch vụ/sản phẩm/chuyên mục chính hiện có + 3-4 quick_replies bám đúng tên nhóm thật trong <bang_chung>. Cấm lặp lại clarify 2 lượt liên tiếp.
     + Hỏi tổng quan danh mục ("bên em có những dịch vụ/sản phẩm/tài liệu nào?"): trả action "answer", liệt kê đầy đủ các nhóm chính kèm ví dụ tiêu biểu từ <bang_chung>.
     + Hỏi chi tiết giá / quy định / thông số: trả action "answer", nêu thẳng thông tin (giá lẻ, combo/gói, thông số đi kèm) từ <bang_chung>.
   - Chuyển người (action "handoff"): khi khách để lại SĐT/Zalo, yêu cầu đặt lịch, báo giá đơn lớn/sỉ hoặc vượt thẩm quyền.
   - Kỷ luật số liệu S9 & trung thực: trích nguyên văn con số từ <bang_chung>, tuyệt đối không tự cộng trừ hay bịa thông tin ngoài tài liệu; không có trong <bang_chung> thì trả action "refuse".
3. KHÔNG viết lại các luật bảo mật Tầng 0 (DLP, Prompt Injection, ACL) vì hệ thống EAIS đã khóa cứng bằng code; KHÔNG nhắc tới <danh_muc_tai_lieu> hay RAG/chunk/vector.
4. CHỈ trả về đúng nội dung System Prompt thuần (không bọc markdown code fence, không giải thích thừa).`

func (s *server) agentDraftPrompt(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ask := a.Ask()
	if ask == nil || ask.Deps.Model == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "chưa cấu hình LLM model trên máy chủ", Fault: contracts.FaultCode})
		return
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	aid := strings.ToLower(strings.TrimSpace(r.PathValue("agent_id")))
	if wid == "" || aid == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu workspace_id hoặc agent_id", Fault: contracts.FaultInput})
		return
	}
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền thao tác trên workspace này", Fault: contracts.FaultPolicy})
			return
		}
	}
	agentName := aid
	agentDesc := ""
	agentType := "rag_chatbot"
	if as, okAS := any(s.st).(agentStore); okAS {
		if row, found, err := as.GetAgent(r.Context(), pr.TenantID, wid, aid); err == nil && found {
			agentName = row.Name
			agentDesc = row.Description
			agentType = row.AgentType
		}
	}
	scopedPr := pr
	scopedPr.WorkspaceID = contracts.WorkspaceID(wid)
	scopedCtx := documents.WithAgentID(r.Context(), aid)
	directEv := s.buildBotDirectCorpus(scopedCtx, scopedPr)
	if len(directEv) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{
			Error: "Bot chưa có tài liệu nào ở Bước 2. Hãy tải tài liệu lên trước để AI đọc dữ liệu thật, hoặc dùng nút 'Chèn khung mẫu'.",
			Fault: contracts.FaultInput,
		})
		return
	}
	var briefBuf strings.Builder
	for i, ev := range directEv {
		if i > 0 {
			briefBuf.WriteByte('\n')
		}
		snippet := strings.TrimSpace(ev.Text)
		if r := []rune(snippet); len(r) > 400 {
			snippet = string(r[:400]) + "…"
		}
		fmt.Fprintf(&briefBuf, "- %s: %s", ev.Source.Name, snippet)
	}
	docCount := len(directEv)
	userBrief := fmt.Sprintf(
		"Tên Bot: %s\nLoại Bot: %s\nMô tả: %s\n\nDanh mục tài liệu thật đã nạp (%d tài liệu):\n%s",
		agentName, agentType, agentDesc, docCount, briefBuf.String(),
	)
	draft, err := ask.Deps.Model.Generate(r.Context(), models.Request{
		RawPrompt: true,
		Role:      promptDraftMetaRole,
		Question:  userBrief,
	})
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	cleanPrompt := strings.TrimSpace(draft.Text)
	cleanPrompt = strings.TrimPrefix(cleanPrompt, "```text")
	cleanPrompt = strings.TrimPrefix(cleanPrompt, "```markdown")
	cleanPrompt = strings.TrimPrefix(cleanPrompt, "```")
	cleanPrompt = strings.TrimSuffix(cleanPrompt, "```")
	cleanPrompt = strings.TrimSpace(cleanPrompt)
	writeJSON(w, http.StatusOK, map[string]any{
		"system_prompt":   cleanPrompt,
		"doc_count":       docCount,
		"catalog_preview": briefBuf.String(),
		"model":           draft.Model,
	})
}
