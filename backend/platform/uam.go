package platform

// User access is not a fixed role. A role is a starting template. Each
// person then has ticks for every menu and every action: view, add, edit,
// delete, approve, download. Notifications are ticks too.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type uamAction struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type uamRow struct {
	ID    string   `json:"id"`
	Group string   `json:"group"`
	Label string   `json:"label"`
	Caps  []string `json:"caps"` // capabilities this row's ticks grant
}

type uamGrant struct {
	Ticks  map[string]map[string]bool `json:"ticks"` // row id -> action id -> on
	Notify uamNotify                  `json:"notify"`
}

type uamNotify struct {
	Email    bool     `json:"email"`
	WhatsApp bool     `json:"whatsapp"`
	Events   []string `json:"events"`
}

var uamActions = []uamAction{
	{ID: "view", Label: "View"},
	{ID: "add", Label: "Add"},
	{ID: "edit", Label: "Edit"},
	{ID: "delete", Label: "Delete"},
	{ID: "approve", Label: "Approve"},
	{ID: "download", Label: "Download"},
	{ID: "export", Label: "Export"},
	{ID: "configure", Label: "Configure"},
}

var uamRows = []uamRow{
	{ID: "PUB01", Group: "Public", Label: "Records home", Caps: []string{"workspace.read"}},
	{ID: "PUB02", Group: "Public", Label: "Pricing and plan comparison", Caps: []string{"workspace.read"}},
	{ID: "PUB03", Group: "Public", Label: "Coverage matrix", Caps: []string{"workspace.read"}},
	{ID: "PUB06", Group: "Public", Label: "Help and product status", Caps: []string{"workspace.read"}},
	{ID: "HOME01", Group: "Desk", Label: "MySpace", Caps: []string{"workspace.read"}},
	{ID: "HOME02", Group: "Desk", Label: "Workspace overview", Caps: []string{"workspace.read"}},
	{ID: "HOME03", Group: "Desk", Label: "Work queue and history", Caps: []string{"workspace.read", "run.read"}},
	{ID: "HOME04", Group: "Desk", Label: "My approvals", Caps: []string{"workspace.read"}},
	{ID: "ORG01", Group: "Organisation", Label: "Companies and group", Caps: []string{"organization.manage"}},
	{ID: "grp.create", Group: "Organisation", Label: "Create a new group", Caps: []string{"tenant.create"}},
	{ID: "ORG02", Group: "Organisation", Label: "Company profile and history", Caps: []string{"organization.manage"}},
	{ID: "ORG03", Group: "Organisation", Label: "Establishments and locations", Caps: []string{"location.read", "location.manage"}},
	{ID: "loc.add", Group: "Organisation · locations", Label: "Add one location", Caps: []string{"location.manage"}},
	{ID: "loc.bulk", Group: "Organisation · locations", Label: "Bulk upload locations", Caps: []string{"location.manage"}},
	{ID: "loc.merge", Group: "Organisation · locations", Label: "Merge a client site or remote group", Caps: []string{"location.manage"}},
	{ID: "loc.weekly", Group: "Organisation · locations", Label: "Set weekly offs (company, location, department, category)", Caps: []string{"location.manage"}},
	{ID: "ORG04", Group: "Organisation", Label: "People and access", Caps: []string{"access.manage"}},
	{ID: "uam.ticks", Group: "Organisation · access", Label: "Tick another person's access", Caps: []string{"access.manage"}},
	{ID: "uam.notify", Group: "Organisation · access", Label: "Turn a person's mail or WhatsApp on or off", Caps: []string{"access.manage"}},
	{ID: "CON01", Group: "Clients", Label: "Client portfolio", Caps: []string{"client.read", "client.manage"}},
	{ID: "CON02", Group: "Clients", Label: "Client engagement and scope of work", Caps: []string{"client.manage"}},
	{ID: "scope.file", Group: "Clients", Label: "Attach a masked agreement page", Caps: []string{"client.manage"}},
	{ID: "CTR01", Group: "Clients", Label: "Contractor employers and client sites", Caps: []string{"client.read"}},
	{ID: "CTR02", Group: "Clients", Label: "Worker assignments", Caps: []string{"client.read"}},
	{ID: "RUN01", Group: "Prepare", Label: "Run details and scope", Caps: []string{"run.read"}},
	{ID: "RUN02", Group: "Prepare", Label: "Applicability by Act", Caps: []string{"applicability.read"}},
	{ID: "RUN03", Group: "Prepare", Label: "Upload or connect source", Caps: []string{"source.read", "source.write"}},
	{ID: "RUN04", Group: "Prepare", Label: "Source discovery and evidence", Caps: []string{"source.read"}},
	{ID: "RUN05", Group: "Prepare", Label: "Map fields and review overrides", Caps: []string{"mapping.read", "mapping.write"}},
	{ID: "map.template", Group: "Prepare · mapping", Label: "Save a company mapping template", Caps: []string{"mapping.write"}},
	{ID: "map.override", Group: "Prepare · mapping", Label: "Override a synonym or AI suggestion", Caps: []string{"mapping.write"}},
	{ID: "RUN06", Group: "Prepare", Label: "Input templates and synonyms", Caps: []string{"mapping.read"}},
	{ID: "RUN07", Group: "Prepare", Label: "Facts and component classification", Caps: []string{"fact.read"}},
	{ID: "RUN08", Group: "Prepare", Label: "Mandatory checks and anomaly report", Caps: []string{"validation.read", "validation.run"}},
	{ID: "RUN09", Group: "Prepare", Label: "Missing information requests", Caps: []string{"validation.read"}},
	{ID: "RUN10", Group: "Prepare", Label: "Advisory report", Caps: []string{"advisory.read"}},
	{ID: "val.bypass", Group: "Prepare · validation", Label: "Print even if a statutory check failed", Caps: []string{"output.create"}},
	{ID: "RUN11", Group: "Prepare", Label: "Choose registers and formats", Caps: []string{"output.read", "output.create"}},
	{ID: "reg.one", Group: "Prepare · registers", Label: "Produce one register", Caps: []string{"output.create"}},
	{ID: "reg.bulk", Group: "Prepare · registers", Label: "Produce a bulk set", Caps: []string{"output.create"}},
	{ID: "reg.version", Group: "Prepare · registers", Label: "Choose old-law or labour-code version", Caps: []string{"output.create"}},
	{ID: "RUN12", Group: "Prepare", Label: "Review and exact-version approval", Caps: []string{"output.read"}},
	{ID: "RUN13", Group: "Prepare", Label: "Processing and recovery", Caps: []string{"job.read"}},
	{ID: "RUN14", Group: "Prepare", Label: "On-screen preview and PDF download", Caps: []string{"output.read"}},
	{ID: "RUN15", Group: "Prepare", Label: "Secure delivery and receipts", Caps: []string{"output.read"}},
	{ID: "xls.request", Group: "Prepare · downloads", Label: "Request an Excel file", Caps: []string{"output.read"}},
	{ID: "xls.approve", Group: "Prepare · downloads", Label: "Approve someone else's Excel request", Caps: []string{"output.create"}},
	{ID: "RET01", Group: "Returns", Label: "Returns overview", Caps: []string{"return.write"}},
	{ID: "RET02", Group: "Returns", Label: "Return workbench", Caps: []string{"return.write"}},
	{ID: "RET03", Group: "Returns", Label: "Obligations, reminders and filing evidence", Caps: []string{"return.write"}},
	{ID: "ret.file", Group: "Returns", Label: "Record that a return was filed", Caps: []string{"return.write"}},
	{ID: "REP01", Group: "Records", Label: "Documents and evidence repository", Caps: []string{"repository.read"}},
	{ID: "REP02", Group: "Records", Label: "Inspection pack builder", Caps: []string{"inspection.read"}},
	{ID: "pack.sign", Group: "Records", Label: "Sign a pack for a client, auditor or inspection", Caps: []string{"inspection.read"}},
	{ID: "KAR01", Group: "Karma", Label: "Karma service queue", Caps: []string{"service.read", "service.manage"}},
	{ID: "KAR02", Group: "Karma", Label: "Managed-service case", Caps: []string{"service.work"}},
	{ID: "GOV01", Group: "Governance", Label: "Register and layout builder", Caps: []string{"layout.read", "layout.write"}},
	{ID: "GOV02", Group: "Governance", Label: "Legal sources and effective-dated rules", Caps: []string{"layout.read"}},
	{ID: "GOV03", Group: "Governance", Label: "Sandbox and regression evidence", Caps: []string{"layout.read"}},
	{ID: "GOV04", Group: "Governance", Label: "Review, publication and rollback", Caps: []string{"layout.write"}},
	{ID: "GOV05", Group: "Governance", Label: "Screen and workflow configuration", Caps: []string{"policy.write"}},
	{ID: "ADM01", Group: "Administration", Label: "CMS and product labels", Caps: []string{"policy.write"}},
	{ID: "ADM02", Group: "Administration", Label: "Pricing and entitlement configuration", Caps: []string{"policy.write"}},
	{ID: "ADM03", Group: "Administration", Label: "Billing, checkout and invoices", Caps: []string{"billing.manage"}},
	{ID: "ADM04", Group: "Administration", Label: "Audit, privacy, retention and support access", Caps: []string{"audit.platform"}},
	{ID: "ADM05", Group: "Administration", Label: "Processing operations", Caps: []string{"audit.platform"}},
	{ID: "wage.grain", Group: "Prepare · wages", Label: "Set daily rate or amount paid each day", Caps: []string{"source.write"}},
	{ID: "wage.handoff", Group: "Prepare · wages", Label: "Hand a restructure to the wages product", Caps: []string{"validation.run"}},
	// Support access (11 Dec 2026, Pratik): what a support person (for
	// example a Karma operator) may do in a client workspace opened under a
	// support grant. Inside a client their rights are the grant's rights
	// narrowed to what this person's own ticks give (actingCtx in
	// admin_grants.go), unless ACT.full is ticked, which lets the grant's
	// full rights through. The default ticks of a role are data
	// (uam_role_defaults.v1.json), editable per role (PUT /uam/roles) and per
	// person (PUT /members/{id}/grants).
	{ID: "ACT.full", Group: "Support access", Label: "Full rights of the grant inside a client (not limited to the ticks below)", Caps: []string{"support.unrestricted"}},
	{ID: "ACT.view", Group: "Support access", Label: "View runs, registers, returns, advisory and chaser history", Caps: append(append([]string{}, readCaps...), "advisory.read", "delivery.read", "task.read")},
	{ID: "ACT.rerun", Group: "Support access", Label: "Re-run processing", Caps: []string{"validation.run", "output.create"}},
	{ID: "ACT.chase", Group: "Support access", Label: "Send chasers and information requests", Caps: []string{"task.write", "collection.write"}},
}

