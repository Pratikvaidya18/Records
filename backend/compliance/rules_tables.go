// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Owner tables encoded by tools/owner_data/extract_tables.py from the
// owner's minimum-wage, LWF, leave-policy and NFH workbooks. Every entry is
// owner_supplied_unverified and cites its source file, sheet and row.

//go:embed rules/params.minwage.v2.json
var ruleMWJSON []byte

//go:embed rules/lwf.v2.json
var ruleLWFJSON []byte

//go:embed rules/leave.v2.json
var ruleLeaveJSON []byte

//go:embed rules/nfh.v2.json
var ruleNFHJSON []byte

// leave_acts.v1.json: per-state leave values read from each state's Act
// text, applied over the owner's Leave Policy Matrix (leave.v2.json).
//
//go:embed rules/leave_acts.v1.json
var ruleLeaveActsJSON []byte

type ruleLeaveAct struct {
	State      string                     `json:"state"`
	Act        string                     `json:"act"`
	Section    string                     `json:"section"`
	SourceURL  string                     `json:"source_url"`
	SourceType string                     `json:"source_type"`
	VerifiedOn string                     `json:"verified_on"`
	Research   string                     `json:"research_status"`
	MatrixRow  int                        `json:"owner_matrix_row"`
	Set        map[string]json.RawMessage `json:"set"`
	Note       string                     `json:"note"`
}

type ruleSrcRef struct {
	FileRef int    `json:"file_ref"`
	Sheet   string `json:"sheet"`
	Row     int    `json:"row"`
}

// RuleMWEntry is one owner minimum-wage row.
type RuleMWEntry struct {
	ID                  string       `json:"id"`
	State               string       `json:"state"`
	Zone                string       `json:"zone"`
	ScheduledEmployment string       `json:"scheduled_employment"`
	Category            string       `json:"category"`
	SkillCategory       string       `json:"skill_category"`
	EffectiveFrom       string       `json:"effective_from"`
	EffectiveTo         string       `json:"effective_to"`
	EffectiveToBasis    string       `json:"effective_to_basis"`
	EffectiveFromBasis  string       `json:"effective_from_basis"`
	Monthly             float64      `json:"mw_rate_monthly"`
	Daily               float64      `json:"mw_rate_daily"`
	RateBasis           string       `json:"rate_basis"`
	BasicMonthly        float64      `json:"basic_monthly"`
	VDAMonthly          float64      `json:"vda_monthly"`
	Source              ruleSrcRef   `json:"source"`
	AlsoIn              []ruleSrcRef `json:"also_in"`
	Conflict            string       `json:"conflict"`
	PDFCheck            []struct {
		PDF    string `json:"pdf"`
		Result string `json:"result"`
	} `json:"pdf_check"`
	file string
}

type ruleMWDoc struct {
	Version string `json:"version"`
	Files   []struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
	Entries []RuleMWEntry `json:"entries"`
}

// RuleLWFState is one owner LWF row.
type RuleLWFState struct {
	State           string   `json:"state"`
	StateLabel      string   `json:"state_label"`
	Applicable      bool     `json:"applicable"`
	Frequency       string   `json:"frequency"`
	Employee        *float64 `json:"employee_contribution"`
	Employer        *float64 `json:"employer_contribution"`
	DeductionMonths []int    `json:"deduction_months"`
	WhenToDeduct    string   `json:"when_to_deduct"`
	PaymentDeadline string   `json:"payment_deadline"`
	Applicability   string   `json:"applicability"`
	EmployeesCover  string   `json:"employees_covered"`
	Source          struct {
		File  string `json:"file"`
		Sheet string `json:"sheet"`
		Row   int    `json:"row"`
		Label string `json:"label"`
	} `json:"source"`
	Provenance workforce.Provenance `json:"provenance"`
}

type ruleLWFDoc struct {
	States    []RuleLWFState `json:"states"`
	Earlier   []RuleLWFState `json:"earlier"`
	Conflicts []struct {
		State   string     `json:"state"`
		Current []*float64 `json:"current"`
		Earlier []*float64 `json:"earlier"`
	} `json:"conflicts"`
}

