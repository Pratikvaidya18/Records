// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Insights (workstream H): CL-INS-01 compliance score, ADM-SCORE-01 score
// configuration (versioned), CL-INS-02 anomaly / variance report,
// ADM-ANOM-01 anomaly categories (versioned), CL-INS-03 recommendations
// (fix plan with task creation) and CL-INS-04 trends from stored snapshots.
//
// Score (per company, location, Act and domain), from one stored snapshot:
//
//	raw   = start − Σ deduction[severity] × open findings
//	            − min(overdue_return × overdue returns, overdue_cap)
//	            − min(missing_record × records without evidence, missing_cap)
//	score = max(0, min(raw, stop_run_cap if a blocking finding is open,
//	                        critical_cap if a critical finding is open))
//
// Findings are the validation results of the compliance engine at the org's
// plan tier (workstream F's rule results feed the same Finding shape).
// Engine severity maps to score severity: critical → critical, error → high,
// warning → medium, info → low. Every response carries the components and
// the open critical count, so a number never hides a critical finding.

import (
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// hDefaultScoreConfig is version 0 (owner default, CL-INS-01 spec).
func hDefaultScoreConfig(orgID string) InsightScoreConfig {
	return InsightScoreConfig{ID: "default", OrgID: orgID, Version: 0, Start: 100,
		Deductions:  map[string]int{"critical": 10, "high": 5, "medium": 2, "low": 1},
		SeverityMap: map[string]string{"critical": "critical", "error": "high", "warning": "medium", "info": "low"},
		StopRunCap:  40, CriticalCap: 59, OverdueReturn: 3, OverdueCap: 15, MissingRecord: 2, MissingCap: 10,
		Note: "Owner default (screen spec CL-INS-01): critical −10, high −5, medium −2, low −1; stop-run cap 40."}
}

func (s *Server) hScoreConfig(orgID string) InsightScoreConfig {
	if l, err := s.repo.ListInsightScoreConfigs(orgID); err == nil && len(l) > 0 {
		return l[0]
	}
	return hDefaultScoreConfig(orgID)
}

// hScoreDed is one non-finding deduction (an overdue return, a missing record).
type hScoreDed struct {
	Label      string
	LocationID string
	Act        string
}

// hComputeScore is the pure score function (tested with hand-worked numbers).
func hComputeScore(cfg InsightScoreConfig, etype, eid, ename string, fs []InsightScoreFinding, overdue, missing []hScoreDed) InsightScoreBreakdown {
	b := InsightScoreBreakdown{EntityType: etype, EntityID: eid, EntityName: ename, Components: []InsightScoreComponent{}}
	blocking := false
	n := map[string]int{}
	for _, f := range fs {
		n[f.Severity]++
		if f.Blocking {
			blocking = true
		}
	}
	b.Critical, b.High, b.Medium, b.Low = n["critical"], n["high"], n["medium"], n["low"]
	raw := cfg.Start
	for _, sev := range []string{"critical", "high", "medium", "low"} {
		if n[sev] == 0 {
			continue
		}
		pts := n[sev] * cfg.Deductions[sev]
		raw -= pts
		b.Components = append(b.Components, InsightScoreComponent{Label: "Open " + sev + " findings", Kind: "findings", Count: n[sev], Each: cfg.Deductions[sev], Points: pts})
	}
	if len(overdue) > 0 {
		pts := len(overdue) * cfg.OverdueReturn
		note := ""
		if cfg.OverdueCap > 0 && pts > cfg.OverdueCap {
			pts, note = cfg.OverdueCap, fmt.Sprintf("capped at %d", cfg.OverdueCap)
		}
		raw -= pts
		b.Components = append(b.Components, InsightScoreComponent{Label: "Overdue returns", Kind: "overdue_returns", Count: len(overdue), Each: cfg.OverdueReturn, Points: pts, Note: note})
	}
	if len(missing) > 0 {
		pts := len(missing) * cfg.MissingRecord
		note := ""
		if cfg.MissingCap > 0 && pts > cfg.MissingCap {
			pts, note = cfg.MissingCap, fmt.Sprintf("capped at %d", cfg.MissingCap)
		}
		raw -= pts
		b.Components = append(b.Components, InsightScoreComponent{Label: "Records without evidence", Kind: "missing_records", Count: len(missing), Each: cfg.MissingRecord, Points: pts, Note: note})
	}
	if raw < 0 {
		raw = 0
	}
	b.Raw, b.Score = raw, raw
	if blocking && cfg.StopRunCap > 0 && b.Score > cfg.StopRunCap {
		b.Score, b.CappedBy = cfg.StopRunCap, "stop_run"
		b.Components = append(b.Components, InsightScoreComponent{Label: fmt.Sprintf("Capped at %d: a stop-run (blocking) finding is unresolved", cfg.StopRunCap), Kind: "cap", Points: raw - cfg.StopRunCap})
	}
	if b.Critical > 0 && cfg.CriticalCap > 0 && b.Score > cfg.CriticalCap {
		b.Components = append(b.Components, InsightScoreComponent{Label: fmt.Sprintf("Capped at %d: a critical finding is open", cfg.CriticalCap), Kind: "cap", Points: b.Score - cfg.CriticalCap})
		b.Score, b.CappedBy = cfg.CriticalCap, "critical"
	}
	return b
}

// hCheckMeta maps an engine check code to Act, domain and rule group.
func hCheckMeta(check, field string) (act, domain, group string) {
	switch {
	case strings.HasPrefix(check, "BASIC_PF"):
		return "pf", "Earnings", "PF"
	case strings.HasPrefix(check, "BASIC_ESI"):
		return "esi", "Earnings", "ESI"
	case check == "BASIC_STATUTORY_IDS":
		if strings.Contains(field, "esi") {
			return "esi", "Employee", "Statutory IDs"
		}
		return "pf", "Employee", "Statutory IDs"
	case check == "BASIC_REGISTER_FIELDS":
		return "registers", "Employee", "Register completeness"
	case check == "PREM_MIN_WAGE":
		return "mw", "Earnings", "Minimum wage"
	case check == "PREM_OT":
		return "wages", "Attendance", "Overtime"
	case check == "PREM_EQUAL_PAY":
		return "er", "Employee", "Equal pay"
	case check == "PREM_PT":
		return "pt", "Earnings", "Professional tax"
	case check == "PREM_LWF":
		return "lwf", "Earnings", "LWF"
	case check == "PREM_LEAVE":
		return "wages", "Attendance", "Leave"
	case check == "PLAT_WAGE_DEFINITION":
		return "code_wages", "Earnings", "Wage definition"
	case check == "FREE_DAYS_RANGE" || check == "FREE_ATTENDANCE_COUNT":
		return "wages", "Attendance", "Attendance"
	case check == "FREE_GROSS_SUM" || check == "FREE_DEDUCT_SUM" || check == "FREE_NET" || check == "FREE_MISSING":
		return "wages", "Earnings", "Arithmetic"
	case check == "FREE_IDENTITY" || check == "FREE_DUPLICATE" || check == "FREE_DATES":
		return "data", "Employee", "Identity and dates"
	}
	return "data", "Earnings", "Data integrity"
}

func hFindingKey(f workforce.Finding) string {
	return sha256Hex([]byte(strings.Join([]string{f.Check, f.LocationID, f.Employee, f.Period, f.Field, f.Message}, "|")))[:24]
}

// ---------- routes ----------

func (s *Server) registerInsightRoutes() {
	rt := s.router
	rt.addCap("GET", "/insights/score", "insights.read", s.hHandleGetScore)
	rt.addCap("POST", "/insights/score", "insights.run", s.hHandleComputeScore)
	rt.addCap("GET", "/insights/score/config", "insights.read", s.hHandleGetScoreConfig)
	rt.addCap("POST", "/insights/score/config", "insights.configure", s.hHandlePutScoreConfig)
	rt.addCap("GET", "/insights/anomalies", "insights.read", s.hHandleGetAnomalies)
	rt.addCap("POST", "/insights/anomalies", "insights.run", s.hHandleComputeAnomalies)
	rt.addCap("POST", "/insights/anomalies/{id}/ack", "insights.run", s.hHandleAckAnomaly)
	rt.addCap("GET", "/insights/anomalies/config", "insights.read", s.hHandleGetAnomalyConfig)
	rt.addCap("POST", "/insights/anomalies/config", "insights.configure", s.hHandlePutAnomalyConfig)
	rt.addCap("GET", "/insights/recommendations", "insights.read", s.hHandleRecommendations)
	rt.addCap("GET", "/insights/recommendations.xlsx", "insights.read", s.hHandleRecommendationsXLSX)
	rt.addCap("POST", "/insights/recommendations/tasks", "task.write", s.hHandleRecommendationTasks)
	rt.addCap("GET", "/insights/trends", "insights.read", s.hHandleTrends)
}

// hDatasetFor picks the requested dataset or the newest one.
func (s *Server) hDatasetFor(orgID, id string) (workforce.Dataset, *apiError) {
	if id == "" {
		list, err := s.repo.ListDatasets(orgID)
		if err != nil {
			return workforce.Dataset{}, repoErr(err)
		}
		if len(list) == 0 {
			return workforce.Dataset{}, errf(http.StatusUnprocessableEntity, "no_dataset", "load or upload data first")
		}
		id = list[len(list)-1].ID
	}
	ds, err := s.repo.Dataset(orgID, id)
	if err != nil {
		return ds, repoErr(err)
	}
	return ds, nil
}

// ---------- score ----------

func (s *Server) hHandleComputeScore(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		DatasetID string   `json:"dataset_id"`
		Periods   []string `json:"periods"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if a.scoped() {
		return errf(http.StatusForbidden, "out_of_scope", "a company score covers every location; ask an administrator to compute it")
	}
	ds, e := s.hDatasetFor(a.Org.ID, in.DatasetID)
	if e != nil {
		return e
	}
	periods := in.Periods
	if len(periods) == 0 {
		periods = ds.Periods
	}
	for _, p := range periods {
		if !contains(ds.Periods, p) {
			return errf(http.StatusBadRequest, "invalid_period", "period %s is not in the dataset", p)
		}
	}
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	tier, _, err := s.effectiveTier(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	cfg := s.hScoreConfig(a.Org.ID)
	rows, _, _, _ := s.hRecordRows(a)
	var missing []hScoreDed
	for _, x := range rows {
		if (x.Status == "missing" || x.Status == "expired") && x.Effective == "applicable" {
			missing = append(missing, hScoreDed{Label: x.Item.Name + " — " + x.Item.LocationName, LocationID: x.Item.LocationID, Act: x.Item.ActCode})
		}
	}
	out := []InsightScoreSnapshot{}
	for _, per := range periods {
		sub := filterDataset(ds, locs, []string{per})
		rep, err := safeCall(func() workforce.ValidationReport { return s.compFor(a.Org.ID).Validate(sub, locs, []string{per}, tier) })
		if err != nil {
			return errf(http.StatusInternalServerError, "compliance_failed", "validation could not be completed")
		}
		var fs []InsightScoreFinding
		for _, f := range rep.Findings {
			sev := cfg.SeverityMap[f.Severity]
			if sev == "" {
				sev = "low"
			}
			act, dom, grp := hCheckMeta(f.Check, f.Field)
			fs = append(fs, InsightScoreFinding{Key: hFindingKey(f), Check: f.Check, Severity: sev, EngineSev: f.Severity, Blocking: f.Blocking,
				LocationID: f.LocationID, Employee: f.Employee, Period: f.Period, Field: f.Field, Act: act, Domain: dom, RuleGroup: grp,
				Message: f.Message, Remedy: f.Remedy, Rule: f.Rule.Source})
		}
		var overdue []hScoreDed
		var overdueIDs []string
		items, _, _ := s.calendar(a.Org.ID, per, per)
		for _, it := range items {
			if it.Status == "overdue" {
				overdue = append(overdue, hScoreDed{Label: it.Obligation + " — " + it.LocationName + " (due " + it.DueDate + ")", LocationID: it.LocationID, Act: it.ActCode})
				overdueIDs = append(overdueIDs, it.ID)
			}
		}
		snap := InsightScoreSnapshot{ID: newID("scs_"), OrgID: a.Org.ID, DatasetID: ds.ID, Period: per, Tier: tier, ConfigID: cfg.ID, ConfigVersion: cfg.Version,
			Findings: fs, OverdueReturns: overdueIDs, MissingRecords: []string{}, ChecksRun: rep.ChecksRun, ChecksPassed: rep.ChecksPassed,
			LockedByTier: rep.LockedByTier, Unchecked: rep.Unchecked, ComputedBy: a.User.Name, ComputedAt: s.now()}
		if snap.Findings == nil {
			snap.Findings = []InsightScoreFinding{}
		}
		for _, m := range missing {
			snap.MissingRecords = append(snap.MissingRecords, m.Label)
		}
		org, _ := s.repo.Org(a.Org.ID)
		snap.Company = hComputeScore(cfg, "company", a.Org.ID, org.Name, fs, overdue, missing)
		for _, l := range locs {
			lf := []InsightScoreFinding{}
			for _, f := range fs {
				if f.LocationID == l.ID {
					lf = append(lf, f)
				}
			}
			snap.Locations = append(snap.Locations, hComputeScore(cfg, "location", l.ID, l.Name, lf, hDedFilter(overdue, func(d hScoreDed) bool { return d.LocationID == l.ID }),
				hDedFilter(missing, func(d hScoreDed) bool { return d.LocationID == l.ID })))
		}
		acts := map[string]bool{}
		doms := map[string]bool{}
		for _, f := range fs {
			acts[f.Act], doms[f.Domain] = true, true
		}
		for _, d := range overdue {
			acts[d.Act] = true
		}
		for _, d := range missing {
			acts[d.Act] = true
		}
		for _, act := range sortedKeys(acts) {
			af := []InsightScoreFinding{}
			for _, f := range fs {
				if f.Act == act {
					af = append(af, f)
				}
			}
			snap.Acts = append(snap.Acts, hComputeScore(cfg, "act", act, hActName(act), af, hDedFilter(overdue, func(d hScoreDed) bool { return d.Act == act }),
				hDedFilter(missing, func(d hScoreDed) bool { return d.Act == act })))
		}
		for _, dom := range []string{"Employee", "Earnings", "Attendance"} {
			df := []InsightScoreFinding{}
			for _, f := range fs {
				if f.Domain == dom {
					df = append(df, f)
				}
			}
			snap.Domains = append(snap.Domains, hComputeScore(cfg, "domain", dom, dom, df, nil, nil))
		}
		if err := s.repo.PutInsightScoreSnapshot(snap); err != nil {
			return repoErr(err)
		}
		out = append(out, snap)
	}
	s.hAutoCloseTasks(a, out)
	writeJSON(w, http.StatusCreated, map[string]any{"items": out})
	return nil
}

func hDedFilter(ds []hScoreDed, keep func(hScoreDed) bool) []hScoreDed {
	var out []hScoreDed
	for _, d := range ds {
		if keep(d) {
			out = append(out, d)
		}
	}
	return out
}

// hSnapshotView filters a snapshot to the caller's locations. A scoped
// caller does not see the company, Act or domain totals (they include
// other locations).
func hSnapshotView(a *authCtx, snap InsightScoreSnapshot, prev *InsightScoreSnapshot) map[string]any {
	locs := []InsightScoreBreakdown{}
	for _, l := range snap.Locations {
		if a.inScope(l.EntityID) {
			locs = append(locs, l)
		}
	}
	fs := []InsightScoreFinding{}
	for _, f := range snap.Findings {
		if f.LocationID == "" && !a.scoped() || a.inScope(f.LocationID) && f.LocationID != "" {
			fs = append(fs, f)
		}
	}
	v := map[string]any{"id": snap.ID, "dataset_id": snap.DatasetID, "period": snap.Period, "tier": snap.Tier, "config_version": snap.ConfigVersion,
		"locations": locs, "findings": fs, "checks_run": snap.ChecksRun, "checks_passed": snap.ChecksPassed, "locked_by_tier": snap.LockedByTier,
		"unchecked": snap.Unchecked, "computed_by": snap.ComputedBy, "computed_at": snap.ComputedAt, "missing_records": snap.MissingRecords,
		"overdue_returns": snap.OverdueReturns}
	if !a.scoped() {
		v["company"], v["acts"], v["domains"] = snap.Company, snap.Acts, snap.Domains
		if prev != nil {
			v["previous"] = map[string]any{"period": prev.Period, "score": prev.Company.Score}
			trend := map[string]int{}
			for _, l := range prev.Locations {
				trend["location:"+l.EntityID] = l.Score
			}
			for _, l := range prev.Acts {
				trend["act:"+l.EntityID] = l.Score
			}
			for _, l := range prev.Domains {
				trend["domain:"+l.EntityID] = l.Score
			}
			v["previous_scores"] = trend
		}
	}
	return v
}

// hLatestSnapshots returns the newest snapshot per period, newest period first.
func (s *Server) hLatestSnapshots(orgID string) ([]InsightScoreSnapshot, error) {
	list, err := s.repo.ListInsightScoreSnapshots(orgID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []InsightScoreSnapshot{}
	for _, x := range list { // newest first
		if seen[x.Period] {
			continue
		}
		seen[x.Period] = true
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Period > out[j].Period })
	return out, nil
}

func (s *Server) hHandleGetScore(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	snaps, err := s.hLatestSnapshots(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	periods := []string{}
	for _, x := range snaps {
		periods = append(periods, x.Period)
	}
	if len(snaps) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"snapshot": nil, "periods": periods, "config": s.hScoreConfig(a.Org.ID)})
		return nil
	}
	want := r.URL.Query().Get("period")
	idx := 0
	for i, x := range snaps {
		if x.Period == want {
			idx = i
		}
	}
	var prev *InsightScoreSnapshot
	if idx+1 < len(snaps) {
		prev = &snaps[idx+1]
	}
	spark := []map[string]any{}
	for i := len(snaps) - 1; i >= 0 && len(spark) < 6; i-- {
		spark = append(spark, map[string]any{"period": snaps[i].Period, "score": snaps[i].Company.Score})
	}
	if len(snaps) > 6 {
		spark = spark[len(spark)-6:]
	}
	out := map[string]any{"snapshot": hSnapshotView(a, snaps[idx], prev), "periods": periods, "config": s.hScoreConfig(a.Org.ID),
		"note": "Score is calculated only on uploaded data. Missing data reduces score through integrity rules."}
	if !a.scoped() {
		out["sparkline"] = spark
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) hHandleGetScoreConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListInsightScoreConfigs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"current": s.hScoreConfig(a.Org.ID), "versions": list, "default": hDefaultScoreConfig(a.Org.ID)})
	return nil
}

func (s *Server) hHandlePutScoreConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in InsightScoreConfig
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Start < 1 || in.Start > 1000 {
		return errf(http.StatusBadRequest, "invalid_config", "start must be 1–1000")
	}
	for _, sev := range []string{"critical", "high", "medium", "low"} {
		if v, ok := in.Deductions[sev]; !ok || v < 0 || v > 100 {
			return errf(http.StatusBadRequest, "invalid_config", "deduction for %s must be 0–100", sev)
		}
	}
	for _, es := range []string{"critical", "error", "warning", "info"} {
		if v := in.SeverityMap[es]; v != "critical" && v != "high" && v != "medium" && v != "low" {
			return errf(http.StatusBadRequest, "invalid_config", "severity for engine %s must be critical, high, medium or low", es)
		}
	}
	if in.SeverityMap["critical"] != "critical" {
		return errf(http.StatusBadRequest, "invalid_config", "engine critical findings must stay critical (a score never hides a critical finding)")
	}
	for _, v := range []int{in.StopRunCap, in.CriticalCap, in.OverdueReturn, in.OverdueCap, in.MissingRecord, in.MissingCap} {
		if v < 0 || v > 1000 {
			return errf(http.StatusBadRequest, "invalid_config", "caps and points must be 0–1000")
		}
	}
	if len(in.Note) > 500 {
		return errf(http.StatusBadRequest, "too_long", "note ≤ 500 characters")
	}
	cur := s.hScoreConfig(a.Org.ID)
	in.ID, in.OrgID, in.Version, in.CreatedBy, in.CreatedAt = newID("scf_"), a.Org.ID, cur.Version+1, a.User.Name, s.now()
	if err := s.repo.PutInsightScoreConfig(in); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "insights.score_config", in.ID, fmt.Sprintf("version %d", in.Version))
	writeJSON(w, http.StatusCreated, in)
	return nil
}

func (s *Server) hHandleTrends(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	snaps, err := s.hLatestSnapshots(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].Period < snaps[j].Period })
	series := []map[string]any{}
	hot := map[string]map[string]any{}
	for i, x := range snaps {
		row := map[string]any{"period": x.Period, "computed_at": x.ComputedAt, "config_version": x.ConfigVersion, "tier": x.Tier}
		if !a.scoped() {
			row["company"], row["critical"], row["high"] = x.Company.Score, x.Company.Critical, x.Company.High
			if i > 0 {
				row["delta"] = x.Company.Score - snaps[i-1].Company.Score
			}
		}
		locs := map[string]int{}
		for _, l := range x.Locations {
			if a.inScope(l.EntityID) {
				locs[l.EntityName] = l.Score
				h := hot[l.EntityID]
				if h == nil {
					h = map[string]any{"location_id": l.EntityID, "location_name": l.EntityName, "periods_below_75": 0, "open_critical": 0, "open_high": 0}
					hot[l.EntityID] = h
				}
				if l.Score < 75 {
					h["periods_below_75"] = h["periods_below_75"].(int) + 1
				}
				h["open_critical"] = h["open_critical"].(int) + l.Critical
				h["open_high"] = h["open_high"].(int) + l.High
				h["latest"] = l.Score
			}
		}
		row["locations"] = locs
		series = append(series, row)
	}
	hs := []map[string]any{}
	for _, h := range hot {
		hs = append(hs, h)
	}
	sort.Slice(hs, func(i, j int) bool {
		a1, b1 := hs[i]["open_critical"].(int)*10+hs[i]["open_high"].(int), hs[j]["open_critical"].(int)*10+hs[j]["open_high"].(int)
		if a1 != b1 {
			return a1 > b1
		}
		return hs[i]["location_name"].(string) < hs[j]["location_name"].(string)
	})
	writeJSON(w, http.StatusOK, map[string]any{"series": series, "hotspots": hs,
		"note": "Only stored score snapshots are shown; a month without a computed snapshot is absent, never estimated. Benchmarking against other organisations is not offered: no cross-tenant data is used."})
	return nil
}

// ---------- anomalies ----------

func hDefaultAnomalyConfig(orgID string) InsightAnomalyConfig {
	return InsightAnomalyConfig{ID: "default", OrgID: orgID, Version: 0, Note: "Owner default buckets (screen spec CL-INS-02).", Categories: []InsightAnomalyCategory{
		{Key: "weekly_off", Label: "Weekly off anomalies", Enabled: true, Severity: "medium", Threshold: 6, Unit: "consecutive days worked", Help: "More than this many consecutive working days without a weekly off, or fewer weekly offs than whole weeks in the month."},
		{Key: "min_wage", Label: "Minimum wage variance", Enabled: true, Severity: "high", Threshold: 0, Unit: "% rate drop", Help: "Rate of wages lower than the previous month for the same employee (and the engine's minimum wage check where the plan includes it)."},
		{Key: "attendance_payroll", Label: "Attendance vs payroll mismatch", Enabled: true, Severity: "high", Threshold: 0.5, Unit: "days", Help: "Days worked differ from the muster roll, or paid days are not explained by days worked, leave, weekly offs and holidays."},
		{Key: "ot", Label: "OT hours vs OT wages mismatch", Enabled: true, Severity: "medium", Threshold: 0, Unit: "", Help: "Overtime hours without overtime wages, or overtime wages without hours."},
		{Key: "leave", Label: "Leave balance inconsistencies", Enabled: true, Severity: "medium", Threshold: 0, Unit: "days", Help: "Closing leave balance of a month differs from the next month's opening balance."},
		{Key: "pf_esi_base", Label: "PF/ESI base anomalies", Enabled: true, Severity: "medium", Threshold: 0, Unit: "", Help: "From the engine's PF and ESI checks when the plan includes them."},
		{Key: "contractor_headcount", Label: "Contractor headcount vs wage sheet mismatch", Enabled: true, Severity: "low", Threshold: 0, Unit: "workers", Help: "Contractor site headcount on record differs from the workers on the wage sheet."},
		{Key: "pay_variance", Label: "Month-over-month pay variance", Enabled: true, Severity: "low", Threshold: 25, Unit: "% change in gross", Help: "Gross pay changed by more than this percentage with the same paid days."},
		{Key: "excluded_pay", Label: "Excluded pay above 50% (Code on Wages s.2(y))", Enabled: true, Severity: "medium", Threshold: 50, Unit: "% of total remuneration", Help: "From the engine's s.2(y) wage-definition check (Platinum): excluded allowances above 50% of total remuneration are added back to wages. Restructure on wages.complymgmt.ai."},
	}}
}

func (s *Server) hAnomalyConfig(orgID string) InsightAnomalyConfig {
	if l, err := s.repo.ListInsightAnomalyConfigs(orgID); err == nil && len(l) > 0 {
		return hWithNewCategories(l[0], hDefaultAnomalyConfig(orgID))
	}
	return hDefaultAnomalyConfig(orgID)
}

// hWithNewCategories appends default categories added after an org saved
// its configuration, so a new category is on until the org decides.
func hWithNewCategories(saved, def InsightAnomalyConfig) InsightAnomalyConfig {
	have := map[string]bool{}
	for _, c := range saved.Categories {
		have[c.Key] = true
	}
	cats := append([]InsightAnomalyCategory(nil), saved.Categories...)
	for _, c := range def.Categories {
		if !have[c.Key] {
			cats = append(cats, c)
		}
	}
	saved.Categories = cats
	return saved
}

func hRat(v string) (*big.Rat, bool) {
	if strings.TrimSpace(v) == "" {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(strings.TrimSpace(v))
	return r, ok
}

func hF(v string) (float64, bool) {
	r, ok := hRat(v)
	if !ok {
		return 0, false
	}
	f, _ := r.Float64()
	return f, true
}

// hComputeAnomalies is the variance report over a dataset (warnings only).
func hComputeAnomalies(cfg InsightAnomalyConfig, ds workforce.Dataset, locs []workforce.Location, findings []workforce.Finding) ([]InsightAnomaly, []string) {
	cat := map[string]InsightAnomalyCategory{}
	for _, c := range cfg.Categories {
		cat[c.Key] = c
	}
	locName := map[string]string{}
	locByID := map[string]workforce.Location{}
	for _, l := range locs {
		locName[l.ID], locByID[l.ID] = l.Name, l
	}
	empName := map[string]string{}
	for _, e := range ds.Employees {
		empName[e.Code] = e.Name
	}
	rows := map[string][]InsightAnomalyRow{}
	add := func(k string, m workforce.MonthRecord, rule string, f map[string]string) {
		rows[k] = append(rows[k], InsightAnomalyRow{Employee: m.EmployeeCode, EmployeeName: empName[m.EmployeeCode], LocationID: m.LocationID,
			LocationName: locName[m.LocationID], Period: m.Period, Fields: f, RuleID: rule})
	}
	months := append([]workforce.MonthRecord(nil), ds.Months...)
	sort.SliceStable(months, func(i, j int) bool {
		if months[i].EmployeeCode != months[j].EmployeeCode {
			return months[i].EmployeeCode < months[j].EmployeeCode
		}
		return months[i].Period < months[j].Period
	})
	prev := map[string]workforce.MonthRecord{}
	for _, m := range months {
		dim := daysInPeriod(m.Period)
		// weekly off
		if c := cat["weekly_off"]; c.Enabled {
			run, maxRun := 0, 0
			for _, d := range m.Attendance {
				if d == "P" || d == "HD" {
					run++
					if run > maxRun {
						maxRun = run
					}
				} else if d != "" {
					run = 0
				}
			}
			if len(m.Attendance) > 0 && float64(maxRun) > c.Threshold {
				add("weekly_off", m, "H-ANOM-WO-1", map[string]string{"consecutive_days_worked": strconv.Itoa(maxRun), "threshold": fmt.Sprint(c.Threshold)})
			} else if wo, ok := hF(m.WeeklyOffs); ok && wo < float64(dim/7) {
				add("weekly_off", m, "H-ANOM-WO-2", map[string]string{"weekly_offs": m.WeeklyOffs, "whole_weeks_in_month": strconv.Itoa(dim / 7)})
			}
		}
		// attendance vs payroll
		if c := cat["attendance_payroll"]; c.Enabled {
			if dw, ok := hF(m.DaysWorked); ok && len(m.Attendance) > 0 {
				var cnt float64
				for _, d := range m.Attendance {
					if d == "P" {
						cnt++
					} else if d == "HD" {
						cnt += 0.5
					}
				}
				if diff := dw - cnt; diff > c.Threshold || -diff > c.Threshold {
					add("attendance_payroll", m, "H-ANOM-ATT-1", map[string]string{"days_worked_payroll": m.DaysWorked, "days_present_muster": strconv.FormatFloat(cnt, 'f', -1, 64)})
				}
			}
			if dp, ok := hF(m.DaysPayable); ok {
				expl := 0.0
				known := false
				for _, v := range []string{m.DaysWorked, m.WeeklyOffs, m.Holidays} {
					if f, ok := hF(v); ok {
						expl += f
						known = true
					}
				}
				for _, v := range m.LeaveDays {
					if f, ok := hF(v); ok {
						expl += f
					}
				}
				if known && dp-expl > c.Threshold {
					add("attendance_payroll", m, "H-ANOM-ATT-2", map[string]string{"days_payable": m.DaysPayable, "explained_days": strconv.FormatFloat(expl, 'f', -1, 64)})
				}
			}
		}
		// OT
		if c := cat["ot"]; c.Enabled {
			h, hok := hF(m.OTHours)
			ow, wok := hF(m.Earnings["ot_wages"])
			if !wok {
				ow, wok = hF(m.Earnings["overtime"])
			}
			switch {
			case hok && h > c.Threshold && (!wok || ow == 0):
				add("ot", m, "H-ANOM-OT-1", map[string]string{"ot_hours": m.OTHours, "ot_wages": m.Earnings["ot_wages"]})
			case wok && ow > 0 && (!hok || h == 0):
				add("ot", m, "H-ANOM-OT-2", map[string]string{"ot_hours": m.OTHours, "ot_wages": m.Earnings["ot_wages"]})
			}
		}
		if p, ok := prev[m.EmployeeCode]; ok && p.LocationID == m.LocationID {
			// leave continuity (cross-period)
			if c := cat["leave"]; c.Enabled && p.Period < m.Period && hNextPeriod(p.Period) == m.Period {
				pc, ok1 := hF(p.LeaveClosing)
				mo, ok2 := hF(m.LeaveOpening)
				if ok1 && ok2 && (pc-mo > c.Threshold || mo-pc > c.Threshold) {
					add("leave", m, "H-ANOM-LV-1", map[string]string{"previous_closing": p.LeaveClosing, "opening": m.LeaveOpening, "previous_period": p.Period})
				}
			}
			// rate drop
			if c := cat["min_wage"]; c.Enabled {
				pr, ok1 := hF(p.RateOfWages)
				cr, ok2 := hF(m.RateOfWages)
				if ok1 && ok2 && pr > 0 && p.RateBasis == m.RateBasis && (pr-cr)/pr*100 > c.Threshold {
					add("min_wage", m, "H-ANOM-MW-1", map[string]string{"previous_rate": p.RateOfWages, "rate": m.RateOfWages, "previous_period": p.Period})
				}
			}
			// pay variance
			if c := cat["pay_variance"]; c.Enabled {
				pg, ok1 := hF(p.Gross)
				cg, ok2 := hF(m.Gross)
				if ok1 && ok2 && pg > 0 && p.DaysPayable == m.DaysPayable {
					if ch := (cg - pg) / pg * 100; ch > c.Threshold || -ch > c.Threshold {
						add("pay_variance", m, "H-ANOM-VAR-1", map[string]string{"previous_gross": p.Gross, "gross": m.Gross, "change_percent": strconv.FormatFloat(ch, 'f', 1, 64), "previous_period": p.Period})
					}
				}
			}
		}
		prev[m.EmployeeCode] = m
	}
	// contractor headcount per period
	if c := cat["contractor_headcount"]; c.Enabled {
		for _, l := range locs {
			if !contains(l.EstablishmentTypes, "contractor_site") || l.Headcount == 0 {
				continue
			}
			for _, per := range ds.Periods {
				n := 0
				for _, m := range ds.Months {
					if m.LocationID == l.ID && m.Period == per {
						n++
					}
				}
				if n > 0 && float64(hAbs(l.Headcount-n)) > c.Threshold {
					rows["contractor_headcount"] = append(rows["contractor_headcount"], InsightAnomalyRow{LocationID: l.ID, LocationName: l.Name, Period: per, RuleID: "H-ANOM-CTR-1",
						Fields: map[string]string{"headcount_on_record": strconv.Itoa(l.Headcount), "workers_on_wage_sheet": strconv.Itoa(n)}})
				}
			}
		}
	}
	// engine checks (visible at the plan tier)
	engineCat := map[string]string{"PREM_MIN_WAGE": "min_wage", "FREE_ATTENDANCE_COUNT": "attendance_payroll", "PREM_OT": "ot", "PREM_LEAVE": "leave",
		"BASIC_PF_BASE": "pf_esi_base", "BASIC_PF_AMOUNT": "pf_esi_base", "BASIC_ESI_ELIGIBILITY": "pf_esi_base", "BASIC_ESI_AMOUNT": "pf_esi_base", "PLAT_WAGE_DEFINITION": "excluded_pay"}
	seenEngine := map[string]bool{}
	for _, f := range findings {
		k, ok := engineCat[f.Check]
		if !ok || !cat[k].Enabled || f.Severity == "info" {
			continue
		}
		seenEngine[k] = true
		rows[k] = append(rows[k], InsightAnomalyRow{Employee: f.Employee, EmployeeName: empName[f.Employee], LocationID: f.LocationID, LocationName: locName[f.LocationID],
			Period: f.Period, RuleID: f.Check, Fields: map[string]string{"field": f.Field, "observed": f.Observed, "expected": f.Expected}})
	}
	var notChecked []string
	if !seenEngine["pf_esi_base"] && len(rows["pf_esi_base"]) == 0 && cat["pf_esi_base"].Enabled {
		notChecked = append(notChecked, "PF/ESI base: no engine PF/ESI finding at this plan tier (the checks need the Basic tier); nothing is computed here without them")
	}
	what := map[string]string{"weekly_off": "%d employee-months without a weekly off within the configured run of working days or with fewer weekly offs than whole weeks.",
		"min_wage":           "%d employee-months where the rate of wages fell below the previous month or the minimum wage check flagged the wage.",
		"attendance_payroll": "%d employee-months where payroll days do not match the muster roll or paid days are not explained.",
		"ot":                 "%d employee-months where overtime hours and overtime wages do not go together.", "leave": "%d employee-months where the leave balance does not carry over.",
		"pf_esi_base": "%d PF/ESI base or amount findings from the engine.", "contractor_headcount": "%d contractor site months where the headcount on record differs from the wage sheet.",
		"pay_variance": "%d employee-months with a gross pay change above the threshold at the same paid days.",
		"excluded_pay": "%d employee-months where excluded allowances are above 50%% of total remuneration (Code on Wages s.2(y))."}
	fix := map[string]string{"weekly_off": "Record the weekly off days in the muster roll or the compensatory off given.", "min_wage": "Check the rate change and pay arrears where the rate is below the notified minimum.",
		"attendance_payroll": "Reconcile the muster roll with the paid days and correct the source.", "ot": "Pay overtime at the statutory rate or correct the hours.",
		"leave": "Correct the opening balance to the previous closing balance.", "pf_esi_base": "Recompute PF/ESI on the correct wage base.",
		"contractor_headcount": "Update the site headcount or add the missing workers to the wage sheet.", "pay_variance": "Confirm the change (arrears, increment, recovery) and note it.",
		"excluded_pay": "Restructure on wages.complymgmt.ai in three steps: download the restructuring workbook, upload it there, bring the restructured structure back and re-validate."}
	out := []InsightAnomaly{}
	for _, c := range cfg.Categories {
		rs := rows[c.Key]
		if !c.Enabled || len(rs) == 0 {
			continue
		}
		emps, ls := map[string]bool{}, map[string]bool{}
		for _, r := range rs {
			if r.Employee != "" {
				emps[r.Employee] = true
			}
			ls[r.LocationID] = true
		}
		src := "computed"
		if seenEngine[c.Key] {
			src = "computed + engine_check"
		}
		rules := map[string]bool{}
		for _, r := range rs {
			rules[r.RuleID] = true
		}
		out = append(out, InsightAnomaly{Key: c.Key, Category: c.Key, Label: c.Label, Severity: c.Severity, Finding: fmt.Sprintf(what[c.Key], len(rs)),
			Fix: fix[c.Key], Source: src, RuleID: strings.Join(sortedKeys(rules), ", "), Employees: len(emps), Locations: len(ls), Rows: rs})
	}
	return out, notChecked
}

func hAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func hNextPeriod(p string) string { return periodStart(p).AddDate(0, 1, 0).Format("2006-01") }

func (s *Server) hHandleComputeAnomalies(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		DatasetID string `json:"dataset_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if a.scoped() {
		return errf(http.StatusForbidden, "out_of_scope", "the variance report covers every location; ask an administrator to run it")
	}
	ds, e := s.hDatasetFor(a.Org.ID, in.DatasetID)
	if e != nil {
		return e
	}
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	tier, _, _ := s.effectiveTier(a.Org.ID)
	rep, _ := safeCall(func() workforce.ValidationReport { return s.compFor(a.Org.ID).Validate(ds, locs, ds.Periods, tier) })
	cfg := s.hAnomalyConfig(a.Org.ID)
	an, nc := hComputeAnomalies(cfg, ds, locs, rep.Findings)
	if nc == nil {
		nc = []string{}
	}
	ar := InsightAnomalyReport{ID: newID("anr_"), OrgID: a.Org.ID, DatasetID: ds.ID, Periods: ds.Periods, ConfigVersion: cfg.Version, Anomalies: an,
		NotChecked: nc, ComputedBy: a.User.Name, ComputedAt: s.now()}
	if err := s.repo.PutInsightAnomalyReport(ar); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, hAnomalyView(a, ar))
	return nil
}

