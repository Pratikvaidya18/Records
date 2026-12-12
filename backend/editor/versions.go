// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package editor

// Date-wise versions of builder formats. Each publication carries an
// effective interval; a wage period uses the version in force on its first
// day (or, for a version that starts inside the period, that version), so a
// September register can use version 2 while August keeps version 1.

import (
	"sort"
	"time"

	"interim-registers/workforce"
)

// VersionsByFormat groups active publications by format id, oldest first.
func VersionsByFormat(pubs []GovLibraryPublication) map[string][]GovLibraryPublication {
	out := map[string][]GovLibraryPublication{}
	for _, p := range pubs {
		if p.Status == "active" {
			out[p.FormatID] = append(out[p.FormatID], p)
		}
	}
	for k := range out {
		v := out[k]
		sort.SliceStable(v, func(i, j int) bool { return v[i].EffectiveFrom < v[j].EffectiveFrom })
	}
	return out
}

// InForce reports whether publication p is in force on day (YYYY-MM-DD).
func InForce(p GovLibraryPublication, day string) bool {
	return (p.EffectiveFrom == "" || p.EffectiveFrom <= day) && (p.EffectiveTo == "" || p.EffectiveTo >= day)
}

// VersionForPeriod picks the version for a YYYY-MM wage period.
func VersionForPeriod(versions []GovLibraryPublication, period string) (GovLibraryPublication, bool) {
	first := period + "-01"
	last := period + "-31"
	if t, err := time.Parse("2006-01", period); err == nil {
		last = t.AddDate(0, 1, -1).Format("2006-01-02")
	}
	for i := len(versions) - 1; i >= 0; i-- {
		if InForce(versions[i], first) {
			return versions[i], true
		}
	}
	for _, v := range versions {
		if v.EffectiveFrom > first && v.EffectiveFrom <= last {
			return v, true
		}
	}
	return GovLibraryPublication{}, false
}

// ListingEntry is the entry the library lists for a format: the version
// in force on today (else the latest), valid over the whole timeline.
func ListingEntry(versions []GovLibraryPublication, today string, base *workforce.FormatEntry) workforce.FormatEntry {
	pick := versions[len(versions)-1]
	for _, v := range versions {
		if InForce(v, today) {
			pick = v
		}
	}
	e := pick.Entry
	e.ValidFrom, e.ValidTo = versions[0].EffectiveFrom, versions[len(versions)-1].EffectiveTo
	if base != nil { // before the first version the catalogue entry applies
		e.ValidFrom = base.ValidFrom
		if base.ValidTo == "" || (e.ValidTo != "" && base.ValidTo > e.ValidTo) {
			e.ValidTo = base.ValidTo
		}
	}
	return e
}
