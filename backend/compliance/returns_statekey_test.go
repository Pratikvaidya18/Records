// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

// "New Delhi" is an accepted alias of the catalogue's "Delhi"; the owner's
// returns pack keys its Delhi rows as "Delhi". Both spellings must give the
// same calendar.
func TestReturnsCalendarDelhiAlias(t *testing.T) {
	e := eng_(t)
	count := func(state string) (int, int) {
		items, uns := e.ReturnsCalendar([]workforce.Location{{ID: "L", Name: "Office", State: state}}, "2026-01", "2026-12", "2026-01-01")
		return len(items), len(uns)
	}
	di, du := count("Delhi")
	ni, nu := count("New Delhi")
	if di == 0 {
		t.Fatal("no calendar items for Delhi")
	}
	if di != ni || du != nu {
		t.Errorf("Delhi gives %d items/%d unsupported, New Delhi gives %d/%d", di, du, ni, nu)
	}
}
