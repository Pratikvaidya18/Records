// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/workforce"
)

// importWorkbook builds an onboarding workbook from sheet rows (headers are
// the template's).
func importWorkbook(t testing.TB, ents, locs, cons, regs [][]string) []byte {
	t.Helper()
	sheets := []xlsxSheet{{Name: "Locations", Rows: append([][]string{onboardingLocationCols}, locs...)}}
	if ents != nil {
		sheets = append(sheets, xlsxSheet{Name: "Entities", Rows: append([][]string{onboardingEntityCols}, ents...)})
	}
	if cons != nil {
		sheets = append(sheets, xlsxSheet{Name: "Contractors", Rows: append([][]string{onboardingContractorCols}, cons...)})
	}
	if regs != nil {
		sheets = append(sheets, xlsxSheet{Name: "Registrations", Rows: append([][]string{onboardingRegistrationCols}, regs...)})
	}
	b, err := writeXLSX(sheets)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// locRow is one Locations row: code, name, company, address, pin, state, types, government.
func locRowOf(code, name, company, pin, state, types, gov string) []string {
	r := make([]string, len(onboardingLocationCols))
	set := func(col, v string) {
		for i, c := range onboardingLocationCols {
			if strings.TrimSuffix(c, "*") == col {
				r[i] = v
			}
		}
	}
	set("Location Code", code)
	set("Location Name", name)
	set("Company Code", company)
	set("Address", "Synthetic address for "+name)
	set("Pincode", pin)
	set("State", state)
	set("City", "Synthetic city")
	set("Establishment Types", types)
	set("Appropriate Government", gov)
	return r
}

func setCol(r []string, col, v string) []string {
	for i, c := range onboardingLocationCols {
		if strings.TrimSuffix(c, "*") == col {
			r[i] = v
		}
	}
	return r
}

func (c *client) startImport(data []byte) map[string]any {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "onboarding.xlsx")
	fw.Write(data)
	mw.Close()
	r := c.raw("POST", "/onboarding/imports", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
	if r.Status != http.StatusAccepted {
		c.e.t.Fatalf("start import %d %s", r.Status, r.Body)
	}
	id := r.json(c.e.t)["id"].(string)
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		m := c.do("GET", "/onboarding/imports/"+id, nil).json(c.e.t)
		switch m["status"] {
		case "ready", "invalid", "failed":
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.e.t.Fatalf("import %s did not finish", id)
	return nil
}

func importCount(m map[string]any, k string) int {
	v, _ := m["counts"].(map[string]any)[k].(float64)
	return int(v)
}

func TestOnboardingImportUpsertDryRunCommitAndContractors(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("imp@example.com")
	ents := [][]string{
		{"SYN01", "Synthetic Holdings Pvt Ltd", "Synthetic Holdings", "", "", "", "private_limited", "Synthetic address 1", "Tamil Nadu", "", "manufacturing", "IN"},
		{"SYN02", "Synthetic Builders Pvt Ltd", "", "", "", "", "private_limited", "Synthetic address 2", "Tamil Nadu", "SYN01", "construction", "IN"},
	}
	locs := [][]string{
		setCol(locRowOf("TN01", "Synthetic Chennai plant", "SYN01", "641604", "", "factory;contractor_site", "state"), "Establishment Code", "EST-A"),
		setCol(setCol(setCol(locRowOf("TN02", "Synthetic Chennai project", "SYN02", "600040", "Tamil Nadu", "bocw_site;ismw", "central"), "BOCW Project", "Synthetic warehouse"),
			"BOCW Estimated Cost", "25000000"), "ISMW Home States", "Bihar;Odisha"),
		locRowOf("KA01", "Synthetic Bengaluru office", "SYN01", "560038", "", "shop;commercial", ""),
	}
	cons := [][]string{
		{"TN01", "Synthetic Housekeeping Co", "Synthetic address 3", "SYN-CLRA-1", "2027-03-31", "Housekeeping", "40"},
		{"TN01", "Synthetic Security Co", "", "SYN-CLRA-2", "", "Security", "12"},
	}
	regs := [][]string{{"TN01", "factory_licence", "SYN-FAC-1", "2027-12-31"}, {"TN01", "clra_rc", "SYN-RC-1", ""}, {"TN02", "bocw_registration", "SYN-BOCW-1", ""}}
	wb := importWorkbook(t, ents, locs, cons, regs)
	m := a.startImport(wb)
	if m["status"] != "ready" || importCount(m, "locations_new") != 3 || importCount(m, "entities_new") != 2 || importCount(m, "contractors") != 2 || importCount(m, "establishments_new") != 1 {
		t.Fatalf("dry run %v", m)
	}
	// nothing is saved before commit
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 0 {
		t.Fatalf("dry run saved %d locations", n)
	}
	id := m["id"].(string)
	done := orgMustStatus(t, a.do("POST", "/onboarding/imports/"+id+"/commit", nil), 200, "commit")
	if done["status"] != "done" {
		t.Fatalf("commit %v", done)
	}
	if r := a.do("POST", "/onboarding/imports/"+id+"/commit", nil); r.Status != 409 {
		t.Fatalf("second commit %d", r.Status)
	}
	byCode := map[string]map[string]any{}
	for _, l := range a.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		lm := l.(map[string]any)
		p := a.do("GET", "/locations/"+lm["id"].(string)+"/profile", nil).json(t)["location"].(map[string]any)
		byCode[p["profile"].(map[string]any)["code"].(string)] = p
	}
	tn01, tn02, ka01 := byCode["TN01"], byCode["TN02"], byCode["KA01"]
	if tn01["state"] != "Tamil Nadu" || ka01["state"] != "Karnataka" { // states from the pincode
		t.Fatalf("pin states %v %v", tn01["state"], ka01["state"])
	}
	if got := orgAnyStrings(tn01["establishment_types"]); strings.Join(got, ",") != "factory,contractor_site" {
		t.Fatalf("types %v", got)
	}
	if tn02["appropriate_government"] != "central" || tn01["appropriate_government"] != "state" {
		t.Fatalf("appropriate government %v %v", tn02["appropriate_government"], tn01["appropriate_government"])
	}
	p1 := tn01["profile"].(map[string]any)
	if len(p1["contractors"].([]any)) != 2 || p1["establishment_id"] == "" || p1["country_code"] != "IN" || p1["registration_valid_to"].(map[string]any)["factory_licence"] != "2027-12-31" {
		t.Fatalf("TN01 profile %v", p1)
	}
	if tn01["registrations"].(map[string]any)["clra_rc"] != "SYN-RC-1" || !strings.HasPrefix(tn01["contractor"].(string), "Synthetic Housekeeping Co") {
		t.Fatalf("TN01 registrations/contractor %v %v", tn01["registrations"], tn01["contractor"])
	}
	p2 := tn02["profile"].(map[string]any)
	if p2["bocw"].(map[string]any)["estimated_cost"] != "25000000" || len(p2["ismw"].(map[string]any)["home_states"].([]any)) != 2 {
		t.Fatalf("TN02 profile %v", p2)
	}
	if miss := orgAnyStrings(ka01["missing_registrations"]); strings.Join(miss, ",") != "se" {
		t.Fatalf("KA01 missing registrations %v", miss)
	}
	// group structure from the Entities sheet
	var syn02 map[string]any
	for _, x := range orgTestItems(t, a.do("GET", "/entities", nil)) {
		if x["code"] == "SYN02" {
			syn02 = x
		}
	}
	if syn02 == nil || syn02["parent_entity_id"] == "" || syn02["country_code"] != "IN" {
		t.Fatalf("SYN02 %v", syn02)
	}
	// the applicability preview keeps one CLRA row per contractor
	ds := a.sample()
	app := a.do("POST", "/applicability", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2025-10", "location_ids": []string{tn01["id"].(string)}}).json(t)
	var clra []string
	for _, it := range app["items"].([]any) {
		x := it.(map[string]any)
		if x["format_id"] == "clra-tamil-nadu-form-xxiii" && x["state"] == "applicable" {
			clra = append(clra, x["contractor"].(string))
		}
	}
	if strings.Join(clra, ",") != "Synthetic Housekeeping Co,Synthetic Security Co" {
		t.Fatalf("CLRA per contractor %v", clra)
	}
	// re-uploading the same file is idempotent: same ids, all updates or unchanged
	ids := map[string]string{}
	for c, l := range byCode {
		ids[c] = l["id"].(string)
	}
	m2 := a.startImport(wb)
	if m2["status"] != "ready" || importCount(m2, "locations_new") != 0 || importCount(m2, "locations_unchanged") != 3 || importCount(m2, "locations_updated") != 0 || importCount(m2, "entities_new") != 0 {
		t.Fatalf("re-upload %v", m2)
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m2["id"].(string)+"/commit", nil), 200, "recommit")
	after := map[string]string{}
	for _, l := range a.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		lm := l.(map[string]any)
		after[lm["name"].(string)] = lm["id"].(string)
	}
	for code, l := range byCode {
		if after[l["name"].(string)] != ids[code] {
			t.Fatalf("re-upload changed the id of %s", code)
		}
	}
	// another organisation cannot see the import
	b := e.client().mustRegister("imp-b@example.com")
	if r := b.do("GET", "/onboarding/imports/"+id, nil); r.Status != 404 {
		t.Fatalf("cross-org import %d", r.Status)
	}
}

