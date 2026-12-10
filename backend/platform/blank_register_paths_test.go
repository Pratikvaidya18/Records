package platform

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// Paths that used to issue a blank (or another place's) register. Each test
// drives renderItem through POST /bundles with a recording renderer, so it
// checks the rows the renderer is given, not a helper's return value.

func blankPathEnv(t *testing.T) (*testEnv, *client) {
	t.Helper()
	col := func(k, label, b string) workforce.Column { return workforce.Column{Key: k, Label: label, Binding: b} }
	lib := fakeLib{entries: []workforce.FormatEntry{
		{ID: "t-wages", ActCode: "se", State: "Karnataka", FormCode: "Form T", Title: "Register of wages", Regime: "pre_code", EstTypes: []string{"shop"},
			Columns: []workforce.Column{col("c01", "Sl. No.", "calc.serial"), col("c02", "Name", "emp.name"), col("c03", "Gross", "month.gross")}},
		{ID: "t-employment", ActCode: "se", State: "Karnataka", FormCode: "Form U", Title: "Register of employment", Regime: "pre_code", EstTypes: []string{"shop"},
			Columns: []workforce.Column{col("c01", "Sl. No.", "calc.serial"), col("c02", "Name", "emp.name")}},
	}}
	rend := &fakeRenderer{}
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, lib, rend, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock, dir: t.TempDir()}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e, e.client().mustRegister("blank-paths@example.com")
}

