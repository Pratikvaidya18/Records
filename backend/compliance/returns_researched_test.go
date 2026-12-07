package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// TestResearchedSheetLoads: the embedded sheet parses with no errors, every
// row names an official source, and IDs are unique and do not collide with
// owner-pack IDs or sourced due-rule keys.
func TestResearchedSheetLoads(t *testing.T) {
	rows, errs := parseResearched(researchedCSV)
	for _, e := range errs {
		t.Error(e)
	}
	if len(rows) == 0 || len(rows) != len(researched) {
		t.Fatalf("parsed %d rows, loaded %d", len(rows), len(researched))
	}
	taken := map[string]string{}
	for _, d := range dueRules {
		taken[d.key] = "due rule"
	}
	for _, s := range pack.Statutory {
		taken[s.ID] = "owner pack"
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ID] {
			t.Errorf("duplicate id %s", r.ID)
		}
		seen[r.ID] = true
		if w, ok := taken[r.ID]; ok {
			t.Errorf("id %s collides with a %s id", r.ID, w)
		}
		if !strings.HasPrefix(r.SourceURL, "http") || r.SourceKind == "" {
			t.Errorf("%s: source url/kind missing", r.ID)
		}
		if _, ok := researchedFrequencies[r.Frequency]; !ok && r.Frequency != "event" {
			t.Errorf("%s: frequency %q", r.ID, r.Frequency)
		}
		if strings.TrimSpace(r.DueRule) == "" {
			t.Errorf("%s: no due rule text", r.ID)
		}
		if r.Verification != "verified" && r.UnverifiedFields == "" {
			t.Errorf("%s: unverified row must name the unverified fields", r.ID)
		}
		if len(r.sched) > 0 && (r.Verification != "verified" || r.Frequency == "event") {
			t.Errorf("%s: only verified periodic rows may carry a schedule", r.ID)
		}
		if r.Era == "pre_code" && r.ApplicableTo == "" {
			t.Errorf("%s: pre-Code row needs applicable_to", r.ID)
		}
	}
}

// TestResearchedSheetRejectsBadRows: the loader refuses rows that would
// invent data (no source, unknown frequency, unverified with a schedule,
// duplicate id, unknown rule key, schedule not matching the cycle).
func TestResearchedSheetRejectsBadRows(t *testing.T) {
	head := strings.Join(researchedHeader, ",") + "\n"
	good := []string{"X-1", "Goa", "Act", "pt", "continuing", "Form 1", "Title", "annual", "03", "1", "30", "by 30 April", "Authority", "all", "", "", "in_force", "verified", "", "r.1", "https://example.gov.in/a.pdf", "act_rules_government_host", "", ""}
	line := func(mod map[int]string) string {
		f := append([]string(nil), good...)
		for i, v := range mod {
			f[i] = v
		}
		return strings.Join(f, ",") + "\n"
	}
	if _, errs := parseResearched([]byte(head + line(nil))); len(errs) != 0 {
		t.Fatalf("good row rejected: %v", errs)
	}
	for name, body := range map[string]string{
		"no source":           line(map[int]string{20: ""}),
		"bad frequency":       line(map[int]string{7: "fortnightly"}),
		"unverified schedule": line(map[int]string{17: "unverified", 18: "due_rule"}),
		"unverified no field": line(map[int]string{17: "unverified", 8: "", 9: "", 10: ""}),
		"bad jurisdiction":    line(map[int]string{1: "Bombay"}),
		"bad rule key":        line(map[int]string{22: "no_such_rule"}),
		"periods vs cycle":    line(map[int]string{8: "03,09"}),
		"pre_code no end":     line(map[int]string{4: "pre_code"}),
		"duplicate id":        line(nil) + line(nil),
		"repeated month":      line(map[int]string{7: "half_yearly", 8: "06,06"}),
	} {
		if _, errs := parseResearched([]byte(head + body)); len(errs) == 0 {
			t.Errorf("%s: row accepted", name)
		}
	}
}

func resItems(items []workforce.ReturnDue, id string) []workforce.ReturnDue {
	var out []workforce.ReturnDue
	src := "row " + id + ":"
	for _, it := range items {
		if it.Origin == "researched_rule" && strings.Contains(it.Provenance.Source, src) {
			out = append(out, it)
		}
	}
	return out
}

