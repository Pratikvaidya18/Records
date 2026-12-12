package platform

import "testing"

func TestScopeTextKeepsAgreementLines(t *testing.T) {
	in := "Clause 2. Scope of work\n• Maintain registers for the Peenya unit\n• File monthly returns\nFee: not included"
	got, ok := scopeText(in, 1500)
	if !ok || got != in {
		t.Fatalf("ok %v got %q", ok, got)
	}
	if _, ok := scopeText("line\x00hidden", 1500); ok {
		t.Fatal("control character accepted")
	}
}

func TestScopeFileSniff(t *testing.T) {
	if _, _, ok := sniffScopeFile([]byte("%PDF-1.7")); !ok {
		t.Fatal("pdf")
	}
	if _, _, ok := sniffScopeFile([]byte("<html>")); ok {
		t.Fatal("html accepted")
	}
}
