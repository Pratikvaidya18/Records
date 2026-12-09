package platform

import (
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// Follow-up on staging 4c3dfd0: intake read a negative leave balance as "must
// be a non-negative number … treated as not supplied", so LEAV-083 never saw
// one and was always not_applicable. Balances now reach validation as
// written; LEAV-083 flags them, and the flag is an advisory that blocks
// nothing. Days taken and earned stay non-negative.
func TestNegativeLeaveBalanceReachesLEAV083AsAdvisory(t *testing.T) {
	raw := karmaUploadBase()
	raw["Monthly"] = rawOf("Monthly",
		[]string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", "days_worked", "leave_opening", "leave_closing", "leave_cl_closing", "leave_other_closing", "leave_sl_opening"},
		[]string{"S1", "Synthetic site", "2026-09", "20000.00", "0.00", "20000.00", "26", "2", "-3", "-2", "-1.5", "-0.5"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("a negative balance was refused at intake: %+v", errs)
	}
	m := pu.months[0]
	if m.LeaveClosing != "-3" || m.LeaveClosingBy["CL"] != "-2" || m.LeaveClosingBy["other"] != "-1.5" || m.LeaveOpeningBy["SL"] != "-0.5" {
		t.Fatalf("balances not kept as written: closing %q by %v opening by %v", m.LeaveClosing, m.LeaveClosingBy, m.LeaveOpeningBy)
	}

	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	loc := pu.newLocs[0]
	loc.ID = "loc_neg"
	for i := range pu.employees {
		pu.employees[i].LocationID = loc.ID
	}
	for i := range pu.months {
		pu.months[i].LocationID = loc.ID
	}
	ds := workforce.Dataset{ID: "ds_neg", Periods: []string{"2026-09"}, Employees: pu.employees, Months: pu.months}
	rep := eng.Validate(ds, []workforce.Location{loc}, []string{"2026-09"}, workforce.TierPlatinum)
	fields := map[string]bool{}
	for _, f := range rep.Findings {
		if f.RuleID == "LEAV-083" {
			fields[f.Field] = true
		}
	}
	for _, want := range []string{"leave_closing", "leave.CL.closing", "leave.other.closing"} {
		if !fields[want] {
			t.Errorf("LEAV-083 did not flag %s (flagged %v)", want, fields)
		}
	}
	// an advisory: nothing is withheld and the run is not blocked
	if rep.RunBlocked {
		t.Error("a negative balance blocked the run")
	}
	for _, b := range rep.RegisterBlocks {
		if b.RuleID == "LEAV-083" {
			t.Errorf("LEAV-083 listed in register_blocks: %+v", b)
		}
	}
	if warn, err := registerBlockDecision(append(append([]workforce.RuleBlock{}, rep.StopRunBy...), rep.RegisterBlocks...), false); err != nil || warn != "" {
		t.Errorf("negative balance withheld a register: %q %v", warn, err)
	}
}

func TestNegativeLeaveDaysAndEarnedStayRefused(t *testing.T) {
	for _, col := range []string{"leave_earned", "leave_cl_earned", "leave_cl", "days_worked"} {
		raw := karmaUploadBase()
		raw["Monthly"] = rawOf("Monthly",
			[]string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", col},
			[]string{"S1", "Synthetic site", "2026-09", "20000.00", "0.00", "20000.00", "-1"})
		pu, errs := parseUpload(raw, nil, "test", false)
		if len(errs) > 0 {
			// refused at the cell
			if !strings.Contains(errs[0].Message, "non-negative") {
				t.Errorf("%s = -1: %+v", col, errs)
			}
			continue
		}
		// or (where non-structural problems are intake notes) not stored
		m := pu.months[0]
		if m.LeaveEarned == "-1" || m.DaysWorked == "-1" || m.LeaveEarnedBy["CL"] == "-1" || m.LeaveDays["CL"] == "-1" {
			t.Errorf("%s = -1 was stored: %+v", col, m)
		}
	}
}

// register_blocks lists only what is withheld: INTE-002. MINI-079 and the
// other register-blocking flags of the owner's sheet are advisory.
func TestRegisterBlocksListsOnlyWhatIsWithheld(t *testing.T) {
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	raw := karmaUploadBase()
	// a rate far below the Tamil Nadu minimum (MINI-079) and a name equal to the code (INTE-002)
	raw["Employees"] = rawOf("Employees", []string{"employee_code", "name", "location_name", "surname"},
		[]string{"S1", "Synthetic One", "Synthetic site", "One"}, []string{"S2", "S2", "Synthetic site", "Two"})
	raw["Monthly"] = rawOf("Monthly",
		[]string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", "days_worked", "rate_basic"},
		[]string{"S1", "Synthetic site", "2026-09", "1500.00", "0.00", "1500.00", "26", "1500"},
		[]string{"S2", "Synthetic site", "2026-09", "1500.00", "0.00", "1500.00", "26", "1500"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("fixture refused: %+v", errs)
	}
	loc := pu.newLocs[0]
	loc.ID, loc.State, loc.City, loc.MWZone = "loc_rb", "Maharashtra", "Pune", "Zone I"
	for i := range pu.employees {
		pu.employees[i].SkillCategory = "skilled"
	}
	for i := range pu.months {
		pu.months[i].Period, pu.months[i].RateBasis = "2026-11", "monthly"
		pu.months[i].RateOfWages = "12000.00"
		pu.months[i].Earnings = map[string]string{"basic": "12000.00"}
		pu.months[i].Deductions = map[string]string{"pf": "1440.00"}
	}
	for i := range pu.employees {
		pu.employees[i].LocationID = loc.ID
	}
	for i := range pu.months {
		pu.months[i].LocationID = loc.ID
	}
	ds := workforce.Dataset{ID: "ds_rb", Periods: []string{"2026-11"}, Employees: pu.employees, Months: pu.months}
	rep := eng.Validate(ds, []workforce.Location{loc}, []string{"2026-11"}, workforce.TierPlatinum)
	sawMW := false
	for _, f := range rep.Findings {
		if f.RuleID == "MINI-079" {
			sawMW = true
		}
	}
	if !sawMW {
		t.Fatal("fixture does not trigger MINI-079")
	}
	sawName := false
	for _, b := range rep.RegisterBlocks {
		sawName = sawName || b.RuleID == "INTE-002"
		if !compliance.WithholdsRegister(b.RuleID) {
			t.Errorf("register_blocks lists %s (%s), which withholds nothing", b.RuleID, strings.Join(b.Registers, ", "))
		}
	}
	if !sawName {
		t.Errorf("INTE-002 (what is withheld) is missing from register_blocks: %+v", rep.RegisterBlocks)
	}
	// every blocking rule of the sheet: listed iff the produce decision withholds it
	for _, r := range compliance.Rules().Rules {
		if !r.Flags.Active || !r.Flags.RegisterBlocking {
			continue
		}
		_, derr := registerBlockDecision([]workforce.RuleBlock{{RuleID: r.ID, Message: r.Title, Tier: r.Tier, Statutory: r.Tier != "" && r.Tier != workforce.TierFree && r.Tier != "starter", Registers: r.Flags.RegistersBlocked, Employee: "E1"}}, false)
		if (derr != nil) != compliance.WithholdsRegister(r.ID) {
			t.Errorf("%s: decision withholds=%v but WithholdsRegister=%v", r.ID, derr != nil, compliance.WithholdsRegister(r.ID))
		}
	}
}
