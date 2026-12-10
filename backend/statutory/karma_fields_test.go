package statutory

import (
	"fmt"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Tests for the canonical fields added to bind the Karma Registers Pack:
// accounting-year aggregates, in/out times, component rates, leave account
// by type, combined recovery registers, wage-register event summaries, the
// register of women employees and the register of migrant workmen.

// bonusYearRequest: E1 joined 2024-06-15, so the accounting year 2024-25
// needs June 2024 .. March 2025 (10 months); E2 (no DOJ) needs all twelve.
func bonusYearRequest(e workforce.FormatEntry) workforce.RenderRequest {
	emps := []workforce.Employee{
		{Code: "E1", Name: "Asha Synthetic", DOJ: "2024-06-15"},
		{Code: "E2", Name: "Ravi Synthetic"},
	}
	var hist []workforce.MonthRecord
	for _, code := range []string{"E1", "E2"} {
		for i := 0; i < 12; i++ {
			y, mo := 2024, 4+i
			if mo > 12 {
				y, mo = 2025, mo-12
			}
			p := fmt.Sprintf("%04d-%02d", y, mo)
			if code == "E1" && p < "2024-06" {
				continue // not employed yet: not required
			}
			if code == "E2" && p == "2025-01" {
				continue // one month not supplied: E2's totals stay blank
			}
			hist = append(hist, workforce.MonthRecord{EmployeeCode: code, LocationID: "L1", Period: p, DaysWorked: "25",
				Earnings: map[string]string{"basic": "10000.00", "da": "2000.50"}, Deductions: map[string]string{}})
		}
	}
	bonus := &workforce.BonusCase{AccountingYear: "2024-25", Eligible: "Y", Percentage: "8.33", Amount: "6997.20", PaymentDate: "2025-10-15"}
	months := []workforce.MonthRecord{
		{EmployeeCode: "E1", LocationID: "L1", Period: "2025-10", DaysWorked: "26", Bonus: bonus, Earnings: map[string]string{}, Deductions: map[string]string{}},
		{EmployeeCode: "E2", LocationID: "L1", Period: "2025-10", DaysWorked: "26", Bonus: bonus, Earnings: map[string]string{}, Deductions: map[string]string{}},
	}
	return workforce.RenderRequest{Entry: e, Period: "2025-10", Employees: emps, Months: months, History: hist,
		Location: workforce.Location{ID: "L1", Name: "Synthetic office", State: "Karnataka"}}
}

func TestBonusAccountingYearTotals(t *testing.T) {
	e := cfEntry("x-bonus", "emp.name", "calc.year_salary_wage", "calc.year_days_worked", "bonus.percentage", "bonus.amount", "bonus.payment_date")
	e.ActCode = "bonus"
	req := bonusYearRequest(e)
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Rows) != 2 {
		t.Fatalf("rows %d", len(m.Rows))
	}
	// E1: 10 months × (10000.00 + 2000.50) and 10 × 25 days
	if got := m.Rows[0]; got[1] != "120005.00" || got[2] != "250" || got[3] != "8.33" || got[4] != "6997.20" || got[5] != "15-10-2025" {
		t.Fatalf("E1 row %q", got)
	}
	// E2: January 2025 missing -> both totals blank and reported, never partial
	if got := m.Rows[1]; got[1] != "" || got[2] != "" {
		t.Fatalf("E2 partial totals printed %q", got)
	}
	if len(missingFor(m.Missing, "E2", "calc.year_salary_wage")) != 1 || len(missingFor(m.Missing, "E2", "calc.year_days_worked")) != 1 {
		t.Error("blank accounting-year totals must be reported")
	}
	// A month without DA blanks the salary-or-wage total (basic + DA).
	for i := range req.History {
		if req.History[i].EmployeeCode == "E1" && req.History[i].Period == "2024-09" {
			delete(req.History[i].Earnings, "da")
		}
	}
	m, _ = buildModel(req)
	if m.Rows[0][1] != "" || m.Rows[0][2] != "250" {
		t.Fatalf("E1 after removing one DA %q", m.Rows[0])
	}
	// Without history (and no accounting year on the record) nothing is summed.
	req = bonusYearRequest(e)
	req.History = nil
	for i := range req.Months {
		req.Months[i].Bonus = nil
	}
	m, _ = buildModel(req)
	if m.Rows[0][1] != "" || m.Rows[0][2] != "" {
		t.Fatalf("totals without history %q", m.Rows[0])
	}
	// A malformed accounting year never selects months.
	req = bonusYearRequest(e)
	req.Months[0].Bonus = &workforce.BonusCase{AccountingYear: "2024-26"}
	m, _ = buildModel(req)
	if m.Rows[0][1] != "" {
		t.Fatalf("bad accounting year summed %q", m.Rows[0][1])
	}
}

