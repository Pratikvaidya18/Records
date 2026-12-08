package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func leaveDateCol(t *testing.T) colSpec {
	t.Helper()
	sh, _ := sheetByName("Leave")
	for _, c := range sh.Cols {
		if c.Name == "from_date" {
			return c
		}
	}
	t.Fatal("no from_date column")
	return colSpec{}
}

// A valid date followed by a half-day marker, a time or other text keeps
// its date (ISO never reordered) and records a note. No date is an error.
func TestDateWithSuffixKeepsTheDate(t *testing.T) {
	col := leaveDateCol(t)
	cases := []struct {
		in, want string
		note     bool
		half     bool
	}{
		{"2026-11-14", "2026-11-14", false, false},
		{"2026-11-14 Half Day", "2026-11-14", true, true},
		{"2026-11-14 (Half Day)", "2026-11-14", true, true},
		{"2026-11-14 (HD)", "2026-11-14", true, true},
		{"2026-11-14 HD", "2026-11-14", true, true},
		{"2026-11-14 1st half", "2026-11-14", true, true},
		{"2026-11-14 2nd half", "2026-11-14", true, true},
		{"2026-11-14 FN", "2026-11-14", true, true},
		{"2026-11-14 AN", "2026-11-14", true, true},
		{"2026-11-14 AM", "2026-11-14", true, true},
		{"2026-11-14 PM", "2026-11-14", true, true},
		{"2026-11-14 0.5", "2026-11-14", true, true},
		{"2026-11-14 09:30", "2026-11-14", false, false}, // read by the plain date cell
		{"2026-11-14T09:30:00", "2026-11-14", false, false},
		{"2026-11-14 to 2026-11-16", "2026-11-14", true, false},
		{"2026-11-14 approved by HR", "2026-11-14", true, false},
		{"14-11-2026", "2026-11-14", false, false}, // unambiguous: day above 12
		{"14-11-2026 HD", "2026-11-14", true, true},
		{"14/11/2026 (Half Day)", "2026-11-14", true, true},
	}
	for _, c := range cases {
		v, msg, note := normCellNote(col, xcell{V: c.in})
		if msg != "" || v != c.want || (note != "") != c.note || isHalfDaySuffix(c.in) != c.half {
			t.Errorf("%q: got %q msg %q note %q half %v; want %q note %v half %v", c.in, v, msg, note, isHalfDaySuffix(c.in), c.want, c.note, c.half)
		}
	}
	for _, bad := range []string{"Half Day", "2026-13-01", "2026-02-30 HD", "14-11-26", "2026-11-145", "next Monday", "03-04-2026", "03-04-2026 HD"} {
		if v, msg, _ := normCellNote(col, xcell{V: bad}); msg == "" {
			t.Errorf("%q: read as %q, want an error", bad, v)
		}
	}
	// a date-time serial keeps its day
	if v, msg, note := normCellNote(col, xcell{V: "46340.5", Numeric: true}); msg != "" || v != "2026-11-14" || note != "" {
		t.Errorf("serial 46340.5: %q %q %q", v, msg, note)
	}
}

