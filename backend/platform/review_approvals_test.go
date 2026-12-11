// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/render"
)

// ---------- helpers (workstream B tests) ----------

type reviewKit struct {
	e                       *testEnv
	admin, prep, rev, audit *client
	ds                      string
}

func newReviewKit(t *testing.T) *reviewKit {
	t.Helper()
	e := seeded(t)
	k := &reviewKit{e: e}
	k.admin = e.login(personaEmail("company_admin"), DemoPassword)
	k.prep = e.login(personaEmail("preparer"), DemoPassword)
	k.rev = e.login(personaEmail("reviewer"), DemoPassword)
	k.audit = e.login(personaEmail("auditor"), DemoPassword)
	r := k.admin.do("GET", "/datasets", nil)
	list := r.json(t)["datasets"].([]any)
	if len(list) == 0 {
		t.Fatal("demo dataset missing")
	}
	k.ds = list[0].(map[string]any)["id"].(string)
	return k
}

func (k *reviewKit) bundle(c *client) string {
	k.e.t.Helper()
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": k.ds, "period_from": "2026-08", "period_to": "2026-08", "act_codes": []string{"se"}})
	if r.Status != 202 {
		k.e.t.Fatalf("bundle %d %s", r.Status, r.Body)
	}
	id := r.json(k.e.t)["id"].(string)
	c.waitBundle(id)
	return id
}

func (k *reviewKit) userID(c *client) string {
	r := c.do("GET", "/me", nil)
	return r.json(k.e.t)["user"].(map[string]any)["id"].(string)
}

// regenerate simulates a regenerated artefact: the stored ZIP hash changes.
func (k *reviewKit) regenerate(bundleID, orgID string) {
	k.e.t.Helper()
	b, err := k.e.srv.repo.Bundle(orgID, bundleID)
	if err != nil {
		k.e.t.Fatal(err)
	}
	b.ZipSHA256 = strings.Repeat("ab", 32)
	if err := k.e.srv.repo.PutBundle(b); err != nil {
		k.e.t.Fatal(err)
	}
}

func bExpect(t *testing.T, r resp, status int, code string) map[string]any {
	t.Helper()
	if r.Status != status {
		t.Fatalf("want %d %s, got %d %s", status, code, r.Status, r.Body)
	}
	m := r.json(t)
	if code != "" && m["code"] != code {
		t.Fatalf("want code %s, got %s", code, r.Body)
	}
	return m
}

// ---------- approvals ----------

