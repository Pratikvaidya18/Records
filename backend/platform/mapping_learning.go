// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// Learned synonyms (workstream S, owner requirement on automatic learning).
//
// When a file is converted, every column the user decided by hand becomes
// an org synonym automatically, so the same header maps itself next time:
// a column no source matched, an ambiguous or conflicting one, a proposal
// the user overrode, or a column the user left unused on purpose ("ignore").
// Learned synonyms sit with the organisation's own synonyms in the
// precedence (below a saved template, above the dictionaries) and stay
// editable: edit, forget (delete), and a history of every choice.
//
//   - Confirming the same field again raises the confidence (0.85 + 0.03 per
//     confirmation, capped at 0.95, below a saved template's 0.97).
//   - A different field chosen after the learned proposal was shown switches
//     the leading field; the history keeps the old one.
//   - A different field chosen without seeing the learned proposal (two
//     files staged before the first was converted) within the conflict
//     window makes the synonym ambiguous: the user is asked next time.
//
// Scope: the organisation, and for a consultant working in a client the
// client entity, so one client's choices never lead another client's
// mapping (R06.06; coordinated with B in CONTRACTS_PHASE2.md).
//
// Promotion is governed: a label-to-field pair learned by at least the
// threshold number of different organisations becomes a candidate for the
// shared Records header dictionary. A platform reviewer approves or rejects
// it; only then does it reach any other tenant, as a records-dictionary
// proposal with provenance "promoted from tenant usage, reviewed by …".
// The queue shows only the label, field and organisation count, never
// values or organisation names.

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	learnBaseConfidence = 0.85
	learnStepConfidence = 0.03
	learnMaxConfidence  = 0.95
	learnDefaultMinOrgs = 3
	learnDefaultWindow  = 30 // days
)

// learningSettings are read in one place so the settings registry
// (workstream K) can take them over; until then deployment defaults apply,
// overridable by RECORDS_SYNONYM_PROMOTION_MIN_ORGS and
// RECORDS_SYNONYM_CONFLICT_WINDOW_DAYS.
type learningSettings struct {
	PromotionMinOrgs   int    `json:"promotion_min_orgs"`
	ConflictWindowDays int    `json:"conflict_window_days"`
	Source             string `json:"source"`
}

func (s *Server) learningSettings() learningSettings {
	env := func(k string, def, lo, hi int) int {
		if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(k))); err == nil && v >= lo && v <= hi {
			return v
		}
		return def
	}
	set := learningSettings{
		PromotionMinOrgs:   env("RECORDS_SYNONYM_PROMOTION_MIN_ORGS", learnDefaultMinOrgs, 2, 1000),
		ConflictWindowDays: env("RECORDS_SYNONYM_CONFLICT_WINDOW_DAYS", learnDefaultWindow, 0, 365),
		Source:             "deployment defaults (moves to the settings registry, workstream K)",
	}
	a := s.settingIfSet("", "mapping.promotion_min_orgs", &set.PromotionMinOrgs) // workstream K (settings.go)
	if s.settingIfSet("", "mapping.conflict_window_days", &set.ConflictWindowDays) || a {
		set.Source = "settings registry (Settings and decisions)"
	}
	return set
}

// LearningSettingsSchema is the registerable schema of learningSettings.
func LearningSettingsSchema() []AlertsSettingSpec {
	return []AlertsSettingSpec{
		{Key: "promotion_min_orgs", Label: "Organisations needed before a learned synonym is proposed for the shared dictionary", Type: "int", Default: learnDefaultMinOrgs, Min: 2, Max: 1000},
		{Key: "conflict_window_days", Label: "Days within which two different choices for one header make it ambiguous", Type: "int", Default: learnDefaultWindow, Min: 0, Max: 365},
	}
}

// synonymScope is the client entity a consultant is working in, else "".
func (s *Server) synonymScope(a *authCtx) string {
	if a.Org.Kind == "consultant" && a.activeEntity != nil && a.activeEntity.Kind == "client" {
		return a.activeEntity.ID
	}
	return ""
}

