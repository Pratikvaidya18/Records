package compliance

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"fmt"
	"io"

	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

// Researched returns (returns_researched.v1.csv): one row per return
// obligation, researched from official sources (Gazettes, Acts and Rules on
// government hosts, state department and board pages). Every row names its
// source. A row is scheduled only when it is verified, in force (or saved for
// pre-Code periods) and has a machine-readable due rule; every other row is
// listed as not computed with the reason. Nothing is guessed: an unverified
// form, date or applicability stays unverified.

//go:embed returns_researched.v1.csv
var researchedCSV []byte

// ResearchedVersion is recorded in docs and tests.
const ResearchedVersion = "returns_researched.v1"

type researchedRow struct {
	ID               string
	Jurisdiction     string // "Central" or a state/UT name
	Act              string
	ActCode          string
	Era              string // pre_code | code | continuing
	Form             string
	Title            string
	Frequency        string // monthly | quarterly | half_yearly | annual | event
	Periods          string // "" | "monthly" | "03,06,09,12" (cycle end months)
	DueRule          string
	FiledWith        string
	Applies          string
	ApplicableFrom   string // YYYY-MM-DD
	ApplicableTo     string
	LegalStatus      string // in_force | savings_pre_code | draft | not_in_force | not_required
	Verification     string // verified | unverified
	UnverifiedFields string
	RuleRef          string
	SourceURL        string
	SourceKind       string
	RuleKey          string // same obligation as a sourced due rule (dueRules key)
	Notes            string

	monthly bool
	sched   map[string][2]int // cycle end month ("" when monthly) -> {offset months, day (-1 = last)}
}

var researchedHeader = []string{"id", "jurisdiction", "act", "act_code", "era", "form", "title", "frequency", "periods", "offset_months", "due_day", "due_rule", "filed_with", "applies", "applicable_from", "applicable_to", "legal_status", "verification", "unverified_fields", "rule_ref", "source_url", "source_kind", "rule_key", "notes"}

var (
	researchedEras         = map[string]bool{"pre_code": true, "code": true, "continuing": true}
	researchedFrequencies  = map[string]int{"monthly": 1, "quarterly": 3, "half_yearly": 6, "annual": 12, "event": 0}
	researchedLegal        = map[string]bool{"in_force": true, "savings_pre_code": true, "draft": true, "not_in_force": true, "not_required": true}
	researchedVerification = map[string]bool{"verified": true, "unverified": true}
	researchedSourceKinds  = map[string]bool{"gazette_government_host": true, "gazette_archive_mirror": true, "gazette_copy_third_party_host": true, "act_rules_government_host": true, "india_code": true, "government_page": true, "government_order_copy_third_party_host": true, "rules_copy_third_party_host": true}
)

// States and UTs the researched sheet uses (official names, as in Location.State).
var researchedJurisdictions = map[string]bool{"Central": true,
	"Andhra Pradesh": true, "Arunachal Pradesh": true, "Assam": true, "Bihar": true, "Chhattisgarh": true, "Goa": true, "Gujarat": true, "Haryana": true,
	"Himachal Pradesh": true, "Jharkhand": true, "Karnataka": true, "Kerala": true, "Madhya Pradesh": true, "Maharashtra": true, "Manipur": true,
	"Meghalaya": true, "Mizoram": true, "Nagaland": true, "Odisha": true, "Punjab": true, "Rajasthan": true, "Sikkim": true, "Tamil Nadu": true,
	"Telangana": true, "Tripura": true, "Uttar Pradesh": true, "Uttarakhand": true, "West Bengal": true,
	"Andaman and Nicobar Islands": true, "Chandigarh": true, "Dadra and Nagar Haveli and Daman and Diu": true, "Delhi": true,
	"Jammu and Kashmir": true, "Ladakh": true, "Lakshadweep": true, "Puducherry": true}

func isISODate(s string) bool { _, err := time.Parse("2006-01-02", s); return err == nil }