func TestOnboardingImportErrorsSaveNothingAndReportPerRow(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("imp-err@example.com")
	locs := [][]string{
		locRowOf("A1", "Synthetic one", "", "641604", "", "factory", ""),
		locRowOf("A1", "Synthetic two", "", "641604", "", "factory", ""),         // duplicate code
		locRowOf("A3", "Synthetic three", "", "12", "Tamil Nadu", "factory", ""), // bad pincode
		locRowOf("A4", "Synthetic four", "", "641604", "", "warehouse", ""),      // unknown type
		locRowOf("A5", "Synthetic five", "", "641604", "", "factory", "federal"), // bad government
		locRowOf("A6", "Synthetic six", "NOPE", "641604", "", "factory", ""),     // unknown company
	}
	cons := [][]string{{"ZZ9", "Synthetic contractor", "", "", "", "", ""}}
	regs := [][]string{{"A1", "gst", "x", ""}}
	m := a.startImport(importWorkbook(t, nil, locs, cons, regs))
	if m["status"] != "invalid" || m["error_count"].(float64) < 7 {
		t.Fatalf("invalid file %v", m)
	}
	text := strings.Join(orgAnyStrings(m["errors"]), "\n")
	for _, want := range []string{`Locations row 3, Location Code: duplicate location code "A1" (also on row 2)`, `Locations row 4, Pincode: pincode "12" is not valid`, "unknown establishment type \"warehouse\"", "appropriate government must be central or state",
		"Company NOPE is not in the Entities sheet", "Unknown location code ZZ9", "unknown registration key \"gst\""} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	csv := a.do("GET", "/onboarding/imports/"+m["id"].(string)+"/errors.csv", nil)
	if csv.Status != 200 || !strings.HasPrefix(string(csv.Body), "sheet,row,column,message,code") || !strings.Contains(string(csv.Body), "Locations,4,Pincode") {
		t.Fatalf("error report %d %s", csv.Status, csv.Body)
	}
	if r := a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil); r.Status != 409 {
		t.Fatalf("commit of an invalid file %d", r.Status)
	}
	if n := len(a.do("GET", "/locations", nil).json(t)["locations"].([]any)); n != 0 {
		t.Fatalf("invalid file saved %d locations", n)
	}
	// a workbook without a Locations sheet, and a missing column
	b, _ := writeXLSX([]xlsxSheet{{Name: "Other", Rows: [][]string{{"x"}}}})
	if m := a.startImport(b); m["status"] != "invalid" {
		t.Fatalf("no Locations sheet %v", m)
	}
	b, _ = writeXLSX([]xlsxSheet{{Name: "Locations", Rows: [][]string{{"Location Name"}, {"x"}}}})
	if m := a.startImport(b); !strings.Contains(strings.Join(orgAnyStrings(m["errors"]), " "), "Missing required column: Location Code.") {
		t.Fatalf("missing column %v", m)
	}
}

