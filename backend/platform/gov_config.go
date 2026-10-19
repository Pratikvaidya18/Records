// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// GOV05 screen and workflow configuration: label overrides per MENU_CONFIG
// screen id and workflow toggles, validated against a fixed schema,
// versioned, reviewed and published through releases (GOV04). Screen ids
// and routes are never edited; a label is cosmetic and cannot change a
// screen's canonical or legal meaning. GET /config/labels (public) serves
// the published overrides; the frontend reads it at start-up.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"
)

// govScreens is MENU_CONFIG.json screens[] id → title (docs/design/
// Records_UI_UX; TestGovScreensMatchMenuConfig keeps them in step).
var govScreens = map[string]string{
	"PUB01":  "Records home",
	"PUB02":  "Pricing and plan comparison",
	"PUB03":  "Coverage matrix",
	"PUB04":  "Sign in and account recovery",
	"PUB05":  "Workspace onboarding",
	"PUB06":  "Help and product status",
	"HOME01": "MySpace Records",
	"HOME02": "Workspace overview",
	"HOME03": "Work queue and history",
	"HOME04": "My approvals",
	"ORG01":  "Companies and group",
	"ORG02":  "Company profile and history",
	"ORG03":  "Establishments and locations",
	"ORG04":  "People and access",
	"RUN01":  "Run details and scope",
	"RUN02":  "Applicability by Act",
	"RUN03":  "Upload or connect source",
	"RUN04":  "Source discovery and evidence",
	"RUN05":  "Map fields and review overrides",
	"RUN06":  "Input templates and synonyms",
	"RUN07":  "Facts and component classification",
	"RUN08":  "Mandatory checks and anomaly report",
	"RUN09":  "Missing information requests",
	"RUN10":  "Optional advisory",
	"RUN11":  "Choose registers and formats",
	"RUN12":  "Review and exact-version approval",
	"RUN13":  "Processing and recovery",
	"RUN14":  "Exact preview and downloads",
	"RUN15":  "Secure delivery and receipts",
	"RET01":  "Returns overview",
	"RET02":  "Standalone return workbench",
	"RET03":  "Obligations, reminders and filing evidence",
	"REP01":  "Documents and evidence repository",
	"REP02":  "Inspection pack builder",
	"CON01":  "Consultant client portfolio",
	"CON02":  "Client engagement and handoffs",
	"CTR01":  "Contractor employers and client sites",
	"CTR02":  "Worker assignments and audience views",
	"KAR01":  "Karma service queue",
	"KAR02":  "Managed-service case and escalation",
	"GOV01":  "Simple register and layout builder",
	"GOV02":  "Legal sources and effective-dated rules",
	"GOV03":  "Sandbox and regression evidence",
	"GOV04":  "Review, publication and rollback",
	"GOV05":  "Screen and workflow configuration",
	"ADM01":  "CMS and product labels",
	"ADM02":  "Pricing and entitlement configuration",
	"ADM03":  "Billing, checkout and invoices",
	"ADM04":  "Audit, privacy, retention and support access",
	"ADM05":  "Processing operations",
}

// govWorkflowToggles are the toggles a release may set, with what reads them.
var govWorkflowToggles = map[string]string{
	"require_approval_before_download": "Bundles and return files can be downloaded only after an independent reviewer approved that exact version (read by the run and approval screens).",
}

const govMaxLabelLen = 60

// configIssues validates labels and toggles against the schema.
func govConfigIssues(labels map[string]string, workflow map[string]bool) []govIssue {
	out := []govIssue{}
	ids := make([]string, 0, len(labels))
	for id := range labels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		label := labels[id]
		title, ok := govScreens[id]
		f := "labels." + id
		switch {
		case !ok:
			out = append(out, govNewIssue("error", "unknown_screen", f, fmt.Sprintf("%s is not a screen id in MENU_CONFIG. Ids and routes cannot be edited.", truncate(id, 20))))
			continue
		case strings.TrimSpace(label) == "":
			out = append(out, govNewIssue("error", "empty_label", f, fmt.Sprintf("%s: a label cannot be empty (hiding a screen is not a label change).", id)))
			continue
		case utf8.RuneCountInString(label) > govMaxLabelLen:
			out = append(out, govNewIssue("error", "too_long", f, fmt.Sprintf("%s: labels are at most %d characters.", id, govMaxLabelLen)))
		case strings.ContainsAny(label, "<>{}`\\"):
			out = append(out, govNewIssue("error", "unsafe_text", f, fmt.Sprintf("%s: labels are plain text (no < > { } ` or \\).", id)))
		}
		if why := govUnsafeText(label); why != "" {
			out = append(out, govNewIssue("error", "unsafe_text", f, fmt.Sprintf("%s: the label %s.", id, why)))
		}
		if strings.Contains(strings.ToLower(title), "mandatory") && !strings.Contains(strings.ToLower(label), "mandatory") {
			out = append(out, govNewIssue("error", "legal_meaning", f, fmt.Sprintf("%s: %q describes mandatory checks; the new label must still say they are mandatory.", id, title)))
		}
	}
	for k := range workflow {
		if _, ok := govWorkflowToggles[k]; !ok {
			out = append(out, govNewIssue("error", "unknown_toggle", "workflow."+k, fmt.Sprintf("%s is not a workflow toggle this build supports.", truncate(k, 40))))
		}
	}
	return out
}

