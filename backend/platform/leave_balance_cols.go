// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "strings"

// signedLeaveBalance reports a leave opening or closing balance column. A
// balance can be negative (leave taken in advance), and rule LEAV-083 flags a
// negative one as an advisory, so intake reads the value as written. Reading
// it as "must be non-negative … not supplied" dropped it before validation
// could see it, and the rule could never fire. Days taken, earned and every
// other quantity stay non-negative.
func signedLeaveBalance(col string) bool {
	if col == "leave_opening" || col == "leave_closing" {
		return true
	}
	return strings.HasPrefix(col, "leave_") && (strings.HasSuffix(col, "_opening") || strings.HasSuffix(col, "_closing"))
}