func TestApprovalMakerCheckerAndExactVersion(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	sub := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, "")
	if sub["review_state"] != "preview" || sub["version_hash"] == "" {
		t.Fatalf("initial state %v", sub)
	}
	// note and reviewer validation
	revID, audID, prepID := k.userID(k.rev), k.userID(k.audit), k.userID(k.prep)
	bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid, "reviewer_id": audID}), 400, "invalid_reviewer")
	bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid, "reviewer_id": prepID}), 400, "self_review")
	bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "nope", "subject_id": bid}), 400, "invalid_subject_type")
	bExpect(t, k.audit.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 403, "forbidden")
	ap := bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid, "note": "Please review August registers"}), 201, "")
	apID := ap["id"].(string)
	if ap["status"] != "pending" || ap["version_hash"] != sub["version_hash"] {
		t.Fatalf("approval %v", ap)
	}
	bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 409, "already_requested")
	if s := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, ""); s["review_state"] != "submitted" {
		t.Fatalf("state %v", s["review_state"])
	}
	// the preparer cannot decide (no capability); the admin requests their own and cannot decide it (maker ≠ checker)
	bExpect(t, k.prep.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "x"}), 403, "forbidden")
	bid2 := k.bundle(k.admin)
	own := bExpect(t, k.admin.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid2}), 201, "")
	bExpect(t, k.admin.do("POST", "/approvals/"+own["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "self"}), 403, "maker_checker")
	// inbox: the reviewer sees both as pending for them; the preparer sees theirs as requested
	box := bExpect(t, k.rev.do("GET", "/approvals?box=for_me", nil), 200, "")
	if n := len(box["approvals"].([]any)); n != 2 {
		t.Fatalf("reviewer inbox %d: %v", n, box)
	}
	pg := bExpect(t, k.rev.do("GET", "/approvals?box=for_me&limit=1", nil), 200, "")
	if len(pg["approvals"].([]any)) != 1 || pg["page"].(map[string]any)["next_offset"].(float64) != 1 || pg["page"].(map[string]any)["total"].(float64) != 2 {
		t.Fatalf("pagination %v", pg["page"])
	}
	bExpect(t, k.rev.do("GET", "/approvals?limit=0", nil), 400, "invalid_limit")
	bExpect(t, k.rev.do("GET", "/approvals?offset=-1", nil), 400, "invalid_offset")
	mine := bExpect(t, k.prep.do("GET", "/approvals?box=mine", nil), 200, "")
	if n := len(mine["approvals"].([]any)); n != 1 {
		t.Fatalf("preparer requested %d", n)
	}
	// every decision carries a note
	bExpect(t, k.rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve"}), 400, "note_required")
	bExpect(t, k.rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "maybe", "note": "x"}), 400, "invalid_decision")
	bExpect(t, k.rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "ok", "expected_version_hash": "0"}), 409, "stale_version")
	dec := bExpect(t, k.rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "Checked registers and missing facts", "expected_version_hash": sub["version_hash"]}), 200, "")
	if dec["status"] != "approved" || dec["decided_by_name"] != "Rekha Reviewer (synthetic)" {
		t.Fatalf("decision %v", dec)
	}
	bExpect(t, k.rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "reject", "note": "late"}), 409, "already_decided")
	if s := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, ""); s["review_state"] != "approved" {
		t.Fatalf("state after approve %v", s["review_state"])
	}
	// regenerating the artefact makes the approval stale; the subject is back in preview
	k.regenerate(bid, k.prep.org)
	got := bExpect(t, k.rev.do("GET", "/approvals/"+apID, nil), 200, "")
	if got["stale"] != true || got["state"] != "stale" {
		t.Fatalf("not stale: %v", got)
	}
	if s := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, ""); s["review_state"] != "preview" || s["stale_approval_id"] != apID {
		t.Fatalf("state after regeneration %v", s)
	}
	bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": map[string]any{"kind": "external", "name": "Client HR"}}), 409, "approval_required")
	// a pending request goes stale too: deciding it is refused
	ap2 := bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid, "reviewer_id": revID}), 201, "")
	bExpect(t, k.admin.do("POST", "/approvals/"+ap2["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "not mine"}), 403, "not_assigned")
	k.regenerate(bid, k.prep.org)
	b, _ := k.e.srv.repo.Bundle(k.prep.org, bid)
	b.ZipSHA256 = strings.Repeat("cd", 32)
	_ = k.e.srv.repo.PutBundle(b)
	bExpect(t, k.rev.do("POST", "/approvals/"+ap2["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "ok"}), 409, "stale_version")
	// request changes, and withdraw
	ap3 := bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 201, "")
	bExpect(t, k.rev.do("POST", "/approvals/"+ap3["id"].(string)+"/decision", map[string]any{"decision": "request_changes", "note": "Supply the blood groups"}), 200, "")
	if s := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, ""); s["review_state"] != "changes_requested" {
		t.Fatalf("state after changes requested %v", s["review_state"])
	}
	// cross-org: another org cannot see or decide
	other := k.e.client().mustRegister("other-review@example.test")
	bExpect(t, other.do("GET", "/approvals/"+apID, nil), 404, "not_found")
	bExpect(t, other.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "x"}), 404, "not_found")
	bExpect(t, other.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 404, "not_found")
	if l := bExpect(t, other.do("GET", "/approvals", nil), 200, ""); len(l["approvals"].([]any)) != 0 {
		t.Fatalf("other org sees approvals: %v", l)
	}
}

func TestRequireApprovalBeforeDownload(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	// default ON (11 Dec 2026): a register is refused until it is approved
	if r := k.prep.do("GET", "/bundles/"+bid+"/download.zip", nil); r.Status != 409 || !strings.Contains(string(r.Body), "awaiting approval") {
		t.Fatalf("default download %d %s", r.Status, r.Body)
	}
	if st := bExpect(t, k.admin.do("GET", "/review/settings", nil), 200, ""); st["require_approval_before_download"] != true {
		t.Fatalf("default setting %v", st)
	}
	// the setting is configurable: off lets an unapproved bundle download
	bExpect(t, k.prep.do("PUT", "/review/settings", map[string]any{"require_approval_before_download": false}), 403, "forbidden")
	bExpect(t, k.admin.do("PUT", "/review/settings", map[string]any{"require_approval_before_download": false}), 200, "")
	if r := k.prep.do("GET", "/bundles/"+bid+"/download.zip", nil); r.Status != 200 {
		t.Fatalf("download with the setting off %d %s", r.Status, r.Body)
	}
	bExpect(t, k.admin.do("PUT", "/review/settings", map[string]any{"require_approval_before_download": true}), 200, "")
	bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/download.zip", nil), 409, "approval_required")
	ap := bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 201, "")
	bExpect(t, k.rev.do("POST", "/approvals/"+ap["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "fine"}), 200, "")
	r := k.prep.do("GET", "/bundles/"+bid+"/download.zip", nil)
	if r.Status != 200 || r.Header.Get("X-Content-SHA256") == "" {
		t.Fatalf("approved download %d %s", r.Status, r.Body)
	}
	rc := bExpect(t, k.prep.do("GET", "/delivery/receipts?subject_id="+bid, nil), 200, "")
	list := rc["receipts"].([]any)
	if len(list) != 2 {
		t.Fatalf("receipts %v", rc)
	}
	var last map[string]any
	for _, x := range list {
		if x.(map[string]any)["approved"] == true {
			last = x.(map[string]any)
		}
	}
	if last == nil || last["channel"] != "member" || last["approved"] != true || last["artefact_sha256"] != r.Header.Get("X-Content-SHA256") || len(last["ip_hash"].(string)) != 32 {
		t.Fatalf("receipt %v", last)
	}
	if s := bExpect(t, k.prep.do("GET", "/review/subjects/bundle/"+bid, nil), 200, ""); s["review_state"] != "released" {
		t.Fatalf("state after approved download %v", s["review_state"])
	}
	if b := bExpect(t, k.prep.do("GET", "/bundles/"+bid, nil), 200, ""); b["review_state"] != "released" {
		t.Fatalf("bundle view review_state %v", b["review_state"])
	}
}

// ---------- delivery ----------

func TestDeliveryLinksExpiryRevokeReceipts(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	ext := map[string]any{"kind": "external", "name": "Client HR (synthetic)", "email": "hr@client.example"}
	bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": ext}), 409, "approval_required")
	ap := bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 201, "")
	bExpect(t, k.rev.do("POST", "/approvals/"+ap["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "ok"}), 200, "")
	bExpect(t, k.audit.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": ext}), 403, "forbidden")
	bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": map[string]any{"kind": "external"}}), 400, "invalid_recipient")
	bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": ext, "expires_in_hours": 9999}), 400, "invalid_expiry")
	l := bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": ext, "expires_in_hours": 1, "note": "August registers"}), 201, "")
	tok := l["token"].(string)
	if !strings.HasPrefix(l["url"].(string), "/records/shared/") || l["status"] != "active" {
		t.Fatalf("link %v", l)
	}
	// stored as a hash only
	stored, _ := k.e.srv.repo.DeliveryLink(k.prep.org, l["id"].(string))
	if stored.TokenHash == tok || strings.Contains(stored.TokenHash, tok) {
		t.Fatal("token stored in clear")
	}
	anon := k.e.client()
	info := bExpect(t, anon.do("GET", "/shared/"+tok, nil), 200, "")
	if info["from_org"] != demoOrgName || info["recipient"].(map[string]any)["name"] != "Client HR (synthetic)" || !strings.Contains(info["note"].(string), "not a filing") {
		t.Fatalf("shared info %v", info)
	}
	if _, leaks := info["org_id"]; leaks {
		t.Fatal("org id exposed")
	}
	d := anon.do("GET", "/shared/"+tok+"/download", nil)
	if d.Status != 200 || !bytes.HasPrefix(d.Body, []byte("PK")) || d.Header.Get("X-Content-SHA256") != sha256Hex(d.Body) {
		t.Fatalf("shared download %d", d.Status)
	}
	rc := bExpect(t, k.prep.do("GET", "/delivery/receipts?link_id="+l["id"].(string), nil), 200, "")
	rl := rc["receipts"].([]any)
	if len(rl) != 1 {
		t.Fatalf("receipts %v", rc)
	}
	x := rl[0].(map[string]any)
	if x["who"] != "external:Client HR (synthetic)" || x["channel"] != "link" || x["artefact_sha256"] != sha256Hex(d.Body) || x["ip_hash"] == "" {
		t.Fatalf("receipt %v", x)
	}
	links := bExpect(t, k.prep.do("GET", "/delivery/links", nil), 200, "")
	if links["links"].([]any)[0].(map[string]any)["downloads"].(float64) != 1 {
		t.Fatalf("downloads %v", links)
	}
	// cross-org cannot revoke or list
	other := k.e.client().mustRegister("other-delivery@example.test")
	bExpect(t, other.do("POST", "/delivery/links/"+l["id"].(string)+"/revoke", nil), 404, "not_found")
	if ol := bExpect(t, other.do("GET", "/delivery/links", nil), 200, ""); len(ol["links"].([]any)) != 0 {
		t.Fatal("other org sees links")
	}
	// revoke: the token stops working (404, indistinguishable)
	bExpect(t, k.prep.do("POST", "/delivery/links/"+l["id"].(string)+"/revoke", nil), 200, "")
	bExpect(t, k.prep.do("POST", "/delivery/links/"+l["id"].(string)+"/revoke", nil), 409, "already_revoked")
	bExpect(t, anon.do("GET", "/shared/"+tok, nil), 404, "not_found")
	bExpect(t, anon.do("GET", "/shared/"+tok+"/download", nil), 404, "not_found")
	// expiry
	l2 := bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": ext, "expires_in_hours": 1}), 201, "")
	bExpect(t, anon.do("GET", "/shared/"+l2["token"].(string), nil), 200, "")
	k.e.clock.Advance(61 * time.Minute)
	bExpect(t, anon.do("GET", "/shared/"+l2["token"].(string), nil), 404, "not_found")
	for _, x := range bExpect(t, k.prep.do("GET", "/delivery/links?subject_id="+bid, nil), 200, "")["links"].([]any) {
		if m := x.(map[string]any); m["id"] == l2["id"] && m["status"] != "expired" {
			t.Fatalf("status %v", m)
		}
	}
	// a member link needs that member's session
	revID := k.userID(k.rev)
	l3 := bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": map[string]any{"kind": "member", "user_id": revID}}), 201, "")
	bExpect(t, anon.do("GET", "/shared/"+l3["token"].(string), nil), 403, "sign_in_required")
	bExpect(t, k.prep.do("GET", "/shared/"+l3["token"].(string), nil), 403, "sign_in_required")
	bExpect(t, k.rev.do("GET", "/shared/"+l3["token"].(string), nil), 200, "")
	if tm := bExpect(t, k.rev.do("GET", "/delivery/links?box=to_me", nil), 200, ""); len(tm["links"].([]any)) != 1 {
		t.Fatalf("to_me %v", tm)
	}
	// rate limit per token
	l4 := bExpect(t, k.prep.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bid, "recipient": ext}), 201, "")
	limited := false
	for i := 0; i < sharedPerTokenPerMinute+2; i++ {
		if r := anon.do("GET", "/shared/"+l4["token"].(string), nil); r.Status == http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Fatal("no rate limit")
	}
	bExpect(t, anon.do("GET", "/shared/not-a-real-token-but-long-enough", nil), 404, "not_found")
}

// ---------- missing information requests ----------

func TestInfoRequestCreatesNewDatasetVersion(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	// the fake renderer reports only unbound columns; record two missing bindings
	b, _ := k.e.srv.repo.Bundle(k.prep.org, bid)
	for i := range b.Items {
		if b.Items[i].MissingByBinding == nil {
			b.Items[i].MissingByBinding = map[string]int{}
		}
		b.Items[i].MissingByBinding["emp.blood_group"] = 3
		b.Items[i].MissingByBinding["earn.washing_allowance"] = 3
		b.Items[i].MissingByBinding["calc.age"] = 1
	}
	_ = k.e.srv.repo.PutBundle(b)
	c := bExpect(t, k.prep.do("GET", "/requests/candidates?bundle_id="+bid, nil), 200, "")
	groups := c["groups"].([]any)
	byField := map[string]map[string]any{}
	for _, g := range groups {
		m := g.(map[string]any)
		byField[m["field"].(string)] = m
	}
	bg, wa := byField["emp.blood_group"], byField["earn.washing_allowance"]
	if bg == nil || wa == nil || len(c["not_requestable"].([]any)) == 0 {
		t.Fatalf("candidates %s", c)
	}
	for _, it := range bg["items"].([]any) {
		if it.(map[string]any)["employee_code"] == "KD001" {
			t.Fatal("KD001 has a blood group and must not be asked")
		}
	}
	revID := k.userID(k.rev)
	audID := k.userID(k.audit)
	bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group"}, "assignee_id": audID}), 400, "invalid_assignee")
	bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"calc.age"}, "assignee_id": revID}), 400, "not_missing")
	rq := bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group", "earn.washing_allowance"}, "assignee_id": revID, "due_date": "2026-10-25"}), 201, "")
	id := rq["id"].(string)
	bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group"}, "assignee_id": revID}), 409, "duplicate_request")
	inbox := bExpect(t, k.rev.do("GET", "/requests?box=assigned_to_me&status=open", nil), 200, "")
	if len(inbox["requests"].([]any)) != 1 || inbox["counts"].(map[string]any)["open_for_me"].(float64) != 1 {
		t.Fatalf("assignee inbox %v", inbox)
	}
	full := bExpect(t, k.rev.do("GET", "/requests/"+id, nil), 200, "")
	items := full["items"].([]any)
	var bgIdx, waIdx = -1, -1
	for i, it := range items {
		m := it.(map[string]any)
		if m["field"] == "emp.blood_group" && bgIdx < 0 {
			bgIdx = i
		}
		if m["field"] == "earn.washing_allowance" && waIdx < 0 {
			waIdx = i
		}
	}
	empCode := items[bgIdx].(map[string]any)["employee_code"].(string)
	// only the assignee answers; values are validated with the template's rules
	bExpect(t, k.prep.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{map[string]any{"index": bgIdx, "value": "O+"}}}), 403, "not_assignee")
	bad := bExpect(t, k.rev.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{map[string]any{"index": waIdx, "value": "twelve"}}, "submit": true}), 422, "invalid_answers")
	if len(bad["errors"].([]any)) != 1 {
		t.Fatalf("errors %v", bad)
	}
	bExpect(t, k.rev.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{}, "submit": true}), 422, "no_answers")
	bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "accept"}), 409, "not_answered")
	ans := bExpect(t, k.rev.do("POST", "/requests/"+id+"/answer", map[string]any{"answers": []any{map[string]any{"index": bgIdx, "value": "O+"}, map[string]any{"index": waIdx, "value": "150"}}, "submit": true}), 200, "")
	if ans["status"] != "answered" || ans["answered_count"].(float64) != 2 {
		t.Fatalf("answered %v", ans)
	}
	// accepting creates a new dataset version; the original is unchanged
	before, _ := k.e.srv.repo.Dataset(k.prep.org, k.ds)
	acc := bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "accept", "note": "Checked against HR file"}), 200, "")
	newID := acc["result_dataset_id"].(string)
	if acc["status"] != "accepted" || newID == "" || newID == k.ds {
		t.Fatalf("accept %v", acc)
	}
	after, _ := k.e.srv.repo.Dataset(k.prep.org, k.ds)
	for _, e := range after.Employees {
		if e.Code == empCode && e.BloodGroup != "" {
			t.Fatal("original dataset was mutated")
		}
	}
	if len(after.Months) != len(before.Months) {
		t.Fatal("original months changed")
	}
	nv := bExpect(t, k.prep.do("GET", "/datasets/"+newID, nil), 200, "")
	if nv["parent_id"] != k.ds || nv["provenance"] != "supplied via request "+id+" by Rekha Reviewer (synthetic)" {
		t.Fatalf("version provenance %v %v", nv["parent_id"], nv["provenance"])
	}
	found := false
	for _, e := range nv["employees"].([]any) {
		m := e.(map[string]any)
		if m["code"] == empCode && m["blood_group"] == "O+" {
			found = true
		}
	}
	if !found {
		t.Fatal("answer not applied in the new version")
	}
	wm := items[waIdx].(map[string]any)
	ok := false
	for _, m := range nv["months"].([]any) {
		x := m.(map[string]any)
		if x["employee_code"] == wm["employee_code"] && x["period"] == wm["period"] && x["location_id"] == wm["location_id"] {
			ok = x["earnings"].(map[string]any)["washing_allowance"] == "150.00" && strings.Contains(x["source"].(string), "supplied via request "+id)
		}
	}
	if !ok {
		t.Fatal("month answer not applied with provenance")
	}
	bExpect(t, k.prep.do("POST", "/requests/"+id+"/decision", map[string]any{"decision": "accept"}), 409, "not_answered")
	// a rejection needs a reason; cross-org cannot see the request
	rq2 := bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group"}, "assignee_id": revID}), 201, "")
	bExpect(t, k.rev.do("POST", "/requests/"+rq2["id"].(string)+"/answer", map[string]any{"answers": []any{map[string]any{"index": 0, "value": "A-"}}, "submit": true}), 200, "")
	bExpect(t, k.prep.do("POST", "/requests/"+rq2["id"].(string)+"/decision", map[string]any{"decision": "reject"}), 400, "note_required")
	if r := bExpect(t, k.prep.do("POST", "/requests/"+rq2["id"].(string)+"/decision", map[string]any{"decision": "reject", "note": "Not from HR records"}), 200, ""); r["status"] != "rejected" || r["result_dataset_id"] != "" {
		t.Fatalf("reject %v", r)
	}
	other := k.e.client().mustRegister("other-req@example.test")
	bExpect(t, other.do("GET", "/requests/"+id, nil), 404, "not_found")
	bExpect(t, other.do("GET", "/requests/candidates?bundle_id="+bid, nil), 404, "not_found")
}

