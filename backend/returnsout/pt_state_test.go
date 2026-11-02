package returnsout

import (
	"context"
	"errors"
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// ptItem returns the returns-calendar PT item for a location in state whose
// period (due month for calendar rows) is period, as the platform lists it.
func ptItem(t *testing.T, state, period string) (workforce.ReturnDue, workforce.Location) {
	t.Helper()
	l := workforce.Location{ID: "loc_pt", Name: state + " Office", State: state, Address: "1 Test Road",
		Registrations: map[string]string{"pt_registration": "PT-TEST-001"}}
	items, _ := compliance.MustNew().ReturnsCalendar([]workforce.Location{l}, period, period, "2026-11-02")
	for _, it := range items {
		if it.ActCode == "pt" && it.Period == period && (strings.HasPrefix(it.Obligation, "Monthly PT Remittance/Return") || it.Origin == "owner_pack_rule") {
			return it, l
		}
	}
	t.Fatalf("no PT item for %s %s", state, period)
	return workforce.ReturnDue{}, l
}

func ptMonth(code, period, gross, pt string) workforce.MonthRecord {
	m := workforce.MonthRecord{EmployeeCode: code, LocationID: "loc_pt", Period: period, Earnings: map[string]string{"basic": gross}, Deductions: map[string]string{}, Gross: gross}
	if pt != "-" {
		m.Deductions["pt"] = pt
	}
	return m
}

func ptReq(t *testing.T, g *Generator, it workforce.ReturnDue, l workforce.Location, emps []workforce.Employee, ms []workforce.MonthRecord) workforce.ReturnOutputRequest {
	t.Helper()
	k, ok := g.RuleKey(it)
	if !ok || k != ptStateRule || !g.Supports(k) {
		t.Fatalf("%s %s: rule key %q %v", it.State, it.Period, k, ok)
	}
	for i := range emps {
		emps[i].LocationID = l.ID
	}
	return workforce.ReturnOutputRequest{Return: it, RuleKey: k, Org: workforce.Org{ID: "org_1", Name: "Synthetic Org"}, Location: l,
		Dataset: workforce.Dataset{Employees: emps, Months: ms}, PreparedAt: loc0Prepared}
}

var loc0Prepared = request("esi", "2026-08", nil, nil).PreparedAt

func TestPTStateStatementWestBengalTotalsZeroAndNoWageRow(t *testing.T) {
	g, rend := gen(t)
	it, l := ptItem(t, "West Bengal", "2026-05") // due May 2026 → wage month April 2026
	if wm := g.WageMonths(it); len(wm) != 1 || wm[0] != "2026-04" {
		t.Fatalf("wage months %v", wm)
	}
	emps := []workforce.Employee{{Code: "E1", Name: "Asha"}, {Code: "E2", Name: "Bala"}, {Code: "E3", Name: "Chitra"}, {Code: "E4", Name: "Dev", DOJ: "2025-01-01"}}
	ms := []workforce.MonthRecord{ptMonth("E1", "2026-04", "42000.00", "200.00"), ptMonth("E2", "2026-04", "9000.00", "0"), ptMonth("E3", "2026-04", "25000.00", "150.00"),
		ptMonth("E1", "2026-05", "99999.00", "999.00")} // other month: ignored
	res, err := g.Generate(context.Background(), ptReq(t, g, it, l, emps, ms))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ready_with_warnings" || res.Format != "pt_deduction_statement" || len(res.Files) != 2 {
		t.Fatalf("status %s format %s files %+v findings %+v", res.Status, res.Format, res.Files, res.Findings)
	}
	if res.Totals["pt_deducted"] != "350.00" || res.Totals["gross"] != "76000.00" || res.Totals["members"] != "3" || res.Totals["members_with_pt"] != "3" {
		t.Errorf("totals %v", res.Totals)
	}
	if !strings.Contains(res.FormatTitle, "Professional Tax deduction statement — West Bengal — April 2026") {
		t.Errorf("title %q", res.FormatTitle)
	}
	if res.Files[0].Name != "PT_WestBengal_2026-04_West-Bengal-Office.pdf" || res.Files[1].Kind != "statement_xlsx" {
		t.Errorf("files %s %s", res.Files[0].Name, res.Files[1].Kind)
	}
	if !hasFinding(res, "RET_PT_NO_WAGE_ROW", "") || !hasFinding(res, "RET_PT_WAGE_MONTH_ASSUMED", "") || hasFinding(res, "RET_PT_MISSING", "") {
		t.Errorf("findings %+v", res.Findings)
	}
	rr := rend.reqs[len(rend.reqs)-1]
	if rr.Period != "2026-04" || len(rr.Months) != 3 || rr.Months[1].Deductions[ptDeductedKey] != "0.00" || rr.Months[0].Deductions[ptDeductedKey] != "200.00" {
		t.Errorf("render months %+v", rr.Months)
	}
	e := rr.Entry
	joined := strings.Join(e.TitleLines, " | ")
	if !strings.Contains(joined, "West Bengal") || !strings.Contains(joined, ptStateLabel) || e.ActCode != "pt" {
		t.Errorf("entry title lines %q", joined)
	}
	for _, col := range e.Columns {
		if strings.Contains(strings.ToLower(col.Label), "slab") {
			t.Errorf("no slab column expected: %+v", col)
		}
	}
}

