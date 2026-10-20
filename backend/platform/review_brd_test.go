// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"testing"

	"interim-registers/workforce"
)

// R12.04: an approval records the inputs it covers and is superseded when
// one changes, not only when the artefact hash changes.
func TestApprovalSupersededWhenAnInputChanges(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	ap := bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid, "note": "August"}), 201, "")
	id := ap["id"].(string)
	covers, _ := ap["covers"].(map[string]any)
	for _, key := range []string{"dataset", "mapping_template", "classification_set", "rule_release", "layout"} {
		if covers[key] == nil || covers[key] == "" {
			t.Fatalf("approval does not record %s: %v", key, covers)
		}
	}
	bExpect(t, k.rev.do("POST", "/approvals/"+id+"/decision", map[string]any{"decision": "approve", "note": "ok"}), 200, "")
	if s := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, ""); s["review_state"] != "approved" {
		t.Fatalf("state %v", s["review_state"])
	}
	// a classification decision changes the inputs: the approval is superseded
	bExpect(t, k.admin.do("PUT", "/facts/classification/special", map[string]any{"class": "wages", "note": "Policy P-1"}), 200, "")
	got := bExpect(t, k.rev.do("GET", "/approvals/"+id, nil), 200, "")
	ch, _ := got["changed_inputs"].([]any)
	if got["state"] != "superseded" || len(ch) != 1 || ch[0].(map[string]any)["input"] != "classification_set" || got["can_decide"] == true {
		t.Fatalf("superseded %v %v", got["state"], got["changed_inputs"])
	}
	if s := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, ""); s["review_state"] != "superseded" {
		t.Fatalf("subject state %v", s["review_state"])
	}
	// the same version can be requested again with the new inputs
	bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 201, "")
	// a newer dataset version supersedes it too, and a bundle built from the
	// old version can no longer be put up for approval
	ds, _ := k.e.srv.repo.Dataset(k.prep.org, k.ds)
	ds.ID, ds.ParentID, ds.SourceHash = "ds_child_test", k.ds, "sha256:child"
	if err := k.e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": k.bundle(k.admin)}), 409, "superseded_inputs")
}

// R11.06: prepared → sent (authorised) → answered → validated → resolved.
func TestRequestStates(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	b, _ := k.e.srv.repo.Bundle(k.prep.org, bid) // the fake renderer reports no missing bindings
	for i := range b.Items {
		b.Items[i].MissingByBinding = map[string]int{"emp.blood_group": 3}
	}
	if err := k.e.srv.repo.PutBundle(b); err != nil {
		t.Fatal(err)
	}
	revID := k.userID(k.rev)
	rq := bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group"}, "assignee_id": revID, "prepare": true}), 201, "")
	id := rq["id"].(string)
	if rq["status"] != "prepared" {
		t.Fatalf("status %v", rq["status"])
	}
	// the assignee does not see a draft, so cannot answer it
	bExpect(t, k.rev.do("GET", "/requests/"+id, nil), 404, "not_found")
	bExpect(t, k.rev.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{map[string]any{"index": 0, "value": "O+"}}, "submit": true}), 404, "not_found")
	sent := bExpect(t, k.admin.do("POST", "/requests/"+id+"/send", map[string]any{"note": "approved to send"}), 200, "")
	if sent["status"] != "sent" || sent["authorised_by_name"] == "" {
		t.Fatalf("sent %v", sent)
	}
	bExpect(t, k.admin.do("POST", "/requests/"+id+"/send", map[string]any{}), 409, "not_prepared")
	bExpect(t, k.rev.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{map[string]any{"index": 0, "value": "O+"}}, "submit": true}), 200, "")
	bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "resolve"}), 409, "not_validated")
	v := bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "validate", "note": "checked"}), 200, "")
	if v["status"] != "validated" {
		t.Fatalf("validated %v", v["status"])
	}
	bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "resolve"}), 409, "not_regenerated")
	r := k.prep.do("POST", "/bundles", map[string]any{"dataset_id": v["result_dataset_id"], "period_from": "2026-08", "period_to": "2026-08", "act_codes": []string{"se"}})
	if r.Status != 202 {
		t.Fatalf("bundle %d %s", r.Status, r.Body)
	}
	k.prep.waitBundle(r.json(t)["id"].(string))
	res := bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "resolve"}), 200, "")
	if res["status"] != "resolved" || res["resolved_bundle_id"] == "" {
		t.Fatalf("resolved %v", res)
	}
}