// RuleLeaveState is one owner leave-policy row.
type RuleLeaveState struct {
	State           string               `json:"state"`
	StateLabel      string               `json:"state_label"`
	SickLeave       *float64             `json:"sick_leave_days"`
	CasualLeave     *float64             `json:"casual_leave_days"`
	EarnedLeave     *float64             `json:"earned_leave_days"`
	EarnedRemarks   string               `json:"earned_leave_remarks"`
	CarryForwardMax *float64             `json:"el_carry_forward_max"`
	Annual          bool                 `json:"earned_leave_is_annual"`
	Provenance      workforce.Provenance `json:"provenance"`
	// Set from rules/leave_acts.v1.json where the state's Act text was read.
	Basis           string   `json:"-"` // per_days_worked | per_year ("" = owner matrix only)
	DaysPerLeaveDay string   `json:"-"` // per_days_worked: N days worked per day of EL
	EligibilityDays *int     `json:"-"` // qualifying days in the year (informational; monthly data cannot test it)
	SickOrCasual    *float64 `json:"-"` // a single combined sick-or-casual leave allowance (Delhi s.22(1)(b))
	DedicatedRule   string   `json:"-"` // a state rule (STAT-106/107) checks this state's accrual instead of LEAV-084
	ActVerified     bool     `json:"-"`
}

// RuleNFHState is one owner NFH row.
type RuleNFHState struct {
	State         string               `json:"state"`
	StateLabel    string               `json:"state_label"`
	Act           string               `json:"act"`
	FixedDates    []string             `json:"fixed_dates"` // MM-DD
	Additional    int                  `json:"additional_festival_holidays"`
	Total         *int                 `json:"total_holidays"`
	IfWorking     string               `json:"if_working_on_holiday"`
	Provenance    workforce.Provenance `json:"provenance"`
	MandatoryText string               `json:"mandatory_holidays_text"`
}

var (
	ruleMW     = mustRuleMW()
	ruleMWByST = map[string][]*RuleMWEntry{}
	ruleLWF    ruleLWFDoc
	ruleLeave  struct {
		States []RuleLeaveState `json:"states"`
	}
	ruleNFH struct {
		States []RuleNFHState `json:"states"`
	}
)

func mustRuleMW() ruleMWDoc {
	var d ruleMWDoc
	if err := json.Unmarshal(ruleMWJSON, &d); err != nil {
		panic(fmt.Errorf("compliance: params.minwage.v2.json: %w", err))
	}
	for i := range d.Entries {
		e := &d.Entries[i]
		if e.Source.FileRef < len(d.Files) {
			e.file = d.Files[e.Source.FileRef].Path
		}
	}
	return d
}

func init() {
	for i := range ruleMW.Entries {
		e := &ruleMW.Entries[i]
		ruleMWByST[ruleStateKey(e.State)] = append(ruleMWByST[ruleStateKey(e.State)], e)
	}
	for _, x := range []struct {
		b []byte
		v any
		n string
	}{{ruleLWFJSON, &ruleLWF, "lwf.v2.json"}, {ruleLeaveJSON, &ruleLeave, "leave.v2.json"}, {ruleNFHJSON, &ruleNFH, "nfh.v2.json"}} {
		if err := json.Unmarshal(x.b, x.v); err != nil {
			panic(fmt.Errorf("compliance: %s: %w", x.n, err))
		}
	}
	if err := applyLeaveActs(ruleLeaveActsJSON); err != nil {
		panic(fmt.Errorf("compliance: leave_acts.v1.json: %w", err))
	}
}

