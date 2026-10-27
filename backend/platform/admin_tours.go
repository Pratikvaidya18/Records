// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Guided tours (ADM-TOUR-01): the in-app tours' steps, texts, target
// anchors, order and on/off are versioned configuration edited from the
// administration area, with the same draft → publish → rollback as the CMS
// copy (admin_config.go). The built-in tours ship with the frontend
// (frontend/src/v2/tour/tours.js); a published version overrides them by
// tour id, so version 0 ({"tours": []}) means "the built-in tours".
//
// Tour text is plain text, never HTML. A step's target is the value of a
// data-tour="…" attribute in the page (never a free CSS selector) and its
// route is an in-app path, so a tour can only point at this application.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	tourMaxTours = 30
	tourMaxSteps = 40
)

var (
	tourIDRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)
	tourTargetRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,63}$`)
	tourRouteRe  = regexp.MustCompile(`^/(records|myspace)(/[A-Za-z0-9._~{}:-]+)*/?(\?[A-Za-z0-9=&._-]*)?$`)
)

type tourStep struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Text     string `json:"text"`
	Target   string `json:"target,omitempty"`
	Route    string `json:"route,omitempty"`
	Persona  string `json:"persona,omitempty"`
	Fallback string `json:"fallback,omitempty"`
	Enabled  *bool  `json:"enabled,omitempty"`
}

type tourDef struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Summary string     `json:"summary,omitempty"`
	Area    string     `json:"area,omitempty"`
	Enabled *bool      `json:"enabled,omitempty"`
	Offer   bool       `json:"offer,omitempty"` // offered once on first sign-in
	Steps   []tourStep `json:"steps"`
}

// tourText checks one plain-text field: required or not, length, no control
// or invisible formatting characters, no HTML.
func tourText(v string, max int, required, multiline bool) string {
	if !utf8.ValidString(v) {
		return "Not valid text."
	}
	if strings.TrimSpace(v) == "" {
		if required {
			return "Required."
		}
		return ""
	}
	if n := utf8.RuneCountInString(v); n > max {
		return fmt.Sprintf("At most %d characters (now %d).", max, n)
	}
	for _, r := range v {
		if (r < 0x20 && !(r == '\n' && multiline)) || r == 0x7f || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) {
			return "Remove control or invisible formatting characters."
		}
	}
	if cmsHTMLLikeRe.MatchString(v) {
		return "HTML is not allowed: tour text is plain text."
	}
	return ""
}

func tourValidate(raw json.RawMessage) (json.RawMessage, map[string]string) {
	var in struct {
		Tours []tourDef `json:"tours"`
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Tours == nil {
		return nil, map[string]string{"data": `Send {"tours": [{"id", "title", "steps": [{"id", "title", "text", "target", "route"}]}]}.`}
	}
	fields := map[string]string{}
	if len(in.Tours) > tourMaxTours {
		fields["tours"] = fmt.Sprintf("At most %d tours.", tourMaxTours)
	}
	seen := map[string]bool{}
	for i := range in.Tours {
		t := &in.Tours[i]
		p := fmt.Sprintf("tours[%d]", i)
		t.ID = strings.TrimSpace(t.ID)
		if !tourIDRe.MatchString(t.ID) {
			fields[p+".id"] = "Use lower-case letters, digits and hyphens (up to 48)."
		} else if seen[t.ID] {
			fields[p+".id"] = "Another tour has this id."
		}
		seen[t.ID] = true
		for k, m := range map[string]string{".title": tourText(t.Title, 80, true, false), ".summary": tourText(t.Summary, 240, false, false), ".area": tourText(t.Area, 40, false, false)} {
			if m != "" {
				fields[p+k] = m
			}
		}
		if len(t.Steps) == 0 {
			fields[p+".steps"] = "A tour needs at least one step."
		}
		if len(t.Steps) > tourMaxSteps {
			fields[p+".steps"] = fmt.Sprintf("At most %d steps.", tourMaxSteps)
		}
		stepIDs := map[string]bool{}
		for j := range t.Steps {
			s := &t.Steps[j]
			q := fmt.Sprintf("%s.steps[%d]", p, j)
			s.ID, s.Target, s.Route = strings.TrimSpace(s.ID), strings.TrimSpace(s.Target), strings.TrimSpace(s.Route)
			if !tourIDRe.MatchString(s.ID) {
				fields[q+".id"] = "Use lower-case letters, digits and hyphens (up to 48)."
			} else if stepIDs[s.ID] {
				fields[q+".id"] = "Another step of this tour has this id."
			}
			stepIDs[s.ID] = true
			for k, m := range map[string]string{".title": tourText(s.Title, 80, true, false), ".text": tourText(s.Text, 600, true, true),
				".persona": tourText(s.Persona, 240, false, false), ".fallback": tourText(s.Fallback, 400, false, true)} {
				if m != "" {
					fields[q+k] = m
				}
			}
			if s.Target != "" && !tourTargetRe.MatchString(s.Target) {
				fields[q+".target"] = `The value of a data-tour="…" attribute: lower-case letters, digits, dots and hyphens.`
			}
			if s.Route != "" && (!tourRouteRe.MatchString(s.Route) || strings.Contains(s.Route, "//")) {
				fields[q+".route"] = "An in-app path starting /records/ or /myspace/."
			}
		}
	}
	if len(fields) > 0 {
		return nil, fields
	}
	out, _ := json.Marshal(map[string]any{"tours": in.Tours})
	return out, nil
}

var toursKind = adminConfigKind{kind: "tours", validate: tourValidate,
	builtin: func() json.RawMessage { return json.RawMessage(`{"tours":[]}`) }}

// GET /tours (every signed-in workspace user): the published tour overrides.
func (s *Server) handleTours(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	out := map[string]any{"version": 0, "tours": []any{}}
	if v, ok := s.publishedConfig("tours"); ok {
		var d struct {
			Tours []json.RawMessage `json:"tours"`
		}
		if json.Unmarshal(v.Data, &d) == nil && d.Tours != nil {
			out["tours"] = d.Tours
		}
		out["version"], out["published_at"] = v.Version, v.PublishedAt
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, out)
	return nil
}
