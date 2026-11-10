package platform

import (
	"net/url"
	"strings"
	"testing"

	"interim-registers/compliance"
)

// ID-008 prints a suggested remediation in the advisory (it was blank).
func TestAdvisoryPrintsID008Remedy(t *testing.T) {
	const want = "Confirm whether these employee codes belong to the same person; merge the duplicate or correct the code."
	found := false
	for _, c := range compliance.Catalogue {
		if c.Code == "ID-008" {
			found = true
			if c.Remedy != want {
				t.Fatalf("catalogue remedy %q", c.Remedy)
			}
		}
	}
	if !found {
		t.Fatal("ID-008 not in the catalogue")
	}

	e, admin, _ := ptStateEnv(t, nil)
	list, err := e.srv.repo.ListDatasets(admin.org)
	if err != nil || len(list) == 0 {
		t.Fatalf("datasets %v", err)
	}
	ds := list[len(list)-1]
	if len(ds.Employees) < 2 {
		t.Fatal("too few employees")
	}
	// a synthetic duplicate: employee 1 becomes the same person as employee 0
	e0 := ds.Employees[0]
	dob, fat := nonEmpty(e0.DOB, "1990-01-01"), nonEmpty(e0.FatherOrSpouse, "Synthetic Parent")
	ds.Employees[0].DOB, ds.Employees[0].FatherOrSpouse = dob, fat
	ds.Employees[1].Name, ds.Employees[1].DOB, ds.Employees[1].FatherOrSpouse = e0.Name, dob, fat
	if err := e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	// Premium through the supported TEST MODE checkout (no real payment)
	if r := admin.do("POST", "/checkout", map[string]any{"plan_id": "premium", "tier": "premium", "months": 1, "headcount": 50}); r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	period := "2026-08"
	dsID := ds.ID
	rep := bExpect(t, admin.do("GET", "/advisory?dataset_id="+url.QueryEscape(dsID)+"&period="+period, nil), 200, "")
	var th map[string]any
	for _, x := range rep["themes"].([]any) {
		if m := x.(map[string]any); m["code"] == "ID-008" {
			th = m
		}
	}
	if th == nil {
		t.Fatalf("no ID-008 theme in %v; period %s summary %v mandatory %v e0 %v e1 %v", rep["themes"], period, rep["summary"], rep["mandatory"], ds.Employees[0], ds.Employees[1])
	}
	if th["remedy"] != want {
		t.Fatalf("remedy %q", th["remedy"])
	}
	// the printed report carries it after "Suggested remediation:"
	built := &advisoryReport{Themes: []advisoryTheme{{Code: "ID-008", Title: "Same person under two employee codes", Severity: "warning", Count: 1, Remedy: want, Employees: []string{}, Examples: []string{}}},
		Summary: map[string]int{}, Mandatory: map[string]any{}, Dataset: map[string]any{"name": "x"}}
	doc, _, err := advisoryHTML(built, "Demo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "Suggested remediation:</b> Confirm whether these employee codes belong to the same person") {
		t.Fatal("printed advisory lacks the ID-008 remedy")
	}
}

// A check without a fix hint still gets a suggested remediation.
func TestAdvisoryFallbackRemedy(t *testing.T) {
	if r := fallbackRemedy("DQ-008"); r == "" {
		t.Fatal("empty")
	}
	for _, c := range compliance.Catalogue {
		if c.Code == "DQ-008" && !strings.Contains(c.Remedy, "P, A, L, WO, H or HD") {
			t.Fatalf("DQ-008 remedy %q", c.Remedy)
		}
	}
	if r := fallbackRemedy("NO-SUCH"); r != "Correct the rows listed above in the file, then run the checks again." {
		t.Fatalf("unknown %q", r)
	}
	n := 0
	for _, r := range compliance.Rules().Rules {
		if r.FixHint == "" && fallbackRemedy(r.ID) == "" {
			n++
		}
	}
	if n > 0 {
		t.Fatalf("%d rules without a remediation", n)
	}
}
