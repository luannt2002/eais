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

func TestRecoverModelJSON(t *testing.T) {
	messy := "```json\n{\"doc_type\":\"screenshot\",\"confidence\":\"high\",}\n```"
	recovered, ok := RecoverModelJSON(messy)
	if !ok || !strings.Contains(recovered, `"doc_type"`) {
		t.Fatalf("expected RecoverModelJSON to succeed, got ok=%v recovered=%q", ok, recovered)
	}
	if _, ok := RecoverModelJSON("not json at all"); ok {
		t.Fatal("expected RecoverModelJSON to reject non-JSON input")
	}
}
