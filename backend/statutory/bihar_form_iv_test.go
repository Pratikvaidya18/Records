// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"html"
	"regexp"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

// FLX-01 (staging 2bcae11, Flexability bdl_1e687f1796db088d773f62f7): Bihar's
// Code on Wages Form IV was refused with "Draft rendering blocked: 1 named
// fields or constraints need repair" because the Karma pack sheet had lost its
// column table, leaving one column bound to the serial number. The entry is
// rebuilt from the Gazette form: 33 numbered items, employee and wage data
// bound, rendered with the employees' names and wages.
func TestBiharFormIVRendersFilledFromTheGazetteForm(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	const id = "karma-lc-bihar-code-wages-iv-register-of-wages-overtime-advances-fine"
	e, ok := lib.Get(id)
	if !ok {
		t.Fatal("Bihar Form IV missing from the library")
	}
	if len(e.Columns) != 33 {
		t.Fatalf("%d columns, the Gazette form has 33 items", len(e.Columns))
	}
	nums := map[string]bool{}
	data := 0
	for i, c := range e.Columns {
		nums[c.Number] = true
		if want := "(" + itoa(i+1) + ")"; c.Number != want {
			t.Errorf("column %d numbered %q, want %q", i+1, c.Number, want)
		}
		if regexp.MustCompile("^Column\\d+$").MatchString(strings.TrimSpace(c.Label)) || strings.ContainsAny(c.Label, "{}") {
			t.Errorf("placeholder heading %q", c.Label)
		}
		if WorkerDataBinding(c.Binding) {
			data++
		}
	}
	if data < 20 {
		t.Errorf("only %d of 33 columns read employee or wage data", data)
	}
	var page string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		page = string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	req := syntheticRequest(e)
	req.Location.State, req.Location.City, req.Location.Name = "Bihar", "Patna", "Patna plant (synthetic)"
	res, err := r.Render(context.Background(), req)
	if err != nil {
		t.Fatalf("Bihar Form IV is refused: %v", err)
	}
	if len(res.PDF) == 0 {
		t.Fatal("no PDF")
	}
	text := strings.Join(strings.Fields(html.UnescapeString(page)), " ") // headings wrap across lines
	for _, want := range []string{"Asha Synthetic", "KD-001", "12000.00", "13200.50", "Recovery of Fine", "Employer Representative*", "Patna plant (synthetic)"} {
		if !strings.Contains(text, want) {
			t.Errorf("page does not carry %q", want)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
