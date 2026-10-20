// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Saved bundle presets (phase 2 Q): a person or the organisation keeps a
// bundle definition (name, scope, Acts or a quick preset, a period rule
// such as "last closed month"), reruns it in one click and may let it run
// every month once the period has closed. A scheduled run creates the
// bundle as the preset's owner (their role and location scope apply) and
// an in-app notification says when it is ready. No e-mail is sent.

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// quickRuntime holds the scheduler.
type quickRuntime struct {
	mu   sync.Mutex // serialises scheduled passes and manual runs of one preset
	quit chan struct{}
	done chan struct{}
	once sync.Once
}

const quickSchedulerEvery = 10 * time.Minute

func (s *Server) startQuick() {
	s.quick.quit, s.quick.done = make(chan struct{}), make(chan struct{})
	go func() {
		defer close(s.quick.done)
		first := time.NewTimer(30 * time.Second)
		defer first.Stop()
		t := time.NewTicker(quickSchedulerEvery)
		defer t.Stop()
		for {
			select {
			case <-s.quick.quit:
				return
			case <-first.C:
				s.runQuickSchedules()
			case <-t.C:
				s.runQuickSchedules()
			}
		}
	}()
}

func (s *Server) stopQuick() {
	if s.quick.quit == nil {
		return
	}
	s.quick.once.Do(func() { close(s.quick.quit) })
	<-s.quick.done
}

// ---------- validation ----------

type presetInput struct {
	Name        string          `json:"name"`
	Visibility  string          `json:"visibility"`
	Base        string          `json:"base"`
	Inspection  string          `json:"inspection"`
	ActCodes    []string        `json:"act_codes"`
	LocationIDs []string        `json:"location_ids"`
	Zones       []string        `json:"zones"`
	Contractor  string          `json:"contractor"`
	DatasetID   string          `json:"dataset_id"`
	PeriodRule  string          `json:"period_rule"`
	PeriodFrom  string          `json:"period_from"`
	PeriodTo    string          `json:"period_to"`
	Schedule    *PresetSchedule `json:"schedule"`
}

func (s *Server) checkPresetInput(a *authCtx, in *presetInput) *apiError {
	name, ok := cleanText(in.Name, 120)
	if !ok || name == "" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "name is required (at most 120 characters)")
	}
	in.Name = name
	if in.Visibility == "" {
		in.Visibility = "org"
	}
	if in.Visibility != "org" && in.Visibility != "private" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "visibility is org or private")
	}
	if in.Base == "" {
		in.Base = "custom"
	}
	if p, ok := quickPresetByID(in.Base); in.Base != "custom" && (!ok || p.Kind != "registers") {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "base must be a register preset or custom")
	}
	if !contains(inspections, in.Inspection) {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "unknown inspection %q", in.Inspection)
	}
	if in.PeriodRule == "" {
		in.PeriodRule = "last_closed_month"
	}
	if !contains(quickPeriodRules, in.PeriodRule) {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "period_rule must be one of %s", strings.Join(quickPeriodRules, ", "))
	}
	if _, _, err := quickRulePeriods(in.PeriodRule, "2026-01", in.PeriodFrom, in.PeriodTo); err != nil {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "%s", err.Error())
	}
	if len(in.ActCodes) > 30 || len(in.LocationIDs) > 500 || len(in.Zones) > 50 {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "too many Acts, locations or zones")
	}
	for _, id := range in.LocationIDs {
		if !validID(id) {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "invalid location id %q", id)
		}
		if !a.inScope(id) {
			return errOutOfScope
		}
		if _, err := s.repo.Location(a.Org.ID, id); err != nil {
			return errf(http.StatusUnprocessableEntity, "unknown_location", "location %s does not exist", id)
		}
	}
	if in.DatasetID != "" {
		if _, err := s.repo.Dataset(a.Org.ID, in.DatasetID); err != nil {
			return errf(http.StatusUnprocessableEntity, "unknown_dataset", "dataset %s does not exist", in.DatasetID)
		}
	}
	if p, _ := quickPresetByID(in.Base); p.Pick == "location" && len(in.LocationIDs) != 1 {
		return errf(http.StatusUnprocessableEntity, "location_required", "a %s preset needs exactly one location", strings.ToLower(p.Title))
	} else if p.Pick == "contractor" && strings.TrimSpace(in.Contractor) == "" {
		return errf(http.StatusUnprocessableEntity, "contractor_required", "a contractor pack preset needs the contractor")
	}
	if in.Schedule != nil {
		if !in.Schedule.Monthly {
			in.Schedule = nil
		} else if in.Schedule.Day < 1 || in.Schedule.Day > 28 {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "schedule.day must be 1 to 28")
		} else if in.PeriodRule == "fixed" {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "a monthly schedule needs a rolling period rule, not a fixed range")
		}
	}
	return nil
}

