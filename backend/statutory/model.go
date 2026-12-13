package statutory

import (
	"fmt"
	"math/big"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/library"
	"interim-registers/workforce"
)

// Row modes.
const (
	modeEmployee  = "employee"
	modeOvertime  = "overtime"
	modeBlank     = "blank"
	modeForm      = "form"          // no columns: one labelled form (card/slip) per employee
	modeEvent     = "event:"        // + fines | damages | advances
	modeAccident  = "accident"      // one row per Accident (acc.* columns)
	modeMatern    = "maternity"     // one row per month record carrying a MaternityCase (mat.* columns)
	modeCategory  = "category"      // one row per skill category (calc.count_men / calc.count_women columns)
	modeEstablish = "establishment" // establishment-level register (establishment.go): one row of establishment particulars
)

// blankByDesign mirrors library.BlankByDesign: a column filled by hand on the
// printed register; rendered blank and never reported as a missing fact.
const blankByDesign = "blank_by_design"

// blankRows is the number of ruled empty rows printed when a request carries
// no employees or months (a blank specimen of the format).
const blankRows = 12

type headerVal struct {
	Label, Value, Binding, Cell string
}

// docModel is the resolved register: everything the PDF and XLSX writers
// need, computed once so both outputs carry identical values.
type docModel struct {
	Entry     workforce.FormatEntry
	Columns   []workforce.Column
	Header    []headerVal
	Rows      [][]string // [row][column] exact values, "" = blank
	RowRef    []string   // employee code per row ("" for blank rows)
	Money     []bool     // per column
	Totals    []string   // per column, nil when no totals row
	Mode      string
	EmptyNote string // printed in place of rows when a register has no entries
	Missing   []workforce.MissingFact
	Unknown   []string // bindings the renderer does not understand
	Withheld  []string // money columns whose total is withheld because a value is missing
	PeriodTxt string
	DaysInMon int
	Cards     [][]headerVal // form mode: resolved fields per card
	CardRef   []string      // form mode: employee code per card
	Setup     PageSetup     // builder page setup (pagesetup.go); zero = defaults
	Sections  []section     // per-worker pages (establishment.go): one section per worker, nil otherwise
}

// section is one worker's part of a per-worker register: their rows start
// at Start (up to the next section) and print under their own header block.
type section struct {
	Start  int
	Header []headerVal
	Ref    string
}

var (
	periodRe  = regexp.MustCompile(`^(\d{4})-(0[1-9]|1[0-2])$`)
	decimalRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	attDayRe  = regexp.MustCompile(`^att\.day:([1-9]|[12][0-9]|3[01])$`)
	attTimeRe = regexp.MustCompile(`^att\.(in|out):([1-9]|[12][0-9]|3[01])$`)
)

func isNumeric(s string) bool { return decimalRe.MatchString(s) }

// jsonField returns the string field of struct v whose json name is name.
func jsonField(v any, name string) (string, bool) {
	rv := reflect.Indirect(reflect.ValueOf(v))
	if !rv.IsValid() || rv.Kind() != reflect.Struct {
		return "", false
	}
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		tag := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if tag != name {
			continue
		}
		switch rt.Field(i).Type.Kind() {
		case reflect.String:
			return rv.Field(i).String(), true
		case reflect.Int, reflect.Int64, reflect.Int32:
			// e.g. loc.headcount; 0 means not supplied (never printed as zero).
			if n := rv.Field(i).Int(); n != 0 {
				return strconv.FormatInt(n, 10), true
			}
			return "", true
		}
	}
	return "", false
}

