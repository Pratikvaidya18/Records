package platform

// User access is not a fixed role. A role is a starting template. Each
// person then has ticks for every menu and every action: view, add, edit,
// delete, approve, download. Notifications are ticks too.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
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
}

var uamRows = []uamRow{
	{ID: "myspace", Group: "Desk", Label: "MySpace and workspace", Caps: []string{"workspace.read"}},
	{ID: "locations", Group: "Organisation", Label: "Locations and establishments", Caps: []string{"location.read", "location.manage"}},
	{ID: "people", Group: "Organisation", Label: "People and access", Caps: []string{"access.manage"}},
	{ID: "company", Group: "Organisation", Label: "Company and organisation", Caps: []string{"organization.manage"}},
	{ID: "clients", Group: "Clients", Label: "Clients and engagements", Caps: []string{"client.read", "client.manage"}},
	{ID: "upload", Group: "Prepare", Label: "Upload and column mapping", Caps: []string{"source.read", "source.write", "mapping.read", "mapping.write"}},
	{ID: "validation", Group: "Prepare", Label: "Validation and advisory", Caps: []string{"validation.read", "validation.run"}},
	{ID: "registers", Group: "Prepare", Label: "Registers and production", Caps: []string{"output.read", "output.create"}},
	{ID: "downloads", Group: "Prepare", Label: "Download centre", Caps: []string{"output.read", "repository.read"}},
	{ID: "returns", Group: "Prepare", Label: "Returns", Caps: []string{"return.write"}},
	{ID: "notices", Group: "Prepare", Label: "Notices and abstracts", Caps: []string{"workspace.read"}},
	{ID: "inspection", Group: "Prepare", Label: "Inspection packs", Caps: []string{"inspection.read"}},
	{ID: "billing", Group: "Account", Label: "Billing and plans", Caps: []string{"billing.manage"}},
	{ID: "admin", Group: "Administration", Label: "Administration", Caps: []string{"policy.write", "audit.platform"}},
	{ID: "editor", Group: "Administration", Label: "Register editor", Caps: []string{"layout.read", "layout.write"}},
	{ID: "help", Group: "Help", Label: "Help and manuals", Caps: []string{"workspace.read"}},
}

var uamEvents = []string{"register_ready", "validation_failed", "return_due", "access_changed"}

func (s *Server) uamPath(orgID, userID string) string {
	return filepath.Join(s.cfg.DataDir, "uam", orgID, userID+".json")
}

func (s *Server) readGrant(orgID, userID string) uamGrant {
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
	path := s.uamPath(a.Org.ID, a.User.ID)
	if _, err := os.Stat(path); err != nil {
		return
	}
	g := s.readGrant(a.Org.ID, a.User.ID)
	for _, row := range uamRows {
		ticks := g.Ticks[row.ID]
		if ticks == nil {
			continue
		}
		on := false
		for _, v := range ticks {
			if v {
				on = true
			}
		}
		if on {
			for _, c := range row.Caps {
				a.caps[c] = true
			}
		} else {
			for _, c := range row.Caps {
				delete(a.caps, c)
			}
		}
	}
	a.Notify = g.Notify
}

func (s *Server) handleUAMCatalogue(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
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
	u, e := s.memberByID(a, p["id"])
	if e != nil {
		return e
	}
	g := s.readGrant(a.Org.ID, u.ID)
	writeJSON(w, http.StatusOK, map[string]any{"user_id": u.ID, "role": u.Role, "ticks": g.Ticks, "notify": g.Notify})
	return nil
}

func (s *Server) handleUAMPut(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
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
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": u.ID, "ticks": in.Ticks, "notify": in.Notify})
	return nil
}