// scopedSynonyms is the org's synonyms that apply in the caller's scope by
// label: a client-scoped one wins over an organisation-wide one.
func (s *Server) scopedSynonyms(a *authCtx) map[string]Synonym {
	list, _ := s.repo.ListSynonyms(a.Org.ID)
	scope := s.synonymScope(a)
	out := map[string]Synonym{}
	for _, x := range list {
		if x.Origin == "promoted" || x.Origin == "promotion_rejected" {
			continue
		}
		if x.EntityID != "" && x.EntityID != scope {
			continue
		}
		if prev, ok := out[x.Label]; ok && prev.EntityID != "" {
			continue
		}
		out[x.Label] = x
	}
	return out
}

func learnedConfidence(n int) float64 {
	c := learnBaseConfidence + learnStepConfidence*float64(max(n-1, 0))
	if c > learnMaxConfidence {
		c = learnMaxConfidence
	}
	return c
}

// proposeFromSynonym fills a proposal from an org synonym (manual or learned).
func proposeFromSynonym(p *mapProposal, x Synonym, names map[string]string) {
	p.Source, p.Synonym = "synonym", x.ID
	if x.Origin != "learned" {
		p.Target, p.Confidence, p.Status = x.Target, 0.9, "proposed"
		p.Rationale = "Your organisation's synonym “" + x.Label + "” → " + x.Target + " (added by " + names[x.CreatedBy] + ")."
		return
	}
	who, when := names[x.LastConfirmedBy], ""
	if x.LastConfirmedAt != nil {
		when = ", " + x.LastConfirmedAt.Format("2 Jan")
	}
	times := "once"
	if x.Confirmations > 1 {
		times = strconv.Itoa(x.Confirmations) + " times"
	}
	learned := "Learned from your earlier choice (" + who + when + "; confirmed " + times + ")"
	switch {
	case x.Status == "ambiguous":
		p.Status, p.Confidence, p.Target, p.Candidates = "ambiguous", 0, "", append([]string{}, x.Candidates...)
		p.Rationale = "Your earlier choices for “" + x.Label + "” disagree; choose the field. You can edit or forget this learned mapping."
	case x.Ignore:
		p.Status, p.Confidence, p.Target = "unused", x.Confidence, ""
		p.Rationale = learned + ": leave this column unused. You can edit or forget this learned mapping."
	default:
		p.Target, p.Status, p.Confidence = x.Target, "proposed", x.Confidence
		p.Rationale = learned + ". You can accept it, edit it or forget it."
	}
}

// learnedItem reports one learning outcome to the client.
type learnedItem struct {
	Header string `json:"header"`
	Label  string `json:"label"`
	Target string `json:"target"`
	Ignore bool   `json:"ignore,omitempty"`
	Action string `json:"action"` // created | confirmed | switched | ambiguous | resolved
	ID     string `json:"synonym_id"`
}

// learnFromFiles records the hand-made decisions of converted files. It is
// called before the staged cells are released, and never fails a convert.
func (s *Server) learnFromFiles(a *authCtx, files []mapFile) []learnedItem {
	out := []learnedItem{}
	for _, f := range files {
		v, e := s.mappingView(a, f.ms, f.ms.TemplateID)
		if e != nil {
			continue
		}
		props, _ := v["columns"].([]mapProposal)
		chosen := map[string]string{}
		for t, h := range f.srcOf {
			chosen[h] = t
		}
		for _, p := range props {
			target, mapped := chosen[p.Header]
			ignore := f.unused[p.Header]
			if !mapped && !ignore || p.Source == "template" {
				continue
			}
			sawSynonym := p.Source == "synonym"
			if !sawSynonym && (mapped && p.Status == "proposed" && p.Target == target || ignore && p.Status == "unused") {
				continue // accepted a dictionary or canonical proposal: nothing to learn
			}
			if it, ok := s.learnChoice(a, f.ms, p, target, ignore, sawSynonym); ok {
				out = append(out, it)
			}
		}
	}
	return out
}

