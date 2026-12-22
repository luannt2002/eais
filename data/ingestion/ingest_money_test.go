package ingestion_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/internal/packloader"
)

const moneySourcesYAML = `entities_file: entities.json
entity_lists:
  - {list: equipment, type: equipment}
sources:
  - type: invoice
    metric: billed_fuel
    files: [{path: bill.csv, format: csv}, {path: bill.xlsx, format: xlsx, sheet: S}]
    fields: {record_id: record_id, entity: code, date: day, quantity: amount}
    default_unit: VND
    entity_namespace: kho
`

func moneyRuntime(t *testing.T) (string, ingestion.SourceMap, *packloader.Runtime) {
	t.Helper()
	pack := t.TempDir()
	entries, err := os.ReadDir(packDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(packDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if e.Name() == "metrics.json" {
			s := string(b)
			i := strings.LastIndex(s, `"unit": "L"`)
			s = s[:i] + `"unit": "VND"` + s[i+len(`"unit": "L"`):]
			s = strings.Replace(s, `"max": "50000"`, `"max": "100000000000"`, 1)
			b = []byte(s)
		}
		write(t, pack, e.Name(), string(b))
	}
	rt, err := packloader.Load(pack)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, dir, "sources.yaml", moneySourcesYAML)
	write(t, dir, "entities.json", `{"equipment":[{"id":"EX-03","name":"Máy xúc EX-03","source_ids":{"kho":"EX-03"}}]}`)
	sm, err := ingestion.LoadSources(filepath.Join(dir, "sources.yaml"), rt)
	if err != nil {
		t.Fatal(err)
	}
	return dir, sm, rt
}

func moneyTotal(t *testing.T, res ingestion.Result) *big.Rat {
	t.Helper()
	sum := new(big.Rat)
	for _, o := range res.Observations {
		r, ok := new(big.Rat).SetString(o.Value.Number)
		if !ok {
			t.Fatalf("%s: số %q không phải số thập phân", o.Key, o.Value.Number)
		}
		sum.Add(sum, r)
	}
	return sum
}

