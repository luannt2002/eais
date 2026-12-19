package rag

import (
	"context"
	"errors"
	"github.com/luannt2002/eais/core/contracts"
	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
	"github.com/luannt2002/eais/intelligence/rag/parse"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func dinhMuc(id string, version int, status, from, to, mayXuc string) Document {
	return Document{ID: id, Tenant: "a", Title: "Định mức nhiên liệu thiết bị", ACL: []string{"site_supervisor"},
		Version: version, Status: status, EffectiveFrom: from, EffectiveTo: to,
		Body: "Máy xúc bánh xích 1,2 m³: định mức " + mayXuc + " L/giờ máy, dung sai +15%.\n" +
			"Máy ủi: định mức 21 L/giờ máy (giả lập, chỉ để kiểm loại trừ)."}
}

func ngay(s string) func() time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return func() time.Time { return t }
}

const cauDinhMuc = "Định mức nhiên liệu của máy xúc bánh xích 1,2 m³ theo quy định nội bộ là bao nhiêu?"

func TestRetrieveOnlyEffectiveVersion(t *testing.T) {
	ix := NewMemoryIndex("a", []Document{
		dinhMuc("SOP-NL-ĐM-01", 2, StatusApproved, "2025-01-01", "2026-03-01", "16"),
		dinhMuc("SOP-NL-ĐM-01", 3, StatusApproved, "2026-03-01", "", "17"),
	})
	ix.Now = ngay("2026-10-19")
	ev, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor"), cauDinhMuc, 3)
	if err != nil || len(ev) == 0 {
		t.Fatalf("muốn đoạn của v3, được %v (lỗi %v)", ev, err)
	}
	for _, e := range ev {
		if e.Source.DocumentVersion != 3 || !strings.HasPrefix(e.ID, "SOP-NL-ĐM-01@v3#") {
			t.Errorf("đoạn không phải v3: %s (bản %d)", e.ID, e.Source.DocumentVersion)
		}
		if strings.Contains(e.Text, "16 L") {
			t.Errorf("số của v2 hết hiệu lực lọt vào bằng chứng: %q", e.Text)
		}
	}
	if !strings.Contains(ev[0].Text, "17 L/giờ") {
		t.Errorf("đoạn đầu phải là hàng máy xúc của v3, được %q", ev[0].Text)
	}

	ix.Now = ngay("2026-02-28")
	ev, err = ix.Retrieve(context.Background(), principal("a", "site_supervisor"), cauDinhMuc, 3)
	if err != nil || len(ev) == 0 || ev[0].Source.DocumentVersion != 2 {
		t.Errorf("ngày 2026-02-28: muốn v2, được %v (lỗi %v)", ev, err)
	}
}

func TestRetrieveTwoVersionSameDiffLucIsConflict(t *testing.T) {
	ix := NewMemoryIndex("a", []Document{
		dinhMuc("SOP-NL-ĐM-01", 2, StatusApproved, "2025-01-01", "", "17"),
		dinhMuc("SOP-NL-ĐM-01", 3, StatusApproved, "2026-03-01", "", "18"),
	})
	ix.Now = ngay("2026-10-19")
	ev, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor"), "Định mức nhiên liệu máy xúc 1,2 m³ là bao nhiêu?", 3)
	var n *VersionNotice
	if !errors.As(err, &n) || n.Kind != NoticeConflict || n.DocumentID != "SOP-NL-ĐM-01" {
		t.Fatalf("muốn thông báo xung đột của SOP-NL-ĐM-01, được %v (đoạn %v)", err, ev)
	}
	if len(ev) != 0 {
		t.Errorf("xung đột mà vẫn trả đoạn: %v", ev)
	}
	if got := versionsOf(n); got != "2,3" {
		t.Errorf("thông báo phải nêu cả hai bản, được %q", got)
	}
}

