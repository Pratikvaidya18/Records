package platform

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"interim-registers/workforce"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestAuthRegisterLoginLogoutMe(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	r := c.register("Alice@Example.COM")
	if r.Status != http.StatusCreated {
		t.Fatalf("register %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if m["user"].(map[string]any)["email"] != "alice@example.com" {
		t.Fatalf("email not normalised: %v", m["user"])
	}
	if strings.Contains(string(r.Body), "password") {
		t.Fatal("password hash leaked")
	}
	sc := r.Header.Get("Set-Cookie")
	for _, want := range []string{"records_session=", "HttpOnly", "SameSite=Strict"} {
		if !strings.Contains(sc, want) {
			t.Fatalf("cookie %q missing %s", sc, want)
		}
	}
	if strings.Contains(sc, "Secure") {
		t.Fatal("Secure set although SecureCookies=false")
	}
	me := c.do("GET", "/me", nil)
	if me.Status != 200 {
		t.Fatalf("me %d", me.Status)
	}
	mm := me.json(t)
	if mm["csrf"] != c.csrf || mm["subscription"].(map[string]any)["tier"] != "free" || mm["subscription"].(map[string]any)["status"] != "trial" {
		t.Fatalf("me body %s", me.Body)
	}
	// duplicate email (case-insensitive), short password
	if r := e.client().register("alice@example.com"); r.Status != http.StatusConflict {
		t.Fatalf("dup register %d", r.Status)
	}
	short := e.client().do("POST", "/auth/register", map[string]any{"consent": true, "notice_version": PrivacyNoticeVersion, "name": "x", "email": "b@example.com", "password": "123456789", "org_name": "o", "org_kind": "company"})
	if short.Status != 400 {
		t.Fatalf("short password %d", short.Status)
	}
	// logout requires CSRF
	tok := c.csrf
	c.csrf = ""
	if r := c.do("POST", "/auth/logout", nil); r.Status != http.StatusForbidden {
		t.Fatalf("logout without csrf %d", r.Status)
	}
	c.csrf = tok
	if r := c.do("POST", "/auth/logout", nil); r.Status != http.StatusNoContent {
		t.Fatalf("logout %d", r.Status)
	}
	if r := c.do("GET", "/me", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("me after logout %d", r.Status)
	}
	// wrong password, then correct
	c.csrf = ""
	if r := c.do("POST", "/auth/login", map[string]any{"email": "alice@example.com", "password": "wrong password!"}); r.Status != 401 {
		t.Fatalf("wrong password %d", r.Status)
	}
	if r := c.do("POST", "/auth/login", map[string]any{"email": "nobody@example.com", "password": "wrong password!"}); r.Status != 401 {
		t.Fatalf("unknown user %d", r.Status)
	}
	r = c.do("POST", "/auth/login", map[string]any{"email": " ALICE@example.com", "password": "correct horse battery"})
	if r.Status != 200 {
		t.Fatalf("login %d %s", r.Status, r.Body)
	}
	c.csrf = r.json(t)["csrf"].(string)
	if c.csrf == tok {
		t.Fatal("csrf token not rotated per session")
	}
	if r := c.do("GET", "/me", nil); r.Status != 200 {
		t.Fatalf("me after login %d", r.Status)
	}
	// session expiry (12h)
	e.clock.Advance(12*time.Hour + time.Second)
	if r := c.do("GET", "/me", nil); r.Status != 401 {
		t.Fatalf("expired session accepted: %d", r.Status)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newEnv(t)
	e.client().mustRegister("rl@example.com")
	c := e.client()
	for i := 0; i < emailFailLimit; i++ {
		if r := c.do("POST", "/auth/login", map[string]any{"email": "rl@example.com", "password": "nope nope nope"}); r.Status != 401 {
			t.Fatalf("attempt %d: %d", i, r.Status)
		}
	}
	r := c.do("POST", "/auth/login", map[string]any{"email": "rl@example.com", "password": "correct horse battery"})
	if r.Status != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d", r.Status)
	}
	e.clock.Advance(lockBase + time.Second)
	if r := c.do("POST", "/auth/login", map[string]any{"email": "rl@example.com", "password": "correct horse battery"}); r.Status != 200 {
		t.Fatalf("after backoff %d", r.Status)
	}
}

func TestCSRFRequired(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("csrf@example.com")
	loc := map[string]any{"name": "Site", "state": "Karnataka", "city": "Mysuru", "establishment_types": []string{"shop"}}
	tok := c.csrf
	c.csrf = ""
	if r := c.do("POST", "/locations", loc); r.Status != http.StatusForbidden {
		t.Fatalf("no token: %d", r.Status)
	}
	c.csrf = "not-the-token"
	if r := c.do("POST", "/locations", loc); r.Status != http.StatusForbidden {
		t.Fatalf("wrong token: %d", r.Status)
	}
	c.csrf = tok
	if r := c.do("POST", "/locations", loc); r.Status != http.StatusCreated {
		t.Fatalf("with token: %d %s", r.Status, r.Body)
	}
	// JSON content type is required on JSON routes
	if r := c.raw("POST", "/locations", strings.NewReader(`{}`), "text/plain", map[string]string{"X-CSRF-Token": tok}); r.Status != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain accepted: %d", r.Status)
	}
	// unauthenticated
	if r := e.client().do("GET", "/locations", nil); r.Status != 401 {
		t.Fatalf("anon locations %d", r.Status)
	}
	// errors are JSON {error, code}; unknown route 404 JSON; wrong method 405
	r := c.do("GET", "/nope", nil)
	if r.Status != 404 || r.json(t)["code"] != "not_found" {
		t.Fatalf("unknown route %d %s", r.Status, r.Body)
	}
	if r := c.do("PATCH", "/locations", nil); r.Status != 405 {
		t.Fatalf("method %d", r.Status)
	}
}

