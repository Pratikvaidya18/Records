package platform

import "testing"

func TestVerticalHeadCanRunManyClients(t *testing.T) {
	d, ok := effectiveRole(User{Role: "karma_vertical_head"}, "karma")
	if !ok {
		t.Fatal("role missing")
	}
	if d.Workspace != "consultant" || !contains(d.OrgKinds, "consultant") || !contains(d.OrgKinds, "karma") || !d.Admin {
		t.Fatalf("desk %s kinds %v", d.Workspace, d.OrgKinds)
	}
	for _, c := range []string{"workspace.read", "run.read", "output.create", "validation.run", "location.manage", "client.read", "client.manage", "layout.write"} {
		if !contains(d.Caps, c) {
			t.Errorf("missing %s", c)
		}
	}
	op, ok := effectiveRole(User{Role: "karma_operator"}, "karma")
	if !ok || contains(op.Caps, "client.manage") || contains(op.Caps, "output.create") {
		t.Fatal("operator must not gain the client desk")
	}
}
