// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Harness over every return of the universe. A return with a format (a
// prescribed or researched form definition, an owner template, or a return
// file generator) is dry-run on the demo data and on the synthetic look-alike
// pack: every bound field fills or says why not, totals reconcile with the
// source records, the printed layout carries the definition, and every output
// reads back. Returns without a format are listed as "format not obtained".
// RECORDS_RETURNS_MATRIX=<dir> writes the matrix (JSON and Markdown).

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/returnsout"
	"interim-registers/workforce"
)

type rhtRow struct {
	ID         string            `json:"id"`
	State      string            `json:"state"`
	Act        string            `json:"act"`
	Name       string            `json:"name"`
	Form       string            `json:"form"`
	FormStatus string            `json:"form_status"`
	Data       string            `json:"data"`
	Result     string            `json:"result"` // pass | fail | format_not_obtained | no_location_in_state
	Location   string            `json:"location,omitempty"`
	Period     string            `json:"period,omitempty"`
	Filled     int               `json:"filled"`
	Unbound    int               `json:"unbound"` // fields entered by hand: no canonical field or calculation feeds them
	Unfilled   map[string]string `json:"unfilled,omitempty"`
	Missing    []RFMissing       `json:"missing_fields,omitempty"`
	Detail     string            `json:"detail,omitempty"`
}

// rhtWithDefs makes the given definitions the server's (test only).
func rhtWithDefs(t *testing.T, defs []ReturnFormDef) {
	t.Helper()
	rdDefsCache.once.Do(func() {})
	old, oldErr := rdDefsCache.defs, rdDefsCache.errors
	rdDefsCache.defs, rdDefsCache.errors = defs, nil
	rdCache.mu.Lock()
	rdCache.list, rdCache.byID = nil, nil
	rdCache.mu.Unlock()
	t.Cleanup(func() {
		rdDefsCache.defs, rdDefsCache.errors = old, oldErr
		rdCache.mu.Lock()
		rdCache.list, rdCache.byID = nil, nil
		rdCache.mu.Unlock()
	})
}

func rhtFixtures(t *testing.T) []ReturnFormDef {
	t.Helper()
	defs, errs := rdLoadDefs(os.DirFS("testdata"), "returnforms")
	if len(errs) > 0 {
		t.Fatalf("fixtures: %v", errs)
	}
	shipped, serr := rdLoadDefs(rdDefsFS, "returnforms")
	if len(serr) > 0 {
		t.Fatalf("shipped definitions: %v", serr)
	}
	return append(shipped, defs...)
}

// rhtPeriod picks the latest month with records at the location that is a
// valid period end for the form.
func rhtPeriod(f wbForm, months map[string]bool) string {
	var ms []string
	for m := range months {
		ms = append(ms, m)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ms)))
	for _, m := range ms {
		if checkWBPeriod(f, m) == "" {
			return m
		}
	}
	if len(ms) > 0 {
		t, _ := time.Parse("2006-01", ms[0])
		for i := 0; i < 12; i++ {
			p := t.AddDate(0, i, 0).Format("2006-01")
			if checkWBPeriod(f, p) == "" {
				return p
			}
		}
	}
	return ""
}

// rhtSum adds a record binding independently of the workbench.
func rhtSum(recs []workforce.MonthRecord, b string) (*big.Rat, bool) {
	kind, key, _ := strings.Cut(b, ".")
	total := new(big.Rat)
	for _, m := range recs {
		var v string
		switch kind {
		case "earn":
			v = m.Earnings[key]
		case "deduct":
			v = m.Deductions[key]
		case "month":
			v = wbJSONField(m, key)
		default:
			return nil, false
		}
		r, ok := new(big.Rat).SetString(strings.TrimSpace(v))
		if !ok {
			return nil, false
		}
		total.Add(total, r)
	}
	return total, true
}

func rhtEq(a string, b *big.Rat) bool {
	r, ok := new(big.Rat).SetString(a)
	return ok && r.Cmp(b) == 0
}

