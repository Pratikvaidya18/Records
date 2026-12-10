package compliance

import (
	"math/big"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// MWDaysPerMonth is the factor between a daily and a monthly minimum wage
// when an organisation row gives only one of them (team gaps D9: 26 days,
// the factor the app already uses for the daily rate under PAY-007).
const MWDaysPerMonth = 26

// OrgMWRates returns an organisation MW_Rate_Master row's daily and monthly
// rates as plain decimals with 2 places. When only one is entered the other
// is worked out on MWDaysPerMonth days and derived names it ("daily" or
// "monthly"); a value is never invented when neither is entered.
func OrgMWRates(r workforce.MWRate) (daily, monthly, derived string) {
	d, dok, derr := parseDec(r.MWRateDaily)
	m, mok, merr := parseDec(r.MWRateMonthly)
	dok, mok = dok && derr == nil && d.Sign() > 0, mok && merr == nil && m.Sign() > 0
	switch {
	case dok && mok:
		return strings.TrimSpace(r.MWRateDaily), strings.TrimSpace(r.MWRateMonthly), ""
	case dok:
		return strings.TrimSpace(r.MWRateDaily), new(big.Rat).Mul(d, big.NewRat(MWDaysPerMonth, 1)).FloatString(2), "monthly"
	case mok:
		return new(big.Rat).Quo(m, big.NewRat(MWDaysPerMonth, 1)).FloatString(2), strings.TrimSpace(r.MWRateMonthly), "daily"
	}
	return "", "", ""
}

// orgMWMonthly is the monthly figure the minimum-wage check uses for an
// organisation row (entered, or daily × 26 when only the daily is entered).
func orgMWMonthly(r workforce.MWRate) (*big.Rat, string, bool) {
	_, m, derived := OrgMWRates(r)
	v, ok, err := parseDec(m)
	if err != nil || !ok {
		return nil, "", false
	}
	return v, derived, true
}

// OrgMWShopsSchedule reports whether an organisation row's scheduled
// employment is the shops and commercial establishments schedule.
func OrgMWShopsSchedule(sched string) bool {
	l := strings.ToLower(sched)
	return strings.Contains(l, "shop") || strings.Contains(l, "commercial")
}

// OrgMWRowApplies is the one lookup rule the minimum-wage check and the
// notice wage-rate table share for organisation rows: same state; a zoned
// row needs the location's own minimum-wage zone; a row naming a scheduled
// employment applies to shop locations when it is the shops schedule and to
// the other locations otherwise; in force on date. District is not a key
// (D10).
func OrgMWRowApplies(r workforce.MWRate, loc workforce.Location, date string) bool {
	if ruleStateKey(r.State) != ruleStateKey(loc.State) {
		return false
	}
	if strings.TrimSpace(r.Zone) != "" && ruleZoneKey(r.Zone) != ruleZoneKey(loc.MWZone) {
		return false
	}
	if strings.TrimSpace(r.ScheduledEmployment) != "" && OrgMWShopsSchedule(r.ScheduledEmployment) != ruleHasType(&loc, "shop", "commercial") {
		return false
	}
	return r.EffectiveFrom != "" && r.EffectiveFrom <= date && (r.EffectiveTo == "" || r.EffectiveTo >= date)
}

// MWZonesKnown lists the minimum-wage zones known for a state: the zones of
// the organisation's rows and of the owner's minimum-wage table. Empty when
// none is known (the zone is then free text).
func MWZonesKnown(state string, org []workforce.MWRate) []string {
	seen := map[string]bool{}
	var out []string
	add := func(z string) {
		z = strings.TrimSpace(z)
		if z == "" || seen[ruleZoneKey(z)] {
			return
		}
		seen[ruleZoneKey(z)] = true
		out = append(out, z)
	}
	for _, r := range org {
		if ruleStateKey(r.State) == ruleStateKey(state) {
			add(r.Zone)
		}
	}
	for _, e := range ruleMWByST[ruleStateKey(state)] {
		if e.SkillCategory != "" {
			add(e.Zone)
		}
	}
	sort.Strings(out)
	return out
}

// MWZonedStates lists every state for which a zone is known, with its zones.
func MWZonedStates(org []workforce.MWRate) map[string][]string {
	states := map[string]string{}
	for _, r := range org {
		states[ruleStateKey(r.State)] = strings.TrimSpace(r.State)
	}
	for s := range RuleMWStates() {
		if _, ok := states[ruleStateKey(s)]; !ok {
			states[ruleStateKey(s)] = s
		}
	}
	out := map[string][]string{}
	for _, s := range states {
		if zs := MWZonesKnown(s, org); len(zs) > 0 {
			out[s] = zs
		}
	}
	return out
}
