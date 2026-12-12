// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Administration state (phase 2, workstream E): support access grants,
// retention settings and legal holds, org data delete requests, versioned
// CMS copy and pricing configurations, and the operations intake switch.
//
// The state is small and lives in platform.json under "admin" (one field of
// fileState). The audit log does NOT: it is append-only JSONL per org per
// month under DATA_DIR/audit (admin_audit.go), so a busy log never causes a
// whole-file rewrite of the shared store.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// SupportGrant is a client org's time-bound permission for a support org
// (the platform support team or a Karma managed-service org) to open the
// client workspace. Scope read is read-only; prepare adds preparation work.
type SupportGrant struct {
	ID             string     `json:"id"`
	OrgID          string     `json:"org_id"` // the client org that grants
	GranteeOrgID   string     `json:"grantee_org_id"`
	GranteeOrgName string     `json:"grantee_org_name"`
	GranteeKind    string     `json:"grantee_kind"`
	Scope          string     `json:"scope"` // read | prepare
	Reason         string     `json:"reason"`
	CreatedBy      string     `json:"created_by"`
	CreatedByEmail string     `json:"created_by_email"`
	CreatedAt      time.Time  `json:"created_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
	RevokedBy      string     `json:"revoked_by,omitempty"`
}

// Status is active, expired or revoked at now.
func (g SupportGrant) Status(now time.Time) string {
	switch {
	case g.RevokedAt != nil:
		return "revoked"
	case !g.ExpiresAt.After(now):
		return "expired"
	}
	return "active"
}

// RetentionSettings are one org's retention periods (0 = keep) and legal hold.
type RetentionSettings struct {
	OrgID          string     `json:"org_id"`
	BundlesMonths  int        `json:"bundles_months"`
	DatasetsMonths int        `json:"datasets_months"`
	LegalHold      bool       `json:"legal_hold"`
	HoldReason     string     `json:"hold_reason,omitempty"`
	HoldBy         string     `json:"hold_by,omitempty"`
	HoldAt         *time.Time `json:"hold_at,omitempty"`
	UpdatedBy      string     `json:"updated_by,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// DeleteRequest is an org data deletion with a mandatory hold period.
type DeleteRequest struct {
	ID            string         `json:"id"`
	OrgID         string         `json:"org_id"`
	Status        string         `json:"status"` // pending | cancelled | completed | blocked
	RequestedBy   string         `json:"requested_by"`
	RequestedByEm string         `json:"requested_by_email"`
	RequestedAt   time.Time      `json:"requested_at"`
	ExecuteAfter  time.Time      `json:"execute_after"`
	CancelledBy   string         `json:"cancelled_by,omitempty"`
	CancelledAt   *time.Time     `json:"cancelled_at,omitempty"`
	CompletedAt   *time.Time     `json:"completed_at,omitempty"`
	Note          string         `json:"note,omitempty"`
	Deleted       map[string]int `json:"deleted,omitempty"`
}

// ConfigVersion is one version of a versioned configuration (CMS copy or
// pricing). At most one draft exists per kind; publishing supersedes the
// previous published version.
type ConfigVersion struct {
	Kind         string          `json:"kind"` // content | pricing
	Version      int             `json:"version"`
	Status       string          `json:"status"` // draft | published | superseded | discarded
	Revision     int             `json:"revision"`
	Data         json.RawMessage `json:"data"`
	Note         string          `json:"note,omitempty"`
	BasedOn      int             `json:"based_on,omitempty"`
	RollbackOf   int             `json:"rollback_of,omitempty"`
	CreatedBy    string          `json:"created_by"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedBy    string          `json:"updated_by,omitempty"`
	UpdatedAt    time.Time       `json:"updated_at"`
	PublishedBy  string          `json:"published_by,omitempty"`
	PublishedAt  *time.Time      `json:"published_at,omitempty"`
	SupersededAt *time.Time      `json:"superseded_at,omitempty"`
}

// OpsState is the operations intake switch.
type OpsState struct {
	IntakePaused bool       `json:"intake_paused"`
	Reason       string     `json:"reason,omitempty"`
	ChangedBy    string     `json:"changed_by,omitempty"`
	ChangedAt    *time.Time `json:"changed_at,omitempty"`
}

// SweepRun records one retention sweep (scheduled or manual).
type SweepRun struct {
	ID        string         `json:"id"`
	At        time.Time      `json:"at"`
	Trigger   string         `json:"trigger"` // schedule | manual
	By        string         `json:"by,omitempty"`
	Deleted   map[string]int `json:"deleted"`
	Held      []string       `json:"held_orgs"`
	Completed []string       `json:"delete_requests_completed"`
}

type adminState struct {
	Grants         map[string]SupportGrant      `json:"grants"`
	Retention      map[string]RetentionSettings `json:"retention"`
	DeleteRequests map[string]DeleteRequest     `json:"delete_requests"`
	Configs        map[string][]ConfigVersion   `json:"configs"`
	Ops            OpsState                     `json:"ops"`
	Sweeps         []SweepRun                   `json:"sweeps"`
	// credits, invoices and billing settings (admin_credits.go)
	Credits creditState `json:"credits"`
	// in-app notifications per org (admin_notify.go)
	Notifications map[string][]Notification `json:"notifications"`
	// online payment intents and processed webhook events (admin_payments.go)
	Payments paymentState `json:"payments"`
	// Karma collection account and cheque/RTGS advices (admin_remittance.go)
	Collection  *collectionAccount             `json:"collection_account,omitempty"`
	Remittances map[string]remittance          `json:"remittances,omitempty"`
	MailOutbox  []mailOutboxItem               `json:"mail_outbox,omitempty"`
	Excel       map[string]excelRelease        `json:"excel_releases,omitempty"`
	Payroll     map[string][]payrollConnection `json:"payroll_connections,omitempty"`
	// per-client register branding: K watermark on/off (admin_branding.go)
	Branding map[string]OrgBranding `json:"branding,omitempty"`
	// session-cookie flags set by a system administrator (admin_security_settings.go)
	Security SecuritySettings `json:"security,omitempty"`
	// per-organisation DPDP policy (dpdp.go)
	DPDP map[string]DPDPPolicy `json:"dpdp,omitempty"`
	// per-organisation MySpace packs and custom knowledge (myspace_config.go)
	MySpace map[string]MySpaceConfig `json:"myspace_configs,omitempty"`
	// FreshDesk is set after the invented companies have been removed once.
	FreshDesk bool `json:"fresh_desk,omitempty"`
}

func newAdminState() *adminState {
	a := &adminState{}
	a.fill()
	return a
}

func (a *adminState) fill() {
	if a.Grants == nil {
		a.Grants = map[string]SupportGrant{}
	}
	if a.Retention == nil {
		a.Retention = map[string]RetentionSettings{}
	}
	if a.DeleteRequests == nil {
		a.DeleteRequests = map[string]DeleteRequest{}
	}
	if a.Configs == nil {
		a.Configs = map[string][]ConfigVersion{}
	}
	if a.Notifications == nil {
		a.Notifications = map[string][]Notification{}
	}
	a.Credits.fill()
	a.Payments.fill()
	if a.Remittances == nil {
		a.Remittances = map[string]remittance{}
	}
	if a.Excel == nil {
		a.Excel = map[string]excelRelease{}
	}
	if a.Payroll == nil {
		a.Payroll = map[string][]payrollConnection{}
	}
}

// adminRepository is the administration part of Repository (embedded there).
type adminRepository interface {
	// ListOrgs lists every org (platform screens only).
	ListOrgs() ([]workforce.Org, error)
	// AdminRead runs fn on a deep copy of the administration state.
	AdminRead(fn func(st *adminState)) error
	// AdminMutate applies fn atomically to the administration state; when
	// fn fails or persisting fails nothing changes.
	AdminMutate(fn func(st *adminState) error) error
	// BundleByID finds a bundle in any org (operations screens only).
	BundleByID(id string) (Bundle, error)
	DeleteBundle(orgID, id string) error
	DeleteDataset(orgID, id string) error
}

func (f *FileStore) ListOrgs() ([]workforce.Org, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]workforce.Org, 0, len(f.st.Orgs))
	for _, o := range f.st.Orgs {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		if !strings.EqualFold(out[i].Name, out[j].Name) {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func cloneAdmin(a *adminState) (*adminState, error) {
	b, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	var c adminState
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	c.fill()
	return &c, nil
}

func (f *FileStore) AdminRead(fn func(st *adminState)) error {
	f.mu.RLock()
	c, err := cloneAdmin(f.st.Admin)
	f.mu.RUnlock()
	if err != nil {
		return fmt.Errorf("admin state: copy for reading: %w", err)
	}
	fn(c)
	return nil
}

func (f *FileStore) AdminMutate(fn func(st *adminState) error) error {
	return f.mutate(func(st *fileState) (func(), error) {
		before := st.Admin
		work, err := cloneAdmin(before)
		if err != nil {
			return nil, err
		}
		if err := fn(work); err != nil {
			return nil, err
		}
		st.Admin = work
		return func() { st.Admin = before }, nil
	})
}

func (f *FileStore) BundleByID(id string) (Bundle, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if b, ok := f.st.Bundles[id]; ok {
		return b, nil
	}
	return Bundle{}, ErrNotFound
}

func (f *FileStore) DeleteBundle(orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		b, ok := st.Bundles[id]
		if !ok || b.OrgID != orgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Bundles, id)
		delete(st.Bundles, id)
		return u, nil
	})
}

func (f *FileStore) DeleteDataset(orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		d, ok := st.Datasets[id]
		if !ok || d.OrgID != orgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Datasets, id)
		delete(st.Datasets, id)
		return u, nil
	})
}

// ItemBlocker is one named blocker of a refused bundle item, copied from
// render.BlockedError so the reason survives (code, field, message).
type ItemBlocker struct {
	Code    string `json:"code"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
	Row     int    `json:"row,omitempty"`
}
