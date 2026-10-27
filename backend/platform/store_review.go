// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// Persistence for workstream B (phase 2): approvals, review settings,
// component classification decisions, missing-information requests,
// delivery links and receipts, service requests, mapping templates,
// synonyms and staged mapping uploads. Everything lives in fileState.Review
// (platform.json, key "review"); every read is org-scoped and an id from
// another org is ErrNotFound.

import (
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// ---------- model ----------

// ApprovalEvent is one entry in an approval's history.
type ApprovalEvent struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Action string    `json:"action"` // requested | approved | rejected | changes_requested | withdrawn
	Note   string    `json:"note,omitempty"`
}

// Approval binds a decision to the exact sha256 of one artefact version
// (docs/project/CONTRACTS_PHASE2.md). Maker ≠ checker is enforced by the
// API. A later version of the subject makes the approval stale.
type Approval struct {
	ID          string          `json:"id"`
	OrgID       string          `json:"org_id"`
	SubjectType string          `json:"subject_type"` // bundle | return_generation | notice_pack | layout_release | rule_release
	SubjectID   string          `json:"subject_id"`
	VersionHash string          `json:"version_hash"`
	Title       string          `json:"title,omitempty"`
	LocationIDs []string        `json:"location_ids,omitempty"`
	Status      string          `json:"status"` // pending | approved | rejected | changes_requested | withdrawn
	RequestedBy string          `json:"requested_by"`
	RequestedAt time.Time       `json:"requested_at"`
	RequestNote string          `json:"request_note,omitempty"`
	ReviewerID  string          `json:"reviewer_id,omitempty"`
	DueDate     string          `json:"due_date,omitempty"`
	DecidedBy   string          `json:"decided_by,omitempty"`
	DecidedAt   *time.Time      `json:"decided_at,omitempty"`
	Note        string          `json:"note,omitempty"`
	History     []ApprovalEvent `json:"history"`
	// Covers are the versions of the inputs the artefact was built from at
	// request time (approvals_covers.go, R12.04).
	Covers map[string]string `json:"covers,omitempty"`
	// SignedCopies link the signed delivery packs made after approval to this
	// approved version (D-025). Signing never changes the approved hash or the
	// decision; each entry names the pack's own hash (delivery_signed.go).
	SignedCopies []ApprovalSignedCopy `json:"signed_copies,omitempty"`
}

// ApprovalSignedCopy is one signed delivery pack built from an approved bundle version.
type ApprovalSignedCopy struct {
	SHA256   string    `json:"sha256"`
	Channel  string    `json:"channel"` // link (delivery link) | pack_link (the e-mailed "your pack is ready" link)
	LinkID   string    `json:"link_id,omitempty"`
	At       time.Time `json:"at"`
	By       string    `json:"by"`
	Digital  int       `json:"digital"`
	Hand     int       `json:"hand"`
	Unsigned int       `json:"unsigned"`
}

// ReviewSettings are an org's review and delivery settings.
type ReviewSettings struct {
	OrgID                         string `json:"org_id"`
	RequireApprovalBeforeDownload bool   `json:"require_approval_before_download"`
	// AttendanceCodes are the organisation's own attendance code entries
	// over the defaults (mapping_lookalike.go, PG-L13).
	AttendanceCodes map[string]string `json:"attendance_codes,omitempty"`
	UpdatedBy       string            `json:"updated_by,omitempty"`
	UpdatedAt       *time.Time        `json:"updated_at,omitempty"`
}

// ComponentClass is an org's s.2(y) decision for one earning key.
type ComponentClass struct {
	OrgID string `json:"org_id"`
	// EntityID scopes a consultant's decision to one client (R06.08):
	// "" is organisation-wide; a client decision wins over it there.
	EntityID  string    `json:"entity_id,omitempty"`
	Key       string    `json:"key"`
	Class     string    `json:"class"`
	Clause    string    `json:"clause,omitempty"`
	Note      string    `json:"note"`
	DecidedBy string    `json:"decided_by"`
	DecidedAt time.Time `json:"decided_at"`
	// Master holds the owner's Component_Mapping_Master fields (facts.go).
	Master   ComponentMaster `json:"master"`
	Previous *struct {
		Class  string `json:"class"`
		Clause string `json:"clause,omitempty"`
	} `json:"previous,omitempty"`
}

