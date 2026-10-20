// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"testing"

	"interim-registers/workforce"
)

func TestRulesCatalogueEndpointPublic(t *testing.T) {
	e := newEnv(t)
	r := e.client().do("GET", "/validation/rules", nil)
	if r.Status != 200 {
		t.Fatalf("catalogue %d", r.Status)
	}
	m := r.json(t)
	rules, _ := m["rules"].([]any)
	if len(rules) < 150 {
		t.Fatalf("catalogue has %d rules", len(rules))
	}
	counts, _ := m["counts"].(map[string]any)
	plan, _ := counts["plan_cumulative"].(map[string]any)
	if plan["free"].(float64) <= 0 || plan["platinum"].(float64) != float64(len(rules)) {
		t.Fatalf("plan counts %v for %d rules", plan, len(rules))
	}
}

func TestRulesMastersValidationAndTemplate(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("masters@example.com")
	bad := c.do("PUT", "/masters/component_mapping", map[string]any{"rows": []map[string]string{{"salary_head": "basic", "head_type": "Bonus"}}})
	if bad.Status != 422 && bad.Status != 400 {
		t.Fatalf("invalid master row accepted: %d %s", bad.Status, bad.Body)
	}
	ok := c.do("PUT", "/masters/company_policy", map[string]any{"rows": []map[string]string{{"company_code": "DEMO", "wage_payment_due_day": "7"}}})
	if ok.Status != 200 {
		t.Fatalf("valid policy row %d %s", ok.Status, ok.Body)
	}
	if r := c.do("GET", "/masters/nope", nil); r.Status != 404 {
		t.Fatalf("unknown master %d", r.Status)
	}
	if r := c.do("GET", "/masters/template.xlsx", nil); r.Status != 200 || !bytes.HasPrefix(r.Body, []byte("PK")) {
		t.Fatalf("template %d", r.Status)
	}
	if r := c.do("GET", "/masters/mw_rates?seed=1", nil); r.Status != 400 {
		t.Fatalf("seed without state %d", r.Status)
	}
}

func TestRulesMergeClassificationWins(t *testing.T) {
	rows := []workforce.ComponentMapping{{SalaryHead: "hra", HeadType: "Earning", PFIncludible: "Include", Notes: "uploaded"}}
	got := rulesMergeClassification(rows, map[string]ComponentMaster{
		"hra":     {PFIncludible: "Exclude"},
		"special": {HeadType: "Earning", MWIncludible: "Review"},
	})
	if len(got) != 2 || got[0].PFIncludible != "Exclude" || got[0].HeadType != "Earning" || got[0].Notes != "uploaded" {
		t.Fatalf("merged hra %+v", got)
	}
	if got[1].SalaryHead != "special" || got[1].MWIncludible != "Review" {
		t.Fatalf("added special %+v", got[1])
	}
	if out := rulesMergeClassification(rows, nil); len(out) != 1 {
		t.Fatalf("no classification changed rows: %+v", out)
	}
}

func TestRulesCatalogueCategories(t *testing.T) {
	e := newEnv(t)
	m := e.client().do("GET", "/validation/rules", nil).json(t)
	cats := m["categories"].([]any)
	if len(cats) != 5 {
		t.Fatalf("categories %v", cats)
	}
	sum := 0.0
	for _, c := range cats {
		cm := c.(map[string]any)
		sum += cm["rules"].(float64)
		if cm["plan_cumulative"].(map[string]any)["platinum"].(float64) != cm["rules"].(float64) {
			t.Fatalf("%v: platinum count differs from total", cm["id"])
		}
	}
	if sum != m["total"].(float64) {
		t.Fatalf("categories add to %v, total %v", sum, m["total"])
	}
	for _, r := range m["rules"].([]any) {
		if r.(map[string]any)["category"] == "" {
			t.Fatalf("rule without category %v", r.(map[string]any)["id"])
		}
	}
}
