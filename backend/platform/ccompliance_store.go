// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Contractor compliance for principal employers (workstream Y): storage
// and settings.
//
// An engagement is workstream A's Contract: the contractor tenant's work
// at one principal employer's site under one work order. Documents the
// contractor uploads for an engagement and month are kept in that tenant;
// the file bytes use workstream H's evidence store, so the same allowlist,
// active-content scan and sha256 integrity check apply.
//
// Storage is one JSON file (DATA_DIR/contractor_compliance.json) behind
// ccRepo, like the alerts layer, so a PostgreSQL store can replace it
// without touching the handlers. The checklist, due days, tolerance and
// RAG thresholds are entries of workstream K's settings registry
// (ccSettingDefs), never constants of the checks.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// CCAccess limits an invited external user (role contractor_user) to the
// engagements listed.
type CCAccess struct {
	OrgID       string    `json:"org_id"`
	UserID      string    `json:"user_id"`
	ContractIDs []string  `json:"contract_ids"`
	InvitedBy   string    `json:"invited_by"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CCDocument is one uploaded item for one engagement and month.
type CCDocument struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	ContractID  string     `json:"contract_id"`
	Period      string     `json:"period"`
	ItemKey     string     `json:"item_key"`
	Version     int        `json:"version"`
	FileName    string     `json:"file_name"`
	ContentType string     `json:"content_type"`
	Kind        string     `json:"kind"`
	Size        int64      `json:"size"`
	SHA256      string     `json:"sha256"`
	ScanResult  string     `json:"scan_result"`
	ValidFrom   string     `json:"valid_from,omitempty"`
	ValidTo     string     `json:"valid_to,omitempty"`
	Amount      string     `json:"amount,omitempty"` // exact INR
	PaidOn      string     `json:"paid_on,omitempty"`
	Reference   string     `json:"reference,omitempty"` // TRRN, challan or policy number
	Headcount   int        `json:"headcount,omitempty"` // licence limit (licence) or workers deployed (headcount)
	Notes       string     `json:"notes,omitempty"`
	UploadedBy  string     `json:"uploaded_by"`
	UploadedAt  time.Time  `json:"uploaded_at"`
	Review      string     `json:"review"` // pending | accepted | rejected
	ReviewNote  string     `json:"review_note,omitempty"`
	ReviewedBy  string     `json:"reviewed_by,omitempty"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
	Superseded  bool       `json:"superseded"`
	// Statutory is the parsed ECR or ESIC file behind a PF or ESI challan;
	// its totals are the document's amount (never a typed figure).
	Statutory *CCStatFile `json:"statutory,omitempty"`
	// StatutoryFileID is the original ECR or ESIC file in the evidence
	// store (sha256 = Statutory.SHA256), kept for the document review.
	StatutoryFileID string `json:"statutory_file_id,omitempty"`
	// StatementOnly marks a row loaded by bulk import with the stated
	// details but no file yet; the proof file is still owed.
	StatementOnly bool `json:"statement_only,omitempty"`
}

// ccDocBytesRef is the evidence-store reference for a document's bytes.
func ccDocBytesRef(d CCDocument) RecordEvidence {
	return RecordEvidence{ID: d.ID, OrgID: d.OrgID, SHA256: d.SHA256}
}

type ccState struct {
	Version   int                   `json:"version"`
	Access    map[string]CCAccess   `json:"access"` // org|user
	Documents map[string]CCDocument `json:"documents"`
	Links     map[string]CCLink     `json:"links"`      // contractor consents to principal-employer tenants
	LinkCodes map[string]ccLinkCode `json:"link_codes"` // sha256 of an unredeemed code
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
	b, err := readDoc(c.path)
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
	hInitMap(&c.st.Access)
	hInitMap(&c.st.Documents)
	hInitMap(&c.st.Links)
	hInitMap(&c.st.LinkCodes)
	return c, nil
}

func (c *ccFileStore) read(fn func(st *ccState)) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	fn(&c.st)
}

