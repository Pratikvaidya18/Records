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

// The vertical head is registered after roles.go's review, scope, alerts and
// service-request inits. She must still hold every capability a client's
// month needs, end to end, without being a system administrator.
func TestVerticalHeadWorksTheMonthEndToEnd(t *testing.T) {
	d, ok := effectiveRole(User{Role: "karma_vertical_head"}, "consultant")
	if !ok {
		t.Fatal("role missing")
	}
	need := []string{
		// client portfolio, locations, access
		"client.read", "client.manage", "client.handoff", "location.manage", "access.manage", "organization.manage",
		// upload, map, validate
		"source.write", "mapping.write", "validation.run", "fact.write",
		// still missing, chases, requests
		"collection.read", "collection.write", "collection.respond",
		// advisory, produce, edit registers, deliver
		"advisory.read", "advisory.request", "output.create", "layout.write", "delivery.read", "delivery.send", "delivery.revoke",
		// returns
		"return.read", "return.write",
		// approvals and sign-off
		"approval.request", "approval.decide", "audit.signoff",
		// letters, outbox, reminders
		"alerts.read", "alerts.configure", "alerts.outbox", "alerts.run",
		// service desk and ops
		"service.read", "service.manage", "service.request", "support.access",
		// tasks, scope, insights
		"task.read", "task.write", "task.manage", "scope.manage", "insights.run",
	}
	for _, c := range need {
		if !contains(d.Caps, c) {
			t.Errorf("vertical head lacks %s", c)
		}
	}
	// The consultant administrator's desk is a subset of hers.
	for _, c := range roleTable["consultant_admin"].Caps {
		if !contains(d.Caps, c) {
			t.Errorf("consultant_admin has %s, vertical head does not", c)
		}
	}
	// She is not the system administrator, and maker, checker and publisher
	// stay separate for a formal compliance release.
	for _, c := range []string{"audit.platform", "release.review", "release.check", "release.publish", "rule.write",
		"configuration.write", "pricing.write", "content.write", "operations.manage", "billing.manage_platform"} {
		if contains(d.Caps, c) {
			t.Errorf("vertical head must not hold %s", c)
		}
	}
	if !clientMayAskKarma(d) {
		t.Error("vertical head should be able to raise a service request")
	}
}
