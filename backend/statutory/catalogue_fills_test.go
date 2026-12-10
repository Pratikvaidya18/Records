package statutory

import (
	"context"
	"strings"
	"testing"
)

// Gujarat Code on Wages Rules, 2021 Forms I and V (notification
// KHR/2021/128/LVD/10/2020/555709/M(2), 5 Oct 2021) render from the same
// uploaded month records as the other wage registers. English headings: the
// Gujarati version was not in the Gazette PDF that was read.
func TestGujaratWageFormsRender(t *testing.T) {
	r := htmlRenderer()
	for _, c := range []struct {
		id    string
		kind  string
		want  []string
		pages int // 0 = one table, not one page per worker
	}{
		{"karma-lc-gujarat-code-wages-i-register-of-wages-overtime-fine", "register", []string{
			"FORM I", "Register of Wages, Overtime, Fine, Deduction for damage and Loss",
			"Code on Wages (Gujarat) Rules, 2021", "Name of the employee", "Designation / Department",
			"Rates of wages — Basic", "Overtime earning", "Date of Payment", "Asha Synthetic", "KD-001", "12000.00", "13200.50",
		}, 0},
		{"karma-lc-gujarat-code-wages-v-wage-slip", "slip", []string{
			"FORM V", "WAGE SLIP", "(see rule 43)", "Name of employee", "Spouse name",
			"Rate of wages payable — Basic", "Rate of wages payable — D.A.", "Total deductions — PF",
			"Net wages paid", "Spouse name", "Asha Synthetic", "13200.50",
		}, 25},
	} {
		e := libEntry(t, c.id)
		if e.State != "Gujarat" || e.Language != "en" || e.Kind != c.kind || !strings.HasPrefix(e.RulesStatus, "final") {
			t.Fatalf("%s state/language/kind/status %s %s %s %s", c.id, e.State, e.Language, e.Kind, e.RulesStatus)
		}
		res, err := r.Render(context.Background(), syntheticRequest(e))
		if err != nil {
			t.Fatalf("%s: %v", c.id, err)
		}
		if len(res.PDF) < 200 {
			t.Fatalf("%s: empty render", c.id)
		}
		h := flat(string(res.PDF))
		for _, want := range c.want {
			if !strings.Contains(h, want) {
				t.Errorf("%s lacks %q", c.id, want)
			}
		}
		if strings.Contains(h, "Karma format") || strings.Contains(h, "Source: Karma") {
			t.Errorf("%s printed an origin label", c.id)
		}
		if c.pages > 0 {
			if n := len(pages(string(res.PDF))); n != c.pages {
				t.Errorf("%s: %d pages, want %d", c.id, n, c.pages)
			}
			if strings.Contains(flat(pages(string(res.PDF))[0]), "Bharat Synthetic") {
				t.Errorf("%s page 1 prints a second worker", c.id)
			}
		}
	}
}
