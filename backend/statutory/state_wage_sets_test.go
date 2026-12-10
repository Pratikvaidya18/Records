package statutory

import (
	"context"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

// Delhi Form X (bonus register, rule 50(1)(iv)) fills the accounting-year
// totals, the bonus amounts and column 11 (column 7 minus column 12).
func TestDelhiBonusRegisterFormX(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get("karma-lc-delhi-code-wages-x-bonus-register")
	if !ok {
		t.Fatal("no Delhi Form X")
	}
	req := bonusYearRequest(e)
	for i := range req.Months {
		b := *req.Months[i].Bonus
		b.PujaInterimPaid, b.NetPayable = "1000.00", "5997.20"
		req.Months[i].Bonus = &b
	}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	r := m.Rows[0]
	want := map[int]string{1: "Asha Synthetic", 4: "250", 5: "120005.00", 6: "6997.20", 7: "1000.00", 11: "1000.00", 12: "5997.20", 14: "15-10-2025"} // D5: DD-MM-YYYY
	for j, v := range want {
		if r[j] != v {
			t.Errorf("col %d (%s) = %q, want %q", j+1, e.Columns[j].Number, r[j], v)
		}
	}
}

// The Maharashtra and Delhi wage sets are built from the Gazette over the
// Central layout: the XLSX is generated with the state's titles, never filled
// from the Central pack workbook.
func TestStateWageSetsGenerated(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	var html string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		html += string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	for id, title := range map[string]string{
		"karma-lc-maharashtra-code-wages-iv-register-of-wages-overtime-advances-fine": "Maharashtra Wage Rules, 2026",
		"karma-lc-delhi-code-wages-ix-attendance-register-cum-muster-roll":            "Code on Wages (Delhi) Rules, 2026",
	} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("no entry %s", id)
		}
		html = ""
		res, err := r.Render(context.Background(), syntheticRequest(e))
		if err != nil {
			t.Fatal(err)
		}
		if mode, _ := res.Manifest["xlsx_mode"].(string); !strings.HasPrefix(mode, "generated") {
			t.Errorf("%s: xlsx mode %v", id, res.Manifest["xlsx_mode"])
		}
		if !strings.Contains(html, title) || strings.Contains(html, "Code on Wages (Central) Rules") {
			t.Errorf("%s: HTML title lines wrong", id)
		}
		if !strings.Contains(html, "KD-001") || !strings.Contains(html, "KD-025") {
			t.Errorf("%s: employee rows missing", id)
		}
	}
}
