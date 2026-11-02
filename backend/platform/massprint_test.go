package platform

// TestMassPrintEveryFormat is the mass print harness: every register format
// in the catalogue and every return the code can produce is run through the
// real workflow with synthetic data, and the printed output is checked for
// that data. It is slow (real renderer, headless Chromium) and is skipped
// unless RECORDS_MASS_PRINT_OUT names an output directory and the Chromium
// engine variables are set (RECORDS_PDF_ENGINE=chromium,
// RECORDS_CHROMIUM_PATH, RECORDS_CHROMIUM_SHA256). RECORDS_MASS_PRINT_ONLY
// (comma-separated format ids) narrows the register run.
//
// Workflow per format: upload the filled input template (POST
// /datasets/upload) and a client payroll file through the mapping step
// (POST /mapping/uploads, /convert), validate (POST /validations), resolve
// applicability (POST /applicability), render (POST /bundles, real
// statutory renderer) and read the PDF back with pdftotext. Returns: every
// return-calendar obligation is generated (POST /returns/{id}/generate) and
// every workbench form is opened, prefilled, completed, saved and generated.
//
// Output: <out>/format-print-results.csv, <out>/pdf/*.pdf (all), PNGs of
// the first page of each failure in <out>/fail-png, and run logs.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/returnsout"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

type mpResult struct {
	ID, Name, State, Act, Kind, Status, Reason, PDF string
	Regime                                          string
}

// mpRegPeriods are the months registers are resolved for.
func mpRegPeriods() []string {
	if mpCodeEra != "" {
		return []string{mpCodeEra}
	}
	return []string{"2025-10", "2026-09"}
}

// mpCodePeriod is the Labour Code month registers are printed for.
func mpCodePeriod() string {
	if mpCodeEra != "" {
		return mpCodeEra
	}
	return "2026-09"
}

var mpStateCity = map[string]string{"Karnataka": "Bengaluru", "Maharashtra": "Pune", "Tamil Nadu": "Chennai", "Delhi": "New Delhi", "Gujarat": "Ahmedabad",
	"Telangana": "Hyderabad", "West Bengal": "Kolkata", "Uttar Pradesh": "Noida", "Haryana": "Gurugram", "Kerala": "Kochi", "Rajasthan": "Jaipur",
	"Madhya Pradesh": "Indore", "Odisha": "Bhubaneswar", "Punjab": "Ludhiana", "Bihar": "Patna", "Andhra Pradesh": "Visakhapatnam"}