func TestLocationsValidationAndCrossOrg404(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("a@example.com")
	b := e.client().mustRegister("b@example.com")
	bad := a.do("POST", "/locations", map[string]any{"name": "X", "state": "Atlantis", "city": "Y", "establishment_types": []string{"spaceport"}})
	if bad.Status != 422 || len(bad.json(t)["errors"].([]any)) < 2 {
		t.Fatalf("invalid location: %d %s", bad.Status, bad.Body)
	}
	ok := a.do("POST", "/locations", map[string]any{"name": "Delhi office", "state": "new delhi", "city": "New Delhi", "pin": "110001", "establishment_types": []string{"Shop", "commercial"}})
	if ok.Status != 201 {
		t.Fatalf("create: %d %s", ok.Status, ok.Body)
	}
	loc := ok.json(t)
	if loc["state"] != "New Delhi" {
		t.Fatalf("state not canonical: %v", loc["state"])
	}
	id := loc["id"].(string)
	if r := a.do("POST", "/locations", map[string]any{"name": "delhi OFFICE", "state": "Delhi", "city": "Delhi", "establishment_types": []string{"shop"}}); r.Status != 409 {
		t.Fatalf("duplicate name %d", r.Status)
	}
	ds := a.sample()
	// org B cannot see org A's resources
	for _, p := range []string{"/locations/" + id, "/datasets/" + ds} {
		if r := b.do("GET", p, nil); r.Status != 404 {
			t.Fatalf("cross-org GET %s: %d", p, r.Status)
		}
	}
	if r := b.do("PUT", "/locations/"+id, map[string]any{"name": "Hijack", "state": "Delhi", "city": "Delhi", "establishment_types": []string{"shop"}}); r.Status != 404 {
		t.Fatalf("cross-org PUT %d", r.Status)
	}
	if r := b.do("DELETE", "/locations/"+id, nil); r.Status != 404 {
		t.Fatalf("cross-org DELETE %d", r.Status)
	}
	if r := b.do("POST", "/validations", map[string]any{"dataset_id": ds, "tier": "free"}); r.Status != 404 {
		t.Fatalf("cross-org validation %d", r.Status)
	}
	bds := b.sample()
	if r := b.do("POST", "/validations", map[string]any{"dataset_id": bds, "location_ids": []string{id}}); r.Status != 404 {
		t.Fatalf("cross-org location in validation %d", r.Status)
	}
	if r := b.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-08"}); r.Status != 404 {
		t.Fatalf("cross-org bundle %d", r.Status)
	}
	if lst := b.do("GET", "/datasets", nil).json(t)["datasets"].([]any); len(lst) != 1 {
		t.Fatalf("org B sees %d datasets", len(lst))
	}
	// A can update and delete
	if r := a.do("PUT", "/locations/"+id, map[string]any{"name": "Delhi office", "state": "Delhi", "city": "Delhi", "establishment_types": []string{"shop"}, "headcount": 3}); r.Status != 200 {
		t.Fatalf("update %d %s", r.Status, r.Body)
	}
	if r := a.do("DELETE", "/locations/"+id, nil); r.Status != 204 {
		t.Fatalf("delete %d", r.Status)
	}
	// bundle created by A is invisible to B
	br := a.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-08", "act_codes": []string{"se"}})
	if br.Status != 202 {
		t.Fatalf("bundle %d %s", br.Status, br.Body)
	}
	bid := br.json(t)["id"].(string)
	a.waitBundle(bid)
	for _, p := range []string{"/bundles/" + bid, "/bundles/" + bid + "/download.zip", "/bundles/" + bid + "/items/1.pdf"} {
		if r := b.do("GET", p, nil); r.Status != 404 {
			t.Fatalf("cross-org %s: %d", p, r.Status)
		}
	}
}

