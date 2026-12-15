// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"errors"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
	"interim-registers/workforce"
)

// AI-R-01 (All-India sweep, staging 2bcae11): 28 Labour Code registers had no
// column or header field bound to employee or wage data and were refused
// (NO_DATA_BINDINGS) for every client. Each now renders: worker registers
// with the bound equivalent's columns, hand-kept and establishment-level
// registers as reference copies with the establishment particulars.
var allIndiaR01 = map[string]string{ // id -> "worker" | "hand"
	"karma-lc-arunachal-pradesh-code-oshwc-x-register-of-accident-and-dangerous-occur": "worker",
	"karma-lc-jharkhand-code-oshwc-x-register-for-accidents-and-dangerous-occ":         "worker",
	"karma-lc-arunachal-pradesh-code-oshwc-xi-register-of-leaves-with-wages":           "worker",
	"karma-lc-arunachal-pradesh-code-ss-xxxiii-register-of-women-employees":            "worker",
	"karma-lc-bihar-code-wages-iv-register-of-wages-overtime-advances-fine":            "worker",
	"karma-lc-goa-code-oshwc-xi-register-of-wages-overtime-and-deduction":              "worker",
	"karma-lc-odisha-code-wages-ix-attendance-register-cum-muster-roll":                "worker",
	"karma-lc-puducherry-code-oshwc-ix-a-attendance-register-cum-muster-roll":          "worker",
	"karma-lc-telangana-code-oshwc-viii-form-viii-a-attendance-register-cum-must":      "worker",
	"karma-lc-odisha-code-ss-xxii-attendance-register-cum-muster-roll":                 "worker",
	"karma-lc-puducherry-code-ss-xxii-attendance-register-cum-muster-roll":             "worker",
	"karma-lc-odisha-code-ss-xxiii-register-for-wages-overtime-and-deductio":           "worker",
	"karma-lc-puducherry-code-ss-xxiii-register-for-wages-overtime-and-deductio":       "worker",
	"karma-lc-lakshadweep-code-oshwc-31-register-of-journey-allowance":                 "worker",
	"karma-lc-ladakh-code-oshwc-19-leave-with-wages-register":                          "worker",
	"karma-lc-telangana-code-oshwc-viii-form-viii-c-log-book-for-home-workers-of":      "hand",
	"karma-lc-jharkhand-code-oshwc-viii-register-of-workers-employed-in-an-estab":      "worker",
	"karma-lc-andaman-and-nicobar-islands-code-oshwc-iii-register-of-establishment":    "hand",
	"karma-lc-assam-code-ir-vi-register-of-trade-unions":                               "hand",
	"karma-lc-chhattisgarh-code-ir-vi-register-of-trade-unions":                        "hand",
	"karma-lc-haryana-code-ss-19-register-of-agreements":                               "hand",
	"karma-lc-jammu-and-kashmir-code-ss-xxxiv-register-of-agreements":                  "hand",
	"karma-lc-kerala-code-oshwc-xxxiv-compounding-or-composition-register":             "hand",
	"karma-lc-kerala-code-ss-viii-register-of-gratuity":                                "hand",
	"karma-lc-kerala-code-ss-xxxviii-register-of-cess":                                 "hand",
	"karma-lc-telangana-code-ir-ii-register-for-certified-standing-orders":             "hand",
	"karma-lc-telangana-code-ss-iv-register-of-beneficiaries":                          "hand",
}

// allIndiaR01Refused are the sweep formats whose column headings are
// placeholders on the pack sheet and could not be verified from the Gazette
// (retest df68447): they are refused, not printed (TestUnverifiedHeadingsAreRefusedNotPrinted).
var allIndiaR01Refused = []string{
	"karma-lc-chhattisgarh-code-oshwc-26-homeworker-s-employment-register",
	"karma-lc-uttarakhand-code-oshwc-11-overtime-register",
}

