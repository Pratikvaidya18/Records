package journey

import "testing"

func threeYearRows(places []Place, periods []string) []Row {
	days := 26
	var rows []Row
	for _, p := range places {
		for _, period := range periods {
			rows = append(rows, Row{Employee: "Asha", Place: p.Name, Period: period, Basic: rupees(1500000), Days: &days, PF: rupees(180000)})
		}
	}
	return rows
}

func countRegime(obs []Obligation, regime string) int {
	n := 0
	for _, o := range obs {
		if o.Regime == regime {
			n++
		}
	}
	return n
}

func TestThreeYearsFollowThePeriod(t *testing.T) {
	periods := Months("2023-04", "2026-03")
	if len(periods) != 36 {
		t.Fatalf("three years is 36 months, got %d", len(periods))
	}
	places := []Place{
		{Name: "Plant", State: "Maharashtra", Kind: "factory"},
		{Name: "Shop", State: "Karnataka", Kind: "shop"},
	}
	got := Execute(Run{
		Places: places, Pack: Basic, Columns: baseColumns(), Periods: periods,
		Rows:     threeYearRows(places, periods),
		Notified: map[string]string{"Maharashtra": "2025-12"},
		Scope:    Scope{Mode: "bulk"},
	})
	plant := filterPlace(got.Applicable, "Plant")
	shop := filterPlace(got.Applicable, "Shop")
	if countRegime(plant, "pre_code") != 32 || countRegime(plant, "labour_code") != 5 {
		t.Fatalf("Maharashtra factory: older %d, labour code %d", countRegime(plant, "pre_code"), countRegime(plant, "labour_code"))
	}
	if countRegime(shop, "pre_code") != 36 || countRegime(shop, "labour_code") != 1 {
		t.Fatalf("Karnataka shop, rules not notified: older %d, labour code %d", countRegime(shop, "pre_code"), countRegime(shop, "labour_code"))
	}
	if len(got.Produced) != len(got.Applicable) {
		t.Fatalf("uploaded months should produce every applicable register, produced %d applicable %d pending %d", len(got.Produced), len(got.Applicable), len(got.Pending))
	}
	for _, s := range got.Skipped {
		if s.Obligation.Regime == "labour_code" && s.Obligation.Period < "2025-11" && !containsText(s.Why, "20-11-2025") {
			t.Fatalf("early labour-code skip: %s", s.Why)
		}
	}
}

func TestOlderFormatCanStillBeAskedFor(t *testing.T) {
	got := Execute(Run{
		Places: []Place{{Name: "Plant", State: "Maharashtra", Kind: "factory"}}, Pack: Basic,
		Columns: baseColumns(), Periods: []string{"2026-01"}, FormatChoice: "pre_code",
		Notified: map[string]string{"Maharashtra": "2025-12"},
		Rows:     threeYearRows([]Place{{Name: "Plant", State: "Maharashtra", Kind: "factory"}}, []string{"2026-01"}),
		Scope:    Scope{Mode: "one", Place: "Plant", ID: "wages-pre"},
	})
	if len(got.Applicable) != 1 || got.Applicable[0].Regime != "pre_code" {
		t.Fatalf("older pack: %+v", got.Applicable)
	}
	if !containsText(got.Applicable[0].Note, "not the current prescribed form") {
		t.Fatal(got.Applicable[0].Note)
	}
	if len(got.Files) != 1 || !containsText(got.Files[0].Name, "statutory-wages-pre") {
		t.Fatalf("files %+v", got.Files)
	}
}

func TestLabourCodePackBeforeTheDateIsNotMade(t *testing.T) {
	got := Execute(Run{
		Places: []Place{{Name: "Plant", State: "Maharashtra", Kind: "factory"}}, Pack: Basic,
		Columns: baseColumns(), Periods: []string{"2024-04"}, FormatChoice: "labour_code",
		Rows: threeYearRows([]Place{{Name: "Plant"}}, []string{"2024-04"}),
	})
	if len(got.Applicable) != 0 || len(got.Produced) != 0 {
		t.Fatal("a 2024 period cannot produce a Labour Code register")
	}
	found := false
	for _, s := range got.Skipped {
		if s.Obligation.Regime == "labour_code" && containsText(s.Why, "20-11-2025") {
			found = true
		}
	}
	if !found {
		t.Fatalf("skip %+v", got.Skipped)
	}
}

func TestClientVersionDoesNotReplaceTheStatutoryForm(t *testing.T) {
	versions := []FormVersion{
		{ID: "statutory-pre-v1", FormatID: "wages-pre", Kind: "statutory", From: "2017-04", To: "2024-10"},
		{ID: "statutory-pre-v2", FormatID: "wages-pre", Kind: "statutory", From: "2024-11"},
		{ID: "acme-v1", FormatID: "wages-pre", Kind: "custom", Org: "acme", BasedOn: "statutory-pre-v1", From: "2024-04", To: "2024-10"},
	}
	place := []Place{{Name: "Plant", State: "Maharashtra", Kind: "factory"}}
	early := Execute(Run{Places: place, Pack: Starter, Columns: baseColumns(), Periods: []string{"2024-06"}, FormatChoice: "pre_code", Versions: versions, Org: "acme", Rows: threeYearRows(place, []string{"2024-06"})})
	if early.Applicable[0].Version != "acme-v1" || !containsText(early.Applicable[0].Note, "statutory form is unchanged") {
		t.Fatalf("client version: %+v", early.Applicable[0])
	}
	later := Execute(Run{Places: place, Pack: Starter, Columns: baseColumns(), Periods: []string{"2024-12"}, FormatChoice: "pre_code", Versions: versions, Org: "acme", Rows: threeYearRows(place, []string{"2024-12"})})
	if later.Applicable[0].Version != "statutory-pre-v2" || !containsText(later.Applicable[0].Note, "does not cover") {
		t.Fatalf("later period must fall back to the statutory form: %+v", later.Applicable[0])
	}
	other := Execute(Run{Places: place, Pack: Starter, Columns: baseColumns(), Periods: []string{"2024-06"}, FormatChoice: "pre_code", Versions: versions, Org: "other", Rows: threeYearRows(place, []string{"2024-06"})})
	if other.Applicable[0].Version != "statutory-pre-v1" {
		t.Fatalf("another company must not inherit the client version: %s", other.Applicable[0].Version)
	}
}

func filterPlace(obs []Obligation, place string) []Obligation {
	var out []Obligation
	for _, o := range obs {
		if len(o.ID) >= len(place)+1 && o.ID[:len(place)+1] == place+"/" {
			out = append(out, o)
		}
	}
	return out
}
