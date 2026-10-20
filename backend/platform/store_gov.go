// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Persistence for workstream D (phase 2): governance — register layouts
// (GOV01), rule versions (GOV02), sandbox evidence (GOV03), releases and
// library publications (GOV04) and screen/workflow configuration (GOV05).
// Everything lives in fileState.Gov (platform.json, key "gov"). It is
// platform content authored in the kind-"platform" org, not tenant data:
// the governance handlers check the caller's org before any read.

import (
	"encoding/json"
	"sort"
	"time"

	"interim-registers/compliance"
	"interim-registers/rrlib"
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
	Size          string  `json:"size"`        // auto | A4 | A3
	Orientation   string  `json:"orientation"` // portrait | landscape
	RepeatHeaders bool    `json:"repeat_headers"`
	MarginTop     float64 `json:"margin_top_mm"`
	MarginRight   float64 `json:"margin_right_mm"`
	MarginBottom  float64 `json:"margin_bottom_mm"`
	MarginLeft    float64 `json:"margin_left_mm"`
	WatermarkZone string  `json:"watermark_zone"` // centre | footer
	// SplitWide: "" or "auto" prints a register too wide for A3 in parts
	// that repeat the identifying columns; "never" reports it as overflow.
	SplitWide string `json:"split_wide,omitempty"`
	// PrintProfile is the layout's default print profile (statutory
	// PrintProfiles id, "" = standard); an organisation's own profile wins.
	PrintProfile string `json:"print_profile,omitempty"`
}

func (p GovLayoutPage) setup() statutory.PageSetup {
	size := p.Size
	if size == "auto" {
		size = ""
	}
	return statutory.PageSetup{MinSize: size, MarginTop: p.MarginTop, MarginRight: p.MarginRight, MarginBottom: p.MarginBottom,
		MarginLeft: p.MarginLeft, WatermarkZone: p.WatermarkZone, NoSplit: p.SplitWide == "never"}
}

// LayoutDraft is the editable content of a layout. Entry carries the scope,
// headings, header block, columns and bindings in the catalogue's own shape.
type GovLayoutDraft struct {
	DocType       string                `json:"doc_type"` // statutory | client | hybrid
	Entry         workforce.FormatEntry `json:"entry"`
	LocalLanguage string                `json:"local_language"`         // "" or a language code (kn, hi, ta, mr…)
	LocalLabels   map[string]string     `json:"local_labels,omitempty"` // column key → second-language heading
	Page          GovLayoutPage         `json:"page"`
	Tests         []GovLayoutTest       `json:"tests"`
	Notes         string                `json:"notes,omitempty"`
	// Applies narrows an organisation-scoped layout to some of that
	// organisation's locations and contractors (nil = wherever the engine
	// applies it). Establishment types are Entry.EstTypes.
	Applies *GovApplies `json:"applies,omitempty"`
}

// GovApplies lists where a layout applies; an empty list means no limit.
type GovApplies struct {
	LocationIDs []string `json:"location_ids,omitempty"`
	Contractors []string `json:"contractors,omitempty"`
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
	Kind       string `json:"kind"` // blank | copy | layout | clone | import
	FormatID   string `json:"format_id,omitempty"`
	LayoutID   string `json:"layout_id,omitempty"` // layout | clone: the builder layout copied
	FileName   string `json:"file_name,omitempty"`
	FileSHA256 string `json:"file_sha256,omitempty"`
	Sheet      string `json:"sheet,omitempty"`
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
	Status        string                 `json:"status"` // draft | archived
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
	Applies       *GovApplies  `json:"applies,omitempty"`       // where the version applies (organisation-scoped layouts)
}

// GovPubClip records the end date a publication had before a later
// version clipped it.
type GovPubClip struct {
	PubID  string `json:"publication_id"`
	PrevTo string `json:"previous_effective_to"`
}

// ---------- sandbox evidence (GOV03) ----------