// R08.06: a paid component nobody classified raises a prepared
// classification request; validating its answer records the decision.
func TestUnknownComponentRaisesClassificationRequest(t *testing.T) {
	k := newReviewKit(t)
	r := bExpect(t, k.admin.do("POST", "/facts/classification/requests", map[string]any{"dataset_id": k.ds}), 201, "")
	rq := r["request"].(map[string]any)
	id := rq["id"].(string)
	if rq["status"] != "prepared" || rq["kind"] != "classification" {
		t.Fatalf("request %v", rq)
	}
	// asking again finds nothing new
	if again := bExpect(t, k.admin.do("POST", "/facts/classification/requests", map[string]any{"dataset_id": k.ds}), 200, ""); again["request"] != nil {
		t.Fatalf("duplicate %v", again)
	}
	bExpect(t, k.admin.do("POST", "/requests/"+id+"/send", map[string]any{}), 200, "")
	full := bExpect(t, k.admin.do("GET", "/requests/"+id, nil), 200, "")
	items := full["items"].([]any)
	assignee := k.admin
	if full["assigned_to_me"] != true {
		t.Fatalf("addressed to %v", full["assignee_name"])
	}
	bExpect(t, assignee.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{map[string]any{"index": 0, "value": "maybe"}}, "submit": true}), 422, "invalid_answers")
	key := items[0].(map[string]any)["field"].(string)[len("class."):]
	bExpect(t, assignee.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{map[string]any{"index": 0, "value": "excluded:e"}}, "submit": true}), 200, "")
	bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "validate", "note": "policy"}), 200, "")
	if c := k.e.srv.scopedClasses(k.prep.org, "")[key]; c.Class != "excluded" || c.Clause != "e" {
		t.Fatalf("decision not recorded for %s: %+v", key, c)
	}
	bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "resolve", "note": "in force"}), 200, "")
}

// R06.08: templates and component decisions belong to one client of a
// consultant; another client never sees them.
func TestClientScopedTemplatesAndClassifications(t *testing.T) {
	k := newReviewKit(t)
	srv := k.e.srv
	u, _ := srv.repo.UserByEmail(personaEmail("preparer"))
	org := orgView{ID: "org_consultant_b", Kind: "consultant", Name: "Consultant (synthetic)"}
	c1, c2 := &Entity{ID: "ent_c1", Kind: "client"}, &Entity{ID: "ent_c2", Kind: "client"}
	ctx := func(e *Entity) *authCtx { return &authCtx{User: u, Org: org, activeEntity: e} }
	for _, e := range []*Entity{c1, c2} {
		t1 := MappingTemplate{ID: "mpt_" + e.ID, OrgID: org.ID, EntityID: e.ID, Name: "Monthly payroll", Versions: []MappingVersion{{Version: 1}}, Current: 1}
		if err := srv.repo.PutMappingTemplate(t1); err != nil { // the same name in two clients
			t.Fatal(err)
		}
	}
	if err := srv.repo.PutMappingTemplate(MappingTemplate{ID: "mpt_org", OrgID: org.ID, Name: "Shared", Versions: []MappingVersion{{Version: 1}}, Current: 1}); err != nil {
		t.Fatal(err)
	}
	list, _ := srv.visibleTemplates(ctx(c1))
	if len(list) != 2 || list[0].ID != "mpt_ent_c1" || list[1].ID != "mpt_org" {
		t.Fatalf("client 1 templates %+v", list)
	}
	if _, err := srv.scopedTemplate(ctx(c2), "mpt_ent_c1"); err != ErrNotFound {
		t.Fatalf("client 2 sees client 1's template: %v", err)
	}
	_ = srv.repo.PutComponentClass(ComponentClass{OrgID: org.ID, Key: "special", Class: "wages", Note: "org"})
	_ = srv.repo.PutComponentClass(ComponentClass{OrgID: org.ID, EntityID: c1.ID, Key: "special", Class: "excluded", Clause: "e", Note: "client 1"})
	if got := srv.classificationMap(org.ID, c1.ID)["special"]; got.Class != "excluded" {
		t.Fatalf("client 1 decision %+v", got)
	}
	if got := srv.classificationMap(org.ID, c2.ID)["special"]; got.Class != "wages" {
		t.Fatalf("client 2 must use the organisation decision, got %+v", got)
	}
	if err := srv.repo.DeleteComponentClass(org.ID, c1.ID, "special"); err != nil || srv.classificationMap(org.ID, c1.ID)["special"].Class != "wages" {
		t.Fatalf("client delete %v", err)
	}
}

// Value states on the upload path (F's contract): markers become states,
// never zero, and unverified keeps its value.
func TestUploadValueStates(t *testing.T) {
	sh, _ := sheetByName("Monthly")
	raw := rawSheet{name: "Monthly", rows: [][]xcell{
		{{V: "employee_code"}, {V: "location_name"}, {V: "period"}, {V: "gross"}, {V: "net_paid"}, {V: "earn_hra"}, {V: "deduct_pf"}},
		{{V: "E1"}, {V: "Pune"}, {V: "2026-08"}, {V: "?12000"}, {V: "withheld"}, {V: "NA"}, {V: "0"}},
	}}
	el := &errList{}
	rows := readSheet(sh, raw, el)
	for _, e := range el.list {
		if e.Row != 1 { // only header notes about columns this test leaves out
			t.Fatalf("errors %+v", el.list)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("rows %d", len(rows))
	}
	r := rows[0]
	if r.vals["gross"] != "12000.00" || r.states["gross"] != workforce.ValueUnverified || r.vals["net_paid"] != "" || r.states["net_paid"] != workforce.ValueWithheld ||
		r.states["earn_hra"] != workforce.ValueNotApplicable || r.vals["deduct_pf"] != "0.00" || r.states["deduct_pf"] != "" {
		t.Fatalf("row %+v %+v", r.vals, r.states)
	}
	if valueStateField("earn_hra") != "earn.hra" || valueStateField("deduct_pf") != "deduct.pf" || valueStateField("remarks") != "" {
		t.Fatal("field keys")
	}
}
