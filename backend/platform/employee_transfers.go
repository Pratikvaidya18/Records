// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Employee transfers between sites (BRD R07.14). The optional Transfers
// sheet of the input workbook moves an employee to another site on a date;
// the employee then carries dated assignments. Registers follow them: each
// site's registers of employment for a period list everyone assigned there
// at any time in that period, with the site as their place of work, and a
// Monthly row naming a site the employee was not assigned to in that month
// is refused, so wages are never filed under the wrong site.

import (
	"sort"
	"time"

	"interim-registers/workforce"
)

type transferRow struct {
	row  int
	loc  string
	date string
	why  string
}

// transfersApply turns Transfers rows into assignments and checks the
// Monthly rows against them.
func transfersApply(pu *parsedUpload, sheet string, rows []sheetRow, resolveLoc func(string, int, string) (string, bool), empIdx map[string]int, el *errList) {
	byEmp := map[string][]transferRow{}
	for _, r := range rows {
		v := r.vals
		code := v["employee_code"]
		if code == "" || v["location_name"] == "" || v["effective_date"] == "" {
			continue
		}
		if _, ok := empIdx[code]; !ok {
			el.add(sheet, r.rowNo, "employee_code", "employee %q is not in the Employees sheet", code)
			continue
		}
		lid, ok := resolveLoc(sheet, r.rowNo, v["location_name"])
		if !ok {
			continue
		}
		byEmp[code] = append(byEmp[code], transferRow{r.rowNo, lid, v["effective_date"], v["reason"]})
	}
	for code, ts := range byEmp {
		e := &pu.employees[empIdx[code]]
		if as, ok := transfersAssignments(*e, ts, sheet, el); ok {
			e.Assignments = as
		}
	}
	for i, m := range pu.months {
		e := pu.employees[empIdx[m.EmployeeCode]]
		if len(e.Assignments) == 0 {
			continue
		}
		if !assignedDuring(e, m.LocationID, m.Period) {
			el.add("Monthly", pu.monthRows[i], "location_name", "employee %q was not assigned to this site in %s (see Transfers)", m.EmployeeCode, m.Period)
		}
	}
}

// transfersAssignments builds the dated assignments of one employee.
func transfersAssignments(e workforce.Employee, ts []transferRow, sheet string, el *errList) ([]workforce.EmployeeAssignment, bool) {
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].date < ts[j].date })
	as := []workforce.EmployeeAssignment{{LocationID: e.LocationID, From: e.DOJ, Reason: "joined"}}
	ok := true
	for i, t := range ts {
		prev := &as[len(as)-1]
		switch {
		case i > 0 && t.date == ts[i-1].date:
			el.add(sheet, t.row, "effective_date", "two transfers of %q on %s (also row %d)", e.Code, t.date, ts[i-1].row)
			ok = false
		case e.DOJ != "" && t.date <= e.DOJ:
			el.add(sheet, t.row, "effective_date", "the transfer date must be after the date of joining (%s)", e.DOJ)
			ok = false
		case e.DOL != "" && t.date > e.DOL:
			el.add(sheet, t.row, "effective_date", "the transfer date is after the date of leaving (%s)", e.DOL)
			ok = false
		case t.loc == prev.LocationID:
			el.add(sheet, t.row, "location_name", "the employee is already at this site on %s", t.date)
			ok = false
		default:
			prev.To = transferDayBefore(t.date)
			as = append(as, workforce.EmployeeAssignment{LocationID: t.loc, From: t.date, Reason: t.why})
		}
	}
	if e.DOL != "" {
		as[len(as)-1].To = e.DOL
	}
	return as, ok
}

func transferDayBefore(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

// periodBounds returns the first and last day of a YYYY-MM period.
func periodBounds(period string) (string, string, bool) {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return "", "", false
	}
	return t.Format("2006-01-02"), t.AddDate(0, 1, -1).Format("2006-01-02"), true
}

