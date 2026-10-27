// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"interim-registers/aisvc"
	"interim-registers/svc"
	"interim-registers/svc/contract"
)

type aiHostKit struct {
	k        *reviewKit
	audit    *svc.MemoryAuditor
	external *aisvc.Client // another module's account, acting for the org
	host     *svc.Host
}

// aiHostFor hosts the AI service on the shared framework, as svc_wiring.go
// does, makes Records' screens call it, and gives an external module an
// account for the demo organisation.
func aiHostFor(t *testing.T, k *reviewKit) *aiHostKit {
	t.Helper()
	key, hash := svc.NewKey("sa_records_platform")
	xkey, xhash := svc.NewKey("sa_audittool_1")
	acc, _ := svc.NewAccounts([]svc.Account{
		{ID: "sa_records_platform", Module: "records", Scopes: []string{"ai:*"}, Tenants: []string{"*"}, KeyHash: hash, RatePerMinute: 6000},
		{ID: "sa_audittool_1", Module: "audit-tool", Scopes: []string{"ai:*"}, Tenants: []string{k.admin.org}, KeyHash: xhash},
	})
	audit := &svc.MemoryAuditor{}
	entKey := []byte(strings.Repeat("r", 32))
	host, err := svc.NewHost(svc.HostConfig{Accounts: acc, EntitlementKey: entKey, Audit: audit, Now: k.e.clock.Now}, k.e.srv.AIService())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	c := &svc.Client{Key: key, HTTP: svc.InProcess(host)}
	k.e.srv.SetServices(c, entKey)
	k.e.srv.UseAIService(c)
	t.Cleanup(func() { aiSvcClients.Delete(k.e.srv) })
	org := k.admin.org
	ext := &aisvc.Client{C: &svc.Client{Key: xkey, HTTP: svc.InProcess(host)}, Options: func(context.Context) svc.CallOptions { return svc.CallOptions{Tenant: org} }}
	return &aiHostKit{k: k, audit: audit, external: ext, host: host}
}