func blankPathPlace(t *testing.T, c *client, name string) string {
	t.Helper()
	r := c.do("POST", "/locations", map[string]any{"name": name, "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}})
	if r.Status != 201 {
		t.Fatalf("location %s: %d %s", name, r.Status, r.Body)
	}
	return r.json(t)["id"].(string)
}

func blankPathData(t *testing.T, e *testEnv, c *client, emps []workforce.Employee, months []workforce.MonthRecord) string {
	t.Helper()
	seen := map[string]bool{}
	var periods []string
	for _, m := range months {
		if !seen[m.Period] {
			seen[m.Period] = true
			periods = append(periods, m.Period)
		}
	}
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: c.org, Name: "Blank path data (synthetic)", Origin: "upload", Periods: periods,
		Employees: emps, Months: months, CreatedAt: e.clock.Now()}
	if err := e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	return ds.ID
}

func bpEmp(code, loc string) workforce.Employee {
	return workforce.Employee{Code: code, Name: "Worker " + code, LocationID: loc, Gender: "M"}
}

func bpMonth(code, loc, period string) workforce.MonthRecord {
	return workforce.MonthRecord{EmployeeCode: code, LocationID: loc, Period: period, Gross: "15000.00", TotalDeduct: "0.00", NetPaid: "15000.00",
		Earnings: map[string]string{}, Deductions: map[string]string{}}
}

// runBlankPath runs one bundle and returns its items by location id, and
// the render requests by location id.
func runBlankPath(t *testing.T, e *testEnv, c *client, body map[string]any) (map[string]map[string]any, map[string]workforce.RenderRequest) {
	t.Helper()
	before := len(e.rend.requests())
	r := c.do("POST", "/bundles", body)
	if r.Status != 202 {
		t.Fatalf("bundle: %d %s", r.Status, r.Body)
	}
	done := c.waitBundle(r.json(t)["id"].(string))
	items := map[string]map[string]any{}
	for _, x := range done["items"].([]any) {
		it := x.(map[string]any)
		items[it["location_id"].(string)] = it
	}
	reqs := map[string]workforce.RenderRequest{}
	for _, q := range e.rend.requests()[before:] {
		reqs[q.Location.ID] = q
	}
	return items, reqs
}

// A file whose rows are all for one known establishment must not print its
// people on the other establishments' registers (f75ca93 copied them onto
// every establishment of a run over all places).
func TestSinglePlaceFileStaysOnItsOwnEstablishment(t *testing.T) {
	e, c := blankPathEnv(t)
	blr := blankPathPlace(t, c, "Bengaluru HO")
	mys := blankPathPlace(t, c, "Mysuru plant")
	ds := blankPathData(t, e, c, []workforce.Employee{bpEmp("M1", mys), bpEmp("M2", mys)},
		[]workforce.MonthRecord{bpMonth("M1", mys, "2026-09"), bpMonth("M2", mys, "2026-09")})
	items, reqs := runBlankPath(t, e, c, map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-wages"}})
	if q, ok := reqs[mys]; !ok || len(q.Months) != 2 {
		t.Fatalf("Mysuru register: rendered %v with %d rows", ok, len(q.Months))
	}
	if q, ok := reqs[blr]; ok {
		t.Fatalf("Bengaluru HO printed Mysuru's %d row(s)", len(q.Months))
	}
	if msg, _ := items[blr]["error"].(string); !strings.Contains(msg, "Mysuru plant") && !strings.Contains(msg, mys) {
		t.Fatalf("Bengaluru HO item should say the rows are for Mysuru: %v", items[blr])
	}
}

// A single place the organisation does not know is printed on the
// establishment the user chose alone, with the file's name stated; in a run
// over several establishments it is not copied onto each of them.
func TestUnknownSinglePlaceNeedsOneChosenEstablishment(t *testing.T) {
	e, c := blankPathEnv(t)
	blr := blankPathPlace(t, c, "Bengaluru HO")
	mys := blankPathPlace(t, c, "Mysuru plant")
	ds := blankPathData(t, e, c, []workforce.Employee{bpEmp("U1", "Mumbai HO"), bpEmp("U2", "Mumbai HO")},
		[]workforce.MonthRecord{bpMonth("U1", "Mumbai HO", "2026-09"), bpMonth("U2", "Mumbai HO", "2026-09")})
	all := map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-wages"}}
	_, reqs := runBlankPath(t, e, c, all)
	if len(reqs) != 0 {
		t.Fatalf("the Mumbai HO rows were printed on %d establishment(s) of an all-places run", len(reqs))
	}
	one := map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-wages"}, "location_ids": []string{blr}}
	_, reqs = runBlankPath(t, e, c, one)
	q, ok := reqs[blr]
	if !ok || len(q.Months) != 2 {
		t.Fatalf("chosen establishment: rendered %v with %d rows", ok, len(q.Months))
	}
	if !strings.Contains(q.Status, "The file named this place Mumbai HO; printed on Bengaluru HO.") {
		t.Fatalf("the file's place name is not stated: %q", q.Status)
	}
	_ = mys
}

// Rows read as this place by the fallback carry their earlier months too
// (registers with a running balance use History).
func TestFallbackRowsCarryHistory(t *testing.T) {
	ds := workforce.Dataset{Months: []workforce.MonthRecord{
		bpMonth("U1", "Mumbai HO", "2026-07"), bpMonth("U1", "Mumbai HO", "2026-08"), bpMonth("U1", "Mumbai HO", "2026-09"),
	}}
	months, history := monthsForRegister(ds, workforce.Location{ID: "loc_1", Name: "Packfora Mumbai"}, "2026-09")
	if len(months) != 1 || len(history) != 2 {
		t.Fatalf("months %d history %d, want 1 and 2", len(months), len(history))
	}
	for _, h := range history {
		if h.LocationID != "loc_1" {
			t.Fatalf("history row kept the file's place %q", h.LocationID)
		}
	}
}

// The loose name match must not hand one establishment's rows to another
// whose name is contained in it ("Pune" in "Pune East plant").
func TestLooseNameMatchSkipsAnotherEstablishment(t *testing.T) {
	e, c := blankPathEnv(t)
	pune := blankPathPlace(t, c, "Pune")
	east := blankPathPlace(t, c, "Pune East")
	ds := blankPathData(t, e, c, []workforce.Employee{bpEmp("P1", "Pune East plant"), bpEmp("N1", "Nashik")},
		[]workforce.MonthRecord{bpMonth("P1", "Pune East plant", "2026-09"), bpMonth("N1", "Nashik", "2026-09")})
	_, reqs := runBlankPath(t, e, c, map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-wages"}})
	if q, ok := reqs[pune]; ok {
		t.Fatalf("Pune printed %d row(s) of Pune East plant", len(q.Months))
	}
	if q, ok := reqs[east]; !ok || len(q.Months) != 1 || q.Months[0].EmployeeCode != "P1" {
		t.Fatalf("Pune East register: rendered %v rows %+v", ok, q.Months)
	}
}

// A register of wages for a month that is not in the file must be refused
// with the months the file does have, not issued as names over empty pay
// columns.
func TestWageRegisterForAMonthNotInTheFileIsRefused(t *testing.T) {
	e, c := blankPathEnv(t)
	blr := blankPathPlace(t, c, "Bengaluru HO")
	ds := blankPathData(t, e, c, []workforce.Employee{bpEmp("B1", blr), bpEmp("B2", blr)},
		[]workforce.MonthRecord{bpMonth("B1", blr, "2026-08"), bpMonth("B2", blr, "2026-08")})
	items, reqs := runBlankPath(t, e, c, map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-wages"}})
	if q, ok := reqs[blr]; ok {
		t.Fatalf("a wage register for 2026-09 was issued from a 2026-08 file: %d employee(s), %d row(s)", len(q.Employees), len(q.Months))
	}
	if msg, _ := items[blr]["error"].(string); !strings.Contains(msg, "2026-08") {
		t.Fatalf("the refusal should name the months in the file: %v", items[blr])
	}
	// A register with no month facts still lists the people.
	_, reqs = runBlankPath(t, e, c, map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-employment"}})
	if q, ok := reqs[blr]; !ok || len(q.Employees) != 2 {
		t.Fatalf("register of employment: rendered %v with %d employee(s)", ok, len(q.Employees))
	}
}

// Employees stored under the establishment's name reach the renderer as this
// establishment's people (the renderer drops anyone with another location
// id, so they used to vanish and the register printed with no rows).
func TestEmployeesUnderThePlaceNameAreListed(t *testing.T) {
	e, c := blankPathEnv(t)
	blr := blankPathPlace(t, c, "Bengaluru HO")
	ds := blankPathData(t, e, c, []workforce.Employee{bpEmp("B1", "Bengaluru HO"), bpEmp("B2", "bengaluru ho")}, nil)
	_, reqs := runBlankPath(t, e, c, map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-employment"}})
	q, ok := reqs[blr]
	if !ok || len(q.Employees) != 2 {
		t.Fatalf("register of employment: rendered %v with %d employee(s)", ok, len(q.Employees))
	}
	for _, emp := range q.Employees {
		if emp.LocationID != blr {
			t.Fatalf("employee %s reached the renderer under %q; the renderer drops it", emp.Code, emp.LocationID)
		}
	}
}

// A mapped file whose rows all lack an employee code reads as nothing; it
// stays refused (parseUpload: "no monthly rows found") instead of being
// saved as an empty dataset that prints blank registers. Regression guard.
func TestMappedFileWithNoRowsIsRefused(t *testing.T) {
	k := newReviewKit(t)
	csv := "Emp No,Employee Name,Father's Name,Branch,Salary Month,Basic Pay,HRA,Paid Days,Gross Salary,Total Deductions,Net Pay,Remarks (client)\n" +
		",Meera Iyer,Raman Iyer,Bengaluru HQ office,2026-09,20000.00,8000.00,30,28000.00,2400.00,25600.00,ok\n" +
		",Arjun Rao,Venkat Rao,Bengaluru HQ office,2026-09,18000.00,7000.00,30,25000.00,2160.00,22840.00,\n"
	up := bExpect(t, k.prep.mapUpload("client-nocodes.csv", []byte(csv), nil), 201, "")
	mappings := map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Father's Name": "father_or_spouse", "Branch": "location_name",
		"Salary Month": "period", "Basic Pay": "earn_basic", "HRA": "earn_hra", "Paid Days": "days_payable", "Gross Salary": "gross",
		"Total Deductions": "total_deductions", "Net Pay": "net_paid", "Remarks (client)": "remarks"}
	r := k.prep.do("POST", "/mapping/uploads/"+up["id"].(string)+"/convert", map[string]any{"mappings": mappings, "name": "No codes"})
	if r.Status != 422 {
		t.Fatalf("a mapped file with no usable row was saved: %d %s", r.Status, r.Body)
	}
}

// Path I: pay rows whose employee code is not in the employee list still
// print, and the register's notice (status line, PDF footer) names the codes.
func TestPayRowsWithoutEmployeeMasterWarn(t *testing.T) {
	e, c := blankPathEnv(t)
	blr := blankPathPlace(t, c, "Bengaluru HO")
	ds := blankPathData(t, e, c, []workforce.Employee{bpEmp("B1", blr)},
		[]workforce.MonthRecord{bpMonth("B1", blr, "2026-09"), bpMonth("X9", blr, "2026-09"), bpMonth("X10", blr, "2026-09")})
	items, reqs := runBlankPath(t, e, c, map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-wages"}})
	q, ok := reqs[blr]
	if !ok || len(q.Months) != 3 {
		t.Fatalf("register: rendered %v with %d rows (%v)", ok, len(q.Months), items[blr])
	}
	want := "Pay rows for employee codes X10, X9 are not in the employee list"
	if !strings.Contains(q.Status, want) || strings.Contains(q.Status, "B1") {
		t.Fatalf("status should name only the missing codes; got %q", q.Status)
	}
	// Since 54c3bfb the register footer carries data warnings only, not the
	// bundle status text ("Prepared from client data" heads the README).
	if strings.Contains(q.Status, bundleStatusText) {
		t.Fatalf("the register footer should carry only the data warning: %q", q.Status)
	}
	// Everyone known: no warning.
	ds = blankPathData(t, e, c, []workforce.Employee{bpEmp("B1", blr)}, []workforce.MonthRecord{bpMonth("B1", blr, "2026-09")})
	_, reqs = runBlankPath(t, e, c, map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{"t-wages"}})
	if q := reqs[blr]; strings.Contains(q.Status, "not in the employee list") {
		t.Fatalf("no codes are missing, yet: %q", q.Status)
	}
}

func TestMissingEmployeeNoteCapsTheList(t *testing.T) {
	var codes []string
	for i := 0; i < 12; i++ {
		codes = append(codes, fmt.Sprintf("C%02d", i))
	}
	n := missingEmployeeNote(codes)
	if !strings.Contains(n, "C09 and 2 more") || strings.Contains(n, "C10") {
		t.Fatalf("note: %q", n)
	}
	if n := missingEmployeeNote([]string{"X9"}); !strings.HasPrefix(n, "Pay rows for employee code X9 are") {
		t.Fatalf("single: %q", n)
	}
}
