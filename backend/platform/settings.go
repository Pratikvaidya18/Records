// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Settings and decisions (workstream K): resolution, change control and the
// API. Resolution order for a key: the organisation's value, then the value
// for this environment (RECORDS_ENV), then the platform value, then the
// built-in default; the API always says which one applied. Every change
// records actor, reason, optional decision note and the old and new value;
// a sensitive key's change waits for a second person with settings.approve
// (maker ≠ checker, bound to the value it was requested against, refused
// as stale if the value moved meanwhile). Rollback is a new change. The
// router's audit middleware records every call; each applied change also
// gets an explicit audit entry with the diff.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

func (s *Server) registerSettingsRoutes(rt *router) {
	rt.addCap("GET", "/settings", "settings.read", s.handleSettingsList)
	rt.addCap("GET", "/settings/environment", "workspace.read", s.handleSettingsEnvironment)
	rt.addCap("GET", "/settings/export", "settings.read", s.handleSettingsExport)
	rt.addCap("POST", "/settings/import", settingsEditCap, s.handleSettingsImport)
	rt.addCap("GET", "/settings/changes", "settings.read", s.handleSettingsChanges)
	rt.addCap("GET", "/settings/orgs", settingsEditCap, s.handleSettingsOrgs)
	rt.addCap("POST", "/settings/changes/{id}/decision", "settings.approve", s.handleSettingsDecision)
	rt.addCap("POST", "/settings/changes/{id}/withdraw", "settings.propose", s.handleSettingsWithdraw)
	rt.addCap("POST", "/settings/changes/{id}/rollback", "settings.propose", s.handleSettingsRollback)
	rt.addCap("GET", "/settings/{key}/history", "settings.read", s.handleSettingsHistory)
	rt.addCap("POST", "/settings/{key}/preview", "settings.read", s.handleSettingsPreview)
	rt.addCap("PUT", "/settings/{key}", "settings.propose", s.handleSettingsPut)
	s.registerProviderRoutes(rt) // external providers (providers.go)
	s.registerMFARoutes(rt)      // two-factor sign-in (mfa.go)
}

// ---------- resolution ----------

type settingResolved struct {
	Value   json.RawMessage
	Source  string // org | environment | platform | default
	ScopeID string
	Version SettingVersion
}

func (s *Server) settingsDay() string { return s.now().Format("2006-01-02") }

// settingResolveIn resolves key for orgID ("" = no org layer) as environment env would.
func (s *Server) settingResolveIn(d *settingDef, orgID, env string) settingResolved {
	day := s.settingsDay()
	var out settingResolved
	s.settingsStore().read(func(doc *settingsDoc) {
		try := func(scope, id string) bool {
			if v, ok := slotValue(doc.Slots[settingSlotID(scope, id, d.Key)], day); ok {
				out = settingResolved{Value: v.Value, Source: scope, ScopeID: id, Version: v}
				return true
			}
			return false
		}
		switch {
		case orgID != "" && d.hasScope(settingScopeOrg) && try(settingScopeOrg, orgID):
		case env != "" && d.hasScope(settingScopeEnv) && try(settingScopeEnv, env):
		case d.hasScope(settingScopePlatform) && try(settingScopePlatform, ""):
		}
	})
	if out.Source == "" {
		out = settingResolved{Value: d.defaultJSON(), Source: "default"}
	}
	return out
}

func (s *Server) settingResolve(d *settingDef, orgID string) settingResolved {
	return s.settingResolveIn(d, orgID, settingsEnv())
}

// settingDecode decodes the effective value of key into v; on any problem
// (unknown key, unreadable stored value) it decodes the default.
func (s *Server) settingDecode(orgID, key string, v any) {
	d := settingByKey[key]
	if d == nil {
		return
	}
	if err := json.Unmarshal(s.settingResolve(d, orgID).Value, v); err != nil {
		_ = json.Unmarshal(d.defaultJSON(), v)
	}
}

// settingIfSet decodes key into v only when a stored value (not the
// built-in default) applies, so a deployment variable can stay the fallback.
func (s *Server) settingIfSet(orgID, key string, v any) bool {
	d := settingByKey[key]
	if d == nil {
		return false
	}
	r := s.settingResolve(d, orgID)
	return r.Source != "default" && json.Unmarshal(r.Value, v) == nil
}

// settingInt is the effective whole-number value of key for orgID.
func (s *Server) settingInt(orgID, key string) int {
	var n int
	s.settingDecode(orgID, key, &n)
	return n
}

// kTaskPolicy is the task SLA policy in force for an organisation.
type kTaskPolicy struct {
	Days          map[string]int `json:"days_by_severity"`
	DueSoonDays   int            `json:"due_soon_days"`
	EscalateAfter int            `json:"escalate_after_days_overdue"`
}

func (s *Server) kTaskSLA(orgID string) kTaskPolicy {
	p := kTaskPolicy{}
	s.settingDecode(orgID, "tasks.sla_days", &p.Days)
	p.DueSoonDays = s.settingInt(orgID, "tasks.due_soon_days")
	p.EscalateAfter = s.settingInt(orgID, "tasks.escalate_after_days")
	return p
}

