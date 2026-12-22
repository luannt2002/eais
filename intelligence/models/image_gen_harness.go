package models

import (
	"fmt"
	"math"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

type ImageGenRequest struct {
	Prompt              string
	Style               string
	AspectRatio         string
	NegativeConstraints []string
	NoTextOverlay       bool
	Seed                int64
}

type ImageGenSpec struct {
	Prompt              string   `json:"prompt"`
	Style               string   `json:"style"`
	AspectRatio         string   `json:"aspect_ratio"`
	TargetWidth         int      `json:"target_width"`
	TargetHeight        int      `json:"target_height"`
	NegativeConstraints []string `json:"negative_constraints"`
	NoTextOverlay       bool     `json:"no_text_overlay"`
	Seed                int64    `json:"seed,omitempty"`
}

type aspectDim struct {
	w int
	h int
}

var allowedAspectRatios = map[string]aspectDim{
	"1:1":  {1024, 1024},
	"16:9": {1344, 768},
	"9:16": {768, 1344},
	"4:3":  {1152, 896},
	"3:4":  {896, 1152},
}

var defaultImageGenNegatives = []string{
	"blurry",
	"watermark",
	"distorted_proportions",
	"low_contrast_text",
}

func PrepareImageGenSpec(req ImageGenRequest, scrub func(string) string) (ImageGenSpec, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return ImageGenSpec{}, contracts.Errorf(contracts.FaultInput, "yêu cầu tạo ảnh không được để trống mô tả")
	}
	if len(prompt) > 2000 {
		return ImageGenSpec{}, contracts.Errorf(contracts.FaultInput, "mô tả tạo ảnh vượt quá 2000 ký tự cho phép")
	}
	if scrub != nil {
		prompt = strings.TrimSpace(scrub(prompt))
	}
	ratio := strings.TrimSpace(req.AspectRatio)
	if ratio == "" {
		ratio = "1:1"
	}
	dim, ok := allowedAspectRatios[ratio]
	if !ok {
		return ImageGenSpec{}, contracts.Errorf(contracts.FaultInput,
			fmt.Sprintf("tỷ lệ khung hình %q không được hỗ trợ (hỗ trợ: 1:1, 16:9, 9:16, 4:3, 3:4)", ratio))
	}
	style := strings.ToLower(strings.TrimSpace(req.Style))
	if style == "" {
		style = "clean_editorial"
	}
	negSet := make(map[string]struct{}, len(defaultImageGenNegatives)+len(req.NegativeConstraints)+1)
	negatives := make([]string, 0, len(defaultImageGenNegatives)+len(req.NegativeConstraints)+1)
	addNeg := func(s string) {
		v := strings.TrimSpace(s)
		if v == "" {
			return
		}
		if _, exists := negSet[v]; !exists {
			negSet[v] = struct{}{}
			negatives = append(negatives, v)
		}
	}
	for _, n := range defaultImageGenNegatives {
		addNeg(n)
	}
	for _, n := range req.NegativeConstraints {
		addNeg(n)
	}
	if req.NoTextOverlay {
		addNeg("embedded_text")
	}
	return ImageGenSpec{
		Prompt:              prompt,
		Style:               style,
		AspectRatio:         ratio,
		TargetWidth:         dim.w,
		TargetHeight:        dim.h,
		NegativeConstraints: negatives,
		NoTextOverlay:       req.NoTextOverlay,
		Seed:                req.Seed,
	}, nil
}

func ComposeImageGenPrompt(spec ImageGenSpec) string {
	var b strings.Builder
	b.WriteString("INV: Clean enterprise visual; no PII, no watermarks, no artifacts.\n")
	b.WriteString("DOM_STYLE: ")
	b.WriteString(spec.Style)
	fmt.Fprintf(&b, " | RATIO: %s (%dx%d)\n", spec.AspectRatio, spec.TargetWidth, spec.TargetHeight)
	b.WriteString("SUBJECT: ")
	b.WriteString(spec.Prompt)
	if len(spec.NegativeConstraints) > 0 {
		b.WriteString("\nAVOID: ")
		b.WriteString(strings.Join(spec.NegativeConstraints, ", "))
	}
	return b.String()
}

func VerifyGeneratedImage(raw []byte, spec ImageGenSpec) (ImageCodeFacts, error) {
	facts, err := InspectRawImageBytes(raw)
	if err != nil {
		return ImageCodeFacts{}, err
	}
	if !facts.Quality.Usable {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultPolicy,
			fmt.Sprintf("ảnh tạo ra không đạt chất lượng (%s: %s)", facts.Quality.Verdict, strings.Join(facts.Quality.Flags, ",")))
	}
	if spec.TargetWidth > 0 && spec.TargetHeight > 0 {
		wantRatio := float64(spec.TargetWidth) / float64(spec.TargetHeight)
		diff := math.Abs(facts.AspectRatio-wantRatio) / wantRatio
		if diff > 0.15 {
			return ImageCodeFacts{}, contracts.Errorf(contracts.FaultPolicy,
				fmt.Sprintf("ảnh tạo ra lệch tỷ lệ khung hình (nhận %.2f, yêu cầu %.2f theo %s)", facts.AspectRatio, wantRatio, spec.AspectRatio))
		}
	}
	return facts, nil
}