func TestCheckoutIdempotencyAndTiers(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("pay@example.com")
	ds := c.sample()
	// Tier gating before purchase
	if r := c.do("POST", "/validations", map[string]any{"dataset_id": ds, "tier": "free"}); r.Status != 200 {
		t.Fatalf("free validation %d %s", r.Status, r.Body)
	}
	r := c.do("POST", "/validations", map[string]any{"dataset_id": ds, "tier": "basic"})
	if r.Status != http.StatusPaymentRequired || r.json(t)["required_tier"] != "basic" {
		t.Fatalf("basic without entitlement: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/restructure", map[string]any{"dataset_id": ds, "period": "2026-08"}); r.Status != 402 || r.json(t)["required_tier"] != "platinum" {
		t.Fatalf("restructure without platinum: %d %s", r.Status, r.Body)
	}
	// Checkout (TEST MODE) with idempotency
	h := map[string]string{"X-CSRF-Token": c.csrf, "Idempotency-Key": "order-key-1"}
	body := `{"plan_id":"basic","tier":"basic","months":2,"headcount":10}`
	r1 := c.raw("POST", "/checkout", strings.NewReader(body), "application/json", h)
	if r1.Status != 201 {
		t.Fatalf("checkout %d %s", r1.Status, r1.Body)
	}
	m1 := r1.json(t)
	// headcount 10 is below the server-computed 28 (8+9+7+4), so 28 is billed:
	// 20.00 × 28 × 2 = 1120.00; GST 18% = 201.60; total 1321.60
	if m1["amount"] != "1321.60" || m1["status"] != "paid_test" || m1["test_mode"] != true {
		t.Fatalf("order %s", r1.Body)
	}
	if o := m1["order"].(map[string]any); o["subtotal"] != "1120.00" || !strings.HasPrefix(o["invoice_number"].(string), "TEST-INV-") || !strings.Contains(o["gst"].(map[string]any)["label"].(string), "illustrative") {
		t.Fatalf("order details %v", o)
	}
	r2 := c.raw("POST", "/checkout", strings.NewReader(body), "application/json", h)
	if r2.Status != 200 || r2.json(t)["id"] != m1["id"] || r2.Header.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay %d %s", r2.Status, r2.Body)
	}
	r3 := c.raw("POST", "/checkout", strings.NewReader(`{"plan_id":"basic","tier":"basic","months":3,"headcount":10}`), "application/json", h)
	if r3.Status != 409 {
		t.Fatalf("key reuse with different body %d", r3.Status)
	}
	orders := c.do("GET", "/orders", nil).json(t)["orders"].([]any)
	if len(orders) != 1 {
		t.Fatalf("double charge: %d orders", len(orders))
	}
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "basic", "tier": "premium", "months": 1}); r.Status != 422 {
		t.Fatalf("tier mismatch %d", r.Status)
	}
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "starter", "months": 1}); r.Status != 422 {
		t.Fatalf("starter checkout %d", r.Status)
	}
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "basic", "months": 0}); r.Status != 422 {
		t.Fatalf("months 0 %d", r.Status)
	}
	// headcount defaults to location headcounts (8+9+7+4 = 28)
	r4 := c.do("POST", "/checkout", map[string]any{"plan_id": "premium", "months": 1})
	if r4.Status != 201 || r4.json(t)["order"].(map[string]any)["headcount"].(float64) != 28 {
		t.Fatalf("default headcount %s", r4.Body)
	}
	// basic now allowed, platinum still not
	if r := c.do("POST", "/validations", map[string]any{"dataset_id": ds, "tier": "basic"}); r.Status != 200 {
		t.Fatalf("basic after purchase %d", r.Status)
	}
	if r := c.do("POST", "/validations", map[string]any{"dataset_id": ds, "tier": "platinum"}); r.Status != 402 {
		t.Fatalf("platinum %d", r.Status)
	}
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "platinum", "months": 1}); r.Status != 201 {
		t.Fatalf("platinum checkout %d", r.Status)
	}
	if r := c.do("POST", "/restructure", map[string]any{"dataset_id": ds, "period": "2026-08"}); r.Status != 200 {
		t.Fatalf("restructure %d %s", r.Status, r.Body)
	}
	if me := c.do("GET", "/me", nil).json(t)["subscription"].(map[string]any); me["tier"] != "platinum" || me["status"] != "active" {
		t.Fatalf("subscription %v", me)
	}
	// entitlement expiry
	e.clock.Advance(24 * 31 * time.Hour * 3)
	lr := c.do("POST", "/auth/login", map[string]any{"email": "pay@example.com", "password": "correct horse battery"})
	c.csrf = lr.json(t)["csrf"].(string)
	if r := c.do("POST", "/validations", map[string]any{"dataset_id": ds, "tier": "basic"}); r.Status != 402 {
		t.Fatalf("expired entitlement still honoured: %d", r.Status)
	}
}