// kRuleOverrides is the effective validation rule packaging (D-020).
func (s *Server) kRuleOverrides(orgID string) map[string]compliance.RuleOverride {
	ov := map[string]compliance.RuleOverride{}
	s.settingDecode(orgID, "validation.rule_overrides", &ov)
	return ov
}

// withRuleSettings applies the effective rule overrides to an engine view.
func (s *Server) withRuleSettings(orgID string, c workforce.Compliance) workforce.Compliance {
	ov := s.kRuleOverrides(orgID)
	if len(ov) == 0 {
		return c
	}
	switch e := c.(type) {
	case *compliance.Engine:
		return e.WithRuleOverrides(ov)
	case interface{ Engine() *compliance.Engine }:
		return e.Engine().WithRuleOverrides(ov)
	}
	return c
}

// kAlertDefaults applies the platform reminder defaults to a built-in
// reminder configuration (organisations that saved their own keep theirs).
func (s *Server) kAlertDefaults(set *ReminderSettings) {
	var lead []int
	s.settingDecode("", "reminders.default_lead_days", &lead)
	if len(lead) > 0 {
		set.LeadDays = lead
	}
	var qs, qe string
	s.settingDecode("", "reminders.default_quiet_start", &qs)
	s.settingDecode("", "reminders.default_quiet_end", &qe)
	if qs != "" && qe != "" {
		set.QuietStart, set.QuietEnd = qs, qe
	}
}

// kUploadMax is the organisation's effective upload size limit in bytes: a
// value Karma set for that organisation, else the environment's, the
// platform's or the default (decision D-028).
func (s *Server) kUploadMax(orgID string) int64 { return int64(s.settingInt(orgID, "uploads.max_bytes")) }

func (s *Server) settingsEngine() *compliance.Engine {
	switch e := s.comp.(type) {
	case *compliance.Engine:
		return e
	case interface{ Engine() *compliance.Engine }:
		return e.Engine()
	}
	return nil
}

// ---------- views ----------

func settingIsPlatform(a *authCtx) bool { return a != nil && a.Org.Kind == "platform" }

func settingValueAny(v json.RawMessage) any {
	if settingInherit(v) {
		return nil
	}
	return v
}

func (s *Server) settingVersionView(v SettingVersion) map[string]any {
	return map[string]any{"value": settingValueAny(v.Value), "effective_from": v.EffectiveFrom, "set_by": v.By, "set_at": v.At, "change_id": v.ChangeID}
}

// settingCanEdit reports which scopes the caller may change for d.
func settingCanEdit(d *settingDef, a *authCtx) map[string]bool {
	out := map[string]bool{}
	if d.Kind != settingKindEditable {
		return out
	}
	plat := settingIsPlatform(a) && a.can(d.Cap)
	for _, sc := range d.Scopes {
		switch sc {
		case settingScopeOrg:
			out[sc] = plat || (!settingIsPlatform(a) && d.OrgCap != "" && a.can(d.OrgCap) && a.can("settings.propose"))
		default:
			out[sc] = plat
		}
	}
	return out
}

func settingDecisionView(id string) any {
	if id == "" {
		return nil
	}
	return map[string]string{"id": id, "title": settingDecisions[id]}
}

func (s *Server) settingItem(d *settingDef, a *authCtx, orgID string, pending []SettingChange) map[string]any {
	it := map[string]any{"key": d.Key, "area": d.Area, "label": d.Label, "description": d.Description, "kind": d.Kind, "class": d.Class,
		"sensitive": d.Sensitive, "decision": settingDecisionView(d.Decision), "scopes": d.Scopes, "read_by": d.ReadBy,
		"link": d.Link, "link_label": d.LinkLabel, "schema_endpoint": d.SchemaURL, "can_edit": settingCanEdit(d, a)}
	switch d.Kind {
	case settingKindEditable:
		it["schema"] = settingSchema(*d)
		it["default"] = d.defaultJSON()
		r := s.settingResolve(d, orgID)
		it["effective"] = map[string]any{"value": r.Value, "source": r.Source, "scope_id": r.ScopeID, "set_by": r.Version.By, "set_at": r.Version.At,
			"change_id": r.Version.ChangeID, "effective_from": r.Version.EffectiveFrom}
		day := s.settingsDay()
		layers := map[string]any{}
		scheduled := []map[string]any{}
		s.settingsStore().read(func(doc *settingsDoc) {
			layer := func(scope, id string) any {
				vs := doc.Slots[settingSlotID(scope, id, d.Key)]
				for _, v := range slotScheduled(vs, day) {
					sv := s.settingVersionView(v)
					sv["scope"], sv["scope_id"] = scope, id
					scheduled = append(scheduled, sv)
				}
				if v, ok := slotValue(vs, day); ok {
					return s.settingVersionView(v)
				}
				return nil
			}
			if d.hasScope(settingScopePlatform) && settingIsPlatform(a) {
				layers["platform"] = layer(settingScopePlatform, "")
			}
			if d.hasScope(settingScopeEnv) && settingIsPlatform(a) {
				envs := map[string]any{}
				for _, e := range settingEnvs {
					envs[e] = layer(settingScopeEnv, e)
				}
				layers["environment"] = envs
			}
			if d.hasScope(settingScopeOrg) && orgID != "" {
				layers["org"] = layer(settingScopeOrg, orgID)
			}
		})
		it["layers"], it["scheduled"] = layers, scheduled
	case settingKindGoverned:
		it["governed"] = s.settingGovernedView(d)
	}
	pv := []map[string]any{}
	for _, c := range pending {
		if c.Key == d.Key {
			pv = append(pv, settingChangeView(c))
		}
	}
	it["pending"] = pv
	return it
}

