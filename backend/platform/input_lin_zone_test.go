package platform

import "testing"

// The standard upload's Locations sheet carries the minimum-wage zone and the
// LIN, so zone-wise minimum-wage checks can run and Labour Code registers
// print the LIN.
func TestLocationsSheetHasMWZoneAndLIN(t *testing.T) {
	sh, ok := sheetByName("Locations")
	if !ok {
		t.Fatal("no Locations sheet")
	}
	for _, c := range []string{"mw_zone", "reg_lin"} {
		if sh.col(c) < 0 {
			t.Errorf("Locations sheet lacks %s", c)
		}
	}
	found := false
	for _, rc := range locRegCols {
		if rc.col == "reg_lin" && rc.key == "lin" {
			found = true
		}
	}
	if !found || !contains(registrationKeys, "lin") {
		t.Error("lin is not a registration key")
	}
}
