// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Golden journey, API twin of frontend/e2e/golden-journey.spec.js (GJ-01..GJ-12):
// one continuous synthetic flow from onboarding a group to registers,
// returns, notices, the advisory report, an information request, approval,
// delivery, locking and the binder, with assertions at every step. It runs
// on the real format library, the real compliance engine and the real
// returns generator; only the PDF renderer is a recording fake, so every
// register's rows can be reconciled from what it was asked to print.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/notices"
	"interim-registers/pdfdoc"
	"interim-registers/returnsout"
	"interim-registers/signing"
	"interim-registers/workforce"
)

const gjPeriod = "2025-10" // a whole wage month before the Labour Codes (CLRA kept per contractor)

var gjLocations = []struct{ Code, Name, Company, PIN, State, Types, Gov, Zone, PE string }{
	{"PNQF", "Golden Pune factory", "GIND", "411001", "Maharashtra", "factory", "state", "Zone I", ""},
	{"BLRO", "Golden Bengaluru office", "GIND", "560001", "Karnataka", "shop;commercial", "state", "Zone I", ""},
	{"CHNC", "Golden Chennai contract site", "GSRV", "600032", "Tamil Nadu", "contractor_site", "state", "Zone A", "Golden Industries Pvt Ltd (synthetic)"},
	{"GGNC", "Golden Gurugram CPSU site", "GSRV", "122002", "Haryana", "contractor_site", "central", "", "Synthetic Central PSU Ltd"},
}

var gjContractors = map[string][]string{
	"Golden Chennai contract site": {"Alpha Facility Services LLP (synthetic)", "Beta Logistics LLP (synthetic)"},
	"Golden Gurugram CPSU site":    {"Gamma Services LLP (synthetic)"},
}

var gjNames = []string{"Arjun Rao", "Bina Kale", "Chetan Nair", "Divya Menon", "Eshan Iyer", "Farah Ali", "Gopal Joshi", "Hema Patil"}

// gjRow is one employee month of the client's payroll file. Figures
// reconcile by construction: gross = basic + DA + HRA + conveyance;
// PF = 12% of min(basic + DA, 15000); ESI = 0.75% of gross rounded up;
// PT = 200 for a man in Maharashtra; net = gross − PF − ESI − PT.
type gjRow struct {
	Code, Name, Gender, Location, Contractor string
	Basic, DA, HRA, Conv, Gross, PF, ESI, PT int
	Net, Present                             int
}

func gjPayroll() []gjRow {
	var rows []gjRow
	n := 0
	locs := append(gjLocations[:0:0], gjLocations...)
	sort.Slice(locs, func(i, j int) bool { return locs[i].Name < locs[j].Name })
	for _, l := range locs {
		for k := 0; k < 2; k++ {
			n++
			r := gjRow{Code: fmt.Sprintf("GJ%03d", n), Name: gjNames[n-1], Gender: map[int]string{0: "M", 1: "F"}[k], Location: l.Name,
				Basic: 9000 + n*250, DA: 2000, HRA: 4000, Conv: 1600}
			if cs := gjContractors[l.Name]; len(cs) > 0 {
				r.Contractor = cs[k%len(cs)]
			}
			r.Gross = r.Basic + r.DA + r.HRA + r.Conv
			r.PF = int(math.Round(float64(min(r.Basic+r.DA, 15000)) * 12 / 100))
			r.ESI = (r.Gross*75 + 9999) / 10000
			if l.State == "Maharashtra" && r.Gender == "M" {
				r.PT = 200
			}
			r.Net = r.Gross - r.PF - r.ESI - r.PT
			rows = append(rows, r)
		}
	}
	return rows
}

func gjSundays() map[int]bool {
	out := map[int]bool{}
	for d := 1; d <= 31; d++ {
		if time.Date(2025, 10, d, 0, 0, 0, 0, time.UTC).Weekday() == time.Sunday {
			out[d] = true
		}
	}
	return out
}

