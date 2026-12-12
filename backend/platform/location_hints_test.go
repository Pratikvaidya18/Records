package platform

import (
	"fmt"
	"strings"
	"testing"
)

// The bulk import's row errors, its template README and the single-location
// form's metadata all say how to write S&E, an industry tag and a location
// code (team report 8 Dec 2026: "S&E", "it/ites" and "PNQ 01" failed with no
// hint, the S&E row three times). Since records-team-gaps f794a9a an "S&E"
// establishment type is accepted as shop + commercial, so that row now
// imports; S&E typed as a scenario tag still gets the hint.
func TestLocationHintsOnFormTemplateAndRowErrors(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("hints@example.com")
	se := locRowOf("SE1", "Synthetic shop", "", "641604", "", "S&E", "")
	tag := setCol(locRowOf("TG1", "Synthetic office", "", "641604", "", "commercial", ""), "Industry Tags", "IT/ITES")
	code := locRowOf("PNQ 01", "Synthetic plant", "", "641604", "", "factory", "")
	scen := setCol(locRowOf("SC1", "Synthetic store", "", "641604", "", "shop", ""), "Scenario tags", "S&E")
	m := a.startImport(importWorkbook(t, nil, [][]string{se, tag, code, scen}, nil, nil))
	errs := orgAnyStrings(m["errors"])
	text := strings.Join(errs, "\n")
	for _, want := range []string{
		`location code "PNQ 01" is not valid: ` + locationCodeHint,
		`unknown scenario tag "s&e"; allowed: pe, contractor, bocw. S&E goes under Establishment Types, not scenario tags: ` + establishmentHint,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "IT/ITES") || strings.Contains(text, "row 3") && strings.Contains(text, "industry") {
		t.Errorf("IT/ITES should be read as it_ites:\n%s", text)
	}
	if strings.Contains(text, "row 2:") {
		t.Errorf("an S&E establishment type should be accepted as shop + commercial:\n%s", text)
	}
	if got := unknownEstablishmentTypeMsg("warehouse"); !strings.Contains(got, establishmentHint) || !strings.Contains(got, "allowed: shop, commercial") {
		t.Errorf("unknown establishment type error lacks the allowed list or the S&E hint: %s", got)
	}
	if got := fmt.Sprint(unknownIndustryTagMsg("fintech")); !strings.Contains(got, "allowed: manufacturing, textiles") {
		t.Errorf("industry tag error has no allowed list: %s", got)
	}

	tpl := a.do("GET", "/templates/onboarding.xlsx", nil)
	book, err := readXLSX(tpl.Body)
	if tpl.Status != 200 || err != nil {
		t.Fatalf("template %d %v", tpl.Status, err)
	}
	var readme []string
	for _, r := range book.Sheets["README"] {
		for _, c := range r {
			readme = append(readme, c.V)
		}
	}
	rt := strings.Join(readme, "\n")
	for _, want := range []string{locationCodeHint, establishmentHint, "Scenario tags (separate with ;): pe, contractor, bocw", "Industry Tags (separate with ;): manufacturing"} {
		if !strings.Contains(rt, want) {
			t.Errorf("template README lacks %q:\n%s", want, rt)
		}
	}

	ents := a.do("GET", "/entities", nil).json(t)
	id := ents["items"].([]any)[0].(map[string]any)["id"].(string)
	meta := a.do("GET", "/entities/"+id+"/locations?limit=1", nil).json(t)
	if meta["location_code_hint"] != locationCodeHint || meta["se_hint"] != establishmentHint || len(meta["industry_tags"].([]any)) != len(onboardingIndustryTags) {
		t.Errorf("new-location form metadata lacks hints: %v", meta)
	}
}