// InfoRequestItem is one value asked for: an employee master field
// (emp.<field>) or a month field (month.<field>) for one employee.
type InfoRequestItem struct {
	Field        string   `json:"field"` // binding, e.g. emp.father_or_spouse
	Label        string   `json:"label"`
	Kind         string   `json:"kind"` // text | date | money | qty | enum
	Enum         []string `json:"enum,omitempty"`
	EmployeeCode string   `json:"employee_code"`
	EmployeeName string   `json:"employee_name"`
	LocationID   string   `json:"location_id"`
	Period       string   `json:"period,omitempty"` // month fields only
	Value        string   `json:"value,omitempty"`
}

// InfoRequest is a missing-information request addressed to one member.
type InfoRequest struct {
	ID          string            `json:"id"`
	OrgID       string            `json:"org_id"`
	BundleID    string            `json:"bundle_id"`
	DatasetID   string            `json:"dataset_id"`
	Title       string            `json:"title"`
	Message     string            `json:"message,omitempty"`
	AssigneeID  string            `json:"assignee_id"`
	DueDate     string            `json:"due_date,omitempty"`
	Fields      []string          `json:"fields"`
	Items       []InfoRequestItem `json:"items"`
	LocationIDs []string          `json:"location_ids"`
	// Status (R11.06): prepared → sent (authorised) → answered → validated
	// → resolved, or rejected. Records stored before R11.06 read "open"
	// (= sent) and "accepted" (= validated); see reqStatus.
	Status string `json:"status"`
	// Kind is "facts" (bundle facts; "" before R11.06) or "classification"
	// (s.2(y) decisions for components nobody has classified, R08.06).
	Kind     string `json:"kind,omitempty"`
	EntityID string `json:"entity_id,omitempty"` // client scope of a classification request
	Period   string `json:"period,omitempty"`
	// Authorisation and resolution.
	AuthorisedBy     string          `json:"authorised_by,omitempty"`
	AuthorisedAt     *time.Time      `json:"authorised_at,omitempty"`
	ResolvedBy       string          `json:"resolved_by,omitempty"`
	ResolvedAt       *time.Time      `json:"resolved_at,omitempty"`
	ResolvedBundleID string          `json:"resolved_bundle_id,omitempty"`
	CreatedBy        string          `json:"created_by"`
	CreatedAt        time.Time       `json:"created_at"`
	AnsweredBy       string          `json:"answered_by,omitempty"`
	AnsweredAt       *time.Time      `json:"answered_at,omitempty"`
	DecidedBy        string          `json:"decided_by,omitempty"`
	DecidedAt        *time.Time      `json:"decided_at,omitempty"`
	DecisionNote     string          `json:"decision_note,omitempty"`
	ResultDatasetID  string          `json:"result_dataset_id,omitempty"`
	History          []ApprovalEvent `json:"history"`
}

// DeliveryRecipient is who a link is for.
type DeliveryRecipient struct {
	Kind   string `json:"kind"` // member | external
	UserID string `json:"user_id,omitempty"`
	Name   string `json:"name"`
	Email  string `json:"email,omitempty"` // a label only: nothing is sent
}

// DeliveryLink is a time-limited share of one approved artefact version.
// Only the sha256 of the token is stored.
type DeliveryLink struct {
	ID          string            `json:"id"`
	OrgID       string            `json:"org_id"`
	SubjectType string            `json:"subject_type"`
	SubjectID   string            `json:"subject_id"`
	VersionHash string            `json:"version_hash"`
	ApprovalID  string            `json:"approval_id,omitempty"`
	Title       string            `json:"title"`
	LocationIDs []string          `json:"location_ids,omitempty"`
	TokenHash   string            `json:"token_hash"`
	Recipient   DeliveryRecipient `json:"recipient"`
	Note        string            `json:"note,omitempty"`
	CreatedBy   string            `json:"created_by"`
	CreatedAt   time.Time         `json:"created_at"`
	ExpiresAt   time.Time         `json:"expires_at"`
	RevokedAt   *time.Time        `json:"revoked_at,omitempty"`
	RevokedBy   string            `json:"revoked_by,omitempty"`
	Downloads   int               `json:"downloads"`
	LastAccess  *time.Time        `json:"last_access_at,omitempty"`
	// ArtefactSHA256 is set when the link delivers a signed pack built at
	// creation (bundles with signed registers, D-025): the exact file served.
	// Empty means the approved artefact itself is delivered.
	ArtefactSHA256 string `json:"artefact_sha256,omitempty"`
}

