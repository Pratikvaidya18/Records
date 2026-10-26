// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package validation

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"interim-registers/compliance"
	"interim-registers/svc"
	"interim-registers/workforce"
)

// Name of the service.
const Name = "validation"

//go:embed openapi.json
var spec []byte

// Spec returns the committed OpenAPI document.
func Spec() []byte { return spec }

const (
	maxRecords = 20000
	maxRows    = 20000
)

var tierRank = map[string]int{workforce.TierFree: 0, workforce.TierBasic: 1, workforce.TierPremium: 2, workforce.TierPlatinum: 3}

// New returns the service over eng.
func New(eng *compliance.Engine) *svc.Service {
	handle := func(ctx context.Context, c *svc.Call) (any, *svc.Error) {
		var req Request
		if e := c.Decode(&req); e != nil {
			return nil, e
		}
		return Run(ctx, eng, c.Tier(), req)
	}
	return &svc.Service{Name: Name, Version: "v1", Spec: spec, Ops: []svc.Op{
		{Name: "validate", Async: true, MaxBody: 32 << 20, Handle: handle},
	}}
}

// Run validates req at tier (already verified by the host).
func Run(ctx context.Context, eng *compliance.Engine, tier string, req Request) (*Response, *svc.Error) {
	if _, ok := tierRank[tier]; !ok {
		return nil, svc.Errorf(http.StatusForbidden, "entitlement_invalid", "unknown tier %q", tier)
	}
	ds, e := datasetOf(req)
	if e != nil {
		return nil, e
	}
	if len(req.Locations) == 0 {
		return nil, svc.Errorf(http.StatusBadRequest, "invalid_input", "locations are required (state rules depend on them)")
	}
	if req.SamplesPerGroup <= 0 {
		req.SamplesPerGroup = 5
	}
	if req.SamplesPerGroup > 50 {
		req.SamplesPerGroup = 50
	}
	if err := ctx.Err(); err != nil {
		return nil, svc.Errorf(http.StatusGatewayTimeout, "timeout", "the request was cancelled")
	}
	rep := eng.Validate(ds, req.Locations, req.Periods, tier)
	rep = compliance.GroupFindings(rep, ds, 0)
	out := &Response{Tier: tier, Groups: []Group{}, NotRun: []NotRun{}, Unchecked: rep.Unchecked, Parameters: rep.Parameters}
	if out.Unchecked == nil {
		out.Unchecked = []string{}
	}
	if out.Parameters == nil {
		out.Parameters = []workforce.ParamUse{}
	}
	periods := req.Periods
	if len(periods) == 0 {
		seen := map[string]bool{}
		for _, m := range ds.Months {
			if !seen[m.Period] {
				seen[m.Period] = true
				periods = append(periods, m.Period)
			}
		}
		sort.Strings(periods)
	}
	if len(periods) > 0 {
		out.Regime = eng.Regime(periods[len(periods)-1])
	}
	emps := map[string]bool{}
	for _, m := range ds.Months {
		emps[m.EmployeeCode] = true
	}
	out.Summary = Summary{Records: len(ds.Months), Employees: len(emps), ChecksRun: rep.ChecksRun, ChecksPassed: rep.ChecksPassed,
		BySeverity: map[string]int{}, RunBlocked: rep.RunBlocked}
	for _, f := range rep.Findings {
		n := f.Count
		if n == 0 {
			n = 1
		}
		g := Group{Code: f.Check, RuleID: f.RuleID, Family: f.Family, Category: f.Category, Severity: f.Severity, Tier: f.Tier, Blocking: f.Blocking,
			Field: f.Field, Message: f.Message, Remedy: f.Remedy, Count: n, Employees: f.Employees, Cause: f.Cause, LocationID: f.LocationID, Period: f.Period,
			Citation: Citation{LegalRef: f.LegalRef, Source: f.Rule.Source, Status: f.Rule.Status, EffectiveFrom: f.EffectiveFrom, EffectiveTo: f.EffectiveTo},
			Samples:  []Sample{}}
		if g.Employees == nil {
			g.Employees = []string{}
			if f.Employee != "" {
				g.Employees = []string{f.Employee}
			}
		}
		if len(f.Members) > 0 {
			for _, m := range f.Members {
				if len(g.Samples) >= req.SamplesPerGroup {
					g.Truncated = true
					break
				}
				g.Samples = append(g.Samples, Sample{Employee: m.Employee, LocationID: m.LocationID, Period: m.Period, Observed: m.Observed, Expected: m.Expected, Message: m.Message})
			}
		} else {
			s := Sample{Employee: f.Employee, LocationID: f.LocationID, Period: f.Period, Observed: f.Observed, Expected: f.Expected, Message: f.Message}
			if req.IncludeTraces {
				s.Trace = f.Trace
			}
			g.Samples = append(g.Samples, s)
		}
		out.Groups = append(out.Groups, g)
		out.Summary.Findings += n
		out.Summary.BySeverity[f.Severity] += n
		if f.Blocking {
			out.Summary.Blocking += n
		}
	}
	sort.SliceStable(out.Groups, func(i, j int) bool {
		a, b := out.Groups[i], out.Groups[j]
		if sevRank(a.Severity) != sevRank(b.Severity) {
			return sevRank(a.Severity) < sevRank(b.Severity)
		}
		return a.Count > b.Count
	})
	locked := map[string]int{}
	for _, r := range rep.Rules {
		if tierRank[r.Tier] > tierRank[tier] {
			locked[r.Tier]++
		}
	}
	for _, t := range []string{workforce.TierBasic, workforce.TierPremium, workforce.TierPlatinum} {
		if locked[t] > 0 {
			out.NotRun = append(out.NotRun, NotRun{Tier: t, Rules: locked[t],
				Note: fmt.Sprintf("%d %s-tier rules were not run on this plan (D-020); their findings, if any, are not shown.", locked[t], t)})
		}
	}
	out.Remarks = remarks(out)
	return out, nil
}

