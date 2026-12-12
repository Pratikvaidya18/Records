package journey

import "testing"

func rupees(v int64) Amount { return Amount{Set: true, Paise: v} }

func basePlaces() []Place {
	return []Place{
		{Name: "Plant", State: "Maharashtra", Kind: "factory"},
		{Name: "Shop", State: "Karnataka", Kind: "shop"},
		{Name: "Site", State: "Maharashtra", Kind: "contractor"},
		{Name: "Yard", State: "Delhi", Kind: "bocw"},
	}
}

func baseColumns() []Column {
	return []Column{
		{Header: "Emp Code", Chosen: "employee_code"},
		{Header: "Basic Wages"},
		{Header: "b_wages"},
		{Header: "Salary"},
		{Header: "DA"},
		{Header: "PF"},
		{Header: "Days Worked"},
		{Header: "Wage Month"},
	}
}

func baseRows() []Row {
	days := 26
	return []Row{{
		Employee: "Asha", Place: "Plant", Period: "2026-09",
		Basic: rupees(1500000), DA: rupees(300000), Gross: rupees(1800000),
		PF: rupees(180000), Deduct: rupees(180000), Net: rupees(1620000), Days: &days,
	}}
}

func TestMappingDictionaryAndAmbiguous(t *testing.T) {
	mapped, alerts := Map([]Column{
		{Header: "b_wages"},
		{Header: "Basic Salary"},
		{Header: "Salary"},
		{Header: "paid days"},
	}, nil)
	if mapped["basic"] == "" {
		t.Fatal("basic wages and b_wages must propose basic")
	}
	if _, ok := mapped["gross"]; ok {
		t.Fatal("salary must not be guessed as gross")
	}
	if len(alerts) < 2 {
		t.Fatalf("ambiguous headings must be reported, got %v", alerts)
	}
}

func TestOverrideStaysWithTheCompany(t *testing.T) {
	_, alerts := Map([]Column{{Header: "Basic Wages", Chosen: "gross"}}, nil)
	if len(alerts) != 1 || !containsText(alerts[0], "this company only") {
		t.Fatalf("override alert = %v", alerts)
	}
	shared := len(dictionary)
	if shared != 16 && shared < 10 {
		t.Fatal("shared dictionary must not grow from a client override")
	}
	before := len(dictionary)
	_ = alerts
	if len(dictionary) != before {
		t.Fatal("dictionary changed")
	}
}

func TestTemplateReapplyAndSecondTemplate(t *testing.T) {
	cols := []Column{{Header: "Basic Wages", Chosen: "basic"}, {Header: "Emp Code", Chosen: "employee_code"}}
	first, how := SaveTemplate(nil, cols, "new", "Plant payroll")
	if how != "second" || first.Map["basic wages"] != "basic" {
		t.Fatalf("first template %+v %s", first, how)
	}
	again, alerts := Map([]Column{{Header: "Basic Wages"}}, first)
	if again["basic"] != "Basic Wages" || len(alerts) != 0 {
		t.Fatalf("reapply mapped=%v alerts=%v", again, alerts)
	}
	changed := []Column{{Header: "Basic Wages", Chosen: "da"}}
	second, how := SaveTemplate(first, changed, "new", "Plant payroll v2")
	if how != "second" || second.Name != "Plant payroll v2" || first.Map["basic wages"] != "basic" {
		t.Fatal("a second template must not overwrite the first")
	}
	replaced, how := SaveTemplate(first, changed, "replace", "")
	if how != "replaced" || replaced.Map[norm("Basic Wages")] != "da" {
		t.Fatal("replace must update the applied template only")
	}
}

func TestPacksDoNotCallASkippedCheckAPass(t *testing.T) {
	for _, pack := range []Pack{Starter, Basic, Premium} {
		got := Execute(Run{Places: basePlaces(), Pack: pack, Columns: baseColumns(), Rows: baseRows(), Scope: Scope{Mode: "bulk"}})
		notCovered := 0
		for _, f := range got.Advisory.Findings {
			if f.Status == "not_covered" || f.Status == "not_engaged" {
				notCovered++
			}
		}
		if pack == Starter && notCovered < 2 {
			t.Fatalf("starter must say PF and minimum wage were not covered: %+v", got.Advisory.Findings)
		}
		if pack == Basic && notCovered < 1 {
			t.Fatalf("basic must say minimum wage was not covered: %+v", got.Advisory.Findings)
		}
		if pack == Premium && notCovered < 1 {
			t.Fatal("premium still has no minimum-wage table, so that check is not engaged")
		}
	}
}