// uamRowsAddedLater are rows added after grant files were already saved
// (grp.create, 9 Dec 2026). A saved grant that has no entry for such a row
// was written before the row existed, so the missing row does not turn an
// "every tick on" grant into a partial one.
var uamRowsAddedLater = map[string]bool{"grp.create": true, "ACT.full": true, "ACT.view": true, "ACT.rerun": true, "ACT.chase": true}

var uamEvents = []string{"register_ready", "validation_failed", "return_due", "access_changed"}

func (s *Server) uamPath(orgID, userID string) string {
	return filepath.Join(s.cfg.DataDir, "uam", orgID, userID+".json")
}

func (s *Server) readGrant(orgID, userID string) uamGrant {
	g, _ := s.readGrantOK(orgID, userID)
	return g
}

// readGrantOK reads the person's grant; ok is false when none was saved.
func (s *Server) readGrantOK(orgID, userID string) (uamGrant, bool) {
	if pool := s.tenantDocPool(); pool != nil {
		g := uamGrant{Ticks: map[string]map[string]bool{}}
		b, ok, err := tenantDocGet(context.Background(), pool, orgID, docGrant, userID, s.uamPath(orgID, userID))
		if err != nil || !ok {
			return g, false
		}
		_ = json.Unmarshal(b, &g)
		if g.Ticks == nil {
			g.Ticks = map[string]map[string]bool{}
		}
		return g, true
	}
	if _, err := os.Stat(s.uamPath(orgID, userID)); err != nil {
		return uamGrant{Ticks: map[string]map[string]bool{}}, false
	}
	return s.readGrantFile(orgID, userID), true
}

