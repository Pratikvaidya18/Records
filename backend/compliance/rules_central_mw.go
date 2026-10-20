// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"interim-registers/workforce"
)

// Central-sphere minimum wages (rules/central_mw.v1.json, encoded by
// tools/central_mw). An employee whose appropriate government for minimum
// wages is the Centre (workstream P's ResolveEmployeeMW: employee value,
// else the location's per-Act decision) is checked against these rows,
// never against the State's table.

//go:embed rules/central_mw.v1.json
var ruleCentralMWJSON []byte

type ruleCentralMWEntry struct {
	ID                  string               `json:"id"`
	ScheduledEmployment string               `json:"scheduled_employment"`
	EmploymentLabel     string               `json:"employment_label"`
	Area                string               `json:"area"`
	SkillCategory       string               `json:"skill_category"`
	EffectiveFrom       string               `json:"effective_from"`
	EffectiveTo         string               `json:"effective_to"`
	BasicDaily          int64                `json:"basic_daily"`
	VDADaily            int64                `json:"vda_daily"`
	TotalDaily          int64                `json:"total_daily"`
	DailyBasis          bool                 `json:"daily_basis"`
	Source              map[string]any       `json:"source"`
	Provenance          workforce.Provenance `json:"provenance"`
}

type ruleCentralMWDoc struct {
	Version string `json:"version"`
	Note    string `json:"note"`
	Areas   struct {
		Source  string            `json:"source"`
		A       []string          `json:"A"`
		B       []string          `json:"B"`
		C       string            `json:"C"`
		Aliases map[string]string `json:"aliases"`
		Note    string            `json:"note"`
	} `json:"area_classification"`
	Entries []ruleCentralMWEntry `json:"entries"`
}

var ruleCentralMW = func() ruleCentralMWDoc {
	var d ruleCentralMWDoc
	if err := json.Unmarshal(ruleCentralMWJSON, &d); err != nil {
		panic(fmt.Errorf("compliance: rules/central_mw.v1.json: %w", err))
	}
	return d
}()

func ruleCityKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.NewReplacer("-", " ", ".", "", "  ", " ").Replace(s)
}

// ruleCentralArea classifies a location's city into area A, B or C
// (Annexure I to the CLC orders). An unknown city is area C by Note 1 of
// the annexure, reported as such; no city means the area is not known.
func ruleCentralArea(loc *workforce.Location) (area, how string) {
	city := strings.TrimSpace(loc.City)
	if city == "" {
		return "", "city not recorded for " + loc.Name
	}
	key := ruleCityKey(city)
	for alias, canon := range ruleCentralMW.Areas.Aliases {
		if ruleCityKey(alias) == key {
			key = ruleCityKey(canon)
		}
	}
	for _, x := range ruleCentralMW.Areas.A {
		if ruleCityKey(x) == key {
			return "A", city + " is listed in area A"
		}
	}
	for _, x := range ruleCentralMW.Areas.B {
		if ruleCityKey(x) == key {
			return "B", city + " is listed in area B"
		}
	}
	return "C", city + " is not listed in areas A or B, so area C (Annexure I note 1; verify for suburbs of listed cities)"
}

// ruleCentralEmployment maps a recorded scheduled employment to the table's
// key; designation decides watch and ward with arms and mines below ground.
func ruleCentralEmployment(sched, desig string) string {
	s := strings.ToLower(sched + " " + desig)
	switch {
	case strings.Contains(s, "agricult"):
		return "agriculture"
	case strings.Contains(s, "construct") || strings.Contains(s, "road") || strings.Contains(s, "runway") || strings.Contains(s, "building"):
		return "construction"
	case strings.Contains(s, "mine") || strings.Contains(s, "mining"):
		return "mines"
	case strings.Contains(s, "loading") || strings.Contains(s, "unloading"):
		return "loading_unloading"
	case strings.Contains(s, "sweep") || strings.Contains(s, "cleaning"):
		return "sweeping_cleaning"
	case strings.Contains(s, "watch") || strings.Contains(s, "ward") || strings.Contains(s, "security") || strings.Contains(s, "guard"):
		if strings.Contains(s, "with arms") || strings.Contains(s, "armed") || strings.Contains(s, "gunman") {
			return "watch_ward_with_arms"
		}
		return "watch_ward_without_arms"
	}
	return ""
}

// centralFloor is the central-sphere monthly floor for a record.
func (c *vctx) centralFloor(p *prepared, em EmployeeMW) (mwFloorResult, bool) {
	emp := ruleCentralEmployment(em.ScheduledEmployment, p.emp.Designation)
	if emp == "" {
		return mwFloorResult{reason: "minimum wage (central sphere): scheduled employment not recorded or not one with a central rate on file (" + strings.TrimSpace(em.ScheduledEmployment) + ")"}, false
	}
	area, how := "", ""
	if emp == "mines" {
		area, how = "above_ground", "above ground (record 'below ground' in the designation for underground work)"
		if d := strings.ToLower(p.emp.Designation); strings.Contains(d, "below ground") || strings.Contains(d, "underground") {
			area, how = "below_ground", "below ground (designation)"
		}
	} else if area, how = ruleCentralArea(p.loc); area == "" {
		return mwFloorResult{reason: "minimum wage (central sphere): area A/B/C not known: " + how}, false
	}
	skill := c.mwSkill(p)
	var hit *ruleCentralMWEntry
	for i := range ruleCentralMW.Entries {
		e := &ruleCentralMW.Entries[i]
		if e.ScheduledEmployment != emp || e.Area != area || e.EffectiveFrom > p.first || (e.EffectiveTo != "" && e.EffectiveTo < p.first) {
			continue
		}
		if e.SkillCategory != "" && e.SkillCategory != skill {
			continue
		}
		hit = e
	}
	if hit == nil {
		if skill == "" && emp != "loading_unloading" && emp != "sweeping_cleaning" && !strings.HasPrefix(emp, "watch_ward") {
			return mwFloorResult{reason: "minimum wage (central sphere): skill category not supplied for some employees"}, false
		}
		return mwFloorResult{reason: fmt.Sprintf("minimum wage: no central-sphere rate on file for %s, area %s, in force on %s", emp, area, p.first)}, false
	}
	div, ok := c.e.reg.Lookup("min_wage.daily_divisor", "Central", "", p.first)
	if !ok {
		return mwFloorResult{reason: "minimum wage (central sphere): daily-to-monthly divisor not loaded"}, false
	}
	monthly := mul(big.NewRat(hit.TotalDaily, 1), mustDec(div.Value))
	note := fmt.Sprintf("central sphere (%s): %s, area %s — %s; ₹%d basic + ₹%d VDA = ₹%d a day × %s days; table %s", em.GovernmentSource, hit.EmploymentLabel, area, how,
		hit.BasicDaily, hit.VDADaily, hit.TotalDaily, div.Value, hit.ID)
	lbl := skill
	if lbl == "" {
		lbl = "all workers"
	}
	return mwFloorResult{monthly: monthly, label: lbl, source: "central_table", note: note, prov: hit.Provenance, param: &div}, true
}

// mwGovLabel names whose minimum a finding compares against.
func mwGovLabel(fl mwFloorResult, state string) string {
	if fl.source == "central_table" {
		return "Central Government"
	}
	return state
}
