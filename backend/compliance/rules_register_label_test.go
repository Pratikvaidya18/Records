package compliance

import (
	"testing"

	"interim-registers/workforce"
)

// CONT-096 ("PE site code missing") blocks only the principal employer's
// Register of Contractors. The mass print found it refusing every CLRA
// "Register of Workmen employed by Contractor" because the label matcher
// keyed on the bare word "contractor".
func TestRegisterOfContractorsLabelScope(t *testing.T) {
	cases := []struct {
		title, act string
		want       bool
	}{
		{"Register of Contractors", "clra", true},
		{"Form XII Register of Contractors", "clra", true},
		{"Register of Workmen employed by Contractor", "clra", false},
		{"Register of Workmen Employed by Contractor", "clra", false},
		{"Register of Wages", "clra", false},
	}
	for _, c := range cases {
		e := workforce.FormatEntry{Title: c.title, ActCode: c.act, Kind: "register"}
		if got := registerLabelMatches("Register of Contractors", e); got != c.want {
			t.Errorf("%q: got %v want %v", c.title, got, c.want)
		}
	}
	// Other contractor labels keep the broad match.
	if !registerLabelMatches("ALL CLRA Registers", workforce.FormatEntry{Title: "Register of Workmen employed by Contractor", ActCode: "clra"}) {
		t.Error("ALL CLRA Registers no longer matches Form XIII")
	}
}