func (s *Server) readGrantFile(orgID, userID string) uamGrant {
	b, err := os.ReadFile(s.uamPath(orgID, userID))
	if err != nil {
		return uamGrant{Ticks: map[string]map[string]bool{}}
	}
	var g uamGrant
	_ = json.Unmarshal(b, &g)
	if g.Ticks == nil {
		g.Ticks = map[string]map[string]bool{}
	}
	return g
}

func (s *Server) writeGrant(orgID, userID string, g uamGrant) error {
	if pool := s.tenantDocPool(); pool != nil {
		return tenantDocPut(context.Background(), pool, orgID, docGrant, userID, g)
	}
	if err := os.MkdirAll(filepath.Dir(s.uamPath(orgID, userID)), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.uamPath(orgID, userID), b)
}

// applyGrant overlays the person's ticks on the role. A tick grants the
// row's capabilities. An explicit untick of view removes them. No grant
// file means the role stands as it is.
func (s *Server) applyGrant(a *authCtx) {
	if a == nil || a.User.ID == "" {
		return
	}
	s.resolveCustomRole(a)
	defer capReviewRoleWrites(a) // role_enforcement.go: ticks never give a review-only role preparer writes
	g, saved := s.readGrantOK(a.Org.ID, a.User.ID)
	if !saved {
		if c, ok := s.readCustomRole(a.Org.ID, a.User.Role); ok {
			g := uamGrant{Ticks: c.Ticks}
			s.overlayTicks(a, g)
		} else if t := seededRoleTicks(a.User.Role); len(t) > 0 {
			s.overlayTicks(a, uamGrant{Ticks: t}) // the role's seeded default ticks (uam_role_defaults.v1.json)
		}
		return
	}
	s.overlayTicks(a, g)
	a.Notify = g.Notify
}