// TestResearchedCodeEraCutoff: a pre-Code row (ER-I under the repealed
// Employment Exchanges Act) is scheduled only for quarters that start before
// the Codes' commencement, with a note for the straddling quarter; a Code row
// (UP SS rules) only from the date the State rules took effect.
func TestResearchedCodeEraCutoff(t *testing.T) {
	e := eng_(t)
	locs := []workforce.Location{
		{ID: "L-UP", Name: "Noida", State: "Uttar Pradesh", EstablishmentTypes: []string{"factory", "shop"}},
		{ID: "L-LA", Name: "Leh", State: "Ladakh", EstablishmentTypes: []string{"factory", "shop"}},
	}
	items, unsupported := e.ReturnsCalendar(locs, "2025-01", "2026-12", "2026-12-07")

	er := resItems(items, "C-L-EE-ER1")
	var dues []string
	for _, it := range er {
		if it.LocationID != "L-UP" {
			continue
		}
		dues = append(dues, it.Period+">"+it.DueDate)
		if it.Period >= "2026-01" {
			t.Errorf("ER-I for %s scheduled after the Codes", it.Period)
		}
		if it.Period == "2025-12" && !strings.Contains(it.FormatNote, "covers wages up to") {
			t.Errorf("ER-I Q4 2025 needs the cut-off note, got %q", it.FormatNote)
		}
	}
	// Official er1 now also uses "within 30 days", so the researched row only
	// corroborates; the sourced item for Q4 2025 carries the cut-off note.
	if len(dues) != 0 {
		t.Errorf("ER-I researched items for L-UP = %v, want none (they corroborate er1)", dues)
	}
	var q4 *workforce.ReturnDue
	for i := range items {
		it := &items[i]
		if it.LocationID == "L-UP" && it.Origin == "sourced_rule" && it.Period == "2025-12" && strings.Contains(it.Obligation, "ER-I") {
			q4 = it
		}
		if it.LocationID == "L-UP" && it.Origin == "sourced_rule" && strings.Contains(it.Obligation, "ER-I") && it.Period >= "2026-01" {
			t.Errorf("er1 scheduled %s after the Codes", it.Period)
		}
	}
	if q4 == nil || q4.DueDate != "2026-01-30" || !strings.Contains(q4.FormatNote, "covers wages up to") {
		t.Errorf("er1 Q4 2025 = %+v, want due 2026-01-30 with the cut-off note", q4)
	}
	cut := false
	for _, u := range unsupported {
		if u.LocationID == "L-UP" && strings.Contains(u.Reason, "C-L-EE-ER1") && strings.Contains(u.Reason, "repealed by the Labour Codes") {
			cut = true
		}
	}
	if !cut {
		t.Error("ER-I cycles after the Codes must be listed as unsupported")
	}

	want := map[string]map[string]string{ // id -> period -> due
		"UP-SS-UAR": {"2026-12": "2027-02-01"},
		"LA-OSH-AR": {"2026-12": "2027-02-28"},
		"LA-SS-UAR": {"2026-12": "2027-02-01"},
	}
	for id, ps := range want {
		got := map[string]string{}
		for _, it := range resItems(items, id) {
			got[it.Period] = it.DueDate
		}
		for p, d := range ps {
			if got[p] != d {
				t.Errorf("%s %s due %q, want %s (all: %v)", id, p, got[p], d, got)
			}
		}
		if _, ok := got["2025-12"]; ok {
			t.Errorf("%s scheduled for 2025, before the State rules took effect", id)
		}
	}
}

