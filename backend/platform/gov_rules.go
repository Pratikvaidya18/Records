// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// GOV02 legal sources and effective-dated rules: browse the parameters the
// engine uses (embedded params.v1.json layered with published rule
// versions) with their provenance, and propose a new or changed value as a
// draft rule version. Every draft needs a source and an honest provenance
// status; values must be exact decimals (or dates), intervals must be in
// order and may only overlap an existing version when the author says the
// new version supersedes it. Publication goes through a release (GOV04).

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

var govProvenanceStatuses = []string{"official_verified", "corroborated_secondary", "owner_supplied_unverified", "engineering_default"}

// layeredRegistry is the registry the engine uses now (embedded + published).
func (s *Server) govLayeredRegistry() (*compliance.Registry, error) {
	base, err := s.govBaseEngine()
	if err != nil {
		return nil, err
	}
	s.gov.mu.RLock()
	overlay := append([]compliance.Param(nil), s.gov.overlay...)
	s.gov.mu.RUnlock()
	return compliance.Overlay(govBaseRegistry(base), overlay)
}

// govBaseRegistry is the engine's embedded statutory registry plus the rule
// parameter file (compliance.RuleParams: statutory limits such as night,
// weekly and half-day hours, child and adolescent ages, the PT annual cap and
// the VDA cycle, and internal risk, anomaly, completeness, rounding and
// plausible-age thresholds). Listing them here makes them visible and
// versionable on the Governance parameters screen like the statutory rates; a
// published version is layered on the engine registry, which Engine.rp reads
// before the rule parameter file. A rule parameter whose key, jurisdiction
// and category already exist in the engine registry is left to the engine
// registry.
func govBaseRegistry(base *compliance.Engine) *compliance.Registry {
	eng := base.Registry()
	type gk struct{ k, j, c string }
	have := map[gk]bool{}
	for _, p := range eng.Params {
		have[gk{p.Key, p.Jurisdiction, p.Category}] = true
	}
	params := append([]compliance.Param(nil), eng.Params...)
	if rp := compliance.RuleParams(); rp != nil {
		for _, p := range rp.Params {
			if !have[gk{p.Key, p.Jurisdiction, p.Category}] {
				params = append(params, p)
			}
		}
	}
	return &compliance.Registry{Version: eng.Version, Note: eng.Note, Params: params}
}

type govParamVersion struct {
	compliance.Param
	Origin   string `json:"origin"` // embedded | published
	RuleID   string `json:"rule_id,omitempty"`
	InForce  bool   `json:"in_force"`
	Trimmed  bool   `json:"trimmed,omitempty"` // an embedded version cut around a published one
	Interval string `json:"interval"`
}

type govParamGroup struct {
	Key          string            `json:"key"`
	Jurisdiction string            `json:"jurisdiction"`
	Category     string            `json:"category,omitempty"`
	Unit         string            `json:"unit,omitempty"`
	Slabs        bool              `json:"slabs"`
	Versions     []govParamVersion `json:"versions"`
	Current      *govParamVersion  `json:"current,omitempty"`
}

func govInterval(p compliance.Param) string {
	from, to := p.EffectiveFrom, p.EffectiveTo
	if from == "" {
		from = "earliest"
	}
	if to == "" {
		to = "until further notice"
	}
	return from + " → " + to
}

