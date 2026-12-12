package notices

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func packDir(t *testing.T) string {
	t.Helper()
	d := filepath.Join("..", "..", "formats", "notices_karma_v1.0")
	if _, err := os.Stat(d); err != nil {
		t.Skip("notices pack not present")
	}
	return d
}

func loadPack(t *testing.T) *Pack {
	t.Helper()
	p, err := LoadPack(packDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadPack(t *testing.T) {
	p := loadPack(t)
	if len(p.Items) != 39 {
		t.Fatalf("items = %d, want 39", len(p.Items))
	}
	versions := 0
	for _, it := range p.Items {
		versions += len(it.Languages)
		if it.Title == "" {
			t.Errorf("%s has no title", it.ID)
		}
	}
	if versions != 89 {
		t.Fatalf("language versions = %d, want 89", versions)
	}
	if got := p.Items["LC-CEN-SS-01"].TextStatus["hi"]; got != "Official text (from gazette scan; verify against gazette)" {
		t.Fatalf("text status verbatim: %q", got)
	}
	if !p.Items["LC-KA-OSH-01"].Draft || p.Items["LC-CEN-COW-01"].Draft || !p.Items["OL-CEN-MW-01"].OldLaw {
		t.Fatal("draft / old-law flags")
	}
	if len(p.Calendar.ForState("Karnataka")) == 0 || p.Calendar.ProvenanceStatus != "owner_supplied_unverified" {
		t.Fatal("calendar")
	}
}

// Every MERGEFIELD in every template maps to a source.
func TestFieldMappingCoverage(t *testing.T) {
	p := loadPack(t)
	all := map[string]bool{}
	for _, it := range p.Items {
		for _, tp := range it.Templates {
			for _, f := range tp.Fields {
				all[f] = true
				if _, ok := FieldSource(f); !ok {
					t.Errorf("%s: MERGEFIELD %s has no source", tp.Path, f)
				}
			}
		}
	}
	if len(all) < 300 {
		t.Fatalf("only %d distinct fields seen", len(all))
	}
}

func src(state, sphere string, headcount int, fields map[string]string, lists map[string][]map[string]string) Source {
	if fields == nil {
		fields = map[string]string{}
	}
	if sphere != "" {
		fields["sphere"] = sphere
	}
	return Source{OrgName: "Synthetic Org", Location: Location{ID: "loc_1", Name: "Site", Address: "1 Road", City: "City", State: state, PIN: "560001", Headcount: headcount},
		Data: Data{Fields: fields, Lists: lists}}
}

func ids(a Applicability) []string {
	var out []string
	for _, it := range a.Items {
		out = append(out, it.ItemID)
	}
	return out
}

func has(xs []string, s string) bool { return contains(xs, s) }

func TestApplicabilityRules(t *testing.T) {
	p := loadPack(t)
	decide := func(s Source, o Options) Applicability { return p.Decide(Resolve(s, p.Calendar), o) }

	// every establishment
	a := decide(src("Haryana", "", 4, nil, nil), Options{})
	if got := ids(a); len(got) != 2 || got[0] != "LC-CEN-COW-01" || got[1] != "GEN-ALL-HOL-01" {
		t.Fatalf("Haryana small: %v", got)
	}
	if !strings.Contains(strings.Join(a.Gaps, "|"), "Haryana: state-specific notices") {
		t.Fatalf("other-state gap missing: %v", a.Gaps)
	}
	langs := func(a Applicability, id string) []string {
		for _, it := range a.Items {
			if it.ItemID == id {
				var out []string
				for _, l := range it.Languages {
					out = append(out, l.Lang)
				}
				return out
			}
		}
		return nil
	}
	if l := langs(a, "LC-CEN-COW-01"); strings.Join(l, ",") != "en,hi" {
		t.Fatalf("COW-01 languages %v", l)
	}
	// POSH at 10+
	if !has(ids(decide(src("Haryana", "", 10, nil, nil), Options{})), "CA-CEN-POSH-01") || has(ids(decide(src("Haryana", "", 9, nil, nil), Options{})), "CA-CEN-POSH-01") {
		t.Fatal("POSH threshold")
	}
	// no headcount on the location: the dataset's active workers decide
	ds := src("Haryana", "", 0, nil, nil)
	for i := 0; i < 12; i++ {
		ds.DatasetWorkers = append(ds.DatasetWorkers, map[string]string{"name": fmt.Sprint("W", i)})
	}
	ds.DatasetRef = `"w" (ds_1)`
	if a := decide(ds, Options{}); !has(ids(a), "CA-CEN-POSH-01") || strings.Contains(strings.Join(a.Gaps, "|"), "number of employees not given") {
		t.Fatalf("POSH from dataset workers: %v %v", ids(a), a.Gaps)
	}
	// Central sphere
	cen := decide(src("Delhi", "Central", 350, map[string]string{"women_employed": "Yes", "include_old_law": "Yes", "clra_applicable": "Yes"},
		map[string][]map[string]string{"fines": {{"act_or_omission": "x"}}}), Options{})
	for _, id := range []string{"LC-CEN-COW-02", "LC-CEN-COW-03", "LC-CEN-OSH-01", "LC-CEN-OSH-02", "LC-CEN-OSH-03", "LC-CEN-SS-02", "LC-CEN-SS-01", "LC-CEN-IR-01", "OL-CEN-MW-01", "OL-CEN-CLRA-01", "CA-CEN-POSH-01"} {
		if !has(ids(cen), id) {
			t.Errorf("Central: %s missing (%v)", id, ids(cen))
		}
	}
	if has(ids(cen), "OL-CEN-ISMW-01") {
		t.Error("ISMW without ismw_applicable")
	}
	// fines only with rows; standing orders only at 300+; old law only opted in
	c2 := decide(src("Delhi", "Central", 299, nil, nil), Options{})
	if has(ids(c2), "LC-CEN-COW-02") || has(ids(c2), "LC-CEN-IR-01") || has(ids(c2), "OL-CEN-MW-01") || has(ids(c2), "LC-CEN-SS-01") {
		t.Fatalf("Central conditions: %v", ids(c2))
	}
	tr := true
	if !has(ids(decide(src("Delhi", "Central", 5, nil, nil), Options{IncludeOldLaw: &tr})), "OL-CEN-MW-01") {
		t.Fatal("include_old_law option")
	}
	// Maharashtra
	mh := decide(src("Maharashtra", "State", 12, map[string]string{"shift_working": "Yes"}, nil), Options{})
	for _, id := range []string{"LC-CEN-COW-01", "LC-ALL-COW-01", "GEN-ALL-HOL-01", "CA-CEN-POSH-01", "ST-MH-SE-01", "ST-MH-SE-02"} {
		if !has(ids(mh), id) {
			t.Errorf("MH: %s missing", id)
		}
	}
	if ids(mh)[1] != "LC-ALL-COW-01" {
		t.Errorf("regional s.50(2) notice should follow the national one: %v", ids(mh))
	}
	if l := langs(mh, "LC-ALL-COW-01"); strings.Join(l, ",") != "mr" {
		t.Errorf("MH regional %v", l)
	}
	if l := langs(mh, "GEN-ALL-HOL-01"); strings.Join(l, ",") != "en,hi,mr" {
		t.Errorf("MH holidays %v", l)
	}
	if has(ids(mh), "LC-MH-OSH-01") {
		t.Error("draft MH notice without opt-in")
	}
	if !has(ids(decide(src("Maharashtra", "State", 12, nil, nil), Options{IncludeDraft: &tr})), "LC-MH-OSH-02") {
		t.Error("draft opt-in")
	}
	// Tamil Nadu, Karnataka
	if !has(ids(decide(src("Tamil Nadu", "State", 5, nil, nil), Options{})), "ST-TN-SE-01") {
		t.Error("TN S&E")
	}
	ka := decide(src("Karnataka", "State", 5, nil, nil), Options{})
	if has(ids(ka), "LC-KA-OSH-01") || !has(ids(ka), "ST-KA-SE-01") || !strings.Contains(strings.Join(ka.Gaps, "|"), "Kannada Form P is an unofficial translation") {
		t.Errorf("KA: %v %v", ids(ka), ka.Gaps)
	}
	if l := langs(ka, "ST-KA-SE-01"); strings.Join(l, ",") != "en,kn" {
		t.Errorf("KA Form P language %v", l)
	}
	if !has(ids(decide(src("Karnataka", "State", 5, map[string]string{"include_draft_rule_notices": "Yes"}, nil), Options{})), "LC-KA-OSH-03") {
		t.Error("KA drafts via notice data")
	}
	// AP: state sphere only, Form XII with women
	ap := decide(src("Andhra Pradesh", "State", 5, map[string]string{"women_employed": "Yes"}, nil), Options{})
	for _, id := range []string{"LC-AP-OSH-01", "LC-AP-OSH-02", "LC-AP-OSH-03", "LC-AP-SS-01"} {
		if !has(ids(ap), id) {
			t.Errorf("AP %s", id)
		}
	}
	if has(ids(decide(src("Andhra Pradesh", "Central", 5, nil, nil), Options{})), "LC-AP-OSH-01") {
		t.Error("AP state items under Central sphere")
	}
	for st, want := range map[string][]string{"Uttar Pradesh": {"LC-UP-OSH-01", "LC-UP-OSH-02"}, "Rajasthan": {"LC-RJ-OSH-01", "LC-RJ-OSH-02"},
		"Gujarat": {"LC-GJ-OSH-01", "ST-GJ-SE-01"}, "Telangana": {"ST-TS-SE-01"}, "Ladakh": {"LC-LA-OSH-01"}, "Mizoram": {"LC-MZ-OSH-01"}} {
		got := ids(decide(src(st, "State", 5, nil, nil), Options{}))
		for _, id := range want {
			if !has(got, id) {
				t.Errorf("%s: %s missing (%v)", st, id, got)
			}
		}
	}
	// UP abstract: Hindi and English versions (state item)
	if l := langs(decide(src("Uttar Pradesh", "State", 5, nil, nil), Options{}), "LC-UP-OSH-01"); strings.Join(l, ",") != "hi,en" {
		t.Errorf("UP languages %v", l)
	}
	// every result carries a reason and the catalogue's text status, less the
	// library's origin label (printedTextStatus)
	for _, it := range mh.Items {
		if it.Reason == "" {
			t.Errorf("%s has no reason", it.ItemID)
		}
		for _, l := range it.Languages {
			if l.TextStatus != printedTextStatus(p.Items[it.ItemID].TextStatus[l.Lang]) || strings.Contains(strings.ToLower(l.TextStatus), "karma format of prescribed") {
				t.Errorf("%s %s text status %q", it.ItemID, l.Lang, l.TextStatus)
			}
		}
	}
	// language restriction is reported, not silently dropped
	r := decide(src("Maharashtra", "State", 5, nil, nil), Options{Languages: []string{"en"}})
	for _, it := range r.Items {
		for _, l := range it.Languages {
			if l.Lang != "en" && (l.Include || l.Skipped == "") {
				t.Errorf("%s %s should be skipped", it.ItemID, l.Lang)
			}
		}
	}
}

func TestStateHolidayNotices(t *testing.T) {
	p := loadPack(t)
	decide := func(s Source) Applicability { return p.Decide(Resolve(s, p.Calendar), Options{}) }
	gj := decide(src("Gujarat", "State", 8, nil, nil))
	if l := func() []string {
		for _, it := range gj.Items {
			if it.ItemID == "ST-GJ-SE-01" {
				var out []string
				for _, x := range it.Languages {
					if x.Include {
						out = append(out, x.Lang)
					}
				}
				return out
			}
		}
		return nil
	}(); strings.Join(l, ",") != "en,gu" || !strings.Contains(strings.Join(gj.Gaps, "|"), "Gujarati Form K is an unofficial translation") {
		t.Fatalf("GJ Form K %v %v", l, gj.Gaps)
	}
	ts := decide(src("Telangana", "State", 8, nil, nil))
	if !has(ids(ts), "ST-TS-SE-01") || has(ids(ts), "ST-KA-SE-01") || !strings.Contains(strings.Join(ts.Gaps, "|"), "Telugu Form XXIV is an unofficial translation") {
		t.Fatalf("TS %v %v", ids(ts), ts.Gaps)
	}
	if has(ids(decide(src("Maharashtra", "State", 8, nil, nil))), "ST-KA-SE-01") {
		t.Fatal("Karnataka Form P selected for Maharashtra")
	}
	type spec struct {
		id, state string
		lists     map[string][]map[string]string
		want      []string
	}
	for _, c := range []spec{
		{"ST-KA-SE-01", "Karnataka", map[string][]map[string]string{"rest_days": {{"employee_group": "All", "rest_day": "Sunday"}}},
			[]string{"FORM 'P'", "[See Rule 24(4)]", "Notice of Holiday", "Name or class of persons employed", "Day on which holiday is allowed", "All", "Sunday", "until further notice"}},
		{"ST-GJ-SE-01", "Gujarat", map[string][]map[string]string{"workers": {{"name": "Asha Synthetic", "designation": "Clerk", "weekly_holiday": "Sunday", "hours_from_to": "09:00 to 18:00"}}},
			[]string{"FORM-K", "(See rule 12)", "NOTICE OF WEEKLY HOLIDAY", "Name of worker", "Hours of Work from", "Asha Synthetic", "Clerk"}},
		{"ST-TS-SE-01", "Telangana", map[string][]map[string]string{"workers": {{"name": "Asha Synthetic", "weekly_holiday": "Sunday"}}},
			[]string{"FORM-XXIV", "[See Rule 29 (3)]", "Notice of Weekly Holiday", "Names of the employees", "Day on which holiday is allowed", "Asha Synthetic", "Sunday"}},
	} {
		_, tb, err := p.Template(c.id, "en")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := p.Template(c.id, "hi"); err == nil {
			t.Fatalf("%s has a language other than the English form", c.id)
		}
		s := src(c.state, "State", 8, map[string]string{"notice_date": "2026-12-09", "establishment_name": "Synthetic Works"}, c.lists)
		out, _, err := Fill(tb, MergeValues(Resolve(s, p.Calendar)), "Location: Site")
		if err != nil {
			t.Fatal(err)
		}
		x := docText(t, out)
		if strings.Contains(x, "Karma") || strings.Contains(x, "Source:") || strings.Contains(x, "MERGEFIELD") {
			t.Fatalf("%s printed a label or an unmerged field", c.id)
		}
		for _, want := range c.want {
			if !strings.Contains(x, want) {
				t.Errorf("%s lacks %q", c.id, want)
			}
		}
	}
}

func docText(t *testing.T, docx []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "word/") && strings.HasSuffix(f.Name, ".xml") {
			rc, _ := f.Open()
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(rc)
			rc.Close()
			b.WriteString(buf.String())
		}
	}
	return b.String()
}

