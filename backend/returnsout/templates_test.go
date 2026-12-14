package returnsout

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// cells reads cell values from an XLSX with openpyxl (an independent reader).
func cells(t *testing.T, data []byte, refs ...string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "x.xlsx")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `import json,sys,openpyxl
ws=openpyxl.load_workbook(sys.argv[1]).active
out={r:("" if ws[r].value is None else str(ws[r].value)) for r in sys.argv[2:]}
out["_formulas"]=str(sum(1 for row in ws.iter_rows() for c in row if c.data_type=="f"))
print(json.dumps(out))`
	out, err := exec.Command("python3", append([]string{"-I", "-c", script, p}, refs...)...).Output()
	if err != nil {
		t.Fatalf("openpyxl read: %v", err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["_formulas"] != "0" {
		t.Fatalf("filled template contains %s formula cells", m["_formulas"])
	}
	return m
}

func fileByKind(res *workforce.ReturnOutputResult, kind, prefix string) *workforce.ReturnOutputFile {
	for i := range res.Files {
		if res.Files[i].Kind == kind && strings.HasPrefix(res.Files[i].Name, prefix) {
			return &res.Files[i]
		}
	}
	return nil
}

func TestECRTemplate1952AndFormVII(t *testing.T) {
	emps := []workforce.Employee{emp("E1", "Asha Rao", "100000000001", "1990-01-01"), emp("E2", "=HYPERLINK(1)", "100000000002", "1990-01-01")}
	emps[1].Name = "Bala K"
	emps[1].EngagedVia = "contractor"
	months := []workforce.MonthRecord{
		month("E1", "2026-06", "10000.00", "", "12000.00", "28"),
		month("E2", "2026-06", "15000.00", "", "16000.00", "30"),
	}
	res := run1(t, request("pf_ecr", "2026-06", emps, months))
	f := fileByKind(res, "statement_xlsx", "ECR_")
	if f == nil {
		t.Fatalf("no ECR 1952 template file: %+v", res.Files)
	}
	// row 11 = first member; NCP 30 − 28 = 2 (June has 30 days)
	c := cells(t, f.Data, "I8", "A11", "B11", "D11", "G11", "H11", "I11", "J11", "A12", "A9", "A31")
	if c["I8"] != "June 2026" || c["A11"] != "100000000001" || c["B11"] != "Asha Rao" || c["D11"] != "10000" || c["G11"] != "1200" || c["H11"] != "833" || c["I11"] != "367" || c["J11"] != "2" || c["A12"] != "100000000002" {
		t.Errorf("ECR template cells %v", c)
	}
	if c["A9"] != "UAN" || !strings.Contains(c["A31"], "#~#") {
		t.Errorf("template headings/notes changed: %v", c)
	}
	// July 2026 onwards: Form VII (EPF Scheme 2026) with the establishment code.
	l := loc
	l.Registrations = map[string]string{"pf_code": "KABNG0012345000"}
	req := request("pf_ecr", "2026-07", emps, []workforce.MonthRecord{month("E1", "2026-07", "10000.00", "", "12000.00", "31"), month("E2", "2026-07", "15000.00", "", "16000.00", "31")})
	req.Location = l
	res = run1(t, req)
	f = fileByKind(res, "statement_xlsx", "FormVII_")
	if f == nil || fileByKind(res, "statement_xlsx", "ECR_") != nil {
		t.Fatalf("July 2026 must use Form VII only: %+v", res.Files)
	}
	c = cells(t, f.Data, "M7", "A10", "B10", "C10", "H10", "I10", "J10", "K10", "L11")
	if c["M7"] != "July 2026" || c["A10"] != "KABNG0012345000" || c["B10"] != "100000000001" || c["H10"] != "1200" || c["I10"] != "833" || c["J10"] != "367" || c["K10"] != "0" || c["L11"] != "" {
		t.Errorf("Form VII cells %v", c)
	}
	if !hasFinding(res, "RET_EPF_SCHEME_2026", "") || !hasFinding(res, "RET_FORMVII_MISSING", "E2") {
		t.Error("Form VII warnings missing")
	}
	if len(uploads(res)) != 1 {
		t.Error("the #~# text must still be produced")
	}
}

func TestTemplateRowsInsertedBeyondCapacity(t *testing.T) {
	var emps []workforce.Employee
	var months []workforce.MonthRecord
	for i := 0; i < 25; i++ { // template holds 20 data rows
		code := "E" + string(rune('A'+i))
		uan := "1000000001" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		emps = append(emps, emp(code, "Member "+string(rune('A'+i)), uan, "1990-01-01"))
		months = append(months, month(code, "2026-05", "10000.00", "", "12000.00", "31"))
	}
	res := run1(t, request("pf_ecr", "2026-05", emps, months))
	f := fileByKind(res, "statement_xlsx", "ECR_")
	c := cells(t, f.Data, "A35", "A36")
	if c["A35"] != "100000000124" || !strings.Contains(c["A36"], "#~#") {
		t.Errorf("25 rows must fit with the template note moved below them: %v", c)
	}
}

func TestLWFMaharashtraStatement(t *testing.T) {
	emps := []workforce.Employee{{Code: "E1", Name: "Asha", LocationID: loc.ID}, {Code: "E2", Name: "Bala", LocationID: loc.ID, DOL: "2026-06-10"}, {Code: "E3", Name: "Chitra", LocationID: loc.ID}}
	months := []workforce.MonthRecord{month("E1", "2026-06", "10000.00", "", "10000.00", "30"), month("E2", "2026-06", "3000.00", "", "3000.00", "10"), month("E3", "2026-06", "9000.00", "", "9000.00", "30")}
	months[0].Deductions["lwf"] = "25.00"
	months[2].Deductions["lwf"] = "12.00"
	req := request("lwf_maharashtra", "2026-06", emps, months)
	g, _ := gen(t)
	res, err := g.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	// 2 liable (E2 left 10 Jun) × Rs 25 / Rs 75
	if res.Totals["employees_liable"] != "2" || res.Totals["employee_contribution"] != "50.00" || res.Totals["employer_contribution"] != "150.00" || res.Totals["total_contribution"] != "200.00" {
		t.Fatalf("totals %v", res.Totals)
	}
	if !hasFinding(res, "RET_LWF_PAYROLL_DIFF", "E3") || len(res.Files) != 1 {
		t.Fatalf("findings/files %d", len(res.Files))
	}
	c := cells(t, res.Files[0].Data, "E8", "E9", "E10", "E11", "E12", "E13")
	if c["E8"] != "Maharashtra" || c["E9"] != "January–June 2026" || c["E10"] != "2" || c["E11"] != "50" || c["E13"] != "200" {
		t.Errorf("LWF cells %v", c)
	}
	// Karnataka: Rs 50 employee / Rs 100 employer per year from 10-01-2025
	// (KLWF Amendment Act 2024, Gazette 10-01-2025; finding AI-T-02). E2 left
	// in June and is not on the December record.
	kms := []workforce.MonthRecord{month("E1", "2026-12", "30000.00", "", "30000.00", "31"), month("E3", "2026-12", "20000.00", "", "20000.00", "31")}
	kres, err := g.Generate(context.Background(), request("lwf_karnataka", "2026-12", emps, kms))
	if err != nil {
		t.Fatal(err)
	}
	if kres.Status == "blocked" || hasFinding(kres, "RET_LWF_RATES", "") || len(kres.Files) == 0 {
		t.Fatalf("Karnataka LWF %s, %d files: %+v", kres.Status, len(kres.Files), kres.Findings)
	}
	if kres.Totals["employees_liable"] != "2" || kres.Totals["employee_contribution"] != "100.00" || kres.Totals["employer_contribution"] != "200.00" || kres.Totals["total_contribution"] != "300.00" {
		t.Errorf("Karnataka LWF totals %v", kres.Totals)
	}
}

func TestPTSlabwiseTemplate(t *testing.T) {
	g, _ := gen(t)
	emps := []workforce.Employee{{Code: "E1", Name: "Asha", Gender: "F", LocationID: loc.ID}, {Code: "E2", Name: "Bala", Gender: "M", LocationID: loc.ID}, {Code: "E3", Name: "Chitra", Gender: "M", LocationID: loc.ID}}
	ms := []workforce.MonthRecord{month("E1", "2026-08", "30000.00", "", "30000.00", "31"), month("E2", "2026-08", "26000.00", "", "26000.00", "31"), month("E3", "2026-08", "20000.00", "", "20000.00", "31")}
	for i, v := range []string{"200.00", "200.00", "0.00"} {
		ms[i].Deductions["pt"] = v
	}
	res, err := g.Generate(context.Background(), request("pt_karnataka", "2026-08", emps, ms))
	if err != nil {
		t.Fatal(err)
	}
	f := fileByKind(res, "statement_xlsx", "PT_Karnataka_2026-08_Bengaluru-HQ_slabwise")
	if f == nil {
		t.Fatalf("no slab-wise statement: %+v", res.Files)
	}
	c := cells(t, f.Data, "E8", "E10", "A12", "B12", "C12", "D12", "E12", "F12", "A13", "C13", "D13", "E20")
	// slab ≥ 25000: 2 employees × 200 = 400 deductible, 400 deducted; slab 0–24999.99: 1 × 0
	if c["E8"] != "Karnataka" || c["E10"] != "August 2026" || c["A12"] != "Rs 25000 and above" || c["C12"] != "2" || c["D12"] != "400" || c["E12"] != "400" || c["F12"] != "0" || c["C13"] != "1" || c["E20"] != "400" {
		t.Errorf("PT cells %v", c)
	}
}
