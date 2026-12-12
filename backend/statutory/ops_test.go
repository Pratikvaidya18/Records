// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"testing"

	"interim-registers/workforce"
)

func TestSafeOperationsAndInspect(t *testing.T) {
	if v, ok := mulDecimals("12.5", "-2.04"); !ok || v != "-25.500" {
		t.Fatalf("mul: %s", v)
	}
	entry := workforce.FormatEntry{ID: "t-ops", Title: "Ops", FormCode: "Form T", State: "Karnataka", Kind: "register", Orientation: "landscape",
		Columns: []workforce.Column{{Key: "a", Label: "Name", Binding: "emp.name"}, {Key: "b", Label: "Basic + DA", Binding: "op.sum:earn.basic,earn.da"},
			{Key: "c", Label: "Net", Binding: "op.diff:calc.total_earnings,calc.total_deductions"}, {Key: "d", Label: "Present", Binding: "op.count:att=P"},
			{Key: "e", Label: "Missing HRA x2", Binding: "op.product:earn.hra,month.days_worked"}}}
	att := make([]string, 30)
	for i := range att {
		att[i] = "P"
	}
	att[3] = "A"
	req := workforce.RenderRequest{Entry: entry, Period: "2026-09", Location: workforce.Location{ID: "l1", State: "Karnataka"},
		Employees: []workforce.Employee{{Code: "E1", Name: "Asha", LocationID: "l1"}},
		Months: []workforce.MonthRecord{{EmployeeCode: "E1", LocationID: "l1", Period: "2026-09", Attendance: att, DaysWorked: "29",
			Earnings: map[string]string{"basic": "10000.00", "da": "2500.50"}, Deductions: map[string]string{"pf": "1500.00"}}}}
	in, err := New(Config{}).Inspect(WithPageSetup(context.Background(), PageSetup{MinSize: "A3", MarginLeft: 15}), req)
	if err != nil {
		t.Fatal(err)
	}
	row := in.Rows[0]
	if row[1] != "12500.50" || row[2] != "11000.50" || row[3] != "29" || row[4] != "" {
		t.Fatalf("row: %v", row)
	}
	if in.PageSize != "a3_landscape" {
		t.Fatalf("page setup ignored: %s", in.PageSize)
	}
	if len(in.Missing) == 0 {
		t.Fatal("blank operand not reported missing")
	}
	if (PageSetup{MarginTop: 40}).Validate() == nil || (PageSetup{MinSize: "B5"}).Validate() == nil {
		t.Fatal("page setup validation")
	}
}
