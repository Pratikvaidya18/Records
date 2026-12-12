package platform

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"interim-registers/workforce"
)

// Staging: divya@ signs in as the app_user row that already held her email
// (an older id), while the process document keeps her under another id.
// Recording her upload consent saved the sign-in user and failed with 409
// "conflict" because the document had "another" user with that email.
func TestPutUserSignInIDAliasesDocumentUser(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	org := "org-alias-" + n
	when := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	if err := fs.CreateAccount(
		User{ID: "usr-admin-" + n, OrgID: org, Name: "Admin", Email: "admin-" + n + "@example.com", PasswordHash: "hash", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: org, Name: "Alias Co", Kind: "company", CreatedAt: when},
		Subscription{OrgID: org, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	email := "divya-" + n + "@example.com"
	loginID := "usr-login-" + n
	if _, err := fs.postgres().pool.Exec(context.Background(), `INSERT INTO records.app_user (id, email, name, password_hash, home_tenant_id) VALUES ($1, $2, 'Divya', 'hash', $3)`, loginID, email, org); err != nil {
		t.Fatal(err)
	}
	docID := "usr-doc-" + n
	if err := fs.PutUser(User{ID: docID, OrgID: org, Name: "Divya", Email: email, PasswordHash: "hash", Role: "company_admin", CreatedAt: when}); err != nil {
		t.Fatal(err)
	}
	u, err := fs.UserByID(loginID)
	if err != nil {
		t.Fatal(err)
	}
	u.Consents = append(u.Consents, UserConsent{Purpose: "upload", Law: "dpdp", GrantedAt: when})
	if err := fs.PutUser(u); err != nil {
		t.Fatalf("saving the signed-in user: %v", err)
	}
	back, err := fs.UserByID(loginID)
	if err != nil || len(back.Consents) != 1 || back.Consents[0].Purpose != "upload" {
		t.Fatalf("consent not kept: %+v %v", back.Consents, err)
	}
	// A genuinely different person with the same email is still refused.
	if err := fs.PutUser(User{ID: "usr-other-" + n, OrgID: org, Name: "Other", Email: "admin-" + n + "@example.com", PasswordHash: "hash", Role: "company_admin", CreatedAt: when}); err != ErrConflict {
		t.Fatalf("duplicate email accepted: %v", err)
	}
}
