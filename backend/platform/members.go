package platform

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// People and access (ORG04). No email is sent: an administrator creates the
// member with an initial password and hands it over (sending email needs
// the owner's permission). Synthetic data only.

type memberView struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`
	RoleLabel   string     `json:"role_label"`
	LocationIDs []string   `json:"location_ids"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

func viewMember(u User, orgKind string) memberView {
	v := memberView{ID: u.ID, Email: u.Email, Name: u.Name, LocationIDs: []string{}, CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt}
	if d, ok := effectiveRole(u, orgKind); ok {
		v.Role, v.RoleLabel = d.ID, d.Label
		if d.Scoped {
			v.LocationIDs = append(v.LocationIDs, u.LocationIDs...)
		}
	} else {
		v.Role, v.RoleLabel = u.Role, "Unknown role (no access)"
	}
	return v
}

// viewMemberIn is viewMember with the org's custom role labels.
func (s *Server) viewMemberIn(u User, a *authCtx) memberView {
	v := viewMember(u, a.Org.Kind)
	if _, ok := roleTable[u.Role]; !ok && u.Role != "" {
		if c, ok := s.readCustomRole(a.Org.ID, u.Role); ok {
			v.RoleLabel = c.Label
		}
	}
	return v
}

func (s *Server) handleRoles(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	out := []roleDef{}
	for _, id := range roleOrder {
		if d := roleTable[id]; assignable(d, a.Org.Kind) {
			out = append(out, d)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": out,
		"note": "Karma managed-service, compliance authoring and platform administration roles are not assignable in this build."})
	return nil
}

func orgKindOr(k string) string {
	if k == "" {
		return "company"
	}
	return k
}

func assignable(d roleDef, orgKind string) bool {
	if d.ID == "" || strings.HasPrefix(d.ID, "karma_") {
		return false
	}
	// God mode is seeded for the system administrator. A consultant firm
	// cannot grant it to a colleague from the people screen.
	if d.ID == "platform_admin" && orgKindOr(orgKind) != "platform" {
		return false
	}
	return contains(d.OrgKinds, orgKindOr(orgKind))
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	us, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []memberView{}
	for _, u := range us {
		out = append(out, s.viewMemberIn(u, a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// checkRoleAndLocations validates a role assignment for this org.
func (s *Server) checkRoleAndLocations(a *authCtx, role string, locs []string) ([]string, *apiError) {
	d, ok := roleTable[role]
	if !ok {
		if _, ok2 := s.readCustomRole(a.Org.ID, role); ok2 {
			return nil, nil
		}
		return nil, errf(http.StatusBadRequest, "invalid_role", "role %q cannot be assigned in this organisation", role)
	}
	if !assignable(d, a.Org.Kind) {
		return nil, errf(http.StatusBadRequest, "invalid_role", "role %q cannot be assigned in this organisation", role)
	}
	if !d.Scoped {
		if len(locs) > 0 {
			return nil, errf(http.StatusBadRequest, "invalid_location_ids", "location_ids apply only to a location user")
		}
		return nil, nil
	}
	if len(locs) == 0 {
		return nil, errf(http.StatusBadRequest, "invalid_location_ids", "a location user needs at least one location")
	}
	seen := map[string]bool{}
	var out []string
	for _, id := range locs {
		if seen[id] {
			continue
		}
		if _, err := s.repo.Location(a.Org.ID, id); err != nil {
			return nil, errf(http.StatusBadRequest, "invalid_location_ids", "unknown location %q", id)
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

func (s *Server) handleCreateMember(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Email           string   `json:"email"`
		Name            string   `json:"name"`
		Role            string   `json:"role"`
		LocationIDs     []string `json:"location_ids"`
		InitialPassword string   `json:"initial_password"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	email, ok := normaliseEmail(req.Email)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_email", "a valid email is required")
	}
	name, ok := cleanText(req.Name, 120)
	if !ok || name == "" {
		return errf(http.StatusBadRequest, "invalid_name", "name is required (max 120 characters)")
	}
	locs, e := s.checkRoleAndLocations(a, req.Role, req.LocationIDs)
	if e != nil {
		return e
	}
	if utf8.RuneCountInString(req.InitialPassword) < minPasswordLen || len(req.InitialPassword) > maxPasswordLen {
		return errf(http.StatusBadRequest, "weak_password", "initial_password must be %d to %d characters", minPasswordLen, maxPasswordLen)
	}
	ph, err := hashPassword(req.InitialPassword)
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not hash password").withCause(err)
	}
	u := User{ID: newID("usr_"), OrgID: a.Org.ID, Name: name, Email: email, PasswordHash: ph, CreatedAt: s.now(), Role: req.Role, LocationIDs: locs}
	if err := s.repo.PutUser(u); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "email_taken", "an account with this email already exists")
		}
		return repoErr(err)
	}
	s.queueLetter(a.Org.ID, u, "email_welcome_v1", map[string]string{"org": a.Org.Name, "link": alertsBaseURL() + "/records"})
	writeJSON(w, http.StatusCreated, s.viewMemberIn(u, a))
	return nil
}

// adminCount counts the org's members whose effective role is an
// administrator role.
func adminCount(us []User, orgKind string) int {
	n := 0
	for _, u := range us {
		if d, ok := effectiveRole(u, orgKind); ok && d.Admin {
			n++
		}
	}
	return n
}

func (s *Server) handleUpdateMember(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Role        *string   `json:"role"`
		LocationIDs *[]string `json:"location_ids"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	s.membersMu.Lock()
	defer s.membersMu.Unlock()
	us, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var u *User
	for i := range us {
		if us[i].ID == p["id"] {
			u = &us[i]
		}
	}
	if u == nil {
		return errNotFoundAPI
	}
	cur, _ := effectiveRole(*u, a.Org.Kind)
	role := cur.ID
	if role == "" {
		role = u.Role
	}
	if req.Role != nil {
		role = strings.TrimSpace(*req.Role)
	}
	locs := u.LocationIDs
	if req.LocationIDs != nil {
		locs = *req.LocationIDs
	} else if req.Role != nil && !roleTable[role].Scoped {
		locs = nil
	}
	clean, e := s.checkRoleAndLocations(a, role, locs)
	if e != nil {
		return e
	}
	if cur.Admin && !roleTable[role].Admin && adminCount(us, a.Org.Kind) <= 1 {
		return errf(http.StatusConflict, "last_admin", "the organisation must keep at least one administrator")
	}
	u.Role, u.LocationIDs = role, clean
	if err := s.repo.PutUser(*u); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.viewMemberIn(*u, a))
	return nil
}

func (s *Server) handleDeleteMember(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if p["id"] == a.User.ID {
		return errf(http.StatusConflict, "cannot_remove_self", "you cannot remove your own access")
	}
	s.membersMu.Lock()
	defer s.membersMu.Unlock()
	us, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var target *User
	for i := range us {
		if us[i].ID == p["id"] {
			target = &us[i]
		}
	}
	if target == nil {
		return errNotFoundAPI
	}
	if d, ok := effectiveRole(*target, a.Org.Kind); ok && d.Admin && adminCount(us, a.Org.Kind) <= 1 {
		return errf(http.StatusConflict, "last_admin", "the organisation must keep at least one administrator")
	}
	if err := s.repo.DeleteUser(a.Org.ID, target.ID); err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
