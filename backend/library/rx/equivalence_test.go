// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx_test

import (
	"context"
	"testing"

	"interim-registers/library/rx"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// rowEnv resolves operands from what the statutory renderer itself printed
// for the plain binding, so both sides see identical facts.
type rowEnv struct {
	facts map[string]string
	att   []string
	days  int
}

func (e rowEnv) Fact(k string) (string, bool) { v, ok := e.facts[k]; return v, ok }
func (e rowEnv) CountAttendance(code string) (int, bool) {
	if len(e.att) == 0 {
		return 0, false
	}
	n := 0
	for d := 1; d <= e.days && d <= len(e.att); d++ {
		if workforce.AttendanceMatches(e.att[d-1], code) {
			n++
		}
	}
	return n, true
}

// TestOpEquivalence proves today's op.sum / op.diff / op.product / op.count
// bindings give identical cells when written as RX (via FromOp), using the
// real statutory renderer as the reference.
func TestOpEquivalence(t *testing.T) {
	ops := []string{
		"op.sum:earn.basic,earn.da",
		"op.sum:earn.basic,earn.da,earn.hra",
		"op.sum:earn.basic,earn.da,earn.hra,deduct.pf,deduct.esi,month.days_worked",
		"op.diff:calc.total_earnings,calc.total_deductions",
		"op.diff:earn.basic,deduct.pf",
		"op.diff:deduct.pf,earn.basic",
		"op.product:earn.hra,month.days_worked",
		"op.product:earn.da,month.days_worked",
		"op.product:earn.basic,deduct.esi",
		"op.count:att=P", "op.count:att=A", "op.count:att=L", "op.count:att=WO", "op.count:att=H", "op.count:att=HD",
	}
	operands := []string{"earn.basic", "earn.da", "earn.hra", "deduct.pf", "deduct.esi", "month.days_worked", "calc.total_earnings", "calc.total_deductions"}
	var cols []workforce.Column
	exprs := map[string]*rx.Expr{}
	for i, b := range ops {
		src, ok := rx.FromOp(b)
		if !ok {
			t.Fatalf("FromOp(%s)", b)
		}
		e, _, err := rx.Compile(src, nil)
		if err != nil {
			t.Fatalf("%s → %s: %v", b, src, err)
		}
		exprs[b] = e
		cols = append(cols, workforce.Column{Key: "o" + itoaT(i), Label: b, Binding: b})
	}
	for i, b := range operands {
		cols = append(cols, workforce.Column{Key: "f" + itoaT(i), Label: b, Binding: b})
	}
	full := make([]string, 30)
	for i := range full {
		full[i] = []string{"P", "P", "A", "WO", "P", "L", "H", "HD"}[i%8]
	}
	scenarios := []struct {
		name string
		m    workforce.MonthRecord
	}{
		{"scales", workforce.MonthRecord{Attendance: full, DaysWorked: "26", Earnings: map[string]string{"basic": "10000.00", "da": "2500.5", "hra": "1234.567"}, Deductions: map[string]string{"pf": "1200", "esi": "93.75"}}},
		{"blanks", workforce.MonthRecord{DaysWorked: "", Earnings: map[string]string{"basic": "8000"}, Deductions: map[string]string{}}},
		{"negative and zero", workforce.MonthRecord{Attendance: full[:10], DaysWorked: "0", Earnings: map[string]string{"basic": "0.00", "da": "-150.25", "hra": "0"}, Deductions: map[string]string{"pf": "960.00", "esi": "0.75"}}},
		{"not numeric", workforce.MonthRecord{Attendance: []string{}, DaysWorked: "twenty", Earnings: map[string]string{"basic": "12,000", "da": "1500", "hra": "x"}, Deductions: map[string]string{"pf": "1800", "esi": ""}}},
		{"large", workforce.MonthRecord{Attendance: full, DaysWorked: "31", Earnings: map[string]string{"basic": "987654321.99", "da": "0.01", "hra": "123456789.123456"}, Deductions: map[string]string{"pf": "1", "esi": "0.001"}}},
	}
	checked := 0
	for _, sc := range scenarios {
		m := sc.m
		m.EmployeeCode, m.LocationID, m.Period = "E1", "l1", "2026-09"
		req := workforce.RenderRequest{
			Entry:    workforce.FormatEntry{ID: "rx-eq", Title: "RX equivalence", FormCode: "Form T", State: "Karnataka", Kind: "register", Orientation: "landscape", Columns: cols},
			Period:   "2026-09",
			Location: workforce.Location{ID: "l1", State: "Karnataka"}, Employees: []workforce.Employee{{Code: "E1", Name: "Asha", LocationID: "l1"}},
			Months:   []workforce.MonthRecord{m},
		}
		in, err := statutory.New(statutory.Config{}).Inspect(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", sc.name, err)
		}
		row := in.Rows[0]
		facts := map[string]string{}
		for i, b := range operands {
			facts[b] = row[len(ops)+i]
		}
		env := rowEnv{facts: facts, att: m.Attendance, days: 30}
		for i, b := range ops {
			got, _ := rx.Eval(exprs[b], env, nil)
			if got.String() != row[i] {
				t.Errorf("%s / %s: RX %q, op.* %q (facts %v)", sc.name, b, got.String(), row[i], facts)
			}
			checked++
		}
	}
	if checked != len(ops)*len(scenarios) {
		t.Fatalf("checked %d", checked)
	}
	t.Logf("%d op.* cells identical under RX", checked)
}

func TestFromOpRejects(t *testing.T) {
	for _, b := range []string{"op.sum:earn.basic", "op.div:earn.basic,earn.da", "op.count:att=X", "earn.basic", "op.sum:emp.name,earn.da"} {
		if _, ok := rx.FromOp(b); ok {
			t.Errorf("%s accepted", b)
		}
	}
}

func itoaT(i int) string { return string(rune('a'+i/26)) + string(rune('a'+i%26)) }
