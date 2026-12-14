package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestReturnsCalendarDueDates(t *testing.T) {
	e := eng_(t)
	ka := workforce.Location{ID: "L-KA", Name: "Bengaluru", State: "Karnataka"}
	mh := workforce.Location{ID: "L-MH", Name: "Pune", State: "Maharashtra"}
	tg := workforce.Location{ID: "L-TG", Name: "Hyderabad", State: "Telangana"}
	items, unsupported := e.ReturnsCalendar([]workforce.Location{ka, mh, tg}, "2025-12", "2026-06", "2026-03-16")
	due := map[string]string{}
	status := map[string]string{}
	for _, it := range items {
		k := it.LocationID + "|" + it.Obligation + "|" + it.Period
		due[k], status[k] = it.DueDate, it.Status
		if it.Provenance.Source == "" || it.Provenance.Status == "" {
			t.Errorf("%s has no provenance", k)
		}
	}
	// Hand-worked: wage month → due date.
	want := map[string]string{
		"L-KA|EPF contribution and ECR (monthly)|2026-02":                "2026-03-15", // 15th of next month
		"L-KA|ESI contribution (monthly)|2025-12":                        "2026-01-15", // crosses the year
		"L-KA|Professional tax (monthly)|2026-01":                        "2026-02-20", // Karnataka 20th
		"L-MH|Professional tax (monthly)|2026-01":                        "2026-02-28", // before the change: end of next month
		"L-MH|Professional tax (monthly)|2026-02":                        "2026-03-15", // from March 2026: 15th
		"L-MH|Labour welfare fund (half-yearly: June, December)|2025-12": "2026-01-15",
		"L-MH|Labour welfare fund (half-yearly: June, December)|2026-06": "2026-07-15",
		"L-KA|Labour welfare fund (annual, calendar year)|2025-12":       "2026-01-15",
		"L-TG|EPF contribution and ECR (monthly)|2026-01":                "2026-02-15", // central scheme applies everywhere
	}
	for k, v := range want {
		if due[k] != v {
			t.Errorf("%s due %q, want %s", k, due[k], v)
		}
	}
	if _, ok := due["L-MH|Labour welfare fund (half-yearly: June, December)|2026-03"]; ok {
		t.Error("LWF Maharashtra has only June and December cycles")
	}
	if _, ok := due["L-TG|Professional tax (monthly)|2026-01"]; ok {
		t.Error("Telangana PT is not researched and must not be computed")
	}
	// today 2026-03-16: the Feb ECR due 2026-03-15 is overdue; the March one is not.
	if status["L-KA|EPF contribution and ECR (monthly)|2026-02"] != "overdue" || status["L-KA|EPF contribution and ECR (monthly)|2026-03"] != "due" {
		t.Errorf("computed status wrong: %v / %v", status["L-KA|EPF contribution and ECR (monthly)|2026-02"], status["L-KA|EPF contribution and ECR (monthly)|2026-03"])
	}
	// Telangana LWF is not researched: the generic line stays. Telangana PT
	// has its researched row (TG-PT-V), which reports it, so the generic
	// "not yet researched" PT line is not listed (AI-T-03).
	found := map[string]int{}
	for _, u := range unsupported {
		if u.LocationID == "L-TG" && strings.HasPrefix(u.Reason, "Not yet researched for Telangana") {
			found[u.Obligation]++
		}
	}
	if found["Labour welfare fund"] != 1 || found["Professional tax"] != 0 {
		t.Errorf("Telangana generic not-yet-researched lines: %v", found)
	}
	if ReturnID("pf_ecr", "L-KA", "2026-02") != ReturnID("pf_ecr", "L-KA", "2026-02") || ReturnID("pf_ecr", "L-KA", "2026-02") == ReturnID("esi", "L-KA", "2026-02") {
		t.Error("return ids must be stable and distinct")
	}
}