// presetVisible: org presets are shared; private ones belong to the owner.
func presetVisible(a *authCtx, p BundlePreset) bool {
	return p.Visibility == "org" || p.OwnerID == a.User.ID
}

// presetEditable: the owner, or an access administrator for org presets.
func presetEditable(a *authCtx, p BundlePreset) bool {
	return p.OwnerID == a.User.ID || (p.Visibility == "org" && a.can("access.manage"))
}

func presetView(p BundlePreset) map[string]any {
	v := map[string]any{"id": p.ID, "name": p.Name, "visibility": p.Visibility, "base": p.Base, "inspection": p.Inspection,
		"act_codes": p.ActCodes, "location_ids": p.LocationIDs, "zones": p.Zones, "contractor": p.Contractor, "dataset_id": p.DatasetID,
		"period_rule": p.PeriodRule, "period_from": p.PeriodFrom, "period_to": p.PeriodTo, "schedule": p.Schedule,
		"owner_id": p.OwnerID, "owner_name": p.OwnerName, "last_bundle_id": p.LastBundle, "runs": p.Runs,
		"created_at": p.CreatedAt, "updated_at": p.UpdatedAt}
	if bp, ok := quickPresetByID(p.Base); ok {
		v["base_title"] = bp.Title
	}
	return v
}

func (in presetInput) apply(p *BundlePreset) {
	p.Name, p.Visibility, p.Base, p.Inspection = in.Name, in.Visibility, in.Base, in.Inspection
	p.ActCodes, p.LocationIDs, p.Zones = in.ActCodes, in.LocationIDs, in.Zones
	p.Contractor, p.DatasetID, p.PeriodRule, p.Schedule = strings.TrimSpace(in.Contractor), in.DatasetID, in.PeriodRule, in.Schedule
	p.PeriodFrom, p.PeriodTo = "", ""
	if in.PeriodRule == "fixed" {
		p.PeriodFrom, p.PeriodTo = in.PeriodFrom, in.PeriodTo
	}
}

// ---------- handlers ----------

func (s *Server) handleListPresets(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListBundlePresets(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]any{}
	for _, p := range list {
		if presetVisible(a, p) {
			v := presetView(p)
			v["editable"] = presetEditable(a, p)
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"presets": out})
	return nil
}

const quickMaxPresetsPerOrg = 200

