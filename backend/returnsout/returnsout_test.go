package returnsout

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// Hand-worked expectations. Rates: EE 12%, EPS 8.33%, nearest rupee (50
// paise up). Ceiling 15,000 to 16 Sep 2026, 25,000 from 17 Sep 2026.

type fakeRend struct{ reqs []workforce.RenderRequest }

func (f *fakeRend) Render(_ context.Context, r workforce.RenderRequest) (*workforce.RenderResult, error) {
	f.reqs = append(f.reqs, r)
	return &workforce.RenderResult{PDF: []byte("%PDF-1.4 fake"), XLSX: []byte("PK fake")}, nil
}

var loc = workforce.Location{ID: "loc_1", Name: "Bengaluru HQ", State: "Karnataka"}

func gen(t *testing.T) (*Generator, *fakeRend) {
	t.Helper()
	f := &fakeRend{}
	return New(compliance.MustNew(), f, Config{TemplatesDir: "../../formats/returns_karma_v0.9"}), f
}

func emp(code, name, uan, dob string) workforce.Employee {
	return workforce.Employee{Code: code, Name: name, UAN: uan, DOB: dob, Gender: "M", LocationID: loc.ID, ESINo: "99" + uan[len(uan)-8:]}
}

func month(code, period, basic, da, gross, days string) workforce.MonthRecord {
	e := map[string]string{"basic": basic}
	if da != "" {
		e["da"] = da
	}
	return workforce.MonthRecord{EmployeeCode: code, LocationID: loc.ID, Period: period, Earnings: e, Deductions: map[string]string{}, Gross: gross, DaysPayable: days}
}

func request(rule, period string, emps []workforce.Employee, months []workforce.MonthRecord) workforce.ReturnOutputRequest {
	l := loc
	if rule == "pt_maharashtra" || rule == "lwf_maharashtra" {
		l.State = "Maharashtra"
	}
	return workforce.ReturnOutputRequest{
		Return:  workforce.ReturnDue{ID: compliance.ReturnID(rule, l.ID, period), LocationID: l.ID, Period: period},
		RuleKey: rule, Org: workforce.Org{ID: "org_1", Name: "Synthetic Org"}, Location: l,
		Dataset:    workforce.Dataset{Employees: emps, Months: months},
		PreparedAt: time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC),
	}
}

func run1(t *testing.T, req workforce.ReturnOutputRequest) *workforce.ReturnOutputResult {
	t.Helper()
	g, _ := gen(t)
	res, err := g.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func ecrLines(t *testing.T, res *workforce.ReturnOutputResult, variant string) map[string]string {
	t.Helper()
	for _, f := range res.Files {
		if f.Variant == variant && f.Kind == "upload" {
			out := map[string]string{}
			for _, l := range strings.Split(strings.TrimSuffix(string(f.Data), "\n"), "\n") {
				out[strings.SplitN(l, ECRSeparator, 2)[0]] = l
			}
			return out
		}
	}
	t.Fatalf("no file for variant %q: %+v", variant, res.Files)
	return nil
}

func uploads(res *workforce.ReturnOutputResult) []workforce.ReturnOutputFile {
	var out []workforce.ReturnOutputFile
	for _, f := range res.Files {
		if f.Kind == "upload" {
			out = append(out, f)
		}
	}
	return out
}

func hasFinding(res *workforce.ReturnOutputResult, check, empCode string) bool {
	for _, f := range res.Findings {
		if f.Check == check && f.Employee == empCode {
			return true
		}
	}
	return false
}

func TestECRCeilingBoundaries(t *testing.T) {
	emps := []workforce.Employee{
		emp("E1", "Asha Rao", "100000000001", "1990-01-01"),
		emp("E2", "Bala K.", "100000000002", "1990-01-01"),
		emp("E3", "Chitra M", "100000000003", "1990-01-01"),
		emp("E4", "Dev S", "100000000004", "1990-01-01"),
	}
	months := []workforce.MonthRecord{
		month("E1", "2026-08", "10000.00", "2000.00", "18000.00", "31"), // below ceiling
		month("E2", "2026-08", "15000.00", "0.00", "21000.00", "31"),    // exactly at the ceiling
		month("E3", "2026-08", "20000.00", "0.00", "26000.00", "27"),    // above; NCP 4
		month("E4", "2026-08", "14999.50", "0.00", "16000.00", "31"),    // rounds up to the ceiling
	}
	res := run1(t, request("pf_ecr", "2026-08", emps, months))
	got := ecrLines(t, res, "")
	want := map[string]string{
		// 12% of 12000 = 1440; 8.33% of 12000 = 999.60 → 1000; diff 440
		"100000000001": "100000000001#~#Asha Rao#~#18000#~#12000#~#12000#~#12000#~#1440#~#1000#~#440#~#0#~#0",
		// 8.33% of 15000 = 1249.50 → 1250 (50 paise up); diff 1800 − 1250 = 550
		"100000000002": "100000000002#~#Bala K.#~#21000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0",
		// capped at 15000; NCP = 31 − 27 = 4
		"100000000003": "100000000003#~#Chitra M#~#26000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#4#~#0",
		// 14999.50 → 15000 (rupee, half-up) → same as the ceiling
		"100000000004": "100000000004#~#Dev S#~#16000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("line %s\n got %q\nwant %q", k, got[k], v)
		}
	}
	if res.Totals["epf_contri_remitted"] != "6840" || res.Totals["members"] != "4" {
		t.Errorf("totals %v", res.Totals)
	}
	if res.Note != workforce.ReturnOutputNote || !strings.Contains(res.Note, "Records does not file returns") {
		t.Errorf("note %q", res.Note)
	}
}

