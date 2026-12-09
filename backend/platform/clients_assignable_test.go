package platform

import (
	"strings"
	"testing"
)

// The client list gives an administrator the people they can assign in one
// step, and the named-preparer rule the screen shows; a preparer gets neither
// list (they cannot assign).
func TestClientListOffersAssignablePreparersToAdmins(t *testing.T) {
	e, _, _ := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	l := adm.do("GET", "/clients", nil).json(t)
	got, _ := l["assignable_preparers"].([]any)
	found := false
	for _, x := range got {
		m := x.(map[string]any)
		if m["role"] != "consultant_admin" && m["role"] != "consultant_preparer" {
			t.Fatalf("not a preparer role: %v", m)
		}
		found = found || m["email"] == ConsultantDemoPersonas[1].Email
	}
	if !found || !strings.Contains(l["preparer_rule"].(string), "names them as preparer or reviewer") {
		t.Fatalf("admin client list: %v / %v", got, l["preparer_rule"])
	}
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	if p, _ := prep.do("GET", "/clients", nil).json(t)["assignable_preparers"].([]any); len(p) != 0 {
		t.Fatalf("a preparer was offered people to assign: %v", p)
	}
}
