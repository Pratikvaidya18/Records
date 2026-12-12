// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "testing"

// The pre-purchase quote is exactly what checkout charges: per employee ×
// months plus GST, for the billable headcount.
func TestPlanQuoteEqualsCheckoutAmount(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("quote@example.com")
	c.sample()
	body := map[string]any{"plan_id": "premium", "months": 3}
	q := c.do("POST", "/checkout/quote", body)
	if q.Status != 200 {
		t.Fatalf("quote %d %s", q.Status, q.Body)
	}
	quote := q.json(t)["quote"].(map[string]any)
	hc := quote["headcount"].(float64)
	if hc < 2 || quote["unit_price_inr_employee_month"] != "40.00" {
		t.Fatalf("quote %v", quote)
	}
	unit, _ := parseMoney("40.00")
	sub := unit * int64(hc) * 3
	if quote["subtotal"] != fmtMoney(sub) || quote["gst"] != fmtMoney(roundDiv(sub*18, 100)) || quote["amount"] != fmtMoney(sub+roundDiv(sub*18, 100)) {
		t.Fatalf("arithmetic %v", quote)
	}
	r := c.do("POST", "/checkout", body)
	if r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	o := r.json(t)["order"].(map[string]any)
	if o["amount"] != quote["amount"] || o["subtotal"] != quote["subtotal"] || o["headcount"].(float64) != hc {
		t.Fatalf("order %v differs from quote %v", o, quote)
	}
	// a higher declared headcount is quoted and charged alike; a lower one is not
	more := c.do("POST", "/checkout/quote", map[string]any{"plan_id": "basic", "months": 1, "headcount": int(hc) + 10}).json(t)["quote"].(map[string]any)
	less := c.do("POST", "/checkout/quote", map[string]any{"plan_id": "basic", "months": 1, "headcount": 1}).json(t)["quote"].(map[string]any)
	if more["headcount"].(float64) != hc+10 || less["headcount"].(float64) != hc {
		t.Fatalf("headcount rule %v %v", more["headcount"], less["headcount"])
	}
	if r := c.do("POST", "/checkout/quote", map[string]any{"plan_id": "starter", "months": 1}); r.Status != 422 {
		t.Fatalf("free plan quote %d", r.Status)
	}
}
