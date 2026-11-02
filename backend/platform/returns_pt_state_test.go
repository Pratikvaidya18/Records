package platform

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/returnsout"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// ptStateEnv is returnsEnv with an optional real statutory renderer for
// return files, and a West Bengal location added to the demo org with
// August 2026 wage rows copied from the Pune plant (PT deductions set).
func ptStateEnv(t *testing.T, rend workforce.Renderer) (*testEnv, *client, string) {
	t.Helper()
	clock := &testClock{t: time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)}
	fr := &fakeRenderer{}
	eng := compliance.MustNew()
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, newFakeLib(), fr, eng)
	if err != nil {
		t.Fatal(err)
	}
	if rend == nil {
		rend = fr
	}
	srv.SetReturnGenerator(returnsout.New(eng, rend, returnsout.Config{TemplatesDir: "../../formats/returns_karma_v0.9"}))
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	t.Cleanup(func() { hs.Close(); srv.Close() })
	e := &testEnv{t: t, srv: srv, http: hs, rend: fr, clock: clock}
	if err := srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	r := admin.do("POST", "/locations", map[string]any{"name": "Kolkata sales office", "state": "West Bengal", "city": "Kolkata",
		"address": "Synthetic address: 5 Demo Street, Salt Lake", "establishment_types": []string{"shop"},
		"registrations": map[string]string{"pt_registration": "SYN-WB-PT-0001"}})
	if r.Status != 201 {
		t.Fatalf("location: %d %s", r.Status, r.Body)
	}
	wb := r.json(t)["id"].(string)
	list, err := srv.repo.ListDatasets(admin.org)
	if err != nil || len(list) == 0 {
		t.Fatalf("datasets %v", err)
	}
	ds := list[len(list)-1]
	pune := ""
	locs, _ := srv.repo.ListLocations(admin.org)
	for _, l := range locs {
		if l.Name == "Pune plant" {
			pune = l.ID
		}
	}
	pts := []string{"200.00", "150.00", "0.00", "110.00"}
	n := 0
	for _, m := range ds.Months {
		if m.LocationID != pune || m.Period != "2026-08" || n == len(pts) {
			continue
		}
		var src *workforce.Employee
		for i := range ds.Employees {
			if ds.Employees[i].Code == m.EmployeeCode {
				src = &ds.Employees[i]
			}
		}
		emp := *src
		emp.Code, emp.LocationID = "WB"+m.EmployeeCode, wb
		ds.Employees = append(ds.Employees, emp)
		m.EmployeeCode, m.LocationID = emp.Code, wb
		d := map[string]string{}
		for k, v := range m.Deductions {
			d[k] = v
		}
		d["pt"] = pts[n]
		m.Deductions = d
		ds.Months = append(ds.Months, m)
		n++
	}
	if n != len(pts) {
		t.Fatalf("copied %d Pune rows", n)
	}
	if err := srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	return e, admin, wb
}

func ptStateItems(t *testing.T, c *client, month string) map[string]map[string]any {
	t.Helper()
	r := c.do("GET", "/returns?from="+month+"&to="+month, nil)
	if r.Status != 200 {
		t.Fatalf("returns: %d %s", r.Status, r.Body)
	}
	out := map[string]map[string]any{}
	for _, it := range r.json(t)["items"].([]any) {
		x := it.(map[string]any)
		if x["act_code"] == "pt" && x["period"] == month {
			if g, _ := x["generator"].(string); g != "" {
				out[x["location_name"].(string)+"|"+g] = x
			}
		}
	}
	return out
}