// 36 states and union territories (the catalogue's "New Delhi" alias aside).
func importStates() []string {
	var out []string
	for _, s := range indianStates {
		if s != "New Delhi" {
			out = append(out, s)
		}
	}
	return out
}

var importTypeMixes = []string{"shop;commercial", "factory", "factory;contractor_site", "bocw_site", "ismw;contractor_site", "shop", "plantation", "mine", "motor_transport", "beedi_cigar", "other", "commercial;contractor_site"}

func TestOnboardingImportAtScaleAndEmployeesAcrossManyLocations(t *testing.T) {
	n := 10000
	if testing.Short() {
		n = 1000
	}
	e := newEnv(t)
	a := e.client().mustRegister("scale@example.com")
	states := importStates()
	locs := make([][]string, 0, n)
	var cons [][]string
	for i := 0; i < n; i++ {
		st := states[i%len(states)]
		types := importTypeMixes[i%len(importTypeMixes)]
		gov := "state"
		if i%7 == 0 {
			gov = "central"
		}
		r := locRowOf(fmt.Sprintf("L%05d", i), fmt.Sprintf("Synthetic site %05d", i), "", fmt.Sprintf("%06d", 110001+i%800000), st, types, gov)
		if strings.Contains(types, "ismw") {
			r = setCol(r, "ISMW Home States", "Bihar")
		}
		locs = append(locs, r)
		if strings.Contains(types, "contractor_site") {
			cons = append(cons, []string{fmt.Sprintf("L%05d", i), "Synthetic contractor", "", "", "", "", ""})
		}
	}
	wb := importWorkbook(t, nil, locs, cons, nil)
	start := time.Now()
	m := a.startImport(wb)
	validate := time.Since(start)
	if m["status"] != "ready" || importCount(m, "locations_new") != n {
		t.Fatalf("scale import %v", m["errors"])
	}
	start = time.Now()
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	commit := time.Since(start)
	start = time.Now()
	page := a.do("GET", "/entities/"+orgTestItems(t, a.do("GET", "/entities", nil))[0]["id"].(string)+"/locations?limit=500", nil)
	listTime := time.Since(start)
	if page.Status != 200 || page.json(t)["next"] == "" {
		t.Fatalf("paged list %d", page.Status)
	}
	// GET /locations paged, searched and filtered (every location picker uses it)
	var orgListTime, searchTime time.Duration
	for _, c := range []struct {
		path string
		took *time.Duration
	}{{"/locations?limit=100", &orgListTime}, {"/locations?limit=20&q=l0099&type=factory", &searchTime}} {
		start = time.Now()
		r := a.do("GET", c.path, nil)
		*c.took = time.Since(start)
		if r.Status != 200 || r.json(t)["total"].(float64) < 1 {
			t.Fatalf("%s %d %.200s", c.path, r.Status, r.Body)
		}
	}
	// re-upload: idempotent upsert of every row
	start = time.Now()
	m2 := a.startImport(wb)
	revalidate := time.Since(start)
	if importCount(m2, "locations_new") != 0 || importCount(m2, "locations_updated") != 0 || importCount(m2, "locations_unchanged") != n {
		t.Fatalf("re-upload counts %v", m2["counts"])
	}
	// applicability over every location with the real engine and library
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	all, _ := e.srv.repo.ListLocations(a.org)
	start = time.Now()
	items := eng.Resolve(lib, all, workforce.BundleRequest{PeriodFrom: "2025-10", PeriodTo: "2025-10"})
	resolve := time.Since(start)
	if len(items) == 0 {
		t.Fatal("no applicability rows")
	}
	// an employee upload that spans many locations, matched by location code
	spread := 500
	if spread > n {
		spread = n
	}
	emps := [][]string{{"employee_code", "name", "location_name"}}
	months := [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"}}
	for i := 0; i < spread*2; i++ {
		code, loc := fmt.Sprintf("E%05d", i), fmt.Sprintf("L%05d", i%spread)
		emps = append(emps, []string{code, fmt.Sprintf("Synthetic worker %d", i), loc})
		months = append(months, []string{code, loc, "2026-09", "26", "20000.00", "0.00", "20000.00"})
	}
	payroll, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: months}})
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	up := a.upload("payroll.xlsx", payroll)
	uploadTime := time.Since(start)
	if up.Status != 201 {
		t.Fatalf("employee upload over %d locations %d %.400s", spread, up.Status, up.Body)
	}
	if got := len(up.json(t)["location_ids"].([]any)); got != spread {
		t.Fatalf("employee upload spans %d locations, want %d", got, spread)
	}
	report := fmt.Sprintf("| %d locations | validate %s | commit %s | paged list (500) %s | /locations page (100) %s | search %s | re-validate %s | resolve 1 month %s (%d rows) | %d employees across %d locations upload %s |\n",
		n, validate.Round(time.Millisecond), commit.Round(time.Millisecond), listTime.Round(time.Millisecond), orgListTime.Round(time.Millisecond), searchTime.Round(time.Millisecond), revalidate.Round(time.Millisecond),
		resolve.Round(time.Millisecond), len(items), spread*2, spread, uploadTime.Round(time.Millisecond))
	t.Log(report)
	if p := os.Getenv("RECORDS_SCALE_REPORT"); p != "" {
		_ = os.WriteFile(p, []byte(report), 0o600)
	}
}

// A location added on screen keeps no code when its profile is refused; the
// bulk row with its name and a valid code gives it that code (staging said
// "already exists with another code", though it had none).
func TestOnboardingImportAdoptsLocationWithoutCode(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("imp-adopt@example.com")
	add := orgMustStatus(t, a.do("POST", "/locations", map[string]any{"name": "Synthetic Orphan Two", "state": "Karnataka", "city": "Bengaluru", "pin": "560001", "establishment_types": []string{"shop"}}), 201, "add")
	id := add["id"].(string)
	m := a.startImport(importWorkbook(t, nil, [][]string{locRowOf("ORPH2", "Synthetic Orphan Two", "", "560001", "Karnataka", "shop", "")}, nil, nil))
	if m["status"] != "ready" {
		t.Fatalf("adopt import %v", m)
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	locs := a.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(locs) != 1 || locs[0].(map[string]any)["id"] != id {
		t.Fatalf("want the on-screen location adopted, got %v", locs)
	}
	loc := a.do("GET", "/locations/"+id+"/profile", nil).json(t)["location"].(map[string]any)
	if code := loc["profile"].(map[string]any)["code"]; fmt.Sprint(code) != "ORPH2" {
		t.Fatalf("adopted location code %v", code)
	}
}
