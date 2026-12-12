// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

func (c *client) uploadTo(path string, data []byte) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "locations.xlsx")
	fw.Write(data)
	mw.Close()
	return c.raw("POST", path, &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func orgLocXLSX(t *testing.T, rows ...[]string) []byte {
	t.Helper()
	b, err := writeXLSX([]xlsxSheet{{Name: "Locations", Rows: append([][]string{locationTemplateCols}, rows...)}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCompanyDocsSettingsProfilePolicies(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("docs@example.com")
	a.sample()
	ent := orgTestItems(t, a.do("GET", "/entities", nil))[0]
	id := ent["id"].(string)
	// policies need a company code first
	if r := a.do("PUT", "/entities/"+id+"/policies", map[string]any{"data": map[string]any{"default": map[string]any{"wage_payment_due_day": 7}}}); r.Status != 422 {
		t.Fatalf("policies without code %d", r.Status)
	}
	orgMustStatus(t, a.do("PUT", "/entities/"+id, map[string]any{"name": ent["name"], "code": "abc001", "gstin": "27ABCDE1234F1Z5", "version": 1}), 200, "code")
	if r := a.do("PUT", "/entities/"+id, map[string]any{"name": ent["name"], "code": "ABC001", "gstin": "bad", "version": 2}); r.Status != 422 || !strings.Contains(string(r.Body), "GSTIN format invalid.") {
		t.Fatalf("gstin %d %s", r.Status, r.Body)
	}
	if r := a.do("POST", "/entities", map[string]any{"name": "Other", "code": "ABC001"}); r.Status != 409 || !strings.Contains(string(r.Body), "Company code already exists.") {
		t.Fatalf("dup code %d %s", r.Status, r.Body)
	}
	// profile: validation, derived facts from the data, version check
	g := a.do("GET", "/entities/"+id+"/profile", nil).json(t)
	if g["version"].(float64) != 0 || len(g["gaps"].([]any)) == 0 || g["derived"].(map[string]any)["headcount"].(float64) == 0 {
		t.Fatalf("profile get %v", g)
	}
	if r := a.do("PUT", "/entities/"+id+"/profile", map[string]any{"data": map[string]any{"industry_tags": []string{"manufacturing"}, "ag_default": "derived", "headcount_current": "many"}}); r.Status != 422 || !strings.Contains(string(r.Body), "Headcount must be a number.") {
		t.Fatalf("headcount %d %s", r.Status, r.Body)
	}
	prof := map[string]any{"industry_tags": []string{"manufacturing"}, "ag_default": "derived", "scenario_flags": []string{"multi_state"}, "headcount_current": 28, "headcount_peak": 30, "women_present": "Y", "women_count": 9,
		"wage_bands": []map[string]any{{"label": "Up to 15000", "min": 0, "max": 15000, "count": 12}}}
	orgMustStatus(t, a.do("PUT", "/entities/"+id+"/profile", map[string]any{"data": prof, "version": 0}), 200, "profile")
	if r := a.do("PUT", "/entities/"+id+"/profile", map[string]any{"data": prof, "version": 0}); r.Status != 409 {
		t.Fatalf("stale profile %d", r.Status)
	}
	if gp := a.do("GET", "/entities/"+id+"/profile", nil).json(t); len(gp["gaps"].([]any)) != 0 || gp["version"].(float64) != 1 {
		t.Fatalf("profile after save %v", gp["gaps"])
	}
	// settings
	if r := a.do("PUT", "/entities/"+id+"/settings", map[string]any{"data": map[string]any{"ag_override_policy": "not_allowed", "ag_overrides": []map[string]any{{"act_code": "clra", "government": "central", "reason": "x"}}}}); r.Status != 422 {
		t.Fatalf("override not allowed %d", r.Status)
	}
	orgMustStatus(t, a.do("PUT", "/entities/"+id+"/settings", map[string]any{"data": map[string]any{"ag_override_policy": "admin_with_reason",
		"ag_overrides":          []map[string]any{{"act_code": "clra", "government": "central", "reason": "Central PSU principal employer (synthetic)"}},
		"evidence_requirements": []map[string]any{{"item": "return_filing_ack", "required": true}}, "approvals": map[string]any{"maker_checker": true}}}), 200, "settings")
	// policies: Company_Policy_Master columns; overrides need a location code
	locs := a.do("GET", "/entities/"+id+"/locations", nil).json(t)["items"].([]any)
	first := locs[0].(map[string]any)
	if r := a.do("PUT", "/entities/"+id+"/policies", map[string]any{"data": map[string]any{"default": map[string]any{"wage_payment_due_day": 7},
		"location_overrides": []map[string]any{{"establishment_code": "NOPE", "weekly_off_pattern": "Sunday"}}}}); r.Status != 422 {
		t.Fatalf("override unknown code %d", r.Status)
	}
	lp := map[string]any{"code": "BLR01", "name": first["name"], "address": first["address"], "pin": first["pin"], "state": first["state"], "city": first["city"],
		"district": "Bengaluru Urban", "activity_type": "office", "establishment": "se", "scenario_tags": []string{}, "headcount_band": "1-9"}
	orgMustStatus(t, a.do("PUT", "/locations/"+first["id"].(string)+"/profile", lp), 200, "loc profile")
	orgMustStatus(t, a.do("PUT", "/entities/"+id+"/policies", map[string]any{"data": map[string]any{
		"default":            map[string]any{"wage_payment_due_day": 7, "weekly_off_pattern": "Sunday", "ot_rate_multiplier": 2, "leave_encashment_mode": "AnnualWindow", "annual_encashment_month": "Mar", "leave_el_days": 15},
		"location_overrides": []map[string]any{{"establishment_code": "blr01", "weekly_off_pattern": "Rotational"}}}}), 200, "policies")
	pm := orgTestItems(t, a.do("GET", "/policies/company-policy-master", nil))
	if len(pm) != 2 || pm[0]["company_code"] != "ABC001" || pm[1]["establishment_code"] != "BLR01" || pm[0]["wage_payment_due_day"].(float64) != 7 {
		t.Fatalf("policy master %v", pm)
	}
	// wage structure
	orgMustStatus(t, a.do("PUT", "/entities/"+id+"/wage-structure", map[string]any{"data": map[string]any{"basic_percent": 50,
		"heads": []map[string]any{{"salary_head": "HRA", "head_type": "Earning", "pf_includible": "Exclude", "is_regular": "Y"}}}}), 200, "wage")
	if r := a.do("PUT", "/entities/"+id+"/wage-structure", map[string]any{"data": map[string]any{"heads": []map[string]any{{"salary_head": "X", "head_type": "Bonus"}}}, "version": 1}); r.Status != 422 {
		t.Fatalf("bad head type %d", r.Status)
	}
	// every save is in the history
	acts := map[string]bool{}
	for _, h := range orgTestItems(t, a.do("GET", "/entities/"+id+"/history", nil)) {
		acts[h["action"].(string)] = true
	}
	for _, k := range []string{"profile_updated", "settings_updated", "policies_updated", "wage_structure_updated"} {
		if !acts[k] {
			t.Fatalf("history lacks %s: %v", k, acts)
		}
	}
	// another org cannot read them
	b := e.client().mustRegister("docs-b@example.com")
	if r := b.do("GET", "/entities/"+id+"/policies", nil); r.Status != 404 {
		t.Fatalf("cross-org doc %d", r.Status)
	}
	if n := len(orgTestItems(t, b.do("GET", "/policies/company-policy-master", nil))); n != 0 {
		t.Fatalf("cross-org policy master %d", n)
	}
}

func TestLocationUploadJurisdictionResolver(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("loc@example.com")
	id := orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)
	if r := a.do("GET", "/templates/locations.xlsx", nil); r.Status != 200 || len(r.Body) < 100 {
		t.Fatalf("template %d", r.Status)
	}
	// missing column, duplicate code, invalid pincode: nothing saved
	b, _ := writeXLSX([]xlsxSheet{{Name: "Locations", Rows: [][]string{{"Location Name*"}, {"x"}}}})
	if r := a.uploadTo("/entities/"+id+"/locations/upload", b); r.Status != 422 || !strings.Contains(string(r.Body), "Missing required column: Location Code.") {
		t.Fatalf("missing column %d %s", r.Status, r.Body)
	}
	bad := orgLocXLSX(t,
		[]string{"PNQ01", "Synthetic Pune office", "1 Demo Road", "411001", "", "Pune", "Pune", "office", "se", "2026-04-01", "", "10-19"},
		[]string{"PNQ01", "Synthetic Pune store", "2 Demo Road", "411002", "", "Pune", "Pune", "store", "se", "", "", ""},
		[]string{"BLR02", "Synthetic Bengaluru", "3 Demo Road", "56", "", "Bengaluru", "", "office", "se", "", "", ""})
	r := a.uploadTo("/entities/"+id+"/locations/upload", bad)
	if r.Status != 422 || !strings.Contains(string(r.Body), `Locations row 3, Location Code: duplicate location code \"PNQ01\" (also on row 2)`) || !strings.Contains(string(r.Body), `Locations row 4, Pincode: pincode \"56\" is not valid`) {
		t.Fatalf("bad upload %d %s", r.Status, r.Body)
	}
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 0 {
		t.Fatalf("partial save %d", n)
	}
	good := orgLocXLSX(t,
		[]string{"PNQ01", "Synthetic Pune office", "1 Demo Road", "411001", "", "Pune", "Pune", "office", "se", "2026-04-01", "", "10-19"},
		[]string{"CHN01", "Synthetic Chennai site", "2 Demo Road", "600032", "Tamil Nadu", "Chennai", "Chennai", "project", "other", "", "contractor", ""})
	up := orgMustStatus(t, a.uploadTo("/entities/"+id+"/locations/upload", good), 201, "upload")
	if up["message"] != "Locations uploaded. Confirm jurisdiction mapping next." {
		t.Fatalf("upload message %v", up["message"])
	}
	rows := orgTestItems(t, a.do("GET", "/entities/"+id+"/locations", nil))
	var pune, chn map[string]any
	for _, x := range rows {
		if x["profile"].(map[string]any)["code"] == "PNQ01" {
			pune = x
		} else {
			chn = x
		}
	}
	if pune["state"] != "Maharashtra" { // resolved from the pincode
		t.Fatalf("state from pin %v", pune["state"])
	}
	if !contains(orgAnyStrings(chn["establishment_types"]), "contractor_site") {
		t.Fatalf("scenario tag -> establishment types %v", chn["establishment_types"])
	}
	// jurisdiction: suggestion, accept, override
	j := pune["jurisdiction_suggestion"].(map[string]any)
	if j["confidence"].(float64) == 0 || !strings.Contains(j["basis"].(string), "not loaded") {
		t.Fatalf("suggestion %v", j)
	}
	acc := orgMustStatus(t, a.do("POST", "/locations/"+pune["id"].(string)+"/jurisdiction", map[string]any{"action": "accept"}), 200, "accept")
	if acc["profile"].(map[string]any)["jurisdiction"].(map[string]any)["status"] != "accepted" {
		t.Fatalf("accept %v", acc["profile"])
	}
	if r := a.do("POST", "/locations/"+chn["id"].(string)+"/jurisdiction", map[string]any{"action": "override", "state": "Tamil Nadu"}); r.Status != 422 {
		t.Fatalf("override without office %d", r.Status)
	}
	orgMustStatus(t, a.do("POST", "/locations/"+chn["id"].(string)+"/jurisdiction", map[string]any{"action": "override", "state": "Tamil Nadu", "district": "Chennai", "office": "Synthetic Labour Office, Guindy", "circle": "Circle 3"}), 200, "override")
	js := a.do("GET", "/jurisdictions", nil).json(t)
	if c := js["counts"].(map[string]any); c["accepted"].(float64) != 1 || c["overridden"].(float64) != 1 {
		t.Fatalf("jurisdiction counts %v", c)
	}
	// resolver: an upload with an unknown code is recorded; an alias resolves it
	payroll := func(loc string) []byte {
		b, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: [][]string{{"employee_code", "name", "location_name"}, {"E1", "Synthetic One", loc}}},
			{Name: "Monthly", Rows: [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"}, {"E1", loc, "2026-09", "26", "20000.00", "0.00", "20000.00"}}}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if r := a.upload("p.xlsx", payroll("PUNE-HO")); r.Status != 422 || !strings.Contains(string(r.Body), "unknown location") {
		t.Fatalf("unknown loc upload %d %s", r.Status, r.Body)
	}
	res := a.do("GET", "/location-resolver", nil).json(t)
	un := res["unresolved"].([]any)
	if len(un) != 1 || un[0].(map[string]any)["raw_code"] != "PUNE-HO" {
		t.Fatalf("unresolved %v", un)
	}
	orgMustStatus(t, a.do("POST", "/location-aliases", map[string]any{"raw_code": "PUNE-HO", "location_id": pune["id"]}), 201, "alias")
	if r := a.do("POST", "/location-aliases", map[string]any{"raw_code": "pune ho", "location_id": chn["id"]}); r.Status != 409 {
		t.Fatalf("duplicate alias %d", r.Status)
	}
	if n := len(a.do("GET", "/location-resolver", nil).json(t)["unresolved"].([]any)); n != 0 {
		t.Fatalf("still unresolved %d", n)
	}
	// the location code also resolves in uploads
	tested := a.do("GET", "/location-resolver?test=PNQ01,nowhere", nil).json(t)["tested"].([]any)
	if tested[0].(map[string]any)["resolved"] != true || tested[1].(map[string]any)["resolved"] != false {
		t.Fatalf("tested %v", tested)
	}
	// the location code and the saved alias both resolve in uploads
	for _, v := range []string{"PNQ01", "PUNE-HO"} {
		if r := a.upload("p.xlsx", payroll(v)); r.Status != 201 {
			t.Fatalf("upload by %s: %d %s", v, r.Status, r.Body)
		}
	}
	// isolation
	b2 := e.client().mustRegister("loc-b@example.com")
	if r := b2.do("GET", "/locations/"+pune["id"].(string)+"/profile", nil); r.Status != 404 {
		t.Fatalf("cross-org location profile %d", r.Status)
	}
	if n := len(b2.do("GET", "/location-resolver", nil).json(t)["aliases"].([]any)); n != 0 {
		t.Fatalf("cross-org aliases %d", n)
	}
}

func TestTenantCreateAndSwitch(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("ten@example.com")
	home := a.org
	ts := orgTestItems(t, a.do("GET", "/tenants", nil))
	if len(ts) != 1 || ts[0]["current"] != true || ts[0]["home"] != true {
		t.Fatalf("tenants %v", ts)
	}
	if r := a.do("POST", "/tenants", map[string]any{"name": "", "billing_mode": "tenant"}); r.Status != 422 || !strings.Contains(string(r.Body), "Group name is required.") {
		t.Fatalf("empty group %d", r.Status)
	}
	g := orgMustStatus(t, a.do("POST", "/tenants", map[string]any{"name": "Synthetic Group Two", "billing_mode": "company"}), 201, "create group")
	gid := g["org"].(map[string]any)["id"].(string)
	if len(orgTestItems(t, a.do("GET", "/tenants", nil))) != 2 {
		t.Fatal("new group not listed")
	}
	// switch: lists now come from the new group; switch back
	a.do("POST", "/locations", map[string]any{"name": "Home site", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}})
	orgMustStatus(t, a.do("PUT", "/me/tenant", map[string]any{"org_id": gid}), 200, "switch")
	me := a.do("GET", "/me", nil).json(t)
	if me["org"].(map[string]any)["id"] != gid || me["role"] != "group_admin" {
		t.Fatalf("me after switch %v", me["org"])
	}
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 0 {
		t.Fatalf("new group sees %d locations", n)
	}
	if len(orgTestItems(t, a.do("GET", "/entities", nil))) != 1 {
		t.Fatal("new group has no default entity")
	}
	orgMustStatus(t, a.do("PUT", "/me/tenant", map[string]any{"org_id": home}), 200, "switch back")
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 1 {
		t.Fatalf("home sees %d locations", n)
	}
	// someone else cannot switch into it
	b := e.client().mustRegister("ten-b@example.com")
	if r := b.do("PUT", "/me/tenant", map[string]any{"org_id": gid}); r.Status != 404 {
		t.Fatalf("foreign switch %d", r.Status)
	}
	// a read-only role cannot create groups
	if !roleTable["company_admin"].hasCap("tenant.create") || roleTable["auditor"].hasCap("tenant.create") {
		t.Fatal("tenant.create caps")
	}
	_ = http.StatusOK
}

func (d roleDef) hasCap(c string) bool { return contains(d.Caps, c) }