func TestMassPrintEveryFormat(t *testing.T) {
	out := os.Getenv("RECORDS_MASS_PRINT_OUT")
	if out == "" || os.Getenv("RECORDS_PDF_ENGINE") != "chromium" {
		t.Skip("set RECORDS_MASS_PRINT_OUT and the Chromium engine variables")
	}
	for _, d := range []string{"pdf", "fail-png", "returns"} {
		if err := os.MkdirAll(filepath.Join(out, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	logf, _ := os.Create(filepath.Join(out, "run.log"))
	defer logf.Close()
	logx := func(f string, a ...any) {
		s := fmt.Sprintf(time.Now().Format("15:04:05 ")+f+"\n", a...)
		logf.WriteString(s)
		logf.Sync()
	}

	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	formats, _ := filepath.Abs("../../formats/source")
	templates, _ := filepath.Abs("../../formats/returns_karma_v0.9")
	rend := statutory.New(statutory.Config{FormatsDir: formats})
	eng := compliance.MustNew()
	mpSetPeriod(strings.TrimSpace(os.Getenv("RECORDS_MASS_PRINT_PERIOD")))
	now := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	if mpCodeEra != "" {
		now = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	}
	clock := &testClock{t: now}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, lib, rend, eng)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetReturnGenerator(returnsout.New(eng, rend, returnsout.Config{TemplatesDir: templates}))
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock, dir: t.TempDir()}
	defer func() { hs.Close(); srv.Close() }()
	c := e.client().mustRegister("mass-print@example.com")
	// The harness downloads hundreds of return files; the trial's bundle
	// allowance (a paywall, not a print fault) would answer 402 after three.
	if err := srv.repo.UpdateSubscription(c.org, func(sub *Subscription) error { sub.BundleLimit = 1 << 30; return nil }); err != nil {
		t.Fatal(err)
	}

	// ---- establishments: one per state with all five types, plus central-government sites
	all := lib.All()
	sort.Slice(all, func(a, b int) bool { return all[a].ID < all[b].ID })
	states := map[string]bool{}
	for _, f := range all {
		if f.State != "Central" {
			states[f.State] = true
		}
	}
	var stateList []string
	for s := range states {
		stateList = append(stateList, s)
	}
	sort.Strings(stateList)
	var places []mpPlace
	for i, s := range stateList {
		city := mpStateCity[s]
		if city == "" {
			city = s + " City"
		}
		places = append(places, mpPlace{Name: s + " works", State: s, City: city, PIN: "560001", Code: fmt.Sprintf("S%02d", i)})
	}
	for i, s := range []string{"Delhi", "Maharashtra", "Karnataka"} {
		places = append(places, mpPlace{Name: s + " central-government site", State: s, City: mpStateCity[s], PIN: "110001", Gov: "central", Code: fmt.Sprintf("C%02d", i)})
	}
	locByID := map[string]mpPlace{}
	for i := range places {
		p := &places[i]
		row := mpLocationRow(*p)
		body := map[string]any{"name": p.Name, "state": p.State, "city": p.City, "address": row["address"], "pin": p.PIN,
			"establishment_types": strings.Split(row["establishment_types"], ";"), "principal_employer": row["principal_employer"],
			"contractor": row["contractor"], "nature_of_work": row["nature_of_work"], "headcount": 8, "manager_name": row["manager_name"],
			"registrations": map[string]string{"se": row["reg_se"], "factory_licence": row["reg_factory_licence"], "clra_licence": row["reg_clra_licence"],
				"pf_code": row["reg_pf_code"], "esi_code": row["reg_esi_code"], "pe_site_code": row["reg_pe_site_code"]}, "weekly_off": "6-day"}
		if p.Gov != "" {
			body["appropriate_government"] = p.Gov
		}
		r := c.do("POST", "/locations", body)
		if r.Status != 201 {
			t.Fatalf("location %s: %d %s", p.Name, r.Status, r.Body)
		}
		p.ID = r.json(t)["id"].(string)
		locByID[p.ID] = *p
	}
	logx("created %d establishments", len(places))

	// ---- upload the filled input template
	book, err := mpWorkbook(places)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(out, "synthetic-input.xlsx"), book, 0o644)
	up := c.upload("synthetic-input.xlsx", book)
	if up.Status != 201 {
		os.WriteFile(filepath.Join(out, "upload-error.json"), up.Body, 0o644)
		t.Fatalf("upload: %d %.2000s", up.Status, up.Body)
	}
	dsID := up.json(t)["id"].(string)
	os.WriteFile(filepath.Join(out, "upload.json"), up.Body, 0o644)
	logx("uploaded dataset %s (%d bytes)", dsID, len(book))

	// ---- mapping workflow with a client's own headings
	mapNote := mpMapping(t, c, places[0], logx)
	logx("mapping: %s", mapNote)

	// ---- validate
	v := c.do("POST", "/validations", map[string]any{"dataset_id": dsID})
	os.WriteFile(filepath.Join(out, "validation.json"), v.Body, 0o644)
	logx("validations: %d (%d bytes)", v.Status, len(v.Body))

	// ---- registers
	only := map[string]bool{}
	for _, id := range strings.Split(os.Getenv("RECORDS_MASS_PRINT_ONLY"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			only[id] = true
		}
	}
	var entries []workforce.FormatEntry
	for _, f := range all {
		if len(only) == 0 || only[f.ID] {
			entries = append(entries, f)
		}
	}
	results := mpRegisters(t, c, e, out, dsID, entries, places, locByID, logx)

	// ---- returns
	if len(only) == 0 {
		results = append(results, mpReturns(t, c, e, out, dsID, places, logx)...)
	}

	// ---- CSV
	f, err := os.Create(filepath.Join(out, "format-print-results.csv"))
	if err != nil {
		t.Fatal(err)
	}
	w := csv.NewWriter(f)
	w.Write([]string{"format_id", "name", "state", "act", "regime", "kind", "status", "reason", "pdf_path"})
	counts := map[string]int{}
	for _, r := range results {
		w.Write([]string{r.ID, r.Name, r.State, r.Act, r.Regime, r.Kind, r.Status, r.Reason, r.PDF})
		counts[r.Kind+"/"+r.Status]++
	}
	w.Flush()
	f.Close()
	logx("done: %v", counts)
	t.Logf("results: %v", counts)
}

func mpMapping(t *testing.T, c *client, p mpPlace, logx func(string, ...any)) string {
	up := c.mapUpload("client-payroll.csv", mpClientCSV(p, "2026-09"), nil)
	if up.Status != 201 {
		return fmt.Sprintf("FAILED upload %d %.300s", up.Status, up.Body)
	}
	m := up.json(t)
	mappings := map[string]string{}
	var notes []string
	for _, x := range m["columns"].([]any) {
		col := x.(map[string]any)
		h, _ := col["header"].(string)
		tgt, _ := col["target"].(string)
		if tgt == "" {
			if cands, ok := col["candidates"].([]any); ok && len(cands) > 0 {
				tgt = cands[0].(string)
				notes = append(notes, h+"→"+tgt+" (first candidate)")
			}
		}
		if tgt == "" && h == "Branch" {
			tgt = "location_name"
		}
		if tgt != "" {
			mappings[h] = tgt
		} else {
			notes = append(notes, h+" unmapped")
		}
	}
	id := m["id"].(string)
	conv := c.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{"mappings": mappings, "name": "Client payroll (mapped, synthetic)"})
	if conv.Status != 201 {
		return fmt.Sprintf("FAILED convert %d %.500s; mappings %v", conv.Status, conv.Body, mappings)
	}
	ds := conv.json(t)["dataset"].(map[string]any)
	return fmt.Sprintf("ok: %v employees, %v month rows; mappings %v; %s", ds["employee_count"], ds["month_record_count"], mappings, strings.Join(notes, "; "))
}

