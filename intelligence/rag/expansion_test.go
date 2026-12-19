package rag

import (
	"context"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
	"strings"
	"testing"
	"time"
)

const quyTrinhBody = "## 2.4.1 Sơn bóng\n" +
	"Quy trình thực hiện:\n" +
	"Cân nhựa vào cốc, khuấy 700 vòng.\n" +
	"Tiếp theo cho chất thấm ướt và chất chỉnh pH, khuấy 1000 vòng trong 10 phút.\n" +
	"Cuối cùng cho phần còn lại, khuấy 700 vòng trong 5 phút để ổn định.\n" +
	"## 2.4.2 Sơn mờ\n" +
	"Cân nhựa vào cốc rồi cho bột mờ.\n"

func idsOf(ev []contracts.Evidence) string {
	var s []string
	for _, e := range ev {
		s = append(s, e.ID)
	}
	return strings.Join(s, " ")
}

func layVoi(t *testing.T, ix *MemoryIndex, q string, k int, kq contracts.KnowledgeQuery) ([]contracts.Evidence, *contracts.RetrievalReport) {
	t.Helper()
	rep := &contracts.RetrievalReport{}
	kq.Report = rep
	ev, err := ix.Retrieve(contracts.WithKnowledgeQuery(context.Background(), kq), principal("a", "r"), q, k)
	if err != nil {
		t.Fatal(err)
	}
	return ev, rep
}

func TestExtendAdjacentChunks(t *testing.T) {
	ix := NewMemoryIndex("a", []Document{{ID: "C2", Tenant: "a", Title: "Thực nghiệm", ACL: []string{"r"}, Body: quyTrinhBody}})
	q := "chất thấm ướt chất chỉnh pH khuấy 1000 vòng"
	ev, _ := layVoi(t, ix, q, 1, contracts.KnowledgeQuery{})
	if idsOf(ev) != "C2#3" {
		t.Fatalf("cờ tắt: muốn đúng đoạn trúng C2#3, được %s", idsOf(ev))
	}
	ev, rep := layVoi(t, ix, q, 1, contracts.KnowledgeQuery{AdjacentChunks: 1})
	if idsOf(ev) != "C2#3 C2#2 C2#4" {
		t.Fatalf("adjacent_chunks 1: muốn C2#3 C2#2 C2#4 (gốc, rồi kề trước, kề sau), được %s", idsOf(ev))
	}
	if ev[1].Confidence > ev[0].Confidence || ev[2].Confidence > ev[0].Confidence {
		t.Errorf("đoạn kề không được điểm cao hơn đoạn trúng: %+v", ev)
	}
	if !strings.Contains(rep.Added, "C2#2: đoạn kề trước C2#3") || !strings.Contains(rep.Added, "C2#4: đoạn kề sau C2#3") {
		t.Errorf("vết phải kể đoạn kề: %q", rep.Added)
	}

	ev, _ = layVoi(t, ix, "phần còn lại ổn định 5 phút", 1, contracts.KnowledgeQuery{AdjacentChunks: 1})
	if strings.Contains(idsOf(ev), "C2#6") {
		t.Errorf("không được vượt sang mục khác: %s", idsOf(ev))
	}
}

