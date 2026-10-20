// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// learnCSV is clientCSV with a header no source knows ("Zqx Base").
var learnCSV = strings.Replace(clientCSV, "Basic Pay", "Zqx Base", 1)

func learnMappings(base string) map[string]string {
	return map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Father's Name": "father_or_spouse", "Branch": "location_name",
		"Salary Month": "period", "Zqx Base": base, "HRA": "earn_hra", "Paid Days": "days_payable", "Gross Salary": "gross",
		"Total Deductions": "total_deductions", "Net Pay": "net_paid", "Remarks (client)": ""}
}

func learnedSynonym(t *testing.T, c *client, label string) map[string]any {
	t.Helper()
	for _, x := range bExpect(t, c.do("GET", "/mapping/synonyms?origin=learned", nil), 200, "")["synonyms"].([]any) {
		if m := x.(map[string]any); m["label"] == label {
			return m
		}
	}
	return nil
}

func TestLearnedSynonymsFromManualChoices(t *testing.T) {
	k := newReviewKit(t)
	col := func(up map[string]any, h string) map[string]any { return bCols(t, up)[h] }
	up := bExpect(t, learnTick(k).mapUpload("learn.csv", []byte(learnCSV), nil), 201, "")
	if x := col(up, "Zqx Base"); x["status"] != "unresolved" {
		t.Fatalf("first upload %v", x)
	}
	conv := bExpect(t, learnTick(k).do("POST", "/mapping/uploads/"+up["id"].(string)+"/convert", map[string]any{"mappings": learnMappings("earn_basic")}), 201, "")
	l := conv["learned"].(map[string]any)
	if l["new"].(float64) < 3 || !strings.Contains(l["note"].(string), "new mapping(s) for next time") {
		t.Fatalf("learned %v", l)
	}
	// unmatched header, ambiguous header and ignored column now lead
	up2 := bExpect(t, learnTick(k).mapUpload("learn2.csv", []byte(learnCSV), nil), 201, "")
	x := col(up2, "Zqx Base")
	if x["target"] != "earn_basic" || x["source"] != "synonym" || x["status"] != "proposed" || !strings.Contains(x["rationale"].(string), "Learned from your earlier choice") ||
		!strings.Contains(x["rationale"].(string), "confirmed once") || x["confidence"].(float64) != 0.85 {
		t.Fatalf("learned proposal %v", x)
	}
	if x := col(up2, "Paid Days"); x["target"] != "days_payable" || x["source"] != "synonym" {
		t.Fatalf("ambiguous header not learned %v", x)
	}
	if x := col(up2, "Remarks (client)"); x["status"] != "unused" || x["source"] != "synonym" {
		t.Fatalf("ignore not learned %v", x)
	}
	syn := learnedSynonym(t, k.prep, "zqx base")
	if syn == nil || syn["origin"] != "learned" || !strings.HasPrefix(syn["provenance"].(string), "learned from ") || !strings.Contains(syn["provenance"].(string), "session "+up["id"].(string)) {
		t.Fatalf("learned synonym %v", syn)
	}
	// confirming raises the confidence and the count
	bExpect(t, learnTick(k).do("POST", "/mapping/uploads/"+up2["id"].(string)+"/convert", map[string]any{"mappings": learnMappings("earn_basic")}), 201, "")
	up3 := bExpect(t, learnTick(k).mapUpload("learn3.csv", []byte(learnCSV), nil), 201, "")
	if x := col(up3, "Zqx Base"); !strings.Contains(x["rationale"].(string), "confirmed 2 times") || x["confidence"].(float64) <= 0.85 {
		t.Fatalf("confirmation %v", x)
	}
	// an override switches the leading field and keeps the history
	conv3 := bExpect(t, learnTick(k).do("POST", "/mapping/uploads/"+up3["id"].(string)+"/convert", map[string]any{"mappings": learnMappings("earn_special")}), 201, "")
	switched := false
	for _, it := range conv3["learned"].(map[string]any)["items"].([]any) {
		if m := it.(map[string]any); m["label"] == "zqx base" && m["action"] == "switched" {
			switched = true
		}
	}
	if !switched {
		t.Fatalf("override not switched: %v", conv3["learned"])
	}
	up4 := bExpect(t, learnTick(k).mapUpload("learn4.csv", []byte(learnCSV), nil), 201, "")
	if x := col(up4, "Zqx Base"); x["target"] != "earn_special" || x["source"] != "synonym" {
		t.Fatalf("override %v", x)
	}
	syn = learnedSynonym(t, k.prep, "zqx base")
	if h := syn["history"].([]any); len(h) != 3 || h[0].(map[string]any)["target"] != "earn_basic" || h[2].(map[string]any)["target"] != "earn_special" {
		t.Fatalf("history %v", syn["history"])
	}
	// edit, then forget
	id := syn["id"].(string)
	bExpect(t, k.prep.do("PUT", "/mapping/synonyms/"+id, map[string]any{"target": "nonsense"}), 400, "invalid_target")
	bExpect(t, k.audit.do("PUT", "/mapping/synonyms/"+id, map[string]any{"target": "earn_da"}), 403, "forbidden")
	bExpect(t, k.prep.do("PUT", "/mapping/synonyms/"+id, map[string]any{"target": "earn_da"}), 200, "")
	if x := col(bExpect(t, k.prep.do("GET", "/mapping/uploads/"+up4["id"].(string), nil), 200, ""), "Zqx Base"); x["target"] != "earn_da" {
		t.Fatalf("edit %v", x)
	}
	bExpect(t, k.prep.do("DELETE", "/mapping/synonyms/"+id, nil), 200, "")
	if x := col(bExpect(t, k.prep.do("GET", "/mapping/uploads/"+up4["id"].(string), nil), 200, ""), "Zqx Base"); x["status"] != "unresolved" || x["source"] != "none" {
		t.Fatalf("forget %v", x)
	}
	// manual synonyms are listed apart from learned ones
	for _, s := range bExpect(t, k.prep.do("GET", "/mapping/synonyms?origin=manual", nil), 200, "")["synonyms"].([]any) {
		if s.(map[string]any)["origin"] != "manual" {
			t.Fatalf("manual filter %v", s)
		}
	}
}

