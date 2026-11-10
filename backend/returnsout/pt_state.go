package returnsout

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// Professional tax deduction statement for any state without a researched
// PT generator (rule key pt_state). Karnataka and Maharashtra keep their own
// slab statements (pt.go). The statement lists, per employee, the gross
// wages and the PT deducted exactly as the client's wage rows carry them:
// Records holds no sourced slab for these states, so nothing is computed
// against a slab and no statutory text, form number or due date is added.

const ptStateRule = "pt_state"

// ptStateLabel says what the document is, on every page and in the files.
const ptStateLabel = "Statement prepared from client data; not a government form."

func ptStateTitle(state string, months []string) string {
	return "Professional Tax deduction statement — " + state + " — " + periodRangeText(months)
}

func periodRangeText(months []string) string {
	if len(months) == 0 {
		return ""
	}
	if len(months) == 1 {
		return periodText(months[0])
	}
	return periodText(months[0]) + " to " + periodText(months[len(months)-1])
}

// WageMonths reports the wage months a return item's file is computed
// from: the PT deduction statement reads them from the pack row (a due-month
// calendar item covers the month before); every other item covers its
// period. The platform uses it to pick the dataset that holds those months.
func (g *Generator) WageMonths(item workforce.ReturnDue) []string {
	if k, ok := g.RuleKey(item); ok && k == ptStateRule {
		if b, ok := compliance.PTStatementFor(item); ok {
			return b.Months
		}
	}
	return []string{item.Period}
}

func ptStateEntry(state string, months []string, b compliance.PTStatementBasis) workforce.FormatEntry {
	col := func(n int, label, binding string) workforce.Column {
		return workforce.Column{Key: fmt.Sprintf("c%02d", n), Label: label, Number: fmt.Sprintf("(%d)", n), Binding: binding, Confidence: 1}
	}
	grossLabel, ptLabel := "Gross wages for the month (Rs)", "PT deducted (Rs)"
	header := []workforce.HeaderField{
		{Label: "Name of employer", Binding: "org.name"},
		{Label: "Establishment / location", Binding: "loc.name_address"},
		{Label: "PT registration (employer)", Binding: "loc.registrations.pt_registration"},
		{Label: "State", Binding: "loc.state"},
	}
	if len(months) == 1 {
		header = append(header, workforce.HeaderField{Label: "Wage month", Binding: "calc.period"})
	} else {
		grossLabel, ptLabel = "Gross wages for the period (Rs)", "PT deducted in the period (Rs)"
	}
	title := ptStateTitle(state, months)
	titleLines := []string{title, ptStateLabel}
	if len(months) > 1 {
		titleLines = append(titleLines, "Wage period: "+periodRangeText(months)+" ("+b.Cycle+")")
	}
	titleLines = append(titleLines, workforce.ReturnOutputNote)
	footer := []string{"PT deducted is as recorded in the client's wage rows; Records did not compute or check it against a slab.",
		"Blank amounts are facts not supplied; they were not assumed."}
	if b.Assumed {
		footer = append(footer, "Wage month read from the due date of the owner's calendar entry (the month before); confirm before use.")
	}
	footer = append(footer, "Signature of employer")
	return workforce.FormatEntry{
		ID:       "records-pt-deduction-statement-" + strings.ToLower(strings.ReplaceAll(state, " ", "-")),
		Act:      "Professional tax (" + state + ")",
		ActCode:  "pt",
		State:    state,
		FormCode: "PT deduction statement",
		Title:    title,
		Regime:   "pre_code",
		Kind:     "statement", Frequency: b.Cycle, Language: "en",
		EstTypes: []string{"shop", "commercial", "factory", "contractor_site", "bocw_site"}, Inspections: []string{"pt"},
		Source: workforce.FormatSource{Type: "researched", Origin: "researched_official", Cite: provPTStateStatement.Source},
		Columns: []workforce.Column{
			col(1, "Sl. No.", "calc.serial"),
			col(2, "Employee code", "emp.code"),
			col(3, "Name of employee", "emp.name"),
			col(4, grossLabel, "month.gross"),
			col(5, ptLabel, "deduct."+ptDeductedKey),
			col(6, "Remarks", "month.remarks"),
		},
		HeaderFields: header,
		TitleLines:   titleLines,
		FooterLines:  footer,
		Orientation:  "landscape",
		Status:       "binding_reviewed",
		Notes:        []string{"Generated statement (Records); " + ptStateLabel},
	}
}

// ptNotLevied answers a pt_state request for a state and period the repo's
// rule data records as having no professional tax.
func (c *run) ptNotLevied(reason string, prov workforce.Provenance) {
	c.res.FormatTitle = "Professional Tax deduction statement — " + c.req.Location.State + " (no PT in this state)"
	c.finding("RET_PT_NOT_LEVIED", "critical", true, "", "loc.state", c.req.Location.State, "a state that levies professional tax",
		"No PT in this state for this period: "+reason+" No statement was generated.", prov)
}

type ptStateRow struct {
	code        string
	months      []string
	gross       *big.Rat
	grossOK     bool
	pt          *big.Rat
	ptMonths    int
	reasons     []string
	grossIssues []string
}

