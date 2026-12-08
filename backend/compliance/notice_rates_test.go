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
