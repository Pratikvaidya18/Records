// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"testing"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// SEPA-093 (Employees.fnf_status), LEAV-087 (Monthly.leave_encashment_days)
// and RETN-149 (Employees.gratuity_forms_filed / _date) are optional upload
// columns. When the header carries one the rule runs on it; when it does not
// the rule stays "not checked".

func nonCheckUpload(withCols bool, rows ...[]string) map[string]rawSheet {
	raw := map[string]rawSheet{
		"Locations": rawOf("Locations", []string{"location_name", "state", "city", "establishment_types"},
			[]string{"Synthetic site", "Karnataka", "Bengaluru", "shop"}),
	}
	emp := []string{"employee_code", "name", "location_name", "doj", "dol"}
	mon := []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", "leave_opening", "leave_earned"}
	if withCols {
		emp = append(emp, "fnf_status", "gratuity_forms_filed", "gratuity_forms_filed_date")
		mon = append(mon, "leave_encashment_days")
	}
	er := [][]string{emp}
	mr := [][]string{mon}
	for _, r := range rows {
		// r: code, doj, dol, fnf, filed, filedDate, open, earned, encDays
		e := []string{r[0], "Synthetic " + r[0], "Synthetic site", r[1], r[2]}
		m := []string{r[0], "Synthetic site", "2026-08", "20000.00", "0.00", "20000.00", r[6], r[7]}
		if withCols {
			e = append(e, r[3], r[4], r[5])
			m = append(m, r[8])
		}
		er, mr = append(er, e), append(mr, m)
	}
	raw["Employees"] = rawOf("Employees", er...)
	raw["Monthly"] = rawOf("Monthly", mr...)
	return raw
}

func nonCheckValidate(t *testing.T, raw map[string]rawSheet) (workforce.ValidationReport, *parsedUpload) {
	t.Helper()
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("upload refused: %+v", errs)
	}
	loc := pu.newLocs[0]
	loc.ID = "loc_nc"
	for i := range pu.employees {
		pu.employees[i].LocationID = loc.ID
	}
	for i := range pu.months {
		pu.months[i].LocationID = loc.ID
	}
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	ds := workforce.Dataset{ID: "ds_nc", Periods: []string{"2026-08"}, Employees: pu.employees, Months: pu.months, SuppliedColumns: pu.supplied}
	return eng.Validate(ds, []workforce.Location{loc}, []string{"2026-08"}, workforce.TierPlatinum), pu
}

func ruleOutcome(rep workforce.ValidationReport, id string) workforce.RuleOutcome {
	for _, o := range rep.Rules {
		if o.ID == id {
			return o
		}
	}
	return workforce.RuleOutcome{}
}

func ruleFindings(rep workforce.ValidationReport, id string) []workforce.Finding {
	var out []workforce.Finding
	for _, f := range rep.Findings {
		if f.RuleID == id {
			out = append(out, f)
		}
	}
	return out
}

func TestNonCheckableColumnsReadAndChecked(t *testing.T) {
	rep, pu := nonCheckValidate(t, nonCheckUpload(true,
		// code, doj, dol, fnf, filed, filedDate, open, earned, encDays
		[]string{"A1", "2018-01-01", "2026-08-20", "settled", "yes", "2026-09-05", "10", "1.5", "5"}, // everything fine
		[]string{"A2", "2018-01-01", "2026-08-21", "", "No", "", "10", "1.5", "12"},                  // no status, not filed, over-encashed
		[]string{"A3", "2018-01-01", "2026-08-22", "pending", "", "2026-09-05", "10", "", "10"},      // date counts as filed; exactly the balance
		[]string{"A4", "2018-01-01", "2026-08-23", "pending", "", "", "10", "1.5", ""},               // gratuity blank: not checked
		[]string{"A5", "2025-01-01", "", "", "", "", "3", "1", "4"},                                  // still employed, encashes the whole balance: passes
	))
	e := pu.employees
	if e[0].FnFStatus != "settled" || e[0].GratuityFormsFiled != "Y" || e[0].GratuityFormsFiledDate != "2026-09-05" || e[1].GratuityFormsFiled != "N" {
		t.Fatalf("employee columns not read: %+v %+v", e[0], e[1])
	}
	if pu.months[0].LeaveEncashmentDays != "5" || pu.months[1].LeaveEncashmentDays != "12" {
		t.Fatalf("encashment days not read: %+v", pu.months[:2])
	}
	for _, want := range []string{"Employees.fnf_status", "Employees.gratuity_forms_filed", "Employees.gratuity_forms_filed_date", "Monthly.leave_encashment_days"} {
		if !contains(pu.supplied, want) {
			t.Errorf("supplied %v lacks %s", pu.supplied, want)
		}
	}
	only := func(id, code string) {
		t.Helper()
		fs := ruleFindings(rep, id)
		if len(fs) != 1 || fs[0].Employee != code {
			t.Errorf("%s findings = %+v, want exactly one for %s", id, fs, code)
		}
	}
	only("SEPA-093", "A2")
	only("LEAV-087", "A2")
	only("RETN-149", "A2")
	if o := ruleOutcome(rep, "SEPA-093"); o.Status != workforce.RuleFailed {
		t.Errorf("SEPA-093 %+v", o)
	}
	if o := ruleOutcome(rep, "RETN-149"); o.Status != workforce.RuleFailed || len(o.Unchecked) == 0 {
		t.Errorf("RETN-149 should fail for A2 and report A4 not checked: %+v", o)
	}
}

