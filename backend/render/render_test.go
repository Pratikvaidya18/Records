package render

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func summary() Request {
	return Request{SummaryTemplate, "fixture-manifest", "2026-10-17T10:00:00Z", map[string]string{}, []map[string]string{{"employee_id": "E-001", "employee_name": "Synthetic Worker", "establishment": "Synthetic Site", "period": "2026-09", "gross_wages": "30000.00", "attendance_days": "26", "leave_days": "0"}}}
}
func form() Request {
	r := summary()
	r.TemplateID = FormTemplate
	r.Scope = map[string]string{"currency": "INR", "money_scale": "2", "contractor_name_address": "Synthetic Contractor, Demo Road", "nature_location_work": "Synthetic clerical work, Demo Site", "establishment_name_address": "Synthetic Establishment, Demo Road", "principal_employer_name_address": "Synthetic Principal Employer, Demo Road", "wage_period_from": "2026-09-01", "wage_period_to": "2026-09-30"}
	r.Rows = []map[string]string{{"employee_name": "Synthetic Worker", "employee_register_reference": "WR-001", "designation": "Clerk", "days_worked": "26", "daily_or_piece_rate": "1000.00", "basic_wages": "26000.00", "dearness_allowance": "2000.00", "overtime_wages": "0.00", "other_cash_allowances": "2000.00", "benefit_value": "0.00", "total_wages": "30000.00", "pf": "1800.00", "esi": "225.00", "fines": "0.00", "damage_loss_deductions": "0.00", "other_deductions": "0.00", "total_deductions": "2025.00", "net_paid": "27975.00"}}
	return r
}
func TestRequiredFields(t *testing.T) {
	r := form()
	delete(r.Rows[0], "net_paid")
	b := Validate(r)
	if len(b) != 1 || b[0].Field != "net_paid" {
		t.Fatalf("wrong blockers %+v", b)
	}
	r = form()
	r.Rows[0]["total_wages"] = "NaN"
	if len(Validate(r)) == 0 {
		t.Fatal("NaN accepted")
	}
	r = form()
	for len(r.Rows) < 1001 {
		r.Rows = append(r.Rows, r.Rows[0])
	}
	if len(Validate(r)) == 0 {
		t.Fatal("overflow accepted")
	}
}
func TestRenderIntegration(t *testing.T) {
	if os.Getenv("RENDER_INTEGRATION") != "1" {
		t.Skip("requires installed Python/openpyxl and LibreOffice")
	}
	for _, r := range []Request{summary(), form()} {
		out, e := Generate(context.Background(), r)
		if e != nil {
			t.Fatal(e)
		}
		if out.XLSXSHA256 != Hash(out.XLSX) || out.PDFSHA256 != Hash(out.PDF) {
			t.Fatal("byte/hash mismatch")
		}
		z, e := zip.NewReader(bytes.NewReader(out.XLSX), int64(len(out.XLSX)))
		if e != nil {
			t.Fatal(e)
		}
		var all string
		for _, f := range z.File {
			if strings.Contains(f.Name, "worksheets/") {
				rd, _ := f.Open()
				b, _ := io.ReadAll(rd)
				rd.Close()
				all += string(b)
			}
		}
		for _, want := range []string{"Synthetic Worker", "30000.00", "NOT STATUTORILY QUALIFIED"} {
			if want == "NOT STATUTORILY QUALIFIED" && r.TemplateID == SummaryTemplate {
				continue
			}
			if !strings.Contains(all, want) {
				t.Fatalf("missing golden %s", want)
			}
		}
		if strings.Contains(all, "<f>") {
			t.Fatal("formula generated")
		}
		if d := os.Getenv("RENDER_EVIDENCE_DIR"); d != "" {
			os.MkdirAll(d, 0700)
			os.WriteFile(d+"/"+r.TemplateID+".xlsx", out.XLSX, 0600)
			os.WriteFile(d+"/"+r.TemplateID+".pdf", out.PDF, 0600)
			m, _ := json.MarshalIndent(out.Manifest, "", "  ")
			os.WriteFile(d+"/"+r.TemplateID+".json", m, 0600)
		}
	}
}
func TestFormulaLiteral(t *testing.T) {
	if os.Getenv("RENDER_INTEGRATION") != "1" {
		t.Skip("integration")
	}
	r := summary()
	r.Rows[0]["employee_name"] = "=1+1"
	out, e := Generate(context.Background(), r)
	if e != nil {
		t.Fatal(e)
	}
	z, _ := zip.NewReader(bytes.NewReader(out.XLSX), int64(len(out.XLSX)))
	for _, f := range z.File {
		if strings.Contains(f.Name, "worksheets/") {
			rd, _ := f.Open()
			b, _ := io.ReadAll(rd)
			rd.Close()
			if strings.Contains(string(b), "<f>") {
				t.Fatal("formula injection")
			}
		}
	}
}
func TestControlsAndReconciliation(t *testing.T) {
	for _, v := range []string{"bad\u0010", "bad\uffff", "bad\ufffe"} {
		r := form()
		r.Scope["nature_location_work"] = v
		if len(Validate(r)) == 0 {
			t.Fatal("invalid XML scope accepted")
		}
		r = form()
		r.Rows[0]["employee_name"] = v
		if len(Validate(r)) == 0 {
			t.Fatal("invalid XML row accepted")
		}
	}
	for _, k := range []string{"total_wages", "total_deductions", "net_paid"} {
		r := form()
		r.Rows[0][k] = "1"
		if len(Validate(r)) == 0 {
			t.Fatalf("inconsistent %s accepted", k)
		}
	}
	r := summary()
	delete(r.Rows[0], "gross_wages")
	if len(Validate(r)) != 0 {
		t.Fatal("unknown optional gross must remain blank")
	}
}

