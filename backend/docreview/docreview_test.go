// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package docreview

import (
	"strings"
	"testing"
)

var wageFmt = &Format{ID: "f17", FormCode: "Form XVII", Title: "Register of wages", Columns: []Column{
	{Label: "Employee code", Binding: "emp.code", Required: true, ValueRequired: true}, {Label: "Name of workman", Binding: "emp.name", Required: true, ValueRequired: true},
	{Label: "Days worked", Binding: "month.days_worked", Required: true, ValueRequired: true}, {Label: "PF", Binding: "deduct.pf", Required: true, ValueRequired: true}, {Label: "Remarks"}}}

func wageDoc(head []string, title string, rows ...[]string) Document {
	return Document{ID: "d1", FileName: "w.xlsx", FileKind: "xlsx", Label: "wage", Version: 1, Table: &Table{Title: []string{title}, Headers: head, Rows: rows}}
}

func TestFormatConformanceIsDeterministic(t *testing.T) {
	items := []Item{{Key: "wage", Label: "Wages", DocType: "wage_register", Kind: KindTable, Required: true, Format: wageFmt, RequireFormCode: true}}
	resolve := func(h string) string {
		if Norm(h) == "emp no" {
			return "emp.code"
		}
		return ""
	}
	// a synonym through the resolver, extra columns ignored, Remarks optional
	ok := Review(Input{Items: items, Resolve: resolve, Docs: []Document{wageDoc([]string{"Emp No", "Name of the workman", "Days Worked", "PF", "Bonus"}, "FORM XVII Register of wages",
		[]string{"E1", "A", "26", "1800", ""})}})
	if dr := ok.Docs["wage"]; !dr.FormatOK || !dr.ContentComplete {
		t.Fatalf("conforming: %+v", dr)
	}
	// Form XVIII is not Form XVII; a missing column is named
	bad := Review(Input{Items: items, Docs: []Document{wageDoc([]string{"Employee code", "Name of workman", "Days worked"}, "Form XVIII", []string{"E1", "A", "26"})}})
	dr := bad.Docs["wage"]
	if dr.FormatOK || len(dr.MissingColumns) != 1 || dr.MissingColumns[0] != "PF" || *dr.FormCodeFound {
		t.Fatalf("non-conforming: %+v", dr)
	}
	if !strings.Contains(strings.Join(dr.FormatReasons, " "), "“Form XVII” is not printed") {
		t.Fatalf("reasons: %v", dr.FormatReasons)
	}
}

func TestContentGapsAndRoster(t *testing.T) {
	items := []Item{{Key: "wage", Label: "Wages", DocType: "wage_register", Kind: KindTable, Required: true, Format: wageFmt}}
	res := Review(Input{Items: items, Roster: []Employee{{Code: "E1", Name: "A"}, {Code: "E2", Name: "B"}, {Code: "E3", Name: "C"}},
		Docs: []Document{wageDoc([]string{"Employee code", "Name of workman", "Days worked", "PF"}, "", []string{"E1", "A", "", "10"}, []string{"E2", "B", "26", "10"})}})
	dr := res.Docs["wage"]
	kinds := map[string]int{}
	for _, g := range dr.ContentGaps {
		kinds[g.Kind] = g.Count
	}
	if dr.ContentComplete || kinds["empty_column"] != 1 || kinds["incomplete_rows"] != 1 || kinds["missing_employees"] != 1 {
		t.Fatalf("gaps: %+v", dr.ContentGaps)
	}
}

