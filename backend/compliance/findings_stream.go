// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"bufio"
	"encoding/json"
	"io"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Streaming groups (bounded memory). ValidateGrouped gives the same report
// as GroupFindings(Validate(...)), but builds the groups while findings are
// emitted: a group's first min-1 findings are buffered; from the min-th on,
// its members go to the spill writer (one JSON line each) and only the
// count, the employee codes and the template finding stay in memory. A
// 100,000-employee month otherwise held about a million findings at once.

// SpillRow is one line of the spill file: a finding, or one member of a
// grouped finding (Group is the grouped finding's id).
type SpillRow struct {
	Group      string `json:"group,omitempty"`
	Seq        int    `json:"seq"`
	RuleID     string `json:"rule_id,omitempty"`
	Check      string `json:"check"`
	Severity   string `json:"severity"`
	Tier       string `json:"tier"`
	Category   string `json:"category,omitempty"`
	LocationID string `json:"location_id,omitempty"`
	Period     string `json:"period,omitempty"`
	Employee   string `json:"employee,omitempty"`
	Field      string `json:"field,omitempty"`
	Observed   string `json:"observed,omitempty"`
	Expected   string `json:"expected,omitempty"`
	Message    string `json:"message,omitempty"`
	Cause      string `json:"cause,omitempty"`
}

type seqFinding struct {
	f   workforce.Finding
	seq int
	emp string // sort employee: the finding's, or a group's first member's
}

type streamGroup struct {
	key      groupKey
	id       string
	buf      []seqFinding // until the group reaches min
	spilled  bool
	count    int
	codes    []seqCode
	tmpl     seqFinding // member with the lowest (employee, seq)
	expected string
	mixed    bool
}

type seqCode struct {
	code string
	seq  int
}

type streamGrouper struct {
	min    int
	spill  *bufio.Writer
	enc    *json.Encoder
	err    error
	single []seqFinding // findings without an employee
	groups map[groupKey]*streamGroup
	order  []*streamGroup
	total  int
}

func newStreamGrouper(min int, w io.Writer) *streamGrouper {
	if min < 2 {
		min = FindingGroupMin
	}
	g := &streamGrouper{min: min, groups: map[groupKey]*streamGroup{}}
	if w != nil {
		g.spill = bufio.NewWriterSize(w, 1<<16)
		g.enc = json.NewEncoder(g.spill)
	}
	return g
}

func groupID(k groupKey) string {
	return strings.Join([]string{"group", k.check, k.period, k.loc, k.field, k.severity}, ":")
}

func (g *streamGrouper) add(f workforce.Finding, seq int) {
	g.total++
	if f.Employee == "" {
		g.single = append(g.single, seqFinding{f: f, seq: seq, emp: f.Employee})
		return
	}
	k := groupKey{f.Check, f.RuleID, f.LocationID, f.Period, f.Field, f.Severity}
	sg := g.groups[k]
	if sg == nil {
		sg = &streamGroup{key: k, id: groupID(k), expected: f.Expected}
		g.groups[k] = sg
		g.order = append(g.order, sg)
	}
	sf := seqFinding{f: f, seq: seq, emp: f.Employee}
	sg.count++
	sg.codes = append(sg.codes, seqCode{f.Employee, seq})
	if f.Expected != sg.expected {
		sg.mixed = true
	}
	if sg.count == 1 || f.Employee < sg.tmpl.f.Employee || (f.Employee == sg.tmpl.f.Employee && seq < sg.tmpl.seq) {
		t := f
		t.Trace = nil // not kept on a grouped finding
		sg.tmpl = seqFinding{f: t, seq: seq, emp: f.Employee}
	}
	if !sg.spilled {
		sg.buf = append(sg.buf, sf)
		if sg.count >= g.min {
			for _, m := range sg.buf {
				g.write(sg.id, m)
			}
			sg.buf, sg.spilled = nil, true
		}
		return
	}
	g.write(sg.id, sf)
}

func (g *streamGrouper) write(group string, m seqFinding) {
	if g.enc == nil || g.err != nil {
		return
	}
	f := m.f
	g.err = g.enc.Encode(SpillRow{Group: group, Seq: m.seq, RuleID: f.RuleID, Check: f.Check, Severity: f.Severity, Tier: f.Tier, Category: f.Category,
		LocationID: f.LocationID, Period: f.Period, Employee: f.Employee, Field: f.Field, Observed: f.Observed, Expected: f.Expected, Message: f.Message})
}

// finish returns the individual findings (with their emission sequence) and
// the grouped findings (with the sequence of their first member in order).
func (g *streamGrouper) finish(present *fieldPresence) (singles []seqFinding, grouped []seqFinding) {
	singles = append(singles, g.single...)
	for _, sg := range g.order {
		if !sg.spilled {
			singles = append(singles, sg.buf...)
			continue
		}
		grouped = append(grouped, seqFinding{f: g.groupFinding(sg, present), seq: sg.tmpl.seq, emp: sg.tmpl.f.Employee})
	}
	return singles, grouped
}

func (g *streamGrouper) groupFinding(sg *streamGroup, present *fieldPresence) workforce.Finding {
	sort.SliceStable(sg.codes, func(a, b int) bool {
		if sg.codes[a].code != sg.codes[b].code {
			return sg.codes[a].code < sg.codes[b].code
		}
		return sg.codes[a].seq < sg.codes[b].seq
	})
	codes := make([]string, len(sg.codes))
	for i, c := range sg.codes {
		codes[i] = c.code
	}
	expected := sg.expected
	if sg.mixed {
		expected = ""
	}
	return groupFromTemplate(sg.tmpl.f, codes, expected, nil, present)
}

// flushSingles writes the individual findings to the spill too, so the
// export has every finding.
func (g *streamGrouper) flushSingles(fs []workforce.Finding, seqs []int) error {
	for i, f := range fs {
		g.write("", seqFinding{f: f, seq: seqs[i]})
	}
	if g.spill != nil && g.err == nil {
		g.err = g.spill.Flush()
	}
	return g.err
}

// ValidateGrouped validates with streaming groups; members of grouped
// findings (and every individual finding) go to spill as JSON lines.
func (e *Engine) ValidateGrouped(ds workforce.Dataset, locs []workforce.Location, periods []string, tier string, opt workforce.GroupOptions) (workforce.ValidationReport, error) {
	g := newStreamGrouper(opt.Min, opt.Spill)
	rep := e.validate(ds, locs, periods, tier, g)
	return rep, g.err
}
