// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// The owner's PanIndia Returns Universe v1 joined with RETURNS_MASTER into
// one deduplicated set of return obligations (tools/owner_rr/
// build_returns_universe.py), provenance owner_supplied_unverified. Each
// due-date text is stored with a formula the calendar computes from:
//
//	annual:<MM>:+<n>M:<day>             period ends in month MM; due n months later on day (-1 = last day)
//	half_yearly:<MM>,<MM>:+<n>M:<day>   the two half-year end months
//	quarterly:03,06,09,12:+<n>M:<day>
//	monthly:*:+<n>M:<day>
//	event:+<n><D|H|M>:<trigger>         after an event; -<n> = before it (no calendar date)
//	none:<reason>                       not computable (state notification, TBD, ...)
//
// A universe item joins the calendar only where it adds something: an item of
// the same Act already due that day (researched rule or owner pack) records it
// as a corroboration instead.

//go:embed returns_universe.v1.json
var returnsUniverseJSON []byte

// UniverseDue is one due-date reading of a universe obligation.
type UniverseDue struct {
	Text    string `json:"text"`
	Formula string `json:"formula"`
	Source  string `json:"source"`
}

// UniverseObligation is one deduplicated return obligation.
type UniverseObligation struct {
	Key             string           `json:"key"`
	State           string           `json:"state"` // "All India" or a state/UT
	Act             string           `json:"act"`
	ActCode         string           `json:"act_code"`
	Form            string           `json:"form"`
	Filer           string           `json:"filer"`
	Return          string           `json:"return"`
	Kind            string           `json:"kind"` // return | notice
	Frequency       string           `json:"frequency"`
	FilingAuthority string           `json:"filing_authority"`
	FilingMode      string           `json:"filing_mode"`
	Portal          string           `json:"portal"`
	Threshold       string           `json:"threshold"`
	Penalty         string           `json:"penalty"`
	Due             []UniverseDue    `json:"due"`
	DueConflict     bool             `json:"due_conflict"`
	Sources         []map[string]any `json:"sources"`
	Provenance      string           `json:"provenance"`
}

// DueExtension is a dated extension of a due date by the authority, recorded
// beside (never in place of) the owner's row.
type DueExtension struct {
	ID          string         `json:"id"`
	ActCode     string         `json:"act_code"`
	Obligation  string         `json:"obligation"`
	Period      string         `json:"period"`
	OriginalDue string         `json:"original_due"`
	ExtendedDue string         `json:"extended_due"`
	Authority   string         `json:"authority"`
	Basis       string         `json:"basis"`
	Source      map[string]any `json:"source"`
	OwnerRow    string         `json:"owner_row_unchanged"`
}

type returnsUniverse struct {
	Schema      string               `json:"schema"`
	Workbook    string               `json:"workbook"`
	SHA256      string               `json:"workbook_sha256"`
	Provenance  string               `json:"provenance"`
	Obligations []UniverseObligation `json:"obligations"`
	Excluded    []map[string]any     `json:"excluded"`
	Counts      struct {
		Unique   int `json:"unique"`
		AllIndia int `json:"all_india"`
	} `json:"counts"`
	Extensions []DueExtension `json:"extensions"`
}

var universe = func() *returnsUniverse {
	var u returnsUniverse
	if err := json.Unmarshal(returnsUniverseJSON, &u); err != nil {
		panic("compliance: returns_universe.v1.json: " + err.Error())
	}
	return &u
}()

// UniverseAllIndia is the jurisdiction of obligations that apply everywhere.
const UniverseAllIndia = "All India"

// ReturnsUniverse returns the encoded obligations and dated extensions.
func ReturnsUniverse() ([]UniverseObligation, []DueExtension) {
	return universe.Obligations, universe.Extensions
}

// DueFormula is a parsed due-date formula.
type DueFormula struct {
	Kind     string // annual | half_yearly | quarterly | monthly | event | none
	Schedule packSchedule
	Offset   int    // event: signed amount
	Unit     string // event: D | H | M
	Trigger  string // event trigger, or the reason for none
}

