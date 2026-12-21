package models

import (
	"encoding/json"
	"image"
	"math"

	"github.com/luannt2002/eais/execution/toolcalling"
)

type ImageQualityReport struct {
	Usable           bool     `json:"usable"`
	Verdict          string   `json:"verdict"`
	WhiteRatio       float64  `json:"white_ratio"`
	LumStd           float64  `json:"lum_std"`
	BottomBlankRatio float64  `json:"bottom_blank_ratio"`
	Flags            []string `json:"flags,omitempty"`
}

func AssessImageQuality(img image.Image) ImageQualityReport {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return ImageQualityReport{Usable: false, Verdict: "blank", WhiteRatio: 1, BottomBlankRatio: 1, Flags: []string{"empty_image"}}
	}
	stepX := max(1, w/64)
	stepY := max(1, h/64)
	var lums []float64
	whiteCount := 0
	botWhite := 0
	botTotal := 0
	midY := b.Min.Y + h/2

	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r := float64(r16 >> 8)
			g := float64(g16 >> 8)
			bl := float64(b16 >> 8)
			l := 0.2126*r + 0.7152*g + 0.0722*bl
			lums = append(lums, l)
			mx := max(r, max(g, bl))
			mn := min(r, min(g, bl))
			sat := 0.0
			if mx > 0 {
				sat = (mx - mn) / mx
			}
			if l > 240 && sat < 0.06 {
				whiteCount++
			}
			if y >= midY {
				botTotal++
				if l > 240 {
					botWhite++
				}
			}
		}
	}
	n := float64(len(lums))
	if n == 0 {
		return ImageQualityReport{Usable: false, Verdict: "blank", WhiteRatio: 1, BottomBlankRatio: 1}
	}
	sum := 0.0
	for _, l := range lums {
		sum += l
	}
	mean := sum / n
	varSum := 0.0
	for _, l := range lums {
		d := l - mean
		varSum += d * d
	}
	lumStd := math.Sqrt(varSum / n)
	whiteRatio := float64(whiteCount) / n
	botRatio := 0.0
	if botTotal > 0 {
		botRatio = float64(botWhite) / float64(botTotal)
	}

	var flags []string
	if lumStd < 6.0 {
		flags = append(flags, "near_uniform_blank")
	}
	if whiteRatio > 0.90 {
		flags = append(flags, "over_90pct_white")
	}
	if botRatio > 0.97 && whiteRatio > 0.45 && lumStd >= 6.0 {
		flags = append(flags, "bottom_half_blank_lazy_load")
	}
	verdict := "ok"
	switch {
	case lumStd < 6.0:
		verdict = "blank"
	case whiteRatio > 0.90:
		verdict = "near-blank"
	case len(flags) > 0:
		verdict = "suspect"
	}
	return ImageQualityReport{
		Usable:           verdict == "ok",
		Verdict:          verdict,
		WhiteRatio:       math.Round(whiteRatio*1000) / 1000,
		LumStd:           math.Round(lumStd*10) / 10,
		BottomBlankRatio: math.Round(botRatio*1000) / 1000,
		Flags:            flags,
	}
}

func RecoverModelJSON(raw string) (string, bool) {
	var parsed json.RawMessage
	if err := toolcalling.RepairAndUnmarshal(raw, &parsed); err != nil || len(parsed) == 0 {
		return "", false
	}
	return string(parsed), true
}
