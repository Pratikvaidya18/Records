// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Published catalogue overlays. A published overlay may change metadata of
// an existing compliance rule only: active, effective dates, title, fix
// hint and severity. It cannot add a rule id, an impl name or a parameter.

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
)

// GovCatalogueOverlay is one published metadata overlay, keyed by rule id.
type GovCatalogueOverlay struct {
	ID            string `json:"id"`
	Active        *bool  `json:"active,omitempty"`
	EffectiveFrom string `json:"effective_from,omitempty"`
	EffectiveTo   string `json:"effective_to,omitempty"`
	Title         string `json:"title,omitempty"`
	FixHint       string `json:"fix_hint,omitempty"`
	Severity      string `json:"severity,omitempty"`
	// RegisterBlocking / RegistersBlocked override the owner blocking
	// flags; turning off a statutory block needs ConfirmStatutoryUnblock.
	RegisterBlocking        *bool     `json:"register_blocking,omitempty"`
	RegistersBlocked        []string  `json:"registers_blocked,omitempty"`
	WithholdsRegister       *bool     `json:"withholds_register,omitempty"`
	ConfirmStatutoryUnblock bool      `json:"confirm_statutory_unblock,omitempty"`
	Source                  string    `json:"source"`
	Reason                  string    `json:"reason"`
	UpdatedBy               string    `json:"updated_by,omitempty"`
	UpdatedName             string    `json:"updated_by_name,omitempty"`
	UpdatedAt               time.Time `json:"updated_at,omitempty"`
}

func (o GovCatalogueOverlay) asOverlay() compliance.RuleOverlay {
	out := compliance.RuleOverlay{
		ID: o.ID, EffectiveFrom: o.EffectiveFrom, EffectiveTo: o.EffectiveTo,
		Title: o.Title, FixHint: o.FixHint, Severity: o.Severity,
	}
	if o.Active != nil {
		v := *o.Active
		out.Active = &v
	}
	if o.RegisterBlocking != nil {
		v := *o.RegisterBlocking
		out.RegisterBlocking = &v
	}
	if o.RegistersBlocked != nil {
		out.RegistersBlocked = append([]string{}, o.RegistersBlocked...)
	}
	if o.WithholdsRegister != nil {
		v := *o.WithholdsRegister
		out.WithholdsRegister = &v
	}
	out.ConfirmStatutoryUnblock = o.ConfirmStatutoryUnblock
	return out
}

