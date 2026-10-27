// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Grouping of per-employee findings (GAPS PG-L08). On a real upload a rule
// such as "joining date missing" fires once per employee; the report then
// shows hundreds of identical rows. GroupFindings folds the findings of one
// rule, location, period, field and severity into a single finding with the
// count, sample employee codes and every member (for the export) once there
// are at least min of them. Severity, tier, blocking and rule are kept. When
// the field is empty in every record of the upload, or the upload's mapping
// says the column was not mapped, the cause is the column, not the data.

// FindingGroupMin is the number of findings at which grouping starts.
const FindingGroupMin = 10

const groupSamples = 5

// Grouping causes on a grouped finding.
const (
	CauseColumnNotMapped = "column_not_mapped"
	CauseColumnEmpty     = "column_empty"
	CauseData            = "data"
)

type groupKey struct{ check, rule, loc, period, field, severity string }

// GroupFindings returns the report with its findings grouped; the report's
// rule outcomes and register blocks still count the individual findings.
func GroupFindings(rep workforce.ValidationReport, ds workforce.Dataset, min int) workforce.ValidationReport {
	if min < 2 {
		min = FindingGroupMin
	}
	groups := map[groupKey][]int{}
	for i, f := range rep.Findings {
		if f.Employee == "" {
			continue
		}
		k := groupKey{f.Check, f.RuleID, f.LocationID, f.Period, f.Field, f.Severity}
		groups[k] = append(groups[k], i)
	}
	present := newFieldPresence(ds)
	out := make([]workforce.Finding, 0, len(rep.Findings))
	done := map[groupKey]bool{}
	for _, f := range rep.Findings {
		k := groupKey{f.Check, f.RuleID, f.LocationID, f.Period, f.Field, f.Severity}
		idx := groups[k]
		if f.Employee == "" || len(idx) < min {
			out = append(out, f)
			continue
		}
		if done[k] {
			continue
		}
		done[k] = true
		members := make([]workforce.Finding, 0, len(idx))
		for _, i := range idx {
			members = append(members, rep.Findings[i])
		}
		out = append(out, groupOf(members, present))
	}
	rep.FindingsBeforeGrouping = len(rep.Findings)
	rep.Findings = out
	return rep
}

func groupOf(members []workforce.Finding, present *fieldPresence) workforce.Finding {
	tmpl := members[0]
	sort.SliceStable(members, func(a, b int) bool { return members[a].Employee < members[b].Employee })
	codes := make([]string, 0, len(members))
	expected := members[0].Expected
	list := make([]workforce.FindingMember, 0, len(members))
	for _, m := range members {
		codes = append(codes, m.Employee)
		if m.Expected != expected {
			expected = ""
		}
		list = append(list, workforce.FindingMember{Employee: m.Employee, LocationID: m.LocationID, Period: m.Period, Observed: m.Observed, Expected: m.Expected, Message: m.Message})
	}
	return groupFromTemplate(tmpl, codes, expected, list, present)
}

// groupFromTemplate builds a grouped finding from its first member (in report
// order), the sorted employee codes, the common expected value ("" when the
// members differ) and, when held in memory, the members.
func groupFromTemplate(g workforce.Finding, codes []string, expected string, members []workforce.FindingMember, present *fieldPresence) workforce.Finding {
	n := len(codes)
	g.Members = members
	g.ID = strings.Join([]string{"group", g.Check, g.Period, g.LocationID, g.Field, g.Severity}, ":")
	g.Employee, g.Trace, g.Source = "", nil, ""
	g.Count, g.Employees = n, codes
	g.Observed = fmt.Sprintf("%d employees", n)
	if expected != "" {
		g.Expected = expected
	} else {
		g.Expected = "varies (see the list)"
	}
	sample := codes
	if len(sample) > groupSamples {
		sample = sample[:groupSamples]
	}
	title := g.Message
	if r := ruleByID[g.RuleID]; r != nil {
		title = r.Title
	}
	g.Cause = present.cause(g.Field)
	switch g.Cause {
	case CauseColumnNotMapped:
		g.Message = fmt.Sprintf("Column not mapped: %s is not mapped from the source, so %s applies to all %d employees here. Map the column (or confirm the source has no such column) instead of correcting each employee.", fieldLabel(g.Field), strings.TrimSuffix(title, "."), n)
	case CauseColumnEmpty:
		g.Message = fmt.Sprintf("Column not mapped or empty: no record in this upload has %s, so %s applies to all %d employees here. Check the column mapping (or the source column) before correcting each employee.", fieldLabel(g.Field), strings.TrimSuffix(title, "."), n)
	default:
		g.Message = fmt.Sprintf("%s: %d employees.", strings.TrimSuffix(title, "."), n)
	}
	g.Message += " For example " + strings.Join(sample, ", ") + map[bool]string{true: " and " + fmt.Sprint(n-len(sample)) + " more (full list in the export).", false: "."}[n > len(sample)]
	return g
}

