package statutory

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"interim-registers/render"
	"interim-registers/workforce"
)

func missingFor(ms []workforce.MissingFact, emp, binding string) []workforce.MissingFact {
	var out []workforce.MissingFact
	for _, m := range ms {
		if m.Employee == emp && m.Binding == binding {
			out = append(out, m)
		}
	}
	return out
}

func colIndex(e workforce.FormatEntry, binding string) int {
	for i, c := range e.Columns {
		if c.Binding == binding {
			return i
		}
	}
	return -1
}

func TestBindingResolution(t *testing.T) {
	req := syntheticRequest(musterEntry("x"))
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != modeEmployee || len(m.Rows) != 25 {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	e := req.Entry
	r0 := m.Rows[0]
	want := map[string]string{"calc.serial": "1", "emp.code": "KD-001", "emp.name": "Asha Synthetic", "emp.uan": "100900010000", "month.rate_of_wages": "18000.00", "att.day:1": "P", "att.day:5": "WO", "month.days_payable": "26", "month.ot_hours": "2.5", "month.remarks": ""}
	for b, v := range want {
		if got := r0[colIndex(e, b)]; got != v {
			t.Errorf("%s = %q want %q", b, got, v)
		}
	}
	if m.Rows[24][0] != "25" {
		t.Errorf("serial %q", m.Rows[24][0])
	}
	if m.Header[0].Value != "September 2026" || !strings.HasPrefix(m.Header[1].Value, "Karma Demo Manufacturing Pvt Ltd - Bengaluru Site (SYNTHETIC), 12 Example Road") {
		t.Errorf("header %+v", m.Header[:2])
	}
	// calc.total_* and event bindings
	res, _ := newResolver(req)
	rc := rowCtx{month: &req.Months[2], emp: &req.Employees[2], event: &req.Months[2].Fines[1]}
	if v, _ := res.cell("calc.total_earnings", rc); v != "15000.50" {
		t.Errorf("total earnings %q", v)
	}
	if v, _ := res.cell("event.fines.amount", rc); v != "75.25" {
		t.Errorf("event amount %q", v)
	}
	if v, _ := res.cell("loc.registrations.se", rc); v != "" {
		t.Errorf("registration %q", v)
	}
	if v, st := res.cell("sign.employee", rc); v != "" || st != resBlank {
		t.Errorf("signature column must be blank")
	}
	if v, st := res.header("loc.headcount"); st != resOK || v != "" {
		t.Errorf("zero headcount must be blank, got %q", v)
	}
	if !res.knownColumnBinding("event.advances.installment") || res.knownColumnBinding("emp.salary") || res.knownColumnBinding("event.bonus.amount") {
		t.Error("binding vocabulary")
	}
	if s, ok := sumDecimals([]string{"0.1", "0.2", "-1.005", "10"}); !ok || s != "9.295" {
		t.Errorf("sum %q", s)
	}
}

func TestMissingFactsBlankStaysBlank(t *testing.T) {
	req := syntheticRequest(musterEntry("x"))
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	e := req.Entry
	// KD-006 has no UAN: blank cell, one value_not_supplied fact.
	if v := m.Rows[5][colIndex(e, "emp.uan")]; v != "" {
		t.Fatalf("missing UAN rendered as %q", v)
	}
	if f := missingFor(m.Missing, "KD-006", "emp.uan"); len(f) != 1 || f[0].Reason != "value_not_supplied" || f[0].Column != "UAN" {
		t.Errorf("uan missing %+v", f)
	}
	// Unbound column reported exactly once.
	n := 0
	for _, f := range m.Missing {
		if f.Reason == "unbound_column" && strings.HasPrefix(f.Column, "Please mention") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("unbound column reported %d times", n)
	}
	// Mid-month joiner: days before DOJ are blank but not missing.
	if v := m.Rows[9][colIndex(e, "att.day:1")]; v != "" {
		t.Errorf("pre-DOJ day %q", v)
	}
	if f := missingFor(m.Missing, "KD-010", "att.day:1"); len(f) != 0 {
		t.Errorf("pre-DOJ day reported missing")
	}
	// OT hours not supplied: blank, reported, never 0.
	if v := m.Rows[2][colIndex(e, "month.ot_hours")]; v != "" {
		t.Errorf("ot %q", v)
	}
	if f := missingFor(m.Missing, "KD-003", "month.ot_hours"); len(f) != 1 {
		t.Errorf("ot missing %+v", f)
	}
	// The rendered HTML never shows a 0 where the value is blank.
	doc, err := prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile(`(?s)<tr style="height:[0-9.]+pt" data-row="6">(.*?)</tr>`).FindSubmatch(doc.HTML)
	if row == nil {
		t.Fatal("row 6 not found")
	}
	cells := regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`).FindAllSubmatch(row[1], -1)
	if string(cells[colIndex(e, "emp.uan")][1]) != "" {
		t.Errorf("UAN cell %q", cells[colIndex(e, "emp.uan")][1])
	}
	// No totals row because no money column; header blank stays blank.
	if m.Totals != nil {
		t.Error("unexpected totals")
	}
	req.Location.Contractor = ""
	m2, _ := buildModel(req)
	if m2.Header[3].Value != "" || len(missingFor(m2.Missing, "", "loc.contractor")) != 1 {
		t.Errorf("header missing %+v", m2.Header[3])
	}
}

func TestCalcBasicDA(t *testing.T) {
	req := syntheticRequest(overtimeEntry("x"))
	req.Entry.Columns[10].Binding = "calc.basic_da"
	req.Entry.Columns[10].Label = "Basic + DA"
	res, _ := newResolver(req)
	if !res.knownColumnBinding("calc.basic_da") || !isMoneyBinding("calc.basic_da") || !perEmployeeBinding("calc.basic_da") {
		t.Fatal("calc.basic_da not in vocabulary")
	}
	if v, _ := res.cell("calc.basic_da", rowCtx{month: &req.Months[0]}); v != "15000.50" {
		t.Errorf("basic+da = %q", v)
	}
	req.Months[4].Earnings["da"] = "" // KD-005: DA not supplied
	m, _ := buildModel(req)
	j := colIndex(req.Entry, "calc.basic_da")
	if m.Rows[1][j] != "" || len(missingFor(m.Missing, "KD-005", "calc.basic_da")) != 1 {
		t.Errorf("half-supplied basic/da must be blank and missing: %q", m.Rows[1][j])
	}
	if m.Totals[j] != "" || m.Rows[0][j] != "15000.50" {
		t.Errorf("total must be withheld: %q", m.Totals[j])
	}
	delete(req.Months[4].Earnings, "basic")
	m, _ = buildModel(req)
	if m.Rows[1][j] != "" || len(missingFor(m.Missing, "KD-005", "calc.basic_da")) != 1 {
		t.Error("both missing")
	}
}

func TestFormModeCards(t *testing.T) {
	req := syntheticRequest(cardEntry("x"))
	doc, err := prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	m := doc.Model
	if m.Mode != modeForm || len(m.Cards) != 25 || m.CardRef[3] != "KD-004" || m.Cards[3][4].Value != kannadaName || m.Cards[0][8].Value != "September 2026" {
		t.Fatalf("cards %s %d", m.Mode, len(m.Cards))
	}
	if doc.Plan.PC.Size.Name != "a4_portrait" {
		t.Error("cards must be A4 portrait")
	}
	for _, p := range doc.Plan.Pages {
		if n := p[1] - p[0]; n < 1 || n > maxCardsPerPage {
			t.Errorf("page with %d cards", n)
		}
	}
	// one worker per page: a card is issued to that worker alone
	if len(doc.Plan.Pages) != 25 {
		t.Errorf("want 25 pages (one card each), got %d", len(doc.Plan.Pages))
	}
	if strings.Count(string(doc.HTML), `class="card"`) != 25 {
		t.Error("card count in HTML")
	}
	// Remarks blank for each employee; unbound fields reported once.
	if len(missingFor(m.Missing, "KD-001", "month.remarks")) != 1 || len(missingFor(m.Missing, "KD-025", "month.remarks")) != 1 {
		t.Error("per-card missing facts")
	}
	n := 0
	for _, f := range m.Missing {
		if f.Reason == "unbound_column" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("unbound header fields reported %d times, want 2", n)
	}
	// No columns and no fields: blocked.
	req.Entry.HeaderFields = nil
	if _, err := prepare(req); err == nil || !strings.Contains(err.Error(), "") {
		t.Error("empty format accepted")
	} else {
		var be *render.BlockedError
		if !errors.As(err, &be) || be.Blockers[0].Code != "FORMAT_HAS_NO_COLUMNS" {
			t.Errorf("got %v", err)
		}
	}
}

func TestPerEmployeeHeader(t *testing.T) {
	req := syntheticRequest(finesEntry("x"))
	req.Entry.HeaderFields = []workforce.HeaderField{{Label: "Name", Binding: "emp.name"}, {Label: "Wages", Binding: "month.gross"}, {Label: "Signature", Binding: "sign.employer"}, {Label: "Workers", Binding: "loc.headcount"}}
	req.Location.Headcount = 42
	m, _ := buildModel(req)
	if m.Header[0].Value != "" || len(missingFor(m.Missing, "", "emp.name")) != 1 || m.Header[3].Value != "42" || len(missingFor(m.Missing, "", "sign.employer")) != 0 {
		t.Errorf("multi-employee header %+v", m.Header)
	}
	req.Employees, req.Months = req.Employees[2:3], req.Months[2:3]
	m, _ = buildModel(req)
	if m.Header[0].Value != "Chitra Synthetic" || m.Header[1].Value != "15000.50" {
		t.Errorf("single-employee header %+v", m.Header)
	}
}

func TestEventAndOvertimeModes(t *testing.T) {
	fines := syntheticRequest(finesEntry("x"))
	m, err := buildModel(fines)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode != "event:fines" || len(m.Rows) != 4 {
		t.Fatalf("mode %s rows %d", m.Mode, len(m.Rows))
	}
	amt := colIndex(fines.Entry, "event.fines.amount")
	if m.Rows[1][amt] != "75.25" || m.Rows[1][0] != "2" || m.RowRef[1] != "KD-003" {
		t.Errorf("event row %v", m.Rows[1])
	}
	if m.Totals[amt] != "525.25" {
		t.Errorf("total %q", m.Totals[amt])
	}
	// No events at all: a note row and one missing fact, never a zero row.
	for i := range fines.Months {
		fines.Months[i].Fines = nil
	}
	m, _ = buildModel(fines)
	if len(m.Rows) != 0 || m.EmptyNote == "" || len(missingFor(m.Missing, "", "event.fines")) != 1 || m.Totals != nil {
		t.Errorf("empty event register: rows %d note %q totals %v", len(m.Rows), m.EmptyNote, m.Totals)
	}
	ot := syntheticRequest(overtimeEntry("x"))
	m, _ = buildModel(ot)
	if m.Mode != modeOvertime || len(m.Rows) != 7 {
		t.Fatalf("overtime mode %s rows %d", m.Mode, len(m.Rows))
	}
	// Employees with OT not supplied are reported; OT "0" is simply not listed.
	if len(missingFor(m.Missing, "KD-003", "month.ot_hours")) != 1 || len(missingFor(m.Missing, "KD-002", "month.ot_hours")) != 0 {
		t.Error("overtime missing facts")
	}
	if m.Totals[colIndex(ot.Entry, "earn.ot_wages")] == "" {
		t.Error("ot wages total withheld")
	}
	// A missing amount withholds the column total instead of under-reporting.
	ot.Months[4].Earnings["ot_wages"] = ""
	m, _ = buildModel(ot)
	if m.Totals[colIndex(ot.Entry, "earn.ot_wages")] != "" || len(m.Withheld) != 1 {
		t.Errorf("withheld %v", m.Withheld)
	}
}

func TestPagePlanning(t *testing.T) {
	cases := []struct {
		entry workforce.FormatEntry
		size  string
		pages int
	}{
		{musterEntry("x"), "foolscap_landscape", 3},
		{overtimeEntry("x"), "a4_landscape", 1},
		{finesEntry("x"), "a4_landscape", 1},
	}
	for _, tc := range cases {
		doc, err := prepare(syntheticRequest(tc.entry))
		if err != nil {
			t.Fatal(err)
		}
		lp := doc.Plan
		if lp.PC.Size.Name != tc.size || len(lp.Pages) != tc.pages {
			t.Errorf("%s: %s %d pages, want %s %d", tc.entry.ID, lp.PC.Size.Name, len(lp.Pages), tc.size, tc.pages)
		}
		// Pages cover every row exactly once, in order, and fit the page.
		next := 0
		for pi, p := range lp.Pages {
			if p[0] != next {
				t.Fatalf("gap at page %d", pi)
			}
			next = p[1]
			h := lp.PC.MT + lp.PC.MB + lp.theadH() + pageSlack
			if pi == 0 {
				h += lp.TitleH + lp.HFH
			} else {
				h += lp.ContH
			}
			for i := p[0]; i < p[1]; i++ {
				h += lp.RowH[i] + rowSlack
			}
			if pi == len(lp.Pages)-1 {
				h += lp.TotalsH + lp.FooterH + lp.NoteH
			}
			if h > lp.PC.Size.H+0.01 {
				t.Errorf("%s page %d overfull: %.1f > %.1f", tc.entry.ID, pi+1, h, lp.PC.Size.H)
			}
		}
		if next != len(lp.RowH) {
			t.Errorf("rows covered %d of %d", next, len(lp.RowH))
		}
		if strings.Count(string(doc.HTML), `<div class="pg"`) != len(lp.Pages) || strings.Count(string(doc.HTML), "<thead>") != len(lp.Pages) {
			t.Errorf("explicit pages/headings not repeated")
		}
		// deterministic
		doc2, _ := prepare(syntheticRequest(tc.entry))
		if !bytes.Equal(doc.HTML, doc2.HTML) {
			t.Error("HTML not deterministic")
		}
	}
	// Column-count rule.
	for _, c := range []struct {
		n      int
		orient string
		want   string
	}{{5, "portrait", "a4_portrait"}, {8, "", "a4_portrait"}, {8, "landscape", "a4_landscape"}, {14, "", "a4_landscape"}, {15, "", "foolscap_landscape"}, {19, "", "foolscap_landscape"}} {
		if s, _ := pageSizeFor(c.n, c.orient, 0); s.Name != c.want {
			t.Errorf("%d cols: %s want %s", c.n, s.Name, c.want)
		}
	}
	// Many rows split over several pages with headings on each.
	req := syntheticRequest(overtimeEntry("x"))
	for i := range req.Months {
		req.Months[i].OTHours = "3.5"
	}
	big := req
	for k := 0; k < 3; k++ {
		for i := 0; i < 25; i++ {
			e := req.Employees[i]
			e.Code = e.Code + string(rune('a'+k))
			mr := req.Months[i]
			mr.EmployeeCode = e.Code
			big.Employees = append(big.Employees, e)
			big.Months = append(big.Months, mr)
		}
	}
	doc, err := prepare(big)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Plan.Pages) < 3 {
		t.Errorf("100 rows planned on %d pages", len(doc.Plan.Pages))
	}
	if !strings.Contains(string(doc.HTML), "(continued)") || !strings.Contains(string(doc.HTML), "Page 3 of") {
		t.Error("continuation markers missing")
	}
}

func TestHTMLEscapingCSPAndWatermark(t *testing.T) {
	req := syntheticRequest(musterEntry("x"))
	req.Location.Name = `<script>alert(1)</script> & "Co"`
	doc, err := prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	h := string(doc.HTML)
	if strings.Contains(h, "<script") || strings.Contains(h, trickyName) {
		t.Fatal("unescaped text in HTML")
	}
	if !strings.Contains(h, "&#34;Ravi&#34;") || !strings.Contains(h, "D&#39;Souza") || !strings.Contains(h, "&lt;&amp;&gt;") || !strings.Contains(h, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Error("escaped text missing")
	}
	if !strings.Contains(h, `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:; img-src data:">`) {
		t.Error("CSP missing")
	}
	if err := render.CheckPrintableHTML(doc.HTML); err != nil {
		t.Error(err)
	}
	wm, _ := assets.ReadFile(WatermarkFile)
	if sha(wm) != WatermarkSHA256 || !strings.Contains(h, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(wm)) || !strings.Contains(h, "pointer-events:none") {
		t.Error("watermark not embedded")
	}
	if src, err := os.ReadFile(formatsSourceDir(t) + "/../brand/karma-k-watermark.png"); err == nil && !bytes.Equal(src, wm) {
		t.Error("watermark asset differs from formats/brand original")
	}
	if strings.Count(h, "@font-face") != 4 || !strings.Contains(h, "RecKannada") || strings.Contains(h, "RecDeva") {
		t.Error("expected Latin + Kannada faces only")
	}
	for _, s := range []string{"#FBEDE3", "#BFC3C9"} {
		if !strings.Contains(h, s) {
			t.Errorf("palette colour %s missing", s)
		}
	}
	// One brand-blue (Karma indigo) rule across the page top and the small
	// footer marker; no grey rule, no orange accent, no large blue areas.
	const blueRule = ".rule{position:relative;height:10pt;border-top:1pt solid #34337F}"
	if !strings.Contains(h, blueRule) || strings.Contains(h, ".rule i") || strings.Contains(h, "<i></i>") {
		t.Error("page rule is not the single blue line")
	}
	if regexp.MustCompile(`(?i)#(E6671A|9AA0A8)`).MatchString(h) {
		t.Error("orange accent or grey rule still present")
	}
	rest := regexp.MustCompile(`\.pf b\{[^}]*\}`).ReplaceAllString(strings.Replace(h, blueRule, "", 1), "")
	if regexp.MustCompile(`(?i)#(34337F|1f4e79|0000ff|24486b)`).MatchString(rest) {
		t.Error("blue used beyond the rule and footer marker")
	}
	// The K mark is printed lighter than its PNG alpha (opacity 0.75, ~2.9%).
	if !regexp.MustCompile(`\.wm\{[^}]*;opacity:0\.75\}`).MatchString(h) || !strings.Contains(h, `<div class="wm"></div>`) {
		t.Error("watermark opacity missing")
	}
	req.Watermark = false
	doc, _ = prepare(req)
	if strings.Contains(string(doc.HTML), "data:image/png") || strings.Contains(string(doc.HTML), `class="wm"`) {
		t.Error("watermark present when disabled")
	}
	if !strings.Contains(string(doc.HTML), blueRule) {
		t.Error("blue rule missing without watermark")
	}
	// The print guard rejects scripts, external resources and a wrong CSP.
	for _, bad := range []string{
		strings.Replace(h, "</body>", "<script>x()</script></body>", 1),
		strings.Replace(h, "</body>", `<img src="https://example.com/x.png"></body>`, 1),
		strings.Replace(h, "img-src data:", "img-src *", 1),
	} {
		if render.CheckPrintableHTML([]byte(bad)) == nil {
			t.Error("unsafe HTML accepted")
		}
	}
}