func TestECRNewCeilingOctober(t *testing.T) {
	emps := []workforce.Employee{emp("E1", "Asha Rao", "100000000001", "1990-01-01"), emp("E2", "Bala K", "100000000002", "1990-01-01")}
	months := []workforce.MonthRecord{
		month("E1", "2026-10", "30000.00", "", "40000.00", "31"), // capped at 25000
		month("E2", "2026-10", "18000.50", "", "22000.00", "31"), // 18000.50 → 18001
	}
	res := run1(t, request("pf_ecr", "2026-10", emps, months))
	got := ecrLines(t, res, "")
	// 12% × 25000 = 3000; 8.33% × 25000 = 2082.50 → 2083; diff 917
	if w := "100000000001#~#Asha Rao#~#40000#~#25000#~#25000#~#25000#~#3000#~#2083#~#917#~#0#~#0"; got["100000000001"] != w {
		t.Errorf("got %q want %q", got["100000000001"], w)
	}
	// 12% × 18001 = 2160.12 → 2160; 8.33% × 18001 = 1499.4833 → 1499; diff 661
	if w := "100000000002#~#Bala K#~#22000#~#18001#~#18001#~#18001#~#2160#~#1499#~#661#~#0#~#0"; got["100000000002"] != w {
		t.Errorf("got %q want %q", got["100000000002"], w)
	}
	if !hasFinding(res, "RET_ECR_ASSUMPTION", "") {
		t.Error("no-DA assumption must be reported")
	}
}

