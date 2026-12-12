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

var adminEveryRoleCaps = []string{"activity.read", "notifications.ack"}

var adminChangelogRoles = []string{"platform_admin", "cms_editor", "pricing_editor", "billing_admin", "privacy_admin",
	"compliance_author", "compliance_checker", "release_publisher"}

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
			// The Karma roles are registered after the review init in
			// roles.go hands every role advisory.read and delivery.read,
			// so the vertical head has to be given them here. The paid
			// plan gate on the full advisory report (requireTier) still
			// applies.
			add = append(add, reviewCaps.all...)
			add = append(add, readCaps...)
			add = append(add, prepareCaps...)
			add = append(add, adminCaps...)
			add = append(add, reviewCaps.work...)
			// The premium advisory routes. The tier gate on those handlers
			// stays. delivery.read and the rest of reviewCaps.all are not added.
			add = append(add, "advisory.read")
			add = append(add, "client.read", "client.manage", "client.handoff", "mapping.write", "layout.write", "output.create")
		case "privacy_admin":
			add = append(add, "audit.platform")
		case "support_operator":
			add = append(add, "audit.read")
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
		// Pratik's decision of 10 Dec 2026: the Karma vertical head has
		// complete administrator rights, the same capabilities as the
		// system administrator (audit.read, privacy.manage, support.grant
		// and every other). The set is taken from the system
		// administrator's, never listed again, so the two cannot drift. The
		// vertical head keeps its own id, label, workspace and org kinds.
		if vh, ok := roleTable["karma_vertical_head"]; ok {
			vh.Caps = caps(d.Caps)
			roleTable["karma_vertical_head"] = vh
		}
	}
}
