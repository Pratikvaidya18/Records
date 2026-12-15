package platform

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"interim-registers/library"
	"interim-registers/workforce"
)

func TestFormOrderIsStatutory(t *testing.T) {
	forms := []string{"Form XIX", "Form XV", "Form XVIII-F", "Form XVIII-E", "Form XVIII", "Form 10", "Form 9", "Form IX-A", "Form IX", "Form II-A", "Form II", "Form I", "Form IVB", "Form IV", "Form B", "Form A", "Form BD", "", "Form XXXXII", "Form XXXVIII", "Form XXX-A", "Form XXXI"}
	sort.SliceStable(forms, func(i, j int) bool { return formLess(parseFormKey(forms[i], ""), parseFormKey(forms[j], "")) })
	want := []string{"Form I", "Form II", "Form II-A", "Form IV", "Form IVB", "Form 9", "Form IX", "Form IX-A", "Form 10", "Form XV", "Form XVIII", "Form XVIII-E", "Form XVIII-F", "Form XIX", "Form XXX-A", "Form XXXI", "Form XXXVIII", "Form XXXXII", "Form A", "Form B", "Form BD", ""}
	if strings.Join(forms, "|") != strings.Join(want, "|") {
		t.Fatalf("order\n got %q\nwant %q", forms, want)
	}
	for _, c := range []struct{ a, b string }{{"Form XV", "Form XIX"}, {"Form XVIII-E", "Form XVIII-F"}, {"Form 2", "Form 10"}, {"Form IX", "Form X"}, {"Form XXIX", "Form XXX-A"}} {
		if !formLess(parseFormKey(c.a, ""), parseFormKey(c.b, "")) || formLess(parseFormKey(c.b, ""), parseFormKey(c.a, "")) {
			t.Fatalf("%s must come before %s", c.a, c.b)
		}
	}
	if !formLess(parseFormKey("Form 5", "Alpha"), parseFormKey("Form V", "Beta")) {
		t.Fatal("title breaks a tie")
	}
}

func TestEveryLibraryActHasAReadableFolderName(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	acts := map[string]bool{}
	for _, e := range lib.All() {
		acts[e.ActCode] = true
		name := actFolderName(e.ActCode, e.Act)
		if strings.TrimSpace(name) == "" {
			t.Fatalf("act %q has no folder name", e.ActCode)
		}
		if strings.HasPrefix(strings.ToUpper(name), "CODE_") || rawCodeLike.MatchString(name) || strings.EqualFold(name, e.ActCode) {
			t.Fatalf("act %q resolves to a raw code %q", e.ActCode, name)
		}
		if strings.ContainsAny(name, "_") || strings.ToUpper(name) == name {
			t.Fatalf("act %q folder name %q reads like an identifier", e.ActCode, name)
		}
		if zipSeg(name, maxZipSegment) != name {
			t.Fatalf("act %q folder name %q is not a clean path segment", e.ActCode, name)
		}
		if tok := actZipToken(e.ActCode, e.Act); tok == "" || strings.HasPrefix(strings.ToUpper(tok), "CODE_") {
			t.Fatalf("act %q resolves to zip token %q", e.ActCode, tok)
		}
	}
	if len(acts) < 20 {
		t.Fatalf("only %d acts loaded; the library did not load", len(acts))
	}
	for code := range acts { // one global map: every act in the library is in it
		if _, ok := actFolderNames[code]; !ok {
			t.Errorf("act %q is not in actFolderNames", code)
		}
		if _, ok := actZipTokens[code]; !ok {
			t.Errorf("act %q is not in actZipTokens", code)
		}
	}
	for code, want := range map[string]string{
		"code_wages": "Code on Wages 2019", "code_ss": "Code on Social Security 2020", "code_ir": "Industrial Relations Code 2020",
		"code_oshwc": "Occupational Safety, Health and Working Conditions Code 2020", "clra": "Contract Labour (R&A) Act 1970"} {
		if got := actFolderName(code, "ignored"); got != want {
			t.Fatalf("%s -> %q, want %q", code, got, want)
		}
	}
	// a state Act uses its library title, which names the state; no year is invented
	if got := actFolderName("se", "Shops and Establishments Act (Karnataka)"); got != "Shops and Establishments Act (Karnataka)" {
		t.Fatalf("state act %q", got)
	}
}

