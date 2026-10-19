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
var everyRoleCaps = []string{"activity.read", "notifications.ack"}

var changelogRoles = []string{"platform_admin", "cms_editor", "pricing_editor", "billing_admin", "privacy_admin",
	"compliance_author", "compliance_checker", "release_publisher"}

func init() {
	for id, d := range roleTable {
		add := append([]string(nil), everyRoleCaps...)
		if contains(d.OrgKinds, "platform") {
			add = append(add, "admin.dashboard")
		}
		if contains(changelogRoles, id) {
			add = append(add, "changelog.read")
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
}
