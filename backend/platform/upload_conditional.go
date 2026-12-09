package platform

import (
	"fmt"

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
