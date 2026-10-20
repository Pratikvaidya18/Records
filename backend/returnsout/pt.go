// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package returnsout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"interim-registers/compliance"
	"interim-registers/render"
	"interim-registers/workforce"
)

// PT statement columns. Computed values travel to the statutory renderer in
// copies of the month records under these keys; the stored dataset is never
// changed.
const (
	ptSlabKey     = "pt_slab_amount"
	ptDeductedKey = "pt"
)

// ptEntry is the statement layout handed to the statutory renderer, so the
// statement has the same visual style as the registers in a bundle.
func ptEntry(state string, p compliance.Param) workforce.FormatEntry {
	col := func(n int, label, binding string) workforce.Column {
		return workforce.Column{Key: fmt.Sprintf("c%02d", n), Label: label, Number: fmt.Sprintf("(%d)", n), Binding: binding, Confidence: 1}
	}
	return workforce.FormatEntry{
		ID:       "records-pt-statement-" + strings.ToLower(strings.ReplaceAll(state, " ", "-")),
		Act:      "Professional tax (" + state + ")",
		ActCode:  "pt",
		State:    state,
		FormCode: "PT statement",
		Title:    "Monthly statement of professional tax on salaries",
		RuleRef:  "Slab: params pt.slabs[" + state + "] from " + p.EffectiveFrom,
		Regime:   "pre_code",
		Kind:     "statement", Frequency: "monthly", Language: "en",
		EstTypes: []string{"shop", "commercial", "factory", "contractor_site", "bocw_site"}, Inspections: []string{"pt"},
		Source: workforce.FormatSource{Type: "researched", Origin: "researched_official", Cite: provPTStatement.Source},
		Columns: []workforce.Column{
			col(1, "Sl. No.", "calc.serial"),
			col(2, "Employee code", "emp.code"),
			col(3, "Name of employee", "emp.name"),
			col(4, "Gender", "emp.gender"),
			col(5, "Gross salary for the month (Rs)", "month.gross"),
			col(6, "PT payable as per slab (Rs)", "deduct."+ptSlabKey),
			col(7, "PT deducted as per payroll (Rs)", "deduct."+ptDeductedKey),
			col(8, "Slab applied / remarks", "month.remarks"),
		},
		HeaderFields: []workforce.HeaderField{
			{Label: "Name of employer", Binding: "org.name"},
			{Label: "Establishment / location", Binding: "loc.name_address"},
			{Label: "PT registration (employer)", Binding: "loc.registrations.pt_registration"},
			{Label: "Month", Binding: "calc.period"},
		},
		TitleLines:  []string{"Statement of professional tax on salaries — " + state, workforce.ReturnOutputNote},
		FooterLines: []string{"Blank amounts are facts not supplied; they were not assumed.", "Signature of employer"},
		Orientation: "landscape",
		Status:      "binding_reviewed",
		Notes:       []string{"Generated statement (Records); not a prescribed state form."},
	}
}

func slabText(p compliance.Param, gender string, wage *big.Rat, month string) string {
	for _, s := range p.Slabs {
		if s.Gender != "" && s.Gender != gender {
			continue
		}
		if wage.Cmp(compliance.MustDec(s.Min)) < 0 {
			continue
		}
		if s.Max != "" && wage.Cmp(compliance.MustDec(s.Max)) > 0 {
			continue
		}
		band := "Rs " + s.Min + " and above"
		if s.Max != "" {
			band = "Rs " + s.Min + " – " + s.Max
		}
		if s.Gender != "" {
			band = map[string]string{"M": "men", "F": "women"}[s.Gender] + ", " + band
		}
		if _, ok := s.MonthAmounts[month]; ok {
			band += " (month " + month + " amount)"
		}
		return band
	}
	return ""
}