func TestRetrieveWithoutVersionDiffLuc(t *testing.T) {
	ix := NewMemoryIndex("a", []Document{
		dinhMuc("SOP-NL-ĐM-01", 2, StatusApproved, "2025-01-01", "2026-03-01", "16"),
		dinhMuc("SOP-NL-ĐM-01", 3, StatusNeedsReview, "2026-03-01", "", "17"),
	})
	ix.Now = ngay("2026-10-19")
	ev, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor"), cauDinhMuc, 3)
	var n *VersionNotice
	if !errors.As(err, &n) || n.Kind != NoticeNoEffective {
		t.Fatalf("muốn thông báo không có bản hiệu lực, được %v (đoạn %v)", err, ev)
	}
	if len(ev) != 0 {
		t.Errorf("không có bản hiệu lực mà vẫn trả đoạn: %v", ev)
	}
	if got := versionsOf(n); got != "2,3" {
		t.Errorf("thông báo phải nêu v2 (hết hiệu lực) và v3 (chờ soát), được %q", got)
	}
}

func TestRetrieveUnapprovedStatusNotServed(t *testing.T) {
	for _, st := range []string{StatusDraft, StatusNeedsReview, StatusSuperseded} {
		ix := NewMemoryIndex("a", []Document{dinhMuc("SOP-X", 1, st, "2026-01-01", "", "17")})
		ix.Now = ngay("2026-10-19")
		ev, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor"), cauDinhMuc, 3)
		var n *VersionNotice
		baoDuoc := errors.As(err, &n) && n.Kind == NoticeNoEffective
		if len(ev) != 0 || baoDuoc == (st == StatusSuperseded) || (st == StatusSuperseded && err != nil) {
			t.Errorf("trạng thái %q: 0 đoạn, thông báo = %v; được %v / %v", st, st != StatusSuperseded, ev, err)
		}
	}
}

func TestRetrieveScopeNoLeak(t *testing.T) {
	a := dinhMuc("SOP-NL-ĐM-01", 2, StatusApproved, "2025-01-01", "", "17")
	b := dinhMuc("SOP-NL-ĐM-01", 3, StatusApproved, "2026-03-01", "", "18")
	a.Scope, b.Scope = []string{"PRJ-B"}, []string{"PRJ-B"}
	ix := NewMemoryIndex("a", []Document{a, b})
	ix.Now, ix.InScope = ngay("2026-10-19"), theoThuocTinh
	pA := principal("a", "site_supervisor")
	pA.Attributes = map[string]string{"entity_scope": "PRJ-A"}
	ev, err := ix.Retrieve(context.Background(), pA, cauDinhMuc, 3)
	if err != nil || len(ev) != 0 {
		t.Errorf("ngoài phạm vi phải giống không tồn tại (0 đoạn, không lỗi), được %v / %v", ev, err)
	}
	empty, err2 := NewMemoryIndex("a", nil).Retrieve(context.Background(), pA, cauDinhMuc, 3)
	if len(empty) != len(ev) || (err == nil) != (err2 == nil) {
		t.Errorf("ngoài phạm vi khác với kho rỗng: %v/%v so với %v/%v", ev, err, empty, err2)
	}
	pB := principal("a", "site_supervisor")
	pB.Attributes = map[string]string{"entity_scope": "PRJ-A, PRJ-B"}
	var n *VersionNotice
	if _, err := ix.Retrieve(context.Background(), pB, cauDinhMuc, 3); !errors.As(err, &n) {
		t.Errorf("trong phạm vi: muốn thấy xung đột, được %v", err)
	}

	ix.InScope = func(pr contracts.Principal, keys []string) bool { return pr.HasRole("director") }
	if ev, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor", "director"), cauDinhMuc, 3); len(ev) != 0 || err != nil {
		t.Errorf("vai ngoài ACL cho mượn phạm vi: %v / %v", ev, err)
	}
	ix.InScope = func(pr contracts.Principal, keys []string) bool { return pr.HasRole("site_supervisor") }
	if _, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor"), cauDinhMuc, 3); !errors.As(err, &n) {
		t.Errorf("InScope do bên gọi đưa không được dùng: %v", err)
	}
}