// settingGovernedView lists the governed parameter versions behind d.
func (s *Server) settingGovernedView(d *settingDef) map[string]any {
	eng := s.settingsEngine()
	if eng == nil {
		return map[string]any{"available": false, "reason": "the compliance engine in this build has no parameter registry"}
	}
	day := s.settingsDay()
	rows := []map[string]any{}
	for _, p := range eng.Registry().Params {
		if p.Key != d.Param {
			continue
		}
		state := "in_force"
		switch {
		case p.EffectiveFrom > day:
			state = "upcoming"
		case p.EffectiveTo != "" && p.EffectiveTo < day:
			state = "ended"
		}
		rows = append(rows, map[string]any{"jurisdiction": p.Jurisdiction, "category": p.Category, "value": p.Value, "unit": p.Unit,
			"effective_from": p.EffectiveFrom, "effective_to": p.EffectiveTo, "state": state, "provenance": p.Provenance})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a["jurisdiction"] != b["jurisdiction"] {
			return a["jurisdiction"].(string) < b["jurisdiction"].(string)
		}
		if a["category"] != b["category"] {
			return a["category"].(string) < b["category"].(string)
		}
		return a["effective_from"].(string) < b["effective_from"].(string)
	})
	return map[string]any{"available": true, "parameter": d.Param, "versions": rows,
		"how_to_change": "Propose a new version with its legal source in GOV02, run the sandbox, and release it through GOV04 (author, checker and publisher are different people)."}
}

func settingChangeView(c SettingChange) map[string]any {
	return map[string]any{"id": c.ID, "key": c.Key, "scope": c.Scope, "scope_id": c.ScopeID, "action": c.Action, "old": settingValueAny(c.Old),
		"new": settingValueAny(c.New), "effective_from": c.EffectiveFrom, "reason": c.Reason, "decision_note": c.Note, "decision": settingDecisionView(c.Decision),
		"sensitive": c.Sensitive, "status": c.Status, "requested_by": c.RequestedEmail, "requested_at": c.RequestedAt, "decided_by": c.DecidedEmail,
		"decided_at": c.DecidedAt, "review_note": c.DecisionNote, "rollback_of": c.RollbackOf}
}

// settingTargetOrg is the org whose values the caller views.
func (s *Server) settingTargetOrg(a *authCtx, r *http.Request) (string, *apiError) {
	if !settingIsPlatform(a) {
		return a.Org.ID, nil
	}
	id := strings.TrimSpace(r.URL.Query().Get("org_id"))
	if id == "" {
		return "", nil
	}
	if _, err := s.repo.Org(id); err != nil {
		return "", errNotFoundAPI
	}
	return id, nil
}

// settingVisibleDefs are the keys the caller sees: everything for the
// platform team; for a tenant, the keys it may hold its own value for and
// the per-organisation settings versioned on other screens.
func settingVisibleDefs(a *authCtx) []*settingDef {
	out := []*settingDef{}
	for i := range settingDefs {
		d := &settingDefs[i]
		if settingIsPlatform(a) || (d.Kind == settingKindEditable && d.hasScope(settingScopeOrg)) || (d.Kind == settingKindExternal && d.Class == "org_preference") {
			out = append(out, d)
		}
	}
	return out
}

func (s *Server) settingVisibleChange(a *authCtx, c SettingChange) bool {
	return settingIsPlatform(a) || (c.Scope == settingScopeOrg && c.ScopeID == a.Org.ID)
}

func (s *Server) handleSettingsList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	orgID, e := s.settingTargetOrg(a, r)
	if e != nil {
		return e
	}
	var pending []SettingChange
	s.settingsStore().read(func(doc *settingsDoc) {
		for _, c := range doc.Changes {
			if c.Status == "pending" && s.settingVisibleChange(a, c) {
				pending = append(pending, c)
			}
		}
	})
	items := []map[string]any{}
	areas := []string{}
	seen := map[string]bool{}
	for _, d := range settingVisibleDefs(a) {
		items = append(items, s.settingItem(d, a, orgID, pending))
		if !seen[d.Area] {
			seen[d.Area] = true
			areas = append(areas, d.Area)
		}
	}
	pv := []map[string]any{}
	for _, c := range pending {
		pv = append(pv, settingChangeView(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"environment": settingsEnv(), "environments": settingEnvs, "org_id": orgID, "platform": settingIsPlatform(a),
		"can_approve": a.can("settings.approve"), "areas": areas, "items": items, "pending": pv,
		"resolution_order": []string{"org", "environment", "platform", "default"}})
	return nil
}

