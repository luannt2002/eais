package meta

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

func ReadFS(fsys fs.FS, label string) (m Meta, loc *time.Location, problems []string, err error) {
	if err := DecodeStrictFS(fsys, "pack.yaml", filepath.Join(label, "pack.yaml"), &m); err != nil {
		return m, nil, nil, err
	}
	problems = append(problems, validateMetaFields(m)...)
	problems = append(problems, validateRerankThresholds(m)...)
	problems = append(problems, validateRAGConfig(m)...)
	problems = append(problems, validateAnswerMode(m)...)
	if m.AnswerPrompt != "" {
		if !m.AnswerModel {
			problems = append(problems, "pack.yaml: answer_prompt cần answer_model: true")
		}
		var pp []string
		m.Prompt, pp = readPromptFS(fsys, label, m.AnswerPrompt)
		problems = append(problems, pp...)
	}
	loc, lerr := time.LoadLocation(m.Timezone)
	if m.Timezone == "" || lerr != nil {
		problems = append(problems, fmt.Sprintf("pack.yaml: timezone %q không hợp lệ", m.Timezone))
	}
	return m, loc, problems, nil
}

func readPromptFS(fsys fs.FS, label, name string) (*AnswerPrompt, []string) {
	isPackFile := name == "pack.yaml" || name == "pack.json"
	isValidExt := strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".yaml")
	if filepath.Base(name) != name || !isValidExt || isPackFile {
		return nil, []string{fmt.Sprintf("pack.yaml: answer_prompt %q phải là tên một tệp .json/.yaml nằm ngay trong thư mục pack (để băm vào pack_version)", name)}
	}
	var p AnswerPrompt
	if err := DecodeStrictFS(fsys, name, filepath.Join(label, name), &p); err != nil {
		return nil, []string{"answer_prompt: " + err.Error()}
	}
	var problems []string
	if strings.TrimSpace(p.Version) == "" || strings.TrimSpace(p.Role) == "" {
		problems = append(problems, name+": lời dặn S8 cần version và role")
	}
	if _, err := time.Parse(time.DateOnly, p.EffectiveFrom); err != nil {
		problems = append(problems, fmt.Sprintf("%s: effective_from %q phải là ngày YYYY-MM-DD", name, p.EffectiveFrom))
	}
	return &p, problems
}

func openPackEntry(fsys fs.FS, name string) (fs.File, error) {
	if strings.HasSuffix(name, ".yaml") {
		alt := strings.TrimSuffix(name, ".yaml") + ".json"
		if f, err := fsys.Open(alt); err == nil {
			return f, nil
		}
	}
	f, err := fsys.Open(name)
	if err == nil {
		return f, nil
	}
	if strings.HasSuffix(name, ".json") {
		alt := strings.TrimSuffix(name, ".json") + ".yaml"
		if f2, err2 := fsys.Open(alt); err2 == nil {
			return f2, nil
		}
	}
	return nil, err
}

func DecodeStrictFS(fsys fs.FS, name, displayPath string, out any) error {
	f, err := openPackEntry(fsys, name)
	if err != nil {
		return fmt.Errorf("%s: %w", displayPath, err)
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s: tệp rỗng", displayPath)
		}
		return fmt.Errorf("%s: %w", displayPath, err)
	}
	return nil
}

func HashFS(fsys fs.FS) (string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return "", err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && (strings.HasSuffix(e.Name(), ".json") || strings.HasSuffix(e.Name(), ".yaml")) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return "", err
		}
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
