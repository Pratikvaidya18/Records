package statutory

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

// allowanceKeys are the earnings summed by calc.allowances ("Allowances" in
// the Code on Wages wage register): allowances only, not basic, DA,
// overtime, bonus, arrears, incentives or other payments.
var allowanceKeys = []string{"hra", "conveyance", "special", "other_allowance", "washing_allowance", "medical_allowance"}

var rateKeys = map[string]bool{"basic": true, "da": true, "allowances": true}

// leaveAccount returns the opening / earned / closing balance of a leave
// type. Earned leave uses the month's leave_opening / leave_earned /
// leave_closing fields (falling back to the by-type maps).
func leaveAccount(m *workforce.MonthRecord, typ, field string) string {
	if typ == "EL" {
		v := map[string]string{"opening": m.LeaveOpening, "earned": m.LeaveEarned, "closing": m.LeaveClosing}[field]
		if v != "" {
			return v
		}
	}
	switch field {
	case "opening":
		return m.LeaveOpeningBy[typ]
	case "earned":
		return m.LeaveEarnedBy[typ]
	case "closing":
		return m.LeaveClosingBy[typ]
	}
	return ""
}

type eventGroup struct {
	typ string
	evs []workforce.Event
}

// monthEvents returns the month's events of a kind; "recoveries" is every
// fine, damage/loss deduction and advance (combined recovery registers).
func monthEvents(m *workforce.MonthRecord, kind string) []eventGroup {
	switch kind {
	case "fines":
		return []eventGroup{{"fine", m.Fines}}
	case "damages":
		return []eventGroup{{"damage", m.Damages}}
	case "advances":
		return []eventGroup{{"advance", m.Advances}}
	case "recoveries":
		return []eventGroup{{"fine", m.Fines}, {"damage", m.Damages}, {"advance", m.Advances}}
	}
	return nil
}

