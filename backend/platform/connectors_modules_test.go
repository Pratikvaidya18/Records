// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Vendor shells, module connectors (entitlement both ways, hand-off token,
// summary cards) and the wages module on wagebridge, against fakes only.

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interim-registers/wagebridge"
)

func TestVendorShellsAgainstFakes(t *testing.T) {
	_, c := connTestEnv(t)
	tag := connOrgTag(c.org)
	t.Setenv("RECORDS_CONN_"+tag+"_VENDOR_SECRET", "synthetic-vendor-secret")
	ref := "env:RECORDS_CONN_" + tag + "_VENDOR_SECRET"
	for _, v := range vendorShells() {
		t.Run(v.id, func(t *testing.T) {
			res := v.resources["employees"]
			if res.DocsStatus == docsNeedsSpec {
				res = restResource{Path: "/client/employees", ItemsPath: "items"}
			}
			var seenHeader http.Header
			hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "token") {
					_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "synthetic-access"})
					return
				}
				seenHeader = r.Header.Clone()
				var body any = []any{map[string]any{"code": "VS001", "nm": "Synthetic Vendor", "loc": "Bengaluru HQ office"}}
				parts := strings.Split(res.ItemsPath, ".")
				for i := len(parts) - 1; i >= 0; i-- {
					body = map[string]any{parts[i]: body}
				}
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer hs.Close()
			settings := map[string]string{"base_url": hs.URL, "tenant": "synthetic"}
			refs := map[string]string{}
			for _, f := range v.Schema() {
				switch {
				case f.Kind == "secret_ref":
					refs[f.Key] = ref
				case f.Key == "client_id" || f.Key == "username":
					settings[f.Key] = "synthetic-client"
				case f.Key == "token_url":
					settings[f.Key] = hs.URL + "/oauth/token"
				}
			}
			if v.resources["employees"].DocsStatus == docsNeedsSpec {
				b, _ := json.Marshal(map[string]restResource{"employees": res})
				settings["resources_override"] = string(b)
			}
			cfg := map[string]any{"settings": settings, "secret_refs": refs, "scopes": []string{"employees", "payroll"},
				"field_map": map[string]map[string]string{"employees": {"code": "employee_code", "nm": "name", "loc": "location_name"}}}
			if r := c.do("PUT", "/connectors/"+v.id+"/config", cfg); r.Status != http.StatusOK {
				t.Fatalf("put: %d %s", r.Status, r.Body)
			}
			// Payroll of every shell needs the vendor's specification.
			r := c.do("POST", "/connectors/"+v.id+"/sync", nil)
			if !strings.Contains(string(r.Body), "needs the vendor's API specification") {
				t.Fatalf("payroll without spec: %d %s", r.Status, r.Body)
			}
			if _, err := v.Pull(context.Background(), e2rc(c.org, settings), "payroll", ""); err == nil {
				t.Fatal("needs-spec resource pulled")
			}
			if seenHeader != nil && v.id == "greythr" && seenHeader.Get("x-greythr-domain") != "synthetic.greythr.com" {
				t.Fatalf("greytHR domain header: %v", seenHeader)
			}
			info := v.Info()
			if len(info.Endpoints) != 3 || info.Status != "shell" {
				t.Fatalf("info: %+v", info)
			}
		})
	}
}

func e2rc(org string, settings map[string]string) *connRun {
	return &connRun{orgID: org, settings: settings, secrets: map[string]string{}, client: connHTTPClient(), allowLAN: true}
}

func moduleKey(t *testing.T) ed25519.PublicKey {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 7)
	}
	t.Setenv("RECORDS_MODULE_HANDOFF_KEY", base64.StdEncoding.EncodeToString(seed))
	t.Setenv("RECORDS_MODULE_HANDOFF_KID", "test-1")
	return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
}