func (s *Server) learnChoice(a *authCtx, ms MappingSession, p mapProposal, target string, ignore, sawSynonym bool) (learnedItem, bool) {
	sessionID := ms.ID
	label := mapLabel(p.Header)
	if label == "" || len(label) > 120 {
		return learnedItem{}, false
	}
	now := s.now()
	choice := SynonymChoice{Target: target, Ignore: ignore, By: a.User.ID, At: now, Session: sessionID, Via: "convert"}
	item := learnedItem{Header: p.Header, Label: label, Target: target, Ignore: ignore}
	x, exists := s.scopedSynonyms(a)[label]
	if exists && x.EntityID != s.synonymScope(a) && s.synonymScope(a) != "" {
		exists = false // an org-wide synonym is not changed from inside one client
	}
	// The learned proposal counts as seen only if it existed when the file
	// was staged; a choice made in a file staged earlier is an independent one.
	if exists && sawSynonym && len(x.History) > 0 && !x.History[len(x.History)-1].At.Before(ms.CreatedAt) {
		sawSynonym = false
	}
	same := exists && x.Ignore == ignore && x.Target == target
	switch {
	case !exists:
		x = Synonym{ID: newID("syn_"), OrgID: a.Org.ID, Label: label, Target: target, Ignore: ignore, CreatedBy: a.User.ID, CreatedAt: now,
			Sharing: "private", Origin: "learned", EntityID: s.synonymScope(a), Confirmations: 1, Confidence: learnBaseConfidence,
			Provenance: "learned from " + s.memberNames(a.Org.ID)[a.User.ID] + " on " + now.Format("2006-01-02") + ", session " + sessionID}
		item.Action = "created"
	case x.Status == "ambiguous":
		if !sawSynonym {
			x.Candidates = appendUnique(x.Candidates, target)
			item.Action = "ambiguous"
		} else {
			x.Status, x.Candidates, x.Target, x.Ignore, x.Confirmations = "", nil, target, ignore, 1
			item.Action = "resolved"
		}
	case same:
		x.Confirmations++
		item.Action = "confirmed"
	case sawSynonym || !s.withinWindow(x, now):
		x.Target, x.Ignore, x.Confirmations = target, ignore, 1
		item.Action = "switched"
	default:
		x.Status = "ambiguous"
		x.Candidates = nil
		for _, t := range []string{x.Target, target} {
			if t != "" {
				x.Candidates = appendUnique(x.Candidates, t)
			}
		}
		item.Action = "ambiguous"
	}
	x.History = append(x.History, choice)
	x.Confidence = learnedConfidence(x.Confirmations)
	x.LastConfirmedBy, x.LastConfirmedAt = a.User.ID, &now
	if err := s.repo.PutSynonym(x); err != nil {
		return learnedItem{}, false
	}
	item.ID = x.ID
	return item, true
}

// withinWindow reports whether the synonym's latest choice is recent enough
// for a different, unseen choice to count as a conflict.
func (s *Server) withinWindow(x Synonym, now time.Time) bool {
	if len(x.History) == 0 {
		return false
	}
	last := x.History[len(x.History)-1].At
	return now.Sub(last) <= time.Duration(s.learningSettings().ConflictWindowDays)*24*time.Hour
}

func appendUnique(list []string, v string) []string {
	if v == "" || contains(list, v) {
		return list
	}
	return append(list, v)
}

// learnedSummary is the convert response's account of what was learned.
func learnedSummary(items []learnedItem) map[string]any {
	news := 0
	for _, it := range items {
		if it.Action == "created" || it.Action == "switched" || it.Action == "resolved" {
			news++
		}
	}
	note := ""
	if news > 0 {
		note = "Saved " + strconv.Itoa(news) + " new mapping(s) for next time — review them on the synonyms tab."
	}
	return map[string]any{"new": news, "items": items, "note": note}
}