// applyLeaveActs overlays the Act-verified values on the owner leave table.
// Only the fields named in "set" change; states without an Act row keep the
// owner value and are marked not verified.
func applyLeaveActs(b []byte) error {
	var d struct {
		Version string         `json:"version"`
		Note    string         `json:"note"`
		States  []ruleLeaveAct `json:"states"`
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, a := range d.States {
		l := ruleLeaveFor(a.State)
		if l == nil {
			return fmt.Errorf("%s: not in leave.v2.json", a.State)
		}
		if seen[a.State] || a.SourceURL == "" || a.Act == "" || a.Section == "" {
			return fmt.Errorf("%s: duplicate row or missing act/section/source_url", a.State)
		}
		seen[a.State] = true
		var changed []string
		for _, k := range ruleSortedKeys(a.Set) {
			raw := a.Set[k]
			var err error
			switch k {
			case "el_basis":
				err = json.Unmarshal(raw, &l.Basis)
			case "el_days_worked_per_day":
				err = json.Unmarshal(raw, &l.DaysPerLeaveDay)
			case "earned_leave_days":
				err = json.Unmarshal(raw, &l.EarnedLeave)
			case "earned_leave_is_annual":
				err = json.Unmarshal(raw, &l.Annual)
			case "el_eligibility_days":
				err = json.Unmarshal(raw, &l.EligibilityDays)
			case "el_carry_forward_max":
				err = json.Unmarshal(raw, &l.CarryForwardMax)
			case "sick_leave_days":
				err = json.Unmarshal(raw, &l.SickLeave)
			case "casual_leave_days":
				err = json.Unmarshal(raw, &l.CasualLeave)
			case "sick_or_casual_leave_days":
				err = json.Unmarshal(raw, &l.SickOrCasual)
			case "dedicated_rule":
				err = json.Unmarshal(raw, &l.DedicatedRule)
			default:
				err = fmt.Errorf("unknown field %q", k)
			}
			if err != nil {
				return fmt.Errorf("%s.%s: %w", a.State, k, err)
			}
			changed = append(changed, k)
		}
		if l.Basis == "" && l.Annual && l.EarnedLeave != nil {
			l.Basis = "per_year"
		}
		if l.Basis == "per_days_worked" {
			if v, ok, err := parseDec(l.DaysPerLeaveDay); err != nil || !ok || v.Sign() <= 0 {
				return fmt.Errorf("%s: bad el_days_worked_per_day %q", a.State, l.DaysPerLeaveDay)
			}
		}
		l.ActVerified = true
		note := fmt.Sprintf("%s source (%s). Owner matrix row %d.", a.SourceType, a.Research, a.MatrixRow)
		if len(changed) > 0 {
			note += " Act values replace the matrix for: " + strings.Join(changed, ", ") + "."
		}
		if a.Note != "" {
			note += " " + a.Note
		}
		l.Provenance = workforce.Provenance{
			Source: fmt.Sprintf("%s %s (%s), read %s", a.Act, a.Section, a.SourceURL, a.VerifiedOn),
			Status: "corroborated_secondary",
			Note:   note,
		}
	}
	for i := range ruleLeave.States {
		l := &ruleLeave.States[i]
		if !l.ActVerified {
			l.Provenance.Note = strings.TrimSpace(l.Provenance.Note + " Act text not verified (source not found, 10 Dec 2026).")
		}
	}
	return nil
}

// RuleMWStates lists the states with owner minimum-wage rows (coverage report).
func RuleMWStates() map[string]int {
	out := map[string]int{}
	for _, es := range ruleMWByST {
		out[es[0].State] = len(es)
	}
	return out
}

// RuleMWEntries returns the owner rows for a state (all when state is ""), for the MW_Rate_Master seed.
func RuleMWEntries(state string) []RuleMWEntry {
	var out []RuleMWEntry
	for _, e := range ruleMW.Entries {
		if state == "" || ruleStateKey(e.State) == ruleStateKey(state) {
			out = append(out, e)
		}
	}
	return out
}

// RuleMWSourceFile names the owner file of an entry.
func (e RuleMWEntry) SourceFile() string { return e.file }

// RuleLWFTable, RuleLeaveTable and RuleNFHTable expose the owner tables (coverage, UI).
func RuleLWFTable() []RuleLWFState     { return ruleLWF.States }
func RuleLeaveTable() []RuleLeaveState { return ruleLeave.States }
func RuleNFHTable() []RuleNFHState     { return ruleNFH.States }

// SameState reports whether two state names denote the same state or UT:
// the location records and the format catalogue use "New Delhi", the owner's
// tables and several researched sheets use "Delhi" (AI-R-03, AI-T-03).
func SameState(a, b string) bool { return ruleStateKey(a) == ruleStateKey(b) }

// stateIn reports whether set holds state under any of its spellings.
func stateIn(set map[string]bool, state string) bool {
	if set[state] {
		return true
	}
	for k, v := range set {
		if v && SameState(k, state) {
			return true
		}
	}
	return false
}

func ruleStateKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "&", "and")
	if s == "new delhi" || s == "nct of delhi" {
		return "delhi"
	}
	return s
}

