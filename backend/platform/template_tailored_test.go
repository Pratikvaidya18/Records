// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// tplEnv runs the real catalogue and compliance engine with the synthetic demo
// dataset loaded; it returns the client, the dataset id and location ids by name.
func tplEnv(t *testing.T) (*testEnv, *client, string, map[string]string) {
	t.Helper()
	e := newGovEnv(t)
	c := e.client().mustRegister("template.tailored@example.com")
	ds := c.sample()
	ids := map[string]string{}
	for _, l := range c.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		m := l.(map[string]any)
		ids[m["name"].(string)] = m["id"].(string)
	}
	return e, c, ds, ids
}

type tplReqView struct {
	Tier  string `json:"tier"`
	Forms []struct {
		FormatID string   `json:"format_id"`
		Label    string   `json:"label"`
		ActCode  string   `json:"act_code"`
		Columns  []string `json:"columns"`
	} `json:"forms"`
	Skipped []struct {
		FormatID string `json:"format_id"`
		State    string `json:"state"`
	} `json:"skipped_by_override"`
	Sheets []struct {
		Name    string     `json:"name"`
		Event   bool       `json:"event"`
		Columns []tplField `json:"columns"`
	} `json:"sheets"`
	Counts map[string]int `json:"counts"`
}

func (v tplReqView) cols() map[string]tplField {
	out := map[string]tplField{}
	for _, s := range v.Sheets {
		for _, c := range s.Columns {
			out[s.Name+"."+c.Column] = c
		}
	}
	return out
}

func (v tplReqView) sheet(name string) bool {
	for _, s := range v.Sheets {
		if s.Name == name {
			return true
		}
	}
	return false
}

func tplRequire(t *testing.T, c *client, body map[string]any) tplReqView {
	t.Helper()
	r := c.do("POST", "/templates/requirements", body)
	if r.Status != http.StatusOK {
		t.Fatalf("requirements: %d %s", r.Status, r.Body)
	}
	var v tplReqView
	decodeInto(t, r, &v)
	return v
}

func TestTplShopScopeIsSmallWithoutFactoryOrAccidentSheets(t *testing.T) {
	_, c, _, ids := tplEnv(t)
	v := tplRequire(t, c, map[string]any{"location_ids": []string{ids["Bengaluru HQ office"]}, "period": "2025-10", "tier": "free"})
	if len(v.Forms) == 0 {
		t.Fatal("no applicable outputs for the shop")
	}
	for _, f := range v.Forms {
		if f.ActCode == "factories" || f.ActCode == "clra" {
			t.Fatalf("shop scope includes %s", f.Label)
		}
	}
	if v.sheet("Accidents") {
		t.Fatal("shop scope must not carry the Accidents sheet")
	}
	if v.Counts["columns"] >= v.Counts["complete_columns"] || v.Counts["columns"] == 0 {
		t.Fatalf("tailored %d vs complete %d columns", v.Counts["columns"], v.Counts["complete_columns"])
	}
	cols := v.cols()
	for _, k := range []string{"Locations.principal_employer", "Locations.reg_factory_licence", "Employees.contractor"} {
		if _, ok := cols[k]; ok {
			t.Fatalf("shop template asks for %s", k)
		}
	}
	// every column says what needs it; required columns are needed by an output
	for k, c := range cols {
		if c.Class == "required" && len(c.NeededBy) == 0 {
			t.Fatalf("%s required without a needing output", k)
		}
		if c.Class == "optional" && len(c.CheckedBy) == 0 {
			t.Fatalf("%s optional without a check", k)
		}
	}
	if c := cols["Employees.designation"]; c.Class != "required" || len(c.NeededBy) == 0 {
		t.Fatalf("designation %+v", c)
	}
	if c := cols["Employees.dol"]; c.Class == "required" {
		t.Fatalf("date of leaving must not be required: %+v", c)
	}
	// event sheets are marked and their columns conditional
	for _, s := range v.Sheets {
		if s.Name == "Events" || s.Name == "Maternity" || s.Name == "Bonus" {
			if !s.Event {
				t.Fatalf("%s not marked as an event sheet", s.Name)
			}
			for _, c := range s.Columns {
				if c.Class != "conditional" {
					t.Fatalf("%s.%s is %s", s.Name, c.Column, c.Class)
				}
			}
		}
	}
	// required first within a sheet
	for _, s := range v.Sheets {
		last := 0
		for _, c := range s.Columns {
			r := tplClassRank(c)
			if r < last {
				t.Fatalf("%s: %s (%s) after a lower class", s.Name, c.Column, c.Class)
			}
			last = r
		}
	}
}

