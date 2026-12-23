package httpapi

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

type runtimeModelsResponse struct {
	AnswerModel           string `json:"answer_model"`
	AnswerFallbackModel   string `json:"answer_fallback_model"`
	AnswerReasoningEffort string `json:"answer_reasoning_effort"`
	AnswerMaxTokens       int    `json:"answer_max_tokens"`
	RerankProvider        string `json:"rerank_provider"`
	RerankModel           string `json:"rerank_model"`
	EmbedProvider         string `json:"embed_provider"`
	EmbedModel            string `json:"embed_model"`
	EmbedDim              int    `json:"embed_dim"`
	VisionProvider        string `json:"vision_provider"`
	VisionModel           string `json:"vision_model"`
	RewriteProvider       string `json:"rewrite_provider"`
	RewriteModel          string `json:"rewrite_model"`
	VectorBackend         string `json:"vector_backend"`
	WorkingBriefEnabled   bool   `json:"working_brief_enabled"`
}

func envOrEmpty(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func envIntOrZero(key string) int {
	v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func (s *server) runtimeModelsGet(w http.ResponseWriter, _ *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !s.fullAccess(pr) &&
		!a.RT.Policy.Allows(pr, policy.CapAgentsManage) &&
		!a.RT.Policy.Allows(pr, policy.CapWorkspacesManage) &&
		!a.RT.Policy.Allows(pr, policy.CapConfigManage) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem cấu hình model hệ thống", Fault: contracts.FaultPolicy})
		return
	}
	briefOn := strings.EqualFold(envOrEmpty("EAIS_ENABLE_WORKING_BRIEF"), "true") || envOrEmpty("EAIS_ENABLE_WORKING_BRIEF") == "1"
	resp := runtimeModelsResponse{
		AnswerModel:           envOrEmpty("EAIS_ANSWER_MODEL"),
		AnswerFallbackModel:   envOrEmpty("EAIS_ANSWER_FALLBACK_MODEL"),
		AnswerReasoningEffort: envOrEmpty("EAIS_ANSWER_REASONING_EFFORT"),
		AnswerMaxTokens:       envIntOrZero("EAIS_ANSWER_MAX_TOKENS"),
		RerankProvider:        envOrEmpty("EAIS_RERANK_PROVIDER"),
		RerankModel:           envOrEmpty("EAIS_RERANK_MODEL"),
		EmbedProvider:         envOrEmpty("EAIS_EMBED_PROVIDER"),
		EmbedModel:            envOrEmpty("EAIS_EMBED_MODEL"),
		EmbedDim:              envIntOrZero("EAIS_EMBED_DIM"),
		VisionProvider:        envOrEmpty("EAIS_VISION_PROVIDER"),
		VisionModel:           envOrEmpty("EAIS_VISION_MODEL"),
		RewriteProvider:       envOrEmpty("EAIS_REWRITE_PROVIDER"),
		RewriteModel:          envOrEmpty("EAIS_REWRITE_MODEL"),
		VectorBackend:         envOrEmpty("EAIS_VECTOR_BACKEND"),
		WorkingBriefEnabled:   briefOn,
	}
	writeJSON(w, http.StatusOK, resp)
}
