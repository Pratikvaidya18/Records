// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func rutSpec() RFSpec {
	return RFSpec{Name: "Test", Mode: "offline", Layout: RFLayout{Orientation: "portrait", FontPt: 9},
		Fields: []RFField{{ID: "F1", Label: "Name", Kind: "text"}, {ID: "F2", Label: "Amount", Kind: "money"}},
		Tables: []RFTable{{ID: "T1", Title: "Rows", Capacity: 10, Columns: []RFColumn{{Label: "Code", Kind: "text"}, {Label: "Gross", Kind: "money"}}}}}
}

func TestReturnUploadWriterRefusesRatherThanAlters(t *testing.T) {
	d := rfUploadData{Values: map[string]string{"F1": "A & B <Ltd>, \"Unit\"", "F2": "1200.5"}, Period: "2026-08",
		Tables: map[string][][]string{"T1": {{"E0000000000001", "100.00"}, {"E2", "50.125"}}}}
	fixed := RFUpload{Format: "fixed", Rows: "table:T1", Columns: []RFUploadCol{{Name: "CODE", From: "col:1", Width: 6}, {Name: "GROSS", From: "col:2", Width: 10, Align: "right", Format: "money"}}}
	_, _, _, errs := rfUploadFile(fixed, d)
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "longer than its width 6") || !strings.Contains(joined, "more than 2 decimals") {
		t.Fatalf("overflow and precision not refused: %v", errs)
	}
	txt := RFUpload{Format: "txt", Delimiter: ",", Rows: "fields", Columns: []RFUploadCol{{Name: "NAME", From: "field:F1"}}}
	if _, _, _, errs := rfUploadFile(txt, d); len(errs) == 0 || !strings.Contains(errs[0], "delimiter") {
		t.Fatalf("delimiter in a value not refused: %v", errs)
	}
	intCol := RFUpload{Format: "csv", Rows: "fields", Columns: []RFUploadCol{{Name: "N", From: "field:F2", Format: "int"}}}
	if _, _, _, errs := rfUploadFile(intCol, d); len(errs) == 0 {
		t.Fatal("a decimal written as a whole number")
	}
	req := RFUpload{Format: "csv", Rows: "fields", Columns: []RFUploadCol{{Name: "X", From: "field:F9", Required: true}}}
	if _, _, _, errs := rfUploadFile(req, d); len(errs) == 0 || !strings.Contains(errs[0], "required") {
		t.Fatalf("blank required value accepted: %v", errs)
	}
	// special characters survive CSV and XML and parse back
	for _, u := range []RFUpload{
		{Format: "csv", Header: true, Rows: "fields", Columns: []RFUploadCol{{Name: "NAME", From: "field:F1"}, {Name: "AMT", From: "field:F2", Format: "money"}, {Name: "P", From: "period:MMYYYY"}}},
		{Format: "xml", Rows: "fields", XMLRoot: "R", XMLRow: "E", Columns: []RFUploadCol{{Name: "Name", From: "field:F1"}, {Name: "Empty", From: "field:F7"}, {Name: "Amt", From: "field:F2", Format: "money"}}},
	} {
		_, data, n, errs := rfUploadFile(u, d)
		if len(errs) > 0 || n != 1 {
			t.Fatalf("%s: %v", u.Format, errs)
		}
		back, _ := rfParseUpload(u, data)
		if back[0][0] != d.Values["F1"] {
			t.Fatalf("%s round trip: %q", u.Format, back[0][0])
		}
	}
	if errs := rfValidateUpload(RFUpload{Format: "fixed", Rows: "table:T9", Columns: []RFUploadCol{{Name: "A", From: "col:1"}}}, rutSpec()); len(errs) < 2 {
		t.Fatalf("bad upload accepted: %v", errs)
	}
}

func TestReturnFormDefinitionsAreValidatedNotPatched(t *testing.T) {
	e := returnsEnv(t)
	list := e.srv.rdAssemble()
	sp := rutSpec()
	sp.Fields[1].Binding = "emp.shoe_size"
	defs := []ReturnFormDef{
		{ReturnID: "gen:esi", Status: "prescribed", Source: RFSource{Citation: ""}, Spec: rutSpec(), File: "a.json"},
		{ReturnID: "gen:pf_ecr", Status: "researched_unverified", Spec: sp, File: "b.json"},
		{Match: &RFMatch{ActCode: "nope", Form: "X"}, Status: "researched_unverified", Spec: rutSpec(), File: "c.json"},
	}
	_, problems := e.srv.rdApplyDefs(list, defs)
	all := strings.Join(problems, "\n")
	for _, want := range []string{"needs the source citation", "fields.1.binding", "no universe return"} {
		if !strings.Contains(all, want) {
			t.Errorf("problem %q not reported: %v", want, problems)
		}
	}
}

func TestWorkbenchOutputsFromADefinition(t *testing.T) {
	e := returnsEnv(t)
	rhtWithDefs(t, rhtFixtures(t))
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	var rid string
	for _, x := range rftUniverse(t, admin, "&state=Karnataka&act=mw") {
		if x["form_status"] == "researched_unverified" && strings.HasPrefix(x["id"].(string), "ru:") && x["upload_format"] == "csv" {
			rid = x["id"].(string)
		}
	}
	if rid == "" {
		t.Fatal("fixture return not in the universe")
	}
	var loc string
	for _, l := range svcStatus(t, admin.do("GET", "/locations", nil), 200, "locations")["locations"].([]any) {
		if m := l.(map[string]any); m["name"] == "Bengaluru HQ office" {
			loc = m["id"].(string)
		}
	}
	d := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": rid, "location_id": loc, "period": "2026-09", "path": "derived"}), 201, "draft")
	id := d["id"].(string)
	svcStatus(t, admin.do("POST", "/workbench/drafts/"+id+"/outputs", nil), 409, "unsaved")
	v := map[string]string{}
	for k, x := range d["values"].(map[string]any) {
		v[k], _ = x.(string)
	}
	tables := map[string][][]string{}
	for k, rows := range d["table_rows"].(map[string]any) {
		for _, r := range rows.([]any) {
			tables[k] = append(tables[k], svcStrs(r.([]any)))
		}
	}
	svcStatus(t, admin.do("PUT", "/workbench/drafts/"+id, map[string]any{"values": v, "table_rows": tables, "base_version": 0}), 200, "save")
	r := admin.do("POST", "/workbench/drafts/"+id+"/outputs", nil)
	if r.Status != 200 || r.Header.Get("X-Records-Checks") != "pass" {
		t.Fatalf("outputs %d %s %s", r.Status, r.Header.Get("X-Records-Checks"), truncate(string(r.Body), 300))
	}
	zr, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	var man map[string]any
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		switch {
		case f.Name == "MANIFEST.json":
			_ = json.Unmarshal(b, &man)
		case strings.HasSuffix(f.Name, ".csv"):
			kinds["upload"] = strings.HasPrefix(string(b), "SL,CODE,NAME,MONTH,GROSS")
		case strings.HasSuffix(f.Name, ".xlsx"):
			kinds["workbook"] = bytes.HasPrefix(b, []byte("PK"))
		case strings.HasSuffix(f.Name, ".html"), strings.HasSuffix(f.Name, ".pdf"):
			kinds["printed"] = strings.Contains(string(b), "FORM III (test fixture)") || bytes.HasPrefix(b, []byte("%PDF"))
		}
	}
	if !kinds["upload"] || !kinds["workbook"] || !kinds["printed"] || man["form_status"] != "researched_unverified" {
		t.Fatalf("outputs %v manifest %v", kinds, man)
	}
}