func (c *run) pt(ctx context.Context, state string) error {
	reg := c.g.reg
	c.res.FormatTitle = "Professional tax monthly statement — " + state + " (PDF and XLSX)"
	if c.req.Location.State != state {
		return &workforce.ReturnRequestError{Code: "state_mismatch", Msg: "the return item's rule is for " + state + " but the location is in " + c.req.Location.State}
	}
	p, ok := reg.Lookup("pt.slabs", state, "", c.first)
	if !ok {
		c.finding("RET_PT_PARAMS", "critical", true, "", "pt.slabs", "", "slab in force", fmt.Sprintf("No sourced %s professional tax slab is in force on %s; the statement was not generated.", state, c.first), engineering(""))
		return nil
	}
	c.use(p)
	slabJSON, _ := json.Marshal(p.Slabs)
	c.rule("statement", "One row per employee month at the location; landscape statement rendered by the statutory renderer (PDF + XLSX).", provPTStatement)
	c.rule("pt_payable", "Slab amount for the month's gross salary (and gender where the slab is gendered): "+string(slabJSON), p.Provenance)
	c.rule("pt_deducted", "deductions.pt as supplied; blank when not supplied.", engineering("Shown for reconciliation; never defaulted."))
	month := c.req.Return.Period[5:7]
	var emps []workforce.Employee
	var months []workforce.MonthRecord
	total := new(big.Rat)
	count := 0
	groups := map[string]*ptGroup{}
	var order []string
	for _, m := range c.recs {
		emp := c.emps[m.EmployeeCode]
		cp := *m
		cp.Earnings = map[string]string{}
		cp.Deductions = map[string]string{}
		if v := m.Deductions["pt"]; strings.TrimSpace(v) != "" {
			cp.Deductions[ptDeductedKey] = v
		}
		cp.Attendance, cp.Fines, cp.Damages, cp.Advances, cp.LeaveDays = nil, nil, nil, nil, nil
		line := workforce.ReturnMemberLine{Employee: m.EmployeeCode, Values: map[string]string{}}
		var reasons []string
		block := func(field, observed, expected, reason string) {
			reasons = append(reasons, reason)
			c.finding("RET_PT_MEMBER_WITHHELD", "error", true, m.EmployeeCode, field, observed, expected, "PT not computed: "+reason, p.Provenance)
		}
		if emp == nil {
			block("employee_code", m.EmployeeCode, "code in Employees", "employee is not in the Employees list")
			emps = append(emps, workforce.Employee{Code: m.EmployeeCode})
		} else {
			line.Name = emp.Name
			emps = append(emps, *emp)
		}
		g, okG, errG := dec(m.Gross)
		gender := ""
		if emp != nil {
			gender = ptGender(emp.Gender)
		}
		switch {
		case errG != nil:
			block("gross", m.Gross, "plain decimal", "gross is not a plain decimal number")
		case !okG:
			block("gross", "(blank)", "gross salary", "gross salary not supplied")
		}
		var amt *big.Rat
		if len(reasons) == 0 {
			var ok bool
			amt, ok = compliance.SlabAmount(p, g, gender, month)
			switch {
			case ok:
			case ptGendered(p) && gender != "M" && gender != "F":
				block("emp.gender", gender, "M or F", "the "+state+" slab depends on gender and the employee's gender is not M or F")
			default:
				block("gross", compliance.Money(g), "a salary within a "+state+" slab", "no "+state+" slab in force covers a gross salary of "+compliance.Money(g))
			}
		}
		if len(reasons) > 0 {
			cp.Remarks = "Not computed: " + strings.Join(reasons, "; ")
			line.Blocked = reasons
		} else {
			cp.Deductions[ptSlabKey] = compliance.Money(amt)
			cp.Remarks = slabText(p, gender, g, month)
			line.Included = true
			line.Values = map[string]string{"gross": compliance.Money(g), "pt_payable": compliance.Money(amt), "pt_deducted": cp.Deductions[ptDeductedKey], "slab": cp.Remarks}
			total.Add(total, amt)
			count++
			gk := cp.Remarks
			gr := groups[gk]
			if gr == nil {
				gr = &ptGroup{slab: gk, rate: amt, deducted: new(big.Rat), allDeducted: true}
				groups[gk] = gr
				order = append(order, gk)
			}
			gr.n++
			if d, okD, errD := dec(m.Deductions["pt"]); errD == nil && okD {
				gr.deducted.Add(gr.deducted, d)
			} else {
				gr.allDeducted = false
			}
			if d, okD, errD := dec(m.Deductions["pt"]); errD == nil && okD && d.Cmp(amt) != 0 {
				c.finding("RET_PT_PAYROLL_DIFF", "warning", false, m.EmployeeCode, "deduct.pt", compliance.Money(d), compliance.Money(amt),
					fmt.Sprintf("Payroll PT %s differs from the %s slab amount %s for gross %s.", compliance.Money(d), state, compliance.Money(amt), compliance.Money(g)), p.Provenance)
			} else if errD == nil && !okD && amt.Sign() > 0 {
				c.finding("RET_PT_PAYROLL_DIFF", "warning", false, m.EmployeeCode, "deduct.pt", "(blank)", compliance.Money(amt), "PT deduction not supplied; the slab requires "+compliance.Money(amt)+".", p.Provenance)
			}
		}
		months = append(months, cp)
		c.res.Lines = append(c.res.Lines, line)
	}
	c.res.Totals["members"] = fmt.Sprint(len(c.recs))
	c.res.Totals["members_computed"] = fmt.Sprint(count)
	c.res.Totals["pt_payable"] = compliance.Money(total)
	if count == 0 {
		return nil
	}
	if count < len(c.recs) {
		c.finding("RET_PT_TOTAL_PARTIAL", "warning", false, "", "pt_payable", compliance.Money(total), "", fmt.Sprintf("Total PT payable %s covers %d of %d employees; the statement's total row is withheld until every row is computed.", compliance.Money(total), count, len(c.recs)), p.Provenance)
	}
	if c.g.rend == nil {
		return fmt.Errorf("returnsout: no statement renderer configured")
	}
	res, err := c.g.rend.Render(ctx, workforce.RenderRequest{
		Entry: ptEntry(state, p), Org: c.req.Org, Location: c.req.Location, Period: c.req.Return.Period,
		Employees: emps, Months: months, Watermark: true,
		Status: "Prepared from your data for upload · not filed · verify before submission", PreparedAt: c.req.PreparedAt,
	})
	base := fmt.Sprintf("PT_%s_%s_%s", strings.ReplaceAll(state, " ", ""), c.req.Return.Period, slug(c.req.Location.Name))
	// A statement the renderer refuses (a value it cannot print exactly, a
	// character no pinned font covers, no PDF engine) is a named finding: the
	// slab-wise statement does not need the renderer and is still produced.
	var be *render.BlockedError
	if errors.As(err, &be) {
		c.ptBlocked(be)
		return c.ptTemplate(ctx, state, base, groups, order, count == len(c.recs), total)
	}
	if err != nil {
		return fmt.Errorf("rendering the PT statement: %w", err)
	}
	if res == nil || len(res.PDF) == 0 {
		return fmt.Errorf("rendering the PT statement: empty PDF")
	}
	if err := c.ptTemplate(ctx, state, base, groups, order, count == len(c.recs), total); err != nil {
		return err
	}
	c.addFile(base+".pdf", "application/pdf", "statement", "", fmt.Sprintf("%s professional tax statement for %s, %s (%d employee(s))", state, c.req.Location.Name, c.req.Return.Period, len(c.recs)), count, res.PDF)
	if len(res.XLSX) > 0 {
		c.addFile(base+".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "statement_xlsx", "", "Same statement as an Excel workbook", count, res.XLSX)
	}
	return nil
}

type ptGroup struct {
	slab        string
	rate        *big.Rat
	n           int
	deducted    *big.Rat
	allDeducted bool
}

// ptTemplate fills the owner's slab-wise K-PT-STMT statement.
func (c *run) ptTemplate(ctx context.Context, state, base string, groups map[string]*ptGroup, order []string, complete bool, total *big.Rat) error {
	var rows [][]string
	for _, k := range order {
		g := groups[k]
		deductible := new(big.Rat).Mul(g.rate, big.NewRat(int64(g.n), 1))
		ded, diff := "", ""
		if g.allDeducted {
			ded = compliance.Money(g.deducted)
			diff = compliance.Money(new(big.Rat).Sub(g.deducted, deductible))
		}
		rows = append(rows, []string{g.slab, compliance.Money(g.rate), fmt.Sprint(g.n), compliance.Money(deductible), ded, diff})
	}
	totalS := ""
	if complete {
		totalS = compliance.Money(total)
	}
	reg := ""
	if c.req.Location.Registrations != nil {
		reg = strings.TrimSpace(c.req.Location.Registrations["pt_registration"])
	}
	if reg == "" {
		c.datasetWarning("pt_registration", "RET_PT_MISSING", "loc.registrations.pt_registration", "The location has no PT registration number; the statement's registration cell is blank.", engineering(""))
	}
	cols := []tableCol{{1, false}, {2, true}, {3, true}, {4, true}, {5, true}, {6, true}}
	return c.templateFile(ctx, tmplPTStmt, base+"_slabwise.xlsx", "statement_xlsx", "",
		"Slab-wise PT statement in the owner's K-PT-STMT template (tax deductible computed; tax deducted from payroll)", len(rows),
		[]cellVal{{Cell: "E8", Value: state}, {Cell: "E9", Value: reg}, {Cell: "E10", Value: periodText(c.req.Return.Period)},
			{Cell: "E20", Value: totalS, Numeric: true, AfterTable: true}}, &tableReq{StartRow: 12, Columns: cols, Rows: rows})
}

// ptGender reads the common spellings of the two genders the gendered slabs
// name; anything else is kept as given so the finding shows what was supplied.
func ptGender(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "M", "MALE":
		return "M"
	case "F", "FEMALE":
		return "F"
	}
	return strings.TrimSpace(v)
}

func ptGendered(p compliance.Param) bool {
	for _, s := range p.Slabs {
		if s.Gender != "" {
			return true
		}
	}
	return false
}

// ptBlocked records each renderer blocker as a blocking finding.
func (c *run) ptBlocked(be *render.BlockedError) {
	for _, b := range be.Blockers {
		c.finding("RET_PT_STATEMENT_BLOCKED", "error", true, "", b.Field, b.Code, "", "The PT statement PDF was not produced: "+b.Message+" ("+b.Code+"). The slab-wise statement is still provided.",
			engineering("The statutory renderer refuses values it cannot print exactly rather than altering them."))
	}
}
