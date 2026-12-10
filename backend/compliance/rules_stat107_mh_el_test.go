package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// rcMHLeave makes the base fixture a Maharashtra shop where every employee
// worked dw days in the month and was credited earned leave (blank = not
// supplied). Owner instruction 10 Dec 2026: Maharashtra earned leave is
// 1 day per 20 days worked, like STAT-106 for Karnataka.
func rcMHLeave(dw, earned string) func(*rfx) {
	return func(f *rfx) {
		f.l().State = "Maharashtra"
		for i := range f.months {
			m := f.m(i)
			m.DaysWorked = dw
			m.LeaveEarned = earned
			if earned != "" {
				m.LeaveOpening, m.LeaveClosing = "10", ""
			}
		}
	}
}

func rcStat107Findings(rep workforce.ValidationReport) []workforce.Finding {
	var out []workforce.Finding
	for _, x := range rep.Findings {
		if x.RuleID == "STAT-107" {
			out = append(out, x)
		}
	}
	return out
}

func TestSTAT107PerTwentyDaysWorked(t *testing.T) {
	cases := []struct {
		name       string
		mut        func(*rfx)
		wantStatus string
		wantFind   int
		wantExp    string
		wantMsg    string // substring of the message of the first finding
	}{
		{"19 days worked earns nothing, blank is fine", rcMHLeave("19", ""), workforce.RulePassed, 0, "", ""},
		{"20 days worked needs 1, 1 credited", rcMHLeave("20", "1"), workforce.RulePassed, 0, "", ""},
		{"25 days worked needs 1, 1 credited", rcMHLeave("25", "1"), workforce.RulePassed, 0, "", ""},
		{"25 days worked, 0.5 credited fails", rcMHLeave("25", "0.5"), workforce.RuleFailed, 2, "≥ 1", ""},
		{"40 days worked needs 2, 2 credited", rcMHLeave("40", "2"), workforce.RulePassed, 0, "", ""},
		{"40 days worked, 1 credited fails", rcMHLeave("40", "1"), workforce.RuleFailed, 2, "≥ 2", ""},
		{"leave earned blank with days worked is flagged", rcMHLeave("25", ""), workforce.RuleFailed, 2, "≥ 1", "Earned leave not supplied; expected ≥ 1 for 25 days worked"},
		{"the old 1.75 a month figure still passes at 25 days", rcMHLeave("25", "1.75"), workforce.RulePassed, 0, "", ""},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			f := rcRBase()
			c.mut(f)
			rep := f.run(t)
			o := rcRuleOutcome(rep, "STAT-107")
			fs := rcStat107Findings(rep)
			if o.Status != c.wantStatus || len(fs) != c.wantFind {
				t.Fatalf("status %s (want %s), %d findings (want %d): %+v", o.Status, c.wantStatus, len(fs), c.wantFind, fs)
			}
			if c.wantFind == 0 {
				return
			}
			if fs[0].Expected != c.wantExp {
				t.Errorf("expected %q, got %q", c.wantExp, fs[0].Expected)
			}
			if !strings.Contains(fs[0].Message, c.wantMsg) {
				t.Errorf("message %q lacks %q", fs[0].Message, c.wantMsg)
			}
			if fs[0].Blocking {
				t.Errorf("STAT-107 must stay advisory, finding is blocking")
			}
		})
	}
}

func TestSTAT107MissingDaysWorkedStillSkips(t *testing.T) {
	f := rcRBase()
	rcMHLeave("", "")(f)
	rep := f.run(t)
	if fs := rcStat107Findings(rep); len(fs) != 0 {
		t.Fatalf("no days worked and no leave must be skipped, got %+v", fs)
	}
}

func TestSTAT107OtherLocationsUnaffected(t *testing.T) {
	// Karnataka shop with leave earned blank: the Maharashtra rule does not apply.
	f := rcRBase()
	for i := range f.months {
		f.m(i).LeaveEarned = ""
	}
	rep := f.run(t)
	if fs := rcStat107Findings(rep); len(fs) != 0 {
		t.Errorf("Karnataka shop: STAT-107 raised %+v", fs)
	}
	if o := rcRuleOutcome(rep, "STAT-107"); o.Status != workforce.RuleNotApplicable {
		t.Errorf("Karnataka shop: STAT-107 status %s, want not applicable", o.Status)
	}
	// Maharashtra factory with leave earned blank: shop/commercial only.
	f = rcRBase()
	rcToFactory(f)
	for i := range f.months {
		f.m(i).LeaveEarned = ""
	}
	rep = f.run(t)
	if fs := rcStat107Findings(rep); len(fs) != 0 {
		t.Errorf("Maharashtra factory: STAT-107 raised %+v", fs)
	}
	if o := rcRuleOutcome(rep, "STAT-107"); o.Status != workforce.RuleNotApplicable {
		t.Errorf("Maharashtra factory: STAT-107 status %s, want not applicable", o.Status)
	}
}

func TestSTAT107KarnatakaBlankLeaveStillSkips(t *testing.T) {
	// The missing-data advisory is Maharashtra-only: STAT-106 keeps skipping a blank leave_earned.
	f := rcRBase()
	for i := range f.months {
		f.m(i).LeaveEarned = ""
	}
	rep := f.run(t)
	for _, x := range rep.Findings {
		if x.RuleID == "STAT-106" {
			t.Fatalf("STAT-106 raised %+v for a blank leave_earned", x)
		}
	}
}

func TestSTAT107UsesPerDayParam(t *testing.T) {
	r := ruleByID["STAT-107"]
	if r == nil {
		t.Fatal("STAT-107 missing")
	}
	if len(r.Params) != 1 || r.Params[0] != "leave.mh_el_days_per_day" {
		t.Errorf("STAT-107 params %v, want [leave.mh_el_days_per_day]", r.Params)
	}
	if !strings.Contains(r.Owner["logic"], "1 day per 20") {
		t.Errorf("STAT-107 logic text %q does not state 1 day per 20 days worked", r.Owner["logic"])
	}
}
