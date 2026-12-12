// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "strings"

// WithholdsRegister reports the rules that withhold a register (unless the
// produce step is set to print anyway), read from the embedded catalogue
// flag flags.withholds_register. By Pratik's decisions only a missing
// employee name (INTE-002) does: a register must not print a worker without
// a name. Every other register-blocking flag in the owner's sheet is
// advisory. The validation's register_blocks lists only these, and the
// platform's produce decision reads the same flag. A published overlay can
// change it for a run (the engine sets RuleBlock.Withholds from the overlaid
// rule); this function answers for the catalogue as embedded.
func WithholdsRegister(ruleID string) bool {
	r := ruleByID[strings.TrimSpace(ruleID)]
	return r != nil && ruleWithholds(r)
}
