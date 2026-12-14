package main

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"interim-registers/platform"
)

// listenAddress returns the address to bind. Loopback is the default. Any other
// address exposes a synthetic-data demonstration and requires an explicit
// acknowledgement, so the development build is never published by accident.
func listenAddress(getenv func(string) string) (string, error) {
	port := getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := getenv("RECORDS_LISTEN")
	if addr == "" {
		return "127.0.0.1:" + port, nil
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "", errors.New("RECORDS_LISTEN must be host:port")
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() || host == "localhost" {
		return addr, nil
	}
	if getenv("RECORDS_DEMO_DEPLOYMENT") != "synthetic-data-acknowledged" {
		return "", errors.New("binding beyond loopback requires RECORDS_DEMO_DEPLOYMENT=synthetic-data-acknowledged: this build is a synthetic-data demonstration, not a production service")
	}
	return addr, nil
}

// rootHandler routes /api/v2/ to the platform, other /api/ paths to the legacy
// synthetic workspace API, and everything else to the built frontend (SPA
// fallback to index.html) when staticDir is set.
func rootHandler(v2 http.Handler, legacy http.Handler, staticDir string) http.Handler {
	mux := http.NewServeMux()
	if v2 != nil {
		mux.Handle("/api/v2/", v2)
	}
	mux.Handle("/api/", legacy)
	if staticDir == "" {
		mux.Handle("/", legacy)
		return withHSTS(mux)
	}
	mux.Handle("/", spaHandler(staticDir))
	return withHSTS(mux)
}

// withHSTS sends the same Strict-Transport-Security policy as the /api/v2
// router on every response, so HTML routes such as /records and
// /myspace/records (the SPA shell), static assets and legacy paths carry it too.
func withHSTS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", platform.HSTSHeaderValue)
		next.ServeHTTP(w, r)
	})
}

// spaCSP is the policy of the application shell. The Razorpay checkout script
// and frame are allowed only when online payment is configured. img-src allows
// blob: for the Register Editor preview image (a blob: URL of the rendered PNG);
// no other directive allows it.
func spaCSP(razorpay bool) string {
	script, frame, connect := "'self'", "'self'", "'self'"
	if razorpay {
		script += " https://checkout.razorpay.com"
		frame += " https://checkout.razorpay.com https://api.razorpay.com"
		connect += " https://checkout.razorpay.com https://api.razorpay.com https://lumberjack.razorpay.com"
	}
	return "default-src 'self'; script-src " + script + "; connect-src " + connect + "; img-src 'self' data: blob: https://checkout.razorpay.com; style-src 'self' 'unsafe-inline'; font-src 'self' data:; frame-src " + frame + "; object-src 'self'; base-uri 'none'; form-action 'self'"
}

func spaHandler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", spaCSP(os.Getenv("RECORDS_RAZORPAY_KEY_ID") != ""))
		clean := path.Clean("/" + r.URL.Path)
		if strings.HasPrefix(clean, "/assets/") || strings.HasPrefix(clean, "/brand/") || strings.HasPrefix(clean, "/downloads/") {
			if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(clean))); err == nil && !info.IsDir() {
				w.Header().Set("Cache-Control", "public, max-age=3600")
				files.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		// Every other path is an application route: serve the SPA shell.
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
