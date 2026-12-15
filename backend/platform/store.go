package platform

// Storage design
//
// Repository is the narrow persistence port used by the platform server.
// Every read that takes an orgID is org-scoped: an id that belongs to another
// org is reported as ErrNotFound, which the HTTP layer maps to 404.
//
// FileStore is the development/single-node adapter: the whole state lives in
// DataDir/platform.json, guarded by a mutex, and every mutation rewrites the
// file atomically (write tmp, fsync, rename, fsync dir). A failed write rolls
// the in-memory change back so memory and disk never diverge.
//
// Binary artefacts (rendered items and bundle ZIPs) are not kept in the JSON
// state; ArtifactStore writes them as files under DataDir (bundles/<id>.zip,
// bundles/<id>/<n>.pdf|.xlsx) and the bundle metadata records their sha256.
//
// When Config.DatabaseURL is set, the document and the relational rows commit
// in one transaction. Org, user, session, location, dataset, employee, month
// and subscription reads come back from those tables. The JSON file is only
// a cache written after the commit. Artefact files stay under DataDir.
// The interface deliberately has no generic query surface.

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"interim-registers/workforce"
)

var (
	ErrNotFound = errors.New("platform: not found")
	ErrConflict = errors.New("platform: conflict")
)

// User is a stored account. PasswordHash is never serialised to clients.
type User struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"password_hash"`
	CreatedAt    time.Time `json:"created_at"`
	// Role is a MENU_CONFIG role id. Empty means the org's administrator
	// role (users stored before roles existed). LocationIDs limits a
	// location_user to those locations.
	Role        string     `json:"role,omitempty"`
	LocationIDs []string   `json:"location_ids,omitempty"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	// Consents are DPDP or GDPR grants. The password is not part of a consent.
	Consents []UserConsent `json:"consents,omitempty"`
	// PasswordChangedAt invalidates sessions that started before the change.
	PasswordChangedAt time.Time `json:"password_changed_at,omitempty"`
	// PwGen increases on every password change. Sessions keep the value from when they started.
	PwGen int `json:"pw_gen,omitempty"`
	// ResetHash is the sha256 of a one-time reset secret. The secret itself is only in the email.
	ResetHash string `json:"reset_hash,omitempty"`
	// MFA is an authenticator code. Pending holds a secret until confirmed.
	MFASecret    string    `json:"mfa_secret,omitempty"`
	MFAPending   string    `json:"mfa_pending,omitempty"`
	MFAEnabled   bool      `json:"mfa_enabled,omitempty"`
	ResetExpires time.Time `json:"reset_expires,omitempty"`
}

// Session is keyed by the sha256 of the random session id; the id itself is
// only ever in the client's cookie.
type Session struct {
	Hash      string    `json:"hash"`
	UserID    string    `json:"user_id"`
	OrgID     string    `json:"org_id"`
	CSRF      string    `json:"csrf"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	// PwGen matches User.PwGen. A password change bumps the user, so older sessions stop.
	PwGen int `json:"pw_gen,omitempty"`
	// Device and IPPrefix are a short summary for the session list
	// (auth_sessions.go): "Chrome on Windows" and a masked network
	// ("203.0.113.x"), never the full user agent or address.
	Device   string `json:"device,omitempty"`
	IPPrefix string `json:"ip_prefix,omitempty"`
}

// UserConsent is one grant. Law is dpdp or gdpr. WithdrawnAt set means withdrawn.
type UserConsent struct {
	ID          string     `json:"id,omitempty"`
	Purpose     string     `json:"purpose"`
	Law         string     `json:"law"`
	GrantedAt   time.Time  `json:"granted_at"`
	WithdrawnAt *time.Time `json:"withdrawn_at,omitempty"`
	// NoticeVersion is the privacy notice the person accepted (privacy_notice.go).
	NoticeVersion string `json:"notice_version,omitempty"`
}

// Subscription is the org's trial state. Paid tiers come from Entitlements.
type Subscription struct {
	OrgID          string    `json:"org_id"`
	Status         string    `json:"status"` // trial
	TrialTier      string    `json:"trial_tier"`
	BundleLimit    int       `json:"bundle_limit"`
	BundlesUsed    int       `json:"bundles_used"`
	ChargedBundles []string  `json:"charged_bundles,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type GSTLine struct {
	Label  string `json:"label"`
	Rate   string `json:"rate_percent"`
	Amount string `json:"amount"`
}