func TestPaginationKannadaFixtures(t *testing.T) {
	if os.Getenv("RENDER_PAGINATION") != "1" {
		t.Skip("actual PDF experiments")
	}
	for _, n := range []int{16, 17, 32, 33} {
		r := form()
		one := r.Rows[0]
		r.Rows = nil
		for i := 1; i <= n; i++ {
			row := map[string]string{}
			for k, v := range one {
				row[k] = v
			}
			row["employee_name"] = fmt.Sprintf("Synthetic Worker %02d", i)
			row["employee_register_reference"] = fmt.Sprintf("WR-%03d", i)
			r.Rows = append(r.Rows, row)
		}
		out, e := Generate(context.Background(), r)
		if e != nil {
			t.Fatal(e)
		}
		d := os.Getenv("RENDER_EVIDENCE_DIR")
		if d != "" {
			os.MkdirAll(d, 0700)
			stem := fmt.Sprintf("%s/pagination-%d", d, n)
			os.WriteFile(stem+".xlsx", out.XLSX, 0600)
			os.WriteFile(stem+".pdf", out.PDF, 0600)
			m, _ := json.MarshalIndent(out.Manifest, "", "  ")
			os.WriteFile(stem+".json", m, 0600)
		}
	}
	r := form()
	r.Rows[0]["employee_name"] = "ಕೃಷ್ಣ ಶ್ರೀನಿವಾಸ್"
	r.Rows[0]["designation"] = "ಕಾರ್ಮಿಕ"
	r.Rows[0]["remarks"] = "ಪರೀಕ್ಷೆ"
	r.Scope["establishment_name_address"] = "ಪರೀಕ್ಷಾ ಸಂಸ್ಥೆ, ಬೆಂಗಳೂರು"
	out, e := Generate(context.Background(), r)
	if e != nil {
		t.Fatal(e)
	}
	d := os.Getenv("RENDER_EVIDENCE_DIR")
	if d != "" {
		os.WriteFile(d+"/kannada.xlsx", out.XLSX, 0600)
		os.WriteFile(d+"/kannada.pdf", out.PDF, 0600)
		m, _ := json.MarshalIndent(out.Manifest, "", "  ")
		os.WriteFile(d+"/kannada.json", m, 0600)
	}
}
func TestLargePaginationFixture(t *testing.T) {
	if os.Getenv("RENDER_LARGE") != "1" {
		t.Skip("large actual PDF experiment")
	}
	r := form()
	one := r.Rows[0]
	r.Rows = nil
	for i := 1; i <= 1000; i++ {
		row := map[string]string{}
		for k, v := range one {
			row[k] = v
		}
		row["employee_name"] = fmt.Sprintf("Synthetic Worker %04d", i)
		row["employee_register_reference"] = fmt.Sprintf("WR-%04d", i)
		r.Rows = append(r.Rows, row)
	}
	out, e := Generate(context.Background(), r)
	if e != nil {
		t.Fatal(e)
	}
	d := os.Getenv("RENDER_EVIDENCE_DIR")
	if d != "" {
		os.MkdirAll(d, 0700)
		os.WriteFile(d+"/pagination-1000.xlsx", out.XLSX, 0600)
		os.WriteFile(d+"/pagination-1000.pdf", out.PDF, 0600)
		m, _ := json.MarshalIndent(out.Manifest, "", "  ")
		os.WriteFile(d+"/pagination-1000.json", m, 0600)
	}
}

func TestNamedNumericLayoutFailure(t *testing.T) {
	b := layoutFailure([]byte("Traceback\nValueError: NUMERIC_CELL_WIDTH_EXCEEDED FORM_XVII_001!H14\n"))
	if b == nil || len(b.Blockers) != 1 || b.Blockers[0].Field != "FORM_XVII_001!H14" {
		t.Fatal(b)
	}
	if layoutFailure([]byte("RuntimeError: generic failure")) != nil {
		t.Fatal("infrastructure error misclassified")
	}
}