func sevRank(s string) int {
	return map[string]int{"critical": 0, "error": 1, "warning": 2, "info": 3}[s]
}

// remarks is a short plain-text summary for another tool's remarks field.
func remarks(r *Response) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Records validation (%s plan): %d record(s) of %d employee(s); ", r.Tier, r.Summary.Records, r.Summary.Employees)
	if r.Summary.Findings == 0 {
		b.WriteString("no findings")
	} else {
		var parts []string
		for _, s := range []string{"critical", "error", "warning", "info"} {
			if n := r.Summary.BySeverity[s]; n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", n, s))
			}
		}
		fmt.Fprintf(&b, "%d finding(s): %s", r.Summary.Findings, strings.Join(parts, ", "))
	}
	if r.Summary.RunBlocked {
		b.WriteString("; a stop-run rule failed, so no register or return may be generated from this data")
	}
	b.WriteString(".")
	for i, g := range r.Groups {
		if i == 3 {
			break
		}
		ref := g.Citation.LegalRef
		if ref == "" {
			ref = g.Code
		}
		id := g.RuleID
		if id == "" {
			id = g.Code
		}
		fmt.Fprintf(&b, " %s (%s, %d): %s", id, ref, g.Count, g.Message)
	}
	for _, n := range r.NotRun {
		fmt.Fprintf(&b, " %d %s-tier rule(s) not run.", n.Rules, n.Tier)
	}
	return b.String()
}

// datasetOf returns the canonical dataset of req.
func datasetOf(req Request) (workforce.Dataset, *svc.Error) {
	switch {
	case req.Dataset != nil && req.Upload != nil:
		return workforce.Dataset{}, svc.Errorf(http.StatusBadRequest, "invalid_input", "give either dataset or upload, not both")
	case req.Dataset != nil:
		if len(req.Dataset.Months) > maxRecords {
			return workforce.Dataset{}, svc.Errorf(http.StatusRequestEntityTooLarge, "too_large", "at most %d month records per call; use a job", maxRecords)
		}
		return *req.Dataset, nil
	case req.Upload != nil:
		return fromUpload(*req.Upload)
	}
	return workforce.Dataset{}, svc.Errorf(http.StatusBadRequest, "invalid_input", "dataset or upload is required")
}

// fromUpload builds a dataset from a mapped table.
func fromUpload(u MappedUpload) (workforce.Dataset, *svc.Error) {
	if len(u.Rows) > maxRows {
		return workforce.Dataset{}, svc.Errorf(http.StatusRequestEntityTooLarge, "too_large", "at most %d rows per call", maxRows)
	}
	col := map[int]string{}
	for i, c := range u.Columns {
		if f, ok := u.Mapping[c]; ok {
			kind, name, _ := strings.Cut(f, ".")
			if name == "" || (kind != "month" && kind != "earn" && kind != "deduct" && kind != "emp") {
				return workforce.Dataset{}, svc.Errorf(http.StatusBadRequest, "invalid_mapping", "column %q maps to %q: use month.<field>, earn.<key>, deduct.<key> or emp.<field>", c, f)
			}
			col[i] = f
		}
	}
	hasCode := false
	for _, f := range col {
		hasCode = hasCode || f == "month.employee_code"
	}
	if !hasCode {
		return workforce.Dataset{}, svc.Errorf(http.StatusBadRequest, "invalid_mapping", "a column must map to month.employee_code")
	}
	ds := workforce.Dataset{Name: "mapped upload", Origin: "service"}
	emps := map[string]map[string]any{}
	var order []string
	for ri, row := range u.Rows {
		month := map[string]any{}
		earn, ded := map[string]string{}, map[string]string{}
		emp := map[string]any{}
		for i, f := range col {
			if i >= len(row) {
				continue
			}
			v := strings.TrimSpace(row[i])
			if v == "" {
				continue
			}
			kind, name, _ := strings.Cut(f, ".")
			switch kind {
			case "month":
				month[name] = v
			case "earn":
				earn[name] = v
			case "deduct":
				ded[name] = v
			case "emp":
				emp[name] = v
			}
		}
		code, _ := month["employee_code"].(string)
		if code == "" {
			return workforce.Dataset{}, svc.Errorf(http.StatusBadRequest, "invalid_input", "row %d has no employee code", ri+2)
		}
		month["earnings"], month["deductions"] = earn, ded
		b, _ := json.Marshal(month)
		var m workforce.MonthRecord
		if err := json.Unmarshal(b, &m); err != nil {
			return workforce.Dataset{}, svc.Errorf(http.StatusBadRequest, "invalid_input", "row %d: %v", ri+2, err)
		}
		ds.Months = append(ds.Months, m)
		e := emps[code]
		if e == nil {
			e = map[string]any{"code": code, "location_id": m.LocationID}
			emps[code] = e
			order = append(order, code)
		}
		for k, v := range emp {
			e[k] = v
		}
	}
	for _, code := range order {
		b, _ := json.Marshal(emps[code])
		var e workforce.Employee
		if err := json.Unmarshal(b, &e); err != nil {
			return workforce.Dataset{}, svc.Errorf(http.StatusBadRequest, "invalid_input", "employee %s: %v", code, err)
		}
		ds.Employees = append(ds.Employees, e)
	}
	return ds, nil
}