// ---------- facts and classification ----------

func TestFactsAndComponentClassification(t *testing.T) {
	k := newReviewKit(t)
	f := bExpect(t, k.audit.do("GET", "/facts?dataset_id="+k.ds+"&period=2026-08", nil), 200, "")
	rows := f["rows"].([]any)
	if len(rows) == 0 {
		t.Fatal("no fact rows")
	}
	r0 := rows[0].(map[string]any)
	vals := r0["values"].(map[string]any)
	if vals["month.gross"] == nil || vals["emp.name"] == nil {
		t.Fatalf("values %v", vals)
	}
	for k2, v := range vals {
		if v == "" {
			t.Fatalf("blank value reported as present: %s", k2)
		}
	}
	hasField := false
	for _, x := range f["fields"].([]any) {
		if x.(map[string]any)["key"] == "earn.hra" {
			hasField = true
		}
	}
	if !hasField {
		t.Fatal("earn.hra not listed")
	}
	bExpect(t, k.audit.do("GET", "/facts?dataset_id="+k.ds+"&period=26-08", nil), 400, "invalid_period")
	c := bExpect(t, k.audit.do("GET", "/facts/classification?dataset_id="+k.ds, nil), 200, "")
	var hra map[string]any
	for _, x := range c["components"].([]any) {
		if x.(map[string]any)["key"] == "hra" {
			hra = x.(map[string]any)
		}
	}
	if hra["status"] != "not_classified" || !strings.Contains(hra["default_treatment"].(string), "s.2(y)(f)") {
		t.Fatalf("hra %v", hra)
	}
	bExpect(t, k.audit.do("PUT", "/facts/classification/special", map[string]any{"class": "excluded", "clause": "e", "note": "x"}), 403, "forbidden")
	bExpect(t, k.prep.do("PUT", "/facts/classification/special", map[string]any{"class": "excluded", "clause": "e"}), 400, "note_required")
	bExpect(t, k.prep.do("PUT", "/facts/classification/special", map[string]any{"class": "excluded", "clause": "z", "note": "x"}), 400, "invalid_class")
	bExpect(t, k.prep.do("PUT", "/facts/classification/basic", map[string]any{"class": "excluded", "clause": "a", "note": "x"}), 400, "fixed_component")
	bExpect(t, k.prep.do("PUT", "/facts/classification/made_up", map[string]any{"class": "wages", "note": "x"}), 400, "unknown_component")
	d := bExpect(t, k.prep.do("PUT", "/facts/classification/special", map[string]any{"class": "excluded", "clause": "e", "note": "Policy P-7: special allowance defrays site expenses"}), 200, "")
	if d["class"] != "excluded" || d["clause"] != "e" {
		t.Fatalf("decision %v", d)
	}
	d2 := bExpect(t, k.prep.do("PUT", "/facts/classification/special", map[string]any{"class": "wages", "note": "Revised policy"}), 200, "")
	if d2["previous"].(map[string]any)["clause"] != "e" {
		t.Fatalf("previous %v", d2)
	}
	// the engine receives the decisions (real engine)
	k.e.srv.comp = compliance.MustNew()
	if k.e.srv.compFor(k.prep.org) == k.e.srv.comp {
		t.Fatal("compFor ignored decisions")
	}
	other := k.e.client().mustRegister("other-cls@example.test")
	if k.e.srv.compFor(other.org) != k.e.srv.comp {
		t.Fatal("decisions leaked to another org")
	}
	if l := bExpect(t, other.do("GET", "/facts/classification", nil), 200, ""); func() bool {
		for _, x := range l["components"].([]any) {
			if x.(map[string]any)["status"] != "not_classified" {
				return true
			}
		}
		return false
	}() {
		t.Fatal("other org sees decisions")
	}
	bExpect(t, k.prep.do("DELETE", "/facts/classification/special", nil), 200, "")
	bExpect(t, k.prep.do("DELETE", "/facts/classification/special", nil), 404, "not_found")
}

