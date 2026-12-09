// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "strings"

// WithholdsRegister reports the rules that withhold a register (unless the
// produce step is set to print anyway). By Pratik's decisions only a missing
// employee name (INTE-002) does: a register must not print a worker without a
// name. Every other register-blocking flag in the owner's sheet is advisory.
// The validation's register_blocks lists only these, and the platform's
// produce decision (withholdsRegister) reads the same list.
func WithholdsRegister(ruleID string) bool {
	return strings.TrimSpace(ruleID) == "INTE-002"
}
