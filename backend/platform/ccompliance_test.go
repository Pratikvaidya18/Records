// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/workforce"
)

func ccTestInput() ccInput {
	c := Contract{ID: "ctr_1", WorkOrder: "WO-1", LocationID: "loc_1", HeadcountCap: 3, Licences: map[string]string{"clra_licence": "SYN-CLRA-1"}}
	months := map[string]workforce.MonthRecord{
		"W1": {EmployeeCode: "W1", Period: "2026-09", PaymentDate: "2026-10-05"},
		"W2": {EmployeeCode: "W2", Period: "2026-09", PaymentDate: "2026-10-07"},
	}
	return ccInput{Contract: c, Period: "2026-09", Today: "2026-10-18", LicenceTo: "2027-03-31", Assigned: []string{"W1", "W2"}, Months: months, Settings: ccDefaultSettings("org")}
}

func ccHas(st CCContractStatus, check, sev string) bool {
	for _, i := range st.Issues {
		if i.Check == check && i.Severity == sev {
			return true
		}
	}
	return false
}

func TestCCRAGMainPaths(t *testing.T) {
	if st := ccCheckContract(ccTestInput()); st.RAG != "green" || len(st.Issues) != 0 || st.Deployed != 2 || st.WorkersWithWage != 2 {
		t.Fatalf("clean contract %+v", st)
	}
	in := ccTestInput()
	in.LicenceTo = "2026-11-01" // inside the 30-day warning
	if st := ccCheckContract(in); st.RAG != "amber" || !ccHas(st, "licence_validity", "minor") {
		t.Fatalf("expiring licence %+v", st)
	}
	in = ccTestInput()
	in.Assigned = append(in.Assigned, "W3") // no wage record: one major issue
	if st := ccCheckContract(in); st.RAG != "amber" || !ccHas(st, "wage_data", "major") {
		t.Fatalf("missing wage record %+v", st)
	}
	in = ccTestInput()
	in.Contract.Licences = map[string]string{}
	if st := ccCheckContract(in); st.RAG != "red" || !ccHas(st, "licence", "critical") {
		t.Fatalf("no licence %+v", st)
	}
	// thresholds are settings: one critical issue is amber when red needs two
	in.Settings.RedCritical = 2
	if st := ccCheckContract(in); st.RAG != "green" && st.RAG != "amber" {
		t.Fatalf("threshold from settings ignored %+v", st)
	}
}

func TestCCExpiredLicence(t *testing.T) {
	in := ccTestInput()
	in.LicenceTo = "2026-09-15"
	if st := ccCheckContract(in); st.RAG != "red" || !ccHas(st, "licence_validity", "critical") {
		t.Fatalf("expired licence %+v", st)
	}
}

func TestCCHeadcountAboveLimit(t *testing.T) {
	in := ccTestInput()
	in.Contract.HeadcountCap = 1
	if st := ccCheckContract(in); st.RAG != "red" || !ccHas(st, "headcount", "critical") {
		t.Fatalf("headcount over the limit %+v", st)
	}
}

func TestCCWagesPaidLate(t *testing.T) {
	in := ccTestInput()
	in.Months["W2"] = workforce.MonthRecord{EmployeeCode: "W2", Period: "2026-09", PaymentDate: "2026-10-09"}
	st := ccCheckContract(in)
	if st.RAG != "red" || st.PaidLate != 1 || !ccHas(st, "wages_paid", "critical") {
		t.Fatalf("late wages %+v", st)
	}
	in.Settings.WageDueDay = 10 // due day is a setting
	if st := ccCheckContract(in); st.PaidLate != 0 || st.RAG != "green" {
		t.Fatalf("wage due day from settings ignored %+v", st)
	}
}

// The principal-employer login sees only its own site; the contractor's
// administrator sees every site; company tenants and other contractors'
// tenants see none of it.
func TestCCDashboardPrincipalEmployerScope(t *testing.T) {
	e := seeded(t)
	adm := e.login(ContractorDemoPersonas[0].Email, DemoPassword)
	pe := e.login("pe.demo@records.example", DemoPassword)

	all := adm.do("GET", "/cc/dashboard?period=2026-09", nil)
	if all.Status != 200 {
		t.Fatalf("admin dashboard %d %s", all.Status, all.Body)
	}
	am := all.json(t)
	if n := len(am["contracts"].([]any)); n != 2 || len(am["sites"].([]any)) != 2 {
		t.Fatalf("admin sees %d contracts, sites %v", n, am["sites"])
	}
	for _, x := range am["contracts"].([]any) {
		c := x.(map[string]any)
		if c["rag"] == "" || c["issues"] == nil || c["deployed"].(float64) == 0 {
			t.Fatalf("contract status %v", c)
		}
	}

	pm := pe.do("GET", "/cc/dashboard?period=2026-09", nil).json(t)
	cs := pm["contracts"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["location_name"] != "Chakan client site" || len(pm["sites"].([]any)) != 1 {
		t.Fatalf("principal employer sees %v", pm)
	}
	if r := pe.do("GET", "/cc/dashboard?period=bad", nil); r.Status != 400 {
		t.Fatalf("bad period %d", r.Status)
	}

	// a company tenant has no contractor-compliance capability
	co := e.login(DemoPersonas[0].Email, DemoPassword)
	if r := co.do("GET", "/cc/dashboard", nil); r.Status != 403 {
		t.Fatalf("company admin %d %s", r.Status, r.Body)
	}
	// another contractor tenant sees only its own (none)
	other := e.client()
	if r := other.do("POST", "/auth/register", map[string]any{"name": "Other Contractor", "email": "other.cc@example.com", "password": "correct horse battery",
		"org_name": "Synthetic Other Contractor", "org_kind": "contractor"}); r.Status != 201 {
		t.Fatalf("register contractor %d %s", r.Status, r.Body)
	} else {
		other.csrf = r.json(t)["csrf"].(string)
	}
	om := other.do("GET", "/cc/dashboard?period=2026-09", nil).json(t)
	if len(om["contracts"].([]any)) != 0 {
		t.Fatalf("cross-tenant leak %v", om["contracts"])
	}
}