// parseResearched reads and validates the sheet. Every rule a row breaks is
// returned; the embedded sheet must have none (TestResearchedSheetValid).
func parseResearched(data []byte) ([]researchedRow, []error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = len(researchedHeader)
	head, err := r.Read()
	if err != nil {
		return nil, []error{fmt.Errorf("header: %w", err)}
	}
	if strings.Join(head, ",") != strings.Join(researchedHeader, ",") {
		return nil, []error{fmt.Errorf("header %v, want %v", head, researchedHeader)}
	}
	var rows []researchedRow
	var errs []error
	seen := map[string]bool{}
	for line := 2; ; line++ {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: %w", line, err))
			continue
		}
		f := map[string]string{}
		for i, h := range researchedHeader {
			f[h] = strings.TrimSpace(rec[i])
		}
		bad := func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("line %d (%s): %s", line, f["id"], fmt.Sprintf(format, a...)))
		}
		row := researchedRow{ID: f["id"], Jurisdiction: f["jurisdiction"], Act: f["act"], ActCode: f["act_code"], Era: f["era"], Form: f["form"],
			Title: f["title"], Frequency: f["frequency"], Periods: f["periods"], DueRule: f["due_rule"], FiledWith: f["filed_with"], Applies: f["applies"],
			ApplicableFrom: f["applicable_from"], ApplicableTo: f["applicable_to"], LegalStatus: f["legal_status"], Verification: f["verification"],
			UnverifiedFields: f["unverified_fields"], RuleRef: f["rule_ref"], SourceURL: f["source_url"], SourceKind: f["source_kind"], RuleKey: f["rule_key"], Notes: f["notes"]}
		if row.ID == "" {
			bad("id is empty")
		} else if seen[row.ID] {
			bad("duplicate id")
		}
		seen[row.ID] = true
		if !researchedJurisdictions[row.Jurisdiction] {
			bad("jurisdiction %q is not Central or a state/UT name", row.Jurisdiction)
		}
		if row.Act == "" || row.ActCode == "" || row.Title == "" || row.Form == "" {
			bad("act, act_code, title and form are required (write \"unverified\" in form when it is not known)")
		}
		if !researchedEras[row.Era] {
			bad("era %q", row.Era)
		}
		cycle, okF := researchedFrequencies[row.Frequency]
		if !okF {
			bad("frequency %q", row.Frequency)
		}
		if !researchedLegal[row.LegalStatus] {
			bad("legal_status %q", row.LegalStatus)
		}
		if !researchedVerification[row.Verification] {
			bad("verification %q", row.Verification)
		}
		if row.Verification == "unverified" && row.UnverifiedFields == "" {
			bad("an unverified row must name its unverified fields")
		}
		if !strings.HasPrefix(row.SourceURL, "https://") && !strings.HasPrefix(row.SourceURL, "http://") {
			bad("source_url must be an http(s) URL")
		}
		if !researchedSourceKinds[row.SourceKind] {
			bad("source_kind %q", row.SourceKind)
		}
		if row.DueRule == "" {
			bad("due_rule text is required (write \"unverified\" when it is not known)")
		}
		for _, d := range []string{row.ApplicableFrom, row.ApplicableTo} {
			if d != "" && !isISODate(d) {
				bad("date %q is not YYYY-MM-DD", d)
			}
		}
		if row.Era == "pre_code" && row.ApplicableTo == "" {
			bad("a pre-Code row needs applicable_to (the day before the Codes' commencement, or earlier)")
		}
		if row.RuleKey != "" {
			if _, ok := dueRuleByKey(row.RuleKey); !ok {
				bad("rule_key %q is not a sourced due rule", row.RuleKey)
			}
		}
		if row.Periods != "" {
			if row.Verification != "verified" {
				bad("only a verified row may carry a schedule")
			}
			if row.Frequency == "event" {
				bad("an event return has no schedule")
			}
			var list []string
			if row.Periods == "monthly" {
				row.monthly = true
				list = []string{""}
				if cycle != 1 {
					bad("periods monthly with frequency %s", row.Frequency)
				}
			} else {
				list = strings.Split(row.Periods, ",")
				// A rule may prescribe fewer cycles than the frequency allows
				// (a half-yearly return only for January–June), never more.
				if okF && cycle > 0 && len(list) > 12/cycle {
					bad("%d cycle months for frequency %s", len(list), row.Frequency)
				}
				seen := map[string]bool{}
				for _, m := range list {
					if seen[m] {
						bad("cycle month %s repeated", m)
					}
					seen[m] = true
				}
			}
			offs, days := strings.Split(f["offset_months"], ","), strings.Split(f["due_day"], ",")
			if len(offs) == 1 {
				for len(offs) < len(list) {
					offs = append(offs, offs[0])
				}
			}
			if len(days) == 1 {
				for len(days) < len(list) {
					days = append(days, days[0])
				}
			}
			if len(offs) != len(list) || len(days) != len(list) {
				bad("offset_months %q / due_day %q do not match periods %q", f["offset_months"], f["due_day"], row.Periods)
				list = nil
			}
			row.sched = map[string][2]int{}
			for i, m := range list {
				n, err1 := strconv.Atoi(offs[i])
				d, err2 := strconv.Atoi(days[i])
				if err1 != nil || err2 != nil || n < -11 || n > 12 || d == 0 || d < -1 || d > 31 {
					bad("offset_months %q / due_day %q", offs[i], days[i])
				}
				if !row.monthly {
					if k, err := strconv.Atoi(m); err != nil || k < 1 || k > 12 || len(m) != 2 {
						bad("period month %q", m)
					}
					if _, dup := row.sched[m]; dup {
						bad("period month %q repeated", m)
					}
				}
				row.sched[m] = [2]int{n, d}
			}
		} else if f["offset_months"] != "" || f["due_day"] != "" {
			bad("offset/day given without periods")
		}
		rows = append(rows, row)
	}
	return rows, errs
}