// The returns screen lists a West Bengal and a Tamil Nadu (Chennai) PT item
// with the PT deduction statement as their generator; Karnataka and
// Maharashtra keep their own PT generators; generate works end to end.
func TestGeneratePTDeductionStatementAnyState(t *testing.T) {
	_, admin, _ := ptStateEnv(t, nil)
	sep := ptStateItems(t, admin, "2026-09")
	wb, okWB := sep["Kolkata sales office|pt_state"]
	tn, okTN := sep["Chennai contractor site|pt_state"]
	if !okWB || !okTN {
		t.Fatalf("pt_state items: %v", keys(sep))
	}
	for k := range sep {
		if strings.HasPrefix(k, "Bengaluru HQ office|") && k != "Bengaluru HQ office|pt_karnataka" || strings.HasPrefix(k, "Pune plant|") && k != "Pune plant|pt_maharashtra" || strings.HasPrefix(k, "Gurugram") {
			t.Errorf("unexpected generator %s", k)
		}
	}
	if _, ok := sep["Bengaluru HQ office|pt_karnataka"]; !ok {
		t.Errorf("Karnataka generator lost: %v", keys(sep))
	}
	r := admin.do("POST", "/returns/"+wb["id"].(string)+"/generate", map[string]any{})
	if r.Status != 200 {
		t.Fatalf("generate WB: %d %s", r.Status, r.Body)
	}
	g := r.json(t)
	files := g["files"].([]any)
	if g["format"] != "pt_deduction_statement" || len(files) != 2 || files[0].(map[string]any)["name"] != "PT_WestBengal_2026-08_Kolkata-sales-office.pdf" {
		t.Fatalf("WB result %v %v", g["format"], files)
	}
	if tot := g["totals"].(map[string]any); tot["pt_deducted"] != "460.00" || tot["members"] != "4" {
		t.Errorf("WB totals %v", tot)
	}
	if !strings.Contains(g["format_title"].(string), "West Bengal — August 2026") {
		t.Errorf("title %v", g["format_title"])
	}
	// workspace view carries the generator for the screen
	if w := admin.do("GET", "/returns/"+wb["id"].(string)+"/workspace", nil); w.Status != 200 || w.json(t)["generator"] != "pt_state" {
		t.Errorf("workspace generator: %d %s", w.Status, w.Body)
	}
	r = admin.do("POST", "/returns/"+tn["id"].(string)+"/generate", map[string]any{})
	if r.Status != 200 {
		t.Fatalf("generate TN: %d %s", r.Status, r.Body)
	}
	if g := r.json(t); g["format"] != "pt_deduction_statement" || !strings.Contains(g["format_title"].(string), "Tamil Nadu — April 2026 to September 2026") {
		t.Errorf("TN result %v %v", g["format"], g["format_title"])
	}
}

func keys(m map[string]map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestPTDeductionStatementRealRender renders the West Bengal statement
// through POST /returns/{id}/generate with the real statutory renderer and
// writes the PDF and XLSX to RECORDS_PT_STATE_RENDER_OUT. It needs the
// Chromium engine (RECORDS_PDF_ENGINE=chromium, RECORDS_CHROMIUM_PATH,
// RECORDS_CHROMIUM_SHA256) and is skipped otherwise.
func TestPTDeductionStatementRealRender(t *testing.T) {
	out := os.Getenv("RECORDS_PT_STATE_RENDER_OUT")
	if out == "" || os.Getenv("RECORDS_PDF_ENGINE") != "chromium" {
		t.Skip("set RECORDS_PT_STATE_RENDER_OUT and the Chromium engine variables")
	}
	formats, err := filepath.Abs("../../formats/source")
	if err != nil {
		t.Fatal(err)
	}
	_, admin, _ := ptStateEnv(t, statutory.New(statutory.Config{FormatsDir: formats}))
	for _, k := range []string{"Kolkata sales office|pt_state", "Chennai contractor site|pt_state"} {
		it := ptStateItems(t, admin, "2026-09")[k]
		if it == nil {
			t.Fatalf("no item %s", k)
		}
		r := admin.do("POST", "/returns/"+it["id"].(string)+"/generate", map[string]any{})
		if r.Status != 200 {
			t.Fatalf("generate %s: %d %s", k, r.Status, r.Body)
		}
		g := r.json(t)
		files, _ := g["files"].([]any)
		if len(files) == 0 {
			t.Fatalf("%s: no files: %v", k, g["findings"])
		}
		for _, f := range files {
			name := f.(map[string]any)["name"].(string)
			d := admin.do("GET", "/returns/"+it["id"].(string)+"/files/"+name, nil)
			if d.Status != 200 {
				t.Fatalf("download %s: %d", name, d.Status)
			}
			if err := os.WriteFile(filepath.Join(out, name), d.Body, 0o644); err != nil {
				t.Fatal(err)
			}
			t.Logf("wrote %s (%d bytes)", name, len(d.Body))
		}
	}
}
