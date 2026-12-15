package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/luannt2002/eais/evals"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout)) }

type caseKey struct {
	Suite string `json:"Bo"`
	ID    string `json:"Ma"`
}

type evalResult struct {
	caseKey
	Passed   bool `json:"Dat"`
	Unscored bool `json:"KhongCham"`
}

func run(args []string, w io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(w, "dùng: mcnemar <ket-qua.jsonl A> <ket-qua.jsonl B>")
		return 2
	}
	var sides [2]map[caseKey]evalResult
	for i, p := range args {
		m, err := loadResults(p)
		if err != nil {
			fmt.Fprintf(w, "%s: %v\n", p, err)
			return 2
		}
		sides[i] = m
	}
	var unmatched []caseKey
	for k := range sides[0] {
		if _, ok := sides[1][k]; !ok {
			unmatched = append(unmatched, k)
		}
	}
	for k := range sides[1] {
		if _, ok := sides[0][k]; !ok {
			unmatched = append(unmatched, k)
		}
	}
	if len(unmatched) > 0 {
		fmt.Fprintf(w, "hai tệp không cùng bộ câu: %d câu chỉ có ở một bên (vd %v)\n", len(unmatched), unmatched[0])
		return 2
	}
	var onlyA, onlyB []string
	pairs, skipped := 0, 0
	keys := slices.Collect(maps.Keys(sides[0]))
	slices.SortFunc(keys, func(a, b caseKey) int { return cmp.Or(cmp.Compare(a.Suite, b.Suite), cmp.Compare(a.ID, b.ID)) })
	for _, k := range keys {
		a, b := sides[0][k], sides[1][k]
		if a.Unscored || b.Unscored {
			skipped++
			continue
		}
		pairs++
		switch {
		case a.Passed && !b.Passed:
			onlyA = append(onlyA, k.Suite+"/"+k.ID)
		case b.Passed && !a.Passed:
			onlyB = append(onlyB, k.Suite+"/"+k.ID)
		}
	}
	if pairs == 0 {
		fmt.Fprintln(w, "không có cặp nào chấm được ở cả hai bên — rỗng không phải kết luận")
		return 2
	}
	fmt.Fprintf(w, "%d cặp (bỏ %d câu không chấm ở một bên) · b = A đạt, B trượt: %d · c = A trượt, B đạt: %d · p McNemar chính xác hai phía = %.4g\n",
		pairs, skipped, len(onlyA), len(onlyB), evals.McNemarExact(len(onlyA), len(onlyB)))
	fmt.Fprintf(w, "b: %v\nc: %v\n", onlyA, onlyB)
	return 0
}

func loadResults(path string) (map[caseKey]evalResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[caseKey]evalResult{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for n := 1; sc.Scan(); n++ {
		var r evalResult
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("dòng %d: %w", n, err)
		}
		if r.ID == "" {
			return nil, fmt.Errorf("dòng %d: thiếu Ma", n)
		}
		if _, ok := out[r.caseKey]; !ok {
			out[r.caseKey] = r
		}
	}
	return out, sc.Err()
}
