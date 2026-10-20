// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"fmt"

	"interim-registers/render"
)

// PageSetup is the register builder's page configuration (workstream D).
// The zero value keeps the renderer's statutory defaults: the smallest page
// that fits the columns (A4 portrait, A4 landscape, then A3 landscape) and
// the standard margins. It never shrinks or truncates values: a requested
// size the columns do not fit escalates to a larger page, and the builder
// reports that before approval.
type PageSetup struct {
	// MinSize is the smallest page to use: "" (auto), "A4" or "A3".
	MinSize string `json:"size"`
	// Margins in millimetres (0 = the standard margin). 5..25 mm.
	MarginTop    float64 `json:"margin_top_mm"`
	MarginRight  float64 `json:"margin_right_mm"`
	MarginBottom float64 `json:"margin_bottom_mm"`
	MarginLeft   float64 `json:"margin_left_mm"`
	// WatermarkZone places the K mark: "" or "centre" (behind the table,
	// the default) or "footer" (a small mark in the bottom margin, clear of
	// every printed value).
	WatermarkZone string `json:"watermark_zone"`
	// NoSplit keeps a register too wide for A3 in one part: it is then
	// reported as too wide instead of printed in parts (panels.go).
	NoSplit bool `json:"no_split,omitempty"`
}

// Validate checks the ranges the renderer accepts.
func (p PageSetup) Validate() error {
	switch p.MinSize {
	case "", "auto", "A4", "A3":
	default:
		return fmt.Errorf("page size must be auto, A4 or A3")
	}
	for _, m := range []float64{p.MarginTop, p.MarginRight, p.MarginBottom, p.MarginLeft} {
		if m != 0 && (m < 5 || m > 25) {
			return fmt.Errorf("margins must be between 5 and 25 mm")
		}
	}
	switch p.WatermarkZone {
	case "", "centre", "footer":
	default:
		return fmt.Errorf("watermark zone must be centre or footer")
	}
	return nil
}

// StandardMarginsMM are the renderer's default margins (top, right, bottom, left).
var StandardMarginsMM = [4]float64{24 / ptPerMM, 28 / ptPerMM, 30 / ptPerMM, 28 / ptPerMM}

const ptPerMM = 72 / 25.4

type pageSetupKey struct{}

// WithPageSetup returns a context that makes Render and Inspect use p.
func WithPageSetup(ctx context.Context, p PageSetup) context.Context {
	return context.WithValue(ctx, pageSetupKey{}, p)
}

func pageSetupFrom(ctx context.Context) PageSetup {
	if ctx == nil {
		return PageSetup{}
	}
	p, _ := ctx.Value(pageSetupKey{}).(PageSetup)
	return p
}

// allows reports whether sz is at least the requested minimum size.
func (p PageSetup) allows(sz render.PageSize) bool {
	if p.MinSize == "A3" {
		return sz.Name == render.A3Landscape.Name
	}
	return true
}

func (p PageSetup) apply(pc *pageClass) {
	if p.MarginTop > 0 {
		pc.MT = p.MarginTop * ptPerMM
	}
	if p.MarginRight > 0 {
		pc.MR = p.MarginRight * ptPerMM
	}
	if p.MarginBottom > 0 {
		pc.MB = p.MarginBottom * ptPerMM
	}
	if p.MarginLeft > 0 {
		pc.ML = p.MarginLeft * ptPerMM
	}
}
