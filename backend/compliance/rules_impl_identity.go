// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Identity, master data, data quality, dates and child labour rules.

// ruleEachRec evaluates fn on every record in rule r's effective interval.
// fn returns (findings, applies); records it does not apply to are skipped.
func (c *vctx) ruleEachRec(r *Rule, fn func(p *prepared) ([]workforce.Finding, bool)) {
	for _, p := range c.recsFor(r) {
		if fs, ok := fn(p); ok {
			c.eval(r, fs)
		}
	}
}

// ruleEachEmp evaluates fn once per employee with a record in scope.
func (c *vctx) ruleEachEmp(r *Rule, fn func(e *workforce.Employee) ([]workforce.Finding, bool)) {
	for _, e := range c.ruleScopeEmps() {
		if fs, ok := fn(e); ok {
			c.eval(r, fs)
		}
	}
}

// rulePresence: one evaluation per employee; a finding when value is blank (or invalid).
func (c *vctx) rulePresence(r *Rule, field string, get func(e *workforce.Employee) string, valid func(string) bool, expected string) {
	c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
		v := strings.TrimSpace(get(e))
		switch {
		case v == "":
			return []workforce.Finding{c.nfEmp(r, e, "", field, "(blank)", expected, r.Title+".")}, true
		case valid != nil && !valid(v):
			return []workforce.Finding{c.nfEmp(r, e, "", field, v, expected, r.Title+": invalid format.")}, true
		}
		return nil, true
	})
}

// ruleDuplicates: one evaluation per distinct value; a finding when two employee codes share it.
func (c *vctx) ruleDuplicates(r *Rule, field string, key func(e *workforce.Employee) string, describe string) {
	groups := map[string][]string{}
	for _, e := range c.ruleAllEmps() {
		k := key(e)
		if k == "" {
			continue
		}
		if !ruleContains(groups[k], e.Code) {
			groups[k] = append(groups[k], e.Code)
		}
	}
	for _, k := range ruleSortedKeys(groups) {
		codes := groups[k]
		var fs []workforce.Finding
		if len(codes) > 1 {
			sort.Strings(codes)
			f := c.nf(r, nil, "", field, strings.Join(codes, ", "), "one employee per "+describe, fmt.Sprintf("%s: the same %s is recorded for %s.", r.Title, describe, strings.Join(codes, ", ")))
			f.Employee = codes[0]
			fs = append(fs, f)
		}
		c.eval(r, fs)
	}
}

func ruleContains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

var (
	rulePANRe       = regexp.MustCompile(`^[A-Z]{5}[0-9]{4}[A-Z]$`)
	ruleUANRe       = regexp.MustCompile(`^[0-9]{12}$`)
	ruleESIRe       = regexp.MustCompile(`^[0-9]{10}$`)
	ruleIFSCRe      = regexp.MustCompile(`^[A-Z]{4}0[A-Z0-9]{6}$`)
	ruleMobileRe    = regexp.MustCompile(`^[6-9][0-9]{9}$`)
	ruleDigitRe     = regexp.MustCompile(`[0-9]`)
	ruleLetterRe    = regexp.MustCompile(`\pL`)
	ruleAadhaarFull = regexp.MustCompile(`^[0-9]{4}\s?[0-9]{4}\s?[0-9]{4}$`)
)

var ruleStates = map[string]bool{}