// rhtReconcile checks bound numeric fields and table columns against the
// records.
func rhtReconcile(f wbForm, data *wbData, pre map[string]wbPrefill, rows map[string][][]string) string {
	for _, x := range f.Fields {
		b := f.Bindings[x.ID]
		p, ok := pre[x.ID]
		if !ok || b == "" || !wbRecordLevel(b) || !library.NumericBinding(b) {
			continue
		}
		if want, ok := rhtSum(data.records, b); ok && !rhtEq(p.Value, want) {
			return fmt.Sprintf("field %s = %s, records give %s", x.ID, p.Value, want.FloatString(2))
		}
	}
	for _, t := range f.Tables {
		rs := rows[t.ID]
		if len(rs) != len(data.records) {
			continue // capacity reached: the column total covers part of the records
		}
		for j, c := range t.Columns {
			b := f.Bindings[t.ID+"."+c.Letter]
			if b == "" || !wbRecordLevel(b) || !library.NumericBinding(b) {
				continue
			}
			got := new(big.Rat)
			for _, r := range rs {
				if v, ok := new(big.Rat).SetString(r[j]); ok {
					got.Add(got, v)
				}
			}
			if want, ok := rhtSum(data.records, b); ok && got.Cmp(want) != 0 {
				return fmt.Sprintf("column %s.%s totals %s, records give %s", t.ID, c.Letter, got.FloatString(2), want.FloatString(2))
			}
		}
	}
	return ""
}

func rhtLocation(locs []workforce.Location, have map[string]map[string]bool, state string) (workforce.Location, bool) {
	for _, l := range locs {
		if (state == "" || l.State == state) && len(have[l.ID]) > 0 {
			return l, true
		}
	}
	return workforce.Location{}, false
}

// rhtDryRun runs one return with a form.
func rhtDryRun(srv *Server, orgID string, r RDReturn, l workforce.Location, months map[string]bool, row *rhtRow) {
	fid := r.ID
	if r.Template != "" {
		fid = r.Template
	}
	f, ok := srv.wbFormFor(orgID, fid)
	if !ok {
		row.Result, row.Detail = "fail", "no workbench form"
		return
	}
	period := rhtPeriod(f, months)
	row.Location, row.Period = l.Name, period
	data, err := srv.wbLoadData(orgID, f, l.ID, period)
	if err != nil {
		row.Result, row.Detail = "fail", err.Error()
		return
	}
	pre, why, rows := wbComputePrefill(f, data)
	fb, _ := wbBindings(f.ID)
	row.Unfilled = map[string]string{}
	for _, x := range f.Fields {
		_, own := fb[x.ID]
		if !own && f.Bindings[x.ID] == "" && f.Calcs[x.ID] == "" {
			row.Unbound++
			continue
		}
		if _, ok := pre[x.ID]; ok {
			row.Filled++
			continue
		}
		if why[x.ID] == "" {
			row.Result, row.Detail = "fail", "bound field "+x.ID+" neither filled nor explained"
			return
		}
		row.Unfilled[x.ID] = why[x.ID]
	}
	if msg := rhtReconcile(f, data, pre, rows); msg != "" {
		row.Result, row.Detail = "fail", "reconcile: "+msg
		return
	}
	values := map[string]string{}
	for k, p := range pre {
		values[k] = p.Value
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := srv.rfProduce(ctx, r, f, data, period, values, rows)
	if err != nil {
		row.Result, row.Detail = "fail", err.Error()
		return
	}
	var fails []string
	for _, c := range out.Checks {
		if !c.Pass {
			fails = append(fails, c.Check+": "+c.Detail)
		}
	}
	if len(fails) > 0 {
		row.Result, row.Detail = "fail", strings.Join(fails, "; ")
		return
	}
	row.Result = "pass"
	for _, c := range out.Checks {
		row.Detail += c.Check + " ok (" + c.Detail + "); "
	}
}

// rhtGenerate runs a return file generator.
func rhtGenerate(srv *Server, orgID string, r RDReturn, l workforce.Location, months map[string]bool, row *rhtRow) {
	if srv.retgen == nil {
		row.Result, row.Detail = "fail", "no generator configured"
		return
	}
	var ms []string
	for m := range months {
		ms = append(ms, m)
	}
	sort.Strings(ms)
	period := ms[len(ms)-1]
	row.Location, row.Period = l.Name, period
	dss, _ := srv.repo.ListDatasets(orgID)
	org, _ := srv.repo.Org(orgID)
	ds := defaultReturnDataset(dss, l.ID, period)
	req := workforce.ReturnOutputRequest{Return: workforce.ReturnDue{ID: compliance.ReturnID(r.Generator, l.ID, period), LocationID: l.ID, Period: period},
		RuleKey: r.Generator, Org: org, Location: l, Dataset: filterDataset(ds, []workforce.Location{l}, nil), PreparedAt: time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)}
	res, err := safeGenerate(context.Background(), srv.retgen, req)
	if err != nil {
		row.Result, row.Detail = "fail", err.Error()
		return
	}
	blocking := 0
	for _, f := range res.Findings {
		if f.Blocking {
			blocking++
		}
	}
	if len(res.Files) == 0 && blocking == 0 {
		row.Result, row.Detail = "fail", "no file and no blocking finding"
		return
	}
	for _, f := range res.Files {
		if strings.HasSuffix(f.Name, ".txt") && r.Generator == "pf_ecr" {
			for _, line := range strings.Split(strings.TrimSpace(string(f.Data)), "\n") {
				if n := len(strings.Split(strings.TrimRight(line, "\r"), "#~#")); n != 11 {
					row.Result, row.Detail = "fail", fmt.Sprintf("ECR line with %d fields", n)
					return
				}
			}
		}
	}
	row.Result = "pass"
	row.Filled = len(res.Lines)
	row.Detail = fmt.Sprintf("%d files, %d member lines, %d blocking findings", len(res.Files), len(res.Lines), blocking)
}