func dueRuleByKey(k string) (dueRule, bool) {
	for _, r := range dueRules {
		if r.key == k {
			return r, true
		}
	}
	return dueRule{}, false
}

var researched = func() []researchedRow {
	rows, errs := parseResearched(researchedCSV)
	if len(errs) > 0 {
		panic("compliance: returns_researched.v1.csv: " + errs[0].Error())
	}
	return rows
}()

// researchedApplies extends packApplies with facts Records does not hold.
// placeholderActs maps the generic "not yet researched" obligations
// (returns_due_rules.v1.json not_researched) to the researched sheet's act code.
var placeholderActs = map[string]string{"Professional tax": "pt", "Labour welfare fund": "lwf"}

// researchedCovers reports whether the researched sheet has at least one row
// for the state and the act behind a generic placeholder obligation. Such a
// state has been researched: its rows are scheduled or listed as not computed
// with their own reason, so the generic "not yet researched" line would be
// stale (AI-T-03).
func researchedCovers(state, obligation string) bool {
	act, ok := placeholderActs[obligation]
	if !ok {
		return false
	}
	return ResearchedHas(state, act)
}

// ResearchedHas reports whether the researched sheet has a row for the state
// (any spelling) and act code.
func ResearchedHas(state, act string) bool {
	for _, r := range researched {
		if r.ActCode == act && SameState(r.Jurisdiction, state) {
			return true
		}
	}
	return false
}

func researchedApplies(kind string, loc workforce.Location) (bool, string) {
	switch kind {
	case "mah_installation":
		return false, "applies only to major accident hazard installations; Records does not hold that fact"
	case "hazardous_process":
		return false, "applies only where periodical medical examination is prescribed (hazardous processes); Records does not hold that fact"
	case "plantation":
		return false, "applies only to plantations; Records does not hold that fact"
	case "migrant_workmen":
		return false, "applies only where inter-State migrant workmen are employed; Records does not hold that fact"
	case "pt_employer":
		return true, ""
	}
	return packApplies(kind, loc)
}

// cycleStart is the first day of the cycle that ends in period.
func cycleStart(period string, months int) string {
	t, err := time.Parse("2006-01", period)
	if err != nil || months < 1 {
		return ""
	}
	return t.AddDate(0, 1-months, 0).Format("2006-01-02")
}

func researchedDue(r researchedRow, period string) (string, bool) {
	key := period[5:]
	if r.monthly {
		key = ""
	}
	od, ok := r.sched[key]
	if !ok {
		return "", false
	}
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return "", false
	}
	m := t.AddDate(0, od[0], 0)
	last := m.AddDate(0, 1, -1).Day()
	d := od[1]
	if d < 0 || d > last {
		d = last
	}
	return time.Date(m.Year(), m.Month(), d, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), true
}

