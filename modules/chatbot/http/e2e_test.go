package chatbothttp_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	chatbothttp "github.com/luannt2002/eais/modules/chatbot/http"
	"github.com/luannt2002/eais/modules/chatbot/pricing"
	"github.com/xuri/excelize/v2"
)

func buildDirtyWorkbook(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()

	s1 := "BangGia_Chinh"
	_ = f.SetSheetName("Sheet1", s1)
	_ = f.SetCellValue(s1, "A1", "Mã hàng")
	_ = f.SetCellValue(s1, "B1", "Sản phẩm")
	_ = f.SetCellValue(s1, "C1", "Đơn giá")

	_ = f.SetCellValue(s1, "A2", "CT-3T")
	_ = f.SetCellValue(s1, "B2", "Cân treo 3 tấn")
	_ = f.SetCellValue(s1, "C2", "3.500.000đ")

	_ = f.MergeCell(s1, "A3", "A4")
	_ = f.SetCellValue(s1, "A3", "CT-5T")
	_ = f.SetCellValue(s1, "B3", "Cân treo 5 tấn chuẩn")
	_ = f.SetCellValue(s1, "C3", "5,2tr")
	_ = f.SetCellValue(s1, "B4", "Cân treo 5 tấn có móc xoay")
	_ = f.SetCellValue(s1, "C4", "Liên hệ")

	_ = f.SetCellValue(s1, "A5", "CT-10T")
	_ = f.SetCellValue(s1, "B5", "Cân treo 10 tấn")
	_ = f.SetCellFormula(s1, "C5", "C2*2")

	_ = f.SetCellValue(s1, "A6", "Lưu ý: Giá chưa bao gồm VAT 10%")

	s2 := "KhuyenMai"
	_, _ = f.NewSheet(s2)
	_ = f.SetCellValue(s2, "A1", "SKU")
	_ = f.SetCellValue(s2, "B1", "Tên hàng")
	_ = f.SetCellValue(s2, "C1", "Giá bán")
	_ = f.SetCellValue(s2, "A2", "PIN-6V")
	_ = f.SetCellValue(s2, "B2", "Pin sạc 6V")
	_ = f.SetCellValue(s2, "C2", "250k")

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write dirty xlsx: %v", err)
	}
	return buf.Bytes()
}

