// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

// Canvas is the Register Editor's optional free-form layout (visual canvas
// mode). Positions are in millimetres from the top-left corner of the sheet
// the author drew on (Paper, Orientation). A nil Canvas, or one that is not
// Enabled, leaves the format on the renderer's automatic layout, so every
// existing format prints exactly as before.
type Canvas struct {
	Enabled     bool          `json:"enabled"`
	Paper       string        `json:"paper,omitempty"`       // A4 (default) | A3 | Letter
	Orientation string        `json:"orientation,omitempty"` // landscape (default) | portrait
	MarginMM    float64       `json:"margin_mm,omitempty"`   // printable-area margin drawn on the sheet (default 10)
	GridMM      float64       `json:"grid_mm,omitempty"`     // snap grid (editor only)
	Snap        bool          `json:"snap,omitempty"`
	Blocks      []CanvasBlock `json:"blocks"`
}

// CanvasBlock is one positioned block. Kind is title | act_rule |
// establishment | period | header_field | signature | column. Ref is the
// column key (column) or the header field binding (header_field).
type CanvasBlock struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Ref   string  `json:"ref,omitempty"`
	Label string  `json:"label,omitempty"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

// CanvasBlockKinds lists the accepted block kinds.
var CanvasBlockKinds = []string{"title", "act_rule", "establishment", "period", "header_field", "signature", "column"}

// PaperMM returns the canvas sheet size in millimetres (width, height).
func (c *Canvas) PaperMM() (float64, float64) {
	w, h := 210.0, 297.0
	switch c.Paper {
	case "A3":
		w, h = 297, 420
	case "Letter":
		w, h = 215.9, 279.4
	}
	if c.Orientation != "portrait" {
		w, h = h, w
	}
	return w, h
}

// Margin returns the canvas margin in millimetres.
func (c *Canvas) Margin() float64 {
	if c.MarginMM > 0 {
		return c.MarginMM
	}
	return 10
}

// Active reports whether the canvas positions apply.
func (c *Canvas) Active() bool { return c != nil && c.Enabled && len(c.Blocks) > 0 }

// Clone returns a deep copy (nil stays nil).
func (c *Canvas) Clone() *Canvas {
	if c == nil {
		return nil
	}
	o := *c
	o.Blocks = append([]CanvasBlock(nil), c.Blocks...)
	if o.Blocks == nil {
		o.Blocks = []CanvasBlock{}
	}
	return &o
}
