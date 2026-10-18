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

	"interim-registers/workforce"
)

// Row modes.
const (
	modeEmployee = "employee"
	modeOvertime = "overtime"
	modeBlank    = "blank"
	modeForm     = "form"   // no columns: one labelled form (card/slip) per employee
	modeEvent    = "event:" // + fines | damages | advances
)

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
	EmptyNote string // printed in place of rows when an event/overtime register has no entries
	Missing   []workforce.MissingFact
	Unknown   []string // bindings the renderer does not understand
	Withheld  []string // money columns whose total is withheld because a value is missing
	PeriodTxt string
	DaysInMon int
	Cards     [][]headerVal // form mode: resolved fields per card
	CardRef   []string      // form mode: employee code per card
}

var (
	periodRe  = regexp.MustCompile(`^(\d{4})-(0[1-9]|1[0-2])$`)
	decimalRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	attDayRe  = regexp.MustCompile(`^att\.day:([1-9]|[12][0-9]|3[01])$`)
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
	switch b {
	case "month.gross", "month.total_deductions", "month.net_paid", "calc.total_earnings", "calc.total_deductions", "calc.basic_da":
		return true
	}
	return false
}

func isSignBinding(b string) bool { return strings.HasPrefix(b, "sign.") }

type rowCtx struct {
	emp    *workforce.Employee
	month  *workforce.MonthRecord
	event  *workforce.Event
	serial int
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
	for _, p := range []string{"emp.", "month.", "earn.", "deduct.", "leave.", "calc.total_", "calc.basic_da"} {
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
func (r *resolver) header(b string) (string, int) {
	loc, org := r.req.Location, r.req.Org
	switch {
	case b == "calc.period":
		return r.periodTxt, resOK
	case b == "calc.period_from":
		return fmt.Sprintf("01-%02d-%04d", int(r.month), r.year), resOK
	case b == "calc.period_to":
		return fmt.Sprintf("%02d-%02d-%04d", r.days, int(r.month), r.year), resOK
	case b == "loc.name_address":
		return joinNonEmpty(", ", loc.Name, loc.Address), resOK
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
func (r *resolver) cell(b string, rc rowCtx) (string, int) {
	switch {
	case b == "":
		return "", resBlank
	case isSignBinding(b):
		return "", resBlank
	case b == "calc.serial":
		return strconv.Itoa(rc.serial), resOK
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
				return "", resOK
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
	case b == "calc.serial", b == "calc.period", b == "calc.total_earnings", b == "calc.total_deductions", b == "calc.basic_da":
		return true
	case isSignBinding(b), attDayRe.MatchString(b):
		return true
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
		if len(p) != 3 || (p[1] != "fines" && p[1] != "damages" && p[1] != "advances") {
			return false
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

func detectMode(e workforce.FormatEntry) string {
	for _, c := range e.Columns {
		if strings.HasPrefix(c.Binding, "event.") {
			if p := strings.SplitN(c.Binding, ".", 3); len(p) == 3 {
				return modeEvent + p[1]
			}
		}
	}
	text := strings.ToLower(e.Title + " " + strings.Join(e.TitleLines, " "))
	if strings.Contains(text, "overtime") || strings.Contains(text, "over-time") || strings.Contains(text, "over time") {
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
			case isSignBinding(h.Binding):
				// signature/thumb impression: left blank by design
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
	m.Header = resolveHeader(single, true)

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
			var evs []workforce.Event
			switch kind {
			case "fines":
				evs = b.month.Fines
			case "damages":
				evs = b.month.Damages
			case "advances":
				evs = b.month.Advances
			}
			for i := range evs {
				ctxs = append(ctxs, rowCtx{emp: b.emp, month: b.month, event: &evs[i]})
				refs = append(refs, b.code)
			}
		}
		if len(ctxs) == 0 {
			m.EmptyNote = "No " + kind + " entries in the data supplied for " + res.periodTxt + "."
			addMissing("entries", "event."+kind, "", "value_not_supplied")
		}
	default:
		for _, b := range bases {
			ctxs = append(ctxs, rowCtx{emp: b.emp, month: b.month})
			refs = append(refs, b.code)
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
	}
	return finishModel(m, unknown), nil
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