// The spec lists exactly the operations the service serves.
func TestAIServiceSpecMatchesRoutes(t *testing.T) {
	e := newEnv(t)
	sp, err := contract.Parse(aisvc.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if probs := contract.CheckRoutes(sp, e.srv.AIService()); len(probs) > 0 {
		t.Fatalf("spec and service differ: %v", probs)
	}
}

// Any module calls the service through the shared framework: every
// operation returns the envelope with confidence, reasons, citations and
// the confirmation flag, and conforms to the spec.
func TestAIServiceForAnotherModule(t *testing.T) {
	f := newAIFake(t)
	f.alias["zqx base"] = "basic"
	aiOn(t, f, true)
	k := newReviewKit(t)
	h := aiHostFor(t, k)
	svcx, ctx := h.external, context.Background()

	ask, err := svcx.Ask(ctx, aisvc.AskRequest{Question: "What happens when a stop-run rule fails?"})
	if err != nil || ask.Status != "ok" || len(ask.Citations) == 0 || !ask.NeedsHumanConfirmation {
		t.Fatalf("qa %+v %v", ask, err)
	}
	mh, err := svcx.MapHeaders(ctx, aisvc.MapHeadersRequest{Headers: []string{"Zqx Base"}, Samples: [][]string{{"12000"}}})
	for i := 0; err == nil && mh.Result.Warming && i < 50; i++ {
		mh, err = svcx.MapHeaders(ctx, aisvc.MapHeadersRequest{Headers: []string{"Zqx Base"}, Samples: [][]string{{"12000"}}})
	}
	if err != nil || len(mh.Result.Matches) != 1 || mh.Result.Matches[0].Target != "earn_basic" || !mh.NeedsHumanConfirmation {
		t.Fatalf("map %+v %v", mh, err)
	}
	al, err := svcx.ClassifyAllowance(ctx, aisvc.AllowanceRequest{Name: "House Rent Allw"})
	if err != nil || al.Result.Component != "hra" || al.Result.S2Y.Clause != "f" || al.Result.PF.Treatment != "Exclude" || len(al.Citations) != 3 || !al.NeedsHumanConfirmation {
		t.Fatalf("allowance %+v %v", al, err)
	}
	cc, err := svcx.CheckCompleteness(ctx, aisvc.CompletenessRequest{Required: []string{"code", "name"}, KeyField: "code",
		Rows: []map[string]string{{"code": "E1", "name": "A"}, {"code": "E2", "name": ""}}, ExpectedKeys: []string{"E1", "E2", "E3"}})
	if err != nil || cc.Result.Complete != 1 || len(cc.Result.RowGaps) != 1 || cc.Result.RowGaps[0].Key != "E2" || strings.Join(cc.Result.MissingKeys, ",") != "E3" || cc.NeedsHumanConfirmation {
		t.Fatalf("completeness %+v %v", cc, err)
	}
	ex, err := svcx.Extract(ctx, aisvc.ExtractRequest{Image: aiTestPNG(t)})
	if err != nil || len(ex.Result.Rows) != 2 || !ex.Result.Rows[0][0].NeedsConfirmation {
		t.Fatalf("extract %+v %v", ex, err)
	}
	// summaries draft from the facts the module gives; nothing is written
	if _, err := svcx.Summarise(ctx, aisvc.SummaryRequest{Facts: []aisvc.Fact{{ID: "f1", Text: "x"}}}); err != nil {
		t.Fatalf("summary as a module: %v", err)
	}
	// a module may not act as a Records user
	if _, err := svcx.Ask(ctx, aisvc.AskRequest{Question: "Explain the rule categories", OnBehalfOf: "u_any"}); err == nil || !strings.Contains(err.Error(), "on_behalf_of_refused") {
		t.Fatalf("on_behalf_of from a module: %v", err)
	}
	// responses conform to the spec
	sp, _ := contract.Parse(aisvc.OpenAPI)
	b, _ := json.Marshal(cc)
	if err := sp.ValidateResponse("POST", "/svc/ai/v1/check-completeness", 200, b); err != nil {
		t.Fatalf("completeness response vs spec: %v", err)
	}
	b, _ = json.Marshal(al)
	if err := sp.ValidateResponse("POST", "/svc/ai/v1/classify-allowance", 200, b); err != nil {
		t.Fatalf("allowance response vs spec: %v", err)
	}
	for _, r := range h.audit.Records() {
		if r.Module != "audit-tool" || r.Tenant != k.admin.org {
			t.Fatalf("service audit %+v", r)
		}
	}
}

// Records' own screens call the AI through the same host, as the signed-in
// user, and switching AI off for the organisation stops both paths.
func TestAIServiceRecordsCallsThroughTheHost(t *testing.T) {
	f := newAIFake(t)
	aiOn(t, f, false)
	k := newReviewKit(t)
	h := aiHostFor(t, k)
	bExpect(t, aiAsk(k.prep, "What happens when a stop-run rule fails?"), 200, "")
	recs := h.audit.Records()
	if len(recs) == 0 || recs[len(recs)-1].Module != "records" || recs[len(recs)-1].Operation != aisvc.OpAsk || recs[len(recs)-1].Tenant != k.prep.org {
		t.Fatalf("Records did not call through the host: %+v", recs)
	}
	// the tools ran as the asking user: an auditor cannot run the checks
	aud := bExpect(t, aiAsk(k.audit, "What errors are in my data?"), 200, "")
	if notes := strings.Join(aiStrings(aud["tool_notes"]), ";"); !strings.Contains(notes, "your role cannot run the checks") {
		t.Fatalf("auditor tool notes through the host: %s", notes)
	}
	settingsPut(k.admin, "ai.org_enabled", map[string]any{"scope": "org", "value": false, "reason": "client asked for no AI"})
	bExpect(t, aiAsk(k.prep, "Explain the rule categories"), 409, "ai_off")
	if _, err := h.external.Ask(context.Background(), aisvc.AskRequest{Question: "Explain the rule categories"}); err == nil || !strings.Contains(err.Error(), "ai_off") {
		t.Fatalf("module not gated: %v", err)
	}
	if _, err := h.external.CheckCompleteness(context.Background(), aisvc.CompletenessRequest{Required: []string{"a"}, Rows: []map[string]string{{"a": "1"}}}); err != nil {
		t.Fatalf("completeness with AI off: %v", err)
	}
}

// Allowance classification: past decisions lead, the statutory treatment
// comes from the table with its citation, the values pattern refines PF, and
// nothing is recorded until a person saves the decision.
func TestAIAllowanceClassification(t *testing.T) {
	f := newAIFake(t)
	aiOn(t, f, false)
	k := newReviewKit(t)
	bExpect(t, k.prep.do("POST", "/mapping/synonyms", map[string]any{"label": "Zqx Pay", "target": "earn_special"}), 201, "")
	r := bExpect(t, k.prep.do("POST", "/ai/classify", map[string]any{"name": "Zqx Pay"}), 200, "")
	if r["component"] != "special" || r["basis"] != "past_decision" || r["label"] != "AI suggestion" || r["needs_human_confirmation"] != true {
		t.Fatalf("past decision %v", r)
	}
	r = bExpect(t, k.prep.do("POST", "/ai/classify", map[string]any{"name": "Conv. Allow", "key": "conveyance", "dataset_id": k.ds}), 200, "")
	s2y := r["s2y"].(map[string]any)
	if r["component"] != "conveyance" || s2y["clause"] != "d" || !strings.Contains(s2y["cite"].(string), "s.2(y)(d)") {
		t.Fatalf("conveyance %v", r)
	}
	// nothing was decided
	cl := bExpect(t, k.prep.do("GET", "/facts/classification", nil), 200, "")
	for _, c := range cl["components"].([]any) {
		if m := c.(map[string]any); m["key"] == "conveyance" && m["status"] != "not_classified" {
			t.Fatalf("suggestion applied by itself: %v", m)
		}
	}
	bExpect(t, k.prep.do("POST", "/ai/classify", map[string]any{"name": ""}), 400, "bad_name")
	bExpect(t, k.prep.do("POST", "/ai/classify", map[string]any{"name": "x", "key": "nonsense"}), 400, "unknown_component")
	// a fixed amount paid to everyone reads as basic wages for PF
	p := aiPatternOf([]monthLike{{"E1", "2026-07", map[string]string{"special": "1000"}}, {"E1", "2026-08", map[string]string{"special": "1000"}},
		{"E2", "2026-07", map[string]string{"special": "500"}}, {"E2", "2026-08", map[string]string{"special": "500"}}}, "special", 2)
	if p == nil || !p.Fixed || p.PaidShare != 1 {
		t.Fatalf("pattern %+v", p)
	}
	sg, _, err := k.e.srv.aiClassify(context.Background(), k.e.srv.aiFor("").Client, nil, "Spl. Allowance", "special", p)
	if err != nil || sg.PF.Treatment != "Include" {
		t.Fatalf("pattern did not refine PF: %+v %v", sg, err)
	}
	var doc struct{ Classes []aiAllowanceClass }
	if json.Unmarshal(aiAllowancesJSON, &doc) != nil || len(doc.Classes) != 10 {
		t.Fatal("allowance table must list the ten components")
	}
	for _, c := range doc.Classes {
		if c.S2Y.Cite == "" || c.PF.Cite == "" || c.ESI.Cite == "" || len(c.Aliases) < 8 {
			t.Fatalf("component %s lacks citations or names", c.ID)
		}
	}
}