func TestFillTemplate(t *testing.T) {
	p := loadPack(t)
	_, tb, err := p.Template("ST-MH-SE-01", "en")
	if err != nil {
		t.Fatal(err)
	}
	s := src("Maharashtra", "State", 12, map[string]string{"notice_date": "2026-10-19", "employer_or_manager_name": "R & D <Manager>"},
		map[string][]map[string]string{"workers": {{"name": "Asha", "designation": "Clerk"}, {"name": "Bala"}}})
	e := Resolve(s, p.Calendar)
	out, rep, err := Fill(tb, MergeValues(e), "Location: Site")
	if err != nil {
		t.Fatal(err)
	}
	x := docText(t, out)
	if strings.Contains(x, "MERGEFIELD") || regexp.MustCompile(`«[a-z_0-9]+»`).MatchString(x) {
		t.Fatal("fields left in the merged document")
	}
	for _, want := range []string{"R &amp; D &lt;Manager&gt;", ">Asha<", ">Clerk<", "19-10-2026", "Location: Site"} {
		if !strings.Contains(x, want) {
			t.Errorf("merged document lacks %q", want)
		}
	}
	// rows 3..10 have no data: their serial numbers are cleared
	if strings.Contains(x, ">10<") || strings.Contains(x, ">3</w:t>") {
		t.Error("serial numbers of blank rows were not cleared")
	}
	if !contains(rep.Blank, "workers_2_designation") || contains(rep.Blank, "workers_5_name") {
		t.Errorf("blank report %v", rep.Blank)
	}
	// more rows than the template: rows are added
	var many []map[string]string
	for i := 0; i < 13; i++ {
		many = append(many, map[string]string{"name": "W" + string(rune('A'+i))})
	}
	s.Data.Lists["workers"] = many
	out, rep, err = Fill(tb, MergeValues(Resolve(s, p.Calendar)), "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.RowsAdded["workers"] != 3 || !strings.Contains(docText(t, out), ">WM<") {
		t.Fatalf("rows added %v", rep.RowsAdded)
	}
}