func TestRoundRules(t *testing.T) {
	items := []Item{{Key: "a", Label: "A", Required: true}, {Key: "b", Label: "B", Required: true}, {Key: "c", Label: "C", Required: true}, {Key: "d", Label: "D"}}
	lim := Limits{Completeness: 3, Format: 3, Content: 3}
	res := Result{Docs: map[string]*DocResult{
		"b": {DocumentID: "db", FormatOK: false, FormatReasons: []string{"wrong columns"}},
		"c": {DocumentID: "dc", FormatOK: true, ContentComplete: false, ContentGaps: []ContentGap{{Message: "blank"}}},
	}}
	st := map[string]ItemState{}
	var ev []Event
	for round := 1; round <= 3; round++ {
		st, ev = Advance(items, st, res, lim)
		sum := Summarize(items, st, &res, nil, round, lim)
		if round < 3 && (sum.State != "awaiting_resubmission" || st["a"].Status != StMissing || st["b"].Status != StRejectedFormat || st["c"].Status != StIncomplete) {
			t.Fatalf("round %d: %+v", round, st)
		}
		if round == 3 {
			if st["a"].Status != StMissingFinal || st["b"].Status != StWithAuditor || st["c"].Status != StAcceptedIncomplete || st["d"].Status != StOptionalMissing {
				t.Fatalf("round 3: %+v", st)
			}
			if sum.State != "with_auditor" || sum.Compliance != "with_auditor" {
				t.Fatalf("summary: %+v", sum)
			}
			esc := false
			for _, e := range ev {
				esc = esc || e.Kind == "escalated" && e.ItemKey == "b"
			}
			if !esc {
				t.Fatalf("no escalation event: %+v", ev)
			}
			b := st["b"]
			b.Status = StAuditorAccepted
			st["b"] = b
			if sum := Summarize(items, st, &res, nil, 3, lim); sum.Compliance != "non_compliant" || len(sum.Reasons) != 2 {
				t.Fatalf("after the auditor: %+v", sum)
			}
		}
	}
}

func TestFiguresTolerance(t *testing.T) {
	rows := map[string][]RowRecord{
		RoleWage: {{Code: "E1", UAN: "100000000001", PF: 180000, HasPF: true}, {Code: "E2", UAN: "100000000002", PF: 180000, HasPF: true}},
		RoleECR:  {{ID: "100000000001", EE: 180050}, {ID: "100000000002", EE: 180000}},
	}
	present := map[string]bool{RoleWage: true, RoleECR: true}
	if f := CheckFigures(rows, 100, present); f.Status != "ok" {
		t.Fatalf("within ₹1: %+v", f)
	}
	f := CheckFigures(rows, 10, present)
	if f.Status != "mismatch" || len(f.Checks[0].Employees) != 1 {
		t.Fatalf("beyond 10 paise: %+v", f)
	}
	if f.Checks[1].Status != "not_run" {
		t.Fatalf("ESI without a file: %+v", f.Checks[1])
	}
}

func TestClassifierOnlySuggestsAndLabelWins(t *testing.T) {
	items := []Item{{Key: "wage", Label: "Wages", DocType: "wage_register", Kind: KindTable, Format: wageFmt}, {Key: "ot", Label: "Overtime", DocType: "overtime_register", Kind: KindTable}}
	d := wageDoc([]string{"Employee code", "Name of workman", "Days worked", "PF"}, "Form XVII")
	sg := ClassifyRules(d, items, nil)
	if sg.DocType != "wage_register" || sg.Confidence < 0.9 || len(sg.Reasons) == 0 || sg.Source != "rules" {
		t.Fatalf("suggestion: %+v", sg)
	}
	d.Label, d.Suggestion = "ot", &sg
	as, placed := Assign(items, []Document{d}, 0.7)
	if as[0].ItemKey != "ot" || as[0].By != "user_label" || as[0].Conflict == nil || placed["ot"] != 0 {
		t.Fatalf("label must win with the conflict noted: %+v", as[0])
	}
	d.Label = ""
	low := Suggestion{DocType: "wage_register", Confidence: 0.5, Reasons: []string{"weak"}, Source: "ai"}
	d.Suggestion = &low
	if as, _ := Assign(items, []Document{d}, 0.7); as[0].ItemKey != "" || !strings.Contains(as[0].Reason, "below") {
		t.Fatalf("a low-confidence suggestion placed the document: %+v", as[0])
	}
}
