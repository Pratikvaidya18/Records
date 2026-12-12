// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strings"

	"interim-registers/workforce"
)

// OT-007: per-day overtime rounded as the OSH&WC (Central) Rules 2026
// r.69(2) require. A fraction of an hour between 15 and 30 minutes counts as
// thirty minutes; more than thirty minutes counts as an hour. The rule says
// nothing of fractions under 15 minutes, so they are left as recorded.
//
// The per-day hours come from the OT extent column ("2, 0.75" or
// "1.25 h on each date"). The parameter ot.code_fraction_rounding gates the
// rule by date (in force from 8 May 2026).

func init() {
	ruleRegister("ruleOT007", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			ext := strings.ToLower(strings.TrimSpace(p.r.OTExtent))
			if ext == "" || p.regime == RegimePreCode {
				return nil, false
			}
			prm, ok := c.e.rp("ot.code_fraction_rounding", "Central", "", p.first)
			if !ok {
				return nil, false
			}
			var days []*big.Rat
			if m := ruleOtEachRe.FindStringSubmatch(ext); m != nil {
				days = append(days, mustDec(m[1]))
			} else if ruleOtAllRe.MatchString(ext) {
				c.unchk(r, "OT extent gives only a monthly total, not hours per day")
				return nil, false
			} else {
				for _, part := range strings.FieldsFunc(strings.TrimSuffix(ext, "h"), func(r rune) bool { return r == ',' || r == ';' }) {
					v, ok := ruleDec(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(part), "h")))
					if !ok {
						c.unchk(r, "OT extent is free text that cannot be read as hours per day")
						return nil, false
					}
					days = append(days, v)
				}
			}
			c.useP(r, prm)
			var fs []workforce.Finding
			for i, v := range days {
				if want := otCodeRound(v); want.Cmp(v) != 0 {
					fs = append(fs, c.nf(r, p, "", "ot_extent", num(v)+" h (entry "+fmt.Sprint(i+1)+")", num(want)+" h",
						fmt.Sprintf("OT of %s h on a day counts as %s h under the OSH&WC (Central) Rules 2026 r.69(2) (15-30 minutes = half an hour; over 30 minutes = an hour).", num(v), num(want))))
				}
			}
			return fs, true
		})
	})
}

// otCodeRound applies r.69(2) to one day's overtime in hours.
func otCodeRound(h *big.Rat) *big.Rat {
	if h.Sign() <= 0 {
		return h
	}
	whole := new(big.Int).Quo(h.Num(), h.Denom())
	frac := sub(h, new(big.Rat).SetInt(whole))
	min := mul(frac, big.NewRat(60, 1))
	w := new(big.Rat).SetInt(whole)
	switch {
	case min.Cmp(big.NewRat(15, 1)) < 0:
		return h
	case min.Cmp(big.NewRat(30, 1)) <= 0:
		return add(w, big.NewRat(1, 2))
	default:
		return add(w, big.NewRat(1, 1))
	}
}
