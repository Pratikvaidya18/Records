// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"errors"

	"interim-registers/workforce"
)

// The platform organisation (docs/project/CONTRACTS_PHASE2.md): one seeded
// kind-"platform" org, "Records platform (synthetic)", holds every
// governance and administration role. Its id is fixed so every workstream
// that seeds personas into it finds the same org. Synthetic-only demo: the
// personas share the documented public demo password.

const (
	PlatformOrgID   = "org_706c6174666f726d00000001"
	PlatformOrgName = "Records platform (synthetic)"
)

// PlatformPersonas are seeded into the platform org by SeedPlatform. Other
// workstreams add theirs from their own file with an init() append; the
// first entry creates the org.
var PlatformPersonas = []DemoPersona{
	{Email: "author.demo@records.example", Name: "Anita Author (synthetic)", Role: "compliance_author"},
	{Email: "checker.demo@records.example", Name: "Chetan Checker (synthetic)", Role: "compliance_checker"},
	{Email: "publisher.demo@records.example", Name: "Pooja Publisher (synthetic)", Role: "release_publisher"},
}

// EnsurePlatformOrg creates the platform org with first as its first member
// unless it already exists.
func (s *Server) EnsurePlatformOrg(first DemoPersona) (workforce.Org, error) {
	if o, err := s.repo.Org(PlatformOrgID); err == nil {
		return o, nil
	} else if !errors.Is(err, ErrNotFound) {
		return workforce.Org{}, err
	}
	ph, err := hashPassword(DemoPassword)
	if err != nil {
		return workforce.Org{}, err
	}
	now := s.now()
	org := workforce.Org{ID: PlatformOrgID, Name: PlatformOrgName, Kind: "platform", CreatedAt: now}
	u := User{ID: newID("usr_"), OrgID: org.ID, Name: first.Name, Email: first.Email, PasswordHash: ph, CreatedAt: now, Role: first.Role}
	sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: trialBundleCap, CreatedAt: now}
	if err := s.repo.CreateAccount(u, org, sub); err != nil && !errors.Is(err, ErrConflict) {
		return workforce.Org{}, err
	}
	return s.repo.Org(PlatformOrgID)
}

// SeedPlatform creates the platform org and every PlatformPersonas account
// that does not exist yet. It is idempotent.
func (s *Server) SeedPlatform() error {
	if len(PlatformPersonas) == 0 {
		return nil
	}
	org, err := s.EnsurePlatformOrg(PlatformPersonas[0])
	if err != nil {
		return err
	}
	ph, err := hashPassword(DemoPassword)
	if err != nil {
		return err
	}
	for i, p := range PlatformPersonas {
		if _, err := s.repo.UserByEmail(p.Email); err == nil {
			continue
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		u := User{ID: newID("usr_"), OrgID: org.ID, Name: p.Name, Email: p.Email, PasswordHash: ph, CreatedAt: s.now().Add(demoOffset(i)), Role: p.Role}
		if err := s.repo.PutUser(u); err != nil {
			return err
		}
	}
	return nil
}
