// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"errors"
	"html"
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

// Retest of staging df68447 (15 Dec 2026). Six All-India sweep registers
// printed placeholder or garbled headings, and the ISMW Register of
// Contractors was refused with NO_DATA_BINDINGS. The headings below are read
// from the Gazette texts named on each case (tools/catalogue/retest_headings.py).
var retestForms = []struct {
	id, src string
	heads   []string // every column heading, in order, as printed in the Gazette
	data    bool     // binds employee or wage data
}{
	{"karma-lc-jharkhand-code-oshwc-viii-register-of-workers-employed-in-an-estab",
		"Jharkhand Gazette (Extraordinary) No.439, 27-08-2021, Form-VIII (See Rule-28), p.252",
		[]string{"Sr. no. in Employee Register", "Name of the employee", "Designation / Department", "Duration of Payment of Wages", "Wage Period From-To",
			"Total no. of days worked during the period", "Total overtime", "Basic", "DA", "Allowances", "Overtime earning", "Nature of acts and omissions for which fine imposed with date",
			"Amount of fine imposed", "Damage or loss caused to the employer by neglect or default of the employee", "Amount of deduction from wages", "Total amount of wages paid",
			"Date of Payment", "Employee", "Employee Representative"}, true},
	{"karma-lc-kerala-code-oshwc-xxxiv-compounding-or-composition-register",
		"Kerala Gazette, draft OSH&WC Rules 2021, Form XXXIV [See rule 151(7)], p.434",
		[]string{"Sl. No.", "Name And Address of The Person Whom Offence Compounded", "Name And Address of Establishment In Relation To Person Of Whom Offence Compounded",
			"Date And Number of Reference Of Composition / Compounding", "Date of detection of offence/ penalty", "Offences Which Are Compounded", "Amount Of Penalty",
			"Date Of Deposit", "Date of transfer of fund", "Remark"}, false},
	{"karma-lc-kerala-code-ss-xxxviii-register-of-cess",
		"Kerala Gazette, draft Social Security Rules 2021, Form XXXVIII [See rule 104(1)(h)], pp.103-104",
		[]string{"Sl. No.", "Date of commencement of construction", "Type of construction Residential/ Commercial", "Date of proposed completion of construction",
			"Estimated cost of construction", "Advance cess amount paid", "Mode and Date of payment", "Balance cess amount to be paid", "Total cess paid", "File No"}, false},
	{"karma-lc-andaman-and-nicobar-islands-code-oshwc-iii-register-of-establishment",
		"A&N Extraordinary Gazette No.89, 07-05-2026, draft Form III, p.69",
		[]string{"Sl. No.", "Nature of work", "Registration No. and Date", "Name and Address, location of the establishment registered", "Name, Address and Contact Details of Employer",
			"Total number of Workers and Total Horse power (if any)", "Total number of Contract Workers", "Remarks"}, false},
}

var columnNRe = regexp.MustCompile("(?i)^column\\s*[0-9]+$")

func retestRender(t *testing.T, id string) (string, error) {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get(id)
	if !ok {
		t.Fatalf("%s missing from the library", id)
	}
	var page string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		page = string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	_, err = r.Render(context.Background(), syntheticRequest(e))
	return strings.Join(strings.Fields(html.UnescapeString(page)), " "), err
}

