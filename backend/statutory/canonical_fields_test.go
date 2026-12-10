package statutory

import (
	"testing"

	"interim-registers/workforce"
)

// Tests for the canonical fields added for binding coverage: blank_by_design,
// computed calc.* composites, accident / maternity / category row modes.

func cfEntry(id string, bindings ...string) workforce.FormatEntry {
	e := workforce.FormatEntry{ID: id, ActCode: "mb", State: "Maharashtra", Title: "Test register", Kind: "register", Frequency: "monthly"}
	for i, b := range bindings {
		e.Columns = append(e.Columns, workforce.Column{Key: "c" + string(rune('a'+i)), Label: "col " + b, Binding: b, Confidence: 0.9})
	}
	return e
}

func cfRequest(e workforce.FormatEntry) workforce.RenderRequest {
	emps := []workforce.Employee{
		{Code: "E1", Name: "Asha Synthetic", Gender: "F", DOB: "1990-09-30", Address: "1 Synthetic Road", Department: "Production", Designation: "Assembler", SkillCategory: "skilled", NatureOfWork: "Assembles parts"},
		{Code: "E2", Name: "Ravi Synthetic", Gender: "M", DOB: "1985-10-01", Department: "Stores", Designation: "Store keeper", SkillCategory: "skilled", NatureOfWork: "Keeps stores"},
		{Code: "E3", Name: "Mani Synthetic", Gender: "M", SkillCategory: "unskilled"},
	}
	months := []workforce.MonthRecord{
		{EmployeeCode: "E1", Period: "2026-09", Gross: "20000.00", OTHours: "4", RateOfWages: "15000.00",
			Earnings: map[string]string{"basic": "15000.00", "ot_wages": "577.00"}, Deductions: map[string]string{},
			Maternity: &workforce.MaternityCase{NoticeDate: "2026-08-10", AdvanceDate: "2026-09-01", AdvanceAmount: "38080.14", BonusDate: "2026-09-02"},
			Accidents: []workforce.Accident{{Date: "2026-09-12", Time: "10:45", Shift: "General shift", Cause: "Slip"}}},
		{EmployeeCode: "E2", Period: "2026-09", Gross: "", RateOfWages: "18000.00",
			Earnings: map[string]string{"basic": "18000.00"}, Deductions: map[string]string{},
			Fines: []workforce.Event{{Date: "2026-09-05", Amount: "100.00", Particulars: "Late", HeardBy: "Manager"}}},
		{EmployeeCode: "E3", Period: "2026-09", Gross: "12000.00", RateOfWages: "12000.00", Earnings: map[string]string{}, Deductions: map[string]string{}},
	}
	return workforce.RenderRequest{Entry: e, Period: "2026-09", Employees: emps, Months: months,
		Location: workforce.Location{Name: "Synthetic site", State: "Maharashtra"}}
}

func TestBlankByDesignIsNotMissing(t *testing.T) {
	e := cfEntry("x-bbd", "emp.name", blankByDesign, "")
	e.HeaderFields = []workforce.HeaderField{{Label: "Inspector remarks", Binding: blankByDesign}}
	m, err := buildModel(cfRequest(e))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range m.Missing {
		if f.Binding == blankByDesign || f.Column == "Inspector remarks" {
			t.Fatalf("blank_by_design reported as missing: %+v", f)
		}
	}
	unbound := 0
	for _, f := range m.Missing {
		if f.Reason == "unbound_column" {
			unbound++
		}
	}
	if unbound != 1 || len(m.Unknown) != 0 {
		t.Fatalf("unbound %d unknown %v", unbound, m.Unknown)
	}
	for _, r := range m.Rows {
		if r[1] != "" {
			t.Fatalf("blank_by_design cell printed %q", r[1])
		}
	}
}

func TestComputedComposites(t *testing.T) {
	req := cfRequest(cfEntry("x-calc", "calc.age", "calc.age_sex", "calc.name_address", "calc.period_wages", "calc.ot_hours_wages", "calc.period_from", "calc.period_to"))
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		// E1: born 1990-09-30, 36 on 2026-09-30
		{"36", "36 / F", "Asha Synthetic, 1 Synthetic Road", "September 2026: 20000.00", "4 h / 577.00", "01-09-2026", "30-09-2026"},
		// E2: turns 41 on 2026-10-01, so 40; no address, no gross, no OT -> blank (missing), never partial
		{"40", "40 / M", "", "", "", "01-09-2026", "30-09-2026"},
		// E3: no DOB
		{"", "", "", "September 2026: 12000.00", "", "01-09-2026", "30-09-2026"},
	}
	for i, w := range want {
		for j, v := range w {
			if m.Rows[i][j] != v {
				t.Errorf("row %d col %s = %q want %q", i, req.Entry.Columns[j].Binding, m.Rows[i][j], v)
			}
		}
	}
	if len(missingFor(m.Missing, "E2", "calc.name_address")) != 1 || len(missingFor(m.Missing, "E3", "calc.age")) != 1 {
		t.Error("blank composites must be reported as missing facts")
	}
}

