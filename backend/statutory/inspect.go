// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"errors"
	"strings"

	"interim-registers/render"
	"interim-registers/workforce"
)

// Inspection is a dry run of Render: the resolved cells and the page plan,
// without printing a PDF. The register builder uses it to show missing
// bindings and overflow before approval and to check test-case expected
// values against the exact cell text the register would print.
type Inspection struct {
	Columns     []InspectColumn         `json:"columns"`
	Rows        [][]string              `json:"rows"`
	RowRefs     []string                `json:"row_refs"`
	Totals      []string                `json:"totals,omitempty"`
	Header      []InspectHeader         `json:"header"`
	Missing     []workforce.MissingFact `json:"missing"`
	Unknown     []string                `json:"unknown_bindings"`
	Mode        string                  `json:"row_mode"`
	Pages       int                     `json:"pages"`
	PageSize    string                  `json:"page_size"`
	RowsPerPage []int                   `json:"rows_per_page"`
	Blockers    []render.Blocker        `json:"blockers"`
}

type InspectColumn struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Binding string `json:"binding"`
}

type InspectHeader struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Inspect plans req (with any page setup in ctx) and returns its cells. A
// layout that cannot be printed (too wide, a glyph without a pinned font,
// an over-tall row) is reported in Blockers with a nil error.
func (r *Renderer) Inspect(ctx context.Context, req workforce.RenderRequest) (*Inspection, error) {
	req.Entry = completeDayColumns(req.Entry, req.Period)
	m, err := buildModel(req)
	if err != nil {
		return nil, blocked("INVALID_PERIOD", "period", err.Error())
	}
	in := &Inspection{Rows: m.Rows, RowRefs: m.RowRef, Totals: m.Totals, Missing: m.Missing, Unknown: m.Unknown, Mode: m.Mode,
		Blockers: []render.Blocker{}}
	if in.Missing == nil {
		in.Missing = []workforce.MissingFact{}
	}
	if in.Rows == nil {
		in.Rows = [][]string{}
	}
	for _, c := range m.Columns {
		in.Columns = append(in.Columns, InspectColumn{Key: c.Key, Label: c.Label, Binding: c.Binding})
	}
	for _, h := range m.Header {
		in.Header = append(in.Header, InspectHeader{Label: h.Label, Value: h.Value})
	}
	doc, err := prepareWith(req, pageSetupFrom(ctx))
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			in.Blockers = be.Blockers
			return in, nil
		}
		return nil, err
	}
	// The workbook is built with the same helper a release uses, so a layout that
	// prints a PDF but cannot produce its workbook is not reported as ready
	// (EDG-01: canvas layouts passed validation and then failed every render).
	if !r.cfg.SkipXLSX {
		if _, err := r.buildXLSX(ctx, doc.Model, doc.Plan, req); err != nil {
			in.Blockers = append(in.Blockers, workbookBlocker(err))
		}
	}
	in.Pages = len(doc.Plan.Pages)
	in.PageSize = doc.Plan.PC.Size.Name
	for _, p := range doc.Plan.Pages {
		in.RowsPerPage = append(in.RowsPerPage, p[1]-p[0])
	}
	return in, nil
}

// workbookBlocker turns a workbook failure into a blocker with a short,
// readable message (the helper's traceback is cut to its last line).
func workbookBlocker(err error) render.Blocker {
	var be *blockErr
	if errors.As(err, &be) {
		return render.Blocker{Code: be.code, Field: be.field, Message: be.msg}
	}
	msg := strings.TrimSpace(err.Error())
	if lines := strings.Split(msg, "\n"); len(lines) > 1 {
		for i := len(lines) - 1; i >= 0; i-- {
			if l := strings.TrimSpace(lines[i]); l != "" {
				msg = l
				break
			}
		}
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return render.Blocker{Code: "XLSX_HELPER_FAILED", Field: "workbook", Message: "The Excel workbook could not be built: " + msg}
}
