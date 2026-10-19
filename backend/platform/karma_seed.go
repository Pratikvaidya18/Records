// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Karma managed-service demo (phase 2, workstream C; synthetic-only mode):
// one kind "karma" org with a service manager and an operator, password
// DemoPassword, listed in docs/project/PRODUCT_WALKTHROUGH.md. Idempotent:
// nothing happens when the manager account already exists.

import (
	"errors"

	"interim-registers/workforce"
)

const karmaDemoOrgName = "Karma Management (synthetic)"

// KarmaDemoPersonas are the seeded Karma accounts; the first is the manager.
var KarmaDemoPersonas = []DemoPersona{
	{Email: "karma.manager.demo@records.example", Name: "Meera Manager (Karma, synthetic)", Role: "karma_manager"},
	{Email: "karma.operator.demo@records.example", Name: "Omkar Operator (Karma, synthetic)", Role: "karma_operator"},
}

func (s *Server) seedKarmaDemo() error {
	if _, err := s.repo.UserByEmail(KarmaDemoPersonas[0].Email); err == nil {
		return nil
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	ph, err := hashPassword(DemoPassword)
	if err != nil {
		return err
	}
	now := s.now()
	org := workforce.Org{ID: newID("org_"), Name: karmaDemoOrgName, Kind: "karma", CreatedAt: now}
	m := KarmaDemoPersonas[0]
	u := User{ID: newID("usr_"), OrgID: org.ID, Name: m.Name, Email: m.Email, PasswordHash: ph, CreatedAt: now, Role: m.Role}
	sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: trialBundleCap, CreatedAt: now}
	if err := s.repo.CreateAccount(u, org, sub); err != nil {
		return err
	}
	for i, p := range KarmaDemoPersonas[1:] {
		x := User{ID: newID("usr_"), OrgID: org.ID, Name: p.Name, Email: p.Email, PasswordHash: ph, CreatedAt: now.Add(demoOffset(i + 1)), Role: p.Role}
		if err := s.repo.PutUser(x); err != nil {
			return err
		}
	}
	return nil
}