func (s *Server) handleSettingsHistory(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d := settingByKey[p["key"]]
	if d == nil {
		return errNotFoundAPI
	}
	out := []map[string]any{}
	s.settingsStore().read(func(doc *settingsDoc) {
		for i := len(doc.Changes) - 1; i >= 0; i-- {
			c := doc.Changes[i]
			if c.Key == d.Key && s.settingVisibleChange(a, c) {
				out = append(out, settingChangeView(c))
			}
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"key": d.Key, "items": out})
	return nil
}

func (s *Server) handleSettingsChanges(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	status := r.URL.Query().Get("status")
	out := []map[string]any{}
	s.settingsStore().read(func(doc *settingsDoc) {
		for i := len(doc.Changes) - 1; i >= 0 && len(out) < 500; i-- {
			c := doc.Changes[i]
			if (status == "" || c.Status == status) && s.settingVisibleChange(a, c) {
				out = append(out, settingChangeView(c))
			}
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// ---------- changes ----------

type settingPutReq struct {
	Scope         string          `json:"scope"`
	ScopeID       string          `json:"scope_id"`
	Value         json.RawMessage `json:"value"`
	Reset         bool            `json:"reset"`
	Reason        string          `json:"reason"`
	Note          string          `json:"decision_note"`
	EffectiveFrom string          `json:"effective_from"`
}

var (
	errSettingPending = errors.New("pending change exists")
	errSettingNoop    = errors.New("no change")
	errSettingStale   = errors.New("stale")
)

func settingErr(status int, code, msg string) *apiError {
	return &apiError{Status: status, Code: code, Msg: msg}
}

// settingAuthorise checks that the caller may change d at scope/scopeID and
// returns the normalised scope id.
func (s *Server) settingAuthorise(d *settingDef, a *authCtx, scope, scopeID string) (string, *apiError) {
	if d.Kind != settingKindEditable {
		return "", &apiError{Status: http.StatusConflict, Code: "not_editable_here", Msg: "this entry is changed in " + d.LinkLabel,
			Extra: map[string]any{"link": d.Link}}
	}
	if !d.hasScope(scope) {
		return "", settingErr(http.StatusUnprocessableEntity, "scope_not_allowed", fmt.Sprintf("%s can be set at: %s", d.Key, strings.Join(d.Scopes, ", ")))
	}
	plat := settingIsPlatform(a) && a.can(d.Cap)
	switch scope {
	case settingScopePlatform:
		if !plat {
			return "", errForbidden(d.Cap)
		}
		return "", nil
	case settingScopeEnv:
		if !plat {
			return "", errForbidden(d.Cap)
		}
		if !contains(settingEnvs, scopeID) {
			return "", settingErr(http.StatusUnprocessableEntity, "invalid_environment", "environment must be uat or prod")
		}
		return scopeID, nil
	default:
		if plat {
			if scopeID == "" {
				return "", settingErr(http.StatusUnprocessableEntity, "org_required", "name the organisation (scope_id)")
			}
			if _, err := s.repo.Org(scopeID); err != nil {
				return "", errNotFoundAPI
			}
			return scopeID, nil
		}
		if settingIsPlatform(a) || d.OrgCap == "" || !a.can(d.OrgCap) {
			c := d.OrgCap
			if c == "" {
				c = d.Cap
			}
			return "", errForbidden(c)
		}
		if scopeID != "" && scopeID != a.Org.ID {
			return "", errNotFoundAPI // another tenant's values are not visible
		}
		return a.Org.ID, nil
	}
}

// settingNewChange builds a change of d at slot; the caller has authorised it.
func (s *Server) settingNewChange(d *settingDef, a *authCtx, scope, scopeID, action string, val json.RawMessage, reason, note, from string) SettingChange {
	return SettingChange{ID: newID("stc_"), Key: d.Key, Scope: scope, ScopeID: scopeID, Action: action, New: val, EffectiveFrom: from,
		Reason: reason, Note: note, Decision: d.Decision, Sensitive: d.Sensitive, Status: "applied", RequestedBy: a.User.ID,
		RequestedEmail: a.User.Email, RequestedOrg: a.Org.ID, RequestedAt: s.now()}
}

// settingSubmit records c against the current slot value: applied at once,
// or pending when the key is sensitive. Must run inside mutate.
func (s *Server) settingSubmit(doc *settingsDoc, c *SettingChange) error {
	slot := settingSlotID(c.Scope, c.ScopeID, c.Key)
	cur, ok := slotValue(doc.Slots[slot], s.settingsDay())
	if ok {
		c.Old = cur.Value
	} else {
		c.Old = nil
	}
	c.BaseHash = settingHash(c.Old)
	if c.EffectiveFrom == "" && settingHash(c.New) == c.BaseHash {
		return errSettingNoop
	}
	if c.Sensitive {
		for _, x := range doc.Changes {
			if x.Status == "pending" && x.Key == c.Key && x.Scope == c.Scope && x.ScopeID == c.ScopeID {
				return errSettingPending
			}
		}
		c.Status = "pending"
	} else {
		s.settingApply(doc, c, c.RequestedEmail)
	}
	doc.Changes = append(doc.Changes, *c)
	return nil
}

func (s *Server) settingApply(doc *settingsDoc, c *SettingChange, by string) {
	slot := settingSlotID(c.Scope, c.ScopeID, c.Key)
	v := c.New
	if settingInherit(v) {
		v = json.RawMessage("null")
	}
	doc.Slots[slot] = append(doc.Slots[slot], SettingVersion{ChangeID: c.ID, Value: v, EffectiveFrom: c.EffectiveFrom, At: s.now(), By: by})
	c.Status = "applied"
}

func (s *Server) settingAudit(a *authCtx, c SettingChange, action string) {
	detail := fmt.Sprintf("%s %s@%s:%s %s → %s (change %s)", action, c.Key, c.Scope, c.ScopeID, truncate(string(nullIfEmpty(c.Old)), 80), truncate(string(nullIfEmpty(c.New)), 80), c.ID)
	e := AuditEntry{Time: s.now(), RequestID: newID("req_"), OrgID: a.Org.ID, ActorID: a.User.ID, ActorEmail: a.User.Email, ActorRole: a.Role.ID,
		ActorOrgID: a.User.OrgID, Method: "SYSTEM", Route: "(settings)", Action: "settings." + action, SubjectID: c.Key, Detail: truncate(detail, 300), Status: http.StatusOK}
	s.writeAudit(e)
	if c.Scope == settingScopeOrg && c.ScopeID != a.Org.ID {
		e.OrgID = c.ScopeID // the organisation sees changes the platform made to its values
		s.writeAudit(e)
	}
}

func nullIfEmpty(v json.RawMessage) json.RawMessage {
	if len(v) == 0 {
		return json.RawMessage("null")
	}
	return v
}

func (s *Server) settingMutateErr(err error) *apiError {
	switch {
	case errors.Is(err, errSettingPending):
		return settingErr(http.StatusConflict, "pending_exists", "a change to this value is already waiting for approval; decide or withdraw it first")
	case errors.Is(err, errSettingNoop):
		return settingErr(http.StatusConflict, "no_change", "the value is already in force; nothing was changed")
	case errors.Is(err, errSettingStale):
		return settingErr(http.StatusConflict, "stale", "the value changed after this request was made; it was not applied (request it again)")
	}
	return repoErr(err)
}

func (s *Server) settingReasons(reason, note string) (string, string, *apiError) {
	r, ok := cleanText(reason, 300)
	if !ok || len(r) < 3 {
		return "", "", &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "say why (3 to 300 characters)", Extra: map[string]any{"fields": map[string]string{"reason": "Say why (3 to 300 characters)."}}}
	}
	n, ok := cleanText(note, 500)
	if !ok {
		return "", "", &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "the decision note is up to 500 characters", Extra: map[string]any{"fields": map[string]string{"decision_note": "Up to 500 characters."}}}
	}
	return r, n, nil
}

func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d := settingByKey[p["key"]]
	if d == nil {
		return errNotFoundAPI
	}
	var req settingPutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	scopeID, e := s.settingAuthorise(d, a, req.Scope, strings.TrimSpace(req.ScopeID))
	if e != nil {
		return e
	}
	reason, note, e := s.settingReasons(req.Reason, req.Note)
	if e != nil {
		return e
	}
	if req.EffectiveFrom != "" && (!validDate(req.EffectiveFrom) || req.EffectiveFrom < s.settingsDay()) {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "effective from must be today or a later date (YYYY-MM-DD)",
			Extra: map[string]any{"fields": map[string]string{"effective_from": "Today or later (YYYY-MM-DD); settings are never backdated."}}}
	}
	var val json.RawMessage
	action := "set"
	if req.Reset {
		action = "reset"
	} else {
		v, msg := settingValidate(*d, req.Value)
		if msg != "" {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: d.Label + ": " + msg, Extra: map[string]any{"fields": map[string]string{"value": msg}}}
		}
		val = v
	}
	c := s.settingNewChange(d, a, req.Scope, scopeID, action, val, reason, note, req.EffectiveFrom)
	if err := s.settingsStore().mutate(func(doc *settingsDoc) error { return s.settingSubmit(doc, &c) }); err != nil {
		return s.settingMutateErr(err)
	}
	status := http.StatusOK
	if c.Status == "pending" {
		status = http.StatusAccepted
		s.settingAudit(a, c, "requested")
	} else {
		s.settingAudit(a, c, "applied")
	}
	writeJSON(w, status, settingChangeView(c))
	return nil
}

