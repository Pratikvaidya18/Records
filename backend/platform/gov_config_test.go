// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// govSaveDraft applies edit to the layout's draft and saves it; it returns
// the HTTP status (the layout is reloaded on success).
func govSaveDraft(t *testing.T, author *client, l *layoutResp, extra map[string]any, edit func(d *GovLayoutDraft)) int {
	t.Helper()
	decodeInto(t, author.do("GET", "/gov/layouts/"+l.ID, nil), l)
	d := l.Draft
	edit(&d)
	body := map[string]any{"expected_revision": l.Revision, "draft": d}
	for k, v := range extra {
		body[k] = v
	}
	r := author.do("PUT", "/gov/layouts/"+l.ID, body)
	if r.Status == 200 {
		decodeInto(t, r, l)
	}
	return r.Status
}

func govValidate(t *testing.T, author *client, id string) govLayoutValidation {
	t.Helper()
	var v govLayoutValidation
	decodeInto(t, author.do("POST", "/gov/layouts/"+id+"/validate", map[string]any{}), &v)
	return v
}

// Metadata, title, header and footer lines, inspections and column print
// options are all editable in the builder and reach the published entry.
func TestGovBuilderEditsEveryEntryProperty(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	l := buildDemoLayout(t, author)
	if st := govSaveDraft(t, author, &l, nil, func(d *GovLayoutDraft) {
		x := &d.Entry
		x.Title, x.FormCode, x.RuleRef, x.Regime, x.Frequency = "Register of wages (edited)", "Form XVII", "Rule 78(1)(a)(i)", "pre_code", "monthly"
		x.ValidFrom, x.ValidTo, x.Kind = "2025-01-01", "2027-12-31", "register"
		x.EstTypes, x.Inspections = []string{"shop", "factory"}, []string{"labour", "factory"}
		x.TitleLines, x.FooterLines = []string{"FORM XVII", "[See rule 78(1)(a)(i)]"}, []string{"Signature of the employer"}
		x.HeaderFields = append(x.HeaderFields, workforce.HeaderField{Label: "Name of the establishment", Binding: "loc.name"})
		x.Columns[1].Group, x.Columns[1].Number, x.Columns[1].WidthMM, x.Columns[1].NoWrap = "Employee", "(2)", 40, true
		x.Columns = append(x.Columns, workforce.Column{Key: "kconst", Label: "Rate basis", Binding: library.ConstPrefix + "As per notification", Confidence: 1},
			workforce.Column{Key: "kdays", Label: "Days worked", Binding: "month.days_worked", Confidence: 1, Total: "sum"})
		d.Page.PrintProfile, d.Page.SplitWide = "bound_register_a3", "never"
		d.Notes = "Checked against the 2025 gazette copy."
	}); st != 200 {
		t.Fatalf("save: %d", st)
	}
	v := govValidate(t, author, l.ID)
	if !v.OK {
		t.Fatalf("validation: %+v", v.Issues)
	}
	if v.PageSize != "a3_landscape" {
		t.Errorf("print profile not applied: %s", v.PageSize)
	}
	cells := v.Tests[0].Cells[0]
	if !strings.Contains(strings.Join(cells, "|"), "As per notification") {
		t.Errorf("constant not printed: %v", cells)
	}
	rel := govApprovedRelease(t, author, checker, l.ID, "edited")
	if r := publisher.do("POST", "/gov/releases/"+rel+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	got, ok := e.srv.gov.global.Get(l.FormatID)
	if !ok || got.RuleRef != "Rule 78(1)(a)(i)" || strings.Join(got.Inspections, ",") != "labour,factory" || got.ValidTo != "2027-12-31" || got.ValidFrom != "2026-01-01" ||
		len(got.TitleLines) != 2 || got.Columns[1].WidthMM != 40 || !got.Columns[1].NoWrap {
		t.Fatalf("published entry: %+v", got)
	}
	// invalid values are refused with an issue next to the field
	if st := govSaveDraft(t, author, &l, nil, func(d *GovLayoutDraft) {
		d.Entry.Columns[0].WidthMM, d.Entry.Columns[1].Total = 2, "average"
		d.Entry.Inspections = []string{"police"}
		d.Page.PrintProfile, d.Page.SplitWide = "glossy", "sometimes"
	}); st != 200 {
		t.Fatalf("save: %d", st)
	}
	v = govValidate(t, author, l.ID)
	for _, c := range []string{"invalid_width", "invalid_total", "invalid_inspection", "invalid_page"} {
		if !hasIssue(v.Issues, c) {
			t.Errorf("no %s issue: %+v", c, v.Issues)
		}
	}
	if st := govSaveDraft(t, author, &l, nil, func(d *GovLayoutDraft) {
		d.Entry.Columns[0].Binding = library.ConstPrefix + "=HYPERLINK(1)"
	}); st != 422 {
		t.Errorf("a formula as a constant was saved: %d", st)
	}
}

// Totals and widths are honoured by the renderer.
func TestGovColumnPrintOptionsRender(t *testing.T) {
	formats, _ := filepath.Abs("../../formats/source")
	rend := statutory.New(statutory.Config{FormatsDir: formats, SkipXLSX: true})
	entry := workforce.FormatEntry{ID: "rb-print-options", Title: "Options", ActCode: "se", State: "Karnataka", Kind: "register", Orientation: "landscape",
		Columns: []workforce.Column{
			{Key: "a", Label: "Sl. No.", Binding: "calc.serial"},
			{Key: "b", Label: "Name", Binding: "emp.name"},
			{Key: "c", Label: "Days worked", Binding: "month.days_worked", Total: "sum"},
			{Key: "d", Label: "Basic", Binding: "earn.basic", Total: "none"},
			{Key: "e", Label: "HRA", Binding: "earn.hra"},
			{Key: "f", Label: "Basis", Binding: library.ConstPrefix + "Fixed"},
		}}
	req, err := govDemoSet().request(entry, GovLayoutTest{Dataset: "demo", Location: "Bengaluru HQ office", Period: "2026-09"})
	if err != nil {
		t.Fatal(err)
	}
	in, err := rend.Inspect(context.Background(), req)
	if err != nil || len(in.Blockers) > 0 {
		t.Fatalf("inspect: %v %+v", err, in)
	}
	if in.Totals == nil || in.Totals[2] == "" || in.Totals[3] != "" {
		t.Fatalf("totals: %v", in.Totals)
	}
	for _, r := range in.Rows {
		if r[5] != "Fixed" {
			t.Fatalf("constant: %v", r)
		}
	}
}

// Applicability: an organisation's layout can be limited to some of its
// locations; elsewhere the engine reports it not applicable.
func TestGovLayoutApplicabilityByLocation(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("applies@example.com")
	tenant.sample()
	locs, err := e.srv.repo.ListLocations(tenant.org)
	if err != nil || len(locs) < 2 {
		t.Fatalf("locations: %v %d", err, len(locs))
	}
	l := buildDemoLayout(t, author)
	// a global layout cannot name locations
	govSaveDraft(t, author, &l, nil, func(d *GovLayoutDraft) { d.Applies = &GovApplies{LocationIDs: []string{locs[0].ID}} })
	if v := govValidate(t, author, l.ID); !hasIssue(v.Issues, "applies_needs_org") {
		t.Fatalf("global layout limited to locations: %+v", v.Issues)
	}
	if st := govSaveDraft(t, author, &l, map[string]any{"scope": "org", "target_org_id": tenant.org}, func(d *GovLayoutDraft) {}); st != 200 {
		t.Fatalf("scope: %d", st)
	}
	var lv struct {
		Locations []map[string]string `json:"items"`
	}
	decodeInto(t, author.do("GET", "/gov/orgs/"+tenant.org+"/locations", nil), &lv)
	if len(lv.Locations) != len(locs) {
		t.Fatalf("org locations: %v", lv)
	}
	if v := govValidate(t, author, l.ID); !v.OK {
		t.Fatalf("validation: %+v", v.Issues)
	}
	rel := govApprovedRelease(t, author, checker, l.ID, "limited")
	if r := publisher.do("POST", "/gov/releases/"+rel+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	items := e.srv.govLimitApplicability([]workforce.Applicability{
		{FormatID: l.FormatID, LocationID: locs[0].ID, Period: "2026-09", State: "applicable"},
		{FormatID: l.FormatID, LocationID: locs[1].ID, Period: "2026-09", State: "applicable"},
	}, locs)
	if items[0].State != "applicable" || items[1].State != "not_applicable" {
		t.Fatalf("applicability: %+v", items)
	}
}

// Obligations: unlink a template, mark not applicable with a reason; both
// through reviewed releases.
func TestGovObligationUnlinkAndNotApplicable(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	tenant := e.client().mustRegister("na@example.com")
	tenant.sample()
	var list struct {
		Items []govObligationRow `json:"items"`
	}
	decodeInto(t, author.do("GET", "/gov/rr/obligations?kind=register&status=HIGH&state=Karnataka", nil), &list)
	if len(list.Items) < 2 {
		t.Fatal("no linked Karnataka registers")
	}
	k1, k2 := list.Items[0].Key, list.Items[1].Key
	if r := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "obligation_edit", "payload": map[string]any{"register_key": k1, "not_applicable": true, "not_applicable_reason": "short"}}); r.Status != 422 {
		t.Fatalf("not applicable without a reason: %d", r.Status)
	}
	c1 := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "obligation_edit", "payload": map[string]any{"register_key": k1, "not_applicable": true,
		"not_applicable_reason": "No women are employed at night in this establishment type."}}).json(t)["id"].(string)
	c2 := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "obligation_edit", "payload": map[string]any{"register_key": k2, "unlink_template": true}}).json(t)["id"].(string)
	govPublishItems(t, e, author, checker, publisher, map[string]any{"title": "Obligation review", "change_ids": []string{c1, c2}})
	var st map[string]map[string]map[string]string
	decodeInto(t, tenant.do("GET", "/rr/template-status?key="+url.QueryEscape(k1)+"&key="+url.QueryEscape(k2), nil), &st)
	if s := st["items"][k1]; s["status"] != "NOT_APPLICABLE" || s["blocks_generation"] != "false" || !strings.Contains(s["reason"], "women") {
		t.Errorf("not applicable: %v", s)
	}
	if s := st["items"][k2]; s["status"] != "NOT_FOUND" || s["format_id"] != "" {
		t.Errorf("unlinked: %v", s)
	}
}

