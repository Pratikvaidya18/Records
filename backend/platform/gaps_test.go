package platform

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeMailer stands in for a configured email adapter; it never sends.
type fakeMailer struct {
	mu   sync.Mutex
	sent []string
	live bool
}

func (f *fakeMailer) Channel() string  { return "email" }
func (f *fakeMailer) Configured() bool { return f.live }
func (f *fakeMailer) Send(_ context.Context, m OutboxMessage, to string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, to+"|"+m.Subject)
	return "fake-1", nil
}

func gapsKit(t *testing.T) (*reviewKit, string) {
	t.Helper()
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	b, _ := k.e.srv.repo.Bundle(k.prep.org, bid)
	for i := range b.Items {
		if b.Items[i].MissingByBinding == nil {
			b.Items[i].MissingByBinding = map[string]int{}
		}
		b.Items[i].MissingByBinding["emp.blood_group"] = 3
		b.Items[i].MissingByBinding["earn.washing_allowance"] = 2
	}
	_ = k.e.srv.repo.PutBundle(b)
	return k, bid
}

// advance moves the clock and signs the personas in again (sessions idle out).
func (k *reviewKit) advance(d time.Duration) {
	k.e.clock.Advance(d)
	k.prep = k.e.login(personaEmail("preparer"), DemoPassword)
	k.audit = k.e.login(personaEmail("auditor"), DemoPassword)
}

func outboxChases(t *testing.T, s *Server, orgID string) []OutboxMessage {
	t.Helper()
	st, err := s.alertsStore()
	if err != nil {
		t.Fatal(err)
	}
	var out []OutboxMessage
	st.read(func(x *alertsState) {
		for _, m := range x.Outbox {
			if m.OrgID == orgID && m.MessageType == "chase" {
				out = append(out, m)
			}
		}
	})
	return out
}

func TestChaseDeliveryOutboxVersusSent(t *testing.T) {
	k, bid := gapsKit(t)
	// no address: copy only, nothing queued
	c0 := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"}}), 201, "")
	if c0["delivery"] != chaseCopy || c0["sent"] != false {
		t.Fatalf("copy only %v", c0)
	}
	// an address, email not configured (every environment of this build): queued, not sent
	c1 := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"},
		"to_name": "Asha", "to_email": "asha@client.example.test"}), 201, "")
	ch := c1["chase"].(map[string]any)
	if c1["delivery"] != chaseQueued || c1["sent"] != false || ch["delivery_label"] != chaseQueuedLabel || ch["outbox_id"] == "" ||
		!strings.Contains(c1["note"].(string), "not sent") {
		t.Fatalf("queued %v", c1)
	}
	ob := outboxChases(t, k.e.srv, k.prep.org)
	if len(ob) != 1 || ob[0].Status != outboxNotSent || ob[0].ToMasked == "asha@client.example.test" || !strings.Contains(ob[0].Body, "Dear Asha") {
		t.Fatalf("outbox %+v", ob)
	}
	// a configured adapter (a fake here): sent
	fm := &fakeMailer{live: true}
	k.e.srv.alertsNotifiers()
	k.e.srv.alerts.mu.Lock()
	k.e.srv.alerts.notifiers["email"] = fm
	k.e.srv.alerts.mu.Unlock()
	c2 := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"},
		"to_name": "Asha", "to_email": "asha@client.example.test"}), 201, "")
	if c2["delivery"] != chaseSent || c2["sent"] != true || len(fm.sent) != 1 || !strings.HasPrefix(fm.sent[0], "asha@client.example.test|") {
		t.Fatalf("sent %v %v", c2, fm.sent)
	}
	// deliver false keeps it copy-only even with an address
	c3 := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"},
		"to_email": "asha@client.example.test", "deliver": false}), 201, "")
	if c3["delivery"] != chaseCopy || len(fm.sent) != 1 {
		t.Fatalf("deliver false %v", c3)
	}
	list := bExpect(t, k.audit.do("GET", "/bundles/"+bid+"/chases", nil), 200, "")
	if list["email"].(map[string]any)["mode"] != "live" || len(list["chases"].([]any)) != 4 {
		t.Fatalf("list %v", list)
	}
}