// DeliveryReceipt records one download of a delivered or reviewed artefact.
type DeliveryReceipt struct {
	ID             string    `json:"id"`
	OrgID          string    `json:"org_id"`
	LinkID         string    `json:"link_id,omitempty"`
	SubjectType    string    `json:"subject_type"`
	SubjectID      string    `json:"subject_id"`
	ArtefactSHA256 string    `json:"artefact_sha256"`
	Who            string    `json:"who"` // user id, or "external:<recipient name>"
	WhoLabel       string    `json:"who_label"`
	Channel        string    `json:"channel"`  // link | member
	Approved       bool      `json:"approved"` // the version was approved when downloaded
	IPHash         string    `json:"ip_hash"`
	At             time.Time `json:"at"`
}

// MappingVersion is one saved version of a mapping template.
type MappingVersion struct {
	Version  int               `json:"version"`
	Mappings map[string]string `json:"mappings"` // normalised source header → target ("" = left unused)
	Headers  []string          `json:"headers"`  // the source headers as saved
	Defaults map[string]string `json:"defaults,omitempty"`
	SavedBy  string            `json:"saved_by"`
	SavedAt  time.Time         `json:"saved_at"`
	Note     string            `json:"note,omitempty"`
	// Transforms per target, effective month and source of the mapping
	// (CL-RUN-07), and its approval ("Approve mapping vN").
	Transforms    map[string]MapTransform `json:"transforms,omitempty"`
	EffectiveFrom string                  `json:"effective_from,omitempty"` // YYYY-MM
	SourceFile    string                  `json:"source_file,omitempty"`
	SourceSheet   string                  `json:"source_sheet,omitempty"`
	HeaderRow     int                     `json:"header_row,omitempty"` // 1-based header row of the source sheet (PG-L01)
	Columns       []string                `json:"columns,omitempty"`    // every source header, normalised, in order (drift, PG-L06)
	ApprovedBy    string                  `json:"approved_by,omitempty"`
	ApprovedAt    *time.Time              `json:"approved_at,omitempty"`
}

// MappingTemplate is a named, versioned client mapping (org-private).
type MappingTemplate struct {
	ID    string `json:"id"`
	OrgID string `json:"org_id"`
	// EntityID scopes a consultant's template to one client (R06.08), by
	// the same rule as Synonym.EntityID; "" is organisation-wide.
	EntityID   string           `json:"entity_id,omitempty"`
	Name       string           `json:"name"`
	Versions   []MappingVersion `json:"versions"`
	Current    int              `json:"current"`
	CreatedBy  string           `json:"created_by"`
	CreatedAt  time.Time        `json:"created_at"`
	LastUsedAt *time.Time       `json:"last_used_at,omitempty"`
}

// Synonym is an org-private header synonym. Sharing it globally needs
// governed review (workstream D); here it can only be submitted.
type Synonym struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	Label       string     `json:"label"` // normalised source header
	Target      string     `json:"target"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	Sharing     string     `json:"sharing"` // private | submitted_for_review
	SubmittedAt *time.Time `json:"submitted_at,omitempty"`
	SubmittedBy string     `json:"submitted_by,omitempty"`
	// Learning (mapping_learning.go): origin is "" (added by hand) |
	// learned | promoted | promotion_rejected (the last two live in the
	// platform org). EntityID scopes a consultant's synonym to one client.
	Origin          string          `json:"origin,omitempty"`
	EntityID        string          `json:"entity_id,omitempty"`
	Ignore          bool            `json:"ignore,omitempty"` // learned: leave this column unused
	Status          string          `json:"status,omitempty"` // "" | ambiguous (conflicting choices)
	Candidates      []string        `json:"candidates,omitempty"`
	Confirmations   int             `json:"confirmations,omitempty"`
	Confidence      float64         `json:"confidence,omitempty"`
	Provenance      string          `json:"provenance,omitempty"`
	LastConfirmedBy string          `json:"last_confirmed_by,omitempty"`
	LastConfirmedAt *time.Time      `json:"last_confirmed_at,omitempty"`
	History         []SynonymChoice `json:"history,omitempty"`
}

// SynonymChoice is one recorded decision for a synonym's label.
type SynonymChoice struct {
	Target  string    `json:"target"` // "" with Ignore
	Ignore  bool      `json:"ignore,omitempty"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Session string    `json:"session,omitempty"`
	Via     string    `json:"via"` // convert | edit
}