func TestECRStraddleMonth(t *testing.T) {
	emps := []workforce.Employee{emp("E1", "Asha Rao", "100000000001", "1990-01-01"), emp("E2", "Bala K", "100000000002", "1990-01-01")}
	months := []workforce.MonthRecord{
		month("E1", "2026-09", "20000.00", "", "25000.00", "30"),
		month("E2", "2026-09", "12000.00", "", "15000.00", "28"),
	}
	req := request("pf_ecr", "2026-09", emps, months)
	res := run1(t, req)
	if len(uploads(res)) != 2 || len(res.Files) != 4 || !hasFinding(res, "RET_ECR_STRADDLE", "") {
		t.Fatalf("straddle month must give one file (and one Form VII workbook) per basis with a warning: %d files", len(res.Files))
	}
	a, b := ecrLines(t, res, "ceiling 15000.00"), ecrLines(t, res, "ceiling 25000.00")
	if w := "100000000001#~#Asha Rao#~#25000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0"; a["100000000001"] != w {
		t.Errorf("15000 basis %q", a["100000000001"])
	}
	// 12% × 20000 = 2400; 8.33% × 20000 = 1666.00; diff 734
	if w := "100000000001#~#Asha Rao#~#25000#~#20000#~#20000#~#20000#~#2400#~#1666#~#734#~#0#~#0"; b["100000000001"] != w {
		t.Errorf("25000 basis %q", b["100000000001"])
	}
	// below both ceilings: identical; NCP = 30 − 28 = 2
	if a["100000000002"] != b["100000000002"] || !strings.HasSuffix(a["100000000002"], "#~#1440#~#1000#~#440#~#2#~#0") {
		t.Errorf("E2 %q / %q", a["100000000002"], b["100000000002"])
	}
	if res.Status != "ready_with_warnings" {
		t.Errorf("status %s", res.Status)
	}
	// choosing a basis gives one file
	req.EPFCeiling = "25000.00"
	one := run1(t, req)
	if one := uploads(one); len(one) != 1 || one[0].Variant != "" || strings.Contains(one[0].Name, "_ceiling") || !strings.Contains(string(one[0].Data), "#~#20000#~#20000#~#20000#~#2400#~#1666#~#734#~#") {
		t.Errorf("chosen basis files %d", len(one))
	}
	req.EPFCeiling = "20000"
	g, _ := gen(t)
	_, err := g.Generate(context.Background(), req)
	var re *workforce.ReturnRequestError
	if !errors.As(err, &re) || re.Code != "invalid_epf_ceiling" {
		t.Errorf("a ceiling not in force must be refused: %v", err)
	}
}

func TestECRMissingFactsWithheldNeverZero(t *testing.T) {
	emps := []workforce.Employee{
		emp("E1", "Asha Rao", "100000000001", "1990-01-01"),
		{Code: "E2", Name: "No Uan", LocationID: loc.ID, DOB: "1990-01-01"},
		emp("E3", "ರವಿ ಕುಮಾರ್", "100000000003", "1990-01-01"),
		emp("E4", "Basic Missing", "100000000004", "1990-01-01"),
	}
	months := []workforce.MonthRecord{
		month("E1", "2026-08", "10000.00", "", "12000.00", "31"),
		month("E2", "2026-08", "10000.00", "", "12000.00", "31"),
		month("E3", "2026-08", "10000.00", "", "12000.00", "31"),
		month("E4", "2026-08", "", "", "12000.00", "31"),
	}
	res := run1(t, request("pf_ecr", "2026-08", emps, months))
	up := uploads(res)
	if len(up) != 1 || up[0].Lines != 1 {
		t.Fatalf("only E1 may be written: %d", len(up))
	}
	body := string(up[0].Data)
	if strings.Contains(body, "No Uan") || strings.Contains(body, "Basic Missing") {
		t.Fatalf("withheld members written: %q", body)
	}
	for _, code := range []string{"E2", "E3", "E4"} {
		if !hasFinding(res, "RET_ECR_MEMBER_WITHHELD", code) {
			t.Errorf("%s: missing withheld finding", code)
		}
	}
	for _, l := range res.Lines {
		if l.Employee == "E2" && (l.Included || len(l.Blocked) == 0 || !strings.Contains(strings.Join(l.Blocked, ";"), "no UAN")) {
			t.Errorf("E2 line %+v", l)
		}
	}
}