// rhtMatrix runs every return of the universe for an organisation.
func rhtMatrix(t *testing.T, srv *Server, orgID, dataLabel string) []rhtRow {
	t.Helper()
	locs, err := srv.repo.ListLocations(orgID)
	if err != nil {
		t.Fatal(err)
	}
	dss, _ := srv.repo.ListDatasets(orgID)
	have := map[string]map[string]bool{}
	for _, d := range dss {
		for _, m := range d.Months {
			if have[m.LocationID] == nil {
				have[m.LocationID] = map[string]bool{}
			}
			have[m.LocationID][m.Period] = true
		}
	}
	list, _ := srv.rdUniverseFor(orgID)
	locs = rhtRehome(t, srv, orgID, list, locs, have)
	var out []rhtRow
	for _, r := range list {
		row := rhtRow{ID: r.ID, State: r.State, Act: r.ActCode, Name: r.Name, Form: r.Form, FormStatus: rdFormStatus(r), Data: dataLabel, Missing: r.MissingFacts}
		hasFormat := r.Generator != "" || r.Template != "" || len(r.Bindings)+len(r.Calcs) > 0 || r.FormStatus != ""
		if !hasFormat {
			row.Result = "format_not_obtained"
			out = append(out, row)
			continue
		}
		l, ok := rhtLocation(locs, have, r.State)
		if !ok {
			row.Result = "no_location_in_state"
			out = append(out, row)
			continue
		}
		if r.Generator != "" {
			rhtGenerate(srv, orgID, r, l, have[l.ID], &row)
		} else {
			rhtDryRun(srv, orgID, r, l, have[l.ID], &row)
		}
		out = append(out, row)
	}
	return out
}

func rhtCounts(rows []rhtRow) map[string]int {
	c := map[string]int{}
	for _, r := range rows {
		c[r.Result]++
	}
	return c
}

