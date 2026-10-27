// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Advisory narrative drafts (RUN10, D-026). The self-hosted model drafts a
// plain-language summary of an advisory report strictly from its computed
// finding paragraphs: number, title, statute, severity, counts, the legal
// provision cited and the recommendation. No employee names or codes are
// sent. A draft that quotes a number or a paragraph the findings do not
// contain is discarded. A kept draft is labelled "AI draft, review before
// issue" and appears in the report (JSON and PDF) only after a person with
// advisory.request accepts it for that exact data snapshot and audience.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"interim-registers/aisvc"
)

const (
	aiDraftLabel    = "AI draft, review before issue"
	aiAcceptedLabel = "Plain-language summary drafted by the self-hosted AI model from the findings in this report and accepted by %s on %s. The findings, citations and recommendations below remain the authoritative text."
	aiDraftKeep     = 50 // drafts kept per organisation
)

// AIAdvisoryDraft is one drafted summary and its review state.
type AIAdvisoryDraft struct {
	ID           string           `json:"id"`
	OrgID        string           `json:"-"`
	DatasetID    string           `json:"dataset_id"`
	Period       string           `json:"period"`
	Audience     string           `json:"audience"`
	SnapshotHash string           `json:"data_snapshot_hash"`
	Summary      string           `json:"summary"`
	Paragraphs   []aiDraftPara    `json:"paragraphs"`
	Status       string           `json:"status"` // draft | accepted | discarded | superseded
	Label        string           `json:"label"`
	Model        string           `json:"model"`
	CreatedBy    string           `json:"created_by"`
	CreatedAt    time.Time        `json:"created_at"`
	DecidedBy    string           `json:"decided_by,omitempty"`
	DecidedAt    *time.Time       `json:"decided_at,omitempty"`
	Note         string           `json:"note,omitempty"`
	Timing       map[string]int64 `json:"timing_ms,omitempty"`
}

type aiDraftPara struct {
	Para     string           `json:"para"`
	Text     string           `json:"text"`
	Citation advisoryCitation `json:"citation"`
}

// ---------- store (DataDir/ai/<org>/advisory_drafts.json) ----------

var aiDraftMu sync.Mutex

func (s *Server) aiDraftPath(orgID string) string {
	return filepath.Join(s.cfg.DataDir, "ai", safeFileComponent(orgID), "advisory_drafts.json")
}

func safeFileComponent(id string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, id)
}

