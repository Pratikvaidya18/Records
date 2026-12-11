package notices

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// TestDecideMatchesLegacyTree proves the data-driven Decide gives exactly the
// output of the hard-coded tree it replaced, over every state branch, both
// spheres, headcount edges and every option/field condition.
func TestDecideMatchesLegacyTree(t *testing.T) {
	p := loadPack(t)
	states := []string{"", "Maharashtra", "Karnataka", "Tamil Nadu", "Andhra Pradesh", "Rajasthan", "Gujarat", "Telangana",
		"Ladakh", "Mizoram", "Uttar Pradesh", "Kerala", "Delhi", "Goa", "Puducherry", "West Bengal", "Punjab"}
	yn := []string{"", "Yes"}
	bools := []*bool{nil, ptrBool(true), ptrBool(false)}
	cases := 0
	for _, st := range states {
		for _, sphere := range []string{"State", "Central"} {
			for _, n := range []int{0, 5, 10, 299, 300} {
				for _, women := range yn {
					for _, flags := range yn { // shift, clra, ismw, old law, draft, extra
						for _, ol := range bools {
							for _, dr := range bools {
								for _, lists := range []bool{false, true} {
									f := map[string]string{"state": st, "sphere": sphere, "women_employed": women, "shift_working": flags,
										"clra_applicable": flags, "ismw_applicable": flags, "include_old_law": flags, "include_draft_rule_notices": flags}
									if n > 0 {
										f["employees_count"] = strconv.Itoa(n)
									}
									if flags != "" && lists {
										f["extra_languages"] = "ta"
									}
									e := Effective{Fields: map[string]Value{}, Lists: map[string][]map[string]string{}, ListSources: map[string]string{}}
									for k, v := range f {
										if v != "" {
											e.Fields[k] = Value{Value: v}
										}
									}
									if lists {
										for _, l := range []string{"fines", "icc", "rest_days", "shifts", "wage_rates"} {
											e.Lists[l] = []map[string]string{{"x": "1"}}
										}
									}
									opts := Options{IncludeOldLaw: ol, IncludeDraft: dr}
									got, want := p.Decide(e, opts), p.legacyDecide(e, opts)
									if !reflect.DeepEqual(got, want) {
										t.Fatalf("state=%q sphere=%s n=%d fields=%v opts=%+v\n got %+v\nwant %+v", st, sphere, n, f, opts, got, want)
									}
									cases++
								}
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%d cases identical", cases)
}

func ptrBool(b bool) *bool { return &b }

// TestDecideReadsConfig proves Decide reads the tree, headcount cut-offs and
// language map from the config rather than from code.
func TestDecideReadsConfig(t *testing.T) {
	p := loadPack(t)
	cfg, err := ParseApplicabilityConfig(applicabilityJSON)
	if err != nil {
		t.Fatal(err)
	}
	// raise the POSH cut-off and drop Maharashtra's state items
	for i := range cfg.EverySphere {
		if cfg.EverySphere[i].ID == "CA-CEN-POSH-01" {
			cfg.EverySphere[i].MinEmployees = 50
		}
	}
	var keep []ApplicabilityState
	for _, s := range cfg.States {
		if s.State != "Maharashtra" {
			keep = append(keep, s)
		}
	}
	cfg.States = keep
	cfg.LocalLanguage = map[string]string{}
	p.Applicability = cfg
	e := Effective{Fields: map[string]Value{"state": {Value: "Maharashtra"}, "employees_count": {Value: "20"}}, Lists: map[string][]map[string]string{}}
	res := p.Decide(e, Options{})
	for _, it := range res.Items {
		if it.ItemID == "CA-CEN-POSH-01" || strings.HasPrefix(it.ItemID, "ST-MH-") || it.ItemID == "LC-ALL-COW-01" {
			t.Errorf("%s still applied after the config removed it", it.ItemID)
		}
	}
	found := false
	for _, g := range res.Gaps {
		if strings.HasPrefix(g, "Maharashtra: state-specific notices") {
			found = true
		}
	}
	if !found {
		t.Errorf("no not-in-pack gap for a state the config does not list: %v", res.Gaps)
	}
	p.Applicability = nil
	res = p.Decide(e, Options{})
	ids := map[string]bool{}
	for _, it := range res.Items {
		ids[it.ItemID] = true
	}
	if !ids["CA-CEN-POSH-01"] || !ids["ST-MH-SE-01"] || !ids["LC-ALL-COW-01"] {
		t.Errorf("embedded default lost items: %v", ids)
	}
}

func TestParseApplicabilityConfigRejectsBad(t *testing.T) {
	for _, b := range []string{`{}`, `{"version":1,"default_language":"hi","always":[{"id":"A"}],"states":[{"state":"X"},{"state":"X"}]}`, `not json`} {
		if _, err := ParseApplicabilityConfig([]byte(b)); err == nil {
			t.Errorf("accepted %s", b)
		}
	}
}
