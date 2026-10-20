// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

var freshStatuses = map[string]bool{"fresh": true, "due": true, "stale": true, "unknown": true}

// Every legal parameter family and jurisdiction held anywhere in the
// compliance data has a freshness entry, and every entry is well formed.
func TestFreshnessRegistryIntegrity(t *testing.T) {
	ids := map[string]bool{}
	for _, e := range FreshnessEntries() {
		if ids[e.ID] {
			t.Errorf("duplicate entry %s", e.ID)
		}
		ids[e.ID] = true
		if e.ID != e.Family+"/"+e.Jurisdiction || e.FamilyLabel == "" {
			t.Errorf("%s: id/label malformed", e.ID)
		}
		if !freshStatuses[e.StatusAtBuild] {
			t.Errorf("%s: status_at_build %q", e.ID, e.StatusAtBuild)
		}
		for _, d := range []string{e.AsOf, e.CoveredThrough, e.LastVerified, e.NextExpected} {
			if d != "" && !isDate(d) {
				t.Errorf("%s: bad date %q", e.ID, d)
			}
		}
		if e.NextExpected != "" && e.AsOf != "" && e.NextExpected <= e.AsOf {
			t.Errorf("%s: next expected revision %s not after as_of %s", e.ID, e.NextExpected, e.AsOf)
		}
		// the stored status equals the rule applied on the build date
		if b, _ := time.Parse("2006-01-02", FreshnessBuilt()); FreshnessStatus(e, b) != e.StatusAtBuild {
			t.Errorf("%s: status on build date %s, stored %s", e.ID, FreshnessStatus(e, b), e.StatusAtBuild)
		}
	}
	need := func(family, jur string) {
		t.Helper()
		if _, ok := FreshnessFor(family, jur); !ok {
			t.Errorf("no freshness entry for %s/%s", family, jur)
		}
	}
	for _, e := range RuleMWEntries("") {
		need("min_wage", e.State)
	}
	for _, r := range Research().MinWage {
		need("min_wage", r.State)
	}
	need("min_wage", "Lakshadweep")
	for _, s := range RuleLWFTable() {
		need("lwf", s.State)
	}
	for _, s := range RuleLeaveTable() {
		need("leave", s.State)
	}
	for _, s := range RuleNFHTable() {
		need("nfh", s.State)
	}
	reg := MustNew().Registry()
	for _, p := range append(reg.Params, mustRulesParams(t)...) {
		fam := paramFamily(p.Key)
		if p.Provenance.Status == "engineering_default" || map[string]bool{"arith": true, "dob": true, "attendance": true, "anomaly": true, "risk": true, "completeness": true}[fam] {
			continue
		}
		need(fam, p.Jurisdiction)
	}
	for _, f := range []string{"epf", "esi", "bonus", "gratuity", "holidays", "labour_codes", "returns_due_dates", "code_rules"} {
		need(f, "Central")
	}
}

func mustRulesParams(t *testing.T) []Param {
	t.Helper()
	var d struct {
		Parameters []Param `json:"parameters"`
	}
	if err := json.Unmarshal(ruleParamsJSON, &d); err != nil {
		t.Fatal(err)
	}
	return d.Parameters
}

