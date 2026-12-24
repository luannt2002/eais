package sheetops

type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

type AuditFinding struct {
	Sheet    string   `json:"sheet"`
	Cell     string   `json:"cell"`
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Expected string   `json:"expected,omitempty"`
	Actual   string   `json:"actual,omitempty"`
	Message  string   `json:"message"`
}

type ForeignKeyRule struct {
	FromSheet  string `json:"from_sheet"`
	FromCol    string `json:"from_col,omitempty"`
	FromHeader string `json:"from_header,omitempty"`
	ToSheet    string `json:"to_sheet"`
	ToCol      string `json:"to_col,omitempty"`
	ToHeader   string `json:"to_header,omitempty"`
	StartRow   int    `json:"start_row"`
}

type ThresholdRule struct {
	Sheet           string  `json:"sheet"`
	Col             string  `json:"col,omitempty"`
	ColHeader       string  `json:"col_header,omitempty"`
	StartRow        int     `json:"start_row"`
	MaxValue        float64 `json:"max_value"`
	ScaleDivisor    float64 `json:"scale_divisor,omitempty"`
	PairedColHeader string  `json:"paired_col_header,omitempty"`
}

type AuditRuleSet struct {
	Label             string           `json:"label,omitempty"`
	TotalRowKeywords  []string         `json:"total_row_keywords,omitempty"`
	NoNegativeSheets  []string         `json:"no_negative_sheets,omitempty"`
	TextCodeCols      []string         `json:"text_code_cols,omitempty"`
	TextCodeHeaders   []string         `json:"text_code_headers,omitempty"`
	SheetFilter       string           `json:"sheet_filter,omitempty"`
	SummarySheets     []string         `json:"summary_sheets,omitempty"`
	RequiredHeaders   []string         `json:"required_headers,omitempty"`
	ForeignKeyRules   []ForeignKeyRule `json:"foreign_key_rules,omitempty"`
	ThresholdRules    []ThresholdRule  `json:"threshold_rules,omitempty"`
	CrossFileSumSheet string           `json:"cross_file_sum_sheet,omitempty"`
	CrossFileSumCell  string           `json:"cross_file_sum_cell,omitempty"`
}

type AuditReport struct {
	OK               bool           `json:"ok"`
	ErrorCount       int            `json:"error_count"`
	WarningCount     int            `json:"warning_count"`
	TotalSheets      int            `json:"total_sheets"`
	ScannedSheets    []string       `json:"scanned_sheets,omitempty"`
	MatchedRule      string         `json:"matched_rule,omitempty"`
	MatchedRuleLabel string         `json:"matched_rule_label,omitempty"`
	FileSHA256       string         `json:"file_sha256"`
	Findings         []AuditFinding `json:"findings"`
	SummaryText      string         `json:"summary_text"`
}

type AllocationMember struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Weight      string `json:"weight"`
	Period1Base string `json:"period1_base"`
	Period2Base string `json:"period2_base"`
	Period1Mult string `json:"period1_mult"`
	Period2Mult string `json:"period2_mult"`
	Excluded    bool   `json:"excluded,omitempty"`
}

type AllocationRequest struct {
	BudgetCap   int64              `json:"budget_cap"`
	RoundStep   int64              `json:"round_step,omitempty"`
	Members     []AllocationMember `json:"members"`
	Description string             `json:"description,omitempty"`
}

type AllocationItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	RawShare  string `json:"raw_share"`
	Allocated int64  `json:"allocated"`
	Excluded  bool   `json:"excluded,omitempty"`
}

type AllocationResult struct {
	BudgetCap       int64            `json:"budget_cap"`
	TotalAllocated  int64            `json:"total_allocated"`
	RemainingBudget int64            `json:"remaining_budget"`
	ActiveCount     int              `json:"active_count"`
	Items           []AllocationItem `json:"items"`
}

type BalanceLine struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Current  int64  `json:"current"`
	Locked   bool   `json:"locked"`
	MinValue int64  `json:"min_value,omitempty"`
	CellRef  string `json:"cell_ref,omitempty"`
}

type ParsedWorkbookLines struct {
	Sheets   []string      `json:"sheets"`
	Sheet    string        `json:"sheet"`
	NameCol  string        `json:"name_col"`
	ValueCol string        `json:"value_col"`
	StartRow int           `json:"start_row"`
	TotalSum int64         `json:"total_sum"`
	Lines    []BalanceLine `json:"lines"`
}

type BalanceRequest struct {
	TargetTotal int64         `json:"target_total"`
	RoundStep   int64         `json:"round_step,omitempty"`
	Lines       []BalanceLine `json:"lines"`
}

type DiffRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
	Locked bool   `json:"locked"`
}

type BalanceResult struct {
	TargetTotal int64     `json:"target_total"`
	BeforeTotal int64     `json:"before_total"`
	AfterTotal  int64     `json:"after_total"`
	Discrepancy int64     `json:"discrepancy"`
	DiffRows    []DiffRow `json:"diff_rows"`
}

type WeightOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type ReferenceSource struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Notes string `json:"notes,omitempty"`
}

type TenantWorkbenchConfig struct {
	Title              string            `json:"title,omitempty"`
	Subtitle           string            `json:"subtitle,omitempty"`
	UILayout           string            `json:"ui_layout,omitempty"`
	DefaultSheetFilter string            `json:"default_sheet_filter,omitempty"`
	DefaultExportTitle string            `json:"default_export_title,omitempty"`
	SystemPrompt       string            `json:"system_prompt,omitempty"`
	ReferenceSources   []ReferenceSource `json:"reference_sources,omitempty"`
	RoundingStep       int64             `json:"rounding_step,omitempty"`
	Period1Base        string            `json:"period1_base,omitempty"`
	Period1Mult        string            `json:"period1_mult,omitempty"`
	Period2Base        string            `json:"period2_base,omitempty"`
	Period2Mult        string            `json:"period2_mult,omitempty"`
	WeightOptions      []WeightOption    `json:"weight_options,omitempty"`
	TemplateDocCodes   map[string]string `json:"template_doc_codes,omitempty"`
}

type ExportRequest struct {
	Title        string              `json:"title"`
	SheetName    string              `json:"sheet_name,omitempty"`
	Headers      []string            `json:"headers,omitempty"`
	TextColIndex []int               `json:"text_col_index,omitempty"`
	Rows         [][]string          `json:"rows,omitempty"`
	XlsxTemplate string              `json:"xlsx_template,omitempty"`
	XlsxPatches  map[string]int64    `json:"xlsx_patches,omitempty"`
	DocxTemplate string              `json:"docx_template,omitempty"`
	Placeholders map[string]string   `json:"placeholders,omitempty"`
	TableRows    []map[string]string `json:"table_rows,omitempty"`
	IncludePDF   bool                `json:"include_pdf,omitempty"`
}
