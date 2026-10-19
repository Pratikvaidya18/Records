package library

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"interim-registers/workforce"
)

const karmaDir = "../../formats/karma_registers_v1/"

func karmaEntries(t *testing.T) []workforce.FormatEntry {
	t.Helper()
	var out []workforce.FormatEntry
	for _, e := range mustLoad(t).All() {
		if e.Source.Origin == KarmaOrigin {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		t.Fatal("no karma_pack_v1 entries loaded")
	}
	return out
}

func TestKarmaMergedWithOwnerCatalogue(t *testing.T) {
	c := mustLoad(t)
	own, err := Parse(catalogueJSON)
	if err != nil {
		t.Fatal(err)
	}
	k, err := Parse(karmaJSON)
	if err != nil {
		t.Fatal(err)
	}
	if c.Len() != own.Len()+k.Len() {
		t.Fatalf("merged %d, want %d + %d", c.Len(), own.Len(), k.Len())
	}
	for _, e := range own.All() {
		if got, ok := c.Get(e.ID); !ok || got.Source.Origin != "owner_supplied" {
			t.Fatalf("owner entry %s lost in merge", e.ID)
		}
	}
}

func TestKarmaEntriesShape(t *testing.T) {
	for _, e := range karmaEntries(t) {
		rel := strings.TrimPrefix(e.Source.Path, "karma_registers_v1/")
		wantRegime := map[bool]string{true: "pre_code", false: "labour_code"}[strings.HasPrefix(rel, "01_Old_Laws_upto_20-11-2025/")]
		switch {
		case !strings.HasPrefix(e.Source.Path, "karma_registers_v1/"):
			t.Errorf("%s: source path %q", e.ID, e.Source.Path)
		case e.Regime != wantRegime:
			t.Errorf("%s: regime %s, want %s", e.ID, e.Regime, wantRegime)
		case e.Status != "source_format" || e.Source.Type != "xlsx" || e.Source.Sheet == "":
			t.Errorf("%s: status/type/sheet %q/%q/%q", e.ID, e.Status, e.Source.Type, e.Source.Sheet)
		case e.SourceStatus == "" || e.Preferred == nil:
			t.Errorf("%s: source_status %q, preferred %v", e.ID, e.SourceStatus, e.Preferred)
		case e.DataStartRow <= 0 || len(e.Columns) == 0:
			t.Errorf("%s: data_start_row %d, %d columns", e.ID, e.DataStartRow, len(e.Columns))
		case e.Regime == "pre_code" && e.ValidTo != "2025-11-20":
			t.Errorf("%s: old-law valid_to %q", e.ID, e.ValidTo)
		}
		// rules_status only on state Labour Code files, verbatim from the file name.
		state := strings.Contains(rel, "/State/") && e.Regime == "labour_code"
		if state != (e.RulesStatus != "") || state && !strings.HasSuffix(rel, "_registers_forms_"+e.RulesStatus+".xlsx") {
			t.Errorf("%s: rules_status %q for %s", e.ID, e.RulesStatus, rel)
		}
		for _, col := range e.Columns {
			if col.Col <= 0 || col.Cell == "" && col.Label != "" {
				t.Errorf("%s: column %s has no source cell/col (template fill needs both)", e.ID, col.Key)
			}
		}
		for _, h := range e.HeaderFields {
			if h.Cell == "" {
				t.Errorf("%s: header %q has no cell", e.ID, h.Label)
			}
		}
	}
}

func TestKarmaSourceHashesMatchManifest(t *testing.T) {
	raw, err := os.ReadFile(karmaDir + "SOURCE_MANIFEST.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, f := range m.Files {
		b, err := os.ReadFile(karmaDir + f.Path)
		if err != nil {
			t.Fatal(err)
		}
		if s := sha256.Sum256(b); hex.EncodeToString(s[:]) != f.SHA256 {
			t.Errorf("%s: file bytes do not match the manifest", f.Path)
		}
		if strings.HasSuffix(f.Path, ".xlsm") || strings.HasSuffix(f.Path, ".bas") || strings.Contains(f.Path, "_REVIEW_QUEUE") || strings.Contains(f.Path, "_QA") {
			t.Errorf("%s: excluded file type copied", f.Path)
		}
		want["karma_registers_v1/"+f.Path] = f.SHA256
	}
	covered := map[string]bool{}
	for _, e := range karmaEntries(t) {
		if sha, ok := want[e.Source.Path]; !ok || sha != e.Source.SHA256 {
			t.Errorf("%s: source %s sha %s not in manifest", e.ID, e.Source.Path, e.Source.SHA256)
		}
		covered[e.Source.Path] = true
	}
	for p := range want {
		if !covered[p] && !strings.HasSuffix(p, "/INDEX.xlsx") {
			t.Errorf("manifest workbook %s has no catalogue entry", p)
		}
	}
}

// indexRows reads the INDEX sheet of INDEX.xlsx (shared strings only): one map
// per data row keyed by the header row.
func indexRows(t *testing.T) []map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(karmaDir + "INDEX.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	read := func(name string) []byte {
		for _, f := range zr.File {
			if f.Name == name {
				rc, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				defer rc.Close()
				b, err := io.ReadAll(rc)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
		}
		t.Fatalf("INDEX.xlsx: %s missing", name)
		return nil
	}
	var sst struct {
		SI []struct {
			T string `xml:"t"`
			R []struct {
				T string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	if err := xml.Unmarshal(read("xl/sharedStrings.xml"), &sst); err != nil {
		t.Fatal(err)
	}
	strs := make([]string, len(sst.SI))
	for i, si := range sst.SI {
		s := si.T
		for _, r := range si.R {
			s += r.T
		}
		strs[i] = s
	}
	var ws struct {
		Rows []struct {
			C []struct {
				R string `xml:"r,attr"`
				T string `xml:"t,attr"`
				V string `xml:"v"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(read("xl/worksheets/sheet1.xml"), &ws); err != nil {
		t.Fatal(err)
	}
	var hdr map[string]string // column letter -> header
	var out []map[string]string
	for _, row := range ws.Rows {
		vals := map[string]string{}
		for _, c := range row.C {
			col := strings.TrimRight(c.R, "0123456789")
			v := c.V
			if c.T == "s" {
				n, _ := strconv.Atoi(v)
				v = strs[n]
			}
			vals[col] = v
		}
		if hdr == nil {
			if vals["A"] == "Workbook (relative path)" {
				hdr = vals
			}
			continue
		}
		if vals["A"] == "" {
			continue
		}
		m := map[string]string{}
		for col, h := range hdr {
			m[h] = vals[col]
		}
		out = append(out, m)
	}
	if len(out) < 2000 {
		t.Fatalf("INDEX rows = %d", len(out))
	}
	return out
}

// The number of entries per regime and per jurisdiction matches INDEX.xlsx
// for the workbooks present in the repository.
func TestKarmaCountsMatchIndex(t *testing.T) {
	entries := karmaEntries(t)
	present := map[string]bool{}
	gotRegime, gotState, gotSheet := map[string]int{}, map[string]int{}, map[string]bool{}
	for _, e := range entries {
		rel := strings.TrimPrefix(e.Source.Path, "karma_registers_v1/")
		present[rel] = true
		gotRegime[e.Regime]++
		gotState[e.State]++
		gotSheet[rel+"\x00"+e.Source.Sheet] = true
	}
	canon := map[string]string{"Delhi": "New Delhi", "Central (generic, Karma)": "Central"}
	wantRegime, wantState := map[string]int{}, map[string]int{}
	for _, r := range indexRows(t) {
		wb := r["Workbook (relative path)"]
		if !present[wb] {
			continue
		}
		reg := map[string]string{"Old law": "pre_code", "Labour Code": "labour_code"}[r["Regime"]]
		if reg == "" {
			t.Fatalf("INDEX regime %q", r["Regime"])
		}
		wantRegime[reg]++
		j := r["Jurisdiction"]
		if c, ok := canon[j]; ok {
			j = c
		}
		wantState[j]++
		if !gotSheet[wb+"\x00"+r["Sheet"]] {
			t.Errorf("INDEX sheet %s / %s not catalogued", wb, r["Sheet"])
		}
	}
	for _, m := range []struct {
		name      string
		got, want map[string]int
	}{{"regime", gotRegime, wantRegime}, {"jurisdiction", gotState, wantState}} {
		if len(m.got) != len(m.want) {
			t.Errorf("%s keys: got %v, want %v", m.name, m.got, m.want)
		}
		for k, w := range m.want {
			if m.got[k] != w {
				t.Errorf("%s %s: %d entries, INDEX %d", m.name, k, m.got[k], w)
			}
		}
	}
	if gotRegime["labour_code"] != 208 || gotRegime["pre_code"] < 61 {
		t.Errorf("regime counts %v", gotRegime)
	}
}

// Old-law pack sheets print "1 In"/"1 Out" time columns: these must never be
// taken for attendance day columns (TestDayColumnsContiguous covers order).
func TestKarmaTimeColumnsNotDays(t *testing.T) {
	n := 0
	for _, e := range karmaEntries(t) {
		for _, col := range e.Columns {
			if strings.HasSuffix(col.Label, " In") || strings.HasSuffix(col.Label, " Out") {
				n++
				if strings.HasPrefix(col.Binding, "att.day:") {
					t.Errorf("%s %s %q bound as a day", e.ID, col.Key, col.Label)
				}
			}
		}
	}
	if n == 0 {
		t.Error("expected In/Out time columns in the pack's attendance registers")
	}
}