func TestRetrieveDocumentNoVersionPreserves(t *testing.T) {
	ix := NewMemoryIndex("a", testDocs())
	ev, err := ix.Retrieve(context.Background(), principal("a", "site_engineer"), "Biên bản đối soát phải lập trong bao lâu?", 3)
	if err != nil || len(ev) == 0 || ev[0].ID != "SOP-1#0" || ev[0].Source.DocumentVersion != 0 {
		t.Errorf("tài liệu không phiên bản: muốn SOP-1#0 bản 0, được %v (lỗi %v)", ev, err)
	}
}

func TestLoadMarkdownFrontMatter(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("acl.json", `{"SOP-NL-ĐM-01": ["site_supervisor"], "SOP-FUEL-01": ["director"]}`)
	write("SOP-FUEL-01.md", "# Quy trình xử lý chênh lệch\n1. Lập biên bản.")
	write("dm-v3.md", "---\nid: SOP-NL-ĐM-01\nversion: 3\nstatus: approved\neffective_from: 2026-03-01\nscope: [PRJ-A]\n---\n# Định mức nhiên liệu\nMáy xúc: 17 L/giờ.")
	docs, err := LoadMarkdown(dir, "a")
	if err != nil || len(docs) != 2 {
		t.Fatalf("muốn 2 tài liệu, được %d (lỗi %v)", len(docs), err)
	}
	var dm, sop Document
	for _, d := range docs {
		if d.ID == "SOP-NL-ĐM-01" {
			dm = d
		} else {
			sop = d
		}
	}
	if dm.Version != 3 || dm.Status != StatusApproved || dm.EffectiveFrom != "2026-03-01" || dm.EffectiveTo != "" ||
		strings.Join(dm.Scope, ",") != "PRJ-A" || dm.Title != "Định mức nhiên liệu" || strings.Join(dm.ACL, ",") != "site_supervisor" {
		t.Errorf("phần đầu đọc sai: %+v", dm)
	}
	if sop.ID != "SOP-FUEL-01" || sop.Version != 0 || sop.Status != "" || sop.Title != "Quy trình xử lý chênh lệch" {
		t.Errorf("tệp không phần đầu phải nạp như cũ: %+v", sop)
	}
	for name, bad := range map[string]string{
		"khoá lạ":               "---\nid: X\nversion: 1\nstatus: approved\nowner: ai\n---\n# T\nb",
		"trạng thái lạ":         "---\nid: X\nversion: 1\nstatus: approvd\n---\n# T\nb",
		"ngày sai":              "---\nid: X\nversion: 1\nstatus: approved\neffective_from: 01/03/2026\n---\n# T\nb",
		"thiếu bản":             "---\nid: X\nstatus: approved\n---\n# T\nb",
		"hết trước khi bắt đầu": "---\nid: X\nversion: 1\nstatus: approved\neffective_from: 2026-03-01\neffective_to: 2026-01-01\n---\n# T\nb",
		"không đóng":            "---\nid: X\nversion: 1\nstatus: approved\n# T\nb",
	} {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "x.md"), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadMarkdown(d, "a"); err == nil {
			t.Errorf("%s: phải báo lỗi", name)
		}
	}
	d := t.TempDir()
	for _, f := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(d, f), []byte("---\nid: X\nversion: 1\nstatus: approved\n---\n# T\nb"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := LoadMarkdown(d, "a"); err == nil {
		t.Errorf("trùng id@bản: phải báo lỗi")
	}
}

func versionsOf(n *VersionNotice) string {
	var s []string
	for _, v := range n.Versions {
		s = append(s, strconv.Itoa(v.Version))
	}
	return strings.Join(s, ",")
}

