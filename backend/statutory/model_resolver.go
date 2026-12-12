package statutory

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

// resolution outcome for one binding
const (
	resOK      = iota // value (possibly "") is the answer; "" is a missing fact
	resBlank          // intentionally blank (signature, day outside month/employment)
	resUnknown        // binding not understood
)

type resolver struct {
	req       workforce.RenderRequest
	periodTxt string
	year      int
	month     time.Month
	days      int
}

func newResolver(req workforce.RenderRequest) (*resolver, error) {
	// A blank format preview (GET /library/{id}/preview.pdf) has no wage
	// period: the period lines print blank instead of blocking the render.
	if strings.TrimSpace(req.Period) == "" && len(req.Employees) == 0 && len(req.Months) == 0 {
		return &resolver{req: req, days: 31}, nil
	}
	m := periodRe.FindStringSubmatch(req.Period)
	if m == nil {
		return nil, fmt.Errorf("INVALID_PERIOD: period %q must be YYYY-MM", req.Period)
	}
	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	first := time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, time.UTC)
	return &resolver{req: req, periodTxt: first.Format("January 2006"), year: y, month: time.Month(mo), days: first.AddDate(0, 1, -1).Day()}, nil
}

// header resolves a header-block binding (loc.*, org.*, calc.period*).
func (r *resolver) headerRaw(b string) (string, int) {
	loc, org := r.req.Location, r.req.Org
	switch {
	case b == "calc.period":
		return r.periodTxt, resOK
	case b == "calc.period_from" && r.year == 0, b == "calc.period_to" && r.year == 0, b == "calc.period_from_to" && r.year == 0:
		return "", resBlank
	case b == "calc.period_year" && r.year == 0:
		return "", resBlank
	case b == "calc.period_year":
		return strconv.Itoa(r.year), resOK
	case b == "calc.period_from":
		return fmt.Sprintf("01-%02d-%04d", int(r.month), r.year), resOK
	case b == "calc.period_to":
		return fmt.Sprintf("%02d-%02d-%04d", r.days, int(r.month), r.year), resOK
	case b == "calc.period_from_to":
		return fmt.Sprintf("01-%02d-%04d to %02d-%02d-%04d", int(r.month), r.year, r.days, int(r.month), r.year), resOK
	case b == "calc.count_men":
		return r.countGender("M"), resOK
	case b == "calc.count_women":
		return r.countGender("F"), resOK
	case b == "loc.name_address":
		return joinNonEmpty(", ", loc.Name, loc.Address), resOK
	case b == "loc.establishment":
		// "Name of the establishment": the employer's name (the client's
		// legal name for a consultant, employerOrg in platform), with the
		// place when it is a separate site label.
		return establishmentName(org.Name, loc.Name), resOK
	case b == "loc.establishment_address":
		return joinNonEmpty(", ", establishmentName(org.Name, loc.Name), loc.Address), resOK
	case strings.HasPrefix(b, "loc.registrations."):
		return loc.Registrations[strings.TrimPrefix(b, "loc.registrations.")], resOK
	case strings.HasPrefix(b, "loc."):
		if v, ok := jsonField(loc, strings.TrimPrefix(b, "loc.")); ok {
			return v, resOK
		}
	case strings.HasPrefix(b, "org."):
		if v, ok := jsonField(org, strings.TrimPrefix(b, "org.")); ok {
			return v, resOK
		}
	}
	return "", resUnknown
}

// countGender counts the employees of the request (those with a month record
// when months are present) whose gender is g. It is blank when any
// employee's gender is not supplied, so a partial count is never printed.
func (r *resolver) countGender(g string) string {
	return countGender(r.req.Employees, r.req.Months, g)
}

func countGender(emps []workforce.Employee, months []workforce.MonthRecord, g string) string {
	withMonth := map[string]bool{}
	for _, m := range months {
		withMonth[m.EmployeeCode] = true
	}
	n, any := 0, false
	for _, e := range emps {
		if len(months) > 0 && !withMonth[e.Code] {
			continue
		}
		any = true
		if e.Gender == "" {
			return ""
		}
		if e.Gender == g {
			n++
		}
	}
	if !any {
		return ""
	}
	return strconv.Itoa(n)
}

// allOf joins parts with sep, or returns "" when any part is blank: a
// composite cell is printed only when every fact in it was supplied.
func allOf(sep string, parts ...string) string {
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			return ""
		}
	}
	return strings.Join(parts, sep)
}

// ageOn is the age in completed years on date at (YYYY-MM-DD dob).
func ageOn(dob string, at time.Time) string {
	t, err := time.Parse("2006-01-02", dob)
	if err != nil || t.After(at) {
		return ""
	}
	y := at.Year() - t.Year()
	if at.Month() < t.Month() || (at.Month() == t.Month() && at.Day() < t.Day()) {
		y--
	}
	return strconv.Itoa(y)
}

// age is the employee's age on the accident date (accident rows) or on the
// last day of the period.
func (r *resolver) age(rc rowCtx) string {
	if rc.emp == nil {
		return ""
	}
	at := time.Date(r.year, r.month, r.days, 0, 0, 0, 0, time.UTC)
	if rc.acc != nil {
		if t, err := time.Parse("2006-01-02", rc.acc.Date); err == nil {
			at = t
		}
	}
	return ageOn(rc.emp.DOB, at)
}

var matComposite = map[string][3]string{
	"advance":    {"advance_date", "advance_amount", ""},
	"subsequent": {"subsequent_date", "subsequent_amount", ""},
	"bonus":      {"bonus_date", "bonus_amount", ""},
	"leave_s9":   {"leave_s9_date", "leave_s9_amount", ""},
	"leave_s10":  {"leave_s10_date", "leave_s10_amount", "leave_s10_period"},
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, sep)
}

// employedOn reports whether day n of the period lies within DOJ..DOL (an
// unparsable or absent date does not exclude the day).
func (r *resolver) employedOn(e *workforce.Employee, n int) bool {
	if e == nil {
		return true
	}
	day := time.Date(r.year, r.month, n, 0, 0, 0, 0, time.UTC)
	if t, err := time.Parse("2006-01-02", e.DOJ); err == nil && day.Before(t) {
		return false
	}
	if t, err := time.Parse("2006-01-02", e.DOL); err == nil && day.After(t) {
		return false
	}
	return true
}

// sumDecimals adds exact decimal strings without rounding; the result has
// the largest scale among the inputs.
func sumDecimals(vals []string) (string, bool) {
	scale := 0
	for _, v := range vals {
		if !isNumeric(v) {
			return "", false
		}
		if i := strings.IndexByte(v, '.'); i >= 0 && len(v)-i-1 > scale {
			scale = len(v) - i - 1
		}
	}
	total := new(big.Int)
	for _, v := range vals {
		neg := strings.HasPrefix(v, "-")
		v = strings.TrimPrefix(v, "-")
		ip, fp, _ := strings.Cut(v, ".")
		n, ok := new(big.Int).SetString(ip+fp+strings.Repeat("0", scale-len(fp)), 10)
		if !ok {
			return "", false
		}
		if neg {
			n.Neg(n)
		}
		total.Add(total, n)
	}
	neg := total.Sign() < 0
	s := new(big.Int).Abs(total).String()
	if scale > 0 {
		for len(s) <= scale {
			s = "0" + s
		}
		s = s[:len(s)-scale] + "." + s[len(s)-scale:]
	}
	if neg {
		s = "-" + s
	}
	return s, true
}

func isZero(s string) bool {
	if !isNumeric(s) {
		return false
	}
	return strings.Trim(strings.TrimPrefix(s, "-"), "0.") == ""
}
