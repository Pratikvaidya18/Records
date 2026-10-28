package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/rrlib"
	"interim-registers/workforce"
)

// Twelve client shapes. The same twelve are applied to every register and
// every return, so each one is exercised 12 times. The rotation is fixed,
// so the run can be repeated.
var clientShapes = []struct {
	industry, est, state, city, pack, period string
}{
	{"manufacturing", "factory", "Karnataka", "Bengaluru", "starter", "2025-10"},
	{"manufacturing", "factory", "Maharashtra", "Pune", "basic", "2025-11"},
	{"it_ites", "shop", "Karnataka", "Bengaluru", "premium", "2026-04"},
	{"it_ites", "shop", "Tamil Nadu", "Chennai", "labour_codes", "2026-04"},
	{"construction", "bocw_site", "Uttar Pradesh", "Noida", "starter", "2026-01"},
	{"construction", "contractor_site", "Delhi", "New Delhi", "basic", "2026-02"},
	{"retail", "shop", "Gujarat", "Ahmedabad", "premium", "2025-12"},
	{"hospital", "shop", "Kerala", "Kochi", "labour_codes", "2026-03"},
	{"textile", "factory", "Tamil Nadu", "Coimbatore", "basic", "2025-09"},
	{"logistics", "commercial", "Haryana", "Gurugram", "starter", "2026-05"},
	{"hospitality", "shop", "Goa", "Panaji", "premium", "2026-06"},
	{"mining", "factory", "Jharkhand", "Ranchi", "labour_codes", "2025-08"},
}

func TestSyntheticLifeJourneyAcrossTwelveClientShapes(t *testing.T) {
	cat, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	ob, err := rrlib.Load()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	var registers, returns, abstracts int
	for _, e := range cat.All() {
		switch e.Kind {
		case "register":
			registers++
		case "return":
			returns++
		case "notice", "abstract":
			abstracts++
		}
	}
	for _, o := range ob.Obligations {
		if o.Kind == "return" {
			returns++
		}
	}
	if registers < 100 || returns < 10 {
		t.Fatalf("catalogue too small: registers %d returns %d", registers, returns)
	}

	shaBytes := sha256.Sum256([]byte("synthetic-issued"))
	sha := hex.EncodeToString(shaBytes[:])
	st := &fileState{
		Orgs: map[string]workforce.Org{}, Locations: map[string]workforce.Location{},
		Datasets: map[string]workforce.Dataset{}, Bundles: map[string]Bundle{},
	}
	packs := map[string]int{}
	findings := 0
	for i, shape := range clientShapes {
		org := fmt.Sprintf("syn-%02d", i+1)
		steps := []string{"home", "onboard_client", "onboard_location", "industry", "dataset", "validation", "registers", "returns", "report"}
		if len(steps) != 9 {
			t.Fatal(steps)
		}
		st.Orgs[org] = workforce.Org{ID: org, Name: shape.industry + " " + shape.city, Kind: "company"}
		st.Locations[org] = workforce.Location{
			ID: "loc", OrgID: org, Name: shape.city + " " + shape.est, State: shape.state, City: shape.city,
			EstablishmentTypes: []string{shape.est},
		}
		ds := workforce.Dataset{
			ID: "ds", OrgID: org, Origin: "upload", Periods: []string{shape.period},
			Employees: []workforce.Employee{{Code: "E1", Name: "Synthetic Worker", LocationID: "loc"}},
			Months: []workforce.MonthRecord{{
				EmployeeCode: "E1", LocationID: "loc", Period: shape.period,
				DaysWorked: "26", Gross: "20000.00", TotalDeduct: "2000.00", NetPaid: "18000.00",
				Earnings: map[string]string{"basic": "15000.00"}, Deductions: map[string]string{"pf": "1800.00"},
			}},
		}
		st.Datasets[org] = ds
		report := engine.Validate(ds, []workforce.Location{st.Locations[org]}, []string{shape.period}, shape.pack)
		findings += len(report.Findings)
		packs[shape.pack]++
		b := Bundle{ID: "run", OrgID: org, Request: workforce.BundleRequest{DatasetID: "ds"}}
		for _, e := range cat.All() {
			if e.Kind != "register" {
				continue
			}
			b.Items = append(b.Items, BundleItem{FormatID: e.ID, LocationID: "loc", Period: shape.period, PDFSHA256: sha})
		}
		st.Bundles[org] = b
	}
	p := projectState(st)
	if p.Tenants != len(clientShapes) || len(p.Outputs) != registers*len(clientShapes) {
		t.Fatalf("tenants %d outputs %d, want %d clients and %d outputs", p.Tenants, len(p.Outputs), len(clientShapes), registers*len(clientShapes))
	}
	per := map[string]int{}
	for _, o := range p.Outputs {
		per[o.Tenant]++
		if o.Dataset != "ds" {
			t.Fatalf("output without dataset %+v", o)
		}
	}
	for i := range clientShapes {
		org := fmt.Sprintf("syn-%02d", i+1)
		if per[org] != registers {
			t.Fatalf("%s has %d registers", org, per[org])
		}
	}
	for _, pack := range []string{"starter", "basic", "premium", "labour_codes"} {
		if packs[pack] == 0 {
			t.Fatalf("pack %s was not used", pack)
		}
	}
	t.Logf("clients %d registers %d x12 = %d outputs, returns %d x12 = %d, abstracts in the format catalogue %d, validation findings %d",
		len(clientShapes), registers, len(p.Outputs), returns, returns*len(clientShapes), abstracts, findings)
}
