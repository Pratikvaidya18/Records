// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Owner sitemap screens for workstream D (docs/project/SITEMAP_CROSSWALK.md):
// ADM-LIB-01/02 master obligation library and obligation editor, ADM-VAR-01
// variant builder, ADM-SCOPE-01 scope rule config, ADM-TPL-01 template asset
// library (ZIP ingest, tree), ADM-TPL-02 matching engine config, ADM-TPL-05
// versioning and retirement, ADM-REL-01 release manager (impact), CL-RUN-04
// template resolver (tenant) and OPS-TPL-01 resolver queue.
//
// The obligation library is the owner's REGISTER_MASTER / RETURNS_MASTER
// (rrlib, owner_supplied_unverified). Every change is a draft GovChange that
// is published through a release (maker ≠ checker ≠ publisher, sandbox
// evidence). The effective library = owner rows + published changes.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/rrlib"
	"interim-registers/workforce"
)

// ---------- change payloads ----------

type govObligationEdit struct {
	Key              string            `json:"register_key"`
	New              bool              `json:"new,omitempty"`
	Kind             string            `json:"kind,omitempty"` // register | return (new only)
	Fields           map[string]string `json:"fields,omitempty"`
	RetireFrom       string            `json:"retire_from,omitempty"`
	TemplateFormatID string            `json:"template_format_id,omitempty"`
	RulePack         string            `json:"rule_pack,omitempty"`
}

type govVariant struct {
	Key           string            `json:"register_key"`
	State         string            `json:"state"`
	City          string            `json:"city,omitempty"`
	AG            string            `json:"appropriate_government,omitempty"`
	Scenario      string            `json:"scenario,omitempty"`
	EffectiveFrom string            `json:"effective_from"`
	EffectiveTo   string            `json:"effective_to,omitempty"`
	Overrides     map[string]string `json:"overrides"`
}

type govScopeRule struct {
	ID             string `json:"id"`
	CriterionType  string `json:"criterion_type"`
	CriterionKey   string `json:"criterion_key"`
	CriterionValue string `json:"criterion_value"`
	ItemType       string `json:"item_type"`
	Act            string `json:"applicable_act"`
	IsApplicable   string `json:"is_applicable"` // Y | N
	Conditions     string `json:"conditions,omitempty"`
	Notes          string `json:"notes,omitempty"`
	EffectiveFrom  string `json:"effective_from,omitempty"`
	Retired        bool   `json:"retired,omitempty"`
}

type govTemplateRetire struct {
	FormatID   string `json:"format_id"`
	RetireFrom string `json:"retire_from"`
	Reason     string `json:"reason"`
}

var govChangeKinds = map[string]string{
	"obligation_edit": "layout.write", "variant": "layout.write", "match_config": "layout.write", "template_retire": "layout.write",
	"scope_rule": "rule.write", "return_map": "layout.write",
}

// govReturnMap (1-E) maps a return obligation explicitly to the editor
// format it prints with, replacing the title heuristic for that return.
// OrgID "" applies to every client; a client mapping wins over it.
type govReturnMap struct {
	State      string `json:"state"`
	Obligation string `json:"obligation"`
	FormatID   string `json:"format_id"`
	OrgID      string `json:"org_id,omitempty"`
}

// editable obligation fields (owner tracker columns)
var govObligationFields = []string{"register_name", "form_id", "applicable_act", "state_scope", "frequency", "appropriate_government",
	"establishment_type", "scenario_type", "industry_applicability", "headcount_threshold", "format_type", "maintained_by", "sla_days",
	"retention_period", "regulatory_authority", "labour_code_ready", "auto_generation", "rule_reference", "remarks",
	"return_name", "filing_frequency", "due_date_formula", "filing_authority"}

var govScopeCriteria = []string{"establishment_type", "headcount", "state", "scenario", "industry", "appropriate_government"}

func govChangeLabel(c GovChange) string {
	switch c.Kind {
	case "obligation_edit":
		var p govObligationEdit
		_ = json.Unmarshal(c.Payload, &p)
		what := "edit"
		switch {
		case p.New:
			what = "new obligation"
		case p.RetireFrom != "":
			what = "retire from " + p.RetireFrom
		case p.TemplateFormatID != "" && len(p.Fields) == 0:
			what = "assign template " + p.TemplateFormatID
		}
		return "Obligation " + truncate(p.Key, 80) + ": " + what
	case "variant":
		var p govVariant
		_ = json.Unmarshal(c.Payload, &p)
		return fmt.Sprintf("Variant of %s for %s from %s", truncate(p.Key, 60), strings.Trim(p.State+" "+p.City, " "), p.EffectiveFrom)
	case "scope_rule":
		var p govScopeRule
		_ = json.Unmarshal(c.Payload, &p)
		return fmt.Sprintf("Scope rule %s = %s → %s (%s)", p.CriterionType, p.CriterionKey, p.ItemType, p.IsApplicable)
	case "match_config":
		return "Template matching weights and thresholds"
	case "template_retire":
		var p govTemplateRetire
		_ = json.Unmarshal(c.Payload, &p)
		return "Retire format " + p.FormatID + " from " + p.RetireFrom
	case "return_map":
		var p govReturnMap
		_ = json.Unmarshal(c.Payload, &p)
		who := "all clients"
		if p.OrgID != "" {
			who = "client " + p.OrgID
		}
		return fmt.Sprintf("Return %s (%s) prints with format %s for %s", truncate(p.Obligation, 80), p.State, p.FormatID, who)
	}
	return c.Kind
}