func hAnomalyView(a *authCtx, ar InsightAnomalyReport) map[string]any {
	out := []InsightAnomaly{}
	for _, an := range ar.Anomalies {
		rs := []InsightAnomalyRow{}
		emps, ls := map[string]bool{}, map[string]bool{}
		for _, r := range an.Rows {
			if a.inScope(r.LocationID) {
				rs = append(rs, r)
				if r.Employee != "" {
					emps[r.Employee] = true
				}
				ls[r.LocationID] = true
			}
		}
		if len(rs) == 0 {
			continue
		}
		an.Rows, an.Employees, an.Locations = rs, len(emps), len(ls)
		out = append(out, an)
	}
	return map[string]any{"id": ar.ID, "dataset_id": ar.DatasetID, "periods": ar.Periods, "config_version": ar.ConfigVersion, "anomalies": out,
		"not_checked": ar.NotChecked, "computed_by": ar.ComputedBy, "computed_at": ar.ComputedAt,
		"note": "These are warnings for review, not failures. Use this report to correct payroll/attendance and regenerate registers."}
}

func (s *Server) hHandleGetAnomalies(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListInsightAnomalyReports(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	if len(list) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"report": nil, "config": s.hAnomalyConfig(a.Org.ID)})
		return nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": hAnomalyView(a, list[0]), "config": s.hAnomalyConfig(a.Org.ID)})
	return nil
}