func TestExtendAdjacentChunksPreservesRank(t *testing.T) {
	docs := []Document{
		{ID: "C2", Tenant: "a", Title: "Thực nghiệm", ACL: []string{"r"}, Body: quyTrinhBody},
		{ID: "C3", Tenant: "a", Title: "Ghi chú", ACL: []string{"r"}, Body: "Chất thấm ướt bảo quản nơi khô.\nDòng khác."},
	}
	q := "chất thấm ướt chất chỉnh pH khuấy 1000 vòng"
	ix := NewMemoryIndex("a", docs)
	lai := NewMemoryIndex("a", docs)
	e := &nhungGia{khaiNiem: [][]string{{"thấm ướt"}, {"1000 vòng"}}}
	vs, err := e.Embed(context.Background(), lai.EmbedTexts(), false)
	if err != nil {
		t.Fatal(err)
	}
	lai.Semantic = &Semantic{Embedder: e, Vectors: map[string][]float32{}}
	for i, s := range lai.EmbedTexts() {
		lai.Semantic.Vectors[EmbedKey(s)] = vs[i]
	}
	for _, c := range []struct {
		ten string
		ix  *MemoryIndex
	}{{"từ khoá", ix}, {"lai", lai}} {
		goc, _ := layVoi(t, c.ix, q, 2, contracts.KnowledgeQuery{})
		ev, rep := layVoi(t, c.ix, q, 2, contracts.KnowledgeQuery{AdjacentChunks: 1})
		if !strings.HasPrefix(rep.Path, c.ten) {
			t.Fatalf("muốn chạy đường %s, được %q", c.ten, rep.Path)
		}
		if len(goc) != 2 || len(ev) < 3 || idsOf(ev[:2]) != idsOf(goc) || ev[0].ID != "C2#3" {
			t.Fatalf("%s: top-k phải giữ nguyên hạng khi bật cờ, ev[0] = đoạn trúng C2#3; cờ tắt %s, cờ bật %s", c.ten, idsOf(goc), idsOf(ev))
		}
		for _, e := range ev[2:] {
			if e.Confidence > ev[1].Confidence {
				t.Errorf("%s: đoạn kề %s điểm %.3f cao hơn đoạn hạng cuối top-k (%.3f) — xếp lại theo điểm sẽ đẩy nó lên trước", c.ten, e.ID, e.Confidence, ev[1].Confidence)
			}
		}
		d, err := (&models.Extractive{}).Generate(context.Background(), models.Request{Question: q, Evidence: ev})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(d.Text, "khuấy 1000 vòng") || strings.Contains(d.Text, "khuấy 700 vòng") || d.Claims[0].EvidenceIDs[0] != "C2#3" {
			t.Errorf("%s: Extractive phải trích đoạn trúng C2#3, được %q %+v", c.ten, d.Text, d.Claims)
		}
	}
}

func TestExtendAppendsMatchingTables(t *testing.T) {
	docs := []Document{
		{ID: "C1", Tenant: "a", Title: "Tổng quan", ACL: []string{"r"},
			Body: "Kết quả đo độ nhớt của các mẫu sơn cho thấy chênh lệch lớn, ưu điểm và nhược điểm của độ nhớt thấp là dễ dàn trải.\nDòng khác."},
		{ID: "B311", Tenant: "a", Title: "Bảng 3.11. So sánh mẫu thí nghiệm với mẫu NC", ACL: []string{"r"},
			Body: "| Tiêu chí | Mẫu thí nghiệm | Mẫu NC |\n|---|---|---|\n| Độ nhớt tại 25℃ (KU) | 53 | 78 |\n| Thời gian ráo mặt (phút) | 25 | 10 |"},
	}
	ix := NewMemoryIndex("a", docs)
	q := "Kết quả đo độ nhớt của 2 mẫu, có chênh lệch, cho thấy ưu điểm và nhược điểm nào"
	ev, _ := layVoi(t, ix, q, 1, contracts.KnowledgeQuery{WholeTables: true})
	if idsOf(ev) != "C1#0" {
		t.Fatalf("cờ tắt: muốn chỉ C1#0, được %s", idsOf(ev))
	}
	ev, rep := layVoi(t, ix, q, 1, contracts.KnowledgeQuery{WholeTables: true, TableSlots: 2})
	if len(ev) != 2 || ev[1].ID != "B311#0" || !strings.Contains(ev[1].Text, "| Độ nhớt tại 25℃ (KU) | 53 | 78 |") ||
		!strings.Contains(ev[1].Text, "Thời gian ráo mặt") {
		t.Fatalf("table_slots: muốn thêm CẢ bảng B311 sau C1#0, được %s %+v", idsOf(ev), ev)
	}
	if !strings.Contains(rep.Added, "hàng «Độ nhớt tại 25℃ (KU)» khớp chỉ tiêu") {
		t.Errorf("vết phải kể bảng thêm và vì sao: %q", rep.Added)
	}
	_, rep = layVoi(t, ix, "kể các bước pha, thời gian từng bước", 1, contracts.KnowledgeQuery{WholeTables: true, TableSlots: 2})
	if strings.Contains(rep.Added, "thêm bảng") {
		t.Errorf("câu không nêu chỉ tiêu của bảng mà vẫn thêm bảng: %q", rep.Added)
	}

	ev, _ = layVoi(t, ix, "độ nhớt tại 25℃ mẫu thí nghiệm mẫu NC", 2, contracts.KnowledgeQuery{WholeTables: true, TableSlots: 2})
	if n := strings.Count(idsOf(ev), "B311"); n != 1 {
		t.Errorf("bảng phải có đúng 1 lần, được %d: %s", n, idsOf(ev))
	}
}