// ---------- registers ----------

type mpPick struct {
	FormatID, LocationID, Period string
}

func mpRegisters(t *testing.T, c *client, e *testEnv, out, dsID string, entries []workforce.FormatEntry, places []mpPlace,
	locByID map[string]mpPlace, logx func(string, ...any)) []mpResult {
	ids := make([]string, 0, len(entries))
	byID := map[string]workforce.FormatEntry{}
	for _, f := range entries {
		ids = append(ids, f.ID)
		byID[f.ID] = f
	}
	// applicability over every establishment for the pre-Code and the Code month
	type cand struct {
		loc, period, state, reason, contractor string
	}
	cands := map[string][]cand{}
	for _, per := range mpRegPeriods() {
		for start := 0; start < len(ids); start += 200 {
			end := min(start+200, len(ids))
			r := c.do("POST", "/applicability", map[string]any{"dataset_id": dsID, "period_from": per, "period_to": per, "format_ids": ids[start:end]})
			if r.Status != 200 {
				t.Fatalf("applicability %s: %d %.500s", per, r.Status, r.Body)
			}
			var doc struct {
				Items []workforce.Applicability `json:"items"`
			}
			json.Unmarshal(r.Body, &doc)
			for _, it := range doc.Items {
				cands[it.FormatID] = append(cands[it.FormatID], cand{it.LocationID, it.Period, it.State, it.Reason, it.Contractor})
			}
		}
	}
	results := map[string]*mpResult{}
	picks := map[[2]string][]string{} // (location, period) → format ids
	for _, f := range entries {
		res := &mpResult{ID: f.ID, Name: strings.TrimSpace(f.FormCode + " " + f.Title), State: f.State, Act: f.ActCode, Kind: "register", Regime: f.Regime}
		if f.Kind != "register" {
			res.Kind = "register (" + f.Kind + ")"
		}
		results[f.ID] = res
		var best *cand
		score := func(x cand) int {
			s := 0
			p := locByID[x.loc]
			if f.State == p.State {
				s += 4
			}
			if f.State == "Central" && p.Gov == "central" {
				s += 2
			}
			if (f.Regime == "labour_code") == (x.period == mpCodePeriod()) {
				s++
			}
			return s
		}
		reasons := map[string]bool{}
		for i, x := range cands[f.ID] {
			if x.state != "applicable" {
				if score(x) >= 2 {
					reasons[x.state+" at "+locByID[x.loc].Name+" "+x.period+": "+x.reason] = true
				}
				continue
			}
			if best == nil || score(x) > score(*best) {
				best = &cands[f.ID][i]
			}
		}
		if best == nil {
			var rs []string
			for r := range reasons {
				rs = append(rs, r)
			}
			sort.Strings(rs)
			if len(rs) == 0 {
				for _, x := range cands[f.ID] {
					reasons[x.state+": "+x.reason] = true
				}
				for r := range reasons {
					rs = append(rs, r)
				}
				sort.Strings(rs)
			}
			if len(rs) > 3 {
				rs = append(rs[:3], fmt.Sprintf("(+%d more)", len(rs)-3))
			}
			res.Status, res.Reason = "NOT_APPLICABLE", "the engine never selects it for any synthetic establishment: "+strings.Join(rs, " | ")
			res.Reason += "; " + mpDirectProbe(e, c.org, dsID, out, f, places)
			continue
		}
		k := [2]string{best.loc, best.period}
		if !containsStr(picks[k], f.ID) {
			picks[k] = append(picks[k], f.ID)
		}
	}
	logx("applicability: %d (location, period) groups", len(picks))

	// one bundle per (location, period), at most three in flight (the per-org limit)
	keys := make([][2]string, 0, len(picks))
	for k := range picks {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool { return keys[a][0]+keys[a][1] < keys[b][0]+keys[b][1] })
	var mu sync.Mutex
	done := map[string]bool{}
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, k := range keys {
		k := k
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			fids := picks[k]
			body := map[string]any{"dataset_id": dsID, "period_from": k[1], "period_to": k[1], "format_ids": fids, "location_ids": []string{k[0]}}
			var r resp
			for try := 0; try < 60; try++ {
				r = c.do("POST", "/bundles", body)
				if r.Status != http.StatusTooManyRequests {
					break
				}
				time.Sleep(2 * time.Second)
			}
			if r.Status != 202 {
				mu.Lock()
				for _, id := range fids {
					results[id].Status, results[id].Reason = "ERROR", fmt.Sprintf("bundle rejected %d: %.300s", r.Status, r.Body)
					done[id] = true
				}
				mu.Unlock()
				return
			}
			var created map[string]any
			json.Unmarshal(r.Body, &created)
			bid := created["id"].(string)
			b := mpWaitBundle(c, bid, 40*time.Minute)
			logx("bundle %s %s/%s: %v items, status %v", bid, locByID[k[0]].Name, k[1], len(fids), b["status"])
			var notRendered []workforce.Applicability
			if nr, ok := b["not_rendered"]; ok {
				raw, _ := json.Marshal(nr)
				json.Unmarshal(raw, &notRendered)
			}
			items, _ := b["items"].([]any)
			for _, x := range items {
				raw, _ := json.Marshal(x)
				var it BundleItem
				json.Unmarshal(raw, &it)
				f := byID[it.FormatID]
				st, reason, pdf := mpClassifyItem(e, out, bid, it, f, locByID[k[0]])
				mu.Lock()
				res := results[it.FormatID]
				// a format printed per contractor has two items; keep the better one
				if res.Status == "" || mpRank(st) > mpRank(res.Status) {
					res.Status, res.Reason, res.PDF = st, reason, pdf
				}
				done[it.FormatID] = true
				mu.Unlock()
			}
			mu.Lock()
			for _, ap := range notRendered {
				if !done[ap.FormatID] && containsStr(fids, ap.FormatID) {
					results[ap.FormatID].Status, results[ap.FormatID].Reason = "REFUSED", "not rendered: "+ap.State+": "+ap.Reason
					done[ap.FormatID] = true
				}
			}
			for _, id := range fids {
				if !done[id] {
					results[id].Status, results[id].Reason = "ERROR", "bundle "+bid+" returned no item for this format"
				}
			}
			mu.Unlock()
		}()
	}
	wg.Wait()

	// formats without a column layout cannot print a data register whatever happened
	var outList []mpResult
	for _, f := range entries {
		r := results[f.ID]
		if tag := mpTemplateGap(f); tag != "" {
			r.Reason = strings.TrimSpace(tag + "; render: " + r.Status + " " + r.Reason)
			r.Status = "NO_TEMPLATE"
		}
		if r.Status != "PRINTS_WITH_ROWS" && r.PDF != "" {
			mpPNG(r.PDF, filepath.Join(out, "fail-png", sanitizeName(r.ID)))
		}
		outList = append(outList, *r)
	}
	return outList
}