func isMoneyBinding(b string) bool {
	switch {
	case strings.HasPrefix(b, "earn."), strings.HasPrefix(b, "deduct."):
		return true
	case strings.HasPrefix(b, "event.") && strings.HasSuffix(b, ".amount"):
		return true
	}
	if strings.HasPrefix(b, "mat.") && strings.HasSuffix(b, "_amount") {
		return true
	}
	if strings.HasPrefix(b, "op.") {
		return library.MoneyOp(b)
	}
	switch b {
	case "month.gross", "month.total_deductions", "month.net_paid", "calc.total_earnings", "calc.total_deductions", "calc.basic_da",
		"calc.allowances", "calc.year_salary_wage", "bonus.amount", "bonus.puja_interim_paid", "bonus.net_payable":
		return true
	}
	return false
}

func isSignBinding(b string) bool { return strings.HasPrefix(b, "sign.") }

type rowCtx struct {
	emp       *workforce.Employee
	month     *workforce.MonthRecord
	event     *workforce.Event
	eventType string // fine | damage | advance (event rows)
	acc       *workforce.Accident
	serial    int
	// Day rows (an attendance card or attendance-cum-wage slip printing one
	// row per day of the month, day_rows.go): the day of the row's left and
	// right halves (0 = no such day), and whether the row starts a worker.
	day, day2 int
	first     bool
}

func (rc rowCtx) code() string {
	if rc.emp != nil {
		return rc.emp.Code
	}
	if rc.month != nil {
		return rc.month.EmployeeCode
	}
	return ""
}

func perEmployeeBinding(b string) bool {
	for _, p := range []string{"emp.", "month.", "earn.", "deduct.", "leave.", "day.", "day2.", "calc.total_", "calc.basic_da", "calc.age", "calc.name_address",
		"calc.period_wages", "calc.ot_hours_wages", "mat.", "rate.", "bonus.", "calc.allowances", "calc.home_state_district",
		"calc.displacement_paid", "calc.journey_paid", "calc.year_", "calc.cal_year_", "calc.leave_", "op."} {
		if strings.HasPrefix(b, p) {
			return true
		}
	}
	return false
}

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
		b == "calc.cal_year_days_worked", b == "calc.leave_wages_paid_in", b == "calc.leave_wages_paid", b == "calc.leave_in_lieu":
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

var womenOnlyRe = regexp.MustCompile(`\bregister (of|for) women employees?\b`)

func detectMode(e workforce.FormatEntry) string {
	if EstablishmentRegister(e) {
		return modeEstablish
	}
	// A combined wage register (e.g. Code on Wages Form IV "Register of wages,
	// overtime, advances, fines and deductions") prints one row per employee
	// with net pay and at most one event column: it is not an event register.
	events, netPaid := 0, false
	for _, c := range e.Columns {
		if strings.HasPrefix(c.Binding, "event.") {
			events++
		}
		netPaid = netPaid || c.Binding == "month.net_paid"
	}
	for _, c := range e.Columns {
		if strings.HasPrefix(c.Binding, "event.") && !netPaid {
			if p := strings.SplitN(c.Binding, ".", 3); len(p) == 3 {
				return modeEvent + p[1]
			}
		}
	}
	for _, c := range e.Columns {
		switch {
		case strings.HasPrefix(c.Binding, "acc."):
			return modeAccident
		case strings.HasPrefix(c.Binding, "mat.") && !womenOnlyRe.MatchString(strings.ToLower(e.Title)):
			// A register of women employees (Code on Social Security) lists
			// every woman employee; the maternity columns are filled for
			// those with a maternity case.
			return modeMatern
		case c.Binding == "calc.count_men" || c.Binding == "calc.count_women":
			return modeCategory
		}
	}
	text := strings.ToLower(e.Title + " " + strings.Join(e.TitleLines, " "))
	if !netPaid && (strings.Contains(text, "overtime") || strings.Contains(text, "over-time") || strings.Contains(text, "over time")) {
		for _, c := range e.Columns {
			if c.Binding == "month.ot_hours" || c.Binding == "earn.ot_wages" {
				return modeOvertime
			}
		}
	}
	return modeEmployee
}