// gjCSV is the client-format file; revised renames Net Pay, drops Skill and
// adds OT Hours.
func gjCSV(rows []gjRow, revised bool) []byte {
	head := []string{"Emp ID", "Employee Name", "Father/Husband Name", "Gender", "DOB", "Date of Joining", "Designation", "Dept", "Branch", "Agency Firm Nm",
		"Address", "Mobile No", "PAN No", "Bank A/c No", "Nominee", "Wage Month", "Monthly Rate", "Paid Days", "Days Present", "Basic Salary", "D.A.", "HRA",
		"CNV-ALW", "Gross Earnings", "PF Deduction", "ESIC-EE Amt", "Prof Tax", "Total Deductions", "Net Pay", "Pay Date", "Pay Mode", "UAN No", "ESI IP No", "Skill"}
	if revised {
		head[28] = "Net Salary"
		head = append(head[:33], "OT Hours")
	}
	sun := gjSundays()
	for d := 1; d <= 31; d++ {
		head = append(head, strconv.Itoa(d))
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(head)
	for i, r := range rows {
		n := i + 1
		rec := []string{r.Code, r.Name, "Synthetic Parent " + strconv.Itoa(n), r.Gender, fmt.Sprintf("1990-0%d-15", 1+n%8), "2024-04-01", "Operator", "Operations",
			r.Location, r.Contractor, fmt.Sprintf("Synthetic address %d Demo Road", n), strconv.Itoa(9000000000 + n), fmt.Sprintf("ABCPE%dF", 1000+n),
			fmt.Sprintf("XXXXXX%d", 1000+n), "Synthetic Nominee " + strconv.Itoa(n), gjPeriod, strconv.Itoa(r.Basic + r.DA), "31", strconv.Itoa(31 - len(sun)),
			gjMoney(r.Basic), gjMoney(r.DA), gjMoney(r.HRA), gjMoney(r.Conv), gjMoney(r.Gross), gjMoney(r.PF), gjMoney(r.ESI), gjMoney(r.PT),
			gjMoney(r.PF + r.ESI + r.PT), gjMoney(r.Net), "2025-11-07", "bank_transfer", strconv.Itoa(101100000000 + n), strconv.Itoa(3100000000 + n), "skilled"}
		if revised {
			rec = append(rec[:33], "0")
		}
		for d := 1; d <= 31; d++ {
			if sun[d] {
				rec = append(rec, "WO")
			} else {
				rec = append(rec, "P")
			}
		}
		_ = w.Write(rec)
	}
	w.Flush()
	return buf.Bytes()
}

func gjMoney(v int) string { return strconv.Itoa(v) + ".00" }

// gjRenderer records like fakeRenderer, writes a real (minimal) PDF so the
// registers can be signed digitally (D-025), and, like the real renderer,
// reports a bank IFSC column it could not fill as a missing value per
// employee, so a missing-information request can be raised for it.
type gjRenderer struct{ fakeRenderer }

func (f *gjRenderer) Render(ctx context.Context, r workforce.RenderRequest) (*workforce.RenderResult, error) {
	res, err := f.fakeRenderer.Render(ctx, r)
	if err != nil {
		return res, err
	}
	res.PDF = pdfdoc.SimplePDF([][]string{{"SYNTHETIC register " + r.Entry.ID, r.Location.Name + " " + r.Period}})
	res.PDFSHA256 = sha256Hex(res.PDF)
	for _, c := range r.Entry.Columns {
		if c.Binding != "emp.bank_ifsc" {
			continue
		}
		for _, e := range r.Employees {
			if e.BankIFSC == "" {
				res.Missing = append(res.Missing, workforce.MissingFact{FormatID: r.Entry.ID, Column: c.Label, Binding: c.Binding, Employee: e.Code, Reason: "value_not_supplied"})
			}
		}
	}
	return res, nil
}

// gj is the journey's state and its small assertion helpers.
type gj struct {
	t     *testing.T
	e     *testEnv
	rend  *gjRenderer
	admin *client
}

func (g *gj) ok(r resp, status int, what string) map[string]any {
	g.t.Helper()
	if r.Status != status {
		g.t.Fatalf("%s: status %d, want %d: %.600s", what, r.Status, status, r.Body)
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return r.json(g.t)
	}
	return nil
}

func arr(v any) []any {
	a, _ := v.([]any)
	return a
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func gjEnv(t *testing.T) *gj {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	clock := &testClock{t: time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)}
	rend := &gjRenderer{}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, lib, rend, eng)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetReturnGenerator(returnsout.New(eng, rend, returnsout.Config{TemplatesDir: "../../formats/returns_karma_v0.9"}))
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	t.Cleanup(func() { hs.Close(); srv.Close() })
	e := &testEnv{t: t, srv: srv, http: hs, rend: &rend.fakeRenderer, clock: clock}
	if dir := filepath.Join("..", "..", "formats", "notices_karma_v1.0"); dirExists(dir) {
		p, err := notices.LoadPack(dir)
		if err != nil {
			t.Fatal(err)
		}
		_, why := notices.NewEngine(func(string) string { return "" }, nil)
		if err := srv.SetNoticeGenerator(&notices.Generator{Pack: p, Why: why, TempDir: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
	}
	return &gj{t: t, e: e, rend: rend}
}

// gjWaitBundle waits for a bundle and fails the calling (sub)test, not the parent.
func gjWaitBundle(t *testing.T, c *client, id string) map[string]any {
	t.Helper()
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); {
		r := c.do("GET", "/bundles/"+id, nil)
		var m map[string]any
		if err := json.Unmarshal(r.Body, &m); err != nil {
			t.Fatalf("bundle %s: %d %s", id, r.Status, r.Body)
		}
		switch m["status"] {
		case "done", "partial", "failed", "blocked":
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("bundle %s did not finish", id)
	return nil
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func TestGoldenFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("golden journey: long")
	}
	// D-025: signatures are enforced (the production default) for the whole
	// journey; registers are signed with a throwaway test certificate.
	enforceSignatures(t)
	empDocSigner = func() signing.Signer { return empDocTestSigner(t) }
	g := gjEnv(t)
	rows := gjPayroll()
	byCode := map[string]gjRow{}
	for _, r := range rows {
		byCode[r.Code] = r
	}
	var (
		locID     = map[string]string{} // name → id
		entID     = map[string]string{}
		tplID     string
		dsID      string
		bundleID  string
		bundle    map[string]any
		prepID    string
		revID     string
		revClient *client
		prepEmail = "golden.prep@example.test"
		revEmail  = "golden.rev@example.test"
	)

	step := func(name string, f func(t *testing.T)) {
		if t.Failed() {
			return // a journey: later steps depend on earlier ones
		}
		t.Run(name, f)
	}

	t.Run("GJ-01 onboard a group: 2 companies, 4 locations, contractors, central sphere", func(t *testing.T) {
		g.t = t
		g.admin = g.e.client().mustRegister("golden.admin@example.test")
		ents := [][]string{
			{"GIND", "Golden Industries Pvt Ltd (synthetic)", "Golden Industries", "", "", "", "private_limited", "Synthetic address: 1 Demo Road, Pune", "Maharashtra", "", "manufacturing", "IN"},
			{"GSRV", "Golden Services Pvt Ltd (synthetic)", "Golden Services", "", "", "", "private_limited", "Synthetic address: 2 Demo Road, Chennai", "Tamil Nadu", "GIND", "facility_services", "IN"}}
		var locs, cons [][]string
		for _, l := range gjLocations {
			r := locRowOf(l.Code, l.Name, l.Company, l.PIN, l.State, l.Types, l.Gov)
			r = setCol(r, "MW Zone", l.Zone)
			r = setCol(r, "Principal Employer", l.PE)
			r = setCol(r, "Headcount band", "20-49")
			locs = append(locs, r)
			for i, c := range gjContractors[l.Name] {
				cons = append(cons, []string{l.Code, c, "Synthetic contractor address " + strconv.Itoa(i+1), fmt.Sprintf("SYN-CLRA-%s-%d", l.Code, i+1), "2027-03-31", "Housekeeping", "30"})
			}
		}
		regs := [][]string{{"PNQF", "factory_licence", "SYN-MH-FAC-1", "2027-12-31"}, {"PNQF", "pt_registration", "SYN-MH-PT-1", ""}, {"BLRO", "se", "SYN-KA-SE-1", ""},
			{"BLRO", "pt_registration", "SYN-KA-PT-1", ""}, {"CHNC", "clra_rc", "SYN-TN-CLRA-RC-1", ""}, {"GGNC", "clra_rc", "SYN-CL-CLRA-RC-1", ""}}
		for _, l := range gjLocations {
			regs = append(regs, []string{l.Code, "pf_code", "SYN-PF-" + l.Code, ""}, []string{l.Code, "esi_code", "SYN-ESI-" + l.Code, ""})
		}
		book := importWorkbook(t, ents, locs, cons, regs)
		job := g.admin.startImport(book)
		if job["status"] != "ready" || importCount(job, "entities_new") != 2 || importCount(job, "locations_new") != 4 || importCount(job, "contractors") != 3 {
			t.Fatalf("import: %v", job)
		}
		g.ok(g.admin.do("POST", "/onboarding/imports/"+str(job["id"])+"/commit", map[string]any{}), 200, "commit")
		for _, x := range arr(g.ok(g.admin.do("GET", "/entities", nil), 200, "entities")["items"]) {
			if c := str(obj(x)["code"]); c != "" {
				entID[c] = str(obj(x)["id"])
			}
		}
		if len(entID) != 2 {
			t.Fatalf("entities: %v", entID)
		}
		for _, x := range arr(g.ok(g.admin.do("GET", "/locations", nil), 200, "locations")["locations"]) {
			locID[str(obj(x)["name"])] = str(obj(x)["id"])
		}
		for _, l := range gjLocations {
			m := obj(g.ok(g.admin.do("GET", "/locations/"+locID[l.Name]+"/profile", nil), 200, "profile")["location"])
			if str(m["state"]) != l.State || str(m["entity_id"]) != entID[l.Company] || str(m["appropriate_government"]) != l.Gov {
				t.Errorf("%s: %v", l.Name, m)
			}
			var names []string
			for _, c := range arr(obj(m["profile"])["contractors"]) {
				names = append(names, str(obj(c)["name"]))
			}
			if fmt.Sprint(names) != fmt.Sprint(gjContractors[l.Name]) && !(len(names) == 0 && len(gjContractors[l.Name]) == 0) {
				t.Errorf("%s contractors %v", l.Name, names)
			}
		}
		// the minimum-wage zone reaches the location the checks read
		if l, err := g.e.srv.repo.Location(g.admin.org, locID["Golden Pune factory"]); err != nil || l.MWZone != "Zone I" {
			t.Errorf("Pune MW zone %q (%v)", l.MWZone, err)
		}
		again := g.admin.startImport(book)
		if importCount(again, "locations_unchanged") != 4 || importCount(again, "locations_new") != 0 {
			t.Fatalf("re-upload not idempotent: %v", again["counts"])
		}
		g.ok(g.admin.do("POST", "/checkout", map[string]any{"plan_id": "platinum", "tier": "platinum", "months": 1}), 201, "checkout")
	})

	step("GJ-02 tailored template, client file, synonyms and a saved mapping template", func(t *testing.T) {
		g.t = t
		var ids []string
		for _, id := range locID {
			ids = append(ids, id)
		}
		tpl := g.admin.do("POST", "/templates/input.xlsx", map[string]any{"location_ids": ids, "period": gjPeriod, "tier": "basic"})
		if tpl.Status != 200 || !bytes.HasPrefix(tpl.Body, []byte("PK")) {
			t.Fatalf("tailored template %d %.200s", tpl.Status, tpl.Body)
		}
		up := g.ok(g.admin.mapUpload("golden-client.csv", gjCSV(rows, false), nil), 201, "upload")
		cols := map[string]map[string]any{}
		for _, c := range arr(up["columns"]) {
			cols[str(obj(c)["header"])] = obj(c)
		}
		for h, want := range map[string]string{"Emp ID": "employee_code", "Basic Salary": "earn_basic", "Branch": "location_name", "Net Pay": "net_paid"} {
			if str(cols[h]["target"]) != want {
				t.Errorf("%s → %q, want %s", h, cols[h]["target"], want)
			}
		}
		// headers the dictionaries do not know become organisation synonyms;
		// a header a dictionary already maps must map to the right field
		synonyms := 0
		for label, target := range map[string]string{"CNV-ALW": "earn_conveyance", "Agency Firm Nm": "contractor", "ESIC-EE Amt": "deduct_esi"} {
			if got := str(cols[label]["target"]); got != "" {
				if got != target {
					t.Errorf("%s proposed as %s, want %s", label, got, target)
				}
				continue
			}
			g.ok(g.admin.do("POST", "/mapping/synonyms", map[string]any{"label": label, "target": target}), 201, "synonym "+label)
			synonyms++
		}
		if synonyms == 0 {
			t.Errorf("no header needed an organisation synonym")
		}
		// "Days Present" is ambiguous: a decision, never a synonym
		if r := g.admin.do("POST", "/mapping/synonyms", map[string]any{"label": "Days Present", "target": "days_worked"}); r.Status != 422 {
			t.Fatalf("ambiguous synonym accepted: %d %s", r.Status, r.Body)
		}
		v := g.ok(g.admin.do("GET", "/mapping/uploads/"+str(up["id"]), nil), 200, "upload view")
		maps := map[string]string{}
		for _, c := range arr(v["columns"]) {
			h, tg := str(obj(c)["header"]), str(obj(c)["target"])
			if h == "CNV-ALW" && str(obj(c)["source"]) != "synonym" {
				t.Errorf("Conv Allow source %v", obj(c)["source"])
			}
			if _, err := strconv.Atoi(h); err == nil {
				tg = "d" + h
			}
			maps[h] = tg
		}
		maps["Bank A/c No"], maps["Paid Days"], maps["Days Present"] = "bank_account_masked", "days_payable", "days_worked"
		tm := g.ok(g.admin.do("POST", "/mapping/templates", map[string]any{"name": "Golden client payroll", "mappings": maps, "defaults": map[string]string{}}), 201, "template")
		tplID = str(tm["id"])
		if gate := obj(tm["gate"]); gate["mandatory_mapped"] != gate["mandatory_total"] {
			t.Errorf("template gate %v", gate)
		}
	})

	step("GJ-03 a revised file: template matched, drift shown, only new columns undecided", func(t *testing.T) {
		g.t = t
		up := g.ok(g.admin.mapUpload("golden-client-revised.csv", gjCSV(rows, true), nil), 201, "upload 2")
		match := false
		for _, m := range arr(up["template_matches"]) {
			if str(obj(m)["id"]) == tplID && num(obj(m)["overlap_pct"]) >= 80 {
				match = true
			}
		}
		if !match {
			t.Fatalf("template not matched: %v", up["template_matches"])
		}
		v := g.ok(g.admin.do("GET", "/mapping/uploads/"+str(up["id"])+"?template_id="+tplID, nil), 200, "drift")
		d := obj(obj(v["template"])["drift"])
		// PG-L06: a new column with no non-zero value (OT Hours is all "0") is
		// counted apart as a new empty column, not listed as new in the file.
		if d["changed"] != true || fmt.Sprint(d["missing_in_file"]) != "[net pay skill]" || fmt.Sprint(d["new_in_file"]) != "[Net Salary]" || num(d["new_empty_columns"]) != 1 {
			t.Fatalf("drift %v", d)
		}
		maps := map[string]string{}
		var fresh []string
		for _, c := range arr(v["columns"]) {
			h := str(obj(c)["header"])
			maps[h] = str(obj(c)["target"])
			if str(obj(c)["source"]) != "template" {
				fresh = append(fresh, h)
			}
		}
		sort.Strings(fresh)
		if fmt.Sprint(fresh) != "[Net Salary OT Hours]" || maps["Net Salary"] != "net_paid" || maps["OT Hours"] != "ot_hours" {
			t.Fatalf("undecided %v; Net Salary → %q, OT Hours → %q", fresh, maps["Net Salary"], maps["OT Hours"])
		}
		c := g.ok(g.admin.do("POST", "/mapping/uploads/"+str(up["id"])+"/convert", map[string]any{"mappings": maps, "defaults": map[string]string{},
			"name": "golden payroll " + gjPeriod, "template_id": tplID, "template_version": 1}), 201, "convert")
		dsID = str(obj(c["dataset"])["id"])
	})

	step("GJ-04 validate at Free, Basic, Premium, Platinum; lower tiers list what did not run", func(t *testing.T) {
		g.t = t
		ds := g.ok(g.admin.do("GET", "/datasets/"+dsID, nil), 200, "dataset")
		if len(arr(ds["employees"])) != 8 || len(arr(ds["months"])) != 8 {
			t.Fatalf("dataset sizes %d/%d", len(arr(ds["employees"])), len(arr(ds["months"])))
		}
		for _, m := range arr(ds["months"]) {
			x := obj(m)
			r := byCode[str(x["employee_code"])]
			if str(x["gross"]) != gjMoney(r.Gross) || str(x["net_paid"]) != gjMoney(r.Net) || str(obj(x["earnings"])["conveyance"]) != "1600.00" || str(x["days_worked"]) != strconv.Itoa(31-len(gjSundays())) {
				t.Errorf("%s: %v", r.Code, x)
			}
		}
		for _, e := range arr(ds["employees"]) {
			if x := obj(e); str(x["contractor"]) != byCode[str(x["code"])].Contractor {
				t.Errorf("%s contractor %q", x["code"], x["contractor"])
			}
		}
		tiers := []string{"free", "basic", "premium", "platinum"}
		prev := 0
		for i, tier := range tiers {
			rep := g.ok(g.admin.do("POST", "/validations", map[string]any{"dataset_id": dsID, "periods": []string{gjPeriod}, "tier": tier}), 200, "validate "+tier)
			locked := map[string]int{}
			for _, r := range arr(rep["rules"]) {
				if str(obj(r)["status"]) == "locked" {
					locked[str(obj(r)["tier"])]++
				}
			}
			for _, h := range tiers[i+1:] {
				if locked[h] == 0 {
					t.Errorf("%s: no %s rules listed as not run", tier, h)
				}
			}
			for _, h := range tiers[:i+1] {
				if locked[h] != 0 {
					t.Errorf("%s: %d %s rules locked", tier, locked[h], h)
				}
			}
			// each paid tier adds checks; Platinum adds rules that may not
			// apply to this data, so it runs at least as many as Premium
			if n := num(rep["checks_run"]); n < prev || (n == prev && tier != "platinum") {
				t.Errorf("%s ran %d checks, not more than %d", tier, n, prev)
			} else {
				prev = n
			}
			for _, f := range arr(rep["findings"]) {
				x := obj(f)
				switch c := str(x["check"]); {
				case strings.HasPrefix(c, "FREE_GROSS") || strings.HasPrefix(c, "FREE_NET") || strings.HasPrefix(c, "FREE_DED"):
					t.Errorf("arithmetic finding on reconciled data: %v", x["message"])
				case c == "STAT-103" || c == "STAT-104" || c == "RECON-006" || c == "PF-005" || c == "ESI-004":
					t.Errorf("%s on a location that has the zone or registration: %v", c, x["message"])
				}
			}
		}
	})

	step("GJ-05 applicability per location, the central sphere and the why view", func(t *testing.T) {
		g.t = t
		g.ok(g.admin.do("POST", "/scope/versions", map[string]any{"period": gjPeriod, "note": "golden journey"}), 201, "scope")
		rows := arr(g.ok(g.admin.do("GET", "/scope/applicability", nil), 200, "applicability")["rows"])
		acts := map[string]map[string]bool{}
		var ggClra, chClra []map[string]any
		for _, r := range rows {
			x := obj(r)
			if str(x["status"]) != "applicable" {
				continue
			}
			n := str(x["location_name"])
			if acts[n] == nil {
				acts[n] = map[string]bool{}
			}
			acts[n][str(x["act_code"])] = true
			if str(x["act_code"]) == "clra" {
				if strings.Contains(n, "Gurugram") {
					ggClra = append(ggClra, x)
				} else {
					chClra = append(chClra, x)
				}
			}
		}
		want := map[string][2][]string{ // applicable, not applicable
			"Golden Pune factory":          {{"factories", "pf", "esi"}, {"clra", "se"}},
			"Golden Bengaluru office":      {{"se", "pf", "esi"}, {"clra", "factories"}},
			"Golden Chennai contract site": {{"clra"}, {"factories", "se"}},
			"Golden Gurugram CPSU site":    {{"clra"}, {"factories", "se"}},
		}
		for n, w := range want {
			for _, a := range w[0] {
				if !acts[n][a] {
					t.Errorf("%s: %s not applicable (%v)", n, a, acts[n])
				}
			}
			for _, a := range w[1] {
				if acts[n][a] {
					t.Errorf("%s: %s applicable", n, a)
				}
			}
		}
		for _, x := range ggClra {
			if !strings.Contains(str(x["format_id"]), "central") {
				t.Errorf("Gurugram (central sphere) CLRA format %s is not the Central one", x["format_id"])
			}
		}
		for _, x := range chClra {
			if !strings.Contains(str(x["format_id"]), "tamil-nadu") {
				t.Errorf("Chennai CLRA format %s is not the Tamil Nadu one", x["format_id"])
			}
		}
		if len(ggClra) == 0 || len(chClra) == 0 {
			t.Fatalf("CLRA rows: Gurugram %d, Chennai %d", len(ggClra), len(chClra))
		}
		why := obj(g.ok(g.admin.do("GET", "/scope/items/"+str(ggClra[0]["item_id"])+"/why", nil), 200, "why")["why"])
		if !strings.Contains(fmt.Sprint(why["triggers"]), "contractor_site") || str(why["regime"]) != "pre_code" || !strings.Contains(str(why["variant"]), "Central") {
			t.Errorf("why: %v", why)
		}
	})

	step("GJ-06 quick bundle: registers per location and per contractor, rows reconciled", func(t *testing.T) {
		g.t = t
		pv := g.ok(g.admin.do("POST", "/quick-bundles/preview", map[string]any{"preset": "month_registers", "dataset_id": dsID, "period_from": gjPeriod, "period_to": gjPeriod}), 200, "preview")
		run := g.ok(g.admin.do("POST", "/quick-bundles/run", map[string]any{"preset": "month_registers", "dataset_id": dsID, "period_from": gjPeriod, "period_to": gjPeriod}), 202, "run")
		bundleID = str(run["id"])
		bundle = gjWaitBundle(t, g.admin, bundleID)
		items := arr(bundle["items"])
		if len(items) != num(pv["registers"]) || len(items) == 0 {
			t.Fatalf("bundle has %d items, preview said %v", len(items), pv["registers"])
		}
		perLoc := map[string]int{}
		perCon := map[string]int{}
		for _, it := range items {
			x := obj(it)
			if str(x["status"]) != "done" {
				t.Logf("not rendered: %s %s %s: %v", x["location_name"], x["contractor"], x["format_id"], x["error"])
			}
			if str(x["status"]) != "done" && !strings.Contains(str(x["error"]), "blocked") {
				t.Errorf("item %v %s: %s %v", x["n"], x["format_id"], x["status"], x["error"])
			}
			perLoc[str(x["location_name"])]++
			if c := str(x["contractor"]); c != "" {
				perCon[c]++
				if !strings.Contains(str(x["pdf_path"]), "/Contractor - "+c+"/") {
					t.Errorf("contractor item not in its folder: %s", x["pdf_path"])
				}
			}
		}
		for _, l := range gjLocations {
			if perLoc[l.Name] == 0 {
				t.Errorf("no registers for %s", l.Name)
			}
		}
		for _, cs := range gjContractors {
			for _, c := range cs {
				if perCon[c] == 0 {
					t.Errorf("no registers kept for contractor %s", c)
				}
			}
		}
		if perCon[gjContractors["Golden Chennai contract site"][0]] != perCon[gjContractors["Golden Chennai contract site"][1]] {
			t.Errorf("contractors at one site keep different register sets: %v", perCon)
		}
		// every register printed the right workers: a contractor's register
		// only that contractor's, a site register everyone at the site; the
		// month figures reconcile to the payroll and their totals.
		reqs := g.rend.requests()
		if len(reqs) == 0 {
			t.Fatal("nothing rendered")
		}
		pure := map[string]int{}
		pureF := map[string]int{}
		for _, rq := range reqs {
			// a contractor's register carries that contractor in its header
			// (the location's contractor line) and lists only its workers
			con := ""
			for _, cs := range gjContractors {
				for _, c := range cs {
					if strings.HasPrefix(rq.Location.Contractor, c) {
						con = c
					}
				}
			}
			want := map[string]bool{}
			for _, r := range rows {
				if r.Location == rq.Location.Name {
					want[r.Code] = true
				}
			}
			only := con != "" && len(rq.Employees) > 0
			for _, e := range rq.Employees {
				if !want[e.Code] {
					t.Errorf("%s %s printed %s from another location", rq.Location.Name, rq.Entry.ID, e.Code)
				}
				if e.Contractor != con {
					only = false
				}
			}
			if con != "" && !only {
				var who []string
				for _, e := range rq.Employees {
					who = append(who, e.Code+"/"+e.Contractor)
				}
				t.Logf("contractor %s register %s printed %v", con, rq.Entry.ID, who)
			}
			if only {
				pure[con]++
				pureF[con+"|"+rq.Entry.ID]++
				want = map[string]bool{}
				for _, r := range rows {
					if r.Location == rq.Location.Name && r.Contractor == con {
						want[r.Code] = true
					}
				}
			}
			gross, net := 0, 0
			for _, m := range rq.Months {
				r, ok := byCode[m.EmployeeCode]
				if !ok || r.Location != rq.Location.Name {
					t.Errorf("%s printed a stranger %s", rq.Entry.ID, m.EmployeeCode)
					continue
				}
				if m.Gross != gjMoney(r.Gross) || m.NetPaid != gjMoney(r.Net) || m.Deductions["pf"] != gjMoney(r.PF) || m.Deductions["esi"] != gjMoney(r.ESI) {
					t.Errorf("%s %s: gross %s net %s pf %s esi %s", rq.Entry.ID, r.Code, m.Gross, m.NetPaid, m.Deductions["pf"], m.Deductions["esi"])
				}
				g2, _ := strconv.ParseFloat(m.Gross, 64)
				n2, _ := strconv.ParseFloat(m.NetPaid, 64)
				gross, net = gross+int(g2), net+int(n2)
			}
			wantGross, wantNet := 0, 0
			for _, r := range rows {
				if want[r.Code] {
					wantGross, wantNet = wantGross+r.Gross, wantNet+r.Net
				}
			}
			if len(rq.Months) > 0 && len(rq.Months) == len(want) && (gross != wantGross || net != wantNet) {
				t.Errorf("%s %s totals gross %d net %d, want %d %d", rq.Location.Name, rq.Entry.ID, gross, net, wantGross, wantNet)
			}
		}
		for _, it := range items {
			x := obj(it)
			if c := str(x["contractor"]); c != "" && str(x["status"]) == "done" && pureF[c+"|"+str(x["format_id"])] == 0 {
				t.Errorf("%s register %s for %s was not rendered with only its workers", x["location_name"], x["format_id"], c)
			}
		}
	})

	step("GJ-07 returns files: ECR, ESIC and PT reconcile; LWF says it is not generated; verify_ecr.py passes", func(t *testing.T) {
		g.t = t
		items := arr(g.ok(g.admin.do("GET", "/returns?from="+gjPeriod+"&to="+gjPeriod, nil), 200, "returns")["items"])
		dir := t.TempDir()
		seen := map[string]int{}
		for _, it := range items {
			x := obj(it)
			ob, ln := str(x["obligation"]), str(x["location_name"])
			r := g.admin.do("POST", "/returns/"+str(x["id"])+"/generate", map[string]any{"dataset_id": dsID})
			if strings.HasPrefix(ob, "LWF") {
				if r.Status != 422 || str(r.json(t)["code"]) != "format_not_supported" {
					t.Errorf("LWF %s: %d %s", ln, r.Status, r.Body)
				}
				seen["lwf"]++
				continue
			}
			m := g.ok(r, 200, "generate "+ob+" "+ln)
			if st := str(m["status"]); st != "ready" && st != "ready_with_warnings" {
				t.Errorf("%s %s: %s %v", ob, ln, st, m["findings"])
			}
			tot := obj(m["totals"])
			var mine []gjRow
			for _, rr := range rows {
				if rr.Location == ln {
					mine = append(mine, rr)
				}
			}
			sum := func(f func(gjRow) int) int {
				s := 0
				for _, rr := range mine {
					s += f(rr)
				}
				return s
			}
			switch {
			case strings.HasPrefix(ob, "EPF"):
				seen["ecr"]++
				if num(tot["members"]) != len(mine) || num(tot["gross_wages"]) != sum(func(r gjRow) int { return r.Gross }) ||
					num(tot["epf_wages"]) != sum(func(r gjRow) int { return min(r.Basic+r.DA, 15000) }) || num(tot["epf_contri_remitted"]) != sum(func(r gjRow) int { return r.PF }) {
					t.Errorf("ECR %s totals %v", ln, tot)
				}
				for _, f := range arr(m["files"]) {
					if name := str(obj(f)["name"]); strings.HasSuffix(name, ".txt") {
						raw := g.admin.do("GET", "/returns/"+str(x["id"])+"/files/"+name, nil)
						if err := os.WriteFile(filepath.Join(dir, name), raw.Body, 0o644); err != nil {
							t.Fatal(err)
						}
					}
				}
			case strings.HasPrefix(ob, "ESI"):
				seen["esi"]++
				if num(tot["members"]) != len(mine) || tot["ee_contribution"] != gjMoney(sum(func(r gjRow) int { return r.ESI })) ||
					tot["total_monthly_wages"] != gjMoney(sum(func(r gjRow) int { return r.Gross })) {
					t.Errorf("ESI %s totals %v", ln, tot)
				}
			case strings.HasPrefix(ob, "Professional"):
				seen["pt"]++
				if tot["pt_payable"] != gjMoney(sum(func(r gjRow) int { return r.PT })) {
					t.Errorf("PT %s totals %v", ln, tot)
				}
			}
		}
		if seen["ecr"] != 4 || seen["esi"] != 4 || seen["pt"] != 2 || seen["lwf"] != 1 {
			t.Fatalf("returns seen %v", seen)
		}
		py, err := exec.LookPath("python3")
		if err != nil {
			t.Log("python3 not found: qa/verify_ecr.py not run")
			return
		}
		dsFile, locFile := filepath.Join(dir, "ds.json"), filepath.Join(dir, "locations.json")
		_ = os.WriteFile(dsFile, g.admin.do("GET", "/datasets/"+dsID, nil).Body, 0o644)
		_ = os.WriteFile(locFile, g.admin.do("GET", "/locations", nil).Body, 0o644)
		out, err := exec.Command(py, "-I", filepath.Join("..", "..", "qa", "verify_ecr.py"), dsFile, locFile, dir).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "8 member lines verified") {
			t.Fatalf("verify_ecr.py: %v\n%s", err, out)
		}
	})

	step("GJ-08 notices for every location", func(t *testing.T) {
		g.t = t
		if g.e.srv.noticeGen() == nil {
			t.Skip("notices pack not present")
		}
		var ids []string
		for _, l := range gjLocations {
			ids = append(ids, locID[l.Name])
		}
		pk := g.ok(g.admin.do("POST", "/notices/packs", map[string]any{"location_ids": ids, "languages": []string{"en"}}), 202, "notices")
		done := g.admin.waitNoticePack(str(pk["id"]))
		if s := str(done["status"]); s != "done" && s != "partial" {
			t.Fatalf("notices %s: %v", s, done["error"])
		}
		per := map[string]int{}
		for _, f := range arr(done["files"]) {
			per[str(obj(f)["location_id"])]++
		}
		for _, l := range gjLocations {
			if per[locID[l.Name]] == 0 {
				t.Errorf("no notices for %s", l.Name)
			}
		}
	})

	step("GJ-09 advisory report for each audience: citations, penalties, next steps", func(t *testing.T) {
		g.t = t
		for _, aud := range []string{"payroll", "compliance", "management"} {
			raw := g.admin.do("GET", "/advisory?period="+gjPeriod+"&dataset_id="+dsID+"&audience="+aud, nil)
			rep := g.ok(raw, 200, "advisory "+aud)
			if str(rep["label"]) != "Advisory, not legal advice" || str(rep["regime"]) != "pre_code" || str(rep["audience"]) != aud {
				t.Fatalf("%s: label %v regime %v audience %v", aud, rep["label"], rep["regime"], rep["audience"])
			}
			if len(arr(rep["groups"])) == 0 || len(arr(rep["next_steps"])) == 0 || len(arr(rep["penalties"])) == 0 {
				t.Errorf("%s: groups %d, next steps %d, penalties %d", aud, len(arr(rep["groups"])), len(arr(rep["next_steps"])), len(arr(rep["penalties"])))
			}
			for _, gr := range arr(rep["groups"]) {
				for _, pa := range arr(obj(gr)["paras"]) {
					x := obj(pa)
					if str(obj(obj(x["provision"])["citation"])["legal_ref"]) == "" {
						t.Errorf("%s: paragraph %s has no citation", aud, x["no"])
					}
					if str(x["recommendation"]) == "" {
						t.Errorf("%s: paragraph %s has no recommendation", aud, x["no"])
					}
				}
			}
			for _, p := range arr(rep["penalties"]) {
				if x := obj(p); str(x["fine_imprisonment"]) == "" || len(arr(x["sources"])) == 0 {
					t.Errorf("%s: penalty %s has no amount or source", aud, x["id"])
				}
			}
			for _, n := range arr(rep["next_steps"]) {
				if x := obj(n); str(x["action"]) == "" || str(x["owner"]) == "" {
					t.Errorf("%s: next step without action or owner: %v", aud, x)
				}
			}
			if aud == "management" && bytes.Contains(raw.Body, []byte(`"GJ0`)) {
				t.Errorf("the management version carries employee codes")
			}
			var ar advisoryReport
			if err := json.Unmarshal(raw.Body, &ar); err != nil {
				t.Fatal(err)
			}
			doc, pages, _, err := advisoryHTML(&ar)
			if err != nil || pages == 0 || !strings.Contains(string(doc), "Advisory, not legal advice") {
				t.Fatalf("%s advisory HTML: %v pages %d", aud, err, pages)
			}
		}
		if r := g.admin.do("GET", "/advisory?period="+gjPeriod+"&dataset_id="+dsID+"&audience=board", nil); r.Status != 400 {
			t.Errorf("unknown audience: %d", r.Status)
		}
	})

	step("GJ-10 missing-information request answered; a new dataset version", func(t *testing.T) {
		g.t = t
		m := g.ok(g.admin.do("POST", "/members", map[string]any{"email": prepEmail, "name": "Golden preparer", "role": "company_user", "initial_password": "golden-pass-2026"}), 201, "preparer")
		prepID = str(m["id"])
		revID = str(g.ok(g.admin.do("POST", "/members", map[string]any{"email": revEmail, "name": "Golden reviewer", "role": "reviewer", "initial_password": "golden-pass-2026"}), 201, "reviewer")["id"])
		cand := g.ok(g.admin.do("GET", "/requests/candidates?bundle_id="+bundleID, nil), 200, "candidates")
		found := false
		for _, gr := range arr(cand["groups"]) {
			if str(obj(gr)["field"]) == "emp.bank_ifsc" {
				found = true
			}
		}
		if !found {
			t.Fatalf("bank IFSC is not a requestable missing field")
		}
		rq := g.ok(g.admin.do("POST", "/requests", map[string]any{"bundle_id": bundleID, "fields": []string{"emp.bank_ifsc"}, "assignee_id": prepID,
			"title": "Bank IFSC for the wage registers", "message": "Please supply the IFSC codes.", "due_date": "2026-10-31"}), 201, "request")
		if num(rq["item_count"]) != 8 {
			t.Fatalf("request items %v", rq["item_count"])
		}
		prep := g.e.login(prepEmail, "golden-pass-2026")
		var answers []map[string]any
		for i := range arr(rq["items"]) {
			answers = append(answers, map[string]any{"index": i, "value": fmt.Sprintf("SYNB0000%03d", 100+i)})
		}
		a := g.ok(prep.do("POST", "/requests/"+str(rq["id"])+"/answer", map[string]any{"answers": answers, "submit": true}), 200, "answer")
		if str(a["status"]) != "answered" || num(a["answered_count"]) != 8 {
			t.Fatalf("answer: %v %v", a["status"], a["answered_count"])
		}
		d := g.ok(g.admin.do("POST", "/requests/"+str(rq["id"])+"/decision", map[string]any{"decision": "accept", "note": "checked"}), 200, "accept")
		nd := str(d["result_dataset_id"])
		if nd == "" || nd == dsID {
			t.Fatalf("no new dataset version: %v", d)
		}
		// R12.04: an approval covers the dataset version, so the registers
		// are regenerated from the new version before approval.
		regen := g.ok(g.admin.do("POST", "/quick-bundles/run", map[string]any{"preset": "month_registers", "dataset_id": nd, "period_from": gjPeriod, "period_to": gjPeriod}), 202, "regenerate")
		bundleID = str(regen["id"])
		bundle = gjWaitBundle(t, g.admin, bundleID)
		ds := g.ok(g.admin.do("GET", "/datasets/"+nd, nil), 200, "new version")
		if !strings.Contains(str(ds["name"]), "v2") || !strings.Contains(str(ds["provenance"]), "Golden preparer") {
			t.Errorf("version name %q provenance %q", ds["name"], ds["provenance"])
		}
		for _, e := range arr(ds["employees"]) {
			if !strings.HasPrefix(str(obj(e)["bank_ifsc"]), "SYNB0000") {
				t.Errorf("%s IFSC %q", obj(e)["code"], obj(e)["bank_ifsc"])
			}
		}
		for _, e := range arr(g.ok(g.admin.do("GET", "/datasets/"+dsID, nil), 200, "old version")["employees"]) {
			if str(obj(e)["bank_ifsc"]) != "" {
				t.Errorf("the original version changed: %v", obj(e)["bank_ifsc"])
			}
		}
	})

	step("GJ-11 approved by a different user, signed (digitally and by hand) before delivery by link, receipt recorded", func(t *testing.T) {
		g.t = t
		if revID == "" {
			t.Fatal("no reviewer")
		}
		if r := g.admin.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bundleID, "recipient": map[string]any{"kind": "external", "name": "Synthetic Auditor"}}); r.Status != 409 {
			t.Fatalf("delivered before approval: %d %s", r.Status, r.Body)
		}
		ap := g.ok(g.admin.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bundleID, "reviewer_id": revID, "note": "October 2025 registers"}), 201, "approval")
		vh := str(ap["version_hash"])
		if r := g.admin.do("POST", "/approvals/"+str(ap["id"])+"/decision", map[string]any{"decision": "approve", "note": "self check", "expected_version_hash": vh}); r.Status != 403 {
			t.Fatalf("maker approved own request: %d %s", r.Status, r.Body)
		}
		revClient = g.e.login(revEmail, "golden-pass-2026")
		dec := g.ok(revClient.do("POST", "/approvals/"+str(ap["id"])+"/decision", map[string]any{"decision": "approve", "note": "totals and contractor registers checked", "expected_version_hash": vh}), 200, "approve")
		if str(dec["status"]) != "approved" || str(dec["decided_by_name"]) != "Golden reviewer" {
			t.Fatalf("decision: %v", dec)
		}
		// D-025: nothing is delivered or locked while a register is unsigned.
		sig := g.ok(g.admin.do("GET", "/bundles/"+bundleID+"/signatures", nil), 200, "signatures")
		regs := arr(sig["registers"])
		if sig["blocked"] != true || sig["enforcement"] != "enforce" || num(sig["unsigned"]) != len(regs) || len(regs) == 0 {
			t.Fatalf("signatures before signing: blocked %v enforcement %v unsigned %v of %d", sig["blocked"], sig["enforcement"], sig["unsigned"], len(regs))
		}
		if r := g.admin.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bundleID, "recipient": map[string]any{"kind": "external", "name": "Synthetic Auditor"}}); r.Status != 409 || !strings.Contains(string(r.Body), "unsigned_registers") {
			t.Fatalf("delivered unsigned: %d %s", r.Status, r.Body)
		}
		if r := revClient.do("POST", "/bundles/"+bundleID+"/lock", map[string]any{"confirm": true, "comment": "unsigned"}); r.Status != 409 || !strings.Contains(string(r.Body), "unsigned_registers") {
			t.Fatalf("locked unsigned: %d %s", r.Status, r.Body)
		}
		// one register signed by hand (a scan of its signed pages), then the rest digitally
		scan := pdfdoc.SimplePDF([][]string{{"Signed pages (SYNTHETIC scan)"}})
		first := num(obj(regs[0])["n"])
		if r := g.admin.handSign(t, bundleID, first, scan); r.Status != 201 {
			t.Fatalf("hand-signed %d: %d %s", first, r.Status, r.Body)
		}
		var v SignedBundleVersion
		sr := g.admin.do("POST", "/bundles/"+bundleID+"/sign", map[string]any{})
		if err := json.Unmarshal(sr.Body, &v); err != nil || sr.Status != 200 || v.Signed == 0 || !v.TestOnly {
			t.Fatalf("digital signing: %d %.300s", sr.Status, sr.Body)
		}
		// registers the employer may not sign (a contractor's own registers) are signed by
		// hand by that party and their scans uploaded
		handN := 1
		for _, x := range arr(g.ok(g.admin.do("GET", "/bundles/"+bundleID+"/signatures", nil), 200, "signatures")["registers"]) {
			if str(obj(x)["signed"]) == "" {
				if r := g.admin.handSign(t, bundleID, num(obj(x)["n"]), scan); r.Status != 201 {
					t.Fatalf("hand-signed %v: %d %s", obj(x)["n"], r.Status, r.Body)
				}
				handN++
			}
		}
		sig = g.ok(g.admin.do("GET", "/bundles/"+bundleID+"/signatures", nil), 200, "signatures")
		if sig["blocked"] != false || num(sig["unsigned"]) != 0 {
			t.Fatalf("signatures after signing: %v", sig)
		}
		t.Logf("registers: %d, signed digitally %d, by hand %d", len(regs), v.Signed, handN)
		ln := g.ok(g.admin.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": bundleID, "expires_in_hours": 48,
			"recipient": map[string]any{"kind": "external", "name": "Synthetic Auditor", "email": "auditor@example.test"}, "note": "October registers"}), 201, "link")
		tok := str(ln["token"])
		if tok == "" {
			u := str(ln["url"])
			tok = u[strings.LastIndex(u, "/")+1:]
		}
		pub := g.e.client()
		info := g.ok(pub.do("GET", "/shared/"+tok, nil), 200, "shared")
		if info["approved"] != true {
			t.Errorf("shared info %v", info)
		}
		// D-025: the recipient gets the signed registers, not the unsigned render; the
		// approval stays on the approved ZIP and records the signed pack made from it
		dl := pub.do("GET", "/shared/"+tok+"/download", nil)
		sum := sha256.Sum256(dl.Body)
		packSHA, approvedHash, approvalID := hex.EncodeToString(sum[:]), vh, str(ap["id"])
		if dl.Status != 200 || packSHA != str(ln["artefact_sha256"]) || packSHA == str(bundle["zip_sha256"]) || str(info["artefact_sha256"]) != packSHA ||
			str(info["approved_sha256"]) != str(bundle["zip_sha256"]) || dl.Header.Get("X-Approved-SHA256") != str(bundle["zip_sha256"]) {
			t.Fatalf("download %d sha %s, link %v, info %v", dl.Status, packSHA, ln["artefact_sha256"], info)
		}
		files, err := zipFiles(dl.Body)
		if err != nil {
			t.Fatal(err)
		}
		var man SignedManifest
		if err := json.Unmarshal(files[signedManifestName], &man); err != nil {
			t.Fatalf("signature manifest: %v", err)
		}
		states := map[int]string{}
		for _, x := range arr(sig["registers"]) {
			states[num(obj(x)["n"])] = str(obj(x)["signed"])
		}
		if man.Approved.VersionHash != approvedHash || man.Approved.ZipSHA256 != str(bundle["zip_sha256"]) || man.Unsigned != 0 ||
			len(man.Registers) != len(regs) || man.Digital == 0 || man.Hand == 0 {
			t.Fatalf("manifest: %d registers, %d digital, %d by hand, %d unsigned; approved %+v", len(man.Registers), man.Digital, man.Hand, man.Unsigned, man.Approved)
		}
		for _, m := range man.Registers {
			f := files[m.Path]
			if f == nil || sha256Hex(f) != m.SHA256 || m.Signature != states[m.N] {
				t.Fatalf("register %d: manifest %+v, state %q, file present %v", m.N, m, states[m.N], f != nil)
			}
			if m.Signature == "digital" && !signing.VerifyPDF(f).AllValid {
				t.Fatalf("register %d: the delivered PAdES signature does not verify", m.N)
			}
			if m.Signature == "hand" && !bytes.Equal(f, scan) {
				t.Fatalf("register %d: the delivered file is not the uploaded scan", m.N)
			}
		}
		rc := arr(g.ok(g.admin.do("GET", "/delivery/receipts?subject_id="+bundleID, nil), 200, "receipts")["receipts"])
		if len(rc) != 1 || str(obj(rc[0])["channel"]) != "link" || obj(rc[0])["approved"] != true || str(obj(rc[0])["artefact_sha256"]) != packSHA {
			t.Fatalf("receipts %v", rc)
		}
		apv := g.ok(g.admin.do("GET", "/approvals/"+approvalID, nil), 200, "approval")
		if str(apv["status"]) != "approved" || str(apv["version_hash"]) != approvedHash || len(arr(apv["signed_copies"])) != 1 ||
			str(obj(arr(apv["signed_copies"])[0])["sha256"]) != packSHA {
			t.Fatalf("approval after signed delivery %v", apv)
		}
		// the member's in-app ZIP is now the unsigned working copy, and says so
		if bv := g.ok(g.admin.do("GET", "/bundles/"+bundleID, nil), 200, "bundle"); bv["signed_pack"] != true {
			t.Fatalf("bundle view signed_pack %v", bv["signed_pack"])
		}
	})

	step("GJ-12 locked as final, registers of record kept, binder exported with every register, audit trail intact", func(t *testing.T) {
		g.t = t
		// a preparer cannot lock; the approver locks the approved version as final
		prep := g.e.login(prepEmail, "golden-pass-2026")
		if r := prep.do("POST", "/bundles/"+bundleID+"/lock", map[string]any{"confirm": true, "comment": "x"}); r.Status != 403 {
			t.Errorf("preparer locked a pack: %d", r.Status)
		}
		lk := g.ok(revClient.do("POST", "/bundles/"+bundleID+"/lock", map[string]any{"confirm": true, "comment": "Final October 2025 registers, approved"}), 201, "lock")
		if str(lk["zip_sha256"]) != str(bundle["zip_sha256"]) || str(lk["locked_name"]) != "Golden reviewer" {
			t.Errorf("lock %v", lk)
		}
		if r := g.admin.do("POST", "/bundles/"+bundleID+"/lock", map[string]any{"confirm": true, "comment": "again"}); r.Status != 409 {
			t.Errorf("second lock %d", r.Status)
		}
		// D-025: the signed copies are the employer's registers of record, one per register
		done := 0
		for _, it := range arr(bundle["items"]) {
			if str(obj(it)["status"]) == "done" {
				done++
			}
		}
		// with a retention period set, each record is kept until its signing date plus that period
		g.ok(g.admin.do("PUT", "/privacy/retention", map[string]any{"bundles_months": 36, "datasets_months": 0}), 200, "retention")
		recs := arr(g.ok(g.admin.do("GET", "/registers-of-record?period="+gjPeriod, nil), 200, "registers of record")["registers"])
		kinds := map[string]int{}
		for _, x := range recs {
			kinds[str(obj(x)["signed"])]++
			at, err := time.Parse(time.RFC3339Nano, str(obj(x)["signed_at"]))
			if want := at.AddDate(0, 36, 0).Format("2006-01-02"); err != nil || str(obj(x)["keep_until"]) != want {
				t.Errorf("record kept until %q, want %q (signed %v): %v", obj(x)["keep_until"], want, obj(x)["signed_at"], obj(x))
			}
		}
		if len(recs) != done || kinds["digital"] == 0 || kinds["hand"] == 0 || kinds["digital"]+kinds["hand"] != done {
			t.Fatalf("registers of record %d (%v), want %d digital and hand", len(recs), kinds, done)
		}
		for _, x := range recs {
			if str(obj(x)["signed"]) == "digital" {
				dl := g.admin.do("GET", strings.TrimPrefix(str(obj(x)["download"]), "/api/v2"), nil)
				if dl.Status != 200 || !signing.VerifyPDF(dl.Body).AllValid {
					t.Errorf("register of record %v: %d, signature not valid", obj(x)["n"], dl.Status)
				}
				break
			}
		}
		if l := g.ok(g.admin.do("GET", "/bundles/"+bundleID+"/lock", nil), 200, "lock state"); l["intact"] != true {
			t.Errorf("lock not intact: %v", l)
		}
		bz := g.admin.do("GET", "/binder/export.zip?period_from="+gjPeriod+"&period_to="+gjPeriod+"&include=registers,returns,records", nil)
		if bz.Status != 200 {
			t.Fatalf("binder %d %s", bz.Status, bz.Body)
		}
		zr, err := zip.NewReader(bytes.NewReader(bz.Body), int64(len(bz.Body)))
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]bool{}
		var manifest [][]string
		for _, f := range zr.File {
			files[f.Name] = true
			if f.Name == "manifest.csv" {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				rc.Close()
				manifest, _ = csv.NewReader(bytes.NewReader(b)).ReadAll()
			}
		}
		for _, it := range arr(bundle["items"]) {
			x := obj(it)
			if str(x["status"]) == "done" && !files["Registers/"+str(x["pdf_path"])] {
				t.Errorf("binder is missing %s", x["pdf_path"])
			}
		}
		sections := map[string]int{}
		for _, r := range manifest[1:] {
			sections[r[0]]++
			if r[0] == "register" && !strings.Contains(r[7], "locked") {
				t.Errorf("register from an unlocked pack: %v", r)
			}
		}
		if sections["register"] == 0 || sections["return"] == 0 {
			t.Errorf("binder sections %v", sections)
		}
		if v := g.ok(g.admin.do("GET", "/audit/verify", nil), 200, "audit verify"); v["ok"] != true {
			t.Errorf("audit chain: %v", v)
		}
		acts := map[string]bool{}
		for _, ev := range arr(g.ok(g.admin.do("GET", "/audit?limit=500", nil), 200, "audit")["items"]) {
			acts[str(obj(ev)["action"])] = true
		}
		for _, a := range []string{"pack.lock"} {
			if !acts[a] {
				t.Errorf("audit has no %s", a)
			}
		}
		csvr := g.admin.do("GET", "/audit/export.csv", nil)
		if csvr.Status != 200 || !strings.HasPrefix(string(csvr.Body), "time,org_id") {
			t.Errorf("audit export %d", csvr.Status)
		}
	})
}