func TestECRAge58(t *testing.T) {
	emps := []workforce.Employee{
		emp("E1", "Old Member", "100000000001", "1968-07-01"), // 58 on 2026-07-01: before August
		emp("E2", "Turns Now", "100000000002", "1968-08-15"),  // 58 on 2026-08-15: inside August
		emp("E3", "Unknown Dob", "100000000003", ""),          // flagged, computed as under 58
		emp("E4", "First Day", "100000000004", "1968-08-01"),  // 58 on the first day: whole month
	}
	months := []workforce.MonthRecord{
		month("E1", "2026-08", "12000.00", "", "14000.00", "31"),
		month("E2", "2026-08", "12000.00", "", "14000.00", "31"),
		month("E3", "2026-08", "12000.00", "", "14000.00", "31"),
		month("E4", "2026-08", "12000.00", "", "14000.00", "31"),
	}
	res := run1(t, request("pf_ecr", "2026-08", emps, months))
	got := ecrLines(t, res, "")
	// EPS wages 0, EPS 0, the whole 12% (1440) as EPF-EPS difference
	if w := "100000000001#~#Old Member#~#14000#~#12000#~#0#~#12000#~#1440#~#0#~#1440#~#0#~#0"; got["100000000001"] != w {
		t.Errorf("58+: %q", got["100000000001"])
	}
	if !strings.Contains(got["100000000004"], "#~#12000#~#0#~#12000#~#1440#~#0#~#1440#~#") {
		t.Errorf("58 on the 1st: %q", got["100000000004"])
	}
	if _, ok := got["100000000002"]; ok || !hasFinding(res, "RET_ECR_MEMBER_WITHHELD", "E2") {
		t.Error("member turning 58 inside the month must be withheld")
	}
	if !strings.Contains(got["100000000003"], "#~#1440#~#1000#~#440#~#") || !hasFinding(res, "RET_ECR_DOB", "E3") {
		t.Errorf("unknown DOB: %q", got["100000000003"])
	}
}

func TestECRRefundAndPayrollDifference(t *testing.T) {
	emps := []workforce.Employee{emp("E1", "Asha Rao", "100000000001", "1990-01-01"), emp("E2", "Bala K", "100000000002", "1990-01-01"), emp("E3", "Chitra M", "100000000003", "1990-01-01")}
	m1 := month("E1", "2026-08", "10000.00", "", "12000.00", "31")
	m1.Deductions = map[string]string{"pf": "1200.00", RefundKey: "500.40"}
	m2 := month("E2", "2026-08", "10000.00", "", "12000.00", "31") // refund missing while E1 has one
	m3 := month("E3", "2026-08", "30000.00", "", "30000.00", "31")
	m3.Deductions = map[string]string{"pf": "0.00", RefundKey: "0"} // excluded employee
	res := run1(t, request("pf_ecr", "2026-08", emps, []workforce.MonthRecord{m1, m2, m3}))
	got := ecrLines(t, res, "")
	// 12% × 10000 = 1200; 8.33% → 833; diff 367; refund 500.40 → 500
	if w := "100000000001#~#Asha Rao#~#12000#~#10000#~#10000#~#10000#~#1200#~#833#~#367#~#0#~#500"; got["100000000001"] != w {
		t.Errorf("got %q", got["100000000001"])
	}
	if _, ok := got["100000000002"]; ok || !hasFinding(res, "RET_ECR_MEMBER_WITHHELD", "E2") {
		t.Error("missing refund must withhold the member when others carry it")
	}
	if _, ok := got["100000000003"]; ok || !hasFinding(res, "RET_ECR_EXCLUDED", "E3") {
		t.Error("excluded employee must be left out with an info finding")
	}
	m1.Deductions["pf"] = "1199.00"
	res = run1(t, request("pf_ecr", "2026-08", emps[:1], []workforce.MonthRecord{m1}))
	if !hasFinding(res, "RET_ECR_PAYROLL_DIFF", "E1") {
		t.Error("payroll PF difference must be warned")
	}
}

func readSheet(t *testing.T, data []byte) string {
	t.Helper()
	z, err := zip.NewReader(strings.NewReader(string(data)), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			r, _ := f.Open()
			b, _ := io.ReadAll(r)
			return string(b)
		}
	}
	t.Fatal("no sheet")
	return ""
}

