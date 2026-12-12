package platform

import (
	"os"
	"strings"
	"testing"
)

func TestSeedNamesCountriesWithoutInventingForms(t *testing.T) {
	b, err := os.ReadFile("../storage/seed.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	for _, need := range []string{
		"'in-labour', 'forms_not_in_this_database'",
		"'ae-labour', 'partial'",
		"'gb-labour', 'partial'",
		"'sg-labour', 'partial'",
		"'au-labour', 'partial'",
		"'us-labour', 'partial'",
		"'sa-labour', 'not_loaded'",
		"'de-labour', 'not_loaded'",
		"'in-tax', 'not_loaded'",
		"'Karnataka'",
		"Not a form library",
	} {
		if !strings.Contains(sql, need) {
			t.Errorf("missing %s", need)
		}
	}
	if strings.Contains(sql, "Form ") || strings.Contains(sql, "INSERT INTO records.format") {
		t.Error("the seed must not invent a prescribed form")
	}
}
