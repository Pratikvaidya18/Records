package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"reflect"
	"testing"
)

func qaHeaderDiscover(t *testing.T, kind string, rows [][]string) *SourceDiscovery {
	t.Helper()
	var raw []byte
	if kind == "xlsx" {
		raw = modesXLSX(t, rows, true)
	} else {
		var b bytes.Buffer
		w := csv.NewWriter(&b)
		w.WriteAll(rows)
		if w.Error() != nil {
			t.Fatal(w.Error())
		}
		raw = b.Bytes()
	}
	d, e := discoverSource("qa."+kind, raw, nil)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func TestIndependentHeaderModesEvidence(t *testing.T) {
	for _, kind := range []string{"csv", "xlsx"} {
		for _, n := range []int{0, 2, 3} {
			t.Run(fmt.Sprintf("%s-%d", kind, n), func(t *testing.T) {
				rows := [][]string{}
				for h := 0; h < n; h++ {
					rows = append(rows, []string{"September 2026", "", "Duplicate"})
				}
				rows = append(rows, []string{"0001", "Plant", "120"}, []string{"0002", "Plant", "230"})
				d := qaHeaderDiscover(t, kind, rows)
				s := noHeader(2, 3)
				if n > 0 {
					hrs := []int{}
					for h := 1; h <= n; h++ {
						hrs = append(hrs, h)
					}
					s = multiHeader(hrs, n+2)
				}
				out, e := confirmSource(d, modeRequest(d, s))
				if e != nil {
					t.Fatal(e)
				}
				tab := out[0].Table
				if len(tab.Rows) != 2 || tab.Rows[0].RowNumber != n+1 || tab.Rows[0].Values["column_1"] != "0001" {
					t.Fatalf("first record lost: %+v", tab.Rows)
				}
				for ci, c := range tab.SourceColumns {
					if len(c.RawHeaders) != n {
						t.Fatal(c)
					}
					for h, raw := range c.RawHeaders {
						if raw.Row != h+1 || raw.Column != ci+1 || raw.Value != rows[h][ci] {
							t.Fatal("raw evidence changed", raw)
						}
					}
				}
				tab.Approved = true
				tab.Grain = "monthly"
				tab.Mappings = map[string]string{"column_1": "employee_id", "column_2": "establishment", "column_3": "gross_wages"}
				b := &Batch{Tables: []Table{tab}}
				validate(b)
				for _, f := range b.Canonical {
					if f.Period != "" {
						t.Fatal("period inferred from title", f)
					}
				}
				blocked := false
				for _, f := range b.Findings {
					blocked = blocked || f.Code == "PERIOD_MISMATCH"
				}
				if !blocked {
					t.Fatal("missing period not blocked")
				}
			})
		}
	}
}
func TestIndependentHeaderModesInvalidSelections(t *testing.T) {
	base := [][]string{{"Group", "", ""}, {"ID", "Pay", "Pay"}, {"001", "100", "20"}, {"002", "200", "30"}}
	mutations := map[string]func(*SelectionRequest){
		"negative-first-row": func(r *SelectionRequest) { r.Tables[0].FirstDataRow = -1 }, "beyond-last-row": func(r *SelectionRequest) { r.Tables[0].LastDataRow = 5 }, "negative-column": func(r *SelectionRequest) { r.Tables[0].FirstColumn = 0 }, "column-limit": func(r *SelectionRequest) { r.Tables[0].LastColumn = 101 }, "header-data-overlap": func(r *SelectionRequest) { r.Tables[0].HeaderRows = []int{1, 3} }, "header-zero": func(r *SelectionRequest) { r.Tables[0].HeaderRows = []int{0, 2} }, "header-negative": func(r *SelectionRequest) { r.Tables[0].HeaderRows = []int{-1, 2} }, "excluded-header": func(r *SelectionRequest) { r.ExcludedRows = []ExcludedSourceRow{{"sheet-1", 1, "reviewed"}} }, "wrong-composition-keys": func(r *SelectionRequest) {
			delete(r.Tables[0].Composition.Labels, "column_1")
			r.Tables[0].Composition.Labels["column_4"] = "ID"
		}, "no-review-reason": func(r *SelectionRequest) { r.Tables[0].Composition.Reason = " " }, "stale-file": func(r *SelectionRequest) { r.FileHash = "stale" }, "stale-sheet": func(r *SelectionRequest) { r.SheetHashes["sheet-1"] = "stale" }, "data-header-cross-table-overlap": func(r *SelectionRequest) {
			r.Tables = append(r.Tables, HeaderSelection{SheetID: "sheet-1", HeaderMode: "single", HeaderRow: 3, FirstDataRow: 4, LastDataRow: 4, FirstColumn: 1, LastColumn: 3})
		}, "unaccounted-cell": func(r *SelectionRequest) {
			r.Tables[0].LastColumn = 2
			delete(r.Tables[0].Composition.Labels, "column_3")
		},
	}
	for name, mut := range mutations {
		t.Run(name, func(t *testing.T) {
			d := qaHeaderDiscover(t, "csv", base)
			r := modeRequest(d, multiHeader([]int{1, 2}, 4))
			mut(&r)
			if _, e := confirmSource(d, r); e == nil {
				t.Fatal("unsafe selection accepted")
			}
		})
	}
	d := qaHeaderDiscover(t, "csv", base)
	r := modeRequest(d, multiHeader([]int{1, 2}, 4))
	d.Sheets[0].Rows[0][0] = "changed"
	if _, e := confirmSource(d, r); e == nil {
		t.Fatal("mutated grid accepted")
	}
}
func TestIndependentHeaderModesNoHeaderNeverReusable(t *testing.T) {
	setupIntake(t)
	d := qaHeaderDiscover(t, "csv", [][]string{{"001", "Plant", "20"}})
	out, e := confirmSource(d, modeRequest(d, noHeader(1, 3)))
	if e != nil {
		t.Fatal(e)
	}
	tab := out[0].Table
	tab.Mappings = map[string]string{"column_1": "employee_id"}
	saveMappingProfile(&Batch{ClientID: "demo", ID: "qa", Revision: 1}, &tab)
	if len(store.MappingProfiles) != 0 || tab.SavedProfile != nil {
		t.Fatal("headerless saved reusable profile")
	}
	suggestSavedProfiles("demo", &tab)
	if len(tab.ProfileSuggestions) != 0 || len(tab.ProfileReviewReasons) == 0 {
		t.Fatal("missing headerless restriction")
	}
}
func TestIndependentHeaderModesStructureDrift(t *testing.T) {
	setupIntake(t)
	makeTab := func(rows [][]string, labels map[string]string) Table {
		d := qaHeaderDiscover(t, "csv", rows)
		s := multiHeader([]int{1, 2}, 3)
		s.Composition.Labels = labels
		o, e := confirmSource(d, modeRequest(d, s))
		if e != nil {
			t.Fatal(e)
		}
		return o[0].Table
	}
	labels := map[string]string{"column_1": "ID", "column_2": "Basic", "column_3": "Extra"}
	rows := [][]string{{"Identity", "Pay", ""}, {"ID", "Amount", "Amount"}, {"001", "100", "20"}}
	original := makeTab(rows, labels)
	original.Mappings = map[string]string{"column_1": "employee_id", "column_2": "basic_wages", "column_3": "allowances"}
	saveMappingProfile(&Batch{ClientID: "demo", ID: "qa", Revision: 1}, &original)
	same := makeTab(rows, labels)
	suggestSavedProfiles("demo", &same)
	if len(same.ProfileSuggestions) != 1 || same.Approved || len(same.Mappings) > 0 {
		t.Fatal("suggestion not review-only")
	}
	for _, change := range []func([][]string){func(r [][]string) { r[0][2] = "Pay" }, func(r [][]string) { r[1][2] = "Amount changed" }} {
		copyRows := [][]string{}
		for _, r := range rows {
			copyRows = append(copyRows, append([]string(nil), r...))
		}
		change(copyRows)
		tab := makeTab(copyRows, labels)
		suggestSavedProfiles("demo", &tab)
		if len(tab.ProfileSuggestions) > 0 || reflect.DeepEqual(headerStructure(original), headerStructure(tab)) {
			t.Fatal("raw drift reused")
		}
	}
}