func researchedProv(r researchedRow) workforce.Provenance {
	src := fmt.Sprintf("Researched returns sheet %s row %s: %s", ResearchedVersion, r.ID, r.SourceURL)
	if r.RuleRef != "" {
		src += " (" + r.RuleRef + ")"
	}
	st := "official_verified"
	if r.Verification != "verified" {
		st = "unverified"
	}
	note := "Due rule: " + r.DueRule + "; source kind: " + strings.ReplaceAll(r.SourceKind, "_", " ")
	if r.Notes != "" {
		note += "; " + r.Notes
	}
	return workforce.Provenance{Source: src, Status: st, Note: note}
}

func researchedName(r researchedRow) string {
	name := r.Title
	if r.Form != "" && r.Form != "-" && r.Form != "unverified" {
		name += " (" + r.Form + ")"
	}
	return name
}

// whyNotScheduled gives the reason a row produces no dated item, or "".
func whyNotScheduled(r researchedRow) string {
	switch {
	case r.LegalStatus == "draft":
		return "draft rules, not in force; listed for reference only"
	case r.LegalStatus == "not_in_force":
		return "rules published but not yet in force"
	case r.LegalStatus == "not_required":
		return "no separate return is required: " + r.DueRule
	case r.Verification != "verified":
		return "not verified from an official source (" + r.UnverifiedFields + "); no due date is computed"
	case r.Frequency == "event":
		return "event-based return, due " + r.DueRule
	case r.Periods == "":
		return "due rule not machine-readable: " + r.DueRule
	}
	return ""
}

// addResearched adds the researched rows for each location. A row whose
// rule_key names a sourced due rule is the same obligation: an agreeing due
// date is recorded as a corroboration of that item and a different one is
// listed with the conflict named. A row that gives the same due date as an
// owner-pack item of the same Act for the same period corroborates it.
// Pre-Code rows are scheduled only for cycles that start before the Codes'
// commencement; Code rows only for cycles that end on/after the rules took
// effect.
func addResearched(locs []workforce.Location, periods []string, today, commencement string, items *[]workforce.ReturnDue, unsupported *[]workforce.ReturnUnsupported, ruleOf map[string]string) {
	for _, loc := range locs {
		for _, r := range researched {
			if r.Jurisdiction != "Central" && !SameState(r.Jurisdiction, loc.State) {
				continue
			}
			name := researchedName(r)
			ok, why := researchedApplies(r.Applies, loc)
			if !ok {
				if why != "" {
					*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: name,
						Reason: fmt.Sprintf("Researched %s: %s.", r.ID, why)})
				}
				continue
			}
			if why := whyNotScheduled(r); why != "" {
				*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: name,
					Reason: fmt.Sprintf("Researched %s (%s, %s): %s. Source: %s", r.ID, r.Jurisdiction, r.Act, why, r.SourceURL)})
				continue
			}
			cycle := researchedFrequencies[r.Frequency]
			prov := researchedProv(r)
			cutNoted := false
			for _, p := range periods {
				due, ok := researchedDue(r, p)
				if !ok {
					continue
				}
				first := cycleStart(p, cycle)
				_, last := periodFirstLast(p)
				if r.ApplicableTo != "" && first > r.ApplicableTo {
					if r.Era == "pre_code" && !cutNoted {
						cutNoted = true
						*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: name,
							Reason: fmt.Sprintf("Researched %s: the Act was repealed by the Labour Codes from %s; cycles starting after %s are not scheduled — file the Code return instead.", r.ID, commencement, r.ApplicableTo)})
					}
					continue
				}
				if r.Era == "pre_code" && commencement != "" && first >= commencement {
					continue
				}
				from := r.ApplicableFrom
				if from == "" && r.Era == "code" {
					from = commencement
				}
				if from != "" && last < from {
					continue
				}
				it := workforce.ReturnDue{ID: ReturnID("res:"+r.ID, loc.ID, p), LocationID: loc.ID, LocationName: loc.Name, State: loc.State,
					Obligation: name, Authority: r.FiledWith, ActCode: r.ActCode, Period: p, DueDate: due,
					Status: dueStatus(due, today), ComputedStatus: dueStatus(due, today), Provenance: prov, Origin: "researched_rule"}
				if r.Era == "pre_code" && last > r.ApplicableTo {
					it.FormatNote = "covers wages up to " + r.ApplicableTo + " only (Act repealed by the Labour Codes)"
				}
				if r.RuleKey != "" {
					matched := -1
					for i := range *items {
						if x := &(*items)[i]; x.LocationID == loc.ID && x.Period == p && ruleOf[x.ID] == r.RuleKey {
							matched = i
						}
					}
					if matched >= 0 && (*items)[matched].DueDate == due {
						(*items)[matched].Corroborations = append((*items)[matched].Corroborations, prov)
						if it.FormatNote != "" && (*items)[matched].FormatNote == "" {
							(*items)[matched].FormatNote = it.FormatNote
						}
						continue
					}
					*items = append(*items, it)
					if matched >= 0 {
						msg := fmt.Sprintf("researched rule gives %s; official source %s gives %s for period %s", (*items)[matched].DueDate, r.ID, due, p)
						for _, i := range []int{matched, len(*items) - 1} {
							x := &(*items)[i]
							if x.Conflict == "" {
								x.Conflict = msg
							} else if !strings.Contains(x.Conflict, msg) {
								x.Conflict += " | " + msg
							}
						}
					}
					continue
				}
				dup := -1
				for i := range *items {
					if x := &(*items)[i]; x.LocationID == loc.ID && x.Origin == "owner_pack_rule" && x.ActCode == r.ActCode && x.Period == p && x.DueDate == due && r.Form != "unverified" && strings.Contains(x.Obligation, r.Form) {
						dup = i
					}
				}
				if dup < 0 {
					dup = ownerCalendarMatch(*items, loc.ID, r, due)
				}
				if dup >= 0 {
					(*items)[dup].Corroborations = append((*items)[dup].Corroborations, prov)
					if it.FormatNote != "" && (*items)[dup].FormatNote == "" {
						(*items)[dup].FormatNote = it.FormatNote
					}
					continue
				}
				*items = append(*items, it)
			}
		}
	}
}

