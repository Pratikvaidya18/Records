package platform

import (
	"testing"

	"interim-registers/statutory"
	"interim-registers/workforce"
)

// Team finding (a1470fc): a bundle reused renders made by an older build, so
// 9 KA PDFs kept the old footer. The reuse key now carries the build and the
// footer setting.
func TestQuickInputHashChangesWithBuildAndFooter(t *testing.T) {
	req := workforce.RenderRequest{Period: "2026-11", Status: "x"}
	old := renderBuildID
	t.Cleanup(func() { renderBuildID = old })
	renderBuildID = func() string { return "build-a" }
	a := quickInputHash(req, nil)
	renderBuildID = func() string { return "build-b" }
	b := quickInputHash(req, nil)
	if a == "" || a == b {
		t.Fatalf("hash must change with the build: %q %q", a, b)
	}
	fn := statutory.FooterNote
	t.Cleanup(func() { statutory.FooterNote = fn })
	statutory.FooterNote = !fn
	if c := quickInputHash(req, nil); c == b {
		t.Fatal("hash must change with the footer setting")
	}
	if renderBuildID() == "" || old() == "" {
		t.Log("build id empty in this environment")
	}
}
