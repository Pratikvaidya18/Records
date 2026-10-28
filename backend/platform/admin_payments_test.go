// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeRazorpay is an httptest stand-in for the Orders API. No request ever
// leaves the test process.
type fakeRazorpay struct {
	mu          sync.Mutex
	n           int
	wrongAmount bool
	srv         *httptest.Server
}

func newFakeRazorpay(t *testing.T) *fakeRazorpay {
	f := &fakeRazorpay{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "rzp_test_fake" || pass != "fake-key-secret" || r.URL.Path != "/v1/orders" || r.Method != "POST" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var in struct {
			Amount   int64  `json:"amount"`
			Currency string `json:"currency"`
			Receipt  string `json:"receipt"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		f.n++
		id := fmt.Sprintf("order_fake%06d", f.n)
		if f.wrongAmount {
			in.Amount++
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "amount": in.Amount, "currency": in.Currency, "receipt": in.Receipt, "status": "created"})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

const (
	fakeKeySecret     = "fake-key-secret"
	fakeWebhookSecret = "fake-webhook-secret"
)

func payEnv(t *testing.T) (*testEnv, *fakeRazorpay) {
	e := platformEnv(t)
	f := newFakeRazorpay(t)
	e.srv.SetPaymentProvider(NewRazorpay(RazorpayConfig{KeyID: "rzp_test_fake", KeySecret: fakeKeySecret, WebhookSecret: fakeWebhookSecret, BaseURL: f.srv.URL}))
	return e, f
}

func webhook(t *testing.T, e *testEnv, eventID string, ev map[string]any, secret string) resp {
	t.Helper()
	body, _ := json.Marshal(ev)
	return e.client().raw("POST", "/billing/payments/razorpay/webhook", strings.NewReader(string(body)), "application/json",
		map[string]string{"X-Razorpay-Signature": paymentHMAC(secret, body), "X-Razorpay-Event-Id": eventID})
}

func captured(orderID, paymentID string, amount int64) map[string]any {
	return map[string]any{"event": "payment.captured", "payload": map[string]any{"payment": map[string]any{"entity": map[string]any{
		"id": paymentID, "order_id": orderID, "amount": amount, "currency": "INR", "status": "captured"}}}}
}

func purchased(t *testing.T, c *client) float64 {
	return walletOf(t, c)["wallet"].(map[string]any)["purchased"].(float64)
}

func TestPaymentsNotConfigured(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("noconfig@example.com")
	if m := c.do("GET", "/billing/payments/config", nil).json(t); m["online"] != false || m["reason"] != "Online payment not configured" {
		t.Fatalf("config %v", m)
	}
	if r := c.do("POST", "/billing/payments/orders", map[string]any{"kind": "sku", "sku_id": "cr-100"}); r.Status != 503 || !strings.Contains(string(r.Body), "online_payment_not_configured") {
		t.Fatalf("order %d %s", r.Status, r.Body)
	}
	// bank transfer still works: an unpaid invoice, paid when the platform records the transfer
	r := c.do("POST", "/billing/payments/bank-transfer", map[string]any{"kind": "sku", "sku_id": "cr-100"})
	if r.Status != 201 {
		t.Fatalf("bank transfer %d %s", r.Status, r.Body)
	}
	inv := r.json(t)["invoice"].(map[string]any)
	if inv["status"] != "unpaid" || purchased(t, c) != 0 {
		t.Fatalf("unpaid %v", inv)
	}
	ba := e.login(adminEmail("billing_admin"), DemoPassword)
	path := "/admin/billing/invoices/" + inv["id"].(string) + "/record-payment"
	if r := ba.do("POST", path, map[string]any{"org_id": c.org, "reference": "UTR0001", "paid_on": "2026-10-18", "amount": "1.00"}); r.Status != 422 {
		t.Fatalf("wrong amount %d", r.Status)
	}
	if r := c.do("POST", path, map[string]any{"org_id": c.org, "reference": "UTR0001", "paid_on": "2026-10-18", "amount": inv["total"]}); r.Status != 403 {
		t.Fatalf("tenant recording a payment %d", r.Status)
	}
	if r := ba.do("POST", path, map[string]any{"org_id": c.org, "reference": "UTR0001", "paid_on": "2026-10-18", "amount": inv["total"]}); r.Status != 200 {
		t.Fatalf("record %d %s", r.Status, r.Body)
	}
	if purchased(t, c) != 100 {
		t.Fatal("credits not added after the transfer was recorded")
	}
	if r := ba.do("POST", path, map[string]any{"org_id": c.org, "reference": "UTR0001", "paid_on": "2026-10-18", "amount": inv["total"]}); r.Status != 409 {
		t.Fatalf("recorded twice %d", r.Status)
	}
}

func TestRazorpayCheckoutSignatureAndOrgIsolation(t *testing.T) {
	e, _ := payEnv(t)
	c := e.client().mustRegister("payer@example.com")
	if m := c.do("GET", "/billing/payments/config", nil).json(t); m["online"] != true || m["key_id"] != "rzp_test_fake" {
		t.Fatalf("config %v", m)
	}
	r := c.do("POST", "/billing/payments/orders", map[string]any{"kind": "sku", "sku_id": "cr-100", "quantity": 2})
	if r.Status != 201 {
		t.Fatalf("order %d %s", r.Status, r.Body)
	}
	o := r.json(t)
	if o["amount"].(float64) != 590000 || o["currency"] != "INR" { // 2 × ₹2,500 + 18% GST, in paise
		t.Fatalf("order %v", o)
	}
	orderID, intent := o["order_id"].(string), o["intent_id"].(string)
	verify := func(cl *client, sig string) resp {
		return cl.do("POST", "/billing/payments/verify", map[string]any{"intent_id": intent, "razorpay_order_id": orderID, "razorpay_payment_id": "pay_fake0001", "razorpay_signature": sig})
	}
	if r := verify(c, paymentHMAC("wrong-secret", []byte(orderID+"|pay_fake0001"))); r.Status != 400 || purchased(t, c) != 0 {
		t.Fatalf("bad signature %d", r.Status)
	}
	good := paymentHMAC(fakeKeySecret, []byte(orderID+"|pay_fake0001"))
	other := e.client().mustRegister("other.payer@example.com")
	if r := verify(other, good); r.Status != 404 {
		t.Fatalf("another org verifying %d", r.Status)
	}
	r = verify(c, good)
	if r.Status != 200 {
		t.Fatalf("verify %d %s", r.Status, r.Body)
	}
	inv := r.json(t)["invoice"].(map[string]any)
	if inv["status"] != "paid" || inv["total"] != "5900.00" || inv["test_mode"] != false || inv["payment"].(map[string]any)["provider_reference"] != "pay_fake0001" {
		t.Fatalf("invoice %v", inv)
	}
	if purchased(t, c) != 200 {
		t.Fatalf("credits %v", purchased(t, c))
	}
	// the webhook for the same payment afterwards changes nothing
	if r := webhook(t, e, "evt_fake0001", captured(orderID, "pay_fake0001", 590000), fakeWebhookSecret); r.Status != 200 {
		t.Fatalf("webhook %d", r.Status)
	}
	if again := verify(c, good).json(t)["invoice"].(map[string]any); again["id"] != inv["id"] || purchased(t, c) != 200 {
		t.Fatal("paid twice")
	}
}

func TestRazorpayWebhookFirstReplayMismatchFailedRefund(t *testing.T) {
	e, f := payEnv(t)
	c := e.client().mustRegister("hook@example.com")
	order := func() (string, string) {
		o := c.do("POST", "/billing/payments/orders", map[string]any{"kind": "sku", "sku_id": "cr-100"}).json(t)
		return o["order_id"].(string), o["intent_id"].(string)
	}
	// unsigned or wrongly signed webhooks are refused
	oid, intent := order()
	if r := webhook(t, e, "evt_bad00001", captured(oid, "pay_a0000001", 295000), "not-the-secret"); r.Status != 401 {
		t.Fatalf("bad signature %d", r.Status)
	}
	// captured before the browser callback: credited once
	if r := webhook(t, e, "evt_cap00001", captured(oid, "pay_a0000001", 295000), fakeWebhookSecret); r.Status != 200 || r.json(t)["status"] != "fulfilled" {
		t.Fatalf("captured %d %s", r.Status, r.Body)
	}
	if purchased(t, c) != 100 {
		t.Fatal("captured webhook did not credit")
	}
	// replayed event: no double credit
	if r := webhook(t, e, "evt_cap00001", captured(oid, "pay_a0000001", 295000), fakeWebhookSecret); r.json(t)["status"] != "duplicate" || purchased(t, c) != 100 {
		t.Fatalf("replay %s", r.Body)
	}
	// the late browser callback returns the same invoice
	r := c.do("POST", "/billing/payments/verify", map[string]any{"intent_id": intent, "razorpay_order_id": oid, "razorpay_payment_id": "pay_a0000001",
		"razorpay_signature": paymentHMAC(fakeKeySecret, []byte(oid+"|pay_a0000001"))})
	if r.Status != 200 || purchased(t, c) != 100 {
		t.Fatalf("late callback %d", r.Status)
	}
	// amount mismatch: nothing credited
	oid2, intent2 := order()
	if r := webhook(t, e, "evt_cap00002", captured(oid2, "pay_a0000002", 100), fakeWebhookSecret); r.json(t)["status"] != "amount_mismatch" || purchased(t, c) != 100 {
		t.Fatalf("mismatch %s", r.Body)
	}
	if pi, _ := e.srv.paymentIntent(intent2); pi.Status != "amount_mismatch" {
		t.Fatalf("intent %v", pi.Status)
	}
	// failed payment is recorded, nothing credited
	oid3, intent3 := order()
	failed := map[string]any{"event": "payment.failed", "payload": map[string]any{"payment": map[string]any{"entity": map[string]any{
		"id": "pay_a0000003", "order_id": oid3, "amount": 295000, "currency": "INR", "error_code": "BAD_REQUEST_ERROR", "error_description": "Payment declined"}}}}
	webhook(t, e, "evt_fail0001", failed, fakeWebhookSecret)
	if pi, _ := e.srv.paymentIntent(intent3); pi.Status != "failed" || !strings.Contains(pi.Error, "declined") {
		t.Fatalf("failed intent %+v", pi)
	}
	// a refund takes the credits back and marks the invoice
	refund := map[string]any{"event": "refund.processed", "payload": map[string]any{"refund": map[string]any{"entity": map[string]any{
		"id": "rfnd_a0000001", "payment_id": "pay_a0000001", "amount": 295000}}}}
	if r := webhook(t, e, "evt_rfd00001", refund, fakeWebhookSecret); r.json(t)["status"] != "refund_recorded" || purchased(t, c) != 0 {
		t.Fatalf("refund %s purchased %v", r.Body, purchased(t, c))
	}
	// a gateway order whose amount differs from the request is refused
	f.wrongAmount = true
	if r := c.do("POST", "/billing/payments/orders", map[string]any{"kind": "sku", "sku_id": "cr-100"}); r.Status != 502 {
		t.Fatalf("wrong gateway amount %d", r.Status)
	}
}

func TestPlanCheckoutPaysThroughRazorpay(t *testing.T) {
	e, _ := payEnv(t)
	c := e.client().mustRegister("plan.payer@example.com")
	r := c.do("POST", "/billing/payments/plan-orders", map[string]any{"plan_id": "basic", "tier": "basic", "months": 1})
	if r.Status != 201 {
		t.Fatalf("plan order %d %s", r.Status, r.Body)
	}
	o := r.json(t)
	if o["amount"].(float64) != 2360 || o["currency"] != "INR" { // 1 employee × ₹20 + 18% GST
		t.Fatalf("amount %v", o["amount"])
	}
	orderID, intent := o["order_id"].(string), o["intent_id"].(string)
	sig := paymentHMAC(fakeKeySecret, []byte(orderID+"|pay_plan0001"))
	r = c.do("POST", "/billing/payments/verify", map[string]any{"intent_id": intent, "razorpay_order_id": orderID, "razorpay_payment_id": "pay_plan0001", "razorpay_signature": sig})
	if r.Status != 200 {
		t.Fatalf("verify %d %s", r.Status, r.Body)
	}
	got := r.json(t)
	if got["test_mode"] != false || got["status"] != "paid" || !strings.HasPrefix(got["invoice_number"].(string), "INV-") {
		t.Fatalf("fulfilled %v", got)
	}
	r = c.do("POST", "/billing/payments/verify", map[string]any{"intent_id": intent, "razorpay_order_id": orderID, "razorpay_payment_id": "pay_plan0001", "razorpay_signature": sig})
	if r.Status != 200 || r.json(t)["id"] != got["id"] {
		t.Fatalf("second verify %d %s", r.Status, r.Body)
	}
	orders := c.do("GET", "/orders", nil).json(t)["orders"].([]any)
	if len(orders) != 1 {
		t.Fatalf("orders %d", len(orders))
	}
}

func TestChequeAndRTGSNeedTheApprover(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("cheque.payer@example.com")
	if r := c.do("PUT", "/admin/billing/collection-account", map[string]any{"beneficiary_name": "Karma", "bank_name": "Example Bank", "account_no": "123456789012", "ifsc": "HDFC0001234"}); r.Status != 403 {
		t.Fatalf("tenant configuring the bank %d", r.Status)
	}
	ba := e.login(adminEmail("billing_admin"), DemoPassword)
	r := ba.do("PUT", "/admin/billing/collection-account", map[string]any{"beneficiary_name": "Karma Management Global Consulting Solutions Pvt Ltd", "bank_name": "Example Bank", "account_no": "123456789012", "ifsc": "HDFC0001234"})
	if r.Status != 200 {
		t.Fatalf("configure %d %s", r.Status, r.Body)
	}
	if got := r.json(t)["account"].(map[string]any)["approver_email"]; got != "pratik@karmamgmt.com" {
		t.Fatalf("approver %v", got)
	}
	seen := c.do("GET", "/billing/payments/collection-account", nil)
	if seen.Status != 200 || seen.json(t)["configured"] != true {
		t.Fatalf("customer cannot see the account %d %s", seen.Status, seen.Body)
	}
	inv := c.do("POST", "/billing/payments/bank-transfer", map[string]any{"kind": "sku", "sku_id": "cr-100"}).json(t)["invoice"].(map[string]any)
	r = c.do("POST", "/billing/payments/remittance", map[string]any{"invoice_id": inv["id"], "method": "rtgs", "reference": "UTR123456", "amount": inv["total"]})
	if r.Status != 201 {
		t.Fatalf("advice %d %s", r.Status, r.Body)
	}
	body := r.json(t)
	if body["approver_email"] != "pratik@karmamgmt.com" || body["email_status"] != "queued" || purchased(t, c) != 0 {
		t.Fatalf("advice %v purchased %v", body, purchased(t, c))
	}
	id := body["remittance"].(map[string]any)["id"].(string)
	if r := c.do("POST", "/admin/billing/remittances/"+id+"/decide", map[string]any{"decision": "approve"}); r.Status != 403 {
		t.Fatalf("customer approving %d", r.Status)
	}
	if r := ba.do("POST", "/admin/billing/remittances/"+id+"/decide", map[string]any{"decision": "approve"}); r.Status != 200 {
		t.Fatalf("approve %d %s", r.Status, r.Body)
	}
	if purchased(t, c) != 100 {
		t.Fatal("credits not added after the approver accepted the RTGS")
	}
}

func TestRazorpayMissingKeysAreNotConfigured(t *testing.T) {
	if _, ok := RazorpayConfigFromEnv(func(string) string { return "" }); ok {
		t.Fatal("empty Razorpay keys were treated as configured")
	}
	keys := []string{"RECORDS_RAZORPAY_KEY_ID", "RECORDS_RAZORPAY_KEY_SECRET", "RECORDS_RAZORPAY_WEBHOOK_SECRET"}
	for omit := range keys {
		_, ok := RazorpayConfigFromEnv(func(k string) string {
			if k == keys[omit] {
				return ""
			}
			for _, want := range keys {
				if k == want {
					return "set"
				}
			}
			return ""
		})
		if ok {
			t.Fatalf("gateway configured while %s is empty", keys[omit])
		}
	}
	blank, ok := RazorpayConfigFromEnv(func(k string) string {
		switch k {
		case "RECORDS_RAZORPAY_KEY_ID", "RECORDS_RAZORPAY_KEY_SECRET", "RECORDS_RAZORPAY_WEBHOOK_SECRET":
			return "   "
		default:
			return ""
		}
	})
	if ok || blank.KeyID != "" {
		t.Fatal("whitespace keys were treated as configured")
	}
}