func (s *Server) handleGovParams(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	date := r.URL.Query().Get("date")
	if date == "" {
		date = s.now().Format("2006-01-02")
	}
	if !validDate(date) {
		return errf(http.StatusBadRequest, "invalid_date", "date must be YYYY-MM-DD")
	}
	reg, err := s.govLayeredRegistry()
	if err != nil {
		return errf(http.StatusInternalServerError, "registry", "the parameter registry could not be layered: %v", err)
	}
	base, _ := s.govBaseEngine()
	embedded := map[string]bool{}
	for _, p := range govBaseRegistry(base).Params {
		embedded[govHashJSON(p)] = true
	}
	published := map[string]string{}
	s.repo.GovRead(func(g *govState) {
		for _, r := range g.Rules {
			if r.Status == "published" {
				published[govHashJSON(r.Param)] = r.ID
			}
		}
	})
	type gk struct{ k, j, c string }
	groups := map[gk]*govParamGroup{}
	var order []gk
	for _, p := range reg.Params {
		k := gk{p.Key, p.Jurisdiction, p.Category}
		if groups[k] == nil {
			groups[k] = &govParamGroup{Key: p.Key, Jurisdiction: p.Jurisdiction, Category: p.Category, Unit: p.Unit, Versions: []govParamVersion{}}
			order = append(order, k)
		}
		v := govParamVersion{Param: p, Origin: "embedded", Interval: govInterval(p), InForce: (p.EffectiveFrom == "" || p.EffectiveFrom <= date) && (p.EffectiveTo == "" || p.EffectiveTo >= date)}
		h := govHashJSON(p)
		if id, ok := published[h]; ok {
			v.Origin, v.RuleID = "published", id
		} else if !embedded[h] {
			v.Trimmed = true
		}
		if len(p.Slabs) > 0 {
			groups[k].Slabs = true
		}
		groups[k].Versions = append(groups[k].Versions, v)
	}
	out := make([]govParamGroup, 0, len(order))
	sort.Slice(order, func(i, j int) bool {
		if order[i].k != order[j].k {
			return order[i].k < order[j].k
		}
		if order[i].j != order[j].j {
			return order[i].j < order[j].j
		}
		return order[i].c < order[j].c
	})
	for _, k := range order {
		g := groups[k]
		sort.Slice(g.Versions, func(i, j int) bool { return g.Versions[i].EffectiveFrom < g.Versions[j].EffectiveFrom })
		for i := range g.Versions {
			if g.Versions[i].InForce {
				v := g.Versions[i]
				g.Current = &v
			}
		}
		out = append(out, *g)
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": date, "groups": out, "provenance_statuses": govProvenanceStatuses,
		"note": "Values the engine uses now: the embedded parameter file layered with published rule versions. Changing a value needs a draft rule version, sandbox evidence and an independent checker."})
	return nil
}

type govRuleReq struct {
	Key          string               `json:"key"`
	Jurisdiction string               `json:"jurisdiction"`
	Category     string               `json:"category"`
	Value        string               `json:"value"`
	Unit         string               `json:"unit"`
	Rounding     string               `json:"rounding"`
	AppliesTo    []string             `json:"applies_to"`
	From         string               `json:"effective_from"`
	To           string               `json:"effective_to"`
	Provenance   workforce.Provenance `json:"provenance"`
	Supersedes   bool                 `json:"supersedes"`
	Reason       string               `json:"reason"`
	KnownFrom    string               `json:"known_from"`
}

type govRuleCheck struct {
	Issues      []govIssue         `json:"issues"`
	Overlaps    []compliance.Param `json:"overlaps"`
	Retro       bool               `json:"retrospective"`
	Impacted    []string           `json:"impacted_periods"`
	Replaces    []compliance.Param `json:"replaces"`
	ParamResult compliance.Param   `json:"-"`
}

