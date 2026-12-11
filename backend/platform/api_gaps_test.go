// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
)

// Item 4 (11 Dec 2026): sign-out from a tab that holds the token of an
// earlier sign-in (same cookie jar) must work when the browser says the
// request is same-origin; a cross-site or header-less request without the
// right token is still refused.
func TestLogoutWithStaleTokenIsSameOriginOnly(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("logout.stale@example.com")
	stale := c.csrf
	// a second sign-in on the same cookie jar rotates the session token
	r := c.do("POST", "/auth/login", map[string]any{"email": "logout.stale@example.com", "password": "correct horse battery"})
	if r.Status != 200 {
		t.Fatalf("login %d %s", r.Status, r.Body)
	}
	fresh := r.json(t)["csrf"].(string)
	if fresh == stale {
		t.Fatal("expected a new token on the second sign-in")
	}
	hdr := func(extra map[string]string) map[string]string {
		h := map[string]string{"X-CSRF-Token": stale}
		for k, v := range extra {
			h[k] = v
		}
		return h
	}
	// stale token, no browser same-origin evidence: refused, session kept
	if r := c.raw("POST", "/auth/logout", nil, "", hdr(nil)); r.Status != http.StatusForbidden {
		t.Fatalf("stale token, no origin: %d", r.Status)
	}
	// cross-site: refused
	if r := c.raw("POST", "/auth/logout", nil, "", hdr(map[string]string{"Sec-Fetch-Site": "cross-site"})); r.Status != http.StatusForbidden {
		t.Fatalf("cross-site: %d", r.Status)
	}
	if r := c.raw("POST", "/auth/logout", nil, "", hdr(map[string]string{"Origin": "https://evil.example"})); r.Status != http.StatusForbidden {
		t.Fatalf("foreign origin: %d", r.Status)
	}
	if r := c.do("GET", "/me", nil); r.Status != 200 {
		t.Fatalf("session lost by a refused logout: %d", r.Status)
	}
	// same-origin: signs out
	if r := c.raw("POST", "/auth/logout", nil, "", hdr(map[string]string{"Sec-Fetch-Site": "same-origin"})); r.Status != http.StatusNoContent {
		t.Fatalf("same-origin logout: %d %s", r.Status, r.Body)
	}
	if r := c.do("GET", "/me", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("session kept after logout: %d", r.Status)
	}
	// other mutating routes still need the exact token even when same-origin
	c2 := e.client().mustRegister("logout.other@example.com")
	if r := c2.raw("POST", "/locations", strings.NewReader("{}"), "application/json", map[string]string{"X-CSRF-Token": "wrong", "Sec-Fetch-Site": "same-origin"}); r.Status != http.StatusForbidden {
		t.Fatalf("same-origin does not replace the token elsewhere: %d", r.Status)
	}
}

