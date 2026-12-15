// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

// HeadingsRefusal is the reason a format is refused for want of verified
// column headings, or "" when it is not (FormatEntry.HeadingsUnverified).
// Records never prints a statutory register under placeholder ("Column3") or
// OCR-garbled headings: such a format is refused until its headings are read
// from the official Gazette or rules text.
func (f FormatEntry) HeadingsRefusal() string {
	if f.HeadingsUnverified == "" {
		return ""
	}
	return "Column headings not yet verified from the Gazette: " + f.HeadingsUnverified
}
