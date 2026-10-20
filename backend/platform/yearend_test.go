// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// yeMonth stores a one-month synthetic dataset for loc.
func yeMonth(t *testing.T, e *testEnv, orgID, loc, period string, at time.Time, rows ...workforce.MonthRecord) string {
	t.Helper()
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: orgID, Name: "Payroll " + period, Origin: "upload", Periods: []string{period}, CreatedAt: at,
		Employees: []workforce.Employee{{Code: "YE1", Name: "Synthetic One", LocationID: loc}, {Code: "YE2", Name: "Synthetic Two", LocationID: loc}}}
	for _, r := range rows {
		r.LocationID, r.Period = loc, period
		ds.Months = append(ds.Months, r)
	}
	if err := e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	return ds.ID
}

func TestYearEndOverviewBuildAndYoY(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("yearend@example.test")
	c.sample()
	_, loc := hScopeFormT(t, c)
	base := time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
	e1 := func(g string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: "YE1", Gross: g, NetPaid: "9000.00", OTHours: "2"}
	}
	e2 := workforce.MonthRecord{EmployeeCode: "YE2", Gross: "15000.50", NetPaid: "14000.00", LeaveDays: map[string]string{"EL": "1"}}
	// FY 2024-25: eleven months, September 2024 missing
	ids := map[string]string{}
	for i, p := range yearEndMonths("fy", 2024) {
		if p == "2024-09" {
			continue
		}
		ids[p] = yeMonth(t, e, c.org, loc, p, base.Add(time.Duration(i)*time.Hour), e1("10000.00"), e2)
	}
	// a newer upload of June 2024 replaces the month (E1 arrears)
	newer := yeMonth(t, e, c.org, loc, "2024-06", base.Add(48*time.Hour), e1("12000.00"), e2)
	// FY 2023-24: three months of one employee
	for i, p := range []string{"2023-04", "2023-05", "2023-06"} {
		yeMonth(t, e, c.org, loc, p, base.Add(time.Duration(-10-i)*time.Hour), workforce.MonthRecord{EmployeeCode: "YE1", Gross: "9000.00", NetPaid: "8000.00"})
	}
	// May 2024 is locked as final from its own dataset
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ids["2024-05"], "period_from": "2024-05", "period_to": "2024-05", "location_ids": []string{loc}})
	if r.Status != 202 {
		t.Fatalf("may bundle %d %s", r.Status, r.Body)
	}
	mayB := r.json(t)["id"].(string)
	c.waitBundle(mayB)
	bExpect(t, c.do("POST", "/bundles/"+mayB+"/lock", map[string]any{"confirm": true, "comment": "Final May 2024"}), 201, "")

	bExpect(t, c.do("GET", "/yearend/overview?basis=xx", nil), 400, "invalid_basis")
	ov := bExpect(t, c.do("GET", "/yearend/overview?basis=fy&year=2024&location_id="+loc, nil), 200, "")["overview"].(map[string]any)
	if ov["label"] != "FY 2024-25" || len(ov["months"].([]any)) != 12 || ov["months"].([]any)[0] != "2024-04" || ov["months"].([]any)[11] != "2025-03" {
		t.Fatalf("months %v %v", ov["label"], ov["months"])
	}
	l := ov["locations"].([]any)[0].(map[string]any)
	if miss := l["missing_months"].([]any); len(miss) != 1 || miss[0] != "2024-09" {
		t.Fatalf("missing months %v", miss)
	}
	if un := l["unlocked_months"].([]any); len(un) != 10 || contains(anyStrings(un), "2024-05") {
		t.Fatalf("unlocked months %v", un)
	}
	for _, m := range l["months"].([]any) {
		mm := m.(map[string]any)
		switch mm["period"] {
		case "2024-05":
			if mm["pack"] != "locked" || mm["source"] != "locked_pack" || mm["dataset_id"] != ids["2024-05"] {
				t.Fatalf("locked month %v", mm)
			}
		case "2024-06":
			if mm["dataset_id"] != newer || mm["source"] != "newest_dataset" {
				t.Fatalf("newer upload not chosen %v", mm)
			}
		}
	}
	// year-on-year against hand-computed totals
	cur, prev := ov["current"].(map[string]any), ov["previous"].(map[string]any)
	// 11 months × (10000.00 + 15000.50) + 2000.00 June arrears = 277005.50
	if cur["wages"] != "277005.50" || cur["headcount"].(float64) != 2 || cur["average_headcount"] != "2.0" || cur["ot_hours"] != "22.00" ||
		cur["leave_days"] != "11.0" || cur["months_with_data"].(float64) != 11 || cur["net_paid"] != "253000.00" {
		t.Fatalf("current year %v", cur)
	}
	if prev["wages"] != "27000.00" || prev["headcount"].(float64) != 1 || prev["months_with_data"].(float64) != 3 {
		t.Fatalf("previous year %v", prev)
	}
	ch := ov["changes"].(map[string]any)
	if w := ch["wages"].(map[string]any); w["change"] != "250005.50" || w["percent"] != "925.9" {
		t.Fatalf("wages change %v", w)
	}
	if h := ch["headcount"].(map[string]any); h["change"] != "1.00" || h["percent"] != "100.0" {
		t.Fatalf("headcount change %v", h)
	}

	// the build consolidates the chosen rows of every month into a new dataset
	b := bExpect(t, c.do("POST", "/yearend/builds", map[string]any{"basis": "fy", "year": 2024, "location_ids": []string{loc}}), 201, "")["build"].(map[string]any)
	if b["dataset_id"] == "" || len(b["missing"].([]any)) != 1 || b["missing"].([]any)[0] != loc+"|2024-09" || b["sources"].(map[string]any)[loc+"|2024-06"] != newer {
		t.Fatalf("build %v", b)
	}
	cons, err := e.srv.repo.Dataset(c.org, b["dataset_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if cons.Origin != "consolidated" || len(cons.Months) != 22 || len(cons.Periods) != 11 || len(cons.Employees) != 2 || !strings.Contains(cons.Provenance, "FY 2024-25") {
		t.Fatalf("consolidated dataset: origin %s, %d rows, %d periods, %d employees", cons.Origin, len(cons.Months), len(cons.Periods), len(cons.Employees))
	}
	gross := map[string]string{}
	for _, m := range cons.Months {
		if m.EmployeeCode == "YE1" {
			gross[m.Period] = m.Gross
		}
	}
	if gross["2024-06"] != "12000.00" || gross["2024-05"] != "10000.00" {
		t.Fatalf("consolidated rows %v", gross)
	}
	if b["bundle_id"] == nil && b["bundle_error"] == nil {
		t.Fatalf("build must start the annual registers or say why not: %v", b)
	}
	if bid, _ := b["bundle_id"].(string); bid != "" {
		bb, _ := e.srv.repo.Bundle(c.org, bid)
		if bb.Request.PeriodFrom != "2025-03" || bb.Request.DatasetID != cons.ID || bb.Origin == nil || bb.Origin.Filter != "annual" {
			t.Fatalf("annual bundle request %+v", bb.Request)
		}
	}
	// a second consolidation never reads the first one
	ov2 := bExpect(t, c.do("GET", "/yearend/overview?basis=fy&year=2024&location_id="+loc, nil), 200, "")["overview"].(map[string]any)
	if ov2["current"].(map[string]any)["wages"] != "277005.50" {
		t.Fatalf("consolidated dataset counted twice: %v", ov2["current"])
	}
	if list := c.do("GET", "/yearend/builds", nil).json(t)["items"].([]any); len(list) != 1 {
		t.Fatalf("builds %v", list)
	}
	// calendar-year basis and periods of the forms
	if m := yearEndMonths("cy", 2025); m[0] != "2025-01" || m[11] != "2025-12" {
		t.Fatalf("cy months %v", m)
	}
	if yearEndDefault("fy", time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)) != 2025 || yearEndDefault("fy", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) != 2024 {
		t.Fatal("default financial year")
	}
	// another org cannot read the overview of this location
	other := e.client().mustRegister("yearend.other@example.test")
	if r := other.do("GET", "/yearend/overview?location_id="+loc, nil); r.Status != 404 {
		t.Fatalf("cross-org overview %d", r.Status)
	}
}

func anyStrings(xs []any) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, x.(string))
	}
	return out
}
