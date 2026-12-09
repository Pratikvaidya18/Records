package compliance

import (
	"strings"
	"testing"
)

// The notice rate table fills from the owner minimum-wage table only when it
// settles one rate per category; otherwise it says why and stays empty.
func TestNoticeWageRates(t *testing.T) {
	var filled int
	for _, c := range []struct {
		state, zone string
		shops       bool
	}{{"Karnataka", "Zone I", false}, {"Karnataka", "Zone I", true}, {"Gujarat", "I", true}, {"Gujarat", "I", false}, {"Telangana", "Zone I", true}, {"Maharashtra", "Zone - I", true}, {"Karnataka", "", false}} {
		rows, ref, why := NoticeWageRates(c.state, c.zone, c.shops, "2026-11-01")
		t.Logf("%s/%q shops=%v: %d rows %s %s", c.state, c.zone, c.shops, len(rows), ref, why)
		if len(rows) > 0 {
			filled++
			if why != "" || !strings.Contains(ref, "owner_supplied_unverified") {
				t.Errorf("%s: ref %q why %q", c.state, ref, why)
			}
			for _, r := range rows {
				if r["category"] == "" || r["total_month"] == "" {
					t.Errorf("%s: row %v", c.state, r)
				}
			}
		} else if why == "" {
			t.Errorf("%s: no rows and no reason", c.state)
		}
	}
	if rows, _, why := NoticeWageRates("Nowhere", "", false, "2026-11-01"); rows != nil || why == "" {
		t.Errorf("unknown state: %v %q", rows, why)
	}
	if filled == 0 {
		t.Error("no state filled a rate table")
	}
}

// Re-test of staging 0413a6d (item 10). Karnataka's shops rows settle one rate
// per skill category once the location's zone is set; without a zone the gap
// says to set it (and which zones). Telangana's owner table ends before the
// date and carries no skill category, so the gap says that and nothing is
// guessed.
func TestNoticeWageRatesKATSOnRetestDate(t *testing.T) {
	const day = "2026-12-09"
	rows, ref, why := NoticeWageRates("Karnataka", "Zone I", true, day)
	if len(rows) != 4 || why != "" || !strings.Contains(ref, "owner_supplied_unverified") {
		t.Fatalf("KA Zone I shops: %d rows, ref %q, why %q", len(rows), ref, why)
	}
	for _, z := range []string{"I", "Zone 1", "zone-1", "Zone - I"} {
		if r, _, w := NoticeWageRates("Karnataka", z, true, day); len(r) != 4 {
			t.Errorf("KA zone %q: %d rows, %q", z, len(r), w)
		}
	}
	rows, _, why = NoticeWageRates("Karnataka", "", true, day)
	if rows != nil || !strings.Contains(why, "no minimum-wage zone") || !strings.Contains(why, "Zone I") || !strings.Contains(why, "Zone IV") {
		t.Errorf("KA no zone: %v %q", rows, why)
	}
	rows, ref, why = NoticeWageRates("Telangana", "Zone I", true, day)
	if rows != nil || ref != "" || !strings.Contains(why, "no row for Telangana in force on "+day) || !strings.Contains(why, "2026-03-31") {
		t.Errorf("TS: %v %q %q", rows, ref, why)
	}
	// the same table filled on a date its rows cover would still carry no skill
	// category, so it stays blank with the skill-category reason.
	rows, _, why = NoticeWageRates("Telangana", "Zone I", true, "2026-01-15")
	if rows != nil || !strings.Contains(why, "skill category") {
		t.Errorf("TS in-period: %v %q", rows, why)
	}
}
