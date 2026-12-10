package platform

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// rat parses an exact decimal string.
func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("not a decimal: %q", s)
	}
	return r
}

func ratRoundHalfUp(r *big.Rat) *big.Int { // r ≥ 0
	x := new(big.Rat).Add(r, big.NewRat(1, 2))
	return new(big.Int).Quo(x.Num(), x.Denom())
}

func ratCeil(r *big.Rat) *big.Int {
	q, m := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if m.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

func sumMap(t *testing.T, m map[string]string) *big.Rat {
	s := new(big.Rat)
	for _, v := range m {
		s.Add(s, rat(t, v))
	}
	return s
}

func demoIDs() map[string]string {
	ids := map[string]string{}
	for i, l := range demoLocations {
		ids[l.Name] = "loc_" + strings.Repeat(string(rune('a'+i)), 24)
	}
	return ids
}

func TestSampleDatasetDeterministicAndArithmetic(t *testing.T) {
	ids := demoIDs()
	b1, b2 := buildDemoDataset(ids), buildDemoDataset(ids)
	j1, _ := json.Marshal(b1.ds)
	j2, _ := json.Marshal(b2.ds)
	if !bytes.Equal(j1, j2) {
		t.Fatal("demo dataset is not deterministic")
	}
	// Different location ids → same content hash.
	other := map[string]string{}
	for k := range ids {
		other[k] = "loc_" + strings.Repeat("9", 24) + k[:1]
	}
	if buildDemoDataset(other).ds.SourceHash != b1.ds.SourceHash {
		t.Fatal("content hash depends on location ids")
	}
	ds := b1.ds
	if len(ds.Employees) != 28 || !reflect.DeepEqual(ds.Periods, []string{"2025-10", "2025-12", "2026-08", "2026-09"}) {
		t.Fatalf("employees %d periods %v", len(ds.Employees), ds.Periods)
	}
	perLoc := map[string]int{}
	byName := map[string]string{}
	for n, id := range ids {
		byName[id] = n
	}
	emp := map[string]workforce.Employee{}
	for _, e := range ds.Employees {
		perLoc[byName[e.LocationID]]++
		emp[e.Code] = e
	}
	want := map[string]int{"Bengaluru HQ office": 8, "Pune plant": 9, "Chennai contractor site": 7, "Gurugram sales office": 4}
	if !reflect.DeepEqual(perLoc, want) {
		t.Fatalf("per location %v", perLoc)
	}
	if emp["KD001"].Name != "ರವಿ ಕುಮಾರ್" {
		t.Fatal("Kannada name missing")
	}
	for _, r := range string(j1) {
		if (r >= 0x0B80 && r <= 0x0BFF) || (r >= 0x0900 && r <= 0x097F) {
			t.Fatalf("Tamil/Devanagari character %q present", r)
		}
	}
	locState := map[string]string{}
	for _, l := range demoLocations {
		locState[ids[l.Name]] = l.State
	}
	type key struct{ code, period string }
	planted := map[string]bool{}
	allowOver50 := map[string]bool{}
	belowMW := map[key]bool{}
	for _, m := range ds.Months {
		e := emp[m.EmployeeCode]
		if !strings.HasPrefix(m.Source, "synthetic:demo/Monthly/") {
			t.Fatalf("source %q", m.Source)
		}
		// every value is an exact decimal string
		for _, v := range []string{m.Gross, m.TotalDeduct, m.NetPaid, m.RateOfWages} {
			if _, err := parseMoney(v); err != nil || !strings.Contains(v, ".") {
				t.Fatalf("not exact money: %q", v)
			}
		}
		earn := sumMap(t, m.Earnings)
		ded := sumMap(t, m.Deductions)
		gross, total, net := rat(t, m.Gross), rat(t, m.TotalDeduct), rat(t, m.NetPaid)
		if earn.Cmp(gross) != 0 {
			diff := new(big.Rat).Sub(gross, earn)
			if m.EmployeeCode != "KD013" || m.Period != "2026-08" || diff.Cmp(big.NewRat(500, 1)) != 0 {
				t.Fatalf("%s %s gross %s ≠ Σ earnings %s", m.EmployeeCode, m.Period, m.Gross, earn.FloatString(2))
			}
			planted["gross"] = true
			t.Logf("planted gross: %s %s stated %s, Σ earnings %s", m.EmployeeCode, m.Period, m.Gross, earn.FloatString(2))
		}
		if ded.Cmp(total) != 0 {
			t.Fatalf("%s %s total deductions mismatch", m.EmployeeCode, m.Period)
		}
		if new(big.Rat).Sub(gross, total).Cmp(net) != 0 {
			t.Fatalf("%s %s net mismatch", m.EmployeeCode, m.Period)
		}
		// attendance consistency
		if len(m.Attendance) != daysInPeriod(m.Period) {
			t.Fatalf("%s %s attendance length %d", m.EmployeeCode, m.Period, len(m.Attendance))
		}
		cnt := map[string]int{}
		for _, a := range m.Attendance {
			cnt[a]++
		}
		if itoa(cnt["P"]) != m.DaysWorked || itoa(cnt["P"]+cnt["L"]+cnt["WO"]+cnt["H"]) != m.DaysPayable || itoa(cnt["WO"]) != m.WeeklyOffs {
			t.Fatalf("%s %s attendance counts %v vs worked %s payable %s", m.EmployeeCode, m.Period, cnt, m.DaysWorked, m.DaysPayable)
		}
		leave := 0
		for _, v := range m.LeaveDays {
			leave += int(rat(t, v).Num().Int64())
		}
		if leave != cnt["L"] {
			t.Fatalf("%s %s leave %d vs L %d", m.EmployeeCode, m.Period, leave, cnt["L"])
		}
		// PF: 12% of min(basic+DA, ceiling) rounded to rupee
		ceiling := big.NewRat(15000, 1)
		if m.Period == "2026-09" {
			ceiling = big.NewRat(25000, 1)
		}
		base := new(big.Rat).Add(rat(t, m.Earnings["basic"]), rat(t, m.Earnings["da"]))
		if base.Cmp(ceiling) > 0 {
			base = ceiling
		}
		wantPF := ratRoundHalfUp(new(big.Rat).Mul(base, big.NewRat(12, 100)))
		if rat(t, m.Deductions["pf"]).Cmp(new(big.Rat).SetInt(wantPF)) != 0 {
			t.Fatalf("%s %s PF %s want %s", m.EmployeeCode, m.Period, m.Deductions["pf"], wantPF)
		}
		// ESI: 0.75% of gross (Σ earnings), rounded up, when gross ≤ 21000
		wantESI := big.NewInt(0)
		if earn.Cmp(big.NewRat(21000, 1)) <= 0 {
			wantESI = ratCeil(new(big.Rat).Mul(earn, big.NewRat(75, 10000)))
			if e.ESINo == "" {
				t.Fatalf("%s ESI deducted without ESI number", e.Code)
			}
		}
		if rat(t, m.Deductions["esi"]).Cmp(new(big.Rat).SetInt(wantESI)) != 0 {
			t.Fatalf("%s %s ESI %s want %s", m.EmployeeCode, m.Period, m.Deductions["esi"], wantESI)
		}
		// UAN planted
		if e.UAN == "" {
			if e.Code != "KD024" || rat(t, m.Deductions["pf"]).Sign() <= 0 {
				t.Fatalf("unexpected missing UAN %s", e.Code)
			}
			planted["uan"] = true
		}
		// allowances (HRA + conveyance + OT, excluded under s.2(y)) > 50% of remuneration
		excl := new(big.Rat).Add(rat(t, m.Earnings["hra"]), rat(t, m.Earnings["conveyance"]))
		excl.Add(excl, rat(t, m.Earnings["ot_wages"]))
		// The planted quarterly-overtime month pays 80 OT hours, so its OT
		// wages exceed half the remuneration by design.
		plantedOT := e.Code == plantOTCode && m.Period == "2025-10"
		if !plantedOT && new(big.Rat).Mul(excl, big.NewRat(2, 1)).Cmp(earn) > 0 {
			allowOver50[e.Code] = true
		}
		// minimum wage on the monthly rate (basic + DA) against the demo table
		if mw, entry, ok := demoMinimumWage(locState[m.LocationID], e.SkillCategory, m.Period); ok {
			rate, _ := parseMoney(m.RateOfWages)
			if rate < mw {
				belowMW[key{e.Code, m.Period}] = true
				t.Logf("below MW: %s %s rate %s < %s (%s, %s)", e.Code, m.Period, m.RateOfWages, fmtMoney(mw), entry.State, entry.Provenance.Status)
			}
		}
		// attendance codes valid
		for _, a := range m.Attendance {
			if a != "" && !contains(attCodes, a) {
				t.Fatalf("bad code %q", a)
			}
		}
	}
	if !planted["gross"] || !planted["uan"] {
		t.Fatalf("planted issues missing: %v", planted)
	}
	if !reflect.DeepEqual(allowOver50, map[string]bool{"KD005": true}) {
		t.Fatalf("allowance >50%% employees: %v", allowOver50)
	}
	for k := range belowMW {
		if k.code != "KD020" {
			t.Fatalf("unplanted below-minimum-wage case %v", k)
		}
	}
	if len(belowMW) != 4 {
		t.Fatalf("KD020 should be below the sample table in all 4 periods: %v", belowMW)
	}
	// joiner and leaver
	periodsOf := map[string][]string{}
	for _, m := range ds.Months {
		periodsOf[m.EmployeeCode] = append(periodsOf[m.EmployeeCode], m.Period)
	}
	if len(periodsOf["KD016"]) != 3 || periodsOf["KD016"][0] != "2025-12" {
		t.Fatalf("joiner periods %v", periodsOf["KD016"])
	}
	for _, m := range ds.Months {
		if m.EmployeeCode == "KD027" && m.Period == "2026-09" && m.Attendance[15] != "" {
			t.Fatal("leaver has attendance after DOL")
		}
	}
	events := 0
	for _, m := range ds.Months {
		events += len(m.Fines) + len(m.Advances) + len(m.Damages)
	}
	// Three original events plus the planted excessive fine (validation rules).
	if events != 4 || len(ds.Months) != 28*4-1 {
		t.Fatalf("events %d months %d", events, len(ds.Months))
	}
}

func TestSampleEndpointIdempotentLocations(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("demo@example.com")
	r1 := c.do("POST", "/datasets/sample", map[string]any{"template": "demo"})
	r2 := c.do("POST", "/datasets/sample", map[string]any{"template": "demo"})
	if r1.Status != 201 || r2.Status != 201 {
		t.Fatalf("%d %d", r1.Status, r2.Status)
	}
	m1, m2 := r1.json(t), r2.json(t)
	if m1["source_hash"] != m2["source_hash"] || m1["employee_count"].(float64) != 28 {
		t.Fatalf("hash/employees %v %v", m1["source_hash"], m1["employee_count"])
	}
	locs := c.do("GET", "/locations", nil).json(t)["locations"].([]any)
	if len(locs) != 4 {
		t.Fatalf("locations created %d", len(locs))
	}
	other := e.client().mustRegister("demo2@example.com")
	if other.do("POST", "/datasets/sample", map[string]any{"template": "demo"}).json(t)["source_hash"] != m1["source_hash"] {
		t.Fatal("sample differs between orgs")
	}
	if r := c.do("POST", "/datasets/sample", map[string]any{"template": "other"}); r.Status != 422 {
		t.Fatalf("unknown template %d", r.Status)
	}
}

func TestInputTemplateRoundTrip(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("tpl@example.com")
	r := c.do("GET", "/templates/input.xlsx", nil)
	if r.Status != 200 || !bytes.HasPrefix(r.Body, []byte("PK")) {
		t.Fatalf("template %d", r.Status)
	}
	book, err := readXLSX(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(book.Order, []string{"Locations", "Employees", "Monthly", "Attendance", "Events", "Accidents", "Maternity", "Leave", // Leave since f0428a4
		"Notices", "Notice_Wage_Rates", "Notice_Fines", "Notice_Rest_Days", "Notice_Comp_Holidays", "Notice_Shifts", "Notice_Workers", "Notice_ICC", "Notice_Holidays", "Bonus", "README"}) {
		t.Fatalf("sheets %v", book.Order)
	}
	if len(book.Sheets["README"]) < 100 {
		t.Fatalf("README too short: %d rows", len(book.Sheets["README"]))
	}
	up := c.upload("records-input-template.xlsx", r.Body)
	if up.Status != 201 {
		t.Fatalf("upload template: %d %s", up.Status, up.Body)
	}
	id := up.json(t)["id"].(string)
	var ds workforce.Dataset
	json.Unmarshal(c.do("GET", "/datasets/"+id, nil).Body, &ds)
	if len(ds.Employees) != 1 || len(ds.Months) != 1 {
		t.Fatalf("example rows: %d employees %d months", len(ds.Employees), len(ds.Months))
	}
	m := ds.Months[0]
	if ds.Employees[0].Code != "EXAMPLE001" || m.Gross != "30000.00" || m.Earnings["basic"] != "15000.00" || m.Deductions["pf"] != "1800.00" ||
		m.Period != "2026-08" || len(m.Attendance) != 31 || m.Attendance[0] != "P" || m.Attendance[1] != "WO" || len(m.Advances) != 1 || m.Advances[0].Amount != "1000.00" {
		t.Fatalf("example values: %+v", m)
	}
	if !strings.HasPrefix(m.Source, "upload:sha256=") || !strings.HasSuffix(m.Source, "/Monthly/2") || !strings.HasPrefix(ds.SourceHash, "sha256:") {
		t.Fatalf("provenance %q %q", m.Source, ds.SourceHash)
	}
	if _, ok := m.Earnings["bonus"]; ok {
		t.Fatal("blank earning became a value")
	}

	// Full demo round trip: sample → workbook → upload → identical facts.
	sid := c.sample()
	var sample workforce.Dataset
	json.Unmarshal(c.do("GET", "/datasets/"+sid, nil).Body, &sample)
	var locs []workforce.Location
	lb, _ := json.Marshal(c.do("GET", "/locations", nil).json(t)["locations"])
	json.Unmarshal(lb, &locs)
	wb, err := writeXLSX(datasetToSheets(sample, locs))
	if err != nil {
		t.Fatal(err)
	}
	up2 := c.upload("demo.xlsx", wb)
	if up2.Status != 201 {
		t.Fatalf("demo upload: %d %s", up2.Status, up2.Body)
	}
	var back workforce.Dataset
	json.Unmarshal(c.do("GET", "/datasets/"+up2.json(t)["id"].(string), nil).Body, &back)
	if !reflect.DeepEqual(back.Employees, sample.Employees) {
		t.Fatal("employees differ after round trip")
	}
	if len(back.Months) != len(sample.Months) {
		t.Fatalf("months %d vs %d", len(back.Months), len(sample.Months))
	}
	for i := range back.Months {
		a, b := back.Months[i], sample.Months[i]
		a.Source, b.Source = "", ""
		if !reflect.DeepEqual(a, b) {
			ja, _ := json.Marshal(a)
			jb, _ := json.Marshal(b)
			t.Fatalf("month %d differs:\n%s\n%s", i, ja, jb)
		}
	}
	if !reflect.DeepEqual(back.Periods, sample.Periods) {
		t.Fatalf("periods %v", back.Periods)
	}
}

// rewriteZip copies an xlsx, transforming one part and optionally adding one.
func rewriteZip(t *testing.T, data []byte, part string, fn func(string) string, extra string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == part && fn != nil {
			b = []byte(fn(string(b)))
		}
		w, _ := zw.Create(f.Name)
		w.Write(b)
	}
	if extra != "" {
		w, _ := zw.Create(extra)
		w.Write([]byte("fake"))
	}
	zw.Close()
	return buf.Bytes()
}

func TestUploadRejectsFormulasMacrosAndBadValues(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("bad@example.com")
	tpl, err := inputTemplateXLSX()
	if err != nil {
		t.Fatal(err)
	}
	// Monthly is sheet3; replace the gross cell with a formula.
	withFormula := rewriteZip(t, tpl, "xl/worksheets/sheet3.xml", func(s string) string {
		old := `t="inlineStr" s="2"><is><t xml:space="preserve">30000.00</t></is></c>`
		if !strings.Contains(s, old) {
			t.Fatal("gross cell not found")
		}
		return strings.Replace(s, old, `s="2"><f>SUM(AD2:AN2)</f><v>30000</v></c>`, 1)
	}, "")
	r := c.upload("formula.xlsx", withFormula)
	if r.Status != 422 {
		t.Fatalf("formula upload %d %s", r.Status, r.Body)
	}
	errs := r.json(t)["errors"].([]any)
	first := errs[0].(map[string]any)
	if first["sheet"] != "Monthly" || first["row"].(float64) != 2 || first["column"] != "gross" || !strings.Contains(first["message"].(string), "formula") {
		t.Fatalf("formula error %v", errs)
	}
	if lst := c.do("GET", "/datasets", nil).json(t)["datasets"].([]any); len(lst) != 0 {
		t.Fatal("dataset saved despite 422")
	}
	if lst := c.do("GET", "/locations", nil).json(t)["locations"].([]any); len(lst) != 0 {
		t.Fatal("locations created despite 422")
	}
	// macro part: since ed183fc the macro parts are dropped (stripMacros) and
	// the filled template's data is accepted
	if r := c.upload("macro.xlsx", rewriteZip(t, tpl, "", nil, "xl/vbaProject.bin")); r.Status != 201 {
		t.Fatalf("macro upload %d %s", r.Status, r.Body)
	}
	// bad values: money with 3 decimals, bad state, unknown column
	bad := rewriteZip(t, tpl, "xl/worksheets/sheet3.xml", func(s string) string {
		return strings.Replace(s, ">15000.00<", ">15000.005<", 1)
	}, "")
	bad = rewriteZip(t, bad, "xl/worksheets/sheet1.xml", func(s string) string {
		return strings.Replace(s, ">Karnataka<", ">Narnia<", 1)
	}, "")
	r = c.upload("bad.xlsx", bad)
	if r.Status != 422 {
		t.Fatalf("bad values %d", r.Status)
	}
	body := string(r.Body)
	for _, want := range []string{`"sheet":"Locations"`, "unknown state"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	// money written to three places is read (rounded to paise) and kept as an
	// intake note (DQ-016), not a rejection: see lenientAmount
	if strings.Contains(body, `"column":"earn_basic"`) {
		t.Fatalf("earn_basic 15000.005 rejected instead of noted: %s", body)
	}
	// not a spreadsheet
	if r := c.upload("x.pdf", []byte("%PDF-1.4")); r.Status != 415 {
		t.Fatalf("pdf upload %d", r.Status)
	}
}

func TestUploadMonthlyCSV(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("csv@example.com")
	c.sample() // creates the demo locations
	csvData := "employee_code,location_name,period,earn_basic,earn_da,deduct_pf,gross,total_deductions,net_paid\n" +
		"C001,Pune plant,2026-08,12000,3000,1800,15000,1800.00,13200.00\n"
	r := c.upload("monthly.csv", []byte(csvData))
	if r.Status != 201 {
		t.Fatalf("csv %d %s", r.Status, r.Body)
	}
	var ds workforce.Dataset
	json.Unmarshal(c.do("GET", "/datasets/"+r.json(t)["id"].(string), nil).Body, &ds)
	if len(ds.Months) != 1 || ds.Months[0].Gross != "15000.00" || ds.Months[0].Earnings["basic"] != "12000.00" {
		t.Fatalf("csv parsed %+v", ds.Months)
	}
	if r := c.upload("m.csv", []byte("employee_code,location_name,period,gross,total_deductions,net_paid\nC1,Nowhere,2026-08,=1+1,0,0\n")); r.Status != 422 ||
		!strings.Contains(string(r.Body), "formula") || !strings.Contains(string(r.Body), "unknown location") {
		t.Fatalf("csv errors %d %s", r.Status, r.Body)
	}
}
