// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/csv"
	"strings"
	"testing"
)

// The grouped run keeps every finding in its export: one CSV row per
// individual finding and per member of a grouped finding.
func TestValidationExportHasEveryFinding(t *testing.T) {
	e := newRealEngineEnv(t)
	c := e.client().mustRegister("export@example.com")
	ds := c.sample()
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "platinum", "months": 1}); r.Status != 201 {
		t.Fatalf("checkout %d", r.Status)
	}
	body := map[string]any{"dataset_id": ds, "periods": []string{"2026-08", "2026-09"}, "tier": "platinum"}
	rep := c.do("POST", "/validations", body).json(t)
	id, _ := rep["export_id"].(string)
	before := int(rep["findings_before_grouping"].(float64))
	if id == "" || before == 0 {
		t.Fatalf("export_id %q, before grouping %d", id, before)
	}
	r := c.do("GET", "/validations/exports/"+id+".csv", nil)
	if r.Status != 200 {
		t.Fatalf("export %d %s", r.Status, r.Body)
	}
	rows, err := csv.NewReader(strings.NewReader(string(r.Body))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows)-1 != before || strings.Join(rows[0], ",") != strings.Join(validationExportCols, ",") {
		t.Fatalf("export rows %d, findings before grouping %d", len(rows)-1, before)
	}
	// ungrouped: the same findings one by one, no export kept
	raw := c.do("POST", "/validations", map[string]any{"dataset_id": ds, "periods": []string{"2026-08", "2026-09"}, "tier": "platinum", "group": false}).json(t)
	if n := len(raw["findings"].([]any)); n != before || raw["export_id"] != nil {
		t.Fatalf("ungrouped findings %d, want %d (export %v)", n, before, raw["export_id"])
	}
	// a grouped finding's list
	for _, f := range rep["findings"].([]any) {
		m := f.(map[string]any)
		if n, ok := m["count"].(float64); ok && n > 0 {
			g := c.do("GET", "/validations/exports/"+id+".csv?group="+m["id"].(string), nil)
			gr, _ := csv.NewReader(strings.NewReader(string(g.Body))).ReadAll()
			if len(gr)-1 != int(n) {
				t.Fatalf("group %v: %d rows, count %v", m["id"], len(gr)-1, n)
			}
			break
		}
	}
	// another organisation cannot read it; ids are validated
	other := e.client().mustRegister("other@example.com")
	if r := other.do("GET", "/validations/exports/"+id+".csv", nil); r.Status != 404 {
		t.Fatalf("other org %d", r.Status)
	}
	if r := c.do("GET", "/validations/exports/..%2f..%2fplatform.csv", nil); r.Status != 404 {
		t.Fatalf("bad id %d", r.Status)
	}
}
