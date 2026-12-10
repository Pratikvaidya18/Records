package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// State leave per the Act text (research 10 Dec 2026,
// /workspace/records/mh-leave-20261210/state_leave_by_act.csv), applied
// over the owner's Leave Policy Matrix by rules/leave_acts.v1.json.

// rcStateLeave puts the base shop in state st and gives every record dw days
// worked and earned leave el (blank = not supplied).
func rcStateLeave(st, dw, el string) func(*rfx) {
	return func(f *rfx) {
		f.l().State = st
		for i := range f.months {
			m := f.m(i)
			m.DaysWorked, m.LeaveEarned = dw, el
			if el != "" {
				m.LeaveOpening, m.LeaveClosing = "10", ""
			}
		}
	}
}

func rcFindings(rep workforce.ValidationReport, id string) []workforce.Finding {
	var out []workforce.Finding
	for _, x := range rep.Findings {
		if x.RuleID == id {
			out = append(out, x)
		}
	}
	return out
}

func TestLeaveActsAccrual(t *testing.T) {
	cases := []struct {
		name, rule string
		mut        func(*rfx)
		status     string
		n          int
		exp, msg   string
	}{
		// Maharashtra s.18(3) and Karnataka s.15: 1 per 20 days worked (STAT-107 / STAT-106).
		{"MH 25 days, 1 credited", "STAT-107", rcStateLeave("Maharashtra", "25", "1"), workforce.RulePassed, 0, "", ""},
		{"MH 25 days, 0.5 credited", "STAT-107", rcStateLeave("Maharashtra", "25", "0.5"), workforce.RuleFailed, 2, "≥ 1", ""},
		{"KA 25 days, 1 credited", "STAT-106", rcStateLeave("Karnataka", "25", "1"), workforce.RulePassed, 0, "", ""},
		{"KA 25 days, 0.5 credited", "STAT-106", rcStateLeave("Karnataka", "25", "0.5"), workforce.RuleFailed, 2, "≥ 1", ""},
		{"KA 25 days, leave blank is flagged", "STAT-106", rcStateLeave("Karnataka", "25", ""), workforce.RuleFailed, 2, "≥ 1", "Earned leave not supplied"},
		// KA and MH are checked by their own rules; the generic rule stays out.
		{"LEAV-084 leaves KA to STAT-106", "LEAV-084", rcStateLeave("Karnataka", "25", "0.5"), workforce.RuleNotApplicable, 0, "", ""},
		{"LEAV-084 leaves MH to STAT-107", "LEAV-084", rcStateLeave("Maharashtra", "25", "0.5"), workforce.RuleNotApplicable, 0, "", ""},
		// Rajasthan s.14: 1 per 12 days worked.
		{"RJ 25 days, 2 credited", "LEAV-084", rcStateLeave("Rajasthan", "25", "2"), workforce.RulePassed, 0, "", ""},
		{"RJ 25 days, 1 credited", "LEAV-084", rcStateLeave("Rajasthan", "25", "1"), workforce.RuleFailed, 2, "≥ 2", "1 day per 12 days worked"},
		// Punjab s.14 (and Haryana): 1 per 20 days of employment, from 20 days.
		{"PB 25 days, 1 credited", "LEAV-084", rcStateLeave("Punjab", "25", "1"), workforce.RulePassed, 0, "", ""},
		{"PB 25 days, 0.5 credited", "LEAV-084", rcStateLeave("Punjab", "25", "0.5"), workforce.RuleFailed, 2, "≥ 1", ""},
		{"HR 40 days, 1 credited", "LEAV-084", rcStateLeave("Haryana", "40", "1"), workforce.RuleFailed, 2, "≥ 2", ""},
		{"PB 19 days, blank: nothing owed", "LEAV-084", rcStateLeave("Punjab", "19", ""), workforce.RulePassed, 0, "", ""},
		{"PB 25 days, blank is flagged", "LEAV-084", rcStateLeave("Punjab", "25", ""), workforce.RuleFailed, 2, "≥ 1", "Earned leave not supplied; expected ≥ 1 for 25 days worked"},
		// Per-year states compare pro rata (Delhi s.22: 15 a year → 1.25 a month).
		{"DL 1.25 credited", "LEAV-084", rcStateLeave("Delhi", "25", "1.25"), workforce.RulePassed, 0, "", ""},
		{"DL 1 credited", "LEAV-084", rcStateLeave("Delhi", "25", "1"), workforce.RuleFailed, 2, "≥ 1.25", ""},
		// Tripura s.11: 15 privilege days a year (was the 5-per-4-months proviso, not checked).
		{"TR 1 credited", "LEAV-084", rcStateLeave("Tripura", "25", "1"), workforce.RuleFailed, 2, "≥ 1.25", ""},
		// Act text not found: no rule finding from the accrual checks.
		{"Ladakh: no accrual finding, not checked", "LEAV-084", rcStateLeave("Ladakh", "25", "0"), workforce.RuleNotChecked, 0, "", ""},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			f := rcRBase()
			c.mut(f)
			rep := f.run(t)
			o := rcRuleOutcome(rep, c.rule)
			fs := rcFindings(rep, c.rule)
			if o.Status != c.status || len(fs) != c.n {
				t.Fatalf("%s: status %s (want %s), %d findings (want %d): %+v", c.rule, o.Status, c.status, len(fs), c.n, fs)
			}
			if c.status == workforce.RuleNotChecked && !strings.Contains(strings.Join(o.Unchecked, " ")+o.Reason, "no earned-leave rate configured") {
				t.Errorf("not-checked reason %q %v", o.Reason, o.Unchecked)
			}
			if c.n == 0 {
				return
			}
			if !strings.HasPrefix(fs[0].Expected, c.exp) {
				t.Errorf("expected %q, want prefix %q", fs[0].Expected, c.exp)
			}
			if !strings.Contains(fs[0].Message+" "+fs[0].Expected, c.msg) {
				t.Errorf("message %q / expected %q lacks %q", fs[0].Message, fs[0].Expected, c.msg)
			}
			if fs[0].Blocking {
				t.Error("leave accrual findings must stay advisory")
			}
		})
	}
}

