// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package returnsout

// Regression for PG-L10: monthly PT generation answered 500 on real data.
// Every data case below ends in a result with named findings, never an error.

import (
	"context"
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/render"
	"interim-registers/workforce"
)

type ptBlockingRend struct{}

func (ptBlockingRend) Render(context.Context, workforce.RenderRequest) (*workforce.RenderResult, error) {
	return nil, &render.BlockedError{Blockers: []render.Blocker{{Code: "LAYOUT_AMOUNT_WIDTH", Field: "c05", Message: "This exact value cannot be printed on one line in its column"}}}
}

func ptEmps() []workforce.Employee {
	return []workforce.Employee{{Code: "E1", Name: "Asha", Gender: "F", LocationID: loc.ID}, {Code: "E2", Name: "Bala", Gender: "M", LocationID: loc.ID}}
}

func ptRec(code, period, gross, pt string) workforce.MonthRecord {
	m := month(code, period, gross, "", gross, "31")
	if pt != "" {
		m.Deductions["pt"] = pt
	}
	return m
}

func ptFind(res *workforce.ReturnOutputResult, check, text string) bool {
	for _, f := range res.Findings {
		if f.Check == check && strings.Contains(f.Message, text) {
			return true
		}
	}
	return false
}

func TestPTRendererBlockIsAFindingNotAnError(t *testing.T) {
	g := New(compliance.MustNew(), ptBlockingRend{}, Config{TemplatesDir: "../../formats/returns_karma_v0.9"})
	// a mix of slabs, with PT deducted on some rows and blank on others
	req := request("pt_karnataka", "2026-08", ptEmps(), []workforce.MonthRecord{ptRec("E1", "2026-08", "30000.00", "200"), ptRec("E2", "2026-08", "24432.199999999997", "")})
	res, err := g.Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("renderer block surfaced as an error: %v", err)
	}
	if !ptFind(res, "RET_PT_STATEMENT_BLOCKED", "LAYOUT_AMOUNT_WIDTH") {
		t.Fatalf("no named finding: %+v", res.Findings)
	}
	if len(res.Files) != 1 || !strings.HasSuffix(res.Files[0].Name, "_slabwise.xlsx") {
		t.Fatalf("the slab-wise statement must still be produced: %+v", res.Files)
	}
}

func TestPTDataEdgeCasesGiveFindings(t *testing.T) {
	g, _ := gen(t)
	cases := []struct {
		name, rule, period string
		emps               func() []workforce.Employee
		recs               []workforce.MonthRecord
		check, text        string
		files              bool
	}{
		{"no slab in force for the month", "pt_karnataka", "2015-04", ptEmps, []workforce.MonthRecord{ptRec("E1", "2015-04", "30000", "")}, "RET_PT_PARAMS", "No sourced Karnataka", false},
		{"location without PT registration", "pt_karnataka", "2026-08", ptEmps, []workforce.MonthRecord{ptRec("E1", "2026-08", "30000", "200")}, "RET_PT_MISSING", "no PT registration", true},
		{"missing gender on a gendered slab", "pt_maharashtra", "2026-08", func() []workforce.Employee { e := ptEmps(); e[0].Gender = ""; return e },
			[]workforce.MonthRecord{ptRec("E1", "2026-08", "30000", "")}, "RET_PT_MEMBER_WITHHELD", "depends on gender", false},
		{"salary with no slab match", "pt_karnataka", "2026-08", ptEmps, []workforce.MonthRecord{ptRec("E1", "2026-08", "-500.00", "")}, "RET_PT_MEMBER_WITHHELD", "no Karnataka slab in force covers", false},
		{"unknown employee", "pt_karnataka", "2026-08", ptEmps, []workforce.MonthRecord{ptRec("X9", "2026-08", "30000", "")}, "RET_PT_MEMBER_WITHHELD", "not in the Employees list", false},
		{"gross not a number", "pt_karnataka", "2026-08", ptEmps, []workforce.MonthRecord{ptRec("E1", "2026-08", "30,000", "")}, "RET_PT_MEMBER_WITHHELD", "plain decimal", false},
		{"no records at the location", "pt_karnataka", "2026-08", ptEmps, nil, "RET_NO_RECORDS", "no month records", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := g.Generate(context.Background(), request(tc.rule, tc.period, tc.emps(), tc.recs))
			if err != nil {
				t.Fatalf("error instead of a finding: %v", err)
			}
			if !ptFind(res, tc.check, tc.text) {
				t.Fatalf("want %s %q, got %+v", tc.check, tc.text, res.Findings)
			}
			if tc.files != (len(res.Files) > 0) {
				t.Fatalf("files %d", len(res.Files))
			}
		})
	}
}

func TestPTGenderSpellings(t *testing.T) {
	e := ptEmps()
	e[0].Gender, e[1].Gender = "Female", "male"
	res := run1(t, request("pt_maharashtra", "2026-08", e, []workforce.MonthRecord{ptRec("E1", "2026-08", "30000", ""), ptRec("E2", "2026-08", "9000", "")}))
	if res.Totals["members_computed"] != "2" {
		t.Fatalf("spelled-out genders not read: %v %+v", res.Totals, res.Findings)
	}
}
