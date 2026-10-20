// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

func TestLayersDefaultsOverridesAndGroups(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("layers@example.com")
	a.sample()
	ent := orgTestItems(t, a.do("GET", "/entities", nil))[0]
	id := ent["id"].(string)

	sp := a.do("GET", "/applicability/sphere", nil).json(t)
	if sp["provenance"] != "records_research_unverified" || len(sp["acts"].([]any)) < 20 {
		t.Fatalf("sphere %v", sp["provenance"])
	}
	g := a.do("GET", "/entities/"+id+"/applicability-defaults", nil).json(t)
	if g["version"].(float64) != 0 || g["lists"].(map[string]any)["industries"] == nil {
		t.Fatalf("defaults get %v", g)
	}
	bad := map[string]any{"industry": "spaceflight", "appropriate_government": "both", "central_sphere": true, "headcount": map[string]any{"direct": "lots"}}
	if r := a.do("PUT", "/entities/"+id+"/applicability-defaults", map[string]any{"data": bad}); r.Status != 422 ||
		!strings.Contains(string(r.Body), "industry") || !strings.Contains(string(r.Body), "basis") || !strings.Contains(string(r.Body), "band") {
		t.Fatalf("validation %d %s", r.Status, r.Body)
	}
	def := map[string]any{"industry": "retail", "appropriate_government": "derived", "headcount": map[string]any{"direct": "120", "contract": "20-49"}}
	orgMustStatus(t, a.do("PUT", "/entities/"+id+"/applicability-defaults", map[string]any{"data": def, "version": 0}), 200, "defaults")
	if r := a.do("PUT", "/entities/"+id+"/applicability-defaults", map[string]any{"data": def, "version": 0}); r.Status != 409 {
		t.Fatalf("stale defaults %d", r.Status)
	}

	locs := a.do("GET", "/entities/"+id+"/locations", nil).json(t)["items"].([]any)
	loc := locs[0].(map[string]any)["id"].(string)
	ls := a.do("GET", "/locations/"+loc+"/applicability-settings", nil).json(t)
	eff := ls["view"].(map[string]any)["effective"].(map[string]any)
	if eff["industry"].(map[string]any)["source"] != "company_default" {
		t.Fatalf("location inherits: %v", eff["industry"])
	}
	ov := map[string]any{"industry": "major_ports", "engagements": []map[string]any{{"name": "Synthetic Stevedores", "appropriate_government": "central", "contract_headcount": "30"}},
		"mw_scheduled_employment": "Employment in major ports"}
	orgMustStatus(t, a.do("PUT", "/locations/"+loc+"/applicability-settings", map[string]any{"data": ov, "version": 1}), 200, "location overrides")
	if r := a.do("PUT", "/locations/"+loc+"/applicability-settings", map[string]any{"data": map[string]any{"engagements": []map[string]any{{"appropriate_government": "maybe"}}}, "version": 2}); r.Status != 422 {
		t.Fatalf("engagement validation %d %s", r.Status, r.Body)
	}
	ls = a.do("GET", "/locations/"+loc+"/applicability-settings", nil).json(t)
	view := ls["view"].(map[string]any)
	if view["effective"].(map[string]any)["industry"].(map[string]any)["source"] != "location_override" {
		t.Fatalf("location override: %v", view["effective"])
	}
	for _, x := range view["governments"].([]any) {
		m := x.(map[string]any)
		if m["act_code"] == "mw" && m["government"] != "central" {
			t.Fatalf("port MW should be central: %v", m)
		}
		if m["act_code"] == "se" && m["government"] != "state" {
			t.Fatalf("S&E should be state: %v", m)
		}
	}

	res := a.do("GET", "/entities/"+id+"/applicability-layers?period=2025-10", nil).json(t)
	groups := res["groups"].([]any)
	if groups[0].(map[string]any)["title"] != "Company-level" {
		t.Fatalf("first group %v", groups[0].(map[string]any)["title"])
	}
	var titles []string
	for _, x := range groups {
		titles = append(titles, x.(map[string]any)["title"].(string))
	}
	joined := strings.Join(titles, " | ")
	if !strings.Contains(joined, "Location: ") || !strings.Contains(joined, "Contractor: Synthetic Stevedores") {
		t.Fatalf("groups %s", joined)
	}
	if r := a.do("GET", "/entities/"+id+"/applicability-layers?period=2025-13", nil); r.Status != 422 {
		t.Fatalf("bad period %d", r.Status)
	}
}
