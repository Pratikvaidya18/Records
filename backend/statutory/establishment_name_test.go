package statutory

import "testing"

func TestEstablishmentName(t *testing.T) {
	for _, c := range []struct{ emp, site, want string }{
		{"Acme Retail Pvt Ltd", "Bengaluru HQ office", "Acme Retail Pvt Ltd (Bengaluru HQ office)"},
		{"Acme Retail Pvt Ltd", "", "Acme Retail Pvt Ltd"},
		{"", "Bengaluru HQ office", "Bengaluru HQ office"},
		{"Acme Retail Pvt Ltd", "acme retail pvt ltd", "Acme Retail Pvt Ltd"},
		{"Karma Demo Pvt Ltd (SYNTHETIC)", "Karma Demo Pvt Ltd - Bengaluru Site", "Karma Demo Pvt Ltd - Bengaluru Site"},
	} {
		if got := establishmentName(c.emp, c.site); got != c.want {
			t.Errorf("%q + %q = %q, want %q", c.emp, c.site, got, c.want)
		}
	}
}