// Two files staged before either was converted, choosing different fields
// for one header within the window, make the learned synonym ambiguous.
func TestLearnedSynonymConflictBecomesAmbiguous(t *testing.T) {
	k := newReviewKit(t)
	csv := strings.Replace(clientCSV, "Basic Pay", "Wxy Comp", 1)
	m := func(base string) map[string]string {
		x := learnMappings(base)
		delete(x, "Zqx Base")
		x["Wxy Comp"] = base
		x["Remarks (client)"] = "remarks"
		return x
	}
	a := bExpect(t, learnTick(k).mapUpload("a.csv", []byte(csv), nil), 201, "")
	b := bExpect(t, learnTick(k).mapUpload("b.csv", []byte(csv), nil), 201, "")
	bExpect(t, learnTick(k).do("POST", "/mapping/uploads/"+a["id"].(string)+"/convert", map[string]any{"mappings": m("earn_basic")}), 201, "")
	bExpect(t, learnTick(k).do("POST", "/mapping/uploads/"+b["id"].(string)+"/convert", map[string]any{"mappings": m("earn_special")}), 201, "")
	c := bExpect(t, learnTick(k).mapUpload("c.csv", []byte(csv), nil), 201, "")
	x := bCols(t, c)["Wxy Comp"]
	cands, _ := x["candidates"].([]any)
	if x["status"] != "ambiguous" || x["source"] != "synonym" || len(cands) != 2 || cands[0] != "earn_basic" || cands[1] != "earn_special" {
		t.Fatalf("conflict %v", x)
	}
	// choosing after being asked resolves it
	conv := bExpect(t, learnTick(k).do("POST", "/mapping/uploads/"+c["id"].(string)+"/convert", map[string]any{"mappings": m("earn_special")}), 201, "")
	if !strings.Contains(strings.Join(learnActions(conv), ","), "wxy comp:resolved") {
		t.Fatalf("resolve %v", conv["learned"])
	}
	d := bExpect(t, learnTick(k).mapUpload("d.csv", []byte(csv), nil), 201, "")
	if x := bCols(t, d)["Wxy Comp"]; x["target"] != "earn_special" || x["status"] != "proposed" {
		t.Fatalf("resolved %v", x)
	}
}