func (s *Server) aiDraftsLoad(orgID string) []AIAdvisoryDraft {
	b, err := os.ReadFile(s.aiDraftPath(orgID)) // #nosec G304 -- path built from a sanitised org id under DataDir
	if err != nil {
		return nil
	}
	var out []AIAdvisoryDraft
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

func (s *Server) aiDraftsUpdate(orgID string, fn func([]AIAdvisoryDraft) ([]AIAdvisoryDraft, error)) error {
	aiDraftMu.Lock()
	defer aiDraftMu.Unlock()
	list, err := fn(s.aiDraftsLoad(orgID))
	if err != nil {
		return err
	}
	if len(list) > aiDraftKeep {
		list = list[len(list)-aiDraftKeep:]
	}
	p := s.aiDraftPath(orgID)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return fmt.Errorf("ai drafts dir: %w", err)
	}
	b, err := json.Marshal(list)
	if err != nil {
		return fmt.Errorf("encode ai drafts: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("write ai drafts: %w", err)
	}
	return os.Rename(tmp, p)
}

// aiAcceptedNarrative is the accepted summary for a report, if any.
func (s *Server) aiAcceptedNarrative(orgID, snapshot, audience string) map[string]any {
	for _, d := range s.aiDraftsLoad(orgID) {
		if d.Status == "accepted" && d.SnapshotHash == snapshot && d.Audience == audience && d.DecidedAt != nil {
			return map[string]any{"id": d.ID, "summary": d.Summary, "paragraphs": d.Paragraphs, "model": d.Model,
				"label": fmt.Sprintf(aiAcceptedLabel, d.DecidedBy, d.DecidedAt.Format("02-01-2006")), "accepted_by": d.DecidedBy}
		}
	}
	return nil
}

// ---------- facts sent to the model ----------

type aiAdvisoryFact struct {
	Para           string `json:"para"`
	Title          string `json:"title"`
	Statute        string `json:"statute"`
	Severity       string `json:"severity"`
	Rating         string `json:"rating"`
	Findings       int    `json:"findings"`
	Employees      int    `json:"employees_affected"`
	Locations      int    `json:"locations"`
	Provision      string `json:"provision"`
	Recommendation string `json:"recommendation"`
	citation       advisoryCitation
}

func aiAdvisoryFacts(rep *advisoryReport) ([]aiAdvisoryFact, string) {
	var facts []aiAdvisoryFact
	for _, g := range rep.Groups {
		for _, p := range g.Paras {
			facts = append(facts, aiAdvisoryFact{Para: p.No, Title: p.Title, Statute: p.Statute, Severity: p.Severity, Rating: p.RAG,
				Findings: p.Count, Employees: p.Employees, Locations: len(p.Locations),
				Provision:      strings.TrimSpace(p.Provision.Act + " " + p.Provision.Section),
				Recommendation: truncate(p.Recommendation, 240), citation: p.Provision.Citation})
		}
	}
	sort.SliceStable(facts, func(i, j int) bool { return severityRank(facts[i].Severity) < severityRank(facts[j].Severity) })
	if len(facts) > 10 {
		facts = facts[:10]
	}
	head := fmt.Sprintf("Report for wage period %s, regime %s, plan tier %s. Overall rating %s. Findings by rating: red %d, amber %d, green %d.",
		rep.Period, rep.Regime, rep.Tier, rep.Summary.RAG, rep.Summary.RAGCounts["R"], rep.Summary.RAGCounts["A"], rep.Summary.RAGCounts["G"])
	return facts, head
}

func (s *Server) handleAIAdvisoryDraft(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rep, e := s.buildAdvisory(a, r)
	if e != nil {
		return e
	}
	facts, head := aiAdvisoryFacts(rep)
	if len(facts) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_findings", "this report has no finding paragraphs to summarise")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	d, err := s.aiDraftAdvisory(ctx, a, rep, facts, head)
	var ae *aisvc.Error
	if errors.As(err, &ae) {
		return &apiError{Status: ae.Status, Code: ae.Code, Msg: ae.Msg}
	}
	if err != nil {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "ai_draft_rejected", Msg: err.Error(), Extra: map[string]any{"fallback": "write the summary yourself"}}
	}
	d.DatasetID, d.Period = r.URL.Query().Get("dataset_id"), rep.Period
	if err := s.aiDraftsUpdate(a.Org.ID, func(l []AIAdvisoryDraft) ([]AIAdvisoryDraft, error) { return append(l, d), nil }); err != nil {
		return errf(http.StatusInternalServerError, "storage", "the draft could not be saved")
	}
	writeJSON(w, http.StatusCreated, d)
	return nil
}

// aiDraftAdvisory asks the AI service for a summary of the finding
// paragraphs (Records calls the service like any other module).
func (s *Server) aiDraftAdvisory(ctx context.Context, a *authCtx, rep *advisoryReport, facts []aiAdvisoryFact, head string) (AIAdvisoryDraft, error) {
	req := aisvc.SummaryRequest{Context: head, MaxWords: 80,
		Audience: map[string]string{"payroll": "a payroll processor", "compliance": "a compliance executive", "management": "company management"}[rep.Audience]}
	byNo := map[string]aiAdvisoryFact{}
	for _, f := range facts {
		byNo[f.Para] = f
		req.Facts = append(req.Facts, aisvc.Fact{ID: f.Para,
			Text: fmt.Sprintf("%s (%s, severity %s, rating %s): %d finding(s), %d employee(s), %d location(s). Provision: %s. Recommendation: %s",
				f.Title, f.Statute, f.Severity, f.Rating, f.Findings, f.Employees, f.Locations, f.Provision, f.Recommendation),
			Citation: aisvc.Citation{ID: f.Para, Kind: "rule", Title: f.citation.LegalRef, Ref: f.citation.RuleID, Href: f.citation.Link}})
	}
	res, err := s.aiService().Summarise(aiWithCaller(ctx, a), req)
	if err != nil {
		var ae *aisvc.Error
		if errors.As(err, &ae) {
			return AIAdvisoryDraft{}, err
		}
		return AIAdvisoryDraft{}, fmt.Errorf("the AI service is not reachable; write the summary yourself")
	}
	if res.Status != "ok" {
		why := "the AI draft was unusable"
		if len(res.Reasons) > 0 {
			why = "the AI draft was not kept: " + res.Reasons[0]
		}
		return AIAdvisoryDraft{}, errors.New(why + "; try again or write the summary yourself")
	}
	d := AIAdvisoryDraft{ID: newID("aid_"), OrgID: a.Org.ID, Audience: rep.Audience, SnapshotHash: rep.SnapshotHash, Status: "draft", Label: aiDraftLabel,
		Model: res.Model, CreatedBy: a.User.Name, CreatedAt: s.now(), Timing: map[string]int64{"draft": res.LatencyMS}, Summary: res.Result.Summary}
	for _, p := range res.Result.Paragraphs {
		if f, ok := byNo[p.FactID]; ok {
			d.Paragraphs = append(d.Paragraphs, aiDraftPara{Para: p.FactID, Text: p.Text, Citation: f.citation})
		}
	}
	return d, nil
}

