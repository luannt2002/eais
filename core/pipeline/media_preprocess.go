package pipeline

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/validation"
)

type VisionExtractor interface {
	Extract(ctx context.Context, question string, attachments []contracts.Attachment) ([]contracts.MediaObservation, error)
}

type FileAttachmentExtractor interface {
	ExtractFile(ctx context.Context, att contracts.Attachment) (contracts.MediaObservation, error)
}

type AudioTranscriber interface {
	Transcribe(ctx context.Context, att contracts.Attachment) (contracts.MediaObservation, error)
}

type mediaPrepResult struct {
	effectiveText  string
	historySummary string
	observations   []contracts.MediaObservation
	auditNotes     []string
}

func (a *Ask) effectiveCapabilities() contracts.BotCapabilities {
	raw := a.RT.Meta.EffectiveCapabilities()
	return contracts.BotCapabilities{
		Input:  contracts.InputCapabilities{Text: raw.Input.Text, Image: raw.Input.Image, File: raw.Input.File, Audio: raw.Input.Audio},
		Output: contracts.OutputCapabilities{Text: raw.Output.Text, Image: raw.Output.Image, File: raw.Output.File, Video: raw.Output.Video},
	}.Normalized()
}

func (a *Ask) prepareMedia(ctx context.Context, pr contracts.Principal, req contracts.AskRequest, traceID string, tr *traces.Trace, fl traces.FlowLogger, now time.Time) (mediaPrepResult, *Outcome, error) {
	caps := a.effectiveCapabilities()
	if wanted := requestedOutputOf(req); wanted != "" {
		if !wanted.Valid() {
			return mediaPrepResult{}, nil, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("loại đầu ra không hợp lệ: %q", wanted))
		}
		if !caps.AllowsOutput(wanted) {
			reason := fmt.Sprintf("bot hiện không bật quyền tạo đầu ra loại %q", wanted)
			if fl.Enabled() {
				fl.Decision(traceID, "S0_CAPABILITY", "deny", reason, map[string]any{"requested_output": wanted})
			}
			out := a.mediaRejectOutcome(pr, req.Text, traceID, tr, now, contracts.OutcomePermissionDenied, "OUTPUT_CAPABILITY_DISABLED",
				fmt.Sprintf("Bot của đơn vị hiện chưa được bật quyền tạo %s. Vui lòng liên hệ quản trị viên để cấu hình.", outputLabel(wanted)), nil, reason)
			return mediaPrepResult{}, &out, nil
		}
	}

	if len(req.Attachments) == 0 {
		return mediaPrepResult{effectiveText: req.Text}, nil, nil
	}
	if len(req.Attachments) > contracts.MaxAttachmentsPerTurn {
		return mediaPrepResult{}, nil, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("tối đa %d tệp đính kèm mỗi lượt", contracts.MaxAttachmentsPerTurn))
	}

	var imageAtts []contracts.Attachment
	var fileAtts []contracts.Attachment
	var audioAtts []contracts.Attachment
	var inlineObs []contracts.MediaObservation
	for _, att := range req.Attachments {
		if err := att.Validate(); err != nil {
			return mediaPrepResult{}, nil, err
		}
		if !caps.AllowsInput(att.Kind) {
			reason := fmt.Sprintf("bot hiện không bật quyền tiếp nhận đầu vào loại %q", att.Kind)
			if fl.Enabled() {
				fl.Decision(traceID, "S0_CAPABILITY", "deny", reason, map[string]any{"attachment_kind": att.Kind})
			}
			out := a.mediaRejectOutcome(pr, req.Text, traceID, tr, now, contracts.OutcomePermissionDenied, "INPUT_CAPABILITY_DISABLED",
				fmt.Sprintf("Bot của đơn vị hiện chỉ hỗ trợ tin nhắn văn bản và chưa bật quyền đọc %s.", inputLabel(att.Kind)), nil, reason)
			return mediaPrepResult{}, &out, nil
		}
		switch att.Kind {
		case contracts.MediaImage:
			imageAtts = append(imageAtts, att)
		case contracts.MediaFile:
			if strings.TrimSpace(att.Text) != "" {
				inlineObs = append(inlineObs, contracts.MediaObservation{
					Kind:    contracts.MediaFile,
					Name:    att.Name,
					Model:   "inline_text",
					OCRText: strings.TrimSpace(att.Text),
				})
			} else {
				fileAtts = append(fileAtts, att)
			}
		case contracts.MediaAudio:
			audioAtts = append(audioAtts, att)
		}
	}

	observations := append([]contracts.MediaObservation(nil), inlineObs...)
	if len(fileAtts) > 0 {
		if a.Deps.FileExtractor == nil {
			reason := "bot bật quyền đọc tệp nhưng hệ thống chưa gắn FileAttachmentExtractor"
			out := a.mediaRejectOutcome(pr, req.Text, traceID, tr, now, contracts.OutcomeSystemFailure, "FILE_EXTRACTOR_UNAVAILABLE",
				"Hệ thống hiện chưa cấu hình bộ trích xuất tệp đính kèm.", nil, reason)
			return mediaPrepResult{}, &out, nil
		}
		for _, fatt := range fileAtts {
			obs, err := traces.Measure(tr, "file_extract", func() (contracts.MediaObservation, error) {
				return a.Deps.FileExtractor.ExtractFile(ctx, fatt)
			})
			if err != nil {
				return mediaPrepResult{}, nil, err
			}
			observations = append(observations, obs)
		}
	}
	if len(audioAtts) > 0 {
		if a.Deps.Audio == nil {
			reason := "bot bật quyền âm thanh nhưng hệ thống chưa cấu hình AudioTranscriber"
			out := a.mediaRejectOutcome(pr, req.Text, traceID, tr, now, contracts.OutcomeSystemFailure, "AUDIO_TRANSCRIBER_UNAVAILABLE",
				"Hệ thống hiện chưa cấu hình dịch vụ chuyển giọng nói thành văn bản.", nil, reason)
			return mediaPrepResult{}, &out, nil
		}
		for _, aatt := range audioAtts {
			obs, err := traces.Measure(tr, "audio_transcribe", func() (contracts.MediaObservation, error) {
				return a.Deps.Audio.Transcribe(ctx, aatt)
			})
			if err != nil {
				return mediaPrepResult{}, nil, err
			}
			observations = append(observations, obs)
		}
	}
	if len(imageAtts) > 0 {
		if a.Deps.Vision == nil {
			reason := "bot bật quyền đọc ảnh nhưng hệ thống chưa cấu hình node phân tích ảnh (EAIS_VISION_*)"
			if fl.Enabled() {
				fl.Decision(traceID, "S0_VISION_EXTRACT", "error", reason, map[string]any{"images": len(imageAtts)})
			}
			out := a.mediaRejectOutcome(pr, req.Text, traceID, tr, now, contracts.OutcomeSystemFailure, "VISION_EXTRACTOR_UNAVAILABLE",
				"Hệ thống hiện chưa cấu hình dịch vụ phân tích ảnh. Vui lòng gửi nội dung bằng văn bản hoặc liên hệ quản trị viên.", nil, reason)
			return mediaPrepResult{}, &out, nil
		}
		if fl.Enabled() {
			fl.StageStart(traceID, "S0_VISION_EXTRACT", map[string]any{"images": len(imageAtts)})
		}
		extracted, err := traces.Measure(tr, "vision_extract", func() ([]contracts.MediaObservation, error) {
			return a.Deps.Vision.Extract(ctx, req.Text, imageAtts)
		})
		if fl.Enabled() {
			fl.StageEnd(traceID, "S0_VISION_EXTRACT", tr.TotalMs(), map[string]any{"extracted": len(extracted), "error": err != nil})
		}
		if err != nil {
			return mediaPrepResult{}, nil, err
		}
		observations = append(observations, extracted...)
	}

	scrubbed := make([]contracts.MediaObservation, 0, len(observations))
	var auditNotes []string
	for _, obs := range observations {
		if hasVisualPromptInjection(obs) {
			obs.Blocked = true
			obs.BlockReason = "VISUAL_PROMPT_INJECTION"
			obs.OCRText = a.scrubText(obs.OCRText)
			obs.VisualSummary = a.scrubText(obs.VisualSummary)
			scrubbed = append(scrubbed, obs)
			reason := fmt.Sprintf("chặn prompt injection ẩn trong tệp/ảnh (%s, model %s)", obs.Kind, obs.Model)
			if fl.Enabled() {
				fl.Decision(traceID, "S0_VISION_GUARD", "block", reason, map[string]any{"model": obs.Model, "kind": obs.Kind})
			}
			out := a.mediaRejectOutcome(pr, req.Text, traceID, tr, now, contracts.OutcomeOutOfScope, "VISUAL_PROMPT_INJECTION",
				a.render("out_of_scope", nil), scrubbed, reason)
			return mediaPrepResult{}, &out, nil
		}
		clean := a.scrubObservation(obs)
		scrubbed = append(scrubbed, clean)
		auditNotes = append(auditNotes, fmt.Sprintf("tiền xử lý %s qua %s: %d ký tự OCR, %d trường trích xuất",
			clean.Kind, clean.Model, len(clean.OCRText), len(clean.Fields)))
	}

	block := formatObservationBlock(scrubbed)
	effective := strings.TrimSpace(req.Text)
	if block != "" {
		if effective == "" {
			effective = "Phân tích nội dung từ tệp đính kèm:\n" + block
		} else {
			effective = effective + "\n\n" + block
		}
	}
	return mediaPrepResult{
		effectiveText:  effective,
		historySummary: compactObservationSummary(scrubbed),
		observations:   scrubbed,
		auditNotes:     auditNotes,
	}, nil, nil
}

