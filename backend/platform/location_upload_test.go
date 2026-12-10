// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

func locationUploadRows(prefix string, n int, address string) [][]string {
	rows := make([][]string, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, []string{fmt.Sprintf("%s%05d", prefix, i), fmt.Sprintf("Synthetic upload site %s %05d", prefix, i), address, "641604", "",
			"Coimbatore", "Coimbatore", "office", "se", "", "", ""})
	}
	return rows
}

// PG-20: re-uploading the same locations file is "no change"; a changed
// row updates the stored location in place (same id), nothing is duplicated.
func TestLocationUploadIsIdempotentUpsertByCode(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-upsert@example.com")
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	path := "/entities/" + id + "/locations/upload"
	rows := locationUploadRows("UP", 3, "1 Synthetic Road")
	first := orgMustStatus(t, a.uploadTo(path, orgLocXLSX(t, rows...)), 201, "first upload")
	if c := first["counts"].(map[string]any); c["added"].(float64) != 3 {
		t.Fatalf("first counts %v", c)
	}
	ids := map[string]bool{}
	for _, it := range first["items"].([]any) {
		ids[it.(map[string]any)["id"].(string)] = true
	}
	again := orgMustStatus(t, a.uploadTo(path, orgLocXLSX(t, rows...)), 200, "same file again")
	if c := again["counts"].(map[string]any); c["added"].(float64) != 0 || c["updated"].(float64) != 0 || c["unchanged"].(float64) != 3 {
		t.Fatalf("re-upload counts %v", c)
	}
	rows[1][2] = "2 Synthetic Road" // one address changed
	changed := orgMustStatus(t, a.uploadTo(path, orgLocXLSX(t, rows...)), 200, "changed file")
	if c := changed["counts"].(map[string]any); c["updated"].(float64) != 1 || c["unchanged"].(float64) != 2 {
		t.Fatalf("changed counts %v", c)
	}
	locs := a.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(locs) != 3 {
		t.Fatalf("locations after re-uploads %d", len(locs))
	}
	for _, l := range locs {
		lm := l.(map[string]any)
		if !ids[lm["id"].(string)] {
			t.Fatalf("a re-upload created a new id %v", lm["id"])
		}
		if lm["name"] == "Synthetic upload site UP 00001" && lm["address"] != "2 Synthetic Road" {
			t.Fatalf("update not applied %v", lm["address"])
		}
	}
}

// PG-21: bulk writes stay fast on a store crowded with other organisations'
// locations (one index, one write per upload instead of a scan per row).
func TestLocationBulkWritesOnACrowdedStore(t *testing.T) {
	e := newEnv(t)
	others, perOrg, upload, imported := 6, 5000, 1000, 10000
	if testing.Short() {
		others, perOrg, imported = 2, 2500, 2000
	}
	start := time.Now()
	for o := 0; o < others; o++ {
		org := fmt.Sprintf("org_crowd%019d", o)
		p := OnboardingPlan{OrgID: org}
		for i := 0; i < perOrg; i++ {
			id := fmt.Sprintf("loc_crowd%02d%014d", o, i)
			p.Locations = append(p.Locations, workforce.Location{ID: id, OrgID: org, Name: fmt.Sprintf("Synthetic crowd %d %d", o, i), State: "Tamil Nadu", City: "Chennai", EstablishmentTypes: []string{"shop"}})
			p.Profiles = append(p.Profiles, LocationProfile{OrgID: org, LocationID: id, Code: fmt.Sprintf("C%06d", i)})
		}
		if err := e.srv.repo.ApplyOnboardingPlan(p); err != nil {
			t.Fatal(err)
		}
	}
	prefill := time.Since(start)

	a := e.client().mustRegister("crowded@example.com")
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	start = time.Now()
	orgMustStatus(t, a.uploadTo("/entities/"+id+"/locations/upload", orgLocXLSX(t, locationUploadRows("CR", upload, "1 Synthetic Road")...)), 201, "crowded upload")
	uploadTime := time.Since(start)

	locs := make([][]string, 0, imported)
	states := importStates()
	for i := 0; i < imported; i++ {
		locs = append(locs, locRowOf(fmt.Sprintf("W%05d", i), fmt.Sprintf("Synthetic workbook site %05d", i), "", fmt.Sprintf("%06d", 110001+i%800000), states[i%len(states)], "shop;commercial", ""))
	}
	start = time.Now()
	m := a.startImport(importWorkbook(t, nil, locs, nil, nil))
	if m["status"] != "ready" {
		t.Fatalf("crowded import %v", m["errors"])
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "crowded commit")
	importTime := time.Since(start)
	if n := a.do("GET", "/locations?limit=1", nil).json(t)["total"].(float64); int(n) != upload+imported {
		t.Fatalf("locations after crowded writes %v", n)
	}
	t.Logf("crowded store: %d other locations (prefill %s); upload %d locations %s; workbook import %d locations %s",
		others*perOrg, prefill.Round(time.Millisecond), upload, uploadTime.Round(time.Millisecond), imported, importTime.Round(time.Millisecond))
	if uploadTime > 20*time.Second || importTime > 60*time.Second {
		t.Fatalf("bulk writes too slow on a crowded store: upload %s, import %s", uploadTime, importTime)
	}
}

// A location created by a dataset upload has no code. A bulk location row
// with the same name gives it a code (same id) instead of failing as a
// duplicate name, and later uploads update it by that code.
func TestLocationUploadAdoptsUncodedDatasetLocation(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc-adopt@example.com")
	a.sample()
	before := a.do("GET", "/locations", nil).json(t)["locations"].([]any)
	var target map[string]any
	for _, l := range before {
		if lm := l.(map[string]any); lm["name"] == "Bengaluru HQ office" {
			target = lm
		}
	}
	if target == nil {
		t.Fatalf("sample location missing: %v", before)
	}
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	path := "/entities/" + id + "/locations/upload"
	row := []string{"BLRHQ", "Bengaluru HQ office", "12 Residency Road", "560025", "Karnataka", "Bengaluru", "Bengaluru Urban", "office", "S&E", "", "", ""}
	r := a.uploadTo(path, orgLocXLSX(t, row))
	if r.Status != 200 && r.Status != 201 {
		t.Fatalf("bulk upload over a dataset location: %d %s", r.Status, r.Body)
	}
	after := a.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(after) != len(before) {
		t.Fatalf("locations %d → %d (duplicate created)", len(before), len(after))
	}
	again := a.uploadTo(path, orgLocXLSX(t, row))
	if again.Status != 200 || !containsJSON(again.Body, `"unchanged":1`) {
		t.Fatalf("second upload by code: %d %s", again.Status, again.Body)
	}
	_ = target
}

func containsJSON(b []byte, s string) bool { return strings.Contains(string(b), s) }
