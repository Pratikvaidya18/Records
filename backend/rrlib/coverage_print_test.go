// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rrlib

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"interim-registers/library"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// covDemo is a small synthetic demo establishment (invented people and
// numbers) shaped like the demo company's contractor site, with the migrant
// workman facts the ISMW registers read.
func covDemo(e workforce.FormatEntry) workforce.RenderRequest {
	loc := workforce.Location{ID: "loc-demo", Name: "Demo contractor site (synthetic)", Address: "Synthetic address: 3 Demo Park", State: e.State,
		EstablishmentTypes: []string{"contractor_site"}, PrincipalEmployer: "Demo Principal Employer (synthetic)", Contractor: "Demo Contractor (synthetic)",
		NatureOfWork: "Housekeeping", Headcount: 2}
	emps := []workforce.Employee{
		{Code: "D001", Name: "Asha Demo", FatherOrSpouse: "Ravi Demo", Gender: "F", DOB: "1994-03-02", DOJ: "2023-04-01", Designation: "Supervisor",
			LocationID: loc.ID, UAN: "100000000001", PermanentAddress: "Synthetic village, Demo district", HomeState: "Odisha", HomeDistrict: "Demo district",
			RecruitmentDate: "2023-03-20", DisplacementDate: "2023-03-28", DisplacementAllowance: "9000.00", DisplacementPaidDate: "2023-03-28",
			JourneyFrom: "Demo district", JourneyTo: "Demo park", JourneyMode: "Train", JourneyOutwardFare: "650.00", JourneyReturnFare: "650.00",
			JourneyAllowance: "1300.00", JourneyPaidDate: "2023-03-28"},
		{Code: "D002", Name: "Kiran Demo", FatherOrSpouse: "Mohan Demo", Gender: "M", DOB: "1990-07-15", DOJ: "2024-01-10", Designation: "Helper",
			LocationID: loc.ID, UAN: "100000000002"},
	}
	att := make([]string, 31)
	for i := range att {
		att[i] = "P"
	}
	att[6], att[13] = "WO", "WO"
	var months []workforce.MonthRecord
	for _, em := range emps {
		months = append(months, workforce.MonthRecord{EmployeeCode: em.Code, LocationID: loc.ID, Period: "2025-10", RateOfWages: "18000.00", RateBasis: "monthly",
			DaysPayable: "31", DaysWorked: "29", WeeklyOffs: "2", OTHours: "4", Attendance: att,
			Earnings:   map[string]string{"basic": "12000.00", "da": "4000.00", "hra": "2000.00", "ot_wages": "600.00"},
			Deductions: map[string]string{"pf": "1440.00", "esi": "140.00", "pt": "200.00"}, Gross: "18600.00", TotalDeduct: "1780.00", NetPaid: "16820.00",
			PaymentDate: "2025-11-07", PaymentMode: "bank"})
	}
	return workforce.RenderRequest{Entry: e, Org: workforce.Org{ID: "org-demo", Name: "Demo Company (synthetic)"}, Location: loc, Period: "2025-10",
		Employees: emps, Months: months, Watermark: true, Status: "Synthetic demo data · not for filing"}
}

// covShape keys layouts that plan identically: the owner's v3 templates
// repeat the same columns in every state, so one dry run serves them all.
func covShape(e workforce.FormatEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|%d|", e.Orientation, e.Kind, len(e.TitleLines))
	for _, c := range e.Columns {
		fmt.Fprintf(&b, "%s\x00%s\x00%s\x01", c.Label, c.Group, c.Binding)
	}
	for _, h := range e.HeaderFields {
		fmt.Fprintf(&b, "%s\x02", h.Binding)
	}
	return b.String()
}

type covInspected struct {
	reason string // why it cannot print ("" = printable)
	filled bool   // at least one value came from the demo data
}

var (
	covInspectMu sync.Mutex
	covInspect   = map[string]covInspected{}
)

func covRun(e workforce.FormatEntry) covInspected {
	k := covShape(e)
	covInspectMu.Lock()
	defer covInspectMu.Unlock()
	if r, ok := covInspect[k]; ok {
		return r
	}
	var out covInspected
	in, err := statutory.New(statutory.Config{SkipXLSX: true}).Inspect(context.Background(), covDemo(e))
	switch {
	case err != nil:
		out.reason = err.Error()
	case len(in.Blockers) > 0:
		out.reason = in.Blockers[0].Code + ": " + in.Blockers[0].Message
	default:
		for _, row := range in.Rows {
			for i, v := range row {
				if v != "" && i < len(in.Columns) && in.Columns[i].Binding != "" && in.Columns[i].Binding != "calc.serial" {
					out.filled = true
				}
			}
		}
		for _, h := range in.Header {
			out.filled = out.filled || h.Value != ""
		}
	}
	covInspect[k] = out
	return out
}

// covPrintCheck is the PrintCheck used for the committed report.
func covPrintCheck(e workforce.FormatEntry) string { return covRun(e).reason }

// Every layout that coverage newly links (official layouts transcribed for
// coverage, the owner's generic templates, Central forms under a jurisdiction
// rule) and counts as printable plans on the synthetic demo data without a
// blocker and fills at least one value; those that cannot are reported as
// linked_not_printable with the renderer's reason.
func TestCoverageLinkedLayoutsRenderOnDemoData(t *testing.T) {
	cov := covCompute(t)
	cat, _ := library.Load()
	n, shapes := 0, map[string]bool{}
	for _, it := range cov.Items {
		if it.FormatID == "" {
			continue
		}
		newly := it.Status == CovFallback || it.FormatOrigin == library.OwnerTemplateOrigin || it.FormatOrigin == library.ResearchedOrigin
		if !newly {
			continue
		}
		e, _ := cat.Get(it.FormatID)
		r := covRun(e)
		n++
		shapes[covShape(e)] = true
		if it.Status == CovUnbound {
			if !strings.Contains(it.Note, "cannot be printed") && it.BoundColumns > 0 {
				t.Errorf("%s: not printable without a reason", it.Key)
			}
			continue
		}
		if r.reason != "" || !r.filled {
			t.Errorf("%s via %s: reason %q, filled %v", it.Key, it.FormatID, r.reason, r.filled)
		}
	}
	for _, e := range cat.All() {
		if e.Source.Origin == library.ResearchedOrigin {
			if r := covRun(e); r.reason != "" || !r.filled {
				t.Errorf("%s: %+v", e.ID, r)
			}
		}
	}
	if n < 1000 {
		t.Fatalf("only %d newly linked obligations", n)
	}
	t.Logf("%d linked obligations, %d distinct layout shapes inspected", n, len(shapes))
}
