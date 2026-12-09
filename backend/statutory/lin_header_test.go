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