// ParseDueFormula parses a formula of the grammar above.
func ParseDueFormula(s string) (DueFormula, error) {
	kind, rest, ok := strings.Cut(s, ":")
	if !ok {
		return DueFormula{}, fmt.Errorf("due formula %q: no kind", s)
	}
	f := DueFormula{Kind: kind}
	switch kind {
	case "none":
		f.Trigger = rest
		return f, nil
	case "event":
		amt, trig, _ := strings.Cut(rest, ":")
		if len(amt) < 3 || (amt[0] != '+' && amt[0] != '-') {
			return f, fmt.Errorf("due formula %q: event amount", s)
		}
		n, err := strconv.Atoi(amt[1 : len(amt)-1])
		if err != nil || n <= 0 {
			return f, fmt.Errorf("due formula %q: event amount", s)
		}
		f.Unit = amt[len(amt)-1:]
		if f.Unit != "D" && f.Unit != "H" && f.Unit != "M" {
			return f, fmt.Errorf("due formula %q: event unit", s)
		}
		if amt[0] == '-' {
			n = -n
		}
		f.Offset, f.Trigger = n, trig
		return f, nil
	case "annual", "half_yearly", "quarterly", "monthly":
	default:
		return f, fmt.Errorf("due formula %q: unknown kind", s)
	}
	parts := strings.Split(rest, ":")
	if len(parts) != 3 || !strings.HasPrefix(parts[1], "+") || !strings.HasSuffix(parts[1], "M") {
		return f, fmt.Errorf("due formula %q: want <periods>:+<n>M:<day>", s)
	}
	off, err := strconv.Atoi(parts[1][1 : len(parts[1])-1])
	if err != nil || off < 0 || off > 12 {
		return f, fmt.Errorf("due formula %q: offset", s)
	}
	day, err := strconv.Atoi(parts[2])
	if err != nil || day == 0 || day < -1 || day > 31 {
		return f, fmt.Errorf("due formula %q: day", s)
	}
	f.Schedule = packSchedule{Label: kind, OffsetMonths: off, Day: day}
	want := map[string]int{"annual": 1, "half_yearly": 2, "quarterly": 4}[kind]
	if kind == "monthly" {
		if parts[0] != "*" {
			return f, fmt.Errorf("due formula %q: monthly periods must be *", s)
		}
		f.Schedule.monthly = true
		return f, nil
	}
	ms := strings.Split(parts[0], ",")
	if len(ms) != want {
		return f, fmt.Errorf("due formula %q: %s needs %d period months", s, kind, want)
	}
	f.Schedule.months = map[string]bool{}
	for _, m := range ms {
		if n, err := strconv.Atoi(m); err != nil || n < 1 || n > 12 || len(m) != 2 {
			return f, fmt.Errorf("due formula %q: period month %q", s, m)
		}
		f.Schedule.months[m] = true
	}
	return f, nil
}

// DueFor is the due date of the period ending in month p (YYYY-MM), if the
// formula has a period ending then.
func (f DueFormula) DueFor(p string) (string, bool) {
	switch f.Kind {
	case "annual", "half_yearly", "quarterly", "monthly":
		return scheduleDue(f.Schedule, p)
	}
	return "", false
}

// universeApplies maps an Act to what Records knows about a location; Acts
// whose applicability rests on a headcount or activity fact Records does not
// hold are reported as not computed.
func universeApplies(code string, loc workforce.Location) (bool, string) {
	switch code {
	case "clra":
		return packApplies("contract_labour", loc)
	case "factories":
		return packApplies("factory", loc)
	case "se":
		return packApplies("shop", loc)
	case "bocw":
		return packApplies("bocw", loc)
	}
	return false, "applies by headcount or activity (" + code + "); Records does not hold that fact for the location"
}

func universeStateMatch(row, loc string) bool {
	if row == UniverseAllIndia {
		return true
	}
	n := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.ReplaceAll(s, " and ", " & ")
		switch s {
		case "delhi", "nct of delhi":
			return "new delhi"
		case "andaman & nicobar islands":
			return "andaman & nicobar"
		case "dadra & nagar haveli & daman & diu":
			return "dadra nagar haveli & daman diu"
		}
		return s
	}
	return n(row) == n(loc)
}