func (s *Server) handleAIAdvisoryList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	snap, aud := r.URL.Query().Get("snapshot"), r.URL.Query().Get("audience")
	out := []AIAdvisoryDraft{}
	list := s.aiDraftsLoad(a.Org.ID)
	for i := len(list) - 1; i >= 0; i-- {
		d := list[i]
		if (snap == "" || d.SnapshotHash == snap) && (aud == "" || d.Audience == aud) {
			out = append(out, d)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"drafts": out, "label": aiDraftLabel})
	return nil
}

// handleAIAdvisoryDecide accepts or discards a draft. Accepting it puts it
// in the report for its snapshot and audience and supersedes any earlier
// accepted draft there.
func (s *Server) handleAIAdvisoryDecide(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Decision != "accept" && in.Decision != "discard" {
		return errf(http.StatusBadRequest, "bad_decision", "decision must be accept or discard")
	}
	note, _ := cleanText(in.Note, 300)
	var out AIAdvisoryDraft
	var apiE *apiError
	err := s.aiDraftsUpdate(a.Org.ID, func(l []AIAdvisoryDraft) ([]AIAdvisoryDraft, error) {
		idx := -1
		for i := range l {
			if l[i].ID == p["id"] {
				idx = i
			}
		}
		if idx < 0 {
			apiE = errNotFoundAPI
			return l, nil
		}
		if l[idx].Status != "draft" {
			apiE = errf(http.StatusConflict, "already_decided", "this draft was already %s", l[idx].Status)
			return l, nil
		}
		now := s.now()
		if in.Decision == "accept" {
			for i := range l {
				if l[i].Status == "accepted" && l[i].SnapshotHash == l[idx].SnapshotHash && l[i].Audience == l[idx].Audience {
					l[i].Status = "superseded"
				}
			}
			l[idx].Status, l[idx].Label = "accepted", "AI-assisted summary, reviewed"
		} else {
			l[idx].Status = "discarded"
		}
		l[idx].DecidedBy, l[idx].DecidedAt, l[idx].Note = a.User.Name, &now, note
		out = l[idx]
		return l, nil
	})
	if apiE != nil {
		return apiE
	}
	if err != nil {
		return errf(http.StatusInternalServerError, "storage", "the decision could not be saved")
	}
	s.writeAudit(AuditEntry{Time: s.now(), RequestID: newID("req_"), OrgID: a.Org.ID, ActorID: a.User.ID, ActorRole: a.Role.ID, Method: "AI",
		Route: "(ai)/advisory/decision", Action: "ai.advisory." + in.Decision, SubjectID: out.ID, Detail: "snapshot=" + out.SnapshotHash, Status: http.StatusOK})
	writeJSON(w, http.StatusOK, out)
	return nil
}

// advSecAINarrative prints an accepted summary under the overall rating,
// with its label; nothing is printed for a draft.
func advSecAINarrative(l *advLayout, rep *advisoryReport) {
	n := rep.AINarrative
	if n == nil {
		return
	}
	label, _ := n["label"].(string)
	summary, _ := n["summary"].(string)
	l.para(label, "")
	l.para(summary, "")
	if ps, ok := n["paragraphs"].([]aiDraftPara); ok {
		for _, p := range ps {
			l.para(p.Para+": "+p.Text, "")
		}
	}
}