// synonymKey is the uniqueness key of a synonym: one per label and scope
// in a tenant; promotion decisions are kept per label and field.
func synonymKey(s Synonym) string {
	k := s.OrgID + "\x00" + s.EntityID + "\x00" + s.Label
	if s.Origin == "promoted" || s.Origin == "promotion_rejected" {
		k += "\x00" + s.Origin + "\x00" + s.Target
	}
	return k
}

// MappingSession is an uploaded client file staged for mapping. It holds
// the parsed cells until it is converted or expires.
type MappingSession struct {
	ID        string      `json:"id"`
	OrgID     string      `json:"org_id"`
	Filename  string      `json:"filename"`
	SHA256    string      `json:"sha256"`
	Sheet     string      `json:"sheet"`
	Sheets    []string    `json:"sheets"`
	Headers   []string    `json:"headers"`
	HeaderRow int         `json:"header_row"` // 1-based row of the headers
	Cells     [][]mapCell `json:"cells,omitempty"`
	// Raw keeps the sheet's rows from row 1 so the header row can be
	// chosen again (PG-L01); released with Cells on conversion.
	Raw          [][]mapCell `json:"raw,omitempty"`
	HeaderChosen bool        `json:"header_chosen,omitempty"` // picked by the user or a template
	// SheetChoices: with no sheet named, how each sheet scored (PG-L11).
	SheetChoices []MapSheetChoice `json:"sheet_choices,omitempty"`
	CreatedBy    string           `json:"created_by"`
	CreatedAt    time.Time        `json:"created_at"`
	ExpiresAt    time.Time        `json:"expires_at"`
	DatasetID    string           `json:"dataset_id,omitempty"` // set once converted
	// Upload intake (CL-RUN-05): the batch, user overrides and the saved
	// draft mapping of this file.
	BatchID    string   `json:"batch_id"`
	DataType   string   `json:"data_type,omitempty"` // user override of the detected type
	SiteTags   []string `json:"site_tags,omitempty"`
	Ignored    bool     `json:"ignored,omitempty"`
	TemplateID string   `json:"template_id,omitempty"`
	// TemplateVersion is the template version the file was converted with
	// (approvals record it, R12.04).
	TemplateVersion int           `json:"template_version,omitempty"`
	Draft           *MappingDraft `json:"draft,omitempty"`
}

// MappingDraft is a file's saved, not yet converted mapping.
type MappingDraft struct {
	Mappings   map[string]string       `json:"mappings"`
	Defaults   map[string]string       `json:"defaults,omitempty"`
	Transforms map[string]MapTransform `json:"transforms,omitempty"`
	SavedBy    string                  `json:"saved_by"`
	SavedAt    time.Time               `json:"saved_at"`
}

// ---------- repository ----------

// reviewRepository is embedded in Repository.
type reviewRepository interface {
	PutApproval(a Approval) error
	Approval(orgID, id string) (Approval, error)
	ListApprovals(orgID string) ([]Approval, error)
	// UpdateApproval is an atomic read-modify-write.
	UpdateApproval(orgID, id string, fn func(*Approval) error) (Approval, error)

	ReviewSettings(orgID string) (ReviewSettings, error)
	PutReviewSettings(rs ReviewSettings) error

	ListComponentClasses(orgID string) ([]ComponentClass, error)
	PutComponentClass(c ComponentClass) error
	DeleteComponentClass(orgID, entityID, key string) error

	PutInfoRequest(r InfoRequest) error
	InfoRequest(orgID, id string) (InfoRequest, error)
	ListInfoRequests(orgID string) ([]InfoRequest, error)
	UpdateInfoRequest(orgID, id string, fn func(*InfoRequest) error) (InfoRequest, error)

	PutDeliveryLink(l DeliveryLink) error
	DeliveryLink(orgID, id string) (DeliveryLink, error)
	DeliveryLinkByTokenHash(hash string) (DeliveryLink, error)
	ListDeliveryLinks(orgID string) ([]DeliveryLink, error)
	UpdateDeliveryLink(orgID, id string, fn func(*DeliveryLink) error) (DeliveryLink, error)
	AddReceipt(r DeliveryReceipt) error
	ListReceipts(orgID string) ([]DeliveryReceipt, error)

	PutMappingTemplate(t MappingTemplate) error
	MappingTemplate(orgID, id string) (MappingTemplate, error)
	ListMappingTemplates(orgID string) ([]MappingTemplate, error)
	DeleteMappingTemplate(orgID, id string) error
	PutSynonym(s Synonym) error
	ListSynonyms(orgID string) ([]Synonym, error)
	ListAllSynonyms() ([]Synonym, error)
	DeleteSynonym(orgID, id string) error
	PutMappingSession(m MappingSession) error
	MappingSession(orgID, id string) (MappingSession, error)
	ListMappingSessions(orgID string) ([]MappingSession, error)
}