func subscribe(t *testing.T, e *testEnv, org, module string) {
	t.Helper()
	st, _ := e.srv.connStore()
	if err := st.mutate(func(x *connectorsState) error {
		x.Subscriptions[connKey(org, module)] = ModuleSubscription{OrgID: org, ModuleID: module, Subscribed: true, Plan: "Synthetic plan"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestModuleEntitlementPromptAndHandoff(t *testing.T) {
	e, c := connTestEnv(t)
	pub := moduleKey(t)
	// Not subscribed: a prompt, and no hand-off.
	p := c.do("GET", "/modules/prompts?need=challan", nil).json(t)
	mod := p["module"].(map[string]any)
	if mod["id"] != "payroll_challans" || mod["state"] != "not_subscribed" {
		t.Fatalf("prompt: %v", p)
	}
	pr := mod["prompt"].(map[string]any)
	if !strings.Contains(pr["subscribe_url"].(string), "module=payroll_challans") || pr["pricing_url"] == "" || len(pr["value"].([]any)) == 0 {
		t.Fatalf("prompt fields: %v", pr)
	}
	r := c.do("POST", "/modules/platform_inspections/handoff", map[string]any{"period": "2026-09"})
	if r.Status != http.StatusPaymentRequired || !strings.Contains(string(r.Body), "subscription_required") {
		t.Fatalf("unsubscribed hand-off: %d %s", r.Status, r.Body)
	}
	// Subscribed: deep link with a valid token in the fragment.
	subscribe(t, e, c.org, "platform_inspections")
	v := c.do("GET", "/modules/platform_inspections", nil).json(t)
	if v["state"] != "subscribed" || v["open"].(map[string]any)["available"] != true {
		t.Fatalf("subscribed view: %v", v)
	}
	r = c.do("POST", "/modules/platform_inspections/handoff", map[string]any{"period": "2026-09", "context": "inspection"})
	if r.Status != http.StatusOK {
		t.Fatalf("hand-off: %d %s", r.Status, r.Body)
	}
	u := r.json(t)["url"].(string)
	base, frag, ok := strings.Cut(u, "#token=")
	if !ok || strings.Contains(base, "?") || !strings.HasPrefix(base, "https://complymgmt.ai/records-handoff") {
		t.Fatalf("url %s", u)
	}
	keys := map[string]ed25519.PublicKey{"test-1": pub}
	now := e.clock.Now()
	cl, err := verifyModuleHandoff(frag, keys, "platform_inspections", now)
	if err != nil || cl.Org != c.org || cl.Per != "2026-09" || cl.Ctx != "inspection" || cl.Exp-cl.Iat != 120 {
		t.Fatalf("claims %+v %v", cl, err)
	}
	if strings.Contains(frag, "@") || strings.Contains(string(mustB64(t, strings.Split(frag, ".")[1])), "demo") {
		t.Fatal("token carries personal data")
	}
	// Published key matches.
	ks := c.do("GET", "/modules-handoff/keys", nil).json(t)["keys"].([]any)
	if ks[0].(map[string]any)["public_key"] != base64.RawURLEncoding.EncodeToString(pub) {
		t.Fatal("published key differs")
	}
	// Expiry, audience, signature and key checks.
	if _, err := verifyModuleHandoff(frag, keys, "platform_inspections", now.Add(3*time.Minute)); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err := verifyModuleHandoff(frag, keys, "payroll_challans", now); err == nil {
		t.Fatal("wrong audience accepted")
	}
	parts := strings.Split(frag, ".")
	tam := mustB64(t, parts[1])
	tam = []byte(strings.Replace(string(tam), c.org, "org_000000000000000000000000", 1))
	if _, err := verifyModuleHandoff(parts[0]+"."+base64.RawURLEncoding.EncodeToString(tam)+"."+parts[2], keys, "platform_inspections", now); err == nil {
		t.Fatal("tampered token accepted")
	}
	other := ed25519.NewKeyFromSeed(make([]byte, 32)).Public().(ed25519.PublicKey)
	if _, err := verifyModuleHandoff(frag, map[string]ed25519.PublicKey{"test-1": other}, "platform_inspections", now); err == nil {
		t.Fatal("wrong key accepted")
	}
	// Without a key: no context hand-off, a plain address instead.
	t.Setenv("RECORDS_MODULE_HANDOFF_KEY", "")
	r = c.do("POST", "/modules/platform_inspections/handoff", nil)
	if r.Status != http.StatusServiceUnavailable || !strings.Contains(string(r.Body), "plain_url") {
		t.Fatalf("no key: %d %s", r.Status, r.Body)
	}
}

func mustB64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestModuleCardsAndPlatformEntitlementAPI(t *testing.T) {
	ents := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q map[string]string
		_ = json.NewDecoder(r.Body).Decode(&q)
		_ = json.NewEncoder(w).Encode(map[string]any{"subscribed": q["module"] == "payroll_challans", "plan": "Synthetic payroll plan"})
	}))
	defer ents.Close()
	cards := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-module-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"as_of": "2026-10-18", "cards": []any{
			map[string]any{"id": "challans_due", "label": "Challans due", "value": 3, "status": "warn"},
			map[string]any{"id": "employee_list", "label": "not allowed", "value": 1}}})
	}))
	defer cards.Close()
	t.Setenv("RECORDS_PLATFORM_ENTITLEMENTS_URL", ents.URL)
	t.Setenv("RECORDS_MODULE_PAYROLL_URL", "https://payroll.example.test")
	t.Setenv("RECORDS_MODULE_PAYROLL_API_URL", cards.URL)
	t.Setenv("RECORDS_MODULE_PAYROLL_API_TOKEN", "synthetic-module-token")
	_, c := connTestEnv(t)
	v := c.do("GET", "/modules/payroll_challans", nil).json(t)
	ent := v["entitlement"].(map[string]any)
	if v["state"] != "subscribed" || ent["source"] != "platform_api" {
		t.Fatalf("platform entitlement: %v", v)
	}
	items := v["cards"].(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != "challans_due" {
		t.Fatalf("cards not filtered to the allow-list: %v", items)
	}
	if w := c.do("GET", "/modules/platform_licences", nil).json(t); w["state"] != "not_subscribed" {
		t.Fatalf("licences: %v", w["state"])
	}
}