// resolveCustomRole gives a user whose role is one of the org's custom roles
// (Members → Save as role) that role's identity: its label, the workspace
// of the org's kind, and the two capabilities every signed-in role has
// (workspace.read, context.set — no access row carries them). Its ticks are
// then overlaid by applyGrant on every request, so the backend, not only the
// menu, enforces a custom role on every capability-guarded route.
func (s *Server) resolveCustomRole(a *authCtx) {
	if a == nil || a.Role.ID != "" || a.User.Role == "" {
		return
	}
	c, ok := s.readCustomRole(a.Org.ID, a.User.Role)
	if !ok {
		return
	}
	ws := roleTable[defaultAdminRole(a.Org.Kind)].Workspace
	a.Role = roleDef{ID: c.ID, Label: c.Label, Workspace: ws, OrgKinds: []string{a.Org.Kind}}
	a.caps["workspace.read"], a.caps["context.set"] = true, true
}

func (s *Server) overlayTicks(a *authCtx, g uamGrant) {
	// Rows share capabilities (output.create is on RUN11, reg.one, reg.bulk,
	// xls.approve…). A capability is granted when ANY ticked row names it,
	// and removed only when an unticked row names it and no ticked row does,
	// so unticking one sub-row never takes away what another ticked row gives.
	allOn := true
	granted, revoked := map[string]bool{}, map[string]bool{}
	for _, row := range uamRows {
		ticks := g.Ticks[row.ID]
		if ticks == nil {
			if !uamRowsAddedLater[row.ID] {
				allOn = false
			}
			continue
		}
		on := false
		for _, act := range uamActions {
			if ticks[act.ID] {
				on = true
			} else {
				allOn = false
			}
		}
		for _, c := range row.Caps {
			if on {
				granted[c] = true
			} else {
				revoked[c] = true
			}
		}
	}
	for c := range revoked {
		if !granted[c] {
			delete(a.caps, c)
		}
	}
	for c := range granted {
		a.caps[c] = true
	}
	// Every tick on is the whole product, including capabilities that
	// belong to a screen but are not named on its row.
	if allOn {
		for _, d := range roleTable {
			for _, c := range d.Caps {
				a.caps[c] = true
			}
		}
	}
	a.Notify = g.Notify
}

