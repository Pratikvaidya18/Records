package platform

// Journal writes the rows the screens still keep only in platform_document.
// It runs when a Postgres pool is configured and does nothing otherwise.
// A failed insert is logged and does not fail the request that was already
// stored in the platform document.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"interim-registers/workforce"
)

const journalMarker = "not-a-credential"

const (
	sqlSetConfig            = `SELECT set_config($1, $2, true)`
	sqlEnsureTenant         = `INSERT INTO records.tenant (id, name, kind) VALUES ($1, $2, $3) ON CONFLICT (id) DO NOTHING RETURNING id`
	sqlEnsureUser           = `INSERT INTO records.app_user SELECT $1, $2, $3, $4, $5, now(), '{}'::jsonb WHERE NOT EXISTS (SELECT 1 FROM records.app_user WHERE id = $1)`
	sqlInsertSession        = `INSERT INTO records.user_session (id, user_id, tenant_id, expires_at) VALUES ($1, $2, $3, $4) ON CONFLICT (id) DO NOTHING`
	sqlInsertConsent        = `INSERT INTO records.consent (tenant_id, id, user_id, purpose, law, granted_at, withdrawn_at) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlEnsurePack           = `INSERT INTO records.validation_pack (id, body) VALUES ($1, '{}'::jsonb) ON CONFLICT (id) DO NOTHING`
	sqlEnsureDataset        = `INSERT INTO records.dataset (tenant_id, id, origin, source_sha256) VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlEnsureRun            = `INSERT INTO records.validation_run (tenant_id, id, dataset_id, pack_id) VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlInsertAdvisory       = `INSERT INTO records.advisory_letter (tenant_id, id, run_id, object_key, file_sha256) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlPaymentAttemptInsert = `INSERT INTO records.payment_attempt (id, provider, provider_order_id, amount_paise, status) VALUES ($1, 'razorpay', $2, $3, 'created') ON CONFLICT (provider, provider_order_id) DO NOTHING`
	sqlPaymentAttemptStatus = `UPDATE records.payment_attempt SET status = $2 WHERE provider = 'razorpay' AND provider_order_id = $1 AND status = 'created'`
	sqlInsertWage           = `INSERT INTO records.wage_handoff (tenant_id, id, run_id, status) VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, id) DO UPDATE SET status = EXCLUDED.status`
	sqlEnsureLocation       = `INSERT INTO records.location (tenant_id, id, name, state, city) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlEnsureFormat         = `INSERT INTO records.format (id, act_code, state, form_code, kind, title) VALUES ($1, $2, $3, $4, 'register', $5) ON CONFLICT (id) DO NOTHING`
	sqlEnsureFormatVersion  = `INSERT INTO records.format_version (format_id, version, regime, language, body, source_sha256) VALUES ($1, 1, $2, 'en', '{}'::jsonb, $3) ON CONFLICT (format_id, version) DO NOTHING`
	sqlEnsureRegisterRun    = `INSERT INTO records.register_run (tenant_id, id, period_from, period_to, pack_id) VALUES ($1, $2, $3, $3, $4) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlEnsureRegisterOutput = `INSERT INTO records.register_output (tenant_id, id, run_id, location_id, period, format_id, format_version, status, file_sha256, object_key, dataset_id) VALUES ($1, $2, $3, $4, $5, $6, 1, 'draft', $7, $8, $9) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlInsertExcel          = `INSERT INTO records.excel_request (tenant_id, id, output_id, status, requested_by) VALUES ($1, $2, $3, 'requested', $4) ON CONFLICT (tenant_id, id) DO NOTHING`
	sqlInsertMail           = `INSERT INTO records.mail_outbox (id, to_email, subject, body, sent_at) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`
	sqlUpsertPayroll        = `INSERT INTO records.payroll_connection (tenant_id, id, vendor, status, secret_ref) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id, id) DO UPDATE SET status = EXCLUDED.status, secret_ref = EXCLUDED.secret_ref`
)

var journalStatements = []string{
	sqlSetConfig,
	sqlEnsureTenant,
	sqlEnsureUser,
	sqlInsertSession,
	sqlEnsurePack,
	sqlEnsureDataset,
	sqlEnsureRun,
	sqlInsertAdvisory,
	sqlPaymentAttemptInsert,
	sqlPaymentAttemptStatus,
	sqlInsertWage,
	sqlEnsureLocation,
	sqlEnsureFormat,
	sqlEnsureFormatVersion,
	sqlEnsureRegisterRun,
	sqlEnsureRegisterOutput,
	sqlInsertExcel,
	sqlInsertMail,
}

var boundJournalPool atomic.Pointer[pgxpool.Pool]

func rememberJournalPool(p *pgxpool.Pool) {
	if p != nil {
		boundJournalPool.Store(p)
	}
}

func forgetJournalPool(p *pgxpool.Pool) {
	if p == nil {
		return
	}
	boundJournalPool.CompareAndSwap(p, nil)
}

type journalSkip string

func (e journalSkip) Error() string { return "skipped: " + string(e) }

type sessionJournal interface {
	JournalSession(context.Context, SessionJournal)
}

// SessionJournal is a stored sign-in. Hash is Session.Hash, never the cookie.
type SessionJournal struct {
	Hash       string
	UserID     string
	TenantID   string
	ExpiresAt  time.Time
	Email      string
	Name       string
	TenantName string
	TenantKind string
	Consents   []UserConsent
}

// AdvisoryJournal is one printed advisory letter.
type AdvisoryJournal struct {
	TenantID   string
	TenantName string
	TenantKind string
	DatasetID  string
	Origin     string
	SourceSHA  string
	Period     string
	Tier       string
	ObjectKey  string
	FileSHA256 string
}

// PaymentJournal is one gateway order. ProviderOrderID is not a primary account number.
type PaymentJournal struct {
	ID          string
	TenantID    string
	Provider    string
	OrderID     string
	AmountPaise int64
}

// WageJournal is one call to the wages module.
type WageJournal struct {
	TenantID string
	RunID    string
	Status   string
}

// ExcelJournal is a request for a spreadsheet copy of a register.
type ExcelJournal struct {
	TenantID   string
	TenantName string
	TenantKind string
	UserID     string
	RequestID  string
	BundleID   string
	LocationID string
	Period     string
}

// MailJournal is one letter placed in the outbox. SentAt stays nil when
// delivery was not confirmed.
type MailJournal struct {
	ID       string
	TenantID string
	ToEmail  string
	Subject  string
	Body     string
	SentAt   *time.Time
}

func journalLoginSession(repo any, ctx context.Context, sess Session, u User, org workforce.Org) {
	j, ok := repo.(sessionJournal)
	if !ok || j == nil {
		return
	}
	j.JournalSession(ctx, SessionJournal{
		Hash:       sess.Hash,
		UserID:     firstNonEmpty(sess.UserID, u.ID),
		TenantID:   firstNonEmpty(sess.OrgID, org.ID),
		ExpiresAt:  sess.ExpiresAt,
		Email:      u.Email,
		Name:       u.Name,
		TenantName: org.Name,
		TenantKind: org.Kind,
		Consents:   append([]UserConsent(nil), u.Consents...),
	})
}

func (f *FileStore) journalPool() (*pgxpool.Pool, bool) {
	if f == nil || f.docs == nil {
		return nil, false
	}
	pg, ok := f.docs.(*pgDocs)
	if !ok || pg == nil {
		return nil, false
	}
	p := pg.Pool()
	if p == nil {
		return nil, false
	}
	return p, true
}

func journalLog(table string, err error) {
	if err != nil {
		log.Printf("platform: journal %s: %v", table, err)
	}
}

func (f *FileStore) JournalSession(ctx context.Context, rec SessionJournal) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	journalLog("user_session", writeSession(ctx, pool, rec))
}

func (f *FileStore) JournalAdvisory(ctx context.Context, rec AdvisoryJournal) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	journalLog("advisory_letter", writeAdvisory(ctx, pool, rec))
}

func (f *FileStore) JournalPaymentCreated(ctx context.Context, rec PaymentJournal) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	journalLog("payment_attempt", writePaymentCreated(ctx, pool, rec))
}

func (f *FileStore) JournalPaymentStatus(ctx context.Context, orderID, status string) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	journalLog("payment_attempt", writePaymentStatus(ctx, pool, orderID, status))
}

func (f *FileStore) JournalWage(ctx context.Context, rec WageJournal) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	journalLog("wage_handoff", writeWageHandoff(ctx, pool, rec))
}

// JournalExcel records a request for a spreadsheet copy when the bundle
// already has a register file. It does nothing without a Postgres pool.
func (f *FileStore) JournalExcel(ctx context.Context, rec ExcelJournal) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	row, err := f.resolveExcel(rec)
	if err != nil {
		journalLog("excel_request", err)
		return
	}
	journalLog("excel_request", writeExcel(ctx, pool, row))
}

func (f *FileStore) JournalMail(ctx context.Context, rec MailJournal) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	journalLog("mail_outbox", writeMail(ctx, pool, rec))
}

// journalPayroll stores a draft or disabled vendor link. It never stores a
// secret and it never marks the link active.
func (f *FileStore) journalPayroll(ctx context.Context, tenant string, conn payrollConnection) {
	pool, ok := f.journalPool()
	if !ok {
		return
	}
	status := conn.Status
	if status != "disabled" {
		status = "draft"
	}
	ref := strings.TrimSpace(conn.SecretRef)
	if ref == "" {
		ref = "external:not-configured"
	}
	id := "pay_" + strings.ToLower(strings.TrimSpace(conn.Vendor))
	journalLog("payroll_connection", withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := journalSet(ctx, tx, "records.tenant", tenant); err != nil {
			return err
		}
		if err := ensureTenant(ctx, tx, tenant, tenant, "company", true); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sqlUpsertPayroll, tenant, id, conn.Vendor, status, ref)
		return err
	}))
}

func noteWageHandoff(ctx context.Context, tenantID, runID, status string) {
	pool := boundJournalPool.Load()
	if pool == nil {
		return
	}
	journalLog("wage_handoff", writeWageHandoff(ctx, pool, WageJournal{TenantID: tenantID, RunID: runID, Status: status}))
}

func wageHandoffRunID(tenant, period string) string {
	sum := sha256.Sum256([]byte(tenant + "\n" + period))
	return "run_" + hex.EncodeToString(sum[:8])
}

func (s *Server) journalCreatedRazorpayOrder(ctx context.Context, pi PaymentIntent) {
	if s == nil {
		return
	}
	fs, ok := s.repo.(*FileStore)
	if !ok {
		return
	}
	fs.JournalPaymentCreated(ctx, PaymentJournal{
		ID:          pi.ID,
		TenantID:    pi.OrgID,
		Provider:    pi.Provider,
		OrderID:     pi.ProviderOrderID,
		AmountPaise: pi.AmountPaise,
	})
}

func (s *Server) journalRazorpayOutcome(ctx context.Context, ev razorpayEvent, outcome string) {
	if s == nil {
		return
	}
	var status string
	switch outcome {
	case "fulfilled":
		status = "paid"
	case "failed_recorded":
		status = "failed"
	default:
		return
	}
	fs, ok := s.repo.(*FileStore)
	if !ok {
		return
	}
	fs.JournalPaymentStatus(ctx, ev.Payload.Payment.Entity.OrderID, status)
}

func (s *Server) journalAdvisoryPDF(ctx context.Context, a *authCtx, rep *advisoryReport, pdf []byte) {
	if s == nil || a == nil || rep == nil {
		return
	}
	fs, ok := s.repo.(*FileStore)
	if !ok {
		return
	}
	sum := sha256.Sum256(pdf)
	sha := hex.EncodeToString(sum[:])
	dsID, _ := rep.Dataset["id"].(string)
	origin, _ := rep.Dataset["origin"].(string)
	src, _ := rep.Dataset["source_hash"].(string)
	fs.JournalAdvisory(ctx, AdvisoryJournal{
		TenantID:   a.Org.ID,
		TenantName: a.Org.Name,
		TenantKind: a.Org.Kind,
		DatasetID:  dsID,
		Origin:     origin,
		SourceSHA:  src,
		Period:     rep.Period,
		Tier:       rep.Tier,
		ObjectKey:  "advisory/" + a.Org.ID + "/" + rep.Period + "/" + sha + ".pdf",
		FileSHA256: sha,
	})
}

func journalLetter(repo any, rec MailJournal) {
	fs, ok := repo.(*FileStore)
	if !ok {
		return
	}
	rec.SentAt = nil
	fs.JournalMail(context.Background(), rec)
}

func withJournalTx(ctx context.Context, pool *pgxpool.Pool, fn func(context.Context, pgx.Tx) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func journalSet(ctx context.Context, tx pgx.Tx, key, val string) error {
	_, err := tx.Exec(ctx, sqlSetConfig, key, val)
	return err
}

func tenantKindOK(kind string) bool {
	switch kind {
	case "company", "consultant", "contractor", "managed_service":
		return true
	default:
		return false
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func ensureTenant(ctx context.Context, tx pgx.Tx, id, name, kind string, defaulted bool) error {
	if id == "" {
		return journalSkip("tenant id is empty")
	}
	if name == "" {
		name = id
	}
	if !tenantKindOK(kind) {
		return journalSkip("tenant kind is not one of company, consultant, contractor, managed_service")
	}
	var inserted string
	err := tx.QueryRow(ctx, sqlEnsureTenant, id, name, kind).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if defaulted {
		log.Printf("platform: journal tenant %s: kind was not on the call, parent row uses company", id)
	}
	return nil
}

func writeSession(ctx context.Context, pool *pgxpool.Pool, rec SessionJournal) error {
	if rec.Hash == "" || rec.UserID == "" || rec.TenantID == "" || rec.Email == "" || rec.Name == "" || rec.ExpiresAt.IsZero() {
		return journalSkip("session is missing user, tenant, email, name, hash, or expiry")
	}
	if strings.ContainsAny(rec.Email, "\r\n") || strings.ContainsAny(rec.Name, "\r\n") {
		return journalSkip("user email or name is not a single line")
	}
	kind := rec.TenantKind
	defaulted := false
	if kind == "" {
		kind = "company"
		defaulted = true
	}
	return withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := journalSet(ctx, tx, "records.tenant", rec.TenantID); err != nil {
			return err
		}
		if err := journalSet(ctx, tx, "records.actor", rec.UserID); err != nil {
			return err
		}
		if err := ensureTenant(ctx, tx, rec.TenantID, rec.TenantName, kind, defaulted); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureUser, rec.UserID, rec.Email, rec.Name, journalMarker, rec.TenantID); err != nil {
			return err
		}
		for _, c := range rec.Consents {
			law := strings.ToLower(strings.TrimSpace(c.Law))
			purpose := strings.TrimSpace(c.Purpose)
			if (law != "dpdp" && law != "gdpr") || purpose == "" || c.GrantedAt.IsZero() {
				continue
			}
			id := strings.TrimSpace(c.ID)
			if id == "" {
				sum := sha256.Sum256([]byte(rec.TenantID + "|" + rec.UserID + "|" + law + "|" + purpose))
				id = "cns_" + hex.EncodeToString(sum[:8])
			}
			if _, err := tx.Exec(ctx, sqlInsertConsent, rec.TenantID, id, rec.UserID, purpose, law, c.GrantedAt, c.WithdrawnAt); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, sqlInsertSession, rec.Hash, rec.UserID, rec.TenantID, rec.ExpiresAt)
		return err
	})
}

func packForTier(tier string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "free":
		return "starter", true
	case "basic":
		return "basic", true
	case "premium":
		return "premium", true
	case "platinum":
		return "labour_codes", true
	default:
		return "", false
	}
}

func writeAdvisory(ctx context.Context, pool *pgxpool.Pool, rec AdvisoryJournal) error {
	if rec.TenantID == "" {
		return journalSkip("advisory has no tenant")
	}
	if rec.DatasetID == "" {
		return journalSkip("advisory has no dataset, and validation_run requires one")
	}
	switch rec.Origin {
	case "sample", "upload", "api":
	default:
		return journalSkip("advisory dataset origin is not sample, upload, or api")
	}
	if rec.ObjectKey == "" {
		return journalSkip("advisory object key is empty")
	}
	if !shaShape.MatchString(rec.FileSHA256) {
		return journalSkip("advisory file hash is not 64 hex characters")
	}
	pack, ok := packForTier(rec.Tier)
	if !ok {
		return journalSkip("advisory tier has no validation pack")
	}
	if strings.EqualFold(strings.TrimSpace(rec.Tier), "platinum") {
		log.Printf("platform: journal advisory: tier platinum uses validation pack labour_codes")
	}
	kind := rec.TenantKind
	defaulted := false
	if kind == "" {
		kind = "company"
		defaulted = true
	}
	var src any
	if shaShape.MatchString(rec.SourceSHA) {
		src = rec.SourceSHA
	}
	sum := sha256.Sum256([]byte(rec.TenantID + "|" + rec.DatasetID + "|" + rec.Period + "|" + rec.FileSHA256))
	suffix := hex.EncodeToString(sum[:8])
	return withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := journalSet(ctx, tx, "records.tenant", rec.TenantID); err != nil {
			return err
		}
		if err := journalSet(ctx, tx, "records.catalogue_write", "true"); err != nil {
			return err
		}
		if err := ensureTenant(ctx, tx, rec.TenantID, rec.TenantName, kind, defaulted); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsurePack, pack); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureDataset, rec.TenantID, rec.DatasetID, rec.Origin, src); err != nil {
			return err
		}
		runID := "run_" + suffix
		if _, err := tx.Exec(ctx, sqlEnsureRun, rec.TenantID, runID, rec.DatasetID, pack); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sqlInsertAdvisory, rec.TenantID, "let_"+suffix, runID, rec.ObjectKey, rec.FileSHA256)
		return err
	})
}

func writePaymentCreated(ctx context.Context, pool *pgxpool.Pool, rec PaymentJournal) error {
	if rec.Provider != "razorpay" {
		return journalSkip("payment attempt provider is not razorpay")
	}
	if strings.TrimSpace(rec.ID) == "" || strings.TrimSpace(rec.OrderID) == "" {
		return journalSkip("payment attempt is missing an id or order id")
	}
	if rec.AmountPaise < 0 {
		return journalSkip("payment attempt amount is negative")
	}
	return withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if rec.TenantID != "" {
			if err := journalSet(ctx, tx, "records.tenant", rec.TenantID); err != nil {
				return err
			}
		}
		if err := journalSet(ctx, tx, "records.billing_admin", "true"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sqlPaymentAttemptInsert, rec.ID, rec.OrderID, rec.AmountPaise)
		return err
	})
}

func writePaymentStatus(ctx context.Context, pool *pgxpool.Pool, orderID, status string) error {
	if status != "paid" && status != "failed" {
		return journalSkip("payment status is not paid or failed")
	}
	if strings.TrimSpace(orderID) == "" {
		return journalSkip("payment status is missing an order id")
	}
	return withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := journalSet(ctx, tx, "records.billing_admin", "true"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sqlPaymentAttemptStatus, orderID, status)
		return err
	})
}

func writeWageHandoff(ctx context.Context, pool *pgxpool.Pool, rec WageJournal) error {
	switch rec.Status {
	case "sent", "returned", "failed":
	default:
		return journalSkip("wage handoff status is not sent, returned, or failed")
	}
	if strings.TrimSpace(rec.TenantID) == "" || strings.TrimSpace(rec.RunID) == "" {
		return journalSkip("wage handoff has no tenant or validation run, and both are required")
	}
	suffix := strings.TrimPrefix(rec.RunID, "run_")
	if suffix == "" {
		return journalSkip("wage handoff run id is empty")
	}
	return withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := journalSet(ctx, tx, "records.tenant", rec.TenantID); err != nil {
			return err
		}
		if err := journalSet(ctx, tx, "records.catalogue_write", "true"); err != nil {
			return err
		}
		if err := ensureTenant(ctx, tx, rec.TenantID, rec.TenantID, "company", true); err != nil {
			return err
		}
		// validation_pack.id only allows starter, basic, premium, labour_codes.
		// premium here is the shell row the handoff hangs on. It is not a purchased plan.
		if _, err := tx.Exec(ctx, sqlEnsurePack, "premium"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureDataset, rec.TenantID, "ds_"+suffix, "api", nil); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureRun, rec.TenantID, rec.RunID, "ds_"+suffix, "premium"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sqlInsertWage, rec.TenantID, "hop_"+suffix, rec.RunID, rec.Status)
		return err
	})
}

type excelWrite struct {
	TenantID     string
	TenantName   string
	TenantKind   string
	RequestID    string
	UserID       string
	OutputID     string
	RunID        string
	LocationID   string
	LocationName string
	State        string
	City         string
	Period       string
	FormatID     string
	Act          string
	Form         string
	Title        string
	Regime       string
	SHA          string
	ObjectKey    string
	PackID       string
	DatasetID    string
	Origin       string
	SourceSHA    string
}

func (f *FileStore) resolveExcel(in ExcelJournal) (excelWrite, error) {
	if in.TenantID == "" || in.RequestID == "" || in.UserID == "" {
		return excelWrite{}, journalSkip("excel request is missing a tenant, request id, or user")
	}
	if in.TenantKind != "" && !tenantKindOK(in.TenantKind) {
		return excelWrite{}, journalSkip("excel request tenant kind is not one this store can record")
	}
	if strings.TrimSpace(in.BundleID) == "" {
		return excelWrite{}, journalSkip("excel request has no bundle, so there is no register output")
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.st.Bundles == nil {
		return excelWrite{}, journalSkip("excel request bundle is not in the platform document")
	}
	b, ok := f.st.Bundles[in.BundleID]
	if !ok || b.OrgID != in.TenantID {
		return excelWrite{}, journalSkip("excel request bundle is not in this tenant")
	}
	match := func(it BundleItem) bool {
		if in.LocationID != "" && it.LocationID != in.LocationID {
			return false
		}
		if in.Period != "" && it.Period != in.Period {
			return false
		}
		if !periodShape.MatchString(it.Period) || it.FormatID == "" || it.LocationID == "" {
			return false
		}
		if it.Regime != "pre_code" && it.Regime != "transition" && it.Regime != "labour_code" {
			return false
		}
		return true
	}
	var item BundleItem
	var sha, key string
	found := false
	for _, it := range b.Items {
		if !match(it) || !shaShape.MatchString(it.PDFSHA256) {
			continue
		}
		item, sha, key, found = it, it.PDFSHA256, it.PDFPath, true
		break
	}
	if !found {
		for _, it := range b.Items {
			if !match(it) || !shaShape.MatchString(it.XLSXSHA256) {
				continue
			}
			item, sha, key, found = it, it.XLSXSHA256, it.XLSXPath, true
			break
		}
	}
	if !found {
		return excelWrite{}, journalSkip("excel request has no register output with a period, format, location, regime and file hash")
	}
	if f.st.Locations == nil {
		return excelWrite{}, journalSkip("excel request location is not in the platform document")
	}
	loc, ok := f.st.Locations[item.LocationID]
	if !ok || loc.OrgID != in.TenantID || loc.Name == "" || loc.State == "" || loc.City == "" {
		return excelWrite{}, journalSkip("excel request location is missing a name, state, or city")
	}
	if key == "" {
		ext := "pdf"
		if sha == item.XLSXSHA256 && !shaShape.MatchString(item.PDFSHA256) {
			ext = "xlsx"
		}
		key = fmt.Sprintf("bundles/%s/%d.%s", b.ID, item.N, ext)
	}
	sum := sha256.Sum256([]byte(in.TenantID + "|" + b.ID + "|" + item.FormatID + "|" + item.LocationID + "|" + item.Period + "|" + sha))
	kind := in.TenantKind
	if kind == "" {
		kind = "company"
	}
	name := in.TenantName
	if name == "" {
		name = in.TenantID
	}
	pack := b.Tier
	if pack == "" {
		pack = "register"
	}
	act, form, title := item.ActCode, item.FormCode, item.Title
	if act == "" {
		act = "-"
	}
	if form == "" {
		form = item.FormatID
	}
	if title == "" {
		title = item.FormatID
	}
	row := excelWrite{
		TenantID: in.TenantID, TenantName: name, TenantKind: kind,
		RequestID: in.RequestID, UserID: in.UserID,
		OutputID: "out_" + hex.EncodeToString(sum[:8]), RunID: b.ID,
		LocationID: loc.ID, LocationName: loc.Name, State: loc.State, City: loc.City,
		Period: item.Period, FormatID: item.FormatID, Act: act, Form: form, Title: title,
		Regime: item.Regime, SHA: sha, ObjectKey: key, PackID: pack,
	}
	if dsID := b.Request.DatasetID; dsID != "" && f.st.Datasets != nil {
		if ds, ok := f.st.Datasets[dsID]; ok && ds.OrgID == in.TenantID {
			switch ds.Origin {
			case "sample", "upload", "api":
				row.DatasetID = ds.ID
				row.Origin = ds.Origin
				if shaShape.MatchString(ds.SourceHash) {
					row.SourceSHA = ds.SourceHash
				}
			}
		}
	}
	return row, nil
}

func writeExcel(ctx context.Context, pool *pgxpool.Pool, rec excelWrite) error {
	kind := rec.TenantKind
	defaulted := false
	if kind == "" {
		kind = "company"
		defaulted = true
	}
	var dataset any
	var src any
	if rec.DatasetID != "" && (rec.Origin == "sample" || rec.Origin == "upload" || rec.Origin == "api") {
		dataset = rec.DatasetID
		if shaShape.MatchString(rec.SourceSHA) {
			src = rec.SourceSHA
		}
	}
	return withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := journalSet(ctx, tx, "records.tenant", rec.TenantID); err != nil {
			return err
		}
		if err := journalSet(ctx, tx, "records.catalogue_write", "true"); err != nil {
			return err
		}
		if err := ensureTenant(ctx, tx, rec.TenantID, rec.TenantName, kind, defaulted); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureLocation, rec.TenantID, rec.LocationID, rec.LocationName, rec.State, rec.City); err != nil {
			return err
		}
		if dataset != nil {
			if _, err := tx.Exec(ctx, sqlEnsureDataset, rec.TenantID, rec.DatasetID, rec.Origin, src); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, sqlEnsureFormat, rec.FormatID, rec.Act, rec.State, rec.Form, rec.Title); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureFormatVersion, rec.FormatID, rec.Regime, rec.SHA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureRegisterRun, rec.TenantID, rec.RunID, rec.Period, rec.PackID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sqlEnsureRegisterOutput, rec.TenantID, rec.OutputID, rec.RunID, rec.LocationID, rec.Period, rec.FormatID, rec.SHA, rec.ObjectKey, dataset); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sqlInsertExcel, rec.TenantID, rec.RequestID, rec.OutputID, rec.UserID)
		return err
	})
}

func writeMail(ctx context.Context, pool *pgxpool.Pool, rec MailJournal) error {
	if strings.TrimSpace(rec.ID) == "" || strings.TrimSpace(rec.ToEmail) == "" || strings.TrimSpace(rec.Subject) == "" || rec.Body == "" {
		return journalSkip("mail is missing an id, recipient, subject, or body")
	}
	if strings.ContainsAny(rec.ToEmail, "\r\n") || strings.ContainsAny(rec.Subject, "\r\n") {
		return journalSkip("mail recipient or subject is not a single line")
	}
	return withJournalTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		if rec.TenantID != "" {
			if err := journalSet(ctx, tx, "records.tenant", rec.TenantID); err != nil {
				return err
			}
		}
		if err := journalSet(ctx, tx, "records.billing_admin", "true"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sqlInsertMail, rec.ID, rec.ToEmail, rec.Subject, rec.Body, rec.SentAt)
		return err
	})
}
