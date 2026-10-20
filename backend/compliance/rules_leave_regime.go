// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"

	"interim-registers/workforce"
)

// Leave law per location: one company can have factories and shops, so the
// leave rule is chosen for each location from its establishment type and the
// wage period. A factory follows the Factories Act 1948 ch. VIII (s.79) and,
// from the Labour Codes commencement, the OSH&WC Code 2020 s.32; a shop or
// commercial establishment follows its state's Shops and Establishments Act
// (the owner's leave matrix, leave.v2.json). A contractor site follows the
// type of the site; a site recorded only as a contractor or building site
// has no leave law to apply until its type is known.

const (
	leaveFactoriesAct = "factories_act"
	leaveOSHCode      = "osh_code"
	leaveSEAct        = "se_act"
	leaveNone         = "none"
)

type ruleLeaveRegime struct {
	Kind   string // factories_act | osh_code | se_act | none
	Law    string // the law named in findings
	Reason string // why there is none
	SE     *RuleLeaveState
}

func (c *vctx) leaveRegime(p *prepared) ruleLeaveRegime {
	if p.loc == nil {
		return ruleLeaveRegime{Kind: leaveNone, Reason: "location not supplied"}
	}
	switch {
	case ruleHasType(p.loc, "factory"):
		if p.last >= c.e.commencement {
			law := "OSH&WC Code 2020 s.32 (annual leave with wages)"
			if p.first < c.e.commencement {
				law = "Factories Act 1948 s.79 to " + ruleAddDays(c.e.commencement, -1) + ", OSH&WC Code 2020 s.32 from " + c.e.commencement
			}
			return ruleLeaveRegime{Kind: leaveOSHCode, Law: law}
		}
		return ruleLeaveRegime{Kind: leaveFactoriesAct, Law: "Factories Act 1948 ch. VIII s.79 and the " + p.loc.State + " Factories Rules"}
	case ruleHasType(p.loc, "shop", "commercial"):
		if se := ruleLeaveFor(p.loc.State); se != nil {
			return ruleLeaveRegime{Kind: leaveSEAct, Law: p.loc.State + " Shops and Establishments Act (owner leave matrix)", SE: se}
		}
		return ruleLeaveRegime{Kind: leaveNone, Reason: "no Shops and Establishments leave rule on file for " + p.loc.State}
	case ruleHasType(p.loc, "contractor_site", "bocw_site"):
		return ruleLeaveRegime{Kind: leaveNone, Reason: "contractor site " + p.loc.Name + ": record whether the site is a factory or a shop/commercial establishment; the site's type decides the leave law"}
	}
	return ruleLeaveRegime{Kind: leaveNone, Reason: "establishment type of " + p.loc.Name + " not recorded"}
}

func (g ruleLeaveRegime) factory() bool { return g.Kind == leaveFactoriesAct || g.Kind == leaveOSHCode }

// leaveRegimeFinding names the law a leave finding was judged under.
func leaveRegimeFinding(f workforce.Finding, g ruleLeaveRegime) workforce.Finding {
	if g.Law != "" && !strings.Contains(f.Message, g.Law) {
		f.Message += " (" + g.Law + ")"
	}
	if g.SE != nil && g.SE.Provenance.Source != "" {
		f.Rule = g.SE.Provenance
	}
	return f
}
