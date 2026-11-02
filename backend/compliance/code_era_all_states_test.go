package compliance

import (
	"encoding/csv"
	"os"
	"sort"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// TestCodeMonthAllStatesNoRepealedFormats resolves October 2026 (a Labour
// Code month) for one establishment of every type in every state of the real
// library: no format of a repealed Act may be applicable, only the continuing
// state Acts (Shops & Establishments, PT, LWF) keep old-law formats, and each
// Code is served by the state's own formats or by the Central fallback.
// RECORDS_CODE_ERA_CSV=<path> writes the per-state basis table.
func TestCodeMonthAllStatesNoRepealedFormats(t *testing.T) {
	lib := realLib(t)
	states := map[string]bool{}
	for _, f := range lib.All() {
		if f.State != "Central" {
			states[f.State] = true
		}
	}
	var list []string
	for s := range states {
		list = append(list, s)
	}
	sort.Strings(list)
	var locs []workforce.Location
	for i, s := range list {
		locs = append(locs, workforce.Location{ID: "L" + string(rune('A'+i/26)) + string(rune('A'+i%26)), Name: s + " works", State: s,
			EstablishmentTypes: []string{"shop", "commercial", "factory", "contractor_site", "bocw_site"}})
	}
	const per = "2026-10"
	items := eng_(t).Resolve(lib, locs, workforce.BundleRequest{PeriodFrom: per, PeriodTo: per})
	stateOf := map[string]string{}
	for _, l := range locs {
		stateOf[l.ID] = l.State
	}
	type key struct{ state, act string }
	basis := map[key]map[string]bool{}
	add := func(k key, v string) {
		if basis[k] == nil {
			basis[k] = map[string]bool{}
		}
		basis[k][v] = true
	}
	for _, a := range items {
		st := stateOf[a.LocationID]
		if strings.HasPrefix(a.FormatID, "format_not_supplied:") {
			continue
		}
		e, ok := lib.Get(a.FormatID)
		if !ok {
			continue
		}
		switch {
		case a.State == "applicable" && e.Regime == RegimePreCode && !continuingActs[e.ActCode]:
			t.Errorf("%s %s: repealed old-law format %s (%s %s) applicable: %s", st, per, e.ID, e.ActCode, e.FormCode, a.Reason)
		case a.State == "applicable" && e.Regime == RegimeLabourCode && e.State == "Central":
			add(key{st, e.ActCode}, "central_fallback")
		case a.State == "applicable" && e.Regime == RegimeLabourCode:
			add(key{st, e.ActCode}, "state_final")
		case a.State == "not_applicable" && e.Regime == RegimeLabourCode && e.State == st:
			add(key{st, e.ActCode}, "state_draft_not_used:"+e.RulesStatus)
		}
	}
	for _, s := range list {
		for _, act := range []string{"code_wages", "code_ss", "code_oshwc"} {
			b := basis[key{s, act}]
			if !b["central_fallback"] && !b["state_final"] {
				t.Errorf("%s %s: no Labour Code format applicable for %s", s, per, act)
			}
		}
	}
	if p := os.Getenv("RECORDS_CODE_ERA_CSV"); p != "" {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		w := csv.NewWriter(f)
		w.Write([]string{"state", "act", "basis"})
		for _, s := range list {
			for _, act := range []string{"code_wages", "code_ss", "code_oshwc", "code_ir"} {
				var vs []string
				for v := range basis[key{s, act}] {
					vs = append(vs, v)
				}
				sort.Strings(vs)
				w.Write([]string{s, act, strings.Join(vs, ";")})
			}
		}
		w.Flush()
		f.Close()
	}
}
