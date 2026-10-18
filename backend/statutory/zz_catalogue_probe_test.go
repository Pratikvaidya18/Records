package statutory

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestZZCatalogueProbe(t *testing.T) {
	b, _ := os.ReadFile("../library/catalogue.v2.json")
	var d struct{ Formats []workforce.FormatEntry }
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	sizes := map[string]int{}
	for _, e := range d.Formats {
		req := syntheticRequest(e)
		doc, err := prepare(req)
		if err != nil {
			k := err.Error()
			if len(k) > 90 {
				k = k[:90]
			}
			counts[k]++
			if counts[k] <= 2 {
				t.Logf("%s (%d cols): %v", e.ID, len(e.Columns), err)
			}
			continue
		}
		sizes[doc.Plan.PC.Size.Name+" pages="+strings.Repeat("#", len(doc.Plan.Pages))]++
	}
	t.Logf("errors %v", counts)
	t.Logf("sizes %v", sizes)
}