func TestRepeatChasesSeriesEscalateAndStop(t *testing.T) {
	k, bid := gapsKit(t)
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"}, "repeat_every_days": 31}), 400, "invalid_request")
	c := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"},
		"to_name": "Asha", "to_email": "asha@client.example.test", "repeat_every_days": 3}), 201, "")
	root := c["chase"].(map[string]any)["id"].(string)
	if c["chase"].(map[string]any)["repeating"] != true {
		t.Fatalf("root %v", c)
	}
	// the auditor reads but cannot run the job
	if r := k.audit.do("POST", "/chases/run", nil); r.Status != 403 {
		t.Fatalf("auditor run %d", r.Status)
	}
	// the owner's switch stops the manual run as well as the scheduler
	t.Setenv("RECORDS_AUTO_CHASE", "off")
	bExpect(t, k.prep.do("POST", "/chases/run", nil), 409, "auto_chase_off")
	t.Setenv("RECORDS_AUTO_CHASE", "")
	run := bExpect(t, k.prep.do("POST", "/chases/run", nil), 200, "")
	if run["queued"].(float64) != 0 || run["series"].([]any)[0].(map[string]any)["action"] != "waiting" {
		t.Fatalf("too early %v", run)
	}
	k.advance(3*24*time.Hour + time.Minute)
	run = bExpect(t, k.prep.do("POST", "/chases/run", nil), 200, "")
	if run["queued"].(float64) != 1 || run["series"].([]any)[0].(map[string]any)["action"] != "chased" {
		t.Fatalf("first repeat %v", run)
	}
	k.advance(3*24*time.Hour + time.Minute)
	run = bExpect(t, k.prep.do("POST", "/chases/run", nil), 200, "")
	if run["series"].([]any)[0].(map[string]any)["action"] != "escalated" {
		t.Fatalf("second repeat escalates %v", run)
	}
	cs, _ := k.e.srv.repo.ListChases(k.prep.org)
	var kids []Chase
	for _, x := range cs {
		if x.ParentID == root {
			kids = append(kids, x)
		}
	}
	if len(kids) != 2 {
		t.Fatalf("series %d", len(kids))
	}
	for _, x := range kids {
		if !x.Auto || x.CreatedBy != "system" || x.Delivery != chaseQueued || !strings.HasPrefix(x.Subject, "Reminder: ") {
			t.Fatalf("auto chase %+v", x)
		}
		if x.Stage == "escalated" && !strings.Contains(x.Body, "escalated") {
			t.Fatalf("escalated body %s", x.Body)
		}
	}
	if n := len(outboxChases(t, k.e.srv, k.prep.org)); n != 3 {
		t.Fatalf("outbox %d", n)
	}
	// stopping a reminder stops its series; the job then leaves it alone
	stopped := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases/"+kids[0].ID+"/stop", nil), 200, "")
	if stopped["id"] != root || stopped["repeating"] != false {
		t.Fatalf("stop %v", stopped)
	}
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases/"+root+"/stop", nil), 409, "not_repeating")
	k.advance(4 * 24 * time.Hour)
	if run = bExpect(t, k.prep.do("POST", "/chases/run", nil), 200, ""); run["queued"].(float64) != 0 {
		t.Fatalf("after stop %v", run)
	}
	// max repeats stops a series
	c = bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"}, "repeat_every_days": 1}), 201, "")
	k.advance(25 * time.Hour)
	cfg := chaseConfig{MaxRepeats: 1, EscalateAfter: 5}
	if n, _ := k.e.srv.runRepeatChases(k.prep.org, cfg); n != 1 {
		t.Fatalf("one repeat %d", n)
	}
	k.advance(25 * time.Hour)
	_, out := k.e.srv.runRepeatChases(k.prep.org, cfg)
	if len(out) != 1 || out[0].Action != "stopped" || !strings.Contains(out[0].Reason, "after 1") {
		t.Fatalf("max repeats %+v", out)
	}
	sched := bExpect(t, k.audit.do("GET", "/chases/scheduler", nil), 200, "")
	if sched["scheduler"].(map[string]any)["enabled"] != false || sched["email"].(map[string]any)["mode"] != "outbox" {
		t.Fatalf("scheduler %v", sched)
	}
}

func TestChaseConfigFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if c := chaseConfigFromEnv(env(nil)); c.Enabled || c.MaxRepeats != 5 || c.EscalateAfter != 2 {
		t.Fatalf("default %+v", c)
	}
	if c := chaseConfigFromEnv(env(map[string]string{"RECORDS_CHASE_INTERVAL": "30s"})); c.Enabled {
		t.Fatal("under a minute is off")
	}
	if c := chaseConfigFromEnv(env(map[string]string{"RECORDS_CHASE_INTERVAL": "1h", "RECORDS_CHASE_MAX_REPEATS": "3"})); !c.Enabled || c.MaxRepeats != 3 {
		t.Fatalf("on %+v", c)
	}
	if c := chaseConfigFromEnv(env(map[string]string{"RECORDS_CHASE_INTERVAL": "1h", "RECORDS_AUTO_CHASE": "off"})); c.Enabled {
		t.Fatal("off switch")
	}
}

func auditActions(t *testing.T, s *Server, orgID string) map[string]AuditEntry {
	t.Helper()
	out := map[string]AuditEntry{}
	for _, m := range s.auditLog().months(orgID) {
		es, _ := s.auditLog().read(orgID, m)
		for _, e := range es {
			if e.Action != "" {
				out[e.Action] = e
			}
		}
	}
	return out
}