func TestTplFactoryAndContractorSiteAddColumns(t *testing.T) {
	_, c, _, ids := tplEnv(t)
	shop := tplRequire(t, c, map[string]any{"location_ids": []string{ids["Bengaluru HQ office"]}, "period": "2025-10", "tier": "free"})
	both := tplRequire(t, c, map[string]any{"location_ids": []string{ids["Pune plant"], ids["Chennai contractor site"]}, "period": "2025-10", "tier": "free"})
	acts := map[string]bool{}
	for _, f := range both.Forms {
		acts[f.ActCode] = true
	}
	if !acts["factories"] || !acts["clra"] {
		t.Fatalf("factory + contractor scope acts %v", acts)
	}
	if !both.sheet("Accidents") {
		t.Fatal("factory/contractor scope needs the Accidents sheet")
	}
	cols := both.cols()
	for _, k := range []string{"Locations.principal_employer", "Locations.contractor", "Accidents.date"} {
		if _, ok := cols[k]; !ok {
			t.Fatalf("missing %s", k)
		}
	}
	if !strings.Contains(strings.Join(cols["Locations.principal_employer"].NeededBy, ","), "CLRA") {
		t.Fatalf("principal employer needed by %v", cols["Locations.principal_employer"].NeededBy)
	}
	added := 0
	for k := range cols {
		if _, ok := shop.cols()[k]; !ok {
			added++
		}
	}
	if added == 0 {
		t.Fatal("factory + contractor scope added no column")
	}
}

