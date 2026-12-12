// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"interim-registers/render"
	"interim-registers/statutory"
)

// ---------- preview (real renderer, synthetic data) ----------

func (s *Server) handleGovPreviewLayout(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	var req struct {
		TestID   string `json:"test_id"`
		Dataset  string `json:"dataset"`
		Location string `json:"location"`
		Period   string `json:"period"`
		Format   string `json:"format"` // pdf (default) | png (first page image)
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	t := GovLayoutTest{Dataset: req.Dataset, Location: req.Location, Period: req.Period}
	if req.TestID != "" {
		found := false
		for _, x := range l.Draft.Tests {
			if x.ID == req.TestID {
				t, found = x, true
			}
		}
		if !found {
			return errf(http.StatusUnprocessableEntity, "unknown_test", "test case not found")
		}
	}
	if t.Dataset == "" {
		t.Dataset = "demo"
	}
	if !govValidTestDataset(t.Dataset) {
		return errf(http.StatusUnprocessableEntity, "invalid_dataset", "choose a synthetic dataset")
	}
	if bad := govCheckDraftSafety(&l.Draft); len(bad) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "unsafe_draft", Msg: bad[0].Message}
	}
	if len(l.Draft.Entry.Columns) == 0 && len(l.Draft.Entry.HeaderFields) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_columns", "add columns before previewing")
	}
	rr, err := govDemoSet().request(govBuildEntry(l, "builder_draft"), t)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_test", "%v", err)
	}
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		w.Header().Set("Retry-After", "5")
		return errf(http.StatusTooManyRequests, "preview_busy", "previews are busy; try again in a few seconds")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	rr.PreparedAt = s.now()
	res, err := safeRender(statutory.WithPageSetup(ctx, l.Draft.Page.Setup()), s.rend, rr)
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "render_blocked", Msg: "The renderer refused this layout: " + be.Blockers[0].Message,
				Extra: map[string]any{"blockers": be.Blockers}}
		}
		return errf(http.StatusBadGateway, "render_failed", "preview could not be rendered: %v", err)
	}
	if len(res.PDF) == 0 {
		return errf(http.StatusBadGateway, "render_failed", "renderer returned no PDF")
	}
	if req.Format == "png" {
		png, err := govFirstPagePNG(ctx, res.PDF)
		if err != nil {
			return errf(http.StatusNotImplemented, "png_unavailable", "a page image could not be made on this server (%v); open the PDF instead", err)
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Preview-Pages", strconv.Itoa(res.Pages))
		w.Header().Set("X-Missing-Count", strconv.Itoa(len(res.Missing)))
		w.Header().Set("X-Content-SHA256", res.PDFSHA256)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(png)
		return nil
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+sanitizeName(l.FormatID)+`-draft-preview.pdf"`)
	w.Header().Set("X-Preview-Pages", strconv.Itoa(res.Pages))
	w.Header().Set("X-Missing-Count", strconv.Itoa(len(res.Missing)))
	w.Header().Set("X-Content-SHA256", res.PDFSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.PDF)
	return nil
}

// ---------- diff ----------