func TestPlansPublic(t *testing.T) {
	e := newEnv(t)
	r := e.client().do("GET", "/plans", nil)
	if r.Status != 200 {
		t.Fatalf("plans %d", r.Status)
	}
	m := r.json(t)
	if len(m["plans"].([]any)) != 4 || len(m["tiers"].([]any)) != 4 {
		t.Fatalf("plans body %s", r.Body)
	}
	if !strings.Contains(string(r.Body), "illustrative — business to confirm") {
		t.Fatal("prices not labelled illustrative")
	}
}

func TestLibraryRegimeParameters(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("lib@example.com")
	r := c.do("GET", "/library?state=Karnataka", nil)
	m := r.json(t)
	fs := m["formats"].([]any)
	if len(fs) != 2 || strings.Contains(string(r.Body), `"columns"`) {
		t.Fatalf("library filter/columns: %s", r.Body)
	}
	if m["counts"].(map[string]any)["by_act"].(map[string]any)["se"].(float64) != 1 {
		t.Fatalf("counts %v", m["counts"])
	}
	if r := c.do("GET", "/library?q=muster", nil).json(t)["formats"].([]any); len(r) != 2 {
		t.Fatalf("q search %d", len(r))
	}
	if r := c.do("GET", "/library/se-karnataka-form-t", nil); r.Status != 200 || !strings.Contains(string(r.Body), `"columns"`) {
		t.Fatalf("entry %d", r.Status)
	}
	if r := c.do("GET", "/library/nope", nil); r.Status != 404 {
		t.Fatalf("missing entry %d", r.Status)
	}
	p := c.do("GET", "/library/se-karnataka-form-t/preview.pdf", nil)
	if p.Status != 200 || p.Header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(p.Body, []byte("%PDF")) {
		t.Fatalf("preview %d %s", p.Status, p.Header)
	}
	reqs := e.rend.requests()
	last := reqs[len(reqs)-1]
	if !last.Watermark || last.Status != "Blank format preview" || len(last.Employees) != 0 || len(last.Months) != 0 {
		t.Fatalf("preview request %+v", last)
	}
	rg := c.do("GET", "/regime?period=2025-10", nil).json(t)
	if rg["regime"] != "pre_code" || rg["commencement"].(map[string]any)["date"] != "2025-11-21" {
		t.Fatalf("regime %v", rg)
	}
	if r := c.do("GET", "/regime?period=2025-13", nil); r.Status != 400 {
		t.Fatalf("bad period %d", r.Status)
	}
	pm := c.do("GET", "/parameters?date=2026-09-20", nil).json(t)
	if len(pm["parameters"].([]any)) != 1 || pm["resolution"] != "wage_period" {
		t.Fatalf("parameters %v", pm)
	}
}

