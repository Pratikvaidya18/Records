// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Social Security (Maharashtra) Rules, 2026 (Gazette Ex. Part I-L No. 103,
// 1 Dec 2026; in force on publication): Form XIII (rule 72(2)), the
// employer's notice for payment / rejecting claim of gratuity, applies from
// 01-12-2026. A November 2026 wage period does not pick it; December does.
func TestMHGratuityFormXIIIEffectiveFrom(t *testing.T) {
	const id = "karma-lc-maharashtra-code-ss-xiii-notice-for-payment-of-gratuity"
	mh := workforce.Location{ID: "L-MH", Name: "Pune plant (synthetic)", State: "Maharashtra", EstablishmentTypes: []string{"factory"}}
	m, lib := resolveOne(t, mh, "2026-11")
	e := entry(t, lib, id)
	if e.ValidFrom != "2026-12-01" || e.State != "Maharashtra" || e.ActCode != "code_ss" || e.RulesStatus != "final" || e.RuleRef != "[See Rule 72(2)]" {
		t.Fatalf("entry: valid_from %q state %q act %q rules %q rule %q", e.ValidFrom, e.State, e.ActCode, e.RulesStatus, e.RuleRef)
	}
	if a, ok := m[id]; ok && a.State == "applicable" {
		t.Errorf("Nov 2026 (before 01-12-2026) picked Form XIII: %+v", a)
	}
	m, _ = resolveOne(t, mh, "2026-12")
	if a := m[id]; a.State != "applicable" || !strings.HasPrefix(a.Reason, "State final: Maharashtra code_ss") {
		t.Errorf("Dec 2026 Form XIII: %+v", a)
	}
	// Other states never get the Maharashtra form.
	gj := workforce.Location{ID: "L-GJ", Name: "Vadodara plant (synthetic)", State: "Gujarat", EstablishmentTypes: []string{"factory"}}
	m, _ = resolveOne(t, gj, "2026-12")
	if _, ok := m[id]; ok {
		t.Errorf("Gujarat lists the Maharashtra Form XIII: %+v", m[id])
	}
}