func TestLeaveActsFactoryUnaffected(t *testing.T) {
	f := rcRBase()
	rcToFactory(f)
	for i := range f.months {
		f.m(i).LeaveEarned = ""
	}
	rep := f.run(t)
	for _, id := range []string{"LEAV-084", "STAT-106", "STAT-107"} {
		if fs := rcFindings(rep, id); len(fs) != 0 {
			t.Errorf("factory: %s raised %+v", id, fs)
		}
	}
}

func TestLeaveActsTable(t *testing.T) {
	ka := ruleLeaveFor("Karnataka")
	if ka == nil || ka.CarryForwardMax == nil || *ka.CarryForwardMax != 30 || ka.DaysPerLeaveDay != "20" || ka.Basis != "per_days_worked" || !ka.ActVerified {
		t.Errorf("KA %+v", ka)
	}
	dl := ruleLeaveFor("Delhi")
	if dl == nil || dl.SickOrCasual == nil || *dl.SickOrCasual != 12 || dl.SickLeave != nil || dl.CasualLeave != nil {
		t.Errorf("Delhi must hold 12 days combined sick-or-casual leave: %+v", dl)
	}
	rj := ruleLeaveFor("Rajasthan")
	if rj == nil || rj.DaysPerLeaveDay != "12" || rj.EligibilityDays == nil || *rj.EligibilityDays != 240 {
		t.Errorf("RJ %+v", rj)
	}
	mn := ruleLeaveFor("Manipur")
	if mn == nil || mn.CarryForwardMax == nil || *mn.CarryForwardMax != 0 {
		t.Errorf("Manipur: no accumulation under s.19: %+v", mn)
	}
	jh := ruleLeaveFor("Jharkhand")
	if jh == nil || jh.ActVerified || jh.EarnedLeave == nil || *jh.EarnedLeave != 18 {
		t.Errorf("Jharkhand: Act text not found, owner value kept and marked not verified: %+v", jh)
	}
	if !strings.Contains(jh.Provenance.Note, "not verified") {
		t.Errorf("Jharkhand provenance note %q", jh.Provenance.Note)
	}
	for _, s := range ruleLeave.States {
		if s.ActVerified && (s.Provenance.Status != "corroborated_secondary" || !strings.Contains(s.Provenance.Source, "http")) {
			t.Errorf("%s: verified row without an Act source URL: %+v", s.State, s.Provenance)
		}
	}
}
