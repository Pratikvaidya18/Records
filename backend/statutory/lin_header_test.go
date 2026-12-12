package statutory

import (
	"context"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

// Team gap 9: the "Registration Number of the establishment" header of the
// Code on Wages Form I and OSH&WC Forms XIII and XV prints the location's
// LIN (the registration number under the Central Rules).
func TestLabourCodeHeaderPrintsLIN(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), SkipXLSX: true,
		Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			return h, render.PrintInfo{Engine: "html"}, nil
		}})
	for _, id := range []string{
		"karma-lc-central-code-wages-i-employee-register",
		"karma-lc-central-code-oshwc-xiii-employee-register",
		"karma-lc-central-code-oshwc-xv-register-for-wages-overtime-and-deductio",
	} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("%s not in the library", id)
		}
		bound := false
		for _, h := range e.HeaderFields {
			if strings.HasPrefix(strings.ToLower(h.Label), "registration number of the establishment") {
				bound = h.Binding == "loc.registrations.lin"
			}
		}
		if !bound {
			t.Errorf("%s: registration number header not bound to the LIN", id)
		}
		req := syntheticRequest(e)
		req.Location.Registrations = map[string]string{"lin": "LIN-SYN-0042"}
		res, err := r.Render(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if !strings.Contains(string(res.PDF), "LIN-SYN-0042") {
			t.Errorf("%s: LIN not printed in the header", id)
		}
	}
}

// The Gujarat Form XXXII and Maharashtra Form XX Registers of Women Employees
// have "Registration No./LIN" in their source sheets (as Central Form XXII
// does); the catalogue header had lost the row, so the LIN never printed.
func TestWomenEmployeesRegisterHeaderPrintsLIN(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), SkipXLSX: true,
		Print: func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			return h, render.PrintInfo{Engine: "html"}, nil
		}})
	for _, id := range []string{
		"karma-lc-central-code-ss-xxii-register-of-women-employees",
		"karma-lc-gujarat-code-ss-xxxii-register-of-women-employees",
		"karma-lc-maharashtra-code-ss-x-register-of-women-employees",
	} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("%s not in the library", id)
		}
		lin := 0
		for _, h := range e.HeaderFields {
			if h.Binding == "loc.registrations.lin" {
				lin++
				if h.Cell != "A8" {
					t.Errorf("%s: LIN header cell %s, want A8 (source sheet)", id, h.Cell)
				}
			}
			if h.Binding == "calc.period" && h.Cell != "A9" {
				t.Errorf("%s: Period header cell %s, want A9 (source sheet)", id, h.Cell)
			}
		}
		if lin != 1 {
			t.Errorf("%s: %d LIN header rows, want 1", id, lin)
		}
		req := syntheticRequest(e)
		req.Location.Registrations = map[string]string{"lin": "LIN-SYN-0077"}
		res, err := r.Render(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if n := strings.Count(string(res.PDF), "LIN-SYN-0077"); n != 1 {
			t.Errorf("%s: LIN printed %d times, want once", id, n)
		}
	}
}