func TestClientRequestLink(t *testing.T) {
	k, bid := gapsKit(t)
	revID := k.userID(k.rev)
	rq := bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group"}, "assignee_id": revID}), 201, "")
	rid := rq["id"].(string)
	if r := k.audit.do("POST", "/bundles/"+bid+"/request-links", map[string]any{}); r.Status != 403 {
		t.Fatalf("auditor link %d", r.Status)
	}
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/request-links", map[string]any{"days": 40}), 400, "invalid_request")
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/request-links", map[string]any{"request_ids": []string{"rq_nope"}}), 400, "unknown_request")
	l := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/request-links", map[string]any{"contact_name": "Asha (client HR)", "contact_email": "asha@client.example.test"}), 201, "")
	tok, lid := l["token"].(string), l["id"].(string)
	if !strings.HasPrefix(l["path"].(string), "/records/r/") || l["status"] != "active" || len(tok) < 20 {
		t.Fatalf("link %v", l)
	}
	// only the hash is stored
	stored, _ := k.e.srv.repo.RequestLink(k.prep.org, lid)
	if stored.TokenHash == tok || stored.TokenHash != sha256Hex([]byte(tok)) {
		t.Fatal("token stored in clear")
	}

	pub := k.e.client() // no account, no session
	bExpect(t, pub.do("GET", "/public/request-links/short", nil), 404, "not_found")
	bExpect(t, pub.do("GET", "/public/request-links/"+strings.Repeat("x", 32), nil), 404, "not_found")
	v := bExpect(t, pub.do("GET", "/public/request-links/"+tok, nil), 200, "")
	reqs := v["requests"].([]any)
	if len(reqs) != 1 || reqs[0].(map[string]any)["id"] != rid || v["contact_name"] != "Asha (client HR)" {
		t.Fatalf("public view %v", v)
	}
	items := reqs[0].(map[string]any)["items"].([]any)
	if len(items) == 0 {
		t.Fatal("no items")
	}
	// another request of the same org, outside the link
	rq2 := bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"earn.washing_allowance"}, "assignee_id": revID}), 201, "")
	bExpect(t, pub.do("POST", "/public/request-links/"+tok+"/requests/"+rq2["id"].(string)+"/answer", map[string]any{"answers": []any{}}), 404, "not_found")
	// validation is the same as for members
	bExpect(t, pub.do("POST", "/public/request-links/"+tok+"/requests/"+rid+"/answer", map[string]any{"answers": []any{map[string]any{"index": 999, "value": "O+"}}}), 400, "invalid_index")
	ans := bExpect(t, pub.do("POST", "/public/request-links/"+tok+"/requests/"+rid+"/answer", map[string]any{
		"answers": []any{map[string]any{"index": 0, "value": "O+"}}, "submit": true}), 200, "")
	if ans["status"] != "answered" || ans["answered_count"].(float64) != 1 {
		t.Fatalf("answer %v", ans)
	}
	full := bExpect(t, k.prep.do("GET", "/requests/"+rid, nil), 200, "")
	if full["status"] != "answered" || !strings.Contains(full["history"].([]any)[len(full["history"].([]any))-1].(map[string]any)["note"].(string), "by Asha (client HR) (by link)") {
		t.Fatalf("request after link answer %v", full["history"])
	}
	// upload: staged for staff, nothing imported
	body, ct := bMultipartFile("client.csv", []byte(clientCSV), nil)
	up := pub.raw("POST", "/public/request-links/"+tok+"/upload", body, ct, nil)
	if up.Status != 201 {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	stored, _ = k.e.srv.repo.RequestLink(k.prep.org, lid)
	if len(stored.Uploads) != 1 || stored.Uploads[0].Rows != 2 {
		t.Fatalf("uploads %+v", stored.Uploads)
	}
	ms := bExpect(t, k.prep.do("GET", "/mapping/uploads/"+stored.Uploads[0].MappingSessionID, nil), 200, "")
	if ms["dataset_id"] != nil && ms["dataset_id"] != "" {
		t.Fatalf("auto-imported %v", ms["dataset_id"])
	}
	// staff see the link and its events; another org sees nothing
	ls := bExpect(t, k.audit.do("GET", "/bundles/"+bid+"/request-links", nil), 200, "")
	if lk := ls["links"].([]any); len(lk) != 1 || len(lk[0].(map[string]any)["events"].([]any)) < 4 || lk[0].(map[string]any)["token"] != nil {
		t.Fatalf("links %v", ls)
	}
	other := k.e.client().mustRegister("other-link@example.test")
	bExpect(t, other.do("GET", "/bundles/"+bid+"/request-links", nil), 404, "not_found")
	bExpect(t, other.do("POST", "/request-links/"+lid+"/revoke", nil), 404, "not_found")
	// every contact action is audited under the org, as the contact
	acts := auditActions(t, k.e.srv, k.prep.org)
	for _, a := range []string{"request_link.created", "request_link.opened", "request_link.answered", "request_link.uploaded"} {
		if e, ok := acts[a]; !ok || (a != "request_link.created" && e.ActorID != "contact:"+lid) {
			t.Fatalf("audit %s missing or wrong actor: %+v", a, e)
		}
	}
	if strings.Contains(acts["request_link.opened"].Route, tok) || strings.Contains(acts["request_link.opened"].Detail, tok) {
		t.Fatal("token in audit log")
	}
	// revoked: gone at once
	bExpect(t, k.prep.do("POST", "/request-links/"+lid+"/revoke", nil), 200, "")
	bExpect(t, k.prep.do("POST", "/request-links/"+lid+"/revoke", nil), 409, "already_revoked")
	bExpect(t, pub.do("GET", "/public/request-links/"+tok, nil), 404, "link_revoked")
	// expiry
	l2 := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/request-links", map[string]any{"request_ids": []string{rq2["id"].(string)}, "days": 1}), 201, "")
	bExpect(t, pub.do("GET", "/public/request-links/"+l2["token"].(string), nil), 200, "")
	k.e.clock.Advance(25 * time.Hour)
	bExpect(t, pub.do("GET", "/public/request-links/"+l2["token"].(string), nil), 404, "link_expired")
}

func TestChaseWithClientLink(t *testing.T) {
	k, bid := gapsKit(t)
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"}, "with_link": true}), 409, "no_open_request")
	bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group"}, "assignee_id": k.userID(k.rev)}), 201, "")
	c := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"}, "with_link": true, "to_name": "Asha"}), 201, "")
	link := c["link"].(map[string]any)
	if !strings.Contains(c["message"].(map[string]any)["body"].(string), "/records/r/"+link["token"].(string)) || c["chase"].(map[string]any)["link_id"] != link["id"] {
		t.Fatalf("chase with link %v", c)
	}
}

