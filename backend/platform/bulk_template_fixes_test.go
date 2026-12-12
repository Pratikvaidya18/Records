// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
)

func sheetText(t *testing.T, body []byte, sheet string) string {
	t.Helper()
	book, err := readXLSX(body)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, row := range book.Sheets[sheet] {
		for _, c := range row {
			all = append(all, c.V)
		}
	}
	return strings.Join(all, "\n")
}

// Defect 1: the served onboarding template, unedited, validates and commits
// through POST /onboarding/imports + /commit; its CHN02 row names Tamil Nadu.
func TestOnboardingTemplateValidatesAndCommitsAsServed(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("tpl-served@example.com")
	tpl := a.do("GET", "/templates/onboarding.xlsx", nil)
	if tpl.Status != 200 {
		t.Fatalf("template %d", tpl.Status)
	}
	book, err := readXLSX(tpl.Body)
	if err != nil {
		t.Fatal(err)
	}
	sh, _ := onboardingSheetOf(book, "Locations")
	found := false
	for _, rw := range sh.rows[1:] {
		if sh.get(rw, "Location Code") == "CHN02" {
			found = true
			if got := sh.get(rw, "State"); got != "Tamil Nadu" {
				t.Fatalf("CHN02 State = %q, want Tamil Nadu", got)
			}
		}
	}
	if !found {
		t.Fatal("CHN02 example row missing")
	}
	m := a.startImport(tpl.Body)
	if m["status"] != "ready" || importCount(m, "locations") != 2 || importCount(m, "entities") != 1 {
		t.Fatalf("served template did not validate: %v", m)
	}
	done := orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	if done["status"] != "done" {
		t.Fatalf("commit %v", done)
	}
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 2 {
		t.Fatalf("committed %d locations, want 2", n)
	}
	if txt := sheetText(t, tpl.Body, "README"); !strings.Contains(txt, "multi-company workbook") || !strings.Contains(txt, "no data rows") {
		t.Errorf("onboarding README lacks the which-template or blank-file notes:\n%s", txt)
	}
}

// Defect 4: a workbook with headers only (or entirely empty rows) is refused.
func TestOnboardingBlankWorkbookIsRefused(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("tpl-blank@example.com")
	headersOnly := importWorkbook(t, [][]string{}, [][]string{}, [][]string{}, [][]string{})
	m := a.startImport(headersOnly)
	if m["status"] != "invalid" || !strings.Contains(m["message"].(string), "problem") || !strings.Contains(strings.Join(anyStrings(m["errors"]), "\n"), "no data rows") {
		t.Fatalf("headers-only workbook: %v", m)
	}
	// whitespace-only cells are not data
	spaces := importWorkbook(t, nil, [][]string{{" ", " "}}, nil, nil)
	if m := a.startImport(spaces); m["status"] != "invalid" {
		t.Fatalf("blank-cell workbook: %v", m)
	}
	if r := a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil); r.Status != http.StatusConflict || !strings.Contains(string(r.Body), "import_invalid") {
		t.Fatalf("commit of a blank import %d %s", r.Status, r.Body)
	}
	// a workbook with one real row still works
	ok := importWorkbook(t, nil, [][]string{locRowOf("BLK01", "Synthetic blank-test plant", "", "411001", "Maharashtra", "factory", "state")}, nil, nil)
	if m := a.startImport(ok); m["status"] != "ready" {
		t.Fatalf("one-row workbook: %v", m)
	}
}

func anyStrings(v any) []string {
	var out []string
	if l, ok := v.([]any); ok {
		for _, x := range l {
			out = append(out, x.(string))
		}
	}
	return out
}

// Defects 2 and 3: the Locations template README matches the upload, and no
// column is silently ignored.
func TestLocationsTemplateMatchesUploadBehaviour(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("tpl-loc@example.com")
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	tpl := a.do("GET", "/templates/locations.xlsx", nil)
	if tpl.Status != 200 {
		t.Fatalf("template %d", tpl.Status)
	}
	readme := sheetText(t, tpl.Body, "README")
	for _, want := range []string{"only 5-day, 6-day or staggered", "2nd-4th-sat", "Weekly offs sheet", "single-company template"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README lacks %q:\n%s", want, readme)
		}
	}
	// the Locations sheet no longer offers columns the upload would ignore
	book, _ := readXLSX(tpl.Body)
	for _, c := range book.Sheets["Locations"][0] {
		if v := strings.TrimSuffix(c.V, "*"); v == "Department" || v == "Employee Category" {
			t.Errorf("Locations sheet still has the %q column", v)
		}
	}
	// the served template uploads as is, weekly off rules included
	r := a.uploadTo("/entities/"+id+"/locations/upload", tpl.Body)
	if r.Status != http.StatusCreated {
		t.Fatalf("served locations template %d %s", r.Status, r.Body)
	}

	row := func(wo string) []string {
		return []string{"WO" + strings.ToUpper(strings.ReplaceAll(wo, "-", ""))[:3], "Synthetic WO " + wo, "1 Demo Road", "411001", "", "Pune", "Pune", "office", "se", "2026-04-01", "", "10-19", wo, ""}
	}
	// a rich pattern in the Weekly Off column is refused with a pointer to the other sheet
	bad := a.uploadTo("/entities/"+id+"/locations/upload", orgLocXLSX(t, row("2nd-4th-sat")))
	if bad.Status != 422 || !strings.Contains(string(bad.Body), "Weekly offs sheet") || !strings.Contains(string(bad.Body), "use 5-day, 6-day or staggered") {
		t.Fatalf("rich pattern on the Locations sheet %d %s", bad.Status, bad.Body)
	}
	// the three allowed values are accepted
	okRow := row("6-day")
	if r := a.uploadTo("/entities/"+id+"/locations/upload", orgLocXLSX(t, okRow)); r.Status != http.StatusCreated {
		t.Fatalf("6-day %d %s", r.Status, r.Body)
	}
	// a value in a legacy Department / Employee Category column is refused, not dropped
	b, err := writeXLSX([]xlsxSheet{{Name: "Locations", Rows: [][]string{
		append(append([]string{}, locationTemplateCols...), "Department", "Employee Category"),
		append(row("5-day"), "Finance", "Officers")}}})
	if err != nil {
		t.Fatal(err)
	}
	r = a.uploadTo("/entities/"+id+"/locations/upload", b)
	if r.Status != 422 || !strings.Contains(string(r.Body), "read only from the Weekly offs sheet") {
		t.Fatalf("department column %d %s", r.Status, r.Body)
	}
	// ...but blank legacy columns are harmless
	b2, _ := writeXLSX([]xlsxSheet{{Name: "Locations", Rows: [][]string{
		append(append([]string{}, locationTemplateCols...), "Department", "Employee Category"),
		append(row("5-day"), "", "")}}})
	if r := a.uploadTo("/entities/"+id+"/locations/upload", b2); r.Status != http.StatusCreated && r.Status != http.StatusOK {
		t.Fatalf("blank legacy columns %d %s", r.Status, r.Body)
	}
}
