// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func hintCookie(cs []*http.Cookie) *http.Cookie {
	for _, c := range cs {
		if c.Name == sessionHintCookie {
			return c
		}
	}
	return nil
}

// The SPA shell tells the page, through the readable records_signed_in hint,
// whether the request carries a session cookie, so a signed-out visitor does
// not probe GET /me (whose 401 the browser logs).
func TestSessionHintOnShell(t *testing.T) {
	e := newEnv(t)
	shell := SessionHintShell(e.srv, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	get := func(path string, session bool) *http.Cookie {
		req := httptest.NewRequest("GET", path, nil)
		if session {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "abc"})
		}
		rec := httptest.NewRecorder()
		shell.ServeHTTP(rec, req)
		return hintCookie(rec.Result().Cookies())
	}
	if c := get("/records/help", false); c == nil || c.Value != "0" || c.HttpOnly {
		t.Errorf("signed-out shell hint = %+v, want readable 0", c)
	}
	if c := get("/records/help", true); c == nil || c.Value != "1" || c.HttpOnly {
		t.Errorf("signed-in shell hint = %+v, want readable 1", c)
	}
	if c := get("/assets/index.js", true); c != nil {
		t.Errorf("asset response set the hint: %+v", c)
	}
	if c := get("/api/v2/me", true); c != nil {
		t.Errorf("API response set the hint: %+v", c)
	}
}
