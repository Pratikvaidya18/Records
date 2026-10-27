// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"strings"
	"testing"

	"interim-registers/docreview"
)

func aiDRDoc() docreview.Document {
	return docreview.Document{ID: "doc1", FileName: "scan-0001.xlsx", FileKind: "xlsx",
		Table: &docreview.Table{Headers: []string{"Employee", "Leave earned", "Leave availed", "Leave balance", "Earned leave", "Casual leave"}}}
}

// Document Review's AI classifier: a suggestion with confidence and reasons
// through the AI service; the rule classifier when AI is off or down; and
// the uploader's label always wins.
func TestAIDocReviewClassifier(t *testing.T) {
	f := newAIFake(t)
	aiOn(t, f, false)
	k := newReviewKit(t)
	s, org := k.e.srv, k.admin.org
	if s.drClassifier() == nil {
		t.Fatal("the AI classifier is not installed")
	}
	items := []docreview.Item{{Key: "leave", Label: "Leave register", DocType: "leave_register", Kind: docreview.KindTable},
		{Key: "pf_challan", Label: "PF challan", DocType: "pf_challan", Kind: docreview.KindProof}}
	d := aiDRDoc()
	rules := docreview.ClassifyRules(d, items, drResolve)
	got := s.drClassify(context.Background(), org, d, items)
	if got.Source != "ai" || got.DocType != "leave_register" || got.Confidence <= rules.Confidence || got.Confidence >= 0.9 || len(got.Reasons) == 0 {
		t.Fatalf("AI path: %+v (rules %+v)", got, rules)
	}
	if !strings.Contains(strings.Join(got.Reasons, " "), "uploader's own label wins") {
		t.Fatalf("reasons %v", got.Reasons)
	}
	if !strings.Contains(aiAuditText(t, k.e), "ai.documents") {
		t.Fatal("classification not audited")
	}
	// the uploader's label wins over the AI suggestion
	d.Label, d.Suggestion = "pf_challan", got
	as, _ := docreview.Assign(items, []docreview.Document{d}, 0.5)
	if as[0].ItemKey != "pf_challan" || as[0].By != "user_label" {
		t.Fatalf("label did not win: %+v", as[0])
	}
	// AI unavailable: the rule classifier answers
	f.mu.Lock()
	f.down = true
	f.mu.Unlock()
	if got := s.drClassify(context.Background(), org, aiDRDoc(), items); got.Source != "rules" {
		t.Fatalf("model down: %+v", got)
	}
	// AI switched off for the organisation: rules
	f.mu.Lock()
	f.down = false
	f.mu.Unlock()
	settingsPut(k.admin, "ai.org_enabled", map[string]any{"scope": "org", "value": false, "reason": "client asked for no AI"})
	if got := s.drClassify(context.Background(), org, aiDRDoc(), items); got.Source != "rules" {
		t.Fatalf("AI off: %+v", got)
	}
}
