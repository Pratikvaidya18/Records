// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// phase 2: administration (workstream E). This init runs after every other
// file's init (Go runs init functions in file-name order), so the
// capabilities below reach the roles every workstream registers.
//
//   - every role: activity.read (CL-ACT-01; non-administrators see only
//     their own actions) and notifications.ack (marking in-app
//     notifications read, CL-NTF-01)
//   - every platform org role: admin.dashboard (ADM-DASH-01)
//   - platform roles that change configuration: changelog.read (ADM-AUD-01)
//   - audit.platform (reading every org's audit log) for the platform and
//     privacy administrators; a support operator reads only the platform
//     org's own log (their own and colleagues' actions) and opens ADM04 to
//     find the grants given to them

// mfa.manage turns the caller's own authenticator on and off (mfa.go).
var adminEveryRoleCaps = []string{"activity.read", "notifications.ack", "mfa.manage"}

var adminChangelogRoles = []string{"platform_admin", "cms_editor", "pricing_editor", "billing_admin", "privacy_admin",
	"compliance_author", "compliance_checker", "release_publisher"}

// verticalHeadDeskCaps are what the Karma vertical head needs to run a
// client's month end to end. Her role is registered after roles.go's
// earlier inits (review, scope, alerts, service requests), so she does not
// pick those up and is given them here: advisory and delivery, approving a
// version and signing off a run, still missing and chases, letters, the
// outbox and running reminders, the client side of service requests, the
// ops centre's support access, scope, evidence, insights and tasks, and
// reading (not publishing) rules and the sandbox. She is not a system
// administrator: no platform audit, pricing, content, operations or
// release review and publish rights, so maker, checker and publisher stay
// separate for a formal compliance release.
var verticalHeadDeskCaps = []string{
	"advisory.read", "delivery.read", "approval.decide", "audit.signoff",
	"alerts.read", "alerts.configure", "alerts.outbox", "alerts.run",
	"service.request", "support.access",
	"scope.request", "scope.manage", "evidence.write", "pack.lock",
	"insights.run", "insights.configure", "task.manage",
	"rule.read", "sandbox.read", "sandbox.run", "configuration.read",
}

func init() {
	for id, d := range roleTable {
		add := append([]string(nil), adminEveryRoleCaps...)
		if contains(d.OrgKinds, "platform") {
			add = append(add, "admin.dashboard")
		}
		if contains(adminChangelogRoles, id) {
			add = append(add, "changelog.read")
		}
		switch id {
		case "platform_admin":
			// The system head prepares a run the same way a company does:
			// read the dataset list, upload the Records workbook, map a
			// client's own file, and produce registers.
			add = append(add, "audit.platform")
			add = append(add, readCaps...)
			add = append(add, prepareCaps...)
			add = append(add, "mapping.write", "location.manage", "client.read")
		case "karma_vertical_head":
			add = append(add, readCaps...)
			add = append(add, prepareCaps...)
			add = append(add, adminCaps...)
			// a tenant administrator: reads its own audit log, runs privacy
			// actions and grants support access (roles.go tenantAdminCaps)
			add = append(add, tenantAdminCaps...)
			add = append(add, reviewCaps.work...)
			add = append(add, "client.read", "client.manage", "client.handoff", "mapping.write", "layout.write", "output.create")
			add = append(add, verticalHeadDeskCaps...)
		case "privacy_admin":
			add = append(add, "audit.platform")
		case "support_operator":
			add = append(add, "audit.read")
		case "auditor", "reviewer":
			// sign-off on a run (bundle_review.go). Added here, after
			// roles.go's init, so it does not count as a working capability
			// there: an auditor still cannot open a service request.
			add = append(add, "audit.signoff")
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
	// The system administrator holds every capability any role holds.
	var all []string
	for _, d := range roleTable {
		all = append(all, d.Caps...)
	}
	if d, ok := roleTable["platform_admin"]; ok {
		d.Caps = caps(d.Caps, all)
		roleTable["platform_admin"] = d
	}
}
