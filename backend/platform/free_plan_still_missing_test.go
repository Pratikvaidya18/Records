package platform

import (
	"net/url"
	"strings"
	"testing"
)

// Still missing and chasing are free on every plan; the full advisory
// report keeps its premium gate (records-product-gaps, 10 Nov 2026).
func TestFreePlanStillMissingAndChasesAdvisoryGated(t *testing.T) {
	k := newReviewKit(t)
	if tier, _, _ := k.e.srv.effectiveTier(k.prep.org); tier != "free" {
		t.Fatalf("demo org tier %q, want free", tier)
	}
	bid := k.bundle(k.prep)
	b, _ := k.e.srv.repo.Bundle(k.prep.org, bid)
	for i := range b.Items {
		if b.Items[i].MissingByBinding == nil {
			b.Items[i].MissingByBinding = map[string]int{}
		}
		b.Items[i].MissingByBinding["emp.blood_group"] = 2
	}
	_ = k.e.srv.repo.PutBundle(b)

	// the advisory report stays paid
	q := "?dataset_id=" + url.QueryEscape(k.ds) + "&period=2026-08"
	for _, p := range []string{"/advisory" + q, "/advisory/report.pdf" + q} {
		r := k.admin.do("GET", p, nil)
		if r.Status != 402 && r.Status != 403 {
			t.Fatalf("%s on free: %d %s", p, r.Status, r.Body)
		}
		if r.Status == 402 && !strings.Contains(string(r.Body), "payment_required") {
			t.Fatalf("%s: %s", p, r.Body)
		}
	}

	// still missing, chases, the message, request links and the repeat job are free
	sm := bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/still-missing", nil), 200, "")
	if smItems(t, sm)["field:emp.blood_group"] == nil {
		t.Fatalf("still missing %v", sm)
	}
	ch := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"},
		"to_name": "Client HR (synthetic)", "due_date": "2026-10-01"}), 201, "")
	cid := ch["chase"].(map[string]any)["id"].(string)
	bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/chases", nil), 200, "")
	if r := k.prep.do("GET", "/bundles/"+bid+"/chases/"+cid+"/message.txt", nil); r.Status != 200 || !strings.Contains(string(r.Body), "Client HR") {
		t.Fatalf("message.txt %d %s", r.Status, r.Body)
	}
	revID := k.userID(k.rev)
	rq := bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group"}, "assignee_id": revID}), 201, "")
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/request-links", map[string]any{"request_ids": []string{rq["id"].(string)}, "contact_name": "Client HR (synthetic)"}), 201, "")
	bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/request-links", nil), 200, "")
	bExpect(t, k.prep.do("POST", "/chases/run", nil), 200, "")
	if r := k.admin.do("POST", "/reminders/run", nil); r.Status != 200 {
		t.Fatalf("reminders/run on free: %d %s", r.Status, r.Body)
	}
	// role checks still hold: the auditor reads but cannot chase
	if r := k.audit.do("POST", "/bundles/"+bid+"/chases", map[string]any{}); r.Status != 403 {
		t.Fatalf("auditor chase %d", r.Status)
	}
}

// Before generation the Requests step can show what is already known.
func TestStillMissingPreviewBeforeBundle(t *testing.T) {
	k := newReviewKit(t)
	r := bExpect(t, k.prep.do("GET", "/still-missing/preview?dataset_id="+url.QueryEscape(k.ds)+"&period_from=2026-07&period_to=2026-08", nil), 200, "")
	if r["preview"] != true || r["bundle_id"] != "" {
		t.Fatalf("preview %v", r)
	}
	items := smItems(t, r)
	if len(items) == 0 {
		t.Fatalf("no preview items %v", r)
	}
	for k, it := range items {
		if it["kind"] != "month" && it["kind"] != "check" {
			t.Fatalf("item %s kind %v", k, it["kind"])
		}
	}
	if !strings.Contains(r["next_step"].(string), "Documents") {
		t.Fatalf("next step %v", r["next_step"])
	}
	bExpect(t, k.prep.do("GET", "/still-missing/preview?dataset_id="+url.QueryEscape(k.ds)+"&period_from=bad", nil), 400, "invalid_period")
	if r := k.prep.do("GET", "/still-missing/preview?dataset_id=ds_nope&period_from=2026-08", nil); r.Status != 404 {
		t.Fatalf("unknown dataset %d", r.Status)
	}
}
