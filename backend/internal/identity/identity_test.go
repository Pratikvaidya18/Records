// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package identity

import (
	"strings"
	"testing"
	"time"
)

func TestRateWindow(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	w := NewRateWindow(2, time.Minute, func() time.Time { return now })
	for i := 0; i < 2; i++ {
		if ok, _ := w.Allow("k"); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	ok, retry := w.Allow("k")
	if ok || retry != time.Minute {
		t.Fatalf("third attempt ok=%v retry=%v, want refused with 1m", ok, retry)
	}
	if ok, _ := w.Allow("other"); !ok {
		t.Fatal("keys must be independent")
	}
	now = now.Add(61 * time.Second)
	if ok, _ := w.Allow("k"); !ok {
		t.Fatal("window did not slide")
	}
	var nilW *RateWindow
	if ok, _ := nilW.Allow("k"); !ok {
		t.Fatal("nil window must allow")
	}
	if ok, _ := NewRateWindow(0, time.Minute, nil).Allow("k"); !ok {
		t.Fatal("disabled window must allow")
	}
}

func TestParseRateLimit(t *testing.T) {
	cases := []struct {
		in  string
		max int
		win time.Duration
	}{
		{"", 100, 5 * time.Minute},
		{"off", 0, 5 * time.Minute},
		{"NONE", 0, 5 * time.Minute},
		{"20/1m", 20, time.Minute},
		{"20", 20, 5 * time.Minute},
		{"20/bogus", 20, 5 * time.Minute},
		{"x/1m", 100, 5 * time.Minute},
		{"-3/1m", 100, 5 * time.Minute},
	}
	for _, c := range cases {
		m, w := ParseRateLimit(c.in, 100, 5*time.Minute)
		if m != c.max || w != c.win {
			t.Errorf("ParseRateLimit(%q) = %d,%v want %d,%v", c.in, m, w, c.max, c.win)
		}
	}
}

func TestSessionHelpers(t *testing.T) {
	if got := DeviceSummary("Mozilla/5.0 (Windows NT 10.0) Chrome/120 Safari/537"); got != "Chrome on Windows" {
		t.Fatalf("DeviceSummary=%q", got)
	}
	if got := DeviceSummary(""); got != "Unknown device" {
		t.Fatalf("DeviceSummary(empty)=%q", got)
	}
	if got := MaskIP("203.0.113.77"); got != "203.0.113.x" {
		t.Fatalf("MaskIP v4=%q", got)
	}
	if got := MaskIP("2001:db8:1234:5678::1"); got != "2001:db8:1234::/48" {
		t.Fatalf("MaskIP v6=%q", got)
	}
	if MaskIP("not-an-ip") != "" {
		t.Fatal("MaskIP must blank non-IPs")
	}
	a, b := SessionRef("abc"), SessionRef("abd")
	if a == b || !strings.HasPrefix(a, "ses_") || len(a) != 20 || strings.Contains(a, "abc") {
		t.Fatalf("SessionRef %q %q", a, b)
	}
	if HSTSHeaderValue != "max-age=31536000; includeSubDomains" {
		t.Fatal("HSTS policy changed")
	}
}