type reviewState struct {
	Approvals    map[string]Approval        `json:"approvals"`
	Settings     map[string]ReviewSettings  `json:"settings"`
	Classes      map[string]ComponentClass  `json:"component_classes"` // org|key
	InfoRequests map[string]InfoRequest     `json:"info_requests"`
	Links        map[string]DeliveryLink    `json:"delivery_links"`
	Receipts     map[string]DeliveryReceipt `json:"delivery_receipts"`
	Templates    map[string]MappingTemplate `json:"mapping_templates"`
	Synonyms     map[string]Synonym         `json:"synonyms"`
	Sessions     map[string]MappingSession  `json:"mapping_sessions"`
}

func (st *fileState) initReviewMaps() {
	r := &st.Review
	if r.Approvals == nil {
		r.Approvals = map[string]Approval{}
	}
	if r.Settings == nil {
		r.Settings = map[string]ReviewSettings{}
	}
	if r.Classes == nil {
		r.Classes = map[string]ComponentClass{}
	}
	if r.InfoRequests == nil {
		r.InfoRequests = map[string]InfoRequest{}
	}
	if r.Links == nil {
		r.Links = map[string]DeliveryLink{}
	}
	if r.Receipts == nil {
		r.Receipts = map[string]DeliveryReceipt{}
	}
	if r.Templates == nil {
		r.Templates = map[string]MappingTemplate{}
	}
	if r.Synonyms == nil {
		r.Synonyms = map[string]Synonym{}
	}
	if r.Sessions == nil {
		r.Sessions = map[string]MappingSession{}
	}
}

// generic org-scoped record helpers

func rvGet[T any](f *FileStore, m func(*reviewState) map[string]T, org func(T) string, orgID, id string) (T, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	v, ok := m(&f.st.Review)[id]
	if !ok || org(v) != orgID {
		var zero T
		return zero, ErrNotFound
	}
	return v, nil
}

func rvList[T any](f *FileStore, m func(*reviewState) map[string]T, org func(T) string, orgID string, less func(a, b T) bool) []T {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []T{}
	for _, v := range m(&f.st.Review) {
		if org(v) == orgID {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return less(out[i], out[j]) })
	return out
}

func rvPut[T any](f *FileStore, m func(*reviewState) map[string]T, org func(T) string, id string, v T) error {
	return f.mutate(func(st *fileState) (func(), error) {
		mm := m(&st.Review)
		if old, ok := mm[id]; ok && org(old) != org(v) {
			return nil, ErrNotFound
		}
		u := restoreKey(mm, id)
		mm[id] = v
		return u, nil
	})
}

func rvUpdate[T any](f *FileStore, m func(*reviewState) map[string]T, org func(T) string, orgID, id string, fn func(*T) error) (T, error) {
	var out T
	err := f.mutate(func(st *fileState) (func(), error) {
		mm := m(&st.Review)
		v, ok := mm[id]
		if !ok || org(v) != orgID {
			return nil, ErrNotFound
		}
		if err := fn(&v); err != nil {
			return nil, err
		}
		u := restoreKey(mm, id)
		mm[id] = v
		out = v
		return u, nil
	})
	return out, err
}

func rvDelete[T any](f *FileStore, m func(*reviewState) map[string]T, org func(T) string, orgID, id string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		mm := m(&st.Review)
		v, ok := mm[id]
		if !ok || org(v) != orgID {
			return nil, ErrNotFound
		}
		u := restoreKey(mm, id)
		delete(mm, id)
		return u, nil
	})
}

