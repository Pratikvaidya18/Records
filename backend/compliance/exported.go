package compliance

import (
	"math/big"

	"interim-registers/workforce"
)

// Exported wrappers over the exact-decimal helpers and parameter lookups, for
// packages that compute statutory outputs from the same rules (returnsout).
// They add no behaviour: every function delegates to the unexported helper
// the validator itself uses, so outputs and checks cannot drift apart.

// ParseDec parses a plain decimal string. Blank → (nil, false, nil): not
// supplied, never zero.
func ParseDec(s string) (*big.Rat, bool, error) { return parseDec(s) }

// MustDec parses a decimal constant (panics on a programming error).
func MustDec(s string) *big.Rat { return mustDec(s) }

// PercentOf returns base × pct / 100.
func PercentOf(base, pct *big.Rat) *big.Rat { return percentOf(base, pct) }

// MinRat returns the smaller of a and b (a copy).
func MinRat(a, b *big.Rat) *big.Rat { return minRat(a, b) }

// RoundHalfUp rounds half away from zero to scale decimal places.
func RoundHalfUp(r *big.Rat, scale int) *big.Rat { return roundHalfUp(r, scale) }

// CeilTo rounds up (towards +∞) to scale decimal places.
func CeilTo(r *big.Rat, scale int) *big.Rat { return ceilTo(r, scale) }

// ApplyRounding applies a named rounding policy from params.v1.json.
func ApplyRounding(r *big.Rat, policy string) *big.Rat { return applyRounding(r, policy) }

// Money formats at scale 2.
func Money(r *big.Rat) string { return money(r) }

// PeriodBounds returns the first/last day and day count of a YYYY-MM month.
func PeriodBounds(period string) (first, last string, days int, ok bool) { return periodBounds(period) }

// SlabAmount returns the slab amount for wage, gender (M/F) and month "01".."12".
func SlabAmount(p Param, wage *big.Rat, gender, month string) (*big.Rat, bool) {
	return slabAmount(p, wage, gender, month)
}

// ESIExcludedEarnings are the earning keys the validator removes from gross
// before comparing with the ESI wage ceiling (validate.go basicChecks).
var ESIExcludedEarnings = []string{"ot_wages", "bonus", "arrears", "leave_encashment"}

// EPFWages is the EPF wage of a month: basic + DA rounded half-up to the
// rupee (ECR 2.0 carries whole rupees), capped at the wage ceiling. The
// validator, the ECR file and the advisory analysis all use it, so a PF
// deduction that one accepts the others accept too.
func EPFWages(basicDA, ceiling *big.Rat) *big.Rat { return minRat(roundHalfUp(basicDA, 0), ceiling) }

// DueRuleKeys lists the calendar rule keys (returns.go) in calendar order.
func DueRuleKeys() []string {
	out := make([]string, 0, len(dueRules))
	for _, r := range dueRules {
		out = append(out, r.key)
	}
	return out
}

// DueRuleProvenance returns the provenance of a calendar rule.
func DueRuleProvenance(key string) (workforce.Provenance, bool) {
	for _, r := range dueRules {
		if r.key == key {
			return r.prov, true
		}
	}
	return workforce.Provenance{}, false
}