func scriptsRequest() workforce.RenderRequest {
	e := workforce.FormatEntry{ID: "test-hi-register", FormCode: "प्रपत्र 1", Title: "मजदूरी रजिस्टर", Language: "hi", Kind: "register",
		Columns: []workforce.Column{
			{Key: "c1", Label: "क्रमांक", Number: "1", Binding: "calc.serial"},
			{Key: "c2", Label: "कर्मचारी का नाम", Number: "2", Binding: "emp.name"},
			{Key: "c3", Label: "पद", Number: "3", Binding: "emp.designation"},
			{Key: "c4", Label: "कुल वेतन (₹)", Number: "4", Binding: "month.gross"},
		},
		HeaderFields: []workforce.HeaderField{{Label: "स्थापना का नाम", Binding: "loc.name"}, {Label: "अवधि", Binding: "calc.period"}},
		TitleLines:   []string{"प्रपत्र 1", "मजदूरी रजिस्टर"}, FooterLines: []string{"नियोक्ता के हस्ताक्षर"}, Status: "source_format"}
	names := []string{"राम कुमार", "முருகன் செல்வம்", "వెంకట రావు", "ભાવેશ પટેલ", "সুমন দাস", "അനിൽ കുമാർ", "ସୁଭାଷ ମହାନ୍ତି", "ਗੁਰਪ੍ਰੀਤ ਸਿੰਘ", "ಸುಮಿತ್ರಾ ಹೆಗಡೆ", "Mary Synthetic"}
	var emps []workforce.Employee
	var months []workforce.MonthRecord
	for i, n := range names {
		code := "S-" + string(rune('A'+i))
		emps = append(emps, workforce.Employee{Code: code, Name: n, Designation: "सहायक"})
		months = append(months, workforce.MonthRecord{EmployeeCode: code, Period: "2026-09", Gross: "21000.00", Earnings: map[string]string{}, Deductions: map[string]string{}})
	}
	return workforce.RenderRequest{Entry: e, Org: workforce.Org{Name: "Synthetic Org"}, Location: workforce.Location{ID: "l", Name: "पुणे संयंत्र (SYNTHETIC)"}, Period: "2026-09", Employees: emps, Months: months, Watermark: true, Status: "Synthetic sample"}
}

