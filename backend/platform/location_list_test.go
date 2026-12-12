// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"strings"
	"testing"
)

func locationListIDs(t *testing.T, m map[string]any, key string) []string {
	t.Helper()
	out := []string{}
	for _, v := range m[key].([]any) {
		if s, ok := v.(string); ok {
			out = append(out, s)
		} else {
			out = append(out, v.(map[string]any)["id"].(string))
		}
	}
	return out
}

func TestLocationListPagesFiltersAndSearches(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loclist@example.com")
	locs := [][]string{}
	for i := 0; i < 30; i++ {
		pin, types := "641604", "factory" // Tamil Nadu
		if i%3 == 0 {
			pin, types = "560038", "shop;commercial" // Karnataka
		}
		locs = append(locs, locRowOf(fmt.Sprintf("LL%02d", i), fmt.Sprintf("Synthetic list site %02d", i), "", pin, "", types, ""))
	}
	m := a.startImport(importWorkbook(t, nil, locs, nil, nil))
	if m["status"] != "ready" {
		t.Fatalf("import %v", m["errors"])
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")

	// unpaged callers keep the whole list
	if all := a.do("GET", "/locations", nil).json(t); len(all["locations"].([]any)) != 30 || all["total"].(float64) != 30 {
		t.Fatalf("unpaged %v", all["total"])
	}
	// pages of 7 walk every location exactly once, in name order
	seen, after, pages := []string{}, "", 0
	for {
		r := orgMustStatus(t, a.do("GET", "/locations?limit=7&after="+after, nil), 200, "page")
		seen = append(seen, locationListIDs(t, r, "locations")...)
		pages++
		if r["next"] == "" {
			break
		}
		after = r["next"].(string)
	}
	if len(seen) != 30 || pages != 5 {
		t.Fatalf("paged walk %d ids in %d pages", len(seen), pages)
	}
	first := orgMustStatus(t, a.do("GET", "/locations?limit=1", nil), 200, "first")
	if l := first["locations"].([]any)[0].(map[string]any); l["name"] != "Synthetic list site 00" || l["code"] != "LL00" {
		t.Fatalf("order or code %v", l)
	}
	// filters and search
	ka := orgMustStatus(t, a.do("GET", "/locations?state=Karnataka&limit=500", nil), 200, "state")
	if ka["total"].(float64) != 10 || ka["total_in_scope"].(float64) != 30 {
		t.Fatalf("state filter %v of %v", ka["total"], ka["total_in_scope"])
	}
	if r := orgMustStatus(t, a.do("GET", "/locations?type=factory&q=site%201", nil), 200, "type+q"); r["total"].(float64) != 7 {
		t.Fatalf("type+q %v", r["total"]) // factories among sites 10-19: all but 12, 15 and 18
	}
	if r := orgMustStatus(t, a.do("GET", "/locations?q=ll07", nil), 200, "code"); r["total"].(float64) != 1 {
		t.Fatalf("search by code %v", r["total"])
	}
	facets := ka["facets"].(map[string]any)["states"].([]any)
	if len(facets) != 2 {
		t.Fatalf("state facets %v", facets)
	}
	// select all matching, and labels for a saved selection
	ids := locationListIDs(t, orgMustStatus(t, a.do("GET", "/locations?fields=id&state=Karnataka", nil), 200, "ids"), "ids")
	if len(ids) != 10 {
		t.Fatalf("fields=id %d", len(ids))
	}
	if r := orgMustStatus(t, a.do("GET", "/locations?ids="+strings.Join(ids[:3], ","), nil), 200, "by ids"); r["total"].(float64) != 3 {
		t.Fatalf("ids %v", r["total"])
	}
	// the entity filter covers the default company's locations
	ent := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	if r := orgMustStatus(t, a.do("GET", "/locations?entity_id="+ent+"&limit=1", nil), 200, "entity"); r["total"].(float64) != 30 {
		t.Fatalf("entity filter %v", r["total"])
	}
	if r := a.do("GET", "/locations?entity_id=ent_missing", nil); r.Status != 404 {
		t.Fatalf("unknown entity %d", r.Status)
	}
	if r := a.do("GET", "/locations?limit=-1", nil); r.Status != 422 {
		t.Fatalf("bad limit %d", r.Status)
	}
	// another organisation sees none of them
	b := e.client().mustRegister("loclist-other@example.com")
	if r := orgMustStatus(t, b.do("GET", "/locations?limit=10&q=synthetic", nil), 200, "other org"); r["total"].(float64) != 0 {
		t.Fatalf("isolation %v", r["total"])
	}
}

// With more than 500 locations the work context answers with counts, not
// every location; the switcher pages through GET /locations?entity_id=.
func TestWorkContextCountsOnlyForLargeOrganisations(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("ctx-large@example.com")
	locs := [][]string{}
	for i := 0; i < 501; i++ {
		locs = append(locs, locRowOf(fmt.Sprintf("CX%04d", i), fmt.Sprintf("Synthetic context site %04d", i), "", "641604", "", "shop", ""))
	}
	m := a.startImport(importWorkbook(t, nil, locs, nil, nil))
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	v := orgMustStatus(t, a.do("GET", "/me/context", nil), 200, "context")
	ents := v["entities"].([]any)
	if v["locations_paged"] != true || len(v["locations"].([]any)) != 0 || ents[0].(map[string]any)["location_count"].(float64) != 501 {
		t.Fatalf("large context %v %v", v["locations_paged"], ents[0])
	}
}
