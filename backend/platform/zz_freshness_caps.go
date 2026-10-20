// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// phase 2: data freshness (workstream V). Runs after the other files' init
// functions (file-name order) so the governance roles exist. Platform
// administrators and the compliance authoring roles read the freshness
// screen; platform administrators post the review notifications.

func init() {
	for _, id := range []string{"platform_admin", "compliance_author", "compliance_checker", "release_publisher"} {
		d, ok := roleTable[id]
		if !ok {
			continue
		}
		add := []string{"freshness.read"}
		if id == "platform_admin" {
			add = append(add, "freshness.review")
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
}
