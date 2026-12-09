// Package render creates draft documents only. It does not qualify legal templates.
package render

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"interim-registers/decimal"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

//go:embed helper.py direct_pdf.py template.xlsx fonts/*
var assets embed.FS

const Version = "draft-renderer-3.2-direct-experimental-decimal1"
const FormTemplate = "clra-form-xvii-draft-v2"
const SummaryTemplate = "data-quality-summary-v2"

type Request struct {
	TemplateID   string              `json:"template_id"`
	ManifestHash string              `json:"manifest_hash"`
	GeneratedAt  string              `json:"generated_at"`
	Scope        map[string]string   `json:"scope"`
	Rows         []map[string]string `json:"rows"`
}
type Result struct {
	XLSX, PDF             []byte
	XLSXSHA256, PDFSHA256 string
	Manifest              map[string]any
}
type Blocker struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
	Row     int    `json:"row"`
}
type BlockedError struct {
	Blockers []Blocker `json:"blockers"`
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("Draft rendering blocked: %d named fields or constraints need repair", len(e.Blockers))
}

var ScopeFields = []string{"contractor_name_address", "nature_location_work", "establishment_name_address", "principal_employer_name_address", "wage_period_from", "wage_period_to"}
var FormFields = []string{"employee_name", "employee_register_reference", "designation", "days_worked", "daily_or_piece_rate", "basic_wages", "dearness_allowance", "overtime_wages", "other_cash_allowances", "benefit_value", "total_wages", "pf", "esi", "fines", "damage_loss_deductions", "other_deductions", "total_deductions", "net_paid"}
var numeric = map[string]bool{"days_worked": true, "daily_or_piece_rate": true, "basic_wages": true, "dearness_allowance": true, "overtime_wages": true, "other_cash_allowances": true, "benefit_value": true, "total_wages": true, "pf": true, "esi": true, "fines": true, "damage_loss_deductions": true, "other_deductions": true, "total_deductions": true, "net_paid": true, "gross_wages": true, "attendance_days": true, "leave_days": true}

