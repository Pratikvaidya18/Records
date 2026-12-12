package platform

import (
	"fmt"
	"strings"
	"testing"
)

// Team gaps item 2 (9 Dec 2026): one error shape for both location
// importers, a true count over 200 and decision D2b (a code owned by another
// client is a row error, never an update of that client's location).

func TestLocationUploadCountsOver200Errors(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-over-200@example.com")
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	var rows [][]string
	for i := 0; i < 250; i++ {
		rows = append(rows, []string{fmt.Sprintf("BAD%03d", i), fmt.Sprintf("Synthetic site %d", i), "1 Demo Road", "12", "Maharashtra", "Pune", "Pune", "office", "se", "", "", ""})
	}
	r := a.uploadTo("/entities/"+id+"/locations/upload", orgLocXLSX(t, rows...))
	if r.Status != 422 {
		t.Fatalf("status %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if m["error"] != "the file has 250 problem(s); nothing was saved; showing 200 of 250" {
		t.Fatalf("summary %q", m["error"])
	}
	if m["error_count"].(float64) != 250 || len(m["errors"].([]any)) != 200 || len(m["error_rows"].([]any)) != 200 {
		t.Fatalf("count %v errors %d rows %d", m["error_count"], len(m["errors"].([]any)), len(m["error_rows"].([]any)))
	}
	for _, l := range m["errors"].([]any) {
		if strings.Contains(l.(string), "more") {
			t.Fatalf("an 'and N more' line is still counted as a problem: %q", l)
		}
	}
	first := m["error_rows"].([]any)[0].(map[string]any)
	if first["sheet"] != "Locations" || first["row"].(float64) != 2 || first["column"] != "Pincode" || first["code"] != "invalid_pincode" ||
		m["errors"].([]any)[0] != `Locations row 2, Pincode: pincode "12" is not valid: write 6 digits, not starting with 0` {
		t.Fatalf("first error %v / %v", first, m["errors"].([]any)[0])
	}
	if csv := m["errors_csv"].(string); strings.Count(csv, "\n") != 251 || !strings.HasPrefix(csv, "sheet,row,column,message,code") {
		t.Fatalf("csv lines %d", strings.Count(csv, "\n"))
	}
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 0 {
		t.Fatalf("partial save %d", n)
	}
	// exactly 200: no "showing" clause
	if got := importErrorSummary(200); got != "the file has 200 problem(s); nothing was saved" {
		t.Fatalf("200 summary %q", got)
	}
}

func TestLocationUploadRejectsCodeOfAnotherClient(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-cross-client@example.com")
	def := orgTestItems(t, a.do("GET", "/entities", nil))[0]
	defID, defName := def["id"].(string), def["name"].(string)
	two := orgMustStatus(t, a.do("POST", "/entities", map[string]any{"name": "Client Two Pvt Ltd", "code": "CL2"}), 201, "create client")["id"].(string)
	row := []string{"PNQ01", "Synthetic Pune office", "1 Demo Road", "411001", "Maharashtra", "Pune", "Pune", "office", "se", "", "", ""}
	if r := a.uploadTo("/entities/"+defID+"/locations/upload", orgLocXLSX(t, row)); r.Status != 200 && r.Status != 201 {
		t.Fatalf("client A upload %d %s", r.Status, r.Body)
	}
	before := a.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(before) != 1 {
		t.Fatalf("locations %d", len(before))
	}
	other := []string{"pnq01", "Synthetic Client Two site", "9 Other Road", "411002", "Maharashtra", "Pune", "Pune", "office", "se", "", "", ""}
	r := a.uploadTo("/entities/"+two+"/locations/upload", orgLocXLSX(t, other))
	want := `Locations row 2, Location Code: location code "PNQ01" already belongs to ` + defName + `; use a different code`
	if r.Status != 422 || !strings.Contains(strings.Join(orgAnyStrings(r.json(t)["errors"]), "\n"), want) {
		t.Fatalf("cross-client code %d %s (want %q)", r.Status, r.Body, want)
	}
	if r.json(t)["error_rows"].([]any)[0].(map[string]any)["code"] != "code_other_client" {
		t.Fatalf("machine code %s", r.Body)
	}
	after := a.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(after) != 1 {
		t.Fatalf("locations after %d", len(after))
	}
	l := after[0].(map[string]any)
	if l["name"] != "Synthetic Pune office" || (l["entity_id"] != nil && l["entity_id"] != defID) {
		t.Fatalf("client A location changed: %v", l)
	}
}

func TestLocationUploadDuplicateNameInFile(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-dup-name@example.com")
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	r := a.uploadTo("/entities/"+id+"/locations/upload", orgLocXLSX(t,
		[]string{"PNQ01", "Synthetic Pune office", "1 Demo Road", "411001", "Maharashtra", "Pune", "Pune", "office", "se", "", "", ""},
		[]string{"PNQ02", "synthetic pune OFFICE", "2 Demo Road", "411001", "Maharashtra", "Pune", "Pune", "office", "se", "", "", ""}))
	text := strings.Join(orgAnyStrings(r.json(t)["errors"]), "\n")
	if r.Status != 422 || !strings.Contains(text, `Locations row 3, Location Name: duplicate location "synthetic pune OFFICE" (also on row 2)`) {
		t.Fatalf("duplicate name %d %s", r.Status, text)
	}
}

func TestOnboardingImportRejectsCodeOfAnotherClient(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("onb-cross-client@example.com")
	ents := [][]string{{"CLA", "Client A Pvt Ltd", "", "", "", "", "", "", "", "", "", "IN"}, {"CLB", "Client B Pvt Ltd", "", "", "", "", "", "", "", "", "", "IN"}}
	m := a.startImport(importWorkbook(t, ents, [][]string{locRowOf("A1", "Synthetic A site", "CLA", "641604", "", "factory", "")}, nil, nil))
	if m["status"] != "ready" {
		t.Fatalf("first import %v", m)
	}
	if done := orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit"); done["status"] != "done" {
		t.Fatalf("commit %v", done)
	}
	m2 := a.startImport(importWorkbook(t, nil, [][]string{locRowOf("a1", "Synthetic B site", "CLB", "641604", "", "factory", "")}, nil, nil))
	text := strings.Join(orgAnyStrings(m2["errors"]), "\n")
	if m2["status"] != "invalid" || !strings.Contains(text, `Locations row 2, Location Code: location code "A1" already belongs to Client A Pvt Ltd; use a different code`) {
		t.Fatalf("second import %v", m2)
	}
}