func TestLoadMarkdownCRLFAndBOM(t *testing.T) {
	for name, s := range map[string]string{
		"crlf.md": "---\r\nid: SOP-X\r\nversion: 1\r\nstatus: draft\r\n---\r\n# Định mức\r\nMáy xúc 99 L/giờ\r\n",
		"bom.md":  "\ufeff---\nid: SOP-X\nversion: 1\nstatus: draft\n---\n# Định mức\nMáy xúc 99 L/giờ\n",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "SOP-X.md"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		docs, err := LoadMarkdown(dir, "a")
		if err != nil || len(docs) != 1 || docs[0].Status != StatusDraft || docs[0].Version != 1 || docs[0].Title != "Định mức" {
			t.Errorf("%s: phần đầu không được đọc: %+v (lỗi %v)", name, docs, err)
		}
	}
}

func TestLoadMarkdownInvalidFrontMatter(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"vừa không phiên bản vừa có bản": {"SOP-X.md": "# T\nb", "v3.md": "---\nid: SOP-X\nversion: 3\nstatus: approved\n---\n# T\nb"},
		"bản không nguyên":               {"x.md": "---\nid: X\nversion: 2.7\nstatus: approved\n---\n# T\nb"},
		"từ = đến":                       {"x.md": "---\nid: X\nversion: 1\nstatus: approved\neffective_from: \"2026-03-01\"\neffective_to: \"2026-03-01\"\n---\n# T\nb"},
	} {
		dir := t.TempDir()
		for f, s := range files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := LoadMarkdown(dir, "a"); err == nil {
			t.Errorf("%s: phải báo lỗi", name)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.md"), []byte("---\n---\n# T\nb"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMarkdown(dir, "a"); err == nil || strings.Contains(err.Error(), "dòng đóng") {
		t.Errorf("phần đầu rỗng: phải báo thiếu version, không phải thiếu dòng đóng: %v", err)
	}
}

func TestRetrieveScopeByTungVersion(t *testing.T) {
	v2 := dinhMuc("SOP-NL-ĐM-01", 2, StatusApproved, "2025-01-01", "", "16")
	v3 := dinhMuc("SOP-NL-ĐM-01", 3, StatusApproved, "2026-03-01", "", "17")
	v2.Scope, v3.Scope = []string{"PRJ-A"}, []string{"PRJ-B"}
	pA := principal("a", "site_supervisor")
	pA.Attributes = map[string]string{"entity_scope": "PRJ-A"}
	ix := NewMemoryIndex("a", []Document{v2, v3})
	ix.Now, ix.InScope = ngay("2026-10-19"), theoThuocTinh
	ev, err := ix.Retrieve(context.Background(), pA, cauDinhMuc, 3)
	if err != nil || len(ev) == 0 || ev[0].Source.DocumentVersion != 2 {
		t.Errorf("chỉ thấy v2: muốn đoạn v2, không xung đột; được %v / %v", ev, err)
	}
	v2.EffectiveTo = "2026-03-01"
	ix = NewMemoryIndex("a", []Document{v2, v3})
	ix.Now, ix.InScope = ngay("2026-10-19"), theoThuocTinh
	_, err = ix.Retrieve(context.Background(), pA, cauDinhMuc, 3)
	var n *VersionNotice
	if !errors.As(err, &n) || n.Kind != NoticeNoEffective || versionsOf(n) != "2" {
		t.Errorf("v2 hết hạn: thông báo chỉ được nêu v2, được %v", err)
	}
}

