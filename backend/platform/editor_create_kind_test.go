package platform

import (
	"strings"
	"testing"
)

// POST /gov/layouts: an unknown kind is refused with 422 instead of
// silently becoming "register" (staging 49f679d, PR #32 polish); an empty
// kind keeps the default, and every listed kind is accepted.
func TestEditorCreateLayoutKindValidation(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	for _, bad := range []string{"bogus", "registers", "STRESS-kind"} {
		r := author.do("POST", "/gov/layouts", map[string]any{"start": "blank", "title": "SYN kind check", "kind": bad})
		if r.Status != 422 || !strings.Contains(string(r.Body), "invalid_kind") {
			t.Fatalf("kind %q: %d %s", bad, r.Status, r.Body)
		}
	}
	var def layoutResp
	decodeInto(t, mustStatusResp(t, author.do("POST", "/gov/layouts", map[string]any{"start": "blank", "title": "SYN default kind"}), 201), &def)
	if def.Draft.Entry.Kind != "register" {
		t.Fatalf("empty kind: %q", def.Draft.Entry.Kind)
	}
	for _, k := range govKinds {
		var l layoutResp
		decodeInto(t, mustStatusResp(t, author.do("POST", "/gov/layouts", map[string]any{"start": "blank", "title": "SYN " + k, "kind": k}), 201), &l)
		if l.Draft.Entry.Kind != k {
			t.Fatalf("kind %q created as %q", k, l.Draft.Entry.Kind)
		}
	}
	// a copy refuses a bogus kind too, before looking for its source
	if r := author.do("POST", "/gov/layouts", map[string]any{"start": "copy", "format_id": "nope", "kind": "bogus"}); r.Status != 422 {
		t.Fatalf("copy with bogus kind: %d %s", r.Status, r.Body)
	}
}

func mustStatusResp(t *testing.T, r resp, want int) resp {
	t.Helper()
	if r.Status != want {
		t.Fatalf("status %d (want %d): %s", r.Status, want, r.Body)
	}
	return r
}
