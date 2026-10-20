// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"fmt"
	"math/big"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/returnsout"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// crossWageRegisters are the wage registers whose cells the cross check
// reads, per demo state: each binds gross, net paid, PF and ESI.
var crossWageRegisters = map[string]string{
	"Karnataka":   "se-karnataka-form-t-part-ii-register-of-wages",
	"Maharashtra": "factories-maharashtra-form-ii-wage-register",
	"Tamil Nadu":  "clra-tamil-nadu-form-xxvii-register-of-wages",
	"Haryana":     "se-haryana-form-x-register-of-wages",
}

func crossDec(t *testing.T, s string) *big.Rat {
	t.Helper()
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	v, ok, err := compliance.ParseDec(s)
	if err != nil || !ok {
		return nil
	}
	return v
}

// TestCrossPathWageFiguresAgree runs the synthetic demo dataset through
// validation, the wage register cells, the ECR and ESIC uploads and the
// advisory restructuring analysis, and requires the same employee-level
// gross, net, PF wages and ESI figures from each path.
func TestCrossPathWageFiguresAgree(t *testing.T) {
	locIDs := map[string]string{}
	var locs []workforce.Location
	for i, l := range demoLocations {
		l.ID = fmt.Sprintf("loc_cross_%02d", i)
		locIDs[l.Name] = l.ID
		locs = append(locs, l)
	}
	ds := buildDemoDataset(locIDs).ds
	eng := compliance.MustNew()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	formats, _ := filepath.Abs("../../formats/source")
	rend := statutory.New(statutory.Config{FormatsDir: formats, SkipXLSX: true})
	gen := returnsout.New(eng, nil, returnsout.Config{})
	org := workforce.Org{ID: "org_cross", Name: "Cross check (synthetic)"}
	ctx := context.Background()
	checked := 0
	for _, period := range []string{"2025-10", "2025-12", "2026-08"} {
		rep := eng.Validate(filterDataset(ds, locs, []string{period}), locs, []string{period}, workforce.TierPlatinum)
		valPF, valESI := map[string]bool{}, map[string]bool{}
		for _, f := range rep.Findings {
			switch f.Check {
			case "BASIC_PF_AMOUNT":
				valPF[f.LocationID+"|"+f.Employee] = true
			case "BASIC_ESI_AMOUNT":
				valESI[f.LocationID+"|"+f.Employee] = true
			case "BASIC_ESI_ELIGIBILITY":
				// a zero or missing deduction within the ceiling is the
				// validator's form of the ESIC payroll difference
				if f.Observed == "0.00" || f.Observed == "(blank)" {
					valESI[f.LocationID+"|"+f.Employee] = true
				}
			}
		}
		adv := map[string]workforce.RestructureLine{}
		for _, l := range eng.Restructure(filterDataset(ds, locs, []string{period}), period).Employees {
			adv[l.Employee] = l
		}
		for _, loc := range locs {
			var recs []workforce.MonthRecord
			for _, m := range ds.Months {
				if m.LocationID == loc.ID && m.Period == period {
					recs = append(recs, m)
				}
			}
			if len(recs) == 0 {
				continue
			}
			sub := workforce.Dataset{Employees: ds.Employees}
			for _, m := range ds.Months {
				if m.LocationID == loc.ID {
					sub.Months = append(sub.Months, m)
				}
			}
			ret := func(rule string) *workforce.ReturnOutputResult {
				res, err := gen.Generate(ctx, workforce.ReturnOutputRequest{RuleKey: rule, Org: org, Location: loc, Dataset: sub,
					Return:     workforce.ReturnDue{ID: rule + loc.ID + period, LocationID: loc.ID, State: loc.State, Period: period},
					PreparedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)})
				if err != nil {
					t.Fatalf("%s %s %s: %v", rule, loc.Name, period, err)
				}
				return res
			}
			ecr, esic := ret("pf_ecr"), ret("esi")
			ecrLine, esicLine := map[string]workforce.ReturnMemberLine{}, map[string]workforce.ReturnMemberLine{}
			for _, l := range ecr.Lines {
				if l.Included {
					ecrLine[l.Employee] = l
				}
			}
			for _, l := range esic.Lines {
				if l.Included {
					esicLine[l.Employee] = l
				}
			}
			retPF, retESI := map[string]bool{}, map[string]bool{}
			for _, f := range ecr.Findings {
				if f.Check == "RET_ECR_PAYROLL_DIFF" {
					retPF[f.Employee] = true
				}
			}
			for _, f := range esic.Findings {
				if f.Check == "RET_ESI_PAYROLL_DIFF" {
					retESI[f.Employee] = true
				}
			}
			// register cells
			cells := map[string]map[string]string{}
			if id, ok := crossWageRegisters[loc.State]; ok {
				entry, ok := lib.Get(id)
				if !ok {
					t.Fatalf("format %s not in the library", id)
				}
				in, err := rend.Inspect(ctx, workforce.RenderRequest{Entry: entry, Org: org, Location: loc, Period: period, Employees: ds.Employees, Months: recs})
				if err != nil {
					t.Fatalf("inspect %s: %v", id, err)
				}
				codeCol := -1
				for j, c := range in.Columns {
					if c.Binding == "emp.code" {
						codeCol = j
					}
				}
				for i, row := range in.Rows {
					code := ""
					if codeCol >= 0 {
						code = row[codeCol]
					} else if i < len(in.RowRefs) {
						code = in.RowRefs[i]
					}
					cells[code] = map[string]string{}
					for j, c := range in.Columns {
						if j < len(row) && c.Binding != "" {
							cells[code][c.Binding] = row[j]
						}
					}
				}
			}
			for _, m := range recs {
				who := fmt.Sprintf("%s %s %s", period, loc.Name, m.EmployeeCode)
				gross := crossDec(t, m.Gross)
				net := crossDec(t, m.NetPaid)
				if gross == nil || net == nil {
					t.Errorf("%s: demo record without gross or net", who)
					continue
				}
				checked++
				// (b) register cells
				if c, ok := cells[m.EmployeeCode]; ok {
					if v := crossDec(t, c["month.gross"]); v == nil || v.Cmp(gross) != 0 {
						t.Errorf("%s: register gross %q, record %s", who, c["month.gross"], m.Gross)
					}
					if v := crossDec(t, c["month.net_paid"]); v == nil || v.Cmp(net) != 0 {
						t.Errorf("%s: register net %q, record %s", who, c["month.net_paid"], m.NetPaid)
					}
					for _, k := range []string{"pf", "esi"} {
						if v, want := crossDec(t, c["deduct."+k]), crossDec(t, m.Deductions[k]); want != nil && (v == nil || v.Cmp(want) != 0) {
							t.Errorf("%s: register %s %q, record %s", who, k, c["deduct."+k], m.Deductions[k])
						}
					}
				} else if len(cells) > 0 {
					t.Errorf("%s: no wage register row", who)
				}
				// (c) ECR and ESIC
				if l, ok := ecrLine[m.EmployeeCode]; ok {
					if v := crossDec(t, l.Values["gross_wages"]); v.Cmp(compliance.RoundHalfUp(gross, 0)) != 0 {
						t.Errorf("%s: ECR gross %s, record %s", who, l.Values["gross_wages"], m.Gross)
					}
					// (d) advisory PF base is the ECR EPF wage
					if a, ok := adv[m.EmployeeCode]; ok && a.PFBaseNow != "" {
						if v := crossDec(t, a.PFBaseNow); v == nil || v.Cmp(crossDec(t, l.Values["epf_wages"])) != 0 {
							t.Errorf("%s: advisory PF base %s, ECR EPF wages %s", who, a.PFBaseNow, l.Values["epf_wages"])
						}
					}
				}
				if l, ok := esicLine[m.EmployeeCode]; ok {
					if v := crossDec(t, l.Values["total_monthly_wages"]); v.Cmp(gross) != 0 {
						t.Errorf("%s: ESIC wages %s, record %s", who, l.Values["total_monthly_wages"], m.Gross)
					}
				}
				// (a) validation agrees with the return files on PF and ESI amounts
				key := loc.ID + "|" + m.EmployeeCode
				if _, inECR := ecrLine[m.EmployeeCode]; inECR && valPF[key] != retPF[m.EmployeeCode] {
					t.Errorf("%s: validation PF amount finding %v, ECR payroll difference %v (PF %s, basic %s, DA %s)", who, valPF[key], retPF[m.EmployeeCode], m.Deductions["pf"], m.Earnings["basic"], m.Earnings["da"])
				}
				if _, inESIC := esicLine[m.EmployeeCode]; inESIC && valESI[key] != retESI[m.EmployeeCode] {
					t.Errorf("%s: validation ESI amount finding %v, ESIC payroll difference %v", who, valESI[key], retESI[m.EmployeeCode])
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no records checked")
	}
	t.Logf("%d employee-months compared", checked)
}
