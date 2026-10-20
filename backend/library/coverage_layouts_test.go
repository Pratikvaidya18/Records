// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

import (
	"regexp"
	"strings"
	"testing"
)

var covSHA = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Layouts added for state coverage must carry their provenance: the source
// document's sha256 and a citation naming where it came from, and the owner's
// generic templates must say they are not official specimens.
func TestCoverageLayoutsCarryProvenance(t *testing.T) {
	c := mustLoad(t)
	n := map[string]int{}
	for _, e := range c.All() {
		o := e.Source.Origin
		if o != ResearchedOrigin && o != OwnerTemplateOrigin {
			continue
		}
		n[o]++
		switch {
		case !covSHA.MatchString(e.Source.SHA256):
			t.Errorf("%s: sha256 %q", e.ID, e.Source.SHA256)
		case e.Source.Cite == "" || e.Source.Path == "":
			t.Errorf("%s: no citation or source path", e.ID)
		case e.Regime != "pre_code" || e.ValidTo != "2025-11-20":
			t.Errorf("%s: regime %s valid_to %s", e.ID, e.Regime, e.ValidTo)
		case o == ResearchedOrigin && (e.Source.Type != "researched" || !strings.Contains(e.Source.Cite, "https://labour.py.gov.in/")):
			t.Errorf("%s: researched layout without official URL: %+v", e.ID, e.Source)
		case o == OwnerTemplateOrigin && (e.Source.Type != "owner_template" || !strings.Contains(e.Source.Cite, "not an official form specimen")):
			t.Errorf("%s: owner template not marked as generic: %+v", e.ID, e.Source)
		}
		bound := 0
		for _, col := range e.Columns {
			if col.Binding != "" && col.Binding != "calc.serial" {
				bound++
			}
		}
		for _, h := range e.HeaderFields {
			if h.Binding != "" {
				bound++
			}
		}
		if bound == 0 {
			t.Errorf("%s: no data binding", e.ID)
		}
	}
	if n[ResearchedOrigin] < 6 || n[OwnerTemplateOrigin] < 600 {
		t.Fatalf("coverage layouts: %v", n)
	}
}