var (
	mApprovals = func(r *reviewState) map[string]Approval { return r.Approvals }
	oApproval  = func(a Approval) string { return a.OrgID }
	mInfo      = func(r *reviewState) map[string]InfoRequest { return r.InfoRequests }
	oInfo      = func(a InfoRequest) string { return a.OrgID }
	mLinks     = func(r *reviewState) map[string]DeliveryLink { return r.Links }
	oLink      = func(a DeliveryLink) string { return a.OrgID }
	mTemplates = func(r *reviewState) map[string]MappingTemplate { return r.Templates }
	oTemplate  = func(a MappingTemplate) string { return a.OrgID }
	mSynonyms  = func(r *reviewState) map[string]Synonym { return r.Synonyms }
	oSynonym   = func(a Synonym) string { return a.OrgID }
	mSessions  = func(r *reviewState) map[string]MappingSession { return r.Sessions }
	oSession   = func(a MappingSession) string { return a.OrgID }
)

func (f *FileStore) PutApproval(a Approval) error { return rvPut(f, mApprovals, oApproval, a.ID, a) }
func (f *FileStore) Approval(orgID, id string) (Approval, error) {
	return rvGet(f, mApprovals, oApproval, orgID, id)
}
func (f *FileStore) ListApprovals(orgID string) ([]Approval, error) {
	return rvList(f, mApprovals, oApproval, orgID, func(a, b Approval) bool { return a.RequestedAt.After(b.RequestedAt) }), nil
}
func (f *FileStore) UpdateApproval(orgID, id string, fn func(*Approval) error) (Approval, error) {
	return rvUpdate(f, mApprovals, oApproval, orgID, id, fn)
}

func (f *FileStore) ReviewSettings(orgID string) (ReviewSettings, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if s, ok := f.st.Review.Settings[orgID]; ok {
		return s, nil
	}
	return ReviewSettings{OrgID: orgID}, nil
}
func (f *FileStore) PutReviewSettings(rs ReviewSettings) error {
	return f.mutate(func(st *fileState) (func(), error) {
		u := restoreKey(st.Review.Settings, rs.OrgID)
		st.Review.Settings[rs.OrgID] = rs
		return u, nil
	})
}

func (f *FileStore) ListComponentClasses(orgID string) ([]ComponentClass, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []ComponentClass{}
	for _, c := range f.st.Review.Classes {
		if c.OrgID == orgID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return out[i].EntityID < out[j].EntityID
	})
	return out, nil
}
func (f *FileStore) PutComponentClass(c ComponentClass) error {
	return f.mutate(func(st *fileState) (func(), error) {
		k := componentClassKey(c.OrgID, c.EntityID, c.Key)
		u := restoreKey(st.Review.Classes, k)
		st.Review.Classes[k] = c
		return u, nil
	})
}

// componentClassKey keeps organisation-wide keys as they were stored
// before client scoping.
func componentClassKey(orgID, entityID, key string) string {
	if entityID == "" {
		return orgID + "|" + key
	}
	return orgID + "|" + entityID + "|" + key
}

func (f *FileStore) DeleteComponentClass(orgID, entityID, key string) error {
	return f.mutate(func(st *fileState) (func(), error) {
		k := componentClassKey(orgID, entityID, key)
		if _, ok := st.Review.Classes[k]; !ok {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Review.Classes, k)
		delete(st.Review.Classes, k)
		return u, nil
	})
}

