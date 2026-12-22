package ingestion_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/xuri/excelize/v2"
)

const packDir = "../../internal/testkit/pack"

const fontDir = "/usr/share/fonts/truetype/dejavu"

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func dataset(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("thiếu pdftotext (poppler) — bộ nạp PDF cần nó (ADR-0001 D4)")
	}
	if _, err := os.Stat(filepath.Join(fontDir, "DejaVuSans.ttf")); err != nil {
		t.Skip("thiếu font DejaVuSans để dựng PDF thử")
	}
	dir := t.TempDir()
	write(t, dir, "entities.json", `{"projects":[{"id":"PRJ-A","name":"Cầu A","aliases":["dự án A"]},{"id":"PRJ-B","name":"Đường B","aliases":["dự án B"]}],
"equipment":[
 {"id":"EX-03","type":"excavator","name":"Máy xúc EX-03","project":"PRJ-A","aliases":["máy 03","máy xúc 03","MX-03"],
  "source_ids":{"erp":"asset-8392","fuel_sensor":"EX003","site_report_form":"Machine 03","warehouse_slip":"EX-03"}},
 {"id":"RL-02","type":"roller","name":"Lu rung RL-02","project":"PRJ-A","aliases":["lu 02","lu rung 02"],"source_ids":{"warehouse_slip":"RL-02"}},
 {"id":"EX-07","type":"excavator","name":"Máy xúc EX-07","project":"PRJ-A","aliases":["máy xúc 07","máy 07"],"source_ids":{"warehouse_slip":"EX-07"}},
 {"id":"RL-07","type":"roller","name":"Lu rung RL-07","project":"PRJ-B","aliases":["lu 07","máy 07"],"source_ids":{"warehouse_slip":"RL-07"}}]}`)
	write(t, dir, "warehouse.csv", "record_id,slip_no,equipment_code,issue_date,quantity,unit\n"+
		"R-004,PX-0912,EX-03,2026-10-19,3850,L\n"+
		"R-016,PX-0913,RL-02,2026-10-19,\"1,2\",m3\n"+
		"R-021,PX-0999,EX-03,2026-10-19,,L\n"+
		"R-022,PX-0998,EX-99,2026-10-19,500,L\n"+
		"R-023,PX-0997,EX-03,2026-10-19,400000000,L\n"+
		"R-024,PX-0996,EX-03,2026-10-19,5,kg\n"+
		"R-025,PX-0995,EX03,2026-10-19,abc,L\n"+
		"R-026,PX-0994,EX-03,2026-10-19,khoảng 3 850,L\n"+
		"R-027,PX-0993,EX-03,2026-10-19,≈ 3 850,L\n")
	write(t, dir, "erp.json", `[{"record_id":"R-005","doc_no":"ERP-77812","asset_id":"asset-8392","posting_date":"2026-10-19","material":"DIESEL","quantity":"3900","uom":"L"}]`)
	write(t, dir, "sensor.csv", "record_id,device_id,date,consumed_l\nR-006,EX003,2026-10-19,3782\n")
	write(t, dir, "messages.jsonl", strings.Join([]string{
		`{"record_id":"R-001","sent_at":"2026-10-19T07:30:00+07:00","sender":"Hùng","text":"máy 03 sáng 2k"}`,
		`{"record_id":"R-002","sent_at":"2026-10-19T15:10:00+07:00","sender":"Hùng","text":"chiều thêm 2k"}`,
		`{"record_id":"R-017","sent_at":"2026-10-19T16:00:00+07:00","sender":"Lan","text":"lu 02 khoảng 1k2"}`,
		`{"record_id":"R-030","sent_at":"2026-10-19T17:00:00+07:00","sender":"Minh","text":"lấy thêm 3k"}`,
		`{"record_id":"R-031","sent_at":"2026-10-19T17:30:00+07:00","sender":"Lan","text":"máy 07 lấy 500 lít"}`,
		`{"record_id":"R-032","sent_at":"2026-10-19T18:00:00+07:00","sender":"Tuấn","text":"sáng nay 2k cho máy 03"}`,

		`{"record_id":"R-033","sent_at":"2026-10-19T18:10:00+07:00","sender":"Tuấn","text":"máy 03 đổ bể 2 500 lít"}`,
		`{"record_id":"R-034","sent_at":"2026-10-19T18:20:00+07:00","sender":"Tuấn","text":"máy 03 lô A 1 200 lít"}`,
		`{"record_id":"R-035","sent_at":"2026-10-19T18:30:00+07:00","sender":"Tuấn","text":"máy 03 sửa chữa 500 000 đồng"}`,
		`{"record_id":"R-036","sent_at":"2026-10-19T18:40:00+07:00","sender":"Tuấn","text":"máy 03 đổ bể #2 500 lít"}`,
		`{"record_id":"R-037","sent_at":"2026-10-19T18:50:00+07:00","sender":"Tuấn","text":"máy 03 đổ bể: 2 500 lít"}`,
		`{"record_id":"R-038","sent_at":"2026-10-19T19:00:00+07:00","sender":"Tuấn","text":"máy 3 850 lít, phiếu 912"}`,
		`{"record_id":"R-039","sent_at":"2026-10-19T19:10:00+07:00","sender":"Tuấn","text":"lu 2 850 lít ca 2"}`,
		`{"record_id":"R-040","sent_at":"2026-10-19T19:15:00+07:00","sender":"Tuấn","text":"máy 03 tiền xe 500 000 đồng"}`,
		`{"record_id":"R-043","sent_at":"2026-10-19T19:40:00+07:00","sender":"Tuấn","text":"máy 03 tổng số 3 850 lít"}`,
		`{"record_id":"R-044","sent_at":"2026-10-19T19:50:00+07:00","sender":"Tuấn","text":"máy 03 chạy 12 000 km"}`,
		`{"record_id":"R-041","sent_at":"2026-10-19T19:20:00+07:00","sender":"Tuấn","text":"3 850 lít cho máy 03"}`,
		`{"record_id":"R-042","sent_at":"2026-10-19T19:30:00+07:00","sender":"Tuấn","text":"` + string(rune(0x200B)) + `3 850 lít cho lu 02"}`,
	}, "\n")+"\n")

	x := excelize.NewFile()
	x.SetSheetName("Sheet1", "PhieuXuat")
	for i, row := range [][]any{{"record_id", "slip_no", "equipment_code", "issue_date", "quantity", "unit"}, {"R-040", "PX-0901", "EX-03", "2026-10-18", "2000", "L"}, {"R-045", "PX-0902", "EX-03", "2026-10-18", "≈ 2,6", "m3"}} {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := x.SetSheetRow("PhieuXuat", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := x.SaveAs(filepath.Join(dir, "warehouse.xlsx")); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "reports"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := fpdf.New("P", "mm", "A4", fontDir)
	p.AddUTF8Font("DejaVu", "", "DejaVuSans.ttf")
	p.AddPage()
	p.SetFont("DejaVu", "", 12)
	for _, l := range []string{"Báo cáo ngày 19/10/2026", "1. Machine 03 ≈ 4 m³", "2. Lu rung 02 khoảng 1 khối"} {
		p.Cell(0, 8, l)
		p.Ln(8)
	}
	if err := p.OutputFileAndClose(filepath.Join(dir, "reports", "2026-10-19.pdf")); err != nil {
		t.Fatal(err)
	}
	seedEmptyInputFiles(t, dir)
	return dir
}

func ingest(t *testing.T, dir string) ingestion.Result {
	t.Helper()
	rt, err := packloader.Load(packDir)
	if err != nil {
		t.Fatal(err)
	}
	sm, err := ingestion.LoadSources(filepath.Join(packDir, "sources.json"), rt)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ingestion.Ingest(context.Background(), dir, rt, sm, ingestion.PdfToText{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestIngestFiveFormatsToObservationsOrQuarantine(t *testing.T) {
	res := ingest(t, dataset(t))
	type want struct{ entity, metric, source, on, value string }
	wantObs := map[string]want{
		"warehouse.csv#R-004":      {"EX-03", "issued_fuel", "warehouse_slip", "2026-10-19", "3850"},
		"warehouse.csv#R-016":      {"RL-02", "issued_fuel", "warehouse_slip", "2026-10-19", "1200"},
		"warehouse.xlsx#R-040":     {"EX-03", "issued_fuel", "warehouse_slip", "2026-10-18", "2000"},
		"warehouse.xlsx#R-045":     {"EX-03", "issued_fuel", "warehouse_slip", "2026-10-18", "2600"},
		"erp.json#R-005":           {"EX-03", "issued_fuel", "erp", "2026-10-19", "3900"},
		"sensor.csv#R-006":         {"EX-03", "measured_consumption", "fuel_sensor", "2026-10-19", "3782"},
		"messages.jsonl#R-001":     {"EX-03", "reported_fuel", "chat_message", "2026-10-19", "2000"},
		"messages.jsonl#R-002":     {"EX-03", "reported_fuel", "chat_message", "2026-10-19", "2000"},
		"messages.jsonl#R-017":     {"RL-02", "reported_fuel", "chat_message", "2026-10-19", "1200"},
		"messages.jsonl#R-032":     {"EX-03", "reported_fuel", "chat_message", "2026-10-19", "2000"},
		"reports/2026-10-19.pdf#1": {"EX-03", "reported_fuel", "site_report_form", "2026-10-19", "4000"},
		"reports/2026-10-19.pdf#2": {"RL-02", "reported_fuel", "site_report_form", "2026-10-19", "1000"},

		"warehouse.csv#R-026": {"EX-03", "issued_fuel", "warehouse_slip", "2026-10-19", "3850"},
		"warehouse.csv#R-027": {"EX-03", "issued_fuel", "warehouse_slip", "2026-10-19", "3850"},

		"messages.jsonl#R-041": {"EX-03", "reported_fuel", "chat_message", "2026-10-19", "3850"},
		"messages.jsonl#R-042": {"RL-02", "reported_fuel", "chat_message", "2026-10-19", "3850"},
	}
	wantQ := map[string]string{
		"warehouse.csv#R-021":  ingestion.ReasonMissingValue,
		"warehouse.csv#R-022":  ingestion.ReasonUnknownEntity,
		"warehouse.csv#R-023":  ingestion.ReasonOutOfRange,
		"warehouse.csv#R-024":  ingestion.ReasonUnitDimension,
		"warehouse.csv#R-025":  ingestion.ReasonUnparseable,
		"messages.jsonl#R-030": ingestion.ReasonUnknownEntity,
		"messages.jsonl#R-031": ingestion.ReasonAmbiguousEntity,

		"messages.jsonl#R-033": ingestion.ReasonUnparseable,
		"messages.jsonl#R-034": ingestion.ReasonUnparseable,
		"messages.jsonl#R-036": ingestion.ReasonUnparseable,
		"messages.jsonl#R-037": ingestion.ReasonUnparseable,

		"messages.jsonl#R-035": ingestion.ReasonMissingValue,
		"messages.jsonl#R-040": ingestion.ReasonMissingValue,

		"messages.jsonl#R-038": ingestion.ReasonUnparseable,
		"messages.jsonl#R-039": ingestion.ReasonUnparseable,
		"messages.jsonl#R-043": ingestion.ReasonUnparseable,

		"messages.jsonl#R-044": ingestion.ReasonUnitDimension,
	}

	wantDetail := map[string]string{
		"messages.jsonl#R-033": "nhóm nghìn", "messages.jsonl#R-034": "nhóm nghìn", "messages.jsonl#R-036": "nhóm nghìn",
		"messages.jsonl#R-037": "nhóm nghìn", "messages.jsonl#R-038": "nhóm nghìn", "messages.jsonl#R-039": "nhóm nghìn",
		"messages.jsonl#R-043": "nhóm nghìn",
	}
	seen := map[string]int{}
	for _, o := range res.Observations {
		seen[o.Key]++
		w, ok := wantObs[o.Key]
		if !ok {
			t.Errorf("quan sát thừa %s (%s %s)", o.Key, o.Entity, o.Value.Number)
			continue
		}
		got := want{o.Entity, o.Metric, o.Source, o.On.Format("2006-01-02"), o.Value.Number}
		if got != w || o.Value.Unit != "L" {
			t.Errorf("%s = %+v %s, muốn %+v L", o.Key, got, o.Value.Unit, w)
		}
	}
	for _, q := range res.Quarantined {
		seen[q.Key]++
		if w, ok := wantQ[q.Key]; !ok || w != q.Reason {
			t.Errorf("cách ly %s lý do %s (%s), muốn %q", q.Key, q.Reason, q.Detail, w)
		}
		if w := wantDetail[q.Key]; !strings.Contains(q.Detail, w) {
			t.Errorf("cách ly %s: chi tiết %q phải nói về %q", q.Key, q.Detail, w)
		}
	}

	for k := range wantObs {
		if seen[k] != 1 {
			t.Errorf("%s xuất hiện %d lần, muốn đúng 1", k, seen[k])
		}
	}
	for k := range wantQ {
		if seen[k] != 1 {
			t.Errorf("%s xuất hiện %d lần, muốn đúng 1", k, seen[k])
		}
	}
	for _, o := range res.Observations {
		if o.Key == "messages.jsonl#R-002" && !strings.Contains(o.Note, "kế thừa") {
			t.Errorf("R-002 phải ghi dấu thiết bị kế thừa, Note = %q", o.Note)
		}
		if o.Key == "messages.jsonl#R-017" && !o.Value.Approx {
			t.Errorf("R-017 'khoảng 1k2' phải là số ước lượng")
		}

		switch o.Key {
		case "warehouse.csv#R-027", "warehouse.xlsx#R-045", "reports/2026-10-19.pdf#1":
			if !o.Value.Approx {
				t.Errorf("%s có dấu ≈ phải là số ước lượng", o.Key)
			}
		case "warehouse.csv#R-004", "warehouse.xlsx#R-040":
			if o.Value.Approx {
				t.Errorf("%s không có dấu ước lượng mà approx = true", o.Key)
			}
		}
	}
}

func TestDuplicateKeyRecordQuarantined(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "entities.json", `{"projects":[{"id":"PRJ-A","name":"Cầu A"}],
"equipment":[{"id":"EX-03","name":"Máy xúc EX-03","project":"PRJ-A","source_ids":{"warehouse_slip":"EX-03"}}]}`)
	write(t, dir, "warehouse.csv", "record_id,equipment_code,issue_date,quantity,unit\n"+
		"R-1,EX-03,2026-10-19,100,L\n"+
		"R-1,EX-03,2026-10-19,100,L\n"+
		",EX-03,2026-10-19,200,L\n"+
		",EX-03,2026-10-19,300,L\n"+
		"R-2,EX-03,2026-10-19,50,L\n")
	seedEmptyInputFiles(t, dir)
	res := ingest(t, dir)
	obs := map[string]string{}
	for _, o := range res.Observations {
		obs[o.Key] = o.Value.Number
	}
	if len(obs) != 3 || obs["warehouse.csv#R-1"] != "100" || obs["warehouse.csv#"] != "200" || obs["warehouse.csv#R-2"] != "50" {
		t.Errorf("quan sát = %v, muốn bản ĐẦU của mỗi khoá: R-1=100, (rỗng)=200, R-2=50", obs)
	}
	var q []string
	for _, x := range res.Quarantined {
		q = append(q, x.Key+" "+x.Reason)
	}
	if len(q) != 2 || q[0] != "warehouse.csv# duplicate" || q[1] != "warehouse.csv#R-1 duplicate" {
		t.Errorf("cách ly = %q, muốn hai bản sau vào cách ly lý do duplicate", q)
	}
	ids := map[string]struct{}{}
	for _, f := range res.Facts() {
		if _, dup := ids[f.ID]; dup {
			t.Errorf("id fact trùng %s: khoá chính facts (tenant, id) sẽ va chạm", f.ID)
		}
		ids[f.ID] = struct{}{}
	}
}

type fakePDFExtractor map[string]string

func (p fakePDFExtractor) PDFText(path string) (string, error) { return p[filepath.Base(path)], nil }

func TestDeclaredSourceMissingFileStopsIngest(t *testing.T) {
	dir, sm, rt := loadCustomSchema(t, customSchemaYAML)
	if err := os.Remove(filepath.Join(dir, "xuat.csv")); err != nil {
		t.Fatal(err)
	}
	_, err := ingestion.Ingest(context.Background(), dir, rt, sm, nil)
	if err == nil || contracts.FaultOf(err) != contracts.FaultData || !strings.Contains(err.Error(), "warehouse_slip") || !strings.Contains(err.Error(), "xuat.csv") {
		t.Fatalf("thiếu tệp của nguồn warehouse_slip: lỗi = %v (nhãn %q), muốn lỗi dữ liệu nêu nguồn và tệp", err, contracts.FaultOf(err))
	}
}

func TestMissingRequiredInputFileStopsIngest(t *testing.T) {
	ba := strings.Replace(customSchemaYAML, "files: [{path: xuat.csv, format: csv}]",
		"files: [{path: xuat.csv, format: csv}, {path: xuat.json, format: json}, {path: xuat2.csv, format: csv}]", 1)
	for _, c := range []struct {
		name, sources, missing string
		stop                   bool
	}{
		{"mất tệp giữa", ba, "xuat.json", true},
		{"mất tệp cuối", ba, "xuat2.csv", true},
		{"tệp optional vắng", strings.Replace(ba, "{path: xuat.json, format: json}", "{path: xuat.json, format: json, optional: true}", 1), "xuat.json", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, sm, rt := loadCustomSchema(t, c.sources)
			write(t, dir, "xuat.json", "[]")
			write(t, dir, "xuat2.csv", "record_id,ma,ngay,luong\n")
			if err := os.Remove(filepath.Join(dir, c.missing)); err != nil {
				t.Fatal(err)
			}
			_, err := ingestion.Ingest(context.Background(), dir, rt, sm, nil)
			if c.stop && (err == nil || contracts.FaultOf(err) != contracts.FaultData || !strings.Contains(err.Error(), "thiếu tệp "+c.missing+" ")) {
				t.Fatalf("mất %s: lỗi = %v (nhãn %q), muốn dừng với lỗi dữ liệu nêu đúng tệp", c.missing, err, contracts.FaultOf(err))
			}
			if !c.stop && err != nil {
				t.Fatalf("mất %s (optional): lỗi = %v, muốn nạp được", c.missing, err)
			}
		})
	}
}

func TestEmptyStructuredFileStopsIngest(t *testing.T) {
	const xlsxMap = `entities_file: danh-muc.json
entity_lists: [{list: orders, type: order}]
sources:
  - {type: warehouse_slip, metric: issued_fuel, files: [{path: xuat.xlsx, format: xlsx, sheet: S}], fields: {record_id: record_id, entity: ma, date: ngay, quantity: luong}, default_unit: L, entity_namespace: kho}
`
	const pdfMap = `entities_file: danh-muc.json
entity_lists: [{list: orders, type: order}]
free_text_entity: {type: order, label: đơn hàng}
sources:
  - {type: site_report_form, metric: reported_fuel, files: [{path: "bc/*.pdf", format: pdf_lines}], default_unit: L, free_text: true}
`
	for _, c := range []struct {
		name, sources string
		prep          func(dir string)
		x             fakePDFExtractor
		stop          bool
	}{
		{"csv 0 byte", customSchemaYAML, func(dir string) { write(t, dir, "xuat.csv", "") }, nil, true},
		{"csv chỉ tiêu đề", customSchemaYAML, func(dir string) { write(t, dir, "xuat.csv", "record_id,ma,ngay,luong\n") }, nil, false},
		{"jsonl 0 byte", customSchemaYAML, func(dir string) { write(t, dir, "tin.jsonl", "") }, nil, false},
		{"trang tính trống", xlsxMap, func(dir string) { xlsx(t, dir, "xuat.xlsx", "S") }, nil, true},
		{"trang tính chỉ tiêu đề", xlsxMap, func(dir string) { xlsx(t, dir, "xuat.xlsx", "S", "record_id", "ma", "ngay", "luong") }, nil, false},
		{"PDF không có chữ", pdfMap, func(dir string) { write(t, dir, "bc/2026-10-19.pdf", "%PDF") }, fakePDFExtractor{"2026-10-19.pdf": "\f\n"}, true},
		{"glob chưa khớp tệp nào", pdfMap, func(string) {}, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, sm, rt := loadCustomSchema(t, c.sources)
			c.prep(dir)
			_, err := ingestion.Ingest(context.Background(), dir, rt, sm, c.x)
			if c.stop && (err == nil || contracts.FaultOf(err) != contracts.FaultData) {
				t.Fatalf("lỗi = %v (nhãn %q), muốn dừng với lỗi dữ liệu", err, contracts.FaultOf(err))
			}
			if !c.stop && err != nil {
				t.Fatalf("lỗi = %v, muốn nạp được", err)
			}
		})
	}
}

func TestRowWithExtraCellsQuarantined(t *testing.T) {
	dir, sm, rt := loadCustomSchema(t, customSchemaYAML)
	write(t, dir, "xuat.csv", "record_id,ma,ngay,luong\nR-1,SO-1,2026-10-19,4,1\nR-2,SO-1,2026-10-19,5,,\n")
	res, err := ingestion.Ingest(context.Background(), dir, rt, sm, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(res)
	if q := got["xuat.csv#R-1"]; !strings.HasPrefix(q, ingestion.ReasonUnparseable+": ") || !strings.Contains(q, `"1"`) {
		t.Errorf("R-1 \"4,1\": kết cục %q, muốn cách ly unparseable nêu ô thừa \"1\"", q)
	}
	if got["xuat.csv#R-2"] != "DH-1 5" {
		t.Errorf("R-2 có ô thừa rỗng: kết cục %q, muốn quan sát DH-1 5", got["xuat.csv#R-2"])
	}
}

func TestMalformedPDFLineQuarantined(t *testing.T) {
	dir, sm, rt := loadCustomSchema(t, `entities_file: danh-muc.json
entity_lists: [{list: orders, type: order}]
free_text_entity: {type: order, label: đơn hàng}
sources:
  - {type: site_report_form, metric: reported_fuel, files: [{path: "bc/*.pdf", format: pdf_lines}], default_unit: L, free_text: true}
`)
	write(t, dir, "bc/2026-10-19.pdf", "%PDF")
	write(t, dir, "bc/2026-10-20.pdf", "%PDF")
	x := fakePDFExtractor{
		"2026-10-19.pdf": "Báo cáo ngày 19/10/2026\n1. đơn đá 300 lít\nđơn cát thêm 50 lít\n\n3) đơn đá 20 lít\n2. đơn cát 10 lít\n\f",
		"2026-10-20.pdf": "1. đơn đá 300 lít\n",
	}
	res, err := ingestion.Ingest(context.Background(), dir, rt, sm, x)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"bc/2026-10-19.pdf#1":  "DH-2 300",
		"bc/2026-10-19.pdf#2":  "DH-1 10",
		"bc/2026-10-19.pdf#L3": ingestion.ReasonUnparseable + `: dòng "đơn cát thêm 50 lít" không theo mẫu "<n>. <chữ>" của báo cáo ngày`,
		"bc/2026-10-19.pdf#L5": ingestion.ReasonUnparseable + `: dòng "3) đơn đá 20 lít" không theo mẫu "<n>. <chữ>" của báo cáo ngày`,
		"bc/2026-10-20.pdf#1":  "DH-2 300",
	}
	got := outcomes(res)
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: kết cục %q, muốn %q", k, got[k], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("kết cục = %v, muốn đúng %d khoá (tiêu đề không là bản ghi)", got, len(want))
	}
}