// ticksFromRole is the pre-fed set. A role that can do the row's work
// starts with the ticks on. A customisation replaces this set.
func ticksFromRole(role string) map[string]map[string]bool {
	d, ok := roleTable[role]
	if !ok {
		return map[string]map[string]bool{}
	}
	held := map[string]bool{}
	for _, c := range d.Caps {
		held[c] = true
	}
	out := map[string]map[string]bool{}
	for _, row := range uamRows {
		any, write := false, false
		for _, c := range row.Caps {
			if !held[c] {
				continue
			}
			any = true
			if !strings.HasSuffix(c, ".read") {
				write = true
			}
		}
		if !any {
			continue
		}
		out[row.ID] = map[string]bool{"view": true, "download": true}
		if write {
			for _, a := range []string{"add", "edit", "delete", "approve", "export", "configure"} {
				out[row.ID][a] = true
			}
		}
	}
	return out
}

func (s *Server) mayManageAccess(a *authCtx) bool {
	if a == nil {
		return false
	}
	if a.can("access.manage") || a.Role.ID == "platform_admin" || a.Role.ID == "karma_vertical_head" {
		return true
	}
	return false
}

type customRole struct {
	ID    string                     `json:"id"`
	Label string                     `json:"label"`
	Ticks map[string]map[string]bool `json:"ticks"`
}

func (s *Server) rolesDir(orgID string) string {
	return filepath.Join(s.cfg.DataDir, "uam", orgID, "roles")
}

func (s *Server) readCustomRole(orgID, id string) (customRole, bool) {
	if pool := s.tenantDocPool(); pool != nil {
		if id == "" {
			return customRole{}, false
		}
		b, ok, err := tenantDocGet(context.Background(), pool, orgID, docRole, id, filepath.Join(s.rolesDir(orgID), id+".json"))
		var c customRole
		if err != nil || !ok || json.Unmarshal(b, &c) != nil {
			return customRole{}, false
		}
		return c, true
	}
	b, err := os.ReadFile(filepath.Join(s.rolesDir(orgID), id+".json"))
	if err != nil {
		return customRole{}, false
	}
	var c customRole
	if json.Unmarshal(b, &c) != nil {
		return customRole{}, false
	}
	return c, true
}

func (s *Server) listCustomRoles(orgID string) []customRole {
	if pool := s.tenantDocPool(); pool != nil {
		// legacy role files are imported once (kept for one release)
		if ents, err := os.ReadDir(s.rolesDir(orgID)); err == nil {
			for _, e := range ents {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
					s.readCustomRole(orgID, strings.TrimSuffix(e.Name(), ".json"))
				}
			}
		}
		all, err := tenantDocList(context.Background(), pool, orgID, docRole)
		if err != nil {
			return nil
		}
		var out []customRole
		for _, b := range all {
			var c customRole
			if json.Unmarshal(b, &c) == nil {
				out = append(out, c)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out
	}
	ents, err := os.ReadDir(s.rolesDir(orgID))
	if err != nil {
		return nil
	}
	var out []customRole
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if c, ok := s.readCustomRole(orgID, strings.TrimSuffix(e.Name(), ".json")); ok {
			out = append(out, c)
		}
	}
	return out
}

