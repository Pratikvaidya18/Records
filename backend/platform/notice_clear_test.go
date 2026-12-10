package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Rule (notice_clear.go): a re-upload without a sheet, with only its header,
// or naming other locations keeps a location's stored wage rows; a row with
// only the location name clears them; Clear on the location does too; the
// Minimum-wage rates screen lists who prints entered rows; entered rows win
// over the tables until cleared.
func TestStoredWageRowsKeptUntilClearedExplicitly(t *testing.T) {
	e := newEnv(t)
	withNotices(t, e)
	a := e.client().mustRegister("keep-rows@example.com")
	mk := func(name string) string {
		r := a.do("POST", "/locations", map[string]any{"name": name, "state": "Gujarat", "city": "Vatva", "pin": "382445", "mw_zone": "Zone I", "establishment_types": []string{"factory"}})
		if r.Status != 201 {
			t.Fatalf("POST /locations: %d %s", r.Status, r.Body)
		}
		return r.json(t)["id"].(string)
	}
	vatva, sanand := mk("Synthetic Vatva"), mk("Synthetic Sanand")
	orgID := a.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	known := func(l string) bool { return l == "synthetic vatva" || l == "synthetic sanand" }
	idOf := func(l string) string {
		if l == "synthetic vatva" {
			return vatva
		}
		return sanand
	}
	apply := func(sheets map[string]rawSheet) {
		t.Helper()
		nu, errs := parseNoticeSheets(sheets, known)
		if len(errs) > 0 {
			t.Fatalf("parse %+v", errs)
		}
		if _, err := e.srv.applyNoticeUpload(orgID, "u", nu, idOf); err != nil {
			t.Fatal(err)
		}
	}
	stored := func(id string) int {
		t.Helper()
		d := a.do("GET", "/locations/"+id+"/notice-data", nil).json(t)["data"].(map[string]any)["lists"].(map[string]any)
		rows, _ := d["wage_rates"].([]any)
		return len(rows)
	}
	hdr := []string{"location_name", "category", "total_month"}
	apply(map[string]rawSheet{"Notice_Wage_Rates": rawOf("Notice_Wage_Rates", hdr,
		[]string{"Synthetic Vatva", "Unskilled", "14500"}, []string{"Synthetic Vatva", "Skilled", "17500"}, []string{"Synthetic Sanand", "Unskilled", "14500"})})
	if stored(vatva) != 2 || stored(sanand) != 1 {
		t.Fatalf("first upload: vatva %d sanand %d", stored(vatva), stored(sanand))
	}
	// entered rows win; the source is named
	src, err := e.srv.noticeSource(orgID, mustLocation(t, e, orgID, vatva))
	if err != nil || len(src.Data.Lists["wage_rates"]) != 2 || src.WageRatesEnteredOn == "" {
		t.Fatalf("source %+v %v", src.Data.Lists, err)
	}
	// 1. no sheet at all
	apply(map[string]rawSheet{"Notices": rawOf("Notices", []string{"location_name", "hours_of_work"}, []string{"Synthetic Vatva", "09:00 to 18:00"})})
	if stored(vatva) != 2 {
		t.Fatalf("re-upload without the sheet changed the rows: %d", stored(vatva))
	}
	// 2. header only
	apply(map[string]rawSheet{"Notice_Wage_Rates": rawOf("Notice_Wage_Rates", hdr)})
	if stored(vatva) != 2 {
		t.Fatalf("header-only sheet changed the rows: %d", stored(vatva))
	}
	// 3. rows for another location only
	apply(map[string]rawSheet{"Notice_Wage_Rates": rawOf("Notice_Wage_Rates", hdr, []string{"Synthetic Sanand", "Skilled", "15000"})})
	if stored(vatva) != 2 || stored(sanand) != 1 {
		t.Fatalf("other location's rows touched: vatva %d sanand %d", stored(vatva), stored(sanand))
	}
	// the Minimum-wage rates screen lists who prints entered rows
	g := a.do("GET", "/masters/mw_rates", nil).json(t)
	list := g["entered_wage_rate_locations"].([]any)
	if len(list) != 2 || !strings.Contains(g["entered_rule"].(string), "keeps the rows already stored") {
		t.Fatalf("listing %v", g["entered_wage_rate_locations"])
	}
	// 4. a row with only the location name clears that location, not the other
	apply(map[string]rawSheet{"Notice_Wage_Rates": rawOf("Notice_Wage_Rates", hdr, []string{"Synthetic Vatva", "", ""})})
	if stored(vatva) != 0 || stored(sanand) != 1 {
		t.Fatalf("name-only row: vatva %d sanand %d", stored(vatva), stored(sanand))
	}
	// 5. the explicit action on the location
	if r := a.do("POST", "/locations/"+sanand+"/notice-data/clear", map[string]any{"list": "nonsense"}); r.Status != 422 {
		t.Fatalf("unknown list: %d %s", r.Status, r.Body)
	}
	r := a.do("POST", "/locations/"+sanand+"/notice-data/clear", map[string]any{"list": "wage_rates"})
	if r.Status != 200 || stored(sanand) != 0 || r.json(t)["origin"] != "user" {
		t.Fatalf("clear: %d %s", r.Status, r.Body)
	}
	if got := len(a.do("GET", "/masters/mw_rates", nil).json(t)["entered_wage_rate_locations"].([]any)); got != 0 {
		t.Fatalf("listing after clearing: %d", got)
	}
	// other data on the record survives the clear
	if d := a.do("GET", "/locations/"+vatva+"/notice-data", nil).json(t)["data"].(map[string]any)["fields"].(map[string]any); d["hours_of_work"] != "09:00 to 18:00" {
		t.Fatalf("fields lost: %v", d)
	}
}

func mustLocation(t *testing.T, e *testEnv, orgID, id string) workforce.Location {
	t.Helper()
	l, err := e.srv.repo.Location(orgID, id)
	if err != nil {
		t.Fatal(err)
	}
	return l
}