func TestPTStateStatementGujaratMissingColumnAndBlankRows(t *testing.T) {
	g, _ := gen(t)
	it, l := ptItem(t, "Gujarat", "2026-08")
	emps := []workforce.Employee{{Code: "E1", Name: "Asha"}, {Code: "E2", Name: "Bala"}}
	// No wage row carries deductions.pt: blocked, no file.
	res, err := g.Generate(context.Background(), ptReq(t, g, it, l, emps, []workforce.MonthRecord{ptMonth("E1", "2026-07", "30000.00", "-"), ptMonth("E2", "2026-07", "20000.00", "-")}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "blocked" || len(res.Files) != 0 || !hasFinding(res, "RET_PT_COLUMN_MISSING", "") {
		t.Fatalf("missing column: %s %+v", res.Status, res.Findings)
	}
	// One row without PT, one invalid, one unknown employee: listed, blank, total withheld.
	l.Registrations = nil
	res, err = g.Generate(context.Background(), ptReq(t, g, it, l, emps, []workforce.MonthRecord{ptMonth("E1", "2026-07", "30000.00", "200.00"), ptMonth("E2", "2026-07", "", "-"), ptMonth("E9", "2026-07", "12000.00", "8O")}))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 2 || res.Totals["pt_deducted"] != "" || res.Totals["gross"] != "" || res.Totals["members_with_pt"] != "1" {
		t.Fatalf("partial: files %d totals %v", len(res.Files), res.Totals)
	}
	for _, f := range []struct{ id, emp string }{{"RET_PT_MEMBER_WITHHELD", "E2"}, {"RET_PT_MEMBER_WITHHELD", "E9"}, {"RET_PT_UNKNOWN_EMPLOYEE", "E9"}, {"RET_PT_GROSS_MISSING", "E2"}, {"RET_PT_TOTAL_PARTIAL", ""}, {"RET_PT_MISSING", ""}} {
		if !hasFinding(res, f.id, f.emp) {
			t.Errorf("missing %s %s: %+v", f.id, f.emp, res.Findings)
		}
	}
	// No wage rows at all for the month.
	res, _ = g.Generate(context.Background(), ptReq(t, g, it, l, emps, nil))
	if res.Status != "blocked" || !hasFinding(res, "RET_NO_RECORDS", "") {
		t.Errorf("no records: %s %+v", res.Status, res.Findings)
	}
}

func TestPTStateStatementTamilNaduHalfYear(t *testing.T) {
	g, rend := gen(t)
	it, l := ptItem(t, "Tamil Nadu", "2026-09")
	if it.Origin != "owner_pack_rule" {
		t.Fatalf("origin %s", it.Origin)
	}
	wm := g.WageMonths(it)
	if strings.Join(wm, ",") != "2026-04,2026-05,2026-06,2026-07,2026-08,2026-09" {
		t.Fatalf("wage months %v", wm)
	}
	var ms []workforce.MonthRecord
	for _, p := range wm {
		pt := "0"
		if p == "2026-08" {
			pt = "1095.00"
		}
		ms = append(ms, ptMonth("E1", p, "40000.00", pt))
	}
	ms = append(ms, ptMonth("E2", "2026-08", "15000.00", "-"), ptMonth("E2", "2026-09", "15000.00", "100.00"))
	res, err := g.Generate(context.Background(), ptReq(t, g, it, l, []workforce.Employee{{Code: "E1", Name: "Asha"}, {Code: "E2", Name: "Bala"}}, ms))
	if err != nil {
		t.Fatal(err)
	}
	if res.Totals["pt_deducted"] != "1195.00" || res.Totals["gross"] != "270000.00" {
		t.Errorf("totals %v", res.Totals)
	}
	if !strings.Contains(res.FormatTitle, "Tamil Nadu — April 2026 to September 2026") || res.Files[0].Name != "PT_TamilNadu_2026-04_to_2026-09_Tamil-Nadu-Office.pdf" {
		t.Errorf("title %q file %s", res.FormatTitle, res.Files[0].Name)
	}
	if !hasFinding(res, "RET_PT_MONTHS_PARTIAL", "E2") || hasFinding(res, "RET_PT_WAGE_MONTH_ASSUMED", "") {
		t.Errorf("findings %+v", res.Findings)
	}
	if rr := rend.reqs[len(rend.reqs)-1]; rr.Period != "2026-09" || rr.Months[0].Gross != "240000.00" {
		t.Errorf("render %+v", rr.Months)
	}
}

func TestPTStateNotLeviedAndNotOffered(t *testing.T) {
	g, _ := gen(t)
	// Haryana: no PT item on the calendar; a direct pt_state request gets a
	// blocked "no PT in this state" result, never a file.
	hr := workforce.Location{ID: "loc_hr", Name: "Gurugram", State: "Haryana"}
	items, _ := compliance.MustNew().ReturnsCalendar([]workforce.Location{hr}, "2026-01", "2026-12", "2026-11-02")
	for _, it := range items {
		if k, _ := g.RuleKey(it); it.ActCode == "pt" || k == ptStateRule {
			t.Errorf("Haryana PT item offered: %+v", it)
		}
	}
	req := workforce.ReturnOutputRequest{Return: workforce.ReturnDue{ID: "x", LocationID: hr.ID, State: "Haryana", ActCode: "pt", Period: "2026-08"}, RuleKey: ptStateRule, Location: hr,
		Dataset: workforce.Dataset{Months: []workforce.MonthRecord{{EmployeeCode: "E1", LocationID: hr.ID, Period: "2026-08", Deductions: map[string]string{"pt": "200"}}}}}
	res, err := g.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "blocked" || len(res.Files) != 0 || !hasFinding(res, "RET_PT_NOT_LEVIED", "") || !strings.Contains(res.FormatTitle, "no PT in this state") {
		t.Fatalf("Haryana: %s %q %+v", res.Status, res.FormatTitle, res.Findings)
	}
	// Odisha: offered for wage months before the April 2026 repeal, not after.
	od := workforce.Location{ID: "loc_od", Name: "Bhubaneswar", State: "Odisha"}
	items, _ = compliance.MustNew().ReturnsCalendar([]workforce.Location{od}, "2026-01", "2026-12", "2026-11-02")
	offered := map[string]bool{}
	for _, it := range items {
		if k, ok := g.RuleKey(it); ok && k == ptStateRule {
			offered[g.WageMonths(it)[0]] = true
		}
	}
	if !offered["2026-03"] || offered["2026-04"] || offered["2026-05"] {
		t.Errorf("Odisha wage months offered %v", offered)
	}
	req.Location, req.Return = od, workforce.ReturnDue{ID: "y", LocationID: od.ID, State: "Odisha", ActCode: "pt", Period: "2026-06", PeriodBasis: "due_month"}
	res, err = g.Generate(context.Background(), req)
	if err != nil || res.Status != "blocked" || !hasFinding(res, "RET_PT_NOT_LEVIED", "") {
		t.Fatalf("Odisha 2026: %v %+v", err, res)
	}
	// A state that levies PT but has no item Records can read: refused.
	req.Location, req.Return = workforce.Location{ID: "k", State: "Kerala"}, workforce.ReturnDue{ID: "z", LocationID: "k", State: "Kerala", ActCode: "pt", Period: "2026-08"}
	_, err = g.Generate(context.Background(), req)
	var re *workforce.ReturnRequestError
	if !errors.As(err, &re) || re.Code != "format_not_supported" {
		t.Errorf("Kerala: %v", err)
	}
}

// Wiring: the fallback is chosen for West Bengal, Tamil Nadu and Gujarat PT
// items, never for Karnataka or Maharashtra, whose researched items keep
// their own generators.
func TestPTStateFallbackWiring(t *testing.T) {
	g, _ := gen(t)
	var locs []workforce.Location
	for _, s := range []string{"West Bengal", "Tamil Nadu", "Gujarat", "Karnataka", "Maharashtra"} {
		locs = append(locs, workforce.Location{ID: "l_" + strings.ReplaceAll(s, " ", ""), Name: s, State: s})
	}
	items, _ := compliance.MustNew().ReturnsCalendar(locs, "2026-01", "2026-12", "2026-11-02")
	fallback, specific := map[string]int{}, map[string]string{}
	for _, it := range items {
		k, ok := g.RuleKey(it)
		if !ok || !g.Supports(k) {
			continue
		}
		switch {
		case k == ptStateRule:
			fallback[it.State]++
		case strings.HasPrefix(k, "pt_"):
			specific[it.State] = k
		}
	}
	if fallback["West Bengal"] != 12 || fallback["Gujarat"] != 12 || fallback["Tamil Nadu"] != 1 {
		t.Errorf("fallback items %v", fallback)
	}
	if fallback["Karnataka"] != 0 || fallback["Maharashtra"] != 0 || specific["Karnataka"] != "pt_karnataka" || specific["Maharashtra"] != "pt_maharashtra" {
		t.Errorf("KA/MH must keep their generators: fallback %v specific %v", fallback, specific)
	}
	if formatByRule[ptStateRule] != "pt_deduction_statement" {
		t.Error("formatByRule")
	}
}
