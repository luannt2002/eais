package models

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func makeGradientPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8((x * 255) / max(1, w)),
				G: uint8((y * 255) / max(1, h)),
				B: 180,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

func makeSolidPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

func makeTestPNGDataURI(t *testing.T, w, h int) string {
	t.Helper()
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeGradientPNGBytes(t, w, h))
}

func TestVisionPreflightRejectsCorruptTinyAndBlankBeforeLLM(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	v, err := NewVision(ServiceConfig{
		Provider: ProtocolChat,
		BaseURL:  srv.URL,
		APIKey:   "test-key",
		Model:    "vision-small",
	})
	if err != nil {
		t.Fatalf("NewVision: %v", err)
	}

	if _, err := v.Extract(context.Background(), "Đọc ảnh", []contracts.Attachment{{
		Kind:    contracts.MediaImage,
		Name:    "corrupt.png",
		DataURI: "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("not-a-real-png-header")),
	}}); err == nil {
		t.Fatalf("expected error on corrupt PNG")
	}

	if _, err := v.Extract(context.Background(), "Đọc ảnh", []contracts.Attachment{{
		Kind:    contracts.MediaImage,
		Name:    "tiny.png",
		DataURI: makeTestPNGDataURI(t, 4, 4),
	}}); err == nil {
		t.Fatalf("expected error on tiny 4x4 PNG")
	}

	blankURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeSolidPNGBytes(t, 200, 200))
	if _, err := v.Extract(context.Background(), "Đọc ảnh", []contracts.Attachment{{
		Kind:    contracts.MediaImage,
		Name:    "blank.png",
		DataURI: blankURI,
	}}); err == nil {
		t.Fatalf("expected error on blank white PNG")
	}

	if calls.Load() != 0 {
		t.Fatalf("expected 0 Vision LLM calls on preflight failures, got %d", calls.Load())
	}
}

