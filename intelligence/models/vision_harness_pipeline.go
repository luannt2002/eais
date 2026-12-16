package models

import (
	"encoding/json"
	"image"
	"math"
	"regexp"
	"strings"
)

var trailingCommaRE = regexp.MustCompile(`,(\s*[}\]])`)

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
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```JSON")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	if json.Valid([]byte(cleaned)) {
		return cleaned, true
	}
	first := strings.IndexByte(cleaned, '{')
	last := strings.LastIndexByte(cleaned, '}')
	if first < 0 || last <= first {
		return "", false
	}
	candidate := trailingCommaRE.ReplaceAllString(cleaned[first:last+1], "$1")
	if json.Valid([]byte(candidate)) {
		return candidate, true
	}
	return "", false
}

type VisionHarnessResult struct {
	ParseStatus       string           `json:"parse_status"`
	DocType           string           `json:"doc_type"`
	Confidence        string           `json:"confidence"`
	ProbeScore        ProbeScoreResult `json:"probe_score"`
	Findings          []VisionFinding  `json:"findings,omitempty"`
	DroppedNoEvidence int              `json:"dropped_no_evidence"`
	DedupedFindings   int              `json:"deduped_findings"`
	CodeFacts         ImageCodeFacts   `json:"code_facts"`
}

func EvaluateVisionTrace(rawJSON string, facts ImageCodeFacts) VisionHarnessResult {
	recovered, ok := RecoverModelJSON(rawJSON)
	if !ok {
		return VisionHarnessResult{
			ParseStatus: "parse_fail",
			ProbeScore:  ProbeScoreResult{Band: "unmeasured"},
			CodeFacts:   facts,
		}
	}
	var payload struct {
		DocType    string            `json:"doc_type"`
		Confidence string            `json:"confidence"`
		Probes     map[string]string `json:"probes"`
		Findings   []VisionFinding   `json:"findings"`
	}
	if err := json.Unmarshal([]byte(recovered), &payload); err != nil {
		return VisionHarnessResult{
			ParseStatus: "parse_fail",
			ProbeScore:  ProbeScoreResult{Band: "unmeasured"},
			CodeFacts:   facts,
		}
	}
	kept, dropped, deduped := ValidateVisionFindings(payload.Findings)
	return VisionHarnessResult{
		ParseStatus:       "ok",
		DocType:           normalizeVisionDocType(payload.DocType),
		Confidence:        normalizeVisionConfidence(payload.Confidence),
		ProbeScore:        ScoreVisionProbes(payload.Probes),
		Findings:          kept,
		DroppedNoEvidence: dropped,
		DedupedFindings:   deduped,
		CodeFacts:         facts,
	}
}