// checkRule validates a proposed rule version against the layered registry.
func (s *Server) govCheckRule(req govRuleReq, selfID string) (govRuleCheck, *apiError) {
	rc := govRuleCheck{Issues: []govIssue{}, Overlaps: []compliance.Param{}, Impacted: []string{}, Replaces: []compliance.Param{}}
	reg, err := s.govLayeredRegistry()
	if err != nil {
		return rc, errf(http.StatusInternalServerError, "registry", "%v", err)
	}
	req.Key, req.Jurisdiction, req.Category = strings.TrimSpace(req.Key), strings.TrimSpace(req.Jurisdiction), strings.TrimSpace(req.Category)
	p := compliance.Param{Key: req.Key, Jurisdiction: req.Jurisdiction, Category: req.Category, Value: strings.TrimSpace(req.Value), Unit: req.Unit,
		Rounding: req.Rounding, AppliesTo: req.AppliesTo, EffectiveFrom: req.From, EffectiveTo: req.To,
		Provenance: workforce.Provenance{Source: strings.TrimSpace(req.Provenance.Source), Status: req.Provenance.Status, Note: strings.TrimSpace(req.Provenance.Note)}}
	known := false
	var template compliance.Param
	for _, x := range reg.Params {
		if x.Key == p.Key {
			known = true
			if x.Jurisdiction == p.Jurisdiction && x.Category == p.Category {
				template = x
			} else if template.Key == "" {
				template = x
			}
		}
	}
	add := func(level, code, field, msg string) {
		rc.Issues = append(rc.Issues, govNewIssue(level, code, field, msg))
	}
	if !known {
		add("error", "unknown_parameter", "key", "Records does not use a parameter called "+p.Key+". New kinds of rule need engineering review before any check can use them.")
	}
	if len(template.Slabs) > 0 {
		add("error", "slabs_not_editable", "value", "This parameter is a slab table. Slab tables are changed by engineering in this build; propose single values here.")
	}
	if p.Unit == "" {
		p.Unit = template.Unit
	}
	if p.Rounding == "" && template.Jurisdiction == p.Jurisdiction && template.Category == p.Category {
		p.Rounding = template.Rounding
	}
	if p.Jurisdiction == "" {
		add("error", "required", "jurisdiction", "Choose Central or the state.")
	}
	if len(p.Provenance.Source) < 10 {
		add("error", "source_required", "provenance.source", "Give the legal source: the notification, gazette or circular (number and date) and where it was read.")
	}
	if !contains(govProvenanceStatuses, p.Provenance.Status) {
		add("error", "provenance_status", "provenance.status", "Choose how the source was verified.")
	}
	if p.EffectiveFrom == "" {
		add("error", "required", "effective_from", "A new version needs the date it takes effect.")
	}
	if strings.TrimSpace(req.Reason) == "" {
		add("error", "required", "reason", "Say what changed and why (for the checker).")
	}
	if req.KnownFrom != "" && !validDate(req.KnownFrom) {
		add("error", "invalid_date", "known_from", "The date the change became known must be YYYY-MM-DD.")
	}
	if len(rc.Issues) == 0 {
		if err := compliance.ValidateParam(p); err != nil {
			msg := err.Error()
			switch {
			case strings.Contains(msg, "not a decimal"):
				msg = "The value must be an exact number such as 15000.00 (no commas or symbols)."
			case strings.Contains(msg, "effective_to before"):
				msg = "Effective to is before effective from."
			case strings.Contains(msg, "bad effective date"):
				msg = "Effective dates must be real dates (YYYY-MM-DD)."
			case strings.Contains(msg, "rounding"):
				msg = "Unknown rounding rule."
			}
			add("error", "invalid_value", "value", msg)
		}
	}
	if len(rc.Issues) == 0 {
		for _, x := range reg.Versions(p.Key, p.Jurisdiction, p.Category) {
			if govLowerBoundStr(x.EffectiveFrom) <= govUpperBoundStr(p.EffectiveTo) && govLowerBoundStr(p.EffectiveFrom) <= govUpperBoundStr(x.EffectiveTo) {
				rc.Overlaps = append(rc.Overlaps, x)
			}
		}
		if len(rc.Overlaps) > 0 && !req.Supersedes {
			add("error", "overlapping_interval", "effective_from",
				fmt.Sprintf("This overlaps %d version(s) already in force (%s). Tick 'supersedes' if this version replaces them for its dates.", len(rc.Overlaps), govInterval(rc.Overlaps[0])))
		}
		if req.Supersedes {
			rc.Replaces = rc.Overlaps
		}
		if _, err := compliance.Overlay(reg, []compliance.Param{p}); err != nil && len(rc.Overlaps) == 0 {
			add("error", "invalid_value", "value", "The version cannot be layered: "+err.Error())
		}
	}
	known2 := req.KnownFrom
	if known2 == "" {
		known2 = s.now().Format("2006-01-02")
	}
	if p.EffectiveFrom != "" && p.EffectiveFrom < known2 {
		rc.Retro = true
		end := known2
		if p.EffectiveTo != "" && p.EffectiveTo < end {
			end = p.EffectiveTo
		}
		rc.Impacted = periodsBetween(p.EffectiveFrom[:7], end[:7])
		add("warning", "retrospective", "effective_from", fmt.Sprintf("Retrospective: in force from %s but known only from %s. Wage periods %s already prepared may change when re-run; earlier outputs are never rewritten.", p.EffectiveFrom, known2, govSummarisePeriods(rc.Impacted)))
	}
	if p.Provenance.Status == "owner_supplied_unverified" || p.Provenance.Status == "engineering_default" {
		add("warning", "weak_source", "provenance.status", "The source is not independently verified; the checker will see this.")
	}
	rc.ParamResult = p
	_ = selfID
	return rc, nil
}

func govSummarisePeriods(ps []string) string {
	switch len(ps) {
	case 0:
		return "none"
	case 1:
		return ps[0]
	}
	return fmt.Sprintf("%s to %s (%d months)", ps[0], ps[len(ps)-1], len(ps))
}

func govLowerBoundStr(d string) string {
	if d == "" {
		return "0000-01-01"
	}
	return d
}

func govUpperBoundStr(d string) string {
	if d == "" {
		return "9999-12-31"
	}
	return d
}