// A complex field (fldChar begin/instrText/separate/end) is replaced too.
func TestFillComplexField(t *testing.T) {
	p := loadPack(t)
	_, tb, _ := p.Template("LC-CEN-COW-01", "en")
	parts, order, err := readZip(tb)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(parts["word/document.xml"])
	cx := `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> MERGEFIELD place \* MERGEFORMAT </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>«place»</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
	doc = strings.Replace(doc, "</w:body>", `<w:p><w:r><w:t xml:space="preserve">At </w:t></w:r>`+cx+`</w:p></w:body>`, 1)
	parts["word/document.xml"] = []byte(doc)
	tb2, _ := writeZip(parts, order)
	vals := MergeValues(Resolve(src("Maharashtra", "State", 5, nil, nil), p.Calendar))
	vals.Fields["place"] = "Pune"
	out, _, err := Fill(tb2, vals, "")
	if err != nil {
		t.Fatal(err)
	}
	x := docText(t, out)
	if !strings.Contains(x, "<w:rPr><w:b/></w:rPr><w:t xml:space=\"preserve\">Pune</w:t>") || strings.Contains(x, "instrText") {
		t.Fatal("complex field not merged")
	}
	// blank inline value prints a blank line, never placeholder text
	vals.Fields["place"] = ""
	out, _, err = Fill(tb2, vals, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(docText(t, out), "At </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t xml:space=\"preserve\">"+BlankLine) {
		t.Fatal("blank inline value is not a blank line")
	}
}

func TestPosterIsA3(t *testing.T) {
	p := loadPack(t)
	_, tb, _ := p.Template("LC-CEN-COW-01", "en")
	out, err := Poster(tb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(docText(t, out), `<w:pgSz w:w="16838" w:h="23811"/>`) {
		t.Fatal("not A3")
	}
}

func TestEngineRequiresPin(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if _, why := NewEngine(get, nil); why == nil || why.Field != "RECORDS_SOFFICE_PATH" {
		t.Fatalf("unset path: %v", why)
	}
	env["RECORDS_SOFFICE_PATH"] = "/bin/sh"
	if _, why := NewEngine(get, nil); why == nil || why.Field != "RECORDS_SOFFICE_SHA256" {
		t.Fatalf("unset pin: %v", why)
	}
	env["RECORDS_SOFFICE_SHA256"] = strings.Repeat("0", 64)
	if _, why := NewEngine(get, nil); why == nil || !strings.Contains(why.Message, "does not match") {
		t.Fatalf("wrong pin: %v", why)
	}
	env["RECORDS_SOFFICE_PATH"] = "relative/soffice"
	if _, why := NewEngine(get, nil); why == nil || !strings.Contains(why.Message, "absolute") {
		t.Fatalf("relative path: %v", why)
	}
}

// testEngine returns a pinned engine for the local LibreOffice, or skips.
func testEngine(t *testing.T) *Engine {
	t.Helper()
	bin := os.Getenv("RECORDS_SOFFICE_PATH")
	if bin == "" {
		bin = "/usr/lib/libreoffice/program/soffice.bin"
	}
	if _, err := os.Stat(bin); err != nil {
		t.Skip("LibreOffice not installed")
	}
	sum, err := hashFile(bin)
	if err != nil {
		t.Skip(err)
	}
	repoFonts, _ := filepath.Abs(filepath.Join("..", "render", "fonts"))
	noticeFonts, _ := filepath.Abs("fonts")
	e, why := NewEngine(func(k string) string {
		switch k {
		case "RECORDS_SOFFICE_PATH":
			return bin
		case "RECORDS_SOFFICE_SHA256":
			return sum
		}
		return os.Getenv(k)
	}, []string{repoFonts, noticeFonts})
	if why != nil {
		t.Skip(why.Error())
	}
	return e
}

func TestGenerateWithLibreOffice(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	p := loadPack(t)
	e := testEngine(t)
	g := &Generator{Pack: p, Engine: e, TempDir: t.TempDir()}
	s := src("Karnataka", "State", 8, map[string]string{"notice_date": "2026-10-19", "wage_period": "Monthly", "holidays_source": HolidaySourceCalendar},
		map[string][]map[string]string{"wage_rates": {{"category": "Unskilled", "basic": "₹ 15,000"}}})
	s.Location.Name, s.Location.Address = "Bengaluru HQ office", "Synthetic address: 12 Demo Road, Indiranagar"
	lp, err := g.Generate(context.Background(), s, Options{}, time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	pdfs := 0
	for _, f := range lp.Files {
		if f.Kind == "pdf" || f.Kind == "poster_pdf" {
			pdfs++
		}
	}
	if pdfs == 0 {
		t.Fatalf("no PDF generated: %+v", lp.Report)
	}
	for _, r := range lp.Report {
		if r.Status == "docx_only" {
			t.Errorf("%s %s: %s", r.ItemID, r.Lang, r.Note)
		}
	}
	if dir := os.Getenv("RECORDS_NOTICES_RENDER_DIR"); dir != "" {
		lp.Folder = "Bengaluru"
		z, _, err := Zip([]*LocationPack{lp}, "test", nil, time.Now())
		if err == nil {
			_ = os.WriteFile(filepath.Join(dir, "bengaluru-test.zip"), z, 0o644)
		}
	}
}

// TestRenderMatrix generates packs for synthetic locations across the
// state rules and writes them to RECORDS_NOTICES_RENDER_DIR for visual QA
// (qa/verify_notices.py, pdftoppm). Skipped unless that variable is set.
func TestRenderMatrix(t *testing.T) {
	dir := os.Getenv("RECORDS_NOTICES_RENDER_DIR")
	if dir == "" {
		t.Skip("set RECORDS_NOTICES_RENDER_DIR")
	}
	p := loadPack(t)
	g := &Generator{Pack: p, Engine: testEngine(t), TempDir: t.TempDir()}
	tr := true
	rows := map[string][]map[string]string{
		"wage_rates": {{"category": "Unskilled (illustrative)", "basic": "15,000", "vda": "1,200", "total_day": "623", "total_month": "16,200"}},
		"fines":      {{"act_or_omission": "Wilful damage to property (synthetic)", "approval_ref": "Synthetic approval 01-04-2026", "max_fine": "3% of wages"}},
		"icc":        {{"name": "A. Presiding (synthetic)", "role": "Presiding Officer", "contact": "icc@records.example"}},
		"rest_days":  {{"employee_group": "All", "rest_day": "Sunday", "effective_from": "2026-01-01"}},
		"shifts":     {{"shift": "General", "from": "09:00", "to": "17:30", "rest_interval": "13:00 to 13:30", "weekly_holiday": "Sunday"}},
	}
	var packs []*LocationPack
	for i, c := range []struct{ state, sphere string }{{"Delhi", "Central"}, {"Andhra Pradesh", "State"}, {"Uttar Pradesh", "State"}, {"Rajasthan", "State"}, {"Tamil Nadu", "State"}, {"Gujarat", "State"}} {
		s := src(c.state, c.sphere, 350, map[string]string{"women_employed": "Yes", "include_old_law": "Yes", "clra_applicable": "Yes", "ismw_applicable": "Yes",
			"notice_date": "2026-10-19", "inspector_cum_facilitator_name_address": "Inspector-cum-Facilitator (synthetic), Demo Office", "holidays_source": HolidaySourceCalendar}, rows)
		s.Location.ID = "loc_" + string(rune('a'+i))
		s.Location.Name = "Synthetic " + c.state + " site"
		lp, err := g.Generate(context.Background(), s, Options{IncludeDraft: &tr}, time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		lp.Folder = lp.LocationName
		for _, r := range lp.Report {
			if r.Status == "docx_only" {
				t.Errorf("%s %s %s: %s", c.state, r.ItemID, r.Lang, r.Note)
			}
		}
		packs = append(packs, lp)
	}
	z, _, err := Zip(packs, "render matrix (synthetic)", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "matrix.zip"), z, 0o644); err != nil {
		t.Fatal(err)
	}
}