// addUniverse extends the calendar with the returns universe and marks dated
// extensions on the items they concern.
func addUniverse(locs []workforce.Location, periods []string, today string, items *[]workforce.ReturnDue, unsupported *[]workforce.ReturnUnsupported) {
	for _, loc := range locs {
		// A state row replaces the All-India row with the same Act, form and filer.
		stateRow := map[string]bool{}
		for _, o := range universe.Obligations {
			if o.State != UniverseAllIndia && universeStateMatch(o.State, loc.State) {
				stateRow[o.ActCode+"|"+o.Form+"|"+o.Filer] = true
			}
		}
		for _, o := range universe.Obligations {
			if !universeStateMatch(o.State, loc.State) || o.Kind != "return" {
				continue
			}
			if o.State == UniverseAllIndia && stateRow[o.ActCode+"|"+o.Form+"|"+o.Filer] {
				continue
			}
			name := o.Return
			if o.Form != "" && o.Form != "-" {
				name += " (" + o.Form + ")"
			}
			ok, why := universeApplies(o.ActCode, loc)
			if !ok {
				if why != "" {
					*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State,
						Obligation: name, Reason: "Owner returns universe " + o.Key + ": " + why + "."})
				}
				continue
			}
			for di, d := range o.Due {
				f, err := ParseDueFormula(d.Formula)
				if err != nil || f.Kind == "none" || f.Kind == "event" {
					continue
				}
				for _, p := range periods {
					due, ok := f.DueFor(p)
					if !ok {
						continue
					}
					prov := workforce.Provenance{Source: fmt.Sprintf("Owner's %s, %s: %s (read as %s)", universe.Workbook, d.Source, d.Text, d.Formula),
						Status: "owner_supplied_unverified", Note: "Returns universe " + o.Key + "; filing authority: " + o.FilingAuthority}
					dup := -1
					for i := range *items {
						it := &(*items)[i]
						if it.LocationID == loc.ID && it.ActCode == o.ActCode && it.DueDate == due {
							dup = i
						}
					}
					if dup >= 0 {
						(*items)[dup].Corroborations = append((*items)[dup].Corroborations, prov)
						continue
					}
					st := dueStatus(due, today)
					it := workforce.ReturnDue{ID: ReturnID(fmt.Sprintf("universe:%s#%d", o.Key, di), loc.ID, p), LocationID: loc.ID, LocationName: loc.Name,
						State: loc.State, Obligation: name, Authority: o.FilingAuthority, ActCode: o.ActCode, Period: p, DueDate: due, Status: st,
						ComputedStatus: st, Provenance: prov, Origin: "owner_universe_rule"}
					if o.DueConflict {
						it.Conflict = "the owner's sources give different due dates for this return; each is listed"
					}
					*items = append(*items, it)
				}
			}
		}
	}
	// Owner ruling D-022: an authority's extension is applied as the effective
	// due date; the original date stays in the note. The owner calendar lists
	// the remittance by due month, so its row is matched on the due date.
	for _, x := range universe.Extensions {
		for i := range *items {
			it := &(*items)[i]
			calRow := it.Origin == "owner_calendar" && it.PeriodBasis == "due_month" && strings.HasPrefix(strings.ToLower(it.Obligation), strings.ToLower(x.ActCode)+" remittance")
			if it.ActCode == x.ActCode && it.DueDate == x.OriginalDue && (it.Period == x.Period || calRow) {
				msg := fmt.Sprintf("%s extended the due date from %s to %s (%s; source: %v); applied under owner ruling D-022", x.Authority, x.OriginalDue, x.ExtendedDue, x.Basis, x.Source["url"])
				it.DueDate = x.ExtendedDue
				st := dueStatus(it.DueDate, today)
				it.ComputedStatus = st
				if it.Status == "due" || it.Status == "overdue" {
					it.Status = st
				}
				if it.Note == "" {
					it.Note = msg
				} else if !strings.Contains(it.Note, msg) {
					it.Note += " | " + msg
				}
			}
		}
	}
}