func TestEventCompositeFields(t *testing.T) {
	req := cfRequest(cfEntry("x-fines", "event.fines.date_amount", "event.fines.particulars_date", "event.fines.heard_by", "event.fines.showed_cause", "event.fines.realised_on"))
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeEvent+"fines" || len(m.Rows) != 1 {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	got := m.Rows[0]
	if got[0] != "05-09-2026 / 100.00" || got[1] != "Late (05-09-2026)" || got[2] != "Manager" || got[3] != "" || got[4] != "" {
		t.Fatalf("row %q", got)
	}
	if len(missingFor(m.Missing, "E2", "event.fines.showed_cause")) != 1 {
		t.Error("showed_cause blank must be reported")
	}
}

func TestMaternityMode(t *testing.T) {
	req := cfRequest(cfEntry("x-mb", "calc.serial", "emp.name", "mat.notice_date", "mat.advance", "mat.bonus", "mat.child_birth_date", blankByDesign))
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeMatern || len(m.Rows) != 1 || m.RowRef[0] != "E1" {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	r := m.Rows[0]
	// bonus has a date but no amount: blank, never a partial "date /"
	if r[2] != "10-08-2026" || r[3] != "01-09-2026 / 38080.14" || r[4] != "" || r[5] != "" || r[6] != "" {
		t.Fatalf("row %q", r)
	}
	if len(missingFor(m.Missing, "E1", "mat.bonus")) != 1 || len(missingFor(m.Missing, "E1", "mat.child_birth_date")) != 1 {
		t.Error("blank maternity facts must be reported")
	}
	for i := range req.Months {
		req.Months[i].Maternity = nil
	}
	m, _ = buildModel(req)
	if len(m.Rows) != 0 || m.EmptyNote == "" || len(missingFor(m.Missing, "", "mat")) != 1 {
		t.Fatalf("empty maternity register: rows %d note %q", len(m.Rows), m.EmptyNote)
	}
}

func TestAccidentMode(t *testing.T) {
	req := cfRequest(cfEntry("x-acc", "calc.serial", "calc.name_address", "calc.age", "acc.date", "acc.time", "acc.shift_dept_occupation", "acc.cause", "acc.witnesses"))
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeAccident || len(m.Rows) != 1 {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	r := m.Rows[0]
	// age on the accident date (2026-09-12): 35, birthday falls on 2026-09-30
	want := []string{"1", "Asha Synthetic, 1 Synthetic Road", "35", "12-09-2026", "10:45", "General shift, Production, Assembler", "Slip", ""}
	for j := range want {
		if r[j] != want[j] {
			t.Errorf("col %s = %q want %q", req.Entry.Columns[j].Binding, r[j], want[j])
		}
	}
	if len(missingFor(m.Missing, "E1", "acc.witnesses")) != 1 {
		t.Error("blank witnesses must be reported")
	}
}

func TestCategoryMode(t *testing.T) {
	e := cfEntry("x-er", "emp.skill_category", "emp.nature_of_work", "calc.count_men", "calc.count_women", "month.rate_of_wages", "earn.basic")
	e.HeaderFields = []workforce.HeaderField{{Label: "Total men", Binding: "calc.count_men"}, {Label: "Total women", Binding: "calc.count_women"}}
	req := cfRequest(e)
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeCategory || len(m.Rows) != 2 {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	// unskilled first; E3 has no nature of work and no basic -> blank, reported
	if got := m.Rows[0]; got[0] != "Unskilled" || got[1] != "" || got[2] != "1" || got[3] != "0" || got[4] != "12000.00" || got[5] != "" {
		t.Fatalf("unskilled row %q", got)
	}
	if got := m.Rows[1]; got[0] != "Skilled" || got[1] != "Assembles parts; Keeps stores" || got[2] != "1" || got[3] != "1" || got[4] != "15000.00 – 18000.00" || got[5] != "15000.00 – 18000.00" {
		t.Fatalf("skilled row %q", got)
	}
	if m.Totals != nil {
		t.Error("category registers carry no totals row")
	}
	if m.Header[0].Value != "2" || m.Header[1].Value != "1" {
		t.Fatalf("header counts %+v", m.Header)
	}
	// A missing gender blanks the count instead of under-counting.
	req.Employees[1].Gender = ""
	m, _ = buildModel(req)
	if m.Rows[1][2] != "" || m.Header[0].Value != "" {
		t.Fatalf("count with missing gender %q %q", m.Rows[1][2], m.Header[0].Value)
	}
}

func TestKnownBindingsForNewVocabulary(t *testing.T) {
	res, err := newResolver(workforce.RenderRequest{Period: "2026-09"})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"emp.nature_of_work", "emp.aadhaar_masked", "month.ot_rate", "month.leave_closing", "earn.washing_allowance",
		"event.damages.first_recovery", "event.advances.date_amount", "acc.notice_by", "acc.shift_dept_occupation", "mat.leave_s10", "mat.nominee",
		"calc.count_women", "calc.age_sex", blankByDesign} {
		if !res.knownColumnBinding(b) {
			t.Errorf("%s not known", b)
		}
	}
	for _, b := range []string{"acc.bogus", "mat.bogus", "event.fines.bogus", "calc.bogus"} {
		if res.knownColumnBinding(b) {
			t.Errorf("%s should be unknown", b)
		}
	}
}