func (a *Ask) mediaRejectOutcome(pr contracts.Principal, text, traceID string, tr *traces.Trace, now time.Time,
	outcome contracts.Outcome, code, answer string, obs []contracts.MediaObservation, reason string) Outcome {
	resp := contracts.AskResponse{
		TraceID:      traceID,
		Outcome:      outcome,
		Route:        contracts.RouteReject,
		Answer:       answer,
		Observations: obs,
		PackVersion:  a.RT.PackVersion,
		Verdict: contracts.Verdict{
			Pass:   false,
			Action: contracts.ActionFallback,
			Violations: []contracts.Violation{{
				Validator: "media_gate",
				Code:      code,
				Severity:  contracts.SeverityS1,
				Detail:    reason,
			}},
		},
	}
	plan := contracts.RoutePlan{Route: contracts.RouteReject, Outcome: outcome, Reason: reason}
	dec := a.decision(pr, now, a.scrubText(text), contracts.NormalizedInput{Raw: a.scrubText(text)}, contracts.Resolution{}, contracts.Intent{}, resp)
	dec.Why.Normalize.Reject("%s", reason)
	return Outcome{Response: resp, Plan: plan, Decision: dec, Spans: tr.Spans(), TotalMs: tr.TotalMs()}
}

func hasVisualPromptInjection(obs contracts.MediaObservation) bool {
	if validation.IsPromptInjection(obs.OCRText) || validation.IsPromptInjection(obs.VisualSummary) {
		return true
	}
	for _, v := range obs.Fields {
		if validation.IsPromptInjection(v) {
			return true
		}
	}
	return false
}