func govConfigView(c GovConfig) map[string]any {
	return map[string]any{"id": c.ID, "labels": c.Labels, "workflow": c.Workflow, "note": c.Note, "status": c.Status, "hash": c.Hash, "version": c.Version,
		"release_id": c.ReleaseID, "created_by_name": c.CreatedName, "created_at": c.CreatedAt, "updated_at": c.UpdatedAt, "published_at": c.PublishedAt,
		"issues": govConfigIssues(c.Labels, c.Workflow)}
}

func (s *Server) handleGovConfigLabels(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	s.gov.mu.RLock()
	labels, workflow, id := s.gov.labels, s.gov.workflow, s.gov.config
	s.gov.mu.RUnlock()
	if labels == nil {
		labels = map[string]string{}
	}
	if workflow == nil {
		workflow = map[string]bool{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"labels": labels, "workflow": workflow, "config_id": id})
	return nil
}

func (s *Server) handleGovGetConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var all []GovConfig
	var active GovConfig
	var has bool
	s.repo.GovRead(func(g *govState) {
		for _, c := range g.Configs {
			all = append(all, c)
		}
		active, has = govActiveConfig(g)
	})
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	items := []map[string]any{}
	for _, c := range all {
		items = append(items, govConfigView(c))
	}
	screens := []map[string]string{}
	for id, t := range govScreens {
		screens = append(screens, map[string]string{"id": id, "title": t})
	}
	sort.Slice(screens, func(i, j int) bool { return screens[i]["id"] < screens[j]["id"] })
	toggles := []map[string]string{}
	for k, d := range govWorkflowToggles {
		toggles = append(toggles, map[string]string{"key": k, "description": d})
	}
	var act any
	if has {
		act = govConfigView(active)
	}
	writeJSON(w, http.StatusOK, map[string]any{"active": act, "items": items, "schema": map[string]any{"screens": screens, "toggles": toggles, "max_label_length": govMaxLabelLen}})
	return nil
}

type govConfigReq struct {
	Labels   map[string]string `json:"labels"`
	Workflow map[string]bool   `json:"workflow"`
	Note     string            `json:"note"`
}

func govCleanConfig(req *govConfigReq) {
	if req.Labels == nil {
		req.Labels = map[string]string{}
	}
	if req.Workflow == nil {
		req.Workflow = map[string]bool{}
	}
	for k, v := range req.Labels {
		req.Labels[k] = strings.TrimSpace(v)
	}
}

func govConfigRejected(issues []govIssue) *apiError {
	for _, i := range issues {
		if i.Level == "error" {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: i.Code, Msg: i.Message, Extra: map[string]any{"issues": issues, "field": i.Field}}
		}
	}
	return nil
}

func (s *Server) handleGovCreateConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govConfigReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	govCleanConfig(&req)
	if e := govConfigRejected(govConfigIssues(req.Labels, req.Workflow)); e != nil {
		return e
	}
	now := s.now()
	c := GovConfig{ID: newID("cfg_"), Labels: req.Labels, Workflow: req.Workflow, Note: truncate(strings.TrimSpace(req.Note), 500), Status: "draft",
		CreatedBy: a.User.ID, CreatedName: govActorName(a), CreatedAt: now, UpdatedAt: now}
	c.Hash = govHashJSON([]any{c.Labels, c.Workflow})
	if err := s.repo.GovMutate(func(g *govState) error { g.Configs[c.ID] = c; return nil }); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, govConfigView(c))
	return nil
}

func (s *Server) handleGovUpdateConfig(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var req govConfigReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	govCleanConfig(&req)
	if e := govConfigRejected(govConfigIssues(req.Labels, req.Workflow)); e != nil {
		return e
	}
	var out GovConfig
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		c, ok := g.Configs[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if c.Status != "draft" || govInOpenRelease(g, "config", c.ID) {
			conflict = errf(http.StatusConflict, "not_draft", "only a draft that is not awaiting review can be changed")
			return ErrConflict
		}
		c.Labels, c.Workflow, c.Note, c.UpdatedAt = req.Labels, req.Workflow, truncate(strings.TrimSpace(req.Note), 500), s.now()
		c.Hash = govHashJSON([]any{c.Labels, c.Workflow})
		g.Configs[c.ID] = c
		out = c
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, govConfigView(out))
	return nil
}

func (s *Server) handleGovDeleteConfig(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	var conflict *apiError
	err := s.repo.GovMutate(func(g *govState) error {
		c, ok := g.Configs[p["id"]]
		if !ok {
			return ErrNotFound
		}
		if c.Status != "draft" || govInOpenRelease(g, "config", c.ID) {
			conflict = errf(http.StatusConflict, "not_draft", "only a draft that is not awaiting review can be discarded")
			return ErrConflict
		}
		delete(g.Configs, c.ID)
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