// mpDirectProbe renders a format the engine never selects straight through
// the real renderer with one establishment's data, to tell a template that
// would print from one that would not.
func mpDirectProbe(e *testEnv, orgID, dsID, out string, f workforce.FormatEntry, places []mpPlace) string {
	var p mpPlace
	for _, x := range places {
		if (f.State == x.State && x.Gov == "") || (f.State == "Central" && x.Gov == "central" && p.ID == "") {
			p = x
		}
	}
	if p.ID == "" {
		return "direct render: no establishment in that state"
	}
	period := "2025-10"
	if f.Regime == "labour_code" || mpCodeEra != "" {
		period = mpCodePeriod()
	}
	ds, err := e.srv.repo.Dataset(orgID, dsID)
	if err != nil {
		return "direct render: " + err.Error()
	}
	loc, _ := e.srv.repo.Location(orgID, p.ID)
	org, _ := e.srv.repo.Org(orgID)
	var emps []workforce.Employee
	var months, hist []workforce.MonthRecord
	for _, m := range ds.Months {
		if m.LocationID != p.ID {
			continue
		}
		if m.Period == period {
			months = append(months, m)
		} else {
			hist = append(hist, m)
		}
	}
	for _, x := range ds.Employees {
		if x.LocationID == p.ID {
			emps = append(emps, x)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r, err := safeRender(ctx, e.srv.rend, workforce.RenderRequest{Entry: f, Org: org, Location: loc, Period: period, Employees: emps, Months: months,
		History: hist, Watermark: true, Status: "Mass print probe", PreparedAt: e.srv.now()})
	if err != nil {
		return "direct render failed: " + err.Error()
	}
	path := filepath.Join(out, "pdf", "probe--"+sanitizeName(f.ID)+".pdf")
	os.WriteFile(path, r.PDF, 0o644)
	txt, _ := exec.Command("pdftotext", "-layout", path, "-").Output()
	n := 0
	for _, pe := range mpPeople(p) {
		if strings.Contains(string(txt), pe.First) {
			n++
		}
	}
	if n > 0 {
		return fmt.Sprintf("direct render at %s %s would print %d of 8 people (%s)", p.Name, period, n, path)
	}
	return fmt.Sprintf("direct render at %s %s prints no person (%s)", p.Name, period, path)
}

func mpRank(s string) int {
	return map[string]int{"ERROR": 1, "CRASH": 1, "REFUSED": 2, "PRINTS_BLANK": 3, "PRINTS_WITH_ROWS": 4}[s]
}

func containsStr(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func mpWaitBundle(c *client, id string, limit time.Duration) map[string]any {
	deadline := time.Now().Add(limit)
	var m map[string]any
	for time.Now().Before(deadline) {
		r := c.do("GET", "/bundles/"+id, nil)
		m = nil
		json.Unmarshal(r.Body, &m)
		switch m["status"] {
		case "done", "partial", "failed":
			return m
		}
		time.Sleep(500 * time.Millisecond)
	}
	if m == nil {
		m = map[string]any{}
	}
	m["status"] = "timeout"
	return m
}

// mpTemplateGap says why a format has no usable layout ("" when it has one).
func mpTemplateGap(f workforce.FormatEntry) string {
	if len(f.Columns) == 0 {
		return "no column layout in the catalogue"
	}
	bound := 0
	for _, col := range f.Columns {
		if col.Binding != "" && col.Binding != "blank_by_design" {
			bound++
		}
	}
	if bound == 0 {
		return fmt.Sprintf("all %d columns unbound or blank_by_design", len(f.Columns))
	}
	return ""
}

// mpEmployeeLevel reports whether a format prints rows from people's data.
func mpEmployeeLevel(f workforce.FormatEntry) bool {
	for _, col := range f.Columns {
		b := col.Binding
		if b == "" || b == "blank_by_design" || strings.HasPrefix(b, "loc.") || strings.HasPrefix(b, "sign.") || b == "calc.serial" {
			continue
		}
		return true
	}
	return false
}

var mpSpace = regexp.MustCompile(`\s+`)

func mpClassifyItem(e *testEnv, out, bid string, it BundleItem, f workforce.FormatEntry, p mpPlace) (status, reason, pdfPath string) {
	if it.Status != "done" {
		msg := it.Error
		if len(it.Blockers) > 0 {
			var bs []string
			for _, b := range it.Blockers {
				bs = append(bs, b.Code+" "+b.Field+": "+b.Message)
			}
			msg = strings.Join(bs, "; ") + " | " + msg
		}
		if strings.Contains(msg, "panic") {
			return "CRASH", it.Status + ": " + msg, ""
		}
		if len(it.Blockers) > 0 || it.Status == "blocked" || strings.Contains(strings.ToLower(msg), "block") || strings.Contains(msg, "no wage rows") ||
			strings.Contains(msg, "not ") {
			return "REFUSED", it.Status + ": " + msg, ""
		}
		return "ERROR", it.Status + ": " + msg, ""
	}
	pdf, err := e.srv.arts.Get(itemArtifact(bid, it.N, "pdf"))
	if err != nil {
		return "ERROR", "done but no PDF artifact: " + err.Error(), ""
	}
	name := sanitizeName(f.ID)
	if it.Contractor != "" {
		name += "--contractor"
	}
	pdfPath = filepath.Join(out, "pdf", name+".pdf")
	os.WriteFile(pdfPath, pdf, 0o644)
	txt, err := exec.Command("pdftotext", "-layout", pdfPath, "-").Output()
	if err != nil {
		return "ERROR", "pdftotext failed: " + err.Error(), pdfPath
	}
	text := mpSpace.ReplaceAllString(string(txt), " ")
	var hits []string
	for _, pe := range mpPeople(p) {
		if strings.Contains(text, pe.First) || strings.Contains(text, pe.Code) {
			hits = append(hits, pe.First)
		}
	}
	extra := fmt.Sprintf("pages=%d missing_cells=%d", it.Pages, it.MissingCount)
	if len(hits) > 0 {
		return "PRINTS_WITH_ROWS", fmt.Sprintf("%d of 8 people found (%s); %s", len(hits), strings.Join(hits, ","), extra), pdfPath
	}
	if !mpEmployeeLevel(f) && (strings.Contains(text, p.City) || strings.Contains(text, "Synthetic Principal") || strings.Contains(text, "Kavita Rao")) {
		return "PRINTS_WITH_ROWS", "establishment-level register: establishment details printed; " + extra, pdfPath
	}
	// Category-wise aggregate registers (ER Form D) print counts per
	// skill category, never names: a category row that carries the
	// synthetic workers' work description is a printed row.
	for _, col := range f.Columns {
		if !strings.HasPrefix(col.Binding, "calc.count_") {
			continue
		}
		for _, pe := range mpPeople(p) {
			if pe.Designation != "" && strings.Contains(text, pe.Designation+" work") {
				return "PRINTS_WITH_ROWS", "category-wise aggregate register: category rows with counts printed; " + extra, pdfPath
			}
		}
		break
	}
	why := "no synthetic person found in the PDF text"
	if strings.Contains(text, "No entries") || strings.Contains(text, "Nil") || strings.Contains(text, "nobody") {
		why += " (prints a nil/empty note)"
	}
	return "PRINTS_BLANK", why + "; " + extra, pdfPath
}

func mpPNG(pdf, base string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	exec.CommandContext(ctx, "pdftoppm", "-png", "-r", "60", "-f", "1", "-l", "1", pdf, base).Run()
}

// ---------- returns ----------

func mpReturns(t *testing.T, c *client, e *testEnv, out, dsID string, places []mpPlace, logx func(string, ...any)) []mpResult {
	var res []mpResult
	markers := func(data []byte) []string {
		var hits []string
		s := string(data)
		for _, w := range []string{"Ramesh", "Sunita", "Lakshmi", "Bholaram", "Arjun", "Imran", "Pooja", "Gurpreet", "RAMESH", "SUNITA", "101201"} {
			if strings.Contains(s, w) {
				hits = append(hits, w)
			}
		}
		return hits
	}
	// 1) the return calendar and its generators
	win := "from=2025-10&to=2026-09"
	if mpCodeEra != "" {
		win = "from=2025-12&to=" + mpCodeEra
	}
	r := c.do("GET", "/returns?"+win, nil)
	if r.Status != 200 {
		t.Fatalf("returns: %d %.300s", r.Status, r.Body)
	}
	var cal struct {
		Items       []map[string]any `json:"items"`
		Unsupported []map[string]any `json:"unsupported"`
	}
	json.Unmarshal(r.Body, &cal)
	os.WriteFile(filepath.Join(out, "returns", "calendar.json"), r.Body, 0o644)
	seen := map[string]bool{}
	if mpCodeEra != "" {
		// the current (latest) period of each obligation
		sort.SliceStable(cal.Items, func(a, b int) bool { return fmt.Sprint(cal.Items[a]["period"]) > fmt.Sprint(cal.Items[b]["period"]) })
	}
	for _, it := range cal.Items {
		obl, _ := it["obligation"].(string)
		state, _ := it["state"].(string)
		per, _ := it["period"].(string)
		key := obl + "|" + state
		if seen[key] {
			continue
		}
		seen[key] = true
		id := it["id"].(string)
		row := mpResult{ID: "return:" + key + "|" + per, Name: obl, State: state, Act: fmt.Sprint(it["act_code"]), Kind: "return"}
		g := c.do("POST", "/returns/"+id+"/generate", map[string]any{"dataset_id": dsID})
		switch {
		case g.Status == 422 && strings.Contains(string(g.Body), "format_not_supported"):
			row.Status, row.Reason = "NO_TEMPLATE", "no generator for this obligation (format_not_supported)"
		case g.Status != 200:
			row.Status, row.Reason = "REFUSED", fmt.Sprintf("generate %d: %.300s", g.Status, g.Body)
			if g.Status >= 500 {
				row.Status = "ERROR"
			}
		default:
			var gen map[string]any
			json.Unmarshal(g.Body, &gen)
			files, _ := gen["files"].([]any)
			var hits []string
			var names []string
			for _, fx := range files {
				fm := fx.(map[string]any)
				nm, _ := fm["name"].(string)
				names = append(names, nm)
				u, _ := fm["download_url"].(string)
				if u == "" {
					continue
				}
				d := c.do("GET", strings.TrimPrefix(u, "/api/v2"), nil)
				p := filepath.Join(out, "returns", sanitizeName(key)+"--"+nm)
				os.WriteFile(p, d.Body, 0o644)
				if row.PDF == "" {
					row.PDF = p
				}
				hits = append(hits, mpFileMarkers(p, d.Body, markers)...)
			}
			if len(hits) > 0 {
				row.Status, row.Reason = "PRINTS_WITH_ROWS", fmt.Sprintf("files %v; data found: %v", names, uniq(hits))
			} else {
				row.Status, row.Reason = "PRINTS_BLANK", fmt.Sprintf("files %v; no synthetic person found", names)
				if len(files) == 0 {
					fd, _ := json.Marshal(gen["findings"])
					row.Reason = fmt.Sprintf("generator status %v, no files; findings %.400s", gen["status"], fd)
				}
			}
		}
		res = append(res, row)
	}
	// The calendar's unsupported list is research gaps per (state, obligation),
	// not formats: it goes to its own file and is not counted as a format.
	var gaps bytes.Buffer
	gw := csv.NewWriter(&gaps)
	gw.Write([]string{"state", "obligation", "reason"})
	gapSeen := map[string]bool{}
	for _, u := range cal.Unsupported {
		obl, _ := u["obligation"].(string)
		state, _ := u["state"].(string)
		if gapSeen[obl+"|"+state] {
			continue
		}
		gapSeen[obl+"|"+state] = true
		gw.Write([]string{state, obl, fmt.Sprint(u["reason"])})
	}
	gw.Flush()
	os.WriteFile(filepath.Join(out, "returns-calendar-gaps.csv"), gaps.Bytes(), 0o644)
	logx("returns calendar: %d research gaps written to returns-calendar-gaps.csv", len(gapSeen))
	logx("returns calendar: %d generated rows", len(res))

	// 2) the workbench forms
	fr := c.do("GET", "/workbench/forms", nil)
	var forms struct {
		Forms []map[string]any `json:"items"`
	}
	json.Unmarshal(fr.Body, &forms)
	os.WriteFile(filepath.Join(out, "returns", "workbench-forms.json"), fr.Body, 0o644)
	periods := []string{"2026-09", "2026-06", "2026", "2026-03", "2025-26", "2025-06", "2025", "2024-12", "2024", "2024-25", "2025-12"}
	if mpCodeEra != "" {
		periods = []string{mpCodeEra, "2026-09", "2026-06", "2026", "2026-03", "2025-26", "2025", "2025-12"}
	}
	for _, f := range forms.Forms {
		fid, _ := f["id"].(string)
		row := mpResult{ID: "workbench:" + fid, Name: fmt.Sprint(f["form"], " ", f["title"]), State: strings.SplitN(fid, "-", 2)[0], Kind: "return"}
		if sup, _ := f["supported"].(bool); !sup {
			row.Status, row.Reason = "NO_TEMPLATE", fmt.Sprint("workbench marks it unsupported: ", f["unsupported_reason"])
			res = append(res, row)
			continue
		}
		var draft map[string]any
		var lastErr string
	open:
		for _, p := range mpWorkbenchPlaces(fid, places) {
			for _, per := range periods {
				d := c.do("POST", "/workbench/drafts", map[string]any{"form_id": fid, "location_id": p.ID, "period": per})
				if d.Status == 201 {
					json.Unmarshal(d.Body, &draft)
					row.Reason = "at " + p.Name + " for " + per
					break open
				}
				lastErr = fmt.Sprintf("%d %.200s", d.Status, d.Body)
			}
		}
		if draft == nil {
			row.Status, row.Reason = "REFUSED", "no draft could be opened: "+lastErr
			res = append(res, row)
			continue
		}
		id := draft["id"].(string)
		vals := map[string]string{}
		for k, x := range draft["values"].(map[string]any) {
			vals[k] = fmt.Sprint(x)
		}
		prefilled := 0
		for _, x := range vals {
			if x != "" {
				prefilled++
			}
		}
		fieldType := map[string]string{}
		if fs, ok := f["fields"].([]any); ok {
			for _, fx := range fs {
				fm := fx.(map[string]any)
				fieldType[fmt.Sprint(fm["id"])] = fmt.Sprint(fm["type"])
				if fm["cell"] != nil {
					fieldType[fmt.Sprint(fm["cell"])] = fmt.Sprint(fm["type"])
				}
			}
		}
		fill := func(v map[string]any) {
			for _, key := range []string{"missing", "errors"} {
				list, _ := v[key].([]any)
				for _, x := range list {
					is := x.(map[string]any)
					field := fmt.Sprint(is["field"])
					if is["table"] != nil && fmt.Sprint(is["table"]) != "" {
						continue
					}
					vals[field] = mpWorkbenchValue(fieldType[field], fmt.Sprint(is["message"]), fmt.Sprint(is["guidance"]))
				}
			}
		}
		val, _ := draft["validation"].(map[string]any)
		base := 0.0
		var sv map[string]any
		for round := 0; round < 3; round++ {
			fill(val)
			s := c.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": vals, "base_version": base, "note": "mass print harness"})
			if s.Status != 200 {
				lastErr = fmt.Sprintf("save %d %.300s", s.Status, s.Body)
				break
			}
			json.Unmarshal(s.Body, &sv)
			base, _ = sv["version"].(float64)
			val, _ = sv["validation"].(map[string]any)
			if val["complete"] == true {
				break
			}
		}
		g := c.do("POST", "/workbench/drafts/"+id+"/generate", nil)
		if g.Status != 200 {
			vj, _ := json.Marshal(val)
			row.Status, row.Reason = "REFUSED", fmt.Sprintf("%s; generate %d %.200s; validation %.300s %s", row.Reason, g.Status, g.Body, vj, lastErr)
			res = append(res, row)
			continue
		}
		var gm map[string]any
		json.Unmarshal(g.Body, &gm)
		gen, _ := gm["generated"].(map[string]any)
		u, _ := gen["download_url"].(string)
		d := c.do("GET", strings.TrimPrefix(u, "/api/v2"), nil)
		p := filepath.Join(out, "returns", "workbench-"+sanitizeName(fid)+".xlsx")
		os.WriteFile(p, d.Body, 0o644)
		row.PDF = p
		hits := mpFileMarkers(p, d.Body, markers)
		if len(hits) > 0 || prefilled > 0 {
			row.Status = "PRINTS_WITH_ROWS"
			row.Reason += fmt.Sprintf("; %d cells prefilled from the data; people found: %v", prefilled, uniq(hits))
		} else {
			row.Status = "PRINTS_BLANK"
			row.Reason += "; nothing prefilled from the data (all values typed by the harness)"
		}
		res = append(res, row)
	}
	logx("workbench: %d forms", len(forms.Forms))

	// 3) reference rows with no generator or workbench form
	res = append(res, mpReturnReference(res)...)
	return res
}

func uniq(xs []string) []string {
	m := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !m[x] {
			m[x] = true
			out = append(out, x)
		}
	}
	return out
}

func mpWorkbenchPlaces(fid string, places []mpPlace) []mpPlace {
	pref := map[string]string{"MH": "Maharashtra", "TN": "Tamil Nadu", "KA": "Karnataka"}[strings.SplitN(fid, "-", 2)[0]]
	var first, rest []mpPlace
	for _, p := range places {
		switch {
		case pref != "" && p.State == pref && p.Gov == "":
			first = append(first, p)
		case pref == "" && p.Gov == "central":
			first = append(first, p)
		default:
			if p.State == "Karnataka" || p.State == "Maharashtra" || p.State == "Tamil Nadu" {
				rest = append(rest, p)
			}
		}
	}
	return append(first, rest...)
}

func mpWorkbenchValue(typ, msg, guidance string) string {
	m := strings.ToLower(typ + " " + msg + " " + guidance)
	switch {
	case strings.Contains(m, "yes, no"), strings.Contains(m, "yesno"):
		return "Yes"
	case strings.Contains(m, "year as yyyy"), typ == "year":
		return "2026"
	case strings.Contains(m, "date"), typ == "date":
		return "15-10-2026"
	case strings.Contains(m, "number"), strings.Contains(m, "amount"), typ == "number", typ == "integer", typ == "money":
		return "0"
	case strings.Contains(m, "email"):
		return "hr@example.com"
	}
	return "Synthetic entry"
}

func mpFileMarkers(path string, data []byte, markers func([]byte) []string) []string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		txt, _ := exec.Command("pdftotext", "-layout", path, "-").Output()
		return markers(txt)
	case ".xlsx":
		book, err := readXLSX(data)
		if err != nil {
			return nil
		}
		var b bytes.Buffer
		for _, n := range book.Order {
			for _, row := range book.Sheets[n] {
				for _, cell := range row {
					b.WriteString(cell.V + " ")
				}
				b.WriteString("\n")
			}
		}
		return markers(b.Bytes())
	}
	return markers(data)
}