func (s *Server) hHandleAckAnomaly(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Key  string `json:"key"`
		Note string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if len(in.Note) > 1000 {
		return errf(http.StatusBadRequest, "too_long", "note ≤ 1000 characters")
	}
	now := s.now()
	ar, err := s.repo.UpdateInsightAnomalyReport(a.Org.ID, p["id"], func(x *InsightAnomalyReport) error {
		for i := range x.Anomalies {
			if x.Anomalies[i].Key == in.Key {
				x.Anomalies[i].Acknowledged, x.Anomalies[i].AckBy, x.Anomalies[i].AckAt, x.Anomalies[i].AckNote = true, a.User.Name, &now, strings.TrimSpace(in.Note)
				return nil
			}
		}
		return ErrNotFound
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, hAnomalyView(a, ar))
	return nil
}

func (s *Server) hHandleGetAnomalyConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListInsightAnomalyConfigs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"current": s.hAnomalyConfig(a.Org.ID), "versions": list, "default": hDefaultAnomalyConfig(a.Org.ID)})
	return nil
}

func (s *Server) hHandlePutAnomalyConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in InsightAnomalyConfig
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	def := map[string]InsightAnomalyCategory{}
	for _, c := range hDefaultAnomalyConfig(a.Org.ID).Categories {
		def[c.Key] = c
	}
	if len(in.Categories) != len(def) {
		return errf(http.StatusBadRequest, "invalid_config", "send every category (%d)", len(def))
	}
	seen := map[string]bool{}
	for i, c := range in.Categories {
		d, ok := def[c.Key]
		if !ok || seen[c.Key] {
			return errf(http.StatusBadRequest, "invalid_config", "unknown or repeated category %q", c.Key)
		}
		seen[c.Key] = true
		if c.Severity != "high" && c.Severity != "medium" && c.Severity != "low" {
			return errf(http.StatusBadRequest, "invalid_config", "severity must be high, medium or low (anomalies are warnings)")
		}
		if c.Threshold < 0 || c.Threshold > 1000 {
			return errf(http.StatusBadRequest, "invalid_config", "threshold must be 0–1000")
		}
		in.Categories[i].Label, in.Categories[i].Unit, in.Categories[i].Help = d.Label, d.Unit, d.Help
	}
	cur := s.hAnomalyConfig(a.Org.ID)
	in.ID, in.OrgID, in.Version, in.CreatedBy, in.CreatedAt = newID("acf_"), a.Org.ID, cur.Version+1, a.User.Name, s.now()
	if err := s.repo.PutInsightAnomalyConfig(in); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "insights.anomaly_config", in.ID, fmt.Sprintf("version %d", in.Version))
	writeJSON(w, http.StatusCreated, in)
	return nil
}