func init() {
	for _, s := range []string{"Andhra Pradesh", "Arunachal Pradesh", "Assam", "Bihar", "Chhattisgarh", "Goa", "Gujarat", "Haryana", "Himachal Pradesh",
		"Jharkhand", "Karnataka", "Kerala", "Madhya Pradesh", "Maharashtra", "Manipur", "Meghalaya", "Mizoram", "Nagaland", "Odisha", "Punjab",
		"Rajasthan", "Sikkim", "Tamil Nadu", "Telangana", "Tripura", "Uttar Pradesh", "Uttarakhand", "West Bengal", "Andaman and Nicobar Islands",
		"Andaman & Nicobar Islands", "Chandigarh", "Dadra and Nagar Haveli and Daman and Diu", "Delhi", "New Delhi", "Jammu and Kashmir", "Ladakh",
		"Lakshadweep", "Puducherry"} {
		ruleStates[ruleStateKey(s)] = true
	}
	reg := func(name string, f ruleFunc) { ruleRegister(name, f) }

	reg("ruleINTE002", func(c *vctx, r *Rule) {
		// A name that is the employee code is not a name: datasets saved
		// before the store kept a blank name printed the code in its place.
		c.rulePresence(r, "emp.name", func(e *workforce.Employee) string {
			if strings.EqualFold(strings.TrimSpace(e.Name), strings.TrimSpace(e.Code)) {
				return ""
			}
			return e.Name
		}, func(v string) bool {
			l := strings.ToLower(v)
			return ruleLetterRe.MatchString(v) && l != "na" && l != "n/a" && l != "test" && l != "xxx" && l != "-" && ruleCleanID(v)
		}, "employee name")
	})
	reg("ruleINTE003", func(c *vctx, r *Rule) {
		// records without a location never reach the scope: read them from the dataset
		inScope := map[string]bool{}
		for _, p := range c.periods {
			inScope[p] = true
		}
		for i := range c.ds.Months {
			m := &c.ds.Months[i]
			if inScope[m.Period] && strings.TrimSpace(m.LocationID) == "" {
				f := c.nf(r, nil, "", "month.location_id", "(blank)", "establishment code", "Location/site code missing.")
				f.Employee, f.Period, f.Source = m.EmployeeCode, m.Period, m.Source
				c.eval(r, []workforce.Finding{f})
			}
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			switch {
			case strings.TrimSpace(p.r.LocationID) == "":
				return []workforce.Finding{c.nf(r, p, "", "month.location_id", "(blank)", "establishment code", "Location/site code missing.")}, true
			case len(c.locs) > 0 && c.locs[p.r.LocationID] == nil:
				return []workforce.Finding{c.nf(r, p, "", "month.location_id", p.r.LocationID, "a location of this organisation", "Location/site code is not one of the locations supplied.")}, true
			}
			return nil, true
		})
	})
	reg("ruleINTE004", func(c *vctx, r *Rule) {
		ids := ruleSortedKeys(c.locs)
		if len(ids) == 0 {
			c.unchk(r, "no locations supplied")
			return
		}
		for _, id := range ids {
			l := c.locs[id]
			var fs []workforce.Finding
			switch {
			case strings.TrimSpace(l.State) == "":
				f := c.nf(r, nil, "", "loc.state", "(blank)", "state or union territory", "Work state missing for location "+l.Name+".")
				f.LocationID = id
				fs = append(fs, f)
			case !ruleStates[ruleStateKey(l.State)]:
				f := c.nf(r, nil, "", "loc.state", l.State, "a state or union territory", "Work state is not a recognised state or union territory.")
				f.LocationID = id
				fs = append(fs, f)
			}
			c.eval(r, fs)
		}
	})
	reg("ruleINTE005", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.doj", func(e *workforce.Employee) string { return e.DOJ }, isDate, "YYYY-MM-DD")
	})
	reg("ruleINTE006", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.gender", func(e *workforce.Employee) string { return e.Gender }, func(v string) bool { return v == "M" || v == "F" || v == "T" || v == "O" }, "M, F or T (O)")
	})
	reg("ruleINTE007", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.father_or_spouse", func(e *workforce.Employee) string { return e.FatherOrSpouse }, nil, "father's or spouse's name")
	})
	reg("ruleINTE008", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.designation", func(e *workforce.Employee) string { return e.Designation }, nil, "designation")
	})
	reg("ruleINTE009", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.department", func(e *workforce.Employee) string { return e.Department }, nil, "department")
	})
	reg("ruleINTE010", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.pan", func(e *workforce.Employee) string { return e.PAN }, rulePANRe.MatchString, "AAAAA9999A")
	})
	reg("ruleINTE011", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.uan", func(e *workforce.Employee) string { return e.UAN }, ruleUANRe.MatchString, "12-digit UAN")
	})
	reg("ruleINTE012", func(c *vctx, r *Rule) {
		recs := c.ruleRecsBy()
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			applicable := false
			for _, p := range recs[e.Code] {
				if v, ok := p.ded["esi"]; ok && v.Sign() > 0 {
					applicable = true
				}
				// ESI wage ceiling in force on the first day of this record's wage period.
				ceilP, haveCeil := c.e.reg.Lookup("esi.wage_ceiling", "Central", "", rateDate(p))
				if g := p.v("gross"); g != nil && haveCeil && g.Cmp(mustDec(ceilP.Value)) <= 0 && p.loc != nil && p.loc.Registrations["esi_code"] != "" {
					applicable = true
				}
			}
			if !applicable {
				return nil, false
			}
			if strings.TrimSpace(e.ESINo) == "" {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.esi_no", "(blank)", "ESIC IP number", "ESIC IP number missing for an ESI-covered employee.")}, true
			}
			return nil, true
		})
	})
	reg("ruleINTE013", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.bank_account_masked", func(e *workforce.Employee) string { return e.BankAccountMasked }, nil, "bank account number (masked)")
	})
	reg("ruleINTE014", func(c *vctx, r *Rule) {
		c.rulePresence(r, "emp.mobile", func(e *workforce.Employee) string { return e.Mobile }, func(v string) bool {
			d := regexp.MustCompile(`\D`).ReplaceAllString(v, "")
			if len(d) == 12 && strings.HasPrefix(d, "91") {
				d = d[2:]
			}
			return ruleMobileRe.MatchString(d) && !strings.ContainsAny(strings.ToLower(v), "abcdefghijklmnopqrstuvwxyz")
		}, "10-digit mobile starting 6–9")
	})
	reg("ruleINTE015", func(c *vctx, r *Rule) {
		c.ruleDuplicates(r, "emp.pan", func(e *workforce.Employee) string { return strings.ToUpper(strings.TrimSpace(e.PAN)) }, "PAN")
	})
	reg("ruleINTE016", func(c *vctx, r *Rule) {
		c.ruleDuplicates(r, "emp.uan", func(e *workforce.Employee) string { return strings.TrimSpace(e.UAN) }, "UAN")
	})
	reg("ruleINTE017", func(c *vctx, r *Rule) {
		c.ruleDuplicates(r, "emp.esi_no", func(e *workforce.Employee) string { return strings.TrimSpace(e.ESINo) }, "ESIC IP number")
	})
	reg("ruleINTE018", func(c *vctx, r *Rule) {
		c.ruleDuplicates(r, "emp.bank_account_masked", func(e *workforce.Employee) string {
			a := strings.ReplaceAll(strings.TrimSpace(e.BankAccountMasked), " ", "")
			if a == "" {
				return ""
			}
			return a + "|" + strings.ToUpper(strings.TrimSpace(e.BankIFSC))
		}, "bank account")
	})
	reg("ruleID002", func(c *vctx, r *Rule) {
		n := map[string]int{}
		for i := range c.ds.Employees {
			if code := c.ds.Employees[i].Code; code != "" {
				n[code]++
			}
		}
		for _, code := range ruleSortedKeys(n) {
			var fs []workforce.Finding
			if n[code] > 1 {
				f := c.nf(r, nil, "", "emp.code", fmt.Sprintf("%s × %d", code, n[code]), "unique employee code", fmt.Sprintf("Employee code %s appears %d times in the employee master.", code, n[code]))
				f.Employee = code
				fs = append(fs, f)
			}
			c.eval(r, fs)
		}
	})
	reg("ruleID006", func(c *vctx, r *Rule) {
		groups := map[string][]*workforce.Employee{}
		for _, e := range c.ruleAllEmps() {
			if a := strings.ReplaceAll(e.AadhaarMasked, " ", ""); a != "" {
				groups[a] = append(groups[a], e)
			}
		}
		for _, k := range ruleSortedKeys(groups) {
			es := groups[k]
			var fs []workforce.Finding
			for i := 1; i < len(es); i++ {
				if es[i].Code != es[0].Code && (!strings.EqualFold(es[i].Name, es[0].Name) || es[i].DOB != es[0].DOB) {
					f := c.nf(r, nil, "", "emp.aadhaar_masked", es[0].Code+", "+es[i].Code, "different masked Aadhaar for different people", "Two different people share the same masked Aadhaar: possible duplicate or wrong identity.")
					f.Employee = es[0].Code
					fs = append(fs, f)
				}
			}
			c.eval(r, fs)
		}
	})
	reg("ruleID008", func(c *vctx, r *Rule) {
		groups := map[string][]string{}
		byName := map[string][]string{}
		for _, e := range c.ruleAllEmps() {
			name := strings.TrimSpace(e.Name)
			if name == "" {
				continue
			}
			nk := strings.ToLower(name)
			if !ruleContains(byName[nk], e.Code) {
				byName[nk] = append(byName[nk], e.Code)
			}
			if e.DOB == "" || e.FatherOrSpouse == "" {
				continue
			}
			k := strings.ToLower(strings.Join([]string{name, e.DOB, strings.TrimSpace(e.FatherOrSpouse)}, "|"))
			if !ruleContains(groups[k], e.Code) {
				groups[k] = append(groups[k], e.Code)
			}
		}
		var fs []workforce.Finding
		for _, k := range ruleSortedKeys(groups) {
			if len(groups[k]) > 1 {
				f := c.nf(r, nil, "", "emp.code", strings.Join(groups[k], ", "), "one code per person", "Same name, date of birth and father/spouse name under two employee codes.")
				f.Employee = groups[k][0]
				fs = append(fs, f)
			}
		}
		for _, k := range ruleSortedKeys(byName) {
			if len(byName[k]) < 2 {
				continue
			}
			f := c.nf(r, nil, "", "emp.name", strings.Join(byName[k], ", "), "one person per code, or confirm they are different people", "Same name under two employee codes. Confirm they are different people.")
			f.Employee = byName[k][0]
			fs = append(fs, f)
		}
		c.eval(r, fs)
	})
	reg("ruleID011", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if p.emp == nil || p.emp.LocationID == "" {
				return nil, false
			}
			if p.emp.LocationID != p.r.LocationID {
				return []workforce.Finding{c.nf(r, p, "", "emp.location_id", p.emp.LocationID, p.r.LocationID, "Month record is at a different location from the employee master.")}, true
			}
			return nil, true
		})
	})
	reg("ruleID013", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			if e.FatherOrSpouse == "" || e.Name == "" {
				return nil, false
			}
			if strings.EqualFold(strings.TrimSpace(e.FatherOrSpouse), strings.TrimSpace(e.Name)) {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.father_or_spouse", e.FatherOrSpouse, "a different person's name", "Father/spouse name equals the employee's own name.")}, true
			}
			return nil, true
		})
	})

	// ---------- data quality ----------
	reg("ruleMAPP021", func(c *vctx, r *Rule) {
		var fs []workforce.Finding
		switch c.ds.Origin {
		case "upload", "sample", "api", "":
		default:
			fs = append(fs, c.nf(r, nil, "", "dataset.origin", c.ds.Origin, "Records input template or an approved mapping profile", "Mapping profile missing."))
		}
		c.eval(r, fs)
	})
	reg("ruleMAPP023", func(c *vctx, r *Rule) {
		var fs []workforce.Finding
		if len(c.recs) == 0 {
			fs = append(fs, c.nf(r, nil, "", "rows_loaded", "0", "≥ 1 month record", "No data loaded for the selected periods and locations."))
		}
		c.eval(r, fs)
	})
	reg("ruleDQ005", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			check := func(field, v string) {
				v = strings.TrimSpace(v)
				if i := strings.IndexByte(v, '.'); i >= 0 && len(v)-i-1 > 2 {
					fs = append(fs, c.nf(r, p, "", field, v, "at most 2 decimals", field+" has more than two decimal places (paise)."))
				}
			}
			for _, k := range sortedKeys(p.r.Earnings) {
				check("earn."+k, p.r.Earnings[k])
			}
			for _, k := range sortedKeys(p.r.Deductions) {
				check("deduct."+k, p.r.Deductions[k])
			}
			check("gross", p.r.Gross)
			check("total_deductions", p.r.TotalDeduct)
			check("net_paid", p.r.NetPaid)
			check("rate_of_wages", p.r.RateOfWages)
			return fs, true
		})
	})
	reg("ruleDQ006", func(c *vctx, r *Rule) {
		half := mustDec("0.5")
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			any := false
			for _, k := range []string{"days_payable", "days_worked", "weekly_offs", "holidays"} {
				if v := p.v(k); v != nil {
					any = true
					if !quo(v, half).IsInt() {
						fs = append(fs, c.nf(r, p, "", k, num(v), "whole or half days", k+" is not in half-day steps."))
					}
				}
			}
			for _, k := range sortedRatKeys(p.leave) {
				any = true
				if !quo(p.leave[k], half).IsInt() {
					fs = append(fs, c.nf(r, p, "", "leave."+k, num(p.leave[k]), "whole or half days", "Leave days are not in half-day steps."))
				}
			}
			return fs, any
		})
	})
	reg("ruleDQ007", func(c *vctx, r *Rule) {
		known := map[string]bool{}
		for _, k := range workforce.EarningKeys {
			known["earn."+k] = true
		}
		for _, k := range workforce.DeductionKeys {
			known["deduct."+k] = true
		}
		for _, k := range []string{"deduct.notice_pay"} {
			known[k] = true // keys read by catalogue rules
		}
		if m := c.e.masters; m != nil {
			for _, cm := range m.ComponentMapping {
				known["earn."+cm.SalaryHead], known["deduct."+cm.SalaryHead] = true, true
			}
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			for _, k := range sortedKeys(p.r.Earnings) {
				if !known["earn."+k] && c.e.cls[k].Class == "" {
					fs = append(fs, c.nf(r, p, "", "earn."+k, p.r.Earnings[k], "a recognised earning key", "Unrecognised earning component "+k+" (unmapped column): counted in gross, not classified."))
				}
			}
			for _, k := range sortedKeys(p.r.Deductions) {
				if !known["deduct."+k] {
					fs = append(fs, c.nf(r, p, "", "deduct."+k, p.r.Deductions[k], "a recognised deduction key", "Unrecognised deduction component "+k+" (unmapped column)."))
				}
			}
			return fs, true
		})
	})
	reg("ruleDQ008", func(c *vctx, r *Rule) {
		ok := map[string]bool{"": true, "P": true, "A": true, "L": true, "WO": true, "H": true, "HD": true}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !hasAttendance(p.r.Attendance) {
				return nil, false
			}
			var fs []workforce.Finding
			for d, a := range p.r.Attendance {
				// A client's own leave abbreviation (CL, SL, EL, LOP…) is a
				// leave mark (workforce.AttendanceMatches), not an unknown code.
				if u := strings.ToUpper(strings.TrimSpace(a)); !ok[u] && !workforce.AttendanceMatches(u, "L") {
					fs = append(fs, c.nf(r, p, "", fmt.Sprintf("att.day:%d", d+1), a, "P, A, L, WO, H, HD or blank", "Unrecognised attendance code."))
				}
			}
			return fs, true
		})
	})
	reg("ruleDQ009", func(c *vctx, r *Rule) {
		enum := func(field, v string, allowed ...string) *workforce.Finding {
			if v == "" || ruleContains(allowed, v) {
				return nil
			}
			f := c.nf(r, nil, "", field, v, strings.Join(allowed, " | "), field+" has a value outside the allowed list.")
			return &f
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			for _, f := range []*workforce.Finding{
				enum("month.rate_basis", p.r.RateBasis, "monthly", "daily", "piece"),
				enum("month.wage_period_kind", p.r.WagePeriodKind, "monthly", "fortnightly", "weekly", "daily", "piece_rated"),
				enum("month.payment_mode", p.r.PaymentMode, "bank_transfer", "cash", "cheque", "electronic", "upi"),
			} {
				if f != nil {
					f.Employee, f.LocationID, f.Period = p.r.EmployeeCode, p.r.LocationID, p.r.Period
					fs = append(fs, *f)
				}
			}
			return fs, true
		})
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			for _, f := range []*workforce.Finding{
				enum("emp.skill_category", e.SkillCategory, "unskilled", "semi_skilled", "skilled", "highly_skilled"),
				enum("emp.nature", e.Nature, "permanent", "temporary", "contract", "apprentice", "fixed_term"),
				enum("emp.engaged_via", e.EngagedVia, "direct", "contractor"),
			} {
				if f != nil {
					f.Employee = e.Code
					fs = append(fs, *f)
				}
			}
			return fs, true
		})
	})
	reg("ruleDQ010", func(c *vctx, r *Rule) {
		bad := func(fs *[]workforce.Finding, p *prepared, e *workforce.Employee, field, v string) {
			if strings.TrimSpace(v) != "" && !isDate(strings.TrimSpace(v)) {
				f := c.nf(r, p, "", field, v, "YYYY-MM-DD", field+" is not a valid date.")
				if e != nil && p == nil {
					f.Employee = e.Code
				}
				*fs = append(*fs, f)
			}
		}
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			for _, fv := range [][2]string{{"emp.dob", e.DOB}, {"emp.doj", e.DOJ}, {"emp.dol", e.DOL}, {"emp.recruitment_date", e.RecruitmentDate},
				{"emp.displacement_date", e.DisplacementDate}, {"emp.displacement_paid_date", e.DisplacementPaidDate}, {"emp.journey_paid_date", e.JourneyPaidDate}} {
				bad(&fs, nil, e, fv[0], fv[1])
			}
			return fs, true
		})
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			bad(&fs, p, nil, "month.payment_date", p.r.PaymentDate)
			bad(&fs, p, nil, "month.ot_payment_date", p.r.OTPaymentDate)
			for kind, evs := range map[string][]workforce.Event{"fines": p.r.Fines, "damages": p.r.Damages, "advances": p.r.Advances} {
				for _, ev := range evs {
					bad(&fs, p, nil, "event."+kind+".date", ev.Date)
				}
			}
			for _, a := range p.r.Accidents {
				bad(&fs, p, nil, "acc.date", a.Date)
				bad(&fs, p, nil, "acc.notice_date", a.NoticeDate)
			}
			if m := p.r.Maternity; m != nil {
				for _, fv := range [][2]string{{"mat.child_birth_date", m.ChildBirthDate}, {"mat.proof_pregnancy_date", m.ProofPregnancyDate}, {"mat.proof_delivery_date", m.ProofDeliveryDate}, {"mat.notice_date", m.NoticeDate}} {
					bad(&fs, p, nil, fv[0], fv[1])
				}
			}
			if b := p.r.Bonus; b != nil {
				bad(&fs, p, nil, "bonus.payment_date", b.PaymentDate)
			}
			sort.SliceStable(fs, func(a, b int) bool { return fs[a].Field < fs[b].Field })
			return fs, true
		})
	})
	reg("ruleDQ011", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			for _, x := range []struct {
				f, v string
				re   *regexp.Regexp
				exp  string
			}{{"emp.esi_no", e.ESINo, ruleESIRe, "10 digits"}, {"emp.bank_ifsc", e.BankIFSC, ruleIFSCRe, "AAAA0XXXXXX"}} {
				if v := strings.TrimSpace(x.v); v != "" && !x.re.MatchString(v) {
					fs = append(fs, c.nfEmp(r, e, "", x.f, v, x.exp, x.f+" has an invalid format."))
				}
			}
			return fs, true
		})
	})
	reg("ruleDQ012", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			v := strings.TrimSpace(e.AadhaarMasked)
			if v == "" {
				return nil, false
			}
			if ruleAadhaarFull.MatchString(v) || len(ruleDigitRe.FindAllString(v, -1)) > 4 {
				return []workforce.Finding{c.nfEmp(r, e, "", "emp.aadhaar_masked", "(withheld: more than 4 digits visible)", "XXXX XXXX 1234", "A full or partly unmasked Aadhaar number is stored; keep only the masked value.")}, true
			}
			return nil, true
		})
	})
	reg("ruleDQ013", func(c *vctx, r *Rule) {
		if len(c.ds.Periods) == 0 {
			return
		}
		declared := map[string]bool{}
		for _, p := range c.ds.Periods {
			declared[p] = true
		}
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			if !declared[p.r.Period] {
				return []workforce.Finding{c.nf(r, p, "", "month.period", p.r.Period, strings.Join(c.ds.Periods, ", "), "Month record period is not among the dataset's periods.")}, true
			}
			return nil, true
		})
	})
	reg("ruleDQ014", func(c *vctx, r *Rule) {
		c.ruleEachRec(r, func(p *prepared) ([]workforce.Finding, bool) {
			var fs []workforce.Finding
			any := false
			chk := func(field, v string) {
				if strings.TrimSpace(v) == "" {
					return
				}
				any = true
				if _, _, err := parseDec(strings.TrimSpace(v)); err != nil {
					fs = append(fs, c.nf(r, p, "", field, v, "plain decimal", err.Error()))
				}
			}
			for _, fv := range [][2]string{{"units_worked", p.r.UnitsWorked}, {"normal_hours", p.r.NormalHours}, {"ot_rate", p.r.OTRate}, {"leave_opening", p.r.LeaveOpening}, {"leave_earned", p.r.LeaveEarned}, {"leave_closing", p.r.LeaveClosing}, {"leave_encashment_days", p.r.LeaveEncashmentDays}} {
				chk(fv[0], fv[1])
			}
			for _, m := range []struct {
				pre string
				mp  map[string]string
			}{{"rate.", p.r.Rates}, {"employer.", p.r.Employer}, {"leave_opening_by.", p.r.LeaveOpeningBy}, {"leave_earned_by.", p.r.LeaveEarnedBy}, {"leave_closing_by.", p.r.LeaveClosingBy}} {
				for _, k := range sortedKeys(m.mp) {
					chk(m.pre+k, m.mp[k])
				}
			}
			return fs, any
		})
	})
}
