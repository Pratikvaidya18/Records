package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func proxyServer(t *testing.T, proxies ...string) *Server {
	t.Helper()
	n, err := parseTrustedProxies(proxies)
	if err != nil {
		t.Fatal(err)
	}
	return &Server{proxies: n}
}

func ipReq(remote string, hdr map[string]string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = remote
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	return r
}

// A client that reaches the server directly cannot pick its address with a
// forged header.
func TestClientIPIgnoresHeadersFromUntrustedPeer(t *testing.T) {
	s := proxyServer(t, "10.0.0.5")
	r := ipReq("203.0.113.7:5000", map[string]string{"X-Real-IP": "198.51.100.1", "X-Forwarded-For": "198.51.100.2"})
	if got := s.clientIP(r); got != "203.0.113.7" {
		t.Fatalf("spoofed header believed: %s", got)
	}
}

// Behind the trusted proxy, two clients get their own addresses.
func TestClientIPBehindTrustedProxy(t *testing.T) {
	s := proxyServer(t, "10.0.0.0/24")
	a := s.clientIP(ipReq("10.0.0.5:1", map[string]string{"X-Real-IP": "198.51.100.1"}))
	b := s.clientIP(ipReq("10.0.0.5:2", map[string]string{"X-Real-IP": "198.51.100.2"}))
	if a != "198.51.100.1" || b != "198.51.100.2" {
		t.Fatalf("got %s and %s", a, b)
	}
	// X-Forwarded-For: the right-most hop that is not a trusted proxy; a
	// client-supplied entry further left is not believed.
	c := s.clientIP(ipReq("10.0.0.5:3", map[string]string{"X-Forwarded-For": "1.2.3.4, 198.51.100.3, 10.0.0.9"}))
	if c != "198.51.100.3" {
		t.Fatalf("xff: %s", c)
	}
	// Loopback is a trusted proxy (nginx on the same host).
	if d := s.clientIP(ipReq("127.0.0.1:4", map[string]string{"X-Real-IP": "198.51.100.4"})); d != "198.51.100.4" {
		t.Fatalf("loopback: %s", d)
	}
	// No usable header: the proxy's own address.
	if e := s.clientIP(ipReq("10.0.0.5:5", map[string]string{"X-Real-IP": "not-an-ip"})); e != "10.0.0.5" {
		t.Fatalf("fallback: %s", e)
	}
}

func TestParseTrustedProxiesRejectsJunk(t *testing.T) {
	if _, err := parseTrustedProxies([]string{"10.0.0.0/8", "nope"}); err == nil {
		t.Fatal("junk proxy entry accepted")
	}
}

// End to end: failed sign-ins from one client behind the proxy do not lock
// out another client behind the same proxy, and a forged header from a
// direct client does not escape its own counter.
func TestLockoutSeparatesClientsBehindProxy(t *testing.T) {
	e := newEnv(t)
	n, _ := parseTrustedProxies([]string{"10.0.0.5"})
	e.srv.proxies = n
	e.client().mustRegister("victim@example.com")
	login := func(remote, realIP, pw string) int {
		req := httptest.NewRequest("POST", "/api/v2/auth/login", strings.NewReader(`{"email":"victim@example.com","password":"`+pw+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = remote
		if realIP != "" {
			req.Header.Set("X-Real-IP", realIP)
		}
		w := httptest.NewRecorder()
		e.srv.Handler().ServeHTTP(w, req)
		return w.Code
	}
	for i := 0; i < emailFailLimit; i++ {
		if code := login("10.0.0.5:1000", "198.51.100.1", "wrong wrong wrong"); code != 401 {
			t.Fatalf("attempt %d: %d", i, code)
		}
	}
	if code := login("10.0.0.5:1000", "198.51.100.1", "wrong wrong wrong"); code != 429 {
		t.Fatalf("client A not locked: %d", code)
	}
	if code := login("10.0.0.5:1001", "198.51.100.2", "wrong wrong wrong"); code != 401 {
		t.Fatalf("client B shares client A's lock: %d", code)
	}
	// A direct client forging X-Real-IP is still counted as itself.
	for i := 0; i < emailFailLimit; i++ {
		login("203.0.113.7:2000", "198.51.100.200", "wrong wrong wrong")
	}
	if code := login("203.0.113.7:2000", "198.51.100.201", "wrong wrong wrong"); code != 429 {
		t.Fatalf("forged header escaped the lock: %d", code)
	}
}
