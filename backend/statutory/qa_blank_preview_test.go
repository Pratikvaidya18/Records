// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

// A blank format preview has no wage period; it must build (period lines
// blank) instead of blocking with INVALID_PERIOD (QA scenario SC-182).
func TestBlankPreviewWithoutPeriodBuilds(t *testing.T) {
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"karma-lc-central-code-wages-v-wage-slip", "se-karnataka-form-t-part-ii-register-of-wages"} {
		e, ok := lib.Get(id)
		if !ok {
			t.Fatalf("%s not in library", id)
		}
		if _, err := buildModel(workforce.RenderRequest{Entry: e, Location: workforce.Location{State: e.State}, Status: "Blank format preview"}); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		r, err := newResolver(workforce.RenderRequest{Entry: e})
		if err != nil {
			t.Fatal(err)
		}
		if v, st := r.header("calc.period_from"); v != "" || st != resBlank {
			t.Fatalf("calc.period_from on a blank preview = %q (%d)", v, st)
		}
	}
	// a request with data still needs a valid period
	if _, err := newResolver(workforce.RenderRequest{Months: []workforce.MonthRecord{{}}}); err == nil {
		t.Fatal("a data render without a period must be refused")
	}
}