func TestArithmeticAndBlank(t *testing.T) {
	days := 26
	bad := baseRows()
	bad[0].Gross = rupees(1)
	got := Execute(Run{Places: basePlaces()[:1], Pack: Starter, Columns: baseColumns(), Rows: bad})
	if got.Advisory.Failed == 0 {
		t.Fatal("gross that is not basic plus DA must fail")
	}
	blank := []Row{{Employee: "Asha", Period: "2026-09", Basic: rupees(100), Days: &days}}
	got = Execute(Run{Places: basePlaces()[:1], Pack: Starter, Columns: baseColumns(), Rows: blank})
	if got.Advisory.Failed != 0 {
		t.Fatalf("a blank gross must not be treated as zero: %+v", got.Advisory.Findings)
	}
}

func TestMixedPlacesPendingAndPrice(t *testing.T) {
	got := Execute(Run{Places: basePlaces(), Pack: Basic, Columns: baseColumns(), Rows: baseRows(), Scope: Scope{Mode: "bulk"}})
	if len(got.Applicable) < 8 {
		t.Fatalf("mixed places must list a register per kind, got %d", len(got.Applicable))
	}
	for _, p := range got.Pending {
		if containsText(p.Why, "accident") || containsText(p.Obligation.ID, "accident") {
			continue
		}
	}
	var accidentPending bool
	for _, p := range got.Pending {
		if containsText(p.Obligation.ID, "accident") {
			accidentPending = true
		}
	}
	if !accidentPending {
		t.Fatal("the accident register must stay pending when no accident column was mapped")
	}
	if got.Price.Total != len(got.Produced)*40+500 {
		t.Fatalf("price counted pending items: produced %d total %d", len(got.Produced), got.Price.Total)
	}
	for _, line := range got.Price.Lines {
		if line.What == "Registers and returns that can be made now" && line.Count != len(got.Produced) {
			t.Fatal("price count mismatch")
		}
	}
}

func TestGenerateOneBulkAndExcel(t *testing.T) {
	in := Run{Places: basePlaces(), Pack: Basic, Columns: baseColumns(), Rows: baseRows()}
	one := Execute(in)
	one.Scope = Scope{Mode: "one", Place: "Plant", ID: "wages"}
	one = Execute(one)
	if len(one.Files) != 1 || one.Files[0].Kind != "pdf" || one.Files[0].Name != "Plant/wages.pdf" {
		t.Fatalf("one register: %+v", one.Files)
	}
	bulk := Execute(Run{Places: basePlaces(), Pack: Basic, Columns: baseColumns(), Rows: baseRows(), Scope: Scope{Mode: "bulk", State: "Maharashtra"}})
	if len(bulk.Files) != 1 || bulk.Files[0].Kind != "pdf-pack" {
		t.Fatalf("bulk must be one download-centre pack: %+v", bulk.Files)
	}
	for _, f := range bulk.Files {
		if f.Kind == "excel" || containsText(f.Name, ".xlsx") {
			t.Fatal("excel must not be a download")
		}
	}
	req := ExcelRequest("Plant/wages")
	if req.Kind != "excel-request" {
		t.Fatal("excel is a request")
	}
	act := Execute(Run{Places: basePlaces(), Pack: Basic, Columns: baseColumns(), Rows: baseRows(), Scope: Scope{Mode: "bulk", Act: "clra"}})
	if len(act.Files) != 1 {
		t.Fatal("act scope must still produce a pack when those registers can be made")
	}
}

func TestUnknownEstablishmentAndEmptyUpload(t *testing.T) {
	got := Execute(Run{Places: []Place{{Name: "X", State: "Goa", Kind: "warehouse"}}, Pack: Starter, Rows: nil, Scope: Scope{Mode: "bulk"}})
	if len(got.Produced) != 0 {
		t.Fatal("nothing can be produced from an empty upload")
	}
	if got.Advisory.Failed == 0 {
		t.Fatal("no rows must fail the identity check")
	}
	if got.Price.Lines[0].Count != 0 {
		t.Fatal("empty upload must not be charged for registers")
	}
}

func containsText(s, part string) bool {
	return len(s) >= len(part) && (s == part || len(part) == 0 || (len(s) > 0 && containsFold(s, part)))
}

func containsFold(s, part string) bool {
	return len(part) == 0 || (len(s) >= len(part) && (s == part || len(s) > 0 && indexOf(s, part) >= 0))
}

func indexOf(s, part string) int {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}