// The mapping date transform keeps an ISO date whatever format was chosen
// and carries a suffix on for the template reading.
func TestMappingDateTransformKeepsISO(t *testing.T) {
	cases := []struct{ format, in, want string }{
		{"DD-MM-YYYY", "2026-11-14", "2026-11-14"},
		{"DD-MM-YYYY", "2026-11-14 Half Day", "2026-11-14 Half Day"},
		{"DD-MM-YYYY", "14-11-2026", "2026-11-14"},
		{"DD-MM-YYYY", "14-11-2026 HD", "2026-11-14 HD"},
		{"DD/MM/YYYY", "14/11/2026 (Half Day)", "2026-11-14 (Half Day)"},
		{"MM/DD/YYYY", "2026-11-14", "2026-11-14"},
		{"MM/DD/YYYY", "11/14/2026", "2026-11-14"},
		{"MM/DD/YYYY", "11/14/2026 FN", "2026-11-14 FN"},
		{"DD-Mon-YYYY", "14-Nov-2026", "2026-11-14"},
		{"DD-Mon-YYYY", "14-Nov-2026 Half Day", "2026-11-14 Half Day"},
		{"YYYY-MM-DD", "2026-11-14 2nd half", "2026-11-14 2nd half"},
	}
	for _, c := range cases {
		got, msg := parseDateFormat(c.format, c.in)
		if msg != "" || got != c.want {
			t.Errorf("%s %q: got %q %q, want %q", c.format, c.in, got, msg, c.want)
		}
	}
	if err := validTransform(MapTransform{Kind: "date", Format: "YYYY-MM-DD"}, nil); err != nil {
		t.Errorf("YYYY-MM-DD transform: %v", err)
	}
	if _, msg := parseDateFormat("DD-MM-YYYY", "31-02-2026"); msg == "" {
		t.Error("31-02-2026 accepted")
	}
}

// Paise to three places, a rupee sign and grouping commas are read and
// noted; days to three places are rounded. Text is still not a number.
func TestDecimalMoneyAndDaysAreRounded(t *testing.T) {
	money := colSpec{Name: "gross", Kind: kMoney}
	qty := colSpec{Name: "days_worked", Kind: kQty}
	for _, c := range []struct {
		col      colSpec
		in, want string
		numeric  bool
	}{
		{money, "15000.675", "15000.68", false},
		{money, "₹15,000.50", "15000.50", false},
		{money, "Rs. 1,25,000", "125000.00", false},
		{money, "15000.5", "15000.50", false},
		{qty, "23.333", "23.33", false},
		{qty, "23.333", "23.33", true},
		{qty, "0.5", "0.5", false},
	} {
		v, msg, _ := normCellNote(c.col, xcell{V: c.in, Numeric: c.numeric})
		if msg != "" || v != c.want {
			t.Errorf("%s %q: got %q %q, want %q", c.col.Name, c.in, v, msg, c.want)
		}
	}
	for _, bad := range []string{"fifteen thousand", "15,00,0.5.5", "1,2"} {
		if v, msg, _ := normCellNote(money, xcell{V: bad}); msg == "" {
			t.Errorf("%q read as %q", bad, v)
		}
	}
	if _, msg, _ := normCellNote(qty, xcell{V: "-1.555"}); msg == "" {
		t.Error("negative days accepted")
	}
}

func intakeBase() map[string]rawSheet {
	return map[string]rawSheet{
		"Locations": rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "weekly_off"},
			[]string{"Plant", "Maharashtra", "Pune", "shop", "6-day"}),
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name"},
			[]string{"E1", "Asha", "Plant"}, []string{"E2", "Bala", "Plant"}),
		"Monthly": rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
			[]string{"E1", "Plant", "2026-11", "20000.00", "0", "20000.00"}, []string{"E2", "Plant", "2026-11", "21000.00", "0", "21000.00"}),
	}
}

// The upload that returned 422 on 7 Dec (blank name, paise to three places,
// days to three places) now saves, with notes.
func TestNonStructuralProblemsAreNotesNotErrors(t *testing.T) {
	raw := intakeBase()
	raw["Employees"] = rawOf("Employees", []string{"employee_code", "name", "location_name", "dob"},
		[]string{"E1", "", "Plant", "1990-01-01"}, []string{"E2", "Bala", "Plant", "not a date"})
	raw["Monthly"] = rawOf("Monthly", []string{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"},
		[]string{"E1", "Plant", "2026-11", "23.333", "20000.675", "0.005", "20000.67"}, []string{"E2", "Plant", "2026-11", "26", "21000", "0", "21000"})
	pu, errs := parseUpload(raw, nil, "t", false)
	if len(errs) > 0 {
		t.Fatalf("rejected: %v", errs)
	}
	if len(pu.notes) < 4 {
		t.Fatalf("notes %v", pu.notes)
	}
	if pu.months[0].Gross != "20000.68" || pu.months[0].DaysWorked != "23.33" || pu.employees[1].DOB != "" {
		t.Fatalf("values %+v %+v", pu.months[0], pu.employees[1])
	}
	// structural columns still reject: a wage row without gross
	raw["Monthly"] = rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
		[]string{"E1", "Plant", "2026-11", "", "0", "0"})
	if _, errs := parseUpload(raw, nil, "t", false); len(errs) == 0 {
		t.Fatal("a wage row without gross was accepted")
	}
}

