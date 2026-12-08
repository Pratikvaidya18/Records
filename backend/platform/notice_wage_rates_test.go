package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// df35729: the notices' wage-rate tables printed blank although rates were on
// file. They now fill from the organisation's MW_Rate_Master, else from the
// owner table when it settles one rate per category, and say why otherwise.
func TestNoticeWageRatesFill(t *testing.T) {
	e := newEnv(t)
	shop := workforce.Location{ID: "L1", State: "Karnataka", MWZone: "Zone I", EstablishmentTypes: []string{"shop"}}
	rows, ref, why := e.srv.noticeWageRates("org_rates", shop, "2026-11-15")
	if len(rows) == 0 || why != "" || !strings.Contains(ref, "owner minimum-wage table") {
		t.Fatalf("owner table: %v %q %q", rows, ref, why)
	}
	// No zone mapped: several candidate rates, so no table and a reason.
	nozone := shop
	nozone.MWZone, nozone.EstablishmentTypes = "", []string{"factory"}
	if rows, _, why := e.srv.noticeWageRates("org_rates", nozone, "2026-11-15"); rows != nil || !strings.Contains(why, "zone") {
		t.Fatalf("no zone: %v %q", rows, why)
	}
	// Organisation rows win over the owner table.
	if _, err := e.srv.masters().update("org_rates", func(m *workforce.OrgMasters) {
		m.MWRates = append(m.MWRates,
			workforce.MWRate{State: "Karnataka", Zone: "Zone I", SkillCategory: "unskilled", EffectiveFrom: "2026-04-01", MWRateDaily: "700.00", MWRateMonthly: "18200.00"},
			workforce.MWRate{State: "Karnataka", Zone: "Zone II", SkillCategory: "unskilled", EffectiveFrom: "2026-04-01", MWRateMonthly: "17000.00"},
			workforce.MWRate{State: "Karnataka", SkillCategory: "skilled", EffectiveFrom: "2027-01-01", MWRateMonthly: "21000.00"})
	}); err != nil {
		t.Fatal(err)
	}
	rows, ref, _ = e.srv.noticeWageRates("org_rates", shop, "2026-11-15")
	if len(rows) != 1 || rows[0]["total_month"] != "18200.00" || rows[0]["total_day"] != "700.00" || !strings.Contains(ref, "MW_Rate_Master") {
		t.Fatalf("org rows: %v %q", rows, ref)
	}
}