func xlsx(t *testing.T, dir, name, sheet string, header ...any) {
	t.Helper()
	f := excelize.NewFile()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		t.Fatal(err)
	}
	if len(header) > 0 {
		if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func outcomes(res ingestion.Result) map[string]string {
	out := map[string]string{}
	for _, o := range res.Observations {
		out[o.Key] += o.Entity + " " + o.Value.Number
	}
	for _, q := range res.Quarantined {
		out[q.Key] += q.Reason + ": " + q.Detail
	}
	return out
}

func seedEmptyInputFiles(t *testing.T, dir string) {
	t.Helper()
	for name, body := range map[string]string{"warehouse.json": "[]", "erp.json": "[]", "sensor.csv": "record_id\n", "invoices.csv": "record_id\n", "messages.jsonl": ""} {
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			write(t, dir, name, body)
		}
	}
	for name, sheet := range map[string]string{"warehouse.xlsx": "PhieuXuat", "excel_summary.xlsx": "TongHop"} {
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			xlsx(t, dir, name, sheet, "record_id")
		}
	}
}

func TestSummarizeQuarantineGroupsAndSuggestsActions(t *testing.T) {
	items := []ingestion.Quarantine{
		{Key: "r1", Source: "erp.csv", Reason: "missing_unit"},
		{Key: "r2", Source: "erp.csv", Reason: "missing_unit"},
		{Key: "r3", Source: "erp.csv", Reason: "missing_unit"},
		{Key: "r4", Source: "erp.csv", Reason: "missing_unit"},
		{Key: "r5", Source: "zalo.jsonl", Reason: "possible_duplicate"},
	}
	digest := ingestion.SummarizeQuarantine(items)
	if digest.Total != 5 || len(digest.Groups) != 2 {
		t.Fatalf("unexpected digest summary: %+v", digest)
	}
	if digest.Groups[0].Count != 4 || len(digest.Groups[0].SampleKeys) != 3 {
		t.Fatalf("expected group 0 count=4 sample_keys=3, got %+v", digest.Groups[0])
	}
	if !strings.Contains(digest.Groups[0].SuggestedAction, "unit_default") {
		t.Fatalf("expected actionable unit_default hint, got %q", digest.Groups[0].SuggestedAction)
	}

	many := make([]ingestion.Quarantine, 65)
	longKey := strings.Repeat("k", 200)
	for i := range many {
		many[i] = ingestion.Quarantine{Key: longKey, Source: "s.csv", Reason: fmt.Sprintf("err_%d", i)}
	}
	capped := ingestion.SummarizeQuarantine(many)
	if capped.Total != 65 || len(capped.Groups) != 50 {
		t.Fatalf("expected total=65 groups=50, got total=%d groups=%d", capped.Total, len(capped.Groups))
	}
	if len([]rune(capped.Groups[0].SampleKeys[0])) != 120 {
		t.Fatalf("expected sample key clipped to 120 runes, got %d", len([]rune(capped.Groups[0].SampleKeys[0])))
	}
}