// Research rows carry full provenance and conflicts point at real rows.
func TestResearchRowsProvenance(t *testing.T) {
	doc := Research()
	if len(doc.MinWage) == 0 || len(doc.Conflicts) == 0 {
		t.Fatalf("research file empty: %d rows, %d conflicts", len(doc.MinWage), len(doc.Conflicts))
	}
	rows := map[string]bool{}
	for _, r := range doc.MinWage {
		rows[r.ID] = true
		p := r.Provenance
		if p.Status != "records_research_unverified" || !strings.HasPrefix(p.SourceURL, "https://") || !isDate(p.Retrieved) || !isDate(p.DocumentDate) || len(p.SHA256) != 64 {
			t.Errorf("%s: provenance incomplete: %+v", r.ID, p)
		}
		if !isDate(r.EffectiveFrom) || (r.EffectiveTo != "" && r.EffectiveTo < r.EffectiveFrom) {
			t.Errorf("%s: effective dates %s..%s", r.ID, r.EffectiveFrom, r.EffectiveTo)
		}
		if r.Monthly <= 0 {
			t.Errorf("%s: monthly rate %v", r.ID, r.Monthly)
		}
	}
	for _, c := range doc.Conflicts {
		if c.Family == "min_wage" && !rows[c.ResearchRef] {
			t.Errorf("conflict %s references unknown row %s", c.ID, c.ResearchRef)
		}
		if c.Decision != "notification" || len(c.OwnerValue) == 0 {
			t.Errorf("conflict %s: decision %q, owner value %v", c.ID, c.Decision, c.OwnerValue)
		}
	}
}

// Status follows the clock: fresh before the expected revision, due in the
// grace window, stale after; families without a cycle age by review_days.
func TestFreshnessStatusFixedClock(t *testing.T) {
	e := FreshnessEntry{AsOf: "2026-04-01", LastVerified: "2026-10-19", RevisionCycle: "apr_oct", NextExpected: "2026-10-01", GraceDays: 45, HeldRows: 4}
	for _, c := range []struct{ on, want string }{{"2026-09-30", "fresh"}, {"2026-10-01", "due"}, {"2026-11-14", "due"}, {"2026-11-15", "stale"}} {
		if got := FreshnessStatus(e, day(c.on)); got != c.want {
			t.Errorf("cycled entry on %s: %s, want %s", c.on, got, c.want)
		}
	}
	e.LeadDays = 30
	if got := FreshnessStatus(e, day("2026-09-05")); got != "due" {
		t.Errorf("within lead days: %s, want due", got)
	}
	n := FreshnessEntry{AsOf: "2025-11-21", LastVerified: "2026-10-19", ReviewDays: 90, HeldRows: 2}
	for _, c := range []struct{ on, want string }{{"2027-01-17", "fresh"}, {"2027-02-01", "due"}, {"2027-05-01", "stale"}} {
		if got := FreshnessStatus(n, day(c.on)); got != c.want {
			t.Errorf("uncycled entry on %s: %s, want %s", c.on, got, c.want)
		}
	}
	if got := FreshnessStatus(FreshnessEntry{HeldRows: 3}, day("2026-10-19")); got != "unknown" {
		t.Errorf("never verified: %s", got)
	}
	if got := FreshnessStatus(FreshnessEntry{LastVerified: "2026-10-19", RevisionCycle: "apr_oct"}, day("2026-10-19")); got != "unknown" {
		t.Errorf("nothing held: %s", got)
	}
	// real entries: Delhi (last rows Oct 2025) is stale in Oct 2026; Gujarat (Oct 2026 rows) is fresh
	// until the April 2027 revision is due, then stale six weeks later.
	dl, _ := FreshnessFor("min_wage", "New Delhi")
	if got := FreshnessStatus(dl, day("2026-10-19")); got != "stale" {
		t.Errorf("Delhi on 19 Oct 2026: %s, want stale", got)
	}
	gj, _ := FreshnessFor("min_wage", "Gujarat")
	if FreshnessStatus(gj, day("2026-10-19")) != "fresh" || FreshnessStatus(gj, day("2027-04-02")) != "due" || FreshnessStatus(gj, day("2027-06-01")) != "stale" {
		t.Errorf("Gujarat: %s / %s / %s", FreshnessStatus(gj, day("2026-10-19")), FreshnessStatus(gj, day("2027-04-02")), FreshnessStatus(gj, day("2027-06-01")))
	}
	if !strings.Contains(FreshnessLabel(gj), "Minimum wages Gujarat: as of 1 Oct 2026, verified 19 Oct 2026; next revision expected Apr 2027") {
		t.Errorf("label: %s", FreshnessLabel(gj))
	}
	if w := FreshnessPeriodWarning(gj, "2027-04-01"); !strings.Contains(w, "revision was expected from 1 Apr 2027") {
		t.Errorf("period warning: %q", w)
	}
	if w := FreshnessPeriodWarning(gj, "2026-10-01"); w != "" {
		t.Errorf("no warning expected for Oct 2026: %q", w)
	}
}