func TestRetrieveNoticeMidTwoDocument(t *testing.T) {
	doc := func(id string, v int, st, to, title, body string) Document {
		return Document{ID: id, Tenant: "a", Title: title, ACL: []string{"r"}, Version: v, Status: st, EffectiveFrom: "2025-01-01", EffectiveTo: to, Body: body}
	}
	tot := doc("SOP-A", 1, StatusApproved, "", "Quy trình đối soát nhiên liệu", "Kho đối soát phiếu xuất với nhật ký máy.")
	xd2 := doc("SOP-B", 1, StatusApproved, "", "Quy trình cấp phát nhiên liệu", "Kho cấp phát khi có phiếu đề nghị.")
	xd3 := doc("SOP-B", 2, StatusApproved, "", "Quy trình cấp phát nhiên liệu", "Kho cấp phát khi có phiếu đề nghị.")
	ask := func(docs []Document, q string) ([]contracts.Evidence, error) {
		ix := NewMemoryIndex("a", docs)
		ix.Now = ngay("2026-10-19")
		return ix.Retrieve(context.Background(), principal("a", "r"), q, 3)
	}
	var n *VersionNotice
	if ev, err := ask([]Document{tot, xd2, xd3}, "đối soát phiếu xuất với nhật ký máy"); err != nil || len(ev) == 0 || ev[0].Source.DocumentID != "SOP-A" {
		t.Errorf("SOP-A khớp hơn: muốn đoạn SOP-A, được %v / %v", ev, err)
	}
	if _, err := ask([]Document{tot, xd2, xd3}, "cấp phát khi có phiếu đề nghị"); !errors.As(err, &n) || n.DocumentID != "SOP-B" {
		t.Errorf("SOP-B (xung đột) khớp hơn: muốn thông báo SOP-B, được %v", err)
	}
	ngang := doc("SOP-C", 1, StatusApproved, "", xd2.Title, xd2.Body)
	if _, err := ask([]Document{ngang, xd2, xd3}, "cấp phát khi có phiếu đề nghị"); !errors.As(err, &n) || n.DocumentID != "SOP-B" {
		t.Errorf("hoà điểm: thông báo phải thắng đoạn, được %v", err)
	}
	het := doc("SOP-0", 1, StatusApproved, "2026-01-01", xd2.Title, xd2.Body)
	for _, docs := range [][]Document{{xd2, xd3, het}, {het, xd3, xd2}} {
		if _, err := ask(docs, "cấp phát khi có phiếu đề nghị"); !errors.As(err, &n) || n.DocumentID != "SOP-0" {
			t.Errorf("hai tài liệu cùng có vấn đề, hoà điểm: muốn SOP-0 (mã nhỏ) bất kể thứ tự nạp, được %v", err)
		}
	}
}

func TestRetrieveVersionTransitionDate(t *testing.T) {
	ix := NewMemoryIndex("a", []Document{
		dinhMuc("SOP-NL-ĐM-01", 2, StatusApproved, "2025-01-01", "2026-03-01", "16"),
		dinhMuc("SOP-NL-ĐM-01", 3, StatusApproved, "2026-03-01", "", "17"),
	})
	ix.Now = ngay("2026-03-01")
	ev, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor"), cauDinhMuc, 3)
	if err != nil || len(ev) == 0 || ev[0].Source.DocumentVersion != 3 {
		t.Errorf("ngày 2026-03-01: muốn v3, được %v / %v", ev, err)
	}
}

func TestRetrieveVersionAlreadyThayTokenNoMaskDocumentEach(t *testing.T) {
	cu := dinhMuc("SOP-CU", 1, StatusSuperseded, "2025-01-01", "", "17")
	moi := dinhMuc("SOP-MOI", 1, StatusApproved, "2026-03-01", "", "17")
	ix := NewMemoryIndex("a", []Document{cu, moi})
	ix.Now = ngay("2026-10-19")
	ev, err := ix.Retrieve(context.Background(), principal("a", "site_supervisor"), cauDinhMuc, 3)
	if err != nil || len(ev) == 0 || ev[0].Source.DocumentID != "SOP-MOI" {
		t.Errorf("muốn đoạn của SOP-MOI, được %v / %v", ev, err)
	}
}

