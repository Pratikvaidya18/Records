package statutory

import (
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// printedText is the visible text of a prepared register (tags, the style
// block and embedded fonts dropped).
func printedText(t *testing.T, req workforce.RenderRequest) string {
	t.Helper()
	doc, err := prepare(req)
	if err != nil {
		t.Fatalf("%s: %v", req.Entry.ID, err)
	}
	h := string(doc.HTML)
	if i := strings.Index(h, "<body"); i >= 0 {
		h = h[i:]
	}
	return htmlTagRe.ReplaceAllString(h, " ")
}

// Team gaps item 7 (D5): every printed date is DD-MM-YYYY; stored values
// stay ISO. Scans the rendered Employee ID Card and Form XIII.
func TestIDCardAndFormXIIIPrintDatesDDMMYYYY(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	iso := regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	for _, id := range []string{"se-karnataka-employee-id-card-format", "clra-karnataka-form-xiii-workmen-register"} {
		entry, ok := lib.Get(id)
		if !ok {
			t.Fatalf("format %s not in the library", id)
		}
		req := syntheticRequest(entry)
		for i := range req.Employees {
			req.Employees[i].DOJ = "2017-02-07"
			req.Employees[i].DOB = "1994-09-18"
		}
		txt := printedText(t, req)
		if m := iso.FindString(txt); m != "" {
			t.Errorf("%s prints an ISO date %q", id, m)
		}
		if !strings.Contains(txt, "07-02-2017") && !strings.Contains(txt, "18-09-1994") {
			t.Errorf("%s prints neither the joining date nor the birth date as DD-MM-YYYY", id)
		}
		if req.Employees[0].DOJ != "2017-02-07" {
			t.Fatal("stored date changed")
		}
	}
}

func TestPrintedDates(t *testing.T) {
	for in, want := range map[string]string{
		"2017-02-07":               "07-02-2017",
		"2026-10-01 / 1200.00":     "01-10-2026 / 1200.00",
		"07-02-2017":               "07-02-2017",
		"LIN-GJ-0413-7741":         "LIN-GJ-0413-7741",
		"2026-13-01":               "2026-13-01",
		"01-09-2026 to 30-09-2026": "01-09-2026 to 30-09-2026",
	} {
		if got := printedDates(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

// Team gaps item 8 (D7): the employer's signature line gets Name,
// Designation, Place (city) and a blank Date, plus Establishment and LIN
// when the header does not show them. A blank signatory prints blanks.
func TestSignatoryBlockUnderEmployerSignature(t *testing.T) {
	e := workforce.FormatEntry{FooterLines: []string{"Signature of contractor", "Signature of Employer"}}
	org := workforce.Org{Name: "Synthetic Employer Pvt Ltd"}
	loc := workforce.Location{Name: "Synthetic Pune Site", City: "Pune", Registrations: map[string]string{"lin": "LIN-MH-0001"}}
	got := withSignatoryBlock(e, org, loc, &workforce.Signatory{Name: "Asha Rao", Designation: "HR Manager"})
	if got[0] != "Signature of contractor" {
		t.Fatalf("contractor line changed: %q", got[0])
	}
	want := "Signature of Employer\nName: Asha Rao\nDesignation: HR Manager\nPlace: Pune\nDate: " + signatureDateBlank +
		"\nEstablishment: " + establishmentName(org.Name, loc.Name) + "\nLIN: LIN-MH-0001"
	if got[1] != want {
		t.Fatalf("block\n%q\nwant\n%q", got[1], want)
	}
	// header already shows establishment and LIN; the footer has Place/Date lines
	e2 := workforce.FormatEntry{FooterLines: []string{"Place _______________", "Date _______________", "Authorised signatory"},
		HeaderFields: []workforce.HeaderField{{Binding: "loc.establishment"}, {Binding: "loc.registrations.lin"}}}
	got = withSignatoryBlock(e2, org, loc, &workforce.Signatory{})
	if got[2] != "Authorised signatory\nName:\nDesignation:" {
		t.Fatalf("blank signatory block %q", got[2])
	}
	// no employer signature line, or no signatory: unchanged
	e3 := workforce.FormatEntry{FooterLines: []string{"Signature of contractor"}}
	if g := withSignatoryBlock(e3, org, loc, &workforce.Signatory{Name: "X"}); len(g) != 1 || g[0] != "Signature of contractor" {
		t.Fatalf("contractor-only footer changed %q", g)
	}
	if g := withSignatoryBlock(e, org, loc, nil); g[1] != "Signature of Employer" {
		t.Fatalf("nil signatory changed footer %q", g)
	}
}

func TestSignatoryBlockPrintsOnRegister(t *testing.T) {
	entry := workforce.FormatEntry{ID: "t-sig", ActCode: "se", State: "Karnataka", FormCode: "Form S", Title: "Register with a signature box",
		Regime: "pre_code", Kind: "register", Language: "en", FooterLines: []string{"Signature of Employer"},
		Columns: []workforce.Column{{Key: "c01", Label: "S.No", Binding: "calc.serial", Col: 1}, {Key: "c02", Label: "Name", Binding: "emp.name", Col: 2}}}
	req := syntheticRequest(entry)
	req.Signatory = &workforce.Signatory{Name: "Asha Rao", Designation: "HR Manager"}
	txt := printedText(t, req)
	for _, want := range []string{"Signature of Employer", "Name: Asha Rao", "Designation: HR Manager", "Place: Bengaluru", "Date: " + signatureDateBlank} {
		if !strings.Contains(txt, want) {
			t.Errorf("register lacks %q", want)
		}
	}
	for _, banned := range []string{"Karma format", "Prepared with Records", "Source:"} {
		if strings.Contains(txt, banned) {
			t.Errorf("register prints tool label %q", banned)
		}
	}
}
