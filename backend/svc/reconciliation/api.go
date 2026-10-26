// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package reconciliation is the cross-document matching service
// (/svc/reconciliation/v1). For one wage month it compares the wage register
// with the attendance (muster), the EPFO ECR, the ESIC contribution file and
// the PT/LWF statements, and the headcount across them; it reports workers
// left out, extra (ghost) workers and amount or day mismatches beyond a
// tolerance. ECR/ESIC parsing and per-worker matching are package statfiles
// (contractor compliance, workstream Y); expected PF wages, PT slabs and the
// cross-domain rules come from the validation engine (workstream F).
package reconciliation

import "interim-registers/workforce"

// Request is the input of reconcile.
type Request struct {
	Period     string `json:"period"`                // YYYY-MM
	LocationID string `json:"location_id,omitempty"` // empty: every location in the wage register
	// WageRegister is the canonical dataset: employees and month records.
	WageRegister workforce.Dataset    `json:"wage_register"`
	Locations    []workforce.Location `json:"locations"`
	// Attendance is a muster summary; without it the attendance codes of
	// the wage register's month records are used.
	Attendance *Attendance `json:"attendance,omitempty"`
	ECR        *File       `json:"ecr,omitempty"`  // EPFO ECR 2.0 text file
	ESIC       *File       `json:"esic,omitempty"` // ESIC monthly contribution file (.xlsx or .csv)
	PT         *Statement  `json:"pt_statement,omitempty"`
	LWF        *Statement  `json:"lwf_statement,omitempty"`
	// TolerancePaise is the amount difference ignored (default 100 = ₹1).
	TolerancePaise *int64 `json:"tolerance_paise,omitempty"`
	// IncludeRuleFindings adds the validation engine's cross-domain rule
	// findings (returns reconciliation, attendance, PT, LWF) at the caller's tier.
	IncludeRuleFindings bool `json:"include_rule_findings,omitempty"`
}

// Attendance is a muster summary per employee.
type Attendance struct {
	Rows []AttendanceRow `json:"rows"`
}

// AttendanceRow is one employee's month on the muster.
type AttendanceRow struct {
	EmployeeCode string  `json:"employee_code"`
	DaysPresent  float64 `json:"days_present"`
	DaysPaid     float64 `json:"days_paid,omitempty"` // present + paid leave, holidays and weekly offs, when the muster gives it
	Category     string  `json:"category,omitempty"`  // skill category or band on the muster
}

// File is an uploaded statutory file.
type File struct {
	FileName      string `json:"file_name"`
	ContentBase64 string `json:"content_base64"`
}

// Statement is a PT or LWF statement: amounts per employee in rupees.
type Statement struct {
	Rows []StatementRow `json:"rows"`
}

// StatementRow is one employee's amount on a statement.
type StatementRow struct {
	EmployeeCode string `json:"employee_code"`
	Amount       string `json:"amount"` // employee share, rupees
}

// Response is the result of reconcile.
type Response struct {
	Period       string        `json:"period"`
	LocationID   string        `json:"location_id,omitempty"`
	Tier         string        `json:"tier"`
	Comparisons  []Comparison  `json:"comparisons"`
	Headcount    Headcount     `json:"headcount"`
	RuleFindings []RuleFinding `json:"rule_findings"`
	Totals       Totals        `json:"totals"`
	Problems     []string      `json:"file_problems"` // files that could not be read, by line or row
	Remarks      string        `json:"remarks"`
}

// Comparison is one pair of documents.
type Comparison struct {
	Pair        string       `json:"pair"` // attendance~wage_register | wage_register~ecr | wage_register~esic | wage_register~pt | wage_register~lwf
	Left        string       `json:"left"`
	Right       string       `json:"right"`
	LeftCount   int          `json:"left_count"`
	RightCount  int          `json:"right_count"`
	Matched     int          `json:"matched"`
	Differences []Difference `json:"differences"`
}

// Difference is one discrepancy. Amounts are in paise; days are whole or half days ×100.
type Difference struct {
	Kind     string `json:"kind"` // left_out | extra | mismatch
	Employee string `json:"employee,omitempty"`
	ID       string `json:"id_masked,omitempty"`
	Field    string `json:"field,omitempty"`
	Left     *int64 `json:"left_value,omitempty"`
	Right    *int64 `json:"right_value,omitempty"`
	Unit     string `json:"unit,omitempty"` // paise | days_x100
	Message  string `json:"message"`
}

// Headcount counts the workers on each document.
type Headcount struct {
	WageRegister   int      `json:"wage_register"`
	EmployeeMaster int      `json:"employee_master_active"`
	Attendance     *int     `json:"attendance,omitempty"`
	ECR            *int     `json:"ecr,omitempty"`
	ESIC           *int     `json:"esic,omitempty"`
	PT             *int     `json:"pt_statement,omitempty"`
	LWF            *int     `json:"lwf_statement,omitempty"`
	Consistent     bool     `json:"consistent"`
	Notes          []string `json:"notes"`
}

// RuleFinding is a cross-domain rule finding of the validation engine.
type RuleFinding struct {
	RuleID   string `json:"rule_id,omitempty"`
	Code     string `json:"code"`
	Family   string `json:"family,omitempty"`
	Severity string `json:"severity"`
	Employee string `json:"employee,omitempty"`
	Message  string `json:"message"`
	LegalRef string `json:"legal_ref,omitempty"`
}

// Totals sums the differences.
type Totals struct {
	LeftOut    int `json:"left_out"`
	Extra      int `json:"extra"`
	Mismatches int `json:"mismatches"`
}
