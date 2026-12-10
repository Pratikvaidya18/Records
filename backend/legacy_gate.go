package main

import (
	"net/http"

	"interim-registers/platform"
)

// legacyGate puts the legacy /api/* handler behind the platform sign-in
// (platform/legacy_gate.go). buildV2 sets it from the platform server; until
// then every legacy request except /api/health is refused, so a wiring
// mistake fails closed.
var legacyGate = func(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"sign in required","code":"unauthenticated"}` + "\n"))
	})
}

// requestClient is the client partition of a legacy request: the key the
// sign-in gate bound to it, or (in handler tests that call the legacy
// handler directly) the client_id form value.
func requestClient(r *http.Request) string {
	if c := platform.LegacyClient(r); c != "" {
		return c
	}
	return r.FormValue("client_id")
}