func (c *run) ptState(ctx context.Context, b compliance.PTStatementBasis) error {
	state := b.State
	months := b.Months
	c.res.FormatTitle = ptStateTitle(state, months) + " (PDF and XLSX)"
	c.rule("statement", "One row per employee with a wage row at the location in the wage month(s); landscape statement rendered by the statutory renderer (PDF + XLSX). "+ptStateLabel, provPTStateStatement)
	c.rule("wage_months", b.Reading, b.Source)
	c.rule("pt_deducted", "deductions.pt as supplied in the wage rows (summed over the wage months of a multi-month cycle); blank when not supplied. Zero is a supplied value.", engineering("Never defaulted or computed: Records holds no sourced "+state+" slab."))
	c.rule("gross", "month.gross as supplied (summed over the wage months of a multi-month cycle); blank when not supplied.", engineering(""))
	if b.Assumed {
		c.finding("RET_PT_WAGE_MONTH_ASSUMED", "warning", false, "", "period", c.req.Return.Period, "", b.Reading, b.Source)
	}
	if len(c.recs) == 0 {
		return nil
	}
	if !hasKey(c.recs, deductions, "pt") {
		c.finding("RET_PT_COLUMN_MISSING", "critical", true, "", "deductions.pt", "(no value in any wage row)", "PT deducted per employee",
			fmt.Sprintf("None of the %d wage row(s) for %s in %s carries a PT deduction. Map the payroll's professional tax column on upload; Records does not compute %s PT (no sourced slab). No statement was generated.",
				len(c.recs), c.req.Location.Name, periodRangeText(months), state), engineering(""))
		return nil
	}
	inMonths := map[string]bool{}
	for _, m := range months {
		inMonths[m] = true
	}
	rows := map[string]*ptStateRow{}
	var order []string
	for _, m := range c.recs {
		r := rows[m.EmployeeCode]
		if r == nil {
			r = &ptStateRow{code: m.EmployeeCode, gross: new(big.Rat), grossOK: true, pt: new(big.Rat)}
			rows[m.EmployeeCode] = r
			order = append(order, m.EmployeeCode)
		}
		r.months = append(r.months, m.Period)
		g, okG, errG := dec(m.Gross)
		switch {
		case errG != nil:
			r.grossOK = false
			r.grossIssues = append(r.grossIssues, fmt.Sprintf("gross %q for %s is not a plain decimal", m.Gross, periodText(m.Period)))
		case !okG:
			r.grossOK = false
			r.grossIssues = append(r.grossIssues, "gross not supplied for "+periodText(m.Period))
		default:
			r.gross.Add(r.gross, g)
		}
		d, okD, errD := dec(m.Deductions["pt"])
		switch {
		case errD != nil:
			r.reasons = append(r.reasons, fmt.Sprintf("PT deduction %q for %s is not a plain decimal number", m.Deductions["pt"], periodText(m.Period)))
		case okD:
			r.pt.Add(r.pt, d)
			r.ptMonths++
		}
	}
	sort.Strings(order)
	var emps []workforce.Employee
	var out []workforce.MonthRecord
	total, grossTotal := new(big.Rat), new(big.Rat)
	included, grossAll := 0, true
	for _, code := range order {
		r := rows[code]
		emp := c.emps[code]
		line := workforce.ReturnMemberLine{Employee: code, Values: map[string]string{}}
		var remarks []string
		if emp == nil {
			c.finding("RET_PT_UNKNOWN_EMPLOYEE", "warning", false, code, "employee_code", code, "code in Employees",
				"The wage row's employee code is not in the Employees list; the row is listed with the code only.", engineering(""))
			emps = append(emps, workforce.Employee{Code: code, LocationID: c.req.Location.ID})
			remarks = append(remarks, "not in the Employees list")
		} else {
			line.Name = emp.Name
			emps = append(emps, *emp)
		}
		rec := workforce.MonthRecord{EmployeeCode: code, LocationID: c.req.Location.ID, Period: months[len(months)-1],
			Earnings: map[string]string{}, Deductions: map[string]string{}}
		if r.grossOK {
			rec.Gross = compliance.Money(r.gross)
			line.Values["gross"] = rec.Gross
			grossTotal.Add(grossTotal, r.gross)
		} else {
			grossAll = false
			c.finding("RET_PT_GROSS_MISSING", "warning", false, code, "gross", "", "gross wages",
				"Gross wages left blank on the statement: "+strings.Join(r.grossIssues, "; ")+".", engineering(""))
			remarks = append(remarks, "gross not supplied")
		}
		if len(months) > 1 {
			line.Values["wage_months"] = strings.Join(r.months, ",")
			remarks = append(remarks, fmt.Sprintf("wage rows for %d of %d months", len(r.months), len(months)))
		}
		switch {
		case len(r.reasons) > 0:
			line.Blocked = r.reasons
			remarks = append(remarks, "PT withheld: "+strings.Join(r.reasons, "; "))
			c.finding("RET_PT_MEMBER_WITHHELD", "error", true, code, "deductions.pt", "", "plain decimal", "PT line withheld: "+strings.Join(r.reasons, "; "), engineering(""))
		case r.ptMonths == 0:
			line.Blocked = []string{"PT deduction not supplied"}
			remarks = append(remarks, "PT deduction not supplied")
			c.finding("RET_PT_MEMBER_WITHHELD", "error", true, code, "deductions.pt", "(blank)", "PT deducted as per payroll",
				"PT deduction not supplied in the wage row; the amount is left blank, not assumed to be zero.", engineering(""))
		default:
			rec.Deductions[ptDeductedKey] = compliance.Money(r.pt)
			line.Included = true
			line.Values["pt_deducted"] = rec.Deductions[ptDeductedKey]
			total.Add(total, r.pt)
			included++
			if r.ptMonths < len(r.months) {
				remarks = append(remarks, fmt.Sprintf("PT supplied for %d of %d wage rows", r.ptMonths, len(r.months)))
				c.finding("RET_PT_MONTHS_PARTIAL", "warning", false, code, "deductions.pt", fmt.Sprint(r.ptMonths), fmt.Sprint(len(r.months)),
					fmt.Sprintf("PT deduction supplied for %d of the employee's %d wage rows in the period; the statement shows the sum of the supplied values.", r.ptMonths, len(r.months)), engineering(""))
			}
		}
		rec.Remarks = strings.Join(remarks, "; ")
		out = append(out, rec)
		c.res.Lines = append(c.res.Lines, line)
	}
	// Employees of the location with no wage row in the period are not listed.
	var absent []string
	for i := range c.req.Dataset.Employees {
		e := &c.req.Dataset.Employees[i]
		if e.LocationID != c.req.Location.ID || rows[e.Code] != nil || e.Code == "" {
			continue
		}
		if e.DOL != "" && e.DOL < c.first || e.DOJ != "" && e.DOJ > c.last {
			continue
		}
		absent = append(absent, e.Code)
	}
	if len(absent) > 0 {
		sort.Strings(absent)
		shown := absent
		if len(shown) > 10 {
			shown = shown[:10]
		}
		more := ""
		if len(absent) > 10 {
			more = fmt.Sprintf(" and %d more", len(absent)-10)
		}
		c.finding("RET_PT_NO_WAGE_ROW", "warning", false, "", "employee_code", fmt.Sprint(len(absent)), "",
			fmt.Sprintf("%d employee(s) of %s have no wage row for %s and are not on the statement: %s%s.", len(absent), c.req.Location.Name, periodRangeText(months), strings.Join(shown, ", "), more), engineering(""))
	}
	c.res.Totals["members"] = fmt.Sprint(len(order))
	c.res.Totals["members_with_pt"] = fmt.Sprint(included)
	if included == len(order) {
		c.res.Totals["pt_deducted"] = compliance.Money(total)
	} else {
		c.finding("RET_PT_TOTAL_PARTIAL", "warning", false, "", "pt_deducted", compliance.Money(total), "",
			fmt.Sprintf("PT deducted %s covers %d of %d employees; the statement's total is withheld until every row has its PT deduction.", compliance.Money(total), included, len(order)), engineering(""))
	}
	if grossAll {
		c.res.Totals["gross"] = compliance.Money(grossTotal)
	}
	reg := ""
	if c.req.Location.Registrations != nil {
		reg = strings.TrimSpace(c.req.Location.Registrations["pt_registration"])
	}
	if reg == "" {
		c.datasetWarning("pt_registration", "RET_PT_MISSING", "loc.registrations.pt_registration", "The location has no PT registration number; the statement's registration cell is blank.", engineering(""))
	}
	if c.g.rend == nil {
		return fmt.Errorf("returnsout: no statement renderer configured")
	}
	res, err := c.g.rend.Render(ctx, workforce.RenderRequest{
		Entry: ptStateEntry(state, months, b), Org: c.req.Org, Location: c.req.Location, Period: months[len(months)-1],
		Employees: emps, Months: out, Watermark: true,
		Status: "Prepared from client data · not a government form · not filed · verify before submission", PreparedAt: c.req.PreparedAt,
	})
	if err != nil {
		return fmt.Errorf("rendering the PT deduction statement: %w", err)
	}
	if res == nil || len(res.PDF) == 0 {
		return fmt.Errorf("rendering the PT deduction statement: empty PDF")
	}
	per := months[0]
	if len(months) > 1 {
		per += "_to_" + months[len(months)-1]
	}
	base := fmt.Sprintf("PT_%s_%s_%s", strings.ReplaceAll(state, " ", ""), per, slug(c.req.Location.Name))
	c.addFile(base+".pdf", "application/pdf", "statement", "", fmt.Sprintf("%s — %s (%d employee(s)). %s", ptStateTitle(state, months), c.req.Location.Name, len(order), ptStateLabel), len(order), res.PDF)
	if len(res.XLSX) > 0 {
		c.addFile(base+".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "statement_xlsx", "", "Same statement as an Excel workbook", len(order), res.XLSX)
	}
	return nil
}
