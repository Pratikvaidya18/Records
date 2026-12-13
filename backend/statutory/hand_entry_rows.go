// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import "math"

// Empty ruled rows on hand-entry reference copies.
//
// A register marked hand_entry (TN IR Form II, TN OSHWC Forms XVIII-E and
// XVIII-F) prints the establishment particulars, the form's column grid and a
// note that the entries are made by hand. Without rows the grid had nothing
// to write in, so the layout rules the rest of the first page with empty
// rows under the column headings, sized for handwriting, and keeps the note
// under them. The rows exist only in the printed layout: the model (and the
// XLSX copy, which carries the note) is unchanged.

// handRowMinH is the smallest height of a ruled hand-entry row (about 7 mm),
// enough to write a line by hand.
const handRowMinH = 20.0

// handEntryRuled reports whether m is a hand-entry reference copy.
func handEntryRuled(m *docModel) bool {
	return m.Entry.HandEntry && m.Mode == modeEstablish && len(m.Rows) == 0 && len(m.Columns) > 0
}

// ruleHandEntryRows fills room points of the first page with empty ruled
// rows of equal height (at least handRowMinH, otherwise the page minimum).
func (lp *layoutPlan) ruleHandEntryRows(m *docModel, room, minRowH float64) {
	rh := math.Max(minRowH, handRowMinH)
	n := int(math.Floor((room + 1e-6) / (rh + rowSlack)))
	if n <= 0 {
		rh = minRowH
		n = int(math.Floor((room + 1e-6) / (rh + rowSlack)))
	}
	if n <= 0 {
		return
	}
	// Share the leftover space so the rows fill the page down to the note.
	rh = math.Floor((room-float64(n)*rowSlack)/float64(n)*100) / 100
	for k := 0; k < n; k++ {
		lp.Cells = append(lp.Cells, make([][]string, len(m.Columns)))
		lp.RowH = append(lp.RowH, rh)
	}
}
