package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// D7: every legacy builder call answers 410 Gone and points at the Register editor.
func TestRegisterLayoutsRetiredPointsToEditor(t *testing.T) {
	for _, m := range []string{"GET", "POST", "PUT", "DELETE"} {
		w := httptest.NewRecorder()
		registerLayoutRetired(w, httptest.NewRequest(m, registerLayoutRoot+"/x?client_id=alpha", nil))
		if w.Code != http.StatusGone {
			t.Fatalf("%s: status %d, want 410", m, w.Code)
		}
		if got := w.Header().Get("Location"); got != registerLayoutEditorPath {
			t.Fatalf("%s: Location %q", m, got)
		}
		var body map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["code"] != "REGISTER_LAYOUTS_RETIRED" || body["replacement"] != registerLayoutEditorPath {
			t.Fatalf("%s: body %s", m, w.Body.String())
		}
	}
}
