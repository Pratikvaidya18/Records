// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

// Layout repairs applied after the catalogues load (PG-27). Each repair is
// recorded in the entry's notes so the change is visible to reviewers; the
// embedded catalogue files stay as generated.
//
//   - Establishment-level registers whose columns take no employee data are
//     marked as filled by hand, so they print as a ruled form instead of being
//     blocked as a layout with no bindings.
//   - Owner templates whose file is a placeholder (one heading, no columns)
//     take their columns from the bound layout of the same form for the same
//     state, so the obligation renders.

import (
	"fmt"
	"regexp"
	"strings"

	"interim-registers/workforce"
)

// handFilledRepairs: format id -> title fix ("" = keep) and the reason.
var handFilledRepairs = map[string]struct{ title, why string }{
	"karma-lc-central-code-ir-iii-register-for-certifide-standing-orders": {"Register for Certified Standing Orders",
		"Columns describe the establishment's standing orders, filled by hand; title corrected from \"Certifide\"."},
	"karma-ol-central-clra-xii-register-of-contractors": {"",
		"Contractor details (name, nature and location of work, period, maximum workmen) are filled by hand by the principal employer."},
}

var partRe = regexp.MustCompile(`(?i)(?:^|[-\s])part[-\s](ii|i)(?:$|[-\s])`)

func formPart(e workforce.FormatEntry) string {
	if m := partRe.FindStringSubmatch(e.ID + " " + e.Title); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

func dataBound(b string) bool {
	return b != "" && b != BlankByDesign && b != "calc.serial" && !strings.HasPrefix(b, "loc.") &&
		!strings.HasPrefix(b, "org.") && !strings.HasPrefix(b, "sign.") && !strings.HasPrefix(b, "calc.period") && !strings.HasPrefix(b, ConstPrefix)
}

func boundColumns(e workforce.FormatEntry) int {
	n := 0
	for _, c := range e.Columns {
		if dataBound(c.Binding) {
			n++
		}
	}
	return n
}

// placeholderTemplate reports an owner template whose file has no real columns.
func placeholderTemplate(e workforce.FormatEntry) bool {
	return e.Source.Origin == OwnerTemplateOrigin && len(e.Columns) <= 1 && boundColumns(e) == 0
}

// layoutSibling finds the bound layout of the same form and state for a
// placeholder: same part (Part I / Part II) when the placeholder names one,
// preferring the same Act, then the most bound columns.
func layoutSibling(c *Catalogue, p workforce.FormatEntry) (workforce.FormatEntry, bool) {
	part := formPart(p)
	var best workforce.FormatEntry
	bestScore := -1
	for _, e := range c.entries {
		if e.ID == p.ID || e.State != p.State || e.FormCode != p.FormCode || placeholderTemplate(e) || boundColumns(e) == 0 {
			continue
		}
		if part != "" && formPart(e) != part {
			continue
		}
		score := boundColumns(e)
		if e.ActCode == p.ActCode {
			score += 1000
		}
		if score > bestScore {
			best, bestScore = e, score
		}
	}
	return best, bestScore >= 0
}

// applyLayoutRepairs applies the repairs above to c.
func applyLayoutRepairs(c *Catalogue) error {
	var fixed []workforce.FormatEntry
	for id, r := range handFilledRepairs {
		e, ok := c.Get(id)
		if !ok {
			continue
		}
		e.Columns = append([]workforce.Column(nil), e.Columns...)
		for i := range e.Columns {
			if e.Columns[i].Binding == "" {
				e.Columns[i].Binding, e.Columns[i].Confidence = BlankByDesign, 1
			}
		}
		if r.title != "" {
			e.Title = r.title
		}
		e.Notes = append(append([]string(nil), e.Notes...), "Layout repair: "+r.why)
		fixed = append(fixed, e)
	}
	for _, p := range c.entries {
		if !placeholderTemplate(p) {
			continue
		}
		s, ok := layoutSibling(c, p)
		if !ok {
			continue
		}
		p.Columns = append([]workforce.Column(nil), s.Columns...)
		p.HeaderFields = append([]workforce.HeaderField(nil), s.HeaderFields...)
		if len(s.FooterLines) > 0 {
			p.FooterLines = append([]string(nil), s.FooterLines...)
		}
		if s.Orientation != "" {
			p.Orientation = s.Orientation
		}
		p.Notes = append(append([]string(nil), p.Notes...),
			fmt.Sprintf("Layout repair: the owner template file is a placeholder (one heading, no columns); columns taken from %s, the same form for %s.", s.ID, s.State))
		fixed = append(fixed, p)
	}
	if len(fixed) == 0 {
		return nil
	}
	return c.Override(fixed)
}
