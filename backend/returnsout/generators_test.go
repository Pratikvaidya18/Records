package returnsout

import (
	"context"
	"reflect"
	"testing"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// TestGeneratorsTableMatchesFormerCode locks generators.v1.json to the
// formatByRule map, switch and LWF period text that were in Go at e683c0d.
func TestGeneratorsTableMatchesFormerCode(t *testing.T) {
	want := map[string]GeneratorSpec{
		"pf_ecr":          {RuleKey: "pf_ecr", Format: "epf_ecr_2_0", Kind: "ecr"},
		"esi":             {RuleKey: "esi", Format: "esic_mc_upload", Kind: "esic"},
		"pt_karnataka":    {RuleKey: "pt_karnataka", Format: "pt_statement_karnataka", Kind: "pt", State: "Karnataka"},
		"pt_maharashtra":  {RuleKey: "pt_maharashtra", Format: "pt_statement_maharashtra", Kind: "pt", State: "Maharashtra"},
		"lwf_maharashtra": {RuleKey: "lwf_maharashtra", Format: "lwf_statement_maharashtra", Kind: "lwf", State: "Maharashtra", PeriodLabels: map[string]string{"06": "January–June", "12": "July–December"}},
		"lwf_karnataka":   {RuleKey: "lwf_karnataka", Format: "lwf_statement_karnataka", Kind: "lwf", State: "Karnataka", PeriodLabels: map[string]string{"06": "January–June", "12": "Calendar year"}},
	}
	if !reflect.DeepEqual(generatorByRule, want) {
		t.Fatalf("generators table changed:\n got %+v\nwant %+v", generatorByRule, want)
	}
	if got := SupportedRules(); !reflect.DeepEqual(got, []string{"esi", "lwf_karnataka", "lwf_maharashtra", "pf_ecr", "pt_karnataka", "pt_maharashtra"}) {
		t.Errorf("SupportedRules = %v", got)
	}
}

func TestParseGeneratorsRejectsBad(t *testing.T) {
	for _, b := range []string{`{}`, `{"version":1,"generators":[{"rule_key":"x","format":"f","kind":"nope"}]}`,
		`{"version":1,"generators":[{"rule_key":"x","format":"f","kind":"pt"}]}`,
		`{"version":1,"generators":[{"rule_key":"x","format":"f","kind":"ecr"},{"rule_key":"x","format":"g","kind":"ecr"}]}`} {
		if _, err := ParseGenerators([]byte(b)); err == nil {
			t.Errorf("accepted %s", b)
		}
	}
}

// TestGenerateDispatchesFromTable proves Generate picks the generator,
// state, format id and period label from the table: a new row for an
// unknown rule key routes it to the LWF generator with no code change.
func TestGenerateDispatchesFromTable(t *testing.T) {
	saved := generatorByRule
	defer func() { generatorByRule = saved }()
	m := map[string]GeneratorSpec{}
	for k, v := range saved {
		m[k] = v
	}
	m["lwf_test_rows"] = GeneratorSpec{RuleKey: "lwf_test_rows", Format: "lwf_statement_test", Kind: "lwf", State: "Maharashtra", PeriodLabels: map[string]string{"06": "TEST LABEL"}}
	generatorByRule = m

	emps := []workforce.Employee{{Code: "E1", Name: "Asha", LocationID: loc.ID}}
	months := []workforce.MonthRecord{month("E1", "2026-06", "10000.00", "", "10000.00", "30")}
	months[0].Deductions["lwf"] = "25.00"
	l := loc
	l.State = "Maharashtra"
	req := workforce.ReturnOutputRequest{
		Return:  workforce.ReturnDue{ID: compliance.ReturnID("lwf_test_rows", l.ID, "2026-06"), LocationID: l.ID, Period: "2026-06"},
		RuleKey: "lwf_test_rows", Org: workforce.Org{ID: "org_1", Name: "Synthetic Org"}, Location: l,
		Dataset: workforce.Dataset{Employees: emps, Months: months},
	}
	g, _ := gen(t)
	res, err := g.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != "lwf_statement_test" || len(res.Files) != 1 {
		t.Fatalf("format %s, %d files", res.Format, len(res.Files))
	}
	c := cells(t, res.Files[0].Data, "E8", "E9")
	if c["E8"] != "Maharashtra" || c["E9"] != "TEST LABEL 2026" {
		t.Errorf("cells %v", c)
	}
}