// Blank accident columns mapped from an employee master make no accident.
func TestMappedBlankAccidentColumnsAreNoAccident(t *testing.T) {
	ms := MappingSession{Filename: "master.csv", Sheet: "CSV", HeaderRow: 1,
		Headers: []string{"Emp Code", "Employee Name", "Branch", "Month", "Gross", "Ded", "Net", "Accident Date", "Nature of Injury"}}
	for _, r := range [][]string{{"E1", "Asha", "Plant", "2026-11", "20000", "0", "20000", "", ""}, {"E2", "Bala", "Plant", "2026-11", "21000", "0", "21000", "2026-11-03", "cut finger"}} {
		var row []mapCell
		for _, v := range r {
			row = append(row, mapCell{V: v})
		}
		ms.Cells = append(ms.Cells, row)
	}
	fm := mapFile{ms: ms, colOf: map[string]int{}, srcOf: map[string]string{}, defaults: map[string]string{}, transforms: map[string]MapTransform{}, headers: map[string]int{}}
	m := map[string]string{"Emp Code": "employee_code", "Employee Name": "name", "Branch": "location_name", "Month": "period", "Gross": "gross", "Ded": "total_deductions", "Net": "net_paid", "Accident Date": "acc_date", "Nature of Injury": "acc_nature"}
	for i, h := range ms.Headers {
		fm.headers[h] = i
		if t, ok := m[h]; ok {
			fm.colOf[t] = i
			fm.srcOf[t] = h
		}
	}
	raw, _, berrs := buildCanonical([]mapFile{fm})
	if len(berrs) > 0 {
		t.Fatalf("canonical: %v", berrs)
	}
	if n := len(raw["Accidents"].rows); n != 2 { // header + E2
		t.Fatalf("accident rows %d: %v", n, raw["Accidents"].rows)
	}
	locs := []workforce.Location{{ID: "loc1", Name: "Plant", State: "Maharashtra"}}
	pu, errs := parseUpload(raw, locs, "t", false)
	if len(errs) > 0 {
		t.Fatalf("rejected: %v", errs)
	}
	got := 0
	for _, mr := range pu.months {
		got += len(mr.Accidents)
	}
	if got != 1 {
		t.Fatalf("accidents %d", got)
	}
}

// An accident reported without a date stays on the register with a note;
// a row with no particulars is no accident.
func TestAccidentDateIsConditional(t *testing.T) {
	raw := intakeBase()
	raw["Accidents"] = rawOf("Accidents", []string{"employee_code", "location_name", "period", "date", "nature"},
		[]string{"E1", "Plant", "2026-11", "", "burn"}, []string{"E2", "Plant", "2026-11", "", ""})
	pu, errs := parseUpload(raw, nil, "t", false)
	if len(errs) > 0 {
		t.Fatalf("rejected: %v", errs)
	}
	if len(pu.months[0].Accidents) != 1 || len(pu.months[1].Accidents) != 0 {
		t.Fatalf("accidents %+v / %+v", pu.months[0].Accidents, pu.months[1].Accidents)
	}
	found := false
	for _, n := range pu.notes {
		if n.Sheet == "Accidents" && n.Column == "date" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no note for the undated accident: %v", pu.notes)
	}
}