// TestResearchedUnverifiedNotScheduled: unverified, draft and event rows give
// no dated item; each is listed as unsupported with its reason.
func TestResearchedUnverifiedNotScheduled(t *testing.T) {
	locs := []workforce.Location{}
	states := map[string]bool{}
	for _, r := range researched {
		if r.Jurisdiction != "Central" && !states[r.Jurisdiction] {
			states[r.Jurisdiction] = true
			locs = append(locs, workforce.Location{ID: "L-" + r.Jurisdiction, Name: r.Jurisdiction, State: r.Jurisdiction, EstablishmentTypes: []string{"factory", "shop", "contract_labour"}})
		}
	}
	items, unsupported := eng_(t).ReturnsCalendar(locs, "2025-01", "2026-12", "2026-12-07")
	for _, r := range researched {
		if whyNotScheduled(r) == "" {
			continue
		}
		if n := len(resItems(items, r.ID)); n != 0 {
			t.Errorf("%s (%s/%s) produced %d dated items", r.ID, r.Verification, r.LegalStatus, n)
		}
		listed := false
		for _, u := range unsupported {
			if strings.Contains(u.Reason, "Researched "+r.ID+" ") || strings.Contains(u.Reason, "Researched "+r.ID+":") {
				listed = true
				break
			}
		}
		if !listed && r.Jurisdiction != "Central" {
			t.Errorf("%s not listed as unsupported", r.ID)
		}
	}
	for _, it := range items {
		if it.Origin == "researched_rule" && it.Provenance.Status != "official_verified" {
			t.Errorf("%s: researched item status %s", it.ID, it.Provenance.Status)
		}
	}
}

// TestResearchedCorroboratesSourcedRule: a researched row keyed to a sourced
// rule with the same due date adds a corroboration, not a second item.
func TestResearchedCorroboratesSourcedRule(t *testing.T) {
	locs := []workforce.Location{{ID: "L-MH", Name: "Pune", State: "Maharashtra", EstablishmentTypes: []string{"shop"}},
		{ID: "L-KA", Name: "Bengaluru", State: "Karnataka", EstablishmentTypes: []string{"shop"}}}
	items, _ := eng_(t).ReturnsCalendar(locs, "2026-06", "2026-12", "2026-12-07")
	for _, id := range []string{"C-EPF-ECR-2026", "MH-LWF-6BB", "KA-LWF-7A"} {
		if n := len(resItems(items, id)); n != 0 {
			t.Errorf("%s added %d items; it agrees with the sourced rule and must only corroborate", id, n)
		}
	}
	corr := map[string]int{}
	for _, it := range items {
		for _, c := range it.Corroborations {
			for _, id := range []string{"C-EPF-ECR-2026", "MH-LWF-6BB", "KA-LWF-7A"} {
				if strings.Contains(c.Source, "row "+id+":") {
					corr[id]++
				}
			}
		}
	}
	if corr["C-EPF-ECR-2026"] < 6 || corr["MH-LWF-6BB"] < 2 || corr["KA-LWF-7A"] < 1 {
		t.Errorf("corroborations = %v, want ECR on Jun–Dec 2026 (>=6) and LWF Jun+Dec (>=2)", corr)
	}
}

// TestResearchedCountsByJurisdiction pins the sheet size so additions and
// removals are deliberate.
func TestResearchedCountsByJurisdiction(t *testing.T) {
	c := ResearchedCounts()
	total := 0
	for j, n := range c {
		if !researchedJurisdictions[j] {
			t.Errorf("unknown jurisdiction %q", j)
		}
		total += n
	}
	if total != 148 || len(c) != 36 {
		t.Errorf("sheet has %d rows over %d jurisdictions, want 148 over 36 (update the pin with the sheet)", total, len(c))
	}
	for j, n := range map[string]int{"Central": 12, "Meghalaya": 1, "Chhattisgarh": 3, "Uttar Pradesh": 8, "Tamil Nadu": 6, "Andhra Pradesh": 5, "Ladakh": 4, "Gujarat": 5, "Maharashtra": 2, "Karnataka": 4, "Delhi": 4, "Haryana": 9, "West Bengal": 4} {
		if c[j] != n {
			t.Errorf("%s: %d rows, want %d", j, c[j], n)
		}
	}
}