// New rows parse and are picked by effective date; owner rows keep precedence.
func TestResearchMWPickedByEffectiveDate(t *testing.T) {
	cases := []struct {
		state, zone, skill, date string
		want                     float64
		ok                       bool
	}{
		{"Gujarat", "Zone I", "unskilled", "2026-10-15", 13637, true},
		{"Gujarat", "Zone II", "skilled", "2027-03-31", 13897, true},
		{"Gujarat", "Zone I", "unskilled", "2026-09-30", 0, false}, // April cycle: owner rows only
		{"Telangana", "Zone I", "unskilled", "2026-05-15", 13108, true},
		{"Telangana", "Zone I", "unskilled", "2026-06-15", 16000, true},
		{"West Bengal", "Zone B", "skilled", "2026-08-01", 11807, true},
		{"Odisha", "", "highly_skilled", "2026-10-01", 16328, true},
	}
	for _, c := range cases {
		fl, ok := researchMWLookup(c.state, c.zone, c.skill, "", c.date)
		if ok != c.ok {
			t.Errorf("%s %s %s %s: ok=%v", c.state, c.zone, c.skill, c.date, ok)
			continue
		}
		if ok {
			if got, _ := fl.monthly.Float64(); got != c.want {
				t.Errorf("%s %s %s %s: %v, want %v", c.state, c.zone, c.skill, c.date, got, c.want)
			}
		}
	}
}

func freshLoc(id, state, zone string) workforce.Location {
	return workforce.Location{ID: id, Name: state + " (synthetic)", State: state, MWZone: zone, EstablishmentTypes: []string{"shop", "commercial"}}
}

func freshRun(t *testing.T, loc workforce.Location, period, rate string) workforce.ValidationReport {
	t.Helper()
	old := freshnessNow
	freshnessNow = func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { freshnessNow = old })
	e := emp("E1")
	e.LocationID, e.SkillCategory = loc.ID, "unskilled"
	m := month("E1", loc.ID, period, map[string]string{"basic": rate}, nil)
	m.RateOfWages, m.RateBasis = rate, "monthly"
	return MustNew().Validate(ds([]workforce.Employee{e}, m), []workforce.Location{loc}, []string{period}, workforce.TierPremium)
}

func freshOf(rep workforce.ValidationReport, id string) (workforce.ParamFreshness, bool) {
	for _, f := range rep.Freshness {
		if f.ID == id {
			return f, true
		}
	}
	return workforce.ParamFreshness{}, false
}

