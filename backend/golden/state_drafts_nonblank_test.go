package golden

import (
	"context"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// TestGoldenStateDraftSheetsPrintFilled renders every state sheet that prints
// as per the state's draft (or not-yet-in-force) rules
// (library/state_drafts.v1.json) for the fixture, with the location moved to
// the sheet's state: none is blocked, and a sheet with an employee-name
// column prints every employee of the location.
func TestGoldenStateDraftSheetsPrintFilled(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	sets, err := library.StateDraftSets()
	if err != nil {
		t.Fatal(err)
	}
	r := statutory.New(statutory.Config{FormatsDir: formatsDir(t), SkipXLSX: true,
		Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			return h, render.PrintInfo{Engine: "html"}, nil
		}})
	base := fixtureLocations()[1]
	n := 0
	for _, s := range sets {
		for _, u := range s.Use {
			e, ok := lib.Get(u.ID)
			if !ok {
				t.Fatalf("%s not in the catalogue", u.ID)
			}
			names, bound := false, false
			for _, c := range e.Columns {
				names = names || c.Binding == "emp.name"
				bound = bound || statutory.WorkerDataBinding(c.Binding)
			}
			for _, h := range e.HeaderFields {
				names = names || h.Binding == "emp.name"
				bound = bound || statutory.WorkerDataBinding(h.Binding)
			}
			if !bound && !e.HandEntry && !statutory.EstablishmentRegister(e) {
				continue // waits for its data bindings; the Central sheet stays (compliance)
			}
			loc := base
			loc.State, loc.City = e.State, e.State
			ds := fixtureDataset([]workforce.Location{loc}, 12)
			res, err := r.Render(context.Background(), fixtureRequest(e, loc, ds))
			if err != nil {
				t.Errorf("%s: blocked: %v", e.ID, err)
				continue
			}
			text := strings.Join(strings.Fields(htmlText(res.PDF)), " ")
			if len(text) < 200 {
				t.Errorf("%s: printed text is only %d characters", e.ID, len(text))
			}
			title := strings.ToLower(e.Title)
			// A sheet without an employee-name column must print the establishment.
			women := strings.Contains(title, "women")
			ident := strings.Contains(text, loc.Name) || strings.Contains(text, fixtureOrg().Name)
			for _, emp := range ds.Employees {
				ident = ident || strings.Contains(text, emp.Code)
			}
			if !names && !ident {
				t.Errorf("%s: neither the establishment, the employer nor an employee code is printed", e.ID)
			}
			// Accident registers list accidents only (none in the fixture);
			// women registers list the women employees only.
			if names && !strings.Contains(title, "accident") {
				for _, emp := range ds.Employees {
					if women && emp.Gender != "F" {
						continue
					}
					if !strings.Contains(text, emp.Name) {
						t.Errorf("%s: employee %q is not printed", e.ID, emp.Name)
						break
					}
				}
			}
			n++
		}
	}
	if n < 45 {
		t.Errorf("only %d state draft sheets rendered", n)
	}
	t.Logf("%d state draft sheets printed filled", n)
}
