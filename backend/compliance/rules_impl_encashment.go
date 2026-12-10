// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import "interim-registers/workforce"

// Leave encashment days (LEAV-087): checkable when the upload carries the
// optional Monthly.leave_encashment_days column.

func init() {
	reg := ruleRegister

	reg("ruleLEAV087", func(c *vctx, r *Rule) {
		// Encashment days are an optional Monthly column. Without it in the
		// upload there is nothing to check: not checked, never passed.
		if !c.ds.HasColumn("Monthly.leave_encashment_days") {
			c.unchk(r, "leave encashment days are not in the upload (optional Monthly.leave_encashment_days column)")
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			days, ok := ruleDec(p.r.LeaveEncashmentDays)
			if !ok {
				if v, paid := p.earn["leave_encashment"]; paid && v.Sign() > 0 {
					c.unchk(r, "leave encashment amount is paid on some rows with no encashment days, so the days cannot be checked against the balance")
				}
				return nil, false
			}
			o, ok := ruleDec(p.r.LeaveOpening)
			if !ok {
				c.unchk(r, "encashment days are given on some rows with no opening leave balance (leave_opening), so they cannot be checked against the balance")
				return nil, false
			}
			e, ok := ruleDec(p.r.LeaveEarned)
			if !ok {
				e = zero()
			}
			if av := add(o, e); days.Cmp(av) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "leave_encashment_days", num(days), "≤ "+num(av)+" (opening "+num(o)+" + earned "+num(e)+")", "Leave encashment days exceed the available leave balance.")}, true
			}
			return nil, true
		})
	})
}