// TestResearchedFactoriesCutoff: State Factories Rules returns (Act repealed
// from 21-11-2025) are dated for cycles that began before the Codes, the
// straddling cycle carries the cut-off note, and later cycles are dropped.
// A half-yearly return prescribed only for January–June has no December
// instance. An owner-calendar entry with the same date is confirmed, not
// duplicated.
func TestResearchedFactoriesCutoff(t *testing.T) {
	locs := []workforce.Location{
		{ID: "L-GJ", Name: "Vadodara", State: "Gujarat", EstablishmentTypes: []string{"factory"}},
		{ID: "L-KA", Name: "Mysuru", State: "Karnataka", EstablishmentTypes: []string{"factory"}},
		{ID: "L-KAS", Name: "Bengaluru shop", State: "Karnataka", EstablishmentTypes: []string{"shop"}},
	}
	items, _ := eng_(t).ReturnsCalendar(locs, "2025-01", "2026-12", "2026-12-07")
	got := func(id, loc string) map[string]workforce.ReturnDue {
		m := map[string]workforce.ReturnDue{}
		for _, it := range resItems(items, id) {
			if it.LocationID == loc {
				m[it.Period] = it
			}
		}
		return m
	}
	gj25 := got("GJ-FACT-25", "L-GJ")
	if gj25["2025-06"].DueDate != "2025-07-15" {
		t.Errorf("GJ Form 25 Jan–Jun 2025 due %q, want 2025-07-15", gj25["2025-06"].DueDate)
	}
	if _, ok := gj25["2026-06"]; ok {
		t.Error("GJ Form 25 for Jan–Jun 2026 is a repealed-Act return; it must not be scheduled")
	}
	// Official calendar now due 21 Feb, so GJ-FACT-24 only corroborates it.
	gj24 := got("GJ-FACT-24", "L-GJ")
	if n := len(gj24); n != 0 {
		t.Errorf("GJ-FACT-24 added %d items; it should corroborate the calendar", n)
	}
	var cal *workforce.ReturnDue
	for i := range items {
		it := &items[i]
		if it.LocationID == "L-GJ" && it.Origin == "owner_calendar" && it.DueDate == "2026-02-21" && it.ActCode == "factories" {
			cal = it
		}
	}
	if cal == nil || !strings.Contains(cal.FormatNote, "covers wages up to 2025-11-20") {
		t.Errorf("GJ annual calendar 2026-02-21 = %+v, want the cut-off note", cal)
	} else {
		okc := false
		for _, c := range cal.Corroborations {
			if strings.Contains(c.Source, "row GJ-FACT-24:") {
				okc = true
			}
		}
		if !okc {
			t.Error("GJ annual calendar entry should carry the GJ-FACT-24 corroboration")
		}
	}
	ka21 := got("KA-FACT-21", "L-KA")
	if len(ka21) != 1 || ka21["2025-06"].DueDate != "2025-07-15" {
		t.Errorf("KA Form 21 instances = %v, want only Jan–Jun 2025 due 2025-07-15", ka21)
	}
	if n := len(got("KA-FACT-20", "L-KAS")); n != 0 {
		t.Errorf("a shop got %d factory returns", n)
	}
	// GJ owner calendar lists the half-yearly return due 15 Jan 2026; the
	// official Form 25 date agrees, so it corroborates instead of repeating.
	if _, ok := gj25["2025-12"]; ok {
		t.Error("GJ Form 25 Jul–Dec 2025 agrees with the owner calendar and must not be listed twice")
	}
	confirmed := false
	for _, it := range items {
		if it.LocationID == "L-GJ" && it.Origin == "owner_calendar" && it.DueDate == "2026-01-15" {
			for _, c := range it.Corroborations {
				if strings.Contains(c.Source, "row GJ-FACT-25:") {
					confirmed = true
				}
			}
		}
	}
	if !confirmed {
		t.Error("owner calendar GJ half-yearly entry should carry the GJ-FACT-25 corroboration")
	}
}

