package returnsout

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// ECRSeparator separates ECR 2.0 fields.
const ECRSeparator = "#~#"

// ECRFields are the ECR 2.0 member-line fields in file order.
var ECRFields = []string{"uan", "member_name", "gross_wages", "epf_wages", "eps_wages", "edli_wages",
	"epf_contri_remitted", "eps_contri_remitted", "epf_eps_diff_remitted", "ncp_days", "refund_of_advances"}

var (
	uanRe     = regexp.MustCompile(`^[0-9]{12}$`)
	ecrNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z .]*$`)
)

// RefundKey is the deductions key read for "refund of advances".
const RefundKey = "pf_advance_refund"

type ecrVariant struct {
	ceiling compliance.Param
	label   string
	lines   []string
	rows    [][]string // per member: the 11 ECR values, then emp code
	totals  map[string]*big.Rat
	count   int
}

func cleanName(s string) string { return strings.Join(strings.Fields(s), " ") }

func (c *run) ecr(ctx context.Context) error {
	reg := c.g.reg
	ceilings := reg.Within("epf.wage_ceiling", "Central", "", c.first, c.last)
	eeRate, ok1 := reg.Lookup("epf.employee_rate", "Central", "", c.first)
	epsRate, ok2 := reg.Lookup("epf.eps_rate", "Central", "", c.first)
	erRate, _ := reg.Lookup("epf.employer_rate", "Central", "", c.first)
	if len(ceilings) == 0 || !ok1 || !ok2 {
		c.finding("RET_ECR_PARAMS", "critical", true, "", "epf.wage_ceiling", "", "parameters in force", "No EPF wage ceiling or contribution rate is recorded for "+c.req.Return.Period+"; the ECR was not generated.", engineering(""))
		return nil
	}
	c.res.FormatTitle = "EPF Electronic Challan cum Return (ECR 2.0) upload text file"
	// Choose the ceiling basis.
	chosen := ceilings
	if want := strings.TrimSpace(c.req.EPFCeiling); want != "" {
		w, ok, err := dec(want)
		if err != nil || !ok {
			return &workforce.ReturnRequestError{Code: "invalid_epf_ceiling", Msg: "epf_ceiling must be a decimal amount such as 15000.00"}
		}
		chosen = nil
		var have []string
		for _, p := range ceilings {
			have = append(have, p.Value)
			if compliance.MustDec(p.Value).Cmp(w) == 0 {
				chosen = []compliance.Param{p}
			}
		}
		if chosen == nil {
			return &workforce.ReturnRequestError{Code: "invalid_epf_ceiling", Msg: fmt.Sprintf("epf_ceiling %s is not in force in %s; ceilings in force: %s", want, c.req.Return.Period, strings.Join(have, ", "))}
		}
	}
	for _, p := range ceilings {
		c.use(p)
	}
	c.use(eeRate)
	c.use(epsRate)
	c.use(erRate)
	straddle := len(ceilings) > 1
	if straddle {
		var parts []string
		for _, p := range ceilings {
			parts = append(parts, fmt.Sprintf("%s from %s", p.Value, p.EffectiveFrom))
		}
		msg := fmt.Sprintf("Wage month %s straddles an EPF wage-ceiling change (%s). EPFO guidance on apportioning the month is reported but its worked examples conflict, so Records does not choose: ", c.req.Return.Period, strings.Join(parts, "; "))
		if len(chosen) > 1 {
			msg += "one ECR file per ceiling basis is provided. Upload only the one matching the basis you have documented, or regenerate with epf_ceiling set."
		} else {
			msg += "you chose the " + chosen[0].Value + " basis (epf_ceiling); document the reason."
		}
		c.finding("RET_ECR_STRADDLE", "warning", false, "", "epf_wages", "", "one documented basis", msg, provECRStraddle)
	}

	// Field rules (provenance per field).
	c.rule("file", "Plain text, one line per member, 11 fields separated by #~#, no header row, LF line ends; numeric fields are whole numbers.", provECRLayout)
	c.rule("uan", "Employee UAN, 12 digits; a member without a valid UAN is withheld.", provECRLayout)
	c.rule("member_name", "Employee name, spaces collapsed; A–Z, space and '.' only, otherwise withheld.", provECRName)
	c.rule("gross_wages", "Month gross as supplied, rounded half-up to the rupee.", provECRWageRounding)
	basis := strings.TrimSpace(c.req.EPFWagesBasis)
	var excess map[string]*big.Rat
	switch basis {
	case "", "basic_da":
		basis = "basic_da"
		c.rule("epf_wages", "min(earned basic + DA rounded half-up to the rupee, EPF wage ceiling in force).", ceilings[len(ceilings)-1].Provenance)
	case "code_2y":
		c.rule("epf_wages", "min(earned basic + DA + the Code on Wages s.2(y) add-back (exclusions above 50% of remuneration, as validator rule COW-002 computes it), rounded half-up to the rupee, EPF wage ceiling in force). Chosen with epf_wages_basis=code_2y.", provECRCode2y)
	default:
		return &workforce.ReturnRequestError{Code: "invalid_epf_wages_basis", Msg: "epf_wages_basis must be basic_da (default) or code_2y"}
	}
	if x, ok := c.g.eng.CodeWagesExcess(c.req.Dataset, c.req.Return.Period); ok {
		excess = x
	}
	if basis == "basic_da" && len(excess) > 0 {
		tot := new(big.Rat)
		for _, v := range excess {
			tot.Add(tot, v)
		}
		c.finding("RET_ECR_WAGE_BASIS", "warning", false, "", "epf_wages", "basic + DA", "basic + DA + s.2(y) add-back",
			fmt.Sprintf("EPF wages are basic + DA. For %d member(s) the Code on Wages s.2(y) adds back %s of exclusions above 50%% of remuneration, and validator rule COW-002 expects PF on those deemed wages. EPFO has published no ECR rule for the add-back, so it is not included by default; generate with epf_wages_basis=code_2y to include it.", len(excess), compliance.Money(tot)), provECRCode2y)
	}
	c.rule("eps_wages", "EPF wages (already capped at the ceiling); 0 when the member was 58 or older on the first day of the month.", provECRAge)
	c.rule("edli_wages", "EPF wages (capped at the ceiling).", provECREDLI)
	c.rule("epf_contri_remitted", fmt.Sprintf("%s%% of EPF wages, rounded to the nearest rupee (50 paise up).", eeRate.Value), eeRate.Provenance)
	c.rule("eps_contri_remitted", fmt.Sprintf("%s%% of EPS wages, rounded to the nearest rupee (50 paise up).", epsRate.Value), epsRate.Provenance)
	c.rule("epf_eps_diff_remitted", "EPF contribution (EE) − EPS contribution: the employer's 12% less the pension share.", provECRSplit)
	c.rule("ncp_days", "Calendar days in the month − days payable; must be a whole number.", provECRNCP)
	c.rule("refund_of_advances", "deductions."+RefundKey+" rounded to the rupee; 0 when no record of the month carries the key.", provECRRefund)

	variants := make([]*ecrVariant, len(chosen))
	for i, p := range chosen {
		variants[i] = &ecrVariant{ceiling: p, totals: map[string]*big.Rat{}}
		if len(chosen) > 1 {
			variants[i].label = "ceiling " + p.Value
		}
	}
	daAny := hasKey(c.recs, earnings, "da")
	refundAny := hasKey(c.recs, deductions, RefundKey)
	if !daAny && len(c.recs) > 0 {
		c.datasetWarning("da", "RET_ECR_ASSUMPTION", "earn.da", "No month record of this location and month carries DA, so EPF wages are basic only (the dataset is taken to have no DA component). Supply DA if it is paid.", engineering("Same rule as the compliance validator's pfWages."))
	}
	if !refundAny && len(c.recs) > 0 {
		c.datasetWarning("refund", "RET_ECR_ASSUMPTION", "deduct."+RefundKey, "No record carries a refund of EPF advance ("+RefundKey+"); refund of advances is written as 0 for every member. Enter any refund on the portal.", provECRRefund)
	}

	ceilMax := compliance.MustDec(ceilings[len(ceilings)-1].Value)
	for _, m := range c.recs {
		emp := c.emps[m.EmployeeCode]
		var blocked, notes []string
		block := func(field, observed, expected, reason string, rule workforce.Provenance) {
			blocked = append(blocked, reason)
			c.finding("RET_ECR_MEMBER_WITHHELD", "error", true, m.EmployeeCode, field, observed, expected, "ECR line withheld: "+reason, rule)
		}
		var uan, name string
		if emp == nil {
			block("employee_code", m.EmployeeCode, "code in Employees", "employee is not in the Employees list", engineering(""))
		} else {
			uan, name = strings.TrimSpace(emp.UAN), cleanName(emp.Name)
			switch {
			case uan == "":
				block("emp.uan", "(blank)", "12-digit UAN", "no UAN", provECRLayout)
			case !uanRe.MatchString(uan):
				block("emp.uan", uan, "12-digit UAN", "UAN is not 12 digits", provECRLayout)
			}
			switch {
			case name == "":
				block("emp.name", "(blank)", "name as in UAN records", "no member name", provECRName)
			case !ecrNameRe.MatchString(name):
				block("emp.name", name, "A–Z, space, '.'", "member name has characters outside A–Z, space and '.'; supply the name as in the UAN records", provECRName)
			}
		}
		basic, okB, errB := dec(m.Earnings["basic"])
		da, okDA, errDA := dec(m.Earnings["da"])
		gross, okG, errG := dec(m.Gross)
		dp, okDP, errDP := dec(m.DaysPayable)
		refund, okR, errR := dec(m.Deductions[RefundKey])
		pf, okPF, errPF := dec(m.Deductions["pf"])
		for _, e := range []struct {
			f   string
			err error
		}{{"earn.basic", errB}, {"earn.da", errDA}, {"gross", errG}, {"days_payable", errDP}, {"deduct." + RefundKey, errR}, {"deduct.pf", errPF}} {
			if e.err != nil {
				block(e.f, "", "plain decimal", e.f+" is not a plain decimal number", engineering(""))
			}
		}
		if errB == nil && !okB {
			block("earn.basic", "(blank)", "earned basic", "basic wages not supplied", engineering("Never treated as zero."))
		}
		if errDA == nil && !okDA && daAny {
			block("earn.da", "(blank)", "DA", "DA not supplied while other records of the month carry DA", engineering("Same rule as the compliance validator's pfWages."))
		}
		if errG == nil && !okG {
			block("gross", "(blank)", "gross wages", "gross wages not supplied", engineering("Never treated as zero."))
		}
		if errDP == nil && !okDP {
			block("days_payable", "(blank)", "days payable", "days payable not supplied (NCP days cannot be computed)", provECRNCP)
		}
		if errR == nil && !okR && refundAny {
			block("deduct."+RefundKey, "(blank)", "refund amount (0 if none)", "refund of advances not supplied while other records of the month carry it", provECRRefund)
		}
		var ncp *big.Rat
		if okDP && errDP == nil {
			ncp = new(big.Rat).Sub(big.NewRat(int64(c.dim), 1), dp)
			switch {
			case !isWhole(dp):
				block("days_payable", compliance.Money(dp), "whole days", "days payable is not a whole number; ECR NCP days are whole days", provECRNCP)
			case ncp.Sign() < 0:
				block("days_payable", dp.FloatString(0), fmt.Sprintf("≤ %d", c.dim), "days payable exceed the days in the month", provECRNCP)
			}
		}
		// Age 58 (EPS stops).
		over58 := false
		if emp != nil {
			dob := strings.TrimSpace(emp.DOB)
			if t, err := time.Parse("2006-01-02", dob); err == nil {
				b58 := t.AddDate(58, 0, 0).Format("2006-01-02")
				switch {
				case b58 <= c.first:
					over58 = true
					notes = append(notes, "58 or older on "+c.first+": EPS wages and EPS contribution are 0")
				case b58 <= c.last:
					block("emp.dob", dob, "58th birthday outside the month", "member reaches 58 on "+b58+", inside the wage month; the part-month EPS basis must be decided by you", provECRAge)
				}
			} else {
				c.finding("RET_ECR_DOB", "warning", false, m.EmployeeCode, "emp.dob", dob, "YYYY-MM-DD", "Date of birth not supplied or invalid; EPS is computed as for a member under 58. Check the member's age before upload.", provECRAge)
				notes = append(notes, "date of birth not supplied: EPS computed as under 58")
			}
		}
		line := workforce.ReturnMemberLine{Employee: m.EmployeeCode, Name: name, Values: map[string]string{}}
		if len(blocked) > 0 {
			line.Blocked, line.Notes = blocked, notes
			for _, v := range variants {
				l := line
				l.Variant = v.label
				c.res.Lines = append(c.res.Lines, l)
			}
			continue
		}
		wages := basic
		if okDA {
			wages = new(big.Rat).Add(basic, da)
		}
		if x := excess[m.EmployeeCode]; basis == "code_2y" && x != nil {
			wages = new(big.Rat).Add(wages, x)
			notes = append(notes, "EPF wages include the s.2(y) add-back "+compliance.Money(x))
		}
		wagesR := compliance.RoundHalfUp(wages, 0)
		// A zero PF deduction marks a non-contributing employee only above the ceiling.
		if okPF && pf.Sign() == 0 {
			if wagesR.Cmp(ceilMax) > 0 {
				c.finding("RET_ECR_EXCLUDED", "info", false, m.EmployeeCode, "deduct.pf", "0.00", "", "No PF deducted and basic + DA exceed the ceiling: treated as an excluded employee; no ECR line written. Verify the member is not an existing EPF member.", provECRLayout)
				continue
			}
			reason := "PF deduction is 0 although basic + DA are within the ceiling; supply the PF deduction or the reason the member is excluded"
			c.finding("RET_ECR_MEMBER_WITHHELD", "error", true, m.EmployeeCode, "deduct.pf", "0.00", "12% of EPF wages", "ECR line withheld: "+reason, eeRate.Provenance)
			line.Blocked = []string{reason}
			for _, v := range variants {
				l := line
				l.Variant = v.label
				c.res.Lines = append(c.res.Lines, l)
			}
			continue
		}
		if !okPF && errPF == nil {
			c.finding("RET_ECR_PF_NOT_SUPPLIED", "warning", false, m.EmployeeCode, "deduct.pf", "(blank)", "PF deduction", "PF deduction not supplied; the ECR line is computed from wages. Confirm the member contributes.", eeRate.Provenance)
		}
		refundV := new(big.Rat)
		if okR {
			refundV = compliance.RoundHalfUp(refund, 0)
		}
		for _, v := range variants {
			ceil := compliance.MustDec(v.ceiling.Value)
			epfW := compliance.MinRat(wagesR, ceil)
			epsW := new(big.Rat).Set(epfW)
			if over58 {
				epsW = new(big.Rat)
			}
			edliW := new(big.Rat).Set(epfW)
			ee := compliance.ApplyRounding(compliance.PercentOf(epfW, compliance.MustDec(eeRate.Value)), eeRate.Rounding)
			eps := compliance.ApplyRounding(compliance.PercentOf(epsW, compliance.MustDec(epsRate.Value)), epsRate.Rounding)
			diff := new(big.Rat).Sub(ee, eps)
			vals := []*big.Rat{compliance.RoundHalfUp(gross, 0), epfW, epsW, edliW, ee, eps, diff, ncp, refundV}
			fields := []string{uan, name}
			l := line
			l.Variant, l.Included, l.Notes = v.label, true, notes
			l.Values = map[string]string{"uan": uan, "member_name": name}
			for i, x := range vals {
				s := intStr(x)
				fields = append(fields, s)
				l.Values[ECRFields[i+2]] = s
				k := ECRFields[i+2]
				if v.totals[k] == nil {
					v.totals[k] = new(big.Rat)
				}
				v.totals[k].Add(v.totals[k], x)
			}
			v.lines = append(v.lines, strings.Join(fields, ECRSeparator))
			v.rows = append(v.rows, append(append([]string{}, fields...), m.EmployeeCode))
			v.count++
			c.res.Lines = append(c.res.Lines, l)
			if okPF && pf.Cmp(ee) != 0 {
				msg := fmt.Sprintf("Payroll PF deduction %s differs from the ECR EPF contribution %s (12%% of EPF wages %s", compliance.Money(pf), intStr(ee), intStr(epfW))
				if v.label != "" {
					msg += ", " + v.label
				}
				msg += "). The ECR shows the computed amount; reconcile the payroll before upload."
				c.finding("RET_ECR_PAYROLL_DIFF", "warning", false, m.EmployeeCode, "deduct.pf", compliance.Money(pf), intStr(ee), msg, eeRate.Provenance)
			}
		}
	}
	for _, v := range variants {
		suffix := ""
		if v.label != "" {
			suffix = "_ceiling" + strings.TrimSuffix(v.ceiling.Value, ".00")
		}
		for k, t := range v.totals {
			key := k
			if v.label != "" {
				key = v.label + ":" + k
			}
			c.res.Totals[key] = intStr(t)
		}
		mkey := "members"
		if v.label != "" {
			mkey = v.label + ":members"
		}
		c.res.Totals[mkey] = fmt.Sprint(v.count)
		if v.count == 0 {
			continue
		}
		name := fmt.Sprintf("ECR_%s_%s%s.txt", c.req.Return.Period, slug(c.req.Location.Name), suffix)
		desc := fmt.Sprintf("EPF ECR 2.0 upload text for %s, wage month %s (%d member line(s))", c.req.Location.Name, c.req.Return.Period, v.count)
		if v.label != "" {
			desc += " — " + v.label + " basis; upload only one basis"
		}
		data := []byte(strings.Join(v.lines, "\n") + "\n")
		c.addFile(name, "text/plain; charset=utf-8", "upload", v.label, desc, v.count, data)
		if err := c.ecrTemplate(ctx, v, suffix); err != nil {
			return err
		}
	}
	return nil
}

// FormVIIFrom is the first wage month for which the owner's pack prescribes
// Form VII under the EPF Scheme 2026 (G.S.R. 525(E), in force 01-07-2026)
// instead of the ECR 1952 working format.
const FormVIIFrom = "2026-07"

var provFormVII = workforce.Provenance{
	Source: "Owner's Karma Returns Pack v0.9: C-EPF-VII Form VII (para 24(2)(ix) of the EPF Scheme 2026, G.S.R. 525(E) dt 29-06-2026, https://egazette.gov.in/WriteReadData/2026/273957.pdf p.123), applicable from 2026-07-01; K-EPF-ECR1952 applicable to 2026-06-30",
	Status: "owner_supplied_unverified",
	Note:   "The pack marks Form VII 'Verified against official text'; Records could not fetch the gazette, so it stays owner_supplied_unverified. Form VII has 14 columns and no 'refund of advances' column.",
}

// ecrTemplate fills the owner's template for the variant: the ECR 1952 working
// format up to June 2026, Form VII from July 2026.
func (c *run) ecrTemplate(ctx context.Context, v *ecrVariant, suffix string) error {
	base := fmt.Sprintf("%s_%s%s.xlsx", c.req.Return.Period, slug(c.req.Location.Name), suffix)
	if c.req.Return.Period < FormVIIFrom {
		var rows [][]string
		for _, r := range v.rows {
			rows = append(rows, r[:11])
		}
		cols := make([]tableCol, 11)
		for i := range cols {
			cols[i] = tableCol{Col: i + 1, Numeric: i >= 2}
		}
		return c.templateFile(ctx, tmplECR1952, "ECR_"+base, "statement_xlsx", v.label,
			"ECR member table in the owner's K-EPF-ECR1952 template (same values as the text file)", v.count,
			[]cellVal{{Cell: "I8", Value: periodText(c.req.Return.Period)}}, &tableReq{StartRow: 11, Columns: cols, Rows: rows})
	}
	if !c.seenParam["formvii"] {
		c.seenParam["formvii"] = true
		c.rule("form_vii", "From wage month "+FormVIIFrom+": Form VII columns 1-14 = establishment EPF code, UAN, name, gross, EPF/EPS/EDLI wages, employee PF, employer EPS, employer PF (EPF-EPS difference), NCP days, principal employer's EPF code and engagement period (contract workers only).", provFormVII)
		c.finding("RET_EPF_SCHEME_2026", "warning", false, "", "file", "", "", "Wage month "+c.req.Return.Period+" falls under the EPF Scheme 2026 (owner's pack: Form VII from 01-07-2026). The #~# text keeps the ECR 2.0 portal layout; confirm the portal's current upload layout before upload.", provFormVII)
	}
	code := ""
	if c.req.Location.Registrations != nil {
		code = strings.TrimSpace(c.req.Location.Registrations["pf_code"])
	}
	if code == "" {
		c.datasetWarning("pf_code", "RET_FORMVII_MISSING", "loc.registrations.pf_code", "The location has no EPF code; Form VII column 1 is blank.", provFormVII)
	}
	var rows [][]string
	for _, r := range v.rows {
		row := append([]string{code}, r[:10]...)
		row = append(row, "", "", "")
		if e := c.emps[r[11]]; e != nil && e.EngagedVia == "contractor" {
			c.finding("RET_FORMVII_MISSING", "warning", false, r[11], "principal_employer", "", "principal employer's EPF code, engagement from/to", "Contract worker: Form VII columns 12-14 (principal employer's EPF code and period of engagement) are not in the data and are left blank.", provFormVII)
		}
		if r[10] != "0" {
			c.finding("RET_FORMVII_REFUND", "warning", false, r[11], "refund_of_advances", r[10], "", "Form VII has no refund-of-advances column; the refund is only in the #~# text.", provFormVII)
		}
		rows = append(rows, row)
	}
	cols := make([]tableCol, 14)
	for i := range cols {
		cols[i] = tableCol{Col: i + 1, Numeric: i >= 3 && i <= 10}
	}
	return c.templateFile(ctx, tmplFormVII, "FormVII_"+base, "statement_xlsx", v.label,
		"Form VII (EPF Scheme 2026) member table in the owner's C-EPF-VII template", v.count,
		[]cellVal{{Cell: "M7", Value: periodText(c.req.Return.Period)}}, &tableReq{StartRow: 10, Columns: cols, Rows: rows})
}