func TestCalendarYearDaysWorked(t *testing.T) {
	e := cfEntry("x-cal", "emp.name", "calc.cal_year_days_worked")
	var hist []workforce.MonthRecord
	for mo := 1; mo <= 12; mo++ {
		hist = append(hist, workforce.MonthRecord{EmployeeCode: "E1", Period: fmt.Sprintf("2025-%02d", mo), DaysWorked: "20"})
	}
	req := workforce.RenderRequest{Entry: e, Period: "2025-12", Employees: []workforce.Employee{{Code: "E1", Name: "Asha"}},
		Months: []workforce.MonthRecord{hist[11]}, History: hist[:11]}
	m, _ := buildModel(req)
	if m.Rows[0][1] != "240" {
		t.Fatalf("calendar year days %q", m.Rows[0][1])
	}
}

func TestAttendanceTimes(t *testing.T) {
	e := cfEntry("x-times", "emp.name", "att.in:1", "att.out:1", "att.in:2", "att.out:2", "att.in:3", "att.in:31")
	att := make([]string, 30)
	att[0], att[1], att[2] = "P", "WO", "P"
	io := make([]string, 30)
	io[0] = "08:00-16:30"
	req := workforce.RenderRequest{Entry: e, Period: "2026-09", Employees: []workforce.Employee{{Code: "E1", Name: "Asha"}},
		Months: []workforce.MonthRecord{{EmployeeCode: "E1", Period: "2026-09", Attendance: att, InOut: io}}}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Rows[0]; got[1] != "08:00" || got[2] != "16:30" || got[3] != "WO" || got[4] != "" || got[5] != "" || got[6] != "" {
		t.Fatalf("row %q", got)
	}
	// weekly off (day 2) and day 31 of a 30-day month are blank by nature;
	// day 3 was worked but no time was supplied -> missing
	if len(missingFor(m.Missing, "E1", "att.in:2")) != 0 || len(missingFor(m.Missing, "E1", "att.in:31")) != 0 {
		t.Error("non-working day reported as a missing time")
	}
	if len(missingFor(m.Missing, "E1", "att.in:3")) != 1 {
		t.Error("worked day without a time must be reported")
	}
	if !isDayCol(e.Columns[1]) {
		t.Error("time columns are laid out as per-day columns")
	}
}

func TestRatesLeaveAccountAllowancesPeriod(t *testing.T) {
	e := cfEntry("x-cow", "emp.name", "rate.basic", "rate.da", "rate.allowances", "calc.allowances", "leave.EL.closing", "leave.CL.closing",
		"leave.SL.earned", "calc.period_from_to", "month.wage_period_kind", "month.payment_ref", "deduct.society")
	req := workforce.RenderRequest{Entry: e, Period: "2026-09", Employees: []workforce.Employee{{Code: "E1", Name: "Asha"}},
		Months: []workforce.MonthRecord{{EmployeeCode: "E1", Period: "2026-09",
			Rates:        map[string]string{"basic": "15000.00", "da": "3000.00", "allowances": "9000.00"},
			Earnings:     map[string]string{"basic": "15000.00", "hra": "6000.00", "conveyance": "1600.50", "ot_wages": "500.00", "bonus": "1000.00"},
			LeaveClosing: "7.5", LeaveClosingBy: map[string]string{"CL": "3"}, WagePeriodKind: "monthly", PaymentRef: "SYN-UTR-1",
			Deductions: map[string]string{"society": "250.00"}}}}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Asha", "15000.00", "3000.00", "9000.00", "7600.50", "7.5", "3", "", "01-09-2026 to 30-09-2026", "monthly", "SYN-UTR-1", "250.00"}
	for j, w := range want {
		if m.Rows[0][j] != w {
			t.Errorf("%s = %q want %q", e.Columns[j].Binding, m.Rows[0][j], w)
		}
	}
	if len(missingFor(m.Missing, "E1", "leave.SL.earned")) != 1 {
		t.Error("blank leave account must be reported")
	}
	if !m.Money[colIndex(e, "calc.allowances")] || !m.Money[colIndex(e, "deduct.society")] {
		t.Error("allowances and society are money columns")
	}
	// no allowance supplied -> blank (never 0)
	req.Months[0].Earnings = map[string]string{"basic": "15000.00"}
	m, _ = buildModel(req)
	if m.Rows[0][4] != "" {
		t.Fatalf("allowances without any allowance %q", m.Rows[0][4])
	}
}

