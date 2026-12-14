// Package library loads the register/return format catalogue that is
// generated from the owner-supplied formats by tools/catalogue and embedded
// as catalogue.v2.json. It implements workforce.Library.
package library

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

//go:embed catalogue.v2.json
var catalogueJSON []byte

// karmaJSON is the Karma Registers Pack catalogue (tools/catalogue/build_karma_pack.py).
//
//go:embed catalogue.karma.v1.json
var karmaJSON []byte

// KarmaOrigin is FormatSource.Origin for entries from the Karma Registers Pack.
const KarmaOrigin = "karma_pack_v1"

// Schema is the expected value of the catalogue's "schema" field.
const Schema = "records-format-catalogue-v2"

type file struct {
	Schema        string                  `json:"schema"`
	GeneratedFrom string                  `json:"generated_from"`
	Formats       []workforce.FormatEntry `json:"formats"`
}

// Catalogue is an immutable, validated set of format entries.
type Catalogue struct {
	GeneratedFrom string
	entries       []workforce.FormatEntry // sorted by act_code, state, form_code, id
	byID          map[string]int
}

var _ workforce.Library = (*Catalogue)(nil)

// Load parses and validates the embedded owner catalogue and merges the
// embedded Karma Registers Pack catalogue into it with Merge (owner entries
// load first; a duplicate id fails the load). Where both sources hold the same
// form for the same jurisdiction, both entries are kept and the Karma entry's
// Preferred flag records the choice.
func Load() (*Catalogue, error) {
	c, err := Parse(catalogueJSON)
	if err != nil {
		return nil, err
	}
	k, err := Parse(karmaJSON)
	if err != nil {
		return nil, fmt.Errorf("karma pack: %w", err)
	}
	if err := c.Merge(k.entries); err != nil {
		return nil, fmt.Errorf("karma pack: %w", err)
	}
	if err := c.applyStateDrafts(stateDraftsJSON); err != nil {
		return nil, err
	}
	if err := c.applyGazetteCorrections(); err != nil {
		return nil, err
	}
	return c, nil
}

// Parse parses and validates a catalogue document.
func Parse(data []byte) (*Catalogue, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("library: decode catalogue: %w", err)
	}
	if f.Schema != Schema {
		return nil, fmt.Errorf("library: schema %q, want %q", f.Schema, Schema)
	}
	c := &Catalogue{GeneratedFrom: f.GeneratedFrom}
	if err := c.add(f.Formats); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Catalogue) add(extra []workforce.FormatEntry) error {
	ids := make(map[string]bool, len(c.entries)+len(extra))
	for _, e := range c.entries {
		ids[e.ID] = true
	}
	var errs []error
	extra = canonicalStates(extra)
	for _, e := range extra {
		if e.ID != "" && ids[e.ID] {
			errs = append(errs, fmt.Errorf("duplicate id %q", e.ID))
			continue
		}
		ids[e.ID] = true
		if err := ValidateEntry(e); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("library: %w", errors.Join(errs...))
	}
	all := make([]workforce.FormatEntry, 0, len(c.entries)+len(extra))
	all = append(all, c.entries...)
	all = append(all, extra...)
	sort.SliceStable(all, func(i, j int) bool { return less(all[i], all[j]) })
	byID := make(map[string]int, len(all))
	for i, e := range all {
		byID[e.ID] = i
	}
	c.entries, c.byID = all, byID
	return nil
}

// stateAliases maps a state spelling to the one locations are stored under
// (platform/locations.go): Delhi's formats are catalogued as "New Delhi".
// Five Code on Wages sheets were catalogued as "Delhi", so a Delhi location
// never matched them and an explicit request for them came back 422 with no
// reason (AI-R-03, sweep 2bcae11).
var stateAliases = map[string]string{"Delhi": "New Delhi", "NCT of Delhi": "New Delhi"}

// CanonicalState returns the catalogue spelling of a state name.
func CanonicalState(s string) string {
	if c, ok := stateAliases[strings.TrimSpace(s)]; ok {
		return c
	}
	return s
}

func canonicalStates(in []workforce.FormatEntry) []workforce.FormatEntry {
	var out []workforce.FormatEntry
	for i, e := range in {
		if c := CanonicalState(e.State); c != e.State {
			if out == nil {
				out = append([]workforce.FormatEntry(nil), in...)
			}
			out[i].State = c
		}
	}
	if out == nil {
		return in
	}
	return out
}

func less(a, b workforce.FormatEntry) bool {
	if a.ActCode != b.ActCode {
		return a.ActCode < b.ActCode
	}
	if a.State != b.State {
		return a.State < b.State
	}
	if a.FormCode != b.FormCode {
		return a.FormCode < b.FormCode
	}
	return a.ID < b.ID
}

// All returns every entry sorted by act code, state, form code and id.
// The slice is a copy; entries share their nested slices with the catalogue
// and must be treated as read-only.
func (c *Catalogue) All() []workforce.FormatEntry {
	out := make([]workforce.FormatEntry, len(c.entries))
	copy(out, c.entries)
	return out
}

