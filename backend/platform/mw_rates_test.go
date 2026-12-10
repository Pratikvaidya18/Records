package platform

import (
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

func mwRow(state, zone, sched, skill, from, to, daily, monthly, ref string) map[string]string {
	return map[string]string{"state": state, "zone": zone, "scheduled_employment": sched, "skill_category": skill, "effective_from": from,
		"effective_to": to, "mw_rate_daily": daily, "mw_rate_monthly": monthly, "source_ref": ref}
}

func errorsOf(t *testing.T, r resp) []string {
	t.Helper()
	var out []string
	for _, e := range r.json(t)["errors"].([]any) {
		out = append(out, e.(string))
	}
	return out
}

// Team gaps item 10: row rules, one message per rule with the row number.
func TestMWRatesRowRules(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("mw-rules@example.com")
	r := a.do("PUT", "/masters/mw_rates", map[string]any{"rows": []map[string]string{
		mwRow("Synthetic State", "Zone I", "", "expert", "2026-04-01", "", "500", "", "SYN-1"),
		mwRow("Synthetic State", "Zone I", "", "skilled", "2026-04-01", "", "", "", "SYN-1"),
		mwRow("Synthetic State", "Zone I", "", "unskilled", "2026-04-01", "2026-03-01", "500", "", "SYN-1"),
		mwRow("Synthetic State", "Zone I", "", "semi_skilled", "2026-04-01", "", "0", "", "SYN-1"),
		mwRow("Synthetic State", "Zone I", "", "highly_skilled", "", "", "500", "", "SYN-1"),
	}})
	if r.Status != 422 {
		t.Fatalf("%d %s", r.Status, r.Body)
	}
	got := strings.Join(errorsOf(t, r), "\n")
	for _, want := range []string{
		"row 5: effective_from is required",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	r = a.do("PUT", "/masters/mw_rates", map[string]any{"rows": []map[string]string{
		mwRow("Synthetic State", "Zone I", "", "expert", "2026-04-01", "", "500", "", "SYN-1"),
		mwRow("Synthetic State", "Zone I", "", "skilled", "2026-04-01", "", "", "", "SYN-1"),
		mwRow("Synthetic State", "Zone I", "", "unskilled", "2026-04-01", "2026-03-01", "500", "", "SYN-1"),
		mwRow("Synthetic State", "Zone I", "", "semi_skilled", "2026-04-01", "", "0", "", "SYN-1"),
	}})
	want := []string{
		"row 1: skill category must be one of unskilled, semi_skilled, skilled, highly_skilled",
		"row 2: enter a daily rate or a monthly rate",
		"row 3: effective to is before effective from",
		"row 4: rate per day must be greater than 0",
	}
	if g := errorsOf(t, r); r.Status != 422 || strings.Join(g, "\n") != strings.Join(want, "\n") {
		t.Fatalf("%d\n%s", r.Status, strings.Join(g, "\n"))
	}
	r = a.do("PUT", "/masters/mw_rates", map[string]any{"rows": []map[string]string{
		mwRow("Synthetic State", "Zone I", "", "Semi-Skilled", "2026-04-01", "", "500", "", "SYN-1"),
		mwRow("Synthetic State", "zone i", "", "semi_skilled", "2026-06-01", "", "520", "", "SYN-2"),
	}})
	if g := errorsOf(t, r); r.Status != 422 || len(g) != 1 || g[0] != "row 2: overlaps the row for the same state, zone and skill (2026-04-01 to open)" {
		t.Fatalf("overlap: %d %v", r.Status, g)
	}
}

// Rates entered as daily only are shown with the monthly derived on 26
// days; a revision supersedes the earlier row (closed the day before),
// re-uploading the same file changes nothing, every change is logged with
// who and when, and the notice and the check use the same figure.
func TestMWRatesSupersedeLogAndDerived(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("mw-rates@example.com")
	first := []map[string]string{mwRow("Karnataka", "Zone I", "Shops and Commercial Establishments", "skilled", "2026-04-01", "", "1000.00", "", "SYN notification 1")}
	r := a.do("PUT", "/masters/mw_rates", map[string]any{"rows": first})
	if r.Status != 200 || r.json(t)["message"] != "1 rate row(s) saved." {
		t.Fatalf("save: %d %s", r.Status, r.Body)
	}
	b, err := writeXLSX([]xlsxSheet{{Name: "MW_Rate_Master", Rows: [][]string{
		{"state", "zone", "scheduled_employment", "skill_category", "effective_from", "effective_to", "mw_rate_daily", "mw_rate_monthly", "basic_da_split", "source_ref"},
		{"Karnataka", "Zone I", "Shops and Commercial Establishments", "skilled", "2026-04-01", "", "1000.00", "", "", "SYN notification 1"},
		{"Karnataka", "Zone I", "Shops and Commercial Establishments", "skilled", "2026-10-01", "", "1100.00", "", "", "SYN notification 2"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	r = a.uploadTo("/masters/mw_rates/upload", b)
	if r.Status != 422 {
		// both rows open-ended in one file overlap
		t.Fatalf("open-ended pair accepted: %d %s", r.Status, r.Body)
	}
	b, _ = writeXLSX([]xlsxSheet{{Name: "MW_Rate_Master", Rows: [][]string{
		{"state", "zone", "scheduled_employment", "skill_category", "effective_from", "mw_rate_daily", "source_ref"},
		{"Karnataka", "Zone I", "Shops and Commercial Establishments", "skilled", "2026-10-01", "1100.00", "SYN notification 2"},
	}}})
	r = a.uploadTo("/masters/mw_rates/upload", b)
	if r.Status != 200 || r.json(t)["message"] != "1 rate row(s) saved." || r.json(t)["superseded"].(float64) != 1 {
		t.Fatalf("revision upload: %d %s", r.Status, r.Body)
	}
	// the same file again: nothing new, no new version
	if r = a.uploadTo("/masters/mw_rates/upload", b); r.Status != 200 || r.json(t)["message"] != "0 rate row(s) saved." {
		t.Fatalf("re-upload: %d %s", r.Status, r.Body)
	}
	g := a.do("GET", "/masters/mw_rates", nil).json(t)
	rows := g["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows %v", rows)
	}
	old, cur := rows[0].(map[string]any), rows[1].(map[string]any)
	if old["effective_to"] != "2026-09-30" || old["mw_rate_daily"] != "1000.00" || cur["effective_to"] != "" {
		t.Fatalf("old row not kept and closed: %v / %v", old, cur)
	}
	if cur["derived"] != "monthly" || cur["derived_monthly"] != "28600.00" || cur["mw_rate_monthly"] != "" {
		t.Fatalf("derived view: %v", cur)
	}
	log := g["log"].([]any)
	if len(log) != 2 {
		t.Fatalf("log %v", log)
	}
	l0 := log[0].(map[string]any)
	if l0["version"].(float64) != 2 || l0["by"] != "mw-rates@example.com" || l0["at"] == "" || l0["source"] != "locations.xlsx" || l0["superseded"].(float64) != 1 {
		t.Fatalf("latest change %v", l0)
	}
	if zs := g["zones"].(map[string]any)["Karnataka"]; zs == nil {
		t.Fatalf("zones %v", g["zones"])
	}
	// a correction of a saved period is refused, not overwritten
	r = a.do("PUT", "/masters/mw_rates", map[string]any{"rows": []map[string]string{mwRow("Karnataka", "Zone I", "Shops and Commercial Establishments", "skilled", "2026-10-01", "", "1150.00", "", "SYN notification 2")}})
	if r.Status != 422 || !strings.Contains(string(r.Body), "row 1: overlaps the row for the same state, zone and skill (2026-10-01 to open)") {
		t.Fatalf("overwrite accepted: %d %s", r.Status, r.Body)
	}
	// replace keeps the removed table in the log
	r = a.do("PUT", "/masters/mw_rates", map[string]any{"mode": "replace", "rows": first})
	if r.Status != 200 {
		t.Fatalf("replace %d %s", r.Status, r.Body)
	}
	orgID := a.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	m, _ := e.srv.masters().get(orgID)
	if n := len(m.MWRatesLog); n != 3 || m.MWRatesLog[2].Action != "replace" || len(m.MWRatesLog[2].Previous) != 2 {
		t.Fatalf("replace log %+v", m.MWRatesLog)
	}

	// notice and check: the same figure for the same inputs
	loc := workforce.Location{Name: "Synthetic shop", State: "Karnataka", MWZone: "Zone I", EstablishmentTypes: []string{"shop", "commercial"}}
	nrows, _, gap := e.srv.noticeWageRates(orgID, loc, "2026-11-01")
	if gap != "" || len(nrows) != 1 || nrows[0]["total_month"] != "26000.00 (derived)" || nrows[0]["total_day"] != "1000.00" {
		t.Fatalf("notice rows %v gap %q", nrows, gap)
	}
	_, monthly, _ := compliance.OrgMWRates(m.MWRates[0])
	if !strings.HasPrefix(nrows[0]["total_month"], monthly) {
		t.Fatalf("notice %s vs check %s", nrows[0]["total_month"], monthly)
	}
	// no zone where the state's rates differ by zone
	loc.MWZone = ""
	if rs, _, gap := e.srv.noticeWageRates(orgID, loc, "2026-11-01"); len(rs) != 0 || gap != "Set the minimum-wage zone for Synthetic shop: Karnataka rates differ by zone." {
		t.Fatalf("zoneless notice %v %q", rs, gap)
	}
}