func TestESICEligibilityOTAndReasonCodes(t *testing.T) {
	e := func(code, name, ip, dol string) workforce.Employee {
		return workforce.Employee{Code: code, Name: name, ESINo: ip, DOL: dol, LocationID: loc.ID}
	}
	emps := []workforce.Employee{
		e("E1", "Asha Rao", "9900000001", ""),
		e("E2", "Bala K", "9900000002", ""),
		e("E3", "Chitra M", "9900000003", "2026-08-05"),
		e("E4", "Dev S", "9900000004", ""),
		e("E5", "Esha P", "", ""),
		e("E6", "Farid Q", "9900000006", ""),
	}
	m1 := month("E1", "2026-08", "15000.00", "", "22000.00", "25.5")
	m1.Earnings["ot_wages"] = "2000.00"                            // ESI wages 20000 ≤ 21000: included with total 22000
	m2 := month("E2", "2026-08", "22000.00", "", "22000.00", "31") // 22000 > 21000: excluded
	m3 := month("E3", "2026-08", "4000.00", "", "4000.00", "0")    // zero days, left on 5 Aug
	m4 := month("E4", "2026-08", "0.00", "", "0.00", "0")          // zero days, no reason
	m5 := month("E5", "2026-08", "10000.00", "", "10000.00", "31") // no IP number
	m6 := month("E6", "2026-08", "10000.00", "", "10000.00", "20") // left? no; normal
	res := run1(t, request("esi", "2026-08", emps, []workforce.MonthRecord{m1, m2, m3, m4, m5, m6}))
	if len(uploads(res)) != 1 || len(res.Files) != 2 {
		t.Fatalf("files %d", len(res.Files))
	}
	sheet := readSheet(t, uploads(res)[0].Data)
	for _, s := range []string{"9900000001", "22000.00", ">26<", "9900000003", "05/08/2026", "9900000006"} {
		if !strings.Contains(sheet, s) {
			t.Errorf("sheet lacks %q", s)
		}
	}
	for _, s := range []string{"9900000002", "9900000004", "Esha"} {
		if strings.Contains(sheet, s) {
			t.Errorf("sheet must not contain %q", s)
		}
	}
	if !hasFinding(res, "RET_ESI_NOT_ELIGIBLE", "E2") || !hasFinding(res, "RET_ESI_MEMBER_WITHHELD", "E4") || !hasFinding(res, "RET_ESI_MEMBER_WITHHELD", "E5") {
		t.Error("expected eligibility and withheld findings")
	}
	for _, l := range res.Lines {
		switch l.Employee {
		case "E1":
			// EE ceil(0.75% × 22000 = 165) = 165; ER ceil(3.25% × 22000 = 715) = 715; days 25.5 → 26
			if l.Values["days"] != "26" || l.Values["ee_contribution"] != "165.00" || l.Values["er_contribution"] != "715.00" || l.Values["reason_code"] != "0" {
				t.Errorf("E1 %+v", l.Values)
			}
		case "E3":
			if l.Values["reason_code"] != "2" || l.Values["last_working_day"] != "05/08/2026" || l.Values["days"] != "0" {
				t.Errorf("E3 %+v", l.Values)
			}
		case "E6":
			// 0.75% × 10000 = 75; average daily wage 500 > 176
			if l.Values["ee_contribution"] != "75.00" || l.Values["er_contribution"] != "325.00" {
				t.Errorf("E6 %+v", l.Values)
			}
		}
	}
}

func TestESICContributionPeriodContinuation(t *testing.T) {
	emps := []workforce.Employee{{Code: "E1", Name: "Asha Rao", ESINo: "9900000001", LocationID: loc.ID}}
	months := []workforce.MonthRecord{
		month("E1", "2026-07", "20000.00", "", "20000.00", "31"), // eligible in July (Apr–Sep period)
		month("E1", "2026-08", "23000.00", "", "23000.00", "31"), // above, but coverage continues
	}
	res := run1(t, request("esi", "2026-08", emps, months))
	if len(uploads(res)) != 1 || !hasFinding(res, "RET_ESI_CONTINUED", "E1") {
		t.Fatalf("coverage must continue: %+v", res.Findings)
	}
	// 0.75% × 23000 = 172.50 → 173 (rounded up)
	if res.Totals["ee_contribution"] != "173.00" {
		t.Errorf("totals %v", res.Totals)
	}
	if contributionPeriodStart("2027-02") != "2026-10" || contributionPeriodStart("2026-04") != "2026-04" {
		t.Error("contribution period start")
	}
}

