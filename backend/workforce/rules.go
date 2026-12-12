// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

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
	// Effective catalogue settings for this run (catalogue plus any
	// published overlay): severity, the owner register-blocking flag, and
	// whether a failure withholds a register. Overlaid is true when a
	// published overlay changed this rule for the run.
	Severity          string `json:"severity,omitempty"`
	RegisterBlocking  bool   `json:"register_blocking,omitempty"`
	WithholdsRegister bool   `json:"withholds_register,omitempty"`
	Overlaid          bool   `json:"overlaid,omitempty"`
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
	Statutory  bool     `json:"statutory,omitempty"` // a statute check; starter anomalies are not statutory
	Tier       string   `json:"tier,omitempty"`
	Registers  []string `json:"registers,omitempty"`
	LocationID string   `json:"location_id,omitempty"`
	Period     string   `json:"period,omitempty"`
	Employee   string   `json:"employee,omitempty"`
	FindingID  string   `json:"finding_id,omitempty"`
	// Withholds is the engine's catalogue-driven decision that this block
	// withholds the registers it names (statutory tier, register-blocking,
	// not an advisory-only anomaly). print_anyway still prints them.
	Withholds bool `json:"withholds,omitempty"`
	// AdvisoryOnly is the catalogue advisory_only flag of the rule.
	AdvisoryOnly bool `json:"advisory_only,omitempty"`
}

// ExceptionBucketSummary counts findings and rule outcomes per owner
// exception bucket.
type ExceptionBucketSummary struct {
	Bucket   string `json:"bucket"`
	Rules    int    `json:"rules"`
	Failed   int    `json:"failed"`
	Findings int    `json:"findings"`
}
