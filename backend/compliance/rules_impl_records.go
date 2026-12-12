// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Contract labour, migrant, register completeness, reconciliation,
// returns readiness, anomaly/risk and equal-remuneration rules.

func init() {
	reg := ruleRegister

	contractLocs := func(c *vctx) map[string][]string { // location → contract worker codes (sorted)
		out := map[string][]string{}
		seen := map[string]bool{}
		for _, p := range c.recs {
			if p.emp != nil && p.emp.EngagedVia == "contractor" && !seen[p.r.LocationID+"|"+p.emp.Code] {
				seen[p.r.LocationID+"|"+p.emp.Code] = true
				out[p.r.LocationID] = append(out[p.r.LocationID], p.emp.Code)
			}
		}
		return out
	}
	locRule := func(id string, fn func(c *vctx, r *Rule, loc *workforce.Location, workers []string) []workforce.Finding) {
		reg(id, func(c *vctx, r *Rule) {
			cl := contractLocs(c)
			for _, lid := range ruleSortedKeys(cl) {
				loc := c.locs[lid]
				if loc == nil {
					continue
				}
				c.eval(r, fn(c, r, loc, cl[lid]))
			}
		})
	}
	locF := func(c *vctx, r *Rule, loc *workforce.Location, field, obs, exp, msg string) []workforce.Finding {
		f := c.nf(r, nil, "", field, obs, exp, msg)
		f.LocationID = loc.ID
		return []workforce.Finding{f}
	}
	locRule("ruleCONT095", func(c *vctx, r *Rule, loc *workforce.Location, w []string) []workforce.Finding {
		if strings.TrimSpace(loc.Contractor) == "" {
			return locF(c, r, loc, "loc.contractor", "(blank)", "contractor id/name", "Contractor ID missing.")
		}
		return nil
	})
	locRule("ruleCONT096", func(c *vctx, r *Rule, loc *workforce.Location, w []string) []workforce.Finding {
		if strings.TrimSpace(loc.Registrations["pe_site_code"]) == "" {
			return locF(c, r, loc, "loc.registrations.pe_site_code", "(blank)", "principal employer site code", "PE site code missing.")
		}
		return nil
	})
	locRule("ruleCLRA005", func(c *vctx, r *Rule, loc *workforce.Location, w []string) []workforce.Finding {
		return locF(c, r, loc, "loc.principal_employer", ruleOrBlank(loc.PrincipalEmployer), "PE representative certifies disbursement", "Contractor wages are disbursed in the presence of the principal employer's representative (certification not captured).")
	})
	reg("ruleCLRA001", func(c *vctx, r *Rule) {
		cl := contractLocs(c)
		for _, lid := range ruleSortedKeys(cl) {
			loc := c.locs[lid]
			if loc == nil {
				continue
			}
			for _, per := range c.periods {
				_, first, _, ok := periodBounds(per)
				if !ok {
					continue
				}
				n := 0
				for _, p := range c.recs {
					if p.r.LocationID == lid && p.r.Period == per && p.emp != nil && p.emp.EngagedVia == "contractor" {
						n++
					}
				}
				if n == 0 {
					continue
				}
				th, ok := c.ruleParamDec(r, "clra.licence_threshold", "Central", "", first)
				if !ok {
					continue
				}
				var fs []workforce.Finding
				if big.NewRat(int64(n), 1).Cmp(th) >= 0 && strings.TrimSpace(loc.Registrations["clra_licence"]) == "" {
					fs = append(fs, c.ruleLocFinding(r, lid, per, "", "loc.registrations.clra_licence", "(blank)", fmt.Sprintf("licence (%d contract workers ≥ %s)", n, num(th)), "Contractor licence required at this headcount but not recorded."))
				}
				c.eval(r, fs)
			}
		}
	})
	reg("ruleCLRA004", func(c *vctx, r *Rule) {
		type g struct{ direct, contract []*prepared }
		groups := map[string]*g{}
		for _, p := range c.recs {
			if p.emp == nil || p.v("rate_of_wages") == nil || p.emp.Designation == "" {
				continue
			}
			k := strings.Join([]string{p.r.Period, p.r.LocationID, strings.ToLower(p.emp.Designation), p.r.RateBasis}, "|")
			if groups[k] == nil {
				groups[k] = &g{}
			}
			if p.emp.EngagedVia == "contractor" {
				groups[k].contract = append(groups[k].contract, p)
			} else {
				groups[k].direct = append(groups[k].direct, p)
			}
		}
		for _, k := range ruleSortedKeys(groups) {
			gr := groups[k]
			if len(gr.direct) == 0 || len(gr.contract) == 0 {
				continue
			}
			min := gr.direct[0].v("rate_of_wages")
			for _, d := range gr.direct {
				if d.v("rate_of_wages").Cmp(min) < 0 {
					min = d.v("rate_of_wages")
				}
			}
			var fs []workforce.Finding
			for _, p := range gr.contract {
				if p.v("rate_of_wages").Cmp(min) < 0 {
					fs = append(fs, c.nf(r, p, "", "rate_of_wages", money(p.v("rate_of_wages")), "≥ "+money(min)+" (direct workers, same designation)", "Contract worker paid less than direct workers doing the same work."))
				}
			}
			c.eval(r, fs)
		}
	})
	reg("ruleXDOM135", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || p.loc == nil || p.emp.EngagedVia == "" {
				return nil, false
			}
			var fs []workforce.Finding
			if p.emp.EngagedVia == "contractor" && !ruleHasType(p.loc, "contractor_site") {
				fs = append(fs, c.nf(r, p, "", "loc.establishment_types", strings.Join(p.loc.EstablishmentTypes, ","), "contractor_site", "CLRA not applied for contract workers: the location is not a contractor site."))
			}
			if p.emp.EngagedVia == "contractor" && p.emp.Nature != "" && p.emp.Nature != "contract" {
				fs = append(fs, c.nf(r, p, "", "emp.nature", p.emp.Nature, "contract", "Engaged via a contractor but not recorded as a contract worker."))
			}
			return fs, true
		})
	})

	// ---------- migrant ----------
	migrants := func(c *vctx) []*workforce.Employee {
		var out []*workforce.Employee
		for _, e := range c.ruleScopeEmps() {
			if strings.TrimSpace(e.HomeState) != "" || strings.TrimSpace(e.RecruitmentDate) != "" {
				out = append(out, e)
			}
		}
		return out
	}
	migRule := func(id string, fn func(c *vctx, r *Rule, e *workforce.Employee) ([]workforce.Finding, bool)) {
		reg(id, func(c *vctx, r *Rule) {
			for _, e := range migrants(c) {
				if fs, ok := fn(c, r, e); ok {
					c.eval(r, fs)
				}
			}
		})
	}
	migRule("ruleMIG001", func(c *vctx, r *Rule, e *workforce.Employee) ([]workforce.Finding, bool) {
		loc := c.locs[e.LocationID]
		if loc == nil || e.HomeState == "" {
			return nil, false
		}
		if ruleStateKey(e.HomeState) == ruleStateKey(loc.State) {
			return []workforce.Finding{c.nfEmp(r, e, "", "emp.home_state", e.HomeState, "a state other than "+loc.State, "Recorded as an inter-State migrant but from the same state.")}, true
		}
		return nil, true
	})
	migRule("ruleMIG002", func(c *vctx, r *Rule, e *workforce.Employee) ([]workforce.Finding, bool) {
		da, ok := ruleDec(e.DisplacementAllowance)
		on := e.RecruitmentDate
		if !ok || !isDate(on) {
			return nil, false
		}
		pct, ok1 := c.ruleParamDec(r, "ismw.displacement_pct", "Central", "", on)
		mn, ok2 := c.ruleParamDec(r, "ismw.displacement_min", "Central", "", on)
		if !ok1 || !ok2 {
			return nil, false
		}
		var rate *big.Rat
		for _, p := range c.ruleRecsBy()[e.Code] {
			if p.r.RateBasis == "monthly" && p.v("rate_of_wages") != nil {
				rate = p.v("rate_of_wages")
				break
			}
		}
		if rate == nil {
			c.unchk(r, "monthly wages not supplied for some migrant workmen")
			return nil, false
		}
		exp := percentOf(rate, pct)
		if exp.Cmp(mn) < 0 {
			exp = mn
		}
		if da.Cmp(roundHalfUp(exp, 2)) < 0 {
			return []workforce.Finding{c.nfEmp(r, e, "", "emp.displacement_allowance", money(da), "≥ "+money(exp)+" (50% of "+money(rate)+")", "Displacement allowance below 50% of monthly wages (current rate used; wages at recruitment not supplied).")}, true
		}
		return nil, true
	})
	migRule("ruleMIG003", func(c *vctx, r *Rule, e *workforce.Employee) ([]workforce.Finding, bool) {
		if !isDate(e.DisplacementPaidDate) || !isDate(e.DisplacementDate) || e.RecruitmentDate > "2025-11-20" {
			return nil, false
		}
		if e.DisplacementPaidDate > e.DisplacementDate {
			return []workforce.Finding{c.nfEmp(r, e, "", "emp.displacement_paid_date", e.DisplacementPaidDate, "≤ "+e.DisplacementDate, "Displacement allowance paid after displacement (due at recruitment).")}, true
		}
		return nil, true
	})
	migRule("ruleMIG004", func(c *vctx, r *Rule, e *workforce.Employee) ([]workforce.Finding, bool) {
		a, ok1 := ruleDec(e.JourneyAllowance)
		o, ok2 := ruleDec(e.JourneyOutwardFare)
		if !ok2 {
			return nil, false
		}
		if !ok1 {
			return []workforce.Finding{c.nfEmp(r, e, "", "emp.journey_allowance", "(blank)", "≥ "+money(o), "Journey allowance not recorded although the fare is.")}, true
		}
		if a.Cmp(o) < 0 {
			return []workforce.Finding{c.nfEmp(r, e, "", "emp.journey_allowance", money(a), "≥ "+money(o), "Journey allowance below the outward fare.")}, true
		}
		return nil, true
	})
	migRule("ruleMIG005", func(c *vctx, r *Rule, e *workforce.Employee) ([]workforce.Finding, bool) {
		var fs []workforce.Finding
		for _, fv := range [][2]string{{"emp.home_state", e.HomeState}, {"emp.home_district", e.HomeDistrict}, {"emp.recruitment_date", e.RecruitmentDate}} {
			if strings.TrimSpace(fv[1]) == "" {
				fs = append(fs, c.nfEmp(r, e, "", fv[0], "(blank)", "value", fv[0]+" missing for an inter-State migrant workman."))
			}
		}
		return fs, true
	})

	// ---------- register completeness ----------
	recFields := func(id string, applies func(p *prepared) bool, fields func(p *prepared) [][2]string) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				if applies != nil && !applies(p) {
					return nil, false
				}
				var fs []workforce.Finding
				for _, fv := range fields(p) {
					if strings.TrimSpace(fv[1]) == "" {
						fs = append(fs, c.nf(r, p, "", fv[0], "(blank)", "value", fv[0]+" is required by the register but not supplied."))
					}
				}
				return fs, true
			})
		})
	}
	recFields("ruleREG002", nil, func(p *prepared) [][2]string {
		return [][2]string{{"rate_of_wages", p.r.RateOfWages}, {"rate_basis", p.r.RateBasis}, {"days_worked", p.r.DaysWorked}}
	})
	reg("ruleREG004", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.InOut) == 0 {
				return nil, false
			}
			var miss []string
			for d, a := range p.r.Attendance {
				if strings.ToUpper(strings.TrimSpace(a)) == "P" && (d >= len(p.r.InOut) || strings.TrimSpace(p.r.InOut[d]) == "") {
					miss = append(miss, fmt.Sprint(d+1))
				}
			}
			if len(miss) > 0 {
				return []workforce.Finding{c.nf(r, p, "", "att.in", "days "+strings.Join(miss, ","), "time in/out", "Present days without a time in/out.")}, true
			}
			return nil, true
		})
	})
	recFields("ruleREG005", func(p *prepared) bool { h := p.v("ot_hours"); return h != nil && h.Sign() > 0 }, func(p *prepared) [][2]string {
		return [][2]string{{"ot_dates", p.r.OTDates}, {"ot_extent", p.r.OTExtent}, {"ot_rate", p.r.OTRate}, {"ot_payment_date", p.r.OTPaymentDate}}
	})
	evFields := func(id, kind string, fields func(e workforce.Event) [][2]string) {
		reg(id, func(c *vctx, r *Rule) {
			c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
				evs := map[string][]workforce.Event{"fines": p.r.Fines, "damages": p.r.Damages, "advances": p.r.Advances}[kind]
				if len(evs) == 0 {
					return nil, false
				}
				var fs []workforce.Finding
				for _, e := range evs {
					for _, fv := range fields(e) {
						if strings.TrimSpace(fv[1]) == "" {
							fs = append(fs, c.nf(r, p, "", "event."+kind+"."+fv[0], "(blank)", "value", fv[0]+" is required by the register of "+kind+"."))
						}
					}
				}
				return fs, true
			})
		})
	}
	evFields("ruleREG006", "fines", func(e workforce.Event) [][2]string {
		return [][2]string{{"particulars", e.Particulars}, {"showed_cause", e.ShowedCause}, {"heard_by", e.HeardBy}, {"realised_on", e.RealisedOn}}
	})
	evFields("ruleREG007", "damages", func(e workforce.Event) [][2]string {
		return [][2]string{{"particulars", e.Particulars}, {"showed_cause", e.ShowedCause}, {"heard_by", e.HeardBy}, {"installment", e.Installment}}
	})
	evFields("ruleREG008", "advances", func(e workforce.Event) [][2]string {
		return [][2]string{{"particulars", e.Particulars}, {"installment", e.Installment}, {"first_recovery", e.FirstRecovery}}
	})
	reg("ruleREG009", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.Accidents) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for _, a := range p.r.Accidents {
				for _, fv := range [][2]string{{"acc.date", a.Date}, {"acc.time", a.Time}, {"acc.place", a.Place}, {"acc.cause", a.Cause}, {"acc.nature", a.Nature}, {"acc.notice_date", a.NoticeDate}} {
					if strings.TrimSpace(fv[1]) == "" {
						fs = append(fs, c.nf(r, p, "", fv[0], "(blank)", "value", fv[0]+" is required by the accident register."))
					}
				}
			}
			return fs, true
		})
	})
	recFields("ruleREG010", func(p *prepared) bool { return p.r.Maternity != nil }, func(p *prepared) [][2]string {
		m := p.r.Maternity
		return [][2]string{{"mat.notice_date", m.NoticeDate}, {"mat.nominee", m.Nominee}, {"mat.days_employed", m.DaysEmployed}}
	})
	recFields("ruleREG011", func(p *prepared) bool { return p.r.Bonus != nil }, func(p *prepared) [][2]string {
		b := p.r.Bonus
		f := [][2]string{{"bonus.accounting_year", b.AccountingYear}, {"bonus.eligible", b.Eligible}}
		if strings.EqualFold(b.Eligible, "Y") {
			f = append(f, [][2]string{{"bonus.percentage", b.Percentage}, {"bonus.amount", b.Amount}, {"bonus.payment_date", b.PaymentDate}}...)
		}
		return f
	})
	reg("ruleREG012", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			if !isDate(e.DOL) {
				return nil, false
			}
			if strings.TrimSpace(e.TerminationReason) == "" {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.termination_reason", "(blank)", "reason for leaving", "Reason for leaving not recorded.")}, true
			}
			return nil, true
		})
	})
	reg("ruleREG013", func(c *vctx, r *Rule) {
		for _, id := range ruleSortedKeys(c.locs) {
			l := c.locs[id]
			var fs []workforce.Finding
			ran := false
			if ruleHasType(l, "factory") {
				ran = true
				if strings.TrimSpace(l.Registrations["factory_licence"]) == "" {
					f := c.nf(r, nil, "", "loc.registrations.factory_licence", "(blank)", "factory licence", "Factory licence not recorded.")
					f.LocationID = id
					fs = append(fs, f)
				}
			}
			if ruleHasType(l, "shop", "commercial") {
				ran = true
				if strings.TrimSpace(l.Registrations["se"]) == "" {
					f := c.nf(r, nil, "", "loc.registrations.se", "(blank)", "S&E registration", "Shops and establishments registration not recorded.")
					f.LocationID = id
					fs = append(fs, f)
				}
			}
			if ran {
				c.eval(r, fs)
			}
		}
	})
	reg("ruleSTAT105", func(c *vctx, r *Rule) {
		for _, id := range ruleSortedKeys(c.locs) {
			l := c.locs[id]
			if !ruleInStateScope(r, l.State) || !ruleHasType(l, "shop", "commercial") {
				continue
			}
			var fs []workforce.Finding
			if strings.TrimSpace(l.Registrations["se"]) == "" {
				f := c.nf(r, nil, "", "loc.registrations.se", "(blank)", "MH S&E registration number", "S&E registration missing.")
				f.LocationID = id
				fs = append(fs, f)
			}
			c.eval(r, fs)
		}
	})
	reg("ruleREG014", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.dob", func(e *workforce.Employee) string { return e.DOB }, nil, "date of birth")
	})
	reg("ruleREGI097", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var miss []string
			if strings.TrimSpace(p.r.EmployeeCode) == "" {
				miss = append(miss, "employee_id")
			}
			if p.emp == nil || strings.TrimSpace(p.emp.Name) == "" {
				miss = append(miss, "employee_name")
			}
			if strings.TrimSpace(p.r.LocationID) == "" {
				miss = append(miss, "establishment_code")
			}
			if len(miss) > 0 {
				return []workforce.Finding{c.nf(r, p, "", strings.Join(miss, ","), "(blank)", "value", "Critical fields missing for register generation.")}, true
			}
			return nil, true
		})
	})
	reg("ruleREGI099", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if n := p.v("net_paid"); n == nil || n.Sign() <= 0 {
				return nil, false
			}
			if strings.TrimSpace(p.r.PaymentDate) == "" {
				return []workforce.Finding{c.nf(r, p, "", "payment_date", "(blank)", "date of payment", "Payment date missing.")}, true
			}
			return nil, true
		})
	})
	share := func(id, key string, missing func(e *workforce.Employee, ps []*prepared) (bool, bool), field, msg string) {
		reg(id, func(c *vctx, r *Rule) {
			mx, ok := c.ruleParamDec(r, key, "Central", "", latestParam)
			if !ok {
				return
			}
			by := c.ruleRecsBy()
			n, m := 0, 0
			for _, e := range c.ruleScopeEmps() {
				miss, applies := missing(e, by[e.Code])
				if !applies {
					continue
				}
				n++
				if miss {
					m++
				}
			}
			if n == 0 {
				return
			}
			var fs []workforce.Finding
			if pc := rulePct(big.NewRat(int64(m), 1), big.NewRat(int64(n), 1)); pc.Cmp(mx) > 0 {
				fs = append(fs, c.nf(r, nil, "", field, fmt.Sprintf("%d of %d (%s%%)", m, n, num(roundHalfUp(pc, 1))), "≤ "+num(mx)+"%", msg))
			}
			c.eval(r, fs)
		})
	}
	share("ruleDATA121", "completeness.address_missing_max_pct", func(e *workforce.Employee, _ []*prepared) (bool, bool) {
		return strings.TrimSpace(e.Address) == "", true
	}, "emp.address", "High missing address rate.")
	share("ruleDATA122", "completeness.nominee_missing_max_pct", func(e *workforce.Employee, _ []*prepared) (bool, bool) {
		return strings.TrimSpace(e.Nominee) == "", true
	}, "emp.nominee", "Low nominee coverage.")
	share("ruleDATA123", "completeness.attendance_missing_max_pct", func(e *workforce.Employee, ps []*prepared) (bool, bool) {
		for _, p := range ps {
			if !hasAttendance(p.r.Attendance) {
				return true, true
			}
		}
		return false, true
	}, "att.day", "Incomplete attendance.")
	share("ruleDATA125", "completeness.hours_missing_max_pct", func(e *workforce.Employee, ps []*prepared) (bool, bool) {
		for _, p := range ps {
			for _, s := range p.r.InOut {
				if strings.TrimSpace(s) != "" {
					return false, true
				}
			}
		}
		return true, true
	}, "att.in", "Working hours incomplete.")

	// ---------- reconciliation and returns readiness ----------
	active := func(c *vctx) map[string][]*workforce.Employee { // period → active employees at in-scope locations
		out := map[string][]*workforce.Employee{}
		for _, per := range c.periods {
			first, last, _, ok := periodBounds(per)
			if !ok {
				continue
			}
			for _, e := range c.ruleAllEmps() {
				if e.LocationID != "" && ruleActive(e, first, last) {
					out[per] = append(out[per], e)
				}
			}
		}
		return out
	}
	has := func(c *vctx) map[[2]string]*prepared {
		out := map[[2]string]*prepared{}
		for _, p := range c.recs {
			out[[2]string{p.r.EmployeeCode, p.r.Period}] = p
		}
		return out
	}
	reg("ruleDATA124", func(c *vctx, r *Rule) {
		act, h := active(c), has(c)
		for _, per := range c.periods {
			for _, e := range act[per] {
				var fs []workforce.Finding
				if h[[2]string{e.Code, per}] == nil {
					f := c.nfEmp(r, e, "", "month.employee_code", "(no record)", "a wage record for "+per, "Missing payroll records: active employee without earnings record.")
					f.Period = per
					fs = append(fs, f)
				}
				c.eval(r, fs)
			}
		}
	})
	countCmp := func(id string, counted func(p *prepared) bool, msg string) {
		reg(id, func(c *vctx, r *Rule) {
			act := active(c)
			for _, per := range c.periods {
				if len(act[per]) == 0 {
					continue
				}
				n := map[string]bool{}
				for _, p := range c.recs {
					if p.r.Period == per && counted(p) {
						n[p.r.EmployeeCode] = true
					}
				}
				m := 0
				for _, e := range act[per] {
					if n[e.Code] {
						m++
					}
				}
				var fs []workforce.Finding
				if m != len(act[per]) {
					f := c.nf(r, nil, "", "headcount", fmt.Sprintf("%d of %d active employees", m, len(act[per])), fmt.Sprint(len(act[per])), msg)
					f.Period = per
					fs = append(fs, f)
				}
				c.eval(r, fs)
			}
		})
	}
	countCmp("ruleXDOM131", func(p *prepared) bool { return true }, "Master-Payroll headcount mismatch.")
	countCmp("ruleXDOM132", func(p *prepared) bool { return hasAttendance(p.r.Attendance) }, "Master-Attendance mismatch.")
	reg("ruleXDOM133", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			dp := p.v("days_payable")
			if dp == nil || !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			// Paid days on the muster: P, WO and H; each paid leave mark (L or
			// the client's CL/EL/SL…, not LOP/LWP); half of each HD, plus its
			// other half when the Leave sheet names a paid leave type for it.
			att := mustDec(fmt.Sprint(ruleAttCount(p.r.Attendance, "P", "WO", "H")))
			att = add(att, quo(mustDec(fmt.Sprint(ruleAttCount(p.r.Attendance, "HD")+workforce.LeaveHalvesMarked(p.r, true))), mustDec("2")))
			if att.Cmp(dp) != 0 {
				return []workforce.Finding{c.nf(r, p, "", "days_payable", num(dp), num(att)+" (P+paid leave+WO+H+½HD, + ½ for an HD taken as paid leave)", "Payroll-Attendance days mismatch.")}, true
			}
			return nil, true
		})
	})
	reg("ruleRETN144", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			b := p.r.Bonus
			if b == nil || !strings.EqualFold(b.Eligible, "Y") {
				return nil, false
			}
			if strings.TrimSpace(b.PaymentDate) == "" {
				return []workforce.Finding{c.nf(r, p, "", "bonus.payment_date", "(blank)", "date paid", "Bonus payment date missing.")}, true
			}
			return nil, true
		})
	})
	reg("ruleRETN145", func(c *vctx, r *Rule) {
		cl := contractLocs(c)
		for _, lid := range ruleSortedKeys(cl) {
			l := c.locs[lid]
			if l == nil {
				continue
			}
			var miss []string
			for _, fv := range [][2]string{{"contractor", l.Contractor}, {"principal_employer", l.PrincipalEmployer}, {"clra_licence", l.Registrations["clra_licence"]}, {"nature_of_work", l.NatureOfWork}} {
				if strings.TrimSpace(fv[1]) == "" {
					miss = append(miss, fv[0])
				}
			}
			var fs []workforce.Finding
			if len(miss) > 0 {
				f := c.nf(r, nil, "", "loc."+strings.Join(miss, ",loc."), "(blank)", "CLRA return particulars", "CLRA return data gap.")
				f.LocationID = lid
				fs = append(fs, f)
			}
			c.eval(r, fs)
		}
	})
	reg("ruleRETN146", func(c *vctx, r *Rule) {
		for _, id := range ruleSortedKeys(c.locs) {
			l := c.locs[id]
			if !ruleHasType(l, "factory") {
				continue
			}
			var miss []string
			if strings.TrimSpace(l.Registrations["factory_licence"]) == "" {
				miss = append(miss, "factory_licence")
			}
			if l.Headcount == 0 {
				miss = append(miss, "headcount")
			}
			for _, p := range c.recs {
				if p.r.LocationID == id && strings.TrimSpace(p.r.DaysWorked) == "" {
					miss = append(miss, "days_worked")
					break
				}
			}
			var fs []workforce.Finding
			if len(miss) > 0 {
				f := c.nf(r, nil, "", strings.Join(miss, ","), "(blank)", "factory annual return particulars", "Factory return data gap.")
				f.LocationID = id
				fs = append(fs, f)
			}
			c.eval(r, fs)
		}
	})
	reg("ruleRETN148", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if len(p.r.Accidents) == 0 {
				return nil, false
			}
			var fs []workforce.Finding
			for _, a := range p.r.Accidents {
				if !isDate(a.Date) {
					continue
				}
				if !isDate(a.ReportDate) {
					fs = append(fs, c.nf(r, p, "", "acc.report_date", "(blank)", "within 24 hours of "+a.Date, "Accident report date not recorded."))
					continue
				}
				if d, _ := ruleDays(a.Date, a.ReportDate); d > 1 {
					fs = append(fs, c.nf(r, p, "", "acc.report_date", a.ReportDate, "≤ "+ruleAddDays(a.Date, 1), "Late accident reporting: more than 24 hours after the incident."))
				}
			}
			return fs, true
		})
	})
	reg("ruleRETN149", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || !isDate(p.emp.DOL) || p.emp.DOL < p.first || p.emp.DOL > p.last || !isDate(p.emp.DOJ) {
				return nil, false
			}
			y, _, _ := ruleServiceYears(p.emp.DOJ, p.emp.DOL)
			mn, ok := c.ruleParamDec(r, "gratuity.min_service_years", "Central", "", p.emp.DOL)
			if !ok || big.NewRat(int64(y), 1).Cmp(mn) < 0 {
				return nil, true // not a qualifying event
			}
			// Filing is optional input (Employees.gratuity_forms_filed and
			// gratuity_forms_filed_date). Without either column in the upload
			// the rule is not checked; with it, a qualifying leaver passes
			// when filed (Y, or a filed date), fails on N, and a blank is
			// not checked for that employee, never passed.
			if !c.ds.HasColumn("Employees.gratuity_forms_filed") && !c.ds.HasColumn("Employees.gratuity_forms_filed_date") {
				c.unchk(r, "gratuity Forms F/G/H filing is not captured: qualifying leaver "+p.emp.Code+" cannot be checked")
				return nil, false
			}
			switch filed := strings.ToUpper(strings.TrimSpace(p.emp.GratuityFormsFiled)); {
			case filed == "Y":
				return nil, true
			case filed == "N":
				obs := "N"
				if isDate(p.emp.GratuityFormsFiledDate) {
					obs += " (filed date " + p.emp.GratuityFormsFiledDate + ")"
				}
				return []workforce.Finding{c.nf(r, p, "", "emp.gratuity_forms_filed", obs, "Y, gratuity forms filed", "Gratuity forms not filed for a qualifying leaver.")}, true
			case isDate(p.emp.GratuityFormsFiledDate):
				return nil, true
			}
			c.unchk(r, "gratuity forms filing is not recorded for a qualifying leaver (blank gratuity_forms_filed and gratuity_forms_filed_date)")
			return nil, false
		})
	})
	reg("ruleRETN150", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil {
				return nil, false
			}
			var miss []string
			if p.emp.Gender == "" {
				miss = append(miss, "gender")
			}
			if p.emp.Designation == "" {
				miss = append(miss, "designation")
			}
			if p.r.RateOfWages == "" {
				miss = append(miss, "rate_of_wages")
			}
			if len(miss) > 0 {
				return []workforce.Finding{c.nf(r, p, "", strings.Join(miss, ","), "(blank)", "gender-wise wage data", "ER return data incomplete.")}, true
			}
			return nil, true
		})
	})
	reg("ruleRECON001", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["pf"]
			if !ok || v.Sign() == 0 {
				return nil, false
			}
			dp := p.v("days_payable")
			if dp == nil {
				return []workforce.Finding{c.nf(r, p, "", "days_payable", "(blank)", "days payable for NCP days", "ECR NCP days cannot be derived.")}, true
			}
			ncp := sub(big.NewRat(int64(p.dim), 1), dp)
			if ncp.Sign() < 0 {
				return []workforce.Finding{c.nf(r, p, "", "days_payable", num(dp), fmt.Sprintf("≤ %d", p.dim), "ECR NCP days would be negative.")}, true
			}
			return nil, true
		})
	})
	reg("ruleRECON002", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || strings.TrimSpace(p.emp.ESINo) == "" {
				return nil, false
			}
			dp := p.v("days_payable")
			switch {
			case dp == nil:
				return []workforce.Finding{c.nf(r, p, "", "days_payable", "(blank)", "days paid", "ESI monthly contribution needs days paid.")}, true
			case dp.Sign() == 0 && strings.TrimSpace(p.r.Remarks) == "":
				return []workforce.Finding{c.nf(r, p, "", "remarks", "(blank)", "reason for zero days", "Zero-day ESI contributor without a reason.")}, true
			}
			return nil, true
		})
	})
	reg("ruleRECON003", func(c *vctx, r *Rule) {
		hc := c.ruleHeadcount()
		for _, lp := range c.ruleLocPeriods() {
			l := c.locs[lp[0]]
			if l == nil || l.Headcount == 0 {
				continue
			}
			var fs []workforce.Finding
			if hc[lp] != l.Headcount {
				fs = append(fs, c.ruleLocFinding(r, lp[0], lp[1], "", "loc.headcount", fmt.Sprint(l.Headcount), fmt.Sprint(hc[lp]), "Declared headcount differs from the employees in the wage register."))
			}
			c.eval(r, fs)
		}
	})
	reg("ruleRECON005", func(c *vctx, r *Rule) {
		for _, lp := range c.ruleLocPeriods() {
			// Employee PF rate in force on the last day of this wage period (rateDate).
			rateOn := latestParam
			if _, last, _, ok := periodBounds(lp[1]); ok {
				rateOn = last
			}
			rate, _ := c.e.reg.Lookup("epf.employee_rate", "Central", "", rateOn)
			tot, exp := zero(), zero()
			n := 0
			skip := false
			for _, p := range c.recs {
				if p.r.LocationID != lp[0] || p.r.Period != lp[1] {
					continue
				}
				pf, ok := p.ded["pf"]
				if !ok || pf.Sign() == 0 {
					continue
				}
				w, ok := c.pfWages(p)
				cp, ok2 := c.e.reg.Lookup("epf.wage_ceiling", "Central", "", p.last)
				if !ok || !ok2 {
					skip = true
					break
				}
				n++
				tot = add(tot, pf)
				exp = add(exp, applyRounding(percentOf(minRat(w, mustDec(cp.Value)), mustDec(rate.Value)), rate.Rounding))
			}
			if n == 0 || skip {
				continue
			}
			var fs []workforce.Finding
			if tot.Cmp(exp) != 0 {
				fs = append(fs, c.ruleLocFinding(r, lp[0], lp[1], "", "deduct.pf (total)", money(tot), money(exp), "PF register total ≠ ECR employee-share total (Σ 12% of each member's capped base)."))
			}
			c.eval(r, fs)
		}
	})
	reg("ruleRECON006", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			v, ok := p.ded["pt"]
			if !ok || v.Sign() == 0 || p.loc == nil {
				return nil, false
			}
			if strings.TrimSpace(p.loc.Registrations["pt"]) == "" {
				return []workforce.Finding{c.nf(r, p, "", "loc.registrations.pt", "(blank)", "PT registration", "PT deducted at a location with no PT registration.")}, true
			}
			return nil, true
		})
	})

	// ---------- anomalies and risk ----------
	pairs := func(c *vctx, fn func(a, b *prepared) ([]workforce.Finding, bool), r *Rule) {
		idx := map[string]int{}
		for i, p := range c.periods {
			idx[p] = i
		}
		by := c.ruleRecsBy()
		for _, code := range ruleSortedKeys(by) {
			ps := by[code]
			for i := 1; i < len(ps); i++ {
				if idx[ps[i].r.Period] != idx[ps[i-1].r.Period]+1 {
					continue
				}
				if fs, ok := fn(ps[i-1], ps[i]); ok {
					c.eval(r, fs)
				}
			}
		}
	}
	reg("ruleANOM001", func(c *vctx, r *Rule) {
		th, ok := c.ruleParamDec(r, "anomaly.gross_change_pct", "Central", "", latestParam)
		if !ok {
			return
		}
		pairs(c, func(a, b *prepared) ([]workforce.Finding, bool) {
			ga, gb, ra, rb := a.v("gross"), b.v("gross"), a.v("rate_of_wages"), b.v("rate_of_wages")
			if ga == nil || gb == nil || ga.Sign() <= 0 || ra == nil || rb == nil || ra.Cmp(rb) != 0 {
				return nil, false
			}
			ch := rulePct(absRat(sub(gb, ga)), ga)
			if ch.Cmp(th) > 0 {
				return []workforce.Finding{c.nf(r, b, "", "gross", money(gb), fmt.Sprintf("within %s%% of %s (%s)", num(th), money(ga), a.r.Period), fmt.Sprintf("Gross changed %s%% from the previous period with no rate change.", num(roundHalfUp(ch, 1))))}, true
			}
			return nil, true
		}, r)
	})
	reg("ruleANOM002", func(c *vctx, r *Rule) {
		th, ok := c.ruleParamDec(r, "anomaly.headcount_drop_pct", "Central", "", latestParam)
		if !ok {
			return
		}
		hc := c.ruleHeadcount()
		for _, lid := range ruleSortedKeys(c.locs) {
			for i := 1; i < len(c.periods); i++ {
				a, b := hc[[2]string{lid, c.periods[i-1]}], hc[[2]string{lid, c.periods[i]}]
				if a == 0 {
					continue
				}
				var fs []workforce.Finding
				if drop := rulePct(big.NewRat(int64(a-b), 1), big.NewRat(int64(a), 1)); drop.Cmp(th) > 0 {
					fs = append(fs, c.ruleLocFinding(r, lid, c.periods[i], "", "headcount", fmt.Sprint(b), fmt.Sprintf("within %s%% of %d (%s)", num(th), a, c.periods[i-1]), "Headcount dropped sharply from the previous period."))
				}
				c.eval(r, fs)
			}
		}
	})
	reg("ruleANOM003", func(c *vctx, r *Rule) {
		if len(c.periods) < 3 {
			return
		}
		h := has(c)
		for _, e := range c.ruleScopeEmps() {
			for i := 1; i+1 < len(c.periods); i++ {
				if h[[2]string{e.Code, c.periods[i-1]}] == nil || h[[2]string{e.Code, c.periods[i+1]}] == nil {
					continue
				}
				var fs []workforce.Finding
				if h[[2]string{e.Code, c.periods[i]}] == nil && e.DOL == "" {
					f := c.nfEmp(r, e, "", "month.period", "(missing)", c.periods[i], "Employee missing from a period between two present periods, with no date of leaving.")
					f.Period = c.periods[i]
					fs = append(fs, f)
				}
				c.eval(r, fs)
			}
		}
	})
	reg("ruleANOM004", func(c *vctx, r *Rule) {
		pairs(c, func(a, b *prepared) ([]workforce.Finding, bool) {
			ra, rb := a.v("rate_of_wages"), b.v("rate_of_wages")
			if ra == nil || rb == nil || a.r.RateBasis != b.r.RateBasis {
				return nil, false
			}
			if rb.Cmp(ra) < 0 {
				return []workforce.Finding{c.nf(r, b, "", "rate_of_wages", money(rb), "≥ "+money(ra)+" ("+a.r.Period+")", "Rate of wages reduced from the previous period.")}, true
			}
			return nil, true
		}, r)
	})
	reg("ruleANOM005", func(c *vctx, r *Rule) {
		pairs(c, func(a, b *prepared) ([]workforce.Finding, bool) {
			pa, ok := a.ded["pf"]
			if !ok || pa.Sign() == 0 {
				return nil, false
			}
			if b.emp != nil && isDate(b.emp.DOL) && b.emp.DOL <= b.last {
				return nil, false
			}
			pb, okb := b.ded["pf"]
			if !okb || pb.Sign() == 0 {
				return []workforce.Finding{c.nf(r, b, "", "deduct.pf", ruleMoneyOrBlank(pb, okb), "PF continues", "PF stopped without an exit.")}, true
			}
			return nil, true
		}, r)
	})
	reg("ruleANOM006", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			n, dw := p.v("net_paid"), p.v("days_worked")
			if n == nil || dw == nil || dw.Sign() == 0 {
				return nil, false
			}
			if n.Sign() <= 0 {
				return []workforce.Finding{c.nf(r, p, "", "net_paid", money(n), "> 0", "Nil net pay while working.")}, true
			}
			return nil, true
		})
	})
	reg("ruleRISK100", func(c *vctx, r *Rule) {
		low, ok1 := c.ruleParamDec(r, "risk.low_basic_pct", "Central", "", latestParam)
		sh, ok2 := c.ruleParamDec(r, "risk.pattern_share", "Central", "", latestParam)
		if !ok1 || !ok2 {
			return
		}
		for _, lp := range c.ruleLocPeriods() {
			n := 0
			cnt := map[string]int{}
			for _, p := range c.recs {
				if p.r.LocationID != lp[0] || p.r.Period != lp[1] {
					continue
				}
				b, ok := p.earn["basic"]
				g := p.v("gross")
				if !ok || g == nil || g.Sign() <= 0 {
					continue
				}
				n++
				if rulePct(b, g).Cmp(low) < 0 {
					cnt[money(b)]++
				}
			}
			if n < 2 {
				continue
			}
			best, amt := 0, ""
			for _, k := range ruleSortedKeys(cnt) {
				if cnt[k] > best {
					best, amt = cnt[k], k
				}
			}
			var fs []workforce.Finding
			if best > 1 && rulePct(big.NewRat(int64(best), 1), big.NewRat(int64(n), 1)).Cmp(sh) > 0 {
				fs = append(fs, c.ruleLocFinding(r, lp[0], lp[1], "", "earn.basic", fmt.Sprintf("%d of %d at basic %s (< %s%% of gross)", best, n, amt, num(low)), "basic reflecting the wage", "Possible PF avoidance pattern."))
			}
			c.eval(r, fs)
		}
	})
	reg("ruleRISK101", func(c *vctx, r *Rule) {
		band, ok1 := c.ruleParamDec(r, "risk.esi_band_pct", "Central", "", latestParam)
		sh, ok2 := c.ruleParamDec(r, "risk.pattern_share", "Central", "", latestParam)
		if !ok1 || !ok2 {
			return
		}
		for _, lp := range c.ruleLocPeriods() {
			_, first, _, _ := periodBounds(lp[1])
			ceil, ok := c.e.reg.Lookup("esi.wage_ceiling", "Central", "", first)
			if !ok {
				continue
			}
			cv := mustDec(ceil.Value)
			lo := sub(cv, percentOf(cv, band))
			n, m := 0, 0
			for _, p := range c.recs {
				if p.r.LocationID != lp[0] || p.r.Period != lp[1] || p.v("gross") == nil {
					continue
				}
				n++
				if g := p.v("gross"); g.Cmp(lo) >= 0 && g.Cmp(cv) <= 0 {
					m++
				}
			}
			if n < 2 {
				continue
			}
			var fs []workforce.Finding
			if m > 1 && rulePct(big.NewRat(int64(m), 1), big.NewRat(int64(n), 1)).Cmp(sh) > 0 {
				fs = append(fs, c.ruleLocFinding(r, lp[0], lp[1], "", "gross", fmt.Sprintf("%d of %d between %s and %s", m, n, money(lo), money(cv)), "no clustering below the ceiling", "ESI ceiling gaming risk."))
			}
			c.eval(r, fs)
		}
	})
	reg("ruleRISK102", func(c *vctx, r *Rule) {
		pairs(c, func(a, b *prepared) ([]workforce.Finding, bool) {
			da, db, na, nb := a.v("days_payable"), b.v("days_payable"), a.v("net_paid"), b.v("net_paid")
			if da == nil || db == nil || na == nil || nb == nil || da.Cmp(db) == 0 {
				return nil, false
			}
			if na.Cmp(nb) == 0 {
				return []workforce.Finding{c.nf(r, b, "", "net_paid", money(nb), "varies with paid days", "Fixed salary for variable attendance.")}, true
			}
			return nil, true
		}, r)
	})

	// ---------- equal remuneration ----------
	gap := func(id string, key func(p *prepared) string) {
		reg(id, func(c *vctx, r *Rule) {
			if _, ok := c.e.reg.Lookup("equal_pay.gap_threshold", "Central", "", latestParam); !ok {
				return // parameter not loaded at all
			}
			type grp struct {
				sum map[string]*big.Rat
				n   map[string]int
				any *prepared
			}
			groups := map[string]*grp{}
			for _, p := range c.recs {
				rate := p.v("rate_of_wages")
				if p.emp == nil || rate == nil || (p.emp.Gender != "M" && p.emp.Gender != "F") {
					continue
				}
				k := key(p)
				if k == "" {
					continue
				}
				gr := groups[k]
				if gr == nil {
					gr = &grp{sum: map[string]*big.Rat{}, n: map[string]int{}, any: p}
					groups[k] = gr
				}
				if gr.sum[p.emp.Gender] == nil {
					gr.sum[p.emp.Gender] = zero()
				}
				gr.sum[p.emp.Gender] = add(gr.sum[p.emp.Gender], rate)
				gr.n[p.emp.Gender]++
			}
			keys := ruleSortedKeys(groups)
			sort.Strings(keys)
			for _, k := range keys {
				gr := groups[k]
				if gr.n["M"] == 0 || gr.n["F"] == 0 {
					continue
				}
				// Groups are per wage period (both keys start with the period).
				g, ok := c.e.reg.Lookup("equal_pay.gap_threshold", "Central", "", rateDate(gr.any))
				if !ok {
					continue
				}
				c.useP(r, g)
				am := quo(gr.sum["M"], big.NewRat(int64(gr.n["M"]), 1))
				af := quo(gr.sum["F"], big.NewRat(int64(gr.n["F"]), 1))
				hi, lo := am, af
				if af.Cmp(am) > 0 {
					hi, lo = af, am
				}
				var fs []workforce.Finding
				if hi.Sign() > 0 {
					if pct := rulePct(sub(hi, lo), hi); pct.Cmp(mustDec(g.Value)) > 0 {
						f := c.nf(r, gr.any, "", "rate_of_wages", fmt.Sprintf("men avg %s, women avg %s; gap %s%%", money(am), money(af), num(roundHalfUp(pct, 2))), "gap ≤ "+g.Value+"% or documented reason", r.Title+".")
						f.Employee = ""
						fs = append(fs, f)
					}
				}
				c.eval(r, fs)
			}
		})
	}
	gap("ruleEQ002", func(p *prepared) string {
		if p.emp.SkillCategory == "" {
			return ""
		}
		return strings.Join([]string{p.r.Period, p.r.LocationID, p.emp.SkillCategory, p.r.RateBasis}, "|")
	})
	gap("ruleEQ003", func(p *prepared) string {
		if p.loc == nil || p.emp.Designation == "" {
			return ""
		}
		return strings.Join([]string{p.r.Period, p.loc.State, strings.ToLower(p.emp.Designation), p.r.RateBasis}, "|")
	})
}
