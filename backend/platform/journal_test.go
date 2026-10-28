package platform

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

type fakeJournal struct {
	sessions []SessionJournal
}

func (f *fakeJournal) JournalSession(_ context.Context, rec SessionJournal) {
	f.sessions = append(f.sessions, rec)
}

func TestJournalLoginRecordsHashNotToken(t *testing.T) {
	raw := "raw-session-token-not-stored"
	csrf := "csrf-token-not-stored"
	exp := time.Date(2026, 10, 28, 18, 0, 0, 0, time.UTC)
	sess := Session{
		Hash:      hashSessionID(raw),
		UserID:    "usr_1",
		OrgID:     "org_1",
		CSRF:      csrf,
		ExpiresAt: exp,
	}
	u := User{ID: "usr_1", Email: "a@example.com", Name: "Ada", PasswordHash: "should-not-appear"}
	org := workforce.Org{ID: "org_1", Name: "Acme", Kind: "company"}
	fake := &fakeJournal{}
	journalLoginSession(fake, context.Background(), sess, u, org)
	if len(fake.sessions) != 1 {
		t.Fatalf("recorded %d sessions", len(fake.sessions))
	}
	got := fake.sessions[0]
	if got.UserID != "usr_1" || got.TenantID != "org_1" || !got.ExpiresAt.Equal(exp) {
		t.Fatalf("session record %+v", got)
	}
	if got.Hash != sess.Hash || got.Hash == raw || got.Hash == "" {
		t.Fatalf("hash %q want %q and not the raw token", got.Hash, sess.Hash)
	}
	blob := fmt.Sprintf("%#v", got)
	for _, hidden := range []string{raw, csrf, u.PasswordHash} {
		if strings.Contains(blob, hidden) {
			t.Fatalf("recorded %q in %s", hidden, blob)
		}
	}
}

func TestJournalSQLOmitsSecretWords(t *testing.T) {
	sql := strings.ToLower(strings.Join(journalStatements, "\n"))
	if sql == "" {
		t.Fatal("no journal sql")
	}
	for _, w := range []string{"password", "card", "cvv", "secret value", "secret"} {
		if strings.Contains(sql, w) {
			t.Errorf("journal sql contains %q", w)
		}
	}
}

func TestJournalPaymentAttemptUsesRazorpayCreated(t *testing.T) {
	if !strings.Contains(sqlPaymentAttemptInsert, "'razorpay'") {
		t.Fatalf("provider is not the razorpay literal: %s", sqlPaymentAttemptInsert)
	}
	if !strings.Contains(sqlPaymentAttemptInsert, "'created'") {
		t.Fatalf("status is not created: %s", sqlPaymentAttemptInsert)
	}
	if !strings.Contains(sqlPaymentAttemptInsert, "records.payment_attempt") {
		t.Fatal(sqlPaymentAttemptInsert)
	}
}

func TestJournalWithoutPgDocsReturns(t *testing.T) {
	fs, err := OpenFileStore(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	call := func() {
		ctx := context.Background()
		now := time.Now().UTC()
		sha := strings.Repeat("ab", 32)
		fs.JournalSession(ctx, SessionJournal{
			Hash: "abc", UserID: "usr_1", TenantID: "org_1", ExpiresAt: now,
			Email: "a@example.com", Name: "Ada", TenantName: "Acme", TenantKind: "company",
		})
		fs.JournalAdvisory(ctx, AdvisoryJournal{
			TenantID: "org_1", TenantName: "Acme", TenantKind: "company",
			DatasetID: "ds", Origin: "upload", Period: "2026-08", Tier: "premium",
			ObjectKey: "advisory/org_1/2026-08/" + sha + ".pdf", FileSHA256: sha,
		})
		fs.JournalPaymentCreated(ctx, PaymentJournal{
			ID: "pi_1", TenantID: "org_1", Provider: "razorpay", OrderID: "order_1", AmountPaise: 100,
		})
		fs.JournalPaymentStatus(ctx, "order_1", "paid")
		fs.JournalWage(ctx, WageJournal{TenantID: "org_1", RunID: "run_1", Status: "sent"})
		fs.JournalExcel(ctx, ExcelJournal{
			TenantID: "org_1", TenantName: "Acme", TenantKind: "company",
			UserID: "usr_1", RequestID: "svc_1", BundleID: "bun_1",
		})
		fs.JournalMail(ctx, MailJournal{ID: "obx_1", TenantID: "org_1", ToEmail: "a@example.com", Subject: "Hello", Body: "Body"})
		noteWageHandoff(ctx, "org_1", "run_1", "returned")
	}
	call()
	fs.docs = &memDocs{}
	call()
	fs.docs = &pgDocs{}
	call()
}