func (s *Server) settingFindChange(a *authCtx, id string) (SettingChange, *apiError) {
	var c SettingChange
	found := false
	s.settingsStore().read(func(doc *settingsDoc) {
		for _, x := range doc.Changes {
			if x.ID == id {
				c, found = x, true
			}
		}
	})
	if !found || !s.settingVisibleChange(a, c) {
		return c, errNotFoundAPI
	}
	return c, nil
}

func (s *Server) handleSettingsDecision(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		return settingErr(http.StatusUnprocessableEntity, "invalid_decision", "decision must be approve or reject")
	}
	note, ok := cleanText(req.Note, 500)
	if !ok {
		return settingErr(http.StatusUnprocessableEntity, "invalid_note", "the note is up to 500 characters")
	}
	found, e := s.settingFindChange(a, p["id"])
	if e != nil {
		return e
	}
	// A tenant administrator checks their own organisation's sensitive
	// changes (holding the key's tenant capability); everything else is
	// checked by the platform team.
	if !settingIsPlatform(a) {
		d := settingByKey[found.Key]
		if found.Scope != settingScopeOrg || found.ScopeID != a.Org.ID || d == nil || d.OrgCap == "" || !a.can(d.OrgCap) {
			return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "this change is approved by the Records platform team"}
		}
	}
	var out SettingChange
	var deny *apiError
	err := s.settingsStore().mutate(func(doc *settingsDoc) error {
		for i := range doc.Changes {
			c := &doc.Changes[i]
			if c.ID != p["id"] {
				continue
			}
			switch {
			case c.Status != "pending":
				deny = settingErr(http.StatusConflict, "not_pending", "this change is "+c.Status)
				return ErrConflict
			case c.RequestedBy == a.User.ID:
				deny = settingErr(http.StatusForbidden, "maker_checker", "the person who requested a change cannot approve or reject it")
				return ErrConflict
			}
			now := s.now()
			c.DecidedBy, c.DecidedEmail, c.DecidedAt, c.DecisionNote = a.User.ID, a.User.Email, &now, note
			if req.Decision == "reject" {
				c.Status = "rejected"
				out = *c
				return nil
			}
			cur, ok := slotValue(doc.Slots[settingSlotID(c.Scope, c.ScopeID, c.Key)], s.settingsDay())
			var curV json.RawMessage
			if ok {
				curV = cur.Value
			}
			if settingHash(curV) != c.BaseHash {
				c.Status = "stale"
				out = *c
				return nil
			}
			s.settingApply(doc, c, a.User.Email)
			out = *c
			return nil
		}
		return ErrNotFound
	})
	if deny != nil {
		return deny
	}
	if err != nil {
		return s.settingMutateErr(err)
	}
	s.settingAudit(a, out, out.Status)
	if out.Status == "stale" {
		return &apiError{Status: http.StatusConflict, Code: "stale", Msg: "the value changed after this request was made; it was not applied (request it again)",
			Extra: map[string]any{"change": settingChangeView(out)}}
	}
	writeJSON(w, http.StatusOK, settingChangeView(out))
	return nil
}