func TestChatbotPricingDirtyExcelDryRunConflictRollbackAndWorkbench(t *testing.T) {
	svc := chatbothttp.NewService()
	principals := map[string]contracts.Principal{
		"adm-a": {ID: "u-adm-a", TenantID: "tenant-a", Kind: contracts.PrincipalUser, Roles: []string{"admin"}},
		"stf-a": {ID: "u-stf-a", TenantID: "tenant-a", Kind: contracts.PrincipalUser, Roles: []string{"staff"}},
		"adm-b": {ID: "u-adm-b", TenantID: "tenant-b", Kind: contracts.PrincipalUser, Roles: []string{"admin"}},
	}
	deps := module.CoreDeps{
		Authed: func(h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				pr, ok := principals[tok]
				if !ok {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				h(w, r, pr)
			}
		},
		AdminOnly: func(h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				pr, ok := principals[tok]
				if !ok {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				if len(pr.Roles) == 0 || pr.Roles[0] != "admin" {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				h(w, r, pr)
			}
		},
	}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux, deps)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	doJSON := func(method, path, tok string, body any) (int, map[string]any) {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	rawXLSX := buildDirtyWorkbook(t)
	b64 := base64.StdEncoding.EncodeToString(rawXLSX)

	stStaff, _ := doJSON(http.MethodPost, "/v1/chatbot/pricing/import", "stf-a", map[string]any{
		"document_id": "BG-2026", "version": 1, "effective_from": "2026-01-01", "xlsx_base64": b64,
	})
	if stStaff != http.StatusForbidden {
		t.Fatalf("staff must not import pricing, got %d", stStaff)
	}

	stImp, impRes := doJSON(http.MethodPost, "/v1/chatbot/pricing/import", "adm-a", map[string]any{
		"document_id": "BG-2026", "version": 1, "effective_from": "2026-01-01", "xlsx_base64": b64,
	})
	if stImp != http.StatusOK || impRes["imported"].(float64) != 3 || impRes["skipped"].(float64) != 3 {
		t.Fatalf("dirty xlsx import failed: status=%d res=%+v", stImp, impRes)
	}

	stRes, resBody := doJSON(http.MethodGet, "/v1/chatbot/pricing/resolve?q=CT-3T&as_of=2026-05-01", "stf-a", nil)
	if stRes != http.StatusOK || resBody["s9_verified"] != true || resBody["row_ref"] != "BangGia_Chinh!row-2" {
		t.Fatalf("resolve CT-3T failed: status=%d body=%+v", stRes, resBody)
	}

	stIso, _ := doJSON(http.MethodGet, "/v1/chatbot/pricing/resolve?q=CT-3T&as_of=2026-05-01", "adm-b", nil)
	if stIso != http.StatusNotFound {
		t.Fatalf("tenant-b must not see tenant-a pricing, got %d", stIso)
	}

	stDry, dryBody := doJSON(http.MethodPost, "/v1/chatbot/pricing/dry-run", "adm-a", map[string]any{
		"as_of":          "2026-06-01",
		"document_id":    "BG-2026",
		"version":        2,
		"effective_from": "2026-06-01",
		"entries": []pricing.PriceEntry{
			{SKU: "CT-3T", ProductName: "Cân treo 3 tấn", PriceRaw: "3.900.000đ", RowRef: "v2!row-2"},
		},
	})
	if stDry != http.StatusOK || len(dryBody["diffs"].([]any)) != 1 {
		t.Fatalf("dry-run diff failed: status=%d body=%+v", stDry, dryBody)
	}

	_, _ = doJSON(http.MethodPost, "/v1/chatbot/pricing/import", "adm-a", map[string]any{
		"document_id":    "BG-2026",
		"version":        2,
		"effective_from": "2026-06-01",
		"entries": []pricing.PriceEntry{
			{SKU: "CT-3T", ProductName: "Cân treo 3 tấn", PriceRaw: "3.900.000đ", RowRef: "v2!row-2"},
		},
	})
	stV2, v2Body := doJSON(http.MethodGet, "/v1/chatbot/pricing/resolve?q=CT-3T&as_of=2026-07-01", "stf-a", nil)
	if stV2 != http.StatusOK || v2Body["price"] != "3.900.000đ" {
		t.Fatalf("v2 active price expected 3.900.000đ, got %d %+v", stV2, v2Body)
	}

	_, _ = doJSON(http.MethodPost, "/v1/chatbot/pricing/import", "adm-a", map[string]any{
		"document_id":    "KM-HE-2026",
		"version":        1,
		"effective_from": "2026-06-01",
		"entries": []pricing.PriceEntry{
			{SKU: "CT-3T", ProductName: "Cân treo 3 tấn", PriceRaw: "3.700.000đ", RowRef: "km!row-2"},
		},
	})
	stConf, confBody := doJSON(http.MethodGet, "/v1/chatbot/pricing/resolve?q=CT-3T&as_of=2026-07-01", "stf-a", nil)
	if stConf != http.StatusConflict || confBody["status"] != "PRICE_CONFLICT" {
		t.Fatalf("expected 409 PRICE_CONFLICT, got %d %+v", stConf, confBody)
	}

	_, _ = doJSON(http.MethodPost, "/v1/chatbot/pricing/rollback", "adm-a", map[string]any{"document_id": "KM-HE-2026", "version": 1})
	_, _ = doJSON(http.MethodPost, "/v1/chatbot/pricing/rollback", "adm-a", map[string]any{"document_id": "BG-2026", "version": 2})
	stRb, rbBody := doJSON(http.MethodGet, "/v1/chatbot/pricing/resolve?q=CT-3T&as_of=2026-07-01", "stf-a", nil)
	if stRb != http.StatusOK || rbBody["price"] != "3.500.000đ" {
		t.Fatalf("expected rollback to v1 3.500.000đ, got %d %+v", stRb, rbBody)
	}

	stHo, hoBody := doJSON(http.MethodPost, "/v1/chatbot/handoffs", "stf-a", map[string]any{"customer": "Anh Nam", "question": "Cân 10 tấn bao nhiêu?"})
	if stHo != http.StatusCreated || hoBody["id"] != "ho-1" {
		t.Fatalf("create handoff failed: %d %+v", stHo, hoBody)
	}
	stCl, clBody := doJSON(http.MethodPost, "/v1/chatbot/handoffs/ho-1/claim", "stf-a", nil)
	if stCl != http.StatusOK || clBody["status"] != "claimed" {
		t.Fatalf("claim handoff failed: %d %+v", stCl, clBody)
	}
	stRp, rpBody := doJSON(http.MethodPost, "/v1/chatbot/handoffs/ho-1/reply", "stf-a", map[string]any{"reply": "Giá 7.000.000đ ạ"})
	if stRp != http.StatusOK || rpBody["status"] != "replied" {
		t.Fatalf("reply handoff failed: %d %+v", stRp, rpBody)
	}
	stClose, closeBody := doJSON(http.MethodPost, "/v1/chatbot/handoffs/ho-1/close", "stf-a", nil)
	if stClose != http.StatusOK || closeBody["status"] != "closed" {
		t.Fatalf("close handoff failed: %d %+v", stClose, closeBody)
	}

	stGap, gapBody := doJSON(http.MethodPost, "/v1/chatbot/gaps", "stf-a", map[string]any{"question": "Shop có giao tỉnh không?"})
	if stGap != http.StatusCreated || gapBody["id"] != "gap-1" {
		t.Fatalf("create gap failed: %d %+v", stGap, gapBody)
	}
	stProm, promBody := doJSON(http.MethodPost, "/v1/chatbot/gaps/gap-1/promote", "adm-a", map[string]any{"answer": "Có giao toàn quốc 2-3 ngày."})
	if stProm != http.StatusOK || promBody["status"] != "published" {
		t.Fatalf("promote gap failed: %d %+v", stProm, promBody)
	}
}
