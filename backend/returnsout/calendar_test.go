package returnsout

import "testing"

func TestDueFor(t *testing.T) {
	cases := []struct {
		formula, period, want string
		ok                     bool
	}{
		{"15th of the following month", "2026-01", "2026-02-15", true},
		{"Last day of February, for the preceding year", "2025-12", "2026-02-28", true},
		{"Last day of February, for the preceding year", "2025-11", "", false},
		{"31st January of following year", "2025-12", "2026-01-31", true},
		{"15 Feb / 15 Aug", "2025-06", "2025-08-15", true},
		{"15 Feb / 15 Aug", "2025-12", "2026-02-15", true},
		{"As the state rule", "2025-12", "", false},
		{"Within 7 days of detection", "2025-12", "", false},
	}
	for _, c := range cases {
		got, ok := dueFor(c.formula, c.period)
		if ok != c.ok || got != c.want {
			t.Errorf("%q %s: got %q %v, want %q %v", c.formula, c.period, got, ok, c.want, c.ok)
		}
	}
}