// govValidateChange checks a payload against its schema and the library.
func (s *Server) govValidateChange(kind string, raw json.RawMessage) ([]govIssue, string) {
	var out []govIssue
	add := func(code, field, msg string) { out = append(out, govNewIssue("error", code, field, msg)) }
	lib, err := rrlib.Load()
	if err != nil {
		add("library", "", err.Error())
		return out, ""
	}
	dec := func(v any) bool {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if err := d.Decode(v); err != nil {
			add("invalid_payload", "", "The change could not be read: "+err.Error())
			return false
		}
		return true
	}
	text := func(field, v string) {
		if why := govUnsafeText(v); why != "" {
			add("unsafe_text", field, field+" "+why+".")
		}
		if len(v) > 500 {
			add("too_long", field, field+" is longer than 500 characters.")
		}
	}
	switch kind {
	case "obligation_edit":
		var p govObligationEdit
		if !dec(&p) {
			return out, ""
		}
		_, exists := lib.Get(p.Key)
		switch {
		case p.New && exists:
			add("duplicate_key", "register_key", "An obligation with this key already exists.")
		case p.New && (p.Kind != "register" && p.Kind != "return"):
			add("required", "kind", "Choose register or return.")
		case p.New && strings.TrimSpace(p.Fields["register_name"]+p.Fields["return_name"]) == "":
			add("required", "fields.register_name", "A new obligation needs a name.")
		case !p.New && !exists:
			add("unknown_obligation", "register_key", "No obligation has this key.")
		}
		if p.New && !regexp.MustCompile(`^[^|]{1,60}\|[^|]{1,60}\|[^|]{1,80}\|[^|]{1,160}$`).MatchString(p.Key) {
			add("invalid_key", "register_key", "A new key reads State|Act|Form ID|Register name.")
		}
		for k, v := range p.Fields {
			if !contains(govObligationFields, k) {
				add("unknown_field", "fields."+k, k+" is not an editable obligation column.")
			}
			text("fields."+k, v)
		}
		if p.RetireFrom != "" && !validDate(p.RetireFrom) {
			add("invalid_date", "retire_from", "The retirement date must be YYYY-MM-DD.")
		}
		if p.TemplateFormatID != "" {
			if _, ok := s.gov.global.Get(p.TemplateFormatID); !ok {
				add("unknown_format", "template_format_id", "That format is not in the library.")
			}
		}
		text("rule_pack", p.RulePack)
		if len(p.Fields) == 0 && p.RetireFrom == "" && p.TemplateFormatID == "" && p.RulePack == "" {
			add("empty", "", "Change at least one thing.")
		}
		return out, p.Key
	case "variant":
		var p govVariant
		if !dec(&p) {
			return out, ""
		}
		if _, ok := lib.Get(p.Key); !ok {
			add("unknown_obligation", "register_key", "Choose the obligation this variant belongs to.")
		}
		if strings.TrimSpace(p.State) == "" {
			add("required", "state", "A variant is for a state (and optionally a city, AG or scenario).")
		}
		if !validDate(p.EffectiveFrom) {
			add("invalid_date", "effective_from", "Effective from must be YYYY-MM-DD.")
		}
		if p.EffectiveTo != "" && (!validDate(p.EffectiveTo) || p.EffectiveTo < p.EffectiveFrom) {
			add("date_order", "effective_to", "Effective to must be a date after effective from.")
		}
		if len(p.Overrides) == 0 {
			add("empty", "overrides", "Say what is different in this variant (form, template, frequency…).")
		}
		for k, v := range p.Overrides {
			if !contains(govObligationFields, k) && k != "template_format_id" {
				add("unknown_field", "overrides."+k, k+" cannot be varied.")
			}
			text("overrides."+k, v)
		}
		for _, v := range []string{p.State, p.City, p.AG, p.Scenario} {
			text("variant", v)
		}
		// no overlap with a published variant for the same tuple
		s.repo.GovRead(func(g *govState) {
			for _, c := range g.Changes {
				if c.Kind != "variant" || c.Status != "published" {
					continue
				}
				var q govVariant
				if json.Unmarshal(c.Payload, &q) != nil || q.Key != p.Key || q.State != p.State || q.City != p.City || q.AG != p.AG || q.Scenario != p.Scenario {
					continue
				}
				if govLowerBoundStr(q.EffectiveFrom) <= govUpperBoundStr(p.EffectiveTo) && govLowerBoundStr(p.EffectiveFrom) <= govUpperBoundStr(q.EffectiveTo) {
					add("overlapping_interval", "effective_from", fmt.Sprintf("A published variant for the same state, city, AG and scenario is in force %s → %s.", q.EffectiveFrom, govOrDash(q.EffectiveTo)))
				}
			}
		})
		return out, p.Key
	case "scope_rule":
		var p govScopeRule
		if !dec(&p) {
			return out, ""
		}
		if !contains(govScopeCriteria, p.CriterionType) {
			add("invalid_criterion", "criterion_type", "Choose what triggers inclusion: "+strings.Join(govScopeCriteria, ", ")+".")
		}
		if strings.TrimSpace(p.CriterionKey) == "" || strings.TrimSpace(p.ItemType) == "" {
			add("required", "criterion_key", "Give the criterion value and the registers or returns it brings in.")
		}
		if p.IsApplicable != "Y" && p.IsApplicable != "N" {
			add("required", "is_applicable", "Say whether the criterion includes (Y) or excludes (N).")
		}
		if p.EffectiveFrom != "" && !validDate(p.EffectiveFrom) {
			add("invalid_date", "effective_from", "Effective from must be YYYY-MM-DD.")
		}
		for _, v := range []string{p.CriterionKey, p.CriterionValue, p.ItemType, p.Act, p.Conditions, p.Notes} {
			text("scope rule", v)
		}
		return out, p.ID
	case "match_config":
		var p rrlib.MatchConfig
		if !dec(&p) {
			return out, ""
		}
		if err := p.Validate(); err != nil {
			add("invalid_config", "", err.Error())
		}
		return out, "matching"
	case "template_retire":
		var p govTemplateRetire
		if !dec(&p) {
			return out, ""
		}
		if _, ok := s.gov.global.Get(p.FormatID); !ok {
			add("unknown_format", "format_id", "That format is not in the library.")
		}
		if !validDate(p.RetireFrom) {
			add("invalid_date", "retire_from", "Retire from must be YYYY-MM-DD.")
		}
		if strings.TrimSpace(p.Reason) == "" {
			add("required", "reason", "Say why the format is retired (for the checker).")
		}
		text("reason", p.Reason)
		return out, p.FormatID
	case "return_map":
		var p govReturnMap
		if !dec(&p) {
			return out, ""
		}
		if strings.TrimSpace(p.State) == "" || strings.TrimSpace(p.Obligation) == "" {
			add("required", "obligation", "Give the state and the return obligation exactly as listed.")
		}
		text("state", p.State)
		text("obligation", p.Obligation)
		lib := workforce.Library(govLibView{s})
		if p.OrgID != "" {
			if o, err := s.repo.Org(p.OrgID); err != nil || o.Kind == "platform" {
				add("invalid_target_org", "org_id", "Choose the client this mapping is for.")
			} else {
				lib = s.libFor(p.OrgID)
			}
		}
		if e, ok := lib.Get(p.FormatID); !ok {
			add("unknown_format", "format_id", "That format is not published for this scope.")
		} else if e.Kind != "return" && e.Kind != "statement" {
			add("not_a_return", "format_id", "Map a return to a return or statement format.")
		}
		return out, strings.Join([]string{p.State, p.Obligation, p.OrgID}, "|")
	}
	add("invalid_kind", "kind", "Unknown change kind.")
	return out, ""
}

