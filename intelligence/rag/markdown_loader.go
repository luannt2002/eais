package rag

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

func LoadMarkdown(dir, tenant string) ([]Document, error) {
	out, err := loadMarkdown(dir, tenant)
	if err != nil {
		return nil, err
	}
	qualityGate(out)
	return out, nil
}

func ParseMarkdownDocument(name, content, tenant string) (Document, error) {
	d, _, err := parseDocText(name, content, tenant, true, true)
	if err != nil {
		return Document{}, err
	}
	docs := []Document{d}
	qualityGate(docs)
	return docs[0], nil
}

func loadMarkdown(dir, tenant string) ([]Document, error) {
	acl := map[string][]string{}
	if b, err := os.ReadFile(filepath.Join(dir, "acl.json")); err == nil {
		if err := json.Unmarshal(b, &acl); err != nil {
			return nil, fmt.Errorf("acl.json: %w", err)
		}
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	sort.Strings(paths)
	var out []Document
	seen := map[string]string{}
	versioned := map[string]bool{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		d, _, err := parseDocText(p, string(b), tenant, true, true)
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%s@%d", d.ID, d.Version)
		if prev, dup := seen[key]; dup {
			return nil, fmt.Errorf("%s và %s cùng là tài liệu %s bản %d", prev, p, d.ID, d.Version)
		}
		seen[key] = p

		if legacy, ok := versioned[d.ID]; ok && legacy != (d.Version == 0) {
			return nil, fmt.Errorf("%s: tài liệu %s vừa có tệp không phiên bản vừa có tệp khai phiên bản", p, d.ID)
		}
		versioned[d.ID] = d.Version == 0
		d.ACL = acl[d.ID]
		out = append(out, d)
	}
	return out, nil
}

func parseDocText(p, raw, tenant string, allowFM, titleLine bool) (d Document, fm bool, err error) {
	d = Document{ID: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Tenant: tenant}

	text := strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r\n", "\n")
	if rest, ok := strings.CutPrefix(text, "---\n"); ok && allowFM {
		head, body, closed := "", "", false
		if body, closed = strings.CutPrefix(rest, "---\n"); !closed {
			head, body, closed = strings.Cut(rest, "\n---\n")
		}
		if !closed {
			return d, false, fmt.Errorf("%s: phần đầu thiếu dòng đóng \"---\"", p)
		}
		f, err := parseFrontMatter(head)
		if err != nil {
			return d, false, fmt.Errorf("%s: %w", p, err)
		}
		if f.ID != "" {
			d.ID = f.ID
		}
		d.Version, _ = strconv.Atoi(f.Version)
		d.Status, d.EffectiveFrom, d.EffectiveTo, d.Scope, d.RemovedColumns, d.Summary = f.Status, f.EffectiveFrom, f.EffectiveTo, f.Scope, f.RemovedColumns, strings.TrimSpace(f.Summary)
		text, fm = body, true
	}
	if !titleLine {
		d.Body = text
		return d, fm, nil
	}
	trimmed := strings.TrimLeft(text, "\n")
	title, body, _ := strings.Cut(trimmed, "\n")
	if strings.HasPrefix(strings.TrimSpace(title), "|") {
		d.Title, d.Body = d.ID, trimmed
		return d, fm, nil
	}
	if strings.TrimSpace(body) == "" && !strings.HasPrefix(strings.TrimSpace(title), "#") {
		body = trimmed
	}
	d.Title, d.Body = strings.TrimSpace(strings.TrimPrefix(title, "#")), body
	return d, fm, nil
}

func validDate(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

const dateLayout = "2006-01-02"

type frontMatter struct {
	ID             string   `yaml:"id"`
	Version        string   `yaml:"version"`
	Status         string   `yaml:"status"`
	EffectiveFrom  string   `yaml:"effective_from"`
	EffectiveTo    string   `yaml:"effective_to"`
	Scope          []string `yaml:"scope"`
	RemovedColumns []string `yaml:"removed_columns"`
	Summary        string   `yaml:"summary"`
}

func parseFrontMatter(head string) (frontMatter, error) {
	var fm frontMatter
	dec := yaml.NewDecoder(strings.NewReader(head))
	dec.KnownFields(true)
	if err := dec.Decode(&fm); err != nil {
		return fm, fmt.Errorf("phần đầu: %w", err)
	}
	if v, err := strconv.Atoi(fm.Version); err != nil || v < 1 {
		return fm, fmt.Errorf("phần đầu: version %q phải là số nguyên ≥ 1", fm.Version)
	}
	switch fm.Status {
	case StatusApproved, StatusDraft, StatusNeedsReview, StatusSuperseded:
	default:
		return fm, fmt.Errorf("phần đầu: trạng thái %q không hợp lệ", fm.Status)
	}
	for _, s := range []string{fm.EffectiveFrom, fm.EffectiveTo} {
		if _, err := time.Parse(dateLayout, s); s != "" && err != nil {
			return fm, fmt.Errorf("phần đầu: ngày %q phải có dạng %s", s, dateLayout)
		}
	}
	if fm.EffectiveFrom != "" && fm.EffectiveTo != "" && fm.EffectiveTo <= fm.EffectiveFrom {
		return fm, fmt.Errorf("phần đầu: hết hiệu lực (%s) không sau ngày bắt đầu (%s)", fm.EffectiveTo, fm.EffectiveFrom)
	}
	return fm, nil
}

func WithBiTemporalFrontmatter(md, validFrom, validTo string) (string, error) {
	vf, vt := strings.TrimSpace(validFrom), strings.TrimSpace(validTo)
	if vf == "" && vt == "" {
		return md, nil
	}
	normalized := strings.ReplaceAll(strings.TrimPrefix(md, "\ufeff"), "\r\n", "\n")
	trimmed := strings.TrimLeft(normalized, "\n")
	var fm frontMatter
	body := normalized
	if rest, ok := strings.CutPrefix(trimmed, "---\n"); ok {
		rawHead, after, closed := strings.Cut(rest, "\n---\n")
		if !closed && strings.HasSuffix(rest, "\n---") {
			rawHead, after, closed = strings.TrimSuffix(rest, "\n---"), "", true
		}
		if closed {
			dec := yaml.NewDecoder(strings.NewReader(rawHead))
			dec.KnownFields(true)
			if err := dec.Decode(&fm); err != nil {
				return "", fmt.Errorf("phần đầu: %w", err)
			}
			body = strings.TrimLeft(after, "\n")
		}
	}
	if strings.TrimSpace(fm.Version) == "" {
		fm.Version = "1"
	}
	if strings.TrimSpace(fm.Status) == "" {
		fm.Status = StatusApproved
	}
	if vf != "" {
		fm.EffectiveFrom = vf
	}
	if vt != "" {
		fm.EffectiveTo = vt
	}
	encoded, err := yaml.Marshal(&fm)
	if err != nil {
		return "", fmt.Errorf("phần đầu: %w", err)
	}
	if _, err := parseFrontMatter(string(encoded)); err != nil {
		return "", err
	}
	return "---\n" + string(encoded) + "---\n\n" + body, nil
}