func TestMappingUndo(t *testing.T) {
	k := newReviewKit(t)
	up := bExpect(t, k.prep.mapUpload("client.csv", []byte(clientCSV), nil), 201, "")
	id := up["id"].(string)
	bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/undo", nil), 409, "nothing_to_undo")
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+id, map[string]any{"data_type": "earnings"}), 200, "")
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+id, map[string]any{"data_type": "earnings"}), 200, "") // no change, no step
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+id, map[string]any{"site_tags": []string{"Bengaluru"}, "ignored": true}), 200, "")
	h := bExpect(t, k.audit.do("GET", "/mapping/uploads/"+id+"/history", nil), 200, "")
	ch := h["changes"].([]any)
	if len(ch) != 2 || !strings.Contains(ch[0].(map[string]any)["summary"].(string), "site tags") || !strings.Contains(ch[1].(map[string]any)["summary"].(string), "data type") {
		t.Fatalf("history %v", h)
	}
	if r := k.audit.do("POST", "/mapping/uploads/"+id+"/undo", nil); r.Status != 403 {
		t.Fatalf("auditor undo %d", r.Status)
	}
	u := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/undo", nil), 200, "")
	ms, _ := k.e.srv.repo.MappingSession(k.prep.org, id)
	if ms.Ignored || len(ms.SiteTags) != 0 || ms.DataType != "earnings" || !strings.Contains(u["undone"].(string), "ignored") {
		t.Fatalf("after first undo %+v %v", ms, u["undone"])
	}
	bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/undo", nil), 200, "")
	ms, _ = k.e.srv.repo.MappingSession(k.prep.org, id)
	if ms.DataType != "" || len(ms.History) != 0 {
		t.Fatalf("after second undo %+v", ms)
	}
	ms.DatasetID = "ds_x"
	ms.History = []MappingSnapshot{{DataType: "earnings"}}
	_ = k.e.srv.repo.PutMappingSession(ms)
	bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/undo", nil), 409, "already_converted")
}

func TestBundleDiffSignoffAndTrail(t *testing.T) {
	k, bid := gapsKit(t)
	d := bExpect(t, k.audit.do("GET", "/bundles/"+bid+"/diff", nil), 200, "")
	if d["against"] != nil {
		t.Fatalf("first run diff %v", d)
	}
	k.e.clock.Advance(time.Hour)
	bid2 := k.bundle(k.prep)
	b2, _ := k.e.srv.repo.Bundle(k.prep.org, bid2)
	if len(b2.Items) == 0 {
		t.Fatal("no items")
	}
	b2.Items[0].MissingCount += 2
	b2.Items[0].InputHash = "changed"
	_ = k.e.srv.repo.PutBundle(b2)
	b1, _ := k.e.srv.repo.Bundle(k.prep.org, bid)
	b1.Items[0].InputHash = "before"
	_ = k.e.srv.repo.PutBundle(b1)
	d = bExpect(t, k.audit.do("GET", "/bundles/"+bid2+"/diff", nil), 200, "")
	if d["against"].(map[string]any)["id"] != bid || len(d["changed"].([]any)) != 1 || d["dataset_changed"] != false {
		t.Fatalf("diff %v", d)
	}
	why := strings.Join(func() []string {
		var o []string
		for _, x := range d["changed"].([]any)[0].(map[string]any)["changes"].([]any) {
			o = append(o, x.(string))
		}
		return o
	}(), "; ")
	if !strings.Contains(why, "missing values") || !strings.Contains(why, "input data changed") {
		t.Fatalf("changes %s", why)
	}
	bExpect(t, k.audit.do("GET", "/bundles/"+bid2+"/diff?against="+bid2, nil), 200, "")

	// sign-off: auditor and reviewer may; a preparer may not
	if r := k.prep.do("POST", "/bundles/"+bid2+"/signoffs", map[string]any{"decision": "signed_off"}); r.Status != 403 {
		t.Fatalf("preparer sign-off %d", r.Status)
	}
	bExpect(t, k.audit.do("POST", "/bundles/"+bid2+"/signoffs", map[string]any{"decision": "maybe"}), 400, "invalid_decision")
	bExpect(t, k.audit.do("POST", "/bundles/"+bid2+"/signoffs", map[string]any{"decision": "exceptions"}), 400, "note_required")
	s1 := bExpect(t, k.audit.do("POST", "/bundles/"+bid2+"/signoffs", map[string]any{"decision": "exceptions", "note": "Blood group missing for 3."}), 201, "")
	if s1["by_role"] != "auditor" || s1["decision_label"] != "Signed off with exceptions" {
		t.Fatalf("signoff %v", s1)
	}
	k.e.clock.Advance(time.Minute)
	bExpect(t, k.rev.do("POST", "/bundles/"+bid2+"/signoffs", map[string]any{"decision": "signed_off", "item_key": "field:emp.blood_group"}), 201, "")
	list := bExpect(t, k.prep.do("GET", "/bundles/"+bid2+"/signoffs", nil), 200, "")
	if len(list["signoffs"].([]any)) != 2 || list["current"].(map[string]any)["decision"] != "exceptions" || list["can_sign"] != false {
		t.Fatalf("signoffs %v", list)
	}
	// still read-only otherwise
	if r := k.audit.do("POST", "/bundles/"+bid2+"/chases", map[string]any{}); r.Status != 403 {
		t.Fatalf("auditor chase %d", r.Status)
	}
	if _, ok := auditActions(t, k.e.srv, k.prep.org)["signoff.exceptions"]; !ok {
		t.Fatal("sign-off not audited")
	}
	bExpect(t, k.prep.do("POST", "/bundles/"+bid2+"/chases", map[string]any{"item_keys": []string{"field:emp.blood_group"}, "to_email": "asha@client.example.test"}), 201, "")
	tr := bExpect(t, k.audit.do("GET", "/bundles/"+bid2+"/trail", nil), 200, "")
	kinds := map[string]bool{}
	for _, e := range tr["events"].([]any) {
		kinds[e.(map[string]any)["kind"].(string)] = true
	}
	if !kinds["run"] || !kinds["signoff"] || !kinds["chase"] {
		t.Fatalf("trail %v", tr)
	}
	other := k.e.client().mustRegister("other-trail@example.test")
	bExpect(t, other.do("GET", "/bundles/"+bid2+"/trail", nil), 404, "not_found")
	bExpect(t, other.do("GET", "/bundles/"+bid2+"/diff", nil), 404, "not_found")
}