func (a *Ask) scrubObservation(obs contracts.MediaObservation) contracts.MediaObservation {
	clean := obs
	clean.OCRText = a.scrubText(obs.OCRText)
	clean.VisualSummary = a.scrubText(obs.VisualSummary)
	if len(obs.Fields) > 0 {
		clean.Fields = make(map[string]string, len(obs.Fields))
		for k, v := range obs.Fields {
			clean.Fields[a.scrubText(k)] = a.scrubText(v)
		}
	}
	return clean
}

func formatObservationBlock(obs []contracts.MediaObservation) string {
	if len(obs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("[ATTACHMENT_OBSERVATION]\n")
	for i, o := range obs {
		label := string(o.Kind)
		if o.Name != "" {
			label += " " + o.Name
		}
		fmt.Fprintf(&b, "#%d (%s):\n", i+1, label)
		if o.VisualSummary != "" {
			fmt.Fprintf(&b, "Mô tả: %s\n", o.VisualSummary)
		}
		if o.OCRText != "" {
			fmt.Fprintf(&b, "Nội dung đọc được: %s\n", o.OCRText)
		}
		if len(o.Fields) > 0 {
			for _, k := range slices.Sorted(maps.Keys(o.Fields)) {
				fmt.Fprintf(&b, "- %s: %s\n", k, o.Fields[k])
			}
		}
	}
	b.WriteString("[/ATTACHMENT_OBSERVATION]")
	return b.String()
}

func compactObservationSummary(obs []contracts.MediaObservation) string {
	if len(obs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(obs))
	for _, o := range obs {
		if o.OCRText != "" {
			parts = append(parts, o.OCRText)
		} else if o.VisualSummary != "" {
			parts = append(parts, o.VisualSummary)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "[Tóm tắt tệp đính kèm: " + strings.Join(parts, " | ") + "]"
}

func composeHistoryQuestion(scrubbedText, summary string) string {
	if summary == "" {
		return scrubbedText
	}
	if strings.TrimSpace(scrubbedText) == "" {
		return summary
	}
	return scrubbedText + "\n" + summary
}

func (m mediaPrepResult) applyAuditNotes(why *traces.Why) {
	for _, note := range m.auditNotes {
		why.Normalize.Reason("%s", note)
	}
}

func inputLabel(k contracts.MediaKind) string {
	switch k {
	case contracts.MediaImage:
		return "hình ảnh"
	case contracts.MediaFile:
		return "tệp đính kèm"
	case contracts.MediaAudio:
		return "âm thanh"
	case contracts.MediaVideo:
		return "video"
	default:
		return string(k)
	}
}

func outputLabel(k contracts.OutputKind) string {
	switch k {
	case contracts.OutputImage:
		return "hình ảnh"
	case contracts.OutputFile:
		return "tệp tin"
	case contracts.OutputVideo:
		return "video"
	default:
		return string(k)
	}
}
