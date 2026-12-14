package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// A short note after a register is produced or downloaded. It is kept with
// the organisation and, for a client organisation, also opened on the Karma
// service queue. It is not a filing and it does not change the register.

func (s *Server) registerFeedbackRoutes() {
	rt := s.router
	rt.addCap("POST", "/output-feedback", "output.read", s.handlePostFeedback)
	rt.addCap("GET", "/output-feedback", "organization.read", s.handleListFeedback)
}

type outputNote struct {
	ID       string    `json:"id"`
	OrgID    string    `json:"org_id"`
	BundleID string    `json:"bundle_id,omitempty"`
	Moment   string    `json:"moment"`
	Useful   string    `json:"useful"`
	Note     string    `json:"note,omitempty"`
	ByName   string    `json:"by_name"`
	At       time.Time `json:"at"`
	Queued   bool      `json:"queued"`
}

var feedbackMu sync.Mutex

func (s *Server) feedbackPath(orgID string) string {
	return filepath.Join(s.cfg.DataDir, "feedback", orgID+".json")
}

func (s *Server) readFeedback(orgID string) []outputNote {
	if pool := s.tenantDocPool(); pool != nil {
		b, ok, err := tenantDocGet(context.Background(), pool, orgID, docFeedback, "list", s.feedbackPath(orgID))
		if err != nil || !ok {
			return nil
		}
		var list []outputNote
		_ = json.Unmarshal(b, &list)
		return list
	}
	b, err := os.ReadFile(s.feedbackPath(orgID))
	if err != nil {
		return nil
	}
	var list []outputNote
	_ = json.Unmarshal(b, &list)
	return list
}

func (s *Server) writeFeedback(orgID string, list []outputNote) error {
	dir := filepath.Join(s.cfg.DataDir, "feedback")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.feedbackPath(orgID), b, 0o640)
}

func (s *Server) handlePostFeedback(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		BundleID string `json:"bundle_id"`
		Moment   string `json:"moment"`
		Useful   string `json:"useful"`
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Moment != "produced" && in.Moment != "downloaded" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "say whether this is after the register was produced or after it was downloaded")
	}
	if in.Useful != "yes" && in.Useful != "change" {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "say whether the register came out right")
	}
	note := strings.TrimSpace(in.Note)
	if in.Useful == "change" && len([]rune(note)) < 10 {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "say what should change, in at least 10 characters")
	}
	if len([]rune(note)) > 1000 {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "keep the note to 1000 characters")
	}
	bundleID := strings.TrimSpace(in.BundleID)
	if bundleID != "" {
		if _, err := s.repo.Bundle(a.Org.ID, bundleID); err != nil {
			return errf(http.StatusUnprocessableEntity, "validation_failed", "that register run was not found")
		}
	}
	item := outputNote{ID: newID("fb_"), OrgID: a.Org.ID, BundleID: bundleID, Moment: in.Moment, Useful: in.Useful, Note: note, ByName: svcDisplayName(a.User), At: s.now()}
	if a.Org.Kind != "karma" && a.Org.Kind != "platform" {
		if karma, ok := s.svcKarmaOrgFor(a.Org.ID); ok {
			title := "Register feedback"
			if in.Useful == "yes" {
				title = "Register feedback: came out right"
			} else {
				title = "Register feedback: needs a change"
			}
			body := note
			if body == "" {
				body = "The register came out right. No further note."
			}
			now := s.now()
			c := ServiceCase{ID: newID("svc_"), ClientOrgID: a.Org.ID, ClientOrgName: a.Org.Name, KarmaOrgID: karma.ID, Type: "register_feedback", Title: title,
				Notes: body, Subject: CaseSubject{BundleID: bundleID}, Status: "new", Priority: "low", DueAt: now.Add(casePriorities["low"]),
				CreatedByID: a.User.ID, CreatedByName: item.ByName, CreatedAt: now, UpdatedAt: now,
				Timeline: []CaseEvent{}, Handoffs: []CaseHandoff{}, Attachments: []CaseAttachment{}}
			_ = svcAppendEvent(&c, s.svcEvent(a, "client", "created", item.ByName+" sent feedback after a register was "+in.Moment+".", false))
			if _, err := s.repo.CreateCase(c); err == nil {
				item.Queued = true
			}
		}
	}
	if pool := s.tenantDocPool(); pool != nil { // shared by every replica, appended under the row lock
		err := tenantDocUpdate(r.Context(), pool, a.Org.ID, docFeedback, "list", s.feedbackPath(a.Org.ID), func(cur []byte) ([]byte, error) {
			var list []outputNote
			if len(cur) > 0 {
				if err := json.Unmarshal(cur, &list); err != nil {
					return nil, err
				}
			}
			return json.Marshal(append(list, item))
		})
		if err != nil {
			return errf(http.StatusInternalServerError, "store_failed", "the feedback could not be saved")
		}
		writeJSON(w, http.StatusCreated, item)
		return nil
	}
	feedbackMu.Lock()
	defer feedbackMu.Unlock()
	list := append(s.readFeedback(a.Org.ID), item)
	if err := s.writeFeedback(a.Org.ID, list); err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "the feedback could not be saved")
	}
	writeJSON(w, http.StatusCreated, item)
	return nil
}

func (s *Server) handleListFeedback(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	feedbackMu.Lock()
	list := s.readFeedback(a.Org.ID)
	feedbackMu.Unlock()
	if len(list) > 50 {
		list = list[len(list)-50:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
	return nil
}
