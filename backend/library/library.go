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

// Load parses and validates the embedded catalogue.
func Load() (*Catalogue, error) {
	return Parse(catalogueJSON)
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
	empFields   = set("code", "name", "father_or_spouse", "gender", "dob", "doj", "dol", "designation", "department", "skill_category", "nature", "engaged_via", "uan", "pf_no", "esi_no", "address")
	monthFields = set("period", "rate_of_wages", "rate_basis", "days_payable", "days_worked", "weekly_offs", "holidays", "ot_hours", "gross", "total_deductions", "net_paid", "payment_date", "payment_mode", "remarks")
	earnKeys    = set(workforce.EarningKeys...)
	deductKeys  = set(workforce.DeductionKeys...)
	leaveKeys   = set("EL", "CL", "SL", "ML", "other")
	locFields   = set("name", "address", "state", "city", "zone", "pin", "principal_employer", "contractor", "nature_of_work", "headcount", "manager_name")
	calcKeys    = set("serial", "period", "total_earnings", "total_deductions", "basic_da")
	eventKinds  = set("fines", "damages", "advances")
	eventFields = set("date", "amount", "particulars", "installment")
	signKeys    = set("employee", "employer")
	regKeyRE    = regexp.MustCompile(`^[a-z0-9_]+$`)
)

func set(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// ValidBinding reports whether b follows the binding key grammar documented
// in workforce/types.go. The empty string (unbound) is valid.
func ValidBinding(b string) bool {
	if b == "" {
		return true
	}
	if rest, ok := strings.CutPrefix(b, "att.day:"); ok {
		if rest == "" || rest[0] == '0' {
			return false
		}
		n, err := strconv.Atoi(rest)
		return err == nil && n >= 1 && n <= 31
	}
	parts := strings.Split(b, ".")
	switch parts[0] {
	case "emp":
		return len(parts) == 2 && empFields[parts[1]]
	case "month":
		return len(parts) == 2 && monthFields[parts[1]]
	case "earn":
		return len(parts) == 2 && earnKeys[parts[1]]
	case "deduct":
		return len(parts) == 2 && deductKeys[parts[1]]
	case "leave":
		return len(parts) == 2 && leaveKeys[parts[1]]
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