// ---------- recommendations ----------

type hRecommendation struct {
	ID         string   `json:"id"`
	Priority   string   `json:"priority"` // P0 | P1 | P2
	Type       string   `json:"type"`
	Title      string   `json:"title"`
	Detail     string   `json:"detail"`
	RuleIDs    []string `json:"rule_ids"`
	Locations  []string `json:"locations"`
	LocationID string   `json:"location_id,omitempty"`
	Period     string   `json:"period,omitempty"`
	OwnerRole  string   `json:"suggested_owner_role"`
	DueDate    string   `json:"suggested_due_date"`
	Severity   string   `json:"severity"`
	Count      int      `json:"count"`
	LinkType   string   `json:"link_type"`
	LinkID     string   `json:"link_id"`
	TaskID     string   `json:"task_id,omitempty"`
}

func (s *Server) hRecommendations(a *authCtx) ([]hRecommendation, *apiError) {
	snaps, err := s.hLatestSnapshots(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	due := func(days int) string { return s.now().AddDate(0, 0, days).Format("2006-01-02") }
	recs := []hRecommendation{}
	locName := map[string]string{}
	if ls, err := s.repo.ListLocations(a.Org.ID); err == nil {
		for _, l := range ls {
			locName[l.ID] = l.Name
		}
	}
	if len(snaps) > 0 {
		snap := snaps[0]
		type grp struct {
			f   InsightScoreFinding
			n   int
			emp map[string]bool
		}
		groups := map[string]*grp{}
		var order []string
		for _, f := range snap.Findings {
			if !a.inScope(f.LocationID) && f.LocationID != "" {
				continue
			}
			k := f.Check + "|" + f.LocationID
			g := groups[k]
			if g == nil {
				g = &grp{f: f, emp: map[string]bool{}}
				groups[k] = g
				order = append(order, k)
			}
			g.n++
			g.emp[f.Employee] = true
			if hSevRank(f.Severity) < hSevRank(g.f.Severity) {
				g.f = f
			}
		}
		for _, k := range order {
			g := groups[k]
			f := g.f
			pr, days := "P2", 14
			switch {
			case f.Severity == "critical" || f.Blocking:
				pr, days = "P0", 2
			case f.Severity == "high":
				pr, days = "P1", 7
			}
			typ, role := "Data mapping fix", "Payroll"
			switch f.Domain {
			case "Attendance":
				typ, role = "Policy mismatch", "HR"
			case "Employee":
				typ, role = "Missing upload", "HR"
			}
			if f.Check == "PREM_MIN_WAGE" {
				typ = "Wage correction required"
			}
			if f.Check == "PREM_OT" {
				typ = "OT correction required"
			}
			recs = append(recs, hRecommendation{ID: "rec_" + sha256Hex([]byte(snap.Period + "|" + k))[:24], Priority: pr, Type: typ,
				Title: fmt.Sprintf("%s at %s (%s)", f.RuleGroup, locName[f.LocationID], snap.Period), Detail: fmt.Sprintf("%d finding(s), %d employee(s): %s %s", g.n, len(g.emp), f.Message, f.Remedy),
				RuleIDs: []string{f.Check}, Locations: []string{locName[f.LocationID]}, LocationID: f.LocationID, Period: snap.Period, OwnerRole: role, DueDate: due(days),
				Severity: f.Severity, Count: g.n, LinkType: "finding", LinkID: f.Key})
		}
		// One calendar read labels every overdue return (no per-return lookups).
		retByID := map[string]workforce.ReturnDue{}
		if items, _, e := s.calendar(a.Org.ID, snap.Period, snap.Period); e == nil {
			for _, it := range items {
				retByID[it.ID] = it
			}
		}
		for _, id := range snap.OverdueReturns {
			rd, known := retByID[id]
			if known && !a.inScope(rd.LocationID) {
				continue
			}
			title := "Overdue return " + id
			var locs []string
			if known {
				title = "Overdue: " + rd.Obligation + " — " + rd.LocationName + " (due " + rd.DueDate + ")"
				locs = []string{rd.LocationName}
			}
			recs = append(recs, hRecommendation{ID: "rec_" + sha256Hex([]byte("ret|" + id))[:24], Priority: "P0", Type: "Return evidence pending",
				Title: title, Detail: "File the return and record the acknowledgement reference.", RuleIDs: []string{"RETURN_OVERDUE"}, Locations: locs,
				LocationID: rd.LocationID, OwnerRole: "Admin", DueDate: due(2), Severity: "critical", Count: 1, LinkType: "return", LinkID: id, Period: snap.Period})
		}
	}
	rows, _, _, _ := s.hRecordRows(a)
	for _, x := range rows {
		if (x.Status == "missing" || x.Status == "expired") && x.Effective == "applicable" {
			recs = append(recs, hRecommendation{ID: "rec_" + sha256Hex([]byte("rec|" + x.Item.Key))[:24], Priority: "P1", Type: "Missing upload",
				Title: "Upload evidence: " + x.Item.Name + " — " + x.Item.LocationName, Detail: "Maintain-only record without current evidence (" + x.Status + ").",
				RuleIDs: []string{"RECORD_EVIDENCE"}, Locations: []string{x.Item.LocationName}, LocationID: x.Item.LocationID, OwnerRole: "SPOC", DueDate: due(7),
				Severity: "high", Count: 1, LinkType: "record", LinkID: x.Item.ID})
		}
	}
	if v, ok, _ := s.hLatestScope(a); ok {
		for _, it := range v.Items {
			if it.Status == "applicable" && it.ItemType == "register" && it.TemplateStatus == "not_found" && it.AutoGeneration == "Y" && a.inScope(it.LocationID) {
				recs = append(recs, hRecommendation{ID: "rec_" + sha256Hex([]byte("tpl|" + it.Key))[:24], Priority: "P2", Type: "Template mapping missing",
					Title: "No library format for " + it.Name + " (" + it.FormID + ") — " + it.LocationName, Detail: "The register applies but the format library has no matching format; keep it by hand or request the format.",
					RuleIDs: []string{"TEMPLATE_NOT_FOUND"}, Locations: []string{it.LocationName}, LocationID: it.LocationID, OwnerRole: "Admin", DueDate: due(14),
					Severity: "low", Count: 1, LinkType: "scope_item", LinkID: it.ID})
			}
		}
	}
	// existing tasks
	tasks, _ := s.repo.ListWorkTasks(a.Org.ID)
	byLink := map[string]string{}
	for _, t := range tasks {
		if t.Link.Type == "recommendation" {
			byLink[t.Link.ID] = t.ID
		}
	}
	for i := range recs {
		recs[i].TaskID = byLink[recs[i].ID]
	}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].Priority < recs[j].Priority })
	return recs, nil
}