func TestPTKarnatakaAndMaharashtra(t *testing.T) {
	g, rend := gen(t)
	emps := []workforce.Employee{
		{Code: "E1", Name: "Asha", Gender: "F", LocationID: loc.ID},
		{Code: "E2", Name: "Bala", Gender: "M", LocationID: loc.ID},
		{Code: "E3", Name: "Chitra", Gender: "", LocationID: loc.ID},
	}
	mk := func(period string, g1, g2, g3 string) []workforce.MonthRecord {
		return []workforce.MonthRecord{month("E1", period, g1, "", g1, "31"), month("E2", period, g2, "", g2, "31"), month("E3", period, g3, "", g3, "31")}
	}
	// Karnataka: ≥ 25000 → 200 (300 in February); 24999.99 → 0; gender not needed.
	res, err := g.Generate(context.Background(), request("pt_karnataka", "2026-08", emps, mk("2026-08", "25000.00", "24999.99", "40000.00")))
	if err != nil {
		t.Fatal(err)
	}
	if res.Totals["pt_payable"] != "400.00" || len(res.Files) != 3 {
		t.Fatalf("Karnataka totals %v files %d", res.Totals, len(res.Files))
	}
	rr := rend.reqs[len(rend.reqs)-1]
	if rr.Entry.ActCode != "pt" || rr.Months[0].Deductions[ptSlabKey] != "200.00" || rr.Months[1].Deductions[ptSlabKey] != "0.00" {
		t.Errorf("render request %+v", rr.Months)
	}
	feb, _ := g.Generate(context.Background(), request("pt_karnataka", "2027-02", emps, mk("2027-02", "25000.00", "24999.99", "40000.00")))
	if feb.Totals["pt_payable"] != "600.00" {
		t.Errorf("February %v", feb.Totals)
	}
	// Maharashtra: women ≤ 25000 → 0; men 7500.01–10000 → 175; gender blank → withheld.
	mh, err := g.Generate(context.Background(), request("pt_maharashtra", "2026-08", emps, mk("2026-08", "25000.00", "10000.00", "40000.00")))
	if err != nil {
		t.Fatal(err)
	}
	if mh.Totals["pt_payable"] != "175.00" || !hasFinding(mh, "RET_PT_MEMBER_WITHHELD", "E3") || !hasFinding(mh, "RET_PT_TOTAL_PARTIAL", "") {
		t.Errorf("Maharashtra %v %+v", mh.Totals, mh.Findings)
	}
	last := rend.reqs[len(rend.reqs)-1]
	if _, ok := last.Months[2].Deductions[ptSlabKey]; ok || !strings.HasPrefix(last.Months[2].Remarks, "Not computed") {
		t.Errorf("withheld row must stay blank with a reason: %+v", last.Months[2])
	}
}

func TestRuleKeyAndUnsupported(t *testing.T) {
	g, _ := gen(t)
	item := workforce.ReturnDue{ID: compliance.ReturnID("esi", "loc_1", "2026-08"), LocationID: "loc_1", Period: "2026-08"}
	if k, ok := g.RuleKey(item); !ok || k != "esi" {
		t.Fatalf("rule key %q %v", k, ok)
	}
	// Every return now gets an output: a dedicated format when there is one,
	// otherwise the generic return statement ("Produce a statement for
	// every return").
	if !g.Supports("clra_half_yearly") || !g.Supports("pf_ecr") || !g.Supports("lwf_maharashtra") {
		t.Error("supports")
	}
	_, err := g.Generate(context.Background(), request("clra_half_yearly", "2026-06", nil, nil))
	var re *workforce.ReturnRequestError
	if errors.As(err, &re) && re.Code == "format_not_supported" {
		t.Errorf("a return without a dedicated format must fall back to the return statement: %v", err)
	}
	res := run1(t, request("pf_ecr", "2026-08", nil, nil))
	if res.Status != "blocked" || len(res.Files) != 0 {
		t.Errorf("no records must block: %+v", res)
	}
	for _, r := range res.FieldRules {
		if !map[string]bool{"official_verified": true, "corroborated_secondary": true, "owner_supplied_unverified": true, "engineering_default": true}[r.Provenance.Status] || r.Provenance.Source == "" {
			t.Errorf("field rule %s has bad provenance", r.Field)
		}
	}
}
