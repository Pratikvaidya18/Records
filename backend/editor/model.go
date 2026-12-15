// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package editor holds the Register Editor (governance, GOV01-GOV05) data
// model: register layouts, rule versions, releases, effective-dated library
// publications and obligation library changes. It has no HTTP, auth or
// storage code; package platform keeps these values in its governance state
// and serves the editor routes.
package editor

import (
	"encoding/json"
	"time"

	"interim-registers/compliance"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// ---------- layouts (GOV01) ----------

// LayoutTest is one stored test case: a synthetic dataset slice and the
// exact cell values the register must print for it.
type GovLayoutTest struct {
	ID         string               `json:"id"`
	Name       string               `json:"name"`
	Kind       string               `json:"kind"`    // positive | negative | boundary
	Dataset    string               `json:"dataset"` // demo | demo_one | empty
	Location   string               `json:"location"`
	Period     string               `json:"period"`
	ExpectRows *int                 `json:"expect_rows,omitempty"`
	Expect     []GovLayoutTestValue `json:"expect"`
}

// LayoutTestValue is one expected cell: row (1-based) and column key. An
// empty Value expects a blank cell (a missing fact or a blank by design).
type GovLayoutTestValue struct {
	Row    int    `json:"row"`
	Column string `json:"column"`
	Value  string `json:"value"`
}

// LayoutPage is the builder's page setup.
type GovLayoutPage struct {
	Size          string  `json:"size"`        // auto | A4 | A3 | Legal | Foolscap
	Orientation   string  `json:"orientation"` // portrait | landscape
	RepeatHeaders bool    `json:"repeat_headers"`
	MarginTop     float64 `json:"margin_top_mm"`
	MarginRight   float64 `json:"margin_right_mm"`
	MarginBottom  float64 `json:"margin_bottom_mm"`
	MarginLeft    float64 `json:"margin_left_mm"`
	WatermarkZone string  `json:"watermark_zone"` // centre | footer
}

// LayoutDraft is the editable content of a layout. Entry carries the scope,
// headings, header block, columns and bindings in the catalogue's own shape.
type GovLayoutDraft struct {
	DocType       string                `json:"doc_type"` // statutory | client | hybrid
	Entry         workforce.FormatEntry `json:"entry"`
	LocalLanguage string                `json:"local_language"`         // "" or a language code (kn, hi, ta, mr…)
	LocalLabels   map[string]string     `json:"local_labels,omitempty"` // column key → second-language heading
	// PrintLanguage is the language the register prints in: "" (English, the
	// default) or one of mr, hi, gu, kn (decision D6). Any piece without a
	// translation falls back to the English text.
	PrintLanguage string                          `json:"print_language,omitempty"`
	Translations  map[string]GovLayoutTranslation `json:"translations,omitempty"` // language code → texts
	Page          GovLayoutPage                   `json:"page"`
	Tests         []GovLayoutTest                 `json:"tests"`
	Notes         string                          `json:"notes,omitempty"`
}

// GovLayoutTranslation holds one language's version of a template's printed
// texts. The texts are entered by the Karma team from the official translated
// form; nothing here is machine-translated. Empty entries fall back to English.
type GovLayoutTranslation struct {
	Title        string            `json:"title,omitempty"`
	TitleLines   []string          `json:"title_lines,omitempty"`   // aligned with Entry.TitleLines by position
	FooterLines  []string          `json:"footer_lines,omitempty"`  // aligned with Entry.FooterLines by position
	HeaderLabels map[string]string `json:"header_labels,omitempty"` // header field binding (or label if unbound) → label
	Columns      map[string]string `json:"columns,omitempty"`       // column key → heading
}

// LayoutRevision is one saved state of a draft (autosave history).
type GovLayoutRevision struct {
	Revision  int            `json:"revision"`
	Hash      string         `json:"hash"`
	SavedAt   time.Time      `json:"saved_at"`
	SavedBy   string         `json:"saved_by"`
	SavedName string         `json:"saved_by_name"`
	Note      string         `json:"note,omitempty"`
	Draft     GovLayoutDraft `json:"draft"`
}

type GovLayoutOrigin struct {
	Kind       string `json:"kind"` // blank | copy | import
	FormatID   string `json:"format_id,omitempty"`
	FileName   string `json:"file_name,omitempty"`
	FileSHA256 string `json:"file_sha256,omitempty"`
	Sheet      string `json:"sheet,omitempty"`
	// FileType is the imported file's format: "" (xlsx, the original import),
	// docx, html or pdf. For docx, html and pdf Sheet names the table ("Table 1").
	FileType string `json:"file_type,omitempty"`
	// Lineage (1-C) and inheritance (D2). The parent is the format the copy
	// was taken from: a catalogue or global format, a client (org) format,
	// another editor layout or one published version.
	ParentLayoutID      string `json:"parent_layout_id,omitempty"`
	ParentPublicationID string `json:"parent_publication_id,omitempty"`
	ParentFormatID      string `json:"parent_format_id,omitempty"`
	ParentScope         string `json:"parent_scope,omitempty"` // global | org
	ParentOrgID         string `json:"parent_org_id,omitempty"`
	ParentVersion       int    `json:"parent_version,omitempty"`
	// InheritMode: overlay follows later parent fixes through a rebase into
	// a draft; fork is independent. "" is a copy made before 1-C (a fork).
	InheritMode string     `json:"inherit_mode,omitempty"`
	DetachedAt  *time.Time `json:"detached_at,omitempty"`
	DetachedBy  string     `json:"detached_by,omitempty"`
}

type GovLayout struct {
	ID            string                 `json:"id"`
	FormatID      string                 `json:"format_id"`
	Scope         string                 `json:"scope"` // global | org
	TargetOrgID   string                 `json:"target_org_id,omitempty"`
	TargetOrgName string                 `json:"target_org_name,omitempty"`
	Origin        GovLayoutOrigin        `json:"origin"`
	Base          *workforce.FormatEntry `json:"base,omitempty"` // copied format as it was (legal-heading diff)
	Draft         GovLayoutDraft         `json:"draft"`
	Revision      int                    `json:"revision"`
	Hash          string                 `json:"hash"`
	History       []GovLayoutRevision    `json:"history"`
	// Archived holds revisions moved out of History when it passes the cap
	// (1-F): older revisions are kept, never dropped.
	Archived []GovLayoutRevision `json:"archived_history,omitempty"`
	Status   string              `json:"status"` // draft | archived
	// ReplacesBase: the layout fixes a catalogue format and publishes under
	// that format's own id (FormatID == Base.ID).
	ReplacesBase bool      `json:"replaces_base,omitempty"`
	CreatedBy    string    `json:"created_by"`
	CreatedName  string    `json:"created_by_name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ---------- rules (GOV02) ----------

type GovRule struct {
	ID          string           `json:"id"`
	Param       compliance.Param `json:"param"`
	Supersedes  bool             `json:"supersedes"`
	Reason      string           `json:"reason"`
	KnownFrom   string           `json:"known_from"` // date the change became known (knowledge time)
	Status      string           `json:"status"`     // draft | published | rolled_back | withdrawn
	Hash        string           `json:"hash"`
	ReleaseID   string           `json:"release_id,omitempty"`
	CreatedBy   string           `json:"created_by"`
	CreatedName string           `json:"created_by_name"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
	PublishedAt *time.Time       `json:"published_at,omitempty"`
}

// ---------- configuration (GOV05) ----------

type GovConfig struct {
	ID          string            `json:"id"`
	Labels      map[string]string `json:"labels"`
	Workflow    map[string]bool   `json:"workflow"`
	Note        string            `json:"note,omitempty"`
	Status      string            `json:"status"` // draft | published | superseded | rolled_back
	Hash        string            `json:"hash"`
	Version     int               `json:"version,omitempty"`
	ReleaseID   string            `json:"release_id,omitempty"`
	CreatedBy   string            `json:"created_by"`
	CreatedName string            `json:"created_by_name"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	PublishedAt *time.Time        `json:"published_at,omitempty"`
}

// ---------- releases (GOV04) ----------

type GovReleaseItem struct {
	Kind     string `json:"kind"` // layout | rule | config
	ID       string `json:"id"`
	Revision int    `json:"revision,omitempty"`
	Hash     string `json:"hash"`
	Label    string `json:"label"`
	FormatID string `json:"format_id,omitempty"`
	Scope    string `json:"scope,omitempty"`
	// Frozen content at submission: what the checker reviewed is what is published.
	Layout *GovLayout `json:"layout,omitempty"`
	Rule   *GovRule   `json:"rule,omitempty"`
	Config *GovConfig `json:"config,omitempty"`
	Change *GovChange `json:"change,omitempty"`
}

type GovReleaseEvent struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	ByName string    `json:"by_name"`
	Action string    `json:"action"`
	Note   string    `json:"note,omitempty"`
}

type GovRelease struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	Note          string            `json:"note,omitempty"`
	Items         []GovReleaseItem  `json:"items"`
	ContentHash   string            `json:"content_hash"`
	Status        string            `json:"status"` // draft | in_review | changes_requested | rejected | approved | published | rolled_back
	MakerID       string            `json:"maker_id"`
	MakerName     string            `json:"maker_name"`
	CheckerID     string            `json:"checker_id,omitempty"`
	CheckerName   string            `json:"checker_name,omitempty"`
	PublisherID   string            `json:"publisher_id,omitempty"`
	PublisherName string            `json:"publisher_name,omitempty"`
	EvidenceID    string            `json:"evidence_id,omitempty"`
	Publications  []string          `json:"publications,omitempty"`
	History       []GovReleaseEvent `json:"history"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// LibraryPublication is one published version of a builder format.
type GovLibraryPublication struct {
	ID          string                `json:"id"`
	FormatID    string                `json:"format_id"`
	Version     int                   `json:"version"`
	LayoutID    string                `json:"layout_id"`
	Revision    int                   `json:"revision"`
	Hash        string                `json:"hash"`
	ReleaseID   string                `json:"release_id"`
	Scope       string                `json:"scope"`
	TargetOrgID string                `json:"target_org_id,omitempty"`
	Entry       workforce.FormatEntry `json:"entry"`
	Page        GovLayoutPage         `json:"page"`
	Status      string                `json:"status"` // active | superseded | rolled_back
	PublishedAt time.Time             `json:"published_at"`
	PublishedBy string                `json:"published_by"`
	// Date-wise versions: the version applies to wage periods from
	// EffectiveFrom (YYYY-MM-DD; "" = from the beginning) to EffectiveTo
	// ("" = until a later version). Publishing clips the version it
	// follows; Clipped and Superseded record what to restore on rollback.
	EffectiveFrom string       `json:"effective_from"`
	EffectiveTo   string       `json:"effective_to,omitempty"`
	Clipped       []GovPubClip `json:"clipped,omitempty"`
	Superseded    []string     `json:"superseded,omitempty"`
	ReplacesBase  bool         `json:"replaces_base,omitempty"` // same id as a catalogue format it supersedes
}

// GovPubClip records the end date a publication had before a later
// version clipped it.
type GovPubClip struct {
	PubID  string `json:"publication_id"`
	PrevTo string `json:"previous_effective_to"`
}

// ---------- obligation library changes (owner sitemap, gov_rr.go) ----------

// GovChange is one draft change to the obligation library: an obligation
// edit or retirement, a template assignment, a variant, a scope rule, a
// matching configuration or a template retirement. Payload is validated per
// kind; it is published through a release like any other item.
type GovChange struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Target      string          `json:"target"` // register key, format id or rule id
	Payload     json.RawMessage `json:"payload"`
	Note        string          `json:"note,omitempty"`
	Status      string          `json:"status"` // draft | published | rolled_back
	Hash        string          `json:"hash"`
	ReleaseID   string          `json:"release_id,omitempty"`
	CreatedBy   string          `json:"created_by"`
	CreatedName string          `json:"created_by_name"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	PublishedAt *time.Time      `json:"published_at,omitempty"`
}

// GovOrgTemplate is a tenant's confirmed template for one register (CL-RUN-04).
type GovOrgTemplate struct {
	OrgID    string    `json:"org_id"`
	Key      string    `json:"register_key"`
	FormatID string    `json:"format_id"`
	Approved bool      `json:"approved"`
	By       string    `json:"by"`
	ByName   string    `json:"by_name"`
	At       time.Time `json:"at"`
	Note     string    `json:"note,omitempty"`
}

// Setup converts the builder page setup to the renderer page setup.
func (p GovLayoutPage) Setup() statutory.PageSetup {
	size := p.Size
	if size == "auto" {
		size = ""
	}
	return statutory.PageSetup{MinSize: size, Orientation: p.Orientation, MarginTop: p.MarginTop, MarginRight: p.MarginRight, MarginBottom: p.MarginBottom,
		MarginLeft: p.MarginLeft, WatermarkZone: p.WatermarkZone}
}
