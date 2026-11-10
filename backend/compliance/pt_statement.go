package compliance

import (
	"fmt"
	"strings"
	"time"

	"interim-registers/workforce"
)

// Professional tax outside the researched states.
//
// Only Karnataka and Maharashtra have a researched PT rule with sourced
// slabs (dueRules pt_karnataka / pt_maharashtra, params pt.slabs). For the
// other states the owner's returns pack lists PT remittance/return items
// (Calendar_2026 "Monthly PT Remittance/Return" rows and the Universe_Statutory
// rows with a schedule). PTStatementFor tells a generator which wage months a
// PT deduction statement for such an item covers, read only from the pack
// row the item was computed from. No slab, form or due-date text is added.

// PTSpecificStates have their own researched PT statement generator.
var PTSpecificStates = map[string]bool{"Karnataka": true, "Maharashtra": true}

// PTStatementBasis is the reading of one returns-calendar item for a PT
// deduction statement.
type PTStatementBasis struct {
	State  string
	Months []string // wage months covered, YYYY-MM, oldest first
	// Cycle: "monthly", "quarterly" or "half-yearly", as read from the pack row.
	Cycle string
	// Source is the pack row the item came from; Reading explains how the
	// wage months were derived from it (an engineering reading where the
	// row states only a due date).
	Source  workforce.Provenance
	Reading string
	// Assumed is true when the wage months are an engineering reading of a
	// due-month item (the pack row gives no wage period).
	Assumed bool
}

// The calendar activity that is an employee-deduction PT remittance/return.
// Annual returns, PTEC (the employer's own enrolment tax), "Payment Of
// Employer Tax" and rows whose frequency the activity text does not state
// are not deduction statements and are not offered.
const ptMonthlyActivity = "Monthly PT Remittance/Return"

// PTStatementFor resolves a PT item of a state without a researched PT rule
// to the wage months a deduction statement covers. ok=false when the item
// is not such an obligation (another Act, a researched state, an annual or
// employer-tax row, or a period the pack marks as not levied).
func PTStatementFor(item workforce.ReturnDue) (PTStatementBasis, bool) {
	if item.ActCode != "pt" || PTSpecificStates[item.State] || item.State == "" {
		return PTStatementBasis{}, false
	}
	var b PTStatementBasis
	var ok bool
	switch item.Origin {
	case "owner_calendar":
		b, ok = ptCalendarBasis(item)
	case "owner_pack_rule":
		b, ok = ptPackBasis(item)
	}
	if !ok || len(b.Months) == 0 {
		return PTStatementBasis{}, false
	}
	if _, _, none := PTNotLevied(item.State, b.Months[len(b.Months)-1]); none {
		return PTStatementBasis{}, false
	}
	return b, true
}

func ptCalendarBasis(item workforce.ReturnDue) (PTStatementBasis, bool) {
	for _, c := range pack.Calendar {
		if c.Family != "PT" || c.State != item.State || c.Activity != ptMonthlyActivity || len(c.DueDate) < 7 {
			continue
		}
		if ReturnID(fmt.Sprintf("cal:%d", c.Row), item.LocationID, c.DueDate[:7]) != item.ID {
			continue
		}
		t, err := time.Parse("2006-01", c.DueDate[:7])
		if err != nil {
			return PTStatementBasis{}, false
		}
		wm := t.AddDate(0, -1, 0).Format("2006-01")
		return PTStatementBasis{State: item.State, Months: []string{wm}, Cycle: "monthly", Source: calProv(c), Assumed: true,
			Reading: fmt.Sprintf("The owner's calendar row %d gives only a due date (%s) for a monthly PT remittance/return, not the wage month. Records reads it as the wages of the month before the due month (%s); check this against the state's rule before filing.", c.Row, c.DueDate, periodLabel(wm))}, true
	}
	return PTStatementBasis{}, false
}

func ptPackBasis(item workforce.ReturnDue) (PTStatementBasis, bool) {
	for _, r := range pack.Statutory {
		if r.Jurisdiction != item.State || packActCode(r.Act) != "pt" || r.PortalOnly {
			continue
		}
		for si, s := range r.Schedules {
			if ReturnID(fmt.Sprintf("pack:%s#%d", r.ID, si), item.LocationID, item.Period) != item.ID {
				continue
			}
			n, cycle := 0, ""
			freq := strings.ToLower(r.Frequency)
			switch {
			case s.monthly:
				n, cycle = 1, "monthly"
			case strings.HasPrefix(freq, "half-yearly") || strings.HasPrefix(freq, "half yearly"):
				n, cycle = 6, "half-yearly"
			case strings.HasPrefix(freq, "quarterly"):
				n, cycle = 3, "quarterly"
			default:
				return PTStatementBasis{}, false // annual or unstated: not a deduction statement
			}
			t, err := time.Parse("2006-01", item.Period)
			if err != nil {
				return PTStatementBasis{}, false
			}
			var months []string
			for i := n - 1; i >= 0; i-- {
				months = append(months, t.AddDate(0, -i, 0).Format("2006-01"))
			}
			reading := fmt.Sprintf("Owner pack %s (%s, period %q): the statement covers the wage month %s.", r.ID, r.Frequency, r.Period, periodLabel(item.Period))
			if n > 1 {
				reading = fmt.Sprintf("Owner pack %s (%s, period %q; %s): the statement covers the %d wage months %s to %s ending with the item's period.", r.ID, r.Frequency, r.Period, s.Label, n, periodLabel(months[0]), periodLabel(months[n-1]))
			}
			return PTStatementBasis{State: item.State, Months: months, Cycle: cycle, Source: packRowProv(r, &s), Reading: reading}, true
		}
	}
	return PTStatementBasis{}, false
}

// PTNotLevied reports, from the repo's rule data only, that a state levies no
// professional tax for a wage month (YYYY-MM): the researched "not
// applicable" entry (Haryana) or a pack row recording the Act as repealed
// from a date on or before the month's first day (Odisha from 2026-04-01).
func PTNotLevied(state, period string) (string, workforce.Provenance, bool) {
	for _, u := range unsupportedRules {
		if u.states[state] && u.obligation == "Professional tax" && strings.HasPrefix(u.reason, "Not applicable") {
			return u.reason, workforce.Provenance{Source: "Records researched rules (compliance/returns.go)", Status: "corroborated_secondary", Note: u.reason}, true
		}
	}
	first, _, _, ok := periodBounds(period)
	if !ok {
		return "", workforce.Provenance{}, false
	}
	for _, r := range pack.Statutory {
		if r.Jurisdiction == state && packActCode(r.Act) == "pt" && r.LegalEffect == "repealed" && r.ApplicableFrom != "" && r.ApplicableFrom <= first {
			return fmt.Sprintf("%s: %s (owner pack %s, %s).", r.Return, r.NoScheduleReason, r.ID, r.Status), packRowProv(r, nil), true
		}
	}
	return "", workforce.Provenance{}, false
}

func periodLabel(p string) string {
	t, err := time.Parse("2006-01", p)
	if err != nil {
		return p
	}
	return t.Format("January 2006")
}
