package platform

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"interim-registers/workforce"
)

// BootstrapAdmin creates a named platform administrator at start-up (a real
// person's sign-in for a staging or production deployment, unlike the
// synthetic demo personas). It is idempotent: an existing account with that
// e-mail is left untouched, so a restart never resets a changed password.
// It reports whether the account was created.
func (s *Server) BootstrapAdmin(email, name, password string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return false, fmt.Errorf("bootstrap admin: invalid e-mail %q", email)
	}
	if n := utf8.RuneCountInString(password); n < minPasswordLen || len(password) > maxPasswordLen {
		return false, fmt.Errorf("bootstrap admin: password must be %d to %d characters", minPasswordLen, maxPasswordLen)
	}
	if _, err := s.repo.UserByEmail(email); err == nil {
		return false, nil
	} else if !errors.Is(err, ErrNotFound) {
		return false, err
	}
	if name == "" {
		name = email
	}
	ph, err := hashPassword(password)
	if err != nil {
		return false, err
	}
	now := s.now()
	u := User{ID: newID("usr_"), OrgID: PlatformOrgID, Name: name, Email: email, PasswordHash: ph, CreatedAt: now, Role: "platform_admin"}
	if _, err := s.repo.Org(PlatformOrgID); errors.Is(err, ErrNotFound) {
		org := workforce.Org{ID: PlatformOrgID, Name: PlatformOrgName, Kind: "platform", CreatedAt: now}
		sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: trialBundleCap, CreatedAt: now}
		if err := s.repo.CreateAccount(u, org, sub); err != nil {
			return false, err
		}
		return true, nil
	} else if err != nil {
		return false, err
	}
	if err := s.repo.PutUser(u); err != nil {
		return false, err
	}
	return true, nil
}
