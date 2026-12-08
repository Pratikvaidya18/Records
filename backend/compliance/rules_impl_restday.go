// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strings"

	"interim-registers/workforce"
)

// PAY-007: pay for work on a weekly rest day or a holiday.
//
// A day is "worked" when it is marked WO or H and has a time in/out entry
// (the same evidence ATT-013 uses). The Maharashtra and Delhi Code on Wages
// rules, r.6(4) proviso (iii), pay the rest day worked "at the overtime rate,
// which shall not be less than twice the normal rate of wages". The normal
// daily rate is the monthly rate ÷ 26 (the six-day-week divisor the same
// proviso names) or the daily rate for daily-rated workers.
//
// The multiplier is a parameter: wages.rest_day_work_multiplier and
// wages.holiday_work_multiplier (state entry first, then the Central floor
// of 2). A company may set a higher figure in Company_Policy
// (rest_day_pay_multiplier, holiday_pay_multiplier); a lower company figure
// is ignored, because the rules keep only more favourable terms.
//
// The amount paid is read from the earnings rest_day_wages and holiday_wages.
// When neither is supplied the rule is not checked: payrolls that fold this
// pay into ot_wages cannot be separated from ordinary overtime.

func init() {
	ruleRegister("rulePAY007", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			wo, h := restDaysWorked(p.r)
			if wo == 0 && h == 0 {
				return nil, false
			}
			paidRD, okRD := p.earn["rest_day_wages"]
			paidH, okH := p.earn["holiday_wages"]
			if !okRD && !okH {
				c.unchk(r, "work on a weekly off or holiday was found, but the upload has no rest_day_wages or holiday_wages column (pay folded into ot_wages cannot be separated from ordinary overtime)")
				return nil, false
			}
			daily, why := c.normalDailyRate(r, p)
			if daily == nil {
				c.unchk(r, why)
				return nil, false
			}
			state := ""
			if p.loc != nil {
				state = p.loc.State
			}
			pol := c.rulePolicy(p.r.LocationID)
			var fs []workforce.Finding
			check := func(days int, paid *big.Rat, supplied bool, key, polVal, field, what string) {
				if days == 0 {
					return
				}
				mult, src, ok := c.payMultiplier(r, key, state, p.first, polVal)
				if !ok {
					c.unchk(r, "no "+key+" parameter in force")
					return
				}
				exp := roundHalfUp(mul(mul(daily, big.NewRat(int64(days), 1)), mult), 2)
				if !supplied {
					paid = zero()
				}
				tol := big.NewRat(1, 1)
				if add(paid, tol).Cmp(exp) < 0 {
					fs = append(fs, c.nf(r, p, "", field, money(paid), "≥ "+money(exp),
						fmt.Sprintf("%d %s worked; paid %s, below %s × normal daily rate %s × %d = %s (%s).",
							days, what, money(paid), num(mult), money(roundHalfUp(daily, 2)), days, money(exp), src)))
				}
			}
			var polRD, polH string
			if pol != nil {
				polRD, polH = pol.RestDayPayMultiplier, pol.HolidayPayMultiplier
			}
			check(wo, paidRD, okRD, "wages.rest_day_work_multiplier", polRD, "earn.rest_day_wages", "weekly rest day(s)")
			check(h, paidH, okH, "wages.holiday_work_multiplier", polH, "earn.holiday_wages", "holiday(s)")
			return fs, true
		})
	})
}

// restDaysWorked counts days marked WO or H that carry a time in/out entry.
func restDaysWorked(m *workforce.MonthRecord) (wo, h int) {
	for d, s := range m.InOut {
		if strings.TrimSpace(s) == "" || d >= len(m.Attendance) {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(m.Attendance[d])) {
		case "WO":
			wo++
		case "H":
			h++
		}
	}
	return wo, h
}

// normalDailyRate is the ordinary daily rate: the daily rate for
// daily-rated workers, otherwise the monthly rate ÷ min_wage.daily_divisor.
func (c *vctx) normalDailyRate(r *Rule, p *prepared) (*big.Rat, string) {
	rate := p.v("rate_of_wages")
	if rate == nil || rate.Sign() <= 0 {
		return nil, "rate_of_wages not supplied, so the normal daily rate is not known"
	}
	switch p.r.RateBasis {
	case "daily":
		return rate, ""
	case "monthly", "":
		div, ok := c.ruleParamDec(r, "min_wage.daily_divisor", "Central", "", p.first)
		if !ok || div.Sign() == 0 {
			return nil, "no daily divisor parameter"
		}
		return quo(rate, div), ""
	}
	return nil, "piece-rated: the normal daily rate is not derivable from rate_of_wages"
}

// payMultiplier picks the state parameter (else Central) and lets a higher
// company figure win.
func (c *vctx) payMultiplier(r *Rule, key, state, date, policy string) (*big.Rat, string, bool) {
	var p Param
	ok := false
	if state != "" {
		p, ok = c.e.rp(key, state, "", date)
	}
	if !ok {
		p, ok = c.e.rp(key, "Central", "", date)
	}
	if !ok {
		return nil, "", false
	}
	c.useP(r, p)
	m := mustDec(p.Value)
	src := p.Jurisdiction + " " + key + " " + p.Value + "x"
	if v, okp := ruleDec(strings.TrimSpace(policy)); okp && v.Cmp(m) > 0 {
		return v, "company policy " + num(v) + "x, above the statutory " + p.Value + "x", true
	}
	return m, src, true
}