func TestScriptFonts(t *testing.T) {
	doc, err := prepare(scriptsRequest())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range scriptFonts {
		if _, ok := doc.Fonts[f.Regular]; !ok {
			t.Errorf("%s face not embedded", f.Script)
		}
		if _, err := readPinned("fonts/"+f.Regular, f.RegSHA); err != nil {
			t.Error(err)
		}
		if _, err := readPinned("fonts/"+f.Bold, f.BoldSHA); err != nil {
			t.Error(err)
		}
	}
	joined := strings.Join(doc.Print.RequiredFonts, ",")
	for _, fam := range []string{"LiberationSans", "NotoSansKannada", "NotoSansDevanagari", "NotoSansTamil", "NotoSansGurmukhi"} {
		if !strings.Contains(joined, fam) {
			t.Errorf("required font %s missing from plan", fam)
		}
	}
	// The rupee sign comes from the Devanagari face (Liberation Sans lacks it).
	rq := syntheticRequest(overtimeEntry("x"))
	rq.Entry.Columns[10].Label = "Overtime Earnings (₹)"
	d2, err := prepare(rq)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(d2.Print.RequiredFonts, ","), "NotoSansDevanagari") {
		t.Error("rupee sign without Devanagari face")
	}
	// A script with no pinned font blocks instead of printing tofu.
	req := scriptsRequest()
	req.Employees[0].Name = "محمد علي"
	_, err = prepare(req)
	var be *render.BlockedError
	if !errors.As(err, &be) || be.Blockers[0].Code != "script_font_unavailable" {
		t.Fatalf("want script_font_unavailable, got %v", err)
	}
}

