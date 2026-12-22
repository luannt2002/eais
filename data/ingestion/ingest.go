package ingestion

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/internal/packloader"
)

type Observation struct {
	Key    string
	Tenant string
	Entity string
	Metric string
	Source string
	On     time.Time
	Value  contracts.Value
	Raw    string
	Note   string

	Sender string
	SentAt time.Time
}

type Quarantine struct {
	Key, Tenant, Source, Reason, Detail string
}

type QuarantineGroup struct {
	Source          string   `json:"source"`
	Reason          string   `json:"reason"`
	Count           int      `json:"count"`
	SampleKeys      []string `json:"sample_keys,omitempty"`
	SuggestedAction string   `json:"suggested_action"`
}

type QuarantineDigest struct {
	Total  int               `json:"total"`
	Groups []QuarantineGroup `json:"groups,omitempty"`
}

var quarantineActionByReason = map[string]string{
	"possible_duplicate": "Kiểm tra bản ghi nghi trùng trong cửa sổ TR3 và xác nhận giữ/bỏ trong mục Duyệt dữ liệu",
	"missing_unit":       "Bổ sung unit_default hoặc ánh xạ cột đơn vị trong YAML nguồn dữ liệu",
	"unknown_entity":     "Thêm bí danh (aliases) hoặc mã nguồn (source_ids) vào danh mục thực thể của tenant",
	"invalid_date":       "Kiểm tra định dạng cột ngày/giờ đầu vào và cấu hình múi giờ của nguồn",
	"invalid_number":     "Kiểm tra ký tự lạ hoặc định dạng số tiền/số lượng trong tệp nguồn",
}

const (
	maxQuarantineGroups     = 50
	maxQuarantineKeyRunes   = 120
	maxQuarantineSampleKeys = 3
)

func SummarizeQuarantine(items []Quarantine) QuarantineDigest {
	digest := QuarantineDigest{Total: len(items)}
	if len(items) == 0 {
		return digest
	}
	type groupKey struct{ source, reason string }
	idxMap := make(map[groupKey]int, min(len(items), maxQuarantineGroups))
	for _, it := range items {
		k := groupKey{source: it.Source, reason: it.Reason}
		pos, ok := idxMap[k]
		if !ok {
			if len(digest.Groups) >= maxQuarantineGroups {
				continue
			}
			action := quarantineActionByReason[strings.ToLower(strings.TrimSpace(it.Reason))]
			if action == "" {
				action = "Kiểm tra chi tiết dòng bị cách ly và cập nhật cấu hình ánh xạ nguồn YAML"
			}
			pos = len(digest.Groups)
			idxMap[k] = pos
			digest.Groups = append(digest.Groups, QuarantineGroup{
				Source:          it.Source,
				Reason:          it.Reason,
				SuggestedAction: action,
			})
		}
		g := &digest.Groups[pos]
		g.Count++
		if len(g.SampleKeys) < maxQuarantineSampleKeys {
			if key := clipRunes(strings.TrimSpace(it.Key), maxQuarantineKeyRunes); key != "" {
				g.SampleKeys = append(g.SampleKeys, key)
			}
		}
	}
	return digest
}

func clipRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	n := 0
	for i := range s {
		if n == maxRunes {
			return s[:i]
		}
		n++
	}
	return s
}

type Result struct {
	Observations []Observation
	Quarantined  []Quarantine
}

type entityRecord struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Aliases   []string          `json:"aliases"`
	SourceIDs map[string]string `json:"source_ids"`
}

type index struct {
	base      entityresolution.MemoryDirectory
	sourceIDs map[string]map[string]string
	codes     map[string]map[string]string
}

func loadIndex(path string, lists []EntityList) (*index, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f map[string]json.RawMessage
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	ix := &index{sourceIDs: map[string]map[string]string{}, codes: map[string]map[string]string{}}
	for _, l := range lists {
		var raws []json.RawMessage
		if f[l.List] != nil {
			if err := json.Unmarshal(f[l.List], &raws); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", path, l.List, err)
			}
		}
		for _, raw := range raws {
			var r entityRecord
			if err := json.Unmarshal(raw, &r); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", path, l.List, err)
			}
			e := entityresolution.Entity{ID: r.ID, Type: l.Type, Key: r.ID, Name: r.Name}
			if l.ParentField != "" {
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(raw, &fields); err != nil {
					return nil, fmt.Errorf("%s: %s: %w", path, l.List, err)
				}
				if p := fields[l.ParentField]; p != nil {
					if err := json.Unmarshal(p, &e.Parent); err != nil {
						return nil, fmt.Errorf("%s: %s %s.%s: %w", path, l.List, r.ID, l.ParentField, err)
					}
				}
			}
			for _, a := range r.Aliases {
				e.Aliases = append(e.Aliases, entityresolution.Alias{Text: a, Source: "master"})
			}
			ix.base = append(ix.base, e)
			if len(r.SourceIDs) > 0 {
				ix.codes[r.ID] = r.SourceIDs
			}
			for ns, code := range r.SourceIDs {
				if ix.sourceIDs[ns] == nil {
					ix.sourceIDs[ns] = map[string]string{}
				}
				ix.sourceIDs[ns][entityresolution.Key(code)] = r.ID
			}
		}
	}
	return ix, nil
}