func TestTplScopeOverrideRemovesExclusiveFields(t *testing.T) {
	e, c, _, ids := tplEnv(t)
	loc := ids["Bengaluru HQ office"]
	body := map[string]any{"location_ids": []string{loc}, "period": "2025-10", "tier": "free"}
	before := tplRequire(t, c, body)
	// the maternity register is the only output that needs the Maternity sheet
	var target string
	for _, f := range before.Forms {
		if strings.Contains(f.FormatID, "maternity") {
			target = f.FormatID
		}
	}
	if target == "" || !before.sheet("Maternity") {
		t.Fatalf("no maternity register in scope: %+v", before.Forms)
	}
	exclusive := []string{}
	for k, col := range before.cols() {
		if len(col.NeededBy) == 1 && strings.Contains(col.NeededBy[0], "Maternity") && len(col.CheckedBy) == 0 && !col.Key {
			exclusive = append(exclusive, k)
		}
	}
	if len(exclusive) == 0 {
		t.Fatal("no exclusive maternity column")
	}
	org := c.org
	if err := e.srv.repo.PutScopeOverride(ScopeOverride{ID: newID("sov_"), OrgID: org, ItemKey: loc + "|" + target, LocationID: loc, FormatID: target,
		Name: "maternity", Action: "exclude", Reason: "not_applicable_in_fact", Notes: "synthetic test", Status: "active", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	after := tplRequire(t, c, body)
	for _, f := range after.Forms {
		if f.FormatID == target {
			t.Fatal("excluded register still in the template")
		}
	}
	if len(after.Skipped) != 1 || after.Skipped[0].FormatID != target || after.Skipped[0].State != "excluded_by_scope_override" {
		t.Fatalf("skipped %+v", after.Skipped)
	}
	if after.sheet("Maternity") {
		t.Fatal("Maternity sheet kept after the only maternity register was excluded")
	}
	ac := after.cols()
	for _, k := range exclusive {
		if _, ok := ac[k]; ok {
			t.Fatalf("exclusive column %s kept", k)
		}
	}
	if after.Counts["columns"] >= before.Counts["columns"] {
		t.Fatalf("columns %d → %d", before.Counts["columns"], after.Counts["columns"])
	}
}

func TestTplTierAddsValidationOnlyFields(t *testing.T) {
	_, c, _, ids := tplEnv(t)
	body := func(tier string) map[string]any {
		return map[string]any{"location_ids": []string{ids["Gurugram sales office"]}, "period": "2025-10", "tier": tier}
	}
	free, prem := tplRequire(t, c, body("free")), tplRequire(t, c, body("premium"))
	if free.Tier != "free" || prem.Tier != "premium" {
		t.Fatalf("tiers %s %s", free.Tier, prem.Tier)
	}
	fc, pc := free.cols(), prem.cols()
	for k := range fc {
		if _, ok := pc[k]; !ok {
			t.Fatalf("premium dropped %s", k)
		}
	}
	added := 0
	for k, col := range pc {
		if _, ok := fc[k]; ok {
			continue
		}
		added++
		if col.Class != "optional" || len(col.NeededBy) != 0 || len(col.CheckedBy) == 0 {
			t.Fatalf("validation-only column %s: %+v", k, col)
		}
	}
	if added == 0 {
		t.Fatal("premium tier added no validation-only column")
	}
	if len(free.Forms) != len(prem.Forms) {
		t.Fatal("tier changed the applicable outputs")
	}
}

func TestTplPresetAndQueryScope(t *testing.T) {
	_, c, _, ids := tplEnv(t)
	v := tplRequire(t, c, map[string]any{"location_ids": []string{ids["Chennai contractor site"]}, "period": "2025-10", "preset": "clra"})
	if len(v.Forms) == 0 {
		t.Fatal("no CLRA outputs")
	}
	for _, f := range v.Forms {
		if f.ActCode != "clra" {
			t.Fatalf("clra preset includes %s", f.Label)
		}
	}
	q := url.Values{"location_ids": {ids["Chennai contractor site"]}, "period": {"2025-10"}, "preset": {"clra"}}
	r := c.do("GET", "/templates/requirements?"+q.Encode(), nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), `"preset":"clra"`) {
		t.Fatalf("query scope %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/templates/requirements", map[string]any{"period": "2025-10", "preset": "nope"}); r.Status != 400 {
		t.Fatalf("unknown preset %d", r.Status)
	}
	if r := c.do("POST", "/templates/requirements", map[string]any{"location_ids": []string{"loc_other"}, "period": "2025-10"}); r.Status != 403 && r.Status != 404 {
		t.Fatalf("foreign location %d", r.Status)
	}
}

func TestTplCompleteTemplateUnchanged(t *testing.T) {
	_, c, _, _ := tplEnv(t)
	want, err := inputTemplateXLSX()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/templates/input.xlsx", "/templates/input.xlsx?complete=1"} {
		r := c.do("GET", p, nil)
		if r.Status != 200 || !bytes.Equal(r.Body, want) {
			t.Fatalf("%s: %d, %d bytes", p, r.Status, len(r.Body))
		}
	}
}

// tplFill fills a tailored workbook with the synthetic dataset's values for
// the given location and period, keeping the template's own columns.
func tplFill(t *testing.T, tpl []byte, ds workforce.Dataset, locs []workforce.Location, loc, period string, blank map[string]bool) []byte {
	t.Helper()
	book, err := readXLSX(tpl)
	if err != nil {
		t.Fatal(err)
	}
	full := map[string]xlsxSheet{}
	for _, s := range datasetToSheets(ds, locs) {
		full[s.Name] = s
	}
	var out []xlsxSheet
	for _, name := range book.Order {
		rows := book.Sheets[name]
		if name == "README" || name == "Locations" {
			var keep [][]string
			for _, r := range rows {
				var vals []string
				for _, c := range r {
					vals = append(vals, c.V)
				}
				keep = append(keep, vals)
			}
			out = append(out, xlsxSheet{Name: name, Rows: keep})
			continue
		}
		var hdr []string
		for _, c := range rows[0] {
			hdr = append(hdr, c.V)
		}
		src := full[name]
		idx := map[string]int{}
		for i, h := range src.Rows[0] {
			idx[h] = i
		}
		filled := [][]string{hdr}
		for _, r := range src.Rows[1:] {
			if r[idx["location_name"]] != loc || (name != "Employees" && r[idx["period"]] != period) {
				continue
			}
			var vals []string
			for _, h := range hdr {
				v := r[idx[h]]
				if blank[name+"."+h] {
					v = ""
				}
				vals = append(vals, v)
			}
			filled = append(filled, vals)
		}
		out = append(out, xlsxSheet{Name: name, Rows: filled})
	}
	b, err := writeXLSX(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTplRoundTripUploadsAndGenerates(t *testing.T) {
	e, c, dsID, ids := tplEnv(t)
	loc := ids["Bengaluru HQ office"]
	scope := `{"location_ids":["` + loc + `"],"period":"2025-10","tier":"free"}`
	r := c.do("GET", "/templates/input.xlsx?scope="+url.QueryEscape(scope), nil)
	if r.Status != 200 || r.Header.Get("X-Records-Template-Columns") == "" {
		t.Fatalf("tailored template %d", r.Status)
	}
	tpl := r.Body
	book, err := readXLSX(tpl)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(book.Order, ",") == "" || contains(book.Order, "Accidents") || !contains(book.Order, "README") {
		t.Fatalf("sheets %v", book.Order)
	}
	readme := ""
	for _, row := range book.Sheets["README"] {
		for _, c := range row {
			readme += c.V + "|"
		}
	}
	for _, want := range []string{"needed for", "Form T", "fill only if this happened", "FILL ONLY IF THIS HAPPENED"} {
		if !strings.Contains(readme, want) {
			t.Fatalf("README lacks %q", want)
		}
	}
	// every header is a canonical column of its sheet
	for _, name := range book.Order {
		sh, ok := sheetByName(name)
		if name == "README" {
			continue
		}
		if !ok {
			t.Fatalf("unknown sheet %s", name)
		}
		for _, h := range book.Sheets[name][0] {
			if sh.col(h.V) < 0 {
				t.Fatalf("%s: non-canonical header %q", name, h.V)
			}
		}
	}
	ds, err := e.srv.repo.Dataset(c.org, dsID)
	if err != nil {
		t.Fatal(err)
	}
	locs, _ := e.srv.repo.ListLocations(c.org)
	filled := tplFill(t, tpl, ds, locs, "Bengaluru HQ office", "2025-10", nil)
	up := c.upload("tailored.xlsx", filled)
	if up.Status != http.StatusCreated {
		t.Fatalf("upload: %d %s", up.Status, up.Body)
	}
	newDS := up.json(t)["id"].(string)

	chk := c.do("POST", "/templates/check", map[string]any{"dataset_id": newDS, "location_ids": []string{loc}, "period": "2025-10", "tier": "free"})
	if chk.Status != 200 {
		t.Fatalf("check %d %s", chk.Status, chk.Body)
	}
	var res tplCheckResult
	decodeInto(t, chk, &res)
	if len(res.Forms) == 0 {
		t.Fatal("check covered no outputs")
	}
	for _, g := range res.Gaps {
		if g.Column == "designation" || g.Column == "employee_code" {
			t.Fatalf("unexpected gap %+v", g)
		}
	}

	// generation from the uploaded tailored workbook
	b := c.do("POST", "/bundles", map[string]any{"dataset_id": newDS, "period_from": "2025-10", "period_to": "2025-10", "location_ids": []string{loc}})
	if b.Status != http.StatusAccepted {
		t.Fatalf("bundle %d %s", b.Status, b.Body)
	}
	done := tplWaitBundle(t, c, b.json(t)["id"].(string))
	items, _ := done["items"].([]any)
	got := map[string]string{}
	for _, it := range items {
		m := it.(map[string]any)
		got[m["format_id"].(string)] = m["status"].(string)
	}
	for _, f := range res.Forms {
		if st, ok := got[f.FormatID]; !ok || st != "done" {
			t.Fatalf("%s (%s) not generated: %q (bundle %v)", f.Label, f.FormatID, st, done["status"])
		}
	}

	// the upload check names the output and the blank column
	blanked := tplFill(t, tpl, ds, locs, "Bengaluru HQ office", "2025-10", map[string]bool{"Employees.designation": true})
	up2 := c.upload("tailored-blank.xlsx", blanked)
	if up2.Status != http.StatusCreated {
		t.Fatalf("upload blanked: %d %s", up2.Status, up2.Body)
	}
	chk2 := c.do("POST", "/templates/check", map[string]any{"dataset_id": up2.json(t)["id"], "location_ids": []string{loc}, "period": "2025-10", "tier": "free"})
	var res2 tplCheckResult
	decodeInto(t, chk2, &res2)
	found := false
	for _, g := range res2.Gaps {
		if g.Column == "designation" && g.Blank > 0 && strings.Contains(g.Message, "cannot be produced: 'designation' blank for") {
			found = true
		}
		if g.Column == "dol" || g.Sheet == "Maternity" || g.Sheet == "Events" {
			t.Fatalf("check demanded a conditional column: %+v", g)
		}
	}
	if !found || len(res2.NotReady) == 0 {
		t.Fatalf("designation gap not reported: %+v", res2.Gaps)
	}
}

// tplWaitBundle waits longer than waitBundle: the round trip renders every
// applicable register of the real catalogue.
func tplWaitBundle(t *testing.T, c *client, id string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		m := c.do("GET", "/bundles/"+id, nil).json(t)
		switch m["status"] {
		case "done", "partial", "failed":
			return m
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("bundle %s did not finish", id)
	return nil
}
