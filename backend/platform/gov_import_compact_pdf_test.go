// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// E-01 (staging 886d337): a compact bordered table printed by a browser puts
// its cells only a few points apart, so the layout text (pdftotext -layout)
// separates them with one space, like the words of a heading. The import
// merged the heading line into one cell and suggested the last data row as
// the heading row. The word positions give the real cells.

var e01Heads = []string{"Sl. No.", "Employee Code", "Name of Employee", "Father's Name", "Designation", "Date of Joining", "Days Worked", "Basic Wages", "Overtime", "Gross Wages", "Signature"}

func TestE01CompactTableCellsFromWordPositions(t *testing.T) {
	// Word boxes measured on the staging sample (Chrome print, 14.6 pt boxes):
	// 2.1 pt between the words of a heading, 7.5 pt between its cells.
	type wb struct {
		x0, x1 float64
		t      string
	}
	box := func(y float64, w ...wb) []govPDFWord {
		var out []govPDFWord
		for _, x := range w {
			out = append(out, govPDFWord{x0: x.x0, x1: x.x1, y0: y, y1: y + 14.6, text: x.t})
		}
		return out
	}
	var ws []govPDFWord
	ws = append(ws, govPDFWord{x0: 6, x1: 240.8, y0: -3.1, y1: 32, text: "STRESS-886D337-Template"}, govPDFWord{x0: 245.8, x1: 317.8, y0: -3.1, y1: 32, text: "Register"})
	ws = append(ws, govPDFWord{x0: 6, x1: 38, y0: 35.4, y1: 58.8, text: "Name"}, govPDFWord{x0: 41.3, x1: 51.4, y0: 35.4, y1: 58.8, text: "of"}, govPDFWord{x0: 54.7, x1: 132, y0: 35.4, y1: 58.8, text: "establishment:"})
	ws = append(ws, box(68.1,
		wb{10.5, 19.7, "Sl."}, wb{21.8, 33.8, "No."}, wb{41.3, 76.8, "Employee"}, wb{78.9, 97.6, "Code"},
		wb{105.1, 125.5, "Name"}, wb{127.6, 134.7, "of"}, wb{136.8, 172.2, "Employee"}, wb{180.2, 209, "Father's"}, wb{211.1, 231.5, "Name"},
		wb{242.8, 285.7, "Designation"}, wb{296.6, 312.8, "Date"}, wb{314.9, 322, "of"}, wb{324.1, 350.8, "Joining"},
		wb{358.3, 376.2, "Days"}, wb{378.3, 405.6, "Worked"}, wb{413.2, 433.2, "Basic"}, wb{435.3, 459.1, "Wages"},
		wb{466.7, 499.2, "Overtime"}, wb{506.7, 528.3, "Gross"}, wb{530.4, 554.3, "Wages"}, wb{561.8, 596.4, "Signature"})...)
	ws = append(ws, box(83.8,
		wb{10.5, 14.7, "1"}, wb{41.3, 65.4, "AV-001"}, wb{105.1, 121, "Tony"}, wb{123, 140.5, "Stark"}, wb{179.7, 205.6, "Howard"}, wb{207.7, 225.2, "Stark"},
		wb{239.5, 257, "Chief"}, wb{259.1, 289.1, "Engineer"}, wb{296.6, 335, "2008-05-02"}, wb{358.3, 366.6, "26"}, wb{413.2, 434, "95000"}, wb{466.7, 470.8, "0"}, wb{506.7, 527.5, "95000"})...)
	ws = append(ws, box(99.6,
		wb{10.5, 14.7, "2"}, wb{41.3, 67.2, "DC-002"}, wb{105.1, 124.7, "Bruce"}, wb{126.8, 149.9, "Wayne"}, wb{179.7, 206.8, "Thomas"}, wb{208.9, 232, "Wayne"},
		wb{239.5, 264.1, "Analyst"}, wb{296.6, 335, "2005-06-15"}, wb{358.3, 366.6, "25"}, wb{413.2, 434, "88000"}, wb{466.7, 483.3, "1200"}, wb{506.7, 527.5, "89200"})...)
	// the layout text, one space everywhere: what staging 886d337 read
	layout := "STRESS-886D337-Template Register of Wages\nName of establishment: Marvel\n" + strings.Join(e01Heads, " ") + "\n1 AV-001 Tony Stark Howard Stark Chief Engineer 2008-05-02 26 95000 0 95000\n2 DC-002 Bruce Wayne Thomas Wayne Analyst 2005-06-15 25 88000 1200 89200\n"
	origT, origW := govPDFText, govPDFWordBoxes
	govPDFText = func(context.Context, []byte) (string, error) { return layout, nil }
	govPDFWordBoxes = func(context.Context, []byte) ([]govPDFWord, error) { return ws, nil }
	defer func() { govPDFText, govPDFWordBoxes = origT, origW }()

	book, err := readPDFTable(context.Background(), []byte("%PDF-1.4"))
	if err != nil {
		t.Fatal(err)
	}
	rows := book.Sheets["Table 1"]
	if hr := govGuessHeadingRow(rows); hr != 3 {
		t.Fatalf("suggested heading row %d, want 3 (the heading line)", hr)
	}
	var got []string
	for _, c := range rows[2] {
		got = append(got, c.V)
	}
	if strings.Join(got, "|") != strings.Join(e01Heads, "|") {
		t.Fatalf("heading cells %q, want %q", got, e01Heads)
	}
	if len(rows[3]) != len(e01Heads) || rows[3][1].V != "AV-001" || rows[3][2].V != "Tony Stark" || rows[3][9].V != "95000" {
		t.Fatalf("data row not split into the heading's columns: %+v", rows[3])
	}
	if rows[4][8].V != "1200" || rows[4][4].V != "Analyst" {
		t.Fatalf("second data row: %+v", rows[4])
	}
	// a lone wide-spaced line with no table under it is not a heading line
	if n, _, _ := readPDFTableByPosition([]govPDFWord{
		{x0: 10, x1: 50, y0: 0, y1: 14, text: "This"}, {x0: 70, x1: 90, y0: 0, y1: 14, text: "is"}, {x0: 110, x1: 130, y0: 0, y1: 14, text: "a"}, {x0: 150, x1: 200, y0: 0, y1: 14, text: "note"},
	}); n != 0 {
		t.Fatalf("a lone sentence was read as %d table headings", n)
	}
}