// A validation result carries the freshness of the parameters it used.
func TestValidationCarriesFreshness(t *testing.T) {
	// Gujarat, October 2026: no owner row is in force, the researched row is applied.
	rep := freshRun(t, freshLoc("L-GJ", "Gujarat", "Zone I"), "2026-10", "13000.00")
	f, ok := freshOf(rep, "min_wage/Gujarat")
	if !ok {
		t.Fatalf("no min_wage/Gujarat freshness in report: %+v", rep.Freshness)
	}
	if f.Status != "fresh" || f.AsOf != "2026-10-01" || f.StaleForPeriod || !strings.Contains(f.Label, "verified 19 Oct 2026") {
		t.Errorf("Gujarat freshness: %+v", f)
	}
	var mw []workforce.Finding
	for _, x := range rep.Findings {
		if x.Check == "PREM_MIN_WAGE" {
			mw = append(mw, x)
		}
	}
	if len(mw) != 1 || !strings.Contains(mw[0].Message, "researched rate") || !strings.Contains(mw[0].Message, "13637.00") || mw[0].Rule.Status != "records_research_unverified" {
		t.Errorf("researched minimum wage not applied: %+v", mw)
	}
	if _, ok := freshOf(rep, "epf/Central"); !ok {
		t.Errorf("EPF parameters used but no epf/Central freshness: %+v", rep.Freshness)
	}
	// Karnataka, June 2026: under owner ruling D-022 the notified rate (23,376.43) is applied, not the owner row (24,407.23).
	rep = freshRun(t, freshLoc("L-KA2", "Karnataka", "Zone -1"), "2026-06", "23000.00")
	kf, ok := freshOf(rep, "min_wage/Karnataka")
	if !ok || len(kf.Conflicts) == 0 || kf.ResearchResult != "resolved_d022" {
		t.Fatalf("Karnataka freshness: %+v", kf)
	}
	n := 0
	for _, x := range rep.Findings {
		if x.Check == "PREM_MIN_WAGE" {
			n++
			if !strings.Contains(x.Message, "23376.43") || strings.Contains(x.Message, "24407.23") || !strings.Contains(x.Rule.Note, "D-022") {
				t.Errorf("notified Karnataka rate not applied: %s / %s", x.Message, x.Rule.Note)
			}
		}
	}
	if n != 1 {
		t.Errorf("Karnataka minimum-wage findings: %d", n)
	}
	// Haryana, November 2026: the rate held is as of April 2026 and the October revision is missing.
	rep = freshRun(t, freshLoc("L-HR", "Haryana", ""), "2026-11", "16000.00")
	hf, ok := freshOf(rep, "min_wage/Haryana")
	if !ok || !hf.StaleForPeriod || hf.Status != "due" || !strings.Contains(hf.Warning, "revision was expected from 1 Oct 2026") {
		t.Errorf("Haryana stale warning: %+v", hf)
	}
}

func day(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }

func mwCal(t *testing.T, jur string) MWCalendarEntry {
	t.Helper()
	for _, e := range MWCalendar() {
		if e.Jurisdiction == jur {
			return e
		}
	}
	t.Fatalf("no calendar entry for %s", jur)
	return MWCalendarEntry{}
}

// The calendar covers every state/UT and the Central sphere with a cycle basis.
func TestMWCalendarCoverage(t *testing.T) {
	cal := MWCalendar()
	if len(cal) != 37 {
		t.Fatalf("calendar entries: %d, want 36 states/UTs + Central", len(cal))
	}
	for _, e := range cal {
		if e.Cycle == "" || e.CycleBasis == "" {
			t.Errorf("%s: cycle %q basis %q", e.Jurisdiction, e.Cycle, e.CycleBasis)
		}
		if e.AsOf != "" && e.NextExpected != NextRevision(e.Cycle, e.AsOf) {
			t.Errorf("%s: next expected %s, rule gives %s", e.Jurisdiction, e.NextExpected, NextRevision(e.Cycle, e.AsOf))
		}
		if n := e.LastNotification; n != nil && (!isDate(n.Date) || !strings.HasPrefix(n.SourceURL, "https://")) {
			t.Errorf("%s: last notification %+v", e.Jurisdiction, n)
		}
	}
	if mwCal(t, "Kerala").Cycle != "sector_wise" || mwCal(t, "Maharashtra").Cycle != "jan_jul" {
		t.Error("Kerala / Maharashtra cycles")
	}
}

