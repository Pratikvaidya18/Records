// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package svctest holds synthetic fixtures for the service tests: a small
// wage register for one Karnataka location in 2026-08 and the ECR, ESIC and
// PT documents that go with it, with planted differences. All names and
// numbers are invented.
package svctest

import (
	"fmt"
	"strings"

	"interim-registers/workforce"
)

// Period of the fixtures.
const Period = "2026-08"

// Location is the fixtures' only location.
func Location() workforce.Location {
	return workforce.Location{ID: "loc_svc_ka", Name: "Synthetic Bengaluru office", State: "Karnataka", City: "Bengaluru", PIN: "560001",
		EstablishmentTypes: []string{"shop"}, Registrations: map[string]string{"pf_code": "SYN-PF-1", "esi_code": "SYN-ESI-1", "se": "SYN-SE-1"}, Headcount: 4}
}

type emp struct {
	code, name, uan, esi, gender, skill string
	basic, hra                          int
	days, present                       int
	pf, esiDed, pt                      string
}

// The planted differences:
//   - E003's PF deduction (1500) differs from 12% of basic (1440);
//   - E004 has PF deducted but is left out of the ECR;
//   - the ECR carries an unknown UAN (a ghost member);
//   - E002's ESIC wages differ from the wage register's gross;
//   - E002's PT statement amount differs from the deduction;
//   - E001 is on the attendance but E005 (paid) is not.
var emps = []emp{
	{"E001", "Synthetic Asha", "100900000001", "9900000001", "F", "skilled", 15000, 3000, 31, 26, "1800.00", "135.00", "200.00"},
	{"E002", "Synthetic Bala", "100900000002", "9900000002", "M", "semi_skilled", 12000, 2000, 31, 26, "1440.00", "105.00", "200.00"},
	{"E003", "Synthetic Chitra", "100900000003", "9900000003", "F", "skilled", 12000, 2000, 31, 26, "1500.00", "105.00", "200.00"},
	{"E004", "Synthetic Dev", "100900000004", "9900000004", "M", "unskilled", 11000, 1000, 31, 26, "1320.00", "90.00", "0.00"},
	{"E005", "Synthetic Esha", "100900000005", "9900000005", "F", "unskilled", 11000, 1000, 31, 26, "1320.00", "90.00", "0.00"},
}

// Dataset is the wage register.
func Dataset() workforce.Dataset {
	ds := workforce.Dataset{ID: "ds_svc_fixture", Name: "Service fixture (synthetic)", Origin: "sample", Periods: []string{Period}}
	loc := Location().ID
	for _, e := range emps {
		ds.Employees = append(ds.Employees, workforce.Employee{Code: e.code, Name: e.name, FatherOrSpouse: "Synthetic Parent", Gender: e.gender,
			DOB: "1990-01-01", DOJ: "2020-01-01", Designation: "Associate", SkillCategory: e.skill, UAN: e.uan, ESINo: e.esi, LocationID: loc})
		gross := e.basic + e.hra
		ded := map[string]string{"pf": e.pf, "esi": e.esiDed, "pt": e.pt}
		total := 0.0
		for _, v := range ded {
			var f float64
			fmt.Sscanf(v, "%f", &f)
			total += f
		}
		ds.Months = append(ds.Months, workforce.MonthRecord{EmployeeCode: e.code, LocationID: loc, Period: Period,
			DaysPayable: fmt.Sprint(e.days), DaysWorked: fmt.Sprint(e.present), RateOfWages: fmt.Sprintf("%d.00", e.basic), RateBasis: "monthly",
			Earnings:   map[string]string{"basic": fmt.Sprintf("%d.00", e.basic), "hra": fmt.Sprintf("%d.00", e.hra)},
			Deductions: ded, Gross: fmt.Sprintf("%d.00", gross), TotalDeduct: fmt.Sprintf("%.2f", total), NetPaid: fmt.Sprintf("%.2f", float64(gross)-total)})
	}
	return ds
}

// ECR is the EPFO ECR 2.0 file: E001–E003 and a ghost UAN; E004 and E005 left out.
func ECR() []byte {
	line := func(uan, name string, gross, epf, ee, ncp int) string {
		eps := epf
		if eps > 15000 {
			eps = 15000
		}
		epsC := (eps*833 + 5000) / 10000
		return strings.Join([]string{uan, strings.ToUpper(name), fmt.Sprint(gross), fmt.Sprint(epf), fmt.Sprint(eps), fmt.Sprint(epf),
			fmt.Sprint(ee), fmt.Sprint(epsC), fmt.Sprint(ee - epsC), fmt.Sprint(ncp), "0"}, "#~#")
	}
	return []byte(strings.Join([]string{
		line("100900000001", "Synthetic Asha", 18000, 15000, 1800, 0),
		line("100900000002", "Synthetic Bala", 14000, 12000, 1440, 0),
		line("100900000003", "Synthetic Chitra", 14000, 12000, 1440, 0),
		line("100900000099", "Synthetic Ghost", 10000, 10000, 1200, 0),
	}, "\n") + "\n")
}

// ESICCSV is the ESIC contribution file: E002's wages differ.
func ESICCSV() []byte {
	rows := []string{"IP Number (10 Digits),IP Name( Only alphabets and space ),No of Days for which wages paid/payable during the month,Total Monthly Wages,Reason Code for Zero workings days(numeric only; provide 0 for all other reasons- Click on the link for reference),Last Working Day( Format DD/MM/YYYY  or DD-MM-YYYY)",
		"9900000002,Synthetic Bala,31,13000,0,",
		"9900000003,Synthetic Chitra,31,14000,0,",
		"9900000004,Synthetic Dev,31,12000,0,",
		"9900000005,Synthetic Esha,31,12000,0,"}
	return []byte(strings.Join(rows, "\n") + "\n")
}

// PTStatement amounts per employee (E002 differs).
func PTStatement() map[string]string {
	return map[string]string{"E001": "200.00", "E002": "150.00", "E003": "200.00"}
}

// AttendanceDays is the muster: E005 is missing.
func AttendanceDays() map[string]float64 {
	return map[string]float64{"E001": 26, "E002": 26, "E003": 26, "E004": 26}
}
