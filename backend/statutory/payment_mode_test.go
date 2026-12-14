// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// EDG-04: Mode of payment printed the stored code ("bank_transfer"). The
// register prints the label ("Bank transfer"); stored values do not change.
func TestEDG04PrintedPaymentModeLabel(t *testing.T) {
	cases := map[string]string{
		"bank_transfer": "Bank transfer", "cheque": "Cheque", "cash": "Cash", "upi": "UPI", "electronic": "Electronic",
		"BANK_TRANSFER": "Bank transfer", " bank_transfer ": "Bank transfer",
		"demand_draft":  "Demand draft", // an unknown code is made readable
		"Bank transfer": "Bank transfer", "NEFT": "NEFT", "By cheque no. 123": "By cheque no. 123", "": "",
	}
	for in, want := range cases {
		if got := printedPaymentMode(in); got != want {
			t.Errorf("printedPaymentMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEDG04RegisterPrintsPaymentModeLabelNotCode(t *testing.T) {
	e := ruleRefEntry("Rule 73(2)", "Form XIII", "Notice for payment of gratuity")
	e.Columns = []workforce.Column{
		{Key: "c01", Label: "Employee code", Binding: "emp.code"},
		{Key: "c02", Label: "Date of payment", Binding: "month.payment_date"},
		{Key: "c03", Label: "Mode of payment", Binding: "month.payment_mode"},
	}
	req := syntheticRequest(e)
	for i := range req.Months {
		req.Months[i].PaymentMode = "bank_transfer"
	}
	req.Months[0].PaymentMode = "cheque"
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	h := flat(string(res.PDF))
	if strings.Contains(h, "bank_transfer") || strings.Contains(h, "cheque<") {
		t.Fatal("the raw payment mode code is printed")
	}
	if !strings.Contains(h, "Bank transfer") || !strings.Contains(h, "Cheque") {
		t.Fatal("the payment mode label is not printed")
	}
	// the dry run (editor tests, expected values) and the workbook agree
	in, err := xlsxRenderer().Inspect(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if got := in.Rows[0][2]; got != "Cheque" {
		t.Errorf("inspected cell = %q, want Cheque", got)
	}
	if got := in.Rows[1][2]; got != "Bank transfer" {
		t.Errorf("inspected cell = %q, want Bank transfer", got)
	}
	r2, err := xlsxRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if x := sheetXML(t, r2.XLSX); strings.Contains(x, "bank_transfer") || !strings.Contains(x, "Bank transfer") {
		t.Error("workbook does not carry the label")
	}
}
