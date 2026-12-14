package statutory

import (
	"context"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

// TestCatalogueFormatsPrintWithData renders every catalogue format with
// synthetic employees. A format that binds an employee name must print it.
// A format for fines, advances or deductions needs its own facts; that is
// recorded, not treated as a blank bug. Accident and maternity registers get
// one synthetic accident or maternity case, and the name check looks at the
// first six workers (a women's register lists women only), as in
// TestCatalogueFillDump (2669791). A register of inter-State migrant workmen
// lists only workmen with a home state, which the synthetic data does not
// carry, so it counts as needing its own facts.
func TestCatalogueFormatsPrintWithData(t *testing.T) {
	if testing.Short() {
		t.Skip("full catalogue")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		return h, render.PrintInfo{Engine: "html"}, nil
	}})
	var printed, blank, other, failed int
	var blanks []string
	for _, e := range lib.All() {
		req := syntheticRequest(e)
		if needsEvents(e) {
			withEvents(&req)
		}
		if isGratuityNotice(e) {
			withGratuityLeavers(&req)
		}
		res, err := r.Render(context.Background(), req)
		if err != nil {
			failed++
			continue
		}
		html := strings.Join(strings.Fields(string(res.PDF)), " ")
		wantsName := bindsEmployee(e) && !isMigrantRegister(e)
		if !wantsName {
			other++
			continue
		}
		if printsWorker(html, req) {
			printed++
		} else {
			blank++
			if len(blanks) < 20 {
				blanks = append(blanks, e.ID)
			}
		}
	}
	t.Logf("name-bound printed %d, blank %d; other-fact formats %d; failed %d", printed, blank, other, failed)
	if printed == 0 {
		t.Fatal("no name-bound format printed an employee")
	}
	if blank > 0 {
		t.Errorf("%d name-bound formats printed blank; first: %v", blank, blanks)
	}
}

func bindsEmployee(e workforce.FormatEntry) bool {
	event := false
	name := false
	for _, c := range e.Columns {
		if strings.HasPrefix(c.Binding, "event.") {
			event = true
		}
		if strings.HasPrefix(c.Binding, "emp.name") || strings.HasPrefix(c.Binding, "emp.code") {
			name = true
		}
	}
	// A worker name printed as a header field (a leave book, a card) counts:
	// one worker per page.
	for _, h := range e.HeaderFields {
		if strings.HasPrefix(h.Binding, "emp.name") || strings.HasPrefix(h.Binding, "emp.code") {
			name = true
		}
	}
	// A fines, advance or deduction register lists a person only when that
	// event exists. No event means an empty form, which is correct.
	return name && !event
}

// printsWorker reports whether one of the first six synthetic workers is
// named in html.
func printsWorker(html string, req workforce.RenderRequest) bool {
	for i, emp := range req.Employees {
		if i < 6 && strings.Contains(html, emp.Name) {
			return true
		}
	}
	return false
}