func govRuleView(r GovRule) map[string]any {
	return map[string]any{"id": r.ID, "param": r.Param, "supersedes": r.Supersedes, "reason": r.Reason, "known_from": r.KnownFrom, "status": r.Status,
		"hash": r.Hash, "release_id": r.ReleaseID, "created_by_name": r.CreatedName, "created_at": r.CreatedAt, "updated_at": r.UpdatedAt,
		"published_at": r.PublishedAt, "interval": govInterval(r.Param)}
}

func (s *Server) handleGovListRules(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var rules []GovRule
	s.repo.GovRead(func(g *govState) {
		for _, x := range g.Rules {
			rules = append(rules, x)
		}
	})
	sort.Slice(rules, func(i, j int) bool { return rules[i].UpdatedAt.After(rules[j].UpdatedAt) })
	out := []map[string]any{}
	for _, x := range rules {
		out = append(out, govRuleView(x))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) handleGovGetRule(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var x GovRule
	var ok bool
	s.repo.GovRead(func(g *govState) { x, ok = g.Rules[p["id"]] })
	if !ok {
		return errNotFoundAPI
	}
	v := govRuleView(x)
	if x.Status == "draft" {
		rc, _ := s.govCheckRule(govRuleReqFrom(x), x.ID)
		v["check"] = rc
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func govRuleReqFrom(x GovRule) govRuleReq {
	p := x.Param
	return govRuleReq{Key: p.Key, Jurisdiction: p.Jurisdiction, Category: p.Category, Value: p.Value, Unit: p.Unit, Rounding: p.Rounding, AppliesTo: p.AppliesTo,
		From: p.EffectiveFrom, To: p.EffectiveTo, Provenance: p.Provenance, Supersedes: x.Supersedes, Reason: x.Reason, KnownFrom: x.KnownFrom}
}

func govRuleRejected(rc govRuleCheck) *apiError {
	for _, i := range rc.Issues {
		if i.Level == "error" {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: i.Code, Msg: i.Message, Extra: map[string]any{"issues": rc.Issues, "field": i.Field}}
		}
	}
	return nil
}

func (s *Server) handleGovCreateRule(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govRuleReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	rc, e := s.govCheckRule(req, "")
	if e != nil {
		return e
	}
	if e := govRuleRejected(rc); e != nil {
		return e
	}
	now := s.now()
	known := req.KnownFrom
	if known == "" {
		known = now.Format("2006-01-02")
	}
	x := GovRule{ID: newID("rul_"), Param: rc.ParamResult, Supersedes: req.Supersedes, Reason: truncate(strings.TrimSpace(req.Reason), 1000), KnownFrom: known,
		Status: "draft", CreatedBy: a.User.ID, CreatedName: govActorName(a), CreatedAt: now, UpdatedAt: now}
	x.Hash = govHashJSON([]any{x.Param, x.Supersedes, x.Reason, x.KnownFrom})
	if err := s.repo.GovMutate(func(g *govState) error { g.Rules[x.ID] = x; return nil }); err != nil {
		return repoErr(err)
	}
	v := govRuleView(x)
	v["check"] = rc
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func (s *Server) handleGovUpdateRule(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govRuleReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	rc, e := s.govCheckRule(req, p["id"])
	if e != nil {
		return e
	}
	if e := govRuleRejected(rc); e != nil {
		return e
	}
	var out GovRule
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		x, ok := g.Rules[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if x.Status != "draft" {
			conflict = errf(http.StatusConflict, "not_draft", "only a draft rule version can be changed; propose a new version instead")
			return ErrConflict
		}
		x.Param, x.Supersedes, x.Reason, x.UpdatedAt = rc.ParamResult, req.Supersedes, truncate(strings.TrimSpace(req.Reason), 1000), s.now()
		if req.KnownFrom != "" {
			x.KnownFrom = req.KnownFrom
		}
		x.Hash = govHashJSON([]any{x.Param, x.Supersedes, x.Reason, x.KnownFrom})
		g.Rules[x.ID] = x
		out = x
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	v := govRuleView(out)
	v["check"] = rc
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) handleGovDeleteRule(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		x, ok := g.Rules[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if x.Status != "draft" || govInOpenRelease(g, "rule", x.ID) {
			conflict = errf(http.StatusConflict, "not_draft", "only a draft that is not awaiting review can be discarded")
			return ErrConflict
		}
		delete(g.Rules, x.ID)
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func govInOpenRelease(g *govState, kind, id string) bool {
	for _, rel := range g.Releases {
		if rel.Status == "in_review" || rel.Status == "approved" {
			for _, it := range rel.Items {
				if it.Kind == kind && it.ID == id {
					return true
				}
			}
		}
	}
	return false
}

var _ = time.Now
