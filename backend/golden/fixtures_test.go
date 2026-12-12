package golden

import (
	"fmt"
	"time"

	"interim-registers/workforce"
)

// Fixed synthetic fixtures. Nothing here reads the clock, the environment or
// a database; every value is spelled out so the baselines stay stable.

const (
	fixturePeriod     = "2026-09"
	fixturePrevPeriod = "2026-08"
)

var fixturePreparedAt = time.Date(2026, 10, 18, 9, 30, 0, 0, time.UTC)

func fixtureOrg() workforce.Org {
	return workforce.Org{ID: "org-golden", Name: "Golden Fixture Manufacturing Pvt Ltd (SYNTHETIC)"}
}

func fixtureLocations() []workforce.Location {
	return []workforce.Location{
		{ID: "loc-blr", OrgID: "org-golden", Name: "Golden Fixture - Bengaluru Site (SYNTHETIC)", Address: "12 Example Road, Peenya, Bengaluru 560058", State: "Karnataka", City: "Bengaluru",
			PrincipalEmployer: "Golden Fixture Manufacturing Pvt Ltd, 12 Example Road, Bengaluru", Contractor: "Sample Facility Services (SYNTHETIC), 4 Test Lane, Bengaluru", NatureOfWork: "Housekeeping and material handling"},
		{ID: "loc-mum", OrgID: "org-golden", Name: "Golden Fixture - Mumbai Site (SYNTHETIC)", Address: "7 Sample Street, Andheri East, Mumbai 400093", State: "Maharashtra", City: "Mumbai",
			PrincipalEmployer: "Golden Fixture Manufacturing Pvt Ltd, 7 Sample Street, Mumbai", Contractor: "Sample Facility Services (SYNTHETIC), 9 Test Lane, Mumbai", NatureOfWork: "Packing and dispatch"},
	}
}

// fixtureEmployees returns n employees for a location; some carry planted
// gaps (missing UAN, mid-month joiner) so the validations have findings.
func fixtureEmployees(loc workforce.Location, n int) []workforce.Employee {
	first := []string{"Asha", "Bharat", "Chitra", "Dinesh", "Esha", "Farhan", "Gita", "Harish", "Indu", "Jagadish", "Kavya", "Lokesh"}
	var out []workforce.Employee
	for i := 0; i < n; i++ {
		g := "M"
		if i%2 == 1 {
			g = "F"
		}
		code := fmt.Sprintf("%s-%03d", loc.ID[len(loc.ID)-3:], i+1)
		e := workforce.Employee{Code: code, Name: first[i%len(first)] + " Synthetic", FatherOrSpouse: "Parent of " + code, Gender: g, DOJ: "2024-04-01",
			Designation: "Helper / Material handling", UAN: fmt.Sprintf("1009%08d", 10000+i), PFNo: fmt.Sprintf("XX/YYY/0012345/000/%04d", i+1),
			ESINo: fmt.Sprintf("53%08d", 4400+i), LocationID: loc.ID}
		switch i {
		case 3:
			e.UAN = "" // planted: missing UAN
		case 5:
			e.DOJ = "2026-09-15" // joined mid-month
		case 7:
			e.ESINo = "" // planted: missing ESI number
		}
		out = append(out, e)
	}
	return out
}

func fixtureMonth(emp workforce.Employee, i int, period string) workforce.MonthRecord {
	att := make([]string, 30)
	for d := 0; d < 30; d++ {
		switch {
		case (d+3)%7 == 0:
			att[d] = "WO"
		case d == 10 && i%5 == 0:
			att[d] = "L"
		default:
			att[d] = "P"
		}
	}
	if emp.DOJ == "2026-09-15" && period == fixturePeriod {
		for d := 0; d < 14; d++ {
			att[d] = ""
		}
	}
	mr := workforce.MonthRecord{EmployeeCode: emp.Code, LocationID: emp.LocationID, Period: period, RateOfWages: fmt.Sprintf("%d.00", 18000+i*250), RateBasis: "monthly",
		DaysPayable: "26", DaysWorked: "25", Attendance: att, Earnings: map[string]string{"basic": "12000.00", "da": "3000.50"}, Deductions: map[string]string{"pf": "1800.00"},
		Gross: "15000.50", TotalDeduct: "1800.00", NetPaid: "13200.50", PaymentDate: "2026-10-07"}
	if i%4 == 0 {
		mr.OTHours = fmt.Sprintf("%d.5", 2+i%3)
		mr.Earnings["ot_wages"] = fmt.Sprintf("%d.75", 1200+i*10)
	}
	if i == 2 {
		mr.Fines = []workforce.Event{{Date: period + "-12", Amount: "150.00", Particulars: "Late reporting after warning (synthetic)"}}
	}
	return mr
}

func fixtureDataset(locs []workforce.Location, perLoc int) workforce.Dataset {
	ds := workforce.Dataset{ID: "ds-golden", OrgID: "org-golden", Name: "golden fixture", Origin: "sample", Periods: []string{fixturePrevPeriod, fixturePeriod},
		CreatedAt: fixturePreparedAt}
	for _, l := range locs {
		for i, e := range fixtureEmployees(l, perLoc) {
			ds.Employees = append(ds.Employees, e)
			for _, p := range ds.Periods {
				ds.Months = append(ds.Months, fixtureMonth(e, i, p))
			}
		}
	}
	return ds
}

// fixtureRequest builds the render request for one location of the dataset.
func fixtureRequest(entry workforce.FormatEntry, loc workforce.Location, ds workforce.Dataset) workforce.RenderRequest {
	req := workforce.RenderRequest{Entry: entry, Org: fixtureOrg(), Location: loc, Period: fixturePeriod, Watermark: true,
		Status: "Prepared from client data · not legally certified", PreparedAt: fixturePreparedAt}
	for _, e := range ds.Employees {
		if e.LocationID == loc.ID {
			req.Employees = append(req.Employees, e)
		}
	}
	for _, m := range ds.Months {
		if m.LocationID == loc.ID && m.Period == fixturePeriod {
			req.Months = append(req.Months, m)
		}
	}
	return req
}