// upcoming → due → overdue with a fixed clock; current well before the date.
func TestMWCycleStatusTransitions(t *testing.T) {
	gj := mwCal(t, "Gujarat") // as of 1 Oct 2026, expected 1 Apr 2027
	set := DefaultReviewSettings()
	for _, c := range []struct{ on, want string }{
		{"2027-02-15", "current"}, {"2027-03-01", "current"}, {"2027-03-02", "upcoming"}, {"2027-04-01", "due"},
		{"2027-05-16", "due"}, {"2027-05-17", "overdue"},
	} {
		st := MWCycleStatus(gj, day(c.on), set, nil)
		if st.Status != c.want || st.Expected != "2027-04-01" {
			t.Errorf("Gujarat on %s: %s (expected %s), want %s", c.on, st.Status, st.Expected, c.want)
		}
	}
	// N and M are settings
	st := MWCycleStatus(gj, day("2027-02-15"), ReviewSettings{UpcomingDays: 60, OverdueDays: 10}, nil)
	if st.Status != "upcoming" {
		t.Errorf("N=60: %s", st.Status)
	}
	if st := MWCycleStatus(gj, day("2027-04-12"), ReviewSettings{UpcomingDays: 60, OverdueDays: 10}, nil); st.Status != "overdue" {
		t.Errorf("M=10: %s", st.Status)
	}
	// cycle override
	if st := MWCycleStatus(gj, day("2026-12-20"), ReviewSettings{Cycles: map[string]string{"Gujarat": "jan_jul"}}, nil); st.Expected != "2027-01-01" || st.Status != "upcoming" {
		t.Errorf("cycle override: %+v", st.Status)
	}
	// Delhi: rates held as of 1 Oct 2025, so overdue in October 2026
	if st := MWCycleStatus(mwCal(t, "Delhi"), day("2026-10-19"), set, nil); st.Status != "overdue" || st.Expected != "2026-04-01" {
		t.Errorf("Delhi: %s %s", st.Status, st.Expected)
	}
}

// A published release moves as_of and returns the state to current; a
// recorded "no revision this cycle" closes that cycle only.
func TestMWCycleCloseOut(t *testing.T) {
	gj := mwCal(t, "Gujarat")
	on := day("2027-05-20")
	if MWCycleStatus(gj, on, DefaultReviewSettings(), nil).Status != "overdue" {
		t.Fatal("precondition: overdue")
	}
	pub := []ReviewClosure{{Kind: "mw_cycle", Jurisdiction: "Gujarat", Cycle: "2027-04-01", Outcome: "published", NewAsOf: "2027-04-01", ReleaseID: "rel_1", SourceURL: "https://example.org/n"}}
	st := MWCycleStatus(gj, on, DefaultReviewSettings(), pub)
	if st.Status != "current" || st.EffectiveAsOf != "2027-04-01" || st.Expected != "2027-10-01" {
		t.Errorf("after publish: %s as_of %s expected %s", st.Status, st.EffectiveAsOf, st.Expected)
	}
	none := []ReviewClosure{{Kind: "mw_cycle", Jurisdiction: "Gujarat", Cycle: "2027-04-01", Outcome: "no_revision", SourceURL: "https://example.org/none"}}
	st = MWCycleStatus(gj, on, DefaultReviewSettings(), none)
	if st.Status != "current" || st.EffectiveAsOf != "2026-10-01" || st.Expected != "2027-10-01" {
		t.Errorf("after no-revision: %s as_of %s expected %s", st.Status, st.EffectiveAsOf, st.Expected)
	}
	// the next cycle comes due in its turn
	if st := MWCycleStatus(gj, day("2027-10-05"), DefaultReviewSettings(), none); st.Status != "due" {
		t.Errorf("next cycle: %s", st.Status)
	}
	// another state's close-out does not apply
	if st := MWCycleStatus(gj, on, DefaultReviewSettings(), []ReviewClosure{{Kind: "mw_cycle", Jurisdiction: "Odisha", Cycle: "2027-04-01", Outcome: "no_revision"}}); st.Status != "overdue" {
		t.Errorf("other state's close-out applied: %s", st.Status)
	}
}