// Get returns the entry with the given id.
func (c *Catalogue) Get(id string) (workforce.FormatEntry, bool) {
	i, ok := c.byID[id]
	if !ok {
		return workforce.FormatEntry{}, false
	}
	return c.entries[i], true
}

// Len is the number of entries.
func (c *Catalogue) Len() int { return len(c.entries) }

// Filter returns entries matching every non-empty argument. actCode, state
// and regime match exactly (case-insensitive). q is split into words; each
// word must occur (case-insensitive) in the id, title, form code, act, state,
// rule reference or source path.
func (c *Catalogue) Filter(actCode, state, regime, q string) []workforce.FormatEntry {
	words := strings.Fields(strings.ToLower(q))
	var out []workforce.FormatEntry
	for _, e := range c.entries {
		if actCode != "" && !strings.EqualFold(e.ActCode, actCode) {
			continue
		}
		if state != "" && !strings.EqualFold(e.State, state) {
			continue
		}
		if regime != "" && !strings.EqualFold(e.Regime, regime) {
			continue
		}
		if len(words) > 0 {
			hay := strings.ToLower(strings.Join([]string{e.ID, e.Title, e.FormCode, e.Act, e.State, e.RuleRef, e.Source.Path}, " \x00 "))
			ok := true
			for _, w := range words {
				if !strings.Contains(hay, w) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// Merge adds extra entries (e.g. researched official formats). It fails,
// leaving the catalogue unchanged, if any id already exists or an entry is
// invalid.
func (c *Catalogue) Merge(extra []workforce.FormatEntry) error {
	return c.add(extra)
}

// ValidateEntry checks the invariants every catalogue entry must satisfy.
func ValidateEntry(e workforce.FormatEntry) error {
	var errs []error
	if e.ID == "" {
		errs = append(errs, errors.New("empty id"))
	}
	if e.ActCode == "" {
		errs = append(errs, errors.New("empty act_code"))
	}
	if e.State == "" {
		errs = append(errs, errors.New("empty state"))
	}
	if e.Title == "" {
		errs = append(errs, errors.New("empty title"))
	}
	keys := make(map[string]bool, len(e.Columns))
	for _, col := range e.Columns {
		if col.Key == "" {
			errs = append(errs, errors.New("column with empty key"))
		} else if keys[col.Key] {
			errs = append(errs, fmt.Errorf("duplicate column key %q", col.Key))
		}
		keys[col.Key] = true
		if !ValidBinding(col.Binding) {
			errs = append(errs, fmt.Errorf("column %s: invalid binding %q", col.Key, col.Binding))
		}
		if col.Confidence < 0 || col.Confidence > 1 {
			errs = append(errs, fmt.Errorf("column %s: confidence %v out of range", col.Key, col.Confidence))
		}
	}
	for _, h := range e.HeaderFields {
		if !ValidBinding(h.Binding) {
			errs = append(errs, fmt.Errorf("header field %q: invalid binding %q", h.Label, h.Binding))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("entry %q: %w", e.ID, errors.Join(errs...))
	}
	return nil
}

var (
	empFields = set("code", "name", "father_or_spouse", "gender", "dob", "doj", "dol", "designation", "department", "skill_category", "nature", "engaged_via", "uan", "pf_no", "esi_no", "address",
		"nature_of_work", "permanent_address", "identification_marks", "blood_group", "aadhaar_masked", "bank_account_masked", "bank_name", "bank_ifsc", "termination_reason",
		"surname", "place_of_birth", "nationality", "education_level", "mobile", "pan", "nominee", "family_details", "pension_scheme",
		"service_book_no", "posting_details", "pay_scale", "promotion_details",
		"home_state", "home_district", "recruitment_date", "displacement_date", "displacement_allowance", "displacement_paid_date",
		"journey_from", "journey_to", "journey_mode", "journey_outward_fare", "journey_return_fare", "journey_allowance", "journey_paid_date")
	monthFields = set("period", "rate_of_wages", "rate_basis", "days_payable", "days_worked", "weekly_offs", "holidays", "ot_hours", "gross", "total_deductions", "net_paid", "payment_date", "payment_mode", "remarks",
		"units_worked", "normal_hours", "ot_rate", "ot_dates", "ot_extent", "ot_payment_date", "leave_opening", "leave_earned", "leave_closing",
		"wage_period_kind", "payment_ref", "shift", "tour_details")
	earnKeys   = set(workforce.EarningKeys...)
	deductKeys = set(workforce.DeductionKeys...)
	leaveKeys  = set("EL", "CL", "SL", "ML", "other")
	locFields  = set("name", "establishment", "establishment_address", "address", "state", "city", "zone", "pin", "principal_employer", "contractor", "nature_of_work", "headcount", "manager_name")
	calcKeys   = set("serial", "period", "total_earnings", "total_deductions", "basic_da",
		"age", "age_sex", "name_address", "period_from", "period_to", "period_wages", "ot_hours_wages", "count_men", "count_women",
		"period_from_to", "allowances", "home_state_district", "displacement_paid", "journey_paid",
		"year_days_worked", "year_salary_wage", "cal_year_days_worked", "period_year",
		"leave_wages_paid_in", "leave_wages_paid", "leave_in_lieu",
		"service_period")
	eventKinds  = set("fines", "damages", "advances", "recoveries")
	eventFields = set("date", "amount", "particulars", "installment", "showed_cause", "heard_by", "first_recovery", "last_recovery", "repaid", "realised_on",
		"date_amount", "particulars_date", "type")
	rateKeys     = set("basic", "da", "allowances")
	leaveAccount = set("opening", "earned", "closing")
	// leaveTaken are the leave facts read from the month's day marks:
	// days availed, the dates as ranges, and the spell starts / ends. The
	// type may also be "all" (any leave).
	leaveTaken = set("availed", "dates", "from", "to")
	// dayRowFields: a day-row card prints one row per day of the month
	// (statutory/day_rows.go); day.* is the row's day, day2.* the right half
	// of a two-up card (days 16-31).
	dayRowFields = set("date", "in", "out", "mark")
	bonusFields  = set("accounting_year", "eligible", "percentage", "amount", "puja_interim_paid", "net_payable", "payment_date", "remarks")
	accFields    = set("notice_date", "notice_time", "date", "time", "place", "cause", "nature", "activity", "shift", "notice_by", "witnesses",
		"report_date", "return_date", "days_absent", "shift_dept_occupation")
	matFields = set("laid_off", "days_employed", "notice_date", "discharge_date", "proof_pregnancy_date", "child_birth_date", "proof_delivery_date",
		"proof_illness_date", "advance_date", "advance_amount", "subsequent_date", "subsequent_amount", "bonus_date", "bonus_amount",
		"leave_s9_date", "leave_s9_amount", "leave_s10_date", "leave_s10_amount", "leave_s10_period", "nominee", "death_details",
		"child_survives_details", "advance", "subsequent", "bonus", "leave_s9", "leave_s10")
	signKeys = set("employee", "employer")
	regKeyRE = regexp.MustCompile(`^[a-z0-9_]+$`)
)

func set(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// BlankByDesign marks a column that is filled by hand on the printed
// register (for example the Inspector's remarks). It renders blank and is not
// reported as a missing fact.
const BlankByDesign = "blank_by_design"

// ValidBinding reports whether b follows the binding key grammar documented
// in workforce/types.go. The empty string (unbound) is valid.
func ValidBinding(b string) bool {
	if b == "" || b == BlankByDesign {
		return true
	}
	for _, p := range []string{"att.day:", "att.in:", "att.out:"} {
		if rest, ok := strings.CutPrefix(b, p); ok {
			if rest == "" || rest[0] == '0' {
				return false
			}
			n, err := strconv.Atoi(rest)
			return err == nil && n >= 1 && n <= 31
		}
	}
	parts := strings.Split(b, ".")
	switch parts[0] {
	case "day", "day2": // day rows (attendance-cum-wage slip): the row's day
		return len(parts) == 2 && dayRowFields[parts[1]]
	case "emp":
		return len(parts) == 2 && empFields[parts[1]]
	case "month":
		return len(parts) == 2 && monthFields[parts[1]]
	case "earn":
		return len(parts) == 2 && earnKeys[parts[1]]
	case "deduct":
		return len(parts) == 2 && deductKeys[parts[1]]
	case "leave":
		return (len(parts) == 2 && leaveKeys[parts[1]]) || (len(parts) == 3 && leaveKeys[parts[1]] && (leaveAccount[parts[2]] || leaveTaken[parts[2]])) ||
			(len(parts) == 3 && (parts[1] == "all" || parts[1] == "authorised") && leaveTaken[parts[2]])
	case "rate":
		return len(parts) == 2 && rateKeys[parts[1]]
	case "bonus":
		return len(parts) == 2 && bonusFields[parts[1]]
	case "loc":
		if len(parts) == 2 {
			return locFields[parts[1]]
		}
		return len(parts) == 3 && parts[1] == "registrations" && regKeyRE.MatchString(parts[2])
	case "org":
		return len(parts) == 2 && parts[1] == "name"
	case "calc":
		return len(parts) == 2 && calcKeys[parts[1]]
	case "event":
		return len(parts) == 3 && eventKinds[parts[1]] && eventFields[parts[2]]
	case "sign":
		return len(parts) == 2 && signKeys[parts[1]]
	case "acc":
		return len(parts) == 2 && accFields[parts[1]]
	case "mat":
		return len(parts) == 2 && matFields[parts[1]]
	case "op":
		return validOp(b) // safe calculations (ops.go)
	}
	return false
}

// Counts returns entry counts by act code and by state, for listings.
func Counts(entries []workforce.FormatEntry) (byAct, byState map[string]int) {
	byAct, byState = map[string]int{}, map[string]int{}
	for _, e := range entries {
		byAct[e.ActCode]++
		byState[e.State]++
	}
	return byAct, byState
}
