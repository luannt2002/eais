package ingestion_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
)

func TestDuplicateRecordAcrossTwoFilesCountedOnce(t *testing.T) {
	dir, sm, rt := loadCustomSchema(t, strings.Replace(customSchemaYAML, "files: [{path: xuat.csv, format: csv}]",
		"files: [{path: xuat.csv, format: csv}, {path: xuat.json, format: json}]", 1))
	write(t, dir, "xuat.csv", "record_id,ma,ngay,luong\nR-1,SO-1,2026-10-19,120\nR-3,SO-2,2026-10-19,50\n")
	write(t, dir, "xuat.json", `[{"record_id":"R-1","ma":"SO-1","ngay":"2026-10-19","luong":"120"},
 {"record_id":"R-3","ma":"SO-2","ngay":"2026-10-19","luong":"60"},
 {"record_id":"R-4","ma":"SO-1","ngay":"2026-10-19","luong":"120"}]`)
	res, err := ingestion.Ingest(context.Background(), dir, rt, sm, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(res)
	want := map[string]string{
		"xuat.csv#R-1":  "DH-1 120",
		"xuat.json#R-1": ingestion.ReasonDuplicate + ": cùng loại nguồn, ngày, mã nguồn và nội dung với xuat.csv#R-1 (bản ghi xuất ở hai tệp, chỉ tính một lần)",
		"xuat.csv#R-3":  "DH-2 50",
		"xuat.json#R-3": "DH-2 60",
		"xuat.json#R-4": "DH-1 120",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: kết cục %q, muốn %q", k, got[k], w)
		}
	}
}

func TestResentMessageWithinWindowNotDoubleCounted(t *testing.T) {
	dir, sm, rt := loadCustomSchema(t, customSchemaYAML)
	write(t, dir, "tin.jsonl", strings.Join([]string{
		`{"record_id":"T-0","sent_at":"2026-10-19T08:05:00+07:00","sender":"Minh","text":"đơn đá 300 lít"}`,
		`{"record_id":"T-1","sent_at":"2026-10-19T08:00:00+07:00","sender":"Lan","text":"đơn đá 300 lít"}`,
		`{"record_id":"T-5","sent_at":"2026-10-19T08:01:00+07:00","sender":"Lan","text":"đơn đá 200 lít"}`,
		`{"record_id":"T-6","sent_at":"2026-10-19T08:02:00+07:00","sender":"Lan","text":"đơn cát 300 lít"}`,
		`{"record_id":"T-3","sent_at":"2026-10-19T09:30:00+07:00","sender":"Minh","text":"đơn đá 300 lít"}`,
		`{"record_id":"T-4","sent_at":"2026-10-19T10:30:00+07:00","sender":"Minh","text":"đơn đá 300 lít"}`,
		`{"record_id":"T-7","sent_at":"2026-10-19T10:31:00+07:00","sender":"Lan","text":"đơn đá 300 lít"}`,
		`{"record_id":"T-8","sent_at":"2026-10-20T08:01:00+07:00","sender":"Lan","text":"đơn đá 300 lít"}`,
	}, "\n")+"\n")
	res, err := ingestion.Ingest(context.Background(), dir, rt, sm, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(res)
	held := func(prev string) string {
		return ingestion.ReasonPossibleDuplicate + ": nghi gửi lại tin.jsonl#" + prev
	}
	want := map[string]string{
		"tin.jsonl#T-1": "DH-2 300", "tin.jsonl#T-0": held("T-1"), "tin.jsonl#T-5": "DH-2 200", "tin.jsonl#T-6": "DH-1 300",
		"tin.jsonl#T-3": "DH-2 300", "tin.jsonl#T-4": held("T-3"), "tin.jsonl#T-7": held("T-4"), "tin.jsonl#T-8": "DH-2 300",
	}
	for k, w := range want {
		if !strings.HasPrefix(got[k], w) {
			t.Errorf("%s: kết cục %q, muốn bắt đầu bằng %q", k, got[k], w)
		}
	}
}

func TestDeduplicatorApplyTR3CrossSourceAndWindow(t *testing.T) {
	d := ingestion.NewDeduplicator(60 * time.Minute)
	base := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	res := ingestion.Result{
		Observations: []ingestion.Observation{
			{Key: "k1", Tenant: "t1", Source: "src_a", Metric: "m1", Entity: "e1", On: base, SentAt: base, Value: contracts.Value{Kind: contracts.ValueNumber, Number: "10", Unit: "L"}},
			{Key: "k2", Tenant: "t1", Source: "src_b", Metric: "m1", Entity: "e1", On: base, SentAt: base.Add(10 * time.Minute), Value: contracts.Value{Kind: contracts.ValueNumber, Number: "10", Unit: "L"}},
			{Key: "k3", Tenant: "t1", Source: "src_a", Metric: "m1", Entity: "e1", On: base, SentAt: base.Add(40 * time.Minute), Value: contracts.Value{Kind: contracts.ValueNumber, Number: "10", Unit: "L"}},
			{Key: "k4", Tenant: "t1", Source: "src_a", Metric: "m1", Entity: "e1", On: base, SentAt: base.Add(120 * time.Minute), Value: contracts.Value{Kind: contracts.ValueNumber, Number: "10", Unit: "L"}},
		},
	}
	d.ApplyTR3(&res)
	if len(res.Quarantined) != 1 || res.Quarantined[0].Key != "k3" {
		t.Fatalf("expected only k3 quarantined (cross-source k2 and non-cascading k4 kept), got %+v", res.Quarantined)
	}
	if len(res.Observations) != 3 {
		t.Fatalf("expected 3 kept observations, got %d", len(res.Observations))
	}
}
