// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Settings and decisions capabilities (workstream K). This file's init runs
// after roles.go (file-name order), so every role exists here.
//
//   - settings.read: see the registry, effective values and history
//   - settings.propose: request a change (each key and scope then needs its
//     own capability: settings.write for platform, environment and any
//     organisation's values; the key's tenant capability, such as
//     task.manage, for a tenant administrator's own organisation)
//   - settings.write: change platform and environment values, import
//   - settings.approve: approve or reject a sensitive change made by someone else
//
// Platform administrators and compliance authors make changes; compliance
// checkers and platform administrators approve them (never their own).
var settingsRoleCaps = map[string][]string{
	"platform_admin":     {"settings.read", "settings.propose", "settings.write", "settings.approve"},
	"compliance_author":  {"settings.read", "settings.propose", "settings.write"},
	"compliance_checker": {"settings.read", "settings.approve"},
	"release_publisher":  {"settings.read"},
	"pricing_editor":     {"settings.read"},
	"billing_admin":      {"settings.read"},
	"privacy_admin":      {"settings.read"},
}

func init() {
	for id, d := range roleTable {
		add := settingsRoleCaps[id]
		if d.Admin && !contains(d.OrgKinds, "platform") {
			add = []string{"settings.read", "settings.propose", "settings.approve"} // tenant administrators: their own organisation's values (approve: another administrator's change)
		}
		add = append(add, "account.security") // every user: their own two-factor sign-in (mfa.go)
		if len(add) > 0 {
			d.Caps = caps(d.Caps, add)
			roleTable[id] = d
		}
	}
}
