package compliance

import (
	"fmt"

	"interim-registers/workforce"
)

func init() {
	// DQ-016 lists the intake notes: values the upload adjusted or could
	// not read in a column that is not structural. The file was saved; the
	// register prints. One evaluation per note keeps the count honest.
	ruleRegister("ruleDQ016", func(c *vctx, r *Rule) {
		if len(c.ds.IntakeNotes) == 0 {
			return
		}
		for _, n := range c.ds.IntakeNotes {
			where := n.Sheet
			if n.Row > 0 {
				where = fmt.Sprintf("%s row %d", n.Sheet, n.Row)
			}
			f := c.nf(r, nil, "", n.Column, where, "a value the registers can print as written", "Upload note ("+where+", "+n.Column+"): "+n.Message+".")
			c.eval(r, []workforce.Finding{f})
		}
	})
}