func learnActions(conv map[string]any) []string {
	var out []string
	for _, it := range conv["learned"].(map[string]any)["items"].([]any) {
		m := it.(map[string]any)
		out = append(out, m["label"].(string)+":"+m["action"].(string))
	}
	return out
}

// A consultant's learned choices for one client never lead another
// client's mapping; another tenant never sees them.
func TestLearnedSynonymsPerClientAndTenantIsolation(t *testing.T) {
	k := newReviewKit(t)
	srv := k.e.srv
	u, err := srv.repo.UserByEmail(personaEmail("preparer"))
	if err != nil {
		t.Fatal(err)
	}
	org := orgView{ID: "org_consultant_test", Kind: "consultant", Name: "Consultant (synthetic)"}
	client1, client2 := &Entity{ID: "ent_client_1", Kind: "client"}, &Entity{ID: "ent_client_2", Kind: "client"}
	ctx := func(e *Entity) *authCtx { return &authCtx{User: u, Org: org, activeEntity: e} }
	ms := MappingSession{ID: "map_test_1", OrgID: org.ID, Headers: []string{"Qrs Wage"}, Cells: [][]mapCell{{{V: "10"}}}, CreatedAt: srv.now().Add(-time.Minute)}
	p := mapProposal{Header: "Qrs Wage", Status: "unresolved", Source: "none"}
	if _, ok := srv.learnChoice(ctx(client1), ms, p, "earn_basic", false, false); !ok {
		t.Fatal("learn failed")
	}
	view := func(a *authCtx) mapProposal {
		v, e := srv.mappingView(a, ms, "")
		if e != nil {
			t.Fatal(e)
		}
		return v["columns"].([]mapProposal)[0]
	}
	if got := view(ctx(client1)); got.Target != "earn_basic" || got.Source != "synonym" {
		t.Fatalf("client 1 %v", got)
	}
	if got := view(ctx(client2)); got.Source != "none" {
		t.Fatalf("client 2 sees client 1's choice: %v", got)
	}
	if got := view(ctx(nil)); got.Source != "none" {
		t.Fatalf("org-wide scope sees a client's choice: %v", got)
	}
	// client 2 learns its own field for the same header
	if _, ok := srv.learnChoice(ctx(client2), ms, p, "earn_special", false, false); !ok {
		t.Fatal("learn client 2")
	}
	if a, b := view(ctx(client1)).Target, view(ctx(client2)).Target; a != "earn_basic" || b != "earn_special" {
		t.Fatalf("per-client targets %s %s", a, b)
	}
	// the demo company tenant sees nothing of the consultant's learning
	up := bExpect(t, learnTick(k).mapUpload("iso.csv", []byte("Qrs Wage,Emp No\n10,E1\n"), nil), 201, "")
	if x := bCols(t, up)["Qrs Wage"]; x["source"] != "none" {
		t.Fatalf("cross-tenant leak %v", x)
	}
	if l := bExpect(t, k.prep.do("GET", "/mapping/synonyms", nil), 200, ""); strings.Contains(string(learnJSON(l)), "qrs wage") {
		t.Fatal("cross-tenant synonym listed")
	}
}

