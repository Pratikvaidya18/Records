// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"sort"
	"sync"

	"interim-registers/workforce"
)

// Synthetic test datasets for the builder and the sandbox (GOV01, GOV03).
// They are built in memory from the same deterministic demo construction as
// the demo company (sample.go) and never touch a tenant's data: fixtures
// never become live inputs.

type govDemoData struct {
	ds   workforce.Dataset
	locs []workforce.Location
	org  workforce.Org
	hash string
}

var (
	govDemoOnce sync.Once
	govDemo     govDemoData
)

const govDemoOrgID = "org_73796e746865746963000001"

func govDemoSet() govDemoData {
	govDemoOnce.Do(func() {
		ids := map[string]string{}
		var locs []workforce.Location
		for i, l := range demoLocations {
			l.ID = fmt.Sprintf("loc_73796e7468657469630000%02x", i+1)
			l.OrgID = govDemoOrgID
			l.EstablishmentTypes = append([]string(nil), l.EstablishmentTypes...)
			ids[l.Name] = l.ID
			locs = append(locs, l)
		}
		b := buildDemoDataset(ids)
		b.ds.ID, b.ds.OrgID = "ds_73796e746865746963000001", govDemoOrgID
		govDemo = govDemoData{ds: b.ds, locs: locs, hash: b.ds.SourceHash,
			org: workforce.Org{ID: govDemoOrgID, Name: demoOrgName, Kind: "company"}}
		if govDemo.hash == "" {
			govDemo.hash = govHashJSON(b.ds)
		}
	})
	return govDemo
}

// govTestDatasets are the named slices a test case may use.
var govTestDatasets = []struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}{
	{"demo", "Synthetic demo company", "Every demo employee at the chosen location and wage month (positive case)."},
	{"demo_one", "One employee", "Only the first demo employee at the location (boundary: a single row)."},
	{"empty", "No employees", "The location with no employees for the month (boundary: an empty register)."},
}

func govValidTestDataset(id string) bool {
	for _, d := range govTestDatasets {
		if d.ID == id {
			return true
		}
	}
	return false
}

func (d govDemoData) location(name string) (workforce.Location, bool) {
	for _, l := range d.locs {
		if l.Name == name {
			return l, true
		}
	}
	return workforce.Location{}, false
}

// request builds the render request of one test case for entry.
func (d govDemoData) request(entry workforce.FormatEntry, t GovLayoutTest) (workforce.RenderRequest, error) {
	loc, ok := d.location(t.Location)
	if !ok {
		return workforce.RenderRequest{}, fmt.Errorf("unknown test location %q", t.Location)
	}
	if !validPeriod(t.Period) {
		return workforce.RenderRequest{}, fmt.Errorf("test period must be YYYY-MM")
	}
	var months, history []workforce.MonthRecord
	codes := map[string]bool{}
	if t.Dataset != "empty" {
		var all []workforce.MonthRecord
		for _, m := range d.ds.Months {
			if m.LocationID == loc.ID && m.Period == t.Period {
				all = append(all, m)
			}
		}
		sort.SliceStable(all, func(i, j int) bool { return all[i].EmployeeCode < all[j].EmployeeCode })
		if t.Dataset == "demo_one" && len(all) > 1 {
			all = all[:1]
		}
		for _, m := range all {
			months = append(months, m)
			codes[m.EmployeeCode] = true
		}
		for _, m := range d.ds.Months {
			if m.LocationID == loc.ID && m.Period != t.Period && codes[m.EmployeeCode] {
				history = append(history, m)
			}
		}
	}
	var emps []workforce.Employee
	for _, e := range d.ds.Employees {
		if codes[e.Code] {
			emps = append(emps, e)
		}
	}
	return workforce.RenderRequest{Entry: entry, Org: d.org, Location: loc, Period: t.Period, Employees: emps, Months: months, History: history,
		Watermark: true, Status: "Draft builder preview · synthetic test data · not for filing"}, nil
}

// testDatasetsView lists the locations and periods available to tests.
func (d govDemoData) view() map[string]any {
	type locView struct {
		Name      string   `json:"name"`
		State     string   `json:"state"`
		EstTypes  []string `json:"establishment_types"`
		Periods   []string `json:"periods"`
		Employees int      `json:"employees"`
	}
	var locs []locView
	for _, l := range d.locs {
		periods := map[string]bool{}
		emps := map[string]bool{}
		for _, m := range d.ds.Months {
			if m.LocationID == l.ID {
				periods[m.Period] = true
				emps[m.EmployeeCode] = true
			}
		}
		lv := locView{Name: l.Name, State: l.State, EstTypes: l.EstablishmentTypes, Employees: len(emps)}
		for p := range periods {
			lv.Periods = append(lv.Periods, p)
		}
		sort.Strings(lv.Periods)
		locs = append(locs, lv)
	}
	return map[string]any{"datasets": govTestDatasets, "locations": locs, "hash": d.hash,
		"note": "Synthetic demonstration data only (invented people and numbers). Test fixtures never become live inputs."}
}
