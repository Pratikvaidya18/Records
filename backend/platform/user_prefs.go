// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Per-user preferences: small settings that belong to one person, not to an
// organisation. Today only the guided-tour progress (offered once on first
// sign-in; each tour taken or skipped), so the offer does not come back on
// another device. GET/PUT /me/preferences read and write the caller's own
// record only: there is no user id in the path and no way to name another
// user. The record is a metadata document (docstore.go), so it lives in
// DATA_DIR on the file store and in the documents table on PostgreSQL; its
// name carries the user's home organisation so row-level security applies.
//
//   preferences/<org id>/<user id>.json  {"tour": {...}, "updated_at": ...}

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const userPrefsMaxTours = 60

var (
	userPrefsIDRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,80}$`)
	userPrefsMu   sync.Mutex
)

// tourPrefs is the guided-tour progress of one user.
type tourPrefs struct {
	Offered bool              `json:"offered"`
	Tours   map[string]string `json:"tours"` // tour id → done | skipped
}

type userPrefs struct {
	Tour      tourPrefs  `json:"tour"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

func (s *Server) userPrefsPath(u User) (string, error) {
	if !userPrefsIDRe.MatchString(u.ID) || !userPrefsIDRe.MatchString(u.OrgID) {
		return "", errors.New("user preferences: unexpected id")
	}
	return filepath.Join(s.cfg.DataDir, "preferences", u.OrgID, u.ID+".json"), nil
}

func (s *Server) readUserPrefs(u User) (userPrefs, error) {
	p := userPrefs{Tour: tourPrefs{Tours: map[string]string{}}}
	path, err := s.userPrefsPath(u)
	if err != nil {
		return p, err
	}
	b, err := readDoc(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("user preferences: corrupt record: %w", err)
	}
	if p.Tour.Tours == nil {
		p.Tour.Tours = map[string]string{}
	}
	return p, nil
}

func userPrefsCheck(t tourPrefs) map[string]string {
	fields := map[string]string{}
	if len(t.Tours) > userPrefsMaxTours {
		fields["tour.tours"] = fmt.Sprintf("At most %d tours.", userPrefsMaxTours)
	}
	for id, st := range t.Tours {
		if !tourIDRe.MatchString(id) {
			fields["tour.tours"] = "Tour ids are lower-case letters, digits and hyphens."
		}
		if st != "done" && st != "skipped" {
			fields["tour.tours."+id] = `"done" or "skipped".`
		}
	}
	return fields
}

// GET /me/preferences: the caller's own preferences (defaults when none are stored).
func (s *Server) handleGetUserPrefs(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	p, err := s.readUserPrefs(a.User)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not read your preferences")
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

// PUT /me/preferences {"tour": {"offered": true, "tours": {"end-to-end": "done"}}}:
// replaces the sections sent; tour progress only ever grows (a tour marked
// done stays done, an offer made stays made), so two devices cannot undo
// each other.
func (s *Server) handlePutUserPrefs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Tour *tourPrefs `json:"tour"`
	}
	if e := decodeJSONStrict(r, &in); e != nil {
		return e
	}
	if in.Tour == nil {
		return errf(http.StatusBadRequest, "invalid_json", `send {"tour": {"offered": true|false, "tours": {"<tour id>": "done"|"skipped"}}}`)
	}
	if f := userPrefsCheck(*in.Tour); len(f) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "the preferences have errors; nothing was saved", Extra: map[string]any{"fields": f}}
	}
	path, err := s.userPrefsPath(a.User)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not save your preferences")
	}
	userPrefsMu.Lock()
	defer userPrefsMu.Unlock()
	p, err := s.readUserPrefs(a.User)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not read your preferences")
	}
	p.Tour.Offered = p.Tour.Offered || in.Tour.Offered
	for id, st := range in.Tour.Tours {
		if p.Tour.Tours[id] != "done" {
			p.Tour.Tours[id] = st
		}
	}
	if len(p.Tour.Tours) > userPrefsMaxTours {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "too many tours recorded", Extra: map[string]any{"fields": map[string]string{"tour.tours": fmt.Sprintf("At most %d tours.", userPrefsMaxTours)}}}
	}
	now := s.now()
	p.UpdatedAt = &now
	b, _ := json.Marshal(p)
	if err := writeDoc(path, b); err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not save your preferences")
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}