// wagesFake is a synthetic provider: it proposes basic pay 101.00 on the
// first row. It is not a wage engine.
type wagesFake struct {
	cap  wagebridge.Capability
	seen []wagebridge.Request
}

func (f *wagesFake) Capabilities(context.Context) (wagebridge.Capability, error) { return f.cap, nil }
func (f *wagesFake) Propose(_ context.Context, q wagebridge.Request) (wagebridge.Response, error) {
	f.seen = append(f.seen, q)
	r := wagebridge.Response{RequestID: q.RequestID, SnapshotHash: q.SnapshotHash, Scope: q.Scope, Rules: q.Rules, Capability: q.Capability,
		Evidence: []string{"fixture://synthetic"}}
	if q.Mode == "restructure" {
		old := q.Rows[0].Values["basic_pay"]
		n := old
		n.Decimal = "101.00"
		r.Changes = []wagebridge.Change{{Token: q.Rows[0].Token, Field: "basic_pay", Old: old, New: n, Evidence: []string{"fixture://arbitrary"}}}
	}
	return r, nil
}

func TestWagesModuleBridgeAndManualFallback(t *testing.T) {
	e, admin := connTestEnv(t)
	// Not configured: manual three-step fallback.
	m := admin.do("GET", "/modules/wages_restructuring/restructure", nil).json(t)
	if m["mode"] != "manual" || !strings.Contains(m["manual"].(map[string]any)["workbook"].(string), "/restructure/workbook.xlsx") {
		t.Fatalf("manual: %v", m)
	}
	dsList := admin.do("GET", "/datasets", nil).json(t)["datasets"].([]any)
	ds := dsList[0].(map[string]any)
	period := ds["periods"].([]any)[0].(string)
	body := map[string]any{"dataset_id": ds["id"], "period": period}
	if r := admin.do("POST", "/modules/wages_restructuring/proposals", body); r.Status != http.StatusPaymentRequired {
		t.Fatalf("unsubscribed: %d %s", r.Status, r.Body)
	}
	subscribe(t, e, admin.org, wagesModuleID)
	if r := admin.do("POST", "/modules/wages_restructuring/proposals", body); r.Status != http.StatusConflict || !strings.Contains(string(r.Body), "manual_mode") {
		t.Fatalf("manual mode: %d %s", r.Status, r.Body)
	}
	now := e.clock.Now()
	fake := &wagesFake{cap: wagebridge.Capability{Contract: wagebridge.ContractVersion, Provider: "synthetic-only", EngineVersion: "fx-1", RuleVersion: "fx-r1",
		Jurisdiction: "fx", Category: "fx", AsOf: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), Fields: []string{"basic_pay", "gross_pay"}, Currency: "INR", MoneyScale: 2, Check: true, Restructure: true}}
	wagesProviderOverride = fake
	t.Cleanup(func() { wagesProviderOverride = nil })
	if m := admin.do("GET", "/modules/wages_restructuring/restructure", nil).json(t); m["mode"] != "bridge" {
		t.Fatalf("bridge mode: %v", m["mode"])
	}
	r := admin.do("POST", "/modules/wages_restructuring/proposals", body)
	if r.Status != http.StatusCreated {
		t.Fatalf("propose: %d %s", r.Status, r.Body)
	}
	prop := r.json(t)["proposal"].(map[string]any)
	sent, _ := json.Marshal(fake.seen)
	for _, emp := range []string{"Synthetic", "\"code\"", "employee_code", "@"} {
		if strings.Contains(string(sent), emp) {
			t.Fatalf("provider received %q", emp)
		}
	}
	id, hash := prop["id"].(string), prop["proposal_hash"].(string)
	step := map[string]any{"proposal_hash": hash}
	an := admin.do("GET", "/modules/wages_restructuring/proposals/"+id+"/analysis", nil)
	if an.Status != http.StatusOK {
		t.Fatalf("analysis: %d %s", an.Status, an.Body)
	}
	am := an.json(t)
	if am["before"] == nil || am["after"] == nil || !strings.Contains(am["after_source"].(string), "not stored") || am["esi"] == nil {
		t.Fatalf("analysis shape: %v", am)
	}
	// The maker cannot approve their own proposal.
	if r := admin.do("POST", "/modules/wages_restructuring/proposals/"+id+"/review", step); r.Status != http.StatusForbidden || !strings.Contains(string(r.Body), "maker_checker") {
		t.Fatalf("self review: %d %s", r.Status, r.Body)
	}
	rev := e.login(personaEmail("reviewer"), DemoPassword)
	if r := rev.do("POST", "/modules/wages_restructuring/proposals/"+id+"/review", step); r.Status != http.StatusOK {
		t.Fatalf("review: %d %s", r.Status, r.Body)
	}
	r = rev.do("POST", "/modules/wages_restructuring/proposals/"+id+"/apply", step)
	if r.Status != http.StatusOK {
		t.Fatalf("apply: %d %s", r.Status, r.Body)
	}
	done := r.json(t)["proposal"].(map[string]any)
	if src := admin.do("GET", "/modules/wages_restructuring/proposals/"+id+"/analysis", nil).json(t)["after_source"].(string); !strings.HasPrefix(src, "applied dataset version") {
		t.Fatalf("after apply, analysis reads %q", src)
	}
	nd := admin.do("GET", "/datasets/"+done["result_dataset_id"].(string), nil).json(t)
	if nd["parent_id"] != ds["id"] || !strings.HasPrefix(nd["provenance"].(string), "connector wages.complymgmt.ai proposal "+id) {
		t.Fatalf("new version: %v %v", nd["parent_id"], nd["provenance"])
	}
	found := false
	for _, mm := range nd["months"].([]any) {
		if mm.(map[string]any)["earnings"].(map[string]any)["basic"] == "101.00" {
			found = true
		}
	}
	if !found {
		t.Fatal("approved change not in the new version")
	}
}
