// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "strings"

// Server-side role enforcement for the review-only roles (Product items 1
// and 2, 11 Dec 2026). docs/project/CONTRACTS_ROLES.md gives client_approver
// "read.*, approval.decide" and auditor "read.* (no mutation at all)".
//
// The role table already withholds the prepare capabilities from both roles,
// but the access matrix (uam.go) overlays a person's ticks on the role, and a
// ticked Prepare row grants its capability (for example RUN03 grants
// source.write, RUN08 validation.run, RUN11 output.create). "Every tick on"
// grants the whole product. Hiding the buttons is not the control, so after
// the ticks are overlaid a client approver or auditor loses every capability
// their role does not hold, except read capabilities. Reads a tick adds stay;
// writes a tick adds are dropped, so prepare, upload, mapping, run, process,
// produce and return writes, and administration writes, answer 403.
//
// The approver keeps what the role holds: approval.decide, pack.lock,
// task.write, collection.respond and advisory.request.

var reviewOnlyRoles = map[string]bool{"client_approver": true, "auditor": true}

// capReviewRoleWrites removes capabilities a review-only role does not hold
// unless they are reads.
func capReviewRoleWrites(a *authCtx) {
	if a == nil || !reviewOnlyRoles[a.Role.ID] {
		return
	}
	held := map[string]bool{}
	if d, ok := roleTable[a.Role.ID]; ok {
		for _, c := range d.Caps {
			held[c] = true
		}
	}
	for c := range a.caps {
		if held[c] || strings.HasSuffix(c, ".read") {
			continue
		}
		delete(a.caps, c)
	}
}