func (ix *index) directoryFor(ns string) entityresolution.MemoryDirectory {
	if ns == "" {
		return ix.base
	}
	out := make(entityresolution.MemoryDirectory, 0, len(ix.base))
	for _, e := range ix.base {
		if code := ix.codes[e.ID][ns]; code != "" {
			e.Aliases = append(append([]entityresolution.Alias(nil), e.Aliases...), entityresolution.Alias{Text: code, Source: ns})
		}
		out = append(out, e)
	}
	return out
}

type Ingester struct {
	Readers    *ReaderRegistry
	Extractor  TextExtractor
	Classifier MessageClassifier
}

func (ing *Ingester) Run(ctx context.Context, dir string, rt *packloader.Runtime, sm SourceMap) (Result, error) {
	readers := ing.Readers
	if readers == nil {
		readers = DefaultReaderRegistry
	}
	classifier := ing.Classifier
	if classifier == nil && (len(sm.PlanMarkers) > 0 || len(sm.CorrectionMarkers) > 0) {
		classifier = NewRuleMessageClassifier(sm.PlanMarkers, sm.CorrectionMarkers)
	}
	entPath, err := safeUnderDir(dir, sm.EntitiesFile)
	if err != nil {
		return Result{}, err
	}
	ix, err := loadIndex(entPath, sm.EntityLists)
	if err != nil {
		return Result{}, err
	}
	var res Result
	dedup := NewDeduplicator(sm.EffectiveResendWindow())
	for _, s := range sm.Sources {
		def, _ := rt.Metrics.Metric(s.Metric)
		dirForSource := ix.directoryFor(s.EntityNamespace)
		var freeEntities []entityresolution.Entity
		if sm.FreeTextEntity.Type != "" {
			freeEntities, _ = dirForSource.Entities(ctx, sm.FreeTextEntity.Type)
		} else {
			freeEntities, _ = dirForSource.Entities(ctx)
		}
		c := &conformer{
			ctx:         ctx,
			rt:          rt,
			spec:        s,
			def:         def,
			ix:          ix,
			dir:         dirForSource,
			compiledDir: entityresolution.Compile(freeEntities),
			free:        sm.FreeTextEntity,
			classifier:  classifier,
			dedup:       dedup,
			last:        map[string]string{},
		}
		for _, f := range s.Files {
			if filepath.IsAbs(f.Path) {
				return res, contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("nguồn %s: đường dẫn tuyệt đối không được phép: %s", s.Type, f.Path))
			}
			paths, err := filepath.Glob(filepath.Join(dir, f.Path))
			if err != nil {
				return res, err
			}

			if len(paths) == 0 && !f.Optional && !strings.ContainsAny(f.Path, `*?[\`) {
				return res, contracts.Errorf(contracts.FaultData, fmt.Sprintf("nguồn %s: thiếu tệp %s đã khai — không nạp, để dữ liệu cũ của tệp này không bị thay bằng rỗng", s.Type, f.Path))
			}
			sort.Strings(paths)
			for _, p := range paths {
				rel, err := safeRelUnderDir(dir, p)
				if err != nil {
					return res, err
				}
				rows, err := readers.Read(ctx, p, f, ing.Extractor)
				if err != nil {
					return res, fmt.Errorf("%s: %w", rel, err)
				}
				for _, r := range rows {
					c.add(&res, rel, f, r)
				}
			}
		}
	}
	dedup.ApplyTR3(&res)
	sort.Slice(res.Observations, func(i, j int) bool { return res.Observations[i].Key < res.Observations[j].Key })
	sort.Slice(res.Quarantined, func(i, j int) bool { return res.Quarantined[i].Key < res.Quarantined[j].Key })
	return res, nil
}

func Ingest(ctx context.Context, dir string, rt *packloader.Runtime, sm SourceMap, x TextExtractor) (Result, error) {
	return (&Ingester{Readers: DefaultReaderRegistry, Extractor: x}).Run(ctx, dir, rt, sm)
}

func safeUnderDir(dir, relPath string) (string, error) {
	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "/") || strings.HasPrefix(relPath, "\\") {
		return "", contracts.Errorf(contracts.FaultPolicy, "đường dẫn tuyệt đối không được phép: "+relPath)
	}
	joined := filepath.Join(dir, relPath)
	if _, err := safeRelUnderDir(dir, joined); err != nil {
		return "", err
	}
	return joined, nil
}

func safeRelUnderDir(dir, target string) (string, error) {
	baseAbs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", contracts.Errorf(contracts.FaultPolicy, "đường dẫn vượt ra ngoài thư mục dữ liệu: "+target)
	}
	return rel, nil
}
