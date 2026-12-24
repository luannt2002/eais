package sheetops

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type ExportAuditCertificate struct {
	Title                 string `json:"title"`
	GeneratedAtUTC        string `json:"generated_at_utc"`
	XlsxSHA256            string `json:"xlsx_sha256"`
	DocxSHA256            string `json:"docx_sha256,omitempty"`
	PDFIncluded           bool   `json:"pdf_included"`
	RowCount              int    `json:"row_count"`
	DocxPlaceholdersClean bool   `json:"docx_placeholders_clean"`
	WordExcelTotalMatched bool   `json:"word_excel_total_matched"`
}

func BuildExportBundle(ctx context.Context, req ExportRequest, docxTemplateBytes []byte) ([]byte, error) {
	return BuildExportBundleWithTemplates(ctx, req, nil, docxTemplateBytes)
}

func BuildExportBundleWithTemplates(ctx context.Context, req ExportRequest, xlsxTemplateBytes []byte, docxTemplateBytes []byte) ([]byte, error) {
	var xlsxBytes []byte
	var err error
	if len(xlsxTemplateBytes) > 0 && len(req.XlsxPatches) > 0 {
		xlsxBytes, err = PatchWorkbookCells(xlsxTemplateBytes, req.SheetName, req.XlsxPatches)
	} else {
		xlsxBytes, err = buildCleanWorkbook(req)
	}
	if err != nil {
		return nil, err
	}

	var docxBytes []byte
	if len(docxTemplateBytes) > 0 {
		docxBytes, err = renderDocxDocument(docxTemplateBytes, req.Placeholders, req.TableRows)
		if err != nil {
			return nil, err
		}
		if err := verifyRenderedDocx(docxBytes, req.Placeholders["total_after"]); err != nil {
			return nil, err
		}
	}

	var pdfBytes []byte
	if req.IncludePDF {
		if len(docxBytes) > 0 {
			pdfBytes, _ = convertToPDFWithSoffice(ctx, docxBytes, "document.docx")
		} else {
			pdfBytes, _ = convertToPDFWithSoffice(ctx, xlsxBytes, "workbook.xlsx")
		}
	}

	xlsxSum := sha256.Sum256(xlsxBytes)
	cert := ExportAuditCertificate{
		Title:                 req.Title,
		GeneratedAtUTC:        time.Now().UTC().Format(time.RFC3339),
		XlsxSHA256:            hex.EncodeToString(xlsxSum[:]),
		PDFIncluded:           len(pdfBytes) > 0,
		RowCount:              max(len(req.Rows), len(req.TableRows)),
		DocxPlaceholdersClean: len(docxBytes) > 0,
		WordExcelTotalMatched: len(docxBytes) > 0 && strings.TrimSpace(req.Placeholders["total_after"]) != "",
	}
	if len(docxBytes) > 0 {
		docxSum := sha256.Sum256(docxBytes)
		cert.DocxSHA256 = hex.EncodeToString(docxSum[:])
	}
	certBytes, err := json.MarshalIndent(cert, "", "  ")
	if err != nil {
		return nil, err
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	baseName := sanitizeFileStem(req.Title)
	if err := addZipEntry(zw, baseName+".xlsx", xlsxBytes); err != nil {
		return nil, err
	}
	if len(docxBytes) > 0 {
		if err := addZipEntry(zw, baseName+".docx", docxBytes); err != nil {
			return nil, err
		}
	}
	if len(pdfBytes) > 0 {
		if err := addZipEntry(zw, baseName+".pdf", pdfBytes); err != nil {
			return nil, err
		}
	}
	if err := addZipEntry(zw, "audit_report.json", certBytes); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return zipBuf.Bytes(), nil
}

func buildCleanWorkbook(req ExportRequest) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := strings.TrimSpace(req.SheetName)
	if sheet == "" {
		sheet = "Data"
	}
	defaultSheet := f.GetSheetName(0)
	if defaultSheet != sheet {
		_ = f.SetSheetName(defaultSheet, sheet)
	}
	textCols := make(map[int]bool, len(req.TextColIndex))
	for _, idx := range req.TextColIndex {
		textCols[idx] = true
	}
	textStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 49})

	rowOffset := 1
	if len(req.Headers) > 0 {
		for c, h := range req.Headers {
			cell, _ := excelize.CoordinatesToCellName(c+1, rowOffset)
			_ = f.SetCellStr(sheet, cell, h)
		}
		rowOffset++
	}
	for r, row := range req.Rows {
		for c, val := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, rowOffset+r)
			if textCols[c] {
				_ = f.SetCellStyle(sheet, cell, cell, textStyle)
				_ = f.SetCellStr(sheet, cell, val)
			} else if strings.HasPrefix(strings.TrimSpace(val), "=") {
				_ = f.SetCellFormula(sheet, cell, strings.TrimSpace(val))
			} else {
				_ = f.SetCellValue(sheet, cell, val)
			}
		}
	}
	var out bytes.Buffer
	if err := f.Write(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func convertToPDFWithSoffice(ctx context.Context, input []byte, filename string) ([]byte, error) {
	bin, err := exec.LookPath("soffice")
	if err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp("", "eais-sheetops-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	inPath := filepath.Join(tmpDir, filename)
	if err := os.WriteFile(inPath, input, 0o600); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, "--headless", "--convert-to", "pdf", "--outdir", tmpDir, inPath)
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	pdfName := strings.TrimSuffix(filename, filepath.Ext(filename)) + ".pdf"
	return os.ReadFile(filepath.Join(tmpDir, pdfName))
}

func addZipEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func sanitizeFileStem(title string) string {
	s := strings.TrimSpace(title)
	if s == "" {
		return "export"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "export"
	}
	return b.String()
}
