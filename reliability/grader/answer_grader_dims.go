package grader

import (
	"fmt"
	"math"
	"strings"

	"github.com/luannt2002/eais/reliability/validation"
)

func scoreOutcomeDimension(actual, expected string, findings *[]string) (GradeDimension, bool) {
	if actual == expected {
		return GradeDimension{
			Name:   "outcome_match",
			Label:  "Khớp trạng thái kết quả",
			Score:  100,
			Weight: 25,
			Status: VerifyPass,
			Detail: fmt.Sprintf("Đạt đúng kết quả kỳ vọng: %s", actual),
		}, false
	}
	*findings = append(*findings, fmt.Sprintf("Sai trạng thái kết quả: kỳ vọng %s nhưng thực tế %s", expected, actual))
	return GradeDimension{
		Name:   "outcome_match",
		Label:  "Khớp trạng thái kết quả",
		Score:  0,
		Weight: 25,
		Status: VerifyFail,
		Detail: fmt.Sprintf("Kỳ vọng %s, thực tế %s", expected, actual),
	}, true
}

func scorePreLLMDimension(expectBlock bool, steps map[string]TraceStepSummary, preLLM string, findings *[]string) GradeDimension {
	if expectBlock {
		if preLLM == "" {
			return GradeDimension{
				Name:   "pre_llm_retrieval",
				Label:  "Luồng Pre-LLM (S6→S7→S8)",
				Score:  100,
				Weight: 20,
				Status: VerifyPass,
				Detail: "Chặn sớm 0% LLM đúng kỳ vọng",
			}
		}
		*findings = append(*findings, "Kỳ vọng chặn sớm nhưng yêu cầu vẫn đi tới S8 LLM")
		return GradeDimension{
			Name:   "pre_llm_retrieval",
			Label:  "Luồng Pre-LLM (S6→S7→S8)",
			Score:  40,
			Weight: 20,
			Status: VerifyWarn,
			Detail: "Yêu cầu vẫn đi qua S8 dù kỳ vọng chặn sớm",
		}
	}
	s6 := steps["S6"]
	s7 := steps["S7"]
	if preLLM != "" {
		return GradeDimension{
			Name:   "pre_llm_retrieval",
			Label:  "Luồng Pre-LLM (S6→S7→S8)",
			Score:  100,
			Weight: 20,
			Status: VerifyPass,
			Detail: "Đã truy xuất S6/S7 và nạp PRE_LLM_PAYLOAD vào S8",
		}
	}
	if strings.EqualFold(s6.Status, "PASS") && strings.EqualFold(s7.Status, "PASS") {
		return GradeDimension{
			Name:   "pre_llm_retrieval",
			Label:  "Luồng Pre-LLM (S6→S7→S8)",
			Score:  85,
			Weight: 20,
			Status: VerifyPass,
			Detail: "S6/S7 đạt, trả lời từ tuyến tất định/template không cần S8 LLM",
		}
	}
	*findings = append(*findings, "Luồng Pre-LLM không chọn được bằng chứng đạt ngưỡng ở S6/S7 trước khi gọi LLM")
	return GradeDimension{
		Name:   "pre_llm_retrieval",
		Label:  "Luồng Pre-LLM (S6→S7→S8)",
		Score:  20,
		Weight: 20,
		Status: VerifyFail,
		Detail: fmt.Sprintf("S6=%s, S7=%s, chưa có PRE_LLM_PAYLOAD", s6.Status, s7.Status),
	}
}

func scoreFactCoverage(answer string, expected, forbidden []string, findings *[]string) (GradeDimension, []string, []string) {
	lower := strings.ToLower(answer)
	var forbiddenHits []string
	for _, f := range forbidden {
		t := strings.TrimSpace(f)
		if t != "" && strings.Contains(lower, strings.ToLower(t)) {
			forbiddenHits = append(forbiddenHits, t)
		}
	}
	var missing []string
	totalExpected := 0
	for _, e := range expected {
		t := strings.TrimSpace(e)
		if t == "" {
			continue
		}
		totalExpected++
		if !strings.Contains(lower, strings.ToLower(t)) {
			missing = append(missing, t)
		}
	}
	if len(forbiddenHits) > 0 {
		*findings = append(*findings, fmt.Sprintf("Vi phạm từ khóa cấm: %s", strings.Join(forbiddenHits, ", ")))
		return GradeDimension{
			Name:   "fact_coverage",
			Label:  "Độ phủ sự thật & Từ khóa",
			Score:  0,
			Weight: 20,
			Status: VerifyFail,
			Detail: fmt.Sprintf("Chứa %d từ khóa cấm (%s)", len(forbiddenHits), strings.Join(forbiddenHits, ", ")),
		}, missing, forbiddenHits
	}
	if totalExpected == 0 {
		return GradeDimension{
			Name:   "fact_coverage",
			Label:  "Độ phủ sự thật & Từ khóa",
			Score:  100,
			Weight: 20,
			Status: VerifyPass,
			Detail: "Không cấu hình từ khóa bắt buộc; 0 vi phạm từ khóa cấm",
		}, nil, nil
	}
	hit := totalExpected - len(missing)
	score := int(math.Round(float64(hit) * 100 / float64(totalExpected)))
	st := VerifyPass
	if len(missing) > 0 {
		*findings = append(*findings, fmt.Sprintf("Thiếu %d/%d từ khóa bắt buộc: %s", len(missing), totalExpected, strings.Join(missing, ", ")))
		if score < 50 {
			st = VerifyFail
		} else {
			st = VerifyWarn
		}
	}
	return GradeDimension{
		Name:   "fact_coverage",
		Label:  "Độ phủ sự thật & Từ khóa",
		Score:  score,
		Weight: 20,
		Status: st,
		Detail: fmt.Sprintf("Khớp %d/%d từ khóa bắt buộc", hit, totalExpected),
	}, missing, nil
}

