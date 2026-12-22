package ingestion

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/luannt2002/eais/internal/packloader"
	"go.yaml.in/yaml/v3"
)

const (
	ReasonMissingValue    = "missing_value"
	ReasonUnknownEntity   = "unknown_entity"
	ReasonAmbiguousEntity = "ambiguous_entity"
	ReasonOutOfRange      = "out_of_range"
	ReasonUnitDimension   = "unit_dimension"
	ReasonUnparseable     = "unparseable"
	ReasonDuplicate       = "duplicate"

	ReasonPossibleDuplicate = "possible_duplicate"

	ReasonPlanMessage = "plan_message"

	ReasonCorrectionMessage = "correction_message"
)

type FileSpec struct {
	Path                string         `yaml:"path" json:"path"`
	Format              string         `yaml:"format" json:"format"`
	Sheet               string         `yaml:"sheet" json:"sheet,omitempty"`
	Optional            bool           `yaml:"optional" json:"optional,omitempty"`
	MaxBytes            int64          `yaml:"max_bytes,omitempty" json:"max_bytes,omitempty"`
	LinePattern         string         `yaml:"line_pattern,omitempty" json:"line_pattern,omitempty"`
	HeaderLines         int            `yaml:"header_lines,omitempty" json:"header_lines,omitempty"`
	compiledLinePattern *regexp.Regexp `yaml:"-" json:"-"`
}

type SourceSpec struct {
	Type            string            `yaml:"type" json:"type"`
	Metric          string            `yaml:"metric" json:"metric"`
	Files           []FileSpec        `yaml:"files" json:"files"`
	Fields          map[string]string `yaml:"fields" json:"fields,omitempty"`
	DefaultUnit     string            `yaml:"default_unit" json:"default_unit,omitempty"`
	EntityNamespace string            `yaml:"entity_namespace" json:"entity_namespace,omitempty"`
	FreeText        bool              `yaml:"free_text" json:"free_text,omitempty"`
	CarryEntity     bool              `yaml:"carry_entity" json:"carry_entity,omitempty"`
}

type EntityList struct {
	List        string `yaml:"list" json:"list"`
	Type        string `yaml:"type" json:"type"`
	ParentField string `yaml:"parent_field" json:"parent_field,omitempty"`
}

type FreeTextEntity struct {
	Type  string `yaml:"type" json:"type"`
	Label string `yaml:"label" json:"label"`
}

type SourceMap struct {
	EntitiesFile        string         `yaml:"entities_file" json:"entities_file"`
	EntityLists         []EntityList   `yaml:"entity_lists" json:"entity_lists"`
	FreeTextEntity      FreeTextEntity `yaml:"free_text_entity" json:"free_text_entity"`
	Sources             []SourceSpec   `yaml:"sources" json:"sources"`
	ResendWindowMinutes int            `yaml:"resend_window_minutes,omitempty" json:"resend_window_minutes,omitempty"`
	PlanMarkers         []string       `yaml:"plan_markers,omitempty" json:"plan_markers,omitempty"`
	CorrectionMarkers   []string       `yaml:"correction_markers,omitempty" json:"correction_markers,omitempty"`
}

func (sm SourceMap) EffectiveResendWindow() time.Duration {
	if sm.ResendWindowMinutes > 0 {
		return time.Duration(sm.ResendWindowMinutes) * time.Minute
	}
	return resendWindow
}

func LoadSources(path string, rt *packloader.Runtime) (SourceMap, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return SourceMap{}, err
	}
	return LoadSourcesBytes(path, b, rt)
}

func LoadSourcesBytes(name string, b []byte, rt *packloader.Runtime) (SourceMap, error) {
	var sm SourceMap
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&sm); err != nil {
		return sm, fmt.Errorf("%s: %w", name, err)
	}
	compiled, err := CompileSources(sm, rt)
	if err != nil {
		return sm, fmt.Errorf("%s %w", name, err)
	}
	return compiled, nil
}

func CompileSources(sm SourceMap, rt *packloader.Runtime) (SourceMap, error) {
	var errs []string
	fail := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	if sm.EntitiesFile == "" {
		fail("thiếu entities_file")
	}
	if len(sm.EntityLists) == 0 {
		fail("thiếu entity_lists (lược đồ danh mục của %s)", sm.EntitiesFile)
	}
	types, lists := map[string]struct{}{}, map[string]struct{}{}
	for _, l := range sm.EntityLists {
		if l.List == "" || l.Type == "" {
			fail("entity_lists: mỗi mảng cần list và type (gặp list %q, type %q)", l.List, l.Type)
		}
		if _, dup := lists[l.List]; dup {
			fail("entity_lists: mảng %s khai hai lần", l.List)
		}
		lists[l.List], types[l.Type] = struct{}{}, struct{}{}
	}
	freeText := false
	for i := range sm.Sources {
		s := &sm.Sources[i]
		def, ok := rt.Metrics.Metric(s.Metric)
		if !ok {
			fail("nguồn %s: chỉ số %q chưa khai báo", s.Type, s.Metric)
			continue
		}
		ranked := false
		for _, r := range def.Sources {
			ranked = ranked || r.Type == s.Type
		}
		if !ranked {
			fail("nguồn %s chưa có thẩm quyền trong chỉ số %s", s.Type, s.Metric)
		}
		if s.DefaultUnit != "" {
			if _, ok := rt.Normalizer.Unit(s.DefaultUnit); !ok {
				fail("nguồn %s: default_unit %q chưa khai báo trong lexicon", s.Type, s.DefaultUnit)
			}
		}
		if len(s.Files) == 0 {
			fail("nguồn %s không có tệp nào", s.Type)
		}
		pdfOnly := true
		for j := range s.Files {
			f := &s.Files[j]
			if !DefaultReaderRegistry.Has(f.Format) {
				fail("nguồn %s: định dạng %q không hỗ trợ", s.Type, f.Format)
			}
			if f.Format == "xlsx" && f.Sheet == "" {
				fail("nguồn %s: tệp xlsx %s thiếu sheet", s.Type, f.Path)
			}
			if f.LinePattern != "" {
				re, err := regexp.Compile(f.LinePattern)
				if err != nil {
					fail("nguồn %s: line_pattern không hợp lệ (%v)", s.Type, err)
				} else if re.NumSubexp() < 2 {
					fail("nguồn %s: line_pattern phải có ít nhất 2 nhóm bắt (record_id, text)", s.Type)
				} else {
					f.compiledLinePattern = re
				}
			}
			pdfOnly = pdfOnly && f.Format == "pdf_lines"
		}
		freeText = freeText || pdfOnly || s.FreeText
		need := []string{"record_id", "entity", "date", "quantity"}
		switch {
		case pdfOnly:
			need = nil
		case s.FreeText:
			need = []string{"record_id", "text"}
		}
		for _, k := range need {
			if s.Fields[k] == "" {
				fail("nguồn %s thiếu ánh xạ trường %s", s.Type, k)
			}
		}
		if !s.FreeText && !pdfOnly && s.EntityNamespace == "" {
			fail("nguồn có cấu trúc %s phải khai entity_namespace", s.Type)
		}
	}
	if fe := sm.FreeTextEntity; freeText && (fe.Type == "" || fe.Label == "") {
		fail("có nguồn chữ tự do nhưng free_text_entity thiếu type hoặc label")
	} else if freeText {
		if _, ok := types[fe.Type]; !ok {
			fail("free_text_entity: loại %q chưa khai trong entity_lists", fe.Type)
		}
	}
	if len(errs) > 0 {
		return sm, fmt.Errorf("không hợp lệ:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return sm, nil
}