// ---------- edit and history ----------

func (s *Server) handleUpdateSynonym(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Target string `json:"target"`
		Ignore bool   `json:"ignore"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Ignore {
		req.Target = ""
	} else if _, ok := targetIndex[req.Target]; !ok {
		return errf(http.StatusBadRequest, "invalid_target", "unknown field %q", req.Target)
	}
	list, err := s.repo.ListSynonyms(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	scope := s.synonymScope(a)
	for _, x := range list {
		if x.ID != p["id"] || x.EntityID != "" && x.EntityID != scope {
			continue
		}
		now := s.now()
		x.History = append(x.History, SynonymChoice{Target: req.Target, Ignore: req.Ignore, By: a.User.ID, At: now, Via: "edit"})
		x.Target, x.Ignore, x.Status, x.Candidates = req.Target, req.Ignore, "", nil
		if x.Origin == "learned" {
			x.Confirmations, x.Confidence = 1, learnBaseConfidence
			x.LastConfirmedBy, x.LastConfirmedAt = a.User.ID, &now
		}
		if err := s.repo.PutSynonym(x); err != nil {
			return repoErr(err)
		}
		writeJSON(w, http.StatusOK, s.synonymView(x, s.memberNames(a.Org.ID)))
		return nil
	}
	return errNotFoundAPI
}

func synonymHistoryView(x Synonym, names map[string]string) []map[string]any {
	out := []map[string]any{}
	for _, h := range x.History {
		out = append(out, map[string]any{"target": h.Target, "ignore": h.Ignore, "by_name": names[h.By], "at": h.At, "via": h.Via, "session": h.Session})
	}
	return out
}

// ---------- governed promotion ----------

type promotionCandidate struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Target   string `json:"target"`
	OrgCount int    `json:"org_count"`
	Eligible bool   `json:"eligible"`
}

func promotionID(label, target string) string {
	h := sha256.Sum256([]byte(label + "\x00" + target))
	return "hdc_" + hex.EncodeToString(h[:8])
}

// promotionCandidates aggregates learned (and submitted) synonyms across
// tenants by label and field; all=false keeps only eligible or submitted
// pairs. Only counts leave this function.
func (s *Server) promotionCandidates(all bool) ([]promotionCandidate, map[string]Synonym, *apiError) {
	syns, err := s.repo.ListAllSynonyms()
	if err != nil {
		return nil, nil, repoErr(err)
	}
	decided := map[string]Synonym{}
	orgs := map[string]map[string]bool{}
	meta := map[string][2]string{}
	submitted := map[string]bool{}
	for _, x := range syns {
		id := promotionID(x.Label, x.Target)
		if x.Origin == "promoted" || x.Origin == "promotion_rejected" {
			decided[id] = x
			continue
		}
		if x.Ignore || x.Status == "ambiguous" || x.Target == "" || x.Origin != "learned" && x.Sharing != "submitted_for_review" {
			continue
		}
		if o, err := s.repo.Org(x.OrgID); err == nil && (o.Kind == "platform" || o.Kind == "karma") {
			continue
		}
		if orgs[id] == nil {
			orgs[id] = map[string]bool{}
		}
		orgs[id][x.OrgID] = true
		meta[id] = [2]string{x.Label, x.Target}
		submitted[id] = submitted[id] || x.Sharing == "submitted_for_review"
	}
	min := s.learningSettings().PromotionMinOrgs
	out := []promotionCandidate{}
	for id, set := range orgs {
		if _, done := decided[id]; done {
			continue
		}
		m := meta[id]
		if i, ok := recordsDict.byLabel[m[0]]; ok && !recordsDict.entries[i].Ambiguous && recordsDict.entries[i].Target == m[1] {
			continue // already in the dictionary
		}
		if len(set) < min && !submitted[id] && !all {
			continue
		}
		out = append(out, promotionCandidate{ID: id, Label: m[0], Target: m[1], OrgCount: len(set), Eligible: len(set) >= min})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].OrgCount != out[j].OrgCount {
			return out[i].OrgCount > out[j].OrgCount
		}
		return out[i].Label < out[j].Label
	})
	return out, decided, nil
}

func (s *Server) handleListPromotionCandidates(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if a.Org.Kind != "platform" {
		return errForbidden("configuration.read")
	}
	list, decided, e := s.promotionCandidates(false)
	if e != nil {
		return e
	}
	names := s.memberNames(a.Org.ID)
	done := []map[string]any{}
	for _, x := range decided {
		done = append(done, map[string]any{"id": promotionID(x.Label, x.Target), "label": x.Label, "target": x.Target, "decision": x.Origin,
			"reviewed_by_name": names[x.CreatedBy], "reviewed_at": x.CreatedAt, "provenance": x.Provenance})
	}
	sort.Slice(done, func(i, j int) bool { return done[i]["label"].(string) < done[j]["label"].(string) })
	writeJSON(w, http.StatusOK, map[string]any{"candidates": list, "decided": done, "settings": s.learningSettings(),
		"note": "Only the header label, the field and the number of organisations are shown; never values or organisation names. Approved pairs join the shared Records header dictionary."})
	return nil
}

func (s *Server) handleDecidePromotion(approve bool) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		if a.Org.Kind != "platform" {
			return errForbidden("release.review")
		}
		list, decided, e := s.promotionCandidates(true) // the threshold is checked below, with its reason
		if e != nil {
			return e
		}
		if _, ok := decided[p["id"]]; ok {
			return errf(http.StatusConflict, "already_decided", "this candidate was already decided")
		}
		for _, c := range list {
			if c.ID != p["id"] {
				continue
			}
			if approve && !c.Eligible {
				return errf(http.StatusConflict, "below_threshold", "learned by %d organisation(s); %d are needed before it can be promoted", c.OrgCount, s.learningSettings().PromotionMinOrgs)
			}
			name := s.memberNames(a.Org.ID)[a.User.ID]
			x := Synonym{ID: newID("syn_"), OrgID: a.Org.ID, Label: c.Label, Target: c.Target, CreatedBy: a.User.ID, CreatedAt: s.now(), Sharing: "published"}
			if approve {
				x.Origin, x.Provenance = "promoted", "promoted from tenant usage, reviewed by "+name
			} else {
				x.Origin, x.Provenance, x.Sharing = "promotion_rejected", "rejected by "+name, "private"
			}
			if err := s.repo.PutSynonym(x); err != nil {
				return repoErr(err)
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": c.ID, "label": c.Label, "target": c.Target, "decision": x.Origin, "provenance": x.Provenance})
			return nil
		}
		return errNotFoundAPI
	}
}

// promotedIndex is the reviewed, promoted pairs by label (records
// dictionary source). A label promoted to two fields is ambiguous.
func (s *Server) promotedIndex() map[string]recordsDictMatch {
	all, err := s.repo.ListAllSynonyms()
	out := map[string]recordsDictMatch{}
	if err != nil {
		return out
	}
	for _, x := range all {
		if x.Origin != "promoted" {
			continue
		}
		if m, ok := out[x.Label]; ok {
			m.Ambiguous = true
			m.Candidates = appendUnique(appendUnique(m.Candidates, m.Entry.Target), x.Target)
			out[x.Label] = m
			continue
		}
		out[x.Label] = recordsDictMatch{Entry: recordsDictEntry{Label: x.Label, Display: x.Label, Target: x.Target, Concept: "promoted",
			Kind: "other", Lang: "en", Script: "Latn", Confidence: "MEDIUM", Basis: x.Provenance, Note: "Promoted from tenant usage after review (" + x.Provenance + ")."}}
	}
	return out
}
