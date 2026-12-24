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