func colName(c workforce.Column) string {
	if l := strings.TrimSpace(strings.Join(strings.Fields(c.Label), " ")); l != "" {
		return l
	}
	return c.Key
}

func cleanLabel(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, " ", " "), " \t")
}

// buildModel resolves every header field and cell and records missing facts.
func buildModel(req workforce.RenderRequest) (*docModel, error) {
	e := req.Entry
	res, err := newResolver(req)
	if err != nil {
		return nil, err
	}
	m := &docModel{Entry: e, Columns: e.Columns, Mode: detectMode(e), PeriodTxt: res.periodTxt, DaysInMon: res.days}
	unknown := map[string]bool{}
	addMissing := func(col, binding, emp, reason string) {
		m.Missing = append(m.Missing, workforce.MissingFact{FormatID: e.ID, Column: col, Binding: binding, Employee: emp, Reason: reason})
	}
	// Per-employee documents (cards, slips, certificates) bind emp.*/month.*
	// in the header. In a register they resolve only when the request carries
	// one employee; column-less forms print one card per employee.
	resolveHeader := func(single *rowCtx, first bool) []headerVal {
		var out []headerVal
		for _, h := range e.HeaderFields {
			hv := headerVal{Label: cleanLabel(h.Label), Binding: h.Binding, Cell: h.Cell}
			label := "header: " + strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(hv.Label), ":"))
			perEmp := perEmployeeBinding(h.Binding)
			switch {
			case h.Binding == "":
				if first {
					addMissing(label, "", "", "unbound_column")
				}
			case isSignBinding(h.Binding), h.Binding == blankByDesign:
				// signature/thumb impression or hand-filled field: left blank by design
			case perEmp && !res.knownColumnBinding(h.Binding):
				if first {
					unknown[h.Binding] = true
					addMissing(label, h.Binding, "", "unbound_column")
				}
			case perEmp && single == nil:
				if first {
					addMissing(label, h.Binding, "", "value_not_supplied")
				}
			case perEmp:
				hv.Value, _ = res.cell(h.Binding, *single)
				if hv.Value == "" {
					addMissing(label, h.Binding, single.code(), "value_not_supplied")
				}
			default:
				v, st := res.header(h.Binding)
				switch {
				case st == resUnknown:
					if first {
						unknown[h.Binding] = true
						addMissing(label, h.Binding, "", "unbound_column")
					}
				default:
					hv.Value = v
					if v == "" && first {
						addMissing(label, h.Binding, "", "value_not_supplied")
					}
				}
			}
			out = append(out, hv)
		}
		return out
	}
	var single *rowCtx
	if len(req.Employees) == 1 {
		single = &rowCtx{emp: &req.Employees[0], serial: 1}
		for i := range req.Months {
			if req.Months[i].EmployeeCode == req.Employees[0].Code {
				single.month = &req.Months[i]
			}
		}
	}
	m.Money = make([]bool, len(e.Columns))
	for i, c := range e.Columns {
		m.Money[i] = isMoneyBinding(c.Binding)
		switch {
		case c.Binding == "":
			addMissing(colName(c), "", "", "unbound_column")
		case c.Binding == blankByDesign:
			// filled by hand on the printed register; not a missing fact
		case !res.knownColumnBinding(c.Binding):
			// Reported once per column as unbound; cells stay blank.
			unknown[c.Binding] = true
			addMissing(colName(c), c.Binding, "", "unbound_column")
		}
	}

	// Base rows: one per employee with a month record (in Employees order),
	// then month records without an employee master (by code).
	type base struct {
		emp   *workforce.Employee
		month *workforce.MonthRecord
		code  string
	}
	var bases []base
	months := map[string]*workforce.MonthRecord{}
	for i := range req.Months {
		months[req.Months[i].EmployeeCode] = &req.Months[i]
	}
	switch {
	case len(req.Months) > 0:
		seen := map[string]bool{}
		for i := range req.Employees {
			emp := &req.Employees[i]
			if mr := months[emp.Code]; mr != nil && !seen[emp.Code] {
				seen[emp.Code] = true
				bases = append(bases, base{emp, mr, emp.Code})
			}
		}
		var orphan []string
		for code := range months {
			if !seen[code] {
				orphan = append(orphan, code)
			}
		}
		sort.Strings(orphan)
		for _, code := range orphan {
			bases = append(bases, base{nil, months[code], code})
		}
	case len(req.Employees) > 0:
		for i := range req.Employees {
			emp := &req.Employees[i]
			if req.Location.ID != "" && emp.LocationID != "" && emp.LocationID != req.Location.ID {
				continue
			}
			bases = append(bases, base{emp, nil, emp.Code})
		}
	default:
		m.Mode = modeBlank
	}
	// A register of women employees lists women only (gender F). Employees
	// whose gender is not supplied are left out and reported, never guessed.
	if womenOnlyRe.MatchString(strings.ToLower(e.Title)) && len(bases) > 0 {
		kept := bases[:0:0]
		for _, b := range bases {
			switch {
			case b.emp != nil && b.emp.Gender == "F":
				kept = append(kept, b)
			case b.emp == nil || b.emp.Gender == "":
				addMissing("gender (register of women employees)", "emp.gender", b.code, "value_not_supplied")
			}
		}
		bases = kept
	}

	// A register of inter-State migrant workmen lists the workmen whose home
	// state (supplied) differs from the establishment's state. Employees
	// without a home state are left out and reported once, never guessed.
	if isMigrantRegister(e) && len(bases) > 0 {
		kept, noHome := bases[:0:0], 0
		for _, b := range bases {
			switch {
			case b.emp == nil || b.emp.HomeState == "":
				noHome++
			case !strings.EqualFold(strings.TrimSpace(b.emp.HomeState), strings.TrimSpace(req.Location.State)):
				kept = append(kept, b)
			}
		}
		if noHome > 0 {
			addMissing(fmt.Sprintf("home state (register of migrant workmen): %d employee(s) without a home state not listed", noHome), "emp.home_state", "", "value_not_supplied")
		}
		bases = kept
	}

	if len(e.Columns) == 0 && len(e.HeaderFields) > 0 {
		hasPerEmp := false
		for _, h := range e.HeaderFields {
			hasPerEmp = hasPerEmp || (perEmployeeBinding(h.Binding) && res.knownColumnBinding(h.Binding))
		}
		m.Mode = modeForm
		if hasPerEmp && len(bases) > 0 {
			for i, b := range bases {
				m.Cards = append(m.Cards, resolveHeader(&rowCtx{emp: b.emp, month: b.month, serial: i + 1}, i == 0))
				m.CardRef = append(m.CardRef, b.code)
			}
		} else {
			m.Cards = [][]headerVal{resolveHeader(single, true)}
			m.CardRef = []string{""}
		}
		m.Header = m.Cards[0]
		return finishModel(m, unknown), nil
	}
	// A per-worker register (the worker's name in the header) prints one
	// page per worker under that worker's header; the register-level header
	// (and the XLSX copy) carries the establishment fields only.
	sectioned := m.Mode == modeEmployee && perWorkerPages(e) && len(bases) > 0
	if sectioned {
		m.Header = resolveHeader(nil, false)
	} else {
		m.Header = resolveHeader(single, true)
	}
	if m.Mode == modeEstablish {
		// The establishment's own particulars: one row when the columns ask
		// for them, otherwise the header block alone (establishment.go).
		if establishmentColumns(e) {
			row := make([]string, len(e.Columns))
			for j, c := range e.Columns {
				if unknown[c.Binding] {
					continue
				}
				v, st := res.cell(c.Binding, rowCtx{serial: 1})
				if st == resOK {
					row[j] = v
					if v == "" {
						addMissing(colName(c), c.Binding, "", "value_not_supplied")
					}
				}
			}
			m.Rows, m.RowRef = [][]string{row}, []string{""}
		} else {
			m.EmptyNote = "Establishment-level register: no column of this format asks for employee or wage data. The establishment particulars are printed above; the entries are made by hand."
			if e.HandEntry {
				m.EmptyNote = "Register for entries made by hand: Records holds no employee or wage data for this form, and its official column headings may be numbered only. The establishment particulars are printed above; the entries are made by hand."
			}
		}
		return finishModel(m, unknown), nil
	}
	// A register with columns but no binding the engine can fill is not a
	// blank-by-design form (those have header fields and zero columns, and
	// already returned above). Issuing it would print an unbound grid.
	if len(e.Columns) > 0 {
		bound := false
		for _, c := range e.Columns {
			if c.Binding != "" && res.knownColumnBinding(c.Binding) {
				bound = true
				break
			}
		}
		if !bound {
			return nil, fmt.Errorf("%s has columns but none are bound to a data field; not issued", e.ID)
		}
	}

	var ctxs []rowCtx
	var refs []string
	switch {
	case m.Mode == modeBlank:
		for i := 0; i < blankRows; i++ {
			m.Rows = append(m.Rows, make([]string, len(e.Columns)))
			m.RowRef = append(m.RowRef, "")
		}
		return finishModel(m, unknown), nil
	case m.Mode == modeOvertime:
		otCol := "month.ot_hours"
		for _, c := range e.Columns {
			if c.Binding == "month.ot_hours" {
				otCol = colName(c)
			}
		}
		for _, b := range bases {
			if b.month == nil || b.month.OTHours == "" {
				addMissing(otCol, "month.ot_hours", b.code, "value_not_supplied")
				continue
			}
			if isZero(b.month.OTHours) {
				continue
			}
			ctxs = append(ctxs, rowCtx{emp: b.emp, month: b.month})
			refs = append(refs, b.code)
		}
		if len(ctxs) == 0 {
			m.EmptyNote = "No overtime recorded for " + res.periodTxt + " in the data supplied."
		}
	case strings.HasPrefix(m.Mode, modeEvent):
		kind := strings.TrimPrefix(m.Mode, modeEvent)
		for _, b := range bases {
			if b.month == nil {
				continue
			}
			for _, g := range monthEvents(b.month, kind) {
				for i := range g.evs {
					ctxs = append(ctxs, rowCtx{emp: b.emp, month: b.month, event: &g.evs[i], eventType: g.typ})
					refs = append(refs, b.code)
				}
			}
		}
		if len(ctxs) == 0 {
			m.EmptyNote = "No " + kind + " entries in the data supplied for " + res.periodTxt + "."
			addMissing("entries", "event."+kind, "", "value_not_supplied")
		}
	case m.Mode == modeAccident:
		for _, b := range bases {
			if b.month == nil {
				continue
			}
			for i := range b.month.Accidents {
				ctxs = append(ctxs, rowCtx{emp: b.emp, month: b.month, acc: &b.month.Accidents[i]})
				refs = append(refs, b.code)
			}
		}
		if len(ctxs) == 0 {
			m.EmptyNote = "No accidents recorded in the data supplied for " + res.periodTxt + "."
			addMissing("entries", "acc", "", "value_not_supplied")
		}
	case m.Mode == modeMatern:
		for _, b := range bases {
			if b.month == nil || b.month.Maternity == nil {
				continue
			}
			ctxs = append(ctxs, rowCtx{emp: b.emp, month: b.month})
			refs = append(refs, b.code)
		}
		if len(ctxs) == 0 {
			m.EmptyNote = "No maternity benefit entries in the data supplied for " + res.periodTxt + "."
			addMissing("entries", "mat", "", "value_not_supplied")
		}
	case m.Mode == modeCategory:
		members := make([]rowCtx, 0, len(bases))
		for _, b := range bases {
			members = append(members, rowCtx{emp: b.emp, month: b.month})
		}
		buildCategoryRows(m, res, members, unknown, addMissing)
		return finishModel(m, unknown), nil
	default:
		hasMat, matCase := false, false
		for _, c := range e.Columns {
			hasMat = hasMat || strings.HasPrefix(c.Binding, "mat.")
		}
		rows, split := dayRowCounts(e, res.days)
		for _, b := range bases {
			if rows > 0 { // one row per day of the month (day_rows.go)
				for d := 1; d <= rows; d++ {
					rc := rowCtx{emp: b.emp, month: b.month, first: d == 1}
					if split == 0 || d <= split {
						rc.day = d
					}
					if split > 0 && split+d <= res.days {
						rc.day2 = split + d
					}
					ctxs = append(ctxs, rc)
					refs = append(refs, b.code)
				}
				continue
			}
			ctxs = append(ctxs, rowCtx{emp: b.emp, month: b.month, first: true})
			refs = append(refs, b.code)
			matCase = matCase || (b.month != nil && b.month.Maternity != nil)
		}
		if hasMat && len(bases) > 0 && !matCase {
			addMissing("maternity entries", "mat", "", "value_not_supplied")
		}
		if len(ctxs) == 0 {
			// Nobody qualifies (a register of women with no woman, of
			// migrant workmen with none): say so instead of an empty grid.
			who := "No employee qualifies for this register"
			switch {
			case womenOnlyRe.MatchString(strings.ToLower(e.Title)):
				who = "No woman employee (gender F)"
			case isMigrantRegister(e):
				who = "No inter-State migrant workman (home state supplied and different)"
			}
			m.EmptyNote = who + " in the data supplied for " + res.periodTxt + "."
			addMissing("entries", "emp", "", "value_not_supplied")
		}
	}
	for i, rc := range ctxs {
		rc.serial = i + 1
		row := make([]string, len(e.Columns))
		for j, c := range e.Columns {
			if unknown[c.Binding] {
				continue
			}
			v, st := res.cell(c.Binding, rc)
			switch st {
			case resOK:
				row[j] = v
				if v == "" {
					addMissing(colName(c), c.Binding, refs[i], "value_not_supplied")
				}
			}
		}
		m.Rows = append(m.Rows, row)
		m.RowRef = append(m.RowRef, refs[i])
		if sectioned && rc.first {
			m.Sections = append(m.Sections, section{Start: i, Header: resolveHeader(&rc, i == 0), Ref: refs[i]})
		}
	}
	if sectioned && len(m.Sections) == 0 {
		m.Header = resolveHeader(single, true) // nobody listed: the ordinary header and its missing facts
	}
	m = finishModel(m, unknown)
	if len(m.Sections) > 0 {
		// One worker per page: a total across workers is not part of the form.
		m.Totals, m.Withheld = nil, nil
	}
	return m, nil
}