// eventSummary prints one employee row's events of a kind (a wage register
// with a fines or damages column): amounts are summed exactly, other fields
// are joined with "; ". It is blank when there is no event of the kind or
// when any event lacks the field, so a partial list is never printed.
func (r *resolver) eventSummary(kind, field string, rc rowCtx) string {
	if rc.month == nil {
		return ""
	}
	var vals []string
	for _, g := range monthEvents(rc.month, kind) {
		for i := range g.evs {
			v, _ := r.cell("event."+kind+"."+field, rowCtx{emp: rc.emp, month: rc.month, event: &g.evs[i], eventType: g.typ})
			if v == "" {
				return ""
			}
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		return ""
	}
	if field == "amount" {
		if s, ok := sumDecimals(vals); ok {
			return s
		}
		return ""
	}
	return strings.Join(vals, "; ")
}

// yearTotal sums a monthly fact over a year for the row's employee:
// calc.year_days_worked / calc.year_salary_wage over the Bonus Act
// accounting year (the row's BonusCase.AccountingYear "YYYY-YY", else the
// April-March year containing the period), calc.cal_year_days_worked over
// the calendar year of the period. Every month of the year in which the
// employee was employed (DOJ..DOL; all twelve when DOJ is not supplied) must
// have a month record at this location carrying the fact; otherwise the
// total is blank (reported missing), never a partial sum.
func (r *resolver) yearTotal(b string, rc rowCtx) string {
	code := rc.code()
	if code == "" {
		return ""
	}
	var start time.Time
	switch b {
	case "calc.cal_year_days_worked":
		start = time.Date(r.year, 1, 1, 0, 0, 0, 0, time.UTC)
	default:
		y := r.year
		if r.month < time.April {
			y--
		}
		if rc.month != nil && rc.month.Bonus != nil && rc.month.Bonus.AccountingYear != "" {
			ay, ok := parseAccountingYear(rc.month.Bonus.AccountingYear)
			if !ok {
				return ""
			}
			y = ay
		}
		start = time.Date(y, time.April, 1, 0, 0, 0, 0, time.UTC)
	}
	byPeriod := map[string]*workforce.MonthRecord{}
	for _, set := range [][]workforce.MonthRecord{r.req.History, r.req.Months} {
		for i := range set {
			m := &set[i]
			if m.EmployeeCode == code && (r.req.Location.ID == "" || m.LocationID == "" || m.LocationID == r.req.Location.ID) {
				byPeriod[m.Period] = m
			}
		}
	}
	var vals []string
	for i := 0; i < 12; i++ {
		first := start.AddDate(0, i, 0)
		last := first.AddDate(0, 1, -1)
		if rc.emp != nil {
			if t, err := time.Parse("2006-01-02", rc.emp.DOJ); err == nil && last.Before(t) {
				continue
			}
			if t, err := time.Parse("2006-01-02", rc.emp.DOL); err == nil && first.After(t) {
				continue
			}
		}
		m := byPeriod[first.Format("2006-01")]
		if m == nil {
			return ""
		}
		switch b {
		case "calc.year_salary_wage":
			basic, da := m.Earnings["basic"], m.Earnings["da"]
			if basic == "" || da == "" {
				return ""
			}
			vals = append(vals, basic, da)
		default:
			if m.DaysWorked == "" {
				return ""
			}
			vals = append(vals, m.DaysWorked)
		}
	}
	if len(vals) == 0 {
		return ""
	}
	v, ok := sumDecimals(vals)
	if !ok {
		return ""
	}
	return v
}

// parseAccountingYear reads "2024-25" (or "2024-2025") as the year starting
// 1 April 2024.
func parseAccountingYear(s string) (int, bool) {
	a, b, ok := strings.Cut(strings.TrimSpace(s), "-")
	if !ok || len(a) != 4 {
		return 0, false
	}
	y, err := strconv.Atoi(a)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(b)
	if err != nil {
		return 0, false
	}
	switch {
	case len(b) == 2 && n == (y+1)%100, len(b) == 4 && n == y+1:
		return y, true
	}
	return 0, false
}

// isMigrantRegister reports whether e is an Inter-State Migrant Workmen
// register with employee rows.
func isMigrantRegister(e workforce.FormatEntry) bool {
	if e.ActCode != "ismw" && !strings.Contains(strings.ToLower(e.Title), "migrant") {
		return false
	}
	for _, c := range e.Columns {
		if perEmployeeBinding(c.Binding) {
			return true
		}
	}
	return false
}

// establishmentName is the employer's name followed by the site label in
// brackets ("Acme Retail Pvt Ltd (Bengaluru HQ office)"); either alone when
// the other is blank or repeats it.
func establishmentName(employer, site string) string {
	employer, site = strings.TrimSpace(employer), strings.TrimSpace(site)
	switch {
	case employer == "":
		return site
	case site == "" || strings.EqualFold(site, employer) || strings.Contains(strings.ToLower(employer), strings.ToLower(site)):
		return employer
	case strings.Contains(strings.ToLower(site), strings.ToLower(coreName(employer))):
		return site // the site label already names the employer
	}
	return employer + " (" + site + ")"
}

// coreName drops a trailing bracketed note ("Acme Ltd (SYNTHETIC)" → "Acme Ltd").
func coreName(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, " ("); i > 0 && strings.HasSuffix(s, ")") {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// leavePayment fills the leave-with-wages register's payment columns:
//
//	calc.leave_wages_paid_in  the wage payment date of a month that pays
//	                          leave wages (earn.leave_wages)
//	calc.leave_wages_paid     "date / amount" of those leave wages
//	calc.leave_in_lieu        "date / amount" of leave encashment paid to a
//	                          worker discharged in the period
//
// A month without leave wages, or a worker not discharged in the period, is
// blank by design; a payment without its date is a missing fact.
func (r *resolver) leavePayment(b string, rc rowCtx) (string, int) {
	if rc.month == nil {
		return "", resOK
	}
	paid := func(k string) string {
		v := strings.TrimSpace(rc.month.Earnings[k])
		if v == "" || strings.Trim(v, "0.") == "" {
			return ""
		}
		return v
	}
	switch b {
	case "calc.leave_in_lieu":
		if rc.emp == nil || len(rc.emp.DOL) < 7 || rc.emp.DOL[:7] != fmt.Sprintf("%04d-%02d", r.year, int(r.month)) {
			return "", resBlank
		}
		a := paid("leave_encashment")
		if a == "" {
			return "", resBlank
		}
		return allOf(" / ", rc.month.PaymentDate, a), resOK
	}
	a := paid("leave_wages")
	if a == "" {
		return "", resBlank
	}
	if b == "calc.leave_wages_paid_in" {
		return rc.month.PaymentDate, resOK
	}
	return allOf(" / ", rc.month.PaymentDate, a), resOK
}
