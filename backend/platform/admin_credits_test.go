// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func walletOf(t *testing.T, c *client) map[string]any {
	t.Helper()
	r := c.do("GET", "/billing/wallet", nil)
	if r.Status != 200 {
		t.Fatalf("wallet %d %s", r.Status, r.Body)
	}
	return r.json(t)
}

func TestCreditsPlanReserveDeductReleaseRefundAndNoDoubleCharge(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("credits@example.com")
	c.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	ds := c.sample()
	// not on credits: generation is not gated and nothing is reserved
	if w := walletOf(t, c); w["credits_mode"] != false {
		t.Fatalf("mode %v", w)
	}
	id0 := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)["id"].(string)
	c.waitBundle(id0)
	// subscribe (TEST MODE) to the starter credits plan
	q := c.do("POST", "/billing/credits/quote", map[string]any{"kind": "plan", "plan_id": "credits-starter", "months": 1}).json(t)["quote"].(map[string]any)
	if q["total"] != "3538.82" || q["gst"].(map[string]any)["kind"] != "intra" || q["gst"].(map[string]any)["cgst"] != "269.91" {
		t.Fatalf("quote %v", q)
	}
	hdr := map[string]string{"X-CSRF-Token": c.csrf, "Idempotency-Key": "sub-1"}
	body := strings.NewReader(`{"kind":"plan","plan_id":"credits-starter","months":1,"payment_method":"test_upi"}`)
	r := c.raw("POST", "/billing/credits/checkout", body, "application/json", hdr)
	if r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	inv := r.json(t)["invoice"].(map[string]any)
	if inv["number"] != "TEST-CR-2026-000001" || inv["test_mode"] != true || inv["payment"].(map[string]any)["status"] != "succeeded" {
		t.Fatalf("invoice %v", inv)
	}
	r = c.raw("POST", "/billing/credits/checkout", strings.NewReader(`{"kind":"plan","plan_id":"credits-starter","months":1,"payment_method":"test_upi"}`), "application/json", hdr)
	if r.Status != 200 || r.Header.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay %d", r.Status)
	}
	w := walletOf(t, c)
	if w["credits_mode"] != true || w["available"].(float64) != 100 {
		t.Fatalf("wallet after plan %v", w)
	}
	// the credits plan grants its tier (basic)
	if me := c.do("GET", "/me", nil).json(t); me["subscription"].(map[string]any)["tier"] != "basic" {
		t.Fatalf("tier %v", me["subscription"])
	}
	// estimate, then generate: Karnataka SE + central PF (fails in the fake) at 4 locations...
	est := c.do("POST", "/billing/credits/estimate", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)
	req := est["required"].(float64)
	if req < 1 || est["sufficient"] != true {
		t.Fatalf("estimate %v", est)
	}
	id := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)["id"].(string)
	fin := c.waitBundle(id)
	time.Sleep(50 * time.Millisecond) // settlement follows finishBundle
	var doneCost, failedCost float64
	_ = e.srv.repo.AdminRead(func(st *adminState) {
		res := st.Credits.Reservations[id]
		for _, it := range fin["items"].([]any) {
			m := it.(map[string]any)
			n := int(m["n"].(float64))
			if m["status"] == "done" {
				doneCost += float64(res.Cost[n])
				if res.State[n] != "charged" {
					t.Errorf("item %d %s", n, res.State[n])
				}
			} else {
				failedCost += float64(res.Cost[n])
				if res.State[n] != "released" {
					t.Errorf("item %d %s", n, res.State[n])
				}
			}
		}
	})
	if doneCost+failedCost != req || failedCost == 0 {
		t.Fatalf("costs done %v failed %v estimate %v", doneCost, failedCost, req)
	}
	w = walletOf(t, c)
	if w["available"].(float64) != 100-doneCost || w["wallet"].(map[string]any)["reserved"].(float64) != 0 {
		t.Fatalf("wallet after pack %v (done cost %v)", w, doneCost)
	}
	// operations retry of failed items: reserved again, failed again, released again — never charged twice
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	if r := pa.do("POST", "/admin/operations/bundles/"+id+"/retry", map[string]any{}); r.Status != 202 {
		t.Fatalf("retry %d %s", r.Status, r.Body)
	}
	c.waitBundle(id)
	time.Sleep(50 * time.Millisecond)
	if w := walletOf(t, c); w["available"].(float64) != 100-doneCost {
		t.Fatalf("after retry %v", w)
	}
	// downloads are free in credits mode (the trial allowance is not used)
	trialBefore := c.do("GET", "/me", nil).json(t)["subscription"].(map[string]any)["trial"].(map[string]any)["bundles_used"]
	if r := c.do("GET", "/bundles/"+id+"/download.zip", nil); r.Status != 200 {
		t.Fatalf("download %d", r.Status)
	}
	if after := c.do("GET", "/me", nil).json(t)["subscription"].(map[string]any)["trial"].(map[string]any)["bundles_used"]; after != trialBefore {
		t.Fatalf("trial used %v → %v", trialBefore, after)
	}
	// insufficient credits: blocked, nothing stored
	big := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2026-09"})
	if big.Status != 402 || !strings.Contains(string(big.Body), "insufficient_credits") {
		t.Fatalf("insufficient %d %s", big.Status, big.Body)
	}
	if n := len(c.do("GET", "/bundles", nil).json(t)["bundles"].([]any)); n != 2 {
		t.Fatalf("bundles stored %d", n)
	}
	// buy a credit pack with an inter-state GSTIN: IGST
	r = c.do("POST", "/billing/credits/checkout", map[string]any{"kind": "sku", "sku_id": "cr-500", "quantity": 1, "gstin": "27ABCDE1234F1Z5"})
	if r.Status != 201 {
		t.Fatalf("sku %d %s", r.Status, r.Body)
	}
	if g := r.json(t)["invoice"].(map[string]any)["gst"].(map[string]any); g["kind"] != "inter" || g["igst"] != "1980.00" {
		t.Fatalf("igst %v", g)
	}
	if w := walletOf(t, c); w["wallet"].(map[string]any)["purchased"].(float64) != 500 {
		t.Fatalf("purchased %v", w)
	}
	// usage report: one row per pack with reserved, deducted and released
	u := c.do("GET", "/billing/usage", nil).json(t)
	found := false
	for _, p := range u["packs"].([]any) {
		m := p.(map[string]any)
		if m["bundle_id"] == id {
			found = m["credits_deducted"].(float64) == doneCost && m["credits_released"].(float64) == 2*failedCost
		}
	}
	if !found {
		t.Fatalf("usage %v", u["packs"])
	}
	if r := c.do("GET", "/billing/usage?type=bogus", nil); r.Status != 400 {
		t.Fatalf("usage filter %d", r.Status)
	}
	// invoices list both kinds; a preparer cannot buy
	invs := c.do("GET", "/billing/invoices", nil).json(t)["invoices"].([]any)
	if len(invs) != 2 {
		t.Fatalf("invoices %d", len(invs))
	}
	if r := c.do("GET", "/billing/invoices/"+invs[0].(map[string]any)["id"].(string)+"/nope.pdf", nil); r.Status != 404 {
		t.Fatalf("bad doc %d", r.Status)
	}
	// subscription term ends: generation blocked (no silent renewal)
	e.clock.Advance(32 * 24 * time.Hour)
	c = e.login("credits@example.com", "correct horse battery")
	if r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}); r.Status != 402 || !strings.Contains(string(r.Body), "subscription_inactive") {
		t.Fatalf("inactive %d %s", r.Status, r.Body)
	}
	// notifications: pack results and the payments are there; mark all read
	n := c.do("GET", "/notifications", nil).json(t)
	if n["unread"].(map[string]any)["all"].(float64) < 3 {
		t.Fatalf("notifications %v", n)
	}
	if r := c.do("POST", "/notifications/read", map[string]any{"all": true}); r.Status != 200 {
		t.Fatalf("read %d", r.Status)
	}
	if n := c.do("GET", "/notifications?unread=1", nil).json(t); len(n["items"].([]any)) != 0 {
		t.Fatalf("still unread %v", n)
	}
}