func TestLabelAsked(t *testing.T) {
	for _, c := range []struct {
		label, q string
		want     bool
	}{
		{"Độ nhớt tại 25℃ (KU)", "kết quả đo độ nhớt của 2 mẫu", true},
		{"Hàm lượng rắn (%)", "hàm lượng rắn ảnh hưởng thế nào", true},
		{"Hàm lượng rắn (%)", "ham luong ran bao nhieu", true},
		{"Thời gian ráo mặt (phút)", "thời gian từng bước", false},
		{"Độ bóng (GU) 60°", "sơn bóng có độ cứng thế nào", false},
		{"Độ bóng (GU) 60°", "độ bóng 60 độ của mẫu", true},
		{"pH", "pH bao nhiêu", false},
	} {
		if got := labelAsked(c.label, c.q); got != c.want {
			t.Errorf("labelAsked(%q, %q) = %v, muốn %v", c.label, c.q, got, c.want)
		}
	}
}

func TestExtendAddTableByPermission(t *testing.T) {
	bang := func(v string) string {
		return "| Tiêu chí | Mẫu |\n|---|---|\n| Độ nhớt tại 25℃ (KU) | " + v + " |"
	}
	docs := []Document{
		{ID: "C1", Tenant: "a", Title: "Tổng quan", ACL: []string{"r"},
			Body: "Kết quả đo độ nhớt của các mẫu sơn cho thấy chênh lệch lớn, ưu điểm và nhược điểm của độ nhớt thấp là dễ dàn trải.\nDòng khác."},
		{ID: "BOK", Tenant: "a", Title: "Bảng được đọc", ACL: []string{"r"}, Body: bang("53")},
		{ID: "BKHAC", Tenant: "a", Title: "Bảng vai khác", ACL: []string{"khac"}, Body: bang("91")},
		{ID: "BCU", Tenant: "a", Title: "Bảng bản cũ", ACL: []string{"r"}, Version: 1, Status: StatusSuperseded, Body: bang("92")},
		{ID: "BCU", Tenant: "a", Title: "Bảng bản mới", ACL: []string{"r"}, Version: 2, Status: StatusApproved,
			Body: "| Tiêu chí | Mẫu |\n|---|---|\n| Độ bóng (GU) | 80 |"},
		{ID: "BNHAP", Tenant: "a", Title: "Bảng bản nháp", ACL: []string{"r"}, Version: 1, Status: StatusDraft, Body: bang("93")},

		{ID: "BQC", Tenant: "a", Title: "Bảng QC", ACL: []string{"r"}, Version: 1, Status: StatusApproved, EffectiveFrom: "2025-01-01", Body: bang("54")},
		{ID: "BQC", Tenant: "a", Title: "Bảng QC", ACL: []string{"khac"}, Version: 2, Status: StatusApproved, EffectiveFrom: "2026-01-01", Body: bang("94")},
	}
	ix := NewMemoryIndex("a", docs)
	q := "Kết quả đo độ nhớt của 2 mẫu, có chênh lệch, cho thấy ưu điểm và nhược điểm nào"
	ev, rep := layVoi(t, ix, q, 1, contracts.KnowledgeQuery{WholeTables: true, TableSlots: 4})
	if !strings.Contains(idsOf(ev), "BOK#0") {
		t.Fatalf("bảng người hỏi được đọc phải được thêm: %s", idsOf(ev))
	}
	all := idsOf(ev) + "\n" + rep.Added
	for _, e := range ev {
		all += "\n" + e.Text
	}
	for _, cam := range []string{"BKHAC", "| 91 |", "| 92 |", "BNHAP", "| 93 |", "BQC@v2", "| 94 |"} {
		if strings.Contains(all, cam) {
			t.Errorf("bảng không được đọc / bản cũ / bản nháp lọt vào ngữ cảnh hoặc vết (%q): %s\nvết: %q", cam, idsOf(ev), rep.Added)
		}
	}
}