func ingestMoneyRows(t *testing.T, rows string) ingestion.Result {
	t.Helper()
	dir, sm, rt := moneyRuntime(t)
	write(t, dir, "bill.csv", "record_id,code,day,amount\n"+rows)
	xlsx(t, dir, "bill.xlsx", "S", "record_id", "code", "day", "amount")
	res, err := ingestion.Ingest(context.Background(), dir, rt, sm, nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

const mixedMoneyRows = "A1,EX-03,2026-10-19,1.250.000 đ\n" +
	"A2,EX-03,2026-10-19,\"1,25tr\"\n" +
	"A3,EX-03,2026-10-19,1250k\n" +
	"A4,EX-03,2026-10-19,1250000 vnd\n"

func TestStudyCase_MixedVNMoneyFile_NoRowIsSilentlyLostOrMisSummed(t *testing.T) {
	res := ingestMoneyRows(t, mixedMoneyRows)
	if got := len(res.Observations) + len(res.Quarantined); got != 4 {
		t.Fatalf("every input row must be either an observation or quarantined, got %d of 4: %+v", got, outcomes(res))
	}
	one := big.NewRat(1250000, 1)
	for _, o := range res.Observations {
		r, ok := new(big.Rat).SetString(o.Value.Number)
		if !ok || r.Cmp(one) != 0 {
			t.Errorf("%s parsed to %q, every row in this file is exactly 1.250.000 VND", o.Key, o.Value.Number)
		}
	}
}

func TestStudyCase_MixedVNMoneyFile_SumsExactlyToTheDong(t *testing.T) {
	res := ingestMoneyRows(t, mixedMoneyRows)
	if len(res.Quarantined) != 0 {
		t.Errorf("all four spellings of 1.250.000 VND must parse, quarantined: %+v", outcomes(res))
	}
	if got, want := moneyTotal(t, res), big.NewRat(5000000, 1); got.Cmp(want) != 0 {
		t.Errorf("total = %v, want %v", got, want)
	}
}

func TestStudyCase_RowsMissingAmountOrDuplicatedInWindow_AreQuarantinedNotSummed(t *testing.T) {
	res := ingestMoneyRows(t, "A1,EX-03,2026-10-19,1250k\n"+
		"A1,EX-03,2026-10-19,1250k\n"+
		"A2,EX-03,2026-10-19,\n"+
		"A3,EX-03,2026-10-19,không rõ\n"+
		"A4,EX-03,2026-10-19,\"2,5tr\"\n")
	if got, want := moneyTotal(t, res), big.NewRat(3750000, 1); got.Cmp(want) != 0 {
		t.Errorf("total = %v, want %v (duplicate A1 must not be added twice): %+v", got, want, outcomes(res))
	}
	reasons := map[string]int{}
	for _, q := range res.Quarantined {
		reasons[q.Reason]++
	}
	if len(res.Quarantined) != 3 || reasons["duplicate"] != 1 {
		t.Errorf("want 3 quarantined incl. 1 duplicate, got %v", reasons)
	}
}

func TestStudyCase_ZeroWidthAndConfusableDigits_NeverSilentlyMisSumOrDodgeDedupe(t *testing.T) {
	res := ingestMoneyRows(t, "B1,EX-03,2026-10-19,1250k\n"+
		"B\u200b1,EX-03,2026-10-19,1250k\n"+
		"B2,EX-03,2026-10-19,1\u200b250k\n"+
		"B3,EX-03,2026-10-19,１２５０k\n"+
		"B4,EX-03,2026-10-19,1２50k\n"+
		"B5,EX-03,2026-10-19,\u200d1250k\n"+
		"B6,EX-03,2026-10-19,1250k\ufeff\n")
	if got := len(res.Observations) + len(res.Quarantined); got != 7 {
		t.Fatalf("every row must be accounted for, got %d: %+v", got, outcomes(res))
	}
	one := big.NewRat(1250000, 1)
	for _, o := range res.Observations {
		if r, ok := new(big.Rat).SetString(o.Value.Number); !ok || r.Cmp(one) != 0 {
			t.Errorf("%q parsed to %q: a hidden character changed the amount", o.Key, o.Value.Number)
		}
	}
	for _, o := range res.Observations {
		if strings.ContainsAny(o.Key, "\u200b\u200d\ufeff") {
			t.Errorf("observation key %q kept an invisible character", o.Key)
		}
	}
	dupRecovered := false
	for _, q := range res.Quarantined {
		if q.Reason == "duplicate" {
			dupRecovered = true
		}
	}
	if !dupRecovered {
		t.Errorf("record_id %q (zero-width) must dedupe against B1, otherwise the same bill is summed twice: %+v", "B\u200b1", outcomes(res))
	}
}

func TestStudyCase_TenThousandBadRows_QuarantineDigestStaysBoundedAndActionable(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&sb, "Đơn-hàng-lỗi-%s-%d,EX-03,2026-10-19,không rõ số tiền\n", strings.Repeat("ệ", 150), i)
	}
	res := ingestMoneyRows(t, sb.String())
	if len(res.Observations) != 0 || len(res.Quarantined) != 10000 {
		t.Fatalf("obs=%d quarantined=%d, want 0 / 10000", len(res.Observations), len(res.Quarantined))
	}
	digest := ingestion.SummarizeQuarantine(res.Quarantined)
	if digest.Total != 10000 {
		t.Errorf("digest total = %d", digest.Total)
	}
	if len(digest.Groups) == 0 || len(digest.Groups) > 50 {
		t.Fatalf("groups = %d, want 1..50", len(digest.Groups))
	}
	for _, g := range digest.Groups {
		if len(g.SampleKeys) > 3 {
			t.Errorf("group %q has %d sample keys", g.Reason, len(g.SampleKeys))
		}
		for _, k := range g.SampleKeys {
			if n := len([]rune(k)); n > 120 || !utf8.ValidString(k) {
				t.Errorf("sample key not clipped on a rune boundary: %d runes valid=%v", n, utf8.ValidString(k))
			}
		}
		if strings.TrimSpace(g.SuggestedAction) == "" || !strings.Contains(strings.ToLower(g.SuggestedAction), "yaml") {
			t.Errorf("group %q needs a Vietnamese YAML fix hint, got %q", g.Reason, g.SuggestedAction)
		}
	}
	out, err := json.Marshal(digest)
	if err != nil || len(out) > 16*1024 {
		t.Errorf("digest JSON must stay small, got %d bytes err=%v", len(out), err)
	}
}
