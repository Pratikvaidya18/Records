// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package returnsout

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkbenchSchemaMatchesTemplates(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "formats", "returns_karma_v0.9", "SOURCE_MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man struct {
		Files []struct{ Path, SHA256 string } `json:"files"`
	}
	if err := json.Unmarshal(b, &man); err != nil {
		t.Fatal(err)
	}
	sha := map[string]string{}
	for _, f := range man.Files {
		sha[f.Path] = f.SHA256
	}
	ids := WorkbenchFormIDs()
	if len(ids) != 12 {
		t.Fatalf("forms %v", ids)
	}
	for _, id := range ids {
		f, _ := WorkbenchForm(id)
		if sha[f.Path] != f.SHA256 {
			t.Errorf("%s: schema sha %s, manifest %s (rebuild with workbench_schema_gen.py)", id, f.SHA256, sha[f.Path])
		}
		if f.Supported && len(f.Fields) == 0 {
			t.Errorf("%s supported without fields", id)
		}
	}
	clra, _ := WorkbenchForm("C-L-CLRA-XXIV")
	want := map[string]string{"E8": "Name and address of the contractor", "A24": "8. Number of mandays worked by- — Men", "E27": "9. Amount of wages paid — Total"}
	for _, f := range clra.Fields {
		if w, ok := want[f.ID]; ok && f.Label != w {
			t.Errorf("CLRA XXIV %s label %q, want %q", f.ID, f.Label, w)
		}
		delete(want, f.ID)
	}
	if len(want) != 0 {
		t.Errorf("CLRA XXIV fields missing: %v", want)
	}
	bonus, _ := WorkbenchForm("C-L-BONUS-D")
	if len(bonus.Tables) != 1 || bonus.Tables[0].StartRow != 14 || len(bonus.Tables[0].Columns) != 7 {
		t.Fatalf("Bonus D table %+v", bonus.Tables)
	}
}

func TestWorkbenchInlineAndCells(t *testing.T) {
	for _, c := range [][3]string{
		{"Half year ending…………….", "30-06-2026", "Half year ending 30-06-2026"},
		{"FOR THE YEAR …….ENDING 31st December.", "2025", "FOR THE YEAR 2025 ENDING 31st December."},
		{"Place:", "Hosur", "Place: Hosur"},
	} {
		if got := InlineText(c[0], c[1]); got != c[2] && got != c[2]+" " {
			t.Errorf("InlineText(%q) = %q, want %q", c[0], got, c[2])
		}
	}
	bonus, _ := WorkbenchForm("C-L-BONUS-D")
	cells, tables := WorkbenchCells(bonus, map[string]string{"E10": " 3 ", "A4": "31-03-2025", "E11": ""},
		map[string][][]string{"T14": {{"100", "", "8.33", "100", "15-10-2025", "Yes", ""}}})
	got := map[string]string{}
	for _, c := range cells {
		got[c.Cell] = c.Value
	}
	if got["E10"] != "3" || got["A4"] != "Annual Return – Bonus paid to employees for the accounting year ending on the 31-03-2025" || len(got) != 2 {
		t.Fatalf("cells %v", got)
	}
	if len(tables) != 1 || tables[0].StartRow != 14 || tables[0].Rows[0][3] != "100" || tables[0].Columns[6] != 7 {
		t.Fatalf("tables %+v", tables)
	}
}
