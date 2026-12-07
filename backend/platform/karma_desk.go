package platform

import (
	"strings"
	"time"

	"interim-registers/workforce"
)

const karmaDeskOrgID = "org_karma_desk"
const karmaDeskName = "Karma Management"

type karmaSeat struct {
	email, name, role string
}

// The Karma desk. These people work as one consultant firm across clients.
// Divya, the vertical head, can also prepare, map and produce.
var karmaSeats = []karmaSeat{
	{"pratik@karmamgmt.com", "Pratik", "platform_admin"},
	{"divya@karmamgmt.com", "Divya", "karma_vertical_head"},
	{"abhishek@karmamgmt.com", "Abhishek", "consultant_admin"},
	{"tejaswi@karmamgmt.com", "Tejaswi", "consultant_preparer"},
	{"sales@karmamgmt.com", "Karma sales desk", "consultant_admin"},
}

// EnsureKarmaDesk makes sure the Karma desk org and its five sign-ins exist
// with the right org, name and role. A seat that does not exist yet is
// created with ShowcasePassword. An existing seat keeps its password: a
// restart or rebuild never puts a changed password back to the shared one.
// resetPasswords (RECORDS_RESET_DESK_PASSWORDS=on, off by default) is the
// explicit way to put every seat back to ShowcasePassword.
func (s *Server) EnsureKarmaDesk(resetPasswords bool) error {
	fs, ok := s.repo.(*FileStore)
	if !ok {
		return nil
	}
	var ph string
	hash := func() (string, error) { // computed only when a seat needs it
		if ph != "" {
			return ph, nil
		}
		var err error
		ph, err = hashPassword(ShowcasePassword)
		return ph, err
	}
	return fs.mutate(func(st *fileState) (func(), error) {
		if st.Admin == nil {
			st.Admin = newAdminState()
		}
		retireEmail(st, "tejashree@karmamgmt.com")
		return nil, ensureKarmaDesk(st, hash, s.now(), resetPasswords)
	})
}

// FreshKarmaDesk removes the invented companies once, then keeps the Karma
// desk and these five sign-ins. A client added after that is left in place.
func (s *Server) FreshKarmaDesk() error {
	fs, ok := s.repo.(*FileStore)
	if !ok {
		return nil
	}
	return fs.mutate(func(st *fileState) (func(), error) {
		if st.Admin == nil {
			st.Admin = newAdminState()
		}
		if !st.Admin.FreshDesk {
			dropInventedCompanies(st)
			st.Admin.FreshDesk = true
		}
		return nil, nil
	})
}

func retireEmail(st *fileState, email string) {
	var id string
	for k, u := range st.Users {
		if strings.EqualFold(u.Email, email) {
			id = u.ID
			delete(st.Users, k)
		}
	}
	if id == "" {
		return
	}
	for k, s := range st.Sessions {
		if s.UserID == id {
			delete(st.Sessions, k)
		}
	}
}

func dropInventedCompanies(st *fileState) {
	var ids []string
	for id := range st.Orgs {
		if id != karmaDeskOrgID {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		dropOrg(st, id)
	}
	for id, ds := range st.Datasets {
		if ds.Origin == "sample" || ds.OrgID != karmaDeskOrgID {
			delete(st.Datasets, id)
		}
	}
}

func dropOrg(st *fileState, id string) {
	users := map[string]bool{}
	for k, u := range st.Users {
		if strings.EqualFold(u.OrgID, id) {
			users[u.ID] = true
			delete(st.Users, k)
		}
	}
	for k, s := range st.Sessions {
		if s.OrgID == id || users[s.UserID] {
			delete(st.Sessions, k)
		}
	}
	for k, l := range st.Locations {
		if l.OrgID == id {
			delete(st.Locations, k)
		}
	}
	for k, d := range st.Datasets {
		if d.OrgID == id {
			delete(st.Datasets, k)
		}
	}
	for k, b := range st.Bundles {
		if b.OrgID == id {
			delete(st.Bundles, k)
		}
	}
	delete(st.Orgs, id)
	delete(st.Subscriptions, id)
	if st.Chats != nil {
		for k := range st.Chats {
			if strings.HasPrefix(k, id+"|") {
				delete(st.Chats, k)
			}
		}
	}
	dropOrg2(st, id)
}

func dropOrg2(st *fileState, id string) {
	if st.Org2.Entities != nil {
		for k, e := range st.Org2.Entities {
			if e.OrgID == id {
				delete(st.Org2.Entities, k)
				if st.Org2.History != nil {
					delete(st.Org2.History, k)
				}
				if st.Org2.Engagements != nil {
					delete(st.Org2.Engagements, k)
				}
			}
		}
	}
	if st.Org2.Contexts != nil {
		for k, c := range st.Org2.Contexts {
			if c.OrgID == id {
				delete(st.Org2.Contexts, k)
			}
		}
	}
}

func ensureKarmaDesk(st *fileState, hash func() (string, error), now time.Time, resetPasswords bool) error {
	org, ok := st.Orgs[karmaDeskOrgID]
	if !ok {
		org = workforce.Org{ID: karmaDeskOrgID, Name: karmaDeskName, Kind: "consultant", CreatedAt: now}
		st.Orgs[karmaDeskOrgID] = org
	} else {
		org.Name, org.Kind = karmaDeskName, "consultant"
		st.Orgs[karmaDeskOrgID] = org
	}
	if st.Subscriptions[karmaDeskOrgID].OrgID == "" {
		st.Subscriptions[karmaDeskOrgID] = Subscription{OrgID: karmaDeskOrgID, Status: "active", TrialTier: workforce.TierPremium, BundleLimit: 100000, CreatedAt: now}
	}
	for i, seat := range karmaSeats {
		var cur *User
		var key string
		for k, u := range st.Users {
			if strings.EqualFold(u.Email, seat.email) {
				uu := u
				cur, key = &uu, k
				break
			}
		}
		if cur == nil {
			ph, err := hash()
			if err != nil {
				return err
			}
			u := User{ID: newID("usr_"), OrgID: karmaDeskOrgID, Name: seat.name, Email: seat.email, PasswordHash: ph, CreatedAt: now.Add(time.Duration(i) * time.Second), Role: seat.role}
			st.Users[u.ID] = u
			continue
		}
		if key != cur.ID {
			delete(st.Users, key)
		}
		cur.OrgID, cur.Name, cur.Role = karmaDeskOrgID, seat.name, seat.role
		if resetPasswords || cur.PasswordHash == "" {
			ph, err := hash()
			if err != nil {
				return err
			}
			cur.PasswordHash = ph
		}
		st.Users[cur.ID] = *cur
	}
	return nil
}