// Verification against the notified form is reviewed; once published the
// layout counts as official in coverage.
func TestGovLayoutVerificationCountsAsOfficial(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	id := "otpl-tamil-nadu-clra-form-xxvii-wage-register-excel-pdf"
	if x, ok := e.srv.gov.global.Get(id); !ok || x.Source.Origin != library.OwnerTemplateOrigin {
		t.Fatalf("%s is not an owner template", id)
	}
	if r := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "layout_verify", "payload": map[string]any{"format_id": id, "citation": "short"}}); r.Status != 422 {
		t.Fatalf("verification without a citation: %d", r.Status)
	}
	var before map[string]any
	decodeInto(t, author.do("GET", "/gov/coverage", nil), &before)
	// the gazette PDF is uploaded and cited
	upload := func(name string, data []byte) resp {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", name)
		fw.Write(data)
		mw.Close()
		return author.raw("POST", "/gov/rr/assets/gazette", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": author.csrf})
	}
	if r := upload("notice.txt", []byte("not a pdf")); r.Status != 422 {
		t.Fatalf("a non-PDF gazette was stored: %d", r.Status)
	}
	up := upload("TN-CLRA-rules-1975.pdf", []byte("%PDF-1.4 synthetic gazette page"))
	if up.Status != 201 {
		t.Fatalf("gazette upload: %d %s", up.Status, up.Body)
	}
	asset := up.json(t)["asset"].(map[string]any)["asset_id"].(string)
	r := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "layout_verify", "payload": map[string]any{"format_id": id, "asset_id": asset,
		"citation": "Tamil Nadu Contract Labour Rules, 1975, Form XXVII (G.O. Ms. No. 1205, 1975), checked line by line"}})
	if r.Status != 201 {
		t.Fatalf("verify: %d %s", r.Status, r.Body)
	}
	govPublishItems(t, e, author, checker, publisher, map[string]any{"title": "Verified Form XXVII", "change_ids": []string{r.json(t)["id"].(string)}})
	got, _ := e.srv.gov.global.Get(id)
	if got.Source.Origin != library.VerifiedOrigin || !strings.Contains(got.Source.Cite, "Form XXVII") {
		t.Fatalf("not verified: %+v", got.Source)
	}
	var after map[string]any
	decodeInto(t, author.do("GET", "/gov/coverage", nil), &after)
	if after["verified_layouts"].(float64) != 1 {
		t.Fatalf("coverage verified count: %v", after["verified_layouts"])
	}
	ot := func(m map[string]any) float64 {
		return m["totals"].(map[string]any)["owner_generic_template"].(float64)
	}
	if ot(after) > ot(before) {
		t.Errorf("owner template count rose after verification: %v → %v", ot(before), ot(after))
	}
}

