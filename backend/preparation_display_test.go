package main

import "testing"

func TestQuantityDisplayTrimsPaddingWithoutRounding(t *testing.T) {
	cases := []struct{ field, in, want string }{
		{"days_worked", "26.000000", "26"},
		{"days_worked", "0.500000", "0.5"},
		{"attendance_days", "30", "30"},
		{"leave_days", "", ""},
		{"daily_or_piece_rate", "1000.000000", "1000.00"},
		{"daily_or_piece_rate", "750.500000", "750.50"},
		{"daily_or_piece_rate", "1.123456", "1.123456"},
		{"daily_or_piece_rate", "0.000100", "0.0001"},
		{"days_worked", "not-a-number", "not-a-number"},
	}
	for _, c := range cases {
		if got := quantityDisplay(c.field, c.in); got != c.want {
			t.Errorf("quantityDisplay(%q, %q) = %q, want %q", c.field, c.in, got, c.want)
		}
	}
}
