// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// CMS and product labels (phase 2, workstream E; ADM01).
//
// Public copy blocks (landing hero, value cards, questions, help text) are
// edited from a fixed schema and versioned (admin_config.go). GET /content is
// public and returns only the published overrides; the site falls back to its
// built-in text for every block not overridden. Statutory headings, legal
// notices and rule text are not CMS copy and are not in the schema.
//
// Rich text is a small safe subset, stored as plain text and rendered by the
// site as text: **bold**, *italic* and [label](https://...) links (http and
// https only). Anything that looks like HTML is rejected here; the site also
// escapes everything before applying the subset.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

type cmsBlock struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"` // plain | lines | rich
	Max      int    `json:"max"`
	Optional bool   `json:"optional,omitempty"`
}

// cmsSchema must match frontend/src/v2/content/copy-defaults.json
// (keys, kinds, limits; TestContentSchemaMatchesFrontend).
var cmsSchema = func() []cmsBlock {
	out := []cmsBlock{
		{Key: "landing.hero.eyebrow", Kind: "plain", Max: 80},
		{Key: "landing.hero.title", Kind: "lines", Max: 160},
		{Key: "landing.hero.sub", Kind: "rich", Max: 400},
	}
	for i := 1; i <= 3; i++ {
		out = append(out, cmsBlock{Key: fmt.Sprintf("landing.value.%d.title", i), Kind: "plain", Max: 80},
			cmsBlock{Key: fmt.Sprintf("landing.value.%d.body", i), Kind: "rich", Max: 300})
	}
	for i := 1; i <= 5; i++ {
		out = append(out, cmsBlock{Key: fmt.Sprintf("landing.faq.%d.q", i), Kind: "plain", Max: 160},
			cmsBlock{Key: fmt.Sprintf("landing.faq.%d.a", i), Kind: "rich", Max: 600})
	}
	return append(out, cmsBlock{Key: "help.intro", Kind: "rich", Max: 400},
		cmsBlock{Key: "help.notice", Kind: "rich", Max: 400, Optional: true},
		cmsBlock{Key: "wages.url", Kind: "plain", Max: 200, Optional: true}) // restructuring site address (wages_handoff.go)
}()

func cmsBlockFor(key string) (cmsBlock, bool) {
	for _, b := range cmsSchema {
		if b.Key == key {
			return b, true
		}
	}
	return cmsBlock{}, false
}

var (
	cmsHTMLLikeRe = regexp.MustCompile(`<[A-Za-z/!?]|&#|&[A-Za-z]+;`)
	cmsLinkRe     = regexp.MustCompile(`\[([^\[\]\n]{1,120})\]\(([^()\s]{1,500})\)`)
	// a link-like construct that the strict link rule did not accept
	cmsLooseLinkRe = regexp.MustCompile(`\]\(`)
)

// safeLink accepts only absolute http(s) URLs with a host and no credentials.
func cmsSafeLink(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return false
	}
	return true
}

// cmsCheckCopy validates one block value; it returns a message or "".
func cmsCheckCopy(b cmsBlock, v string) string {
	if !utf8.ValidString(v) {
		return "Not valid text."
	}
	if strings.TrimSpace(v) == "" {
		if b.Optional {
			return ""
		}
		return "Enter the text, or reset the block to the built-in text."
	}
	if n := utf8.RuneCountInString(v); n > b.Max {
		return fmt.Sprintf("At most %d characters (now %d).", b.Max, n)
	}
	for _, r := range v {
		if (r < 0x20 && r != '\n') || r == 0x7f || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) {
			return "Remove control or invisible formatting characters."
		}
		if r == '\n' && b.Kind == "plain" {
			return "This block is one line."
		}
	}
	if b.Kind == "lines" && strings.Count(v, "\n") > 3 {
		return "At most 4 lines."
	}
	if cmsHTMLLikeRe.MatchString(v) {
		return "HTML is not allowed. Use **bold**, *italic* or [label](https://example.com)."
	}
	if b.Kind == "rich" {
		for _, m := range cmsLinkRe.FindAllStringSubmatch(v, -1) {
			if !cmsSafeLink(m[2]) {
				return fmt.Sprintf("Link %q is not allowed: only http:// and https:// addresses.", truncate(m[2], 60))
			}
		}
		if len(cmsLooseLinkRe.FindAllString(v, -1)) != len(cmsLinkRe.FindAllString(v, -1)) {
			return "A link is malformed. Write [label](https://example.com)."
		}
	} else if cmsLinkRe.MatchString(v) {
		return "Links are allowed only in text blocks, not in titles."
	}
	return ""
}

func cmsValidateContent(raw json.RawMessage) (json.RawMessage, map[string]string) {
	var in struct {
		Blocks map[string]string `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &in); err != nil || in.Blocks == nil {
		return nil, map[string]string{"data": `Send {"blocks": {"<key>": "<text>"}}.`}
	}
	fields := map[string]string{}
	clean := map[string]string{}
	for k, v := range in.Blocks {
		b, ok := cmsBlockFor(k)
		if !ok {
			fields[k] = "Unknown copy block."
			continue
		}
		v = strings.ReplaceAll(v, "\r\n", "\n")
		if b.Kind != "plain" {
			v = strings.TrimRight(v, "\n ")
		} else {
			v = strings.TrimSpace(v)
		}
		if msg := cmsCheckCopy(b, v); msg != "" {
			fields[k] = msg
			continue
		}
		clean[k] = v
	}
	if len(fields) > 0 {
		return nil, fields
	}
	out, _ := json.Marshal(map[string]any{"blocks": clean})
	return out, nil
}

var cmsContentKind = adminConfigKind{kind: "content", validate: cmsValidateContent,
	builtin: func() json.RawMessage { return json.RawMessage(`{"blocks":{}}`) }}

// GET /content (public): the published overrides.
func (s *Server) handlePublicContent(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	out := map[string]any{"version": 0, "blocks": map[string]string{}}
	if v, ok := s.publishedConfig("content"); ok {
		var d struct {
			Blocks map[string]string `json:"blocks"`
		}
		if json.Unmarshal(v.Data, &d) == nil && d.Blocks != nil {
			out["blocks"] = d.Blocks
		}
		out["version"], out["published_at"] = v.Version, v.PublishedAt
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, out)
	return nil
}

// GET /admin/content/schema: keys, kinds and limits (labels and built-in
// text live with the site, frontend/src/v2/content/copy-defaults.json).
func (s *Server) handleContentSchema(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"blocks": cmsSchema, "rich_text": "**bold**, *italic*, [label](https://…) — http and https links only; HTML is rejected"})
	return nil
}
