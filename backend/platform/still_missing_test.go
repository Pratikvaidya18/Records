package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func smItems(t *testing.T, m map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, it := range m["items"].([]any) {
		x := it.(map[string]any)
		out[x["key"].(string)] = x
	}
	return out
}

func TestStillMissingChaseAndArrival(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	b, _ := k.e.srv.repo.Bundle(k.prep.org, bid)
	for i := range b.Items {
		if b.Items[i].MissingByBinding == nil {
			b.Items[i].MissingByBinding = map[string]int{}
		}
		b.Items[i].MissingByBinding["emp.blood_group"] = 3
		b.Items[i].MissingByBinding["earn.washing_allowance"] = 3
		b.Items[i].MissingByBinding["att.days_worked"] = 2
		b.Items[i].MissingByBinding["calc.age"] = 1
	}
	_ = k.e.srv.repo.PutBundle(b)

	sm := bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/still-missing", nil), 200, "")
	_ = sm
	items := smItems(t, sm)
	bg, wa, att := items["field:emp.blood_group"], items["field:earn.washing_allowance"], items["sheet:att.days_worked"]
	if bg == nil || wa == nil || att == nil {
		t.Fatalf("items %v", sm)
	}
	if items["sheet:calc.age"] != nil || items["field:calc.age"] != nil {
		t.Fatal("computed fields are not chased")
	}
	bgOut := bg["outstanding"].(float64)
	if bg["status"] != "missing" || bgOut < 2 || bg["received"].(float64) != 0 || att["outstanding"].(float64) == 0 {
		t.Fatalf("before chase %v %v", bg, att)
	}
	if sm["data_newer"] != false || !strings.Contains(sm["note"].(string), "Nothing was emailed") {
		t.Fatalf("report %v", sm)
	}

	// validation of the chase
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:nope"}}), 400, "unknown_item")
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"to_email": "not an email"}), 400, "invalid_request")
	bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"due_date": "20-10-2026"}), 400, "invalid_request")
	// an auditor reads but cannot chase
	if r := k.audit.do("POST", "/bundles/"+bid+"/chases", map[string]any{}); r.Status != 403 {
		t.Fatalf("auditor chase %d %s", r.Status, r.Body)
	}

	ch := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{
		"item_keys": []string{"field:emp.blood_group", "sheet:att.days_worked"}, "to_name": "Asha (client HR)",
		"to_email": "asha@client.example.test", "due_date": "2026-10-01", "note": "Synthetic test chase."}), 201, "")
	msg := ch["message"].(map[string]any)
	body := msg["body"].(string)
	if ch["sent"] != false || !strings.Contains(body, "Dear Asha (client HR)") || !strings.Contains(body, "2026-10-01") ||
		!strings.Contains(body, "Attendance sheet") || strings.Contains(body, "washing") || !strings.Contains(msg["subject"].(string), "Still needed") {
		t.Fatalf("chase message %v", ch)
	}
	chaseID := ch["chase"].(map[string]any)["id"].(string)

	sm = bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/still-missing", nil), 200, "")
	items = smItems(t, sm)
	bg = items["field:emp.blood_group"]
	if bg["status"] != "chased" || bg["chase_count"].(float64) != 1 || bg["owner_name"] != "Asha (client HR)" ||
		bg["due_date"] != "2026-10-01" || bg["overdue"] != true || bg["last_chased_at"] == nil {
		t.Fatalf("after chase %v", bg)
	}
	if items["field:earn.washing_allowance"]["status"] != "missing" {
		t.Fatalf("unchased item changed %v", items["field:earn.washing_allowance"])
	}
	if sm["counts"].(map[string]any)["overdue"].(float64) != 2 || sm["last_chased_at"] == nil {
		t.Fatalf("counts %v", sm["counts"])
	}

	// an in-app request for the fields; a chase adds history to it
	revID := k.userID(k.rev)
	rq := bExpect(t, k.prep.do("POST", "/requests", map[string]any{"bundle_id": bid, "fields": []string{"emp.blood_group", "earn.washing_allowance"}, "assignee_id": revID, "due_date": "2026-10-25"}), 201, "")
	rid := rq["id"].(string)
	items = smItems(t, bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/still-missing", nil), 200, ""))
	if w := items["field:earn.washing_allowance"]; w["status"] != "requested" || w["request_id"] != rid || w["owner_kind"] != "member" || w["due_date"] != "2026-10-25" || w["overdue"] != false {
		t.Fatalf("requested %v", w)
	}
	ch2 := bExpect(t, k.prep.do("POST", "/bundles/"+bid+"/chases", map[string]any{"item_keys": []string{"field:earn.washing_allowance"}}), 201, "")
	if ids := ch2["chase"].(map[string]any)["request_ids"].([]any); len(ids) != 1 || ids[0] != rid {
		t.Fatalf("chase request ids %v", ch2)
	}
	full := bExpect(t, k.rev.do("GET", "/requests/"+rid, nil), 200, "")
	chasedSeen := false
	for _, h := range full["history"].([]any) {
		if h.(map[string]any)["action"] == "chased" {
			chasedSeen = true
		}
	}
	if !chasedSeen {
		t.Fatalf("request history %v", full["history"])
	}

	// the assignee answers one value of each field; on accept they arrive
	ri := full["items"].([]any)
	bgIdx, waIdx := -1, -1
	for i, it := range ri {
		m := it.(map[string]any)
		if m["field"] == "emp.blood_group" && bgIdx < 0 {
			bgIdx = i
		}
		if m["field"] == "earn.washing_allowance" && waIdx < 0 {
			waIdx = i
		}
	}
	bExpect(t, k.rev.do("POST", "/requests/"+rid+"/answer", map[string]any{"answers": []any{map[string]any{"index": bgIdx, "value": "O+"}, map[string]any{"index": waIdx, "value": "150"}}, "submit": true}), 200, "")
	items = smItems(t, bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/still-missing", nil), 200, ""))
	if items["field:emp.blood_group"]["status"] != "answered" {
		t.Fatalf("answered %v", items["field:emp.blood_group"])
	}
	acc := bExpect(t, k.prep.do("POST", "/requests/"+rid+"/decision", map[string]any{"decision": "accept"}), 200, "")
	sm = bExpect(t, k.prep.do("GET", "/bundles/"+bid+"/still-missing", nil), 200, "")
	if sm["current_dataset_id"] != acc["result_dataset_id"] || sm["data_newer"] != true {
		t.Fatalf("current dataset %v vs %v", sm["current_dataset_id"], acc["result_dataset_id"])
	}
	items = smItems(t, sm)
	bg = items["field:emp.blood_group"]
	if bg["received"].(float64) != 1 || bg["outstanding"].(float64) != bgOut-1 {
		t.Fatalf("blood group after arrival %v (was %v outstanding)", bg, bgOut)
	}
	if bgOut == 1 && bg["status"] != "received" {
		t.Fatalf("status %v", bg)
	}
	if w := items["field:earn.washing_allowance"]; w["received"].(float64) != 1 {
		t.Fatalf("washing allowance after arrival %v", w)
	}

	// the message downloads as text; the chase list keeps the history
	r := k.prep.do("GET", "/bundles/"+bid+"/chases/"+chaseID+"/message.txt", nil)
	if r.Status != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain") || !strings.Contains(string(r.Body), "Subject: Still needed") ||
		!strings.Contains(string(r.Body), "To: Asha (client HR) <asha@client.example.test>") || !strings.Contains(r.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download %d %v %s", r.Status, r.Header, r.Body)
	}
	list := bExpect(t, k.audit.do("GET", "/bundles/"+bid+"/chases", nil), 200, "")
	if cs := list["chases"].([]any); len(cs) != 2 || cs[0].(map[string]any)["sent"] != false {
		t.Fatalf("chase list %v", list)
	}

	other := k.e.client().mustRegister("other-chase@example.test")
	bExpect(t, other.do("GET", "/bundles/"+bid+"/still-missing", nil), 404, "not_found")
	bExpect(t, other.do("GET", "/bundles/"+bid+"/chases", nil), 404, "not_found")
	bExpect(t, other.do("POST", "/bundles/"+bid+"/chases", map[string]any{}), 404, "not_found")
	bExpect(t, other.do("GET", "/bundles/"+bid+"/chases/"+chaseID+"/message.txt", nil), 404, "not_found")
}

func TestStillMissingCheckItems(t *testing.T) {
	before := []workforce.RuleBlock{
		{RuleID: "R1", Message: "UAN missing", FixHint: "Send the UAN", LocationID: "L1", Period: "2026-08", Employee: "E1"},
		{RuleID: "R1", Message: "UAN missing", LocationID: "L1", Period: "2026-08", Employee: "E2"},
		{RuleID: "R2", Message: "Minimum wage", LocationID: "L1", Period: "2026-08", Employee: "E3"},
	}
	now := []workforce.RuleBlock{{RuleID: "R1", Message: "UAN missing", FixHint: "Send the UAN", LocationID: "L1", Period: "2026-08", Employee: "E2"}}
	got := checkItems(before, now)
	if len(got) != 2 || got[0].Key != "check:R1" || got[0].Outstanding != 1 || got[0].Received != 1 || got[0].Employees[0] != "E2" || got[0].FixHint != "Send the UAN" {
		t.Fatalf("R1 %+v", got)
	}
	if got[1].Key != "check:R2" || got[1].Outstanding != 0 || got[1].Received != 1 {
		t.Fatalf("R2 %+v", got[1])
	}
}