func TestRetrieveExpiredDocDoesNotMaskActiveDoc(t *testing.T) {
	expired := Document{
		ID:            "price-2024",
		Tenant:        "a",
		Title:         "Bảng giá khuyến mãi 2024",
		ACL:           []string{"r"},
		Version:       1,
		Status:        StatusApproved,
		EffectiveFrom: "2024-01-01",
		EffectiveTo:   "2024-12-31",
		Body:          "Máy lọc không khí Nova Air X1 giá 2.990.000 VND.",
	}
	active := Document{
		ID:            "price-2026",
		Tenant:        "a",
		Title:         "Chính sách bảo hành và bảng giá Nova 2026",
		ACL:           []string{"r"},
		Version:       1,
		Status:        StatusApproved,
		EffectiveFrom: "2026-01-01",
		EffectiveTo:   "2027-12-31",
		Body:          "Bảng giá sản phẩm 2026 và hướng dẫn dài chi tiết. Máy lọc không khí Nova Air X1 giá niêm yết 4.890.000 VND, bảo hành 24 tháng. Quy trình đổi trả miễn phí toàn quốc cho đơn hàng từ 2.000.000 VND.",
	}
	ix := NewMemoryIndex("a", []Document{expired, active})
	ix.Now = ngay("2026-12-15")
	ev, err := ix.Retrieve(context.Background(), principal("a", "r"), "Giá bán Máy lọc không khí Nova Air X1", 3)
	if err != nil {
		t.Fatalf("expired doc must not mask active doc, got err: %v", err)
	}
	if len(ev) == 0 || ev[0].Source.DocumentID != "price-2026" {
		t.Fatalf("want active doc price-2026, got: %v", ev)
	}
}

func TestTemporalFactStoreSupersedeAndPointInTimeQuery(t *testing.T) {
	st := ragchunk.NewTemporalFactStore()
	oct := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	st.Supersede(ragchunk.TemporalFact{ID: "f1", TenantID: "t1", Subject: "web_bot", Predicate: "price", Value: "5000000", ValidFrom: oct, RecordedAt: oct})
	st.Supersede(ragchunk.TemporalFact{ID: "f2", TenantID: "t1", Subject: "web_bot", Predicate: "price", Value: "6000000", ValidFrom: dec, RecordedAt: dec})

	gotOct := st.QueryAt("t1", "web_bot", "price", oct.AddDate(0, 0, 15))
	if len(gotOct) != 1 || gotOct[0].Value != "5000000" {
		t.Fatalf("expected October price 5000000, got %+v", gotOct)
	}
	gotDec := st.QueryAt("t1", "web_bot", "price", dec.AddDate(0, 0, 5))
	if len(gotDec) != 1 || gotDec[0].Value != "6000000" {
		t.Fatalf("expected December price 6000000, got %+v", gotDec)
	}
}

func TestBM25ScorerNormalizesChunkLengthAndTFSaturation(t *testing.T) {
	filler := strings.Repeat("alpha beta gamma delta epsilon zeta ", 12)
	docs := []Document{
		{ID: "LONG", Tenant: "t", Version: 1, Status: StatusApproved, ACL: []string{"emp"}, Title: "Notes", Body: filler + "warranty claim process."},
		{ID: "SHORT", Tenant: "t", Version: 1, Status: StatusApproved, ACL: []string{"emp"}, Title: "Notes", Body: "warranty claim warranty claim."},
		{ID: "OTHER", Tenant: "t", Version: 1, Status: StatusApproved, ACL: []string{"emp"}, Title: "Notes", Body: "unrelated shipping schedule."},
	}
	ix := NewMemoryIndex("t", docs)
	ix.Now = func() time.Time { return time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC) }
	ix.LexicalScorer = DefaultBM25Scorer()
	ix.MinScore = 0.1

	pr := contracts.Principal{ID: "u1", TenantID: "t", Kind: contracts.PrincipalUser, Roles: []string{"emp"}}
	ev, err := ix.Retrieve(context.Background(), pr, "warranty claim", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ev) < 2 {
		t.Fatalf("expected at least 2 hits, got %d", len(ev))
	}
	if ev[0].Source.DocumentID != "SHORT" {
		t.Fatalf("expected SHORT to outrank LONG under BM25 length normalization, got %s first (scores %.4f vs %.4f)",
			ev[0].Source.DocumentID, ev[0].Confidence, ev[1].Confidence)
	}
}