// ---------- advisory ----------

func TestAdvisoryTierGateAndLabel(t *testing.T) {
	k := newReviewKit(t)
	bExpect(t, k.prep.do("GET", "/advisory?dataset_id="+k.ds+"&period=2026-08", nil), 402, "")
	h := map[string]string{"X-CSRF-Token": k.admin.csrf, "Idempotency-Key": "adv-1"}
	if r := k.admin.raw("POST", "/checkout", strings.NewReader(`{"plan_id":"premium","tier":"premium","months":1,"headcount":30}`), "application/json", h); r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	a := bExpect(t, k.audit.do("GET", "/advisory?dataset_id="+k.ds+"&period=2026-08", nil), 200, "")
	if a["label"] != "Advisory, not legal advice" || !strings.Contains(a["disclaimer"].(string), "not legal advice") || a["tier"] != "premium" {
		t.Fatalf("advisory %v", a)
	}
	bExpect(t, k.audit.do("GET", "/advisory?dataset_id="+k.ds+"&period=2030-01", nil), 422, "no_records")
	other := k.e.client().mustRegister("other-adv@example.test")
	bExpect(t, other.do("GET", "/advisory?dataset_id="+k.ds+"&period=2026-08", nil), 404, "")
	// The HTML for the PDF passes the print path's CSP checks.
	rep := &advisoryReport{Label: advisoryLabel, Disclaimer: advisoryDisclaimer, Period: "2026-08", Dataset: map[string]any{"name": "<b>x</b>"},
		Themes: []advisoryTheme{{Title: "A <script>", Remedy: "r", Examples: []string{"onload=x"}}}, Mandatory: map[string]any{"blocking": 0}}
	doc, pages, err := advisoryHTML(rep, "Org & Co")
	if err != nil || pages < 1 {
		t.Fatalf("html %v %d", err, pages)
	}
	if !strings.Contains(string(doc), "Your next steps") || !strings.Contains(string(doc), "COMPLY RECORDS") {
		t.Fatal("the advisory PDF has no action guide")
	}
	if err := render.CheckPrintableHTML(doc); err != nil {
		t.Fatalf("not printable: %v", err)
	}
}

