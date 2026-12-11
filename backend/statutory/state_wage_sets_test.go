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
		"karma-lc-gujarat-code-wages-ix-attendance-register-cum-muster-roll":          "Code on Wages (Gujarat) Rules, 2021",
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

// E2E O-09 / decision 4 (11 Dec 2026): Gujarat prints a Form IX attendance
// register-cum-muster roll with the Central Form IX columns, the Gujarat title
// block and the note that the Gujarat Rules do not themselves prescribe it.
func TestGujaratFormIXRendersNonBlank(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	const gjID = "karma-lc-gujarat-code-wages-ix-attendance-register-cum-muster-roll"
	const cenID = "karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll"
	e, ok := lib.Get(gjID)
	if !ok {
		t.Fatal("no Gujarat Form IX")
	}
	c, _ := lib.Get(cenID)
	if e.State != "Gujarat" || e.FormCode != "Form IX" || e.RulesStatus != "final" || e.Kind != "register" || e.Frequency != "monthly" {
		t.Fatalf("entry %+v", e)
	}
	if len(e.Columns) != len(c.Columns) || len(e.Columns) == 0 {
		t.Fatalf("columns %d, Central %d", len(e.Columns), len(c.Columns))
	}
	for i := range e.Columns {
		if e.Columns[i].Binding != c.Columns[i].Binding || e.Columns[i].Label != c.Columns[i].Label {
			t.Errorf("column %d differs from Central Form IX: %+v vs %+v", i+1, e.Columns[i], c.Columns[i])
		}
	}
	var html string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		html += string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	res, err := r.Render(context.Background(), syntheticRequest(e))
	if err != nil {
		t.Fatal(err)
	}
	if mode, _ := res.Manifest["xlsx_mode"].(string); !strings.HasPrefix(mode, "generated") {
		t.Errorf("xlsx mode %v", res.Manifest["xlsx_mode"])
	}
	if res.Pages == 0 || len(res.PDF) == 0 || len(res.XLSX) == 0 {
		t.Errorf("blank output: pages %d pdf %d xlsx %d", res.Pages, len(res.PDF), len(res.XLSX))
	}
	for _, want := range []string{"FORM IX", "ATTENDANCE REGISTER CUM MUSTER ROLL", "Code on Wages (Gujarat) Rules, 2021", "KD-001", "KD-025", "prescribe Forms I, IV and V only"} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered sheet lacks %q", want)
		}
	}
	if strings.Contains(html, "Code on Wages (Central) Rules") {
		t.Error("Central rules title on the Gujarat sheet")
	}
	// G-04: the rule reference is printed once, in one pair of brackets
	if strings.Contains(html, "((") || strings.Contains(html, "))") {
		t.Error("doubled brackets in the Gujarat Form IX header")
	}
	if !strings.Contains(html, "(Central Form IX layout; not prescribed by the Gujarat Rules)") {
		t.Error("Gujarat Form IX header lacks its bracketed rule reference")
	}
}

// G-04: a rule reference that already carries brackets is not bracketed again.
func TestRuleRefBracketsNotDoubled(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"karma-lc-gujarat-code-wages-ix-attendance-register-cum-muster-roll"} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		if strings.HasPrefix(e.RuleRef, "(") {
			t.Errorf("%s rule_ref %q carries its own brackets", id, e.RuleRef)
		}
	}
}
