// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package editor

import "testing"

func pub(id, from, to string) GovLibraryPublication {
	return GovLibraryPublication{ID: id, FormatID: "F1", Status: "active", EffectiveFrom: from, EffectiveTo: to}
}

func TestVersionForPeriodPicksVersionInForceOnPeriodStart(t *testing.T) {
	vs := []GovLibraryPublication{pub("v1", "", "2026-08-31"), pub("v2", "2026-09-01", "")}
	for period, want := range map[string]string{"2025-01": "v1", "2026-08": "v1", "2026-09": "v2", "2027-03": "v2"} {
		got, ok := VersionForPeriod(vs, period)
		if !ok || got.ID != want {
			t.Errorf("period %s: got %q ok=%v, want %q", period, got.ID, ok, want)
		}
	}
}

func TestVersionForPeriodStartingInsidePeriod(t *testing.T) {
	vs := []GovLibraryPublication{pub("v1", "2026-10-15", "")}
	if got, ok := VersionForPeriod(vs, "2026-10"); !ok || got.ID != "v1" {
		t.Fatalf("version starting mid-period: got %q ok=%v", got.ID, ok)
	}
	if _, ok := VersionForPeriod(vs, "2026-09"); ok {
		t.Fatal("a period before the first version must not get a version (the latest is never used instead)")
	}
	// February: the last day is computed, not assumed to be the 31st.
	feb := []GovLibraryPublication{pub("v1", "2028-02-29", "")}
	if got, ok := VersionForPeriod(feb, "2028-02"); !ok || got.ID != "v1" {
		t.Fatalf("leap-day start: got %q ok=%v", got.ID, ok)
	}
	if _, ok := VersionForPeriod([]GovLibraryPublication{pub("v1", "2027-03-01", "")}, "2027-02"); ok {
		t.Fatal("a version starting after the period's last day must not apply")
	}
}

func TestVersionForPeriodGap(t *testing.T) {
	vs := []GovLibraryPublication{pub("v1", "2026-01-01", "2026-03-31"), pub("v2", "2026-06-01", "")}
	if _, ok := VersionForPeriod(vs, "2026-04"); ok {
		t.Fatal("no version covers April: expected none")
	}
}

func TestVersionsByFormatActiveOnlyOldestFirst(t *testing.T) {
	a, b, c := pub("b", "2026-09-01", ""), pub("a", "2026-01-01", "2026-08-31"), pub("x", "2026-05-01", "")
	c.Status = "rolled_back"
	got := VersionsByFormat([]GovLibraryPublication{a, b, c})["F1"]
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("got %+v", got)
	}
}

func TestInForceOpenEnds(t *testing.T) {
	if !InForce(pub("v", "", ""), "1999-01-01") {
		t.Fatal("open-ended version must be in force")
	}
	if InForce(pub("v", "2026-01-01", "2026-01-31"), "2026-02-01") {
		t.Fatal("expired version must not be in force")
	}
}