// A half-day leave spell is accepted: a marker after the date. A day count
// that does not match the dates is a note, and the dates are used.
func TestHalfDayLeaveSpell(t *testing.T) {
	raw := intakeBase()
	raw["Leave"] = rawOf("Leave", []string{"employee_code", "location_name", "from_date", "to_date", "abbreviation", "days"},
		[]string{"E1", "Plant", "2026-11-14 Half Day", "2026-11-14 Half Day", "CL", ""},
		[]string{"E2", "Plant", "2026-11-17", "2026-11-17", "SL", "0.5"},
		[]string{"E2", "Plant", "2026-11-18", "2026-11-20 HD", "CL", "2.5"})
	pu, errs := parseUpload(raw, nil, "t", false)
	if len(errs) > 0 {
		t.Fatalf("rejected: %v", errs)
	}
	if got := pu.months[0].LeaveDays["CL"]; got != "0.5" {
		t.Errorf("E1 CL %q", got)
	}
	if got := pu.months[1].LeaveDays["SL"]; got != "1" {
		t.Errorf("E2 SL %q", got)
	}
	if got := pu.months[1].LeaveDays["CL"]; got != "2.5" {
		t.Errorf("E2 CL %q", got)
	}
	days := 0
	for _, n := range pu.notes {
		if n.Sheet == "Leave" && n.Column == "days" {
			days++
		}
	}
	if days != 1 {
		t.Errorf("a day count that does not match the dates should be one note, got %d: %v", days, pu.notes)
	}
}

// A remote or work-from-home person with a blank location is placed on the
// establishment that keeps their records, with a note. When that cannot be
// told, the row is still an error.
func TestRemoteWorkerLocation(t *testing.T) {
	raw := intakeBase()
	raw["Employees"] = rawOf("Employees", []string{"employee_code", "name", "location_name"},
		[]string{"E1", "Asha", "WFH"}, []string{"E2", "Bala", "Plant"})
	raw["Monthly"] = rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid"},
		[]string{"E1", "", "2026-11", "20000", "0", "20000"}, []string{"E2", "Remote", "2026-11", "21000", "0", "21000"})
	pu, errs := parseUpload(raw, nil, "t", false)
	if len(errs) > 0 {
		t.Fatalf("rejected: %v", errs)
	}
	if len(pu.months) != 2 {
		t.Fatalf("months %d", len(pu.months))
	}
	n := 0
	for _, x := range pu.notes {
		if x.Column == "location_name" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("location notes %d: %v", n, pu.notes)
	}
	// two establishments and no Employees location: it cannot be placed
	raw["Locations"] = rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "weekly_off"},
		[]string{"Plant", "Maharashtra", "Pune", "shop", "6-day"}, []string{"Depot", "Maharashtra", "Nashik", "shop", "6-day"})
	raw["Employees"] = rawOf("Employees", []string{"employee_code", "name", "location_name"}, []string{"E1", "Asha", ""}, []string{"E2", "Bala", "Plant"})
	if _, errs := parseUpload(raw, nil, "t", false); len(errs) == 0 || !strings.Contains(errs[0].Message, "remote or work-from-home") {
		t.Fatalf("unplaceable row: %v", errs)
	}
}

// The batch convert no longer needs a waive for the optional packs; a
// waive is still accepted.
func TestOptionalPacksNeedNoWaive(t *testing.T) {
	rows := []map[string]any{{"data_type": "employee"}, {"data_type": "earnings"}}
	st, ok := packStatus(rows, nil)
	if !ok {
		t.Fatalf("not ready: %v", st)
	}
	_, ok = packStatus(rows, []string{"accident", "attleave"})
	if !ok {
		t.Fatal("waive refused")
	}
	if _, ok := packStatus([]map[string]any{{"data_type": "employee"}}, []string{"accident"}); ok {
		t.Fatal("earnings pack is still required")
	}
	for _, m := range mandatoryFor(map[string]bool{"accident": true}) {
		if m == "acc_date" {
			t.Fatal("acc_date is mandatory for an accident mapping")
		}
	}
}