func DependencyHashes() map[string]string {
	h := map[string]string{}
	for _, n := range []string{"helper.py", "direct_pdf.py", "template.xlsx", "fonts/NotoSansKannada-Regular.ttf", "fonts/NotoSansKannada-Bold.ttf", "fonts/LICENSE.txt", "fonts/LiberationSans-Regular.ttf", "fonts/LiberationSans-Bold.ttf", "fonts/LICENSE-Liberation.txt"} {
		b, _ := assets.ReadFile(n)
		h[n] = Hash(b)
	}
	return h
}
func Hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func safeText(v string) bool {
	if !utf8.ValidString(v) {
		return false
	}
	for _, c := range v {
		if c == 0xfffe || c == 0xffff {
			return false
		}
		if c < 32 && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}
func Validate(r Request) []Blocker {
	var b []Blocker
	add := func(code, field, msg string, row int) { b = append(b, Blocker{code, field, msg, row}) }
	if r.TemplateID != FormTemplate && r.TemplateID != SummaryTemplate {
		add("UNSUPPORTED_TEMPLATE", "template_id", "Select an implemented draft template", 0)
		return b
	}
	if len(r.ManifestHash) > 64 || !safeText(r.ManifestHash) {
		add("INVALID_MANIFEST", "manifest_hash", "Manifest identifier must be at most 64 valid XML bytes", 0)
	}
	if strings.TrimSpace(r.ManifestHash) == "" {
		add("MISSING_MANIFEST", "manifest_hash", "Pin the reviewed input manifest", 0)
	}
	if _, e := time.Parse(time.RFC3339, r.GeneratedAt); e != nil {
		add("INVALID_GENERATION_TIME", "generated_at", "Use an explicit RFC3339 generation time", 0)
	}
	max := 100
	if currency := r.Scope["currency"]; currency != "" && !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(currency) {
		add("INVALID_CURRENCY", "currency", "Declare an uppercase three-letter currency code; symbols are not inferred", 0)
	}
	if scale := r.Scope["money_scale"]; scale != "" && scale != "2" {
		add("UNSUPPORTED_MONEY_SCALE", "money_scale", "Only explicit scale2 settled-money policy is supported; no rounding", 0)
	}
	if r.TemplateID == FormTemplate && (r.Scope["currency"] != "INR" || r.Scope["money_scale"] != "2") {
		add("CURRENCY_POLICY_REQUIRED", "currency", "This India draft supports explicitly selected INR and money_scale=2 only; no default or currency conversion", 0)
	}
	currencies := map[string]bool{}
	for i, row := range r.Rows {
		if c := row["currency"]; c != "" {
			currencies[c] = true
			if r.Scope["currency"] != "" && c != r.Scope["currency"] {
				add("CURRENCY_SCOPE_CONFLICT", "currency", "Explicit source currency differs from requested scope", i+1)
			}
		}
	}
	if len(currencies) > 1 {
		add("MIXED_CURRENCY", "currency", "Mixed currencies cannot be aggregated without a qualified conversion", 0)
	}
	if r.TemplateID == FormTemplate {
		max = 1000
	}
	if len(r.Rows) == 0 || len(r.Rows) > max {
		add("ROW_CAPACITY", "rows", fmt.Sprintf("This bounded template supports 1 through %d rows", max), 0)
	}
	if r.TemplateID == FormTemplate {
		for _, k := range ScopeFields {
			if strings.TrimSpace(r.Scope[k]) == "" {
				add("MISSING_REQUIRED_FORM_SCOPE", k, "Supply the explicit form scope; blank is not zero or not applicable", 0)
			}
		}
		for _, k := range []string{"wage_period_from", "wage_period_to"} {
			if r.Scope[k] != "" {
				if _, e := time.Parse("2006-01-02", r.Scope[k]); e != nil {
					add("INVALID_FORM_DATE", k, "Use ISO date YYYY-MM-DD", 0)
				}
			}
		}
		if r.Scope["wage_period_from"] > r.Scope["wage_period_to"] {
			add("INVALID_FORM_PERIOD", "wage_period_to", "Period end precedes start", 0)
		}
	}
	fields := []string{"employee_id", "employee_name", "establishment", "period"}
	if r.TemplateID == FormTemplate {
		fields = FormFields
	}
	for i, row := range r.Rows {
		for _, k := range fields {
			if strings.TrimSpace(row[k]) == "" {
				add("MISSING_REQUIRED_FORM_FIELD", k, "Supply this named field; no value will be inferred or replaced with zero", i+1)
			}
		}
		for key, limit := range map[string]int{"employee_name": 40, "employee_id": 24, "establishment": 40, "employee_register_reference": 24, "designation": 40, "remarks": 24} {
			if utf8.RuneCountInString(row[key]) > limit {
				add("TEXT_LAYOUT_CAPACITY", key, "Text exceeds bounded cell capacity; use a separately reviewed layout", i+1)
			}
		}
		for k, v := range row {
			for _, c := range v {
				if c > 126 && !(c >= 0x0c80 && c <= 0x0cff) && c != 0x200c && c != 0x200d {
					add("UNSUPPORTED_SCRIPT", k, "Only ASCII and Kannada text are supported by this experimental draft font/layout", i+1)
					break
				}
			}
			if strings.Count(v, "\n") > 1 || strings.ContainsAny(v, "\r\t") {
				add("TEXT_LAYOUT_CAPACITY", k, "At most two lines with one newline are supported", i+1)
			}

			if len(v) > 256 || !safeText(v) || !safeText(k) || len(k) > 64 {
				add("UNSAFE_OR_OVERSIZE_VALUE", k, "Use at most 256 UTF-8 bytes without XML control characters", i+1)
			}
			if numeric[k] && v != "" {
				scale, max := decimal.MoneyScale, decimal.MaxMoney
				if decimal.QuantityField(k) {
					scale, max = decimal.QuantityScale, decimal.MaxQuantity
				}
				if _, e := decimal.Parse(v, scale, max); e != nil {
					add("INVALID_NUMERIC_FIELD", k, e.Error(), i+1)
				}
			}

		}
		if r.TemplateID == FormTemplate {
			val := func(k string) int64 {
				scale, max := decimal.MoneyScale, decimal.MaxMoney
				if decimal.QuantityField(k) {
					scale, max = decimal.QuantityScale, decimal.MaxQuantity
				}
				n, _ := decimal.Parse(row[k], scale, max)
				return n
			}
			complete := true
			for _, k := range FormFields {
				if row[k] == "" {
					complete = false
				}
			}
			if complete {
				if val("basic_wages")+val("dearness_allowance")+val("overtime_wages")+val("other_cash_allowances") != val("total_wages") {
					add("WAGE_TOTAL_MISMATCH", "total_wages", "Explicit total must equal basic + dearness + overtime + other cash; benefit value excluded per specimen note", i+1)
				}
				if val("pf")+val("esi")+val("fines")+val("damage_loss_deductions")+val("other_deductions") != val("total_deductions") {
					add("DEDUCTION_TOTAL_MISMATCH", "total_deductions", "Explicit total deductions must reconcile with supplied deductions", i+1)
				}
				if val("total_wages")-val("total_deductions") != val("net_paid") {
					add("NET_PAY_MISMATCH", "net_paid", "Explicit net paid must equal total wages less total deductions", i+1)
				}
			}
			if val("days_worked") > 31000000 {
				add("DAYS_OUT_OF_RANGE", "days_worked", "This bounded monthly draft supports at most 31 days", i+1)
			}
			for key, limit := range map[string]int{"employee_name": 40, "employee_register_reference": 24, "designation": 40, "remarks": 24} {
				if utf8.RuneCountInString(row[key]) > limit {
					add("FORM_TEXT_CAPACITY", key, "Text exceeds visually bounded form-cell capacity; use a separately reviewed layout", i+1)
				}
			}
		}
		if r.TemplateID == SummaryTemplate {
			if _, e := time.Parse("2006-01", row["period"]); e != nil {
				add("INVALID_REPORTING_PERIOD", "period", "Use explicit YYYY-MM", i+1)
			}
		}
		if row["units_work"] != "" {
			add("UNSUPPORTED_PIECE_RATE", "units_work", "Piece-rate form semantics are not supported in this bounded slice", i+1)
		}
	}
	for k, v := range r.Scope {
		for _, c := range v {
			if c > 126 && !(c >= 0x0c80 && c <= 0x0cff) && c != 0x200c && c != 0x200d {
				add("UNSUPPORTED_SCRIPT", k, "Only ASCII and Kannada text are supported by this experimental draft font/layout", 0)
				break
			}
		}
		if strings.ContainsAny(v, "\n\r\t") {
			add("TEXT_LAYOUT_CAPACITY", k, "Scope must be a single line in this bounded draft", 0)
		}

		if utf8.RuneCountInString(v) > 160 || !safeText(v) || !safeText(k) || len(k) > 64 {
			add("OVERSIZE_SCOPE", k, "Scope values must be valid XML text of at most 160 code points", 0)
		}
	}
	return b
}
func Generate(ctx context.Context, r Request) (*Result, error) {
	if b := Validate(r); len(b) > 0 {
		return nil, &BlockedError{b}
	}
	engine, e := selectPDFEngine()
	if e != nil {
		return nil, e
	}
	if engine.Name == EngineChromium {
		release, e := acquirePDFSlot(ctx) // pdf_slots.go: bounded Chromium processes
		if e != nil {
			return nil, e
		}
		defer release()
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "register-render-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(dir)
	for _, n := range []string{"helper.py", "direct_pdf.py", "template.xlsx", "fonts/NotoSansKannada-Regular.ttf", "fonts/NotoSansKannada-Bold.ttf", "fonts/LICENSE.txt", "fonts/LiberationSans-Regular.ttf", "fonts/LiberationSans-Bold.ttf", "fonts/LICENSE-Liberation.txt"} {
		if n == "direct_pdf.py" && engine.Name == EngineChromium {
			continue // chromium mode never stages or imports the PyMuPDF writer
		}
		v, _ := assets.ReadFile(n)
		if e = os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0700); e != nil {
			return nil, e
		}
		if e = os.WriteFile(filepath.Join(dir, n), v, 0600); e != nil {
			return nil, e
		}
	}
	in, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	if e = os.WriteFile(filepath.Join(dir, "request.json"), in, 0600); e != nil {
		return nil, e
	}
	helperArgs := []string{filepath.Join(dir, "helper.py"), dir}
	if engine.Name == EngineChromium {
		helperArgs = append(helperArgs, "--xlsx-only")
	}
	cmd := exec.CommandContext(ctx, "python3", helperArgs...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+dir, "XDG_CACHE_HOME="+dir+"/cache")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err != nil {
		if blocked := layoutFailure(out); blocked != nil {
			return nil, blocked
		}
		return nil, fmt.Errorf("draft renderer unavailable or failed: %w: %.1000s", err, out)
	}
	x, e := os.ReadFile(filepath.Join(dir, "draft.xlsx"))
	if e != nil {
		return nil, e
	}
	var p []byte
	var chromium *chromiumOutcome
	if engine.Name == EngineChromium {
		if _, statErr := os.Stat(filepath.Join(dir, "draft.pdf")); statErr == nil {
			return nil, fmt.Errorf("PDF_ENGINE_CONFUSION: xlsx-only helper produced a PDF")
		}
		if chromium, e = chromiumPDF(ctx, engine, dir, x); e != nil {
			return nil, e
		}
		p = chromium.PDF
	} else if p, e = os.ReadFile(filepath.Join(dir, "draft.pdf")); e != nil {
		return nil, e
	}
	if len(x) < 100 || len(p) < 100 || !strings.HasPrefix(string(p), "%PDF-") {
		return nil, fmt.Errorf("renderer produced invalid document bytes")
	}
	template, _ := assets.ReadFile("template.xlsx")
	m := map[string]any{"renderer_version": Version, "template_id": r.TemplateID, "source_template_sha256": Hash(template), "input_manifest_hash": r.ManifestHash, "generated_at": r.GeneratedAt, "qualification": "UNQUALIFIED_DRAFT_ONLY", "xlsx_sha256": Hash(x), "pdf_sha256": Hash(p), "pdf_conversion": "MuPDF direct rendering from exact returned XLSX; controlled geometry and pinned fonts; Kannada shaped with ActualText", "font_limitation": "Source Arial retained in XLSX; PDF uses pinned Liberation Sans fallback and Noto Sans Kannada. Tested fixture only; raw MuPDF extraction and cross-viewer Kannada search/copy are unqualified.", "pagination": "16 records per repeated source-form sheet; draft print setup, not prescribed pagination", "untouched_fields": []string{"workman_signature", "contractor_initials", "contractor_signature", "signature_date"}, "scope": r.Scope, "rows": r.Rows}
	runtimeBytes, runtimeErr := os.ReadFile(filepath.Join(dir, "runtime.json"))
	if runtimeErr != nil {
		return nil, runtimeErr
	}
	var runtimeInfo map[string]any
	if json.Unmarshal(runtimeBytes, &runtimeInfo) != nil {
		return nil, fmt.Errorf("invalid runtime manifest")
	}
	engineInfo := map[string]any{"name": engine.Name, "selected_by": engine.SelectedBy}
	if chromium != nil {
		if runtimeInfo["xlsx_sha256"] != Hash(x) {
			return nil, fmt.Errorf("runtime manifest XLSX hash does not match returned workbook")
		}
		pageMap := make([]any, 0, len(chromium.Stats.Pages))
		formPages := 0
		for _, pg := range chromium.Stats.Pages {
			pageMap = append(pageMap, pg)
			if strings.HasPrefix(pg.Sheet, "FORM_XVII_") {
				formPages++
			}
		}
		runtimeInfo["pdf_engine"] = "Chromium headless print-to-pdf of Go-controlled HTML grid mirroring direct_pdf.py geometry; Kannada HarfBuzz shaping by Chromium"
		runtimeInfo["font_sha256"] = chromium.Fonts
		runtimeInfo["form_pages"] = formPages
		runtimeInfo["page_map"] = pageMap
		runtimeInfo["cells_written"] = chromium.Stats.Cells
		runtimeInfo["shaped_cells"] = chromium.Stats.Shaped
		runtimeInfo["pdf_duration_seconds"] = chromium.Duration
		runtimeInfo["pdf_sha256"] = Hash(p)
		runtimeInfo["html_sha256"] = chromium.HTMLSHA256
		runtimeInfo["html_grid_version"] = HTMLGridVersion
		runtimeInfo["pdf_embedded_fonts"] = chromium.PDFFonts
		engineInfo["chromium_version"] = chromium.Version
		engineInfo["chromium_sha256"] = engine.SHA256
		engineInfo["chromium_sha256_pinned"] = engine.Pinned
		engineInfo["chromium_sandbox"] = chromium.Sandbox
		engineInfo["html_sha256"] = chromium.HTMLSHA256
		engineInfo["html_grid_version"] = HTMLGridVersion
		engineInfo["planned_pages"] = len(chromium.Stats.Pages)
		m["pdf_conversion"] = "Chromium headless print-to-pdf of a Go-generated controlled HTML grid read from the exact returned XLSX; geometry mirrors direct_pdf.py; pinned fonts hash-verified and embedded; Kannada shaped by Chromium/HarfBuzz as searchable text"
		m["font_limitation"] = "Source Arial retained in XLSX; PDF uses pinned Liberation Sans with Noto Sans Kannada fallback. Tested fixture only; Kannada line wrapping is estimated before shaping and cross-viewer search/copy are unqualified."
	}
	m["pdf_engine"] = engineInfo
	m["runtime"] = runtimeInfo
	m["dependency_hashes"] = DependencyHashes()
	m["numeric_policy"] = decimal.Version
	m["numeric_layout_policy"] = "Monetary and rate cells must fit one line at the existing pinned-font size; otherwise LAYOUT_AMOUNT_WIDTH blocks publication. No wrapping, shrinking, rounding or scientific notation."
	m["source_style_extension"] = "Row29 copies row28 style in XLSX and PDF for the sixteenth record; controlled geometry is not Excel pixel-equivalence"
	return &Result{x, p, Hash(x), Hash(p), m}, nil
}

func layoutFailure(out []byte) *BlockedError {
	matches := regexp.MustCompile(`(?:ValueError|RuntimeError): (LAYOUT_AMOUNT_WIDTH|NUMERIC_CELL_WIDTH_EXCEEDED|CELL_TEXT_OVERFLOW) ([A-Za-z0-9_]+![A-Z]+[0-9]+)`).FindSubmatch(out)
	if len(matches) != 3 {
		return nil
	}
	return &BlockedError{Blockers: []Blocker{{Code: string(matches[1]), Field: string(matches[2]), Message: "This exact value cannot be rendered legibly in the current draft cell; use a separately reviewed layout. No value was truncated or rounded."}}}
}