func hSevRank(s string) int {
	return map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}[s]
}

func (s *Server) hHandleRecommendations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	recs, e := s.hRecommendations(a)
	if e != nil {
		return e
	}
	counts := map[string]int{}
	for _, x := range recs {
		counts[x.Priority]++
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": recs, "counts": counts,
		"note": "Derived from the latest stored score snapshot, records evidence, overdue returns and the scope matrix."})
	return nil
}

func (s *Server) hHandleRecommendationsXLSX(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	recs, e := s.hRecommendations(a)
	if e != nil {
		return e
	}
	rows := [][]string{{"Priority", "Type", "Title", "Detail", "Rule ids", "Locations", "Suggested owner", "Suggested due date", "Task"}}
	for _, x := range recs {
		row := []string{x.Priority, x.Type, x.Title, x.Detail, strings.Join(x.RuleIDs, ", "), strings.Join(x.Locations, ", "), x.OwnerRole, x.DueDate, x.TaskID}
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		rows = append(rows, row)
	}
	b, err := writeXLSX([]xlsxSheet{{Name: "Recommendations", Rows: rows, Bold: 1}})
	if err != nil {
		return errf(http.StatusInternalServerError, "export_failed", "the workbook could not be written")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="recommendations.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

func (s *Server) hHandleRecommendationTasks(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		IDs     []string `json:"ids"`
		OwnerID string   `json:"owner_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if len(in.IDs) == 0 || len(in.IDs) > 200 {
		return errf(http.StatusBadRequest, "ids_required", "choose 1–200 recommendations")
	}
	recs, e := s.hRecommendations(a)
	if e != nil {
		return e
	}
	byID := map[string]hRecommendation{}
	for _, x := range recs {
		byID[x.ID] = x
	}
	created := []WorkTask{}
	skipped := []string{}
	for _, id := range in.IDs {
		x, ok := byID[id]
		if !ok || x.TaskID != "" {
			skipped = append(skipped, id)
			continue
		}
		sev := map[string]string{"P0": "critical", "P1": "high", "P2": "medium"}[x.Priority]
		typ := map[string]string{"Return evidence pending": "return_evidence", "Missing upload": "data_gap", "Template mapping missing": "template"}[x.Type]
		if typ == "" {
			typ = "audit_fix"
		}
		t, e := s.hNewTask(a, hTaskInput{Title: x.Title, Type: typ, Severity: sev, LocationID: x.LocationID, Period: x.Period, Summary: x.Detail,
			Link: WorkTaskLink{Type: "recommendation", ID: x.ID, Label: x.LinkType + ":" + x.LinkID}, OwnerID: in.OwnerID, DueDate: x.DueDate,
			Checklist: []string{"Correct the source data or record", "Re-run the checks", "Close this task with a note"}})
		if e != nil {
			return e
		}
		created = append(created, t)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"created": created, "skipped": skipped})
	return nil
}
