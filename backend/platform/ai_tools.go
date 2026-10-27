// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The assistant's tools: a fixed list of read-only Records actions. Each
// tool calls an existing API route through the router's own table, as the
// asking user, so the route's capability, location scope, support-grant
// and client-context gates apply exactly as on the screens: a user who
// cannot read the calendar gets no calendar source. No tool writes. The
// validation tool posts to /validations, which computes and stores
// nothing. Statutory values come only from the governed parameters and the
// validation engine; the model is never asked to compute one.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

type aiTool struct {
	Name string
	Desc string
	run  func(s *Server, ctx context.Context, a *authCtx, q aiToolQuery) ([]aiSource, string)
}

// aiToolQuery is what a tool may use: the question (for filtering) and a
// wage period the planner or the user named.
type aiToolQuery struct {
	Question string
	Period   string // YYYY-MM or ""
}

// aiTools is the complete list. Adding a tool is a code change with a test.
var aiTools = []aiTool{
	{Name: "statutory_parameters", Desc: "governed statutory values in force (PF and ESI wage ceilings and rates, minimum wages, Labour Codes dates)", run: aiToolParameters},
	{Name: "my_findings", Desc: "findings of the mandatory checks on the user's latest uploaded data for a wage period", run: aiToolFindings},
	{Name: "my_calendar", Desc: "the user's returns, registers and other due dates this month and next, with status", run: aiToolCalendar},
	{Name: "penalty_reference", Desc: "penalty reference text for an obligation (reference only, not a calculation)", run: aiToolPenalties},
	{Name: "regime", Desc: "whether a wage period falls under the old laws or the Labour Codes", run: aiToolRegime},
}

func aiToolByName(name string) *aiTool {
	for i := range aiTools {
		if aiTools[i].Name == name {
			return &aiTools[i]
		}
	}
	return nil
}

// ---------- internal dispatch ----------

type aiRecorder struct {
	h      http.Header
	status int
	buf    bytes.Buffer
}

func (r *aiRecorder) Header() http.Header { return r.h }
func (r *aiRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
}
func (r *aiRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.buf.Write(b)
}

// aiReadOnlyRoutes are the only routes a tool may call.
var aiReadOnlyRoutes = map[string]bool{
	"GET /parameters": true, "GET /regime": true, "GET /datasets": true, "POST /validations": true,
	"GET /alerts/calendar": true, "GET /alerts/penalties": true,
}

// aiDispatch calls one API route as a, with the router's gates, and
// returns the status and body. Only aiReadOnlyRoutes are reachable.
func (s *Server) aiDispatch(ctx context.Context, a *authCtx, method, path string, body any) (int, []byte) {
	u, err := url.Parse(path)
	if err != nil || !aiReadOnlyRoutes[method+" "+u.Path] {
		return http.StatusForbidden, nil
	}
	segs := splitPath(u.Path)
	for _, rte := range s.router.routes {
		p, ok := match(rte.segs, segs)
		if !ok || rte.method != method {
			continue
		}
		if rte.cap != "" && !a.can(rte.cap) {
			return http.StatusForbidden, nil
		}
		if e := a.grantGate(http.MethodGet); e != nil { // a read under every grant
			return e.Status, nil
		}
		if e := s.contextGate(rte.cap, a); e != nil {
			return e.Status, nil
		}
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req, err := http.NewRequestWithContext(ctx, method, apiPrefix+path, rd)
		if err != nil {
			return http.StatusBadRequest, nil
		}
		req.Header.Set("Content-Type", "application/json")
		rec := &aiRecorder{h: http.Header{}}
		if e := rte.h(rec, req, p, a); e != nil {
			return e.Status, nil
		}
		return rec.status, rec.buf.Bytes()
	}
	return http.StatusNotFound, nil
}

// ---------- tools ----------

func aiQueryTerms(q string) map[string]bool {
	m := map[string]bool{}
	for _, t := range aiTokens(q) {
		m[t] = true
		for _, x := range aiExpand[t] {
			m[x] = true
		}
	}
	return m
}

func aiOverlap(terms map[string]bool, text string) int {
	n := 0
	for _, t := range aiTokens(text) {
		if terms[t] {
			n++
		}
	}
	return n
}