// ownerCalendarMatch finds an owner-calendar entry for the same location
// and Act with the same due date and the same kind of return (annual or
// half-yearly by its name), so an agreeing official row confirms it instead
// of listing the return twice. Returns -1 when there is none.
func ownerCalendarMatch(items []workforce.ReturnDue, locID string, r researchedRow, due string) int {
	word := map[string]string{"annual": "annual", "half_yearly": "half yearly"}[r.Frequency]
	if word == "" {
		return -1
	}
	for i := range items {
		x := &items[i]
		if x.LocationID != locID || x.Origin != "owner_calendar" || x.ActCode != r.ActCode || x.DueDate != due {
			continue
		}
		name := strings.ToLower(strings.ReplaceAll(x.Obligation, "-", " "))
		if !strings.HasPrefix(name, word) {
			continue
		}
		return i
	}
	return -1
}

// ResearchedRow is the exported view of one researched return (docs, API).
type ResearchedRow struct {
	ID, Jurisdiction, Act, ActCode, Era, Form, Title, Frequency, DueRule, FiledWith, LegalStatus, Verification, SourceURL, RuleKey string
	Scheduled                                                                                                                      bool
}

// ResearchedReturns lists the researched sheet in file order.
func ResearchedReturns() []ResearchedRow {
	out := make([]ResearchedRow, 0, len(researched))
	for _, r := range researched {
		out = append(out, ResearchedRow{ID: r.ID, Jurisdiction: r.Jurisdiction, Act: r.Act, ActCode: r.ActCode, Era: r.Era, Form: r.Form, Title: r.Title,
			Frequency: r.Frequency, DueRule: r.DueRule, FiledWith: r.FiledWith, LegalStatus: r.LegalStatus, Verification: r.Verification,
			SourceURL: r.SourceURL, RuleKey: r.RuleKey, Scheduled: whyNotScheduled(r) == ""})
	}
	return out
}

// ResearchedCounts counts researched rows by jurisdiction (for docs/tests).
func ResearchedCounts() map[string]int {
	m := map[string]int{}
	for _, r := range researched {
		m[r.Jurisdiction]++
	}
	return m
}
