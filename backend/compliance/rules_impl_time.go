// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"strings"

	"interim-registers/workforce"
)

// Dates, child labour, arithmetic and attendance/working-time rules.

func init() {
	reg := ruleRegister

	// ---------- logical dates ----------
	reg("ruleINTE019", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			if !isDate(e.DOJ) || !isDate(e.DOL) {
				return nil, false
			}
			if e.DOL < e.DOJ {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.dol", e.DOL, "≥ "+e.DOJ, "Exit date before joining date.")}, true
			}
			return nil, true
		})
	})
	reg("ruleSEPA092", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOL) || p.emp.DOL > p.last {
				return nil, false
			}
			var fs []workforce.Finding
			for d, a := range p.r.Attendance {
				code := strings.ToUpper(strings.TrimSpace(a))
				if (code == "P" || code == "HD" || code == "L") && ruleDayDate(p, d) > p.emp.DOL {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.day:%d", d+1), code, "no attendance after "+p.emp.DOL, "Payroll/attendance entries found after the exit date."))
				}
			}
			if p.emp.DOL >= p.first {
				employed, _ := ruleDays(p.first, p.emp.DOL)
				if dp := p.v("days_payable"); dp != nil && dp.Cmp(big.NewRat(int64(employed+1), 1)) > 0 {
					fs = append(fs, c.nf(r, p, "", "days_payable", num(dp), fmt.Sprintf("≤ %d (to %s)", employed+1, p.emp.DOL), "Days payable run beyond the exit date."))
				}
			}
			return fs, true
		})
	})
	reg("ruleSEPA093", func(c *vctx, r *Rule) {
		// FnF status is an optional Employees column. Without it in the
		// upload there is nothing to check: not checked, never passed.
		if !c.ds.HasColumn("Employees.fnf_status") {
			c.unchk(r, "full-and-final settlement status is not in the upload (optional Employees.fnf_status column)")
			return
		}
		if len(c.periods) == 0 {
			return
		}
		_, lastDay, _, ok := periodBounds(c.periods[len(c.periods)-1])
		if !ok {
			return
		}
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			if !isDate(e.DOL) || e.DOL > lastDay {
				return nil, false
			}
			if strings.TrimSpace(e.FnFStatus) == "" {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.fnf_status", "(blank)", "full-and-final settlement status", "Exit recorded but FnF status missing.")}, true
			}
			return nil, true
		})
	})
	reg("ruleSEPA094", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["notice_pay"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			return []workforce.Finding{c.nf(r, p, "", "deduct.notice_pay", money(v), "notice period and approval recorded", "Notice pay recovery without notice period metadata (not captured in the canonical model).")}, true
		})
	})
	reg("ruleDATE004", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOJ) || p.emp.DOJ <= p.first || !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			var fs []workforce.Finding
			for d, a := range p.r.Attendance {
				code := strings.ToUpper(strings.TrimSpace(a))
				if (code == "P" || code == "HD" || code == "L") && ruleDayDate(p, d) < p.emp.DOJ {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.day:%d", d+1), code, "no attendance before "+p.emp.DOJ, "Attendance marked before the date of joining."))
				}
			}
			return fs, true
		})
	})
	reg("ruleDATE006", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			if !isDate(e.DOB) || !isDate(e.DOJ) {
				return nil, false
			}
			if e.DOB >= e.DOJ {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.dob", e.DOB, "< "+e.DOJ, "Date of birth is not before the date of joining.")}, true
			}
			return nil, true
		})
	})
	reg("ruleDATE007", func(c *vctx, r *Rule) {
		maxAge, ok := c.ruleParamDec(r, "dob.max_plausible_age", "Central", "", "9999-12-31")
		if !ok {
			c.unchk(r, "dob.max_plausible_age parameter not loaded")
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOB) {
				return nil, false
			}
			age, _ := ruleAge(p.emp.DOB, p.last)
			if big.NewRat(int64(age), 1).Cmp(maxAge) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "emp.dob", p.emp.DOB, "age ≤ "+num(maxAge), fmt.Sprintf("Age %d at %s is implausible; check the date of birth.", age, p.last))}, true
			}
			return nil, true
		})
	})
	reg("ruleDATE008", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			pd := strings.TrimSpace(p.r.PaymentDate)
			if !isDate(pd) {
				return nil, false
			}
			switch {
			case pd < p.first:
				return []workforce.Finding{c.nf(r, p, "error", "payment_date", pd, "≥ "+p.first, "Wages paid before the wage period started.")}, true
			case pd < p.last && (p.emp == nil || p.emp.DOL == "" || p.emp.DOL > p.last):
				return []workforce.Finding{c.nf(r, p, "warning", "payment_date", pd, "≥ "+p.last, "Wages paid before the wage period ended, with no exit in the period.")}, true
			}
			return nil, true
		})
	})
	reg("ruleDATE009", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil {
				return nil, false
			}
			from, to := p.first, p.last
			if isDate(p.emp.DOJ) && p.emp.DOJ > from && p.emp.DOJ <= to {
				from = p.emp.DOJ
			}
			if isDate(p.emp.DOL) && p.emp.DOL < to && p.emp.DOL >= from {
				to = p.emp.DOL
			}
			if from == p.first && to == p.last {
				return nil, false
			}
			dp := p.v("days_payable")
			if dp == nil {
				return nil, false
			}
			n, _ := ruleDays(from, to)
			if dp.Cmp(big.NewRat(int64(n+1), 1)) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "days_payable", num(dp), fmt.Sprintf("≤ %d (%s to %s)", n+1, from, to), "Days payable exceed the days employed in the period.")}, true
			}
			return nil, true
		})
	})
	reg("ruleDATE010", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.Fines)+len(p.r.Damages)+len(p.r.Advances) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for _, kv := range []struct {
				k  string
				es []workforce.Event
			}{{"fines", p.r.Fines}, {"damages", p.r.Damages}, {"advances", p.r.Advances}} {
				for _, ev := range kv.es {
					if !isDate(ev.Date) {
						continue
					}
					if ev.Date > p.last {
						fs = append(fs, c.nf(r, p, "", "event."+kv.k+".date", ev.Date, "≤ "+p.last, "Event dated after the wage period it is reported in."))
					}
					if p.emp != nil && isDate(p.emp.DOJ) && ev.Date < p.emp.DOJ {
						fs = append(fs, c.nf(r, p, "", "event."+kv.k+".date", ev.Date, "≥ "+p.emp.DOJ, "Event dated before the date of joining."))
					}
				}
			}
			return fs, true
		})
	})
	reg("ruleDATE011", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.Accidents) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for _, a := range p.r.Accidents {
				if !isDate(a.Date) {
					continue
				}
				if a.Date > p.last {
					fs = append(fs, c.nf(r, p, "", "acc.date", a.Date, "≤ "+p.last, "Accident dated after the wage period."))
				}
				if p.emp != nil && ((isDate(p.emp.DOJ) && a.Date < p.emp.DOJ) || (isDate(p.emp.DOL) && a.Date > p.emp.DOL)) {
					fs = append(fs, c.nf(r, p, "", "acc.date", a.Date, "within employment", "Accident dated outside the employment."))
				}
				for _, fv := range [][2]string{{"acc.notice_date", a.NoticeDate}, {"acc.report_date", a.ReportDate}, {"acc.return_date", a.ReturnDate}} {
					if isDate(fv[1]) && fv[1] < a.Date {
						fs = append(fs, c.nf(r, p, "", fv[0], fv[1], "≥ "+a.Date, fv[0]+" is before the accident."))
					}
				}
			}
			return fs, true
		})
	})
	reg("ruleDATE012", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			m := p.r.Maternity
			if m == nil {
				return nil, false
			}
			var fs []workforce.Finding
			b := m.ChildBirthDate
			if isDate(b) {
				if isDate(m.ProofPregnancyDate) && m.ProofPregnancyDate > b {
					fs = append(fs, c.nf(r, p, "", "mat.proof_pregnancy_date", m.ProofPregnancyDate, "≤ "+b, "Proof of pregnancy dated after the birth."))
				}
				for _, fv := range [][2]string{{"mat.proof_delivery_date", m.ProofDeliveryDate}, {"mat.subsequent_date", m.SubsequentDate}} {
					if isDate(fv[1]) && fv[1] < b {
						fs = append(fs, c.nf(r, p, "", fv[0], fv[1], "≥ "+b, fv[0]+" is before the birth."))
					}
				}
			}
			if isDate(m.ProofDeliveryDate) && isDate(m.SubsequentDate) && m.SubsequentDate < m.ProofDeliveryDate {
				fs = append(fs, c.nf(r, p, "", "mat.subsequent_date", m.SubsequentDate, "≥ "+m.ProofDeliveryDate, "Post-delivery payment before proof of delivery."))
			}
			return fs, true
		})
	})
	reg("ruleDATE013", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOL) {
				return nil, false
			}
			if p.emp.DOL < p.first && !isPaid(p) {
				return []workforce.Finding{c.nf(r, p, "", "month.period", p.r.Period, "no record after "+p.emp.DOL, "Month record for a period after the employee left.")}, true
			}
			return nil, true
		})
	})
	reg("ruleDATE014", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			b := p.r.Bonus
			if b == nil || !isDate(b.PaymentDate) {
				return nil, false
			}
			end, ok := ruleAYEnd(b.AccountingYear)
			if !ok {
				return nil, false
			}
			start := ruleAddDays(ruleAddDays(end, 1), -365)
			if b.PaymentDate < start {
				return []workforce.Finding{c.nf(r, p, "", "bonus.payment_date", b.PaymentDate, "after "+start, "Bonus paid before the accounting year began.")}, true
			}
			return nil, true
		})
	})
	reg("ruleDATE015", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			if !isDate(e.RecruitmentDate) {
				return nil, false
			}
			var fs []workforce.Finding
			if isDate(e.DisplacementDate) && e.DisplacementDate < e.RecruitmentDate {
				fs = append(fs, c.nfEmp(r, e, "", "emp.displacement_date", e.DisplacementDate, "≥ "+e.RecruitmentDate, "Displacement before recruitment."))
			}
			if isDate(e.DOJ) && e.DOJ < e.RecruitmentDate {
				fs = append(fs, c.nfEmp(r, e, "", "emp.doj", e.DOJ, "≥ "+e.RecruitmentDate, "Joined the work site before recruitment."))
			}
			return fs, true
		})
	})

	// ---------- child and adolescent ----------
	ageRule := func(id, key string, critical bool) {
		reg(id, func(c *vctx, r *Rule) {
			min, ok := c.ruleParamDec(r, key, "Central", "", "9999-12-31")
			if !ok {
				c.unchk(r, key+" parameter not loaded")
				return
			}
			c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
				on := e.DOJ
				if !isDate(on) {
					return nil, false
				}
				if !isDate(e.DOB) {
					c.unchk(r, "date of birth not supplied for some employees")
					return nil, false
				}
				age, _ := ruleAge(e.DOB, on)
				if big.NewRat(int64(age), 1).Cmp(min) < 0 {
					return []workforce.Finding{c.nfEmp(r, e, "", "emp.dob", fmt.Sprintf("%s (age %d at joining)", e.DOB, age), "age ≥ "+num(min)+" at joining", r.Title+".")}, true
				}
				return nil, true
			})
		})
	}
	ageRule("ruleINTE020", "child.factories_min_age", false)
	ageRule("ruleCHILD001", "child.min_age", true)
	adolescent := func(c *vctx, r *Rule, p *prepared) bool {
		if p.emp == nil || !isDate(p.emp.DOB) {
			return false
		}
		lo, ok1 := c.e.rp("child.min_age", "Central", "", "9999-12-31")
		hi, ok2 := c.e.rp("adolescent.max_age", "Central", "", "9999-12-31")
		if !ok1 || !ok2 {
			return false
		}
		c.useP(r, lo)
		c.useP(r, hi)
		a1, _ := ruleAge(p.emp.DOB, p.first)
		a2, _ := ruleAge(p.emp.DOB, p.last)
		return (a1 >= ruleAtoiDec(lo.Value) || a2 >= ruleAtoiDec(lo.Value)) && a1 < ruleAtoiDec(hi.Value)
	}
	reg("ruleCHILD002", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !adolescent(c, r, p) {
				return nil, false
			}
			return []workforce.Finding{c.nf(r, p, "", "emp.dob", p.emp.DOB, "confirm the occupation is not hazardous", "Adolescent (14–18) employed: confirm the occupation or process is not hazardous and the adolescent register is kept.")}, true
		})
	})
	reg("ruleCHILD003", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !adolescent(c, r, p) {
				return nil, false
			}
			if h := p.v("ot_hours"); h != nil && h.Sign() > 0 {
				return []workforce.Finding{c.nf(r, p, "", "ot_hours", num(h), "0", "Adolescent worked overtime.")}, true
			}
			return nil, true
		})
	})
	reg("ruleCHILD004", func(c *vctx, r *Rule) {
		ns, ok1 := c.ruleParamDec(r, "adolescent.night_start", "Central", "", "9999-12-31")
		ne, ok2 := c.ruleParamDec(r, "adolescent.night_end", "Central", "", "9999-12-31")
		if !ok1 || !ok2 {
			c.unchk(r, "adolescent night hours not loaded")
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !adolescent(c, r, p) || len(p.r.InOut) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for d, s := range p.r.InOut {
				if segs, ok := ruleParseInOut(s); ok && ruleOverlapsNight(segs, ruleRatInt(ns), ruleRatInt(ne)) {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, fmt.Sprintf("no work %s:00–%s:00", num(ns), num(ne)), "Adolescent worked at night."))
				}
			}
			return fs, true
		})
	})
	reg("ruleCHILD005", func(c *vctx, r *Rule) {
		mx, ok := c.ruleParamDec(r, "adolescent.max_spread_hours", "Central", "", "9999-12-31")
		if !ok {
			c.unchk(r, "adolescent spread-over limit not loaded")
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !adolescent(c, r, p) || len(p.r.InOut) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for d, s := range p.r.InOut {
				if segs, ok := ruleParseInOut(s); ok && big.NewRat(int64(ruleSpread(segs)), 60).Cmp(mx) > 0 {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "spread ≤ "+num(mx)+" h", "Adolescent's work spread over more than six hours."))
				}
			}
			return fs, true
		})
	})

	// ---------- arithmetic ----------
	sign := func(id, key, field, msg string, neg bool) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				v := p.v(key)
				if v == nil {
					return nil, false
				}
				if v.Sign() < 0 {
					return []workforce.Finding{c.nf(r, p, "", field, money(v), "≥ 0", msg)}, true
				}
				return nil, true
			})
		})
	}
	sign("rulePAYR026", "gross", "gross", "Negative gross earnings.", true)
	sign("rulePAYR028", "total_deductions", "total_deductions", "Negative deductions.", true)
	sign("rulePAYR032", "net_paid", "net_paid", "Negative net pay.", true)
	reg("rulePAYR033", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.earn["arrears"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			rem := strings.ToLower(p.r.Remarks)
			if !strings.Contains(rem, "arrear") && !rulePeriodRefRe.MatchString(rem) {
				return []workforce.Finding{c.nf(r, p, "", "earn.arrears", money(v), "arrears reference in remarks", "Unexplained arrears: no reference to the period they relate to.")}, true
			}
			return nil, true
		})
	})
	reg("rulePAYR035", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			g, t := p.v("gross"), p.v("total_deductions")
			if g == nil || t == nil {
				return nil, false
			}
			if t.Cmp(g) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "total_deductions", money(t), "≤ "+money(g), "Deductions exceed gross.")}, true
			}
			return nil, true
		})
	})
	reg("ruleARITH004", func(c *vctx, r *Rule) {
		tol, _ := c.ruleParamDec(r, "arith.rounding_tolerance", "Central", "", "9999-12-31")
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			dp := p.v("days_payable")
			if p.r.RateBasis != "monthly" || dp == nil || len(p.r.Rates) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			ran := false
			for _, k := range []string{"basic", "da"} {
				rate, ok1 := ruleDec(p.r.Rates[k])
				earned, ok2 := p.earn[k]
				if !ok1 || !ok2 {
					continue
				}
				ran = true
				var exps []*big.Rat
				match := false
				for _, d := range []int{p.dim, 30, 26} {
					exp := roundHalfUp(quo(mul(rate, dp), big.NewRat(int64(d), 1)), 2)
					if d != p.dim && dp.Cmp(big.NewRat(int64(d), 1)) > 0 {
						continue
					}
					exps = append(exps, exp)
					if absRat(sub(exp, earned)).Cmp(tol) <= 0 {
						match = true
					}
				}
				if !match {
					fs = append(fs, c.nf(r, p, "", "earn."+k, money(earned), joinMoney(exps), fmt.Sprintf("Earned %s %s does not match the monthly rate %s × %s days payable ÷ %d (or 30/26).", k, money(earned), money(rate), num(dp), p.dim)))
				}
			}
			return fs, ran
		})
	})
	reg("ruleARITH006", func(c *vctx, r *Rule) {
		tol, _ := c.ruleParamDec(r, "arith.rounding_tolerance", "Central", "", "9999-12-31")
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			h := p.v("ot_hours")
			rate, ok := ruleDec(p.r.OTRate)
			w, okW := p.earn["ot_wages"]
			if h == nil || h.Sign() == 0 || !ok || !okW {
				return nil, false
			}
			exp := roundHalfUp(mul(h, rate), 2)
			if absRat(sub(exp, w)).Cmp(tol) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "earn.ot_wages", money(w), money(exp), fmt.Sprintf("OT wages %s ≠ %s h × OT rate %s.", money(w), num(h), money(rate)))}, true
			}
			return nil, true
		})
	})
	reg("ruleARITH007", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			o, ok1 := ruleDec(p.r.LeaveOpening)
			e, ok2 := ruleDec(p.r.LeaveEarned)
			cl, ok3 := ruleDec(p.r.LeaveClosing)
			if !ok1 || !ok2 || !ok3 {
				return nil, false
			}
			av := zero()
			if v, ok := p.leave["EL"]; ok {
				av = v
			}
			exp := sub(add(o, e), av)
			if exp.Cmp(cl) != 0 {
				return []workforce.Finding{c.nf(r, p, "", "leave_closing", num(cl), num(exp), fmt.Sprintf("Earned-leave closing %s ≠ opening %s + earned %s − availed %s.", num(cl), num(o), num(e), num(av)))}, true
			}
			return nil, true
		})
	})
	reg("ruleARITH008", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.LeaveClosingBy) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			ran := false
			for _, k := range sortedKeys(p.r.LeaveClosingBy) {
				o, ok1 := ruleDec(p.r.LeaveOpeningBy[k])
				e, ok2 := ruleDec(p.r.LeaveEarnedBy[k])
				cl, ok3 := ruleDec(p.r.LeaveClosingBy[k])
				if !ok1 || !ok3 {
					continue
				}
				if !ok2 {
					e = zero()
				}
				ran = true
				av := zero()
				if v, ok := p.leave[k]; ok {
					av = v
				}
				if exp := sub(add(o, e), av); exp.Cmp(cl) != 0 {
					fs = append(fs, c.nf(r, p, "", "leave."+k+".closing", num(cl), num(exp), fmt.Sprintf("%s closing %s ≠ opening %s + earned %s − availed %s.", k, num(cl), num(o), num(e), num(av))))
				}
			}
			return fs, ran
		})
	})
	reg("ruleARITH009", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			b := p.r.Bonus
			if b == nil {
				return nil, false
			}
			a, ok1 := ruleDec(b.Amount)
			n, ok2 := ruleDec(b.NetPayable)
			if !ok1 || !ok2 {
				return nil, false
			}
			pi, ok := ruleDec(b.PujaInterimPaid)
			if !ok {
				pi = zero()
			}
			if exp := sub(a, pi); exp.Cmp(n) != 0 {
				return []workforce.Finding{c.nf(r, p, "", "bonus.net_payable", money(n), money(exp), "Bonus net payable ≠ bonus − puja/interim bonus paid.")}, true
			}
			return nil, true
		})
	})
	reg("ruleARITH010", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			o, ok1 := ruleDec(e.JourneyOutwardFare)
			rt, ok2 := ruleDec(e.JourneyReturnFare)
			a, ok3 := ruleDec(e.JourneyAllowance)
			if !ok1 || !ok2 || !ok3 {
				return nil, false
			}
			if exp := add(o, rt); exp.Cmp(a) != 0 {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.journey_allowance", money(a), money(exp), "Journey allowance ≠ outward + return fare.")}, true
			}
			return nil, true
		})
	})

	// ---------- attendance and working time ----------
	reg("rulePAYR030", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.leave["LOP"]
			if !ok || !p.okPer {
				return nil, false
			}
			if v.Sign() < 0 || v.Cmp(big.NewRat(int64(p.dim), 1)) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "leave.LOP", num(v), fmt.Sprintf("0..%d", p.dim), "Invalid LOP days.")}, true
			}
			return nil, true
		})
	})
	reg("rulePAYR031", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.leave["LOP"]
			dp := p.v("days_payable")
			if !ok || dp == nil {
				return nil, false
			}
			if s := add(v, dp); s.Cmp(big.NewRat(int64(p.dim), 1)) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "days_payable+LOP", num(s), fmt.Sprintf("≤ %d", p.dim), "Days exceed month length (paid days + LOP).")}, true
			}
			return nil, true
		})
	})
	reg("ruleATTE048", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !hasAttendance(p.r.Attendance) {
				return []workforce.Finding{c.nf(r, p, "", "att.day:1..31", "(blank)", "daily attendance", "Daily attendance missing.")}, true
			}
			return nil, true
		})
	})
	reg("ruleATTE049", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			dp, dw, wo, h := p.v("days_payable"), p.v("days_worked"), p.v("weekly_offs"), p.v("holidays")
			if dp == nil || dw == nil || wo == nil || h == nil || p.leaveBad {
				return nil, false
			}
			paidLeave := zero()
			for k, v := range p.leave {
				if k != "LOP" {
					paidLeave = add(paidLeave, v)
				}
			}
			// Owner rule: paid days = present + leave + holidays + weekly offs.
			// Days worked already counts a half day (HD) as 0.5 and a half
			// day taken as paid leave is in the leave days, so HD is not
			// added again.
			comp := add(add(dw, paidLeave), add(wo, h))
			if absRat(sub(comp, dp)).Cmp(mustDec("1")) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "days_payable", num(dp), num(comp), "Attendance reconciliation failed: days payable ≠ worked + leave + weekly offs + holidays (±1).")}, true
			}
			return nil, true
		})
	})
	reg("ruleATTE050", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			wo, dw := p.v("weekly_offs"), p.v("days_worked")
			if wo == nil || dw == nil {
				return nil, false
			}
			if wo.Sign() == 0 && dw.Cmp(big.NewRat(int64(p.dim-1), 1)) >= 0 {
				return []workforce.Finding{c.nf(r, p, "", "weekly_offs", "0", "≥ 1 per week", fmt.Sprintf("No weekly offs recorded while %s of %d days were worked.", num(dw), p.dim))}, true
			}
			return nil, true
		})
	})
	reg("ruleATTE051", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.loc == nil {
				return nil, false
			}
			n := ruleNFHFor(p.loc.State)
			if n == nil || len(n.FixedDates) == 0 {
				c.unchk(r, "no holiday calendar in the owner's NFH matrix for "+p.loc.State)
				return nil, false
			}
			var inMonth []string
			for _, md := range n.FixedDates {
				if md[:2] == p.r.Period[5:7] {
					inMonth = append(inMonth, p.r.Period[:4]+"-"+md)
				}
			}
			h := p.v("holidays")
			if len(inMonth) == 0 || h == nil {
				return nil, false
			}
			if h.Sign() == 0 && ruleAttCount(p.r.Attendance, "H") == 0 {
				f := c.nf(r, p, "", "holidays", "0", strings.Join(inMonth, ", "), "Holidays not captured in attendance: the state calendar has a mandatory holiday this month ("+strings.Join(inMonth, ", ")+").")
				f.Rule = n.Provenance
				return []workforce.Finding{f}, true
			}
			return nil, true
		})
	})
	reg("ruleATTE052", func(c *vctx, r *Rule) {
		mx, ok := c.ruleParamDec(r, "risk.ot_hours_per_present_day_max", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			h, dw := p.v("ot_hours"), p.v("days_worked")
			if h == nil || h.Sign() == 0 || dw == nil {
				return nil, false
			}
			if h.Cmp(mul(dw, mx)) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "ot_hours", num(h), "≤ "+num(mul(dw, mx))+" ("+num(mx)+" h × days present)", "OT hours appear inconsistent with presence days.")}, true
			}
			return nil, true
		})
	})
	reg("ruleATTE053", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.earn["night_shift_allowance"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			if strings.TrimSpace(p.r.Shift) == "" {
				return []workforce.Finding{c.nf(r, p, "", "month.shift", "(blank)", "shift code", "Night shift allowance without shift coding.")}, true
			}
			return nil, true
		})
	})
	reg("ruleSTAT108", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.InOut) == 0 || p.loc == nil {
				return nil, false
			}
			key := ""
			switch {
			case ruleHasType(p.loc, "factory"):
				key = "hours.owner_factory_daily_max"
			case ruleHasType(p.loc, "shop", "commercial"):
				key = "hours.owner_se_daily_max"
			default:
				return nil, false
			}
			mx, ok := c.ruleParamDec(r, key, "Central", "", p.first)
			if !ok {
				return nil, false
			}
			var fs []workforce.Finding
			for d, s := range p.r.InOut {
				if segs, ok := ruleParseInOut(s); ok && len(segs) > 0 && big.NewRat(int64(ruleSpread(segs)), 60).Cmp(mx) > 0 {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "≤ "+num(mx)+" h", fmt.Sprintf("Excessive working hours: %s h from first in to last out.", ruleHours(ruleSpread(segs)))))
				}
			}
			return fs, true
		})
	})
	countRule := func(id, code, key, label string) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				v := p.v(key)
				if v == nil || !hasAttendance(p.r.Attendance) {
					return nil, false
				}
				n := ruleAttCount(p.r.Attendance, code)
				if v.Cmp(big.NewRat(int64(n), 1)) != 0 {
					return []workforce.Finding{c.nf(r, p, "", key, num(v), fmt.Sprint(n), fmt.Sprintf("%s %s ≠ %d %s codes in the attendance.", label, num(v), n, code))}, true
				}
				return nil, true
			})
		})
	}
	countRule("ruleATT003", "WO", "weekly_offs", "Weekly offs")
	countRule("ruleATT004", "H", "holidays", "Holidays")
	reg("ruleATT005", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			dp := p.v("days_payable")
			if dp == nil || !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			mx := p.dim - ruleAttCount(p.r.Attendance, "A")
			if dp.Cmp(big.NewRat(int64(mx), 1)) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "days_payable", num(dp), fmt.Sprintf("≤ %d", mx), "Days payable exceed the days not marked absent.")}, true
			}
			return nil, true
		})
	})
	reg("ruleATT006", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.InOut) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for d, s := range p.r.InOut {
				if strings.TrimSpace(s) == "" || d >= len(p.r.Attendance) {
					continue
				}
				code := strings.ToUpper(strings.TrimSpace(p.r.Attendance[d]))
				if code == "A" || code == "L" {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "no time on a day coded "+code, "Time in/out recorded on a day marked "+code+"."))
				}
			}
			return fs, true
		})
	})
	reg("ruleATT007", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.InOut) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for d, s := range p.r.InOut {
				if _, ok := ruleParseInOut(s); !ok {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "HH:MM-HH:MM", "Time in/out is not well formed."))
				}
			}
			return fs, true
		})
	})
	reg("ruleATT008", func(c *vctx, r *Rule) {
		win, ok := c.ruleParamDec(r, "hours.weekly_holiday_window_days", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		w := ruleRatInt(win)
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			run, worst, at := 0, 0, 0
			for d, a := range p.r.Attendance {
				code := strings.ToUpper(strings.TrimSpace(a))
				if code == "P" || code == "HD" {
					run++
					if run > worst {
						worst, at = run, d
					}
				} else {
					run = 0
				}
			}
			if worst >= w {
				return []workforce.Finding{c.nf(r, p, "", fmt.Sprintf("att.day:%d", at+1), fmt.Sprintf("%d consecutive days worked", worst), fmt.Sprintf("< %d", w), "No weekly holiday: worked seven or more consecutive days.")}, true
			}
			return nil, true
		})
	})
	reg("ruleATT010", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			nh, ok := ruleDec(p.r.NormalHours)
			if !ok || !ruleHasType(p.loc, "factory") {
				return nil, false
			}
			mx, ok := c.ruleParamDec(r, "hours.daily_max", "Central", "factory", p.first)
			if !ok {
				c.unchk(r, "no daily-hours limit loaded for "+p.r.Period)
				return nil, false
			}
			if nh.Cmp(mx) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "normal_hours", num(nh), "≤ "+num(mx), "Normal daily hours exceed the daily limit.")}, true
			}
			return nil, true
		})
	})
	reg("ruleATT011", func(c *vctx, r *Rule) {
		mx, ok := c.ruleParamDec(r, "hours.weekly_max", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			nh, ok := ruleDec(p.r.NormalHours)
			if !ok || !ruleHasType(p.loc, "factory") || !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			worst := zero()
			week := zero()
			for d, a := range p.r.Attendance {
				t, _ := ruleDate(ruleDayDate(p, d))
				if t.Weekday() == 1 { // weeks run Monday–Sunday
					week = zero()
				}
				switch strings.ToUpper(strings.TrimSpace(a)) {
				case "P":
					week = add(week, nh)
				case "HD":
					week = add(week, quo(nh, mustDec("2")))
				}
				if week.Cmp(worst) > 0 {
					worst = week
				}
			}
			if worst.Cmp(mx) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "normal_hours", num(worst)+" h in a week", "≤ "+num(mx), "Weekly hours exceed 48.")}, true
			}
			return nil, true
		})
	})
	reg("ruleATT012", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.InOut) == 0 || !ruleHasType(p.loc, "factory") {
				return nil, false
			}
			mxC, ok1 := c.ruleParamDec(r, "hours.max_continuous", "Central", "", p.first)
			rest, ok2 := c.ruleParamDec(r, "hours.min_rest_interval", "Central", "", p.first)
			if !ok1 || !ok2 {
				c.unchk(r, "rest-interval limits not loaded for "+p.r.Period+" (OSH Code rules not loaded)")
				return nil, false
			}
			var fs []workforce.Finding
			ran := false
			for d, s := range p.r.InOut {
				segs, ok := ruleParseInOut(s)
				if !ok || len(segs) == 0 {
					continue
				}
				if len(segs) == 1 && big.NewRat(int64(ruleSpread(segs)), 60).Cmp(mxC) > 0 {
					c.unchk(r, "rest intervals not recorded (single in–out per day) for some days longer than five hours")
					continue
				}
				ran = true
				for i, sg := range segs {
					if big.NewRat(int64(sg.out-sg.in), 60).Cmp(mxC) > 0 {
						fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "≤ "+num(mxC)+" h without a rest", "Worked more than five hours without a rest interval."))
					}
					if i > 0 && big.NewRat(int64(sg.in-segs[i-1].out), 60).Cmp(rest) < 0 {
						fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "rest ≥ "+num(rest)+" h", "Rest interval shorter than half an hour."))
					}
				}
			}
			return fs, ran
		})
	})
	reg("ruleATT013", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.InOut) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for d, s := range p.r.InOut {
				if strings.TrimSpace(s) == "" || d >= len(p.r.Attendance) {
					continue
				}
				code := strings.ToUpper(strings.TrimSpace(p.r.Attendance[d]))
				if code == "WO" || code == "H" {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "substituted holiday recorded", "Worked on a "+code+" day: a substituted holiday is required."))
				}
			}
			return fs, true
		})
	})
	reg("ruleATT014", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.loc == nil || !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			n := ruleNFHFor(p.loc.State)
			if n == nil || len(n.FixedDates) == 0 {
				c.unchk(r, "no national/festival holiday list in the owner's NFH matrix for "+p.loc.State)
				return nil, false
			}
			var fs []workforce.Finding
			hit := false
			for _, md := range n.FixedDates {
				if md[:2] != p.r.Period[5:7] {
					continue
				}
				hit = true
				var day int
				fmt.Sscanf(md[3:], "%d", &day)
				if day >= 1 && day <= len(p.r.Attendance) {
					code := strings.ToUpper(strings.TrimSpace(p.r.Attendance[day-1]))
					if code == "P" || code == "HD" {
						f := c.nf(r, p, "", fmt.Sprintf("att.day:%d", day), code, n.IfWorking, "Worked on a mandatory holiday ("+p.r.Period+"-"+md[3:]+"): "+n.IfWorking+".")
						f.Rule = n.Provenance
						fs = append(fs, f)
					}
				}
			}
			return fs, hit
		})
	})
	reg("ruleATT015", func(c *vctx, r *Rule) {
		mx, ok := c.ruleParamDec(r, "attendance.half_day_max_hours", "Central", "", "9999-12-31")
		if !ok {
			return
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.InOut) == 0 || ruleAttCount(p.r.Attendance, "HD") == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for d, s := range p.r.InOut {
				if d < len(p.r.Attendance) && strings.ToUpper(strings.TrimSpace(p.r.Attendance[d])) == "HD" {
					if segs, ok := ruleParseInOut(s); ok && big.NewRat(int64(ruleSpread(segs)), 60).Cmp(mx) > 0 {
						fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.in:%d", d+1), s, "≤ "+num(mx)+" h", "Half day recorded with a full-day time."))
					}
				}
			}
			return fs, true
		})
	})
}

func ruleRatInt(r *big.Rat) int {
	f, _ := r.Float64()
	return int(f)
}

func ruleAtoiDec(s string) int {
	v, ok := ruleDec(s)
	if !ok {
		return 0
	}
	return ruleRatInt(v)
}
