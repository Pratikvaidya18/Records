package compliance

import (
	"os"
	"sort"
	"strings"
	"testing"
)

func mwGroupKey(e *RuleMWEntry) string {
	return strings.Join([]string{e.State, e.Zone, e.ScheduledEmployment, e.Category, e.SkillCategory, e.EffectiveFrom, e.EffectiveTo}, "|")
}

// Pratik, 11 Dec 2026: no duplicate rate is allowed. A state, zone, schedule,
// category, skill and effective period has one minimum-wage rate. A group with
// more than one row is only tolerated while it is listed in
// testdata/mw_open_duplicates.txt (conflicts no cited official source has
// settled yet); the list may only shrink.
func TestMinimumWageNoDuplicateRates(t *testing.T) {
	raw, err := os.ReadFile("testdata/mw_open_duplicates.txt")
	if err != nil {
		t.Fatal(err)
	}
	open := map[string]bool{}
	for _, l := range strings.Split(string(raw), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			open[l] = true
		}
	}
	groups := map[string][]string{}
	for _, es := range ruleMWByST {
		for _, e := range es {
			k := mwGroupKey(e)
			groups[k] = append(groups[k], e.ID)
		}
	}
	var dup []string
	for k, ids := range groups {
		if len(ids) > 1 {
			dup = append(dup, k)
			if !open[k] {
				sort.Strings(ids)
				t.Errorf("more than one minimum-wage rate for %s: %v", k, ids)
			}
		}
	}
	for k := range open {
		if len(groups[k]) < 2 {
			t.Errorf("%s is listed as an open duplicate but has %d row(s): remove it from testdata/mw_open_duplicates.txt", k, len(groups[k]))
		}
	}
	// Maharashtra from the Jul-Dec 2026 notification: only the unsettled
	// same-file rows may remain, and never a Shops and Commercial rate.
	for _, k := range dup {
		if strings.HasPrefix(k, "Maharashtra|") && strings.Contains(k, "Shops") {
			t.Errorf("Maharashtra shops rate duplicated: %s", k)
		}
	}
}

// E2E e683c0d item 10: Maharashtra Zone I unskilled on 10 Dec 2026 for shops
// settles to the one Jul-Dec 2026 notification rate (basic 10,021 + special
// allowance 4,134 = 14,155), so the notice rate table is not blank.
func TestMaharashtraZoneIShopsUnskilledSingleRate(t *testing.T) {
	fl, ok := ruleMWLookup("Maharashtra", "Zone I", "unskilled", "", ruleSchedShops, "2026-12-10")
	if !ok || !fl.exact || fl.n != 1 {
		t.Fatalf("lookup ok=%v exact=%v n=%d entries=%v", ok, fl.exact, fl.n, fl.entries)
	}
	rows, _, reason := NoticeWageRates("Maharashtra", "Zone I", true, "2026-12-10")
	if len(rows) == 0 {
		t.Fatalf("notice rate table blank: %s", reason)
	}
	if rows[0]["category"] == "" || rows[0]["total_month"] != "14155.00" || rows[0]["vda"] != "4134.00" {
		t.Fatalf("unskilled row %v", rows[0])
	}
}
