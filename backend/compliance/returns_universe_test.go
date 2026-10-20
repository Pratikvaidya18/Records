// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"
)

func TestDueFormulaEachFrequency(t *testing.T) {
	for _, c := range []struct{ formula, period, due string }{
		{"annual:12:+1M:31", "2025-12", "2026-01-31"},      // Jan 31 following calendar year
		{"annual:12:+2M:1", "2025-12", "2026-02-01"},       // Feb 1 following calendar year
		{"annual:03:+1M:-1", "2026-03", "2026-04-30"},      // Apr 30 following financial year
		{"half_yearly:06,12:+1M:-1", "2026-06", "2026-07-31"},
		{"half_yearly:06,12:+1M:-1", "2026-12", "2027-01-31"},
		{"half_yearly:06,12:+2M:15", "2026-12", "2027-02-15"},
		{"half_yearly:09,03:+1M:-1", "2026-09", "2026-10-31"},
		{"quarterly:03,06,09,12:+1M:15", "2026-09", "2026-10-15"},
		{"quarterly:03,06,09,12:+1M:-1", "2026-03", "2026-04-30"},
		{"monthly:*:+1M:15", "2026-02", "2026-03-15"},
	} {
		f, err := ParseDueFormula(c.formula)
		if err != nil {
			t.Fatalf("%s: %v", c.formula, err)
		}
		if due, ok := f.DueFor(c.period); !ok || due != c.due {
			t.Errorf("%s for %s: %s %v, want %s", c.formula, c.period, due, ok, c.due)
		}
	}
	if f, _ := ParseDueFormula("annual:12:+1M:31"); func() bool { _, ok := f.DueFor("2026-06"); return ok }() {
		t.Error("annual formula produced a mid-year due date")
	}
	if f, err := ParseDueFormula("event:+30D:bonus payment"); err != nil || f.Offset != 30 || f.Unit != "D" {
		t.Errorf("event: %+v %v", f, err)
	}
	if f, err := ParseDueFormula("event:-21D:the proposed action"); err != nil || f.Offset != -21 {
		t.Errorf("event before: %+v %v", f, err)
	}
	if f, err := ParseDueFormula("none:As per state notification"); err != nil || f.Kind != "none" {
		t.Errorf("none: %+v %v", f, err)
	}
	for _, bad := range []string{"annual", "annual:12:1M:31", "annual:12,06:+1M:31", "half_yearly:06:+1M:31", "monthly:01:+1M:15",
		"quarterly:03,06,09:+1M:15", "annual:13:+1M:31", "annual:12:+1M:0", "event:30D:x", "event:+30X:x", "weekly:*:+0M:1"} {
		if _, err := ParseDueFormula(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// The universe is deduplicated by jurisdiction, Act, form and filer; every
// stored formula parses; every row keeps its sources; the EPFO extension is
// recorded with its source without changing the owner's row.
func TestReturnsUniverseIntegrity(t *testing.T) {
	obs, ext := ReturnsUniverse()
	if len(obs) < 300 || universe.Counts.Unique != len(obs) || len(universe.SHA256) != 64 {
		t.Fatalf("universe %d rows, counts %+v", len(obs), universe.Counts)
	}
	keys := map[string]bool{}
	kinds := map[string]int{}
	for _, o := range obs {
		k := o.State + "|" + o.ActCode + "|" + o.Filer + "|" + o.Key
		if keys[o.Key] || keys[k] {
			t.Fatalf("duplicate %s", o.Key)
		}
		keys[o.Key], keys[k] = true, true
		if !strings.HasPrefix(o.Key, o.State+"|"+o.ActCode+"|") || !strings.HasSuffix(o.Key, "|"+o.Filer) {
			t.Errorf("key %s does not name its jurisdiction, Act and filer", o.Key)
		}
		if len(o.Sources) == 0 || len(o.Due) == 0 || o.Provenance != "owner_supplied_unverified" {
			t.Errorf("%s: sources %d, due %d, provenance %s", o.Key, len(o.Sources), len(o.Due), o.Provenance)
		}
		for _, d := range o.Due {
			f, err := ParseDueFormula(d.Formula)
			if err != nil {
				t.Errorf("%s: %v", o.Key, err)
			}
			kinds[f.Kind]++
		}
	}
	for _, k := range []string{"annual", "half_yearly", "quarterly", "event", "none"} {
		if kinds[k] == 0 {
			t.Errorf("no %s formula in the universe", k)
		}
	}
	if len(ext) != 1 || ext[0].ExtendedDue != "2026-10-31" || ext[0].OriginalDue != "2026-10-15" || ext[0].Source["sha256"] == "" || ext[0].OwnerRow == "" {
		t.Fatalf("extension %+v", ext)
	}
	// The owner calendar row itself still says 15 Oct.
	found := false
	for _, c := range pack.Calendar {
		if c.Family == "PF" && c.DueDate == "2026-10-15" {
			found = true
		}
	}
	if !found {
		t.Error("owner calendar PF row for 15 Oct 2026 changed")
	}
}

func TestUniverseItemsInCalendar(t *testing.T) {
	items, unsupported := eng_(t).ReturnsCalendar(packLocs(), "2025-10", "2026-12", "2026-10-19")
	n := 0
	for _, it := range items {
		if it.Origin == "owner_universe_rule" {
			n++
			if it.Provenance.Status != "owner_supplied_unverified" || !strings.Contains(it.Provenance.Source, "PanIndia Returns Universe") {
				t.Errorf("%s: provenance %+v", it.Obligation, it.Provenance)
			}
		}
		if it.ActCode == "pf" && it.Period == "2026-09" && it.DueDate == "2026-10-15" && !strings.Contains(it.Conflict, "2026-10-31") {
			t.Errorf("PF September 2026 item without the EPFO extension: %+v", it)
		}
	}
	if n == 0 {
		t.Fatal("no calendar item computed from the returns universe")
	}
	why := 0
	for _, u := range unsupported {
		if strings.HasPrefix(u.Reason, "Owner returns universe") {
			why++
		}
	}
	if why == 0 {
		t.Error("universe obligations whose applicability is unknown are not reported")
	}
}