func finishModel(m *docModel, unknown map[string]bool) *docModel {
	for b := range unknown {
		m.Unknown = append(m.Unknown, b)
	}
	sort.Strings(m.Unknown)
	if m.Mode == modeBlank || len(m.Rows) == 0 {
		return m
	}
	hasMoney := false
	totals := make([]string, len(m.Columns))
	for j, c := range m.Columns {
		if !m.Money[j] {
			continue
		}
		hasMoney = true
		var vals []string
		ok := true
		for _, r := range m.Rows {
			if r[j] == "" || !isNumeric(r[j]) {
				ok = false
				break
			}
			vals = append(vals, r[j])
		}
		if ok {
			totals[j], ok = sumDecimals(vals)
		}
		if !ok {
			m.Withheld = append(m.Withheld, colName(c))
		}
	}
	if hasMoney {
		m.Totals = totals
	}
	return m
}

// skillLabel prints a skill category code as the words registers use
// ("semi_skilled" -> "Semi-skilled"); unknown values print as supplied.
func skillLabel(k string) string {
	switch k {
	case "unskilled":
		return "Unskilled"
	case "semi_skilled":
		return "Semi-skilled"
	case "skilled":
		return "Skilled"
	case "highly_skilled":
		return "Highly skilled"
	}
	return k
}