func ruleLWFFor(state string) (*RuleLWFState, *RuleLWFState) {
	var cur, old *RuleLWFState
	for i := range ruleLWF.States {
		if ruleStateKey(ruleLWF.States[i].State) == ruleStateKey(state) && cur == nil {
			cur = &ruleLWF.States[i]
		}
	}
	for i := range ruleLWF.Earlier {
		if ruleStateKey(ruleLWF.Earlier[i].State) == ruleStateKey(state) && old == nil {
			old = &ruleLWF.Earlier[i]
		}
	}
	return cur, old
}

func ruleLeaveFor(state string) *RuleLeaveState {
	for i := range ruleLeave.States {
		if ruleStateKey(ruleLeave.States[i].State) == ruleStateKey(state) {
			return &ruleLeave.States[i]
		}
	}
	return nil
}

func ruleNFHFor(state string) *RuleNFHState {
	for i := range ruleNFH.States {
		if ruleStateKey(ruleNFH.States[i].State) == ruleStateKey(state) {
			return &ruleNFH.States[i]
		}
	}
	return nil
}

var ruleZoneRe = regexp.MustCompile(`(?i)^\s*(zone)?\s*[-:]?\s*`)

// ruleZoneKey normalises "Zone - I", "Zone -1", "zone 1", "I" to "1"; "Zone A" to "a".
func ruleZoneKey(z string) string {
	z = strings.ToLower(ruleZoneRe.ReplaceAllString(strings.TrimSpace(z), ""))
	z = strings.TrimSpace(z)
	roman := map[string]string{"i": "1", "ii": "2", "iii": "3", "iv": "4", "v": "5"}
	if r, ok := roman[z]; ok {
		return r
	}
	return z
}

// ruleSchedShops asks ruleMWLookup to prefer shops-and-commercial rows.
const ruleSchedShops = "\x00shops"

// ruleMWFloor is the minimum-wage floor that applies to one record.
type ruleMWFloor struct {
	monthly   *big.Rat
	entries   []string // contributing row ids
	n         int      // candidate rows considered
	exact     bool     // a single row (or rows with one value) matched zone, skill/designation
	conflict  string   // conflict ids among the candidates
	source    workforce.Provenance
	note      string
	zoneKnown bool
}

