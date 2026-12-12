// Package access is an unwired, fail-closed authorization foundation.
package access

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

var ErrDenied = errors.New("access denied")
var ErrConfiguration = errors.New("verified identity and authorization configuration required")

type Role string

const (
	Maker    Role = "maker"
	Reviewer Role = "reviewer"
	Admin    Role = "admin"
	Billing  Role = "billing"
)

type Action string

const (
	Read          Action = "read"
	Edit          Action = "edit"
	Approve       Action = "approve"
	ManageMembers Action = "manage_members"
	Finance       Action = "finance"
	Download      Action = "download"
)

// Scope must be loaded from a server-owned resource, never accepted as proof of membership.
// An empty Site means an organization-wide resource and requires an org-wide grant.
type Scope struct{ Tenant, Organization, Site string }
type Resource struct {
	Scope     Scope
	CreatedBy string
}
type Grant struct {
	Scope            Scope
	Role             Role
	OrganizationWide bool
	ExpiresAt        time.Time
	Revoked          bool
}

// Identity is returned ONLY by a cryptographically verified session/OIDC adapter.
// Request JSON, query arguments, unsigned JWT claims and browser role headers are not adapters.
type Identity struct {
	Subject, Issuer, Audience, SessionID string
	ExpiresAt, AuthenticatedAt           time.Time
	MFA                                  bool
}
type AuthenticatedAdapter interface {
	// ValidateConfiguration must reject missing issuer/audience/keys/session verification.
	ValidateConfiguration() error
	Authenticate(context.Context, *http.Request) (Identity, error)
}
type Directory interface {
	// Lookup must read authoritative current membership and revocation, not request claims.
	Lookup(context.Context, string) ([]Grant, error)
	SessionActive(context.Context, string, string) (bool, error)
}
type AssurancePolicy interface {
	Check(Action, Identity, time.Time) error
}

// StrictAssurance is deliberately independent of any Lite product MFA deferral.
// Privileged actions require recent MFA. Deployments must map IdP acr/amr values explicitly.
type StrictAssurance struct{ MaxAge time.Duration }

func (p StrictAssurance) Check(a Action, i Identity, now time.Time) error {
	switch a {
	case Approve, ManageMembers, Finance, Download:
		if p.MaxAge <= 0 || !i.MFA || i.AuthenticatedAt.IsZero() || i.AuthenticatedAt.After(now) || now.Sub(i.AuthenticatedAt) > p.MaxAge {
			return ErrDenied
		}
	}
	return nil
}

type Config struct {
	Issuer, Audience  string
	Adapter           AuthenticatedAdapter
	Directory         Directory
	Assurance         AssurancePolicy
	AllowSelfApproval bool
}
type Service struct {
	cfg  Config
	seal *byte
}

// Principal has no public fields or claim constructor. Only this service's authentication
// boundary can issue a usable principal; zero values and another service's principals fail.
type Principal struct {
	identity Identity
	seal     *byte
}

func (p Principal) Subject() string { return p.identity.Subject }
func New(c Config) (*Service, error) {
	if strings.TrimSpace(c.Issuer) == "" || strings.TrimSpace(c.Audience) == "" || c.Adapter == nil || c.Directory == nil || c.Assurance == nil {
		return nil, ErrConfiguration
	}
	if err := c.Adapter.ValidateConfiguration(); err != nil {
		return nil, ErrConfiguration
	}
	return &Service{cfg: c, seal: new(byte)}, nil
}
func (s *Service) Authenticate(ctx context.Context, r *http.Request, now time.Time) (Principal, error) {
	if s == nil || r == nil {
		return Principal{}, ErrDenied
	}
	i, err := s.cfg.Adapter.Authenticate(ctx, r)
	if err != nil || !s.validIdentity(ctx, i, now) {
		return Principal{}, ErrDenied
	}
	return Principal{identity: i, seal: s.seal}, nil
}
func (s *Service) validIdentity(ctx context.Context, i Identity, now time.Time) bool {
	if i.Subject == "" || i.SessionID == "" || i.Issuer != s.cfg.Issuer || i.Audience != s.cfg.Audience || !i.ExpiresAt.After(now) || i.AuthenticatedAt.IsZero() || i.AuthenticatedAt.After(now) {
		return false
	}
	active, err := s.cfg.Directory.SessionActive(ctx, i.Subject, i.SessionID)
	return err == nil && active
}
func (s *Service) Authorize(ctx context.Context, p Principal, a Action, r Resource, now time.Time) error {
	if s == nil || p.seal != s.seal || p.seal == nil || !s.validIdentity(ctx, p.identity, now) || r.Scope.Tenant == "" || r.Scope.Organization == "" {
		return ErrDenied
	}
	if err := s.cfg.Assurance.Check(a, p.identity, now); err != nil {
		return ErrDenied
	}
	if a == Approve && (r.CreatedBy == "" || (r.CreatedBy == p.identity.Subject && !s.cfg.AllowSelfApproval)) {
		return ErrDenied
	}
	grants, err := s.cfg.Directory.Lookup(ctx, p.identity.Subject)
	if err != nil {
		return ErrDenied
	}
	for _, g := range grants {
		if g.Revoked || !g.ExpiresAt.After(now) || g.Scope.Tenant != r.Scope.Tenant || g.Scope.Organization != r.Scope.Organization {
			continue
		}
		if !g.OrganizationWide && (g.Scope.Site == "" || g.Scope.Site != r.Scope.Site) {
			continue
		}
		if capable(g.Role, a) {
			return nil
		}
	}
	return ErrDenied
}
func capable(r Role, a Action) bool {
	switch r {
	case Maker:
		return a == Read || a == Edit || a == Download
	case Reviewer:
		return a == Read || a == Approve || a == Download
	case Admin:
		return a == Read || a == ManageMembers || a == Download
	case Billing:
		return a == Finance
	}
	return false
}

// Paid downloads still require both a current entitlement and scoped download permission.
// Payment state never grants identity, role, membership or cross-client access.
func (s *Service) AuthorizePaidDownload(ctx context.Context, p Principal, r Resource, entitled bool, now time.Time) error {
	if !entitled {
		return ErrDenied
	}
	return s.Authorize(ctx, p, Download, r, now)
}