// Each restored form carries the Gazette's headings exactly, prints
// non-blank, and no placeholder ("Column3") or OCR garbage reaches the page.
func TestRetestFormsCarryTheGazetteHeadings(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range retestForms {
		t.Run(c.id, func(t *testing.T) {
			e, _ := lib.Get(c.id)
			if len(e.Columns) != len(c.heads) {
				t.Fatalf("%d columns, the Gazette form (%s) has %d", len(e.Columns), c.src, len(c.heads))
			}
			if e.HeadingsUnverified != "" {
				t.Fatalf("restored form is still marked refused: %s", e.HeadingsUnverified)
			}
			worker := false
			for i, col := range e.Columns {
				if !strings.HasPrefix(col.Label, c.heads[i]) {
					t.Errorf("column %d heading %q, Gazette %q", i+1, col.Label, c.heads[i])
				}
				if columnNRe.MatchString(strings.TrimSpace(col.Label)) {
					t.Errorf("placeholder heading %q", col.Label)
				}
				if why := library.SuspectHeading(col.Label); why != "" {
					t.Errorf("heading %q: %s", col.Label, why)
				}
				worker = worker || WorkerDataBinding(col.Binding)
			}
			if worker != c.data {
				t.Errorf("binds worker data %v, want %v", worker, c.data)
			}
			text, err := retestRender(t, c.id)
			if err != nil {
				t.Fatalf("render refused: %v", err)
			}
			if len(text) < 500 {
				t.Fatalf("blank page: %d characters", len(text))
			}
			squashed := strings.ReplaceAll(text, " ", "") // the renderer breaks long headings after "/" and "-"
			for _, h := range c.heads {
				if !strings.Contains(squashed, strings.ReplaceAll(h, " ", "")) {
					t.Errorf("page does not print the heading %q", h)
				}
			}
			if regexp.MustCompile("Column ?[0-9]").MatchString(text) {
				t.Error("a placeholder heading reached the page")
			}
			if c.data && !strings.Contains(text, "Synthetic") && !strings.Contains(text, "KD-0") {
				t.Error("no employee printed on the wages register")
			}
		})
	}
}

// CS-03(b) (staging df68447): the ISMW Register of Contractors (Form XII,
// rule 48) was refused with NO_DATA_BINDINGS: the pack sheet had taken the
// form's two header items for columns and lost the six-column table. It now
// prints the principal employer and the establishment from the location, and
// the Gazette's contractor table for entries by hand.
func TestISMWFormXIIRegisterOfContractorsRenders(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	const id = "karma-ol-central-ismw-xii-register-of-contractors"
	e, ok := lib.Get(id)
	if !ok {
		t.Fatal("Form XII missing")
	}
	var page string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		page = string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	req := syntheticRequest(e)
	req.Location.PrincipalEmployer = "Principal Employer Works (synthetic)"
	req.Location.Name, req.Location.Address = "Migrant site (synthetic)", "Plot 9, Synthetic Estate"
	res, err := r.Render(context.Background(), req)
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			t.Fatalf("refused: %+v", be.Blockers)
		}
		t.Fatal(err)
	}
	if len(res.PDF) == 0 {
		t.Fatal("no PDF")
	}
	text := strings.Join(strings.Fields(html.UnescapeString(page)), " ")
	for _, want := range []string{"Principal Employer Works (synthetic)", "Migrant site (synthetic)", "Name and address of contractor", "Nature of work on contract",
		"Location of work", "Period of contract", "From", "To", "Maximum number of migrant workmen employed by contractor"} {
		if !strings.Contains(text, want) {
			t.Errorf("page does not carry %q", want)
		}
	}
	if len(e.Columns) != 6 {
		t.Errorf("%d columns, Form XII has 6", len(e.Columns))
	}
}

// Formats whose headings could not be verified from the Gazette are refused
// with a clear reason, never printed with placeholder or garbled headings.
func TestUnverifiedHeadingsAreRefusedNotPrinted(t *testing.T) {
	for _, id := range []string{
		"karma-lc-uttarakhand-code-oshwc-11-overtime-register",
		"karma-lc-chhattisgarh-code-oshwc-26-homeworker-s-employment-register",
	} {
		t.Run(id, func(t *testing.T) {
			_, err := retestRender(t, id)
			var be *render.BlockedError
			if !errors.As(err, &be) || len(be.Blockers) == 0 {
				t.Fatalf("want a refusal, got %v", err)
			}
			if be.Blockers[0].Code != "HEADINGS_NOT_VERIFIED" || !strings.Contains(be.Blockers[0].Message, "Column headings not yet verified from the Gazette") {
				t.Fatalf("refusal %+v", be.Blockers[0])
			}
		})
	}
}
