package platform

// Storage for the records-product-gaps features: client request links
// (portal_links.go) and compliance sign-offs (signoff.go). Both live in the
// review state of the platform document, so Postgres keeps them in the same
// jsonb body and no table changes are needed.

import "time"

// RequestLink is a scoped, expiring, revocable link that lets one client
// contact answer the open request items of one run and upload a file,
// without an account. Only the token's hash is stored.
type RequestLink struct {
	ID           string      `json:"id"`
	OrgID        string      `json:"org_id"`
	BundleID     string      `json:"bundle_id"`
	RequestIDs   []string    `json:"request_ids"`
	ItemKeys     []string    `json:"item_keys,omitempty"`
	ContactName  string      `json:"contact_name"`
	ContactEmail string      `json:"contact_email,omitempty"`
	TokenHash    string      `json:"token_hash"`
	CreatedBy    string      `json:"created_by"`
	CreatedAt    time.Time   `json:"created_at"`
	ExpiresAt    time.Time   `json:"expires_at"`
	RevokedAt    *time.Time  `json:"revoked_at,omitempty"`
	RevokedBy    string      `json:"revoked_by,omitempty"`
	LastUsedAt   *time.Time  `json:"last_used_at,omitempty"`
	Uploads      []LinkFile  `json:"uploads,omitempty"`
	Events       []LinkEvent `json:"events"`
}

// LinkFile is a file the contact uploaded; it is staged as a mapping
// session for staff to check and convert. Nothing is imported unseen.
type LinkFile struct {
	MappingSessionID string    `json:"mapping_session_id"`
	BatchID          string    `json:"batch_id"`
	Filename         string    `json:"filename"`
	SHA256           string    `json:"sha256"`
	Rows             int       `json:"rows"`
	At               time.Time `json:"at"`
}

// LinkEvent is one action on a link (created, opened, answered, uploaded,
// revoked, expired access).
type LinkEvent struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	By     string    `json:"by"`
	Detail string    `json:"detail,omitempty"`
}

// Signoff is a compliance reviewer's or auditor's sign-off on a run, or on
// one finding of it. It never changes the run.
type Signoff struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	BundleID  string    `json:"bundle_id"`
	Scope     string    `json:"scope"`              // run | finding
	ItemKey   string    `json:"item_key,omitempty"` // finding key for scope=finding
	Decision  string    `json:"decision"`           // signed_off | exceptions | not_signed_off
	Note      string    `json:"note,omitempty"`
	ZipSHA256 string    `json:"zip_sha256,omitempty"` // the pack the decision refers to
	By        string    `json:"by"`
	ByRole    string    `json:"by_role"`
	At        time.Time `json:"at"`
}

// MappingSnapshot is the state of a staged file's mapping before a change.
type MappingSnapshot struct {
	DataType   string        `json:"data_type,omitempty"`
	TemplateID string        `json:"template_id,omitempty"`
	Ignored    bool          `json:"ignored,omitempty"`
	SiteTags   []string      `json:"site_tags,omitempty"`
	Draft      *MappingDraft `json:"draft,omitempty"`
	ChangedBy  string        `json:"changed_by"`
	ChangedAt  time.Time     `json:"changed_at"`
	Summary    string        `json:"summary"`
}

type gapsRepository interface {
	PutRequestLink(l RequestLink) error
	RequestLink(orgID, id string) (RequestLink, error)
	RequestLinkByTokenHash(hash string) (RequestLink, error)
	ListRequestLinks(orgID string) ([]RequestLink, error)
	UpdateRequestLink(orgID, id string, fn func(*RequestLink) error) (RequestLink, error)
	PutSignoff(x Signoff) error
	ListSignoffs(orgID string) ([]Signoff, error)
}

var (
	mRequestLinks = func(r *reviewState) map[string]RequestLink { return r.RequestLinks }
	oRequestLink  = func(l RequestLink) string { return l.OrgID }
	mSignoffs     = func(r *reviewState) map[string]Signoff { return r.Signoffs }
	oSignoff      = func(x Signoff) string { return x.OrgID }
)

func (f *FileStore) UpdateChase(orgID, id string, fn func(*Chase) error) (Chase, error) {
	return rvUpdate(f, mChase, oChase, orgID, id, fn)
}
func (f *FileStore) PutRequestLink(l RequestLink) error {
	return rvPut(f, mRequestLinks, oRequestLink, l.ID, l)
}
func (f *FileStore) RequestLink(orgID, id string) (RequestLink, error) {
	return rvGet(f, mRequestLinks, oRequestLink, orgID, id)
}
func (f *FileStore) RequestLinkByTokenHash(hash string) (RequestLink, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, l := range f.st.Review.RequestLinks {
		if hash != "" && l.TokenHash == hash {
			return l, nil
		}
	}
	return RequestLink{}, ErrNotFound
}
func (f *FileStore) ListRequestLinks(orgID string) ([]RequestLink, error) {
	return rvList(f, mRequestLinks, oRequestLink, orgID, func(a, b RequestLink) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}
func (f *FileStore) UpdateRequestLink(orgID, id string, fn func(*RequestLink) error) (RequestLink, error) {
	return rvUpdate(f, mRequestLinks, oRequestLink, orgID, id, fn)
}
func (f *FileStore) PutSignoff(x Signoff) error { return rvPut(f, mSignoffs, oSignoff, x.ID, x) }
func (f *FileStore) ListSignoffs(orgID string) ([]Signoff, error) {
	return rvList(f, mSignoffs, oSignoff, orgID, func(a, b Signoff) bool { return a.At.After(b.At) }), nil
}
