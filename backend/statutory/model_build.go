package statutory

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"interim-registers/workforce"
)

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

	// A notice for payment of gratuity (Social Security (Maharashtra) Rules,
	// 2026, Form XIII, rule 72(2)) is issued per claim: it lists the
	// employees who left service in the wage period or were paid gratuity in
	// it (earnings key "gratuity"). Nobody else gets a notice.
	if isGratuityNotice(e) && len(bases) > 0 {
		kept := bases[:0:0]
		first := fmt.Sprintf("%04d-%02d-01", res.year, int(res.month))
		last := fmt.Sprintf("%04d-%02d-%02d", res.year, int(res.month), res.days)
		for _, b := range bases {
			left := b.emp != nil && b.emp.DOL != "" && b.emp.DOL >= first && b.emp.DOL <= last
			paid := b.month != nil && nonZeroAmount(b.month.Earnings["gratuity"])
			if left || paid {
				kept = append(kept, b)
			}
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
			case isGratuityNotice(e):
				who = "No employee left service (date of leaving) or was paid gratuity"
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
