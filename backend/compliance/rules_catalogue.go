// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Rule catalogue (workstream F). rules/catalogue.v1.json is the declarative
// source: the owner's 130 rules (canonical ids, flags, messages and fix
// hints, encoded from the owner's workbooks by tools/owner_rules) and
// Records' own rules (origin records_extension). Every rule names its family,
// tier, severity, legal reference, provenance, effective interval, inputs,
// parameters and implementation function.

//go:embed rules/catalogue.v1.json
var ruleCatalogueJSON []byte

//go:embed rules/params.rules.v1.json
var ruleParamsJSON []byte

// RuleFlags are the owner's run flags.
type RuleFlags struct {
	Active           bool     `json:"active"`
	StopRun          bool     `json:"stop_run"`
	RegisterBlocking bool     `json:"register_blocking"`
	RegistersBlocked []string `json:"registers_blocked"`
}

// Rule is one catalogue entry.
type Rule struct {
	ID                   string               `json:"id"`
	Origin               string               `json:"origin"` // owner | records_extension
	Family               string               `json:"family"`
	Category             string               `json:"category"` // statutory | arithmetic | logical | data_quality | cross_domain
	Title                string               `json:"title"`
	Description          string               `json:"description"`
	Tier                 string               `json:"tier"`
	Severity             string               `json:"severity"`
	OwnerSeverity        string               `json:"owner_severity,omitempty"`
	ExceptionBucket      string               `json:"exception_bucket"`
	RuleGroup            string               `json:"rule_group,omitempty"`
	Flags                RuleFlags            `json:"flags"`
	FixHint              string               `json:"fix_hint,omitempty"`
	Owner                map[string]string    `json:"owner,omitempty"`
	OwnerSource          map[string]any       `json:"owner_source,omitempty"`
	OwnerFiles           []string             `json:"owner_files,omitempty"`
	OwnerDifferences     []map[string]string  `json:"owner_differences,omitempty"`
	OwnerFlagsSource     string               `json:"owner_flags_source,omitempty"`
	LegalRef             string               `json:"legal_ref"`
	Provenance           workforce.Provenance `json:"provenance"`
	EffectiveFrom        string               `json:"effective_from"`
	EffectiveTo          string               `json:"effective_to"`
	Inputs               []string             `json:"inputs"`
	Params               []string             `json:"params"`
	AppliesWhen          map[string]any       `json:"applies_when"`
	UncheckedReason      string               `json:"unchecked_reason"`
	NotApplicableReason  string               `json:"not_applicable_reason"`
	Impl                 string               `json:"impl"`
	LegacyCode           string               `json:"legacy_code,omitempty"`
	ImplementationStatus string               `json:"implementation_status"` // implemented | not_checkable | not_applicable | payroll_engine
	StatusReason         string               `json:"status_reason,omitempty"`
	Folds                []string             `json:"folds,omitempty"`
	Interpretation       string               `json:"interpretation,omitempty"`
}

// Code is the check code findings carry: the legacy code where one exists.
func (r *Rule) Code() string {
	if r.LegacyCode != "" {
		return r.LegacyCode
	}
	return r.ID
}

// RuleCatalogue is the parsed catalogue.
type RuleCatalogue struct {
	Version string `json:"version"`
	Note    string `json:"note"`
	Rules   []Rule `json:"rules"`
}

// RuleCategoryLabels names the owner-facing top-level categories in display order.
var RuleCategoryLabels = []struct{ ID, Label string }{
	{"statutory", "Statutory"}, {"arithmetic", "Arithmetic"}, {"logical", "Logical / consistency"},
	{"data_quality", "Data quality / completeness"}, {"cross_domain", "Cross-domain"},
}

func ruleCategoryLabel(c string) string {
	for _, x := range RuleCategoryLabels {
		if x.ID == c {
			return x.Label
		}
	}
	return c
}

// RuleCountsByCategory counts rules per category and tier.
func RuleCountsByCategory() map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, r := range ruleCat.Rules {
		if out[r.Category] == nil {
			out[r.Category] = map[string]int{}
		}
		out[r.Category][r.Tier]++
	}
	return out
}

