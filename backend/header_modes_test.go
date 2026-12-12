package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
)

func modeRequest(d *SourceDiscovery, sel HeaderSelection) SelectionRequest {
	return SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: sheetBindings(d), Confirmed: true, Tables: []HeaderSelection{sel}}
}
func noHeader(end, columns int) HeaderSelection {
	return HeaderSelection{SheetID: "sheet-1", HeaderMode: "none", FirstDataRow: 1, LastDataRow: end, FirstColumn: 1, LastColumn: columns}
}
func multiHeader(rows []int, end int) HeaderSelection {
	return HeaderSelection{SheetID: "sheet-1", HeaderMode: "multi", HeaderRows: rows, FirstDataRow: rows[len(rows)-1] + 1, LastDataRow: end, FirstColumn: 1, LastColumn: 3, Composition: &HeaderComposition{Confirmed: true, Reason: "Source owner reviewed each component, including blanks", Labels: map[string]string{"column_1": "Employee ID", "column_2": "Basic", "column_3": "Allowance"}}}
}
func modesXLSX(t *testing.T, rows [][]string, merge bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	parts := map[string]string{"xl/workbook.xml": `<workbook xmlns:r="urn:r"><sheets><sheet name="Payroll" r:id="s"/></sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="s" Target="worksheets/sheet1.xml"/></Relationships>`}
	var sh strings.Builder
	sh.WriteString(`<worksheet><sheetData>`)
	for r, row := range rows {
		fmt.Fprintf(&sh, `<row r="%d">`, r+1)
		for c, v := range row {
			if v == "" {
				continue
			}
			var escaped bytes.Buffer
			xml.EscapeText(&escaped, []byte(v))
			fmt.Fprintf(&sh, `<c r="%c%d" t="inlineStr"><is><t>%s</t></is></c>`, 'A'+c, r+1, escaped.String())
		}
		sh.WriteString(`</row>`)
	}
	sh.WriteString(`</sheetData>`)
	if merge {
		sh.WriteString(`<mergeCells><mergeCell ref="A1:C1"/></mergeCells>`)
	}
	sh.WriteString(`</worksheet>`)
	parts["xl/worksheets/sheet1.xml"] = sh.String()
	for name, data := range parts {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(data)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func TestHeaderModesNoHeaderCSVAndXLSX(t *testing.T) {
	for _, kind := range []string{"csv", "xlsx"} {
		t.Run(kind, func(t *testing.T) {
			raw := []byte("001,Alice,100\n002,Bob,200\n")
			if kind == "xlsx" {
				raw = modesXLSX(t, [][]string{{"001", "Alice", "100"}, {"002", "Bob", "200"}}, false)
			}
			d, e := discoverSource("source."+kind, raw, nil)
			if e != nil {
				t.Fatal(e)
			}
			req := modeRequest(d, noHeader(2, 3))
			out, e := confirmSource(d, req)
			if e != nil {
				t.Fatal(e)
			}
			tab := out[0].Table
			if len(tab.Rows) != 2 || tab.Rows[0].RowNumber != 1 || tab.Rows[0].Values["column_1"] != "001" || tab.SourceColumns[0].Label != "" || len(tab.SourceColumns[0].RawHeaders) != 0 {
				t.Fatalf("lost first record/raw identity: %+v", tab)
			}
			if tab.Formats != nil {
				if ev, ok := tab.Formats.Cells["1:1"]; !ok || ev.CellType != "inlineStr" {
					t.Fatal("first row format missing")
				}
			}
			if profileFamily("demo", tab) != "" {
				t.Fatal("positional semantics made reusable")
			}
			req.Tables[0].FirstDataRow = 2
			if _, e = confirmSource(d, req); e == nil {
				t.Fatal("first record silently dropped")
			}
			req = modeRequest(d, noHeader(2, 3))
			req.Tables = append(req.Tables, req.Tables[0])
			if _, e = confirmSource(d, req); e == nil {
				t.Fatal("overlap allowed")
			}
			req = modeRequest(d, noHeader(2, 3))
			req.GridHash = "stale"
			if _, e = confirmSource(d, req); e == nil {
				t.Fatal("stale grid allowed")
			}
		})
	}
}
func TestHeaderModesMultiRawBlankDuplicateAndPeriodTitle(t *testing.T) {
	for _, n := range []int{2, 3} {
		for _, kind := range []string{"csv", "xlsx"} {
			t.Run(fmt.Sprintf("%s-%d", kind, n), func(t *testing.T) {
				rows := [][]string{{"September 2026 payroll", "", ""}, {"ID", "Amount", "Amount"}, {"001", "100", "20"}}
				if n == 3 {
					rows = [][]string{{"September 2026 payroll", "", ""}, {"Identity", "Pay", "Pay"}, {"ID", "Amount", "Amount"}, {"001", "100", "20"}}
				}
				var raw []byte
				if kind == "xlsx" {
					raw = modesXLSX(t, rows, true)
				} else {
					for _, r := range rows {
						raw = append(raw, []byte(strings.Join(r, ",")+"\n")...)
					}
				}
				d, e := discoverSource("source."+kind, raw, nil)
				if e != nil {
					t.Fatal(e)
				}
				hrs := []int{1, 2}
				if n == 3 {
					hrs = append(hrs, 3)
				}
				req := modeRequest(d, multiHeader(hrs, n+1))
				out, e := confirmSource(d, req)
				if e != nil {
					t.Fatal(e)
				}
				tab := out[0].Table
				if len(tab.Rows) != 1 || tab.Rows[0].RowNumber != n+1 || len(tab.SourceColumns[1].RawHeaders) != n || tab.SourceColumns[1].RawHeaders[0].Value != "" || tab.SourceColumns[2].RawHeaders[n-1].Value != "Amount" || tab.SourceColumns[2].RawHeaders[n-1].Column != 3 {
					t.Fatal("raw blanks/duplicates/coordinates lost")
				}
				if tab.SourceColumns[1].Label != "Basic" {
					t.Fatal("composition ignored")
				}
				req.Tables[0].Composition.Confirmed = false
				if _, e = confirmSource(d, req); e == nil {
					t.Fatal("unreviewed composition allowed")
				}
			})
		}
	}
}
func TestHeaderModesRejectInvalidStructuresAndUnaccountedCells(t *testing.T) {
	d := discoverCSV(t, "Period,,\nID,Pay,Pay\n001,100,20\nTotal,100,20\n")
	good := multiHeader([]int{1, 2}, 4)
	req := modeRequest(d, good)
	if _, e := confirmSource(d, req); e == nil || !strings.Contains(e.Error(), "total/footer") {
		t.Fatal(e)
	}
	req.ExcludedRows = []ExcludedSourceRow{{"sheet-1", 4, "source control total"}}
	if _, e := confirmSource(d, req); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*HeaderSelection){func(s *HeaderSelection) { s.HeaderMode = "auto" }, func(s *HeaderSelection) { s.HeaderRow = 1 }, func(s *HeaderSelection) { s.HeaderRows = []int{2, 1} }, func(s *HeaderSelection) { s.HeaderRows = []int{1, 1} }, func(s *HeaderSelection) { s.HeaderRows = []int{1, 2, 3, 4} }, func(s *HeaderSelection) { s.HeaderRows = []int{1, 3} }, func(s *HeaderSelection) { s.Composition = nil }, func(s *HeaderSelection) { s.LastColumn = 2 }} {
		s := multiHeader([]int{1, 2}, 4)
		mutate(&s)
		r := modeRequest(d, s)
		r.ExcludedRows = req.ExcludedRows
		if _, e := confirmSource(d, r); e == nil {
			t.Fatalf("invalid structure accepted %+v", s)
		}
	}
	// Titles between selected header rows are not silently absorbed.
	d = discoverCSV(t, "ID,Pay,Pay\nPeriod note,,\nCode,Basic,Extra\n001,100,20\n")
	req = modeRequest(d, multiHeader([]int{1, 3}, 4))
	if _, e := confirmSource(d, req); e == nil {
		t.Fatal("gap title silently discarded")
	}
	req.ExcludedRows = []ExcludedSourceRow{{"sheet-1", 2, "period note reviewed"}}
	if _, e := confirmSource(d, req); e != nil {
		t.Fatal(e)
	}
}
func TestHeaderModesProfileStructureAndReuse(t *testing.T) {
	setupIntake(t)
	makeTab := func(first string) Table {
		d := discoverCSV(t, first+",,\nID,Amount,Amount\n001,100,20\n")
		o, e := confirmSource(d, modeRequest(d, multiHeader([]int{1, 2}, 3)))
		if e != nil {
			t.Fatal(e)
		}
		return o[0].Table
	}
	original := makeTab("Pay")
	original.Mappings = map[string]string{"column_1": "employee_id", "column_2": "basic_wages", "column_3": "allowances"}
	b := &Batch{ID: "b", ClientID: "demo", Revision: 1}
	saveMappingProfile(b, &original)
	same := makeTab("Pay")
	suggestSavedProfiles("demo", &same)
	if len(same.ProfileSuggestions) != 1 || !same.ProfileSuggestions[0].ReviewRequired || same.Approved || len(same.Mappings) != 0 {
		t.Fatal("reviewed template failed or activated")
	}
	changed := makeTab("September Pay")
	suggestSavedProfiles("demo", &changed)
	if len(changed.ProfileSuggestions) != 0 || structuralSchemaFingerprint(changed) == structuralSchemaFingerprint(original) {
		t.Fatal("raw structure drift hidden")
	}
	single := same
	single.SourceSelection = &HeaderSelection{HeaderMode: "single", HeaderRow: 2}
	if profileFamily("demo", single) == profileFamily("demo", same) {
		t.Fatal("mode omitted")
	}
	ref := same.ProfileSuggestions[0].ProfileReference
	saveMappingProfile(b, &original)
	if validateProfileReference("demo", same, &ref) == nil {
		t.Fatal("stale profile accepted")
	}
}
func TestHeaderModesHTTPFirstRecordReplayAndRevision(t *testing.T) {
	setupIntake(t)
	in := discoverFixture(t, "001,Alice,100\n002,Bob,200\n")
	req := IntakeConfirmation{Version: 1, Confirmed: true, Sources: []IntakeSourceConfirmation{{SourceID: in.Sources[0].ID, Selection: modeRequest(in.Sources[0].Discovery, noHeader(2, 3))}}}
	stale := req
	stale.Version = 2
	if w := postConfirmation(in, "demo", stale); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := postConfirmation(in, "demo", req); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(store.Batches[in.BatchID].Tables[0].Rows) != 2 {
		t.Fatal("HTTP lost first record")
	}
	if w := postConfirmation(in, "demo", req); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	req.Sources[0].Selection.Tables[0].HeaderMode = "single"
	req.Sources[0].Selection.Tables[0].HeaderRow = 1
	req.Sources[0].Selection.Tables[0].FirstDataRow = 2
	if w := postConfirmation(in, "demo", req); w.Code != 409 {
		t.Fatal("changed mode replay", w.Code, w.Body.String())
	}
}

func TestHeaderModesSameCanonicalPipeline(t *testing.T) {
	for _, mode := range []string{"none", "single", "multi"} {
		t.Run(mode, func(t *testing.T) {
			raw := "001,Plant,30000,INR\n002,Plant,20000,INR\n"
			sel := noHeader(2, 4)
			if mode == "single" {
				raw = "ID,Site,Gross,Currency\n" + raw
				sel = HeaderSelection{SheetID: "sheet-1", HeaderMode: "single", HeaderRow: 1, FirstDataRow: 2, LastDataRow: 3, FirstColumn: 1, LastColumn: 4}
			}
			if mode == "multi" {
				raw = "Identity,Place,Pay,Unit\nID,Site,Gross,Currency\n" + raw
				sel = multiHeader([]int{1, 2}, 4)
				sel.LastColumn = 4
				sel.Composition.Labels = map[string]string{"column_1": "ID", "column_2": "Site", "column_3": "Gross", "column_4": "Currency"}
			}
			d := discoverCSV(t, raw)
			out, e := confirmSource(d, modeRequest(d, sel))
			if e != nil {
				t.Fatal(e)
			}
			tab := out[0].Table
			tab.Approved = true
			tab.Grain = "monthly"
			tab.Mappings = map[string]string{"column_1": "employee_id", "column_2": "establishment", "column_3": "gross_wages", "column_4": "currency"}
			b := &Batch{Period: "2026-09", Tables: []Table{tab}}
			validate(b)
			if len(b.Canonical) != 2 {
				t.Fatalf("first record lost in canonical pipeline: %+v", b.Findings)
			}
			total := 0.0
			for _, f := range b.Canonical {
				if f.Gross == nil {
					t.Fatal("gross missing")
				}
				total += *f.Gross
			}
			if total != 50000 {
				t.Fatal(total)
			}
			for _, f := range b.Findings {
				if f.Blocking {
					t.Fatal(f)
				}
			}
		})
	}
}
