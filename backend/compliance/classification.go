// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package compliance

import (
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Organisation component decisions for the Code on Wages 2019 s.2(y)
// (workforce.WageComponentClass). The platform records one decision per
// earning key; the engine applies them in the 50% proviso. A key s.2(y)
// does not name and nobody has decided is unknown (R08.06): the results
// that depend on it are not computed. Basic pay and DA are
// wages by the definition itself and cannot be reclassified.
const (
	ClassWages    = "wages"
	ClassExcluded = "excluded"
	ClassNotWages = "not_wages"
)

// S2yClauses are the exclusion clauses of s.2(y), as summarised for the
// classification screen.
var S2yClauses = map[string]string{
	"a": "bonus payable under any law, not part of the remuneration under the terms of employment",
	"b": "value of house accommodation, light, water, medical attendance or other amenity excluded by general or special order",
	"c": "employer contribution to any pension or provident fund, and interest on it",
	"d": "conveyance allowance or the value of any travelling concession",
	"e": "sum paid to defray special expenses entailed by the nature of the employment",
	"f": "house rent allowance",
	"g": "remuneration payable under an award or settlement or order of a court or tribunal",
	"h": "overtime allowance",
	"i": "commission payable to the employee",
	"j": "gratuity payable on the termination of employment",
	"k": "retrenchment compensation or other retirement benefit, or ex gratia payment on termination",
}

// proviso50 are the clauses whose payments count towards the first proviso
// (payments under clauses (a) to (i) above one half are deemed wages).
var proviso50 = map[string]bool{"a": true, "b": true, "c": true, "d": true, "e": true, "f": true, "g": true, "h": true, "i": true}

// ValidWageClass reports whether a decision is well formed for key.
func ValidWageClass(key string, d workforce.WageComponentClass) bool {
	if key == "basic" || key == "da" {
		return d.Class == ClassWages && d.Clause == ""
	}
	switch d.Class {
	case ClassWages, ClassNotWages:
		return d.Clause == ""
	case ClassExcluded:
		_, ok := S2yClauses[d.Clause]
		return ok
	}
	return false
}

// NamedInS2Y reports whether s.2(y) itself settles the treatment of key
// without an organisation decision: basic pay and DA, the allowances the
// exclusion clauses name, and items of other periods. Any other key is
// unknown until the organisation classifies it (R08.06).
func NamedInS2Y(key string) bool {
	return key == "basic" || key == "da" || excludedKeys[key] != "" || outsideMonth[key]
}

// DefaultWageTreatment describes what the engine does for key without an
// organisation decision (shown next to "not classified").
func DefaultWageTreatment(key string) string {
	switch {
	case key == "basic" || key == "da":
		return "wages (named in s.2(y))"
	case excludedKeys[key] != "":
		return "counted as excluded: " + excludedKeys[key]
	case outsideMonth[key]:
		return "left out of the monthly test (relates to other periods or leave)"
	}
	return "unknown until classified: results that depend on it are not computed"
}

// WithWageClassification returns a copy of the engine that applies cls
// (invalid entries are ignored). The receiver is unchanged.
func (e *Engine) WithWageClassification(cls map[string]workforce.WageComponentClass) workforce.Compliance {
	cp := *e
	cp.cls = map[string]workforce.WageComponentClass{}
	for k, d := range cls {
		if ValidWageClass(k, d) && k != "basic" && k != "da" {
			cp.cls[k] = d
		}
	}
	if len(cp.cls) == 0 {
		cp.cls = nil
	}
	return &cp
}

var _ workforce.WageClassifier = (*Engine)(nil)

func (e *Engine) classificationSummary() string {
	keys := make([]string, 0, len(e.cls))
	for k := range e.cls {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		d := e.cls[k]
		s := k + " " + strings.ReplaceAll(d.Class, "_", " ")
		if d.Clause != "" {
			s += " (" + d.Clause + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}