func TestActFolderNameFallback(t *testing.T) {
	if got := actFolderName("newact", "New Labour Act, 2031"); got != "New Labour Act 2031" {
		t.Fatalf("unknown act uses its library title, got %q", got)
	}
	if got := actFolderName("code_future", ""); got != "Code Future" {
		t.Fatalf("no title: %q", got)
	}
	if got := actFolderName("CODE_FUTURE", "CODE_FUTURE"); got != "Code Future" {
		t.Fatalf("a title that is itself a code: %q", got)
	}
	if got := actFolderName("", ""); got == "" || rawCodeLike.MatchString(got) {
		t.Fatalf("empty code: %q", got)
	}
}

func TestMonthFolder(t *testing.T) {
	for in, want := range map[string]string{"2026-10": "2026-10 October", "2026-01": "2026-01 January", "2027-12": "2027-12 December", "": "No month"} {
		if got := monthFolder(in); got != want {
			t.Errorf("monthFolder(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestZipSegmentSanitising(t *testing.T) {
	for in, want := range map[string]string{
		"Register of / overtime : workmen":  "Register of - overtime - workmen",
		"a<b>c|d?e*f\"g\\h":                 "a-b-c-d-e-f-g-h",
		"  ..hidden.  ":                     "hidden",
		"Muster Roll.":                      "Muster Roll",
		"CON":                               "CON_",
		"nul.txt":                           "nul.txt_",
		"":                                  "_",
		"Tabs\tand\nnewlines":               "Tabs and newlines",
		"Mumbai - BNP":                      "Mumbai - BNP",
		"Shops & Establishments, (Pune)":    "Shops & Establishments, (Pune)",
		"Contractor - Sharma & Sons (Pune)": "Contractor - Sharma & Sons (Pune)",
		"Employees' State Insurance Act":    "Employees' State Insurance Act",
		"Contract Labour (R&A) Act 1970":    "Contract Labour (R&A) Act 1970",
	} {
		if got := zipSeg(in, maxZipSegment); got != want {
			t.Errorf("zipSeg(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("Register of overtime ", 20)
	got := zipSeg(long, maxZipSegment)
	if utf8.RuneCountInString(got) > maxZipSegment || strings.HasSuffix(got, " ") {
		t.Fatalf("cap: %d %q", utf8.RuneCountInString(got), got)
	}
	multi := strings.Repeat("ಕನ್ನಡ", 40)
	if n := utf8.RuneCountInString(zipSeg(multi, maxZipSegment)); n > maxZipSegment || !utf8.ValidString(zipSeg(multi, maxZipSegment)) {
		t.Fatalf("multi-byte cap %d", n)
	}
}

func TestBundleZipName(t *testing.T) {
	tok := func(codes ...string) map[string]string {
		m := map[string]string{}
		for _, c := range codes {
			m[c] = actZipToken(c, "")
		}
		return m
	}
	id := "bdl_5f4e20e03b986c6c8320c387"
	cases := []struct {
		client string
		acts   map[string]string
		from   string
		to     string
		want   string
	}{
		{"Flexability", tok("clra", "code_oshwc", "code_ss", "code_wages"), "2026-10", "2026-10", "Flexability_Wages-SS-OSH-CLRA_2026-10_bdl5f4e.zip"},
		{"Flexability HR Solutions", tok("code_ir", "code_oshwc", "code_wages"), "2026-10", "2026-12", "Flexability-HR-Solutions_Wages-OSH-IR_2026-10_to_2026-12_bdl5f4e.zip"},
		{"Acme", tok("se", "mw", "clra", "pow", "code_ss", "bocw"), "2026-01", "2026-01", "Acme_SS-BOCW-CLRA-MW-PoW-S&E_2026-01_bdl5f4e.zip"},
		{"Acme", tok("code_ir", "code_wages", "code_ss", "code_oshwc", "factories", "mb"), "2026-03", "2026-03", "Acme_Wages-SS-OSH-IR-Factories-MB_2026-03_bdl5f4e.zip"},
	}
	for _, c := range cases {
		if got := bundleZipName(c.client, c.acts, c.from, c.to, id); got != c.want {
			t.Errorf("zip name\n got %q\nwant %q", got, c.want)
		}
	}
	many := bundleZipName(strings.Repeat("Very Long Client Name ", 8), tok("code_wages", "code_ss", "code_oshwc", "code_ir", "clra", "se", "mw", "pow", "factories", "mb", "bonus", "bocw", "ismw", "er", "esi", "pf"), "2026-01", "2026-12", id)
	if len(many) > maxZipFileName || !strings.HasSuffix(many, "_2026-01_to_2026-12_bdl5f4e.zip") || !strings.Contains(many, "_Wages-SS-OSH-IR-") {
		t.Fatalf("long zip name %d %q", len(many), many)
	}
	if strings.ContainsAny(many, "/\\:*?\"<>| ") {
		t.Fatalf("unsafe zip name %q", many)
	}
}

func TestLayoutBundlePaths(t *testing.T) {
	mk := func(state, loc, act, actName, form, title, contractor string) layoutIn {
		return layoutIn{Month: "2026-10", State: state, LocationID: "loc-" + loc, Location: loc, ActCode: act, ActName: actName, FormCode: form, Title: title, Contractor: contractor, FormatID: act + "|" + form + "|" + title}
	}
	const clra = "Contract Labour (R&A) Act 1970"
	in := []layoutIn{
		mk("Maharashtra", "Mumbai - BNP", "clra", clra, "Form XIX", "Register of accidents", ""),
		mk("Maharashtra", "Mumbai - BNP", "clra", clra, "Form XV", "Register of leave", ""),
		mk("Maharashtra", "Mumbai - BNP", "clra", clra, "Form XVIII-F", "Hours of work", ""),
		mk("Maharashtra", "Mumbai - BNP", "clra", clra, "Form XVIII-E", "Notice of hours", ""),
		mk("Maharashtra", "Mumbai - BNP", "code_wages", "Code on Wages 2019", "Form 10", "Wages register", ""),
		mk("Maharashtra", "Mumbai - BNP", "code_wages", "Code on Wages 2019", "Form 2", "Muster roll", ""),
		mk("Maharashtra", "Mumbai - BNP", "clra", clra, "Form XIII", "Register of Workmen", "XYZ Services"),
		mk("Maharashtra", "Mumbai - BNP", "clra", clra, "Form XIII", "Register of Workmen", "ABC Services"),
		mk("Maharashtra", "Mumbai - BNP", "clra", clra, "Form XII", "Register of contractors", ""),
	}
	got := layoutBundlePaths(in)
	d := "2026-10 October/Maharashtra/Mumbai - BNP/"
	want := []string{
		d + clra + "/06_Form XIX - Register of accidents",
		d + clra + "/03_Form XV - Register of leave",
		d + clra + "/05_Form XVIII-F - Hours of work",
		d + clra + "/04_Form XVIII-E - Notice of hours",
		d + "Code on Wages 2019/02_Form 10 - Wages register",
		d + "Code on Wages 2019/01_Form 2 - Muster roll",
		d + clra + "/02_Form XIII - Register of Workmen (Contractor - XYZ Services)",
		d + clra + "/02_Form XIII - Register of Workmen (Contractor - ABC Services)",
		d + clra + "/01_Form XII - Register of contractors",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("path %d\n got %q\nwant %q", i, got[i], want[i])
		}
		if strings.Contains(got[i], "/Contractor - ") {
			t.Errorf("a Contractor folder level: %q", got[i])
		}
	}
	// two places with the same name get distinct folders; every segment is capped
	in2 := []layoutIn{mk("Goa", "Site A", "clra", clra, "Form XV", "Leave", ""), mk("Goa", "Site A", "clra", clra, "Form XV", "Leave", "")}
	in2[1].LocationID = "loc-other"
	p2 := layoutBundlePaths(in2)
	if p2[0] == p2[1] || !strings.Contains(p2[1], "Site A (2)") {
		t.Fatalf("same-named locations collide: %q", p2)
	}
	long := mk("Goa", strings.Repeat("L", 200), "clra", clra, "Form XV", strings.Repeat("Very long register name ", 6), strings.Repeat("C", 200))
	lp := layoutBundlePaths([]layoutIn{long})[0]
	segs := strings.Split(lp, "/")
	for _, seg := range segs[:len(segs)-1] { // folders are capped at 80
		if utf8.RuneCountInString(seg) > maxZipSegment {
			t.Fatalf("folder over the cap: %d %q", utf8.RuneCountInString(seg), seg)
		}
	}
	// the register title is never cut: the file name keeps all of it and ends with the contractor
	if !strings.Contains(lp, strings.TrimSpace(strings.Repeat("Very long register name ", 6))) || !strings.HasSuffix(lp, ")") || !strings.Contains(lp, " (Contractor - CCC") {
		t.Fatalf("long title was cut: %q", lp)
	}
	if len(segs[len(segs)-1])+len(".xlsx") > maxZipFileBytes {
		t.Fatalf("file name over the file-system limit: %q", lp)
	}
	// identical names stay unique: the same form listed twice (two format ids) in one folder
	a, b := mk("Goa", "P", "clra", clra, "Form XV", "Leave", ""), mk("Goa", "P", "clra", clra, "Form XV", "Leave", "")
	b.FormatID = "other"
	dup := layoutBundlePaths([]layoutIn{a, b})
	if dup[0] == dup[1] {
		t.Fatalf("duplicate path %q", dup)
	}
	// a month sorts and reads: each month has its own folder
	m1, m2 := mk("Goa", "P", "clra", clra, "Form XV", "Leave", ""), mk("Goa", "P", "clra", clra, "Form XV", "Leave", "")
	m2.Month = "2026-11"
	mp := layoutBundlePaths([]layoutIn{m1, m2})
	if !strings.HasPrefix(mp[0], "2026-10 October/Goa/P/") || !strings.HasPrefix(mp[1], "2026-11 November/Goa/P/") || !strings.HasSuffix(mp[1], "/01_Form XV - Leave") {
		t.Fatalf("months: %q", mp)
	}
}

// A contractor-split register whose title ends in "Contractor" keeps the whole
// title; the contractor is only appended.
func TestContractorSplitKeepsTheFullTitle(t *testing.T) {
	mk := func(con string) layoutIn {
		return layoutIn{Month: "2026-09", State: "Tamil Nadu", LocationID: "l1", Location: "Coimbatore - Plant", ActCode: "clra", ActName: "Contract Labour (R&A) Act 1970",
			FormCode: "Form XIII", Title: "Register of Workmen employed by Contractor", Contractor: con, FormatID: "clra-central-form-xiii"}
	}
	in := []layoutIn{
		{Month: "2026-09", State: "Tamil Nadu", LocationID: "l1", Location: "Coimbatore - Plant", ActCode: "clra", ActName: "Contract Labour (R&A) Act 1970", FormCode: "Form XII", Title: "Register of Contractors", FormatID: "clra-central-form-xii"},
		mk("XYZ Security"), mk("ABC Services"),
	}
	got := layoutBundlePaths(in)
	d := "2026-09 September/Tamil Nadu/Coimbatore - Plant/Contract Labour (R&A) Act 1970/"
	want := []string{d + "01_Form XII - Register of Contractors",
		d + "02_Form XIII - Register of Workmen employed by Contractor (Contractor - XYZ Security)",
		d + "02_Form XIII - Register of Workmen employed by Contractor (Contractor - ABC Services)"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("path %d\n got %q\nwant %q", i, got[i], want[i])
		}
	}
	// a long title with a contractor suffix is kept whole too
	long := mk("ABC Services")
	long.Title = "Register of Workmen employed by Contractor and of the wages paid to them during the wage period"
	if p := layoutBundlePaths([]layoutIn{long})[0]; !strings.HasSuffix(p, "/01_"+long.FormCode+" - "+long.Title+" (Contractor - ABC Services)") {
		t.Fatalf("long title with contractor: %q", p)
	}
}

func TestIndexXLSXShape(t *testing.T) {
	rows := []indexRow{
		{Month: "2026-10 October", State: "Karnataka", Location: "Bengaluru <HQ> & co", Act: "Code on Wages 2019", FormNo: "Form 2", Register: "Muster roll", Path: "2026-10 October/Karnataka/B/Code on Wages 2019/01_Form 2 - Muster roll.pdf", Pages: 3, Status: "done"},
		{Month: "2026-10 October", State: "Karnataka", Location: "Bengaluru <HQ> & co", Act: "Contract Labour (R&A) Act 1970", FormNo: "Form XIX", Register: "Accidents", Status: "failed", Reason: "render failed: bad \x01 input"},
	}
	data, err := indexXLSX(rows)
	if err != nil {
		t.Fatal(err)
	}
	sheet := zipMember(t, data, "xl/worksheets/sheet1.xml")
	for _, want := range []string{"state=\"frozen\"", "ySplit=\"1\"", "<autoFilter ref=\"A1:K3\"/>", "Path in zip", "Bengaluru &lt;HQ&gt; &amp; co", "<v>3</v>", "render failed: bad  input"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("sheet missing %q:\n%s", want, sheet)
		}
	}
	if err := xmlWellFormed(sheet); err != nil {
		t.Fatalf("sheet is not well-formed: %v", err)
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml"} {
		if err := xmlWellFormed(zipMember(t, data, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, h := range indexColumns {
		if !strings.Contains(sheet, ">"+h+"<") {
			t.Fatalf("header %q missing", h)
		}
	}
}

func TestIndexPDFHasTextAndGroups(t *testing.T) {
	var rows []indexRow
	for i := 0; i < 400; i++ {
		rows = append(rows, indexRow{Month: "2026-10 October", State: "Karnataka", Location: "Bengaluru", Act: "CLRA", FormNo: "Form XV", Register: "Register of leave (with ₹ and ಕನ್ನಡ)", Status: "done", Pages: 2, Path: "2026-10 October/K/B/CLRA/01_x.pdf"})
	}
	rows = append(rows, indexRow{Month: "2026-11 November", State: "Goa", Location: "Panaji", Act: "OSH Code", FormNo: "Form I", Register: "Muster", Status: "failed", Reason: "boom (x)"})
	pdf := indexPDF("Register index - Test", rows)
	s := string(pdf)
	if !strings.HasPrefix(s, "%PDF-1.4") || !strings.HasSuffix(strings.TrimSpace(s), "%%EOF") {
		t.Fatal("not a PDF")
	}
	for _, want := range []string{"Month 2026-10 October", "Month 2026-11 November", "(Karnataka)", "(Panaji)", "Reason: boom \\(x\\)", "Page 1 of ", "/Type /Pages"} {
		if !strings.Contains(s, want) {
			t.Fatalf("index PDF missing %q", want)
		}
	}
	if strings.Count(s, "/Type /Page ") < 3 {
		t.Fatalf("expected several pages, got %d", strings.Count(s, "/Type /Page "))
	}
	if strings.Index(s, "Month 2026-10") > strings.Index(s, "Month 2026-11") {
		t.Fatal("months out of order")
	}
}

func TestMergePDFsNeedsATool(t *testing.T) {
	a := indexPDF("A", []indexRow{{Month: "m", Status: "done"}})
	b := indexPDF("B", []indexRow{{Month: "m", Status: "done"}})
	out, err := mergePDFs([][]byte{a, b})
	if err == errNoPDFMerge {
		t.Skip("pdfunite is not installed here")
	}
	if err != nil || !bytes.HasPrefix(out, []byte("%PDF")) {
		t.Fatalf("merge: %v", err)
	}
	if one, err := mergePDFs([][]byte{a}); err != nil || !bytes.Equal(one, a) {
		t.Fatal("a single PDF is returned as it is")
	}
}

// A real multi-state bundle with contractor registers, unzipped and checked
// against the tree: Month / State / Location / Act / files, no client folder,
// no contractor folder. With ZIPLAYOUT_SAMPLE set it also writes the zip there.
func TestBundleZipTreeMultiStateWithContractors(t *testing.T) {
	e := newEnvLib(t, ziptreeLib())
	a := e.client().mustRegister("ziptree" + "@" + "example.com")
	a.openDownloads()
	locs := [][]string{
		locRowOf("TN01", "Coimbatore - Plant", "", "641604", "", "factory;contractor_site", "state"),
		locRowOf("MH01", "Mumbai - BNP", "", "411001", "Maharashtra", "factory;contractor_site", "state"),
		locRowOf("KA01", "Bengaluru HQ", "", "560001", "", "shop;commercial", "state"),
	}
	cons := [][]string{
		{"TN01", "ABC Services", "Synthetic address 3", "SYN-CLRA-1", "2027-03-31", "Housekeeping", "40"},
		{"TN01", "XYZ Security", "", "SYN-CLRA-2", "", "Security", "12"},
		{"MH01", "ABC Services", "Synthetic address 4", "SYN-CLRA-3", "2027-03-31", "Housekeeping", "30"},
		{"MH01", "Pune Catering", "", "SYN-CLRA-4", "", "Canteen", "9"},
	}
	m := a.startImport(importWorkbook(t, nil, locs, cons, nil))
	if m["status"] != "ready" {
		t.Fatalf("import %v", m["errors"])
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	emps := [][]string{{"employee_code", "name", "location_name", "engaged_via", "nature", "contractor"}}
	months := [][]string{{"employee_code", "location_name", "period", "days_worked", "gross", "total_deductions", "net_paid"}}
	for _, w := range []struct{ code, loc, con string }{{"H1", "TN01", "ABC Services"}, {"S1", "TN01", "XYZ Security"}, {"H2", "MH01", "ABC Services"}, {"C1", "MH01", "Pune Catering"}, {"D1", "MH01", ""}, {"K1", "KA01", ""}} {
		via, nature := "contractor", "contract"
		if w.con == "" {
			via, nature = "direct", "permanent"
		}
		emps = append(emps, []string{w.code, "Synthetic worker " + w.code, w.loc, via, nature, w.con})
		for _, p := range []string{"2026-09", "2026-10"} {
			months = append(months, []string{w.code, w.loc, p, "26", "20000.00", "0.00", "20000.00"})
		}
	}
	wb, err := writeXLSX([]xlsxSheet{{Name: "Employees", Rows: emps}, {Name: "Monthly", Rows: months}})
	if err != nil {
		t.Fatal(err)
	}
	up := a.upload("payroll.xlsx", wb)
	if up.Status != 201 {
		t.Fatalf("upload %d %.300s", up.Status, up.Body)
	}
	ds := up.json(t)["id"].(string)
	r := a.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-10", "combined_location_pdf": true})
	if r.Status != 202 {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	fin := a.waitBundle(id)
	z := a.do("GET", "/bundles/"+id+"/download.zip", nil)
	if z.Status != 200 {
		t.Fatalf("download %d %s", z.Status, z.Body)
	}
	if os.Getenv("ZIPLAYOUT_SAMPLE") != "" {
		if err := os.WriteFile(os.Getenv("ZIPLAYOUT_SAMPLE"), z.Body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, params, _ := mime.ParseMediaType(z.Header.Get("Content-Disposition"))
	if !regexp.MustCompile("^" + regexp.QuoteMeta("Synthetic-Org-ziptree"+"@"+"example.com") + "_Wages-CLRA-Factories-S&E_2026-09_to_2026-10_bdl[0-9a-f]{4}[.]zip$").MatchString(params["filename"]) {
		t.Fatalf("zip file name %q", params["filename"])
	}
	zr, err := zip.NewReader(bytes.NewReader(z.Body), int64(len(z.Body)))
	if err != nil {
		t.Fatal(err)
	}
	monthRe := regexp.MustCompile("^20[0-9]{2}-[01][0-9] [A-Z][a-z]+$")
	rootFiles := map[string]bool{"00_Index.xlsx": true, "00_Index.pdf": true, "00_README.txt": true, "index.csv": true, "validation-summary.json": true, bundleAdvisoryZipName: true}
	var pdfs []string
	names := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		names[f.Name] = b
		parts := strings.Split(f.Name, "/")
		if len(parts) == 1 {
			if !rootFiles[f.Name] {
				t.Fatalf("unexpected root file %q", f.Name)
			}
			continue
		}
		if !monthRe.MatchString(parts[0]) {
			t.Fatalf("first folder is not a month: %q", f.Name)
		}
		if len(parts) != 5 {
			t.Fatalf("want Month/State/Location/Act/file, got %q", f.Name)
		}
		for _, p := range parts[:4] {
			if strings.HasPrefix(p, "Contractor") || strings.Contains(p, "CODE_") {
				t.Fatalf("folder %q is a contractor or a code: %q", p, f.Name)
			}
		}
		if strings.HasSuffix(f.Name, "/"+combinedPDFName) {
			continue
		}
		if !map[string]bool{"Contract Labour (R&A) Act 1970": true, "Code on Wages 2019": true, "Factories Act 1948": true, "Karnataka Shops and Commercial Establishments Act 1961": true}[parts[3]] {
			t.Fatalf("act folder %q", parts[3])
		}
		pdfs = append(pdfs, f.Name)
	}
	for _, want := range []string{"00_Index.xlsx", "00_Index.pdf", "00_README.txt", "index.csv"} {
		if names[want] == nil {
			t.Fatalf("zip root has no %s", want)
		}
	}
	items := fin["items"].([]any)
	done := 0
	for _, x := range items {
		it := x.(map[string]any)
		if it["status"] != "done" {
			continue
		}
		done++
		p := it["pdf_path"].(string)
		if names[p] == nil {
			t.Fatalf("item path %q is not in the zip", p)
		}
		con, _ := it["contractor"].(string)
		base := p[strings.LastIndex(p, "/")+1:]
		if con != "" && !strings.HasSuffix(base, " (Contractor - "+con+").pdf") {
			t.Fatalf("contractor register %q does not end with its contractor", base)
		}
		if con == "" && strings.Contains(base, "Contractor - ") {
			t.Fatalf("register %q is not per contractor", base)
		}
		if !regexp.MustCompile("^[0-9]{2}_Form [IVX0-9A-Z-]+ - ").MatchString(base) {
			t.Fatalf("file name shape %q", base)
		}
	}
	if done == 0 || len(pdfs) != done {
		t.Fatalf("done %d, pdfs in zip %d", done, len(pdfs))
	}
	all := strings.Join(pdfs, "\n")
	if !strings.Contains(all, "Maharashtra/Mumbai - BNP/") || !strings.Contains(all, "Tamil Nadu/Coimbatore - Plant/") || !strings.Contains(all, "Karnataka/Bengaluru HQ/") {
		t.Fatalf("states and locations are not in the tree: %q", pdfs)
	}
	// one contractor's copies of a form share its NN and sit together, ordered by contractor name
	seen := map[string][]string{}
	for _, p := range pdfs {
		base := p[strings.LastIndex(p, "/")+1:]
		if i := strings.Index(base, " (Contractor - "); i > 0 {
			dir := p[:strings.LastIndex(p, "/")]
			seen[dir+"|"+base[:i]] = append(seen[dir+"|"+base[:i]], base[i:])
		}
	}
	if len(seen) == 0 {
		t.Fatal("no contractor register in the bundle")
	}
	for k, v := range seen {
		if len(v) != 2 && !strings.Contains(k, "Mumbai") {
			t.Fatalf("%s: want one copy per contractor, got %v", k, v)
		}
		if !sort.StringsAreSorted(v) {
			t.Fatalf("%s: contractor copies are not ordered by name: %v", k, v)
		}
	}
	// 00_Index.xlsx has a row per item and per not-rendered combination
	sheet := zipMember(t, names["00_Index.xlsx"], "xl/worksheets/sheet1.xml")
	if want := 1 + len(items) + len(fin["not_rendered"].([]any)); strings.Count(sheet, "<row ") != want {
		t.Fatalf("index rows %d, want %d", strings.Count(sheet, "<row "), want)
	}
	readme := string(names["00_README.txt"])
	if !strings.Contains(readme, "Combined location PDF") {
		t.Fatalf("README says nothing about the requested combined PDF:\n%s", readme)
	}
	for n, b := range names {
		if strings.HasSuffix(n, "/"+combinedPDFName) && !bytes.HasPrefix(b, []byte("%PDF")) {
			t.Fatalf("%s is not a PDF", n)
		}
	}
	// the combined PDF is off by default
	r2 := a.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"})
	id2 := r2.json(t)["id"].(string)
	a.waitBundle(id2)
	z2 := a.do("GET", "/bundles/"+id2+"/download.zip", nil)
	zr2, _ := zip.NewReader(bytes.NewReader(z2.Body), int64(len(z2.Body)))
	for _, f := range zr2.File {
		if strings.HasSuffix(f.Name, combinedPDFName) {
			t.Fatalf("combined PDF %q was added without being asked for", f.Name)
		}
	}
}

func zipMember(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, _ := io.ReadAll(rc)
			return string(b)
		}
	}
	t.Fatalf("zip has no %q", name)
	return ""
}

func xmlWellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		if _, err := d.Token(); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// zipFileName is the file name of a Content-Disposition header.
func zipFileName(t *testing.T, header string) string {
	t.Helper()
	_, params, err := mime.ParseMediaType(header)
	if err != nil {
		t.Fatalf("content-disposition %q: %v", header, err)
	}
	return params["filename"]
}

// ziptreeLib is a small library of realistic titles for the tree test: Central
// CLRA and Code on Wages forms, a Maharashtra factories form and a Karnataka
// Shops and Establishments form.
func ziptreeLib() fakeLib {
	col := []workforce.Column{{Key: "c01", Label: "Sl. No.", Binding: "calc.serial"}, {Key: "c02", Label: "Name", Binding: "emp.name"}}
	clra := "Contract Labour (Regulation and Abolition) Act, 1970"
	return fakeLib{entries: []workforce.FormatEntry{
		{ID: "clra-central-form-xii", ActCode: "clra", Act: clra, State: "Central", FormCode: "Form XII", Title: "Register of Contractors", Regime: "pre_code", EstTypes: []string{"contractor_site"}, Columns: col},
		{ID: "clra-central-form-xiii", ActCode: "clra", Act: clra, State: "Central", FormCode: "Form XIII", Title: "Register of Workmen employed by Contractor", Regime: "pre_code", EstTypes: []string{"contractor_site"}, Columns: col},
		{ID: "clra-central-form-xvi", ActCode: "clra", Act: clra, State: "Central", FormCode: "Form XVI", Title: "Muster Roll", Regime: "pre_code", EstTypes: []string{"contractor_site"}, Columns: col},
		{ID: "clra-central-form-xvii", ActCode: "clra", Act: clra, State: "Central", FormCode: "Form XVII", Title: "Register of Wages", Regime: "pre_code", EstTypes: []string{"contractor_site"}, Columns: col},
		{ID: "wages-central-form-2", ActCode: "code_wages", Act: "Code on Wages, 2019", State: "Central", FormCode: "Form 2", Title: "Muster Roll", Regime: "pre_code", EstTypes: []string{"factory", "contractor_site"}, Columns: col},
		{ID: "wages-central-form-10", ActCode: "code_wages", Act: "Code on Wages, 2019", State: "Central", FormCode: "Form 10", Title: "Register of Wages", Regime: "pre_code", EstTypes: []string{"factory", "contractor_site"}, Columns: col},
		{ID: "factories-maharashtra-form-25", ActCode: "factories", Act: "Factories Act, 1948", State: "Maharashtra", FormCode: "Form 25", Title: "Muster roll", Regime: "pre_code", EstTypes: []string{"factory"}, Columns: col},
		{ID: "se-karnataka-form-t", ActCode: "se", Act: "Karnataka Shops and Commercial Establishments Act, 1961", State: "Karnataka", FormCode: "Form T", Title: "Combined muster roll cum register of wages", Regime: "pre_code", EstTypes: []string{"shop", "commercial"}, Columns: col},
	}}
}

// newEnvLib is newEnv with a caller's library.
func newEnvLib(t *testing.T, lib fakeLib) *testEnv {
	t.Helper()
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	rend := &fakeRenderer{}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, lib, rend, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return e
}
