// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// RET02 standalone return workbench (phase 2, workstream C).
//
// Annual and half-yearly returns whose owner templates are in the Karma
// Returns Pack (formats/returns_karma_v0.9) are prepared field by field: the
// field schema is read from each template at build time (returnsout/
// workbench_schema.v1.json), the fields are prefilled from the workspace
// (organisation, location and the dataset's month records) where a binding
// exists, the user edits and saves versions, mandatory fields and totals are
// checked, and generation fills the owner's template with the saved values
// (returnsout.FillWorkbench: text cells, never formulas). The download is
// charged like any other return file (chargeDownload, once per generation).
// Prepared from your data; Records does not file returns. The schema and
// filling are injected through the return generator (SetReturnGenerator).

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

const workbenchLabel = "Prepared from your data; Records does not file returns."

type workbenchEngine interface {
	WorkbenchSchema() []byte
	FillWorkbench(ctx context.Context, formID string, values map[string]string, tables map[string][][]string, preparedAt time.Time) ([]byte, string, error)
}

type wbField struct {
	ID             string `json:"id"`
	Cell           string `json:"cell"`
	Label          string `json:"label"`
	Line           string `json:"line"`
	Column         string `json:"column"`
	Section        string `json:"section"`
	Kind           string `json:"kind"`
	Required       bool   `json:"required"`
	OptionalReason string `json:"optional_reason,omitempty"`
	Hint           string `json:"hint,omitempty"`
	Group          string `json:"group,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Printed        string `json:"printed,omitempty"`
}

type wbColumn struct {
	Col      int    `json:"col"`
	Letter   string `json:"letter"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
}

type wbTable struct {
	ID             string     `json:"id"`
	StartRow       int        `json:"start_row"`
	Capacity       int        `json:"capacity"`
	Title          string     `json:"title"`
	Section        string     `json:"section"`
	Columns        []wbColumn `json:"columns"`
	OptionalReason string     `json:"optional_reason,omitempty"`
}

type wbCheck struct {
	Kind  string   `json:"kind"`
	Total string   `json:"total"`
	Parts []string `json:"parts"`
}

type wbForm struct {
	ID                string    `json:"id"`
	Supported         bool      `json:"supported"`
	UnsupportedReason string    `json:"unsupported_reason"`
	Path              string    `json:"path"`
	SHA256            string    `json:"sha256"`
	Form              string    `json:"form"`
	Title             string    `json:"title"`
	Frequency         string    `json:"frequency"`
	FiledBy           string    `json:"filed_by"`
	PackRow           string    `json:"pack_row"`
	Reference         string    `json:"reference"`
	Applicable        string    `json:"applicable"`
	Due               string    `json:"due"`
	Mode              string    `json:"mode"`
	Status            string    `json:"status"`
	Fields            []wbField `json:"fields"`
	Tables            []wbTable `json:"tables"`
	Checks            []wbCheck `json:"checks"`
	Notes             []string  `json:"notes"`
}

var wbCache struct {
	mu    sync.Mutex
	src   []byte
	forms map[string]wbForm
	order []string
}

func (s *Server) wbEngine() (workbenchEngine, map[string]wbForm, []string, *apiError) {
	eng, ok := s.retgen.(workbenchEngine)
	if !ok || eng == nil {
		return nil, nil, nil, errf(http.StatusNotImplemented, "workbench_unavailable", "the return workbench is not available in this build")
	}
	src := eng.WorkbenchSchema()
	wbCache.mu.Lock()
	defer wbCache.mu.Unlock()
	if wbCache.forms == nil || !bytes.Equal(wbCache.src, src) {
		var doc struct {
			Forms []wbForm `json:"forms"`
		}
		if err := json.Unmarshal(src, &doc); err != nil {
			return nil, nil, nil, errf(http.StatusInternalServerError, "workbench_schema", "the workbench schema could not be read")
		}
		wbCache.src, wbCache.forms, wbCache.order = src, map[string]wbForm{}, nil
		for _, f := range doc.Forms {
			wbCache.forms[f.ID] = f
			wbCache.order = append(wbCache.order, f.ID)
		}
	}
	return eng, wbCache.forms, wbCache.order, nil
}

// ---------- periods ----------

// wbMonths is the return period: 6 months for a half-yearly return, 12 for
// an annual one, ending with the draft's period month.
func wbMonths(f wbForm, period string) []string {
	n := 12
	if f.Frequency == "half-yearly" {
		n = 6
	}
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return nil
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = t.AddDate(0, i-n+1, 0).Format("2006-01")
	}
	return out
}

func wbCalendarYearForm(f wbForm) bool {
	for _, x := range f.Fields {
		if x.Kind == "year" {
			return true
		}
	}
	return false
}

func checkWBPeriod(f wbForm, period string) string {
	if !periodParam.MatchString(period) {
		return "Use YYYY-MM: the last month of the return period."
	}
	switch {
	case f.Frequency == "half-yearly" && period[5:] != "06" && period[5:] != "12":
		return "A half-yearly return ends in June or December: use YYYY-06 or YYYY-12."
	case f.Frequency == "annual" && wbCalendarYearForm(f) && period[5:] != "12":
		return "This return is for the year ending 31 December: use YYYY-12."
	}
	return ""
}

func wbPeriodEnd(period string) time.Time {
	t, _ := time.Parse("2006-01", period)
	return t.AddDate(0, 1, -1)
}

func wbPeriodLabel(f wbForm, period string) string {
	ms := wbMonths(f, period)
	if len(ms) == 0 {
		return period
	}
	a, _ := time.Parse("2006-01", ms[0])
	return a.Format("Jan 2006") + " – " + wbPeriodEnd(period).Format("02 Jan 2006")
}

// ---------- prefill ----------

type wbPrefill struct {
	Value  string `json:"value"`
	Source string `json:"source"`
}

func (s *Server) registerWorkbenchRoutes() {
	rt := s.router
	rt.addCap("GET", "/workbench/forms", "return.read", s.handleWBWorkbenchForms)
	rt.addCap("GET", "/workbench/reference", "return.read", s.handleWBReference)
	rt.addCap("GET", "/workbench/drafts", "return.read", s.handleWBListDrafts)
	rt.addCap("POST", "/workbench/drafts", "return.write", s.handleWBOpenDraft)
	rt.addCap("GET", "/workbench/drafts/{id}", "return.read", s.handleWBGetDraft)
	rt.addCap("PUT", "/workbench/drafts/{id}", "return.write", s.handleWBSaveDraft)
	rt.addCap("GET", "/workbench/drafts/{id}/versions/{n}", "return.read", s.handleWBDraftVersion)
	rt.addCap("POST", "/workbench/drafts/{id}/prefill", "return.write", s.handleWBRefreshPrefill)
	rt.addCap("POST", "/workbench/drafts/{id}/generate", "output.create", s.handleWBGenerateDraft)
	rt.addCap("GET", "/workbench/drafts/{id}/files/{gen}", "output.read", s.handleWBDraftFile)
}