// Quarterly items appear from the first working day of the quarter, one per
// family and jurisdiction other than minimum wages, with stable ids.
func TestQuarterlyReviewItems(t *testing.T) {
	want := 0
	for _, e := range FreshnessEntries() {
		if e.Family != "min_wage" {
			want++
		}
	}
	a := QuarterlyReviewItems(day("2026-10-19"), DefaultReviewSettings())
	b := QuarterlyReviewItems(day("2026-12-31"), DefaultReviewSettings())
	if len(a) != want || len(b) != want {
		t.Fatalf("items: %d / %d, want %d", len(a), len(b), want)
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Quarter != "2026-10-01" || a[i].DueDate != "2026-10-01" {
			t.Fatalf("not idempotent within the quarter: %+v / %+v", a[i], b[i])
		}
	}
	// 1 Jan 2028 is a Saturday: nothing until Monday 3 Jan
	if n := len(QuarterlyReviewItems(day("2028-01-01"), DefaultReviewSettings())); n != 0 {
		t.Errorf("items on a Saturday quarter start: %d", n)
	}
	c := QuarterlyReviewItems(day("2028-01-03"), DefaultReviewSettings())
	if len(c) != want || c[0].DueDate != "2028-01-03" || !strings.HasPrefix(c[0].ID, "q:2028-01-01:") {
		t.Errorf("first working day: %d items, %+v", len(c), c[0])
	}
	// quarter starts are a setting
	fy := ReviewSettings{QuarterStartMonths: []int{2, 5, 8, 11}}
	if q := QuarterStart(day("2026-10-19"), fy); q.Format("2006-01-02") != "2026-08-01" {
		t.Errorf("custom quarters: %s", q.Format("2006-01-02"))
	}
	if q := QuarterStart(day("2027-01-10"), fy); q.Format("2006-01-02") != "2026-11-01" {
		t.Errorf("custom quarters across the year: %s", q.Format("2006-01-02"))
	}
}

// Owner ruling D-022: every conflict is resolved in favour of the notified
// value; Haryana highly skilled uses the notified 19,425.85; the Labour Codes
// switch on 21 Nov 2025; the September 2026 PF due date is 31 Oct 2026.
func TestOwnerRulingD022(t *testing.T) {
	for _, c := range Research().Conflicts {
		if c.Status != "resolved" || c.Decision != "notification" || !strings.Contains(c.Resolution, "D-022") {
			t.Errorf("conflict %s not resolved under D-022: %+v", c.ID, c)
		}
	}
	fl, ok := researchMWLookupWhere("Haryana", "", "highly_skilled", "", "2026-06-01", func(r *ResearchMWRow) bool { return r.PrevailsOverOwner })
	if v, _ := fl.monthly.Float64(); !ok || v != 19425.85 {
		t.Errorf("Haryana highly skilled: %v %v", ok, v)
	}
	// owner rows remain held for history
	held := false
	for _, e := range RuleMWEntries("Karnataka") {
		if e.EffectiveFrom == "2026-05-22" && e.Monthly == 24407.23 {
			held = true
		}
	}
	if !held {
		t.Error("owner Karnataka row no longer held")
	}
	e := MustNew()
	if d, _ := e.Commencement(); d != "2025-11-21" || e.Regime("2025-10") != "pre_code" || e.Regime("2025-12") != "labour_code" {
		t.Errorf("Labour Code switch: %s, 2025-10 %s, 2025-12 %s", d, e.Regime("2025-10"), e.Regime("2025-12"))
	}
	loc := workforce.Location{ID: "L-PF", Name: "PF site (synthetic)", State: "Maharashtra", EstablishmentTypes: []string{"factory"}}
	items, _ := e.ReturnsCalendar([]workforce.Location{loc}, "2026-09", "2026-10", "2026-10-20")
	moved := 0
	for _, it := range items {
		if it.ActCode == "pf" && strings.Contains(it.Note, "D-022") {
			moved++
			if it.DueDate != "2026-10-31" || it.ComputedStatus != "due" {
				t.Errorf("PF item %s: due %s status %s", it.Obligation, it.DueDate, it.ComputedStatus)
			}
		}
		if it.ActCode == "pf" && (it.Period == "2026-09" || it.PeriodBasis == "due_month") && strings.HasPrefix(strings.ToLower(it.Obligation), "pf remittance") && it.DueDate == "2026-10-15" {
			t.Errorf("PF remittance still due 15 Oct 2026: %+v", it)
		}
	}
	if moved == 0 {
		t.Error("no PF item carries the extended due date")
	}
}