func TestConvertBytesToMarkdownSupportsAllFormatsAndRejectsBadInput(t *testing.T) {
	md, err := parse.ConvertBytesToMarkdown("guide.md", []byte("# Guide\nBody text"))
	if err != nil || !strings.Contains(md, "# Guide") {
		t.Fatalf("md conversion failed: %q err=%v", md, err)
	}
	csvMD, err := parse.ConvertBytesToMarkdown("prices.csv", []byte("Item,Price\nPro,100\n"))
	if err != nil || !strings.Contains(csvMD, "| Item | Price |") || !strings.Contains(csvMD, "| Pro | 100 |") {
		t.Fatalf("csv conversion failed: %q err=%v", csvMD, err)
	}
	jsonMD, err := parse.ConvertBytesToMarkdown("ocr.json", []byte(`{"markdown":"# OCR Title\nExtracted"}`))
	if err != nil || !strings.Contains(jsonMD, "# OCR Title") {
		t.Fatalf("json conversion failed: %q err=%v", jsonMD, err)
	}
	if _, err := parse.ConvertBytesToMarkdown("bad.md", []byte{0x41, 0x00, 0x42}); err == nil {
		t.Fatal("expected binary NUL rejection")
	}
	if _, err := parse.ConvertBytesToMarkdown("evil.exe", []byte("MZ")); err == nil {
		t.Fatal("expected unsupported extension error")
	}
	pdfMD, err := parse.ConvertBytesToMarkdownWithPDF("doc.pdf", []byte("%PDF-1.4"), func(string) (string, error) {
		return "Header\nLine 1\fHeader\nLine 2", nil
	})
	if err != nil || !strings.Contains(pdfMD, "Line 1") || !strings.Contains(pdfMD, "Line 2") {
		t.Fatalf("pdf conversion failed: %q err=%v", pdfMD, err)
	}
}

func TestDeduplicateContentBeforeTopK(t *testing.T) {
	d := func(id, body string) Document {
		return Document{ID: id, Tenant: "t", Title: "Quy trình giàn giáo", ACL: []string{"ks"}, Body: body}
	}
	docs := []Document{
		d("GG-A", "1. Kiểm tra giàn giáo trước mỗi ca làm việc."),
		d("GG-B", "1.  KIỂM TRA giàn giáo trước mỗi ca làm việc."),
		d("GG-C", "1. Giàn giáo cao trên 6 m phải có lan can kiểm tra."),
	}
	const cau = "Kiểm tra giàn giáo khi nào?"
	tu := NewMemoryIndex("t", docs)
	lai := chiMucLai(t, docs, &nhungGia{khaiNiem: khaiNiemThu})
	for name, ix := range map[string]*MemoryIndex{"từ khoá": tu, "lai": lai} {
		ev, err := ix.Retrieve(context.Background(), ksLai(""), cau, 2)
		if got := ids(ev); err != nil || len(got) != 2 || !slices.Contains(got, "GG-C#0") || slices.Contains(got, "GG-B#0") {
			t.Errorf("%s: muốn một đoạn của cặp trùng (GG-A, xếp trước) + GG-C, được %v %v", name, got, err)
		}
	}
}

