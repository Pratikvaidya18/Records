package main

import (
	"encoding/json"
	"fmt"
	"interim-registers/render"
	"net/http"
	"time"
)

// Output readiness answers, before the user fills in output scope, which
// supported draft outputs the current canonical facts can produce and exactly
// which record facts block each one. It reuses the renderer's own preflight
// (render.Validate) on a copy of the batch: nothing is stored, rendered or
// approved, and scope facts the user has not yet entered are listed rather than
// guessed. Placeholder scope is used only to isolate record-level blockers.

type outputReadiness struct {
	TemplateID     string    `json:"template_id"`
	Label          string    `json:"label"`
	Status         string    `json:"status"` // ready_for_scope | blocked_by_data_checks | blocked_by_record_facts
	Qualification  string    `json:"qualification"`
	RecordBlockers []Finding `json:"record_blockers"`
	DataBlockers   int       `json:"data_check_blockers"`
	ScopeRequired  []string  `json:"scope_required_at_preparation"`
}

var readinessTemplates = []struct{ id, label string }{
	{render.SummaryTemplate, "Data quality summary / v2"},
	{render.FormTemplate, "CLRA Form XVII / unqualified draft v2"},
}

// Codes that depend only on scope the user supplies at preparation time.
var scopeOnlyCodes = map[string]bool{
	"MISSING_REQUIRED_FORM_SCOPE": true, "INVALID_FORM_DATE": true, "INVALID_FORM_PERIOD": true,
	"CURRENCY_POLICY_REQUIRED": true, "MISSING_MANIFEST": true, "INVALID_MANIFEST": true,
	"INVALID_GENERATION_TIME": true, "FORM_PERIOD_SCOPE": true, "WARNING_ACKNOWLEDGEMENT_REQUIRED": true,
}

func outputReadinessRoute(w http.ResponseWriter, b *Batch) {
	raw, e := json.Marshal(b)
	if e != nil {
		fail(w, 500, "Could not read batch")
		return
	}
	out := []outputReadiness{}
	for _, t := range readinessTemplates {
		var c Batch
		if e := json.Unmarshal(raw, &c); e != nil {
			fail(w, 500, "Could not read batch")
			return
		}
		scope := map[string]string{"period": c.Period, "batch_id": c.ID}
		required := []string{}
		if t.id == render.FormTemplate {
			for _, k := range render.ScopeFields {
				required = append(required, k)
				scope[k] = "readiness-placeholder"
			}
			if start, e := time.Parse("2006-01", c.Period); e == nil {
				scope["wage_period_from"] = start.Format("2006-01-02")
				scope["wage_period_to"] = start.AddDate(0, 1, -1).Format("2006-01-02")
			}
			required = append(required, "currency", "money_scale")
			scope["currency"], scope["money_scale"] = "INR", "2"
		}
		_, rows, e := preparationManifest(&c, preparationRequest{t.id, scope, true}, "readiness-preflight", "read-only-preflight")
		if e != nil {
			fail(w, 500, e.Error())
			return
		}
		r := outputReadiness{TemplateID: t.id, Label: t.label, Qualification: "Unqualified development draft; not statutory-ready", RecordBlockers: []Finding{}, ScopeRequired: required}
		// Blocking data-check findings are already listed on the checks screen and
		// are only counted here. Blockers that preparation adds itself (e.g. a
		// multi-establishment Form XVII) appear nowhere else, so they are named.
		dataFinding := map[string]bool{}
		for _, f := range c.Findings {
			if f.Blocking {
				dataFinding[fmt.Sprint(f.Code, f.TableID, f.Row, f.Field)] = true
			}
		}
		for _, f := range c.OutputBlockers {
			switch {
			case scopeOnlyCodes[f.Code]:
			case dataFinding[fmt.Sprint(f.Code, f.TableID, f.Row, f.Field)]:
				r.DataBlockers++
			default:
				r.RecordBlockers = append(r.RecordBlockers, f)
			}
		}
		for _, blocker := range render.Validate(render.Request{TemplateID: t.id, ManifestHash: "readiness-preflight", GeneratedAt: now(), Scope: scope, Rows: rows}) {
			if scopeOnlyCodes[blocker.Code] {
				continue
			}
			f := Finding{Code: blocker.Code, Field: blocker.Field, Row: blocker.Row, Message: blocker.Message, Severity: "error", Blocking: true, NextStep: "Supply and map this source fact, then save mappings again", RuleVersion: t.id}
			if blocker.Row > 0 && blocker.Row <= len(c.Canonical) {
				f.EmployeeID = c.Canonical[blocker.Row-1].EmployeeID
				f.Sources = append([]string(nil), c.Canonical[blocker.Row-1].Sources...)
			}
			r.RecordBlockers = append(r.RecordBlockers, f)
		}
		switch {
		case r.DataBlockers > 0:
			r.Status = "blocked_by_data_checks"
		case len(r.RecordBlockers) > 0:
			r.Status = "blocked_by_record_facts"
		default:
			r.Status = "ready_for_scope"
		}
		out = append(out, r)
	}
	reply(w, 200, map[string]any{"batch_id": b.ID, "revision": b.Revision, "outputs": out})
}