// govReturnMapping is the format explicitly mapped (1-E) to a return for
// an org: a published client mapping first, then a published mapping for
// all clients; the latest publication wins. "" when none.
func (s *Server) govReturnMapping(orgID string, it workforce.ReturnDue) string {
	best, bestOrg := "", false
	var at string
	s.repo.GovRead(func(g *govState) {
		for _, c := range g.Changes {
			if c.Kind != "return_map" || c.Status != "published" || c.PublishedAt == nil {
				continue
			}
			var p govReturnMap
			if json.Unmarshal(c.Payload, &p) != nil || !strings.EqualFold(strings.TrimSpace(p.State), strings.TrimSpace(it.State)) ||
				!strings.EqualFold(strings.TrimSpace(p.Obligation), strings.TrimSpace(it.Obligation)) {
				continue
			}
			if p.OrgID != "" && p.OrgID != orgID {
				continue
			}
			isOrg := p.OrgID != ""
			ts := c.PublishedAt.UTC().Format("2006-01-02T15:04:05.000000000") + c.ID
			if best == "" || (isOrg && !bestOrg) || (isOrg == bestOrg && ts > at) {
				best, bestOrg, at = p.FormatID, isOrg, ts
			}
		}
	})
	return best
}

func govOrDash(s string) string {
	if s == "" {
		return "until further notice"
	}
	return s
}

// ---------- effective library view (cached per reload) ----------

type govRRView struct {
	obligations []rrlib.Obligation
	byKey       map[string]int
	status      map[string]string
	best        map[string][]rrlib.Candidate
	assigned    map[string]string // key → confirmed format id
	retired     map[string]string // key → retire date
	rulePack    map[string]string
	variants    map[string][]govVariant
	scope       []govScopeRule
	match       rrlib.MatchConfig
	index       *rrlib.Index
}

type govRRCache struct {
	mu   sync.Mutex
	view *govRRView
}

func (s *Server) govRRCache() *govRRCache { return &s.gov.rr }

// govInvalidateRR drops the cached view (after a publication or rollback).
func (s *Server) govInvalidateRR() {
	c := s.govRRCache()
	c.mu.Lock()
	c.view = nil
	c.mu.Unlock()
}

