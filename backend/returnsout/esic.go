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

// ESICHeaders are the monthly contribution upload columns, in order.
var ESICHeaders = []string{
	"IP Number (10 Digits)",
	"IP Name( Only alphabets and space )",
	"No of Days for which wages paid/payable during the month",
	"Total Monthly Wages",
	"Reason Code for Zero workings days(numeric only; provide 0 for all other reasons- Click on the link for reference)",
	"Last Working Day( Format DD/MM/YYYY  or DD-MM-YYYY)",
}

// ESI reason codes used by Records (see provESICReasonNumbers).
const (
	ESIReasonNone        = "0"
	ESIReasonLeftService = "2"
)

var (
	ipRe       = regexp.MustCompile(`^[0-9]{10}$`)
	esiNameRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z ]*$`)
	esiNameDot = regexp.MustCompile(`^[A-Za-z][A-Za-z .]*$`)
)

// contributionPeriodStart returns the first wage month (YYYY-MM) of the ESI
// contribution period (Apr–Sep or Oct–Mar) containing period.
func contributionPeriodStart(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	y, m := t.Year(), int(t.Month())
	switch {
	case m >= 4 && m <= 9:
		return fmt.Sprintf("%04d-04", y)
	case m >= 10:
		return fmt.Sprintf("%04d-10", y)
	default:
		return fmt.Sprintf("%04d-10", y-1)
	}
}

// esiWages returns gross less the excluded earnings (the validator's rule).
func esiWages(m *workforce.MonthRecord) (*big.Rat, bool) {
	g, ok, err := dec(m.Gross)
	if err != nil || !ok {
		return nil, false
	}
	w := new(big.Rat).Set(g)
	for _, k := range compliance.ESIExcludedEarnings {
		v, ok, err := dec(m.Earnings[k])
		if err != nil {
			return nil, false
		}
		if ok {
			w.Sub(w, v)
		}
	}
	return w, true
}

func (c *run) esic(ctx context.Context) error {
	reg := c.g.reg
	ceilP, ok1 := reg.Lookup("esi.wage_ceiling", "Central", "", c.first)
	eeRate, ok2 := reg.Lookup("esi.employee_rate", "Central", "", c.first)
	erRate, ok3 := reg.Lookup("esi.employer_rate", "Central", "", c.first)
	exempt, _ := reg.Lookup("esi.employee_exempt_avg_daily_wage", "Central", "", c.first)
	c.res.FormatTitle = "ESIC monthly contribution upload (Excel)"
	if !ok1 || !ok2 || !ok3 {
		c.finding("RET_ESI_PARAMS", "critical", true, "", "esi.wage_ceiling", "", "parameters in force", "No ESI wage ceiling or rate is recorded for "+c.req.Return.Period+"; the upload was not generated.", engineering(""))
		return nil
	}
	c.use(ceilP)
	c.use(eeRate)
	c.use(erRate)
	ceil := compliance.MustDec(ceilP.Value)

	c.rule("file", "One header row then one row per insured person; every cell written as text; .xlsx (save as .xls 97-2003 for the portal).", provESICFile)
	c.rule("columns", strings.Join(ESICHeaders, " | "), provESICColumns)
	c.rule("ip_number", "Employee ESI number, 10 digits; a member without one is withheld.", provESICColumns)
	c.rule("ip_name", "Employee name, alphabets and spaces only ('.' replaced by a space); otherwise withheld.", provESICColumns)
	c.rule("days", "Days payable, rounded up to a whole number.", provESICDays)
	c.rule("total_monthly_wages", "Month gross as supplied (2 decimals). Included when gross less OT/bonus/arrears/leave encashment ≤ ESI ceiling, or coverage continues in the contribution period.", provESICWages)
	c.rule("reason_code", "0, or 2 (left service) when the employee's date of leaving falls in the month; zero days with no date of leaving is withheld.", provESICReasonNumbers)
	c.rule("last_working_day", "Date of leaving as DD/MM/YYYY when reason code is 2; blank otherwise.", provESICLWD)
	c.rule("contributions (summary only)", fmt.Sprintf("EE %s%% of gross rounded up to the rupee (0 when the average daily wage ≤ %s); ER %s%% rounded up. Not part of the upload; the portal computes them.", eeRate.Value, exempt.Value, erRate.Value), eeRate.Provenance)
	c.finding("RET_ESI_FILE_FORMAT", "info", false, "", "file", ".xlsx", ".xls (Excel 97-2003)", "The ESIC portal is reported to accept Excel 97-2003 (.xls) only: open the .xlsx and save it as .xls before upload. All cells are text.", provESICFile)

	// eligibility by employee and period across the dataset (continuation)
	start := contributionPeriodStart(c.req.Return.Period)
	eligibleEarlier := map[string]string{}
	for i := range c.req.Dataset.Months {
		m := &c.req.Dataset.Months[i]
		if m.LocationID != c.req.Location.ID || m.Period < start || m.Period >= c.req.Return.Period {
			continue
		}
		if w, ok := esiWages(m); ok && w.Cmp(ceil) <= 0 {
			if p, seen := eligibleEarlier[m.EmployeeCode]; !seen || m.Period < p {
				eligibleEarlier[m.EmployeeCode] = m.Period
			}
		}
	}
	rows := [][]string{ESICHeaders}
	var tmplRows [][]string
	totW, totEE, totER := new(big.Rat), new(big.Rat), new(big.Rat)
	count := 0
	for _, m := range c.recs {
		emp := c.emps[m.EmployeeCode]
		var blocked, notes []string
		block := func(field, observed, expected, reason string, rule workforce.Provenance) {
			blocked = append(blocked, reason)
			c.finding("RET_ESI_MEMBER_WITHHELD", "error", true, m.EmployeeCode, field, observed, expected, "ESIC line withheld: "+reason, rule)
		}
		gross, okG, errG := dec(m.Gross)
		elig, okE := esiWages(m)
		switch {
		case errG != nil:
			block("gross", m.Gross, "plain decimal", "gross is not a plain decimal number", engineering(""))
		case !okG:
			block("gross", "(blank)", "gross wages", "gross wages not supplied", engineering("Never treated as zero."))
		case !okE:
			block("earnings", "", "plain decimals", "an excluded earning (OT, bonus, arrears, leave encashment) is not a plain decimal", engineering(""))
		}
		if len(blocked) == 0 && elig.Cmp(ceil) > 0 {
			esiDed, okD, _ := dec(m.Deductions["esi"])
			if p, ok := eligibleEarlier[m.EmployeeCode]; ok {
				notes = append(notes, "ESI wages "+compliance.Money(elig)+" exceed the ceiling; covered since "+p+" in this contribution period, so coverage continues")
				c.finding("RET_ESI_CONTINUED", "info", false, m.EmployeeCode, "gross", compliance.Money(elig), "≤ "+ceilP.Value, "Above the ESI ceiling but eligible earlier in the contribution period ("+p+"): included, as coverage continues to the end of the period.", provESICWages)
			} else if okD && esiDed.Sign() > 0 && c.req.Return.Period != start {
				notes = append(notes, "above the ceiling; included because payroll deducted ESI (earlier months of the contribution period are not in the dataset)")
				c.finding("RET_ESI_CONTINUED_ASSUMED", "warning", false, m.EmployeeCode, "gross", compliance.Money(elig), "≤ "+ceilP.Value, "Above the ESI ceiling; included because the payroll deducted ESI and the start of the contribution period ("+start+") is not in the dataset. Confirm the member was covered at the start of the period.", provESICWages)
			} else {
				c.finding("RET_ESI_NOT_ELIGIBLE", "info", false, m.EmployeeCode, "gross", compliance.Money(elig), "≤ "+ceilP.Value, fmt.Sprintf("ESI wages %s (gross less OT, bonus, arrears, leave encashment) exceed the ceiling %s: not in the upload.", compliance.Money(elig), ceilP.Value), ceilP.Provenance)
				c.res.Lines = append(c.res.Lines, workforce.ReturnMemberLine{Employee: m.EmployeeCode, Values: map[string]string{}, Notes: []string{"not eligible: above the ESI wage ceiling"}})
				continue
			}
		}
		var ip, name string
		if emp == nil {
			block("employee_code", m.EmployeeCode, "code in Employees", "employee is not in the Employees list", engineering(""))
		} else {
			ip, name = strings.TrimSpace(emp.ESINo), cleanName(emp.Name)
			switch {
			case ip == "":
				block("emp.esi_no", "(blank)", "10-digit IP number", "no ESI IP number", provESICColumns)
			case !ipRe.MatchString(ip):
				block("emp.esi_no", ip, "10-digit IP number", "ESI IP number is not 10 digits", provESICColumns)
			}
			switch {
			case name == "":
				block("emp.name", "(blank)", "IP name", "no IP name", provESICColumns)
			case esiNameRe.MatchString(name):
			case esiNameDot.MatchString(name):
				name = cleanName(strings.ReplaceAll(name, ".", " "))
				notes = append(notes, "'.' in the name replaced by a space")
			default:
				block("emp.name", name, "alphabets and spaces", "IP name has characters other than alphabets and spaces; supply the name as registered with ESIC", provESICColumns)
			}
		}
		dp, okDP, errDP := dec(m.DaysPayable)
		var days *big.Rat
		switch {
		case errDP != nil:
			block("days_payable", m.DaysPayable, "plain decimal", "days payable is not a plain decimal number", engineering(""))
		case !okDP:
			block("days_payable", "(blank)", "days payable", "days payable not supplied", provESICDays)
		default:
			days = compliance.CeilTo(dp, 0)
			if days.Cmp(big.NewRat(int64(c.dim), 1)) > 0 || days.Sign() < 0 {
				block("days_payable", compliance.Money(dp), fmt.Sprintf("0–%d", c.dim), "days payable outside the month's range", provESICDays)
			} else if !dp.IsInt() {
				notes = append(notes, "days payable "+compliance.Money(dp)+" rounded up to "+days.FloatString(0))
			}
		}
		reason, lwd := ESIReasonNone, ""
		left := false
		if emp != nil {
			if dol := strings.TrimSpace(emp.DOL); validDate(dol) && dol >= c.first && dol <= c.last {
				left = true
				reason, lwd = ESIReasonLeftService, dmy(dol)
			}
		}
		if days != nil && days.Sign() == 0 && !left {
			block("days_payable", "0", "a reason code", "zero days paid and the reason (leave, left service, retired, …) is not in the data; supply the date of leaving or file this member with the reason code on the portal", provESICReasonNumbers)
		}
		line := workforce.ReturnMemberLine{Employee: m.EmployeeCode, Name: name, Values: map[string]string{}, Notes: notes}
		if len(blocked) > 0 {
			line.Blocked = blocked
			c.res.Lines = append(c.res.Lines, line)
			continue
		}
		if left {
			c.finding("RET_ESI_LEFT", "info", false, m.EmployeeCode, "emp.dol", strings.TrimSpace(emp.DOL), "", "Date of leaving falls in the month: reason code 2 (left service) and last working day "+lwd+" written.", provESICLWD)
		}
		wagesS := compliance.Money(gross)
		row := []string{ip, name, days.FloatString(0), wagesS, reason, lwd}
		rows = append(rows, row)
		line.Included = true
		line.Values = map[string]string{"ip_number": ip, "ip_name": name, "days": row[2], "total_monthly_wages": wagesS, "reason_code": reason, "last_working_day": lwd}
		// contributions (summary only)
		ee := compliance.ApplyRounding(compliance.PercentOf(gross, compliance.MustDec(eeRate.Value)), eeRate.Rounding)
		if exempt.Value != "" && dp.Sign() > 0 {
			if new(big.Rat).Quo(gross, dp).Cmp(compliance.MustDec(exempt.Value)) <= 0 {
				c.use(exempt)
				ee = new(big.Rat)
				line.Notes = append(line.Notes, "average daily wage ≤ "+exempt.Value+": no employee share")
			}
		}
		er := compliance.ApplyRounding(compliance.PercentOf(gross, compliance.MustDec(erRate.Value)), erRate.Rounding)
		tmplRows = append(tmplRows, []string{fmt.Sprint(len(tmplRows) + 1), ip, name, row[2], wagesS, reason, lwd, compliance.Money(ee), compliance.Money(er)})
		line.Values["ee_contribution"] = compliance.Money(ee)
		line.Values["er_contribution"] = compliance.Money(er)
		totW.Add(totW, gross)
		totEE.Add(totEE, ee)
		totER.Add(totER, er)
		count++
		c.res.Lines = append(c.res.Lines, line)
		if d, okD, errD := dec(m.Deductions["esi"]); errD == nil && okD && d.Cmp(ee) != 0 {
			c.finding("RET_ESI_PAYROLL_DIFF", "warning", false, m.EmployeeCode, "deduct.esi", compliance.Money(d), compliance.Money(ee),
				fmt.Sprintf("Payroll ESI deduction %s differs from %s%% of gross %s = %s (rounded up). The portal computes the contribution from the wages in the upload.", compliance.Money(d), eeRate.Value, wagesS, compliance.Money(ee)), eeRate.Provenance)
		}
	}
	c.res.Totals["members"] = fmt.Sprint(count)
	c.res.Totals["total_monthly_wages"] = compliance.Money(totW)
	c.res.Totals["ee_contribution"] = compliance.Money(totEE)
	c.res.Totals["er_contribution"] = compliance.Money(totER)
	if count == 0 {
		c.esiNothingToFile(ceilP)
		return nil
	}
	data, err := writeXLSX([]xlsxSheet{{Name: "Sheet1", Rows: rows, Bold: 1, Widths: []float64{16, 32, 18, 16, 22, 22}}})
	if err != nil {
		return err
	}
	name := fmt.Sprintf("ESIC_MC_%s_%s.xlsx", c.req.Return.Period, slug(c.req.Location.Name))
	c.addFile(name, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "upload", "",
		fmt.Sprintf("ESIC monthly contribution upload for %s, wage month %s (%d insured person(s)); save as .xls before upload", c.req.Location.Name, c.req.Return.Period, count), count, data)
	code := ""
	if c.req.Location.Registrations != nil {
		code = strings.TrimSpace(c.req.Location.Registrations["esi_code"])
	}
	if code == "" {
		c.datasetWarning("esi_code", "RET_ESI_MISSING", "loc.registrations.esi_code", "The location has no ESI code; the statement's 'ESI Code No.' is blank.", engineering(""))
	}
	cols := make([]tableCol, 9)
	for i := range cols {
		cols[i] = tableCol{Col: i + 1, Numeric: i == 0 || i == 3 || i == 4 || i == 7 || i == 8}
	}
	return c.templateFile(ctx, tmplESIMC, "ESIC_MC_statement_"+c.req.Return.Period+"_"+slug(c.req.Location.Name)+".xlsx", "statement_xlsx", "",
		"Member-wise statement in the owner's K-ESI-MC template (portal columns 2-7 plus computed contributions for reconciliation)", count,
		[]cellVal{{Cell: "G8", Value: periodText(c.req.Return.Period)}, {Cell: "G9", Value: code}}, &tableReq{StartRow: 11, Columns: cols, Rows: tmplRows})
}

// esiNothingToFile explains an ESIC month with no insured person to upload.
// Nothing is written then (an upload needs at least one IP line), so the
// return is blocked; the reason must say why (AI-T-01, sweep 2bcae11: every
// finding was informational, so the user saw "blocked" with no reason).
func (c *run) esiNothingToFile(ceilP compliance.Param) {
	above, withheld := 0, 0
	for _, l := range c.res.Lines {
		switch {
		case len(l.Blocked) > 0:
			withheld++
		case !l.Included:
			above++
		}
	}
	switch {
	case withheld > 0:
		c.finding("RET_ESI_NOTHING_TO_FILE", "error", true, "", "lines", fmt.Sprintf("%d withheld, %d above the ceiling", withheld, above), "at least one insured person",
			fmt.Sprintf("No ESIC upload was produced: %d member line(s) are withheld (see the findings for each) and %d employee(s) are above the ESI wage ceiling %s. Fix the withheld lines and generate again.", withheld, above, ceilP.Value), ceilP.Provenance)
	case above > 0:
		c.finding("RET_ESI_NOTHING_TO_FILE", "error", true, "", "gross", fmt.Sprintf("%d employee(s) above the ceiling", above), "≤ "+ceilP.Value,
			fmt.Sprintf("No ESIC upload was produced: all %d employee(s) at this location have ESI wages above the ceiling %s for %s and none was covered earlier in the contribution period, so there is no insured person to include. If someone should be covered, check their gross and excluded earnings.", above, ceilP.Value, c.req.Return.Period), ceilP.Provenance)
	}
}