func TestExtendAddTableByPermissionDuongAgain(t *testing.T) {
	bang := func(v string) string {
		return "| Tiêu chí | Mẫu |\n|---|---|\n| Độ nhớt tại 25℃ (KU) | " + v + " |"
	}
	docs := []Document{
		{ID: "C1", Tenant: "a", Title: "Tổng quan", ACL: []string{"r"},
			Body: "Kết quả đo độ nhớt của các mẫu sơn cho thấy chênh lệch lớn, ưu điểm và nhược điểm của độ nhớt thấp là dễ dàn trải.\nDòng khác."},
		{ID: "BOK", Tenant: "a", Title: "Bảng được đọc", ACL: []string{"r"}, Body: bang("53")},
		{ID: "BKHAC", Tenant: "a", Title: "Bảng vai khác", ACL: []string{"khac"}, Body: bang("91")},
		{ID: "BCU", Tenant: "a", Title: "Bảng bản cũ", ACL: []string{"r"}, Version: 1, Status: StatusSuperseded, Body: bang("92")},
		{ID: "BCU", Tenant: "a", Title: "Bảng bản mới", ACL: []string{"r"}, Version: 2, Status: StatusApproved,
			Body: "| Tiêu chí | Mẫu |\n|---|---|\n| Độ bóng (GU) | 80 |"},
		{ID: "BNHAP", Tenant: "a", Title: "Bảng bản nháp", ACL: []string{"r"}, Version: 1, Status: StatusDraft, Body: bang("93")},

		{ID: "BQC", Tenant: "a", Title: "Bảng QC", ACL: []string{"r"}, Version: 1, Status: StatusApproved, EffectiveFrom: "2025-01-01", Body: bang("54")},
		{ID: "BQC", Tenant: "a", Title: "Bảng QC", ACL: []string{"khac"}, Version: 2, Status: StatusApproved, EffectiveFrom: "2026-01-01", Body: bang("94")},
	}
	ix := NewMemoryIndex("a", docs)
	e := &nhungGia{khaiNiem: [][]string{{"ưu điểm"}}}
	vs, err := e.Embed(context.Background(), ix.EmbedTexts(), false)
	if err != nil {
		t.Fatal(err)
	}
	ix.Semantic = &Semantic{Embedder: e, Vectors: map[string][]float32{}}
	for i, s := range ix.EmbedTexts() {
		ix.Semantic.Vectors[EmbedKey(s)] = vs[i]
	}
	q := "Kết quả đo độ nhớt của 2 mẫu, có chênh lệch, cho thấy ưu điểm và nhược điểm nào"
	ev, rep := layVoi(t, ix, q, 1, contracts.KnowledgeQuery{WholeTables: true, TableSlots: 4})
	if !strings.HasPrefix(rep.Path, "lai") || len(ev) == 0 || ev[0].ID != "C1#0" {
		t.Fatalf("muốn đường lai, ev[0] = C1#0; được %q %s", rep.Path, idsOf(ev))
	}
	if !strings.Contains(idsOf(ev), "BOK#0") {
		t.Fatalf("bảng người hỏi được đọc phải được thêm: %s", idsOf(ev))
	}
	all := idsOf(ev) + "\n" + rep.Added
	for _, e := range ev {
		all += "\n" + e.Text
	}
	for _, cam := range []string{"BKHAC", "| 91 |", "| 92 |", "BNHAP", "| 93 |", "BQC@v2", "| 94 |"} {
		if strings.Contains(all, cam) {
			t.Errorf("đường lai: bảng không được đọc / bản cũ / bản nháp lọt vào ngữ cảnh hoặc vết (%q): %s\nvết: %q", cam, idsOf(ev), rep.Added)
		}
	}
}

