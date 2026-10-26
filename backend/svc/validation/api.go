// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package validation is the validation service (/svc/validation/v1): the
// Records validation engine (compliance, workstream F) behind the service
// framework, for Records and other ComplyMgmt modules. The plan tier comes
// only from the caller's verified entitlement (D-020 tiers).
package validation

import "interim-registers/workforce"

// Request is the input of validate.
type Request struct {
	// Dataset is a canonical Records dataset; or give Upload.
	Dataset *workforce.Dataset `json:"dataset,omitempty"`
	// Upload is a mapped upload: a table and the field each column maps to.
	Upload    *MappedUpload        `json:"upload,omitempty"`
	Locations []workforce.Location `json:"locations"`
	Periods   []string             `json:"periods,omitempty"` // YYYY-MM; empty: every period in the data
	// SamplesPerGroup bounds the samples returned per finding group (default 5, max 50).
	SamplesPerGroup int `json:"samples_per_group,omitempty"`
	// IncludeTraces returns the calculation trace of each sample.
	IncludeTraces bool `json:"include_traces,omitempty"`
}

// MappedUpload is a table whose columns are mapped to Records fields:
// "month.<field>" (employee_code, location_id, period, gross, net_paid,
// days_payable, …), "earn.<key>", "deduct.<key>" and "emp.<field>" (name,
// uan, esi_no, gender, doj, designation, skill_category, …). Unmapped
// columns are ignored.
type MappedUpload struct {
	Columns []string          `json:"columns"`
	Rows    [][]string        `json:"rows"`
	Mapping map[string]string `json:"mapping"` // column → field
}

// Response is the result of validate.
type Response struct {
	Tier    string   `json:"tier"`
	Regime  string   `json:"regime"`
	Summary Summary  `json:"summary"`
	Groups  []Group  `json:"groups"`
	NotRun  []NotRun `json:"not_run"` // checks above the caller's tier (D-020: stated plainly)
	// Unchecked lists checks that could not run on this data, and why.
	Unchecked  []string             `json:"unchecked"`
	Parameters []workforce.ParamUse `json:"parameters"`
	// Remarks is a plain-text summary for an external tool's remarks field.
	Remarks string `json:"remarks"`
}

// Summary counts the findings.
type Summary struct {
	Records      int            `json:"records"`
	Employees    int            `json:"employees"`
	ChecksRun    int            `json:"checks_run"`
	ChecksPassed int            `json:"checks_passed"`
	Findings     int            `json:"findings"`
	BySeverity   map[string]int `json:"by_severity"`
	Blocking     int            `json:"blocking"`
	RunBlocked   bool           `json:"run_blocked"`
}

// Group is the findings of one check (and rule, location, period, field, severity).
type Group struct {
	Code       string   `json:"code"`
	RuleID     string   `json:"rule_id,omitempty"`
	Family     string   `json:"family,omitempty"`
	Category   string   `json:"category,omitempty"`
	Severity   string   `json:"severity"`
	Tier       string   `json:"tier"`
	Blocking   bool     `json:"blocking"`
	Field      string   `json:"field,omitempty"`
	Message    string   `json:"message"`
	Remedy     string   `json:"remedy,omitempty"`
	Citation   Citation `json:"citation"`
	Count      int      `json:"count"`
	Employees  []string `json:"employees"`
	Cause      string   `json:"cause,omitempty"` // column_not_mapped | column_empty | data
	Samples    []Sample `json:"samples"`
	Truncated  bool     `json:"samples_truncated"`
	LocationID string   `json:"location_id,omitempty"`
	Period     string   `json:"period,omitempty"`
}

// Citation is the legal and source basis of a finding.
type Citation struct {
	LegalRef      string `json:"legal_ref,omitempty"`
	Source        string `json:"source,omitempty"`
	Status        string `json:"status,omitempty"` // provenance status of the rule
	EffectiveFrom string `json:"effective_from,omitempty"`
	EffectiveTo   string `json:"effective_to,omitempty"`
}

// Sample is one finding of a group.
type Sample struct {
	Employee   string               `json:"employee,omitempty"`
	LocationID string               `json:"location_id,omitempty"`
	Period     string               `json:"period,omitempty"`
	Observed   string               `json:"observed,omitempty"`
	Expected   string               `json:"expected,omitempty"`
	Message    string               `json:"message"`
	Trace      *workforce.CalcTrace `json:"trace,omitempty"` // with value states of each operand
}

// NotRun is a rule family the caller's tier does not include.
type NotRun struct {
	Tier  string `json:"tier"`
	Rules int    `json:"rules"`
	Note  string `json:"note"`
}