// ruleMWLookup finds the owner minimum-wage rows for a state, zone, skill or
// designation on a date. Candidates are the latest effective rows of each
// category covering date; zone and skill/designation narrow them when known.
// The floor is the lowest monthly rate among the remaining candidates, so a
// shortfall against it is a shortfall under every candidate. ok=false when
// the state has no row in force on date.
func ruleMWLookup(state, zone, skill, designation, sched, date string) (ruleMWFloor, bool) {
	es := ruleMWByST[ruleStateKey(state)]
	// Only notifications of the current cycle: rows effective within six
	// months of the state's latest notification on or before date (older
	// matrices carry other category labels and would otherwise linger).
	latestFrom := ""
	for _, e := range es {
		if e.EffectiveFrom != "" && e.EffectiveFrom <= date && e.EffectiveFrom > latestFrom {
			latestFrom = e.EffectiveFrom
		}
	}
	cutoff := ""
	if latestFrom != "" {
		if t, ok := ruleDate(latestFrom); ok {
			cutoff = t.AddDate(0, -6, 0).Format("2006-01-02")
		}
	}
	type key struct{ zone, sched, cat string }
	latest := map[key][]*RuleMWEntry{}
	for _, e := range es {
		if e.EffectiveFrom == "" || e.EffectiveFrom > date || e.EffectiveFrom < cutoff || (e.EffectiveTo != "" && e.EffectiveTo < date) || e.Monthly <= 0 {
			continue
		}
		k := key{ruleZoneKey(e.Zone), strings.ToLower(e.ScheduledEmployment), strings.ToLower(e.Category)}
		cur := latest[k]
		if len(cur) == 0 || e.EffectiveFrom > cur[0].EffectiveFrom {
			latest[k] = []*RuleMWEntry{e}
		} else if e.EffectiveFrom == cur[0].EffectiveFrom {
			latest[k] = append(cur, e)
		}
	}
	if len(latest) == 0 {
		return ruleMWFloor{}, false
	}
	var cands []*RuleMWEntry
	for _, v := range latest {
		cands = append(cands, v...)
	}
	f := ruleMWFloor{}
	filter := func(keep func(*RuleMWEntry) bool) {
		var out []*RuleMWEntry
		for _, c := range cands {
			if keep(c) {
				out = append(out, c)
			}
		}
		if len(out) > 0 {
			cands = out
		}
	}
	if zk := ruleZoneKey(zone); zk != "" {
		before := len(cands)
		filter(func(c *RuleMWEntry) bool { return c.Zone == "" || ruleZoneKey(c.Zone) == zk })
		f.zoneKnown = len(cands) < before || before == len(cands)
	}
	switch sched {
	case "":
	case ruleSchedShops:
		// shops and commercial establishments: prefer the S&E schedule/table when the state has one
		filter(func(c *RuleMWEntry) bool {
			t := strings.ToLower(c.ScheduledEmployment + " " + c.Category)
			return strings.Contains(t, "shops & commercial") || strings.Contains(t, "shops and commercial") || strings.Contains(t, "shops & establishment") || strings.Contains(t, "shops and establishment")
		})
	default:
		filter(func(c *RuleMWEntry) bool { return strings.EqualFold(c.ScheduledEmployment, sched) })
	}
	byDesig := false
	if d := strings.ToLower(strings.TrimSpace(designation)); d != "" {
		var out []*RuleMWEntry
		for _, c := range cands {
			if strings.Contains(strings.ToLower(c.Category), d) {
				out = append(out, c)
			}
		}
		if len(out) > 0 {
			cands, byDesig = out, true
		}
	}
	if skill != "" && !byDesig {
		filter(func(c *RuleMWEntry) bool { return c.SkillCategory == skill })
	}
	// Equal monthly rates are ordered by category then id, so the row that
	// names the rate (and its label) is the same on every call: the notice
	// data screen and the printed notice show one label (team gaps item 10).
	sort.Slice(cands, func(a, b int) bool {
		if cands[a].Monthly != cands[b].Monthly {
			return cands[a].Monthly < cands[b].Monthly
		}
		if ca, cb := strings.ToLower(cands[a].Category), strings.ToLower(cands[b].Category); ca != cb {
			return ca < cb
		}
		return cands[a].ID < cands[b].ID
	})
	low := cands[0]
	f.monthly = new(big.Rat).SetFloat64(low.Monthly)
	f.monthly = roundHalfUp(f.monthly, 2)
	f.n = len(cands)
	vals := map[float64]bool{}
	confl := map[string]bool{}
	for _, c := range cands {
		vals[c.Monthly] = true
		if c.Conflict != "" {
			confl[c.Conflict] = true
		}
	}
	f.exact = len(vals) == 1
	for _, c := range cands {
		if c.Monthly == low.Monthly {
			f.entries = append(f.entries, c.ID)
		}
	}
	var cl []string
	for k := range confl {
		cl = append(cl, k)
	}
	sort.Strings(cl)
	f.conflict = strings.Join(cl, ",")
	f.source = workforce.Provenance{Source: fmt.Sprintf("%s / %s row %d (owner minimum-wage table %s, effective %s to %s)", low.file, low.Source.Sheet, low.Source.Row, low.ID, low.EffectiveFrom, low.EffectiveTo),
		Status: "owner_supplied_unverified", Note: "Owner minimum-wage matrix; not verified against the gazette notification."}
	if !f.exact {
		f.note = fmt.Sprintf("lowest of %d candidate owner rates (%s): map the zone, scheduled employment and designation for an exact rate", len(cands), low.Category)
	}
	if f.conflict != "" {
		f.note = strings.TrimPrefix(f.note+"; owner sources conflict ("+f.conflict+"): every candidate value is kept", "; ")
	}
	return f, true
}