// Order is a TEST-MODE order and invoice. No real payment is ever taken.
type Order struct {
	ID             string    `json:"id"`
	OrgID          string    `json:"org_id"`
	InvoiceNumber  string    `json:"invoice_number"`
	PlanID         string    `json:"plan_id"`
	Tier           string    `json:"tier"`
	Months         int       `json:"months"`
	Headcount      int       `json:"headcount"`
	Currency       string    `json:"currency"`
	UnitPrice      string    `json:"unit_price_inr_employee_month"`
	Subtotal       string    `json:"subtotal"`
	GST            GSTLine   `json:"gst"`
	Amount         string    `json:"amount"`
	Status         string    `json:"status"` // paid_test
	TestMode       bool      `json:"test_mode"`
	Label          string    `json:"label"`
	PriceNote      string    `json:"price_note"`
	EntitlementID  string    `json:"entitlement_id"`
	IdempotencyKey string    `json:"idempotency_key,omitempty"`
	RequestHash    string    `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
}

type orderRecord struct {
	Order
	RequestHash string `json:"request_hash"`
}

type Entitlement struct {
	ID         string    `json:"id"`
	OrgID      string    `json:"org_id"`
	Tier       string    `json:"tier"`
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
	OrderID    string    `json:"order_id"`
	TestMode   bool      `json:"test_mode"`
}

// BundleItem is one rendered (or failed) format/location/period.
type BundleItem struct {
	N            int    `json:"n"`
	FormatID     string `json:"format_id"`
	LocationID   string `json:"location_id"`
	Period       string `json:"period"`
	Status       string `json:"status"` // queued | running | done | failed
	Pages        int    `json:"pages"`
	MissingCount int    `json:"missing_count"`
	Error        string `json:"error,omitempty"`
	ActCode      string `json:"act_code,omitempty"`
	FormCode     string `json:"form_code,omitempty"`
	Title        string `json:"title,omitempty"`
	Regime       string `json:"regime,omitempty"`
	LocationName string `json:"location_name,omitempty"`
	// Contractor is set on CLRA items kept per contractor at a site (phase 2 A).
	Contractor string `json:"contractor,omitempty"`
	// Client, State and ActName place the item in the zip tree and the index
	// (bundle_layout.go): the client's short name, the location's state and the
	// readable Act folder name.
	Client           string         `json:"client,omitempty"`
	State            string         `json:"state,omitempty"`
	ActName          string         `json:"act_name,omitempty"`
	PDFPath          string         `json:"pdf_path,omitempty"`
	XLSXPath         string         `json:"xlsx_path,omitempty"`
	PDFSHA256        string         `json:"pdf_sha256,omitempty"`
	XLSXSHA256       string         `json:"xlsx_sha256,omitempty"`
	MissingByBinding map[string]int `json:"missing_by_binding,omitempty"`
	// Blockers are the renderer's named blockers when it refused the item
	// (render.BlockedError: code, field, message). Phase 2: operations.
	Blockers       []ItemBlocker `json:"blockers,omitempty"`
	BundleItemMeta               // phase 2 Q: blocked reason, input hash, reuse, timing (bundle_output.go)
}

type Bundle struct {
	ID         string                    `json:"id"`
	OrgID      string                    `json:"org_id"`
	Status     string                    `json:"status"` // queued | running | done | failed | partial
	Done       int                       `json:"done"`
	Failed     int                       `json:"failed"`
	Total      int                       `json:"total"`
	Items      []BundleItem              `json:"items"`
	Skipped    []workforce.Applicability `json:"not_rendered"`
	Request    workforce.BundleRequest   `json:"request"`
	Tier       string                    `json:"tier"`
	CreatedAt  time.Time                 `json:"created_at"`
	FinishedAt *time.Time                `json:"finished_at,omitempty"`
	ZipSHA256  string                    `json:"zip_sha256,omitempty"`
	ZipSize    int64                     `json:"zip_size,omitempty"`
	Downloaded bool                      `json:"downloaded"`
	Error      string                    `json:"error,omitempty"`
	// ZipName is the download file name <Client>_<Acts>_<Period>_<bdl....>.zip.
	// Empty on a bundle prepared before the layout change: it keeps its old name.
	ZipName string        `json:"zip_name,omitempty"`
	Origin  *BundleOrigin `json:"origin,omitempty"` // phase 2 Q: quick or saved preset, previous version (bundle_output.go)
}

// Repository is the persistence port. Keep it narrow (see package comment).
type Repository interface {
	adminRepository // phase 2: administration (store_admin.go)
	quickRepository // phase 2 Q: saved bundle presets (store_quick.go)
	// CreateAccount stores a new user, org and trial subscription atomically.
	// It returns ErrConflict when the (normalised) email already exists.
	CreateAccount(u User, o workforce.Org, sub Subscription) error
	UserByEmail(email string) (User, error)
	UserByID(id string) (User, error)
	UserByResetHash(hash string) (User, error)
	Org(id string) (workforce.Org, error)

	// Members of an org. PutUser creates or updates a user in an existing
	// org (ErrConflict when another user has the email). DeleteUser also
	// removes the user's sessions.
	ListUsers(orgID string) ([]User, error)
	PutUser(u User) error
	DeleteUser(orgID, id string) error

	PutSession(s Session) error
	SessionByHash(hash string) (Session, error)
	DeleteSession(hash string) error
	// ListUserSessions lists the user's unexpired sessions in any org
	// (auth_sessions.go). DeleteUserSessions removes them all except keep
	// ("" = all) and returns how many were removed.
	ListUserSessions(userID string) ([]Session, error)
	DeleteUserSessions(userID, keep string) (int, error)

	Subscription(orgID string) (Subscription, error)
	// UpdateSubscription is an atomic read-modify-write.
	UpdateSubscription(orgID string, fn func(*Subscription) error) error

	ListLocations(orgID string) ([]workforce.Location, error)
	Location(orgID, id string) (workforce.Location, error)
	PutLocation(l workforce.Location) error
	DeleteLocation(orgID, id string) error

	ListDatasets(orgID string) ([]workforce.Dataset, error)
	Dataset(orgID, id string) (workforce.Dataset, error)
	PutDataset(d workforce.Dataset) error

	ListBundles(orgID string) ([]Bundle, error)
	Bundle(orgID, id string) (Bundle, error)
	PutBundle(b Bundle) error
	// ListBundlesByStatus is used at start-up to recover interrupted jobs.
	ListBundlesByStatus(statuses ...string) ([]Bundle, error)

	ListOrders(orgID string) ([]Order, error)
	OrderByIdempotencyKey(orgID, key string) (Order, error)
	// CreateOrder stores the order and its entitlement atomically and
	// assigns the next invoice sequence number via fn. ErrConflict if the
	// idempotency key is already used.
	CreateOrder(o Order, e Entitlement, invoice func(seq int) string) (Order, error)
	ListEntitlements(orgID string) ([]Entitlement, error)

	// Filing status recorded by users for computed return instances.
	ListReturnStatuses(orgID string) (map[string]ReturnStatus, error)
	PutReturnStatus(rs ReturnStatus) error

	// MySpace conversation, per user within one org (myspace.go).
	ListChat(orgID, userID string) ([]ChatMessage, error)
	AppendChat(m ChatMessage, keep int) error
	ClearChat(orgID, userID string) error
	orgRepository // phase 2 workstream A: entities, portfolios, contracts, work context (store_org.go)

	reviewRepository  // phase 2 workstream B (store_review.go)
	govRepository     // phase 2 workstream D: governance (store_gov.go)
	serviceRepository // phase 2 workstream C: managed service and return workbench (store_service.go)
	scopeRepository   // phase 2 workstream H (store_scope.go)
}

// ReturnStatus is user-recorded filing progress for one return instance. It is
// never set by generating or downloading a file.
type ReturnStatus struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	Status    string    `json:"status"` // prepared | filed | acknowledged
	Reference string    `json:"reference,omitempty"`
	Note      string    `json:"note,omitempty"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ---------- JSON file implementation ----------

type fileState struct {
	Version       int                           `json:"version"`
	Users         map[string]User               `json:"users"`
	Orgs          map[string]workforce.Org      `json:"orgs"`
	Sessions      map[string]Session            `json:"sessions"`
	Subscriptions map[string]Subscription       `json:"subscriptions"`
	Locations     map[string]workforce.Location `json:"locations"`
	Datasets      map[string]workforce.Dataset  `json:"datasets"`
	Bundles       map[string]Bundle             `json:"bundles"`
	Orders        map[string]orderRecord        `json:"orders"`
	Entitlements  map[string]Entitlement        `json:"entitlements"`
	InvoiceSeq    int                           `json:"invoice_seq"`
	Returns       map[string]ReturnStatus       `json:"returns"`         // key org_id|return id
	Chats         map[string][]chatRecord       `json:"chats"`           // key org_id|user_id
	Service       serviceState                  `json:"service"`         // phase 2 workstream C (store_service.go)
	Admin         *adminState                   `json:"admin,omitempty"` // phase 2: administration (store_admin.go)
	Org2          orgState                      `json:"org2"`            // phase 2 workstream A (store_org.go)
	Review        reviewState                   `json:"review"`          // phase 2 workstream B (store_review.go)
	Gov           govState                      `json:"gov"`             // phase 2 workstream D (store_gov.go)
	Scope         scopeState                    `json:"scope"`           // phase 2 workstream H (store_scope.go)
	Quick         quickState                    `json:"quick"`           // phase 2 Q (store_quick.go)
	Mandates      map[string]*orgMandates       `json:"mandates,omitempty"`
}

type FileStore struct {
	mu    sync.RWMutex
	path  string
	st    fileState
	clock func() time.Time
	docs  docStore
	rev   int64
}

// OpenFileStore loads (or creates) DataDir/platform.json.
func OpenFileStore(dir string, clock func() time.Time) (*FileStore, error) {
	return OpenFileStoreDSN(dir, clock, "")
}

// OpenFileStoreDSN uses Postgres as the source of truth when dsn is set.
// The JSON file is written after each committed database revision. An empty
// database is filled once from a JSON file that already has data.
func OpenFileStoreDSN(dir string, clock func() time.Time, dsn string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	fs := &FileStore{path: filepath.Join(dir, "platform.json"), clock: clock}
	if dsn != "" {
		docs, err := openPgDocs(context.Background(), dsn)
		if err != nil {
			return nil, err
		}
		fs.docs = docs
	}
	b, err := os.ReadFile(fs.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &fs.st); err != nil {
			return nil, fmt.Errorf("platform: corrupt %s: %w", fs.path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		fs.st.Version = 1
	default:
		return nil, err
	}
	fs.initMaps()
	if err := fs.syncFromDocs(); err != nil {
		if c, ok := fs.docs.(*pgDocs); ok {
			c.Close()
		}
		return nil, err
	}
	if pg, ok := fs.docs.(*pgDocs); ok {
		if err := pg.project(context.Background(), &fs.st, fs.rev); err != nil {
			pg.Close()
			return nil, err
		}
		if err := fs.backfillSessionSections(pg); err != nil {
			pg.Close()
			return nil, err
		}
		go fs.pollRevisions(pg.done, revisionPollEvery)
	}
	return fs, nil
}

func (f *FileStore) syncFromDocs() error {
	if f.docs == nil {
		return nil
	}
	var st fileState
	var body []byte
	var rev int64
	var ok bool
	var err error
	if pg := f.postgres(); pg != nil {
		st, body, rev, ok, err = pg.loadState(context.Background()) // (e) users from the tables
	} else {
		body, rev, ok, err = f.docs.Load(context.Background(), "state")
		if err == nil && ok {
			err = json.Unmarshal(body, &st)
		}
	}
	_ = body
	if err != nil {
		return err
	}
	if ok {
		f.st = st
		f.rev = rev
		f.initMaps()
		raw, err := json.Marshal(&f.st)
		if err != nil {
			return err
		}
		return writeFileAtomic(f.path, raw)
	}
	if len(f.st.Users) == 0 && len(f.st.Orgs) == 0 && len(f.st.Locations) == 0 && len(f.st.Mandates) == 0 {
		return nil
	}
	raw, err := json.Marshal(&f.st)
	if err != nil {
		return err
	}
	rev, err = f.commitLocked(raw)
	if err != nil {
		return err
	}
	f.rev = rev
	return nil
}

func (f *FileStore) initMaps() {
	st := &f.st
	if st.Users == nil {
		st.Users = map[string]User{}
	}
	if st.Orgs == nil {
		st.Orgs = map[string]workforce.Org{}
	}
	if st.Sessions == nil {
		st.Sessions = map[string]Session{}
	}
	if st.Subscriptions == nil {
		st.Subscriptions = map[string]Subscription{}
	}
	if st.Locations == nil {
		st.Locations = map[string]workforce.Location{}
	}
	if st.Datasets == nil {
		st.Datasets = map[string]workforce.Dataset{}
	}
	if st.Bundles == nil {
		st.Bundles = map[string]Bundle{}
	}
	if st.Orders == nil {
		st.Orders = map[string]orderRecord{}
	}
	if st.Entitlements == nil {
		st.Entitlements = map[string]Entitlement{}
	}
	if st.Returns == nil {
		st.Returns = map[string]ReturnStatus{}
	}
	if st.Chats == nil {
		st.Chats = map[string][]chatRecord{}
	}
	if st.Admin == nil {
		st.Admin = newAdminState()
	} else {
		st.Admin.fill()
	} // phase 2: administration
	st.Org2.init()      // phase 2 workstream A (store_org.go)
	st.initReviewMaps() // phase 2 workstream B
	st.Gov.init()       // phase 2 workstream D (store_gov.go)
	st.Service.init()   // phase 2 workstream C (store_service.go)
	st.Scope.init()     // phase 2 workstream H (store_scope.go)
	st.Quick.init()     // phase 2 Q (store_quick.go)
	if st.Mandates == nil {
		st.Mandates = map[string]*orgMandates{}
	}
}

// persist writes the state atomically. Caller holds f.mu (write).
func (f *FileStore) persist() error {
	b, err := json.Marshal(&f.st)
	if err != nil {
		return err
	}
	if f.docs != nil {
		rev, err := f.commitLocked(b)
		if err != nil {
			return err
		}
		f.rev = rev
	}
	return writeFileAtomic(f.path, b)
}

func (f *FileStore) commitLocked(body []byte) (int64, error) {
	if pg, ok := f.docs.(*pgDocs); ok {
		return pg.SaveState(context.Background(), "state", body, f.rev, &f.st)
	}
	return f.docs.Save(context.Background(), "state", body, f.rev)
}

func (f *FileStore) postgres() *pgDocs {
	pg, _ := f.docs.(*pgDocs)
	return pg
}

func writeFileAtomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// mutate applies fn under the write lock and persists; if persisting fails
// the undo returned by fn is run.
//
// Phase 2 step 2 (docs/architecture/phase2-next.md (e)): with Postgres,
// another replica may have committed a newer revision. The commit then fails
// with ErrConflict; the process reloads the committed document, applies fn
// again to the fresh state and retries. fn must therefore be re-appliable:
// it may run more than once and must derive everything from st (every
// FileStore closure only assigns to captured results, never accumulates).
// An ErrConflict returned by fn itself (a domain conflict such as a
// duplicate email) is returned as is and never retried.
func (f *FileStore) mutate(fn func(st *fileState) (undo func(), err error)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if pg := f.postgres(); pg != nil {
		err := f.mutateLocked(pg, fn)
		if !errors.Is(err, errNoDocument) {
			return err
		}
		// no document yet: the first commit inserts it (optimistic below)
	}
	for attempt := 0; ; attempt++ {
		undo, err := fn(&f.st)
		if err != nil {
			return err
		}
		err = f.persist()
		if err == nil {
			return nil
		}
		if undo != nil {
			undo()
		}
		if !errors.Is(err, ErrConflict) || f.postgres() == nil || attempt >= mutateRetries {
			if errors.Is(err, ErrConflict) && attempt >= mutateRetries {
				return fmt.Errorf("%w: document still contended after %d retries", ErrConflict, attempt)
			}
			return err
		}
		if rerr := f.reloadLocked(); rerr != nil {
			return err
		}
		// jittered backoff so two replicas do not retry in lockstep
		time.Sleep(time.Duration(1+mrand.IntN(10*(attempt+1))) * time.Millisecond)
	}
}

// mutateRetries bounds the optimistic reload-and-retry loop. With Postgres
// the loop only runs for the very first commit (no document row to lock).
const mutateRetries = 16

var errNoDocument = errors.New("platform: no document row yet")

// mutateLocked is the Postgres write path. It takes the document row lock
// (SELECT ... FOR UPDATE) first, so writers on every replica are serialised
// by Postgres and a commit can never lose the revision race: there is no
// retry to exhaust under load. If another replica committed since this
// process last loaded, the committed document is loaded inside the same
// transaction before fn runs. Lock order is always f.mu, then the row.
func (f *FileStore) mutateLocked(pg *pgDocs, fn func(st *fileState) (undo func(), err error)) error {
	ctx := context.Background()
	tx, err := pg.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var rev int64
	err = tx.QueryRow(ctx, `SELECT revision FROM records.platform_document WHERE id = 'state' FOR UPDATE`).Scan(&rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoDocument
	}
	if err != nil {
		return err
	}
	if rev != f.rev {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT body FROM records.platform_document WHERE id = 'state'`).Scan(&body); err != nil {
			return err
		}
		if err := f.applyLoadedLocked(ctx, tx, pg, body, rev); err != nil {
			return err
		}
	}
	orgsBefore := make([]string, 0, len(f.st.Orgs))
	for id := range f.st.Orgs {
		orgsBefore = append(orgsBefore, id)
	}
	undo, err := fn(&f.st)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		if undo != nil {
			undo()
		}
		return err
	}
	b, err := json.Marshal(&f.st)
	if err != nil {
		return fail(err)
	}
	next, sigs, err := pg.saveStateTx(ctx, tx, "state", b, f.rev, &f.st)
	if err != nil {
		return fail(err)
	}
	// (e)1: an org removed from the document (e.g. the Karma desk clean-up,
	// karma_desk.go dropOrg) takes its work_context rows with it.
	var gone []string
	for _, id := range orgsBefore {
		if _, ok := f.st.Orgs[id]; !ok {
			gone = append(gone, id)
		}
	}
	if err := dropOrgContexts(ctx, tx, gone); err != nil {
		return fail(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fail(err)
	}
	pg.sigs = sigs
	f.rev = next
	return writeFileAtomic(f.path, b)
}

// reloadLocked replaces the in-memory state with the committed document.
// Caller holds f.mu (write). The relational rows always equal the projection
// of the committed document (SaveState writes both in one transaction), so
// the row fingerprints are reset from the loaded state.
func (f *FileStore) reloadLocked() error {
	pg := f.postgres()
	if pg == nil {
		return nil
	}
	st, _, rev, ok, err := pg.loadState(context.Background())
	if err != nil || !ok {
		return err
	}
	return f.applyStateLocked(pg, st, rev)
}

// applyLoadedLocked applies a body read in tx (which also holds the users).
func (f *FileStore) applyLoadedLocked(ctx context.Context, tx pgx.Tx, pg *pgDocs, body []byte, rev int64) error {
	var st fileState
	if err := json.Unmarshal(body, &st); err != nil {
		return err
	}
	if err := mergeUsers(ctx, tx, &st); err != nil {
		return err
	}
	return f.applyStateLocked(pg, st, rev)
}

func (f *FileStore) applyStateLocked(pg *pgDocs, st fileState, rev int64) error {
	f.st = st
	f.rev = rev
	f.initMaps()
	// The rows equal the projection of the committed document, so the
	// employee/month rows need not be rewritten. Core and outputs are
	// written again on the next save: that guarantees every user row carries
	// doc_rev before the body leaves that user out (docsplit_users.go).
	pg.sigs = map[string]tenantSig{}
	for id, sg := range tenantSigs(&f.st, projectState(&f.st)) {
		pg.sigs[id] = tenantSig{Rows: sg.Rows}
	}
	if raw, err := json.Marshal(&f.st); err == nil { // the cache file keeps every user
		_ = writeFileAtomic(f.path, raw)
	}
	return nil
}

// Refresh reloads the document when another replica has committed a newer
// revision. It is called before every request (Server.Handler) so a replica
// reads its own and other replicas' writes, and periodically in the
// background. One indexed single-row read when nothing changed.
func (f *FileStore) Refresh(ctx context.Context) error {
	pg := f.postgres()
	if pg == nil {
		return nil
	}
	var rev int64
	if err := pg.pool.QueryRow(ctx, `SELECT revision FROM records.platform_document WHERE id = 'state'`).Scan(&rev); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	f.mu.RLock()
	cur := f.rev
	f.mu.RUnlock()
	if rev <= cur {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if rev <= f.rev {
		return nil
	}
	return f.reloadLocked()
}

func restoreKey[K comparable, V any](m map[K]V, k K) func() {
	old, had := m[k]
	return func() {
		if had {
			m[k] = old
		} else {
			delete(m, k)
		}
	}
}

func (f *FileStore) CreateAccount(u User, o workforce.Org, sub Subscription) error {
	return f.mutate(func(st *fileState) (func(), error) {
		for _, x := range st.Users {
			if x.Email == u.Email {
				return nil, ErrConflict
			}
		}
		u1, o1, s1 := restoreKey(st.Users, u.ID), restoreKey(st.Orgs, o.ID), restoreKey(st.Subscriptions, o.ID)
		st.Users[u.ID] = u
		st.Orgs[o.ID] = o
		st.Subscriptions[o.ID] = sub
		return func() { u1(); o1(); s1() }, nil
	})
}

func (f *FileStore) UserByEmail(email string) (User, error) {
	if pg := f.postgres(); pg != nil {
		return pg.userByEmail(context.Background(), email)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, u := range f.st.Users {
		if u.Email == email {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (f *FileStore) UserByID(id string) (User, error) {
	if pg := f.postgres(); pg != nil {
		return pg.userByID(context.Background(), id)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if u, ok := f.st.Users[id]; ok {
		return u, nil
	}
	return User{}, ErrNotFound
}

func (f *FileStore) UserByResetHash(hash string) (User, error) {
	if hash == "" {
		return User{}, ErrNotFound
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	var found User
	var ok bool
	for _, u := range f.st.Users {
		if u.ResetHash != "" && subtle.ConstantTimeCompare([]byte(u.ResetHash), []byte(hash)) == 1 {
			found, ok = u, true
		}
	}
	if !ok {
		return User{}, ErrNotFound
	}
	return found, nil
}

func (f *FileStore) ListUsers(orgID string) ([]User, error) {
	if pg := f.postgres(); pg != nil {
		return pg.users(context.Background(), orgID)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []User{}
	for _, u := range f.st.Users {
		if u.OrgID == orgID {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (f *FileStore) PutUser(u User) error {
	// With Postgres, sign-in reads the user row that holds the email, which
	// can be an older id than the one in the process document (rows.go
	// writes the document's user onto that row). Saving the signed-in user
	// (a consent, a profile change) must then update the document's entry
	// for the same person, not fail as a second user with the same email.
	loginID := ""
	if pg := f.postgres(); pg != nil {
		if lu, err := pg.userByEmail(context.Background(), u.Email); err == nil {
			loginID = lu.ID
		}
	}
	return f.mutate(func(st *fileState) (func(), error) {
		if _, ok := st.Orgs[u.OrgID]; !ok {
			return nil, ErrNotFound
		}
		if old, ok := st.Users[u.ID]; ok && old.OrgID != u.OrgID {
			return nil, ErrNotFound
		}
		key := u.ID
		for _, x := range st.Users {
			if x.ID != u.ID && x.Email == u.Email {
				if _, own := st.Users[u.ID]; !own && loginID != "" && loginID == u.ID && x.OrgID == u.OrgID && key == u.ID {
					key = x.ID // the same person under the document's id
					continue
				}
				return nil, ErrConflict
			}
		}
		stored := u
		stored.ID = key
		undo := restoreKey(st.Users, key)
		st.Users[key] = stored
		return undo, nil
	})
}

func (f *FileStore) DeleteUser(orgID, id string) error {
	if err := f.deleteUserDoc(orgID, id); err != nil {
		return err
	}
	if pg := f.postgres(); pg != nil { // (e)1: the user's sessions live in records.user_session
		list, err := pg.sessionsOfUser(context.Background(), id)
		if err != nil {
			return err
		}
		hashes := make([]string, 0, len(list))
		for _, s := range list {
			hashes = append(hashes, s.Hash)
		}
		if _, err := pg.dropSessions(context.Background(), hashes); err != nil {
			return err
		}
	}
	return nil
}

func (f *FileStore) deleteUserDoc(orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		u, ok := st.Users[id]
		if !ok || u.OrgID != orgID {
			return nil, ErrNotFound
		}
		undo := []func(){restoreKey(st.Users, id), restoreKey(st.Chats, orgID+"|"+id)}
		delete(st.Users, id)
		delete(st.Chats, orgID+"|"+id)
		for k, sess := range st.Sessions {
			if sess.UserID == id {
				undo = append(undo, restoreKey(st.Sessions, k))
				delete(st.Sessions, k)
			}
		}
		return func() {
			for _, fn := range undo {
				fn()
			}
		}, nil
	})
}

func (f *FileStore) Org(id string) (workforce.Org, error) {
	if pg := f.postgres(); pg != nil {
		return pg.org(context.Background(), id)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if o, ok := f.st.Orgs[id]; ok {
		return o, nil
	}
	return workforce.Org{}, ErrNotFound
}

func (f *FileStore) PutSession(s Session) error {
	if pg := f.postgres(); pg != nil { // (e)1: records.user_session is authoritative
		return pg.putSession(context.Background(), s, f.clock())
	}
	return f.mutate(func(st *fileState) (func(), error) {
		undo := []func(){restoreKey(st.Sessions, s.Hash)}
		now := f.clock()
		for k, v := range st.Sessions { // prune expired sessions
			if !v.ExpiresAt.After(now) {
				undo = append(undo, restoreKey(st.Sessions, k))
				delete(st.Sessions, k)
			}
		}
		st.Sessions[s.Hash] = s
		return func() {
			for _, u := range undo {
				u()
			}
		}, nil
	})
}

func (f *FileStore) SessionByHash(hash string) (Session, error) {
	if pg := f.postgres(); pg != nil {
		return pg.sessionByHash(context.Background(), hash)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if s, ok := f.st.Sessions[hash]; ok {
		return s, nil
	}
	return Session{}, ErrNotFound
}

func (f *FileStore) DeleteSession(hash string) error {
	if pg := f.postgres(); pg != nil { // (e)1: the row and its work context
		_, err := pg.dropSessions(context.Background(), []string{hash})
		return err
	}
	return f.mutate(func(st *fileState) (func(), error) {
		var undos []func()
		if _, ok := st.Sessions[hash]; ok {
			undos = append(undos, restoreKey(st.Sessions, hash))
			delete(st.Sessions, hash)
		}
		for k, c := range st.Org2.Contexts { // the session's own work context ends with it
			if hash != "" && c.Session == hash {
				undos = append(undos, restoreKey(st.Org2.Contexts, k))
				delete(st.Org2.Contexts, k)
			}
		}
		if len(undos) == 0 {
			return nil, nil
		}
		return func() {
			for _, u := range undos {
				u()
			}
		}, nil
	})
}

func (f *FileStore) Subscription(orgID string) (Subscription, error) {
	if pg := f.postgres(); pg != nil {
		return pg.subscription(context.Background(), orgID)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if s, ok := f.st.Subscriptions[orgID]; ok {
		return s, nil
	}
	return Subscription{}, ErrNotFound
}

func (f *FileStore) UpdateSubscription(orgID string, fn func(*Subscription) error) error {
	return f.mutate(func(st *fileState) (func(), error) {
		s, ok := st.Subscriptions[orgID]
		if !ok {
			return nil, ErrNotFound
		}
		s.ChargedBundles = append([]string(nil), s.ChargedBundles...)
		if err := fn(&s); err != nil {
			return nil, err
		}
		u := restoreKey(st.Subscriptions, orgID)
		st.Subscriptions[orgID] = s
		return u, nil
	})
}

func (f *FileStore) ListLocations(orgID string) ([]workforce.Location, error) {
	if pg := f.postgres(); pg != nil {
		return pg.locations(context.Background(), orgID)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []workforce.Location{}
	for _, l := range f.st.Locations {
		if l.OrgID == orgID {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (f *FileStore) Location(orgID, id string) (workforce.Location, error) {
	if pg := f.postgres(); pg != nil {
		return pg.location(context.Background(), orgID, id)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if l, ok := f.st.Locations[id]; ok && l.OrgID == orgID {
		return l, nil
	}
	return workforce.Location{}, ErrNotFound
}

func (f *FileStore) PutLocation(l workforce.Location) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if old, ok := st.Locations[l.ID]; ok && old.OrgID != l.OrgID {
			return nil, ErrNotFound
		}
		// A location name is unique within its client (entity) in the org:
		// two clients may each have a "Head Office".
		for _, x := range st.Locations {
			if x.OrgID == l.OrgID && x.EntityID == l.EntityID && x.ID != l.ID && strings.EqualFold(x.Name, l.Name) {
				return nil, ErrConflict
			}
		}
		u := restoreKey(st.Locations, l.ID)
		st.Locations[l.ID] = l
		return u, nil
	})
}

func (f *FileStore) DeleteLocation(orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		l, ok := st.Locations[id]
		if !ok || l.OrgID != orgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Locations, id)
		delete(st.Locations, id)
		return u, nil
	})
}

func (f *FileStore) ListDatasets(orgID string) ([]workforce.Dataset, error) {
	if pg := f.postgres(); pg != nil {
		return pg.datasets(context.Background(), orgID)
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []workforce.Dataset{}
	for _, d := range f.st.Datasets {
		if d.OrgID == orgID {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (f *FileStore) Dataset(orgID, id string) (workforce.Dataset, error) {
	if pg := f.postgres(); pg != nil {
		ds, err := pg.dataset(context.Background(), orgID, id)
		if err != nil {
			return ds, err
		}
		// The relational copy can lose wage rows when a location id was not
		// written. The stored document still has them; use that so a register
		// is not printed empty.
		f.mu.RLock()
		mem, ok := f.st.Datasets[id]
		f.mu.RUnlock()
		if ok && mem.OrgID == orgID && len(ds.Months) == 0 && len(mem.Months) > 0 {
			return mem, nil
		}
		if ok && mem.OrgID == orgID && len(ds.Employees) == 0 && len(mem.Employees) > 0 {
			return mem, nil
		}
		return ds, nil
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if d, ok := f.st.Datasets[id]; ok && d.OrgID == orgID {
		return d, nil
	}
	return workforce.Dataset{}, ErrNotFound
}

func (f *FileStore) PutDataset(d workforce.Dataset) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if old, ok := st.Datasets[d.ID]; ok && old.OrgID != d.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Datasets, d.ID)
		st.Datasets[d.ID] = d
		return u, nil
	})
}

func (f *FileStore) ListBundles(orgID string) ([]Bundle, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Bundle{}
	for _, b := range f.st.Bundles {
		if b.OrgID == orgID {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (f *FileStore) ListBundlesByStatus(statuses ...string) ([]Bundle, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out []Bundle
	for _, b := range f.st.Bundles {
		if contains(statuses, b.Status) {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *FileStore) Bundle(orgID, id string) (Bundle, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if b, ok := f.st.Bundles[id]; ok && b.OrgID == orgID {
		return b, nil
	}
	return Bundle{}, ErrNotFound
}

func (f *FileStore) PutBundle(b Bundle) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if old, ok := st.Bundles[b.ID]; ok && old.OrgID != b.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Bundles, b.ID)
		st.Bundles[b.ID] = b
		return u, nil
	})
}

func (f *FileStore) ListOrders(orgID string) ([]Order, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Order{}
	for _, o := range f.st.Orders {
		if o.OrgID == orgID {
			x := o.Order
			x.RequestHash = o.RequestHash
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].InvoiceNumber > out[j].InvoiceNumber })
	return out, nil
}

func (f *FileStore) OrderByIdempotencyKey(orgID, key string) (Order, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, o := range f.st.Orders {
		if o.OrgID == orgID && key != "" && o.IdempotencyKey == key {
			x := o.Order
			x.RequestHash = o.RequestHash
			return x, nil
		}
	}
	return Order{}, ErrNotFound
}

func (f *FileStore) CreateOrder(o Order, e Entitlement, invoice func(seq int) string) (Order, error) {
	err := f.mutate(func(st *fileState) (func(), error) {
		if o.IdempotencyKey != "" {
			for _, x := range st.Orders {
				if x.OrgID == o.OrgID && x.IdempotencyKey == o.IdempotencyKey {
					return nil, ErrConflict
				}
			}
		}
		oldSeq := st.InvoiceSeq
		st.InvoiceSeq++
		o.InvoiceNumber = invoice(st.InvoiceSeq)
		u1, u2 := restoreKey(st.Orders, o.ID), restoreKey(st.Entitlements, e.ID)
		st.Orders[o.ID] = orderRecord{Order: o, RequestHash: o.RequestHash}
		st.Entitlements[e.ID] = e
		return func() { u1(); u2(); st.InvoiceSeq = oldSeq }, nil
	})
	return o, err
}

func (f *FileStore) ListEntitlements(orgID string) ([]Entitlement, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []Entitlement{}
	for _, e := range f.st.Entitlements {
		if e.OrgID == orgID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ValidFrom.Before(out[j].ValidFrom) })
	return out, nil
}

// ---------- artefacts ----------

// ArtifactStore keeps binary artefacts outside the JSON state.
//
// Every call names the org that owns the artefact. A returns/ name carries
// its org and must match; bundle and notice names are scoped by the caller's
// org (objects_artifacts.go keys them under tenant/<org>/), so an org can
// never read another org's object even with a guessed id.
type ArtifactStore interface {
	Put(orgID, name string, data []byte) (sha256hex string, err error)
	Get(orgID, name string) ([]byte, error)
	// Remove deletes one artefact; RemoveAll deletes every artefact whose
	// name starts with prefix (a bundle directory or an org's returns).
	// Missing artefacts are not an error.
	Remove(orgID, name string) error
	RemoveAll(orgID, prefix string) error
}

type fsArtifacts struct{ root string }

// The org segment of a returns/ name is a generated org id or the fixed Karma
// desk id (validOrgID); bundle ids are always generated.
var artifactNameRe = regexp.MustCompile(`^(bundles/[a-z]{1,4}_[0-9a-f]{24}(\.zip|/[0-9]{1,6}\.(pdf|xlsx))|notices/[a-z]{1,4}_[0-9a-f]{24}\.zip|scope-files/[A-Za-z0-9_-]{1,80}/[A-Za-z0-9_-]{1,80}\.(pdf|png|jpg|webp)|return-evidence/(?:[a-z]{1,4}_[0-9a-f]{24}|` + karmaDeskOrgID + `)/[a-z]{1,4}_[0-9a-f]{24}\.(pdf|png|jpg|xlsx)|returns/(?:[a-z]{1,4}_[0-9a-f]{24}|` + karmaDeskOrgID + `)/ret_[0-9a-f]{20}/(latest\.json|rgn_[0-9a-f]{24}/[A-Za-z0-9][A-Za-z0-9._-]{0,120}))$`)

func (a fsArtifacts) resolve(orgID, name string) (string, error) {
	if err := checkArtifactName(orgID, name); err != nil {
		return "", err
	}
	return filepath.Join(a.root, filepath.FromSlash(name)), nil
}

func (a fsArtifacts) Put(orgID, name string, data []byte) (string, error) {
	p, err := a.resolve(orgID, name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	if err := writeFileAtomic(p, data); err != nil {
		return "", err
	}
	return sha256Hex(data), nil
}

func (a fsArtifacts) Get(orgID, name string) ([]byte, error) {
	p, err := a.resolve(orgID, name)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return b, err
}

func (f *FileStore) ListReturnStatuses(orgID string) (map[string]ReturnStatus, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]ReturnStatus{}
	for _, r := range f.st.Returns {
		if r.OrgID == orgID {
			out[r.ID] = r
		}
	}
	return out, nil
}

func (f *FileStore) PutReturnStatus(rs ReturnStatus) error {
	key := rs.OrgID + "|" + rs.ID
	return f.mutate(func(st *fileState) (func(), error) {
		u := restoreKey(st.Returns, key)
		st.Returns[key] = rs
		return u, nil
	})
}

// revisionPollEvery is how often an idle replica picks up other replicas'
// commits for background work (requests refresh first anyway).
const revisionPollEvery = 2 * time.Second

func (f *FileStore) pollRevisions(done <-chan struct{}, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = f.Refresh(ctx)
			cancel()
		}
	}
}
