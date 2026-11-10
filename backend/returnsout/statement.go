package returnsout

import (
	"context"
	"fmt"

	"interim-registers/workforce"
)

// statement produces a prepared-from-data statement for any return that has
// no specific generator. It is not the official form. It lists the employees
// and the figures the dataset holds for that place and month.
func (c *run) statement(ctx context.Context) error {
	if c.g.rend == nil {
		return fmt.Errorf("returnsout: no statement renderer configured")
	}
	col := func(n int, label, binding string) workforce.Column {
		return workforce.Column{Key: fmt.Sprintf("c%02d", n), Label: label, Number: fmt.Sprintf("(%d)", n), Binding: binding, Confidence: 1}
	}
	title := c.req.Return.Obligation
	if title == "" {
		title = "Return statement"
	}
	if c.req.Entry != nil && len(c.req.Entry.Columns) > 0 {
		entry := *c.req.Entry
		entry.TitleLines = append([]string{title, "Prepared from your data, using your published layout. Not a filing."}, entry.TitleLines...)
		return c.renderStatement(ctx, entry, title)
	}
	entry := workforce.FormatEntry{
		ID: "records-return-statement", Act: c.req.Return.Obligation, ActCode: c.req.Return.ActCode,
		State: c.req.Return.State, FormCode: "Statement", Title: title,
		Regime: "pre_code", Kind: "statement", Frequency: "monthly", Language: "en",
		Columns: []workforce.Column{
			col(1, "Sl. No.", "calc.serial"),
			col(2, "Employee code", "emp.code"),
			col(3, "Name of employee", "emp.name"),
			col(4, "Days worked", "month.days_worked"),
			col(5, "Gross wages (Rs)", "month.gross"),
			col(6, "Net paid (Rs)", "month.net"),
		},
		HeaderFields: []workforce.HeaderField{
			{Label: "Name of employer", Binding: "org.name"},
			{Label: "Establishment / location", Binding: "loc.name_address"},
			{Label: "Period", Binding: "calc.period"},
		},
		TitleLines:  []string{title, "Prepared from your data. This is not the official form and it is not a filing."},
		FooterLines: []string{"Blank amounts are facts not supplied; they were not assumed.", "Confirm against the current form before you file."},
		Orientation: "landscape",
		Notes:       []string{"Generic return statement. Confirm the official form before filing."},
	}
	emps := make([]workforce.Employee, 0, len(c.recs))
	months := make([]workforce.MonthRecord, 0, len(c.recs))
	seen := map[string]bool{}
	for _, m := range c.recs {
		months = append(months, *m)
		if e := c.emps[m.EmployeeCode]; e != nil && !seen[e.Code] {
			emps = append(emps, *e)
			seen[e.Code] = true
		}
		c.res.Lines = append(c.res.Lines, workforce.ReturnMemberLine{Employee: m.EmployeeCode, Included: true})
	}
	c.res.Totals["members"] = fmt.Sprint(len(c.recs))
	return c.renderStatement(ctx, entry, title)
}

func (c *run) renderStatement(ctx context.Context, entry workforce.FormatEntry, title string) error {
	emps := make([]workforce.Employee, 0, len(c.recs))
	months := make([]workforce.MonthRecord, 0, len(c.recs))
	seen := map[string]bool{}
	for _, m := range c.recs {
		months = append(months, *m)
		if e := c.emps[m.EmployeeCode]; e != nil && !seen[e.Code] {
			emps = append(emps, *e)
			seen[e.Code] = true
		}
	}
	res, err := c.g.rend.Render(ctx, workforce.RenderRequest{
		Entry: entry, Org: c.req.Org, Location: c.req.Location, Period: c.req.Return.Period,
		Employees: emps, Months: months, Watermark: true,
		Status: "Prepared from your data · not the official form · not filed", PreparedAt: c.req.PreparedAt,
	})
	if err != nil {
		return fmt.Errorf("rendering the return statement: %w", err)
	}
	if res == nil || len(res.PDF) == 0 {
		return fmt.Errorf("rendering the return statement: empty PDF")
	}
	base := fmt.Sprintf("Return_%s_%s", c.req.Return.Period, slug(c.req.Location.Name))
	c.addFile(base+".pdf", "application/pdf", "statement", "", fmt.Sprintf("%s for %s, %s (%d employee(s)). Prepared from your data; not the official form.", title, c.req.Location.Name, c.req.Return.Period, len(c.recs)), len(c.recs), res.PDF)
	if len(res.XLSX) > 0 {
		c.addFile(base+".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "statement_xlsx", "", "Same statement as an Excel workbook", len(c.recs), res.XLSX)
	}
	return nil
}