func TestCreditRefundWhenArchiveFails(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("refund@example.com")
	ds := c.sample()
	c.do("POST", "/billing/credits/checkout", map[string]any{"kind": "plan", "plan_id": "credits-growth", "months": 1})
	id := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)["id"].(string)
	c.waitBundle(id)
	time.Sleep(50 * time.Millisecond)
	before := walletOf(t, c)["available"].(float64)
	// simulate a pack whose archive could not be built after items were charged
	_, _ = e.srv.jobs.update(c.org, id, func(b *Bundle) { b.Status, b.ZipSHA256 = "failed", "" })
	e.srv.settleCredits(c.org, id)
	after := walletOf(t, c)["available"].(float64)
	if after <= before {
		t.Fatalf("no refund: %v → %v", before, after)
	}
	e.srv.settleCredits(c.org, id) // idempotent
	if again := walletOf(t, c)["available"].(float64); again != after {
		t.Fatalf("refunded twice %v", again)
	}
}

func TestBillingSettingsActivityDashboardChangeLog(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("settings@example.com")
	bad := c.do("PUT", "/billing/settings", map[string]any{"legal_name": "X Pvt Ltd", "gstin": "BAD", "contacts": []map[string]string{{"name": "A", "email": "nope", "role": "x"}},
		"purchase_orders": []map[string]string{{"number": "PO 1"}}, "default_cost_centre": "NONE"})
	if bad.Status != 422 {
		t.Fatalf("invalid settings %d", bad.Status)
	}
	f := bad.json(t)["fields"].(map[string]any)
	for _, k := range []string{"gstin", "contacts.0", "purchase_orders.0", "default_cost_centre"} {
		if f[k] == nil {
			t.Errorf("no error for %s: %v", k, f)
		}
	}
	ok := c.do("PUT", "/billing/settings", map[string]any{"legal_name": "Synthetic Settings Pvt Ltd", "gstin": "29ABCDE1234F1Z5", "billing_address": "1 Synthetic Road, Bengaluru",
		"contacts":        []map[string]string{{"name": "Finance Desk", "email": "finance@example.com", "role": "finance"}},
		"purchase_orders": []map[string]string{{"number": "PO/2026/17", "valid_until": "2027-03-31", "amount_limit": "50000"}},
		"cost_centres":    []map[string]string{{"code": "HR-01", "name": "Human resources"}}, "default_po": "PO/2026/17", "default_cost_centre": "HR-01"})
	if ok.Status != 200 {
		t.Fatalf("settings %d %s", ok.Status, ok.Body)
	}
	// the defaults reach a quote
	q := c.do("POST", "/billing/credits/quote", map[string]any{"kind": "sku", "sku_id": "cr-100"}).json(t)["quote"].(map[string]any)
	if q["po_number"] != "PO/2026/17" || q["cost_centre"] != "HR-01" || q["buyer_gstin"] != "29ABCDE1234F1Z5" {
		t.Fatalf("quote defaults %v", q)
	}
	// activity: the admin sees everyone; a preparer only their own actions
	c.do("POST", "/members", map[string]any{"email": "prep.act@example.com", "name": "P", "role": "preparer", "initial_password": "initial password 1"})
	p := e.login("prep.act@example.com", "initial password 1")
	p.sample()
	all := c.do("GET", "/activity", nil).json(t)
	if all["scope"] != "organisation" || len(all["items"].([]any)) < 3 {
		t.Fatalf("admin activity %v", all)
	}
	mine := p.do("GET", "/activity", nil).json(t)
	for _, it := range mine["items"].([]any) {
		if it.(map[string]any)["actor"] != "prep.act@example.com" {
			t.Fatalf("preparer sees others: %v", it)
		}
	}
	if len(mine["items"].([]any)) == 0 || !strings.Contains(string(creditTestJSON(mine)), "Loaded the synthetic demo data") {
		t.Fatalf("preparer activity %v", mine)
	}
	// dashboard and change log: platform only
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	d := pa.do("GET", "/admin/dashboard", nil)
	if d.Status != 200 || d.json(t)["coverage"].(map[string]any)["formats"].(float64) != 5 {
		t.Fatalf("dashboard %d %s", d.Status, d.Body)
	}
	if r := c.do("GET", "/admin/dashboard", nil); r.Status != http.StatusForbidden {
		t.Fatalf("tenant dashboard %d", r.Status)
	}
	cms := e.login(adminEmail("cms_editor"), DemoPassword)
	cms.do("PUT", "/admin/content/draft", map[string]any{"data": map[string]any{"blocks": map[string]string{"help.notice": "Synthetic notice."}}})
	cms.do("POST", "/admin/content/publish", nil)
	cl := cms.do("GET", "/admin/changes", nil).json(t)["items"].([]any)
	if len(cl) == 0 || cl[0].(map[string]any)["area"] != "CMS copy" || cl[0].(map[string]any)["can_rollback"] != true {
		t.Fatalf("change log %v", cl)
	}
	// invoice configuration: versioned, numbering never reused
	ba := e.login(adminEmail("billing_admin"), DemoPassword)
	cfg := ba.do("GET", "/admin/invoices", nil).json(t)["builtin"].(map[string]any)
	cfg["seller_state_code"] = "27"
	if r := ba.do("PUT", "/admin/invoices/draft", map[string]any{"data": cfg}); r.Status != 422 {
		t.Fatalf("state code mismatch accepted %d", r.Status)
	}
	cfg["seller_state_code"], cfg["number_prefix"], cfg["next_number"] = "29", "SYN-INV", 500
	if r := ba.do("PUT", "/admin/invoices/draft", map[string]any{"data": cfg}); r.Status != 200 {
		t.Fatalf("invoice config %d %s", r.Status, r.Body)
	}
	ba.do("POST", "/admin/invoices/publish", nil)
	r := c.do("POST", "/billing/credits/checkout", map[string]any{"kind": "sku", "sku_id": "cr-100"})
	if n := r.json(t)["invoice"].(map[string]any)["number"]; n != "SYN-INV-2026-000500" {
		t.Fatalf("number %v", n)
	}
}

func creditTestJSON(v any) []byte { return adminMustJSON(v) }
