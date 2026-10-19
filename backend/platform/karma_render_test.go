package platform

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"interim-registers/library"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// TestKarmaPackDemoRenders renders Karma Registers Pack formats for the
// synthetic demo dataset with the real renderer (PDF + XLSX template fill)
// and writes them to RECORDS_KARMA_RENDER_OUT for visual review. It needs
// the Chromium engine (RECORDS_PDF_ENGINE=chromium, RECORDS_CHROMIUM_PATH,
// RECORDS_CHROMIUM_SHA256) and is skipped otherwise.
func TestKarmaPackDemoRenders(t *testing.T) {
	out := os.Getenv("RECORDS_KARMA_RENDER_OUT")
	if out == "" || os.Getenv("RECORDS_PDF_ENGINE") != "chromium" {
		t.Skip("set RECORDS_KARMA_RENDER_OUT and the Chromium engine variables")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	formats, err := filepath.Abs("../../formats/source")
	if err != nil {
		t.Fatal(err)
	}
	rend := statutory.New(statutory.Config{FormatsDir: formats})
	ids := map[string]string{}
	for i, l := range demoLocations {
		ids[l.Name] = string(rune('A'+i)) + "-demo"
	}
	ds := buildDemoDataset(ids).ds
	loc := func(name string) workforce.Location {
		for _, l := range demoLocations {
			if l.Name == name {
				l.ID = ids[name]
				return l
			}
		}
		t.Fatalf("no demo location %s", name)
		return workforce.Location{}
	}
	// Synthetic stand-ins for states outside the demo: the Pune plant's people
	// and months, relabelled to a Bihar plant or an Andaman & Nicobar BOCW site.
	relabel := func(base workforce.Location, name, state, city string, types []string) workforce.Location {
		l := base
		l.Name, l.State, l.City, l.EstablishmentTypes = name+" (synthetic)", state, city, types
		l.Address = "Synthetic address, " + city
		return l
	}
	pune := loc("Pune plant")
	cases := []struct {
		id     string
		loc    workforce.Location
		period string
	}{
		{"karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine", loc("Bengaluru HQ office"), "2026-09"},
		{"karma-lc-central-code-ss-xxii-register-of-women-employees", loc("Pune plant"), "2026-08"},
		{"karma-lc-central-code-oshwc-xiii-employee-register", loc("Gurugram sales office"), "2026-09"},
		{"karma-lc-bihar-code-oshwc-x-register-of-accidents-and-dangerous-occu", relabel(pune, "Patna plant", "Bihar", "Patna", []string{"factory"}), "2026-08"},
		{"karma-lc-bihar-code-wages-iv-employee-register", relabel(pune, "Patna plant", "Bihar", "Patna", []string{"factory"}), "2026-08"},
		{"karma-ol-central-bonus-c-form-c-register-of-details-of-bonus", loc("Bengaluru HQ office"), "2025-10"},
		{"karma-ol-central-ismw-a-eoc-form-a-register-of-migrant-workmen", loc("Chennai contractor site"), "2025-10"},
		{"karma-ol-central-ismw-xii-form-xii-journey-allowance-register", loc("Chennai contractor site"), "2025-10"},
		{"karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll", loc("Pune plant"), "2026-08"},
		{"karma-lc-bihar-code-ss-xxi-register-of-women-employees", relabel(pune, "Patna plant", "Bihar", "Patna", []string{"factory"}), "2026-08"},
		{"karma-lc-central-code-ir-iii-register-for-certifide-standing-orders", loc("Pune plant"), "2026-08"},
		{"karma-ol-central-eoc-c-format-of-register-of-loan-recoveries", loc("Pune plant"), "2025-12"},
		{"karma-ol-andaman-and-nicobar-islands-bocw-eoc-b-d-formii-eoc-bd-muster-roll-wages", relabel(pune, "Port Blair building site", "Andaman and Nicobar Islands", "Port Blair", []string{"bocw_site"}), "2025-10"},
		{"karma-ol-central-eoc-b-format-for-wage-register", loc("Pune plant"), "2025-10"},
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	summary := []map[string]any{}
	for _, c := range cases {
		entry, ok := lib.Get(c.id)
		if !ok {
			t.Fatalf("no entry %s", c.id)
		}
		var months, history []workforce.MonthRecord
		codes := map[string]bool{}
		for _, m := range ds.Months {
			if m.LocationID == c.loc.ID && m.Period == c.period { // relabelled sites keep the Pune plant's ID
				months = append(months, m)
				codes[m.EmployeeCode] = true
			}
		}
		for _, m := range ds.Months {
			if m.LocationID == c.loc.ID && m.Period != c.period && codes[m.EmployeeCode] {
				history = append(history, m)
			}
		}
		var emps []workforce.Employee
		for _, e := range ds.Employees {
			if codes[e.Code] {
				emps = append(emps, e)
			}
		}
		if len(months) == 0 {
			t.Fatalf("%s: no demo months for %s %s", c.id, c.loc.Name, c.period)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		res, err := rend.Render(ctx, workforce.RenderRequest{Entry: entry, Org: workforce.Org{Name: "Karma Demo Manufacturing Pvt Ltd (synthetic)"},
			Location: c.loc, Period: c.period, Employees: emps, Months: months, History: history, Watermark: true,
			Status: bundleStatusText, PreparedAt: time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)})
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", c.id, err)
		}
		if res.Manifest["xlsx_mode"] != "template" {
			t.Errorf("%s: xlsx mode %v (%v)", c.id, res.Manifest["xlsx_mode"], res.Manifest["xlsx_mode_reason"])
		}
		os.WriteFile(filepath.Join(out, c.id+".pdf"), res.PDF, 0o644)
		os.WriteFile(filepath.Join(out, c.id+".xlsx"), res.XLSX, 0o644)
		summary = append(summary, map[string]any{"id": c.id, "location": c.loc.Name, "state": c.loc.State, "period": c.period,
			"rows": len(months), "pages": res.Pages, "missing": len(res.Missing), "missing_by_reason": missingByReason(res.Missing),
			"xlsx_mode":  res.Manifest["xlsx_mode"],
			"xlsx_notes": res.Manifest["xlsx_notes"], "source_status": entry.SourceStatus})
	}
	b, _ := json.MarshalIndent(summary, "", " ")
	os.WriteFile(filepath.Join(out, "summary.json"), b, 0o644)
}

func missingByReason(ms []workforce.MissingFact) map[string]int {
	out := map[string]int{}
	for _, m := range ms {
		out[m.Reason]++
	}
	return out
}