func fieldLabel(f string) string {
	switch {
	case strings.HasPrefix(f, "att.day"):
		return "daily attendance"
	case f == "gross":
		return "the earning components"
	}
	return strings.TrimPrefix(strings.TrimPrefix(f, "emp."), "month.")
}

// fieldPresence answers whether any record of the upload carries a field.
type fieldPresence struct {
	ds     workforce.Dataset
	mapped map[string]bool
	memo   map[string]bool
}

func newFieldPresence(ds workforce.Dataset) *fieldPresence {
	p := &fieldPresence{ds: ds, memo: map[string]bool{}}
	if len(ds.MappedFields) > 0 {
		p.mapped = map[string]bool{}
		for _, f := range ds.MappedFields {
			p.mapped[f] = true
		}
	}
	return p
}

// cause names why a field-level finding repeats: the column is not mapped
// (from the upload's mapping), or no record has the field at all.
func (p *fieldPresence) cause(field string) string {
	key := canonicalField(field)
	if key == "" {
		return CauseData
	}
	if p.mapped != nil && !p.mapped[key] {
		return CauseColumnNotMapped
	}
	if !p.any(key) {
		return CauseColumnEmpty
	}
	return CauseData
}

// canonicalField maps a finding field to the mapping key it comes from.
func canonicalField(f string) string {
	switch {
	case strings.HasPrefix(f, "att.day"):
		return "attendance"
	case f == "gross":
		return "earnings"
	case strings.HasPrefix(f, "emp.") || strings.HasPrefix(f, "earn.") || strings.HasPrefix(f, "deduct."):
		return f
	case strings.Contains(f, "."), strings.Contains(f, "+"), strings.Contains(f, " "):
		return ""
	}
	return "month." + f
}

func (p *fieldPresence) any(key string) bool {
	if v, ok := p.memo[key]; ok {
		return v
	}
	v := p.scan(key)
	p.memo[key] = v
	return v
}

func (p *fieldPresence) scan(key string) bool {
	switch {
	case key == "attendance":
		for _, m := range p.ds.Months {
			for _, a := range m.Attendance {
				if strings.TrimSpace(a) != "" {
					return true
				}
			}
		}
		return false
	case key == "earnings":
		// a gross check repeats for every employee when only one earning
		// column (or none) was brought in: the components are not mapped
		keys := map[string]bool{}
		for _, m := range p.ds.Months {
			for k, v := range m.Earnings {
				if strings.TrimSpace(v) != "" {
					keys[k] = true
				}
			}
		}
		return len(keys) > 1
	case strings.HasPrefix(key, "earn."):
		k := strings.TrimPrefix(key, "earn.")
		for _, m := range p.ds.Months {
			if strings.TrimSpace(m.Earnings[k]) != "" {
				return true
			}
		}
		return false
	case strings.HasPrefix(key, "deduct."):
		k := strings.TrimPrefix(key, "deduct.")
		for _, m := range p.ds.Months {
			if strings.TrimSpace(m.Deductions[k]) != "" {
				return true
			}
		}
		return false
	case strings.HasPrefix(key, "emp."):
		tag := strings.TrimPrefix(key, "emp.")
		for i := range p.ds.Employees {
			if v, ok := jsonField(reflect.ValueOf(p.ds.Employees[i]), tag); !ok || v != "" {
				return true // unknown fields are not blamed on the mapping
			}
		}
		return false
	}
	tag := strings.TrimPrefix(key, "month.")
	for i := range p.ds.Months {
		if v, ok := jsonField(reflect.ValueOf(p.ds.Months[i]), tag); !ok || v != "" {
			return true
		}
	}
	return false
}

// jsonField returns the trimmed string value of the struct field with json tag tag.
func jsonField(v reflect.Value, tag string) (string, bool) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		name := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		if name == tag && v.Field(i).Kind() == reflect.String {
			return strings.TrimSpace(v.Field(i).String()), true
		}
	}
	return "", false
}
