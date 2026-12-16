package statutory

import (
	"testing"

	"interim-registers/render"
)

// "Smallest that fits" tries A4 portrait, A4 landscape, Foolscap landscape,
// Legal landscape, then A3 landscape (Pratik, 16 Dec 2026).
func TestSmallestFitsOrder(t *testing.T) {
	want := []string{"a4_portrait", "a4_landscape", "foolscap_landscape", "legal_landscape", "a3_landscape"}
	for step, w := range want {
		sz, ok := pageSizeFor(5, "portrait", step)
		if !ok || sz.Name != w {
			t.Errorf("step %d from A4 portrait: %q ok=%v, want %s", step, sz.Name, ok, w)
		}
	}
	if _, ok := pageSizeFor(5, "portrait", len(want)); ok {
		t.Error("order continues past A3 landscape")
	}
	// A landscape source format, or more than 8 columns, starts at A4 landscape.
	if sz, _ := pageSizeFor(5, "landscape", 0); sz.Name != "a4_landscape" {
		t.Errorf("landscape format starts at %s", sz.Name)
	}
	if sz, _ := pageSizeFor(12, "portrait", 0); sz.Name != "a4_landscape" {
		t.Errorf("12 columns start at %s", sz.Name)
	}
	// More than 14 columns starts at the first larger page, Foolscap landscape.
	if sz, _ := pageSizeFor(15, "portrait", 0); sz.Name != "foolscap_landscape" {
		t.Errorf("15 columns start at %s", sz.Name)
	}
	if sz, _ := pageSizeFor(15, "portrait", 1); sz.Name != "legal_landscape" {
		t.Errorf("15 columns step 1 is %s, want legal_landscape", sz.Name)
	}
	if sz, _ := pageSizeFor(15, "portrait", 2); sz.Name != render.A3Landscape.Name {
		t.Errorf("15 columns step 2 is %s, want a3_landscape", sz.Name)
	}
	// A4 never uses the smaller-type fallbacks; the larger landscape pages may.
	for _, sz := range []render.PageSize{render.A4Portrait, render.A4Landscape} {
		if autoFallbackPaper(sz) {
			t.Errorf("%s treated as a fallback paper", sz.Name)
		}
	}
	for _, sz := range []render.PageSize{render.FoolscapLandscape, render.LegalLandscape, render.A3Landscape} {
		if !autoFallbackPaper(sz) {
			t.Errorf("%s not treated as a fallback paper", sz.Name)
		}
	}
	// A fixed Legal or Foolscap choice is never moved by the auto order.
	if _, fixed := (PageSetup{MinSize: "Legal", Orientation: "landscape"}).FixedPaper(""); !fixed {
		t.Error("Legal is not a fixed paper")
	}
	if _, fixed := (PageSetup{MinSize: "Foolscap", Orientation: "portrait"}).FixedPaper(""); !fixed {
		t.Error("Foolscap is not a fixed paper")
	}
}