func TestMissingSectionSilencesRetrieval(t *testing.T) {
	docs := []Document{
		{ID: "QC", Tenant: "t", Title: "Quy chế an toàn", ACL: []string{"ks"}, Body: thanQuyDinh + "\nTheo Điều 25 Luật An ninh mạng.\n## Lưu ý\nHồ sơ.\n## Lưu ý\nKhác."},
		{ID: "MAT", Tenant: "t", Title: "Quy chế mật", ACL: []string{"giam-doc"}, Body: "## Chương IX\n#### Điều 99. Hồ sơ mật\n1. Lưu két sắt."},
	}
	ix := NewMemoryIndex("t", docs)
	ix.Now = func() time.Time { return time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC) }
	ks := contracts.Principal{ID: "u", TenantID: "t", Kind: contracts.PrincipalUser, Roles: []string{"ks"}}
	gd := contracts.Principal{ID: "g", TenantID: "t", Kind: contracts.PrincipalUser, Roles: []string{"giam-doc"}}
	hoi := func(pr contracts.Principal, q string) ([]contracts.Evidence, contracts.RetrievalReport) {
		t.Helper()
		var rep contracts.RetrievalReport
		ev, err := ix.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &rep}), pr, q, 3)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		return ev, rep
	}
	for _, q := range []string{"Điều 999 quy định gì?", "Chương XX nói về gì?", "Điều 99 và Chương IX quy định gì?", "Điều 0999 là gì?"} {
		if ev, rep := hoi(ks, q); len(ev) != 0 || !strings.Contains(rep.Silence, "không có trong tài liệu người hỏi thấy") {
			t.Errorf("ks %q: muốn im vì mục không có, được %v %+v", q, ids(ev), rep)
		} else if strings.Contains(rep.Silence, "mật") || strings.Contains(rep.Silence, "MAT") {
			t.Errorf("lý do im lộ tài liệu ngoài vai: %q", rep.Silence)
		}
	}
	for _, q := range []string{"Điều 18 quy định gì?", "Điều 18 và Điều 999 quy định gì?", "Chương II nói về trung tâm dữ liệu thế nào?", "Thiết bị di động là gì?",
		"Chương 2 quy định những gì?", "Điều 018 quy định gì?", "dieu 999 quy dinh gi", "Điều 25 Luật An ninh mạng quy định gì?",
		"Những điều vi phạm nào bị xử lý?", "Điều e ngại nhất là gì?", "chương xx là gì?", "Hồ sơ phải lưu 5 năm không?", "Vi phạm bị phạt mức 5 triệu phải không?"} {
		if _, rep := hoi(ks, q); strings.Contains(rep.Silence, "không có trong tài liệu") {
			t.Errorf("ks %q: mục có (hoặc không nhắc mục) không được im vì luật này: %+v", q, rep)
		}
	}
	if ev, rep := hoi(gd, "Điều 99 quy định gì?"); len(ev) == 0 || rep.Silence != "" {
		t.Errorf("giám đốc thấy Điều 99: phải trả đoạn, được %v %+v", ids(ev), rep)
	}

	if _, rep := hoi(ks, "Điều 999 quy định gì?"); !strings.Contains(rep.Silence, contracts.Quote("điều 999")) {
		t.Errorf("lý do im phải bọc Quote: %q", rep.Silence)
	}

	muc := NewMemoryIndex("t", []Document{{ID: "MU", Tenant: "t", Title: "Quy chế", ACL: []string{"ks"}, Body: "## Mục 1\nGhi chú.\n## Mục 2\nGhi chú khác."}})
	var repMuc contracts.RetrievalReport
	if _, err := muc.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &repMuc}), ks, "Vi phạm bị phạt mức 5 triệu phải không?", 3); err != nil || strings.Contains(repMuc.Silence, "không có trong tài liệu") {
		t.Errorf("mức ≠ mục: không được im, được %v %+v", err, repMuc)
	}
	if _, err := muc.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &repMuc}), ks, "Mục 7 ghi gì?", 3); err != nil || !strings.Contains(repMuc.Silence, "không có trong tài liệu") {
		t.Errorf("Mục 7 không có: phải im, được %v %+v", err, repMuc)
	}

	tang := NewMemoryIndex("t", []Document{{ID: "TG", Tenant: "t", Title: "Biện pháp thi công", ACL: []string{"ks"},
		Body: "## Tầng 1\nMóng.\n## Tầng 2\nSàn.\nCác tầng 3–5 dùng mác 300.\nThông tư này hướng dẫn **Điều 25** và Điều 7/ Luật Xây dựng.\n## Mục 1\nA.\n## Mục 2\nB.\n## Điều 1\nC.\n## Điều 2\nD."}})
	for _, q := range []string{"Tầng 3 dùng bê tông mác gì?", "Tầng 4 dùng mác gì?", "Điều 25 Luật Xây dựng nói gì?", "Điều 7 quy định gì?",
		"Mục Ý kiến khách hàng ghi gì?", "ĐIỀU E NGẠI NHẤT LÀ GÌ?", "NHỮNG ĐIỀU Ở TRÊN ÁP DỤNG CHO AI?"} {
		var r contracts.RetrievalReport
		if _, err := tang.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &r}), ks, q, 3); err != nil || strings.Contains(r.Silence, "không có trong tài liệu") {
			t.Errorf("%q: không được im vì luật mục, được %v %+v", q, err, r)
		}
	}
	var rt contracts.RetrievalReport
	if _, err := tang.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &rt}), ks, "Tầng 9 dùng mác gì?", 3); err != nil || !strings.Contains(rt.Silence, "không có trong tài liệu") {
		t.Errorf("Tầng 9 không có: phải im, được %v %+v", err, rt)
	}

	mot := NewMemoryIndex("t", []Document{{ID: "M1", Tenant: "t", Title: "Quy chế", ACL: []string{"ks"}, Body: "#### Điều 1. Phạm vi\n1. Áp dụng cho kho."}})
	var rep1 contracts.RetrievalReport
	if _, err := mot.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &rep1}), ks, "Điều 2 quy định gì?", 3); err != nil || strings.Contains(rep1.Silence, "không có trong tài liệu") {
		t.Errorf("một tiêu đề đánh số: luật không được chạy, được %v %+v", err, rep1)
	}

	sop := NewMemoryIndex("t", []Document{{ID: "SOP", Tenant: "t", Title: "Quy trình", ACL: []string{"ks"}, Body: "1. Điều 999 là mã nội bộ của bước kiểm tra."}})
	var rep contracts.RetrievalReport
	if _, err := sop.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &rep}), ks, "Điều 999 là gì?", 3); err != nil || strings.Contains(rep.Silence, "không có trong tài liệu") {
		t.Errorf("kho không có tiêu đề: luật không được chạy, được %v %+v", err, rep)
	}
}