func (s *Server) handleSettingsWithdraw(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if _, e := s.settingFindChange(a, p["id"]); e != nil {
		return e
	}
	var out SettingChange
	var deny *apiError
	err := s.settingsStore().mutate(func(doc *settingsDoc) error {
		for i := range doc.Changes {
			c := &doc.Changes[i]
			if c.ID != p["id"] {
				continue
			}
			if c.Status != "pending" {
				deny = settingErr(http.StatusConflict, "not_pending", "this change is "+c.Status)
				return ErrConflict
			}
			if c.RequestedBy != a.User.ID {
				deny = settingErr(http.StatusForbidden, "not_requester", "only the person who requested a change can withdraw it")
				return ErrConflict
			}
			c.Status = "withdrawn"
			out = *c
			return nil
		}
		return ErrNotFound
	})
	if deny != nil {
		return deny
	}
	if err != nil {
		return s.settingMutateErr(err)
	}
	s.settingAudit(a, out, "withdrawn")
	writeJSON(w, http.StatusOK, settingChangeView(out))
	return nil
}

// handleSettingsRollback restores the value a change replaced, as a new
// change (sensitive keys wait for approval as usual).
func (s *Server) handleSettingsRollback(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	orig, e := s.settingFindChange(a, p["id"])
	if e != nil {
		return e
	}
	if orig.Status != "applied" {
		return settingErr(http.StatusConflict, "not_applied", "only an applied change can be rolled back")
	}
	d := settingByKey[orig.Key]
	if d == nil {
		return errNotFoundAPI
	}
	var req struct {
		Reason string `json:"reason"`
		Note   string `json:"decision_note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	scopeID, e := s.settingAuthorise(d, a, orig.Scope, orig.ScopeID)
	if e != nil {
		return e
	}
	reason, note, e := s.settingReasons(req.Reason, req.Note)
	if e != nil {
		return e
	}
	c := s.settingNewChange(d, a, orig.Scope, scopeID, "rollback", orig.Old, reason, note, "")
	c.RollbackOf = orig.ID
	if err := s.settingsStore().mutate(func(doc *settingsDoc) error { return s.settingSubmit(doc, &c) }); err != nil {
		return s.settingMutateErr(err)
	}
	status := http.StatusOK
	if c.Status == "pending" {
		status = http.StatusAccepted
	}
	s.settingAudit(a, c, "rollback_"+c.Status)
	writeJSON(w, status, settingChangeView(c))
	return nil
}

// ---------- preview ----------

func (s *Server) handleSettingsPreview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d := settingByKey[p["key"]]
	if d == nil {
		return errNotFoundAPI
	}
	var req struct {
		Value json.RawMessage `json:"value"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	val, msg := settingValidate(*d, req.Value)
	out := map[string]any{"key": d.Key, "valid": msg == "", "error": msg, "value": val, "sensitive": d.Sensitive}
	if msg == "" {
		orgID := ""
		if !settingIsPlatform(a) {
			orgID = a.Org.ID
		}
		out["impact"] = s.settingImpact(d, orgID, val)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// settingImpact is a cheap, side-effect-free estimate of what a value would change.
func (s *Server) settingImpact(d *settingDef, orgID string, val json.RawMessage) map[string]any {
	switch d.Key {
	case "validation.rule_overrides":
		var next map[string]compliance.RuleOverride
		_ = json.Unmarshal(val, &next)
		cur := s.kRuleOverrides(orgID)
		_, before := compliance.RuleCountsByTierWith(cur)
		_, after := compliance.RuleCountsByTierWith(next)
		changed := []map[string]any{}
		ids := map[string]bool{}
		for id := range cur {
			ids[id] = true
		}
		for id := range next {
			ids[id] = true
		}
		list := make([]string, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		sort.Strings(list)
		eff := func(ov map[string]compliance.RuleOverride, id string) map[string]any {
			rule, _ := compliance.RuleByID(id)
			t, sev, act := rule.Tier, rule.Severity, rule.Flags.Active
			if o, ok := ov[id]; ok {
				if o.Tier != "" {
					t = o.Tier
				}
				if o.Severity != "" {
					sev = o.Severity
				}
				if o.Active != nil {
					act = *o.Active
				}
			}
			return map[string]any{"tier": t, "severity": sev, "active": act, "title": rule.Title}
		}
		for _, id := range list {
			b, n := eff(cur, id), eff(next, id)
			if fmt.Sprint(b) != fmt.Sprint(n) && len(changed) < 200 {
				changed = append(changed, map[string]any{"id": id, "title": n["title"], "from": b, "to": n})
			}
		}
		return map[string]any{"rules_per_plan_before": before, "rules_per_plan_after": after, "changed_rules": changed,
			"note": "Counts are catalogue rules per plan, cumulative (a plan includes every lower tier). New validation runs use the new packaging; earlier reports are not rewritten."}
	case "tasks.sla_days":
		var m map[string]int
		_ = json.Unmarshal(val, &m)
		due := map[string]string{}
		for k, n := range m {
			due[k] = s.now().AddDate(0, 0, n).Format("2006-01-02")
		}
		return map[string]any{"due_if_created_today": due, "note": "Applies to tasks created from now on; existing due dates do not move."}
	case "uploads.max_bytes", "uploads.max_columns", "uploads.max_rows", "uploads.max_cells": // workstream U: what the new limit allows
		return s.uploadLimitImpact(d, orgID, val)
	case "bundles.max_items", "bundles.max_active_per_org", "privacy.retention_max_months", "tasks.due_soon_days", "tasks.escalate_after_days":
		var n int64
		_ = json.Unmarshal(val, &n)
		var cur int64
		_ = json.Unmarshal(s.settingResolve(d, orgID).Value, &cur)
		return map[string]any{"current": settingFmt(*d, cur), "proposed": settingFmt(*d, n)}
	}
	return map[string]any{}
}

// ---------- environment, export and import ----------

func (s *Server) handleSettingsEnvironment(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	env := settingsEnv()
	pub := map[string]any{}
	for i := range settingDefs {
		d := &settingDefs[i]
		if d.Public && d.Kind == settingKindEditable && d.hasScope(settingScopePlatform) {
			pub[d.Key] = s.settingResolve(d, a.Org.ID).Value
		}
	}
	out := map[string]any{"environment": env, "public": pub, "banner": nil}
	if env == "uat" {
		var text string
		s.settingDecode("", "display.uat_banner_text", &text)
		differs := []map[string]any{}
		for i := range settingDefs {
			d := &settingDefs[i]
			if d.Kind != settingKindEditable || !d.hasScope(settingScopeEnv) || d.Key == "display.uat_banner_text" {
				continue
			}
			uat := s.settingResolveIn(d, "", "uat")
			if uat.Source != settingScopeEnv {
				continue
			}
			prod := s.settingResolveIn(d, "", "prod")
			if settingHash(uat.Value) != settingHash(prod.Value) {
				differs = append(differs, map[string]any{"key": d.Key, "label": d.Label, "value": uat.Value, "prod_value": prod.Value, "prod_source": prod.Source})
			}
		}
		out["banner"] = map[string]any{"text": text, "differs": differs}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

const settingsExportFormat = "records.settings.v1"

func (s *Server) handleSettingsExport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !settingIsPlatform(a) {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "settings are exported by the Records platform team"}
	}
	q := r.URL.Query()
	scope, scopeID := q.Get("scope"), q.Get("scope_id")
	switch scope {
	case settingScopePlatform:
		scopeID = ""
	case settingScopeEnv:
		if !contains(settingEnvs, scopeID) {
			return settingErr(http.StatusBadRequest, "invalid_environment", "scope_id must be uat or prod")
		}
	default:
		return settingErr(http.StatusBadRequest, "invalid_scope", "scope must be platform or environment (organisation values are tenant data and are not exported)")
	}
	values := map[string]json.RawMessage{}
	day := s.settingsDay()
	s.settingsStore().read(func(doc *settingsDoc) {
		for i := range settingDefs {
			d := &settingDefs[i]
			if d.Kind != settingKindEditable || !d.hasScope(scope) {
				continue
			}
			if v, ok := slotValue(doc.Slots[settingSlotID(scope, scopeID, d.Key)], day); ok {
				values[d.Key] = v.Value
			}
		}
	})
	name := scope
	if scopeID != "" {
		name += "-" + scopeID
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-settings-%s-%s.json"`, name, day))
	writeJSON(w, http.StatusOK, map[string]any{"format": settingsExportFormat, "exported_at": s.now(), "exported_by": a.User.Email,
		"exported_from_environment": settingsEnv(), "source": map[string]string{"scope": scope, "scope_id": scopeID}, "values": values})
	return nil
}

type settingImportReq struct {
	Document struct {
		Format string                     `json:"format"`
		Values map[string]json.RawMessage `json:"values"`
	} `json:"document"`
	Scope   string `json:"scope"`
	ScopeID string `json:"scope_id"`
	Apply   bool   `json:"apply"`
	Reason  string `json:"reason"`
	Note    string `json:"decision_note"`
}

// handleSettingsImport compares an exported document with a target layer
// and, when apply is set and every entry is valid, records one change per
// differing key (sensitive keys wait for approval). Promotion from UAT to
// production is this call with the UAT export and scope environment/prod.
func (s *Server) handleSettingsImport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !settingIsPlatform(a) {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "settings are imported by the Records platform team"}
	}
	var req settingImportReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Document.Format != settingsExportFormat {
		return settingErr(http.StatusUnprocessableEntity, "invalid_format", "the document is not a Records settings export ("+settingsExportFormat+")")
	}
	if req.Scope != settingScopePlatform && req.Scope != settingScopeEnv {
		return settingErr(http.StatusUnprocessableEntity, "invalid_scope", "import into the platform layer or an environment layer")
	}
	if len(req.Document.Values) > len(settingDefs) {
		return settingErr(http.StatusUnprocessableEntity, "too_many_values", "the document has more values than there are settings")
	}
	keys := make([]string, 0, len(req.Document.Values))
	for k := range req.Document.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	type row struct {
		Key, Status, Message string
		Current, Incoming    json.RawMessage
		Sensitive            bool
		ChangeID             string
		norm                 json.RawMessage
		def                  *settingDef
	}
	rows := []*row{}
	invalid := 0
	scopeID := ""
	for _, k := range keys {
		x := &row{Key: truncate(k, 80), Incoming: req.Document.Values[k], Status: "change"}
		rows = append(rows, x)
		d := settingByKey[k]
		if d == nil {
			x.Status, x.Message = "unknown", "no such setting in this build"
			invalid++
			continue
		}
		x.def, x.Sensitive = d, d.Sensitive
		id, e := s.settingAuthorise(d, a, req.Scope, req.ScopeID)
		if e != nil {
			x.Status, x.Message = "not_allowed", e.Msg
			invalid++
			continue
		}
		scopeID = id
		v, msg := settingValidate(*d, x.Incoming)
		if msg != "" {
			x.Status, x.Message = "invalid", msg
			invalid++
			continue
		}
		x.norm = v
		s.settingsStore().read(func(doc *settingsDoc) {
			if cur, ok := slotValue(doc.Slots[settingSlotID(req.Scope, id, d.Key)], s.settingsDay()); ok {
				x.Current = cur.Value
			}
		})
		if settingHash(x.Current) == settingHash(v) {
			x.Status = "unchanged"
		}
	}
	if req.Apply {
		if invalid > 0 {
			return settingErr(http.StatusUnprocessableEntity, "import_invalid", fmt.Sprintf("%d entries cannot be imported; nothing was applied", invalid))
		}
		reason, note, e := s.settingReasons(req.Reason, req.Note)
		if e != nil {
			return e
		}
		var applied []SettingChange
		err := s.settingsStore().mutate(func(doc *settingsDoc) error {
			applied = nil
			for _, x := range rows {
				if x.Status != "change" {
					continue
				}
				c := s.settingNewChange(x.def, a, req.Scope, scopeID, "import", x.norm, reason, note, "")
				if err := s.settingSubmit(doc, &c); err != nil {
					if errors.Is(err, errSettingNoop) {
						continue
					}
					return fmt.Errorf("%s: %w", x.Key, err)
				}
				x.ChangeID, x.Status = c.ID, c.Status
				applied = append(applied, c)
			}
			return nil
		})
		if err != nil {
			return s.settingMutateErr(err)
		}
		for _, c := range applied {
			s.settingAudit(a, c, "import_"+c.Status)
		}
	}
	out := []map[string]any{}
	for _, x := range rows {
		out = append(out, map[string]any{"key": x.Key, "status": x.Status, "message": x.Message, "current": settingValueAny(x.Current),
			"incoming": settingValueAny(x.Incoming), "sensitive": x.Sensitive, "change_id": x.ChangeID})
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": req.Apply, "scope": req.Scope, "scope_id": req.ScopeID, "items": out, "invalid": invalid})
	return nil
}

// handleSettingsOrgs is the organisation picker of the platform panel: tenant
// organisations whose name or id contains q (at most 50).
func (s *Server) handleSettingsOrgs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !settingIsPlatform(a) {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "organisations are chosen by the Records platform team"}
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return repoErr(err)
	}
	sort.Slice(orgs, func(i, j int) bool { return orgs[i].Name < orgs[j].Name })
	out := []map[string]string{}
	for _, o := range orgs {
		if o.Kind == "platform" || (q != "" && !strings.Contains(strings.ToLower(o.Name+" "+o.ID), q)) {
			continue
		}
		out = append(out, map[string]string{"id": o.ID, "name": o.Name, "kind": o.Kind})
		if len(out) == 50 {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// settingOrgOf is the caller's organisation ("" on a public route).
func settingOrgOf(a *authCtx) string {
	if a == nil {
		return ""
	}
	return a.Org.ID
}