func rhtWrite(t *testing.T, name string, rows []rhtRow) {
	dir := os.Getenv("RECORDS_RETURNS_MATRIX")
	if dir == "" {
		return
	}
	b, _ := json.MarshalIndent(map[string]any{"counts": rhtCounts(rows), "rows": rows}, "", " ")
	if err := os.WriteFile(filepath.Join(dir, name+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# Returns matrix — %s\n\nCounts: %v\n\n| State | Act | Return | Form | Format status | Result | Filled | Explained blanks | Hand-entered | Detail |\n|---|---|---|---|---|---|---:|---:|---:|---|\n", name, rhtCounts(rows))
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].State != rows[j].State {
			return rows[i].State < rows[j].State
		}
		if rows[i].Act != rows[j].Act {
			return rows[i].Act < rows[j].Act
		}
		return rows[i].Name < rows[j].Name
	})
	for _, r := range rows {
		st := r.State
		if st == "" {
			st = "Central / all states"
		}
		d := r.Detail
		if len(r.Unfilled) > 0 {
			d += fmt.Sprintf(" unfilled: %v", r.Unfilled)
		}
		fmt.Fprintf(&md, "| %s | %s | %s | %s | %s | %s | %d | %d | %d | %s |\n", st, r.Act, strings.ReplaceAll(r.Name, "|", "/"), strings.ReplaceAll(r.Form, "|", "/"), r.FormStatus, r.Result,
			r.Filled, len(r.Unfilled), r.Unbound,
			strings.ReplaceAll(truncate(d, 300), "|", "/"))
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(md.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func rhtAssert(t *testing.T, rows []rhtRow) {
	t.Helper()
	for _, r := range rows {
		if r.Result == "fail" {
			t.Errorf("%s (%s %s %s) at %s %s: %s", r.ID, r.State, r.Act, r.Form, r.Location, r.Period, r.Detail)
		}
	}
}

func TestReturnsHarnessDemoData(t *testing.T) {
	e := returnsEnv(t)
	rhtWithDefs(t, rhtFixtures(t))
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	list := e.srv.rdAssemble()
	if _, problems := e.srv.rdApplyDefs(list, rhtFixtures(t)); len(problems) > 0 {
		t.Fatalf("definitions not applied: %v", problems)
	}
	rows := rhtMatrix(t, e.srv, admin.org, "demo")
	c := rhtCounts(rows)
	t.Logf("demo data: %d returns, %v", len(rows), c)
	rhtAssert(t, rows)
	if c["pass"] < 10 {
		t.Fatalf("too few returns ran: %v", c)
	}
	for _, r := range rows {
		if strings.Contains(r.Name, "test fixture") && r.Result != "pass" && r.Result != "no_location_in_state" {
			t.Errorf("fixture %s: %s", r.Name, r.Result)
		}
	}
	rhtShipped(t, e.srv, admin.org, "demo")
}

func TestReturnsHarnessSyntheticPack(t *testing.T) {
	m := loadSynthLive(t)
	k := newReviewKit(t)
	k.e.srv.SetReturnGenerator(returnsout.New(compliance.MustNew(), k.e.rend, returnsout.Config{TemplatesDir: "../../formats/returns_karma_v0.9"}))
	rhtWithDefs(t, rhtFixtures(t))
	other := k.e.client().mustRegister("rht.synth@example.com")
	for _, p := range m.Plans {
		if p.Client != "C3" {
			continue
		}
		for _, l := range p.Locations {
			bExpect(t, other.do("POST", "/locations", map[string]any{"name": l.Name, "state": l.State, "city": "Synthetic city", "address": "Synthetic address",
				"establishment_types": []string{"shop"}}), 201, "")
		}
		for _, f := range p.Files {
			rhtConvert(t, other, "C3", f)
		}
	}
	rows := rhtMatrix(t, k.e.srv, other.org, "synthetic C3")
	c := rhtCounts(rows)
	t.Logf("synthetic pack C3: %d returns, %v", len(rows), c)
	rhtAssert(t, rows)
	if c["pass"] == 0 {
		t.Fatalf("nothing ran on the synthetic pack: %v", c)
	}
	rhtShipped(t, k.e.srv, other.org, "synthetic_c3")
}

// rhtShipped runs the matrix with the shipped definitions only (no test
// fixtures) and writes it when RECORDS_RETURNS_MATRIX is set.
func rhtShipped(t *testing.T, srv *Server, orgID, label string) {
	t.Helper()
	shipped, errs := rdLoadDefs(rdDefsFS, "returnforms")
	if len(errs) > 0 {
		t.Fatalf("shipped definitions: %v", errs)
	}
	rhtWithDefs(t, shipped)
	rows := rhtMatrix(t, srv, orgID, label)
	t.Logf("%s, shipped definitions only: %v", label, rhtCounts(rows))
	rhtAssert(t, rows)
	rhtWrite(t, "returns_matrix_"+label, rows)
}

// rhtConvert maps and converts one file of the pack as its plan says.
func rhtConvert(t *testing.T, c *client, client string, f synthLivePlanFile) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(synthLiveDir, client, f.File))
	if err != nil {
		t.Fatal(err)
	}
	up := bExpect(t, c.mapUpload(f.File, data, map[string]string{"sheet": f.Sheet}), 201, "")
	mappings := map[string]string{}
	for h, col := range bCols(t, up) {
		if col["status"] == "proposed" {
			mappings[h] = col["target"].(string)
		}
	}
	for target, hs := range f.Sum {
		for _, h := range hs {
			mappings[h] = target
		}
	}
	for h, target := range f.Overrides {
		mappings[h] = target
	}
	for h, target := range mappings {
		if target == "period" {
			mappings[h] = ""
		}
	}
	bExpect(t, c.do("POST", "/mapping/uploads/"+up["id"].(string)+"/convert", map[string]any{"mappings": mappings, "defaults": map[string]string{"period": f.Period}, "transforms": f.Transforms}), 201, "")
}