// RuleFamilyLabels names the families in display order.
var RuleFamilyLabels = []struct{ ID, Label string }{
	{"identity_master", "Identity and employee master"}, {"arithmetic", "Arithmetic"}, {"logical_dates", "Logic and dates"},
	{"attendance_time", "Attendance and working time"}, {"wages_minimum", "Minimum wages"}, {"wages_payment", "Payment of wages"},
	{"deductions_fines", "Deductions and fines"}, {"pf_epf", "Provident fund (EPF)"}, {"esi", "ESI"}, {"professional_tax", "Professional tax"},
	{"lwf", "Labour welfare fund"}, {"bonus", "Bonus"}, {"gratuity", "Gratuity"}, {"maternity", "Maternity"}, {"leave", "Leave"},
	{"overtime_hours", "Overtime"}, {"equal_remuneration", "Equal remuneration"}, {"contract_labour", "Contract labour"},
	{"migrant", "Inter-State migrant workmen"}, {"child_adolescent", "Child and adolescent labour"}, {"women_night_shift", "Women and night work"},
	{"code_on_wages_definition", "Code on Wages wage definition"}, {"register_completeness", "Register completeness"},
	{"returns_reconciliation", "Returns and reconciliation"}, {"cross_period_anomaly", "Anomalies and risk"}, {"data_quality", "Data quality"},
}

var (
	ruleCat      = mustRuleCatalogue()
	ruleByID     = map[string]*Rule{}
	ruleByCode   = map[string]*Rule{}
	ruleParamReg = mustRuleParams()
)

func mustRuleCatalogue() RuleCatalogue {
	var c RuleCatalogue
	dec := json.NewDecoder(strings.NewReader(string(ruleCatalogueJSON)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		panic(fmt.Errorf("compliance: rules/catalogue.v1.json: %w", err))
	}
	return c
}

func mustRuleParams() *Registry {
	r, err := LoadRegistry(ruleParamsJSON)
	if err != nil {
		panic(fmt.Errorf("compliance: rules/params.rules.v1.json: %w", err))
	}
	return r
}

func init() {
	for i := range ruleCat.Rules {
		r := &ruleCat.Rules[i]
		ruleByID[r.ID] = r
		ruleByCode[r.Code()] = r
	}
	// The legacy CheckInfo catalogue (advisory, README) is derived from the rule catalogue.
	Catalogue = nil
	for i := range ruleCat.Rules {
		r := &ruleCat.Rules[i]
		Catalogue = append(Catalogue, CheckInfo{Code: r.Code(), Tier: r.Tier, Title: r.Title, Inputs: strings.Join(r.Inputs, ", "), Remedy: r.FixHint, Rule: r.Provenance})
	}
	catalogueByCode = map[string]CheckInfo{}
	for _, c := range Catalogue {
		catalogueByCode[c.Code] = c
	}
}

// Rules returns a copy of the catalogue.
func Rules() RuleCatalogue {
	c := ruleCat
	c.Rules = append([]Rule(nil), ruleCat.Rules...)
	return c
}

// RuleByID returns one rule.
func RuleByID(id string) (Rule, bool) {
	r, ok := ruleByID[id]
	if !ok {
		return Rule{}, false
	}
	return *r, true
}

// RuleParams exposes the rule parameter registry (read-only).
func RuleParams() *Registry { return ruleParamReg }

// RuleCountsByTier counts runnable (active, implemented) rules per tier and
// cumulatively per plan (a plan includes every lower tier).
func RuleCountsByTier() (own map[string]int, cumulative map[string]int) {
	own, cumulative = map[string]int{}, map[string]int{}
	for _, r := range ruleCat.Rules {
		own[r.Tier]++
	}
	run := 0
	for _, t := range tierOrder {
		run += own[t]
		cumulative[t] = run
	}
	return own, cumulative
}

func ruleFamilyLabel(f string) string {
	for _, x := range RuleFamilyLabels {
		if x.ID == f {
			return x.Label
		}
	}
	return f
}

// rp looks up a rule parameter: the engine registry first (so overlays and
// tests can supply or override it), then the rule parameter file.
func (e *Engine) rp(key, jur, cat, date string) (Param, bool) {
	if p, ok := e.reg.Lookup(key, jur, cat, date); ok {
		return p, true
	}
	return ruleParamReg.Lookup(key, jur, cat, date)
}

func ruleSortedIDs() []string {
	ids := make([]string, 0, len(ruleByID))
	for id := range ruleByID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
