// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/workforce"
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

// r.69(2): 15-30 minutes count as half an hour, more than 30 as an hour.
func TestOTCodeRound(t *testing.T) {
	for in, want := range map[string]string{"2": "2", "2.1": "2.1", "2.25": "2.5", "2.5": "2.5", "2.51": "3", "0.75": "1", "1.2": "1.2"} {
		if got := num(otCodeRound(mustDec(in))); got != want {
			t.Errorf("%s h: got %s, want %s", in, got, want)
		}
	}
}

// STAT-109 in the Code era: between the owner's 75 h and the Central 144 h
// is a warning; above 144 h keeps the rule's severity.
func TestQuarterlyOTCodeEra(t *testing.T) {
	f := rcRBase()
	rcToFactory(f)
	rcTwoMonths(f)
	find := func() []workforce.Finding {
		var out []workforce.Finding
		for _, x := range f.run(t).Findings {
			if x.RuleID == "STAT-109" {
				out = append(out, x)
			}
		}
		return out
	}
	f.m(0).OTHours, f.m(2).OTHours = "50", "50"
	if fs := find(); len(fs) != 1 || fs[0].Severity != "warning" || !strings.Contains(fs[0].Expected, "144") {
		t.Fatalf("100 h: %+v", fs)
	}
	f.m(0).OTHours, f.m(2).OTHours = "100", "50"
	if fs := find(); len(fs) != 1 || fs[0].Severity == "warning" {
		t.Fatalf("150 h: %+v", fs)
	}
}