// rhtRehome gives every state that has a return with a format but no
// location in the data a harness location, holding a copy of one existing
// location's month records (same people and amounts), so the format is
// still dry-run. Rows run there name the location "Harness <state>".
func rhtRehome(t *testing.T, srv *Server, orgID string, list []RDReturn, locs []workforce.Location, have map[string]map[string]bool) []workforce.Location {
	t.Helper()
	need := map[string]bool{}
	for _, r := range list {
		hasFormat := r.Generator != "" || r.Template != "" || len(r.Bindings)+len(r.Calcs) > 0 || r.FormStatus != ""
		if _, ok := rhtLocation(locs, have, r.State); hasFormat && r.State != "" && !ok {
			need[r.State] = true
		}
	}
	if len(need) == 0 {
		return locs
	}
	src, ok := rhtLocation(locs, have, "")
	if !ok {
		return locs
	}
	dss, _ := srv.repo.ListDatasets(orgID)
	var states []string
	for st := range need {
		states = append(states, st)
	}
	sort.Strings(states)
	for _, st := range states {
		l := workforce.Location{ID: newID("loc_"), OrgID: orgID, Name: "Harness " + st, State: st, City: "Harness city", Address: "Harness address", EstablishmentTypes: []string{"shop", "factory"}}
		if err := srv.repo.PutLocation(l); err != nil {
			t.Fatalf("harness location %s: %v", st, err)
		}
		for _, d := range dss {
			var months []workforce.MonthRecord
			for _, m := range d.Months {
				if m.LocationID == src.ID {
					m.LocationID = l.ID
					months = append(months, m)
				}
			}
			if len(months) == 0 {
				continue
			}
			x := workforce.Dataset{ID: newID("ds_"), OrgID: orgID, Name: d.Name + " (harness copy for " + st + ")", Origin: "upload", Periods: d.Periods,
				CreatedAt: d.CreatedAt.Add(-time.Hour), Employees: d.Employees, Months: months}
			if err := srv.repo.PutDataset(x); err != nil {
				t.Fatalf("harness dataset %s: %v", st, err)
			}
			for _, m := range months {
				if have[l.ID] == nil {
					have[l.ID] = map[string]bool{}
				}
				have[l.ID][m.Period] = true
			}
		}
		locs = append(locs, l)
	}
	return locs
}