func TestVisionPreflightInjectsCodeFactsAndParsesClosedSchema(t *testing.T) {
	var seenPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if len(body.Messages) == 2 {
			var parts []visionContentPart
			if err := json.Unmarshal(body.Messages[1].Content, &parts); err == nil && len(parts) > 0 {
				seenPrompt = parts[0].Text
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"content":"{\"doc_type\":\"invoice\",\"ocr_text\":\"HD-001 Tong 1.500.000 VND\",\"visual_summary\":\"Hoa don dich vu\",\"fields\":{\"invoice_id\":\"HD-001\",\"total\":\"1.500.000 VND\"},\"confidence\":\"high\",\"anomalies\":[\"low_contrast\"],\"unreadable_regions\":[]}"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":120,"completion_tokens":55}
		}`))
	}))
	defer srv.Close()

	v, err := NewVision(ServiceConfig{
		Provider: ProtocolChat,
		BaseURL:  srv.URL,
		APIKey:   "test-key",
		Model:    "vision-small",
	})
	if err != nil {
		t.Fatalf("NewVision: %v", err)
	}

	obs, err := v.Extract(context.Background(), "Tổng tiền hóa đơn là bao nhiêu?", []contracts.Attachment{{
		Kind:    contracts.MediaImage,
		Name:    "invoice.png",
		DataURI: makeTestPNGDataURI(t, 320, 120),
	}})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if !strings.Contains(seenPrompt, "FACTS_FROM_CODE: format=png, dimensions=320x120") || !strings.Contains(seenPrompt, "dhash=") {
		t.Fatalf("expected FACTS_FROM_CODE with dhash in prompt, got: %s", seenPrompt)
	}
	if len(obs) != 1 {
		t.Fatalf("expected 1 observation, got %d", len(obs))
	}
	got := obs[0]
	if got.Fields["_img_format"] != "png" || got.Fields["_img_dims"] != "320x120" || got.Fields["_img_sha256"] == "" || len(got.Fields["_img_dhash"]) != 16 {
		t.Fatalf("missing code facts in fields: %+v", got.Fields)
	}
	if got.Fields["_doc_type"] != "invoice" || got.Fields["_confidence"] != "high" || got.Fields["_anomalies"] != "low_contrast" {
		t.Fatalf("missing closed schema fields: %+v", got.Fields)
	}
}

func TestVisionTaxonomyNormalizer(t *testing.T) {
	cases := map[string]string{
		"color-contrast":           "color_contrast",
		"information-architecture": "information_architecture",
		"responsive_design":        "responsive",
		"accessibility_visual":     "accessibility",
		"cta_clarity":              "conversion",
		"unknown_custom_tag":       "other",
	}
	for in, want := range cases {
		if got := NormalizeVisionDimension(in); got != want {
			t.Fatalf("NormalizeVisionDimension(%q) = %q, want %q", in, got, want)
		}
	}
	if NormalizeVisionSeverity("major") != "high" || NormalizeVisionSeverity("minor") != "low" {
		t.Fatalf("unexpected severity normalization")
	}
}

func TestImageGenHarnessPrepareAndVerify(t *testing.T) {
	if _, err := PrepareImageGenSpec(ImageGenRequest{Prompt: ""}, nil); err == nil {
		t.Fatalf("expected error on empty prompt")
	}
	if _, err := PrepareImageGenSpec(ImageGenRequest{Prompt: "banner", AspectRatio: "21:9"}, nil); err == nil {
		t.Fatalf("expected error on unsupported aspect ratio")
	}
	spec, err := PrepareImageGenSpec(ImageGenRequest{
		Prompt:        "Minimalist product banner for enterprise dashboard",
		AspectRatio:   "16:9",
		NoTextOverlay: true,
	}, nil)
	if err != nil {
		t.Fatalf("PrepareImageGenSpec: %v", err)
	}
	if spec.TargetWidth != 1344 || spec.TargetHeight != 768 {
		t.Fatalf("unexpected target dims: %+v", spec)
	}
	if _, err := VerifyGeneratedImage(makeSolidPNGBytes(t, 1344, 768), spec); err == nil {
		t.Fatalf("expected blank generated image to be rejected")
	}
	if _, err := VerifyGeneratedImage(makeGradientPNGBytes(t, 400, 400), spec); err == nil {
		t.Fatalf("expected aspect ratio mismatch (1:1 vs 16:9) to be rejected")
	}
	facts, err := VerifyGeneratedImage(makeGradientPNGBytes(t, 640, 360), spec)
	if err != nil {
		t.Fatalf("VerifyGeneratedImage valid 16:9: %v", err)
	}
	if facts.Format != "png" || facts.SHA256 == "" || len(facts.DHash) != 16 {
		t.Fatalf("unexpected verified image facts: %+v", facts)
	}
}

func TestTwoWayGenerateVerifyAndAnalyzeHarness(t *testing.T) {
	spec, err := PrepareImageGenSpec(ImageGenRequest{
		Prompt:        "Enterprise analytics card with clean chart",
		AspectRatio:   "16:9",
		NoTextOverlay: true,
	}, func(s string) string { return strings.ReplaceAll(s, "SECRET", "[REDACTED]") })
	if err != nil {
		t.Fatalf("PrepareImageGenSpec: %v", err)
	}
	generatedBytes := makeGradientPNGBytes(t, 640, 360)
	genFacts, err := VerifyGeneratedImage(generatedBytes, spec)
	if err != nil {
		t.Fatalf("VerifyGeneratedImage: %v", err)
	}
	if !genFacts.HasLocal || genFacts.Quality.Verdict != "ok" {
		t.Fatalf("expected ok generated image quality, got %+v", genFacts.Quality)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"content":"{\"doc_type\":\"screenshot\",\"ocr_text\":\"\",\"visual_summary\":\"Clean enterprise chart\",\"fields\":{\"layout\":\"balanced\"},\"confidence\":\"high\",\"anomalies\":[],\"unreadable_regions\":[]}"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":90,"completion_tokens":35}
		}`))
	}))
	defer srv.Close()

	v, err := NewVision(ServiceConfig{Provider: ProtocolChat, BaseURL: srv.URL, APIKey: "k", Model: "vision-small"})
	if err != nil {
		t.Fatalf("NewVision: %v", err)
	}
	obs, err := v.Extract(context.Background(), "Kiểm tra ảnh vừa sinh", []contracts.Attachment{{
		Kind:    contracts.MediaImage,
		Name:    "generated.png",
		DataURI: "data:image/png;base64," + base64.StdEncoding.EncodeToString(generatedBytes),
	}})
	if err != nil {
		t.Fatalf("Vision Extract on generated image: %v", err)
	}
	if len(obs) != 1 || obs[0].Fields["_img_sha256"] != genFacts.SHA256 || obs[0].Fields["_img_quality"] != "ok" {
		t.Fatalf("2-way SHA256/quality mismatch: obs=%+v gen=%+v", obs, genFacts)
	}
}
