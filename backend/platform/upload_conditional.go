package platform

import (
	"fmt"
	"strings"

	"interim-registers/workforce"
)

// Team gaps item 7 (9 Dec 2026): upload columns marked "conditional" are
// checked, as warnings only. When the condition holds and the cell is blank
// the row gets one advisory line; the upload is never refused for it and
// the register prints the field blank. When the condition does not hold the
// column is not asked for.

func conditionalAdvisoryMsg(field, condition string) string {
	return fmt.Sprintf("%s is usually needed when %s. It was left blank; the register prints it blank.", field, condition)
}

// uploadWarning is one advisory line on an accepted upload.
type uploadWarning struct {
	Sheet   string `json:"sheet"`
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

// conditionalRule is a "conditional" Employees column with a condition the
// upload itself can decide.
type conditionalRule struct {
	column, field, condition, code string
	holds                          func(e workforce.Employee, deducted map[string]bool) bool
	blank                          func(e workforce.Employee) bool
}

var employeeConditionalRules = []conditionalRule{
	{column: "uan", field: "UAN", condition: "PF is deducted", code: "COND-UAN",
		holds: func(e workforce.Employee, d map[string]bool) bool { return d["pf"] }, blank: func(e workforce.Employee) bool { return e.UAN == "" }},
	{column: "esi_no", field: "ESI number", condition: "ESI is deducted", code: "COND-ESI",
		holds: func(e workforce.Employee, d map[string]bool) bool { return d["esi"] }, blank: func(e workforce.Employee) bool { return e.ESINo == "" }},
}

// conditionalWarnings returns the advisory lines for a parsed upload.
func conditionalWarnings(pu *parsedUpload) []uploadWarning {
	if pu == nil {
		return nil
	}
	deducted := map[string]map[string]bool{}
	for _, m := range pu.months {
		for _, k := range []string{"pf", "esi"} {
			if v := m.Deductions[k]; v != "" && !decimalIsZero(v) {
				if deducted[m.EmployeeCode] == nil {
					deducted[m.EmployeeCode] = map[string]bool{}
				}
				deducted[m.EmployeeCode][k] = true
			}
		}
	}
	var out []uploadWarning
	out = append(out, pu.condWarnings...)
	for i, e := range pu.employees {
		row := 0
		if i < len(pu.empRows) {
			row = pu.empRows[i]
		}
		for _, r := range employeeConditionalRules {
			if r.holds(e, deducted[e.Code]) && r.blank(e) {
				out = append(out, uploadWarning{Sheet: "Employees", Row: row, Column: r.column, Code: r.code, Message: conditionalAdvisoryMsg(r.field, r.condition)})
			}
		}
	}
	return out
}

// decimalIsZero reports whether a decimal text is zero ("0", "0.00").
func decimalIsZero(v string) bool {
	for _, c := range v {
		if c != '0' && c != '.' && c != '-' && c != '+' {
			return false
		}
	}
	return true
}

const contractorSiteRefusal = "principal_employer and contractor are required for a contractor_site"

// contractorSiteAdvisories turns the standard upload's refusal of a
// contractor_site row without its parties into an advisory warning. The
// refusal (an el.add on the Locations sheet in input.go) is left as it is so
// PR #7, which turns it into an intake note, merges without a conflict; its
// error is taken out here. Rows are then read from the Locations sheet, so
// the warning is the same whichever way the row was flagged, and is given
// once per row. A warning is added when neither the principal employer nor
// the contractor is named (the rule of the onboarding workbook and the
// location form).
func contractorSiteWarning(sheet string, row int, types []string, principalEmployer, contractor string) *uploadWarning {
	if !contains(types, "contractor_site") || strings.TrimSpace(principalEmployer) != "" || strings.TrimSpace(contractor) != "" {
		return nil
	}
	return &uploadWarning{Sheet: sheet, Row: row, Column: "principal_employer", Code: "COND-CLRA",
		Message: conditionalAdvisoryMsg("Principal employer or contractor", "the location is a contractor site")}
}

func contractorSiteAdvisories(raw map[string]rawSheet, pu *parsedUpload, errs []uploadError) []uploadError {
	kept := errs[:0:0]
	for _, e := range errs {
		if e.Message != contractorSiteRefusal {
			kept = append(kept, e)
		}
	}
	if pu == nil {
		return kept
	}
	for name, rs := range raw {
		if !strings.EqualFold(name, "Locations") || len(rs.rows) == 0 {
			continue
		}
		col := map[string]int{}
		for i, h := range rs.rows[0] {
			col[strings.ToLower(strings.TrimSpace(h.V))] = i
		}
		cell := func(row []xcell, c string) string {
			if i, ok := col[c]; ok && i < len(row) {
				return strings.TrimSpace(row[i].V)
			}
			return ""
		}
		for r := 1; r < len(rs.rows); r++ {
			row := rs.rows[r]
			if cell(row, "location_name") == "" {
				continue
			}
			var types []string
			for _, t := range strings.Split(cell(row, "establishment_types"), ";") {
				types = append(types, strings.ToLower(strings.TrimSpace(t)))
			}
			if w := contractorSiteWarning(name, r+1, types, cell(row, "principal_employer"), cell(row, "contractor")); w != nil && !hasWarning(pu.condWarnings, *w) {
				pu.condWarnings = append(pu.condWarnings, *w)
			}
		}
	}
	return kept
}

func hasWarning(ws []uploadWarning, w uploadWarning) bool {
	for _, x := range ws {
		if x.Sheet == w.Sheet && x.Row == w.Row && x.Code == w.Code {
			return true
		}
	}
	return false
}
