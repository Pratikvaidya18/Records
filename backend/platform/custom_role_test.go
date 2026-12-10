package platform

import "testing"

// A role saved from the UI (Members → Save as role, no id) is created, can
// be assigned, and the backend enforces exactly its ticks on every route.
func TestCustomRoleCreatedInUIIsEnforcedByBackend(t *testing.T) {
	e, textiles, _ := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	all := map[string]bool{"view": true, "add": true, "edit": true, "delete": true, "approve": true, "download": true, "export": true, "configure": true}
	ticks := map[string]any{}
	for _, id := range []string{"HOME01", "HOME02", "ORG03", "loc.add", "RUN03", "RUN08", "RUN11", "reg.one"} {
		ticks[id] = all
	}
	cr := adm.do("PUT", "/uam/roles", map[string]any{"label": "Site onboarder", "ticks": ticks})
	if cr.Status != 200 {
		t.Fatalf("save as role: %d %s", cr.Status, cr.Body)
	}
	rid := cr.json(t)["id"].(string)
	m := adm.do("POST", "/members", map[string]any{"name": "Custom Role Person", "email": "custom-role@example.invalid", "initial_password": "Synthetic-Pass-0812!x", "role": rid})
	if m.Status != 201 || m.json(t)["role_label"] != "Site onboarder" {
		t.Fatalf("assign custom role: %d %s", m.Status, m.Body)
	}
	u := e.login("custom-role@example.invalid", "Synthetic-Pass-0812!x")
	me := u.do("GET", "/me", nil).json(t)
	if me["role"] != rid || me["role_label"] != "Site onboarder" || me["workspace"] != "consultant" {
		t.Fatalf("custom role identity: role=%v label=%v workspace=%v", me["role"], me["role_label"], me["workspace"])
	}
	if r := u.do("PUT", "/me/context", map[string]any{"entity_id": textiles}); r.Status != 200 {
		t.Fatalf("custom role cannot choose a client: %d %s", r.Status, r.Body)
	}
	if r := u.do("POST", "/locations", map[string]any{"name": "Custom Role Site", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}}); r.Status != 201 {
		t.Fatalf("ticked loc.add: %d %s", r.Status, r.Body)
	}
	if r := u.do("GET", "/clients", nil); r.Status != 403 {
		t.Fatalf("unticked client portfolio should be forbidden by the backend: %d", r.Status)
	}
	if r := u.do("PUT", "/uam/roles", map[string]any{"label": "x", "ticks": ticks}); r.Status != 403 {
		t.Fatalf("unticked access management: %d", r.Status)
	}
}