// Item 10: record an engagement through the API (POST), read it back (GET).
func TestEngagementCreateAndRead(t *testing.T) {
	e := seeded(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	nc := orgMustStatus(t, adm.do("POST", "/clients", map[string]any{"name": "Synthetic Engagement API Pvt Ltd", "code": "ENGAPI1", "legal_form": "private_limited", "state": "Maharashtra"}), 201, "create client")
	cid := nc["client"].(map[string]any)["id"].(string)
	orgMustStatus(t, adm.do("GET", "/clients/"+cid+"/engagement", nil), 404, "no engagement yet")
	body := map[string]any{"scope": "Monthly registers and returns", "services": []string{"registers", "returns"}, "start_date": "2026-11-01", "end_date": "2027-03-31",
		"client_contacts": []map[string]string{{"name": "Synthetic Contact", "email": "c@client.example"}}}
	orgMustStatus(t, adm.do("POST", "/clients/"+cid+"/engagement", map[string]any{"scope": "x"}), 422, "invalid engagement")
	got := orgMustStatus(t, adm.do("POST", "/clients/"+cid+"/engagement", body), 201, "create engagement")
	if got["version"].(float64) != 1 || got["status"] == nil || got["scope"] != "Monthly registers and returns" || len(got["services"].([]any)) != 2 {
		t.Fatalf("created engagement %v", got)
	}
	read := orgMustStatus(t, adm.do("GET", "/clients/"+cid+"/engagement", nil), 200, "read engagement")
	if read["version"].(float64) != 1 || read["start_date"] != "2026-11-01" || read["end_date"] != "2027-03-31" {
		t.Fatalf("read engagement %v", read)
	}
	if r := adm.do("POST", "/clients/"+cid+"/engagement", body); r.Status != 409 || !strings.Contains(string(r.Body), "engagement_exists") {
		t.Fatalf("second create %d %s", r.Status, r.Body)
	}
	// update still goes through PUT with the version
	body["version"] = 1
	body["scope"] = "Monthly registers, returns and notices"
	up := orgMustStatus(t, adm.do("PUT", "/clients/"+cid+"/engagement", body), 200, "update engagement")
	if up["version"].(float64) != 2 {
		t.Fatalf("updated engagement %v", up)
	}
	// a preparer without client.manage cannot create
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	if r := prep.do("POST", "/clients/"+cid+"/engagement", body); r.Status != 403 {
		t.Fatalf("preparer create %d", r.Status)
	}
	// the history records the creation
	hist := orgMustStatus(t, adm.do("GET", "/entities/"+cid+"/history", nil), 200, "history")
	if len(orgTestItems(t, adm.do("GET", "/entities/"+cid+"/history", nil))) == 0 {
		t.Fatalf("no history %v", hist)
	}
}

// Items 12 and 14: GET /contracts/{id} returns the shape the contract detail
// page reads, and the contract API accepts the CLRA licence number and expiry.
func TestContractDetailShapeAndLicenceExpiry(t *testing.T) {
	e := newEnv(t)
	c := e.client().registerKind("ctr-expiry@example.com", "contractor")
	loc := orgMustStatus(t, c.do("POST", "/locations", map[string]any{"name": "Synthetic site", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"commercial"}}), 201, "site")
	in := map[string]any{"principal_employer_name": "Synthetic PE Ltd", "principal_employer_address": "Synthetic address 1", "location_id": loc["id"], "work_order": "WO-9",
		"start_date": "2026-01-01", "end_date": "2027-12-31", "headcount_cap": 3, "licences": map[string]string{"clra_licence": "SYN-L-9"}, "licence_expiry": "2027-06-30"}
	bad := map[string]any{}
	for k, v := range in {
		bad[k] = v
	}
	bad["licence_expiry"] = "30/06/2027"
	orgMustStatus(t, c.do("POST", "/contracts", bad), 422, "bad expiry")
	made := orgMustStatus(t, c.do("POST", "/contracts", in), 201, "create")
	id := made["id"].(string)
	if made["licence_expiry"] != "2027-06-30" || made["licences"].(map[string]any)["clra_licence"] != "SYN-L-9" {
		t.Fatalf("created %v", made)
	}
	got := orgMustStatus(t, c.do("GET", "/contracts/"+id, nil), 200, "detail")
	for _, k := range []string{"id", "version", "principal_employer_name", "principal_employer_address", "location_id", "work_order", "nature_of_work", "start_date", "end_date",
		"licences", "licence_expiry", "headcount_cap", "status", "location_name", "location_city", "employer_name", "assigned", "assigned_period", "overlaps", "issues"} {
		if _, ok := got[k]; !ok && k != "nature_of_work" {
			t.Errorf("contract detail lacks %q: %v", k, got)
		}
	}
	if got["status"] != "active" && got["status"] != "upcoming" && got["status"] != "expired" {
		t.Errorf("status %v", got["status"])
	}
	// an update that does not send licence_expiry keeps it
	up := map[string]any{}
	for k, v := range in {
		up[k] = v
	}
	delete(up, "licence_expiry")
	up["version"] = made["version"]
	up["work_order"] = "WO-9B"
	upd := orgMustStatus(t, c.do("PUT", "/contracts/"+id, up), 200, "update without expiry")
	if upd["licence_expiry"] != "2027-06-30" {
		t.Fatalf("expiry wiped by an update that did not send it: %v", upd)
	}
	// an expired licence is raised as an issue; an empty value clears it
	up["version"] = upd["version"]
	up["licence_expiry"] = "2020-01-31"
	upd = orgMustStatus(t, c.do("PUT", "/contracts/"+id, up), 200, "expired")
	if !strings.Contains(strings.Join(orgAnyStrings(upd["issues"]), "|"), "expired") {
		got = orgMustStatus(t, c.do("GET", "/contracts/"+id, nil), 200, "detail again")
		if !strings.Contains(strings.Join(orgAnyStrings(got["issues"]), "|"), "expired") {
			t.Fatalf("no expired-licence issue: %v", got["issues"])
		}
	}
	up["version"] = upd["version"]
	up["licence_expiry"] = ""
	upd = orgMustStatus(t, c.do("PUT", "/contracts/"+id, up), 200, "clear")
	if v, ok := upd["licence_expiry"]; ok && v != "" {
		t.Fatalf("expiry not cleared: %v", upd)
	}
}
