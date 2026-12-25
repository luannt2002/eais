package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/plugins/sheetops"
	"github.com/xuri/excelize/v2"
)

func TestSheetOpsHTTPFlowAuditSolveAndExport(t *testing.T) {
	rt := &packloader.Runtime{Meta: meta.Meta{Tenant: "t1"}}
	srv := &server{runtimeState: runtimeState{app: &runtime.App{RT: rt}}}
	pr := contracts.Principal{TenantID: "t1", ID: "u-fin-1", Roles: []string{"admin"}}

	f := excelize.NewFile()
	_ = f.SetCellValue("Sheet1", "A1", "Item")
	_ = f.SetCellValue("Sheet1", "B1", "Amount")
	_ = f.SetCellStr("Sheet1", "A2", "4.8132E+12")
	_ = f.SetCellValue("Sheet1", "B2", 100)
	_ = f.SetCellValue("Sheet1", "A3", "Tổng cộng")
	_ = f.SetCellValue("Sheet1", "B3", 100)
	var xbuf bytes.Buffer
	if err := f.Write(&xbuf); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, _ := mw.CreateFormFile("file", "sample.xlsx")
	_, _ = fw.Write(xbuf.Bytes())
	_ = mw.Close()

	reqAudit := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/audit", &mp)
	reqAudit.Header.Set("Content-Type", mw.FormDataContentType())
	recAudit := httptest.NewRecorder()
	srv.sheetOpsAudit(recAudit, reqAudit, pr)
	if recAudit.Code != http.StatusOK {
		t.Fatalf("audit status = %d, want 200: %s", recAudit.Code, recAudit.Body.String())
	}
	var rep sheetops.AuditReport
	if err := json.Unmarshal(recAudit.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.OK || rep.ErrorCount < 2 {
		t.Fatalf("expected >=2 errors from audit, got %+v", rep)
	}

	solvePayload := `{"mode":"locked_balance","balance":{"target_total":10000,"lines":[{"id":"l1","name":"Locked","current":6000,"locked":true},{"id":"l2","name":"Flex","current":5000,"locked":false}]}}`
	reqSolve := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/solve", bytes.NewBufferString(solvePayload))
	recSolve := httptest.NewRecorder()
	srv.sheetOpsSolve(recSolve, reqSolve, pr)
	if recSolve.Code != http.StatusOK {
		t.Fatalf("solve status = %d, want 200: %s", recSolve.Code, recSolve.Body.String())
	}

	expPayload := `{"title":"Test Export","sheet_name":"Data","headers":["Code","Value"],"text_col_index":[0],"rows":[["001234","5000"]]}`
	reqExp := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/export", bytes.NewBufferString(expPayload))
	recExp := httptest.NewRecorder()
	srv.sheetOpsExport(recExp, reqExp, pr)
	if recExp.Code != http.StatusOK {
		t.Fatalf("export status = %d, want 200: %s", recExp.Code, recExp.Body.String())
	}
	if _, err := zip.NewReader(bytes.NewReader(recExp.Body.Bytes()), int64(recExp.Body.Len())); err != nil {
		t.Fatalf("invalid zip returned: %v", err)
	}
}

func TestSheetOpsHTTPNewOfficeFlows(t *testing.T) {
	rt := &packloader.Runtime{Meta: meta.Meta{Tenant: "t1"}}
	srv := &server{runtimeState: runtimeState{app: &runtime.App{RT: rt}}}
	pr := contracts.Principal{TenantID: "t1", ID: "u-office-1", Roles: []string{"admin"}}

	csvBase := []byte("Hạng mục;Số CCCD;Số tiền\nMục A;001234567890;1000\nMục B;001234567891;2000\nMục A;001234567890;1000\n")
	csvTarget := []byte("Hạng mục;Số CCCD;Số tiền\nMục A;001234567890;1500\nMục C;001234567892;3000\n")

	// 1. Audit with CSV auto-conversion + hygiene scan (PII + duplicate key)
	var mpAudit bytes.Buffer
	mwA := multipart.NewWriter(&mpAudit)
	fwA, _ := mwA.CreateFormFile("file", "bao_cao.csv")
	_, _ = fwA.Write(csvBase)
	_ = mwA.Close()
	reqA := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/audit", &mpAudit)
	reqA.Header.Set("Content-Type", mwA.FormDataContentType())
	recA := httptest.NewRecorder()
	srv.sheetOpsAudit(recA, reqA, pr)
	if recA.Code != http.StatusOK {
		t.Fatalf("audit csv status = %d: %s", recA.Code, recA.Body.String())
	}
	var rep sheetops.AuditReport
	if err := json.Unmarshal(recA.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.WarningCount < 2 {
		t.Fatalf("expected hygiene warnings (PII + duplicate key), got %+v", rep)
	}

	// 2. Diff between two CSV files
	var mpDiff bytes.Buffer
	mwD := multipart.NewWriter(&mpDiff)
	f1, _ := mwD.CreateFormFile("base_file", "base.csv")
	_, _ = f1.Write(csvBase)
	f2, _ := mwD.CreateFormFile("target_file", "target.csv")
	_, _ = f2.Write(csvTarget)
	_ = mwD.WriteField("key_col", "A")
	_ = mwD.WriteField("value_col", "C")
	_ = mwD.Close()
	reqD := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/diff", &mpDiff)
	reqD.Header.Set("Content-Type", mwD.FormDataContentType())
	recD := httptest.NewRecorder()
	srv.sheetOpsDiff(recD, reqD, pr)
	if recD.Code != http.StatusOK {
		t.Fatalf("diff status = %d: %s", recD.Code, recD.Body.String())
	}

	// 3. Merge preview (format=json) with multiple CSV files
	var mpMerge bytes.Buffer
	mwM := multipart.NewWriter(&mpMerge)
	mf1, _ := mwM.CreateFormFile("files", "phong_1.csv")
	_, _ = mf1.Write(csvBase)
	mf2, _ := mwM.CreateFormFile("files", "phong_2.csv")
	_, _ = mf2.Write(csvTarget)
	_ = mwM.WriteField("format", "json")
	_ = mwM.Close()
	reqM := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/merge", &mpMerge)
	reqM.Header.Set("Content-Type", mwM.FormDataContentType())
	recM := httptest.NewRecorder()
	srv.sheetOpsMerge(recM, reqM, pr)
	if recM.Code != http.StatusOK {
		t.Fatalf("merge status = %d: %s", recM.Code, recM.Body.String())
	}
	var mSum sheetops.MergeSummary
	if err := json.Unmarshal(recM.Body.Bytes(), &mSum); err != nil {
		t.Fatal(err)
	}
	if mSum.FileCount != 2 || mSum.TotalRows != 5 {
		t.Fatalf("unexpected merge summary: %+v", mSum)
	}

	// 4. Compare scenarios XLSX export
	cmpPayload := `{"title":"So sánh PA","scenarios":[{"label":"PA 1","target_total":1000,"after_total":1000,"discrepancy":0,"rows":[{"id":"1","name":"Mục A","before":500,"after":1000,"delta":500}]},{"label":"PA 2","target_total":1200,"after_total":1200,"discrepancy":0,"rows":[{"id":"1","name":"Mục A","before":500,"after":1200,"delta":700}]}]}`
	reqC := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/compare-scenarios", bytes.NewBufferString(cmpPayload))
	recC := httptest.NewRecorder()
	srv.sheetOpsCompareScenarios(recC, reqC, pr)
	if recC.Code != http.StatusOK {
		t.Fatalf("compare-scenarios status = %d: %s", recC.Code, recC.Body.String())
	}
	if _, err := excelize.OpenReader(bytes.NewReader(recC.Body.Bytes())); err != nil {
		t.Fatalf("invalid xlsx from compare-scenarios: %v", err)
	}

	// 5. Aggregate (Group-By & Sum) preview
	var mpAgg bytes.Buffer
	mwG := multipart.NewWriter(&mpAgg)
	fg, _ := mwG.CreateFormFile("file", "chi_phi.csv")
	_, _ = fg.Write(csvBase)
	_ = mwG.WriteField("group_col", "A")
	_ = mwG.WriteField("value_col", "C")
	_ = mwG.WriteField("format", "json")
	_ = mwG.Close()
	reqG := httptest.NewRequest(http.MethodPost, "/v1/plugins/sheetops/aggregate", &mpAgg)
	reqG.Header.Set("Content-Type", mwG.FormDataContentType())
	recG := httptest.NewRecorder()
	srv.sheetOpsAggregate(recG, reqG, pr)
	if recG.Code != http.StatusOK {
		t.Fatalf("aggregate status = %d: %s", recG.Code, recG.Body.String())
	}
	var aggRep sheetops.AggregateReport
	if err := json.Unmarshal(recG.Body.Bytes(), &aggRep); err != nil {
		t.Fatal(err)
	}
	if aggRep.GroupCount != 2 || aggRep.GrandTotal != 4000 {
		t.Fatalf("unexpected aggregate report: %+v", aggRep)
	}
}