func TestAllIndiaR01RegistersRender(t *testing.T) {
	// The sweep's 28 plus Ladakh OSH Form 19, found by the platform guard
	// TestNoPublishedLabourCodeRegisterLacksBindings.
	if len(allIndiaR01)+len(allIndiaR01Refused) != 29 {
		t.Fatalf("%d formats, want the sweep's 28 + Ladakh Form 19", len(allIndiaR01))
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	var page string
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		page = string(h)
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	for id, kind := range allIndiaR01 {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		t.Run(id, func(t *testing.T) {
			worker := false
			for _, c := range e.Columns {
				worker = worker || WorkerDataBinding(c.Binding)
			}
			switch kind {
			case "worker":
				if !worker || e.HandEntry {
					t.Fatalf("worker register: binds worker data %v, hand_entry %v", worker, e.HandEntry)
				}
			case "hand":
				if !e.HandEntry || !EstablishmentRegister(e) {
					t.Fatalf("hand-kept register: hand_entry %v, establishment-level %v", e.HandEntry, EstablishmentRegister(e))
				}
			}
			page = ""
			res, err := r.Render(context.Background(), syntheticRequest(e))
			if err != nil {
				t.Fatal(err)
			}
			if len(res.PDF) == 0 || page == "" {
				t.Fatal("no PDF")
			}
			// an accident register lists only reported accidents (none in the
			// synthetic data); every other worker register prints employees
			if kind == "worker" && !strings.Contains(id, "accident") && !strings.Contains(page, "Synthetic") && !strings.Contains(page, "KD-0") {
				t.Error("no employee printed on a worker register")
			}
		})
	}
}

// AI-R-02 (All-India sweep): New Delhi Form H needed 1136pt of columns on a
// 1135pt A3 page and was refused. Before refusing, the layout now tries side
// margins of narrowMargin on A3 (only when the page setup does not fix them).
func TestLayoutNarrowMarginsBeforeTooWide(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get("se-new-delhi-form-form-h-register-of-employment-and-remuneration-of-employees-rule-14")
	if !ok {
		t.Fatal("Form H missing")
	}
	metrics, err := render.PinnedMetrics()
	if err != nil {
		t.Fatal(err)
	}
	ms := measurer{metrics}
	m, err := buildModel(syntheticRequest(e))
	if err != nil {
		t.Fatal(err)
	}
	// Widen the model with blank filler columns until the tightest A3
	// variant with the standard 28pt margins no longer fits.
	tight := func() pageClass {
		pc := pageClassFor(render.A3Landscape, len(m.Columns))
		pc.Body -= 1.5
		pc.Head = max(pc.Head-1.5, 5)
		pc.Tight = true
		return pc
	}
	tooWide := func(err error) bool {
		var be *blockErr
		return errors.As(err, &be) && be.code == "LAYOUT_TOO_WIDE"
	}
	for i := 0; ; i++ {
		if i > 40 {
			t.Fatal("filler columns never made the layout too wide")
		}
		if _, err := planWith(m, ms, tight(), ""); tooWide(err) {
			break
		}
		m.Columns = append(m.Columns, workforce.Column{Key: "fill", Label: "x", Binding: "blank_by_design"})
		for r := range m.Rows {
			m.Rows[r] = append(m.Rows[r], "")
		}
		m.Money = append(m.Money, false)
		if m.Totals != nil {
			m.Totals = append(m.Totals, "")
		}
	}
	lp, err := planLayout(m, ms, "")
	if err != nil {
		t.Fatalf("still refused with narrow margins: %v", err)
	}
	if lp.PC.ML != narrowMargin || lp.PC.MR != narrowMargin || lp.PC.Size.Name != render.A3Landscape.Name {
		t.Errorf("planned %s with margins %.1f/%.1f, want A3 with %.0f", lp.PC.Size.Name, lp.PC.ML, lp.PC.MR, narrowMargin)
	}
	// a page setup that fixes the margins is respected: no narrowing
	m.Setup.MarginLeft, m.Setup.MarginRight = 10, 10
	if _, err := planLayout(m, ms, ""); !tooWide(err) {
		t.Errorf("fixed 10mm margins: want LAYOUT_TOO_WIDE, got %v", err)
	}
}
