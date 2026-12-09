package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// earn.gratuity and earn.night_shift_allowance are upload keys now, so the
// rules that read them can fire; gratuity is left out of the monthly s.2(y)
// test and out of ESI wages.
func TestGratuityAndNightShiftKeys(t *testing.T) {
	for _, k := range []string{"gratuity", "night_shift_allowance"} {
		found := false
		for _, x := range workforce.EarningKeys {
			found = found || x == k
		}
		if !found {
			t.Fatalf("%s is not an earning key", k)
		}
	}
	f := rcRBase()
	f.m(0).Earnings["night_shift_allowance"] = "500.00"
	f.m(0).Shift = ""
	f.m(0).Earnings["gratuity"] = "0.00"
	rep := validateOverlay(t, f, nil)
	if len(ruleFindings(rep, "ATTE-053")) == 0 {
		t.Error("ATTE-053 did not fire on a night shift allowance without shift coding")
	}
	for _, fd := range ruleFindings(rep, "DQ-007") {
		if strings.Contains(fd.Field, "gratuity") || strings.Contains(fd.Field, "night_shift") {
			t.Errorf("DQ-007 calls a known key unrecognised: %+v", fd)
		}
	}
	if !strings.Contains(DefaultWageTreatment("gratuity"), "left out of the monthly test") {
		t.Errorf("gratuity treatment %q", DefaultWageTreatment("gratuity"))
	}
	esi := false
	for _, k := range ESIExcludedEarnings {
		esi = esi || k == "gratuity"
	}
	if !esi {
		t.Error("gratuity counted in ESI wages")
	}
}