func TestBuildGoogleExportURLParsesSheetsAndDocs(t *testing.T) {
	u, kind, err := parse.BuildGoogleExportURL("https://docs.google.com/spreadsheets/d/abc123_XYZ/edit?gid=42")
	if err != nil || kind != parse.GoogleKindSheet || u != "https://docs.google.com/spreadsheets/d/abc123_XYZ/export?format=csv&gid=42" {
		t.Fatalf("unexpected sheet export: u=%q kind=%q err=%v", u, kind, err)
	}
	u2, kind2, err := parse.BuildGoogleExportURL("https://docs.google.com/document/d/doc999/edit")
	if err != nil || kind2 != parse.GoogleKindDoc || u2 != "https://docs.google.com/document/d/doc999/export?format=docx" {
		t.Fatalf("unexpected doc export: u=%q kind=%q err=%v", u2, kind2, err)
	}
	u3, kind3, err := parse.BuildGoogleExportURL("https://docs.google.com/presentation/d/sld777/edit")
	if err != nil || kind3 != parse.GoogleKindSlide || u3 != "https://docs.google.com/presentation/d/sld777/export/pptx" {
		t.Fatalf("unexpected slide export: u=%q kind=%q err=%v", u3, kind3, err)
	}
	u4, kind4, err := parse.BuildGoogleExportURL("https://drive.google.com/file/d/drv888/view")
	if err != nil || kind4 != parse.GoogleKindDrive || u4 != "https://drive.google.com/uc?export=download&id=drv888" {
		t.Fatalf("unexpected drive export: u=%q kind=%q err=%v", u4, kind4, err)
	}
	if _, _, err := parse.BuildGoogleExportURL("https://example.com/file"); err == nil {
		t.Fatal("expected error for unsupported URL")
	}
}

func TestCSVToMarkdownPartitionsLargeTables(t *testing.T) {
	csvData := "ColA,ColB\n1,a\n2,b\n3,c\n4,d\n5,e\n"
	md := parse.CSVToMarkdown(csvData, "Sales", 2, 500)
	if strings.Count(md, "| ColA | ColB |") != 3 {
		t.Fatalf("expected header repeated 3 times for 5 rows with maxRows=2:\n%s", md)
	}
	if !strings.Contains(md, "## Sales — 1..2 (1/3)") || !strings.Contains(md, "## Sales — 5..5 (3/3)") {
		t.Fatalf("missing partition headings:\n%s", md)
	}
}

func TestParseJSONHandlesOCRPagesAndStructuredObjects(t *testing.T) {
	ocr := `{"pages":[{"markdown":"# Page 1\nHello"},{"markdown":"## Page 2\nWorld"}]}`
	md, err := parse.ParseJSON([]byte(ocr))
	if err != nil || !strings.Contains(md, "# Page 1") || !strings.Contains(md, "## Page 2") {
		t.Fatalf("unexpected OCR JSON markdown: %q err=%v", md, err)
	}

	nested := `{"policy":{"code":"POL-10","days":14},"tags":["hr","leave"]}`
	md2, err := parse.ParseJSON([]byte(nested))
	if err != nil || !strings.Contains(md2, "- **policy.code:** POL-10") || !strings.Contains(md2, "- **tags[1]:** hr") {
		t.Fatalf("unexpected flattened JSON markdown:\n%s (err=%v)", md2, err)
	}

	if _, err := parse.ParseJSON([]byte{0x7b, 0x00, 0x7d}); err == nil {
		t.Fatal("expected binary NUL-byte rejection")
	}
}

func TestAttachContextBufferAndEmbeddingText(t *testing.T) {
	blocks := []parse.MultimodalBlock{
		{ID: "b1", Modality: parse.ModalityText, RawContent: "Intro sentence. Below is the 2026 pricing chart."},
		{ID: "b2", Modality: parse.ModalityChart, RawContent: "<img>", Narration: "Enterprise tier grows 18% YoY.", ContextPrefix: "Doc: Annual Report 2026"},
		{ID: "b3", Modality: parse.ModalityText, RawContent: "All prices exclude VAT. Contact sales for volume."},
	}
	buffered := parse.AttachContextBuffer(blocks, 1)
	emb := buffered[1].EmbeddingText()
	if !strings.Contains(emb, "Doc: Annual Report 2026") || !strings.Contains(emb, "2026 pricing chart.") || !strings.Contains(emb, "Enterprise tier grows 18% YoY.") || !strings.Contains(emb, "All prices exclude VAT.") {
		t.Fatalf("unexpected contextual embedding text:\n%s", emb)
	}
	if buffered[1].RawContent != "<img>" {
		t.Fatal("raw content must remain untouched for answer LLM")
	}
}