// govCatalogueRuleOverlaysFrom copies published overlays for rules that
// still exist in the embedded catalogue. Unknown ids are ignored.
func govCatalogueRuleOverlaysFrom(g *govState) map[string]compliance.RuleOverlay {
	if g == nil || len(g.CatalogueOverlays) == 0 {
		return nil
	}
	out := make(map[string]compliance.RuleOverlay, len(g.CatalogueOverlays))
	for id, o := range g.CatalogueOverlays {
		if _, ok := compliance.RuleByID(id); !ok {
			continue
		}
		if o.ID == "" {
			o.ID = id
		}
		out[id] = o.asOverlay()
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Server) govCatalogueRuleOverlays() map[string]compliance.RuleOverlay {
	var out map[string]compliance.RuleOverlay
	s.repo.GovRead(func(g *govState) { out = govCatalogueRuleOverlaysFrom(g) })
	return out
}

func (s *Server) handleGovListCatalogueOverrides(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var items []GovCatalogueOverlay
	s.repo.GovRead(func(g *govState) {
		for id, o := range g.CatalogueOverlays {
			if o.ID == "" {
				o.ID = id
			}
			items = append(items, o)
		}
	})
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	if items == nil {
		items = []GovCatalogueOverlay{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"overrides": items})
	return nil
}

type govCatalogueProvenance struct {
	Source string `json:"source"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

type govCatalogueOverlayReq struct {
	ID                      string                  `json:"id"`
	Active                  *bool                   `json:"active"`
	EffectiveFrom           string                  `json:"effective_from"`
	EffectiveTo             string                  `json:"effective_to"`
	Title                   string                  `json:"title"`
	FixHint                 string                  `json:"fix_hint"`
	Severity                string                  `json:"severity"`
	RegisterBlocking        *bool                   `json:"register_blocking"`
	RegistersBlocked        []string                `json:"registers_blocked"`
	WithholdsRegister       *bool                   `json:"withholds_register"`
	ConfirmStatutoryUnblock bool                    `json:"confirm_statutory_unblock"`
	Source                  string                  `json:"source"`
	Reason                  string                  `json:"reason"`
	Provenance              *govCatalogueProvenance `json:"provenance"`
}

func (s *Server) handleGovPutCatalogueOverride(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	ruleID := strings.TrimSpace(p["ruleID"])
	if _, ok := compliance.RuleByID(ruleID); !ok {
		return errf(http.StatusUnprocessableEntity, "unknown_rule", "unknown catalogue rule %s", ruleID)
	}
	var raw map[string]json.RawMessage
	if e := decodeJSON(r, &raw); e != nil {
		return e
	}
	if raw == nil {
		return errf(http.StatusBadRequest, "invalid_json", "body must be a JSON object")
	}
	for k, b := range raw {
		switch k {
		case "id", "active", "effective_from", "effective_to", "title", "fix_hint", "severity", "source", "reason", "provenance",
			"register_blocking", "registers_blocked", "withholds_register", "confirm_statutory_unblock":
		case "impl", "implementation", "implementation_status":
			var name string
			if json.Unmarshal(b, &name) == nil && strings.TrimSpace(name) == "" {
				continue
			}
			return errf(http.StatusUnprocessableEntity, "impl_forbidden", "a catalogue overlay cannot set an implementation")
		case "params", "parameters":
			var ps []json.RawMessage
			if json.Unmarshal(b, &ps) == nil && len(ps) == 0 {
				continue
			}
			return errf(http.StatusUnprocessableEntity, "param_forbidden", "a catalogue overlay cannot add a parameter key")
		default:
			return errf(http.StatusUnprocessableEntity, "unknown_field", "a catalogue overlay cannot set %s", k)
		}
	}
	if b, ok := raw["id"]; ok {
		var id string
		if err := json.Unmarshal(b, &id); err != nil {
			return errf(http.StatusBadRequest, "invalid_json", "id must be a string")
		}
		if strings.TrimSpace(id) != "" && strings.TrimSpace(id) != ruleID {
			return errf(http.StatusUnprocessableEntity, "rule_id", "an overlay cannot add or rename a rule")
		}
	}
	if b, ok := raw["provenance"]; ok && len(b) > 0 && string(b) != "null" {
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(b, &keys); err != nil {
			return errf(http.StatusBadRequest, "invalid_json", "provenance must be an object")
		}
		for k := range keys {
			if k != "source" && k != "status" && k != "note" {
				return errf(http.StatusUnprocessableEntity, "unknown_field", "a catalogue overlay cannot set provenance.%s", k)
			}
		}
	}
	buf, err := json.Marshal(raw)
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_json", "invalid overlay")
	}
	var req govCatalogueOverlayReq
	if err := json.Unmarshal(buf, &req); err != nil {
		return errf(http.StatusBadRequest, "invalid_json", "invalid overlay: %v", err)
	}
	from, to := strings.TrimSpace(req.EffectiveFrom), strings.TrimSpace(req.EffectiveTo)
	if from != "" && !validDate(from) {
		return errf(http.StatusUnprocessableEntity, "bad_date", "effective_from must be a real date (YYYY-MM-DD)")
	}
	if to != "" && !validDate(to) {
		return errf(http.StatusUnprocessableEntity, "bad_date", "effective_to must be a real date (YYYY-MM-DD)")
	}
	if from != "" && to != "" && to < from {
		return errf(http.StatusUnprocessableEntity, "bad_interval", "effective_to is before effective_from")
	}
	sev := strings.TrimSpace(req.Severity)
	switch sev {
	case "", "info", "warning", "error", "critical":
	default:
		return errf(http.StatusUnprocessableEntity, "bad_severity", "severity must be info, warning, error or critical")
	}
	src := strings.TrimSpace(req.Source)
	if src == "" && req.Provenance != nil {
		src = strings.TrimSpace(req.Provenance.Source)
	}
	if len(src) < 10 {
		return errf(http.StatusUnprocessableEntity, "source_required", "provenance source must be at least 10 characters")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return errf(http.StatusUnprocessableEntity, "reason_required", "say why this overlay is published")
	}
	var active *bool
	if req.Active != nil {
		v := *req.Active
		active = &v
	}
	var regBlock *bool
	if req.RegisterBlocking != nil {
		v := *req.RegisterBlocking
		regBlock = &v
	}
	var withholds *bool
	if req.WithholdsRegister != nil {
		v := *req.WithholdsRegister
		withholds = &v
	}
	var labels []string
	if req.RegistersBlocked != nil {
		labels = []string{}
		for _, l := range req.RegistersBlocked {
			labels = append(labels, strings.TrimSpace(l))
		}
	}
	if err := compliance.ValidateRuleOverlay(compliance.RuleOverlay{ID: ruleID, Active: active, Severity: sev,
		RegisterBlocking: regBlock, RegistersBlocked: labels, WithholdsRegister: withholds, ConfirmStatutoryUnblock: req.ConfirmStatutoryUnblock}); err != nil {
		return errf(http.StatusUnprocessableEntity, "bad_blocking", "%s", err.Error())
	}
	rec := GovCatalogueOverlay{
		ID: ruleID, Active: active, EffectiveFrom: from, EffectiveTo: to,
		RegisterBlocking: regBlock, RegistersBlocked: labels, WithholdsRegister: withholds, ConfirmStatutoryUnblock: req.ConfirmStatutoryUnblock,
		Title: strings.TrimSpace(req.Title), FixHint: strings.TrimSpace(req.FixHint), Severity: sev,
		Source: src, Reason: truncate(reason, 1000), UpdatedBy: a.User.ID, UpdatedName: govActorName(a), UpdatedAt: s.now(),
	}
	if err := s.repo.GovMutate(func(g *govState) error {
		if g.CatalogueOverlays == nil {
			g.CatalogueOverlays = map[string]GovCatalogueOverlay{}
		}
		g.CatalogueOverlays[ruleID] = rec
		return nil
	}); err != nil {
		return errf(http.StatusInternalServerError, "store", "the overlay could not be stored")
	}
	if err := s.govReload(); err != nil {
		return errf(http.StatusInternalServerError, "reload", "the overlay was stored but could not be applied")
	}
	writeJSON(w, http.StatusOK, rec)
	return nil
}