func TestRecoveriesRegister(t *testing.T) {
	e := cfEntry("x-rec", "emp.name", "event.recoveries.type", "event.recoveries.particulars", "event.recoveries.date",
		"event.recoveries.amount", "event.recoveries.heard_by")
	req := workforce.RenderRequest{Entry: e, Period: "2026-09", Employees: []workforce.Employee{{Code: "E1", Name: "Asha"}, {Code: "E2", Name: "Ravi"}},
		Months: []workforce.MonthRecord{
			{EmployeeCode: "E1", Period: "2026-09", Fines: []workforce.Event{{Date: "2026-09-05", Amount: "100.00", Particulars: "Late", HeardBy: "Manager"}},
				Advances: []workforce.Event{{Date: "2026-09-01", Amount: "5000.00", Particulars: "Salary advance"}}},
			{EmployeeCode: "E2", Period: "2026-09", Damages: []workforce.Event{{Date: "2026-09-10", Amount: "250.00", Particulars: "Helmet", HeardBy: "Supervisor"}}},
		}}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeEvent+"recoveries" || len(m.Rows) != 3 {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	got := []string{m.Rows[0][1], m.Rows[1][1], m.Rows[2][1]}
	if strings.Join(got, ",") != "fine,advance,damage" || m.Rows[1][5] != "" || m.Totals[4] != "5350.00" {
		t.Fatalf("rows %q totals %q", m.Rows, m.Totals)
	}
	if len(missingFor(m.Missing, "E1", "event.recoveries.heard_by")) != 1 {
		t.Error("advance without heard_by must be reported")
	}
}

func TestWageRegisterEventSummary(t *testing.T) {
	// A combined wage register (net pay + fine and damage columns) prints one
	// row per employee; the month's events are summarised in the row.
	e := cfEntry("x-wage", "emp.name", "month.net_paid", "event.fines.particulars_date", "event.fines.amount", "event.damages.particulars")
	req := workforce.RenderRequest{Entry: e, Period: "2026-09", Employees: []workforce.Employee{{Code: "E1", Name: "Asha"}, {Code: "E2", Name: "Ravi"}},
		Months: []workforce.MonthRecord{
			{EmployeeCode: "E1", Period: "2026-09", NetPaid: "20000.00", Fines: []workforce.Event{
				{Date: "2026-09-05", Amount: "100.00", Particulars: "Late"}, {Date: "2026-09-12", Amount: "50.50", Particulars: "Absent"}}},
			{EmployeeCode: "E2", Period: "2026-09", NetPaid: "18000.00"},
		}}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeEmployee || len(m.Rows) != 2 {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	if got := m.Rows[0]; got[2] != "Late (05-09-2026); Absent (12-09-2026)" || got[3] != "150.50" || got[4] != "" {
		t.Fatalf("E1 row %q", got)
	}
	if got := m.Rows[1]; got[2] != "" || got[3] != "" {
		t.Fatalf("E2 row %q", got)
	}
}

func TestWomenRegisterListsEveryWoman(t *testing.T) {
	e := cfEntry("x-women", "loc.name", "emp.name", "mat.notice_date", "mat.advance", "mat.leave_s9")
	e.ActCode, e.Title = "code_ss", "REGISTER OF WOMEN EMPLOYEES"
	req := cfRequest(e) // E1 (F) has a maternity case; E2, E3 are men
	req.Employees = append(req.Employees, workforce.Employee{Code: "E4", Name: "Leela Synthetic", Gender: "F"})
	req.Months = append(req.Months, workforce.MonthRecord{EmployeeCode: "E4", Period: "2026-09", Earnings: map[string]string{}, Deductions: map[string]string{}})
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeEmployee || len(m.Rows) != 2 || m.RowRef[0] != "E1" || m.RowRef[1] != "E4" {
		t.Fatalf("mode %s refs %v", m.Mode, m.RowRef)
	}
	if got := m.Rows[0]; got[0] != "Synthetic site" || got[2] != "10-08-2026" || got[3] != "01-09-2026 / 38080.14" || got[4] != "" {
		t.Fatalf("E1 row %q", got)
	}
	// E4 has no maternity case: blank cells, not missing facts
	for _, f := range m.Missing {
		if f.Employee == "E4" && strings.HasPrefix(f.Binding, "mat.") {
			t.Errorf("no-case woman reported missing %+v", f)
		}
	}
	if len(missingFor(m.Missing, "E1", "mat.leave_s9")) != 1 {
		t.Error("a blank fact of an actual case must be reported")
	}
}

func TestMigrantRegister(t *testing.T) {
	e := cfEntry("x-ismw", "emp.name", "calc.home_state_district", "emp.recruitment_date", "calc.displacement_paid", "emp.displacement_allowance",
		"calc.journey_paid", "emp.journey_allowance")
	e.ActCode, e.Title = "ismw", "Register of Migrant Workmen"
	emps := []workforce.Employee{
		{Code: "E1", Name: "Priya", HomeState: "Odisha", HomeDistrict: "Ganjam", RecruitmentDate: "2023-06-01", DisplacementAllowance: "5250.00",
			DisplacementPaidDate: "2023-06-12", JourneyAllowance: "1300.00", JourneyPaidDate: "2023-06-12"},
		{Code: "E2", Name: "Vijay", HomeState: "Bihar", DisplacementAllowance: "6600.00"},
		{Code: "E3", Name: "Local", HomeState: "Tamil Nadu"},
		{Code: "E4", Name: "Unknown"},
	}
	var months []workforce.MonthRecord
	for _, x := range emps {
		months = append(months, workforce.MonthRecord{EmployeeCode: x.Code, Period: "2025-10"})
	}
	req := workforce.RenderRequest{Entry: e, Period: "2025-10", Employees: emps, Months: months, Location: workforce.Location{State: "Tamil Nadu"}}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Rows) != 2 || m.RowRef[0] != "E1" || m.RowRef[1] != "E2" {
		t.Fatalf("refs %v", m.RowRef)
	}
	if got := m.Rows[0]; strings.Join(got, "|") != "Priya|Odisha / Ganjam|01-06-2023|Y|5250.00|Y|1300.00" {
		t.Fatalf("E1 row %q", got)
	}
	// payment dates not recorded: Y/N stays blank (never "N"); no district -> composite blank
	if got := m.Rows[1]; got[1] != "" || got[3] != "" || got[5] != "" || got[4] != "6600.00" {
		t.Fatalf("E2 row %q", got)
	}
	if len(missingFor(m.Missing, "", "emp.home_state")) != 1 {
		t.Error("employees without a home state must be reported once")
	}
}

func TestKnownBindingsForKarmaVocabulary(t *testing.T) {
	res, err := newResolver(workforce.RenderRequest{Period: "2026-09"})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"emp.surname", "emp.pan", "emp.home_state", "emp.journey_paid_date", "month.payment_ref", "month.wage_period_kind",
		"month.shift", "month.tour_details", "rate.basic", "rate.allowances", "leave.CL.closing", "leave.EL.opening", "bonus.amount",
		"bonus.accounting_year", "event.recoveries.type", "event.fines.type", "att.in:1", "att.out:31", "calc.period_from_to", "calc.allowances",
		"calc.home_state_district", "calc.displacement_paid", "calc.journey_paid", "calc.year_days_worked", "calc.year_salary_wage",
		"calc.cal_year_days_worked", "deduct.society", "deduct.insurance", "earn.leave_wages"} {
		if !res.knownColumnBinding(b) {
			t.Errorf("%s not known", b)
		}
	}
	for _, b := range []string{"rate.hra", "bonus.bogus", "leave.CL.balance", "event.recoveries.bogus", "att.in:32"} {
		if res.knownColumnBinding(b) {
			t.Errorf("%s known", b)
		}
	}
}
