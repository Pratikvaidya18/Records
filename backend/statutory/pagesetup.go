// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"fmt"

	"interim-registers/render"
)

// PageSetup is the register builder's page configuration (workstream D).
// The zero value keeps the renderer's statutory defaults: the smallest page
// that fits the columns (A4 portrait, A4 landscape, then Foolscap landscape,
// Legal landscape and A3 landscape) and
// the standard margins. It never shrinks or truncates values: a requested
// size the columns do not fit escalates to a larger page, and the builder
// reports that before approval.
type PageSetup struct {
	// MinSize is the smallest page to use: "" (auto), "A4" or "A3".
	// "Legal" and "Foolscap" fix the page to that paper (see FixedPaper).
	MinSize string `json:"size"`
	// Orientation is the builder's orientation, used by a fixed paper:
	// "portrait" or "landscape" ("" = the format's orientation).
	Orientation string `json:"orientation,omitempty"`
	// Margins in millimetres (0 = the standard margin). 5..25 mm.
	MarginTop    float64 `json:"margin_top_mm"`
	MarginRight  float64 `json:"margin_right_mm"`
	MarginBottom float64 `json:"margin_bottom_mm"`
	MarginLeft   float64 `json:"margin_left_mm"`
	// WatermarkZone places the K mark: "" or "centre" (behind the table,
	// the default) or "footer" (a small mark in the bottom margin, clear of
	// every printed value).
	WatermarkZone string `json:"watermark_zone"`
}

// Validate checks the ranges the renderer accepts.
func (p PageSetup) Validate() error {
	switch p.MinSize {
	case "", "auto", "A4", "A3", "Legal", "Foolscap":
	default:
		return fmt.Errorf("page size must be auto, A4, A3, Legal or Foolscap")
	}
	switch p.Orientation {
	case "", "portrait", "landscape":
	default:
		return fmt.Errorf("orientation must be portrait or landscape")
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

// FixedPaper returns the exact page a "Legal" or "Foolscap" setup prints on.
// Unlike A4 and A3 these are never escalated: a register that does not fit
// is reported, not moved to another paper.
func (p PageSetup) FixedPaper(entryOrientation string) (render.PageSize, bool) {
	o := p.Orientation
	if o == "" {
		o = entryOrientation
	}
	portrait := o == "portrait"
	switch p.MinSize {
	case "Legal":
		if portrait {
			return render.LegalPortrait, true
		}
		return render.LegalLandscape, true
	case "Foolscap":
		if portrait {
			return render.FoolscapPortrait, true
		}
		return render.FoolscapLandscape, true
	}
	return render.PageSize{}, false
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