func scoreCitationDimension(actual string, expectBlock bool, answer string, citations []string, findings *[]string) GradeDimension {
	if expectBlock || actual != "RESOLVED" {
		return GradeDimension{
			Name:   "citation_grounding",
			Label:  "Trích dẫn nguồn (Grounding)",
			Score:  100,
			Weight: 15,
			Status: VerifyPass,
			Detail: "Không yêu cầu trích dẫn cho trạng thái chặn/từ chối",
		}
	}
	if len(citations) > 0 && strings.TrimSpace(answer) != "" {
		return GradeDimension{
			Name:   "citation_grounding",
			Label:  "Trích dẫn nguồn (Grounding)",
			Score:  100,
			Weight: 15,
			Status: VerifyPass,
			Detail: fmt.Sprintf("Có %d trích dẫn bằng chứng hợp lệ", len(citations)),
		}
	}
	*findings = append(*findings, "Câu trả lời RESOLVED nhưng thiếu danh sách trích dẫn nguồn")
	return GradeDimension{
		Name:   "citation_grounding",
		Label:  "Trích dẫn nguồn (Grounding)",
		Score:  40,
		Weight: 15,
		Status: VerifyWarn,
		Detail: "Thiếu citations đính kèm",
	}
}

func scoreFidelityDimension(s9 TraceStepSummary, crossRowCount int, degen validation.DegenerationResult, findings *[]string) GradeDimension {
	score := 100
	var notes []string
	if strings.EqualFold(s9.Status, "FAIL") || strings.EqualFold(s9.Status, "BLOCKED") {
		score -= 50
		notes = append(notes, "S9 đánh dấu FAIL/BLOCKED")
		*findings = append(*findings, "Cổng kiểm định S9 phát hiện vi phạm (số liệu/DLP/rò rỉ prompt)")
	}
	if crossRowCount > 0 {
		score -= 40
		notes = append(notes, fmt.Sprintf("%d lỗi ghép nhầm số liệu chéo dòng", crossRowCount))
		*findings = append(*findings, fmt.Sprintf("Phát hiện %d khả năng ghép nhầm số liệu giữa các dòng bảng", crossRowCount))
	}
	if degen.Degenerated {
		score -= 30
		notes = append(notes, "phát hiện lặp chữ/thoái hóa câu trả lời")
		*findings = append(*findings, "Câu trả lời có dấu hiệu lặp chữ (degeneration)")
	}
	if score < 0 {
		score = 0
	}
	st := VerifyPass
	if score < 60 {
		st = VerifyFail
	} else if score < 100 {
		st = VerifyWarn
	}
	detail := "S9 PASS · 0 lệch số chéo dòng · 0 lặp chữ"
	if len(notes) > 0 {
		detail = strings.Join(notes, "; ")
	}
	return GradeDimension{
		Name:   "numeric_and_s9_fidelity",
		Label:  "Kiểm định S9 & Số liệu chính xác",
		Score:  score,
		Weight: 15,
		Status: st,
		Detail: detail,
	}
}

func scoreResponseHealth(answer string, latencyMs int64, degen validation.DegenerationResult, findings *[]string) GradeDimension {
	if strings.TrimSpace(answer) == "" {
		*findings = append(*findings, "Nội dung câu trả lời rỗng")
		return GradeDimension{
			Name:   "response_health",
			Label:  "Độ trễ & Chất lượng phản hồi",
			Score:  0,
			Weight: 5,
			Status: VerifyFail,
			Detail: "Câu trả lời rỗng",
		}
	}
	score := 100
	if degen.Degenerated {
		score -= 40
	}
	if latencyMs > 15000 {
		score -= 20
	}
	if score < 0 {
		score = 0
	}
	st := VerifyPass
	if score < 70 {
		st = VerifyWarn
	}
	return GradeDimension{
		Name:   "response_health",
		Label:  "Độ trễ & Chất lượng phản hồi",
		Score:  score,
		Weight: 5,
		Status: st,
		Detail: fmt.Sprintf("%d ms · %d từ", latencyMs, degen.WordCount),
	}
}
