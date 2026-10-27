// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

import "io"

// Validation rule catalogue and per-rule outcomes (workstream F). Each rule
// in the compliance engine's catalogue reports one outcome per validation
// run, so that a report says which rules ran, passed, failed, could not be
// checked (with reasons), did not apply, or were locked by the plan tier.
// Unknown, not run and unsupported never count as passed.

// Rule outcome states.
const (
	RulePassed        = "passed"         // evaluated on every applicable record; no finding above info
	RuleFailed        = "failed"         // at least one finding of severity warning or above
	RulePartial       = "partial"        // evaluated on some records and passed there; others could not be checked
	RuleNotChecked    = "not_checked"    // could not be evaluated: inputs or parameters missing (reasons given)
	RuleNotApplicable = "not_applicable" // nothing in scope the rule applies to (reason given)
	RuleLocked        = "locked"         // the rule's tier is above the plan; it ran, only counts are shown
	RuleInactive      = "inactive"       // owner active_flag = N: listed, not run
)

// RuleOutcome is the result of one catalogue rule in one validation run.
type RuleOutcome struct {
	ID            string     `json:"id"`
	Origin        string     `json:"origin"` // owner | records_extension
	Bucket        string     `json:"exception_bucket"`
	Family        string     `json:"family"`
	Category      string     `json:"category"`
	Title         string     `json:"title"`
	Tier          string     `json:"tier"`
	Status        string     `json:"status"`
	LegacyCode    string     `json:"legacy_code,omitempty"`
	Evaluations   int        `json:"evaluations"`        // records/groups the rule was evaluated on
	Passed        int        `json:"passed_evaluations"` // of which clean
	Findings      int        `json:"findings"`
	Unchecked     []string   `json:"unchecked,omitempty"` // reasons some or all records could not be checked
	Reason        string     `json:"reason,omitempty"`    // not_applicable / locked explanation
	LegalRef      string     `json:"legal_ref"`
	Provenance    Provenance `json:"provenance"`
	EffectiveFrom string     `json:"effective_from,omitempty"`
	EffectiveTo   string     `json:"effective_to,omitempty"`
}

// RuleFamilySummary counts rule outcomes for one family (or all rules).
// Rules = Passed + Failed + Partial + NotChecked + NotApplicable + Locked + Inactive,
// and Run = Passed + Failed + Partial.
type RuleFamilySummary struct {
	Family        string `json:"family"`
	Label         string `json:"label"`
	Rules         int    `json:"rules"`
	Run           int    `json:"run"`
	Passed        int    `json:"passed"`
	Failed        int    `json:"failed"`
	Partial       int    `json:"partial"`
	NotChecked    int    `json:"not_checked"`
	NotApplicable int    `json:"not_applicable"`
	Locked        int    `json:"locked"`
	Inactive      int    `json:"inactive"`
	Findings      int    `json:"findings"`
}

// RuleBlock is a finding of a rule whose owner flags stop the run or block
// registers. Registers lists the owner's registers_blocked labels; "ALL"
// blocks every register. Empty LocationID/Period = every location/period.
type RuleBlock struct {
	RuleID     string   `json:"rule_id"`
	Message    string   `json:"message"`
	FixHint    string   `json:"fix_hint,omitempty"`
	StopRun    bool     `json:"stop_run"`
	Registers  []string `json:"registers,omitempty"`
	LocationID string   `json:"location_id,omitempty"`
	Period     string   `json:"period,omitempty"`
	Employee   string   `json:"employee,omitempty"`
	FindingID  string   `json:"finding_id,omitempty"`
}

// ExceptionBucketSummary counts findings and rule outcomes per owner
// exception bucket.
type ExceptionBucketSummary struct {
	Bucket   string `json:"bucket"`
	Rules    int    `json:"rules"`
	Failed   int    `json:"failed"`
	Findings int    `json:"findings"`
}

// RestructureComponent is one earning of one employee in the Code on Wages
// s.2(y) analysis, with the treatment the engine applied to it. It carries
// the employee code only: the restructuring workbook leaves Records without
// names, bank, PAN, Aadhaar or UAN.
type RestructureComponent struct {
	Employee  string `json:"employee"`
	Period    string `json:"period"`
	Key       string `json:"key"`
	Amount    string `json:"amount"`
	Treatment string `json:"treatment"` // core | wages | excluded | excluded_outside_proviso | not_wages | outside_month
	Clause    string `json:"clause,omitempty"`
	Source    string `json:"source"` // s.2(y) definition | organisation decision | default
}

// RestructureExporter is implemented by an engine that can list the
// per-component treatment behind its restructure analysis.
type RestructureExporter interface {
	RestructureComponents(ds Dataset, period string) []RestructureComponent
}

// PlanGap is one rule family with rules outside the plan the report was run on.
type PlanGap struct {
	Family string   `json:"family"`
	Label  string   `json:"label"`
	Rules  int      `json:"rules"`
	Tiers  []string `json:"tiers"` // plans that include them
}

// CalcTrace is the calculation behind a computed (expected) value: the
// operands with where they came from and their value state, the parameters
// with rule ids and effective dates, the intermediate values, and the
// rounding stage and precision (BRD R09.08).
type CalcTrace struct {
	Formula  string         `json:"formula"`
	Operands []TraceOperand `json:"operands"`
	Params   []TraceParam   `json:"params,omitempty"`
	Steps    []TraceStep    `json:"steps,omitempty"`
	Rounding *TraceRounding `json:"rounding,omitempty"`
	Result   string         `json:"result"`
}

// TraceOperand is one input value: field, value, value state and source
// (the record's file/sheet/row and the field read).
type TraceOperand struct {
	Name   string `json:"name"`
	Field  string `json:"field"`
	Value  string `json:"value"`
	State  string `json:"state"`
	Source string `json:"source,omitempty"`
}

// TraceParam is one effective-dated parameter used.
type TraceParam struct {
	Key           string `json:"key"`
	Value         string `json:"value"`
	Unit          string `json:"unit,omitempty"`
	EffectiveFrom string `json:"effective_from,omitempty"`
	EffectiveTo   string `json:"effective_to,omitempty"`
	Status        string `json:"status"`
	Source        string `json:"source,omitempty"`
	RuleID        string `json:"rule_id,omitempty"`
}

// TraceStep is one intermediate value.
type TraceStep struct {
	Label string `json:"label"`
	Expr  string `json:"expr"`
	Value string `json:"value"`
}

// TraceRounding says where rounding happens and to what precision.
type TraceRounding struct {
	Stage     string `json:"stage"`
	Mode      string `json:"mode"`
	Precision int    `json:"precision"` // decimal places
}

// FindingMember is one employee's finding inside a grouped finding.
type FindingMember struct {
	Employee   string `json:"employee"`
	LocationID string `json:"location_id,omitempty"`
	Period     string `json:"period,omitempty"`
	Observed   string `json:"observed,omitempty"`
	Expected   string `json:"expected,omitempty"`
	Message    string `json:"message,omitempty"`
}

// GroupOptions asks for findings grouped while they are emitted (bounded
// memory): Min findings of one rule, location, period and field make a
// group; each grouped member and every individual finding is written to
// Spill as one JSON line.
type GroupOptions struct {
	Min   int
	Spill io.Writer
}

// GroupedValidator is implemented by an engine that can validate with
// streaming groups.
type GroupedValidator interface {
	ValidateGrouped(ds Dataset, locs []Location, periods []string, tier string, opt GroupOptions) (ValidationReport, error)
}
