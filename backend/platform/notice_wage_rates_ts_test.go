package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Team gap 11 (KA/TS wage-rate tables): Telangana's table fills from the owner
// table's G.O.Ms.No.6 rows (in force from 2026-06-01); before that G.O. it
// stays blank with a reason, and the organisation's MW_Rate_Master rates take
// precedence once they are on file.
func TestNoticeWageRatesTelangana(t *testing.T) {
	e := newEnv(t)
	ts := workforce.Location{ID: "L2", State: "Telangana", MWZone: "Zone I", EstablishmentTypes: []string{"shop"}}
	if rows, _, why := e.srv.noticeWageRates("org_ts", ts, "2026-03-15"); rows != nil || why == "" {
		t.Fatalf("no rates in force before G.O.Ms.No.6 should leave a reason: %v %q", rows, why)
	}
	rows, ref, why := e.srv.noticeWageRates("org_ts", ts, "2026-11-15")
	if len(rows) != 4 || why != "" || !strings.Contains(ref, "owner minimum-wage table") || rows[0]["total_month"] != "16000.00" {
		t.Fatalf("G.O.Ms.No.6 rows: %v %q %q", rows, ref, why)
	}
	if _, err := e.srv.masters().update("org_ts", func(m *workforce.OrgMasters) {
		m.MWRates = append(m.MWRates,
			workforce.MWRate{State: "Telangana", Zone: "Zone I", SkillCategory: "unskilled", EffectiveFrom: "2026-04-01", MWRateDaily: "610.00", MWRateMonthly: "15860.00"},
			workforce.MWRate{State: "Telangana", Zone: "Zone I", SkillCategory: "skilled", EffectiveFrom: "2026-04-01", MWRateMonthly: "17500.00"})
	}); err != nil {
		t.Fatal(err)
	}
	rows, ref, why = e.srv.noticeWageRates("org_ts", ts, "2026-11-15")
	if len(rows) != 2 || why != "" || !strings.Contains(ref, "MW_Rate_Master") {
		t.Fatalf("org rows: %v %q %q", rows, ref, why)
	}
}
