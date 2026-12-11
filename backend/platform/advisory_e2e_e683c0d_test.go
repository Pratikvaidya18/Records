package platform

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// E2E e683c0d item 7: the advisory body carries no internal rule code and
// no bundle id. The check's plain title heads each finding.
func TestAdvisoryBodyHasNoRuleCodeOrBundleID(t *testing.T) {
	summary := []byte(`{"tier":"free","note":"n","report":{"tier":"free","checks_run":3,"checks_passed":1,"findings":[
 {"id":"CHILD-001::L1:E1:emp.dob","tier":"free","check":"CHILD-001","severity":"critical","blocking":true,"employee":"E1","message":"No child employed.","legal_ref":"Child and Adolescent Labour (P&R) Act 1986 s.3"},
 {"id":"X","tier":"free","check":"ZZZZ-999","severity":"warning","message":"Unknown check."}]}}`)
	d, err := bundleAdvisoryFromSummary(summary)
	if err != nil {
		t.Fatal(err)
	}
	meta := bundleAdvisoryMeta{Org: "Synthetic Org", BundleID: "bdl_9946e581e3586402523fa0f4", Period: "2026-09", Prepared: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)}
	body := strings.Join(bundleAdvisoryPages(d, meta), "\n")
	if strings.Contains(body, "bdl_") || strings.Contains(advisoryMetaLine(meta, "labour_code"), "bdl_") {
		t.Error("bundle id printed in the advisory")
	}
	if m := regexp.MustCompile(`\b[A-Z]{3,5}-\d{3}\b`).FindString(body); m != "" {
		t.Errorf("rule code %s printed in the advisory body", m)
	}
	if !strings.Contains(body, "No child employed") {
		t.Error("the check title is not the finding heading")
	}
	if advisoryCheckTitle("ZZZZ-999") != "Finding" || advisoryCheckTitle("") != "Finding" {
		t.Error("an unknown check must print as Finding, not its code")
	}
}
