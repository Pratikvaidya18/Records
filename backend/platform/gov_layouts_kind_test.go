package platform

import (
	"testing"

	"interim-registers/workforce"
)

func TestGovLayoutKind(t *testing.T) {
	if govLayoutKind("") != "register" || govLayoutKind("register") != "register" {
		t.Fatal("blank and register stay register")
	}
	if govLayoutKind("return") != "return" || govLayoutKind("abstract") != "abstract" || govLayoutKind("notice") != "notice" {
		t.Fatal("return and abstract")
	}
}

// 1-B: an abstract is a kind of its own, accepted by validation, never
// treated as an employment register and never picked as a return layout.
func TestGovAbstractIsOwnKind(t *testing.T) {
	if !contains(govKinds, "abstract") || !contains(govKinds, "notice") {
		t.Fatalf("kinds: %v", govKinds)
	}
	ab := workforce.FormatEntry{ID: "ab1", Kind: "abstract", State: "Karnataka", Title: "Abstract of the Act"}
	if ordinaryEmploymentRegister(ab) {
		t.Fatal("an abstract is not an employment register")
	}
	lib := editorTestLib{ab}
	if got := publishedReturnLayout(lib, workforce.ReturnDue{State: "Karnataka", Obligation: "Abstract"}); got != nil {
		t.Fatalf("abstract picked as a return layout: %v", got.ID)
	}
}

// editorTestLib is a fixed in-memory format library for unit tests.
type editorTestLib []workforce.FormatEntry

func (l editorTestLib) All() []workforce.FormatEntry { return l }
func (l editorTestLib) Get(id string) (workforce.FormatEntry, bool) {
	for _, e := range l {
		if e.ID == id {
			return e, true
		}
	}
	return workforce.FormatEntry{}, false
}
