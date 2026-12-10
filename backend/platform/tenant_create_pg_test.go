package platform

import (
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"interim-registers/workforce"
)

// Group creation looks the creator up where sign-in does. With Postgres
// attached, users live in records.app_user; a user who is not in this
// process's in-memory map (signed in after a restart, or seeded straight
// into Postgres) must still be able to create a group.
func TestPostgresCreateTenantFindsSignedInUser(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	when := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	home, uid := "org-tc-"+n, "usr-tc-"+n
	if err := fs.CreateAccount(
		User{ID: uid, OrgID: home, Name: "Ada", Email: "tc-" + n + "@example.com", PasswordHash: "h", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: home, Name: "Home Co", Kind: "company", CreatedAt: when},
		Subscription{OrgID: home, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	fs.mu.Lock()
	fs.st.Users = map[string]User{} // as after a restart: users come from Postgres only
	fs.mu.Unlock()
	if _, err := fs.UserByID(uid); err != nil {
		t.Fatalf("sign-in lookup: %v", err)
	}
	newTenant := func(user string) error {
		org := workforce.Org{ID: "org-tc2-" + n + user, Name: "Group Two", Kind: "company", CreatedAt: when}
		return fs.CreateTenant(org,
			Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: 3, CreatedAt: when},
			TenantSettings{OrgID: org.ID, BillingMode: "tenant", CreatedBy: user, CreatedAt: when},
			Entity{ID: "ent-tc-" + n + user, OrgID: org.ID, Kind: "company", Name: "Group Two", Status: "active", IsDefault: true, Version: 1, CreatedAt: when, UpdatedAt: when},
			Membership{ID: "mem-tc-" + n + user, UserID: user, OrgID: org.ID, Role: "group_admin", CreatedAt: when})
	}
	if err := newTenant(uid); err != nil {
		t.Fatalf("create group for a Postgres-only user: %v", err)
	}
	if _, err := fs.Membership(uid, "org-tc2-"+n+uid); err != nil {
		t.Fatalf("membership not recorded: %v", err)
	}
	if err := newTenant("usr-missing-" + n); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown user: want ErrNotFound, got %v", err)
	}
}

// File store (no Postgres): the in-memory check still refuses unknown users.
func TestCreateTenantUnknownUserFileStore(t *testing.T) {
	when := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStore(t.TempDir(), func() time.Time { return when })
	if err != nil {
		t.Fatal(err)
	}
	org := workforce.Org{ID: "org-x", Name: "X", Kind: "company", CreatedAt: when}
	err = fs.CreateTenant(org, Subscription{OrgID: org.ID}, TenantSettings{OrgID: org.ID},
		Entity{ID: "ent-x", OrgID: org.ID}, Membership{ID: "mem-x", UserID: "nobody", OrgID: org.ID})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
