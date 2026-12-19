package models

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestAssessImageQualityDetectsBlankAndLazyLoadCutoff(t *testing.T) {
	blank := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			blank.Set(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	qBlank := AssessImageQuality(blank)
	if qBlank.Usable || qBlank.Verdict != "blank" {
		t.Fatalf("expected blank verdict, got %+v", qBlank)
	}

	lazy := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			if y < 50 {
				lazy.Set(x, y, color.RGBA{uint8(x * 2), 40, 80, 255})
			} else {
				lazy.Set(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	qLazy := AssessImageQuality(lazy)
	if qLazy.Verdict != "suspect" || qLazy.BottomBlankRatio < 0.97 {
		t.Fatalf("expected suspect lazy-load verdict, got %+v", qLazy)
	}

	rich := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			rich.Set(x, y, color.RGBA{uint8(x * 2), uint8(y * 2), 120, 255})
		}
	}
	qRich := AssessImageQuality(rich)
	if !qRich.Usable || qRich.Verdict != "ok" {
		t.Fatalf("expected ok verdict on rich image, got %+v", qRich)
	}
}

func TestRecoverModelJSONAndEvaluateVisionTrace(t *testing.T) {
	messy := "```json\n{\"doc_type\":\"screenshot\",\"confidence\":\"high\",\"probes\":{\"P1_CTA_CLARITY\":\"A\",\"P2_PRIMARY_HIERARCHY\":\"B\"},\"findings\":[{\"dimension\":\"color-contrast\",\"severity\":\"major\",\"region\":\"hero\",\"evidence\":\"low contrast\",},{\"dimension\":\"layout\",\"region\":\"\",\"evidence\":\"missing region\"}],}\n```"
	res := EvaluateVisionTrace(messy, ImageCodeFacts{Format: "png", Width: 1280, Height: 720, HasLocal: true})
	if res.ParseStatus != "ok" || res.DocType != "screenshot" || res.Confidence != "high" {
		t.Fatalf("unexpected parse result: %+v", res)
	}
	if res.ProbeScore.Score != 75 || res.ProbeScore.Band != "good" {
		t.Fatalf("unexpected probe score: %+v", res.ProbeScore)
	}
	if len(res.Findings) != 1 || res.Findings[0].Dimension != "color_contrast" || res.Findings[0].Severity != "high" || res.DroppedNoEvidence != 1 {
		t.Fatalf("unexpected findings validation: %+v", res)
	}

	bad := EvaluateVisionTrace("not json at all", ImageCodeFacts{})
	if bad.ParseStatus != "parse_fail" || bad.ProbeScore.Band != "unmeasured" {
		t.Fatalf("expected parse_fail + unmeasured, got %+v", bad)
	}
}

func TestComposeTwoWayVisionHarnessPrompts(t *testing.T) {
	ocrPrompt := ComposeVisionSystemPrompt(VisionHarnessConfig{
		Mode:           VisionModeDocumentOCR,
		DomainGuidance: "Focus on VAT invoice totals.",
	})
	if !strings.Contains(ocrPrompt, "INV") || !strings.Contains(ocrPrompt, "VAT invoice totals") {
		t.Fatalf("ComposeVisionSystemPrompt missing INV/DOM sections: %q", ocrPrompt)
	}
	spec, err := PrepareImageGenSpec(ImageGenRequest{Prompt: "Clean architecture diagram", AspectRatio: "16:9"}, nil)
	if err != nil {
		t.Fatalf("PrepareImageGenSpec: %v", err)
	}
	genPrompt := ComposeImageGenPrompt(spec)
	if !strings.Contains(genPrompt, "INV:") || !strings.Contains(genPrompt, "16:9") || !strings.Contains(genPrompt, "AVOID:") {
		t.Fatalf("ComposeImageGenPrompt missing structured sections: %q", genPrompt)
	}
}