// ---------- mapping ----------

func bMultipartFile(name string, data []byte, fields map[string]string) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if _, set := fields["consent"]; !set {
		// the privacy-notice checkbox (privacy_notice.go); a test that checks
		// the refusal sets "consent" itself
		_ = mw.WriteField("consent", "true")
		_ = mw.WriteField("notice_version", PrivacyNoticeVersion)
	}
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.Close()
	return &buf, mw.FormDataContentType()
}

func (c *client) mapUpload(name string, data []byte, fields map[string]string) resp {
	body, ct := bMultipartFile(name, data, fields)
	return c.raw("POST", "/mapping/uploads", body, ct, map[string]string{"X-CSRF-Token": c.csrf})
}

const clientCSV = "Emp No,Employee Name,Father's Name,Branch,Salary Month,Basic Pay,HRA,Paid Days,Gross Salary,Total Deductions,Net Pay,Remarks (client)\n" +
	"CF001,Meera Iyer,Raman Iyer,Bengaluru HQ office,2026-09,20000.00,8000.00,30,28000.00,2400.00,25600.00,ok\n" +
	"CF002,Arjun Rao,Venkat Rao,Bengaluru HQ office,2026-09,18000.00,7000.00,30,25000.00,2160.00,22840.00,\n"

func bCols(t *testing.T, m map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, c := range m["columns"].([]any) {
		x := c.(map[string]any)
		out[x["header"].(string)] = x
	}
	return out
}