// mpReturnReference lists the reference catalogue's returns (RETURNS_MASTER
// and the central-act sheet) that no generator or workbench form covers.
func mpReturnReference(done []mpResult) []mpResult {
	raw, err := os.ReadFile("../returnsout/returns_reference.v1.json")
	if err != nil {
		return nil
	}
	var doc struct {
		Master  []map[string]any `json:"returns_master"`
		Central []map[string]any `json:"central_act_returns"`
	}
	json.Unmarshal(raw, &doc)
	var out []mpResult
	wb := map[string]mpResult{}
	for _, r := range done {
		if strings.HasPrefix(r.ID, "workbench:") {
			wb[strings.TrimPrefix(r.ID, "workbench:")] = r
		}
	}
	for _, m := range doc.Master {
		if forms, ok := m["workbench_forms"].([]any); ok && len(forms) > 0 {
			best := mpResult{Status: "NO_TEMPLATE"}
			var names []string
			for _, fx := range forms {
				names = append(names, fmt.Sprint(fx))
				if r, ok := wb[fmt.Sprint(fx)]; ok && (best.PDF == "" || r.Status == "PRINTS_WITH_ROWS") {
					best = r
				}
			}
			out = append(out, mpResult{ID: "reference:" + fmt.Sprint(m["return_key"]), Name: fmt.Sprint(m["form_id"], " ", m["return_name"]),
				State: fmt.Sprint(m["state_scope"]), Act: fmt.Sprint(m["applicable_act"]), Kind: "return", Status: best.Status, PDF: best.PDF,
				Reason: "RETURNS_MASTER row produced by workbench form " + strings.Join(names, ",") + ": " + best.Reason})
			continue
		}
		out = append(out, mpResult{ID: "reference:" + fmt.Sprint(m["return_key"]), Name: fmt.Sprint(m["form_id"], " ", m["return_name"]),
			State: fmt.Sprint(m["state_scope"]), Act: fmt.Sprint(m["applicable_act"]), Kind: "return", Status: "NO_TEMPLATE",
			Reason: "RETURNS_MASTER reference row only: no generator, template or workbench form produces this return"})
	}
	for _, m := range doc.Central {
		out = append(out, mpResult{ID: "reference-central:" + fmt.Sprint(m["Act / Statute"], "|", m["Form Number"]), Name: fmt.Sprint(m["Form Number"], " ", m["Return Name"]),
			State: "Central", Act: fmt.Sprint(m["Act / Statute"]), Kind: "return", Status: "NO_TEMPLATE",
			Reason: "central-act reference row only: no generator, template or workbench form produces this return"})
	}
	return out
}
