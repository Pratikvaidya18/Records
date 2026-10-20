// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Contractor compliance for principal employers (workstream Y): storage.
//
// The principal employer (a company tenant) keeps the register of its
// contractors and engagements (contractor × site × work order). Documents
// uploaded by contractors are stored against the principal employer's org
// because the duty to ensure compliance (CLRA ss.20-21) is the principal
// employer's; the file bytes use workstream H's evidence store, so the same
// allowlist, active-content scan and sha256 integrity check apply.
//
// Storage is one JSON file (DATA_DIR/contractor_compliance.json) behind
// ccRepo, like the alerts layer, so a PostgreSQL store can replace it
// without touching the handlers.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// CCContractor is one contractor engaged by a principal employer.
type CCContractor struct {
	ID           string `json:"id"`
	OrgID        string `json:"org_id"` // the principal employer's org
	Code         string `json:"code"`   // the principal employer's vendor code; natural key in bulk files
	Name         string `json:"name"`
	Address      string `json:"address,omitempty"`
	ContactName  string `json:"contact_name,omitempty"`
	ContactEmail string `json:"contact_email,omitempty"`
	// LinkedOrgID is the contractor's own Records tenant, set only when the
	// contractor's administrator redeems a link code the principal employer
	// issued: one side cannot attach the other's tenant alone.
	LinkedOrgID     string     `json:"linked_org_id,omitempty"`
	LinkedOrgName   string     `json:"linked_org_name,omitempty"`
	LinkCodeHash    string     `json:"-"`
	LinkCodeHint    string     `json:"link_code_hint,omitempty"`
	LinkCodeExpires *time.Time `json:"link_code_expires,omitempty"`
	Status          string     `json:"status"` // active | inactive
	Version         int        `json:"version"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// CCEngagement is one contractor's work at one of the principal employer's
// sites under one work order.
type CCEngagement struct {
	ID               string `json:"id"`
	OrgID            string `json:"org_id"`
	ContractorID     string `json:"contractor_id"`
	LocationID       string `json:"location_id"`
	WorkOrder        string `json:"work_order"`
	NatureOfWork     string `json:"nature_of_work,omitempty"`
	StartDate        string `json:"start_date"`
	EndDate          string `json:"end_date"`
	LicenceNo        string `json:"licence_no,omitempty"`
	LicenceValidFrom string `json:"licence_valid_from,omitempty"`
	LicenceValidTo   string `json:"licence_valid_to,omitempty"`
	LicenceHeadcount int    `json:"licence_headcount,omitempty"` // maximum workers the CLRA licence allows
	BOCW             bool   `json:"bocw"`
	ISMW             bool   `json:"ismw"`
	OwnerUserID      string `json:"owner_user_id,omitempty"` // the principal employer's contract owner
	// LinkedContractID is the contractor's own Contract (workstream A) in
	// its linked tenant; wage data for the checks then comes from there.
	LinkedContractID string    `json:"linked_contract_id,omitempty"`
	Status           string    `json:"status"` // active | inactive
	Version          int       `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// CCAccess limits an invited external user (role contractor_user in the
// principal employer's own org) to the engagements listed.
type CCAccess struct {
	OrgID         string    `json:"org_id"`
	UserID        string    `json:"user_id"`
	EngagementIDs []string  `json:"engagement_ids"`
	InvitedBy     string    `json:"invited_by"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CCDocument is one uploaded item for one engagement and month.
type CCDocument struct {
	ID           string     `json:"id"`
	OrgID        string     `json:"org_id"`
	EngagementID string     `json:"engagement_id"`
	Period       string     `json:"period"`
	ItemKey      string     `json:"item_key"`
	Version      int        `json:"version"`
	FileName     string     `json:"file_name"`
	ContentType  string     `json:"content_type"`
	Kind         string     `json:"kind"`
	Size         int64      `json:"size"`
	SHA256       string     `json:"sha256"`
	ScanResult   string     `json:"scan_result"`
	ValidFrom    string     `json:"valid_from,omitempty"`
	ValidTo      string     `json:"valid_to,omitempty"`
	Amount       string     `json:"amount,omitempty"` // exact INR
	PaidOn       string     `json:"paid_on,omitempty"`
	Reference    string     `json:"reference,omitempty"` // TRRN, challan or policy number
	Headcount    int        `json:"headcount,omitempty"`
	Notes        string     `json:"notes,omitempty"`
	UploadedBy   string     `json:"uploaded_by"`
	UploaderOrg  string     `json:"uploader_org"`
	UploadedAt   time.Time  `json:"uploaded_at"`
	Review       string     `json:"review"` // pending | accepted | rejected
	ReviewNote   string     `json:"review_note,omitempty"`
	ReviewedBy   string     `json:"reviewed_by,omitempty"`
	ReviewedAt   *time.Time `json:"reviewed_at,omitempty"`
	Superseded   bool       `json:"superseded"`
}

// CCChecklistItem is one configured item of the monthly checklist.
type CCChecklistItem struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
	Applies  string `json:"applies"`  // always | bocw | ismw
	Severity string `json:"severity"` // critical | major | minor (when missing or invalid)
	DueDay   int    `json:"due_day"`  // day of the month after the wage month; 0 = a standing document checked by validity
	Fields   string `json:"fields"`   // amount_paid | validity | headcount | none: what the uploader must state
}

// CCSettings is the principal employer's policy: checklist, due days,
// tolerances and RAG thresholds. Versioned; every save is a new version.
type CCSettings struct {
	OrgID              string            `json:"org_id"`
	Version            int               `json:"version"`
	Checklist          []CCChecklistItem `json:"checklist"`
	WageDueDay         int               `json:"wage_due_day"`          // wages paid by this day of the next month
	ChallanTolerance   string            `json:"challan_tolerance_inr"` // absolute difference accepted, INR
	ExpiryWarnDays     int               `json:"expiry_warn_days"`      // licence or policy expiring within this many days is amber
	RedCritical        int               `json:"red_critical"`          // red from this many critical issues
	RedMajor           int               `json:"red_major"`             // red from this many major issues
	AmberMajor         int               `json:"amber_major"`           // amber from this many major issues
	AmberMinor         int               `json:"amber_minor"`           // amber from this many minor issues
	HoldOnRed          bool              `json:"hold_on_red"`           // recommend hold when red (else release with conditions)
	UpdatedBy          string            `json:"updated_by,omitempty"`
	UpdatedAt          time.Time         `json:"updated_at"`
	Note               string            `json:"note,omitempty"`
	ReminderDaysBefore int               `json:"reminder_days_before"` // first chaser before an item's due date
}

type ccState struct {
	Version     int                       `json:"version"`
	Contractors map[string]CCContractor   `json:"contractors"`
	Engagements map[string]CCEngagement   `json:"engagements"`
	Access      map[string]CCAccess       `json:"access"` // org|user
	Documents   map[string]CCDocument     `json:"documents"`
	Settings    map[string][]CCSettings   `json:"settings"` // org → versions, oldest first
	LinkCodes   map[string]ccLinkCodeSlot `json:"link_codes"`
}

// ccLinkCodeSlot maps a code hash to the contractor it links.
type ccLinkCodeSlot struct {
	OrgID        string    `json:"org_id"`
	ContractorID string    `json:"contractor_id"`
	Expires      time.Time `json:"expires"`
}

// ccRepo is the storage port of the contractor-compliance layer.
type ccRepo interface {
	read(fn func(st *ccState))
	mutate(fn func(st *ccState) error) error
}

type ccFileStore struct {
	mu   sync.RWMutex
	path string
	st   ccState
}

func openCCStore(dir string) (*ccFileStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("contractor compliance store dir: %w", err)
	}
	c := &ccFileStore{path: filepath.Join(dir, "contractor_compliance.json")}
	b, err := os.ReadFile(c.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &c.st); err != nil {
			return nil, fmt.Errorf("platform: corrupt %s: %w", c.path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		c.st.Version = 1
	default:
		return nil, fmt.Errorf("read contractor compliance store: %w", err)
	}
	hInitMap(&c.st.Contractors)
	hInitMap(&c.st.Engagements)
	hInitMap(&c.st.Access)
	hInitMap(&c.st.Documents)
	hInitMap(&c.st.Settings)
	hInitMap(&c.st.LinkCodes)
	return c, nil
}

func (c *ccFileStore) read(fn func(st *ccState)) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	fn(&c.st)
}

// mutate applies fn and persists; a failed write restores the previous
// state so memory and disk never disagree.
func (c *ccFileStore) mutate(fn func(st *ccState) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	before, err := json.Marshal(&c.st)
	if err != nil {
		return err
	}
	if err := fn(&c.st); err != nil {
		var old ccState
		if json.Unmarshal(before, &old) == nil {
			c.st = old
		}
		return err
	}
	b, err := json.Marshal(&c.st)
	if err == nil {
		err = writeFileAtomic(c.path, b)
	}
	if err != nil {
		var old ccState
		if json.Unmarshal(before, &old) == nil {
			c.st = old
		}
		return fmt.Errorf("persist contractor compliance store: %w", err)
	}
	return nil
}

// ccHolder is the Server's lazily opened store.
type ccHolder struct {
	once  sync.Once
	store ccRepo
	err   error
}

func (s *Server) ccStore() (ccRepo, error) {
	h := &s.cc
	h.once.Do(func() {
		st, err := openCCStore(s.cfg.DataDir)
		h.store, h.err = st, err
	})
	return h.store, h.err
}

// ---------- settings ----------

// ccDefaultChecklist is the practice default. Due days follow the usual
// statutory dates (EPF and ESI by the 15th of the next month; wages under
// the Payment of Wages Act s.5 by the 7th for fewer than 1,000 workers) and
// are settings because establishments and states differ.
func ccDefaultChecklist() []CCChecklistItem {
	return []CCChecklistItem{
		{Key: "registers", Label: "Registers for the month (wages, attendance, deductions, overtime)", Enabled: true, Applies: "always", Severity: "major", DueDay: 10, Fields: "none"},
		{Key: "wage_proof", Label: "Wage payment proof (bank statement or transfer advice)", Enabled: true, Applies: "always", Severity: "critical", DueDay: 7, Fields: "amount_paid"},
		{Key: "pf_challan", Label: "PF challan with ECR and payment acknowledgement", Enabled: true, Applies: "always", Severity: "critical", DueDay: 15, Fields: "amount_paid"},
		{Key: "esi_challan", Label: "ESI challan with ESIC acknowledgement", Enabled: true, Applies: "always", Severity: "critical", DueDay: 15, Fields: "amount_paid"},
		{Key: "pt_proof", Label: "Professional tax payment proof", Enabled: true, Applies: "always", Severity: "major", DueDay: 20, Fields: "amount_paid"},
		{Key: "lwf_proof", Label: "Labour welfare fund payment proof (in the contribution months)", Enabled: false, Applies: "always", Severity: "minor", DueDay: 15, Fields: "amount_paid"},
		{Key: "clra_licence", Label: "CLRA licence (with validity and the worker limit)", Enabled: true, Applies: "always", Severity: "critical", DueDay: 0, Fields: "validity"},
		{Key: "bocw_registration", Label: "BOCW registration", Enabled: true, Applies: "bocw", Severity: "critical", DueDay: 0, Fields: "validity"},
		{Key: "ismw_licence", Label: "Inter-State migrant workmen licence", Enabled: true, Applies: "ismw", Severity: "critical", DueDay: 0, Fields: "validity"},
		{Key: "insurance_policy", Label: "Employees' compensation or insurance policy", Enabled: true, Applies: "always", Severity: "major", DueDay: 0, Fields: "validity"},
		{Key: "headcount", Label: "Headcount deployed in the month", Enabled: true, Applies: "always", Severity: "major", DueDay: 7, Fields: "headcount"},
	}
}

func ccDefaultSettings(orgID string) CCSettings {
	return CCSettings{OrgID: orgID, Version: 0, Checklist: ccDefaultChecklist(), WageDueDay: 7, ChallanTolerance: "100.00", ExpiryWarnDays: 30,
		RedCritical: 1, RedMajor: 3, AmberMajor: 1, AmberMinor: 1, HoldOnRed: true, ReminderDaysBefore: 3}
}

// ccSettingsFor returns the org's current settings (defaults until saved).
func (s *Server) ccSettingsFor(orgID string) CCSettings {
	st, err := s.ccStore()
	if err != nil {
		return ccDefaultSettings(orgID)
	}
	out := ccDefaultSettings(orgID)
	st.read(func(x *ccState) {
		if vs := x.Settings[orgID]; len(vs) > 0 {
			out = vs[len(vs)-1]
		}
	})
	return out
}