type GovSandboxRun struct {
	ID          string             `json:"id"`
	ReleaseID   string             `json:"release_id,omitempty"`
	Items       []GovReleaseItem   `json:"items"` // kind, id, revision, hash only
	ContentHash string             `json:"content_hash"`
	Datasets    map[string]string  `json:"dataset_hashes"`
	Status      string             `json:"status"` // passed | failed | error
	Summary     string             `json:"summary"`
	Layouts     []govSandboxLayout `json:"layouts"`
	Rules       *govSandboxRules   `json:"rules,omitempty"`
	Configs     []govSandboxConfig `json:"configs,omitempty"`
	Library     *govSandboxLibrary `json:"library,omitempty"`
	ResultHash  string             `json:"result_hash"`
	RanBy       string             `json:"ran_by"`
	RanByName   string             `json:"ran_by_name"`
	RanAt       time.Time          `json:"ran_at"`
}

// ---------- state ----------

type govState struct {
	Layouts      map[string]GovLayout     `json:"layouts"`
	Rules        map[string]GovRule       `json:"rules"`
	Configs      map[string]GovConfig     `json:"configs"`
	Releases     map[string]GovRelease    `json:"releases"`
	Runs         map[string]GovSandboxRun `json:"runs"`
	Publications []GovLibraryPublication  `json:"publications"`
	// Owner sitemap ADM-LIB/VAR/SCOPE/TPL (gov_rr.go)
	Changes      map[string]GovChange      `json:"changes"`
	Assets       map[string]rrlib.Asset    `json:"assets"`
	OrgTemplates map[string]GovOrgTemplate `json:"org_templates"` // key org_id|register_key
}

func (g *govState) init() {
	if g.Layouts == nil {
		g.Layouts = map[string]GovLayout{}
	}
	if g.Rules == nil {
		g.Rules = map[string]GovRule{}
	}
	if g.Configs == nil {
		g.Configs = map[string]GovConfig{}
	}
	if g.Releases == nil {
		g.Releases = map[string]GovRelease{}
	}
	if g.Runs == nil {
		g.Runs = map[string]GovSandboxRun{}
	}
	if g.Changes == nil {
		g.Changes = map[string]GovChange{}
	}
	if g.Assets == nil {
		g.Assets = map[string]rrlib.Asset{}
	}
	if g.OrgTemplates == nil {
		g.OrgTemplates = map[string]GovOrgTemplate{}
	}
}

// govRepository is the governance persistence port: one read view and one
// atomic read-modify-write of the governance state (a release publication
// changes a release, its layouts, rules and configuration and the library
// publications together).
type govRepository interface {
	GovRead(fn func(g *govState))
	GovMutate(fn func(g *govState) error) error
	// GovOrgs lists every organisation (id, name, kind) so an author can
	// scope a layout to one tenant. Platform staff only.
	GovOrgs() ([]workforce.Org, error)
	// GovLockedPacks lists final (locked) packs whose bundle printed
	// formatID for a wage period on or after fromPeriod (YYYY-MM), across
	// orgs, without personal data: a back-dated version must not
	// contradict them silently.
	GovLockedPacks(formatID, fromPeriod string) ([]govLockedPack, error)
}

func (f *FileStore) GovRead(fn func(g *govState)) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	fn(&f.st.Gov)
}

func (f *FileStore) GovMutate(fn func(g *govState) error) error {
	return f.mutate(func(st *fileState) (func(), error) {
		before, err := json.Marshal(&st.Gov)
		if err != nil {
			return nil, err
		}
		restore := func() {
			var g govState
			if json.Unmarshal(before, &g) == nil {
				g.init()
				st.Gov = g
			}
		}
		if err := fn(&st.Gov); err != nil {
			restore()
			return nil, err
		}
		return restore, nil
	})
}

func (f *FileStore) GovOrgs() ([]workforce.Org, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]workforce.Org, 0, len(f.st.Orgs))
	for _, o := range f.st.Orgs {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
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

func (f *FileStore) GovLockedPacks(formatID, fromPeriod string) ([]govLockedPack, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []govLockedPack{}
	for _, l := range f.st.Scope.Locks {
		b, ok := f.st.Bundles[l.BundleID]
		if !ok {
			continue
		}
		for _, it := range b.Items {
			if it.FormatID == formatID && it.Period >= fromPeriod {
				out = append(out, govLockedPack{OrgID: l.OrgID, BundleID: l.BundleID, Period: it.Period, LockedAt: l.LockedAt})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LockedAt.After(out[j].LockedAt) })
	return out, nil
}
