package statutory

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

// TestUnboundColumnsAreNotIssued: columns with no known binding are not
// issued. A header-only form (zero columns) is blank by design and is not
// this error. One known binding is enough to issue the register.
func TestUnboundColumnsAreNotIssued(t *testing.T) {
	unbound := workforce.FormatEntry{
		ID:    "fmt-unbound",
		Title: "Unbound register",
		Kind:  "register",
		Columns: []workforce.Column{
			{Key: "c1", Label: "Column one", Binding: ""},
			{Key: "c2", Label: "Column two", Binding: ""},
		},
	}
	_, err := buildModel(workforce.RenderRequest{Entry: unbound})
	if err == nil || !strings.Contains(err.Error(), unbound.ID) || !strings.Contains(err.Error(), "has columns but none are bound to a data field; not issued") {
		t.Fatalf("unbound columns: %v", err)
	}

	bound := unbound
	bound.ID = "fmt-bound"
	bound.Columns = []workforce.Column{
		{Key: "c1", Label: "Serial", Binding: "calc.serial"},
		{Key: "c2", Label: "Still empty", Binding: ""},
	}
	if _, err := buildModel(workforce.RenderRequest{Entry: bound}); err != nil {
		t.Fatalf("one known binding must not be refused: %v", err)
	}

	// Header fields and zero columns already return as a form, not this error.
	form := workforce.FormatEntry{
		ID:    "fmt-form",
		Title: "Blank form",
		Kind:  "card",
		HeaderFields: []workforce.HeaderField{
			{Label: "Name of establishment", Binding: "loc.name"},
		},
	}
	m, err := buildModel(workforce.RenderRequest{Entry: form})
	if err != nil || m == nil || m.Mode != modeForm {
		t.Fatalf("header-only form: err=%v mode=%v", err, m)
	}
}