func TestNoUploadMonthsAndCoverage(t *testing.T) {
	k := newReviewKit(t)
	cov := bExpect(t, k.audit.do("GET", "/datasets/"+k.ds+"/coverage", nil), 200, "")
	if len(cov["sites"].([]any)) == 0 || len(cov["periods"].([]any)) == 0 {
		t.Fatalf("coverage %v", cov)
	}
	// a range with a month before the data: every site misses it
	first := cov["periods"].([]any)[0].(string)
	before := alertsMonthAdd(first, -1)
	cov = bExpect(t, k.audit.do("GET", "/datasets/"+k.ds+"/coverage?from="+before+"&to="+first, nil), 200, "")
	sites := cov["sites"].([]any)
	if cov["no_upload_count"].(float64) != float64(len(sites)) {
		t.Fatalf("no upload count %v", cov)
	}
	if m := sites[0].(map[string]any)["months"].([]any); m[0].(map[string]any)["status"] != "no_upload" || m[1].(map[string]any)["status"] != "uploaded" {
		t.Fatalf("months %v", m)
	}
	bExpect(t, k.audit.do("GET", "/datasets/"+k.ds+"/coverage?from=2026-13", nil), 400, "invalid_period")
	bExpect(t, k.audit.do("GET", "/datasets/"+k.ds+"/coverage?from=2020-01&to=2026-01", nil), 400, "range_too_long")
	other := k.e.client().mustRegister("other-cov@example.test")
	bExpect(t, other.do("GET", "/datasets/"+k.ds+"/coverage", nil), 404, "not_found")
}

func TestPortfolioNoUploadFlag(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	m, rows := pfRows(t, adm, "?from=2026-07&to=2026-09")
	n := 0
	for _, x := range rows {
		if x["no_upload"] == true {
			n++
			if x["stage"] != "awaiting_data" {
				t.Fatalf("no upload row %v", x)
			}
		}
	}
	if n == 0 || m["totals"].(map[string]any)["no_upload"].(float64) != float64(n) {
		t.Fatalf("no upload %d totals %v", n, m["totals"])
	}
	_, only := pfRows(t, adm, "?from=2026-07&to=2026-09&no_upload=1")
	if len(only) != n {
		t.Fatalf("filter %d vs %d", len(only), n)
	}
}