// A pair learned by enough organisations becomes a candidate; only an
// approved one reaches other tenants, with reviewed provenance.
func TestLearnedSynonymPromotionGoverned(t *testing.T) {
	t.Setenv("RECORDS_SYNONYM_PROMOTION_MIN_ORGS", "2")
	k := newReviewKit(t)
	srv := k.e.srv
	if err := srv.SeedPlatform(); err != nil {
		t.Fatal(err)
	}
	checker := k.e.login("checker.demo@records.example", DemoPassword)
	author := k.e.login("author.demo@records.example", DemoPassword)
	put := func(org string) {
		t.Helper()
		now := srv.now()
		x := Synonym{ID: newID("syn_"), OrgID: org, Label: "zzq learned pay", Target: "earn_basic", CreatedAt: now, Sharing: "private", Origin: "learned",
			Confirmations: 1, Confidence: 0.85, History: []SynonymChoice{{Target: "earn_basic", At: now, Via: "convert"}}}
		if err := srv.repo.PutSynonym(x); err != nil {
			t.Fatal(err)
		}
	}
	id := promotionID("zzq learned pay", "earn_basic")
	tenantSees := func() map[string]any {
		up := bExpect(t, learnTick(k).mapUpload("p.csv", []byte("ZZQ Learned Pay,Emp No\n10,E1\n"), nil), 201, "")
		return bCols(t, up)["ZZQ Learned Pay"]
	}
	put("org_tenant_one_test")
	if l := bExpect(t, checker.do("GET", "/admin/header-dictionary/candidates", nil), 200, ""); strings.Contains(string(learnJSON(l)), "zzq") {
		t.Fatal("below-threshold pair listed")
	}
	bExpect(t, checker.do("POST", "/admin/header-dictionary/candidates/"+id+"/approve", nil), 409, "below_threshold")
	bExpect(t, checker.do("POST", "/admin/header-dictionary/candidates/hdc_0000000000000000/approve", nil), 404, "not_found")
	if x := tenantSees(); x["source"] != "none" {
		t.Fatalf("leak before approval %v", x)
	}
	put("org_tenant_two_test")
	l := bExpect(t, checker.do("GET", "/admin/header-dictionary/candidates", nil), 200, "")
	raw := string(learnJSON(l))
	if !strings.Contains(raw, `"org_count":2`) || !strings.Contains(raw, `"eligible":true`) || strings.Contains(raw, "org_tenant_") {
		t.Fatalf("candidates %s", raw)
	}
	if x := tenantSees(); x["source"] != "none" {
		t.Fatalf("leak before approval %v", x)
	}
	bExpect(t, k.prep.do("GET", "/admin/header-dictionary/candidates", nil), 403, "forbidden")
	bExpect(t, author.do("POST", "/admin/header-dictionary/candidates/"+id+"/approve", nil), 403, "forbidden")
	t.Setenv("RECORDS_SYNONYM_PROMOTION_MIN_ORGS", "3")
	bExpect(t, checker.do("POST", "/admin/header-dictionary/candidates/"+id+"/approve", nil), 409, "below_threshold")
	t.Setenv("RECORDS_SYNONYM_PROMOTION_MIN_ORGS", "2")
	ok := bExpect(t, checker.do("POST", "/admin/header-dictionary/candidates/"+id+"/approve", nil), 200, "")
	if ok["decision"] != "promoted" || !strings.HasPrefix(ok["provenance"].(string), "promoted from tenant usage, reviewed by ") {
		t.Fatalf("approve %v", ok)
	}
	bExpect(t, checker.do("POST", "/admin/header-dictionary/candidates/"+id+"/approve", nil), 409, "already_decided")
	x := tenantSees()
	if x["target"] != "earn_basic" || x["source"] != "records_dictionary" || !strings.Contains(x["rationale"].(string), "promoted from tenant usage, reviewed by") ||
		strings.Contains(x["rationale"].(string), "org_tenant_") {
		t.Fatalf("after approval %v", x)
	}
}

func learnJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// learnTick moves the test clock on, as real uploads and conversions are
// apart in time (the learned proposal counts as seen only if it is older
// than the staged file).
func learnTick(k *reviewKit) *client {
	k.e.clock.Advance(time.Minute)
	return k.prep
}
