// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register Editor Phase 1a access rules (Pratik, 10 Dec 2026):
//
//   - D1: client users never edit templates; Karma staff edit and clients
//     only view. Every /gov/* template write already passes govGuard (the
//     platform org, or the Karma desk's System Administrator / Vertical
//     Head); the legacy /api/register-layouts builder, reachable by any
//     signed-in tenant through LegacyGate, now refuses writes the same way.
//   - D4: a locked portal-exact format (FormatEntry.Lock ==
//     "statutory_locked") may be changed, unlocked, copied into a new draft,
//     restored or archived only by a System Administrator or a Vertical
//     Head. Which formats are locked is catalogue / editor data set by those
//     roles; no format is marked locked by code.

import (
	"net/http"
	"strings"

	"interim-registers/workforce"
)

const govLockStatutory = "statutory_locked"

// govLockAdmin is a System Administrator or Vertical Head acting in their
// own right (not under a support grant).
func govLockAdmin(a *authCtx) bool {
	if a == nil || a.Grant != nil {
		return false
	}
	return a.Role.ID == "platform_admin" || a.Role.ID == "karma_vertical_head"
}

// govLockGate refuses a change that touches a locked format (any of the
// entries: the stored draft, the new draft, a restored or copied source)
// unless the caller may change locked formats.
func govLockGate(a *authCtx, entries ...workforce.FormatEntry) *apiError {
	locked := false
	for _, e := range entries {
		switch e.Lock {
		case "":
		case govLockStatutory:
			locked = true
		default:
			return errf(http.StatusUnprocessableEntity, "invalid_lock", "lock must be empty or %q", govLockStatutory)
		}
	}
	if locked && !govLockAdmin(a) {
		return &apiError{Status: http.StatusForbidden, Code: "locked_format",
			Msg: "this is a locked portal-exact format; only a System Administrator or Vertical Head can change it"}
	}
	return nil
}

// legacyTemplateWriteGate keeps the legacy register-layout builder view-only
// for client users (D1): writes need the same governance access as /gov/*.
func legacyTemplateWriteGate(r *http.Request, a *authCtx) *apiError {
	if !isMutating(r.Method) {
		return nil
	}
	if r.URL.Path != "/api/register-layouts" && !strings.HasPrefix(r.URL.Path, "/api/register-layouts/") {
		return nil
	}
	if govGuard(a) != nil {
		return &apiError{Status: http.StatusForbidden, Code: "templates_view_only",
			Msg: "register templates are edited by the Karma team; client users can view them only"}
	}
	return nil
}
