package notices

import (
	"strings"
	"testing"
)

// Rates on file fill the wage-rate table when the notice data has none;
// entered rates win; with none, the gap says why.
func TestWageRatesFromSource(t *testing.T) {
	p := loadPack(t)
	s := src("Karnataka", "State", 12, nil, nil)
	s.WageRates = []map[string]string{{"category": "Unskilled", "total_month": "18200.00", "total_day": "700.00"}}
	s.WageRatesRef = "the organisation's MW_Rate_Master (Karnataka, Zone I, in force on 2026-11-15)"
	e := Resolve(s, p.Calendar)
	if len(e.Lists["wage_rates"]) != 1 || !strings.HasPrefix(e.ListSources["wage_rates"], "rates: ") {
		t.Fatalf("rates not filled: %v %v", e.Lists["wage_rates"], e.ListSources)
	}
	if v, ok := MergeValues(e).lookup("wage_rates_1_total_month"); !ok || v != "18200.00" {
		t.Errorf("merge field wage_rates_1_total_month = %q %v", v, ok)
	}
	for _, g := range p.Decide(e, Options{}).Gaps {
		if strings.Contains(g, "No wage rates") {
			t.Errorf("gap with rates on file: %s", g)
		}
	}
	// Entered rates win.
	s2 := src("Karnataka", "State", 12, nil, map[string][]map[string]string{"wage_rates": {{"category": "Clerk", "total_month": "20000"}}})
	s2.WageRates, s2.WageRatesRef = s.WageRates, s.WageRatesRef
	if e2 := Resolve(s2, p.Calendar); e2.Lists["wage_rates"][0]["category"] != "Clerk" || e2.ListSources["wage_rates"] != "notice_data" {
		t.Errorf("entered rates overridden: %v %v", e2.Lists["wage_rates"], e2.ListSources["wage_rates"])
	}
	// None on file: the gap carries the reason.
	s3 := src("Karnataka", "State", 12, nil, nil)
	s3.WageRatesGap = "map the location's minimum-wage zone"
	ok := false
	for _, g := range p.Decide(Resolve(s3, p.Calendar), Options{}).Gaps {
		ok = ok || strings.Contains(g, "No wage rates entered") && strings.Contains(g, "map the location's minimum-wage zone")
	}
	if !ok {
		t.Error("gap without the reason")
	}
}