// The staging sample itself (Chrome print of an 11-column bordered table) and
// its wider-spaced twin through the real pdftotext.
func TestE01CompactTablePDFFromStaging(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	// the compact table (11 headings on row 3) and its wider-spaced twin
	// (no establishment line: headings on row 2), which already imported.
	for _, tc := range []struct {
		file string
		row  int
	}{{"testdata/e01-compact-table.pdf", 3}, {"testdata/e01-wide-table.pdf", 2}} {
		data, err := os.ReadFile(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		book, err := readPDFTable(context.Background(), data)
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		rows := book.Sheets["Table 1"]
		hr := govGuessHeadingRow(rows)
		if hr != tc.row {
			t.Fatalf("%s: suggested heading row %d, want %d: %+v", tc.file, hr, tc.row, rows)
		}
		if len(rows[tc.row-1]) < 10 {
			t.Fatalf("%s: heading line has %d cells, want 10 or more", tc.file, len(rows[tc.row-1]))
		}
		var heads []string
		for _, c := range rows[tc.row-1] {
			heads = append(heads, c.V)
		}
		if h := strings.Join(heads, "|"); !strings.Contains(h, "Signature") || (tc.row == 3 && (!strings.Contains(h, "Employee Code") || !strings.Contains(h, "Gross Wages"))) {
			t.Fatalf("%s: headings %q", tc.file, heads)
		}
		if !strings.Contains(fmt.Sprint(rows[tc.row]), "Tony Stark") {
			t.Fatalf("%s: first data row %+v", tc.file, rows[tc.row])
		}
	}
}

func TestE01CompactPDFCreatesElevenColumnDraft(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	data, err := os.ReadFile("testdata/e01-compact-table.pdf")
	if err != nil {
		t.Fatal(err)
	}
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	r := govImportUpload(author, "compact.pdf", data, nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), "\"heading_row\":3") {
		t.Fatalf("pdf list: %d %s", r.Status, r.Body)
	}
	r = govImportUpload(author, "compact.pdf", data, map[string]string{"sheet": "Table 1", "heading_row": "3"})
	var l layoutResp
	decodeInto(t, r, &l)
	if r.Status != 201 || len(l.Draft.Entry.Columns) != 11 {
		t.Fatalf("pdf create from row 3: %d, %d columns: %s", r.Status, len(l.Draft.Entry.Columns), r.Body)
	}
	if l.Draft.Entry.Columns[1].Binding != "emp.code" || l.Draft.Entry.Columns[2].Binding != "emp.name" {
		t.Fatalf("suggested bindings: %+v", l.Draft.Entry.Columns[:3])
	}
}
