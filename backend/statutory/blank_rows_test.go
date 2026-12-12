package statutory

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// A register whose own filter leaves nobody (a register of women employees
// when the file has no woman) states that, instead of printing a header over
// an empty grid with nothing to say why.
func TestRegisterWithNobodyQualifyingSaysSo(t *testing.T) {
	entry := workforce.FormatEntry{ID: "t-women", ActCode: "se", State: "Karnataka", FormCode: "Form W", Title: "Register of women employees",
		Regime: "pre_code", Kind: "register", Language: "en",
		Columns: []workforce.Column{
			{Key: "c01", Label: "S.No", Binding: "calc.serial", Col: 1},
			{Key: "c02", Label: "Name", Binding: "emp.name", Col: 2},
			{Key: "c03", Label: "Gross", Binding: "month.gross", Col: 3},
		}}
	req := syntheticRequest(entry)
	for i := range req.Employees {
		req.Employees[i].Gender = "M"
	}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Rows) != 0 {
		t.Fatalf("rows %d, want none (no woman in the data)", len(m.Rows))
	}
	if !strings.Contains(m.EmptyNote, "No woman employee") {
		t.Fatalf("empty women register has no note: %q", m.EmptyNote)
	}
}