// TestResearchedCentralCLRA: the sourced clra_xxv / clra_principal rules now
// follow Central Rules r.82 (Form XXIV within 30 days; Form XXV by 15 Feb),
// so the researched rows corroborate them. Jul–Dec 2025 carries the cut-off
// note; nothing is dated for 2026 cycles. Inter-State migrant returns are
// not computed because Records does not hold that fact.
func TestResearchedCentralCLRA(t *testing.T) {
	locs := []workforce.Location{{ID: "L-C", Name: "Site", State: "Karnataka", EstablishmentTypes: []string{"factory"}, Registrations: map[string]string{"clra_licence": "X"}}}
	items, unsupported := eng_(t).ReturnsCalendar(locs, "2025-01", "2026-12", "2026-12-07")
	if n := len(resItems(items, "C-CLRA-XXIV")); n != 0 {
		t.Errorf("C-CLRA-XXIV added %d items; it agrees with clra_xxv and must only corroborate", n)
	}
	got := map[string]workforce.ReturnDue{}
	for _, it := range items {
		if it.LocationID == "L-C" && it.Origin == "sourced_rule" && strings.Contains(it.Obligation, "Form XXIV") {
			got[it.Period] = it
			if it.Conflict != "" {
				t.Errorf("Form XXIV %s still has a conflict: %s", it.Period, it.Conflict)
			}
		}
		if it.LocationID == "L-C" && strings.Contains(it.Obligation, "Form XXIV") && it.Period >= "2026-01" {
			t.Errorf("contractor return scheduled for %s after the Codes", it.Period)
		}
	}
	if it := got["2025-06"]; it.DueDate != "2025-07-30" {
		t.Errorf("Form XXIV Jan–Jun 2025 = %q, want 2025-07-30", it.DueDate)
	}
	if it := got["2025-12"]; it.DueDate != "2026-01-30" || it.FormatNote == "" {
		t.Errorf("Form XXIV Jul–Dec 2025 = %q note %q", it.DueDate, it.FormatNote)
	}
	pe := false
	for _, it := range items {
		if it.LocationID == "L-C" && it.Origin == "sourced_rule" && strings.Contains(it.Obligation, "Form XXV") && it.Period == "2025-12" && it.DueDate == "2026-02-15" && it.Conflict == "" {
			pe = true
		}
	}
	if !pe {
		t.Error("principal-employer Form XXV for 2025 should be due 15 Feb 2026 with no conflict")
	}
	migrant := false
	for _, u := range unsupported {
		if strings.Contains(u.Reason, "C-ISMW-XXIII") {
			migrant = true
		}
	}
	if !migrant {
		t.Error("ISMW contractor return should be listed as not computed")
	}
}

// TestOfficialFactoryDates: owner-calendar and researched rows agree after
// the official-rule corrections (GJ annual 21 Feb; no January half-yearly
// for KA/KL/UP/HR; AP integrated annual 30 April).
func TestOfficialFactoryDates(t *testing.T) {
	states := []string{"Gujarat", "Karnataka", "Kerala", "Uttar Pradesh", "Haryana", "Andhra Pradesh"}
	var locs []workforce.Location
	for _, s := range states {
		locs = append(locs, workforce.Location{ID: "L-" + s, Name: s, State: s, EstablishmentTypes: []string{"factory"}})
	}
	items, _ := eng_(t).ReturnsCalendar(locs, "2025-01", "2026-12", "2026-12-07")
	hyJan := 0
	for _, it := range items {
		if it.ActCode != "factories" || it.Conflict != "" {
			if it.ActCode == "factories" && it.Conflict != "" {
				t.Errorf("factories conflict still present: %s %s %s %s %s", it.State, it.Origin, it.Obligation, it.Period, it.Conflict)
			}
		}
		name := strings.ToLower(it.Obligation)
		if it.ActCode == "factories" && strings.Contains(name, "half") && it.DueDate[:7] == "2026-01" && (it.State == "Karnataka" || it.State == "Kerala" || it.State == "Uttar Pradesh" || it.State == "Haryana") {
			hyJan++
			t.Errorf("%s still has a January half-yearly factories return due %s (%s %s)", it.State, it.DueDate, it.Origin, it.Obligation)
		}
	}
	find := func(state, origin, due string) bool {
		for _, it := range items {
			if it.State == state && it.Origin == origin && it.DueDate == due && it.ActCode == "factories" {
				return true
			}
		}
		return false
	}
	if !find("Gujarat", "owner_calendar", "2026-02-21") {
		t.Error("Gujarat annual calendar entry should now be due 21 Feb 2026")
	}
	// Researched GJ-FACT-24 agrees and only corroborates the calendar row.
	if n := len(resItems(items, "GJ-FACT-24")); n != 0 {
		t.Errorf("GJ-FACT-24 added %d items; it should corroborate the calendar", n)
	}
	if n := len(resItems(items, "AP-FACT-IAR")); n != 1 {
		t.Errorf("AP-FACT-IAR dated items = %d, want 1 (no calendar row to corroborate)", n)
	} else if resItems(items, "AP-FACT-IAR")[0].DueDate != "2026-04-30" {
		t.Errorf("AP integrated annual due %s, want 2026-04-30", resItems(items, "AP-FACT-IAR")[0].DueDate)
	}
	_ = hyJan
}