type govLayoutChange struct {
	Kind   string `json:"kind"`
	Key    string `json:"key,omitempty"`
	Label  string `json:"label"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// diffDrafts lists what changed from a to b in plain language.
func govDiffDrafts(a, b GovLayoutDraft) []govLayoutChange {
	out := []govLayoutChange{}
	add := func(kind, key, label, before, after string) {
		out = append(out, govLayoutChange{Kind: kind, Key: key, Label: label, Before: before, After: after})
	}
	ea, eb := a.Entry, b.Entry
	for _, f := range []struct{ name, x, y string }{
		{"Title", ea.Title, eb.Title}, {"Form number", ea.FormCode, eb.FormCode}, {"Act", ea.ActCode, eb.ActCode}, {"State", ea.State, eb.State},
		{"Regime", ea.Regime, eb.Regime}, {"Kind", ea.Kind, eb.Kind}, {"Frequency", ea.Frequency, eb.Frequency},
		{"Effective from", ea.ValidFrom, eb.ValidFrom}, {"Effective to", ea.ValidTo, eb.ValidTo}, {"Document type", a.DocType, b.DocType},
		{"Establishment types", strings.Join(ea.EstTypes, ", "), strings.Join(eb.EstTypes, ", ")},
		{"Title lines", strings.Join(ea.TitleLines, " | "), strings.Join(eb.TitleLines, " | ")},
		{"Footer lines", strings.Join(ea.FooterLines, " | "), strings.Join(eb.FooterLines, " | ")},
		{"Second language", a.LocalLanguage, b.LocalLanguage},
		{"Print language", a.PrintLanguage, b.PrintLanguage},
		{"Translations", govTranslationsDigest(a.Translations), govTranslationsDigest(b.Translations)},
		{"Page", fmt.Sprintf("%s %s", a.Page.Size, a.Page.Orientation), fmt.Sprintf("%s %s", b.Page.Size, b.Page.Orientation)},
	} {
		if f.x != f.y {
			add("scope", "", f.name, f.x, f.y)
		}
	}
	ca := map[string]int{}
	for i, c := range ea.Columns {
		ca[c.Key] = i
	}
	cb := map[string]int{}
	for i, c := range eb.Columns {
		cb[c.Key] = i
	}
	for i, c := range eb.Columns {
		j, ok := ca[c.Key]
		if !ok {
			add("column_added", c.Key, c.Label, "", c.Binding)
			continue
		}
		o := ea.Columns[j]
		if o.Label != c.Label {
			add("label_changed", c.Key, c.Label, o.Label, c.Label)
		}
		if o.Binding != c.Binding {
			add("binding_changed", c.Key, c.Label, o.Binding, c.Binding)
		}
		if o.Group != c.Group {
			add("group_changed", c.Key, c.Label, o.Group, c.Group)
		}
		if o.Number != c.Number {
			add("number_changed", c.Key, c.Label, o.Number, c.Number)
		}
		if a.LocalLabels[c.Key] != b.LocalLabels[c.Key] {
			add("local_label_changed", c.Key, c.Label, a.LocalLabels[c.Key], b.LocalLabels[c.Key])
		}
		if j != i {
			add("moved", c.Key, c.Label, strconv.Itoa(j+1), strconv.Itoa(i+1))
		}
	}
	for _, c := range ea.Columns {
		if _, ok := cb[c.Key]; !ok {
			add("column_removed", c.Key, c.Label, c.Binding, "")
		}
	}
	if govHashJSON(ea.HeaderFields) != govHashJSON(eb.HeaderFields) {
		add("header_changed", "", "Header block", fmt.Sprintf("%d fields", len(ea.HeaderFields)), fmt.Sprintf("%d fields", len(eb.HeaderFields)))
	}
	if govHashJSON(a.Tests) != govHashJSON(b.Tests) {
		add("tests_changed", "", "Test cases", fmt.Sprintf("%d tests", len(a.Tests)), fmt.Sprintf("%d tests", len(b.Tests)))
	}
	return out
}

func (s *Server) handleGovLayoutDiff(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	l, e := s.govGetLayout(p["id"])
	if e != nil {
		return e
	}
	pick := func(ref string) (GovLayoutDraft, string, bool) {
		switch ref {
		case "", "current":
			return l.Draft, fmt.Sprintf("revision %d (current)", l.Revision), true
		case "base":
			if l.Base == nil {
				return GovLayoutDraft{}, "", false
			}
			return GovLayoutDraft{DocType: l.Draft.DocType, Entry: *l.Base, Page: l.Draft.Page, Tests: l.Draft.Tests}, "original format " + l.Base.ID, true
		case "published":
			var pub *GovLibraryPublication
			s.repo.GovRead(func(g *govState) {
				for i := range g.Publications {
					if g.Publications[i].FormatID == l.FormatID && g.Publications[i].Status == "active" {
						x := g.Publications[i]
						pub = &x
					}
				}
			})
			if pub == nil {
				return GovLayoutDraft{}, "", false
			}
			if h := govFindRevision(&l, pub.Revision); h != nil {
				return h.Draft, fmt.Sprintf("published version %d", pub.Version), true
			}
			return GovLayoutDraft{}, "", false
		}
		n, err := strconv.Atoi(ref)
		if err != nil {
			return GovLayoutDraft{}, "", false
		}
		if h := govFindRevision(&l, n); h != nil {
			return h.Draft, fmt.Sprintf("revision %d", n), true
		}
		return GovLayoutDraft{}, "", false
	}
	q := r.URL.Query()
	from, fl, ok1 := pick(q.Get("from"))
	to, tl, ok2 := pick(q.Get("to"))
	if !ok1 || !ok2 {
		return errf(http.StatusNotFound, "not_found", "that version is not available")
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": fl, "to": tl, "changes": govDiffDrafts(from, to)})
	return nil
}

// govFirstPagePNG rasterises page 1 of a preview PDF with poppler's
// pdftoppm (RECORDS_PDFTOPPM_PATH or PATH), for an inline page image that
// does not depend on the browser's PDF viewer.
func govFirstPagePNG(ctx context.Context, pdf []byte) ([]byte, error) {
	bin := os.Getenv("RECORDS_PDFTOPPM_PATH")
	if bin == "" {
		p, err := exec.LookPath("pdftoppm")
		if err != nil {
			return nil, errors.New("pdftoppm not installed")
		}
		bin = p
	}
	dir, err := os.MkdirTemp("", "gov-preview-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, pdf, 0o600); err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(cctx, bin, "-png", "-r", "130", "-f", "1", "-l", "1", "-singlefile", in, filepath.Join(dir, "page")).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdftoppm: %v %s", err, truncate(string(out), 200))
	}
	return os.ReadFile(filepath.Join(dir, "page.png"))
}
