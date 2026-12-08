// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"
)

// The rest-day multiplier comes from the state entry once its Code on Wages
// rules are in force (Gazette text read), and from the Central floor before.
func TestRestDayMultiplierSources(t *testing.T) {
	e := MustNew()
	for _, c := range []struct{ state, date, jur, status string }{
		{"Maharashtra", "2026-11-05", "Maharashtra", "official_verified"},
		{"Maharashtra", "2026-11-04", "Central", "engineering_default"},
		{"Delhi", "2026-12-03", "Delhi", "official_verified"},
		{"Delhi", "2026-12-02", "Central", "engineering_default"},
		{"Karnataka", "2026-12-09", "Central", "engineering_default"},
	} {
		p, ok := e.rp("wages.rest_day_work_multiplier", c.state, "", c.date)
		if !ok {
			p, ok = e.rp("wages.rest_day_work_multiplier", "Central", "", c.date)
		}
		if !ok || p.Jurisdiction != c.jur || p.Provenance.Status != c.status || p.Value != "2" {
			t.Errorf("%s %s: got %s %s %s", c.state, c.date, p.Jurisdiction, p.Provenance.Status, p.Value)
		}
		if p.Provenance.Status == "official_verified" && !strings.Contains(p.Provenance.Source, "r.6(4)") {
			t.Errorf("%s: source must cite r.6(4): %s", c.state, p.Provenance.Source)
		}
	}
	if _, ok := e.rp("wages.holiday_work_multiplier", "Central", "", "2026-12-09"); !ok {
		t.Error("holiday multiplier missing")
	}
}
