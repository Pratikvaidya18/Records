// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"

	"interim-registers/rrlib"
	"interim-registers/workforce"
)

// Synthetic format library for the layered tests.
var layeredLib = fakeLib{
	{ID: "mh-se-q", ActCode: "se", State: "Maharashtra", FormCode: "Form Q", Title: "Muster roll cum wages register", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial"}},
	{ID: "ka-se-t", ActCode: "se", State: "Karnataka", FormCode: "Form T", Title: "Muster roll cum register of wages", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial"}},
	{ID: "tn-fac-22", ActCode: "factories", State: "Tamil Nadu", FormCode: "Form 22", Title: "Muster roll cum wages register", Regime: "pre_code", Kind: "register", EstTypes: []string{"factory"}},
	{ID: "mh-fac-12", ActCode: "factories", State: "Maharashtra", FormCode: "Form 12", Title: "Register of adult workers", Regime: "pre_code", Kind: "register", EstTypes: []string{"factory"}},
	{ID: "mh-mw-ii", ActCode: "mw", State: "Maharashtra", FormCode: "Form II", Title: "Muster roll cum wage register", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial", "factory", "contractor_site"}},
	{ID: "central-mw-x", ActCode: "mw", State: "Central", FormCode: "Form X", Title: "Register of wages", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial", "factory", "contractor_site"}},
	{ID: "mh-clra-xiii", ActCode: "clra", State: "Maharashtra", FormCode: "Form XIII", Title: "Register of workmen employed by contractor", Regime: "pre_code", Kind: "register", EstTypes: []string{"contractor_site"}},
	{ID: "central-clra-xiii", ActCode: "clra", State: "Central", FormCode: "Form XIII", Title: "Register of workmen employed by contractor", Regime: "pre_code", Kind: "register", EstTypes: []string{"contractor_site"}},
	{ID: "central-pf", ActCode: "pf", State: "Central", FormCode: "", Title: "EPF register of employees", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial", "factory", "contractor_site"}},
	{ID: "central-er-d", ActCode: "er", State: "Central", FormCode: "Form D", Title: "Register under Equal Remuneration", Regime: "pre_code", Kind: "register", EstTypes: []string{"shop", "commercial", "factory", "contractor_site"}},
}

func layeredObl(t *testing.T) *rrlib.Library {
	t.Helper()
	l, err := rrlib.Load()
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func lloc(id, name, state string, types ...string) LayeredLocation {
	return LayeredLocation{Location: workforce.Location{ID: id, Name: name, State: state, EstablishmentTypes: types}}
}

func runLayered(t *testing.T, in LayeredInput) LayeredResult {
	t.Helper()
	if in.Period == "" {
		in.Period = "2025-10"
	}
	r, err := ResolveLayered(eng_(t), layeredLib, layeredObl(t), in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func group(t *testing.T, r LayeredResult, title string) RegisterGroup {
	t.Helper()
	for _, g := range r.Groups {
		if g.Title == title {
			return g
		}
	}
	var ts []string
	for _, g := range r.Groups {
		ts = append(ts, g.Title)
	}
	t.Fatalf("no group %q in %v", title, ts)
	return RegisterGroup{}
}

func reg(t *testing.T, g RegisterGroup, key string) LayeredRegister {
	t.Helper()
	for _, x := range g.Registers {
		if x.Key == key {
			return x
		}
	}
	t.Fatalf("%s: no register %q", g.Title, key)
	return LayeredRegister{}
}

func wantStatus(t *testing.T, g RegisterGroup, key, status string) LayeredRegister {
	t.Helper()
	x := reg(t, g, key)
	if x.Status != status {
		t.Errorf("%s / %s: status %q, want %q; why %+v", g.Title, key, x.Status, status, x.Why)
	}
	return x
}

func govFor(t *testing.T, v LocationView, act string) ActGovernment {
	t.Helper()
	for _, g := range v.Governments {
		if g.ActCode == act {
			return g
		}
	}
	t.Fatalf("%s: no decision for %s", v.Name, act)
	return ActGovernment{}
}

func view(t *testing.T, r LayeredResult, id string) LocationView {
	t.Helper()
	for _, v := range r.Locations {
		if v.LocationID == id {
			return v
		}
	}
	t.Fatalf("no location %s", id)
	return LocationView{}
}

func TestSphereTableEveryRowHasBasisAndSource(t *testing.T) {
	tbl, err := Sphere()
	if err != nil {
		t.Fatal(err)
	}
	if tbl.Provenance != "records_research_unverified" {
		t.Fatalf("provenance %q", tbl.Provenance)
	}
	for _, code := range []string{"clra", "mw", "pow", "bocw", "ismw", "er", "mb", "ida", "iesoa", "bonus", "pg", "pf", "esi", "se", "pt", "lwf", "nfh", "factories",
		"code_wages", "code_ir", "code_ss", "code_oshwc"} {
		a, ok := tbl.Act(code)
		if !ok || a.Basis == "" || !strings.HasPrefix(a.SourceURL, "https://") || a.Section == "" {
			t.Errorf("%s: missing row, basis, section or source: %+v", code, a)
		}
	}
	for code, kind := range map[string]string{"se": SphereAlwaysState, "pt": SphereAlwaysState, "lwf": SphereAlwaysState, "nfh": SphereAlwaysState,
		"factories": SphereAlwaysState, "pf": SphereAlwaysCentral, "esi": SphereAlwaysCentral, "clra": SphereFollows, "mw": SphereFollows} {
		if a, _ := tbl.Act(code); a.Kind != kind {
			t.Errorf("%s kind %q, want %q", code, a.Kind, kind)
		}
	}
}

func TestSpherePerActForABank(t *testing.T) {
	tbl, _ := Sphere()
	gs := map[string]ActGovernment{}
	for _, g := range tbl.Decide(SphereContext{LocationID: "B1", Industry: "banking", Mode: "central"}, nil) {
		gs[g.ActCode] = g
	}
	for act, want := range map[string]string{"clra": "central", "er": "central", "bonus": "central", "ida": "central", "code_wages": "central",
		"mb": "state", "mw": "state", "pow": "state", "se": "state", "pt": "state", "lwf": "state", "factories": "state", "pf": "central", "esi": "central"} {
		if gs[act].Government != want {
			t.Errorf("bank %s: %q (%s), want %q", act, gs[act].Government, gs[act].Reason, want)
		}
	}
	if !strings.Contains(gs["mb"].Reason, "blanket 'central' default is not applied") {
		t.Errorf("mb reason should explain the default is not applied: %s", gs["mb"].Reason)
	}
	// a recorded override wins for its Act only
	gs2 := tbl.Decide(SphereContext{LocationID: "B1", Industry: "banking"}, []AGOverride{{ActCode: "mb", LocationID: "B1", Government: "central", Reason: "synthetic test"}})
	for _, g := range gs2 {
		if g.ActCode == "mb" && (g.Government != "central" || g.DecidedBy != "override") {
			t.Errorf("override not applied: %+v", g)
		}
		if g.ActCode == "se" && g.Government != "state" {
			t.Errorf("S&E must stay State: %+v", g)
		}
	}
}

func TestLayeredPrivateMultiStateCompany(t *testing.T) {
	shop := lloc("L-KA", "Bengaluru store", "Karnataka", "shop")
	shop.Record = Headcount{Direct: "25"}
	fac := lloc("L-TN", "Hosur plant", "Tamil Nadu", "factory")
	fac.Record = Headcount{Direct: "120"}
	site := lloc("L-MH", "Pune warehouse", "Maharashtra", "commercial", "contractor_site")
	site.Record = Headcount{Direct: "30", Contract: "45"}
	site.Contractors = []string{"Synthetic Loaders Co"}
	r := runLayered(t, LayeredInput{Company: LayeredCompany{EntityID: "E1", Name: "Synthetic Retail Pvt Ltd", Defaults: CompanyDefaults{Industry: "retail", Headcount: Headcount{Direct: "175", Contract: "45", Women: "60"}}},
		Locations: []LayeredLocation{shop, fac, site}})
	if r.Regime != RegimePreCode {
		t.Fatalf("regime %s", r.Regime)
	}
	c := group(t, r, "Company-level")
	wantStatus(t, c, "Common|EPF|PF Register", "applicable")
	wantStatus(t, c, "Common|ESI|Emp Register", "applicable")
	wantStatus(t, c, "Common|Bonus|Form A", "applicable")
	pg := wantStatus(t, c, "Common|Gratuity|Form F", "applicable")
	if pg.Government == nil || pg.Government.Government != "central" {
		t.Errorf("multi-state private company: gratuity should be Central: %+v", pg.Government)
	}
	if len(pg.Locations) != 3 {
		t.Errorf("company register lists its locations: %v", pg.Locations)
	}
	ka := group(t, r, "Location: Bengaluru store (Karnataka)")
	x := wantStatus(t, ka, "Karnataka|S&E|Form T|Muster Roll cum Register of Wages", "applicable")
	if len(x.FormatIDs) != 1 || x.FormatIDs[0] != "ka-se-t" {
		t.Errorf("Form T should render with ka-se-t: %v", x.FormatIDs)
	}
	wantStatus(t, ka, "Karnataka|Factories|Form 14|Register of Adult Workers", "not_applicable")
	tn := group(t, r, "Location: Hosur plant (Tamil Nadu)")
	// retail company, factory location: the industry filter excludes the
	// Manufacturing rows until the location's industry says otherwise
	f := wantStatus(t, tn, "Tamil Nadu|Factories|Form 22|Muster Roll cum Wages Register", "not_applicable")
	if !hasFactor(f, "industry", "not_met") {
		t.Errorf("industry filter should explain the exclusion: %+v", f.Why)
	}
	mh := group(t, r, "Location: Pune warehouse (Maharashtra)")
	wantStatus(t, mh, "Maharashtra|S&E|Form Q|Muster Roll cum Wages Register", "applicable")
	wantStatus(t, mh, "Maharashtra|CLRA|Form XII/VIII|Register of Contractors", "applicable")
	ct := group(t, r, "Contractor: Synthetic Loaders Co at Pune warehouse")
	x = wantStatus(t, ct, "Maharashtra|CLRA|EoC Form A / Form XIII|Register of Persons Employed", "applicable")
	if !hasFactor(x, "threshold", "met") || !strings.Contains(factorText(x, "threshold"), "45") {
		t.Errorf("CLRA threshold should show the contract headcount used: %+v", x.Why)
	}
}

func hasFactor(r LayeredRegister, factor, outcome string) bool {
	for _, f := range r.Why {
		if f.Factor == factor && f.Outcome == outcome {
			return true
		}
	}
	return false
}

func factorText(r LayeredRegister, factor string) string {
	var out []string
	for _, f := range r.Why {
		if f.Factor == factor {
			out = append(out, f.Text)
		}
	}
	return strings.Join(out, " | ")
}

func TestLayeredCentralSphereBankAndPort(t *testing.T) {
	branch := lloc("B-KA", "Bank branch Bengaluru", "Karnataka", "commercial")
	branch.Record = Headcount{Direct: "18"}
	port := lloc("P-MH", "Port terminal", "Maharashtra", "commercial", "contractor_site")
	port.Overrides = LocationOverrides{Industry: "major_ports"}
	port.Record = Headcount{Direct: "40", Contract: "60"}
	port.Contractors = []string{"Synthetic Stevedores"}
	r := runLayered(t, LayeredInput{Company: LayeredCompany{EntityID: "E2", Name: "Synthetic Bank Ltd", Defaults: CompanyDefaults{Industry: "banking", AppropriateGovernment: "central"}},
		Locations: []LayeredLocation{branch, port}})
	b := view(t, r, "B-KA")
	if govFor(t, b, "er").Government != "central" || govFor(t, b, "se").Government != "state" || govFor(t, b, "mb").Government != "state" {
		t.Errorf("bank branch per-Act: er %s se %s mb %s", govFor(t, b, "er").Government, govFor(t, b, "se").Government, govFor(t, b, "mb").Government)
	}
	if b.Effective.Industry.Source != SrcCompanyDefault {
		t.Errorf("branch industry inherited from the company: %+v", b.Effective.Industry)
	}
	kag := group(t, r, "Location: Bank branch Bengaluru (Karnataka)")
	wantStatus(t, kag, "Karnataka|S&E|Form T|Muster Roll cum Register of Wages", "applicable") // State S&E for a central-sphere employer
	wantStatus(t, kag, "Karnataka|MW|Form V|Register of Wages (MW)", "applicable")             // MW Act does not name banks
	p := view(t, r, "P-MH")
	if p.Effective.Industry.Source != SrcLocationOverride || govFor(t, p, "mw").Government != "central" || govFor(t, p, "clra").Government != "central" {
		t.Errorf("port: industry %+v mw %s clra %s", p.Effective.Industry, govFor(t, p, "mw").Government, govFor(t, p, "clra").Government)
	}
	pg := group(t, r, "Location: Port terminal (Maharashtra)")
	wantStatus(t, pg, "Maharashtra|S&E|Form Q|Muster Roll cum Wages Register", "applicable")
	wantStatus(t, pg, "Maharashtra|MW|Form II|Muster Roll cum Wage Register (MW)", "not_applicable")
	wantStatus(t, pg, "central-mw-x", "applicable")
	wantStatus(t, pg, "Central|EoC|Form B", "applicable")
	ct := group(t, r, "Contractor: Synthetic Stevedores at Port terminal")
	wantStatus(t, ct, "Maharashtra|CLRA|EoC Form A / Form XIII|Register of Persons Employed", "not_applicable")
	wantStatus(t, ct, "central-clra-xiii", "applicable")
	c := group(t, r, "Company-level")
	er := reg(t, c, "Common|ER|Register")
	if !strings.Contains(factorText(er, "appropriate_government"), "Central government at every location") {
		t.Errorf("ER should be Central at both: %s", factorText(er, "appropriate_government"))
	}
}

func TestLayeredLocationOverridesCompanyDefault(t *testing.T) {
	a := lloc("A", "Retail outlet", "Tamil Nadu", "shop")
	b := lloc("B", "Bakery unit", "Tamil Nadu", "factory")
	b.Overrides = LocationOverrides{Industry: "food_processing", Headcount: Headcount{Direct: "35"}}
	r := runLayered(t, LayeredInput{Company: LayeredCompany{EntityID: "E3", Name: "Synthetic Foods", Defaults: CompanyDefaults{Industry: "retail"}},
		Locations: []LayeredLocation{a, b}})
	va, vb := view(t, r, "A"), view(t, r, "B")
	if va.Effective.Industry.Value != "retail" || va.Effective.Industry.Source != SrcCompanyDefault {
		t.Errorf("A inherits: %+v", va.Effective.Industry)
	}
	if vb.Effective.Industry.Value != "food_processing" || vb.Effective.Industry.Source != SrcLocationOverride || vb.Effective.Headcount["direct"].Source != SrcLocationOverride {
		t.Errorf("B overrides: %+v %+v", vb.Effective.Industry, vb.Effective.Headcount)
	}
	g := group(t, r, "Location: Bakery unit (Tamil Nadu)")
	x := wantStatus(t, g, "Tamil Nadu|Factories|Form 22|Muster Roll cum Wages Register", "applicable")
	if !containsStr(x.FormatIDs, "tn-fac-22") {
		t.Errorf("format linked: %v", x.FormatIDs)
	}
}

func TestLayeredHeadcountThresholdBoundary(t *testing.T) {
	for _, c := range []struct{ contract, want string }{{"19", "not_applicable"}, {"20", "applicable"}, {"10-19", "not_applicable"}, {"20-49", "applicable"}, {"15-30", "to_confirm"}, {"", "to_confirm"}} {
		l := lloc("C", "Site", "Maharashtra", "contractor_site")
		l.Overrides.Headcount = Headcount{Contract: c.contract}
		l.Contractors = []string{"K"}
		r := runLayered(t, LayeredInput{Company: LayeredCompany{EntityID: "E4", Name: "Synthetic Co"}, Locations: []LayeredLocation{l}})
		g := group(t, r, "Contractor: K at Site")
		x := reg(t, g, "Maharashtra|CLRA|EoC Form A / Form XIII|Register of Persons Employed")
		if x.Status != c.want {
			t.Errorf("contract %q: %s, want %s (%s)", c.contract, x.Status, c.want, factorText(x, "threshold"))
		}
	}
	// a direct headcount alone gives a lower bound for the persons-employed threshold
	if thresholdOutcome(10, hcOf("12").plus(hcOf(""))) != "met" || thresholdOutcome(10, hcOf("8").plus(hcOf(""))) != "unknown" {
		t.Error("lower-bound rule")
	}
}

func TestLayeredRegimeBeforeAndAfterCodes(t *testing.T) {
	f := lloc("F", "Plant", "Tamil Nadu", "factory", "shop")
	f.Overrides = LocationOverrides{Industry: "manufacturing", Headcount: Headcount{Direct: "50"}}
	in := LayeredInput{Company: LayeredCompany{EntityID: "E5", Name: "Synthetic Mfg"}, Locations: []LayeredLocation{f}}
	in.Period = "2025-10"
	g := group(t, runLayered(t, in), "Location: Plant (Tamil Nadu)")
	wantStatus(t, g, "Tamil Nadu|Factories|Form 22|Muster Roll cum Wages Register", "applicable")
	in.Period = "2026-01"
	r := runLayered(t, in)
	if r.Regime != RegimeLabourCode {
		t.Fatalf("regime %s", r.Regime)
	}
	g = group(t, r, "Location: Plant (Tamil Nadu)")
	x := wantStatus(t, g, "Tamil Nadu|Factories|Form 22|Muster Roll cum Wages Register", "superseded")
	if !strings.Contains(factorText(x, "regime"), "code_oshwc") {
		t.Errorf("superseded by the OSH Code: %s", factorText(x, "regime"))
	}
	wantStatus(t, g, "Tamil Nadu|S&E|Form R|Register of Wages / Muster Roll", "applicable") // continuing State Act (D-017)
	wantStatus(t, group(t, r, "Company-level"), "Common|EPF|PF Register", "superseded")
}

// Owner scenario: one company, a Pune factory (State), a Mumbai office (S&E),
// a port location (Central) with a contractor engagement; at the port two
// employees are in a Central scheduled employment and one in the State's.
func TestLayeredFactoryOfficePortWithEmployees(t *testing.T) {
	pune := lloc("PUN", "Pune factory", "Maharashtra", "factory")
	pune.Record = Headcount{Direct: "80"}
	mum := lloc("MUM", "Mumbai office", "Maharashtra", "commercial")
	mum.Record = Headcount{Direct: "30"}
	port := lloc("PRT", "Port berth", "Maharashtra", "commercial", "contractor_site")
	port.Overrides = LocationOverrides{Industry: "major_ports", Headcount: Headcount{Direct: "3", Contract: "25"}}
	port.MWScheduledEmployment = "Employment in major ports"
	port.Engagements = []ContractorEngagement{{Name: "Synthetic Port Services", AppropriateGovernment: "central", Basis: "work of the major port", Contract: "25"}}
	emps := []workforce.Employee{
		{Code: "P001", LocationID: "PRT", SkillCategory: "skilled"},
		{Code: "P002", LocationID: "PRT", SkillCategory: "unskilled"},
		{Code: "P003", LocationID: "PRT", SkillCategory: "unskilled", MWAppropriateGovernment: "state", MWScheduledEmployment: "Employment in shops and commercial establishments"},
		{Code: "F001", LocationID: "PUN", SkillCategory: "skilled"},
	}
	r := runLayered(t, LayeredInput{Company: LayeredCompany{EntityID: "E6", Name: "Synthetic Engineering Ltd", Defaults: CompanyDefaults{Industry: "manufacturing"}},
		Locations: []LayeredLocation{pune, mum, port}, Employees: emps})
	pg := group(t, r, "Location: Pune factory (Maharashtra)")
	if x := wantStatus(t, pg, "Maharashtra|Factories|Form 12|Register of Adult Workers", "applicable"); !containsStr(x.FormatIDs, "mh-fac-12") {
		t.Errorf("Form 12 renders with mh-fac-12: %v", x.FormatIDs)
	}
	wantStatus(t, pg, "Maharashtra|MW|Form II|Muster Roll cum Wage Register (MW)", "applicable")
	wantStatus(t, pg, "Maharashtra|S&E|Form Q|Muster Roll cum Wages Register", "not_applicable")
	mg := group(t, r, "Location: Mumbai office (Maharashtra)")
	wantStatus(t, mg, "Maharashtra|S&E|Form Q|Muster Roll cum Wages Register", "applicable")
	wantStatus(t, mg, "Maharashtra|Factories|Form 12|Register of Adult Workers", "not_applicable")
	po := group(t, r, "Location: Port berth (Maharashtra)")
	wantStatus(t, po, "Maharashtra|S&E|Form Q|Muster Roll cum Wages Register", "applicable") // State S&E even under the Central sphere
	wantStatus(t, po, "central-mw-x", "applicable")                                          // two employees in the Central employment
	mw := wantStatus(t, po, "Maharashtra|MW|Form II|Muster Roll cum Wage Register (MW)", "applicable")
	if !strings.Contains(factorText(mw, "appropriate_government"), "P003") {
		t.Errorf("State MW register lists the State employee: %s", factorText(mw, "appropriate_government"))
	}
	ct := group(t, r, "Contractor: Synthetic Port Services at Port berth")
	wantStatus(t, ct, "central-clra-xiii", "applicable")
	wantStatus(t, ct, "Maharashtra|CLRA|EoC Form A / Form XIII|Register of Persons Employed", "not_applicable")
	pv := view(t, r, "PRT")
	got := map[string]EmployeeMW{}
	for _, m := range pv.Employees {
		got[m.EmployeeCode] = m
	}
	if got["P001"].Government != "central" || got["P001"].Area != "Central" || got["P001"].GovernmentSource == SrcEmployee || got["P001"].ScheduledEmployment != "Employment in major ports" {
		t.Errorf("P001: %+v", got["P001"])
	}
	if got["P002"].Government != "central" || got["P002"].Skill != "unskilled" {
		t.Errorf("P002: %+v", got["P002"])
	}
	if got["P003"].Government != "state" || got["P003"].GovernmentSource != SrcEmployee || got["P003"].Area != "Maharashtra" || got["P003"].ScheduledSource != SrcEmployee {
		t.Errorf("P003: %+v", got["P003"])
	}
	fv := view(t, r, "PUN")
	if len(fv.Employees) != 1 || fv.Employees[0].Government != "state" || fv.Employees[0].ScheduledSource != SrcLocationIndustry {
		t.Errorf("F001: %+v", fv.Employees)
	}
}

func TestResolveEmployeeMWStandalone(t *testing.T) {
	loc := workforce.Location{ID: "X", State: "Gujarat", MWZone: "Zone I", AppropriateGovernment: "central"}
	m := ResolveEmployeeMW(workforce.Employee{Code: "E1", SkillCategory: "skilled"}, loc, "2025-10-01", nil)
	if m.Government != "central" || m.GovernmentSource != SrcLocationRecord || m.Act != "mw" || m.Zone != "Zone I" {
		t.Errorf("%+v", m)
	}
	m = ResolveEmployeeMW(workforce.Employee{Code: "E2", MWAppropriateGovernment: "state"}, loc, "2026-01-01", nil)
	if m.Government != "state" || m.Act != "code_wages" || m.Area != "Gujarat" || m.SkillSource != SrcNotSet {
		t.Errorf("%+v", m)
	}
}

func TestLayeredSelfAsContractorAtAnotherPrincipal(t *testing.T) {
	l := lloc("S", "Client project site", "Maharashtra", "contractor_site")
	l.Location.PrincipalEmployer = "Synthetic Client Ltd"
	l.Overrides.Headcount = Headcount{Contract: "40"}
	l.Engagements = []ContractorEngagement{{SelfAsContractor: true, PrincipalEmployer: "Synthetic Client Ltd"}}
	r := runLayered(t, LayeredInput{Company: LayeredCompany{EntityID: "E7", Name: "Synthetic Projects Ltd"}, Locations: []LayeredLocation{l}})
	g := group(t, r, "Location: Client project site (Maharashtra)")
	wantStatus(t, g, "Maharashtra|CLRA|Form XII/VIII|Register of Contractors", "not_applicable")
	ct := group(t, r, "Contractor: Synthetic Projects Ltd (this company) for Synthetic Client Ltd at Client project site")
	wantStatus(t, ct, "Maharashtra|CLRA|EoC Form A / Form XIII|Register of Persons Employed", "applicable")
}

func TestResolveUnchangedWithoutAGByAct(t *testing.T) {
	// the single switch keeps its old behaviour when no per-Act map is set
	loc := workforce.Location{ID: "L", Name: "S", State: "Maharashtra", EstablishmentTypes: []string{"contractor_site"}, AppropriateGovernment: "central"}
	got := map[string]string{}
	for _, a := range eng_(t).Resolve(layeredLib, []workforce.Location{loc}, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10"}) {
		got[a.FormatID] = a.State
	}
	if got["central-clra-xiii"] != "applicable" || got["mh-clra-xiii"] != "" || got["central-mw-x"] != "" {
		t.Errorf("%v", got)
	}
}
