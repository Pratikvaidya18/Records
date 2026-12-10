package platform

import (
	"strings"
	"testing"
)

// Re-test of staging 0413a6d: a second group with the same name was accepted.
// A user's groups have distinct names (case and spacing ignored); another
// user may still use the name.
func TestGroupNamesUniquePerUser(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("grp-a@example.com")
	mk := func(c *client, name string) resp {
		return c.do("POST", "/tenants", map[string]any{"name": name, "billing_mode": "tenant"})
	}
	orgMustStatus(t, mk(a, "Retest Group"), 201, "first")
	for _, dup := range []string{"Retest Group", "retest group", "  RETEST   Group "} {
		r := mk(a, dup)
		if r.Status != 409 || !strings.Contains(string(r.Body), "duplicate_group") || !strings.Contains(string(r.Body), "Retest Group") {
			t.Errorf("duplicate %q: %d %s", dup, r.Status, r.Body)
		}
	}
	if n := len(orgTestItems(t, a.do("GET", "/tenants", nil))); n != 2 {
		t.Errorf("groups listed %d, want home + 1", n)
	}
	orgMustStatus(t, mk(a, "Retest Group Two"), 201, "different name")
	// a name another user holds is not "taken": nothing about other users is revealed
	b := e.client().mustRegister("grp-b@example.com")
	orgMustStatus(t, mk(b, "Retest Group"), 201, "same name, other user")
	// the name of the user's home group counts too
	home := orgTestItems(t, a.do("GET", "/tenants", nil))[0]["name"].(string)
	if r := mk(a, home); r.Status != 409 {
		t.Errorf("home group name %q: %d %s", home, r.Status, r.Body)
	}
}