func govPublishedChanges(g *govState, kind string) []GovChange {
	var out []GovChange
	for _, c := range g.Changes {
		if c.Kind == kind && c.Status == "published" && c.PublishedAt != nil {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].PublishedAt.Equal(*out[j].PublishedAt) {
			return out[i].PublishedAt.Before(*out[j].PublishedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Server) govRRViewNow() (*govRRView, error) {
	c := s.govRRCache()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.view != nil {
		return c.view, nil
	}
	lib, err := rrlib.Load()
	if err != nil {
		return nil, err
	}
	v := &govRRView{byKey: map[string]int{}, status: map[string]string{}, best: map[string][]rrlib.Candidate{}, assigned: map[string]string{},
		retired: map[string]string{}, rulePack: map[string]string{}, variants: map[string][]govVariant{}, match: rrlib.DefaultMatch}
	v.obligations = append(v.obligations, lib.Obligations...)
	for i, o := range v.obligations {
		v.byKey[o.Key] = i
	}
	for i, r := range lib.Applicability {
		v.scope = append(v.scope, govScopeRule{ID: fmt.Sprintf("owner-%02d", i+1), CriterionType: r["criterion_type"], CriterionKey: r["criterion_key"],
			CriterionValue: r["criterion_value"], ItemType: r["item_type"], Act: r["applicable_act"], IsApplicable: r["is_applicable"],
			Conditions: r["conditions"], Notes: r["notes"]})
	}
	var edits, variants, scopes, matches []GovChange
	s.repo.GovRead(func(g *govState) {
		edits, variants = govPublishedChanges(g, "obligation_edit"), govPublishedChanges(g, "variant")
		scopes, matches = govPublishedChanges(g, "scope_rule"), govPublishedChanges(g, "match_config")
	})
	for _, c := range edits {
		var p govObligationEdit
		if json.Unmarshal(c.Payload, &p) != nil {
			continue
		}
		i, ok := v.byKey[p.Key]
		if !ok && p.New {
			o := rrlib.Obligation{Key: p.Key, Kind: p.Kind, Fields: map[string]string{}, SourceTab: "records_builder", Provenance: "records_maker_checker"}
			v.byKey[p.Key] = len(v.obligations)
			v.obligations = append(v.obligations, o)
			i, ok = v.byKey[p.Key], true
		}
		if !ok {
			continue
		}
		o := v.obligations[i]
		f := map[string]string{}
		for k, x := range o.Fields {
			f[k] = x
		}
		for k, x := range p.Fields {
			f[k] = x
		}
		o.Fields = f
		govApplyFields(&o)
		v.obligations[i] = o
		if p.RetireFrom != "" {
			v.retired[p.Key] = p.RetireFrom
		}
		if p.TemplateFormatID != "" {
			v.assigned[p.Key] = p.TemplateFormatID
		}
		if p.RulePack != "" {
			v.rulePack[p.Key] = p.RulePack
		}
	}
	for _, c := range variants {
		var p govVariant
		if json.Unmarshal(c.Payload, &p) == nil {
			v.variants[p.Key] = append(v.variants[p.Key], p)
		}
	}
	for _, c := range scopes {
		var p govScopeRule
		if json.Unmarshal(c.Payload, &p) != nil {
			continue
		}
		replaced := false
		for i := range v.scope {
			if v.scope[i].ID == p.ID {
				v.scope[i], replaced = p, true
			}
		}
		if !replaced {
			v.scope = append(v.scope, p)
		}
	}
	for _, c := range matches {
		var p rrlib.MatchConfig
		if json.Unmarshal(c.Payload, &p) == nil && p.Validate() == nil {
			v.match = p
		}
	}
	v.index = rrlib.NewIndex(s.gov.global.All())
	for _, o := range v.obligations {
		cands, st := v.index.Match(o, v.match, 5)
		if id := v.assigned[o.Key]; id != "" {
			st = rrlib.StatusMapped
		}
		v.status[o.Key], v.best[o.Key] = st, cands
	}
	c.view = v
	return v, nil
}

// govApplyFields refreshes the typed fields from the owner columns.
func govApplyFields(o *rrlib.Obligation) {
	f := o.Fields
	pick := func(keys ...string) string {
		for _, k := range keys {
			if f[k] != "" {
				return f[k]
			}
		}
		return ""
	}
	o.Name = pick("register_name", "return_name")
	o.FormID, o.Act, o.State = f["form_id"], f["applicable_act"], f["state_scope"]
	o.Frequency = pick("frequency", "filing_frequency")
	o.AG, o.EstType, o.Scenario, o.AutoGen = f["appropriate_government"], f["establishment_type"], f["scenario_type"], f["auto_generation"]
	o.ActCode = rrlib.ActCode(o.Act)
}

type govObligationRow struct {
	rrlib.Obligation
	TemplateStatus string  `json:"template_status"`
	LinkedFormat   string  `json:"linked_format_id,omitempty"`
	LinkedTitle    string  `json:"linked_format_title,omitempty"`
	BestScore      float64 `json:"match_score"`
	RetireFrom     string  `json:"retire_from,omitempty"`
	RulePack       string  `json:"rule_pack,omitempty"`
	Variants       int     `json:"variants"`
	PendingDrafts  int     `json:"pending_drafts"`
}

func (v *govRRView) row(o rrlib.Obligation, pending int) govObligationRow {
	r := govObligationRow{Obligation: o, TemplateStatus: v.status[o.Key], RetireFrom: v.retired[o.Key], RulePack: v.rulePack[o.Key],
		Variants: len(v.variants[o.Key]), PendingDrafts: pending}
	r.Fields = nil
	if c := v.best[o.Key]; len(c) > 0 {
		r.BestScore = c[0].Score
		if r.TemplateStatus == rrlib.StatusHigh {
			r.LinkedFormat, r.LinkedTitle = c[0].FormatID, c[0].Title
		}
	}
	if id := v.assigned[o.Key]; id != "" {
		r.LinkedFormat = id
	}
	return r
}

func (s *Server) govPendingByTarget() map[string]int {
	out := map[string]int{}
	s.repo.GovRead(func(g *govState) {
		for _, c := range g.Changes {
			if c.Status == "draft" {
				out[c.Target]++
			}
		}
	})
	return out
}

// ---------- obligations (ADM-LIB-01/02) ----------

func (s *Server) handleGovRRSummary(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	lib, err := rrlib.Load()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	counts := map[string]map[string]int{"register": {}, "return": {}}
	for _, o := range v.obligations {
		counts[o.Kind][v.status[o.Key]]++
		counts[o.Kind]["total"]++
	}
	states, acts := map[string]bool{}, map[string]bool{}
	for _, o := range v.obligations {
		states[o.State], acts[o.Act] = true, true
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": lib.Source, "counts": counts, "match": v.match, "default_match": rrlib.DefaultMatch,
		"states": govSortedKeys(states), "acts": govSortedKeys(acts), "coverage": lib.Coverage, "coverage_columns": lib.CoverageCols,
		"recognition": lib.Recognition, "editable_fields": govObligationFields,
		"note": "Owner reference data (owner_supplied_unverified). Template status links each obligation to a Records library format by form id and state; NOT_FOUND, LOW and REVIEW go to the resolver queue."})
	return nil
}

func govSortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		if k != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Server) handleGovListObligations(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	q := r.URL.Query()
	kind, state, act, freq, autogen, status, mapped := q.Get("kind"), q.Get("state"), q.Get("act"), q.Get("frequency"), q.Get("auto_generation"), q.Get("status"), q.Get("mapped")
	words := strings.Fields(strings.ToLower(q.Get("q")))
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	pending := s.govPendingByTarget()
	var rows []govObligationRow
	for _, o := range v.obligations {
		st := v.status[o.Key]
		switch {
		case kind != "" && o.Kind != kind, state != "" && o.State != state, act != "" && o.Act != act, freq != "" && o.Frequency != freq,
			autogen != "" && o.AutoGen != autogen, status != "" && !contains(strings.Split(status, ","), st):
			continue
		case mapped == "mapped" && st != rrlib.StatusHigh && st != rrlib.StatusMapped, mapped == "unmapped" && (st == rrlib.StatusHigh || st == rrlib.StatusMapped):
			continue
		}
		if len(words) > 0 {
			hay := strings.ToLower(o.Key + " " + o.Name + " " + o.FormID + " " + o.Act)
			ok := true
			for _, w := range words {
				if !strings.Contains(hay, w) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		rows = append(rows, v.row(o, pending[o.Key]))
	}
	total := len(rows)
	const per = 50
	from := (page - 1) * per
	if from > total {
		from = total
	}
	to := min(from+per, total)
	out := rows[from:to]
	if out == nil {
		out = []govObligationRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": total, "page": page, "per_page": per})
	return nil
}

func (s *Server) handleGovGetObligation(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	key := r.URL.Query().Get("key")
	i, ok := v.byKey[key]
	if !ok {
		return errNotFoundAPI
	}
	o := v.obligations[i]
	lib, _ := rrlib.Load()
	base, _ := lib.Get(key)
	var drafts []GovChange
	s.repo.GovRead(func(g *govState) {
		for _, c := range g.Changes {
			if c.Target == key {
				drafts = append(drafts, c)
			}
		}
	})
	sort.Slice(drafts, func(i, j int) bool { return drafts[i].UpdatedAt.After(drafts[j].UpdatedAt) })
	if drafts == nil {
		drafts = []GovChange{}
	}
	var scope []govScopeRule
	for _, sr := range v.scope {
		if o.ActCode != "" && rrlib.ActCode(sr.Act) == o.ActCode {
			scope = append(scope, sr)
		}
	}
	vars := v.variants[key]
	if vars == nil {
		vars = []govVariant{}
	}
	cands := v.best[key]
	if cands == nil {
		cands = []rrlib.Candidate{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"obligation": v.row(o, 0), "fields": o.Fields, "owner_fields": base.Fields, "candidates": cands,
		"variants": vars, "changes": drafts, "scope_rules": scope, "assets": s.govAssetMatches(o, 5)})
	return nil
}

// ---------- changes ----------

type govChangeReq struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
	Note    string          `json:"note"`
}

func (s *Server) handleGovListChanges(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	kind, status := r.URL.Query().Get("kind"), r.URL.Query().Get("status")
	out := []map[string]any{}
	s.repo.GovRead(func(g *govState) {
		var cs []GovChange
		for _, c := range g.Changes {
			if (kind == "" || c.Kind == kind) && (status == "" || c.Status == status) {
				cs = append(cs, c)
			}
		}
		sort.Slice(cs, func(i, j int) bool { return cs[i].UpdatedAt.After(cs[j].UpdatedAt) })
		for _, c := range cs {
			out = append(out, map[string]any{"id": c.ID, "kind": c.Kind, "target": c.Target, "label": govChangeLabel(c), "payload": c.Payload, "note": c.Note,
				"status": c.Status, "hash": c.Hash, "release_id": c.ReleaseID, "created_by_name": c.CreatedName, "updated_at": c.UpdatedAt,
				"in_open_release": govInOpenRelease(g, "change", c.ID)})
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func govRejected(issues []govIssue) *apiError {
	for _, i := range issues {
		if i.Level == "error" {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: i.Code, Msg: i.Message, Extra: map[string]any{"issues": issues, "field": i.Field}}
		}
	}
	return nil
}

func (s *Server) handleGovCreateChange(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govChangeReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	cap, ok := govChangeKinds[req.Kind]
	if !ok {
		return errf(http.StatusBadRequest, "invalid_kind", "unknown change kind")
	}
	if !a.can(cap) {
		return errForbidden(cap)
	}
	issues, target := s.govValidateChange(req.Kind, req.Payload)
	if e := govRejected(issues); e != nil {
		return e
	}
	now := s.now()
	c := GovChange{ID: newID("chg_"), Kind: req.Kind, Target: target, Payload: req.Payload, Note: truncate(strings.TrimSpace(req.Note), 1000), Status: "draft",
		CreatedBy: a.User.ID, CreatedName: govActorName(a), CreatedAt: now, UpdatedAt: now}
	c.Hash = govHashJSON([]any{c.Kind, c.Target, json.RawMessage(c.Payload)})
	if err := s.repo.GovMutate(func(g *govState) error { g.Changes[c.ID] = c; return nil }); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": c.ID, "kind": c.Kind, "target": c.Target, "label": govChangeLabel(c), "status": c.Status, "hash": c.Hash})
	return nil
}

func (s *Server) handleGovUpdateChange(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govChangeReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	var kind string
	s.repo.GovRead(func(g *govState) { kind = g.Changes[p["id"]].Kind })
	if kind == "" {
		return errNotFoundAPI
	}
	if !a.can(govChangeKinds[kind]) {
		return errForbidden(govChangeKinds[kind])
	}
	issues, target := s.govValidateChange(kind, req.Payload)
	if e := govRejected(issues); e != nil {
		return e
	}
	var conflict *apiError
	var out GovChange
	err := s.repo.GovMutate(func(g *govState) error {
		c := g.Changes[p["id"]]
		if c.Status != "draft" || govInOpenRelease(g, "change", c.ID) {
			conflict = errf(http.StatusConflict, "not_draft", "only a draft that is not awaiting review can be changed")
			return ErrConflict
		}
		c.Payload, c.Target, c.Note, c.UpdatedAt = req.Payload, target, truncate(strings.TrimSpace(req.Note), 1000), s.now()
		c.Hash = govHashJSON([]any{c.Kind, c.Target, json.RawMessage(c.Payload)})
		g.Changes[c.ID] = c
		out = c
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": out.ID, "kind": out.Kind, "label": govChangeLabel(out), "status": out.Status, "hash": out.Hash})
	return nil
}

func (s *Server) handleGovDeleteChange(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		c, ok := g.Changes[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if !a.can(govChangeKinds[c.Kind]) {
			conflict = errForbidden(govChangeKinds[c.Kind])
			return ErrConflict
		}
		if c.Status != "draft" || govInOpenRelease(g, "change", c.ID) {
			conflict = errf(http.StatusConflict, "not_draft", "only a draft that is not awaiting review can be discarded")
			return ErrConflict
		}
		delete(g.Changes, c.ID)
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

// ---------- sandbox for library changes ----------

type govSandboxLibrary struct {
	Changes            []map[string]any `json:"changes"`
	ObligationsChanged int              `json:"obligations_changed"`
	TemplatesChanged   int              `json:"templates_changed"`
	RulesChanged       int              `json:"scope_rules_changed"`
	StatusBefore       map[string]int   `json:"status_before"`
	StatusAfter        map[string]int   `json:"status_after"`
	Passed             bool             `json:"passed"`
}

func (s *Server) govSandboxChanges(changes []GovChange) govSandboxLibrary {
	res := govSandboxLibrary{Passed: true, StatusBefore: map[string]int{}, StatusAfter: map[string]int{}}
	v, err := s.govRRViewNow()
	if err != nil {
		res.Passed = false
		return res
	}
	for _, st := range v.status {
		res.StatusBefore[st]++
	}
	after := map[string]string{}
	for k, st := range v.status {
		after[k] = st
	}
	for _, c := range changes {
		issues, _ := s.govValidateChange(c.Kind, c.Payload)
		if govRejected(issues) != nil {
			res.Passed = false
		}
		if issues == nil {
			issues = []govIssue{}
		}
		res.Changes = append(res.Changes, map[string]any{"id": c.ID, "kind": c.Kind, "label": govChangeLabel(c), "issues": issues})
		switch c.Kind {
		case "obligation_edit", "variant":
			res.ObligationsChanged++
			var p govObligationEdit
			if json.Unmarshal(c.Payload, &p) == nil && p.TemplateFormatID != "" {
				res.TemplatesChanged++
				after[p.Key] = rrlib.StatusMapped
			}
		case "template_retire":
			res.TemplatesChanged++
		case "scope_rule":
			res.RulesChanged++
		case "match_config":
			var p rrlib.MatchConfig
			if json.Unmarshal(c.Payload, &p) == nil && p.Validate() == nil {
				for _, o := range v.obligations {
					if after[o.Key] == rrlib.StatusMapped {
						continue
					}
					after[o.Key] = rrlib.StatusOf(v.best[o.Key], p)
				}
				res.TemplatesChanged = 0
				for k := range after {
					if after[k] != v.status[k] {
						res.TemplatesChanged++
					}
				}
			}
		}
	}
	for _, st := range after {
		res.StatusAfter[st]++
	}
	return res
}

// govReleaseImpact counts what a release changes (ADM-REL-01 impact preview).
func govReleaseImpact(items []GovReleaseItem, g *govState) map[string]int {
	out := map[string]int{"layouts": 0, "rules": 0, "configurations": 0, "obligations": 0, "templates": 0, "scope_rules": 0}
	for _, it := range items {
		switch it.Kind {
		case "layout":
			out["layouts"]++
			out["templates"]++
		case "rule":
			out["rules"]++
		case "config":
			out["configurations"]++
		case "change":
			c := g.Changes[it.ID]
			if it.Change != nil {
				c = *it.Change
			}
			switch c.Kind {
			case "obligation_edit", "variant":
				out["obligations"]++
				var p govObligationEdit
				if json.Unmarshal(c.Payload, &p) == nil && p.TemplateFormatID != "" {
					out["templates"]++
				}
			case "template_retire", "match_config", "return_map":
				out["templates"]++
			case "scope_rule":
				out["scope_rules"]++
			}
		}
	}
	return out
}

// ---------- scope rules (ADM-SCOPE-01) ----------

func (s *Server) handleGovScopeRules(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": v.scope, "criteria": govScopeCriteria})
	return nil
}

var govEstAliases = map[string][]string{
	"factory": {"factory"}, "shop": {"shop", "commercial"}, "commercial": {"shop", "commercial"},
	"contractor_site": {"contractor", "contract labour"}, "bocw_site": {"construction", "building"},
}

// handleGovScopeTest shows which obligations a sample establishment would
// bring in under the effective scope rules (a test, nothing is stored).
func (s *Server) handleGovScopeTest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req struct {
		State              string   `json:"state"`
		EstablishmentTypes []string `json:"establishment_types"`
		Headcount          int      `json:"headcount"`
		Scenarios          []string `json:"scenarios"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	words := []string{}
	for _, t := range req.EstablishmentTypes {
		words = append(words, govEstAliases[t]...)
	}
	byAct := map[string]int{}
	var sample []map[string]string
	total := 0
	for _, o := range v.obligations {
		if v.retired[o.Key] != "" {
			continue
		}
		if o.State != req.State && o.State != "Common" && o.State != "Central" {
			continue
		}
		est := strings.ToLower(o.EstType)
		match := strings.HasPrefix(est, "any")
		for _, w := range words {
			if strings.Contains(est, w) {
				match = true
			}
		}
		sc := strings.ToLower(o.Scenario)
		if sc != "" && sc != "all" {
			ok := false
			for _, x := range req.Scenarios {
				if strings.Contains(sc, strings.ToLower(x)) {
					ok = true
				}
			}
			if !ok {
				match = false
			}
		}
		if th, err := strconv.Atoi(strings.TrimSpace(o.Fields["headcount_threshold"])); err == nil && req.Headcount > 0 && req.Headcount < th {
			match = false
		}
		if !match {
			continue
		}
		total++
		byAct[o.Act]++
		if len(sample) < 25 {
			sample = append(sample, map[string]string{"key": o.Key, "name": o.Name, "form_id": o.FormID, "why": fmt.Sprintf("state %s; establishment %s; scenario %s; threshold %s", o.State, o.EstType, o.Scenario, govOrDashNone(o.Fields["headcount_threshold"]))})
		}
	}
	if sample == nil {
		sample = []map[string]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "by_act": byAct, "sample": sample,
		"note": "A test against the owner's obligation rows (state, establishment type, scenario, headcount threshold). Nothing is stored."})
	return nil
}

func govOrDashNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// ---------- matching (ADM-TPL-02) ----------

func (s *Server) handleGovMatchPreview(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var cfg rrlib.MatchConfig
	if e := decodeJSON(r, &cfg); e != nil {
		return e
	}
	if err := cfg.Validate(); err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_config", "%v", err)
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	before, after := map[string]int{}, map[string]int{}
	changed := 0
	for _, o := range v.obligations {
		b := v.status[o.Key]
		x := b
		if b != rrlib.StatusMapped {
			x = rrlib.StatusOf(v.best[o.Key], cfg)
		}
		before[b]++
		after[x]++
		if x != b {
			changed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"before": before, "after": after, "changed": changed, "active": v.match})
	return nil
}

// ---------- template assets (ADM-TPL-01) ----------

func (s *Server) govAssets() []rrlib.Asset {
	lib, _ := rrlib.Load()
	out := append([]rrlib.Asset(nil), lib.Assets...)
	var extra []rrlib.Asset
	s.repo.GovRead(func(g *govState) {
		for _, x := range g.Assets {
			extra = append(extra, x)
		}
	})
	sort.Slice(extra, func(i, j int) bool { return extra[i].Path < extra[j].Path })
	return append(extra, out...)
}

func (s *Server) govAssetMatches(o rrlib.Obligation, n int) []rrlib.Asset {
	forms := rrlib.FormIDs(o.FormID)
	var out []rrlib.Asset
	for _, x := range s.govAssets() {
		if !strings.EqualFold(strings.ReplaceAll(x.State, "_", " "), o.State) {
			continue
		}
		for _, f := range rrlib.FormIDs(x.FormID) {
			if contains(forms, f) {
				out = append(out, x)
				break
			}
		}
		if len(out) >= n {
			break
		}
	}
	if out == nil {
		out = []rrlib.Asset{}
	}
	return out
}

func (s *Server) handleGovListAssets(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	q := r.URL.Query()
	folder, ftype, origin := q.Get("folder"), q.Get("type"), q.Get("origin")
	words := strings.Fields(strings.ToLower(q.Get("q")))
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	var rows []rrlib.Asset
	for _, x := range s.govAssets() {
		if folder != "" && !strings.HasPrefix(x.Path, folder) || ftype != "" && x.FileType != ftype || origin != "" && x.Origin != origin {
			continue
		}
		hay := strings.ToLower(x.Path + " " + x.FormID + " " + x.Act)
		ok := true
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
			}
		}
		if ok {
			rows = append(rows, x)
		}
	}
	total := len(rows)
	from := min((page-1)*50, total)
	out := rows[from:min(from+50, total)]
	if out == nil {
		out = []rrlib.Asset{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": total, "page": page, "per_page": 50, "tree": rrlib.AssetFolders(s.govAssets())})
	return nil
}

const govMaxZipBytes = 60 << 20

var govFormRe = regexp.MustCompile(`(?i)(?:form[_ -]?([0-9]+[a-z]?|[ivxlc]+|[a-z]{1,2})\b|eoc[_ -]([a-z])\b)`)

func (s *Server) govAssetDir() string { return filepath.Join(s.cfg.DataDir, "gov-assets") }

// handleGovIngestZip indexes an owner template ZIP: Common/Central/State
// folders, xlsx/docx/xls files only, no path tricks; files are kept under
// DATA_DIR/gov-assets by content hash for previews and the mapping studio.
func (s *Server) handleGovIngestZip(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	if err := r.ParseMultipartForm(govMaxZipBytes); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most %d MB", govMaxZipBytes>>20)
	}
	f, fh, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing file")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, govMaxZipBytes+1))
	if err != nil || len(data) > govMaxZipBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "the ZIP is larger than %d MB", govMaxZipBytes>>20)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_file", "%s is not a ZIP file", truncate(fh.Filename, 80))
	}
	if len(zr.File) > 5000 {
		return errf(http.StatusUnprocessableEntity, "too_many_files", "the ZIP has more than 5000 entries")
	}
	if err := os.MkdirAll(s.govAssetDir(), 0o700); err != nil {
		return storageErr(err)
	}
	var assets []rrlib.Asset
	var skipped []string
	var total int64
	for _, zf := range zr.File {
		name := strings.ReplaceAll(zf.Name, "\\", "/")
		if zf.FileInfo().IsDir() || strings.HasPrefix(path.Base(name), ".") || strings.Contains(name, "__MACOSX") {
			continue
		}
		clean := path.Clean(name)
		ext := strings.ToLower(path.Ext(clean))
		if strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") || clean == ".." || (ext != ".xlsx" && ext != ".docx" && ext != ".xls") {
			skipped = append(skipped, truncate(name, 120))
			continue
		}
		if zf.UncompressedSize64 > 5<<20 {
			skipped = append(skipped, truncate(name, 120)+" (larger than 5 MB)")
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			skipped = append(skipped, truncate(name, 120))
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, 5<<20+1))
		rc.Close()
		if err != nil || len(b) > 5<<20 {
			skipped = append(skipped, truncate(name, 120))
			continue
		}
		total += int64(len(b))
		if total > 300<<20 {
			return errf(http.StatusUnprocessableEntity, "too_large", "the ZIP expands to more than 300 MB")
		}
		sha := sha256Hex(b)
		if err := writeFileAtomic(filepath.Join(s.govAssetDir(), sha+ext), b); err != nil {
			return storageErr(err)
		}
		parts := strings.Split(clean, "/")
		if len(parts) > 1 && len(zr.File) > 0 && !strings.ContainsAny(parts[0], " ") && len(parts) > 3 {
			parts = parts[1:] // a single wrapping folder
		}
		st, act := "", ""
		if len(parts) > 1 {
			st = strings.ReplaceAll(parts[0], "_", " ")
		}
		if len(parts) > 2 {
			act = parts[1]
		}
		form := ""
		if m := govFormRe.FindStringSubmatch(strings.ReplaceAll(path.Base(clean), "_", " ")); m != nil {
			form = strings.TrimSpace("Form " + strings.ToUpper(m[1]+m[2]))
		}
		assets = append(assets, rrlib.Asset{ID: "zip-" + sha[:16], Path: clean, FileName: path.Base(clean), State: st, Act: act, FormID: form,
			FileType: strings.TrimPrefix(ext, "."), Origin: "zip", Status: "active"})
	}
	if err := s.repo.GovMutate(func(g *govState) error {
		for _, x := range assets {
			g.Assets[x.ID] = x
		}
		return nil
	}); err != nil {
		return repoErr(err)
	}
	if skipped == nil {
		skipped = []string{}
	}
	if assets == nil {
		assets = []rrlib.Asset{}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"file_name": fh.Filename, "sha256": sha256Hex(data), "ingested": len(assets), "skipped": skipped, "assets": assets})
	return nil
}

func (s *Server) govAssetBytes(id string) (rrlib.Asset, []byte, *apiError) {
	var x rrlib.Asset
	var ok bool
	s.repo.GovRead(func(g *govState) { x, ok = g.Assets[id] })
	if !ok {
		for _, y := range s.govAssets() {
			if y.ID == id {
				return y, nil, nil
			}
		}
		return x, nil, errNotFoundAPI
	}
	sha := strings.TrimPrefix(x.ID, "zip-")
	matches, _ := filepath.Glob(filepath.Join(s.govAssetDir(), sha+"*."+x.FileType))
	if len(matches) == 0 {
		return x, nil, nil
	}
	b, err := os.ReadFile(matches[0])
	if err != nil {
		return x, nil, nil
	}
	return x, b, nil
}

func (s *Server) handleGovAssetPreview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	x, b, e := s.govAssetBytes(p["id"])
	if e != nil {
		return e
	}
	resp := map[string]any{"asset": x, "available": false, "rows": [][]string{}}
	switch {
	case b == nil:
		resp["reason"] = "This file is listed in the owner's template inventory but has not been uploaded; ingest the template ZIP to preview it."
	case x.FileType != "xlsx":
		resp["reason"] = "Preview not available for ." + x.FileType + " files."
	default:
		book, err := readXLSX(b)
		if err != nil || len(book.Order) == 0 {
			resp["reason"] = "The workbook could not be read."
			break
		}
		rows := book.Sheets[book.Order[0]]
		var snap [][]string
		for i := 0; i < len(rows) && i < 16; i++ {
			var line []string
			for j := 0; j < len(rows[i]) && j < 20; j++ {
				line = append(line, rows[i][j].V)
			}
			snap = append(snap, line)
		}
		resp["available"], resp["rows"], resp["sheet"] = true, snap, book.Order[0]
	}
	writeJSON(w, http.StatusOK, resp)
	return nil
}

// handleGovAssetLayout opens an ingested template in the mapping studio:
// a builder draft whose columns come from the template's headings.
func (s *Server) handleGovAssetLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	x, b, e := s.govAssetBytes(p["id"])
	if e != nil {
		return e
	}
	if b == nil || x.FileType != "xlsx" {
		return errf(http.StatusUnprocessableEntity, "not_available", "only an ingested .xlsx template can be opened in the mapping studio")
	}
	var req map[string]string
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	form := map[string]string{"sheet": req["sheet"], "heading_row": req["heading_row"], "group_row": req["group_row"], "title": req["title"], "scope": req["scope"], "target_org_id": req["target_org_id"]}
	if form["sheet"] == "" {
		book, err := readXLSX(b)
		if err != nil || len(book.Order) == 0 {
			return errf(http.StatusUnprocessableEntity, "invalid_file", "the workbook could not be read")
		}
		form["sheet"] = book.Order[0]
	}
	return s.govImportXLSX(w, a, b, x.FileName, form)
}

// ---------- resolver queue (OPS-TPL-01) and tenant resolver (CL-RUN-04) ----------

var govQueueStatuses = []string{rrlib.StatusNotFound, rrlib.StatusLow, rrlib.StatusReview}

func (s *Server) handleGovResolverQueue(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	q := r.URL.Query()
	status, state := q.Get("status"), q.Get("state")
	var choices []GovOrgTemplate
	s.repo.GovRead(func(g *govState) {
		for _, c := range g.OrgTemplates {
			choices = append(choices, c)
		}
	})
	orgs, _ := s.repo.GovOrgs()
	orgName := map[string]string{}
	for _, o := range orgs {
		orgName[o.ID] = o.Name
	}
	byKey := map[string][]map[string]any{}
	for _, c := range choices {
		byKey[c.Key] = append(byKey[c.Key], map[string]any{"org_id": c.OrgID, "company": orgName[c.OrgID], "format_id": c.FormatID, "approved": c.Approved, "by_name": c.ByName, "at": c.At})
	}
	pending := s.govPendingByTarget()
	var rows []map[string]any
	counts := map[string]int{}
	for _, o := range v.obligations {
		st := v.status[o.Key]
		if !contains(govQueueStatuses, st) || v.retired[o.Key] != "" {
			continue
		}
		counts[st]++
		if status != "" && st != status || state != "" && o.State != state {
			continue
		}
		if len(rows) >= 200 {
			continue
		}
		row := v.row(o, pending[o.Key])
		rows = append(rows, map[string]any{"obligation": row, "top": v.best[o.Key], "company_choices": byKey[o.Key]})
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "counts": counts, "shown_max": 200})
	return nil
}

// tenant side: obligations for the org's location states that have no
// confident template, with the top matches and the org's own choice.
func (s *Server) handleRRTemplateResolver(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	states := map[string]bool{"Common": true, "Central": true}
	for _, l := range locs {
		if a.inScope(l.ID) {
			states[l.State] = true
			if l.State == "New Delhi" {
				states["Delhi"] = true
			}
		}
	}
	mine := map[string]GovOrgTemplate{}
	s.repo.GovRead(func(g *govState) {
		for _, c := range g.OrgTemplates {
			if c.OrgID == a.Org.ID {
				mine[c.Key] = c
			}
		}
	})
	filter := r.URL.Query().Get("status")
	var rows []map[string]any
	counts := map[string]int{}
	for _, o := range v.obligations {
		st := v.status[o.Key]
		if !states[o.State] || v.retired[o.Key] != "" || o.Kind != "register" {
			continue
		}
		choice, has := mine[o.Key]
		if !contains(govQueueStatuses, st) && !has {
			continue
		}
		eff := st
		if has && choice.Approved {
			eff = "RESOLVED"
		}
		counts[eff]++
		if filter != "" && eff != filter || len(rows) >= 300 {
			continue
		}
		top := v.best[o.Key]
		if top == nil {
			top = []rrlib.Candidate{}
		}
		row := map[string]any{"register_key": o.Key, "register_name": o.Name, "form_id": o.FormID, "state_scope": o.State, "act": o.Act,
			"template_status": st, "match_score": 0.0, "suggestions": top}
		if len(top) > 0 {
			row["match_score"] = top[0].Score
		}
		if has {
			row["choice"] = choice
		}
		rows = append(rows, row)
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "counts": counts, "states": govSortedKeys(states),
		"rule": "A register included in a run whose template stays NOT_FOUND blocks preview and generation for that register."})
	return nil
}

func (s *Server) handleRRConfirmTemplate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Key      string `json:"register_key"`
		FormatID string `json:"format_id"`
		Approved bool   `json:"approved"`
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	v, err := s.govRRViewNow()
	if err != nil {
		return errf(http.StatusInternalServerError, "library", "%v", err)
	}
	if _, ok := v.byKey[req.Key]; !ok {
		return errf(http.StatusUnprocessableEntity, "unknown_obligation", "unknown register")
	}
	if _, ok := s.libFor(a.Org.ID).Get(req.FormatID); !ok {
		return errf(http.StatusUnprocessableEntity, "unknown_format", "choose a format from the library")
	}
	c := GovOrgTemplate{OrgID: a.Org.ID, Key: req.Key, FormatID: req.FormatID, Approved: req.Approved, By: a.User.ID, ByName: govActorName(a), At: s.now(),
		Note: truncate(strings.TrimSpace(req.Note), 500)}
	if err := s.repo.GovMutate(func(g *govState) error { g.OrgTemplates[a.Org.ID+"|"+req.Key] = c; return nil }); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}

// GovTemplateStatus reports a register's template status for one org:
// RESOLVED (the org confirmed a template), MAPPED/HIGH (linked) or
// NOT_FOUND/LOW/REVIEW (blocks preview and generation when included).
func (s *Server) GovTemplateStatus(orgID, key string) (status, formatID string) {
	v, err := s.govRRViewNow()
	if err != nil {
		return rrlib.StatusNotFound, ""
	}
	var c GovOrgTemplate
	var ok bool
	s.repo.GovRead(func(g *govState) { c, ok = g.OrgTemplates[orgID+"|"+key] })
	if ok && c.Approved {
		return "RESOLVED", c.FormatID
	}
	st := v.status[key]
	if id := v.assigned[key]; id != "" {
		return st, id
	}
	if st == rrlib.StatusHigh && len(v.best[key]) > 0 {
		return st, v.best[key][0].FormatID
	}
	return st, ""
}

func (s *Server) handleRRTemplateStatus(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	keys := r.URL.Query()["key"]
	if len(keys) > 200 {
		return errf(http.StatusBadRequest, "too_many", "at most 200 keys")
	}
	out := map[string]map[string]string{}
	for _, k := range keys {
		st, id := s.GovTemplateStatus(a.Org.ID, k)
		out[k] = map[string]string{"status": st, "format_id": id, "blocks_generation": strconv.FormatBool(st == rrlib.StatusNotFound)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// ---------- retirement (ADM-TPL-05) ----------

// govRetiredLib hides nothing but stamps ValidTo on retired formats, so the
// engine stops applying them from the retirement date (effective-dated).
type govRetiredLib struct {
	base    workforce.Library
	retired map[string]string // format id → last day in force
}

func (l govRetiredLib) stamp(e workforce.FormatEntry) workforce.FormatEntry {
	if d, ok := l.retired[e.ID]; ok && (e.ValidTo == "" || e.ValidTo > d) {
		e.ValidTo = d
		e.Notes = append(append([]string(nil), e.Notes...), "Retired from "+govShiftDay(d, 1)+" (governed release).")
	}
	return e
}

func (l govRetiredLib) All() []workforce.FormatEntry {
	all := l.base.All()
	for i := range all {
		all[i] = l.stamp(all[i])
	}
	return all
}

func (l govRetiredLib) Get(id string) (workforce.FormatEntry, bool) {
	e, ok := l.base.Get(id)
	if ok {
		e = l.stamp(e)
	}
	return e, ok
}

func govShiftDay(d string, n int) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// govRetirements returns format id → last day in force from published
// template_retire changes.
func govRetirements(g *govState) map[string]string {
	out := map[string]string{}
	for _, c := range govPublishedChanges(g, "template_retire") {
		var p govTemplateRetire
		if json.Unmarshal(c.Payload, &p) == nil {
			out[p.FormatID] = govShiftDay(p.RetireFrom, -1)
		}
	}
	return out
}
