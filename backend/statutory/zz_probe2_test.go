package statutory

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"interim-registers/render"
	"interim-registers/workforce"
)

func TestZZProbe2(t *testing.T) {
	b, _ := os.ReadFile("../library/catalogue.v2.json")
	var d struct{ Formats []workforce.FormatEntry }
	json.Unmarshal(b, &d)
	for _, e := range d.Formats {
		if e.ID == "se-new-delhi-form-form-h-register-of-employment-and-remuneration-of-employees-rule-14" || e.ID == "clra-karnataka-form-xiv-employment-card" || e.ID == "se-karnataka-employee-id-card-format" {
			_, err := prepare(syntheticRequest(e))
			if be, ok := err.(*render.BlockedError); ok {
				t.Logf("%+v", be.Blockers)
			}
			j, _ := json.MarshalIndent(map[string]any{"h": e.HeaderFields, "t": e.TitleLines, "f": e.FooterLines, "kind": e.Kind, "src": e.Source}, "", " ")
			fmt.Println(e.ID, string(j)[:min(1500, len(j))])
		}
	}
}