func (s *Server) handleUAMRoles(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !s.mayManageAccess(a) {
		return errForbidden("access.manage")
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": s.listCustomRoles(a.Org.ID)})
	return nil
}

func (s *Server) handleUAMRolePut(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !s.mayManageAccess(a) {
		return errForbidden("access.manage")
	}
	var in customRole
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Label = strings.TrimSpace(in.Label)
	if in.Label == "" || utf8.RuneCountInString(in.Label) > 60 {
		return errf(http.StatusBadRequest, "invalid_label", "name the role, up to 60 characters")
	}
	if in.ID == "" {
		in.ID = "role_" + newID("")[4:]
	}
	// letters, digits, hyphen and underscore only (it names a file); a
	// built-in id is allowed so an org can overlay a built-in role.
	if !safeScopeID(in.ID) {
		return errf(http.StatusBadRequest, "invalid_id", "role id may contain letters, digits, hyphen and underscore")
	}
	id := in.ID
	if pool := s.tenantDocPool(); pool != nil {
		if err := tenantDocPut(r.Context(), pool, a.Org.ID, docRole, id, in); err != nil {
			return storageErr(err)
		}
		writeJSON(w, http.StatusOK, in)
		return nil
	}
	if err := os.MkdirAll(s.rolesDir(a.Org.ID), 0o700); err != nil {
		return storageErr(err)
	}
	b, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return storageErr(err)
	}
	if err := writeFileAtomic(filepath.Join(s.rolesDir(a.Org.ID), id+".json"), b); err != nil {
		return storageErr(err)
	}
	writeJSON(w, http.StatusOK, in)
	return nil
}

func (s *Server) handleUAMCatalogue(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !s.mayManageAccess(a) {
		return errForbidden("access.manage")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"actions": uamActions, "rows": uamRows, "events": uamEvents,
		"note": "A role is a starting template. Consultant preparer means a person who prepares registers for clients handed to them. Change any tick. The ticks are what this person can do.",
	})
	return nil
}

func (s *Server) memberByID(a *authCtx, id string) (User, *apiError) {
	us, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return User{}, repoErr(err)
	}
	for _, u := range us {
		if u.ID == id {
			return u, nil
		}
	}
	return User{}, errNotFoundAPI
}

func (s *Server) handleUAMGet(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if !s.mayManageAccess(a) {
		return errForbidden("access.manage")
	}
	u, e := s.memberByID(a, p["id"])
	if e != nil {
		return e
	}
	g, customised := s.readGrantOK(a.Org.ID, u.ID)
	prefed := ticksFromRole(u.Role)
	for id, t := range seededRoleTicks(u.Role) {
		prefed[id] = t
	}
	if c, ok := s.readCustomRole(a.Org.ID, u.Role); ok && len(c.Ticks) > 0 {
		prefed = c.Ticks
	}
	shown := prefed
	if customised {
		shown = g.Ticks
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": u.ID, "role": u.Role, "prefed": prefed, "ticks": shown, "customised": customised, "notify": g.Notify})
	return nil
}

func (s *Server) handleUAMPut(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if !s.mayManageAccess(a) {
		return errForbidden("access.manage")
	}
	u, e := s.memberByID(a, p["id"])
	if e != nil {
		return e
	}
	var in uamGrant
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Ticks == nil {
		in.Ticks = map[string]map[string]bool{}
	}
	clean := map[string]map[string]bool{}
	known := map[string]bool{}
	for _, row := range uamRows {
		known[row.ID] = true
	}
	for id, ticks := range in.Ticks {
		if !known[id] {
			continue
		}
		clean[id] = map[string]bool{}
		for _, act := range uamActions {
			clean[id][act.ID] = ticks[act.ID]
		}
	}
	in.Ticks = clean
	var events []string
	for _, e := range in.Notify.Events {
		for _, ok := range uamEvents {
			if e == ok {
				events = append(events, e)
			}
		}
	}
	in.Notify.Events = events
	if err := s.writeGrant(a.Org.ID, u.ID, in); err != nil {
		return storageErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": u.ID, "ticks": in.Ticks, "notify": in.Notify})
	return nil
}
