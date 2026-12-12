package compliance

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"interim-registers/workforce"
)

//go:embed returns_due_rules.v1.json
var dueRulesJSON []byte

// dueData is the embedded due-rules table; dueRules is its rules in file order.
var (
	dueData  = mustDueRules()
	dueRules = dueData.rules
)

func mustDueRules() *dueRulesData {
	d, err := parseDueRules(dueRulesJSON)
	if err != nil {
		panic(err)
	}
	return d
}

type dueOffset struct {
	Years  int `json:"years,omitempty"`
	Months int `json:"months,omitempty"`
	Days   int `json:"days,omitempty"`
}

type dueFixed struct {
	YearOffset int    `json:"year_offset"`
	MonthDay   string `json:"month_day"` // MM-DD
}

// dueSegment is one schedule segment: when its conditions hold for a wage
// period (YYYY-MM) it gives the due date.
type dueSegment struct {
	Months           []string    `json:"months,omitempty"`
	PeriodFrom       string      `json:"period_from,omitempty"`
	PeriodBefore     string      `json:"period_before,omitempty"`
	CycleMonths      int         `json:"cycle_months,omitempty"`
	CycleStartBefore string      `json:"cycle_start_before,omitempty"`
	Due              []dueOffset `json:"due,omitempty"`
	DueFixed         *dueFixed   `json:"due_fixed,omitempty"`
}

type dueRuleRow struct {
	Key        string               `json:"key"`
	Obligation string               `json:"obligation"`
	Authority  string               `json:"authority"`
	Act        string               `json:"act"`
	States     []string             `json:"states,omitempty"`
	Schedule   []dueSegment         `json:"schedule"`
	Provenance workforce.Provenance `json:"provenance"`
}

type unsupportedRule struct {
	states             map[string]bool
	obligation, reason string
}

type dueRulesFile struct {
	Version     int          `json:"version"`
	Note        string       `json:"note"`
	Rules       []dueRuleRow `json:"rules"`
	Unsupported []struct {
		States     []string `json:"states"`
		Obligation string   `json:"obligation"`
		Reason     string   `json:"reason"`
	} `json:"unsupported"`
	ResearchedStates []string `json:"researched_states"`
	NotResearched    struct {
		Obligations []string `json:"obligations"`
		Reason      string   `json:"reason"`
	} `json:"not_researched"`
}

type dueRulesData struct {
	rules         []dueRule
	unsupported   []unsupportedRule
	researched    map[string]bool
	notResearched struct {
		Obligations []string
		Reason      string
	}
}

func (g dueSegment) due(p string) (string, bool) {
	if len(p) < 7 {
		return "", false
	}
	if len(g.Months) > 0 {
		ok := false
		for _, m := range g.Months {
			if p[5:] == m {
				ok = true
			}
		}
		if !ok {
			return "", false
		}
	}
	if g.PeriodFrom != "" && p < g.PeriodFrom {
		return "", false
	}
	if g.PeriodBefore != "" && p >= g.PeriodBefore {
		return "", false
	}
	if g.CycleStartBefore != "" && cycleStart(p, g.CycleMonths) >= g.CycleStartBefore {
		return "", false
	}
	t, err := time.Parse("2006-01", p)
	if err != nil {
		return "", false
	}
	if g.DueFixed != nil {
		return strconv.Itoa(t.Year()+g.DueFixed.YearOffset) + "-" + g.DueFixed.MonthDay, true
	}
	for _, o := range g.Due {
		t = t.AddDate(o.Years, o.Months, o.Days)
	}
	return t.Format("2006-01-02"), true
}

// parseDueRules reads and checks a due-rules file.
func parseDueRules(b []byte) (*dueRulesData, error) {
	var f dueRulesFile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("compliance: returns_due_rules.v1.json: %w", err)
	}
	if f.Version != 1 || len(f.Rules) == 0 {
		return nil, fmt.Errorf("compliance: returns_due_rules.v1.json: version 1 with rules required")
	}
	d := &dueRulesData{researched: map[string]bool{}}
	seen := map[string]bool{}
	for _, r := range f.Rules {
		if r.Key == "" || seen[r.Key] || len(r.Schedule) == 0 {
			return nil, fmt.Errorf("compliance: returns_due_rules.v1.json: rule %q empty, repeated or without a schedule", r.Key)
		}
		seen[r.Key] = true
		for _, g := range r.Schedule {
			if (g.DueFixed == nil) == (len(g.Due) == 0) {
				return nil, fmt.Errorf("compliance: returns_due_rules.v1.json: %s: each segment needs exactly one of due or due_fixed", r.Key)
			}
			if g.DueFixed != nil {
				if _, err := time.Parse("01-02", g.DueFixed.MonthDay); err != nil {
					return nil, fmt.Errorf("compliance: returns_due_rules.v1.json: %s: month_day %q", r.Key, g.DueFixed.MonthDay)
				}
			}
			if g.CycleStartBefore != "" && g.CycleMonths < 1 {
				return nil, fmt.Errorf("compliance: returns_due_rules.v1.json: %s: cycle_start_before needs cycle_months", r.Key)
			}
		}
		var states map[string]bool
		if len(r.States) > 0 {
			states = map[string]bool{}
			for _, s := range r.States {
				states[s] = true
			}
		}
		sched := r.Schedule
		d.rules = append(d.rules, dueRule{key: r.Key, obligation: r.Obligation, authority: r.Authority, act: r.Act, states: states, prov: r.Provenance,
			due: func(p string) (string, bool) {
				for _, g := range sched {
					if v, ok := g.due(p); ok {
						return v, true
					}
				}
				return "", false
			}})
	}
	for _, u := range f.Unsupported {
		m := map[string]bool{}
		for _, s := range u.States {
			m[s] = true
		}
		d.unsupported = append(d.unsupported, unsupportedRule{states: m, obligation: u.Obligation, reason: u.Reason})
	}
	for _, s := range f.ResearchedStates {
		d.researched[s] = true
	}
	d.notResearched.Obligations = f.NotResearched.Obligations
	d.notResearched.Reason = f.NotResearched.Reason
	return d, nil
}
