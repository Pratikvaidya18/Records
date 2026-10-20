// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "testing"

func TestNFHDayGuardsMalformedEntries(t *testing.T) {
	for _, c := range []struct {
		md, period string
		day        int
		ok         bool
	}{
		{"08-15", "2026-08", 15, true},
		{"01-26", "2026-08", 0, false},
		{"8-15", "2026-08", 0, false},
		{"08", "2026-08", 0, false},
		{"08-1x", "2026-08", 0, false},
		{"08-15", "2026-8", 0, false},
		{"08-00", "2026-08", 0, false},
	} {
		d, ok := nfhDay(c.md, c.period)
		if d != c.day || ok != c.ok {
			t.Errorf("nfhDay(%q, %q) = %d, %v", c.md, c.period, d, ok)
		}
	}
}
