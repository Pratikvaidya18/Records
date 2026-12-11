package platform

import "testing"

// Unticking one sub-row (here "Approve someone else's Excel request") must
// not take away a capability that other ticked rows still grant.
func TestUAMUntickedSubRowKeepsSharedCapability(t *testing.T) {
	e, textiles, _ := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	uid := prep.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
	prefed := adm.do("GET", "/members/"+uid+"/grants", nil).json(t)["prefed"].(map[string]any)
	all := map[string]bool{"view": true, "add": true, "edit": true, "delete": true, "approve": true, "download": true, "export": true, "configure": true}
	ticks := map[string]any{}
	for k := range prefed {
		ticks[k] = all
	}
	for _, off := range []string{"xls.approve", "wage.grain", "wage.handoff"} {
		ticks[off] = map[string]bool{}
	}
	orgMustStatus(t, adm.do("PUT", "/members/"+uid+"/grants", map[string]any{"ticks": ticks}), 200, "save grants")
	prep = e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	caps := map[string]bool{}
	for _, c := range prep.do("GET", "/me", nil).json(t)["capabilities"].([]any) {
		caps[c.(string)] = true
	}
	for _, c := range []string{"output.create", "source.write", "validation.run"} {
		if !caps[c] {
			t.Errorf("unticking a sub-row removed %s although other ticked rows grant it", c)
		}
	}
	if r := prep.doTab(textiles, "POST", "/bundles", map[string]any{}); r.Status == 403 {
		t.Errorf("POST /bundles still forbidden: %s", r.Body)
	}
	// A row whose capability no ticked row grants is still removed.
	// advisory.read is also named by the support-access row ACT.view, so that
	// row is unticked with RUN10; a capability stays while any ticked row names it.
	ticks["RUN10"] = map[string]bool{}
	ticks["ACT.view"] = map[string]bool{}
	orgMustStatus(t, adm.do("PUT", "/members/"+uid+"/grants", map[string]any{"ticks": ticks}), 200, "save grants")
	prep = e.login(ConsultantDemoPersonas[1].Email, DemoPassword)
	for _, c := range prep.do("GET", "/me", nil).json(t)["capabilities"].([]any) {
		if c == "advisory.read" {
			t.Error("unticked RUN10 should remove advisory.read")
		}
	}
}
