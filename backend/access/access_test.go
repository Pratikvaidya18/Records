package access

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// All deterministic authentication fixtures are test-only, never exported/compiled into production.
type fixtureAdapter struct {
	id      Identity
	err     error
	invalid bool
}

func (f *fixtureAdapter) ValidateConfiguration() error {
	if f.invalid {
		return ErrConfiguration
	}
	return nil
}
func (f *fixtureAdapter) Authenticate(context.Context, *http.Request) (Identity, error) {
	return f.id, f.err
}

type fixtureDirectory struct {
	grants []Grant
	active bool
	err    error
}

func (f *fixtureDirectory) Lookup(context.Context, string) ([]Grant, error) { return f.grants, f.err }
func (f *fixtureDirectory) SessionActive(context.Context, string, string) (bool, error) {
	return f.active, f.err
}

var testNow = time.Unix(1800000000, 0)

func fixture(t *testing.T) (*Service, *fixtureAdapter, *fixtureDirectory, Principal, Resource) {
	t.Helper()
	a := &fixtureAdapter{id: Identity{Subject: "alice", Issuer: "trusted", Audience: "records", SessionID: "session", ExpiresAt: testNow.Add(time.Hour), AuthenticatedAt: testNow, MFA: true}}
	d := &fixtureDirectory{active: true, grants: []Grant{{Scope: Scope{"t", "o", "s"}, Role: Maker, ExpiresAt: testNow.Add(time.Hour)}}}
	s, err := New(Config{Issuer: "trusted", Audience: "records", Adapter: a, Directory: d, Assurance: StrictAssurance{MaxAge: 15 * time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Authenticate(context.Background(), httptest.NewRequest("GET", "/", nil), testNow)
	if err != nil {
		t.Fatal(err)
	}
	return s, a, d, p, Resource{Scope: Scope{"t", "o", "s"}, CreatedBy: "bob"}
}
func TestRoleMatrix(t *testing.T) {
	expected := map[Role]map[Action]bool{Maker: {Read: true, Edit: true, Download: true}, Reviewer: {Read: true, Approve: true, Download: true}, Admin: {Read: true, ManageMembers: true, Download: true}, Billing: {Finance: true}, Role("owner"): {}}
	for role, wants := range expected {
		for _, a := range []Action{Read, Edit, Approve, ManageMembers, Finance, Download, "unknown"} {
			t.Run(string(role)+"/"+string(a), func(t *testing.T) {
				s, _, d, p, r := fixture(t)
				d.grants[0].Role = role
				err := s.Authorize(context.Background(), p, a, r, testNow)
				if (err == nil) != wants[a] {
					t.Fatalf("unexpected decision %v", err)
				}
			})
		}
	}
}
func TestScopeAndRevocationFailClosed(t *testing.T) {
	cases := map[string]func(*fixtureDirectory, *Resource){
		"cross tenant":               func(d *fixtureDirectory, r *Resource) { r.Scope.Tenant = "other" },
		"cross organization":         func(d *fixtureDirectory, r *Resource) { r.Scope.Organization = "other" },
		"cross site":                 func(d *fixtureDirectory, r *Resource) { r.Scope.Site = "other" },
		"site grant cannot read org": func(d *fixtureDirectory, r *Resource) { r.Scope.Site = "" },
		"empty tenant":               func(d *fixtureDirectory, r *Resource) { r.Scope.Tenant = "" },
		"empty org":                  func(d *fixtureDirectory, r *Resource) { r.Scope.Organization = "" },
		"revoked grant":              func(d *fixtureDirectory, r *Resource) { d.grants[0].Revoked = true },
		"expired grant":              func(d *fixtureDirectory, r *Resource) { d.grants[0].ExpiresAt = testNow },
		"zero expiry":                func(d *fixtureDirectory, r *Resource) { d.grants[0].ExpiresAt = time.Time{} },
		"revoked session":            func(d *fixtureDirectory, r *Resource) { d.active = false },
		"directory unavailable":      func(d *fixtureDirectory, r *Resource) { d.err = errors.New("offline") },
		"no membership":              func(d *fixtureDirectory, r *Resource) { d.grants = nil },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s, _, d, p, r := fixture(t)
			change(d, &r)
			if s.Authorize(context.Background(), p, Read, r, testNow) == nil {
				t.Fatal("allowed")
			}
		})
	}
}
func TestOrganizationGrantAndIndependentReview(t *testing.T) {
	s, _, d, p, r := fixture(t)
	d.grants[0].OrganizationWide = true
	d.grants[0].Scope.Site = ""
	r.Scope.Site = "other"
	if s.Authorize(context.Background(), p, Read, r, testNow) != nil {
		t.Fatal("org membership denied")
	}
	d.grants[0].Role = Reviewer
	r.CreatedBy = "alice"
	if s.Authorize(context.Background(), p, Approve, r, testNow) == nil {
		t.Fatal("self approval")
	}
	s.cfg.AllowSelfApproval = true
	if s.Authorize(context.Background(), p, Approve, r, testNow) != nil {
		t.Fatal("explicit policy denied")
	}
	r.CreatedBy = ""
	if s.Authorize(context.Background(), p, Approve, r, testNow) == nil {
		t.Fatal("unknown maker")
	}
}
func TestPrincipalBoundary(t *testing.T) {
	s, a, _, p, r := fixture(t)
	if s.Authorize(context.Background(), Principal{}, Read, r, testNow) == nil {
		t.Fatal("anonymous allowed")
	}
	other, _, _, _, _ := fixture(t)
	if other.Authorize(context.Background(), p, Read, r, testNow) == nil {
		t.Fatal("foreign principal allowed")
	}
	for _, change := range []func(*Identity){func(i *Identity) { i.Subject = "" }, func(i *Identity) { i.Issuer = "evil" }, func(i *Identity) { i.Audience = "elsewhere" }, func(i *Identity) { i.SessionID = "" }, func(i *Identity) { i.ExpiresAt = testNow }, func(i *Identity) { i.AuthenticatedAt = testNow.Add(time.Minute) }} {
		old := a.id
		change(&a.id)
		if _, err := s.Authenticate(context.Background(), httptest.NewRequest("GET", "/", nil), testNow); err == nil {
			t.Fatal("bad identity accepted")
		}
		a.id = old
	}
	a.err = ErrDenied
	req := httptest.NewRequest("GET", "/?client_id=t&role=admin&subject=alice", nil)
	req.Header.Set("X-Role", "admin")
	req.Header.Set("Authorization", "Bearer eyJhbGciOiJub25lIn0.e30.")
	if _, err := s.Authenticate(context.Background(), req, testNow); err == nil {
		t.Fatal("unsigned browser claims accepted")
	}
}
func TestAssuranceAndPaidDownload(t *testing.T) {
	s, _, d, p, r := fixture(t)
	if s.AuthorizePaidDownload(context.Background(), p, r, true, testNow) != nil {
		t.Fatal("authorized entitlement denied")
	}
	if s.AuthorizePaidDownload(context.Background(), p, r, false, testNow) == nil {
		t.Fatal("unpaid allowed")
	}
	r.Scope.Organization = "other"
	if s.AuthorizePaidDownload(context.Background(), p, r, true, testNow) == nil {
		t.Fatal("payment bypassed tenant scope")
	}
	r.Scope.Organization = "o"
	d.grants[0].Role = Billing
	if s.AuthorizePaidDownload(context.Background(), p, r, true, testNow) == nil {
		t.Fatal("billing gave download")
	}
	d.grants[0].Role = Reviewer
	p.identity.MFA = false
	if s.Authorize(context.Background(), p, Approve, r, testNow) == nil {
		t.Fatal("MFA bypass")
	}
	p.identity.MFA = true
	p.identity.AuthenticatedAt = testNow.Add(-time.Hour)
	if s.Authorize(context.Background(), p, Approve, r, testNow) == nil {
		t.Fatal("stale MFA")
	}
	if (StrictAssurance{}).Check(Download, p.identity, testNow) == nil {
		t.Fatal("empty assurance configuration allowed")
	}
}
func TestConfiguration(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("empty config")
	}
	s, a, _, _, _ := fixture(t)
	a.invalid = true
	if _, err := New(s.cfg); err == nil {
		t.Fatal("unconfigured adapter")
	}
	for _, mutate := range []func(*Config){func(c *Config) { c.Issuer = "" }, func(c *Config) { c.Audience = "" }, func(c *Config) { c.Adapter = nil }, func(c *Config) { c.Directory = nil }, func(c *Config) { c.Assurance = nil }} {
		a.invalid = false
		c := s.cfg
		mutate(&c)
		if _, err := New(c); err == nil {
			t.Fatal("incomplete config")
		}
	}
}

func TestPrincipalExpiresAfterAuthentication(t *testing.T) {
	s, _, _, p, r := fixture(t)
	if s.Authorize(context.Background(), p, Read, r, testNow.Add(time.Hour)) == nil {
		t.Fatal("expired principal remained usable")
	}
}
func TestOrganizationGrantDoesNotCrossTenantOrEntity(t *testing.T) {
	for _, field := range []string{"tenant", "organization"} {
		t.Run(field, func(t *testing.T) {
			s, _, d, p, r := fixture(t)
			d.grants[0].OrganizationWide = true
			d.grants[0].Scope.Site = ""
			if field == "tenant" {
				r.Scope.Tenant = "other"
			} else {
				r.Scope.Organization = "other"
			}
			if s.Authorize(context.Background(), p, Read, r, testNow) == nil {
				t.Fatal("organization-wide scope leaked")
			}
		})
	}
}