func (s *Server) handleCreatePreset(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in presetInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if e := s.checkPresetInput(a, &in); e != nil {
		return e
	}
	list, err := s.repo.ListBundlePresets(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	if len(list) >= quickMaxPresetsPerOrg {
		return errf(http.StatusUnprocessableEntity, "too_many_presets", "the organisation already has %d saved presets; delete one first", len(list))
	}
	now := s.now()
	p := BundlePreset{ID: newID("bps_"), OrgID: a.Org.ID, OwnerID: a.User.ID, OwnerName: a.User.Name, CreatedAt: now, UpdatedAt: now}
	in.apply(&p)
	if err := s.repo.PutBundlePreset(p); err != nil {
		return repoErr(err)
	}
	v := presetView(p)
	v["editable"] = true
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func (s *Server) presetFor(a *authCtx, id string, edit bool) (BundlePreset, *apiError) {
	p, err := s.repo.BundlePreset(a.Org.ID, id)
	if err != nil || !presetVisible(a, p) {
		return p, errNotFoundAPI
	}
	if edit && !presetEditable(a, p) {
		return p, errf(http.StatusForbidden, "forbidden", "only the preset's owner or an access administrator can change it")
	}
	return p, nil
}

func (s *Server) handleUpdatePreset(w http.ResponseWriter, r *http.Request, pp params, a *authCtx) *apiError {
	if _, e := s.presetFor(a, pp["id"], true); e != nil {
		return e
	}
	var in presetInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if e := s.checkPresetInput(a, &in); e != nil {
		return e
	}
	p, err := s.repo.UpdateBundlePreset(a.Org.ID, pp["id"], func(p *BundlePreset) error {
		in.apply(p)
		p.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	v := presetView(p)
	v["editable"] = true
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) handleDeletePreset(w http.ResponseWriter, r *http.Request, pp params, a *authCtx) *apiError {
	if _, e := s.presetFor(a, pp["id"], true); e != nil {
		return e
	}
	if err := s.repo.DeleteBundlePreset(a.Org.ID, pp["id"]); err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// presetSelection turns a saved preset into a quick selection.
func presetSelection(p BundlePreset) quickSelection {
	sel := quickSelection{Preset: p.Base, DatasetID: p.DatasetID, Contractor: p.Contractor, PeriodRule: p.PeriodRule,
		PeriodFrom: p.PeriodFrom, PeriodTo: p.PeriodTo, LocIDs: p.LocationIDs, Zones: p.Zones, Acts: p.ActCodes, Inspection: p.Inspection}
	if bp, ok := quickPresetByID(p.Base); ok && bp.Pick == "location" && len(p.LocationIDs) == 1 {
		sel.LocationID = p.LocationIDs[0]
	}
	return sel
}

func presetOrigin(o *BundleOrigin, p BundlePreset, scheduled bool) *BundleOrigin {
	o.SavedPresetID, o.SavedName, o.Scheduled = p.ID, p.Name, scheduled
	if o.PresetTitle == "Custom" {
		o.PresetTitle = ""
	}
	return o
}

func (s *Server) handlePresetPreview(w http.ResponseWriter, r *http.Request, pp params, a *authCtx) *apiError {
	p, e := s.presetFor(a, pp["id"], false)
	if e != nil {
		return e
	}
	req, origin, note, e := s.quickRequest(a, presetSelection(p), false)
	if e != nil {
		return e
	}
	sum, e := s.quickSummarise(a, req, presetOrigin(origin, p, false), note)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, sum)
	return nil
}

func (s *Server) handlePresetRun(w http.ResponseWriter, r *http.Request, pp params, a *authCtx) *apiError {
	if e := s.intakeOpen(w); e != nil {
		return e
	}
	p, e := s.presetFor(a, pp["id"], false)
	if e != nil {
		return e
	}
	req, origin, _, e := s.quickRequest(a, presetSelection(p), false)
	if e != nil {
		return e
	}
	b, e := s.createBundle(w, a, req, presetOrigin(origin, p, false))
	if e != nil {
		return e
	}
	_, _ = s.repo.UpdateBundlePreset(a.Org.ID, p.ID, func(x *BundlePreset) error { x.LastBundle = b.ID; return nil })
	writeJSON(w, http.StatusAccepted, map[string]any{"id": b.ID, "status": b.Status, "total": b.Total, "not_rendered": len(b.Skipped), "origin": b.Origin})
	return nil
}

// ---------- schedule ----------

// runQuickSchedules makes one pass over every scheduled preset. For each,
// the target is the last closed month; once the schedule day has come, it
// creates at most one bundle per preset and period. A bundle already
// created for the preset and period (found in the run log or among the
// org's bundles, e.g. after a restart between creating and recording) is
// never created again.
func (s *Server) runQuickSchedules() {
	s.quick.mu.Lock()
	defer s.quick.mu.Unlock()
	now := s.now()
	period := lastClosedMonth(now)
	list, err := s.repo.ListBundlePresets("*")
	if err != nil {
		log.Printf("platform: presets: %v", err)
		return
	}
	for _, p := range list {
		if p.Schedule == nil || !p.Schedule.Monthly || now.Day() < p.Schedule.Day {
			continue
		}
		if presetRunFor(p, period).State == "started" {
			continue
		}
		s.runScheduledPreset(p, period)
	}
}

func presetRunFor(p BundlePreset, period string) PresetRun {
	for _, r := range p.Runs {
		if r.Period == period {
			return r
		}
	}
	return PresetRun{}
}

// scheduledBundleFor finds a bundle already created by the schedule.
func (s *Server) scheduledBundleFor(orgID, presetID, period string) string {
	bs, err := s.repo.ListBundles(orgID)
	if err != nil {
		return ""
	}
	for _, b := range bs {
		if b.Origin != nil && b.Origin.Scheduled && b.Origin.SavedPresetID == presetID && b.Request.PeriodTo == period {
			return b.ID
		}
	}
	return ""
}

func (s *Server) runScheduledPreset(p BundlePreset, period string) {
	record := func(r PresetRun) {
		_, err := s.repo.UpdateBundlePreset(p.OrgID, p.ID, func(x *BundlePreset) error {
			for i := range x.Runs {
				if x.Runs[i].Period == period {
					r.Notified = r.Notified || x.Runs[i].Notified
					x.Runs[i] = r
					if r.BundleID != "" {
						x.LastBundle = r.BundleID
					}
					return nil
				}
			}
			x.Runs = append(x.Runs, r)
			if r.BundleID != "" {
				x.LastBundle = r.BundleID
			}
			return nil
		})
		if err != nil && !errors.Is(err, ErrNotFound) {
			log.Printf("platform: preset %s: %v", p.ID, err)
		}
	}
	now := s.now()
	if id := s.scheduledBundleFor(p.OrgID, p.ID, period); id != "" {
		record(PresetRun{Period: period, State: "started", BundleID: id, At: now})
		return
	}
	wait := func(reason string) {
		prev := presetRunFor(p, period)
		r := PresetRun{Period: period, State: "waiting", Reason: reason, At: now, Notified: prev.Notified}
		if !prev.Notified {
			s.notify(p.OrgID, "system", fmt.Sprintf("Scheduled pack %q for %s is waiting", p.Name, periodWords(period)), reason, "/records/workspace/runs/new/documents")
			r.Notified = true
		}
		record(r)
	}
	a, why := s.presetActor(p)
	if a == nil {
		wait(why)
		return
	}
	req, origin, _, e := s.quickRequest(a, presetSelection(p), true)
	if e == nil && req.PeriodTo != period {
		e = errf(http.StatusUnprocessableEntity, "no_data_for_period", "no data for %s yet", periodWords(period))
	}
	if e != nil {
		wait(e.Msg)
		return
	}
	b, e := s.createBundle(nil, a, req, presetOrigin(origin, p, true))
	if e != nil {
		wait(e.Msg)
		return
	}
	record(PresetRun{Period: period, State: "started", BundleID: b.ID, At: now})
}

// presetActor is the preset owner's authority, or why there is none.
func (s *Server) presetActor(p BundlePreset) (*authCtx, string) {
	u, err := s.repo.UserByID(p.OwnerID)
	if err != nil || u.OrgID != p.OrgID {
		return nil, "The preset's owner is no longer a member; ask an administrator to save it again under another person."
	}
	o, err := s.repo.Org(p.OrgID)
	if err != nil {
		return nil, "The organisation could not be read."
	}
	a := newAuthCtx(u, o, Session{})
	if !a.can("output.create") {
		return nil, "The preset's owner can no longer generate outputs."
	}
	return a, ""
}

// quickBundleFinished notifies when a scheduled bundle is ready.
func (s *Server) quickBundleFinished(b Bundle) {
	x, err := s.repo.Bundle(b.OrgID, b.ID)
	if err != nil || x.Origin == nil {
		return
	}
	if x.Origin.Background {
		s.packDelivered(x) // owner duration rule: Downloads, notification, e-mail outbox (bundle_packs.go)
	}
	if !x.Origin.Scheduled {
		return
	}
	blocked := 0
	for _, it := range x.Items {
		if it.Blocked != "" {
			blocked++
		}
	}
	body := fmt.Sprintf("%d of %d registers generated", x.Done, x.Total)
	if blocked > 0 {
		body += fmt.Sprintf("; %d blocked (see the README)", blocked)
	}
	s.notify(x.OrgID, "system", fmt.Sprintf("Scheduled pack %q for %s is ready", x.Origin.SavedName, periodWords(x.Request.PeriodTo)), body,
		"/records/workspace/runs/"+x.ID+"/preview")
}