func TestRenderWithFakePrinter(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	if exec.Command("python3", "-I", "-c", "import openpyxl").Run() != nil {
		t.Skip("openpyxl unavailable")
	}
	var plan render.PrintPlan
	fake := func(ctx context.Context, html []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		plan = p
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	req := syntheticRequest(finesEntry("x")) // hash "x" is only checked when the source exists
	req.Entry.Source.SHA256 = ""
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	res, err := r.Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != len(plan.Pages) || res.Manifest["pages"] != res.Pages || res.Manifest["missing_count"] != len(res.Missing) || res.Manifest["watermark_sha256"] != WatermarkSHA256 {
		t.Errorf("manifest %+v", res.Manifest)
	}
	if res.Manifest["employee_count"] != 3 || res.Manifest["xlsx_mode"] != "template" || len(res.XLSX) < 1000 || res.XLSXSHA256 != sha(res.XLSX) {
		t.Errorf("manifest %+v", res.Manifest)
	}
	// Deterministic XLSX bytes for the same request.
	res2, err := r.Render(context.Background(), req)
	if err != nil || !bytes.Equal(res.XLSX, res2.XLSX) {
		t.Error("XLSX not deterministic")
	}
	// Wrong catalogue hash refuses the template.
	req.Entry.Source.SHA256 = strings.Repeat("0", 64)
	if _, err := r.Render(context.Background(), req); err == nil || !strings.Contains(err.Error(), "") {
		t.Error("hash mismatch accepted")
	} else {
		var be *render.BlockedError
		if !errors.As(err, &be) || be.Blockers[0].Code != "SOURCE_TEMPLATE_HASH_MISMATCH" {
			t.Errorf("got %v", err)
		}
	}
	// docx source → generated Karma-style workbook, noted in the manifest.
	req.Entry.Source = workforce.FormatSource{Path: "x.docx", Type: "docx"}
	res, err = r.Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Manifest["xlsx_mode"] != "generated_karma_style" || res.Manifest["xlsx_mode_reason"] == "" {
		t.Errorf("generated mode %+v", res.Manifest)
	}
	// Blank specimen (no employees): ruled rows, no value facts.
	req.Employees, req.Months = nil, nil
	res, err = r.Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Missing {
		if m.Reason == "value_not_supplied" && m.Employee != "" {
			t.Errorf("blank specimen reported %+v", m)
		}
	}
}

func TestEngineUnavailableBlocks(t *testing.T) {
	t.Setenv("RECORDS_PDF_ENGINE", "")
	_, err := New(Config{SkipXLSX: true}).Render(context.Background(), syntheticRequest(overtimeEntry("x")))
	var be *render.BlockedError
	if !errors.As(err, &be) || be.Blockers[0].Code != "PDF_ENGINE_UNAVAILABLE" {
		t.Fatalf("want PDF_ENGINE_UNAVAILABLE, got %v", err)
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", "/nonexistent/chrome")
	_, err = New(Config{SkipXLSX: true}).Render(context.Background(), syntheticRequest(overtimeEntry("x")))
	if !errors.As(err, &be) || be.Blockers[0].Code != "PDF_ENGINE_UNAVAILABLE" {
		t.Fatalf("want PDF_ENGINE_UNAVAILABLE, got %v", err)
	}
}

func TestWrap(t *testing.T) {
	m, err := render.PinnedMetrics()
	if err != nil {
		t.Fatal(err)
	}
	ms := measurer{m}
	lines := ms.wrap("Please mention the date of suspension of the employees if any", 40, 7, true)
	for _, l := range lines {
		if ms.width(l, 7, true) > 40+1e-6 && len(clusters(l)) > 1 {
			t.Errorf("line %q too wide", l)
		}
	}
	if strings.Join(lines, " ") != "Please mention the date of suspension of the employees if any" {
		t.Errorf("text changed: %q", lines)
	}
	if got := ms.wrap("Date of\njoining", 200, 7, false); len(got) != 2 {
		t.Errorf("newline not kept: %q", got)
	}
	if cl := clusters("ಸುಮಿತ್ರಾ"); strings.Join(cl, "") != "ಸುಮಿತ್ರಾ" || len(cl) != 3 {
		t.Errorf("clusters %q", cl)
	}
}
