// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type rlLedgerView struct {
	DatasetID     string          `json:"dataset_id"`
	Provenance    string          `json:"provenance"`
	Applicable    map[string]int  `json:"applicable"`
	Possible      []rlOutput      `json:"possible"`
	Pending       []rlOutput      `json:"pending"`
	Groups        []rlGroup       `json:"groups"`
	Counts        map[string]int  `json:"counts"`
	NewlyPossible []rlOutput      `json:"newly_possible"`
	Declarations  []rlDeclaration `json:"declarations"`
}

func (v rlLedgerView) group(id string) (rlGroup, bool) {
	for _, g := range v.Groups {
		if g.ID == id {
			return g, true
		}
	}
	return rlGroup{}, false
}

func rlGet(t *testing.T, c *client, ds, loc, period string) rlLedgerView {
	t.Helper()
	q := url.Values{"dataset_id": {ds}, "location_ids": {loc}, "period": {period}, "tier": {"free"}}
	r := c.do("GET", "/readiness/ledger?"+q.Encode(), nil)
	if r.Status != http.StatusOK {
		t.Fatalf("ledger %d %s", r.Status, r.Body)
	}
	var v rlLedgerView
	decodeInto(t, r, &v)
	return v
}

func rlScope(ds, loc, period string, extra map[string]any) map[string]any {
	b := map[string]any{"dataset_id": ds, "location_ids": []string{loc}, "period": period, "tier": "free"}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

// rlBlankedDataset uploads the demo Bengaluru October data through the
// tailored template with the given columns blanked.
func rlBlankedDataset(t *testing.T, e *testEnv, c *client, dsID, loc string, blank map[string]bool) string {
	t.Helper()
	scope := `{"location_ids":["` + loc + `"],"period":"2025-10","tier":"free"}`
	tpl := c.do("GET", "/templates/input.xlsx?scope="+url.QueryEscape(scope), nil).Body
	ds, err := e.srv.repo.Dataset(c.org, dsID)
	if err != nil {
		t.Fatal(err)
	}
	locs, _ := e.srv.repo.ListLocations(c.org)
	up := c.upload("readiness.xlsx", tplFill(t, tpl, ds, locs, "Bengaluru HQ office", "2025-10", blank))
	if up.Status != http.StatusCreated {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	return up.json(t)["id"].(string)
}

func TestRLCountsOnDemoAndAfterSupplyingMissingField(t *testing.T) {
	e, c, dsID, ids := tplEnv(t)
	loc := ids["Bengaluru HQ office"]
	full := rlGet(t, c, dsID, loc, "2025-10")
	if full.Applicable["registers"] == 0 || full.Counts["possible"]+full.Counts["pending"] != full.Counts["applicable"] {
		t.Fatalf("counts %+v %+v", full.Applicable, full.Counts)
	}
	t.Logf("demo Bengaluru 2025-10: applicable %v, possible %d, pending %d, groups %d", full.Applicable, full.Counts["possible"], full.Counts["pending"], full.Counts["groups"])
	for _, g := range full.Groups {
		t.Logf("  pending group %s: %s → %s", g.ID, g.Title, strings.Join(g.Forms, ", "))
		if len(g.Fixes) == 0 || len(g.Forms) == 0 {
			t.Fatalf("group without fix path or outputs: %+v", g)
		}
	}

	blanked := rlBlankedDataset(t, e, c, dsID, loc, map[string]bool{"Employees.designation": true})
	before := rlGet(t, c, blanked, loc, "2025-10")
	g, ok := before.group("col:Employees.designation")
	if !ok || g.Blank == 0 || !g.Requestable || !strings.Contains(g.Title, "designation blank for") {
		t.Fatalf("designation group %+v", g)
	}
	if before.Counts["possible"] >= full.Counts["possible"]+1 {
		t.Fatalf("blanking designation did not reduce possible outputs")
	}
	// snapshot, then answer in chat: a new dataset version unlocks the outputs
	if r := c.do("POST", "/readiness/refresh", rlScope(blanked, loc, "2025-10", nil)); r.Status != 200 {
		t.Fatalf("refresh %d %s", r.Status, r.Body)
	}
	var answers []map[string]any
	for _, it := range g.Items {
		answers = append(answers, map[string]any{"employee_code": it.EmployeeCode, "location_id": it.LocationID, "period": it.Period, "value": "Executive"})
	}
	r := c.do("POST", "/readiness/answers", rlScope(blanked, loc, "2025-10", map[string]any{"group_id": g.ID, "answers": answers}))
	if r.Status != http.StatusCreated {
		t.Fatalf("answers %d %s", r.Status, r.Body)
	}
	var res struct {
		DatasetID  string       `json:"dataset_id"`
		Provenance string       `json:"provenance"`
		Ledger     rlLedgerView `json:"ledger"`
		Unlocked   []rlOutput   `json:"unlocked"`
		Message    string       `json:"message"`
	}
	decodeInto(t, r, &res)
	if res.DatasetID == blanked || !strings.HasPrefix(res.Provenance, "supplied in chat by ") {
		t.Fatalf("dataset version %s %q", res.DatasetID, res.Provenance)
	}
	nds, err := e.srv.repo.Dataset(c.org, res.DatasetID)
	if err != nil || nds.ParentID != blanked {
		t.Fatalf("parent %v %v", nds.ParentID, err)
	}
	for _, emp := range nds.Employees {
		if emp.LocationID == loc && emp.Designation == "" {
			t.Fatalf("%s still blank", emp.Code)
		}
	}
	orig, _ := e.srv.repo.Dataset(c.org, blanked)
	for _, emp := range orig.Employees {
		if emp.LocationID == loc && emp.Designation != "" {
			t.Fatal("the original dataset was changed")
		}
	}
	if _, still := res.Ledger.group("col:Employees.designation"); still {
		t.Fatal("designation still pending")
	}
	if res.Ledger.Counts["possible"] != full.Counts["possible"] {
		t.Fatalf("possible after answer %d, demo %d", res.Ledger.Counts["possible"], full.Counts["possible"])
	}
	if len(res.Unlocked) == 0 || !strings.Contains(res.Message, "now possible") {
		t.Fatalf("no unlock reported: %q %+v", res.Message, res.Unlocked)
	}
	// announced in the notifications centre and in the conversation
	if n := c.do("GET", "/notifications", nil); !strings.Contains(string(n.Body), "now possible") {
		t.Fatalf("notification missing: %s", n.Body)
	}
	if m := c.do("GET", "/myspace/conversation", nil); !strings.Contains(string(m.Body), "now possible") || !strings.Contains(string(m.Body), "readiness_unlock") {
		t.Fatalf("chat message missing: %s", m.Body)
	}
	// a second refresh of the same data unlocks nothing new
	r2 := c.do("POST", "/readiness/refresh", rlScope(res.DatasetID, loc, "2025-10", nil))
	var again rlLedgerView
	decodeInto(t, r2, &again)
	if len(again.NewlyPossible) != 0 {
		t.Fatalf("repeated unlock %+v", again.NewlyPossible)
	}
}

func TestRLQuestionsAskOneSmallGroup(t *testing.T) {
	e, c, dsID, ids := tplEnv(t)
	loc := ids["Bengaluru HQ office"]
	blanked := rlBlankedDataset(t, e, c, dsID, loc, map[string]bool{"Employees.designation": true})
	q := url.Values{"dataset_id": {blanked}, "location_ids": {loc}, "period": {"2025-10"}, "tier": {"free"}}
	var out struct {
		Question *rlQuestion `json:"question"`
	}
	skip := []string{}
	for i := 0; i < 20; i++ {
		q.Set("skip", strings.Join(skip, ","))
		decodeInto(t, c.do("GET", "/readiness/question?"+q.Encode(), nil), &out)
		if out.Question == nil || out.Question.GroupID == "col:Employees.designation" {
			break
		}
		skip = append(skip, out.Question.GroupID)
	}
	qq := out.Question
	if qq == nil || qq.Kind != "fill" || len(qq.Items) == 0 || len(qq.Items) > rlQuestionMax || !strings.Contains(qq.Prompt, "I need designation") ||
		!strings.Contains(qq.Prompt, "Bengaluru HQ office") || len(qq.Suggestions) == 0 && len(qq.Enum) == 0 {
		t.Fatalf("question %+v", qq)
	}
	// an event question is a yes/no
	q.Set("skip", "")
	found := false
	skip = nil
	for i := 0; i < 30; i++ {
		q.Set("skip", strings.Join(skip, ","))
		decodeInto(t, c.do("GET", "/readiness/question?"+q.Encode(), nil), &out)
		if out.Question == nil {
			break
		}
		if out.Question.Kind == "yes_no" {
			found = strings.HasPrefix(out.Question.Prompt, "Any ") && strings.HasSuffix(out.Question.Prompt, "Yes or No.")
			break
		}
		skip = append(skip, out.Question.GroupID)
	}
	if !found {
		t.Fatal("no yes/no event question")
	}
	// a value outside the input rules is refused
	bad := c.do("POST", "/readiness/answers", rlScope(blanked, loc, "2025-10", map[string]any{"group_id": "col:Employees.designation",
		"answers": []map[string]any{{"employee_code": "NOPE", "location_id": loc, "value": "x"}}}))
	if bad.Status != http.StatusBadRequest {
		t.Fatalf("unknown employee %d %s", bad.Status, bad.Body)
	}
}

func TestRLNoneThisPeriodDeclaration(t *testing.T) {
	e, c, dsID, ids := tplEnv(t)
	loc := ids["Pune plant"]
	before := rlGet(t, c, dsID, loc, "2025-10")
	var ev rlGroup
	for _, g := range before.Groups {
		if g.Kind == "no_event_data" {
			ev = g
			break
		}
	}
	if ev.ID == "" {
		t.Fatalf("no event group for the factory: %+v", before.Groups)
	}
	if ev.Fixes[0].Action != "declare_none" {
		t.Fatalf("fixes %+v", ev.Fixes)
	}
	r := c.do("POST", "/readiness/declarations", rlScope(dsID, loc, "2025-10", map[string]any{"group_id": ev.ID}))
	if r.Status != http.StatusCreated {
		t.Fatalf("declare %d %s", r.Status, r.Body)
	}
	var res struct {
		Declarations []rlDeclaration `json:"declarations"`
		Ledger       rlLedgerView    `json:"ledger"`
	}
	decodeInto(t, r, &res)
	if len(res.Declarations) == 0 || res.Declarations[0].EvidenceID == "" {
		t.Fatalf("declarations %+v", res.Declarations)
	}
	evd, err := e.srv.repo.RecordEvidence(c.org, res.Declarations[0].EvidenceID)
	if err != nil || evd.SubjectType != "declaration" || !strings.Contains(evd.Notes, "Declaration: no ") {
		t.Fatalf("evidence %+v %v", evd, err)
	}
	if _, still := res.Ledger.group(ev.ID); still {
		t.Fatal("declared sheet still pending")
	}
	if len(res.Ledger.Declarations) == 0 {
		t.Fatal("declaration not listed in the ledger")
	}
	// outputs blocked only by the missing event data are now possible
	for _, o := range before.Pending {
		if len(o.Blocking) == 1 && o.Blocking[0] == ev.ID {
			ok := false
			for _, p := range res.Ledger.Possible {
				ok = ok || p.FormatID == o.FormatID
			}
			if !ok {
				t.Fatalf("%s not possible after the declaration", o.Label)
			}
		}
	}
	// declaring again: nothing pending
	if r := c.do("POST", "/readiness/declarations", rlScope(dsID, loc, "2025-10", map[string]any{"group_id": ev.ID})); r.Status != http.StatusConflict {
		t.Fatalf("second declaration %d", r.Status)
	}
}

func TestRLRequestAndReminder(t *testing.T) {
	e, c, dsID, ids := tplEnv(t)
	loc := ids["Bengaluru HQ office"]
	blanked := rlBlankedDataset(t, e, c, dsID, loc, map[string]bool{"Employees.designation": true})
	if r := c.do("POST", "/readiness/refresh", rlScope(blanked, loc, "2025-10", nil)); r.Status != 200 {
		t.Fatalf("refresh %d", r.Status)
	}
	me := c.do("GET", "/me", nil).json(t)
	uid := me["user"].(map[string]any)["id"].(string)
	r := c.do("POST", "/readiness/requests", rlScope(blanked, loc, "2025-10", map[string]any{"group_id": "col:Employees.designation", "assignee_id": uid, "due_date": "2026-10-25"}))
	if r.Status != http.StatusCreated {
		t.Fatalf("request %d %s", r.Status, r.Body)
	}
	rq := r.json(t)
	if rq["status"] != "open" || !strings.Contains(string(r.Body), "emp.designation") {
		t.Fatalf("request %s", r.Body)
	}
	if dup := c.do("POST", "/readiness/requests", rlScope(blanked, loc, "2025-10", map[string]any{"group_id": "col:Employees.designation", "assignee_id": uid})); dup.Status != http.StatusConflict {
		t.Fatalf("duplicate %d", dup.Status)
	}
	// pending groups reach N's calendar seven days after they were first seen
	today := e.clock.Now().AddDate(0, 0, 8).Format("2006-01-02")
	items := e.srv.readinessCalendar(c.org, func(string) bool { return true }, today)
	found := false
	for _, it := range items {
		if strings.Contains(it.ID, "col:Employees.designation") && it.Kind == "missing_data" && it.Link != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no reminder item: %+v", items)
	}
	_ = time.Now
}
