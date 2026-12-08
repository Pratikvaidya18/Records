package statutory

import (
	"context"
	"html"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

const (
	formIIIStandingOrders = "karma-lc-central-code-ir-iii-register-for-certifide-standing-orders"
	formXXLeaveWithWages  = "karma-lc-central-code-oshwc-xx-register-for-leave-with-wages"
	biharEstablishment    = "karma-lc-bihar-code-oshwc-iii-register-of-establishment"
)

func htmlRenderer() *Renderer {
	return New(Config{SkipXLSX: true, Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		return h, render.PrintInfo{Engine: "html"}, nil
	}})
}

func libEntry(t *testing.T, id string) workforce.FormatEntry {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get(id)
	if !ok {
		t.Fatalf("%s not in the library", id)
	}
	return e
}

// flat joins wrapped cell lines so a value can be found whole.
func flat(h string) string { return strings.Join(strings.Fields(h), " ") }

// pages splits the printed HTML into its pages.
func pages(h string) []string {
	parts := strings.Split(h, `<div class="pg" data-page="`)
	return parts[1:]
}

// IR Code Form III (register of certified standing orders) asks for the
// establishment's name, nature and area of operation, never for an employee.
// It prints one row of establishment particulars instead of being blocked.
func TestFormIIIStandingOrdersPrintsEstablishmentRow(t *testing.T) {
	e := libEntry(t, formIIIStandingOrders)
	if !EstablishmentRegister(e) {
		t.Fatal("Form III is not recognised as an establishment-level register")
	}
	req := syntheticRequest(e)
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatalf("Form III did not print: %v", err)
	}
	h := flat(string(res.PDF))
	for _, want := range []string{req.Org.Name, req.Location.NatureOfWork, req.Location.Address, "Name of the industrial establishment"} {
		if !strings.Contains(h, html.EscapeString(want)) {
			t.Errorf("Form III does not print %q", want)
		}
	}
	if !strings.Contains(h, `data-row="1"`) || strings.Contains(h, `data-row="2"`) {
		t.Error("Form III should print exactly one establishment row")
	}
	if strings.Contains(h, html.EscapeString(req.Employees[0].Name)) {
		t.Error("Form III printed an employee: it has no employee column")
	}
	// Columns (5) and (6) are filled by hand and are not missing facts.
	for _, m := range res.Missing {
		t.Errorf("unexpected missing fact %+v", m)
	}
}

// A header-only establishment form (Bihar OSH Form III, whose pack sheet has
// no legible data column) prints its establishment header and says why there
// are no rows, instead of failing.
func TestHeaderOnlyEstablishmentFormPrintsHeader(t *testing.T) {
	e := libEntry(t, biharEstablishment)
	req := syntheticRequest(e)
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatalf("Bihar Form III did not print: %v", err)
	}
	h := flat(string(res.PDF))
	if !strings.Contains(h, html.EscapeString(req.Location.Name)) || !strings.Contains(h, html.EscapeString(req.Location.Address)) {
		t.Error("establishment header not printed")
	}
	if !strings.Contains(h, "Establishment-level register") {
		t.Error("no note explaining the hand-filled entries")
	}
}

// OSH Code Form XX (register for leave with wages) names the worker in the
// header: "Separate page shall be allotted to each worker". Each worker gets
// their own page with their own name, code and leave columns.
func TestFormXXPrintsEachWorkerOnOwnPage(t *testing.T) {
	e := libEntry(t, formXXLeaveWithWages)
	req := syntheticRequest(e)
	req.Months[0].LeaveDays = map[string]string{"SL": "2", "EL": "3"}
	req.Months[0].LeaveClosing = "11.5"
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatalf("Form XX did not print: %v", err)
	}
	pg := pages(flat(string(res.PDF)))
	if len(pg) < len(req.Employees) {
		t.Fatalf("Form XX printed %d pages for %d workers", len(pg), len(req.Employees))
	}
	for i, emp := range req.Employees {
		p := pg[i]
		if !strings.Contains(p, html.EscapeString(emp.Name)) || !strings.Contains(p, emp.Code) {
			t.Errorf("page %d does not carry worker %s (%s)", i+1, emp.Code, emp.Name)
		}
		if strings.Count(p, `data-row="`) != 1 {
			t.Errorf("page %d should carry one worker row", i+1)
		}
		if i > 0 && strings.Contains(p, html.EscapeString(req.Employees[i-1].Name)) && req.Employees[i-1].Name != emp.Name {
			t.Errorf("page %d carries the previous worker's name", i+1)
		}
		if !strings.Contains(p, "REGISTER FOR LEAVE WITH WAGES") {
			t.Errorf("page %d has no title", i+1)
		}
	}
	first := pg[0]
	// SL 2; authorised leave 4 = EL 3 given as a count + the day marked L on the muster
	for _, want := range []string{">2<", ">4<", ">11.5<", ">2024-04-01<"} {
		if !strings.Contains(first, want) {
			t.Errorf("worker 1 row does not print %s", want)
		}
	}
	for _, m := range res.Missing {
		if m.Binding == "emp.name" {
			t.Errorf("worker name reported missing: %+v", m)
		}
	}
	// One worker in the request: one page, as before.
	one := syntheticRequest(e)
	one.Employees, one.Months = one.Employees[:1], one.Months[:1]
	res, err = htmlRenderer().Render(context.Background(), one)
	if err != nil || len(pages(string(res.PDF))) != 1 || !strings.Contains(string(res.PDF), one.Employees[0].Name) {
		t.Fatalf("single worker Form XX: %v", err)
	}
}
