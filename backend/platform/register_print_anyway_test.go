package platform

import (
	"encoding/json"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// The advisory's "I have read this. Print the registers" sends print_anyway
// on POST /bundles. The bundle keeps it on its request and each register
// then prints with the observation note instead of being refused.
func TestBundlePrintAnywayReachesTheRegisterDecision(t *testing.T) {
	var req workforce.BundleRequest
	if err := json.Unmarshal([]byte(`{"dataset_id":"ds_1","period_from":"2026-09","period_to":"2026-09","print_anyway":true}`), &req); err != nil || !req.PrintAnyway {
		t.Fatalf("print_anyway should decode onto the bundle request: %+v %v", req, err)
	}
	block := []workforce.RuleBlock{{RuleID: "PF-001", Message: "UAN missing", Statutory: true, Tier: "basic", Registers: []string{"ALL"}, LocationID: "loc_1", Period: "2026-09"}}
	entry := workforce.FormatEntry{Kind: "register", Title: "Register of wages", FormCode: "Form XVII"}
	it := BundleItem{N: 1, LocationID: "loc_1", Period: "2026-09"}
	s := &Server{}

	normal := Bundle{ID: "bdl_test_print_normal", Request: workforce.BundleRequest{DatasetID: "ds_1"}}
	anyway := Bundle{ID: "bdl_test_print_anyway", Request: req}
	for _, b := range []Bundle{normal, anyway} {
		rulesBundleBlockCache.Store(b.ID, block)
		defer rulesBundleBlockCache.Delete(b.ID)
	}
	if _, err := s.bundleRegisterBlock(normal, it, entry); err == nil || !strings.Contains(err.Error(), "statutory") {
		t.Fatalf("without print_anyway a statutory failure refuses the register: %v", err)
	}
	warn, err := s.bundleRegisterBlock(anyway, it, entry)
	if err != nil || !strings.Contains(warn, "Advisory Report") {
		t.Fatalf("with print_anyway the register prints with the note: warn %q err %v", warn, err)
	}
	// another location or month is not touched by this block
	if warn, err := s.bundleRegisterBlock(normal, BundleItem{N: 2, LocationID: "loc_2", Period: "2026-09"}, entry); err != nil || warn != "" {
		t.Fatalf("a block for loc_1 must not stop loc_2: warn %q err %v", warn, err)
	}
}
