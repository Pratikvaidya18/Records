// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

// EDG-05: a rule reference that already carries its own brackets is printed
// once, not wrapped again ("([See Rule 73(2)])").
func TestEDG05PrintedRuleRefIsIdempotent(t *testing.T) {
	cases := map[string]string{
		"Rule 73(2)":         "(Rule 73(2))",
		"Rule 78(1)(d)(iv)":  "(Rule 78(1)(d)(iv))",
		"[See Rule 73(2)]":   "[See Rule 73(2)]",
		"(See Rule 53)":      "(See Rule 53)",
		"  [See Rule 75]  ":  "[See Rule 75]",
		"[See rule 78 (1)":   "[See rule 78 (1)]", // library entry missing its closing bracket
		"(See Rule 5":        "(See Rule 5)",
		"[ Rule 27(2)] Wage": "[ Rule 27(2)] Wage", // library entry with text after the closer: printed as entered
		"":                   "",
	}
	for in, want := range cases {
		got := printedRuleRef(in)
		if got != want {
			t.Errorf("printedRuleRef(%q) = %q, want %q", in, got, want)
		}
		if again := printedRuleRef(got); again != got {
			t.Errorf("not idempotent for %q: %q then %q", in, got, again)
		}
	}
	if c := ruleRefCore("[See Rule 73(2)]"); c != "See Rule 73(2)" {
		t.Errorf("core = %q", c)
	}
	if c := ruleRefCore("Rule 73(2)"); c != "Rule 73(2)" {
		t.Errorf("core of an unbracketed ref = %q", c)
	}
}

func ruleRefEntry(ref string, titleLines ...string) workforce.FormatEntry {
	e := overtimeEntry("")
	e.Source = workforce.FormatSource{Type: "builder_draft", Origin: "builder_draft"}
	e.DataStartRow = 0
	e.FormCode, e.Title, e.RuleRef, e.Act = "Form XIII", "Notice for payment of gratuity", ref, "Code on Social Security, 2020"
	e.TitleLines = titleLines
	for i := range e.Columns {
		e.Columns[i].Col = 0
	}
	return e
}

func titleHTML(t *testing.T, e workforce.FormatEntry) string {
	t.Helper()
	res, err := htmlRenderer().Render(context.Background(), syntheticRequest(e))
	if err != nil {
		t.Fatal(err)
	}
	return flat(string(res.PDF))
}

func TestEDG05SquareBracketedRuleRefPrintedOnce(t *testing.T) {
	// the rule reference is not in any title line, so it is added under the title
	h := titleHTML(t, ruleRefEntry("[See Rule 73(2)]", "Form XIII", "Notice for payment of gratuity"))
	if !strings.Contains(h, "[See Rule 73(2)]") {
		t.Fatal("rule reference not printed")
	}
	for _, bad := range []string{"([See Rule", "73(2)])"} {
		if strings.Contains(h, bad) {
			t.Errorf("rule reference bracketed twice (%q found)", bad)
		}
	}
	// a plain reference still gets round brackets
	if h := titleHTML(t, ruleRefEntry("Rule 73(2)", "Form XIII", "Notice for payment of gratuity")); !strings.Contains(h, "(Rule 73(2))") {
		t.Error("plain rule reference lost its brackets")
	}
	// a title line that carries the bracketed rule with more text is not repeated
	h = titleHTML(t, ruleRefEntry("[See Rule 73(2)]", "Form XIII", "[See Rule 73(2) of the Maharashtra Code on Social Security Rules]", "Notice for payment of gratuity"))
	if n := strings.Count(h, "See Rule 73(2)"); n != 1 {
		t.Errorf("rule reference printed %d times, want 1", n)
	}
}

func TestEDG05CanvasActRuleBlockPrintsRefOnce(t *testing.T) {
	e := ruleRefEntry("[See Rule 73(2)]", "Form XIII", "Notice for payment of gratuity")
	c := canvasDraftEntry().Canvas
	c.Blocks = append(c.Blocks, workforce.CanvasBlock{ID: "act", Kind: "act_rule", X: 65, Y: 40, W: 160, H: 8})
	e.Canvas = c
	h := titleHTML(t, e)
	if !strings.Contains(h, "Code on Social Security, 2020 [See Rule 73(2)]") {
		t.Errorf("canvas act/rule block lacks the single-bracketed reference")
	}
	if strings.Contains(h, "([See Rule") {
		t.Error("canvas act/rule block bracketed the reference twice")
	}
}

// Every library format whose rule reference carries brackets prints it
// without doubled brackets.
func TestEDG05LibraryFormatsWithBracketedRuleRef(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range lib.All() {
		if !strings.ContainsAny(e.RuleRef, "[]") {
			continue
		}
		if got := printedRuleRef(e.RuleRef); strings.HasPrefix(got, "([") || strings.HasPrefix(got, "((") || (strings.HasSuffix(got, "])") && !strings.HasSuffix(strings.TrimSpace(e.RuleRef), "])")) {
			t.Errorf("%s: %q prints as %q", e.ID, e.RuleRef, got)
		}
		checked++
	}
	if checked < 50 {
		t.Fatalf("only %d library formats carry a bracketed rule reference", checked)
	}
}
