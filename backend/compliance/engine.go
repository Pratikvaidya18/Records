// Package compliance implements workforce.Compliance: the effective-dated
// labour-law parameter registry, tiered validation of month records, the
// Code on Wages s.2(y) restructuring analysis and format applicability.
//
// All money arithmetic uses math/big.Rat on decimal strings. Blank values are
// "not supplied" and are never treated as zero. Every rule and parameter
// carries a workforce.Provenance with an honest status.
package compliance

import (
	"fmt"
	"regexp"
	"time"

	"interim-registers/workforce"
)

// Regimes returned by Regime.
const (
	RegimePreCode    = "pre_code"
	RegimeLabourCode = "labour_code"
	RegimeTransition = "transition"
	RegimeUnknown    = "unknown"
)

// Engine implements workforce.Compliance.
type Engine struct {
	reg          *Registry
	commencement string // YYYY-MM-DD
	// cls holds an organisation's s.2(y) component decisions
	// (WithWageClassification); nil uses the documented defaults.
	cls map[string]workforce.WageComponentClass
	// masters holds the organisation's validation masters (WithMasters); nil = none recorded.
	masters *workforce.OrgMasters
	// ruleOverlay is published metadata for existing catalogue rules
	// (WithRuleOverlays). Nil uses the embedded catalogue as-is. The
	// embedded catalogue (ruleCat) is never mutated.
	ruleOverlay map[string]RuleOverlay
}

var _ workforce.Compliance = (*Engine)(nil)

// New loads the embedded params.v1.json.
func New() (*Engine, error) {
	reg, err := LoadRegistry(paramsJSON)
	if err != nil {
		return nil, err
	}
	return NewWithRegistry(reg)
}

// MustNew is New for package-level wiring; it panics on a broken embedded file.
func MustNew() *Engine {
	e, err := New()
	if err != nil {
		panic(err)
	}
	return e
}

// NewWithRegistry builds an engine over a caller-supplied registry (tests, overrides).
func NewWithRegistry(reg *Registry) (*Engine, error) {
	p, ok := reg.Lookup("labour_codes.commencement", "Central", "", "9999-12-31")
	if !ok || !isDate(p.Value) {
		return nil, fmt.Errorf("compliance: labour_codes.commencement missing")
	}
	return &Engine{reg: reg, commencement: p.Value}, nil
}

// WithRuleOverlays returns a shallow copy of e that applies in when a
// catalogue rule runs. Unknown rule ids are ignored. e is not modified and
// the embedded catalogue is not modified. New is unchanged.
func (e *Engine) WithRuleOverlays(in map[string]RuleOverlay) *Engine {
	if e == nil {
		return nil
	}
	cp := *e
	cp.ruleOverlay = normalizeRuleOverlays(in)
	return &cp
}

// Registry exposes the parameter registry (read-only use).
func (e *Engine) Registry() *Registry { return e.reg }

// Commencement returns the Labour Codes commencement date and its provenance
// (for GET /regime).
func (e *Engine) Commencement() (string, workforce.Provenance) {
	p, _ := e.reg.Lookup("labour_codes.commencement", "Central", "", "9999-12-31")
	return p.Value, p.Provenance
}

// Parameters returns all parameters in force on date YYYY-MM-DD (GET /parameters).
func (e *Engine) Parameters(date string) []workforce.ParamUse { return e.reg.At(date) }

// ---------- dates ----------

var periodRe = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func isDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// periodBounds returns the first and last day (YYYY-MM-DD) and day count of a YYYY-MM wage month.
func periodBounds(period string) (first, last string, days int, ok bool) {
	if !periodRe.MatchString(period) {
		return "", "", 0, false
	}
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return "", "", 0, false
	}
	end := t.AddDate(0, 1, -1)
	return t.Format("2006-01-02"), end.Format("2006-01-02"), end.Day(), true
}

func nextPeriod(p string) string {
	t, _ := time.Parse("2006-01", p)
	return t.AddDate(0, 1, 0).Format("2006-01")
}

// Regime classifies a wage month (YYYY-MM): pre_code if it ends before the
// Labour Codes commencement, labour_code if it starts on/after it, and
// transition if the commencement falls inside the month (2025-11).
func (e *Engine) Regime(period string) string {
	first, last, _, ok := periodBounds(period)
	if !ok {
		return RegimeUnknown
	}
	switch {
	case last < e.commencement:
		return RegimePreCode
	case first >= e.commencement:
		return RegimeLabourCode
	default:
		return RegimeTransition
	}
}

// ---------- tiers ----------

var tierRank = map[string]int{
	workforce.TierFree: 0, workforce.TierBasic: 1, workforce.TierPremium: 2, workforce.TierPlatinum: 3,
}

var tierOrder = []string{workforce.TierFree, workforce.TierBasic, workforce.TierPremium, workforce.TierPlatinum}