// categoryOrder is the print order of skill categories in category registers.
var categoryOrder = map[string]int{"unskilled": 0, "semi_skilled": 1, "skilled": 2, "highly_skilled": 3}

// buildCategoryRows fills a category register (Equal Remuneration Form D):
// one row per skill category. Counts come from the members' gender; every
// other column prints the members' common value, the range "min – max" when
// numeric values differ, or the distinct values when text differs. A column
// is blank (a missing fact) when any member's value is not supplied, so a
// partial figure is never printed. Totals are not computed: the columns are
// rates and counts per category, not amounts payable.
func buildCategoryRows(m *docModel, res *resolver, members []rowCtx, unknown map[string]bool,
	addMissing func(col, binding, emp, reason string)) {
	groups := map[string][]rowCtx{}
	var keys []string
	for _, rc := range members {
		k := ""
		if rc.emp != nil {
			k = rc.emp.SkillCategory
		}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], rc)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		oi, iok := categoryOrder[keys[i]]
		oj, jok := categoryOrder[keys[j]]
		switch {
		case keys[i] == "" || keys[j] == "":
			return keys[j] == "" && keys[i] != ""
		case iok && jok:
			return oi < oj
		case iok != jok:
			return iok
		}
		return keys[i] < keys[j]
	})
	for i := range m.Money {
		m.Money[i] = false
	}
	for gi, k := range keys {
		g := groups[k]
		row := make([]string, len(m.Columns))
		ref := "category:" + k
		for j, c := range m.Columns {
			if unknown[c.Binding] {
				continue
			}
			var v string
			switch c.Binding {
			case "calc.serial":
				v = strconv.Itoa(gi + 1)
			case "calc.count_men", "calc.count_women":
				var emps []workforce.Employee
				for _, rc := range g {
					if rc.emp != nil {
						emps = append(emps, *rc.emp)
					}
				}
				gender := "M"
				if c.Binding == "calc.count_women" {
					gender = "F"
				}
				v = countGender(emps, nil, gender)
			default:
				var vals []string
				st := resOK
				for _, rc := range g {
					rc.serial = gi + 1
					x, s := res.cell(c.Binding, rc)
					st = s
					if s != resOK {
						break
					}
					if x == "" {
						vals = nil
						break
					}
					vals = append(vals, x)
				}
				if st != resOK {
					continue
				}
				v = summarise(vals)
			}
			row[j] = v
			if v == "" && c.Binding != "" {
				addMissing(colName(c), c.Binding, ref, "value_not_supplied")
			}
		}
		m.Rows = append(m.Rows, row)
		m.RowRef = append(m.RowRef, ref)
	}
}

// summarise reduces one column's member values to a single printed value.
func summarise(vals []string) string {
	if len(vals) == 0 {
		return ""
	}
	distinct := []string{}
	seen := map[string]bool{}
	numeric := true
	for _, v := range vals {
		if !seen[v] {
			seen[v] = true
			distinct = append(distinct, v)
		}
		numeric = numeric && isNumeric(v)
	}
	if len(distinct) == 1 {
		return distinct[0]
	}
	if numeric {
		lo, hi := distinct[0], distinct[0]
		for _, v := range distinct[1:] {
			if cmpDecimal(v, lo) < 0 {
				lo = v
			}
			if cmpDecimal(v, hi) > 0 {
				hi = v
			}
		}
		return lo + " – " + hi
	}
	sort.Strings(distinct)
	return strings.Join(distinct, "; ")
}

func cmpDecimal(a, b string) int {
	x, _ := new(big.Rat).SetString(a)
	y, _ := new(big.Rat).SetString(b)
	return x.Cmp(y)
}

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
