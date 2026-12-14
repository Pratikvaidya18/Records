// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import "math"

// Empty ruled rows on hand-entry reference copies.
//
// A register marked hand_entry (TN IR Form II, TN OSHWC Forms XVIII-E and
// XVIII-F) prints the establishment particulars, the form's column grid and a
// note that the entries are made by hand. Without rows the grid had nothing
// to write in, so the layout rules a fixed number of empty
// rows (Form II 25, XVIII-E 13, XVIII-F 13) under the column headings, sized
// for handwriting to fill the page down to the note, and keeps the note
// under them. The rows exist only in the printed layout: the model (and the
// XLSX copy, which carries the note) is unchanged.

// handRowMinH is the smallest height of a ruled hand-entry row (about 7 mm),
// enough to write a line by hand.
const handRowMinH = 20.0

// handEntryRuled reports whether m is a hand-entry reference copy.
func handEntryRuled(m *docModel) bool {
	return m.Entry.HandEntry && m.Mode == modeEstablish && len(m.Rows) == 0 && len(m.Columns) > 0
}

// handEntryFixedRows is the fixed number of empty ruled rows on each
// hand-entry reference copy. The count does not depend on how many rows of
// handRowMinH happen to fit: filling the leftover space gave 14 rows on the
// A4 landscape XVIII-E/F copies, where 13 are wanted (staging 48bcf7a).
var handEntryFixedRows = map[string]int{
	"karma-lc-tamil-nadu-code-ir-ii-register-of-membership-and-subscription":   25,
	"karma-lc-tamil-nadu-code-oshwc-xviii-e-home-worker-s-employment-register": 13,
	"karma-lc-tamil-nadu-code-oshwc-xviii-f-register-of-overtime-work":         13,
}

// ruleHandEntryRows rules the fixed number of empty rows for the form (see
// handEntryFixedRows) in the room points of the first page, or, for a
// hand-entry form without a fixed count, as many rows of at least
// handRowMinH (otherwise the page minimum) as fit. The rows are of equal
// height, sized so they fill the room down to the note on one page.
func (lp *layoutPlan) ruleHandEntryRows(m *docModel, room, minRowH float64) {
	n, fixed := handEntryFixedRows[m.Entry.ID]
	if !fixed {
		rh := math.Max(minRowH, handRowMinH)
		n = int(math.Floor((room + 1e-6) / (rh + rowSlack)))
		if n <= 0 {
			rh = minRowH
			n = int(math.Floor((room + 1e-6) / (rh + rowSlack)))
		}
	}
	if n <= 0 || room-float64(n)*rowSlack <= 0 {
		return
	}
	// Share the leftover space so the rows fill the page down to the note.
	rh := math.Floor((room-float64(n)*rowSlack)/float64(n)*100) / 100
	for k := 0; k < n; k++ {
		lp.Cells = append(lp.Cells, make([][]string, len(m.Columns)))
		lp.RowH = append(lp.RowH, rh)
	}
}
