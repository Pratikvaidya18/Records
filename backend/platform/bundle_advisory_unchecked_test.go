package platform

import (
	"strings"
	"testing"
)

// O-07b regression: the staging advisory (bdl_47a37973…, p13) printed the
// engine's raw "Not checked" reasons, e.g. "PAYR-034: advance recoveries …".
var o07bUnchecked = []string{
	"INTE-020: date of birth not supplied for some employees",
	"PAYR-034: advance recoveries whose advance may predate the selected periods",
	"SEPA-093: full-and-final settlement status is not in the upload (optional Employees.fnf_status column)",
	"CHILD-001: date of birth not supplied for some employees",
}

func TestAdvisoryUncheckedTextHidesRuleCodes(t *testing.T) {
	want := map[string]string{
		o07bUnchecked[0]:                                  "Possible child labour violation - date of birth not supplied for some employees",
		o07bUnchecked[1]:                                  "Advance recovery without reference - advance recoveries whose advance may predate the selected periods",
		o07bUnchecked[2]:                                  "Exit recorded but FnF status missing - full-and-final settlement status is not in the upload (optional Employees.fnf_status column)",
		o07bUnchecked[3]:                                  "No child employed: age at joining at least 14 - date of birth not supplied for some employees",
		"ZZZZ-999: something unknown":                     "Something unknown",
		"basic + DA: no record carries DA":                "Basic + DA: no record carries DA",
		"see PAYR-034 and QQQQ-111 for the related check": `See "Advance recovery without reference" and another check for the related check`,
	}
	for in, w := range want {
		if got := advisoryUncheckedText(in); got != w {
			t.Errorf("advisoryUncheckedText(%q)\n got  %q\n want %q", in, got, w)
		}
	}
}

func TestBundleAdvisoryNotCheckedPrintsNoRuleCodes(t *testing.T) {
	d := bundleAdvisory{Unchecked: o07bUnchecked, Coverage: "c", Marks: "m"}
	h := strings.Join(bundleAdvisoryPages(d, bundleAdvisoryMeta{Org: "Org"}), "")
	if !strings.Contains(h, "<h2>Not checked</h2>") {
		t.Fatal("Not checked section missing")
	}
	if codes := advisoryInlineCode.FindAllString(h, -1); len(codes) > 0 {
		t.Fatalf("raw rule codes printed: %v", codes)
	}
	for _, w := range []string{"Advance recovery without reference - advance recoveries", "Exit recorded but FnF status missing - full-and-final"} {
		if !strings.Contains(h, w) {
			t.Errorf("missing %q", w)
		}
	}
	old := strings.Join(advisoryPages(&advisoryReport{Unchecked: o07bUnchecked}, "Org"), "")
	if codes := advisoryInlineCode.FindAllString(old, -1); len(codes) > 0 {
		t.Fatalf("dataset advisory prints raw rule codes: %v", codes)
	}
}
