// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

// Minimum-wage government per employee.
//
// The scheduled employment, and with it the appropriate government for
// minimum wages, can differ between employees at one location: at a port,
// staff in the port's own work may be in a Central scheduled employment
// while canteen staff are in the State's. Each employee may carry
// mw_scheduled_employment and mw_appropriate_government; otherwise both come
// from the location (its per-Act decision for the Minimum Wages Act, or for
// the Code on Wages from 21-11-2025) and its industry. Every value reports
// where it came from.

import (
	"strings"

	"interim-registers/workforce"
)

// MWLocationDefault is a location's minimum-wage default.
type MWLocationDefault struct {
	Act                 string `json:"act"` // mw | code_wages
	Government          string `json:"government"`
	GovernmentSource    string `json:"government_source"`
	GovernmentReason    string `json:"government_reason"`
	ScheduledEmployment string `json:"scheduled_employment"`
	ScheduledSource     string `json:"scheduled_source"`
}

// EmployeeMW is the minimum-wage decision for one employee on one date.
type EmployeeMW struct {
	EmployeeCode        string `json:"employee_code"`
	LocationID          string `json:"location_id"`
	Date                string `json:"date"`
	Act                 string `json:"act"`
	Government          string `json:"government"` // central | state
	GovernmentSource    string `json:"government_source"`
	Area                string `json:"area"` // "Central" or the State
	ScheduledEmployment string `json:"scheduled_employment"`
	ScheduledSource     string `json:"scheduled_source"`
	Zone                string `json:"zone"`
	ZoneSource          string `json:"zone_source"`
	Skill               string `json:"skill"`
	SkillSource         string `json:"skill_source"`
	Basis               string `json:"basis"`
}

// codesCommence is the Labour Codes commencement (D-015).
const codesCommence = "2025-11-21"

func mwActOn(date string) string {
	if date >= codesCommence {
		return "code_wages"
	}
	return "mw"
}

// MWDefaultFor is the location default from its per-Act decisions and
// effective industry.
func MWDefaultFor(l LayeredLocation, eff EffectiveSettings, govs []ActGovernment, date string) MWLocationDefault {
	d := MWLocationDefault{Act: mwActOn(date)}
	for _, g := range govs {
		if g.ActCode == d.Act {
			d.Government, d.GovernmentSource, d.GovernmentReason = g.Government, "location per-Act decision ("+g.DecidedBy+")", g.Reason
		}
	}
	if d.Government == "" {
		d.Government, d.GovernmentSource = "state", "default"
	}
	switch {
	case strings.TrimSpace(l.MWScheduledEmployment) != "":
		d.ScheduledEmployment, d.ScheduledSource = strings.TrimSpace(l.MWScheduledEmployment), SrcLocationOverride
	case eff.Industry.Value != "":
		d.ScheduledEmployment, d.ScheduledSource = industryLabel(eff.Industry.Value), SrcLocationIndustry
	default:
		d.ScheduledSource = SrcNotSet
	}
	return d
}

func industryLabel(k string) string {
	if t, err := Sphere(); err == nil {
		if x, ok := t.Industry(k); ok {
			return x.Label
		}
	}
	return k
}

// ResolveEmployeeMW decides the minimum-wage government, area, scheduled
// employment, zone and skill of one employee at loc on date (YYYY-MM-DD or
// the first day of the wage month). def is the location default; nil
// derives it from the location alone (its per-Act map when set, else its
// appropriate_government, else State).
func ResolveEmployeeMW(e workforce.Employee, loc workforce.Location, date string, def *MWLocationDefault) EmployeeMW {
	if def == nil {
		d := MWLocationDefault{Act: mwActOn(date), Government: "state", GovernmentSource: "default", ScheduledSource: SrcNotSet}
		switch g := loc.AGByAct[d.Act]; {
		case g == "central" || g == "state":
			d.Government, d.GovernmentSource = g, "location per-Act decision"
		case strings.EqualFold(loc.AppropriateGovernment, "central"):
			d.Government, d.GovernmentSource = "central", SrcLocationRecord
		}
		def = &d
	}
	m := EmployeeMW{EmployeeCode: e.Code, LocationID: loc.ID, Date: date, Act: def.Act, Government: def.Government, GovernmentSource: def.GovernmentSource,
		ScheduledEmployment: def.ScheduledEmployment, ScheduledSource: def.ScheduledSource, Zone: loc.MWZone, ZoneSource: SrcLocationRecord,
		Skill: e.SkillCategory, SkillSource: SrcEmployee}
	if g := strings.ToLower(strings.TrimSpace(e.MWAppropriateGovernment)); g == "central" || g == "state" {
		m.Government, m.GovernmentSource = g, SrcEmployee
	}
	if s := strings.TrimSpace(e.MWScheduledEmployment); s != "" {
		m.ScheduledEmployment, m.ScheduledSource = s, SrcEmployee
	}
	if m.Zone == "" {
		m.ZoneSource = SrcNotSet
	}
	if m.Skill == "" {
		m.SkillSource = SrcNotSet
	}
	m.Area = loc.State
	m.Basis = "State minimum wages for the scheduled employment in " + loc.State
	if m.Government == "central" {
		m.Area = "Central"
		m.Basis = "Central Government minimum wages for the scheduled employment (central sphere)"
	}
	return m
}