// assignedDuring reports whether e was at loc on any day of period. An
// employee without assignments is at their one location throughout.
func assignedDuring(e workforce.Employee, loc, period string) bool {
	if len(e.Assignments) == 0 {
		return e.LocationID == loc
	}
	first, last, ok := periodBounds(period)
	if !ok {
		return false
	}
	for _, a := range e.Assignments {
		if a.LocationID == loc && (a.From == "" || a.From <= last) && (a.To == "" || a.To >= first) {
			return true
		}
	}
	return false
}

// transferRegisterOfEmployment: formats that bind only employee and location
// facts (registers of employment, cards) list everyone assigned to the site
// in the period; wage, attendance and event registers follow Monthly rows.
func transferRegisterOfEmployment(entry workforce.FormatEntry) bool {
	for _, c := range entry.Columns {
		for _, p := range []string{"month.", "att.", "earn.", "deduct.", "event.", "mat.", "acc.", "bonus."} {
			if len(c.Binding) >= len(p) && c.Binding[:len(p)] == p {
				return false
			}
		}
	}
	return true
}

// transferRenderEmployees adds employees assigned to loc during period who
// have no Monthly row there (registers of employment only) and shows every
// listed employee at loc, the site the register is kept for.
func transferRenderEmployees(entry workforce.FormatEntry, all []workforce.Employee, emps []workforce.Employee, loc, period string) []workforce.Employee {
	have := map[string]bool{}
	for _, e := range emps {
		have[e.Code] = true
	}
	if transferRegisterOfEmployment(entry) {
		for _, e := range all {
			if !have[e.Code] && len(e.Assignments) > 0 && assignedDuring(e, loc, period) {
				emps = append(emps, e)
				have[e.Code] = true
			}
		}
	}
	site := transferJoiningDates(entry) == "site"
	out := make([]workforce.Employee, len(emps))
	for i, e := range emps {
		if len(e.Assignments) > 0 {
			e.LocationID = loc
			// The format decides (layout property joining_dates): site-based
			// registers print the dates of deployment at this site; registers
			// of the establishment keep the dates of joining and leaving the
			// employer.
			if site {
				e.DOJ, e.DOL = transferSiteDates(e, loc, period)
			}
		}
		out[i] = e
	}
	return out
}

// transferSiteActs keep their registers per site (work place): the CLRA
// registers kept by the contractor in respect of each establishment, ISMW
// registers per establishment, BOCW registers per building site. Their
// "date of commencement / termination of employment" is at that site.
var transferSiteActs = map[string]bool{"clra": true, "ismw": true, "bocw": true}

// transferJoiningDates is the effective joining_dates of a format: the
// layout's own setting, else "site" for the site-based Acts and
// "establishment" for every other register (Shops and Establishments,
// Factories, Maternity Benefit, Minimum Wages and other wage registers
// count service with the employer).
func transferJoiningDates(entry workforce.FormatEntry) string {
	switch entry.JoiningDates {
	case "site", "establishment":
		return entry.JoiningDates
	}
	if transferSiteActs[entry.ActCode] {
		return "site"
	}
	return "establishment"
}

// transferSiteDates are the dates of joining and leaving loc printed in loc's
// registers for period: the stay at loc that overlaps the period. The first
// stay keeps the original date of joining; a stay that ends because the
// employee left the organisation keeps the date of leaving.
func transferSiteDates(e workforce.Employee, loc, period string) (string, string) {
	first, last, ok := periodBounds(period)
	if !ok {
		return e.DOJ, e.DOL
	}
	for _, a := range e.Assignments {
		if a.LocationID == loc && (a.From == "" || a.From <= last) && (a.To == "" || a.To >= first) {
			doj, dol := a.From, a.To
			if doj == "" {
				doj = e.DOJ
			}
			return doj, dol
		}
	}
	return e.DOJ, e.DOL
}

// transferSheetRows exports assignments back as Transfers rows (round trip).
func transferSheetRows(ds workforce.Dataset, locName map[string]string) []map[string]string {
	var out []map[string]string
	for _, e := range ds.Employees {
		for i, a := range e.Assignments {
			if i == 0 {
				continue // the first site is the Employees location
			}
			out = append(out, map[string]string{"employee_code": e.Code, "location_name": locName[a.LocationID], "effective_date": a.From, "reason": a.Reason})
		}
	}
	return out
}
