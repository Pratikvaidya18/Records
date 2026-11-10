package platform

import "testing"

// Public sign-up must never create a platform organisation or hand out a
// platform, governance or Karma role.
func TestRegisterRejectsPlatformKind(t *testing.T) {
	e := newEnv(t)
	for _, kind := range []string{"platform", "Platform", "governance", "karma", "karma_desk", "platform_admin"} {
		r := e.client().do("POST", "/auth/register", map[string]any{
			"email": "escalate-" + kind + "@example.test", "name": "X", "org_name": "X Org",
			"org_kind": kind, "password": "correct horse battery",
		})
		if r.Status != 400 {
			t.Fatalf("org_kind %q: want 400, got %d %s", kind, r.Status, r.Body)
		}
		if _, err := e.srv.repo.UserByEmail("escalate-" + kind + "@example.test"); err == nil {
			t.Fatalf("org_kind %q created an account", kind)
		}
	}
}

func TestRegisterSelfServiceKindsGetTenantAdminOnly(t *testing.T) {
	e := newEnv(t)
	want := map[string]string{"company": "company_admin", "consultant": "consultant_admin", "contractor": "contractor_admin", "managed_service": "company_admin", "": "company_admin"}
	for kind, role := range want {
		email := "selfserve-" + kind + "x@example.test"
		r := e.client().do("POST", "/auth/register", map[string]any{
			"email": email, "name": "X", "org_name": "X Org", "org_kind": kind, "password": "correct horse battery",
		})
		if r.Status != 201 {
			t.Fatalf("org_kind %q: want 201, got %d %s", kind, r.Status, r.Body)
		}
		u, err := e.srv.repo.UserByEmail(email)
		if err != nil {
			t.Fatal(err)
		}
		if u.Role != role {
			t.Fatalf("org_kind %q gave role %q, want %q", kind, u.Role, role)
		}
	}
	for _, k := range selfServiceOrgKinds {
		if !contains(selfServiceAdminRoles, defaultAdminRole(k)) {
			t.Fatalf("self-service kind %q yields non-tenant role %q", k, defaultAdminRole(k))
		}
	}
	if selfServiceKindOK("platform") {
		t.Fatal("platform is self-service")
	}
}
