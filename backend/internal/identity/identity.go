// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package identity holds the pure, storage-free identity and session helpers
// of the Records platform: the sliding-window sign-in rate limiter, the
// rate-limit setting parser, user-agent device summaries, IP masking, opaque
// session references and the shared HSTS policy.
//
// It is the first extracted piece of the "identity" bounded module
// (docs/architecture/layer2-modular-plan.md). It imports only the standard
// library and must never import backend/platform, so it can move into a
// separate service unchanged.
package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HSTSHeaderValue is the Strict-Transport-Security policy sent on every
// response: the /api/v2 router and the HTML/SPA shell share it.
const HSTSHeaderValue = "max-age=31536000; includeSubDomains"

// RateWindow is an in-process sliding-window limiter keyed by an arbitrary
// string (for example "login|ip:203.0.113.7"). State lives in memory, so a
// multi-instance deployment needs a shared store (see the Layer 2 plan).
type RateWindow struct {
	mu    sync.Mutex
	hits  map[string][]time.Time
	max   int
	win   time.Duration
	clock func() time.Time
}

// NewRateWindow allows max attempts per key within win. max <= 0 or
// win <= 0 disables the limit.
func NewRateWindow(max int, win time.Duration, clock func() time.Time) *RateWindow {
	if clock == nil {
		clock = time.Now
	}
	return &RateWindow{hits: map[string][]time.Time{}, max: max, win: win, clock: clock}
}

// Allow records an attempt for key and reports whether it is within the
// limit; when it is not, retry is how long until the oldest attempt in the
// window drops out. A refused attempt is not counted.
func (w *RateWindow) Allow(key string) (ok bool, retry time.Duration) {
	if w == nil || w.max <= 0 || w.win <= 0 {
		return true, 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.clock()
	cut := now.Add(-w.win)
	for k, ts := range w.hits { // forget idle keys
		if len(ts) > 0 && !ts[len(ts)-1].After(cut) {
			delete(w.hits, k)
		}
	}
	ts := w.hits[key]
	i := 0
	for i < len(ts) && !ts[i].After(cut) {
		i++
	}
	ts = ts[i:]
	if len(ts) >= w.max {
		w.hits[key] = ts
		d := ts[0].Add(w.win).Sub(now)
		if d < time.Second {
			d = time.Second
		}
		return false, d
	}
	w.hits[key] = append(ts, now)
	return true, 0
}

// ParseRateLimit reads an "attempts/window" setting such as "100/5m".
// Empty or malformed values give the defaults; "off", "0", "false" and
// "none" disable the limit (max 0).
func ParseRateLimit(v string, defMax int, defWin time.Duration) (int, time.Duration) {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "":
		return defMax, defWin
	case "off", "0", "false", "none":
		return 0, defWin
	}
	n, w, ok := strings.Cut(v, "/")
	max, err := strconv.Atoi(strings.TrimSpace(n))
	if err != nil || max < 0 {
		return defMax, defWin
	}
	win := defWin
	if ok {
		if d, err := time.ParseDuration(strings.TrimSpace(w)); err == nil && d > 0 {
			win = d
		}
	}
	return max, win
}

// DeviceSummary reduces a user agent to "<browser> on <system>".
func DeviceSummary(ua string) string {
	ua = strings.ToLower(ua)
	if strings.TrimSpace(ua) == "" {
		return "Unknown device"
	}
	browser := "Other browser"
	switch {
	case strings.Contains(ua, "edg/"):
		browser = "Edge"
	case strings.Contains(ua, "opr/") || strings.Contains(ua, "opera"):
		browser = "Opera"
	case strings.Contains(ua, "firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "chrome/") || strings.Contains(ua, "crios/"):
		browser = "Chrome"
	case strings.Contains(ua, "safari/"):
		browser = "Safari"
	case strings.Contains(ua, "curl/") || strings.Contains(ua, "python") || strings.Contains(ua, "go-http-client") || strings.Contains(ua, "playwright") || strings.Contains(ua, "headless"):
		browser = "Script or automated client"
	}
	osName := "unknown system"
	switch {
	case strings.Contains(ua, "android"):
		osName = "Android"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		osName = "iOS"
	case strings.Contains(ua, "windows"):
		osName = "Windows"
	case strings.Contains(ua, "mac os") || strings.Contains(ua, "macintosh"):
		osName = "macOS"
	case strings.Contains(ua, "linux"):
		osName = "Linux"
	}
	return browser + " on " + osName
}

// MaskIP keeps the network part only: IPv4 /24, IPv6 /48. Anything that is
// not an IP address masks to "".
func MaskIP(ip string) string {
	p := net.ParseIP(strings.TrimSpace(ip))
	if p == nil {
		return ""
	}
	if v4 := p.To4(); v4 != nil {
		return strconv.Itoa(int(v4[0])) + "." + strconv.Itoa(int(v4[1])) + "." + strconv.Itoa(int(v4[2])) + ".x"
	}
	return p.Mask(net.CIDRMask(48, 128)).String() + "/48"
}

// SessionRef is the opaque public name of a session derived from its stored
// hash; neither the cookie value nor the hash can be recovered from it.
func SessionRef(hash string) string {
	h := sha256.Sum256([]byte("records-session-ref:" + hash))
	return "ses_" + hex.EncodeToString(h[:8])
}
