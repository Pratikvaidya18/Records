// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// myspace.use opens the MySpace transcript, the caller's own history
// (server.go). Every role that reads the workspace keeps MySpace; the
// external roles (contractor_user, docreview_guest) get it without the
// workspace's other read routes. This file is named to initialise after
// every file that defines roles.
func init() {
	for id, d := range roleTable {
		if contains(d.Caps, "workspace.read") {
			d.Caps = caps(d.Caps, []string{"myspace.use"})
			roleTable[id] = d
		}
	}
}
