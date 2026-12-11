// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor Phase 1a: the layout version used for a period is the one
// in force for that period (Pratik, 10 Dec 2026). Registers (PDF and XLSX,
// first runs and reprints), bundle titles and paths, the quick summary, the
// print checklist and returns that use an editor layout all resolve through
// govResolve. A later version is never used for an earlier period; when a
// format has versions but none covers the period, the caller refuses or warns.

import (
	"fmt"
	"net/http"
	"strings"

	"interim-registers/editor"
	"interim-registers/workforce"
)

// govResolved is the outcome of picking the builder version for a period.
type govResolved struct {
	Entry   workforce.FormatEntry
	Page    *GovLayoutPage
	Version *GovLibraryPublication // nil when the base catalogue entry applies
	OK      bool
	// Reason is set when OK is false: "not_found" (no such format for this
	// org) or "no_version_for_period" (the format has published versions,
	// none of which is in force for the period).
	Reason string
	// Covers lists the effective intervals of the org's versions, for the
	// "no version for this period" message.
	Covers []string
}

// govResolve picks the version an org renders for formatID in a YYYY-MM
// wage period: the version whose effective dates cover the period (its
// first day, else a version that starts inside it). A later version is
// never used for an earlier period, so a reprint or a backdated period gets
// the version that was in force then. Without a valid period (blank format
// preview) the library entry in force today is returned.
func (s *Server) govResolve(orgID, formatID, period string) govResolved {
	g := &s.gov
	if g.ready && validPeriod(period) {
		g.mu.RLock()
		versions := g.versions[formatID]
		g.mu.RUnlock()
		var mine []GovLibraryPublication
		for _, v := range versions {
			if v.Scope != "org" || v.TargetOrgID == orgID {
				mine = append(mine, v)
			}
		}
		if v, ok := editor.VersionForPeriod(mine, period); ok {
			page := v.Page
			return govResolved{Entry: v.Entry, Page: &page, Version: &v, OK: true}
		}
		if len(mine) > 0 && !mine[0].ReplacesBase {
			covers := make([]string, 0, len(mine))
			for _, v := range mine {
				from, to := v.EffectiveFrom, v.EffectiveTo
				if from == "" {
					from = "the beginning"
				}
				if to == "" {
					to = "open-ended"
				}
				covers = append(covers, fmt.Sprintf("version %d: %s to %s", v.Version, from, to))
			}
			return govResolved{Reason: "no_version_for_period", Covers: covers} // the format starts later, or its versions end before
		}
		if len(mine) > 0 {
			e, ok := g.baseLib.Get(formatID)
			if !ok {
				return govResolved{Reason: "not_found"}
			}
			return govResolved{Entry: e, OK: true}
		}
	}
	e, ok := s.libFor(orgID).Get(formatID)
	if !ok {
		return govResolved{Reason: "not_found"}
	}
	return govResolved{Entry: e, OK: true}
}

// govNoVersionError is the clear refusal when a format has published
// versions but none is in force for the period being processed.
func govNoVersionError(formatID, period string, covers []string) error {
	return fmt.Errorf("NO_VERSION_FOR_PERIOD: no published version of format %s is in force for %s (%s); publish a version effective for that period, the latest version is not used in its place",
		formatID, period, strings.Join(covers, "; "))
}

// returnLayoutForPeriod is the editor layout a return uses for its period.
// publishedReturnLayout chooses the format; the entry rendered is then the
// version of that format in force for the return's period (govResolve), not
// the version in force today, so a backdated or regenerated return keeps the
// layout of its own period. When the format has no version in force for the
// period, nil is returned and the return keeps its built-in layout, as when
// nothing is published; the second value carries the reason.
func (s *Server) returnLayoutForPeriod(orgID string, it workforce.ReturnDue) (*workforce.FormatEntry, string) {
	lib := s.libFor(orgID)
	var pick *workforce.FormatEntry
	if fid := s.govReturnMapping(orgID, it); fid != "" { // 1-E: an explicit mapping wins over the title heuristic
		if e, ok := lib.Get(fid); ok {
			pick = &e
		}
	}
	if pick == nil {
		pick = publishedReturnLayout(lib, it)
	}
	if pick == nil {
		return nil, ""
	}
	rv := s.govResolve(orgID, pick.ID, it.Period)
	if !rv.OK {
		if rv.Reason == "no_version_for_period" {
			return nil, govNoVersionError(pick.ID, it.Period, rv.Covers).Error()
		}
		return nil, ""
	}
	e := rv.Entry
	return &e, ""
}

// govVersionView is the read-only version information a client sees (D8):
// version numbers and effective dates only, no layout ids, hashes or names.
type govVersionView struct {
	Version       int    `json:"version"`
	EffectiveFrom string `json:"effective_from"`
	EffectiveTo   string `json:"effective_to,omitempty"`
}

// handleLibraryVersions answers GET /library/{id}/versions[?period=YYYY-MM]:
// the published versions of a format visible to the caller's org and, for a
// period, the version in force for it. Read-only for every role (D8).
func (s *Server) handleLibraryVersions(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	period := r.URL.Query().Get("period")
	if period != "" && !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	if _, ok := s.libFor(a.Org.ID).Get(p["id"]); !ok {
		return errNotFoundAPI
	}
	out := map[string]any{"format_id": p["id"], "read_only": true, "versions": []govVersionView{}}
	g := &s.gov
	if g.ready {
		g.mu.RLock()
		versions := g.versions[p["id"]]
		g.mu.RUnlock()
		list := []govVersionView{}
		for _, v := range versions {
			if v.Scope != "org" || v.TargetOrgID == a.Org.ID {
				list = append(list, govVersionView{Version: v.Version, EffectiveFrom: v.EffectiveFrom, EffectiveTo: v.EffectiveTo})
			}
		}
		out["versions"] = list
	}
	if period != "" {
		out["period"] = period
		rv := s.govResolve(a.Org.ID, p["id"], period)
		switch {
		case rv.OK && rv.Version != nil:
			out["in_force"] = govVersionView{Version: rv.Version.Version, EffectiveFrom: rv.Version.EffectiveFrom, EffectiveTo: rv.Version.EffectiveTo}
			out["source"] = "editor"
		case rv.OK:
			out["source"] = "catalogue"
		default:
			out["source"] = "none"
			out["reason"] = rv.Reason
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
