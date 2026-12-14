package statutory

import (
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// cell resolves a column binding for one data row.
func (r *resolver) cellRaw(b string, rc rowCtx) (string, int) {
	switch {
	case b == "":
		return "", resBlank
	case isSignBinding(b), b == blankByDesign:
		return "", resBlank
	case strings.HasPrefix(b, "op."):
		return r.op(b, rc) // safe calculations (ops.go)
	case b == "calc.serial":
		return strconv.Itoa(rc.serial), resOK
	case b == "calc.period_from", b == "calc.period_to", b == "calc.period_from_to", b == "calc.count_men", b == "calc.count_women":
		return r.header(b)
	case b == "calc.allowances":
		if rc.month == nil {
			return "", resOK
		}
		var vals []string
		for _, k := range allowanceKeys {
			if v := rc.month.Earnings[k]; v != "" {
				vals = append(vals, v)
			}
		}
		if len(vals) == 0 {
			return "", resOK
		}
		v, _ := sumDecimals(vals)
		return v, resOK
	case b == "calc.home_state_district":
		if rc.emp == nil {
			return "", resOK
		}
		return allOf(" / ", rc.emp.HomeState, rc.emp.HomeDistrict), resOK
	case b == "calc.displacement_paid", b == "calc.journey_paid":
		// "Y" only when the payment date is recorded; an unrecorded payment
		// stays blank (a missing fact), never "N".
		if rc.emp == nil {
			return "", resOK
		}
		d := rc.emp.DisplacementPaidDate
		if b == "calc.journey_paid" {
			d = rc.emp.JourneyPaidDate
		}
		if d == "" {
			return "", resOK
		}
		return "Y", resOK
	case b == "calc.year_days_worked", b == "calc.year_salary_wage", b == "calc.cal_year_days_worked":
		return r.yearTotal(b, rc), resOK
	case b == "calc.leave_wages_paid_in", b == "calc.leave_wages_paid", b == "calc.leave_in_lieu":
		return r.leavePayment(b, rc)
	case dayRowBinding(b):
		return r.dayCell(b, rc)
	case attTimeRe.MatchString(b):
		sm := attTimeRe.FindStringSubmatch(b)
		n, _ := strconv.Atoi(sm[2])
		if n > r.days || !r.employedOn(rc.emp, n) {
			return "", resBlank
		}
		in, out, timed := "", "", false
		if rc.month != nil && n <= len(rc.month.InOut) {
			in, out, timed = strings.Cut(rc.month.InOut[n-1], "-")
			in, out = strings.TrimSpace(in), strings.TrimSpace(out)
		}
		// A day that is not plain present (weekly off, holiday, absence,
		// leave, half day) shows its mark in the In cell, as a muster roll
		// does, with the time when one was recorded (a half day worked).
		if rc.month != nil && n <= len(rc.month.Attendance) {
			if mark := rc.month.Attendance[n-1]; mark != "" && mark != "P" {
				if sm[1] == "in" {
					if timed && in != "" {
						return mark + " " + in, resOK
					}
					return mark, resOK
				}
				if timed {
					return out, resOK
				}
				return "", resBlank // not at work that day: no time out to record
			}
		}
		if !timed {
			return "", resOK
		}
		if sm[1] == "in" {
			return in, resOK
		}
		return out, resOK
	case strings.HasPrefix(b, "rate."):
		if rc.month == nil {
			return "", resOK
		}
		return rc.month.Rates[strings.TrimPrefix(b, "rate.")], resOK
	case strings.HasPrefix(b, "bonus."):
		if rc.month == nil || rc.month.Bonus == nil {
			return "", resOK
		}
		if v, ok := jsonField(rc.month.Bonus, strings.TrimPrefix(b, "bonus.")); ok {
			return v, resOK
		}
	case strings.HasPrefix(b, "leave.") && strings.Count(b, ".") == 2:
		if rc.month == nil {
			return "", resOK
		}
		p := strings.Split(b, ".")
		if v, ok := leaveTaken(rc.month, p[1], p[2]); ok {
			return v, resOK
		}
		return leaveAccount(rc.month, p[1], p[2]), resOK
	case b == "calc.age":
		return r.age(rc), resOK
	case b == "calc.service_period":
		if rc.emp == nil {
			return "", resOK
		}
		return servicePeriod(rc.emp.DOJ, rc.emp.DOL), resOK
	case b == "emp.skill_category":
		if rc.emp == nil {
			return "", resOK
		}
		return skillLabel(rc.emp.SkillCategory), resOK
	case b == "calc.age_sex":
		if rc.emp == nil {
			return "", resOK
		}
		return allOf(" / ", r.age(rc), rc.emp.Gender), resOK
	case b == "calc.name_address":
		if rc.emp == nil {
			return "", resOK
		}
		return allOf(", ", rc.emp.Name, rc.emp.Address), resOK
	case b == "calc.period_wages":
		if rc.month == nil {
			return "", resOK
		}
		return allOf(": ", r.periodTxt, rc.month.Gross), resOK
	case b == "calc.ot_hours_wages":
		if rc.month == nil || rc.month.OTHours == "" {
			return "", resOK
		}
		return allOf(" / ", rc.month.OTHours+" h", rc.month.Earnings["ot_wages"]), resOK
	case b == "acc.shift_dept_occupation":
		if rc.acc == nil || rc.emp == nil {
			return "", resOK
		}
		// department and occupation are required; the shift is printed when supplied
		v := allOf(", ", rc.emp.Department, rc.emp.Designation)
		if v != "" && rc.acc.Shift != "" {
			v = rc.acc.Shift + ", " + v
		}
		return v, resOK
	case strings.HasPrefix(b, "acc."):
		if rc.acc == nil {
			return "", resOK
		}
		if v, ok := jsonField(rc.acc, strings.TrimPrefix(b, "acc.")); ok {
			return v, resOK
		}
	case strings.HasPrefix(b, "mat."):
		if rc.month == nil || rc.month.Maternity == nil {
			// no maternity case for this row (register of women employees):
			// nothing to record, not a missing fact
			return "", resBlank
		}
		f := strings.TrimPrefix(b, "mat.")
		if c, ok := matComposite[f]; ok {
			d, _ := jsonField(rc.month.Maternity, c[0])
			a, _ := jsonField(rc.month.Maternity, c[1])
			if c[2] == "" {
				return allOf(" / ", d, a), resOK
			}
			p, _ := jsonField(rc.month.Maternity, c[2])
			return allOf(" / ", d, a, p), resOK
		}
		if v, ok := jsonField(rc.month.Maternity, f); ok {
			return v, resOK
		}
	case b == "calc.period":
		return r.periodTxt, resOK
	case b == "calc.basic_da":
		// basic + DA, exact. If either part is not supplied the cell stays
		// blank (a missing fact) instead of silently summing one part.
		if rc.month == nil {
			return "", resOK
		}
		basic, da := rc.month.Earnings["basic"], rc.month.Earnings["da"]
		if basic == "" || da == "" {
			return "", resOK
		}
		v, ok := sumDecimals([]string{basic, da})
		if !ok {
			return "", resOK
		}
		return v, resOK
	case b == "calc.total_earnings" || b == "calc.total_deductions":
		if rc.month == nil {
			return "", resOK
		}
		mp := rc.month.Earnings
		if b == "calc.total_deductions" {
			mp = rc.month.Deductions
		}
		var vals []string
		for _, v := range mp {
			if v != "" {
				vals = append(vals, v)
			}
		}
		if len(vals) == 0 {
			return "", resOK
		}
		s, ok := sumDecimals(vals)
		if !ok {
			return "", resOK
		}
		return s, resOK
	case strings.HasPrefix(b, "emp."):
		if rc.emp == nil {
			return "", resOK
		}
		if v, ok := jsonField(rc.emp, strings.TrimPrefix(b, "emp.")); ok {
			return v, resOK
		}
	case strings.HasPrefix(b, "month."):
		if rc.month == nil {
			return "", resOK
		}
		if v, ok := jsonField(rc.month, strings.TrimPrefix(b, "month.")); ok {
			return v, resOK
		}
	case strings.HasPrefix(b, "earn."):
		if rc.month == nil {
			return "", resOK
		}
		return rc.month.Earnings[strings.TrimPrefix(b, "earn.")], resOK
	case strings.HasPrefix(b, "deduct."):
		if rc.month == nil {
			return "", resOK
		}
		return rc.month.Deductions[strings.TrimPrefix(b, "deduct.")], resOK
	case strings.HasPrefix(b, "leave."):
		if rc.month == nil {
			return "", resOK
		}
		return rc.month.LeaveDays[strings.TrimPrefix(b, "leave.")], resOK
	case attDayRe.MatchString(b):
		n, _ := strconv.Atoi(attDayRe.FindStringSubmatch(b)[1])
		if n > r.days || !r.employedOn(rc.emp, n) {
			return "", resBlank
		}
		if rc.month == nil || n > len(rc.month.Attendance) {
			return "", resOK
		}
		return rc.month.Attendance[n-1], resOK
	case strings.HasPrefix(b, "event."):
		parts := strings.SplitN(b, ".", 3)
		if len(parts) == 3 {
			if rc.event == nil {
				// A wage register row (one per employee) prints the month's
				// events of the kind together.
				return r.eventSummary(parts[1], parts[2], rc), resOK
			}
			switch parts[2] {
			case "type":
				return rc.eventType, resOK
			case "date_amount":
				return allOf(" / ", rc.event.Date, rc.event.Amount), resOK
			case "particulars_date":
				if allOf("", rc.event.Particulars, rc.event.Date) == "" {
					return "", resOK
				}
				return rc.event.Particulars + " (" + rc.event.Date + ")", resOK
			}
			if v, ok := jsonField(rc.event, parts[2]); ok {
				return v, resOK
			}
		}
	case strings.HasPrefix(b, "loc.") || strings.HasPrefix(b, "org."):
		return r.header(b)
	}
	return "", resUnknown
}

// knownColumnBinding reports whether b is in the contract's binding
// vocabulary (independent of any row's data).
func (r *resolver) knownColumnBinding(b string) bool {
	switch {
	case b == "calc.serial", b == "calc.period", b == "calc.total_earnings", b == "calc.total_deductions", b == "calc.basic_da",
		b == "calc.age", b == "calc.age_sex", b == "calc.name_address", b == "calc.period_from", b == "calc.period_to",
		b == "calc.period_wages", b == "calc.ot_hours_wages", b == "calc.count_men", b == "calc.count_women",
		b == "acc.shift_dept_occupation", b == "calc.period_from_to", b == "calc.allowances", b == "calc.home_state_district",
		b == "calc.displacement_paid", b == "calc.journey_paid", b == "calc.year_days_worked", b == "calc.year_salary_wage",
		b == "calc.cal_year_days_worked", b == "calc.leave_wages_paid_in", b == "calc.leave_wages_paid", b == "calc.leave_in_lieu",
		b == "calc.service_period":
		return true
	case isSignBinding(b), attDayRe.MatchString(b), attTimeRe.MatchString(b), b == blankByDesign, dayRowBinding(b):
		return true
	case strings.HasPrefix(b, "op."):
		return knownOp(b)
	case strings.HasPrefix(b, "rate."):
		return rateKeys[strings.TrimPrefix(b, "rate.")]
	case strings.HasPrefix(b, "bonus."):
		_, ok := jsonField(workforce.BonusCase{}, strings.TrimPrefix(b, "bonus."))
		return ok
	case strings.HasPrefix(b, "leave.") && strings.Count(b, ".") == 2:
		p := strings.Split(b, ".")
		return p[1] != "" && (p[2] == "opening" || p[2] == "earned" || p[2] == "closing" || p[2] == "availed" || p[2] == "dates" || p[2] == "from" || p[2] == "to")
	case strings.HasPrefix(b, "acc."):
		_, ok := jsonField(workforce.Accident{}, strings.TrimPrefix(b, "acc."))
		return ok
	case strings.HasPrefix(b, "mat."):
		f := strings.TrimPrefix(b, "mat.")
		if _, ok := matComposite[f]; ok {
			return true
		}
		_, ok := jsonField(workforce.MaternityCase{}, f)
		return ok
	case strings.HasPrefix(b, "emp."):
		_, ok := jsonField(workforce.Employee{}, strings.TrimPrefix(b, "emp."))
		return ok
	case strings.HasPrefix(b, "month."):
		_, ok := jsonField(workforce.MonthRecord{}, strings.TrimPrefix(b, "month."))
		return ok
	case strings.HasPrefix(b, "earn."), strings.HasPrefix(b, "deduct."), strings.HasPrefix(b, "leave."):
		_, k, _ := strings.Cut(b, ".")
		return k != ""
	case strings.HasPrefix(b, "event."):
		p := strings.SplitN(b, ".", 3)
		if len(p) != 3 || (p[1] != "fines" && p[1] != "damages" && p[1] != "advances" && p[1] != "recoveries") {
			return false
		}
		if p[2] == "date_amount" || p[2] == "particulars_date" || p[2] == "type" {
			return true
		}
		_, ok := jsonField(workforce.Event{}, p[2])
		return ok
	case strings.HasPrefix(b, "loc."), strings.HasPrefix(b, "org."):
		_, st := r.header(b)
		return st != resUnknown
	}
	return false
}
