package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Staging re-test of 761f519 (item 10), Gujarat: the Vatva notice printed
// 14,500 / 15,500 / 17,500 / 22,000 a month. Those four rows are in the
// uploaded workbook's Notice_Wage_Rates sheet (the factory_GJ upload in
// staging-e2e/teamgaps-761f519), not in the minimum-wage table: entered notice
// data wins over the organisation's MW_Rate_Master and the owner table. With no
// entered rows the notice prints the verified Gujarat rows (basic 2023 +
// special allowance Rs72.50 a day, 2026-10-01 to 2027-03-31).
func TestNoticeWageRatesGujaratEnteredRowsWin(t *testing.T) {
	e := newEnv(t)
	gj := workforce.Location{ID: "L3", State: "Gujarat", MWZone: "I", EstablishmentTypes: []string{"factory"}}
	rows, ref, why := e.srv.noticeWageRates("org_gj", gj, "2026-12-09")
	if len(rows) != 3 || why != "" || !strings.Contains(ref, "owner minimum-wage table") {
		t.Fatalf("GJ Zone I from the owner table: %v %q %q", rows, ref, why)
	}
	want := []string{"13637.00", "13897.00", "14209.00"}
	for i, w := range want {
		if rows[i]["total_month"] != w || rows[i]["vda"] != "72.50" {
			t.Errorf("GJ row %d: %v want total_month %s", i, rows[i], w)
		}
	}
	for _, r := range rows {
		for _, bad := range []string{"14500", "15500", "17500", "22000"} {
			if strings.HasPrefix(r["total_month"], bad) {
				t.Errorf("entered-data figure %s printed from the owner table: %v", bad, r)
			}
		}
	}
}