func TestBundleJobProgressZipAndPartialFailure(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("bundle@example.com")
	c.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	ds := c.sample()
	app := c.do("POST", "/applicability", map[string]any{"dataset_id": ds, "period_from": "2026-01", "period_to": "2026-01"})
	if app.Status != 200 {
		t.Fatalf("applicability %d %s", app.Status, app.Body)
	}
	// Karnataka 2026-01: pre-code state format with the reason passed through; LC format not applicable
	foundPre, foundLC := false, false
	for _, it := range app.json(t)["items"].([]any) {
		m := it.(map[string]any)
		if m["format_id"] == "se-karnataka-form-t" && m["state"] == "applicable" && strings.Contains(m["reason"].(string), "Pre-code state format used: Karnataka") {
			foundPre = true
		}
		if m["format_id"] == "lc-karnataka-wage-register" && m["state"] == "not_applicable" {
			foundLC = true
		}
	}
	if !foundPre || !foundLC {
		t.Fatalf("applicability passthrough: %s", app.Body)
	}

	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-09"})
	if r.Status != 202 {
		t.Fatalf("bundle %d %s", r.Status, r.Body)
	}
	bm := r.json(t)
	id := bm["id"].(string)
	if bm["status"] != "queued" {
		t.Fatalf("initial status %v", bm["status"])
	}
	// 2 periods × (Karnataka SE + Maharashtra factories + TN CLRA + central PF at all 4 locations) = 14 items; PF ones fail
	if bm["total"].(float64) != 14 {
		t.Fatalf("total %v", bm["total"])
	}
	fin := c.waitBundle(id)
	if fin["status"] != "partial" || fin["done"].(float64) != 6 || fin["failed"].(float64) != 8 {
		t.Fatalf("final %v %v %v", fin["status"], fin["done"], fin["failed"])
	}
	for _, it := range fin["items"].([]any) {
		m := it.(map[string]any)
		if m["format_id"] == failFormat {
			if m["status"] != "failed" || !strings.Contains(m["error"].(string), "synthetic render failure") {
				t.Fatalf("failed item %v", m)
			}
		} else if m["status"] != "done" || m["pages"].(float64) != 1 {
			t.Fatalf("done item %v", m)
		}
	}
	for _, rq := range e.rend.requests() {
		if !rq.Watermark || strings.Contains(rq.Status, "not legally certified") || strings.Contains(rq.Status, "Prepared from client data") { // registers carry no disclaimer
			t.Fatalf("render request flags %+v", rq)
		}
		for _, m := range rq.Months {
			if m.LocationID != rq.Location.ID || m.Period != rq.Period {
				t.Fatal("render received months from another location/period")
			}
		}
	}
	// item preview
	if p := c.do("GET", "/bundles/"+id+"/items/1.pdf", nil); p.Status != 200 || !bytes.HasPrefix(p.Body, []byte("%PDF")) {
		t.Fatalf("item pdf %d", p.Status)
	}
	if p := c.do("GET", "/bundles/"+id+"/items/99.pdf", nil); p.Status != 404 {
		t.Fatalf("item 99 %d", p.Status)
	}
	// download (trial)
	z := c.do("GET", "/bundles/"+id+"/download.zip", nil)
	if z.Status != 200 || z.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("download %d %s", z.Status, z.Body)
	}
	zr, err := zip.NewReader(bytes.NewReader(z.Body), int64(len(z.Body)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		names[f.Name] = b
		if strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "..") || strings.Contains(f.Name, "\\") {
			t.Fatalf("unsafe zip path %q", f.Name)
		}
		// <Client>/<YYYY-MM>/<State>/<Location>/<Act>/<NN>_<Form No> - <Register>.pdf
		if strings.HasSuffix(f.Name, ".pdf") && f.Name != bundleAdvisoryZipName && f.Name != "00_Index.pdf" && len(strings.Split(f.Name, "/")) != 5 {
			t.Fatalf("path shape %q", f.Name)
		}
	}
	// Month / State / Location / Act / file; the client is in the zip file name, not in the tree
	for _, want := range []string{"index.csv", "validation-summary.json", "00_README.txt", "00_Index.xlsx", "00_Index.pdf",
		"2026-08 August/Tamil Nadu/Chennai contractor site/Contract Labour (R&A) Act 1970/01_Form XXIII - Register of - overtime- .-workmen.pdf",
		"2026-09 September/Karnataka/Bengaluru HQ office/Karnataka Shops and Commercial Establishments Act 1961/01_Form T - Combined muster roll cum register of wages.pdf",
		"2026-08 August/Maharashtra/Pune plant/Factories Act 1948/01_Form 25 - Muster roll.pdf"} {
		if _, ok := names[want]; !ok {
			var have []string
			for n := range names {
				have = append(have, n)
			}
			t.Fatalf("zip missing %q; have %v", want, have)
		}
	}
	if _, ok := names["README.txt"]; ok {
		t.Fatal("the README is 00_README.txt")
	}
	xlsxName := "2026-08 August/Tamil Nadu/Chennai contractor site/Contract Labour (R&A) Act 1970/01_Form XXIII - Register of - overtime- .-workmen.xlsx"
	if _, ok := names[xlsxName]; ok {
		t.Fatal("spreadsheet was in the download before anyone approved it")
	}
	pdfs := 0
	var advisory []byte
	for n, b := range names {
		if n == bundleAdvisoryZipName {
			advisory = b
			continue
		}
		if strings.HasSuffix(n, ".pdf") && n != "00_Index.pdf" {
			pdfs++
		}
	}
	if pdfs != 6 {
		t.Fatalf("pdf count %d", pdfs)
	}
	if advisory != nil && !bytes.HasPrefix(advisory, []byte("%PDF")) {
		t.Fatal("advisory.pdf is not a PDF")
	}
	adv := c.do("GET", "/bundles/"+id+"/advisory.pdf", nil)
	switch adv.Status {
	case http.StatusOK:
		if !bytes.HasPrefix(adv.Body, []byte("%PDF")) {
			t.Fatal("advisory endpoint did not return a PDF")
		}
	case http.StatusServiceUnavailable:
		if !bytes.Contains(adv.Body, []byte("pdf_engine_unavailable")) {
			t.Fatalf("advisory 503 %s", adv.Body)
		}
	default:
		t.Fatalf("advisory %d %s", adv.Status, adv.Body)
	}
	// the zip is named <Client>_<Acts>_<Period>_<bdl + 4 hex of the id>.zip
	zipName := regexp.MustCompile("^" + regexp.QuoteMeta("Synthetic-Org-bundle"+"@"+"example.com") + "_CLRA-EPF-Factories-S&E_2026-08_to_2026-09_bdl([0-9a-f]{4})[.]zip$")
	if m := zipName.FindStringSubmatch(zipFileName(t, z.Header.Get("Content-Disposition"))); m == nil || m[1] != strings.TrimPrefix(id, "bdl_")[:4] {
		t.Fatalf("zip name %q for %s", z.Header.Get("Content-Disposition"), id)
	}
	// 00_Index.xlsx: one row per item (failed ones too) and per not-rendered combination
	sheet := zipMember(t, names["00_Index.xlsx"], "xl/worksheets/sheet1.xml")
	if want := 1 + 14 + len(fin["not_rendered"].([]any)); strings.Count(sheet, "<row ") != want {
		t.Fatalf("index rows %d, want %d", strings.Count(sheet, "<row "), want)
	}
	if n := strings.Count(sheet, "synthetic render failure"); n != 8 {
		t.Fatalf("failed items in the index: %d", n)
	}
	if !bytes.Contains(names["00_Index.pdf"], []byte("Month 2026-08 August")) || !bytes.Contains(names["00_Index.pdf"], []byte("(Karnataka)")) {
		t.Fatal("00_Index.pdf is not grouped by month and state")
	}
	readme := string(names["00_README.txt"])
	for _, want := range []string{"TEST MODE", "2026-08  labour_code", "14 total, 6 prepared, 8 failed", "synthetic render failure",
		"Not rendered (with reasons):", "lc-karnataka-wage-register @ Bengaluru HQ office 2026-08 — not_applicable: Pre-code state format used: Karnataka",
		"Missing-fact summary", "prepared from the client's data as supplied.", "advisory.pdf", "not the premium advisory"} {
		if !strings.Contains(readme, want) {
			t.Fatalf("README missing %q:\n%s", want, readme)
		}
	}
	rows, err := csv.NewReader(bytes.NewReader(names["index.csv"])).ReadAll()
	if err != nil || len(rows) != 15 {
		t.Fatalf("index.csv rows %d %v", len(rows), err)
	}
	// trial accounting: re-download free; 3 bundles allowed, 4th → 402
	sub := func() float64 {
		return c.do("GET", "/me", nil).json(t)["subscription"].(map[string]any)["trial"].(map[string]any)["bundles_used"].(float64)
	}
	if sub() != 1 {
		t.Fatalf("bundles_used %v", sub())
	}
	if z := c.do("GET", "/bundles/"+id+"/download.zip", nil); z.Status != 200 || sub() != 1 {
		t.Fatalf("re-download charged: %d %v", z.Status, sub())
	}
	var ids []string
	for i := 0; i < 3; i++ {
		r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2025-10", "act_codes": []string{"se"}})
		if r.Status != 202 {
			t.Fatalf("bundle %d: %d %s", i, r.Status, r.Body)
		}
		bid := r.json(t)["id"].(string)
		if c.waitBundle(bid)["status"] != "done" {
			t.Fatal("expected done")
		}
		ids = append(ids, bid)
	}
	for i, bid := range ids {
		want := 200
		if i == 2 {
			want = 402
		}
		if z := c.do("GET", "/bundles/"+bid+"/download.zip", nil); z.Status != want {
			t.Fatalf("download %d: %d %s", i, z.Status, z.Body)
		} else if want == 402 && z.json(t)["required_tier"] != "basic" {
			t.Fatalf("402 body %s", z.Body)
		}
	}
	if sub() != 3 {
		t.Fatalf("bundles_used %v", sub())
	}
	// a paid (test) entitlement unlocks it, and README of new bundles notes the test-mode entitlement
	if r := c.do("POST", "/checkout", map[string]any{"plan_id": "basic", "months": 1}); r.Status != 201 {
		t.Fatal("checkout")
	}
	if z := c.do("GET", "/bundles/"+ids[2]+"/download.zip", nil); z.Status != 200 {
		t.Fatalf("download with entitlement %d", z.Status)
	}
	// no applicable formats → 422, not a hidden 2xx
	if r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-08", "act_codes": []string{"bocw"}}); r.Status != 422 {
		t.Fatalf("empty bundle %d", r.Status)
	}
	if lst := c.do("GET", "/bundles", nil).json(t)["bundles"].([]any); len(lst) != 4 {
		t.Fatalf("bundle list %d", len(lst))
	}
}

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd": "_._etc_passwd",
		"..":               "_",
		"  a\x00b\tc  ":    "ab c",
		"Form A: x?":       "Form A_ x_",
		"":                 "_",
		".hidden":          "hidden",
	}
	for in, want := range cases {
		if got := sanitizeName(in); got != want {
			t.Errorf("sanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	e1 := newEnvAt(t, dir, clock)
	c := e1.client().mustRegister("persist@example.com")
	ds := c.sample()
	e1.http.Close()
	e1.srv.Close()
	e2 := newEnvAt(t, dir, clock)
	c2 := e2.client()
	r := c2.do("POST", "/auth/login", map[string]any{"email": "persist@example.com", "password": "correct horse battery"})
	if r.Status != 200 {
		t.Fatalf("login after restart %d", r.Status)
	}
	c2.csrf = r.json(t)["csrf"].(string)
	if r := c2.do("GET", "/datasets/"+ds, nil); r.Status != 200 {
		t.Fatalf("dataset after restart %d", r.Status)
	}
}

type paramCompliance struct{ fakeCompliance }

func (paramCompliance) Parameters(date string) []workforce.ParamUse {
	return []workforce.ParamUse{{Key: "epf.wage_ceiling", Value: "25000.00", EffectiveFrom: "2026-09-17", Provenance: workforce.Provenance{Source: "fake " + date, Status: "official_verified"}}}
}

func TestParametersDelegatesToParamLister(t *testing.T) {
	srv, err := NewServer(Config{DataDir: t.TempDir()}, newFakeLib(), &fakeRenderer{}, paramCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	e := &testEnv{t: t, srv: srv, http: httptest.NewServer(srv.Handler())}
	defer e.http.Close()
	c := e.client().mustRegister("param@example.com")
	m := c.do("GET", "/parameters?date=2026-09-20", nil).json(t)
	if m["resolution"] != "date" || !strings.Contains(fmt.Sprint(m["parameters"]), "fake 2026-09-20") {
		t.Fatalf("parameters %v", m)
	}
}
