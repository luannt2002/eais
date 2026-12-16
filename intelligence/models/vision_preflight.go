package models

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

const (
	minVisionImageDim = 16
	maxVisionImageDim = 16384
)

type ImageCodeFacts struct {
	Format      string
	Width       int
	Height      int
	AspectRatio float64
	ByteSize    int
	SHA256      string
	DHash       string
	IsBlank     bool
	Quality     ImageQualityReport
	HasLocal    bool
}

func InspectImagePreflight(att contracts.Attachment) (ImageCodeFacts, error) {
	uri := strings.TrimSpace(att.DataURI)
	if uri == "" {
		return ImageCodeFacts{}, nil
	}
	comma := strings.IndexByte(uri, ',')
	if comma < 0 || !strings.Contains(strings.ToLower(uri[:comma]), ";base64") {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultInput, "ảnh đính kèm data_uri phải mã hóa base64 hợp lệ")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(uri[comma+1:]))
	if err != nil || len(raw) == 0 {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultInput, "ảnh đính kèm bị hỏng dữ liệu base64")
	}
	return InspectRawImageBytes(raw)
}

func InspectRawImageBytes(raw []byte) (ImageCodeFacts, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultInput, "ảnh đính kèm bị hỏng hoặc không đúng định dạng ảnh hỗ trợ")
	}
	if cfg.Width < minVisionImageDim || cfg.Height < minVisionImageDim {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultInput,
			fmt.Sprintf("ảnh quá nhỏ (%dx%d px), tối thiểu %dx%d px để trích xuất nội dung", cfg.Width, cfg.Height, minVisionImageDim, minVisionImageDim))
	}
	if cfg.Width > maxVisionImageDim || cfg.Height > maxVisionImageDim {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultInput,
			fmt.Sprintf("ảnh vượt quá kích thước tối đa cho phép (%dx%d px)", cfg.Width, cfg.Height))
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultInput, "không thể giải mã pixel ảnh đính kèm")
	}
	isBlank, dhash := analyzePixels(img)
	qual := AssessImageQuality(img)
	if isBlank || qual.Verdict == "blank" {
		return ImageCodeFacts{}, contracts.Errorf(contracts.FaultInput, "ảnh đính kèm trống hoặc đơn sắc hoàn toàn, không có nội dung để phân tích")
	}
	sum := sha256.Sum256(raw)
	return ImageCodeFacts{
		Format:      format,
		Width:       cfg.Width,
		Height:      cfg.Height,
		AspectRatio: float64(cfg.Width) / float64(cfg.Height),
		ByteSize:    len(raw),
		SHA256:      hex.EncodeToString(sum[:8]),
		DHash:       dhash,
		IsBlank:     isBlank,
		Quality:     qual,
		HasLocal:    true,
	}, nil
}

func analyzePixels(img image.Image) (bool, string) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return true, ""
	}
	var minL, maxL uint32 = 65535, 0
	stepX := max(1, w/16)
	stepY := max(1, h/16)
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			l := pixelLuma(img, x, y)
			if l < minL {
				minL = l
			}
			if l > maxL {
				maxL = l
			}
		}
	}
	isBlank := (maxL - minL) < 256
	var bits uint64
	var bit uint
	for row := 0; row < 8; row++ {
		sy := b.Min.Y + (row*h)/8
		for col := 0; col < 8; col++ {
			sx1 := b.Min.X + (col*w)/9
			sx2 := b.Min.X + ((col+1)*w)/9
			if pixelLuma(img, sx1, sy) > pixelLuma(img, sx2, sy) {
				bits |= 1 << bit
			}
			bit++
		}
	}
	return isBlank, fmt.Sprintf("%016x", bits)
}

func pixelLuma(img image.Image, x, y int) uint32 {
	r, g, bl, _ := img.At(x, y).RGBA()
	return (299*r + 587*g + 114*bl) / 1000
}

func (f ImageCodeFacts) PromptBlock() string {
	if !f.HasLocal {
		return ""
	}
	base := fmt.Sprintf("FACTS_FROM_CODE: format=%s, dimensions=%dx%d, aspect_ratio=%.2f, bytes=%d, sha256=%s, dhash=%s, quality=%s, lum_std=%.1f, white_ratio=%.2f",
		f.Format, f.Width, f.Height, f.AspectRatio, f.ByteSize, f.SHA256, f.DHash, f.Quality.Verdict, f.Quality.LumStd, f.Quality.WhiteRatio)
	if len(f.Quality.Flags) > 0 {
		base += ", quality_flags=" + strings.Join(f.Quality.Flags, ",")
	}
	return base
}

func (f ImageCodeFacts) ApplyFields(dst map[string]string) {
	if !f.HasLocal {
		return
	}
	dst["_img_format"] = f.Format
	dst["_img_dims"] = fmt.Sprintf("%dx%d", f.Width, f.Height)
	dst["_img_sha256"] = f.SHA256
	if f.DHash != "" {
		dst["_img_dhash"] = f.DHash
	}
	if f.Quality.Verdict != "" {
		dst["_img_quality"] = f.Quality.Verdict
	}
}

var allowedVisionDocTypes = map[string]struct{}{
	"invoice": {}, "receipt": {}, "table": {}, "screenshot": {},
	"product_tag": {}, "contract": {}, "photo": {}, "other": {},
}

var allowedVisionConf = map[string]struct{}{
	"high": {}, "medium": {}, "low": {},
}

var canonicalDimensionAliases = map[string]string{
	"information_architecture": "information_architecture",
	"information-architecture": "information_architecture",
	"navigation":               "information_architecture",
	"visual_hierarchy":         "visual_hierarchy",
	"visual-hierarchy":         "visual_hierarchy",
	"layout":                   "layout_spacing",
	"layout_spacing":           "layout_spacing",
	"layout-spacing":           "layout_spacing",
	"whitespace_balance":       "layout_spacing",
	"typography":               "typography",
	"readability":              "typography",
	"color_contrast":           "color_contrast",
	"color-contrast":           "color_contrast",
	"consistency":              "consistency",
	"branding":                 "consistency",
	"content":                  "content_clarity",
	"content_clarity":          "content_clarity",
	"content-clarity":          "content_clarity",
	"content_quality":          "content_clarity",
	"responsive":               "responsive",
	"responsive_design":        "responsive",
	"accessibility":            "accessibility",
	"accessibility_visual":     "accessibility",
	"aesthetics":               "aesthetics",
	"visual_design":            "aesthetics",
	"conversion":               "conversion",
	"cta_clarity":              "conversion",
	"trust":                    "conversion",
	"trust_credibility":        "conversion",
}

var canonicalSeverityAliases = map[string]string{
	"critical": "critical",
	"high":     "high",
	"major":    "high",
	"medium":   "medium",
	"low":      "low",
	"minor":    "low",
}

func NormalizeVisionDimension(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	if c, ok := canonicalDimensionAliases[k]; ok {
		return c
	}
	return "other"
}

func NormalizeVisionSeverity(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	if c, ok := canonicalSeverityAliases[k]; ok {
		return c
	}
	return "medium"
}

func normalizeVisionDocType(s string) string {
	k := strings.ToLower(strings.TrimSpace(s))
	if _, ok := allowedVisionDocTypes[k]; ok {
		return k
	}
	return "other"
}

func normalizeVisionConfidence(s string) string {
	k := strings.ToLower(strings.TrimSpace(s))
	if _, ok := allowedVisionConf[k]; ok {
		return k
	}
	return "medium"
}