func TestNonCheckableColumnsAllPassing(t *testing.T) {
	r, _ := nonCheckValidate(t, nonCheckUpload(true,
		[]string{"A1", "2018-01-01", "2026-08-20", "settled", "Y", "2026-09-05", "10", "1.5", "5"},
		[]string{"A5", "2025-01-01", "", "", "", "", "3", "1", "4"},
	))
	for _, id := range []string{"SEPA-093", "LEAV-087", "RETN-149"} {
		if o := ruleOutcome(r, id); o.Status != workforce.RulePassed || o.Findings != 0 {
			t.Errorf("%s should pass: %+v", id, o)
		}
	}
}

// A header with blank cells under it still counts as supplied: blank is a gap.
func TestNonCheckableColumnWithBlankCellsIsSupplied(t *testing.T) {
	rep, pu := nonCheckValidate(t, nonCheckUpload(true,
		[]string{"A1", "2018-01-01", "2026-08-20", "", "", "", "10", "1.5", ""}))
	if !contains(pu.supplied, "Employees.fnf_status") {
		t.Fatalf("supplied %v", pu.supplied)
	}
	if fs := ruleFindings(rep, "SEPA-093"); len(fs) != 1 {
		t.Errorf("a blank status under a supplied column must be a finding: %+v", fs)
	}
}

func TestNonCheckableColumnsAbsentStayNotChecked(t *testing.T) {
	rep, pu := nonCheckValidate(t, nonCheckUpload(false,
		[]string{"A1", "2018-01-01", "2026-08-20", "", "", "", "10", "1.5", ""},
		[]string{"A2", "2018-01-01", "2026-08-21", "", "", "", "10", "1.5", ""},
	))
	if len(pu.supplied) != 0 {
		t.Fatalf("supplied %v for a file without the columns", pu.supplied)
	}
	for _, id := range []string{"SEPA-093", "LEAV-087", "RETN-149"} {
		o := ruleOutcome(rep, id)
		if o.Status != workforce.RuleNotChecked || o.Findings != 0 || o.Passed != 0 || len(ruleFindings(rep, id)) != 0 {
			t.Errorf("%s without its column should be not checked and silent: %+v", id, o)
		}
	}
}

// The columns are optional, listed in the template, and survive an export and
// re-upload of the dataset.
func TestNonCheckableColumnsTemplateAndRoundTrip(t *testing.T) {
	for _, c := range []struct{ sheet, col string }{{"Employees", "fnf_status"}, {"Employees", "gratuity_forms_filed"}, {"Employees", "gratuity_forms_filed_date"}, {"Monthly", "leave_encashment_days"}} {
		sh, _ := sheetByName(c.sheet)
		i := sh.col(c.col)
		if i < 0 || sh.Cols[i].Req != "optional" {
			t.Errorf("%s.%s must be an optional template column", c.sheet, c.col)
		}
	}
	for header, target := range map[string]string{"FnF Status": "fnf_status", "Full and Final Status": "fnf_status", "Encashment Days": "leave_encashment_days", "Gratuity Forms Filed": "gratuity_forms_filed", "Gratuity Filing Date": "gratuity_forms_filed_date"} {
		if got := curatedAliases[mapLabel(header)]; got != target {
			t.Errorf("%q maps to %q, want %q", header, got, target)
		}
	}
	_, pu := nonCheckValidate(t, nonCheckUpload(true, []string{"A1", "2018-01-01", "2026-08-20", "settled", "Y", "2026-09-05", "10", "1.5", "5"}))
	loc := pu.newLocs[0]
	loc.ID = "loc_nc"
	for i := range pu.employees {
		pu.employees[i].LocationID = loc.ID
	}
	for i := range pu.months {
		pu.months[i].LocationID = loc.ID
	}
	sheets := datasetToSheets(workforce.Dataset{Employees: pu.employees, Months: pu.months}, []workforce.Location{loc})
	raw := map[string]rawSheet{}
	for _, s := range sheets {
		var rows [][]xcell
		for _, r := range s.Rows {
			var cells []xcell
			for _, v := range r {
				cells = append(cells, xcell{V: v})
			}
			rows = append(rows, cells)
		}
		raw[s.Name] = rawSheet{name: s.Name, rows: rows}
	}
	pu2, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("re-upload refused: %+v", errs)
	}
	e, m := pu2.employees[0], pu2.months[0]
	if e.FnFStatus != "settled" || e.GratuityFormsFiled != "Y" || e.GratuityFormsFiledDate != "2026-09-05" || m.LeaveEncashmentDays != "5" {
		t.Errorf("round trip lost a value: %+v / %q", e, m.LeaveEncashmentDays)
	}
}

// The supplied-columns list is stored with the dataset.
func TestSuppliedColumnsPersistedWithDataset(t *testing.T) {
	b, err := json.Marshal(datasetDetail{Name: "n", SuppliedColumns: []string{"Employees.fnf_status"}})
	if err != nil {
		t.Fatal(err)
	}
	var back datasetDetail
	if err := json.Unmarshal(b, &back); err != nil || len(back.SuppliedColumns) != 1 || back.SuppliedColumns[0] != "Employees.fnf_status" {
		t.Fatalf("%s %+v %v", b, back, err)
	}
}