// mutate applies fn and persists; a failed fn or write restores the
// previous state so memory and disk never disagree.
func (c *ccFileStore) mutate(fn func(st *ccState) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	before, err := json.Marshal(&c.st)
	if err != nil {
		return err
	}
	restore := func() {
		var old ccState
		if json.Unmarshal(before, &old) == nil {
			c.st = old
		}
	}
	if err := fn(&c.st); err != nil {
		restore()
		return err
	}
	b, err := json.Marshal(&c.st)
	if err == nil {
		err = writeDoc(c.path, b)
	}
	if err != nil {
		restore()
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

func ccAccessKey(orgID, userID string) string { return orgID + "|" + userID }

// ccDocuments lists the org's current (not superseded) documents of one
// contract, or of every contract when contractID is empty.
func (s *Server) ccDocuments(orgID, contractID string) ([]CCDocument, error) {
	st, err := s.ccStore()
	if err != nil {
		return nil, err
	}
	var out []CCDocument
	st.read(func(x *ccState) {
		for _, d := range x.Documents {
			if d.OrgID == orgID && !d.Superseded && (contractID == "" || d.ContractID == contractID) {
				out = append(out, d)
			}
		}
	})
	return out, nil
}

// ---------- checklist and settings ----------

// CCChecklistItem is one item of the monthly checklist.
type CCChecklistItem struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
	Applies  string `json:"applies"`  // always | bocw | ismw
	Severity string `json:"severity"` // critical | major | minor (when missing or invalid)
	DueDay   int    `json:"due_day"`  // day of the month after the wage month; 0 = a standing document checked by validity
	Fields   string `json:"fields"`   // amount_paid | validity | headcount | none: what the uploader states
}

// ccChecklist is the practice default. Due days follow the usual statutory
// dates (EPF and ESI by the 15th of the next month; wages under the
// Payment of Wages Act s.5 by the 7th for fewer than 1,000 workers) and are
// settings because establishments and states differ.
var ccChecklist = []CCChecklistItem{
	{Key: "registers", Label: "Registers for the month (wages, attendance, deductions, overtime)", Enabled: true, Applies: "always", Severity: "major", DueDay: 10, Fields: "none"},
	{Key: "wage_proof", Label: "Wage payment proof (bank statement or transfer advice)", Enabled: true, Applies: "always", Severity: "critical", DueDay: 7, Fields: "amount_paid"},
	{Key: "pf_challan", Label: "PF challan with ECR and payment acknowledgement", Enabled: true, Applies: "always", Severity: "critical", DueDay: 15, Fields: "amount_paid"},
	{Key: "esi_challan", Label: "ESI challan with ESIC acknowledgement", Enabled: true, Applies: "always", Severity: "critical", DueDay: 15, Fields: "amount_paid"},
	{Key: "pt_proof", Label: "Professional tax payment proof", Enabled: true, Applies: "always", Severity: "major", DueDay: 20, Fields: "amount_paid"},
	{Key: "lwf_proof", Label: "Labour welfare fund payment proof (in the contribution months)", Enabled: false, Applies: "always", Severity: "minor", DueDay: 15, Fields: "amount_paid"},
	{Key: "clra_licence", Label: "CLRA licence (with validity and the worker limit)", Enabled: true, Applies: "always", Severity: "critical", Fields: "validity"},
	{Key: "bocw_registration", Label: "BOCW registration", Enabled: true, Applies: "bocw", Severity: "critical", Fields: "validity"},
	{Key: "ismw_licence", Label: "Inter-State migrant workmen licence", Enabled: true, Applies: "ismw", Severity: "critical", Fields: "validity"},
	{Key: "insurance_policy", Label: "Employees' compensation or insurance policy", Enabled: true, Applies: "always", Severity: "major", Fields: "validity"},
	{Key: "headcount", Label: "Headcount deployed in the month", Enabled: true, Applies: "always", Severity: "major", DueDay: 7, Fields: "headcount"},
}

func ccChecklistItem(key string) (CCChecklistItem, bool) {
	for _, it := range ccChecklist {
		if it.Key == key {
			return it, true
		}
	}
	return CCChecklistItem{}, false
}

// CCSettings is the policy in force for one org, resolved from K's registry.
type CCSettings struct {
	Checklist        []CCChecklistItem `json:"checklist"`
	WageDueDay       int               `json:"wage_due_day"`
	ChallanTolerance int64             `json:"challan_tolerance_paise"`
	ExpiryWarnDays   int               `json:"expiry_warn_days"`
	RedCritical      int               `json:"red_critical"`
	RedMajor         int               `json:"red_major"`
	AmberMajor       int               `json:"amber_major"`
	AmberMinor       int               `json:"amber_minor"`
	HoldOnRed        bool              `json:"hold_on_red"`
}

func ccDefaultSettings() CCSettings {
	return CCSettings{Checklist: append([]CCChecklistItem(nil), ccChecklist...), WageDueDay: 7, ChallanTolerance: 10000, ExpiryWarnDays: 30,
		RedCritical: 1, RedMajor: 3, AmberMajor: 1, AmberMinor: 1, HoldOnRed: true}
}

func ccItemKeys(monthlyOnly bool) []string {
	var out []string
	for _, it := range ccChecklist {
		if !monthlyOnly || it.DueDay > 0 {
			out = append(out, it.Key)
		}
	}
	return out
}

const ccSettingsArea = "Contractor compliance"

// ccSettingDefs are this layer's entries in K's registry. Tenant
// administrators of a contractor tenant (cc.configure) set their own
// organisation's values; the platform sets defaults for everyone.
func ccSettingDefs() []settingDef {
	def := ccDefaultSettings()
	enabled, due := map[string]int{}, map[string]int{}
	for _, it := range def.Checklist {
		enabled[it.Key] = 0
		if it.Enabled {
			enabled[it.Key] = 1
		}
		if it.DueDay > 0 {
			due[it.Key] = it.DueDay
		}
	}
	read := "platform/ccompliance.go ccCheckContract (dashboard, drill-down, report, chasers)"
	return []settingDef{
		{Key: "cc.checklist_enabled", Area: ccSettingsArea, Label: "Checklist items in use (1 = on, 0 = off)",
			Description: "Which documents a contractor must give the principal employer each month or keep valid. BOCW and ISMW items apply only to contracts that hold that registration.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int_map", Min: 0, Max: 1, MapKeys: ccItemKeys(false),
			Default: func() any { return copyIntMap(enabled) }, Cap: settingsEditCap, OrgCap: "cc.configure", Scopes: settingsAllScopes, ReadBy: read},
		{Key: "cc.due_days", Area: ccSettingsArea, Label: "Due day of each monthly item",
			Description: "Day of the month after the wage month by which each monthly item is due; after it a missing item counts against the contractor and is chased.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int_map", Unit: "day of month", Min: 1, Max: 28, MapKeys: ccItemKeys(true),
			Default: func() any { return copyIntMap(due) }, Cap: settingsEditCap, OrgCap: "cc.configure", Scopes: settingsAllScopes, ReadBy: read},
		{Key: "cc.wage_due_day", Area: ccSettingsArea, Label: "Wages paid by (day of next month)",
			Description: "Wage records paid after this day of the month after the wage month are late (Payment of Wages Act s.5: the 7th for fewer than 1,000 workers, the 10th otherwise).",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "day of month", Min: 1, Max: 28,
			Default: func() any { return def.WageDueDay }, Cap: settingsEditCap, OrgCap: "cc.configure", Scopes: settingsAllScopes, ReadBy: read},
		{Key: "cc.challan_tolerance_inr", Area: ccSettingsArea, Label: "PF/ESI challan tolerance",
			Description: "Largest difference in rupees accepted between a challan amount and the contributions computed from the wage records.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "INR", Min: 0, Max: 100000,
			Default: func() any { return int(def.ChallanTolerance / 100) }, Cap: settingsEditCap, OrgCap: "cc.configure", Scopes: settingsAllScopes, ReadBy: read},
		{Key: "cc.expiry_warn_days", Area: ccSettingsArea, Label: "Licence and policy expiry warning",
			Description: "A licence or policy ending within this many days turns the contract amber and is chased.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "days", Min: 0, Max: 180,
			Default: func() any { return def.ExpiryWarnDays }, Cap: settingsEditCap, OrgCap: "cc.configure", Scopes: settingsAllScopes, ReadBy: read},
		{Key: "cc.rag_thresholds", Area: ccSettingsArea, Label: "RAG thresholds (issue counts)",
			Description: "Red from red_critical critical or red_major major issues; amber from amber_major major or amber_minor minor issues; green otherwise.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int_map", Min: 1, Max: 50, MapKeys: []string{"red_critical", "red_major", "amber_major", "amber_minor"},
			Default: func() any {
				return map[string]int{"red_critical": def.RedCritical, "red_major": def.RedMajor, "amber_major": def.AmberMajor, "amber_minor": def.AmberMinor}
			}, Cap: settingsEditCap, OrgCap: "cc.configure", Scopes: settingsAllScopes, ReadBy: read},
		{Key: "cc.hold_on_red", Area: ccSettingsArea, Label: "Recommend holding payment when red",
			Description: "When on, a red contract's advisory payment recommendation is hold; when off, release with conditions. The recommendation is advisory only and never moves money.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "bool",
			Default: func() any { return def.HoldOnRed }, Cap: settingsEditCap, OrgCap: "cc.configure", Scopes: settingsAllScopes, ReadBy: read},
	}
}

func init() {
	settingDefs = append(settingDefs, ccSettingDefs()...)
	for i := range settingDefs { // the append may move the slice
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
}

// ccSettingsFor resolves the policy in force for orgID from K's registry.
func (s *Server) ccSettingsFor(orgID string) CCSettings {
	set := ccDefaultSettings()
	var enabled, due, rag map[string]int
	s.settingDecode(orgID, "cc.checklist_enabled", &enabled)
	s.settingDecode(orgID, "cc.due_days", &due)
	s.settingDecode(orgID, "cc.rag_thresholds", &rag)
	for i := range set.Checklist {
		it := &set.Checklist[i]
		if v, ok := enabled[it.Key]; ok {
			it.Enabled = v == 1
		}
		if v, ok := due[it.Key]; ok && it.DueDay > 0 {
			it.DueDay = v
		}
	}
	if v := s.settingInt(orgID, "cc.wage_due_day"); v > 0 {
		set.WageDueDay = v
	}
	set.ChallanTolerance = int64(s.settingInt(orgID, "cc.challan_tolerance_inr")) * 100
	set.ExpiryWarnDays = s.settingInt(orgID, "cc.expiry_warn_days")
	for k, p := range map[string]*int{"red_critical": &set.RedCritical, "red_major": &set.RedMajor, "amber_major": &set.AmberMajor, "amber_minor": &set.AmberMinor} {
		if v, ok := rag[k]; ok && v > 0 {
			*p = v
		}
	}
	s.settingDecode(orgID, "cc.hold_on_red", &set.HoldOnRed)
	return set
}
