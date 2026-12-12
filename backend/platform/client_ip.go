package platform

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// parseTrustedProxies reads RECORDS_TRUSTED_PROXIES entries: IPs or CIDRs.
func parseTrustedProxies(list []string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, raw := range list {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if !strings.Contains(v, "/") {
			ip := net.ParseIP(v)
			if ip == nil {
				return nil, fmt.Errorf("RECORDS_TRUSTED_PROXIES: %q is not an IP or CIDR", v)
			}
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			v = fmt.Sprintf("%s/%d", ip.String(), bits)
		}
		_, n, err := net.ParseCIDR(v)
		if err != nil {
			return nil, fmt.Errorf("RECORDS_TRUSTED_PROXIES: %q is not an IP or CIDR", v)
		}
		out = append(out, n)
	}
	return out, nil
}

func (s *Server) trustedProxy(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, n := range s.proxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP is the address the sign-in, reset and shared-link limits count.
// The forwarded headers are believed only when the connection itself comes
// from a trusted proxy (loopback or RECORDS_TRUSTED_PROXIES); a client that
// reaches the server directly cannot choose its own address. Behind the
// proxy, X-Real-IP (set by nginx) wins; otherwise the right-most
// X-Forwarded-For entry that is not itself a trusted proxy.
func (s *Server) clientIP(r *http.Request) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = host
	}
	if !s.trustedProxy(net.ParseIP(peer)) {
		return peer
	}
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
		if ip := net.ParseIP(v); ip != nil {
			return ip.String()
		}
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(hops[i]))
		if ip == nil {
			break // a malformed hop: stop rather than trust anything left of it
		}
		if !s.trustedProxy(ip) {
			return ip.String()
		}
	}
	return peer
}