func TestMappingOwnFileSuggestionsConvertTemplates(t *testing.T) {
	k := newReviewKit(t)
	bExpect(t, k.audit.mapUpload("client.csv", []byte(clientCSV), nil), 403, "forbidden")
	up := bExpect(t, k.prep.mapUpload("client.csv", []byte(clientCSV), nil), 201, "")
	id := up["id"].(string)
	c := bCols(t, up)
	check := func(h, target, source, status string) {
		t.Helper()
		x := c[h]
		if x["target"] != target || x["source"] != source || x["status"] != status {
			t.Fatalf("%s: %v", h, x)
		}
	}
	check("Emp No", "employee_code", "dictionary", "proposed")
	check("HRA", "earn_hra", "canonical", "proposed")
	check("Salary Month", "period", "suggestion", "proposed")
	check("Paid Days", "", "none", "ambiguous")
	if c["Paid Days"]["candidates"].([]any)[0] != "days_payable" || !strings.Contains(c["Paid Days"]["rationale"].(string), "owner's synonym dictionary") {
		t.Fatalf("paid days candidates %v", c["Paid Days"])
	}
	if up["detected_data_type"] != "combined" || up["batch_id"] == "" {
		t.Fatalf("detection %v %v", up["detected_data_type"], up["batch_id"])
	}
	check("Remarks (client)", "", "none", "unresolved")
	if !strings.Contains(c["HRA"]["rationale"].(string), "says nothing about its statutory treatment") {
		t.Fatalf("hra rationale %v", c["HRA"]["rationale"])
	}
	if s := c["Employee Name"]["samples"].([]any); len(s) != 2 || s[0] != "Meera Iyer" {
		t.Fatalf("samples %v", s)
	}
	// org synonym becomes a distinct source
	bExpect(t, k.prep.do("POST", "/mapping/synonyms", map[string]any{"label": "Paid Days", "target": "days_payable"}), 422, "ambiguous_label")
	syn := bExpect(t, k.prep.do("POST", "/mapping/synonyms", map[string]any{"label": "Remarks (client)", "target": "remarks"}), 201, "")
	bExpect(t, k.prep.do("POST", "/mapping/synonyms", map[string]any{"label": "remarks client", "target": "remarks"}), 409, "synonym_exists")
	c = bCols(t, bExpect(t, k.prep.do("GET", "/mapping/uploads/"+id, nil), 200, ""))
	check("Remarks (client)", "remarks", "synonym", "proposed")
	sub := bExpect(t, k.prep.do("POST", "/mapping/synonyms/"+syn["id"].(string)+"/submit", nil), 200, "")
	if sub["sharing"] != "submitted_for_review" {
		t.Fatalf("submit %v", sub)
	}
	// mapping problems are reported before parsing
	mappings := map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Father's Name": "father_or_spouse", "Branch": "location_name",
		"Salary Month": "period", "Basic Pay": "earn_basic", "HRA": "earn_hra", "Paid Days": "days_payable", "Gross Salary": "gross",
		"Total Deductions": "total_deductions", "Net Pay": "net_paid", "Remarks (client)": "remarks"}
	bad := map[string]string{"Emp No": "employee_code", "Employee Name": "employee_code"}
	m := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{"mappings": bad}), 422, "invalid_mapping")
	if len(m["errors"].([]any)) < 3 {
		t.Fatalf("mapping errors %v", m)
	}
	// a bad cell is reported at the client file's own row and column
	badCSV := strings.Replace(clientCSV, "25000.00", "twenty five", 1)
	up2 := bExpect(t, k.prep.mapUpload("client-bad.csv", []byte(badCSV), nil), 201, "")
	e2 := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+up2["id"].(string)+"/convert", map[string]any{"mappings": mappings}), 422, "invalid_upload")
	first := e2["errors"].([]any)[0].(map[string]any)
	if first["row"].(float64) != 3 || first["column"] != "Gross Salary" || first["sheet"] != "CSV" {
		t.Fatalf("error location %v", first)
	}
	// dry run, then convert through the same parser
	dry := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{"mappings": mappings, "dry_run": true}), 200, "")
	if dry["valid"] != true {
		t.Fatalf("dry %v", dry)
	}
	tpl := bExpect(t, k.prep.do("POST", "/mapping/templates", map[string]any{"name": "Client payroll export", "mappings": mappings, "note": "first"}), 201, "")
	tid := tpl["id"].(string)
	bExpect(t, k.prep.do("POST", "/mapping/templates", map[string]any{"name": "client payroll export", "mappings": mappings}), 409, "name_taken")
	conv := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{"mappings": mappings, "name": "Client September", "template_id": tid}), 201, "")
	ds := conv["dataset"].(map[string]any)
	if ds["employee_count"].(float64) != 2 || ds["month_record_count"].(float64) != 2 || !strings.Contains(ds["provenance"].(string), "“Client payroll export” v1") {
		t.Fatalf("dataset %v", ds)
	}
	full := bExpect(t, k.prep.do("GET", "/datasets/"+ds["id"].(string), nil), 200, "")
	if e := full["employees"].([]any)[0].(map[string]any); e["father_or_spouse"] != "Raman Iyer" {
		t.Fatalf("employee %v", e)
	}
	// template versions: replace needs confirmation and the expected version
	m2 := map[string]string{}
	for h, v := range mappings {
		m2[h] = v
	}
	m2["Paid Days"] = "days_worked"
	bExpect(t, k.prep.do("PUT", "/mapping/templates/"+tid, map[string]any{"mappings": m2, "expected_version": 1}), 428, "confirm_required")
	bExpect(t, k.prep.do("PUT", "/mapping/templates/"+tid, map[string]any{"mappings": m2, "expected_version": 3, "confirm": true}), 409, "version_conflict")
	v2 := bExpect(t, k.prep.do("PUT", "/mapping/templates/"+tid, map[string]any{"mappings": m2, "expected_version": 1, "confirm": true, "note": "paid days are worked days"}), 200, "")
	if v2["version"].(float64) != 2 || v2["versions_count"].(float64) != 2 {
		t.Fatalf("v2 %v", v2)
	}
	cmp := bExpect(t, k.prep.do("GET", "/mapping/templates/"+tid+"/compare?from=1&to=2", nil), 200, "")
	ch := cmp["changes"].([]any)
	if len(ch) != 1 || ch[0].(map[string]any)["from"] != "days_payable" || ch[0].(map[string]any)["to"] != "days_worked" {
		t.Fatalf("compare %v", cmp)
	}
	v3 := bExpect(t, k.prep.do("POST", "/mapping/templates/"+tid+"/restore", map[string]any{"version": 1, "expected_version": 2}), 200, "")
	if v3["version"].(float64) != 3 || v3["mappings"].(map[string]any)["paid days"] != "days_payable" {
		t.Fatalf("restore %v", v3)
	}
	// applying the template to a changed file shows template sources and drift
	changed := strings.Replace(clientCSV, "Remarks (client)", "Cost Centre", 1)
	up3 := bExpect(t, k.prep.mapUpload("client-oct.csv", []byte(changed), map[string]string{"template_id": tid}), 201, "")
	c3 := bCols(t, up3)
	if c3["Paid Days"]["source"] != "template" || c3["Paid Days"]["target"] != "days_payable" {
		t.Fatalf("template source %v", c3["Paid Days"])
	}
	drift := up3["template"].(map[string]any)["drift"].(map[string]any)
	if drift["changed"] != true || len(drift["new_in_file"].([]any)) != 1 || len(drift["missing_in_file"].([]any)) != 1 {
		t.Fatalf("drift %v", drift)
	}
	if len(up3["template_matches"].([]any)) != 1 {
		t.Fatalf("matches %v", up3["template_matches"])
	}
	// cross-org isolation
	other := k.e.client().mustRegister("other-map@example.test")
	bExpect(t, other.do("GET", "/mapping/uploads/"+id, nil), 404, "not_found")
	bExpect(t, other.do("GET", "/mapping/templates/"+tid, nil), 404, "not_found")
	if l := bExpect(t, other.do("GET", "/mapping/synonyms", nil), 200, ""); len(l["synonyms"].([]any)) != 0 {
		t.Fatal("synonym leaked")
	}
	up4 := bExpect(t, other.mapUpload("client.csv", []byte(clientCSV), nil), 201, "")
	if bCols(t, up4)["Remarks (client)"]["source"] != "none" {
		t.Fatal("another org's synonym was used")
	}
	bExpect(t, k.prep.do("DELETE", "/mapping/templates/"+tid, nil), 200, "")
}
