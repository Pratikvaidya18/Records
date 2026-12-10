package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Team gaps item 7: conditional columns warn (never block) when their
// condition holds and the cell is blank; item 9: the upload notes how many
// existing locations got a LIN, and the same LIN again is no update.
func TestUploadConditionalAdvisoriesAndLINNote(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("conditional@example.com")
	r := a.do("POST", "/locations", map[string]any{"name": "Synthetic Works", "state": "Maharashtra", "city": "Pune", "establishment_types": []string{"factory"}})
	if r.Status != 201 {
		t.Fatalf("POST /locations: %d %s", r.Status, r.Body)
	}
	orgID := r.json(t)["org_id"].(string)
	existing, _ := e.srv.repo.ListLocations(orgID)
	raw := map[string]rawSheet{
		"Locations": rawOf("Locations", []string{"location_name", "state", "city", "establishment_types", "reg_lin"},
			[]string{"Synthetic Works", "Maharashtra", "Pune", "factory", "  LIN-SYN-0042  "}),
		"Employees": rawOf("Employees", []string{"employee_code", "name", "location_name", "uan", "esi_no"},
			[]string{"E1", "Synthetic One", "Synthetic Works", "", ""},
			[]string{"E2", "Synthetic Two", "Synthetic Works", "100200300400", ""},
			[]string{"E3", "Synthetic Three", "Synthetic Works", "", ""}),
		"Monthly": rawOf("Monthly", []string{"employee_code", "location_name", "period", "gross", "total_deductions", "net_paid", "deduct_pf", "deduct_esi"},
			[]string{"E1", "Synthetic Works", "2026-09", "1000.00", "195.00", "805.00", "120.00", "75.00"},
			[]string{"E2", "Synthetic Works", "2026-09", "1000.00", "120.00", "880.00", "120.00", ""},
			[]string{"E3", "Synthetic Works", "2026-09", "1000.00", "0.00", "1000.00", "0.00", ""}),
	}
	pu, errs := parseUpload(raw, existing, "test", false)
	if len(errs) > 0 {
		t.Fatalf("conditional blanks must not refuse the upload: %+v", errs)
	}
	ws := conditionalWarnings(pu)
	got := map[string]bool{}
	for _, w := range ws {
		got[w.Column+"|"+w.Message] = true
		if w.Sheet != "Employees" || w.Row < 2 {
			t.Errorf("warning location %+v", w)
		}
	}
	for _, want := range []string{
		"uan|UAN is usually needed when PF is deducted. It was left blank; the register prints it blank.",
		"esi_no|ESI number is usually needed when ESI is deducted. It was left blank; the register prints it blank.",
	} {
		if !got[want] {
			t.Errorf("missing advisory %q in %+v", want, ws)
		}
	}
	if len(ws) != 2 {
		t.Fatalf("E2 has a UAN and E3 has no PF or ESI deducted: no advisory expected for them; got %+v", ws)
	}
	sum := uploadSummary(workforce.Dataset{}, pu)
	if strings.Join(sum.Notes, "|") != "LIN updated on 1 existing location(s)" || len(sum.Warnings) != 2 {
		t.Fatalf("summary notes %v warnings %d", sum.Notes, len(sum.Warnings))
	}
	ac := &authCtx{Org: workforce.Org{ID: orgID}}
	if e := e.srv.applyLocationUpdates(ac, pu); e != nil {
		t.Fatalf("apply %+v", e)
	}
	l, _ := e.srv.repo.Location(orgID, existing[0].ID)
	if l.Registrations["lin"] != "LIN-SYN-0042" {
		t.Fatalf("LIN stored as %q, want trimmed", l.Registrations["lin"])
	}
	existing, _ = e.srv.repo.ListLocations(orgID)
	pu2, errs := parseUpload(raw, existing, "test", false)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if len(pu2.locUpdates) != 0 || len(uploadSummary(workforce.Dataset{}, pu2).Notes) != 0 {
		t.Fatalf("same LIN again is an update: %+v", pu2.locUpdates)
	}
}

// Template README carries the date hint and tells mw_zone from zone.
func TestInputTemplateReadmeDateAndZoneLines(t *testing.T) {
	b, err := inputTemplateXLSX()
	if err != nil {
		t.Fatal(err)
	}
	book, err := readXLSX(b)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, row := range book.Sheets["README"] {
		for _, c := range row {
			all = append(all, c.V)
		}
	}
	txt := strings.Join(all, "\n")
	for _, want := range []string{dateFormatHint, mwZoneReadme} {
		if !strings.Contains(txt, want) {
			t.Errorf("README lacks %q", want)
		}
	}
	if dateFormatHint != "Dates: DD-MM-YYYY or YYYY-MM-DD. Write month names in full (10 Oct 2024) if the day could be mistaken for the month." {
		t.Fatal("date hint wording")
	}
}

// Item 3 and 2: both location templates explain S&E in the category column
// and the code hint says codes are stored in capitals.
func TestLocationTemplatesSEAndCodeLines(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-readme@example.com")
	for _, path := range []string{"/templates/locations.xlsx", "/templates/onboarding.xlsx"} {
		r := a.do("GET", path, nil)
		if r.Status != 200 {
			t.Fatalf("%s %d", path, r.Status)
		}
		book, err := readXLSX(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		var all []string
		for _, row := range book.Sheets["README"] {
			for _, c := range row {
				all = append(all, c.V)
			}
		}
		txt := strings.Join(all, "\n")
		if !strings.Contains(txt, "Stored in capitals") || !strings.Contains(txt, establishmentHint) {
			t.Errorf("%s README lacks the code or S&E hint", path)
		}
		if path == "/templates/locations.xlsx" && !strings.Contains(txt, seCategoryNote) {
			t.Errorf("%s README lacks %q", path, seCategoryNote)
		}
	}
}

// The upload response (summarise of the new dataset) carries the extras
// while that request answers, and only for that dataset.
func TestUploadResponseCarriesExtras(t *testing.T) {
	ds := workforce.Dataset{ID: "ds_extras_test"}
	uploadExtras.Store(ds.ID, datasetSummary{Notes: []string{"LIN updated on 1 existing location(s)"}, Warnings: []uploadWarning{{Sheet: "Employees", Row: 2, Column: "uan", Message: "m"}}})
	s := summarise(ds)
	if len(s.Notes) != 1 || len(s.Warnings) != 1 {
		t.Fatalf("extras missing: %+v", s)
	}
	uploadExtras.Delete(ds.ID)
	if s := summarise(ds); len(s.Notes) != 0 || len(s.Warnings) != 0 {
		t.Fatalf("extras leaked: %+v", s)
	}
	if s := summarise(workforce.Dataset{ID: "ds_other"}); len(s.Warnings) != 0 {
		t.Fatal("other dataset got extras")
	}
}
