package platform

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log"
	"os"
	"time"

	"interim-registers/workforce"
)

// Demo personas (synthetic-only mode). SeedDemo creates one fixed synthetic
// demo organisation with an administrator and one member per phase-1
// persona, so each role's workspace can be walked through. It is
// idempotent: nothing happens when the administrator already exists.
// The seeded passwords come from the environment (see seedPasswordFromEnv);
// never use these accounts for real data.

// DemoPassword is the password of the seeded demo personas: RECORDS_DEMO_PASSWORD.
var DemoPassword = seedPasswordFromEnv("RECORDS_DEMO_PASSWORD")

const demoOrgName = "Karma Demo Manufacturing Pvt Ltd (SYNTHETIC)"

// DemoPersona is one seeded account.
type DemoPersona struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Location string `json:"location,omitempty"` // location_user scope (demo location name)
	Password string `json:"password,omitempty"` // empty uses DemoPassword
}

// ShowcasePassword is the password for newly created Karma desk sign-ins:
// RECORDS_SHOWCASE_PASSWORD. An existing seat keeps its stored password.
var ShowcasePassword = seedPasswordFromEnv("RECORDS_SHOWCASE_PASSWORD")

// seedPasswordFromEnv returns the password in the environment variable name.
// When it is unset or empty, a random password is generated for this process
// and only the fact that it was generated is logged, never the password.
func seedPasswordFromEnv(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	log.Printf("%s is not set: generated a random password for newly seeded sign-ins", name)
	return base64.RawURLEncoding.EncodeToString(b)
}

// DemoPersonas lists the seeded accounts; the first is the administrator.
var DemoPersonas = []DemoPersona{
	{Email: "admin.demo@records.example", Name: "Asha Admin (synthetic)", Role: "company_admin"},
	{Email: "preparer.demo@records.example", Name: "Pranav Preparer (synthetic)", Role: "preparer"},
	{Email: "reviewer.demo@records.example", Name: "Rekha Reviewer (synthetic)", Role: "reviewer"},
	{Email: "auditor.demo@records.example", Name: "Arun Auditor (synthetic)", Role: "auditor"},
	{Email: "location.demo@records.example", Name: "Lata Location User (synthetic)", Role: "location_user", Location: "Bengaluru HQ office"},
}

// SeedDemo creates the demo organisation, its sample dataset and the
// personas unless the administrator account already exists.
func (s *Server) SeedDemo() error {
	if err := s.seedKarmaDemo(); err != nil { // phase 2 C: Karma managed-service org (karma_seed.go)
		return err
	}
	if err := s.seedOrgDemo(); err != nil { // phase 2 A: consultant and contractor tenants (demo_seed_org.go)
		return err
	}
	if _, err := s.repo.UserByEmail(DemoPersonas[0].Email); err == nil {
		return nil
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	ph, err := hashPassword(DemoPassword)
	if err != nil {
		return err
	}
	now := s.now()
	org := workforce.Org{ID: newID("org_"), Name: demoOrgName, Kind: "company", CreatedAt: now}
	admin := DemoPersonas[0]
	u := User{ID: newID("usr_"), OrgID: org.ID, Name: admin.Name, Email: admin.Email, PasswordHash: ph, CreatedAt: now, Role: admin.Role}
	sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: trialBundleCap, CreatedAt: now}
	if err := s.repo.CreateAccount(u, org, sub); err != nil {
		return err
	}
	locIDs, err := s.ensureLocations(org.ID, demoLocations)
	if err != nil {
		return err
	}
	if err := s.seedDemoNotices(org.ID, locIDs); err != nil {
		return err
	}
	b := buildDemoDataset(locIDs)
	ds := b.ds
	ds.ID, ds.OrgID, ds.CreatedAt = newID("ds_"), org.ID, now
	if err := s.repo.PutDataset(ds); err != nil {
		return err
	}
	for i, p := range DemoPersonas[1:] {
		m := User{ID: newID("usr_"), OrgID: org.ID, Name: p.Name, Email: p.Email, PasswordHash: ph,
			CreatedAt: now.Add(demoOffset(i + 1)), Role: p.Role}
		if p.Location != "" {
			id, ok := locIDs[p.Location]
			if !ok {
				return errors.New("platform: demo location " + p.Location + " missing")
			}
			m.LocationIDs = []string{id}
		}
		if err := s.repo.PutUser(m); err != nil {
			return err
		}
	}
	return nil
}

// demoOffset orders the personas' creation times for a stable member list.
func demoOffset(n int) time.Duration { return time.Duration(n) * time.Millisecond }