// Copies are independent: copying, editing, publishing and deploying a copy
// leaves the source (library format or builder layout) byte-identical.
// Cloning to other states makes one independent draft per state.
func TestGovCopyLeavesTheOriginalUnchanged(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	publisher := e.persona("publisher.demo@records.example")
	src := "se-karnataka-form-t-part-ii-register-of-wages"
	snap := func() []byte {
		x, ok := e.srv.gov.global.Get(src)
		if !ok {
			t.Fatalf("%s missing", src)
		}
		b, _ := json.Marshal(x)
		return b
	}
	before := snap()
	r := author.do("POST", "/gov/layouts", map[string]any{"start": "copy", "format_id": src, "title": "Form T wages (client copy)"})
	if r.Status != 201 {
		t.Fatalf("copy: %d %s", r.Status, r.Body)
	}
	var cp layoutResp
	decodeInto(t, r, &cp)
	if cp.FormatID == src || cp.ID == "" {
		t.Fatalf("copy shares the original's id: %s", cp.FormatID)
	}
	govSaveDraft(t, author, &cp, nil, func(d *GovLayoutDraft) {
		d.Entry.Columns = d.Entry.Columns[:len(d.Entry.Columns)-1]
		for i := range d.Entry.Columns {
			if d.Entry.Columns[i].Binding == "" {
				d.Entry.Columns[i].Binding = library.BlankByDesign
			}
			d.Entry.Columns[i].Confidence = 1
		}
		for i := range d.Entry.HeaderFields {
			if d.Entry.HeaderFields[i].Binding == "" {
				d.Entry.HeaderFields[i].Binding = "loc.name"
			}
		}
	})
	if v := govValidate(t, author, cp.ID); !v.OK {
		t.Fatalf("copy validation: %+v", v.Issues)
	}
	rel := govApprovedRelease(t, author, checker, cp.ID, "client copy")
	if r := publisher.do("POST", "/gov/releases/"+rel+"/publish", map[string]any{"effective_from": "2026-01-01"}); r.Status != 200 {
		t.Fatalf("publish: %d %s", r.Status, r.Body)
	}
	tenant := e.client().mustRegister("copy@example.com")
	ds := tenant.sample()
	b := tenant.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "format_ids": []string{cp.FormatID}})
	if b.Status != 202 {
		t.Fatalf("deploy (bundle): %d %s", b.Status, b.Body)
	}
	tenant.waitBundle(b.json(t)["id"].(string))
	if after := snap(); string(after) != string(before) {
		t.Fatalf("the original format changed:\n%s\n%s", before, after)
	}
	if base, _ := e.srv.gov.baseLib.Get(src); base.ID != src {
		t.Fatal("base library lost the original")
	}
	// replacing the original needs an explicit confirmation
	if r := author.do("POST", "/gov/layouts", map[string]any{"start": "copy", "format_id": src, "replace": true}); r.Status != 400 {
		t.Fatalf("replace without confirmation: %d", r.Status)
	}
	// copying a builder layout leaves that layout's draft and hash unchanged
	var srcL GovLayout
	e.srv.repo.GovRead(func(g *govState) { srcL = g.Layouts[cp.ID] })
	srcJSON, _ := json.Marshal(srcL.Draft)
	r = author.do("POST", "/gov/layouts", map[string]any{"start": "layout", "layout_id": cp.ID, "title": "Second copy"})
	if r.Status != 201 {
		t.Fatalf("copy layout: %d %s", r.Status, r.Body)
	}
	var cp2 layoutResp
	decodeInto(t, r, &cp2)
	govSaveDraft(t, author, &cp2, nil, func(d *GovLayoutDraft) { d.Entry.Title = "Changed in the second copy" })
	// clone to two states
	var cl struct {
		Items []map[string]string `json:"items"`
	}
	if r := author.do("POST", "/gov/layouts/"+cp.ID+"/clone", map[string]any{"states": []string{"Tamil Nadu", "Kerala"}}); r.Status != 201 {
		t.Fatalf("clone: %d %s", r.Status, r.Body)
	} else {
		decodeInto(t, r, &cl)
	}
	if len(cl.Items) != 2 || cl.Items[0]["state"] != "Tamil Nadu" || cl.Items[0]["format_id"] == cp.FormatID {
		t.Fatalf("clones: %v", cl.Items)
	}
	if r := author.do("POST", "/gov/layouts/"+cp.ID+"/clone", map[string]any{"states": []string{"Atlantis"}}); r.Status != 422 {
		t.Fatalf("clone to an unknown state: %d", r.Status)
	}
	var now GovLayout
	e.srv.repo.GovRead(func(g *govState) { now = g.Layouts[cp.ID] })
	nowJSON, _ := json.Marshal(now.Draft)
	if string(nowJSON) != string(srcJSON) || now.Hash != srcL.Hash || now.Revision != srcL.Revision {
		t.Fatal("copying or cloning changed the source layout")
	}
}
