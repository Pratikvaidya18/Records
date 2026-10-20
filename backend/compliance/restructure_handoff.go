// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"sort"

	"interim-registers/workforce"
)

// s.2(y) treatments of an earning in the 50% test.
const (
	S2YCore             = "core"                     // basic pay, DA: wages by definition
	S2YWages            = "wages"                    // remuneration not in the exclusion list, or decided as wages
	S2YExcluded         = "excluded"                 // excluded and counted towards the 50% proviso
	S2YExcludedOutside  = "excluded_outside_proviso" // excluded under clauses (j), (k): outside the 50% test
	S2YNotWages         = "not_wages"                // decided as not remuneration
	S2YOutsideMonth     = "outside_month"            // arrears, leave encashment: left out of the monthly test
	S2YUnknown          = "unknown"                  // nobody classified it: results that depend on it are not computed (R08.06)
	s2ySourceDefinition = "s.2(y) definition"
	s2ySourceDecision   = "organisation decision"
	s2ySourceDefault    = "default"
	s2ySourceNone       = "not classified"
)

// s2yTreatment is the single classification used by restructureLine and the
// restructuring workbook, so the workbook's figures are the analysis's.
func (e *Engine) s2yTreatment(k string) (treatment, clause, source string) {
	if k == "basic" || k == "da" {
		return S2YCore, "", s2ySourceDefinition
	}
	if d, ok := e.cls[k]; ok {
		switch d.Class {
		case ClassWages:
			return S2YWages, "", s2ySourceDecision
		case ClassExcluded:
			if proviso50[d.Clause] {
				return S2YExcluded, d.Clause, s2ySourceDecision
			}
			return S2YExcludedOutside, d.Clause, s2ySourceDecision
		}
		return S2YNotWages, "", s2ySourceDecision
	}
	switch {
	case excludedKeys[k] != "":
		return S2YExcluded, excludedKeys[k], s2ySourceDefault
	case outsideMonth[k]:
		return S2YOutsideMonth, "", s2ySourceDefault
	}
	// No decision and not named in s.2(y): unknown, never a guess (R08.06).
	return S2YUnknown, "", s2ySourceNone
}

// RestructureComponents lists every earning behind Restructure(ds, period)
// with its s.2(y) treatment, for the records that analysis covers.
func (e *Engine) RestructureComponents(ds workforce.Dataset, period string) []workforce.RestructureComponent {
	c := &vctx{e: e, emps: map[string]*workforce.Employee{}, locs: map[string]*workforce.Location{}}
	for i := range ds.Employees {
		if _, ok := c.emps[ds.Employees[i].Code]; !ok {
			c.emps[ds.Employees[i].Code] = &ds.Employees[i]
		}
	}
	var out []workforce.RestructureComponent
	for i := range ds.Months {
		m := &ds.Months[i]
		if m.Period != period {
			continue
		}
		p := e.prepare(m, c)
		if _, _, ok := e.restructureLine(p); !ok { // includes records with an unknown component
			continue
		}
		for _, k := range sortedRatKeys(p.earn) {
			t, cl, src := e.s2yTreatment(k)
			out = append(out, workforce.RestructureComponent{Employee: m.EmployeeCode, Period: period, Key: k, Amount: money(p.earn[k]), Treatment: t, Clause: cl, Source: src})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Employee < out[b].Employee })
	return out
}
