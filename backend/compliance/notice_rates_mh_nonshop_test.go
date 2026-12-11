// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"
)

// Decision 6 (11 Dec 2026): a non-shop Maharashtra location (factory,
// contractor site) with no scheduled employment mapped prints the existing
// Maharashtra notice rate set (Shops and Commercial Establishments schedule)
// instead of a blank table over 150 scheduled employments.
func TestMaharashtraNonShopNoticeUsesExistingMHSet(t *testing.T) {
	day := "2026-12-10"
	shop, shopRef, why := NoticeWageRates("Maharashtra", "Zone I", true, day)
	if len(shop) == 0 {
		t.Fatalf("shops table blank: %s", why)
	}
	for _, zone := range []string{"Zone I", "Zone - I", "Zone II", "Zone III"} {
		rows, ref, why := NoticeWageRates("Maharashtra", zone, false, day)
		if len(rows) == 0 || why != "" {
			t.Fatalf("%s non-shop table blank: %s", zone, why)
		}
		if !strings.Contains(ref, "non-shop establishment: the existing Maharashtra notice rate set") {
			t.Errorf("%s ref does not say the shops set is used: %s", zone, ref)
		}
		sr, _, _ := NoticeWageRates("Maharashtra", zone, true, day)
		if len(sr) != len(rows) {
			t.Fatalf("%s non-shop rows %d, shop rows %d", zone, len(rows), len(sr))
		}
		for i := range rows {
			for _, k := range []string{"category", "total_month", "total_day", "basic", "vda"} {
				if rows[i][k] != sr[i][k] {
					t.Errorf("%s row %d %s: non-shop %q shop %q", zone, i, k, rows[i][k], sr[i][k])
				}
			}
		}
	}
	if rows, _, _ := NoticeWageRates("Maharashtra", "Zone I", false, day); rows[0]["total_month"] != "14155.00" || !strings.HasPrefix(shopRef, "owner minimum-wage table (Maharashtra") {
		t.Errorf("Zone I unskilled %v", rows[0])
	}
	// No zone in a state whose rates differ by zone: still blank with the reason.
	if rows, _, why := NoticeWageRates("Maharashtra", "", false, day); len(rows) != 0 || !strings.Contains(why, "set the location's minimum-wage zone") {
		t.Errorf("no zone: rows=%d why=%q", len(rows), why)
	}
	// Other states are unchanged: Gujarat non-shop keeps its own table.
	gj, gjRef, _ := NoticeWageRates("Gujarat", "Zone I", false, "2026-12-09")
	if strings.Contains(gjRef, "non-shop establishment") {
		t.Errorf("Gujarat non-shop uses the shops set: %s (%d rows)", gjRef, len(gj))
	}
}
