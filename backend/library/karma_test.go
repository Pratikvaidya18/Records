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
	sd, err := parseStateDrafts(stateDraftsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if c.Len() != own.Len()+k.Len()+len(sd.Formats) {
		t.Fatalf("merged %d, want %d + %d + %d (state drafts)", c.Len(), own.Len(), k.Len(), len(sd.Formats))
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
		// A sheet rebuilt from the state's Gazette (tools/catalogue/state_final_forms.py)
		// carries the verified status instead and says so in its first note.
		gazette := len(e.Notes) > 0 && strings.HasPrefix(e.Notes[0], "State final rules, verified against the Gazette text: ")
		// A state set cloned from the Central sheet with the same items
		// (tools/catalogue/state_wage_sets.py) keeps the Central source path.
		state := (strings.Contains(rel, "/State/") || gazette && e.State != "Central") && e.Regime == "labour_code"
		if state != (e.RulesStatus != "") || state && !gazette && !strings.HasSuffix(rel, "_registers_forms_"+e.RulesStatus+".xlsx") {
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
		if stateClone(e) {
			continue // not a pack sheet: built from the state Gazette over the Central layout
		}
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

// Bindings added for the Karma pack (Labour Code and old-law registers):
// spot checks of the rebuilt catalogue against the printed headings.
func TestKarmaKeyBindings(t *testing.T) {
	byID := map[string]workforce.FormatEntry{}
	for _, e := range karmaEntries(t) {
		byID[e.ID] = e
	}
	want := map[string]map[string]string{
		"karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine": {
			"c02": "emp.code", "c06": "month.wage_period_kind", "c07": "calc.period_from_to", "c08": "month.days_worked",
			"c10": "rate.basic", "c11": "rate.da", "c12": "rate.allowances", "c15": "calc.allowances", "c17": "month.gross",
			"c20": "deduct.society", "c22": "deduct.insurance", "c24": "deduct.fines", "c25": "deduct.damage", "c29": "month.payment_date",
			"c30": "month.payment_ref", "c31": "event.fines.particulars_date", "c33": "event.damages.particulars"},
		"karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll": {
			"c05": "month.shift", "c07": "att.in:1", "c08": "att.out:1", "c68": "att.out:31", "c70": "month.ot_hours", "c71": "month.tour_details"},
		"karma-lc-central-code-ss-xxii-register-of-women-employees": {
			"c01": "loc.name", "c04": "emp.esi_no", "c07": "mat.laid_off", "c08": "mat.notice_date", "c16": "mat.bonus", "c17": "mat.leave_s9",
			"c18": "mat.leave_s10", "c23": "blank_by_design"},
		"karma-ol-central-bonus-c-form-c-register-of-details-of-bonus": {
			"c01": "calc.serial", "c04": "calc.year_salary_wage", "c05": "calc.year_days_worked", "c06": "bonus.eligible", "c07": "bonus.percentage",
			"c08": "bonus.amount", "c09": "bonus.payment_date"},
		"karma-ol-central-ismw-a-eoc-form-a-register-of-migrant-workmen": {
			"c06": "emp.home_state", "c07": "emp.home_district", "c09": "emp.address", "c12": "emp.recruitment_date", "c13": "calc.displacement_paid",
			"c14": "emp.displacement_allowance", "c15": "calc.journey_paid", "c16": "emp.journey_allowance"},
		"karma-ol-central-ismw-xi-form-xi-displacement-allowance-register": {"c04": "calc.home_state_district", "c09": "emp.displacement_paid_date"},
		"karma-ol-central-eoc-c-format-of-register-of-loan-recoveries":     {"c03": "event.recoveries.type", "c06": "event.recoveries.amount", "c07": "blank_by_design"},
	}
	for id, cols := range want {
		e, ok := byID[id]
		if !ok {
			t.Errorf("no entry %s", id)
			continue
		}
		got := map[string]string{}
		for _, c := range e.Columns {
			got[c.Key] = c.Binding
		}
		for k, b := range cols {
			if got[k] != b {
				t.Errorf("%s %s = %q, want %q", id, k, got[k], b)
			}
		}
	}
	// Bonus registers never bind a single wage month's facts.
	for _, e := range byID {
		if e.ActCode != "bonus" {
			continue
		}
		for _, c := range e.Columns {
			if strings.HasPrefix(c.Binding, "month.") || strings.HasPrefix(c.Binding, "earn.") || strings.HasPrefix(c.Binding, "deduct.") {
				t.Errorf("%s %s bound to monthly fact %s", e.ID, c.Key, c.Binding)
			}
		}
	}
}

// stateClone reports a state sheet built from the state's Gazette over the
// layout of the Central pack sheet with the same items
// (tools/catalogue/state_wage_sets.py). It is not one of the pack's sheets.
func stateClone(e workforce.FormatEntry) bool {
	if len(e.Notes) == 0 || !strings.HasPrefix(e.Notes[0], "State final rules, verified against the Gazette text: ") {
		return false
	}
	if e.State != "Central" && strings.Contains(e.Source.Path, "/Central/") {
		return true
	}
	// Built from the Gazette text over a state's own pack sheet
	// (state_drafts.v1.json formats).
	sd, err := parseStateDrafts(stateDraftsJSON)
	if err != nil {
		return false
	}
	for _, f := range sd.Formats {
		if f.ID == e.ID {
			return true
		}
	}
	return false
}