func aiToolParameters(s *Server, ctx context.Context, a *authCtx, q aiToolQuery) ([]aiSource, string) {
	date := s.now().Format("2006-01-02")
	if q.Period != "" {
		date = q.Period + "-01"
	}
	st, b := s.aiDispatch(ctx, a, http.MethodGet, "/parameters?date="+date, nil)
	if st != http.StatusOK {
		return nil, "parameters unavailable"
	}
	var res struct {
		Regime     string               `json:"regime"`
		Parameters []workforce.ParamUse `json:"parameters"`
	}
	if json.Unmarshal(b, &res) != nil {
		return nil, "parameters unreadable"
	}
	terms := aiQueryTerms(q.Question)
	type scored struct {
		p workforce.ParamUse
		n int
	}
	var hits []scored
	for _, p := range res.Parameters {
		if n := aiOverlap(terms, strings.ReplaceAll(p.Key, ".", " ")+" "+p.Provenance.Note); n > 0 {
			hits = append(hits, scored{p, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].n > hits[j].n })
	if len(hits) == 0 {
		return nil, "no parameter matched the question"
	}
	var lines []string
	for i, h := range hits {
		if i == 8 {
			break
		}
		lines = append(lines, fmt.Sprintf("%s = %s (effective from %s; source: %s, %s)", h.p.Key, h.p.Value, h.p.EffectiveFrom,
			truncate(h.p.Provenance.Source, 120), strings.ReplaceAll(h.p.Provenance.Status, "_", " ")))
	}
	return []aiSource{{Kind: "tool", Title: "Governed statutory parameters in force on " + date, Ref: "statutory_parameters", Href: "/records/coverage",
		Text: "Regime: " + res.Regime + ". " + strings.Join(lines, "\n")}}, ""
}

func aiToolRegime(s *Server, ctx context.Context, a *authCtx, q aiToolQuery) ([]aiSource, string) {
	p := q.Period
	if p == "" {
		p = s.now().Format("2006-01")
	}
	st, b := s.aiDispatch(ctx, a, http.MethodGet, "/regime?period="+p, nil)
	if st != http.StatusOK {
		return nil, "regime unavailable"
	}
	var res map[string]any
	_ = json.Unmarshal(b, &res)
	return []aiSource{{Kind: "tool", Title: "Regime for wage period " + p, Ref: "regime", Href: "/records/coverage",
		Text: fmt.Sprintf("Wage period %s: regime %v. Labour Codes commencement: %v. Months ending on or before the day before commencement use the old-law formats.", p, res["regime"], res["commencement"])}}, ""
}

func aiToolCalendar(s *Server, ctx context.Context, a *authCtx, q aiToolQuery) ([]aiSource, string) {
	from := s.now().Format("2006-01")
	if q.Period != "" {
		from = q.Period
	}
	to := alertsMonthAdd(from, 1)
	st, b := s.aiDispatch(ctx, a, http.MethodGet, "/alerts/calendar?from="+from+"&to="+to, nil)
	if st == http.StatusForbidden {
		return nil, "your role cannot read the compliance calendar"
	}
	if st != http.StatusOK {
		return nil, "calendar unavailable"
	}
	var res struct {
		Today  string         `json:"today"`
		Items  []CalendarItem `json:"items"`
		Counts map[string]int `json:"counts"`
	}
	if json.Unmarshal(b, &res) != nil {
		return nil, "calendar unreadable"
	}
	sort.SliceStable(res.Items, func(i, j int) bool {
		ri, rj := res.Items[i].Status != "done", res.Items[j].Status != "done"
		if ri != rj {
			return ri
		}
		return res.Items[i].DueDate < res.Items[j].DueDate
	})
	var lines []string
	for i, it := range res.Items {
		if i == 12 {
			break
		}
		loc := it.LocationName
		if loc == "" {
			loc = "all locations"
		}
		lines = append(lines, fmt.Sprintf("%s — %s — due %s — %s", it.Title, loc, it.DueDate, strings.ReplaceAll(it.Status, "_", " ")))
	}
	if len(lines) == 0 {
		lines = []string{"Nothing is due in this window."}
	}
	return []aiSource{{Kind: "tool", Title: fmt.Sprintf("Your compliance calendar %s to %s (today %s)", from, to, res.Today), Ref: "my_calendar",
		Href: "/records/workspace/returns", Text: fmt.Sprintf("%d items (%d overdue, %d upcoming, %d done).\n%s", len(res.Items),
			res.Counts["overdue"], res.Counts["upcoming"]+res.Counts["due_today"], res.Counts["done"], strings.Join(lines, "\n"))}}, ""
}

func aiToolPenalties(s *Server, ctx context.Context, a *authCtx, q aiToolQuery) ([]aiSource, string) {
	st, b := s.aiDispatch(ctx, a, http.MethodGet, "/alerts/penalties", nil)
	if st != http.StatusOK {
		return nil, "penalty reference unavailable"
	}
	var res struct {
		Items  []PenaltyEntry `json:"items"`
		Verify string         `json:"verify"`
	}
	if json.Unmarshal(b, &res) != nil {
		return nil, "penalty reference unreadable"
	}
	terms := aiQueryTerms(q.Question)
	type scored struct {
		e PenaltyEntry
		n int
	}
	var hits []scored
	for _, e := range res.Items {
		if n := aiOverlap(terms, e.Obligation+" "+e.ActOld+" "+e.ActCode+" "+e.Family); n > 0 {
			hits = append(hits, scored{e, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].n > hits[j].n })
	var out []aiSource
	for i, h := range hits {
		if i == 3 {
			break
		}
		out = append(out, aiSource{Kind: "tool", Title: "Penalty reference: " + h.e.Obligation, Ref: "penalty_reference " + h.e.ID, Href: "/records/workspace/returns",
			Text: fmt.Sprintf("%s. Old law: %s %s. Labour Code: %s %s. %s Reference material, not a calculation of liability; %s",
				h.e.Obligation, h.e.ActOld, h.e.ProvisionOld, h.e.ActCode, h.e.ProvisionCode, h.e.PenaltySummary, res.Verify)})
	}
	if len(out) == 0 {
		return nil, "no penalty reference matched"
	}
	return out, ""
}

func aiToolFindings(s *Server, ctx context.Context, a *authCtx, q aiToolQuery) ([]aiSource, string) {
	st, b := s.aiDispatch(ctx, a, http.MethodGet, "/datasets", nil)
	if st == http.StatusForbidden {
		return nil, "your role cannot read uploaded data"
	}
	var list struct {
		Datasets []struct {
			ID        string    `json:"id"`
			Name      string    `json:"name"`
			Periods   []string  `json:"periods"`
			CreatedAt time.Time `json:"created_at"`
		} `json:"datasets"`
	}
	if st != http.StatusOK || json.Unmarshal(b, &list) != nil || len(list.Datasets) == 0 {
		return nil, "no uploaded data yet"
	}
	sort.SliceStable(list.Datasets, func(i, j int) bool { return list.Datasets[i].CreatedAt.After(list.Datasets[j].CreatedAt) })
	ds, period := list.Datasets[0], ""
	for _, d := range list.Datasets {
		if q.Period != "" && contains(d.Periods, q.Period) {
			ds, period = d, q.Period
			break
		}
	}
	if period == "" && len(ds.Periods) > 0 {
		ps := append([]string(nil), ds.Periods...)
		sort.Strings(ps)
		period = ps[len(ps)-1]
	}
	tier, _, err := s.effectiveTier(a.Org.ID)
	if err != nil || tier == "" {
		tier = workforce.TierFree
	}
	st, b = s.aiDispatch(ctx, a, http.MethodPost, "/validations", map[string]any{"dataset_id": ds.ID, "periods": []string{period}, "tier": tier})
	if st == http.StatusForbidden {
		return nil, "your role cannot run the checks"
	}
	var rep workforce.ValidationReport
	if st != http.StatusOK || json.Unmarshal(b, &rep) != nil {
		return nil, "the checks could not run"
	}
	sev := map[string]int{}
	for _, f := range rep.Findings {
		sev[f.Severity]++
	}
	fs := append([]workforce.Finding(nil), rep.Findings...)
	sort.SliceStable(fs, func(i, j int) bool { return severityRank(fs[i].Severity) < severityRank(fs[j].Severity) })
	var lines []string
	for i, f := range fs {
		if i == 8 {
			break
		}
		n := f.Count
		if n == 0 {
			n = 1
		}
		lines = append(lines, fmt.Sprintf("%s %s (%s): %s — %d record(s); fix: %s", f.RuleID, f.Severity, f.Check, truncate(f.Message, 160), n, truncate(f.Remedy, 120)))
	}
	text := fmt.Sprintf("Dataset %q, wage period %s, plan tier %s, regime %s. Checks run: %d, passed: %d. Findings: %d critical, %d error, %d warning, %d info.",
		ds.Name, period, tier, rep.Regime, rep.ChecksRun, rep.ChecksPassed, sev["critical"], sev["error"], sev["warning"], sev["info"])
	if rep.RunBlocked {
		text += " A stop-run rule failed: no registers or returns can be generated from this data until it is fixed."
	}
	if len(lines) > 0 {
		text += "\n" + strings.Join(lines, "\n")
	}
	return []aiSource{{Kind: "tool", Title: "Your findings for " + period, Ref: "my_findings", Href: "/records/workspace/runs/new/validation", Text: text}}, ""
}