func TestMissingSubsectionSilencesRetrieval(t *testing.T) {
	than := "#### Điều 4. Phân loại thông tin\n" +
		"Thông tin xử lý, lưu trữ thông qua hệ thống thông tin được phân loại theo thuộc tính bí mật như sau:\n" +
		"1. Thông tin công cộng là thông tin được công khai cho tất cả các đối tượng mà không cần xác định danh tính, địa chỉ cụ thể của các đối tượng đó;\n" +
		"#### Điều 5. Phân loại hệ thống thông tin\n" +
		"1. Đối với hệ thống thông tin cung cấp dịch vụ trực tuyến cho khách hàng, các tổ chức thực hiện phân loại theo quy định tại Nghị định số 85/2016/NĐ-CP.\n" +
		" 2. Hệ thống thông tin cấp độ 1 là hệ thống thông tin phục vụ hoạt động nội bộ của tổ chức và chỉ xử lý thông tin công cộng.\n" +
		"#### Điều 57. Tổ chức thực hiện\n" +
		"Chánh Văn phòng, Cục trưởng Cục Công nghệ thông tin chịu trách nhiệm tổ chức thực hiện Thông tư này.\n" +
		"#### Nơi nhận\n" +
		"4. Lưu: VP, PC, CNTT.\n"
	dan := "#### Điều 56. Hiệu lực thi hành\n2. Điểm b khoản 4 Điều 20 có hiệu lực thi hành kể từ ngày 01 tháng 01 năm 2022.\n"
	ks := contracts.Principal{ID: "u", TenantID: "t", Kind: contracts.PrincipalUser, Roles: []string{"ks"}}
	hoi := func(body, q string) ([]contracts.Evidence, contracts.RetrievalReport) {
		t.Helper()
		ix := NewMemoryIndex("t", []Document{{ID: "TT09", Tenant: "t", Title: "Thông tư 09/2020/TT-NHNN", ACL: []string{"ks"}, Body: body}})
		var rep contracts.RetrievalReport
		ev, err := ix.Retrieve(contracts.WithKnowledgeQuery(context.Background(), contracts.KnowledgeQuery{Report: &rep}), ks, q, 3)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		return ev, rep
	}
	if ev, rep := hoi(than+dan, "Khoản 555 Điều 5 yêu cầu gì?"); len(ev) != 0 || !strings.Contains(rep.Silence, "khoản 555 điều 5") {
		t.Errorf("khoản không có trong Điều 5: muốn im, được %v %q", ids(ev), rep.Silence)
	}
	for body, q := range map[string]string{
		than + dan: "Khoản 2 Điều 5 yêu cầu gì?",
		than:       "Khoản 555 Điều 5 yêu cầu gì?",
		dan + than: "Khoản 3 Điều 57 quy định những gì?",
	} {
		if _, rep := hoi(body, q); strings.Contains(rep.Silence, "không có trong tài liệu") {
			t.Errorf("%q: luật mục con không được quyết, được im %q", q, rep.Silence)
		}
	}
}
