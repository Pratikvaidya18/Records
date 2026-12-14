// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cspDirectives(t *testing.T, h string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, part := range strings.Split(h, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, val, _ := strings.Cut(part, " ")
		out[name] = strings.TrimSpace(val)
	}
	return out
}

// EDG-02: the Register Editor shows the page-1 preview as an <img> with a
// blob: URL, so img-src must allow blob:. Nothing else is loosened.
func TestEDG02SPAImgSrcAllowsBlobAndNothingElseLoosened(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, razorpay := range []bool{false, true} {
		if razorpay {
			t.Setenv("RECORDS_RAZORPAY_KEY_ID", "rzp_test_dummy")
		} else {
			t.Setenv("RECORDS_RAZORPAY_KEY_ID", "")
		}
		rec := httptest.NewRecorder()
		spaHandler(dir).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/records/workspace/builder", nil))
		csp := rec.Header().Get("Content-Security-Policy")
		d := cspDirectives(t, csp)
		if got, want := d["img-src"], "'self' data: blob: https://checkout.razorpay.com"; got != want {
			t.Errorf("razorpay=%v img-src = %q, want %q", razorpay, got, want)
		}
		for name, val := range d {
			if name != "img-src" && strings.Contains(val, "blob:") {
				t.Errorf("blob: leaked into %s: %q", name, val)
			}
			if strings.Contains(val, "*") || strings.Contains(val, "'unsafe-eval'") || strings.Contains(val, " http:") {
				t.Errorf("loose source in %s: %q", name, val)
			}
		}
		exact := map[string]string{"default-src": "'self'", "font-src": "'self' data:", "object-src": "'self'", "base-uri": "'none'", "form-action": "'self'", "style-src": "'self' 'unsafe-inline'"}
		for name, want := range exact {
			if d[name] != want {
				t.Errorf("%s = %q, want %q", name, d[name], want)
			}
		}
		if d["script-src"] != spaScriptSrc(razorpay) || strings.Contains(d["script-src"], "unsafe") {
			t.Errorf("script-src = %q", d["script-src"])
		}
		if razorpay != strings.Contains(d["frame-src"], "api.razorpay.com") {
			t.Errorf("frame-src %q does not follow the razorpay setting", d["frame-src"])
		}
	}
}

func spaScriptSrc(razorpay bool) string {
	if razorpay {
		return "'self' https://checkout.razorpay.com"
	}
	return "'self'"
}