func (f *FileStore) PutInfoRequest(r InfoRequest) error { return rvPut(f, mInfo, oInfo, r.ID, r) }
func (f *FileStore) InfoRequest(orgID, id string) (InfoRequest, error) {
	return rvGet(f, mInfo, oInfo, orgID, id)
}
func (f *FileStore) ListInfoRequests(orgID string) ([]InfoRequest, error) {
	return rvList(f, mInfo, oInfo, orgID, func(a, b InfoRequest) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}
func (f *FileStore) UpdateInfoRequest(orgID, id string, fn func(*InfoRequest) error) (InfoRequest, error) {
	return rvUpdate(f, mInfo, oInfo, orgID, id, fn)
}

func (f *FileStore) PutDeliveryLink(l DeliveryLink) error { return rvPut(f, mLinks, oLink, l.ID, l) }
func (f *FileStore) DeliveryLink(orgID, id string) (DeliveryLink, error) {
	return rvGet(f, mLinks, oLink, orgID, id)
}
func (f *FileStore) DeliveryLinkByTokenHash(hash string) (DeliveryLink, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, l := range f.st.Review.Links {
		if hash != "" && l.TokenHash == hash {
			return l, nil
		}
	}
	return DeliveryLink{}, ErrNotFound
}
func (f *FileStore) ListDeliveryLinks(orgID string) ([]DeliveryLink, error) {
	return rvList(f, mLinks, oLink, orgID, func(a, b DeliveryLink) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}
func (f *FileStore) UpdateDeliveryLink(orgID, id string, fn func(*DeliveryLink) error) (DeliveryLink, error) {
	return rvUpdate(f, mLinks, oLink, orgID, id, fn)
}
func (f *FileStore) AddReceipt(r DeliveryReceipt) error {
	return f.mutate(func(st *fileState) (func(), error) {
		u := restoreKey(st.Review.Receipts, r.ID)
		st.Review.Receipts[r.ID] = r
		return u, nil
	})
}
func (f *FileStore) ListReceipts(orgID string) ([]DeliveryReceipt, error) {
	return rvList(f, func(r *reviewState) map[string]DeliveryReceipt { return r.Receipts }, func(a DeliveryReceipt) string { return a.OrgID }, orgID,
		func(a, b DeliveryReceipt) bool { return a.At.After(b.At) }), nil
}

func (f *FileStore) PutMappingTemplate(t MappingTemplate) error {
	return f.mutate(func(st *fileState) (func(), error) {
		mm := st.Review.Templates
		if old, ok := mm[t.ID]; ok && old.OrgID != t.OrgID {
			return nil, ErrNotFound
		}
		for _, x := range mm {
			if x.OrgID == t.OrgID && x.EntityID == t.EntityID && x.ID != t.ID && equalFoldTrim(x.Name, t.Name) {
				return nil, ErrConflict
			}
		}
		u := restoreKey(mm, t.ID)
		mm[t.ID] = t
		return u, nil
	})
}
func (f *FileStore) MappingTemplate(orgID, id string) (MappingTemplate, error) {
	return rvGet(f, mTemplates, oTemplate, orgID, id)
}
func (f *FileStore) ListMappingTemplates(orgID string) ([]MappingTemplate, error) {
	return rvList(f, mTemplates, oTemplate, orgID, func(a, b MappingTemplate) bool { return a.Name < b.Name }), nil
}
func (f *FileStore) DeleteMappingTemplate(orgID, id string) error {
	return rvDelete(f, mTemplates, oTemplate, orgID, id)
}
func (f *FileStore) PutSynonym(s Synonym) error {
	return f.mutate(func(st *fileState) (func(), error) {
		mm := st.Review.Synonyms
		if old, ok := mm[s.ID]; ok && old.OrgID != s.OrgID {
			return nil, ErrNotFound
		}
		for _, x := range mm {
			if x.ID != s.ID && synonymKey(x) == synonymKey(s) {
				return nil, ErrConflict
			}
		}
		u := restoreKey(mm, s.ID)
		mm[s.ID] = s
		return u, nil
	})
}
func (f *FileStore) ListSynonyms(orgID string) ([]Synonym, error) {
	return rvList(f, mSynonyms, oSynonym, orgID, func(a, b Synonym) bool { return a.Label < b.Label }), nil
}

// ListAllSynonyms is every tenant's synonyms, for the governed promotion
// queue only (mapping_learning.go); never shown to a tenant.
func (f *FileStore) ListAllSynonyms() ([]Synonym, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]Synonym, 0, len(f.st.Review.Synonyms))
	for _, v := range f.st.Review.Synonyms {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (f *FileStore) DeleteSynonym(orgID, id string) error {
	return rvDelete(f, mSynonyms, oSynonym, orgID, id)
}

// PutMappingSession stores a staged upload and prunes expired ones. The
// cells go to a sidecar file (store_mapping_cells.go, workstream U).
func (f *FileStore) PutMappingSession(m MappingSession) error {
	m, err := f.putMapCellsSidecar(m)
	if err != nil {
		return err
	}
	var pruned []MappingSession
	err = f.mutate(func(st *fileState) (func(), error) {
		mm := st.Review.Sessions
		if old, ok := mm[m.ID]; ok && old.OrgID != m.OrgID {
			return nil, ErrNotFound
		}
		undo := []func(){restoreKey(mm, m.ID)}
		now := f.clock()
		pruned = pruned[:0]
		for k, v := range mm {
			if k != m.ID && !v.ExpiresAt.After(now) {
				undo = append(undo, restoreKey(mm, k))
				pruned = append(pruned, v)
				delete(mm, k)
			}
		}
		mm[m.ID] = m
		return func() {
			for _, u := range undo {
				u()
			}
		}, nil
	})
	if err == nil {
		for _, v := range pruned {
			f.removeMapCellsSidecar(v.OrgID, v.ID)
		}
	}
	return err
}

// ListMappingSessions lists sessions without their staged cells (metadata);
// MappingSession returns one session with its cells.
func (f *FileStore) ListMappingSessions(orgID string) ([]MappingSession, error) {
	return rvList(f, mSessions, oSession, orgID, func(a, b MappingSession) bool { return a.CreatedAt.Before(b.CreatedAt) }), nil
}
func (f *FileStore) MappingSession(orgID, id string) (MappingSession, error) {
	m, err := rvGet(f, mSessions, oSession, orgID, id)
	if err != nil {
		return m, err
	}
	return f.loadMapCellsSidecar(m)
}

// clientScope is the client entity a consultant is working in, else "":
// the scope of templates, synonyms and component decisions (R06.08).
func (s *Server) clientScope(a *authCtx) string { return s.synonymScope(a) }

// scopedClasses are the component decisions that apply in a scope by key:
// a client decision wins over an organisation-wide one, and other clients'
// decisions are never used.
func (s *Server) scopedClasses(orgID, entityID string) map[string]ComponentClass {
	list, err := s.repo.ListComponentClasses(orgID)
	out := map[string]ComponentClass{}
	if err != nil {
		return out
	}
	for _, c := range list {
		switch {
		case c.EntityID == entityID:
			out[c.Key] = c
		case c.EntityID == "":
			if _, ok := out[c.Key]; !ok {
				out[c.Key] = c
			}
		}
	}
	return out
}

// scopedClassList is scopedClasses as a list sorted by key.
func (s *Server) scopedClassList(orgID, entityID string) []ComponentClass {
	m := s.scopedClasses(orgID, entityID)
	out := make([]ComponentClass, 0, len(m))
	for _, k := range sortedKeys(m) {
		out = append(out, m[k])
	}
	return out
}

// classificationMap returns the decisions of a scope as engine input.
func (s *Server) classificationMap(orgID, entityID string) map[string]workforce.WageComponentClass {
	out := map[string]workforce.WageComponentClass{}
	for k, c := range s.scopedClasses(orgID, entityID) {
		if c.Class != "" {
			out[k] = workforce.WageComponentClass{Class: c.Class, Clause: c.Clause}
		}
	}
	return out
}

// compFor is the compliance engine with the organisation-wide s.2(y)
// component decisions applied (when the engine supports them).
func (s *Server) compFor(orgID string) workforce.Compliance { return s.compForScope(orgID, "") }

// compForCtx applies the decisions of the caller's scope: a consultant
// working in a client gets that client's decisions (R06.08).
func (s *Server) compForCtx(a *authCtx) workforce.Compliance {
	return s.compForScope(a.Org.ID, s.clientScope(a))
}

// compForScope also applies the organisation's rule settings (workstream K).
func (s *Server) compForScope(orgID, entityID string) workforce.Compliance {
	return s.withRuleSettings(orgID, s.compForScopeBase(orgID, entityID)) // workstream K: validation.rule_overrides (settings.go)
}

func (s *Server) compForScopeBase(orgID, entityID string) workforce.Compliance {
	if wc, ok := s.comp.(workforce.WageClassifier); ok {
		if cls := s.classificationMap(orgID, entityID); len(cls) > 0 {
			return s.withMasters(orgID, wc.WithWageClassification(cls)) // workstream F: validation masters
		}
	}
	return s.withMasters(orgID, s.comp) // workstream F: validation masters (rules_catalogue.go)
}

func equalFoldTrim(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
