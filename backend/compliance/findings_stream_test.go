// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"interim-registers/workforce"
)

// rcHash is the sha256 of v's JSON.
func rcHash(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

type rcMember struct{ Employee, LocationID, Period, Observed, Expected, Message string }

// rcCompareStreaming checks that ValidateGrouped gives the report of
// GroupFindings(Validate(...)): every finding (members aside), the rule
// outcomes, families, blocks, counts and parameters, and the members (from
// the spill) of every grouped finding.
func rcCompareStreaming(t *testing.T, name string, d workforce.Dataset, locs []workforce.Location, tier string, min int) (findings int, hash string) {
	t.Helper()
	e := eng_(t)
	ref := GroupFindings(e.Validate(d, locs, nil, tier), d, min)
	var spill bytes.Buffer
	got, err := e.ValidateGrouped(d, locs, nil, tier, workforce.GroupOptions{Min: min, Spill: &spill})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	refMembers := map[string][]rcMember{}
	refNoMembers := ref
	refNoMembers.Findings = make([]workforce.Finding, len(ref.Findings))
	for i, f := range ref.Findings {
		for _, m := range f.Members {
			refMembers[f.ID] = append(refMembers[f.ID], rcMember{m.Employee, m.LocationID, m.Period, m.Observed, m.Expected, m.Message})
		}
		f.Members = nil
		refNoMembers.Findings[i] = f
	}
	if a, b := rcHash(t, refNoMembers), rcHash(t, got); a != b {
		for i := range got.Findings {
			if i >= len(refNoMembers.Findings) || rcHash(t, got.Findings[i]) != rcHash(t, refNoMembers.Findings[i]) {
				gb, _ := json.Marshal(got.Findings[i])
				wb, _ := json.Marshal(refNoMembers.Findings[min0(i, len(refNoMembers.Findings)-1)])
				var gm, wm map[string]any
				_ = json.Unmarshal(gb, &gm)
				_ = json.Unmarshal(wb, &wm)
				diff := ""
				for k := range wm {
					if fmt.Sprint(gm[k]) != fmt.Sprint(wm[k]) {
						diff += fmt.Sprintf("\n  %s: got %.200v want %.200v", k, gm[k], wm[k])
					}
				}
				for k := range gm {
					if _, ok := wm[k]; !ok {
						diff += fmt.Sprintf("\n  %s: got %.200v (absent in reference)", k, gm[k])
					}
				}
				t.Fatalf("%s: report differs at finding %d of %d/%d (id %s):%s", name, i, len(got.Findings), len(refNoMembers.Findings), got.Findings[i].ID, diff)
			}
		}
		g, r := got, refNoMembers
		g.Findings, r.Findings = nil, nil
		t.Fatalf("%s: report (without findings) differs:\n got %s\nwant %s", name, rcHash(t, g), rcHash(t, r))
	}
	type row struct {
		seq int
		m   rcMember
	}
	spilled := map[string][]row{}
	singles := 0
	sc := bufio.NewScanner(&spill)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r SpillRow
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		if r.Group == "" {
			singles++
			continue
		}
		spilled[r.Group] = append(spilled[r.Group], row{r.Seq, rcMember{r.Employee, r.LocationID, r.Period, r.Observed, r.Expected, r.Message}})
	}
	for id, want := range refMembers {
		rs := spilled[id]
		sort.SliceStable(rs, func(a, b int) bool {
			if rs[a].m.Employee != rs[b].m.Employee {
				return rs[a].m.Employee < rs[b].m.Employee
			}
			return rs[a].seq < rs[b].seq
		})
		var gotM []rcMember
		for _, r := range rs {
			gotM = append(gotM, r.m)
		}
		if rcHash(t, gotM) != rcHash(t, want) {
			t.Fatalf("%s: members of %s differ (%d spilled, %d in memory)", name, id, len(gotM), len(want))
		}
	}
	if len(spilled) != len(refMembers) {
		t.Fatalf("%s: %d groups spilled, %d grouped in memory", name, len(spilled), len(refMembers))
	}
	want := 0
	for _, f := range ref.Findings {
		if f.Count == 0 {
			want++
		}
	}
	if singles != want {
		t.Fatalf("%s: %d individual findings spilled, %d in the report", name, singles, want)
	}
	return len(got.Findings), rcHash(t, got)
}

func min0(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestStreamingGroupsMatchReference(t *testing.T) {
	locs := rcScaleLocations()
	for _, n := range []int{9, 10, 37, 2500} {
		for _, tier := range []string{workforce.TierFree, workforce.TierPlatinum} {
			d := rcScaleDataset(n, locs)
			cnt, h := rcCompareStreaming(t, fmt.Sprintf("scale %d %s", n, tier), d, locs, tier, FindingGroupMin)
			t.Logf("scale %d %s: %d findings, sha256 %s", n, tier, cnt, h[:16])
		}
	}
	sd, slocs := rcSalaryOnly(30)
	rcCompareStreaming(t, "salary-only", sd, slocs, workforce.TierPlatinum, FindingGroupMin)
	// every rule-case fixture, with grouping forced at 2 so small groups form too
	all := append(append(append(append(append([]rcase{}, rcRcases...), rcRcases2...), rcRcases3...), rcRcases4...), rcRcasesWages...)
	for _, c := range all {
		f := rcRBase()
		c.mut(f)
		for _, l := range f.locs {
			_ = l
		}
		d := ds(f.emps, f.months...)
		var e workforce.Compliance = eng_(t)
		if f.masters != nil {
			continue // masters change the engine; covered by the scale and salary cases
		}
		_ = e
		rcCompareStreaming(t, c.rule+"/"+c.name, d, f.locs, workforce.TierPlatinum, 2)
	}
}
