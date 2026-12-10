// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/url"
	"strings"
	"testing"
)

// An owner-master calendar item must offer the workbench form the owner's
// reference names for that return, so a client can open the direct-entry
// workbench from the item (gap 5 of the returns paths check).
func TestMasterCalendarItemLinksWorkbenchForm(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	cal := svcStatus(t, admin.do("GET", "/returns?from=2026-01&to=2027-03", nil), 200, "calendar")
	found := 0
	for _, it := range cal["items"].([]any) {
		x := it.(map[string]any)
		name, _ := x["obligation"].(string)
		if x["origin"] != "returns_master" || x["state"] != "Maharashtra" || !strings.HasSuffix(name, "S&E Return (Form P)") {
			continue
		}
		ws := svcStatus(t, admin.do("GET", "/returns/"+x["id"].(string)+"/workspace", nil), 200, "workspace")
		forms, _ := ws["workbench_forms"].([]any)
		if len(forms) != 1 || forms[0] != "MH-SE-R" {
			t.Fatalf("%s %v: workbench_forms %v, want [MH-SE-R]", name, x["period"], forms)
		}
		found++
	}
	if found == 0 {
		t.Fatalf("no Maharashtra Form P master item in the window")
	}
}

// Searching the owner's reference by the Act's short key (CLRA, OSH) finds
// the rows; before, only the long Act title matched (gap 11).
func TestReferenceSearchMatchesActKey(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	res := svcStatus(t, admin.do("GET", "/workbench/reference?q="+url.QueryEscape("clra"), nil), 200, "reference")
	if res["matched"].(float64) == 0 {
		t.Fatalf("q=clra matched nothing: %v", res["matched"])
	}
	for _, m := range res["items"].([]any) {
		x := m.(map[string]any)
		hay := strings.ToLower(x["return_name"].(string) + " " + x["applicable_act"].(string) + " " + x["form_id"].(string) + " " + x["act_key"].(string))
		if !strings.Contains(hay, "clra") {
			t.Fatalf("row does not match: %v", x)
		}
	}
}
