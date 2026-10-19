package returnsout

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// lwf fills the owner's K-LWF-STMT statement for a half-yearly (Maharashtra)
// or annual (Karnataka) contribution period ending in the return's month.
func (c *run) lwf(ctx context.Context, state string) error {
	reg := c.g.reg
	c.res.FormatTitle = "Labour welfare fund contribution statement — " + state + " (owner template)"
	if c.req.Location.State != state {
		return &workforce.ReturnRequestError{Code: "state_mismatch", Msg: "the return item's rule is for " + state + " but the location is in " + c.req.Location.State}
	}
	ee, okE := reg.Lookup("lwf.employee_contribution", state, "", c.last)
	er, okR := reg.Lookup("lwf.employer_contribution", state, "", c.last)
	if !okE || !okR {
		c.finding("RET_LWF_RATES", "critical", true, "", "lwf rates", "", "sourced employee and employer contribution", fmt.Sprintf("No %s LWF contribution rates are recorded in the parameters for %s; the statement was not generated (amounts are never assumed).", state, c.req.Return.Period), engineering("The owner's pack gives no "+state+" amounts."))
		return nil
	}
	c.use(ee)
	c.use(er)
	c.rule("contributions", fmt.Sprintf("Per liable employee: employee Rs %s, employer Rs %s for the contribution period.", ee.Value, er.Value), ee.Provenance)
	c.rule("liable employees", "Employees with a month record for the period's last month at the location who had not left before its last day.", engineering("Exclusions by category (e.g. managerial/supervisory) are not modelled."))
	c.finding("RET_LWF_EXCLUSIONS", "warning", false, "", "employees", "", "", "Every employee on the period's last month record is counted; statutory exclusions (for example managerial or supervisory staff) are not modelled. Remove excluded employees before filing.", ee.Provenance)
	eeAmt, erAmt := compliance.MustDec(ee.Value), compliance.MustDec(er.Value)
	n := 0
	for _, m := range c.recs {
		emp := c.emps[m.EmployeeCode]
		line := workforce.ReturnMemberLine{Employee: m.EmployeeCode, Values: map[string]string{}}
		if emp != nil {
			line.Name = emp.Name
			if dol := strings.TrimSpace(emp.DOL); validDate(dol) && dol < c.last {
				line.Notes = []string{"left on " + dol + ", before the end of the contribution period: not counted"}
				c.res.Lines = append(c.res.Lines, line)
				continue
			}
		}
		n++
		line.Included = true
		line.Values = map[string]string{"employee_contribution": compliance.Money(eeAmt), "employer_contribution": compliance.Money(erAmt)}
		if d, ok, err := dec(m.Deductions["lwf"]); err == nil && ok && d.Cmp(eeAmt) != 0 {
			c.finding("RET_LWF_PAYROLL_DIFF", "warning", false, m.EmployeeCode, "deduct.lwf", compliance.Money(d), compliance.Money(eeAmt), "Payroll LWF deduction differs from the employee contribution "+compliance.Money(eeAmt)+".", ee.Provenance)
		}
		c.res.Lines = append(c.res.Lines, line)
	}
	cnt := big.NewRat(int64(n), 1)
	totEE, totER := new(big.Rat).Mul(cnt, eeAmt), new(big.Rat).Mul(cnt, erAmt)
	c.res.Totals["employees_liable"] = fmt.Sprint(n)
	c.res.Totals["employee_contribution"] = compliance.Money(totEE)
	c.res.Totals["employer_contribution"] = compliance.Money(totER)
	c.res.Totals["total_contribution"] = compliance.Money(new(big.Rat).Add(totEE, totER))
	if n == 0 {
		return nil
	}
	period := ""
	switch c.req.Return.Period[5:] {
	case "06":
		period = "January–June " + c.req.Return.Period[:4]
	case "12":
		if state == "Karnataka" {
			period = "Calendar year " + c.req.Return.Period[:4]
		} else {
			period = "July–December " + c.req.Return.Period[:4]
		}
	default:
		period = periodText(c.req.Return.Period)
	}
	return c.templateFile(ctx, tmplLWFStmt, fmt.Sprintf("LWF_%s_%s_%s.xlsx", state, c.req.Return.Period, slug(c.req.Location.Name)), "statement_xlsx", "",
		fmt.Sprintf("%s LWF contribution statement for %s (%d employee(s)) in the owner's K-LWF-STMT template", state, period, n), n,
		[]cellVal{
			{Cell: "E8", Value: state}, {Cell: "E9", Value: period}, {Cell: "E10", Value: fmt.Sprint(n), Numeric: true},
			{Cell: "E11", Value: compliance.Money(totEE), Numeric: true}, {Cell: "E12", Value: compliance.Money(totER), Numeric: true},
			{Cell: "E13", Value: compliance.Money(new(big.Rat).Add(totEE, totER)), Numeric: true},
			{Cell: "E14", Value: fmt.Sprintf("Rs %s employee + Rs %s employer per employee (params lwf.*[%s] from %s; %s)", ee.Value, er.Value, state, ee.EffectiveFrom, ee.Provenance.Status)},
		}, nil)
}
