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
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// ---------- layouts (GOV01) ----------

// LayoutTest is one stored test case: a synthetic dataset slice and the
// exact cell values the register must print for it.
type LayoutTest struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Kind       string            `json:"kind"`    // positive | negative | boundary
	Dataset    string            `json:"dataset"` // demo | demo_one | empty
	Location   string            `json:"location"`
	Period     string            `json:"period"`
	ExpectRows *int              `json:"expect_rows,omitempty"`
	Expect     []LayoutTestValue `json:"expect"`
}

// LayoutTestValue is one expected cell: row (1-based) and column key. An
// empty Value expects a blank cell (a missing fact or a blank by design).
type LayoutTestValue struct {
	Row    int    `json:"row"`
	Column string `json:"column"`
	Value  string `json:"value"`
}

// LayoutPage is the builder's page setup.
type LayoutPage struct {
	Size          string  `json:"size"`        // auto | A4 | A3
	Orientation   string  `json:"orientation"` // portrait | landscape
	RepeatHeaders bool    `json:"repeat_headers"`
	MarginTop     float64 `json:"margin_top_mm"`
	MarginRight   float64 `json:"margin_right_mm"`
	MarginBottom  float64 `json:"margin_bottom_mm"`
	MarginLeft    float64 `json:"margin_left_mm"`
	WatermarkZone string  `json:"watermark_zone"` // centre | footer
}

func (p LayoutPage) setup() statutory.PageSetup {
	size := p.Size
	if size == "auto" {
		size = ""
	}
	return statutory.PageSetup{MinSize: size, MarginTop: p.MarginTop, MarginRight: p.MarginRight, MarginBottom: p.MarginBottom,
		MarginLeft: p.MarginLeft, WatermarkZone: p.WatermarkZone}
}

// LayoutDraft is the editable content of a layout. Entry carries the scope,
// headings, header block, columns and bindings in the catalogue's own shape.
type LayoutDraft struct {
	DocType       string                `json:"doc_type"` // statutory | client | hybrid
	Entry         workforce.FormatEntry `json:"entry"`
	LocalLanguage string                `json:"local_language"`         // "" or a language code (kn, hi, ta, mr…)
	LocalLabels   map[string]string     `json:"local_labels,omitempty"` // column key → second-language heading
	Page          LayoutPage            `json:"page"`
	Tests         []LayoutTest          `json:"tests"`
	Notes         string                `json:"notes,omitempty"`
}

// LayoutRevision is one saved state of a draft (autosave history).
type LayoutRevision struct {
	Revision  int         `json:"revision"`
	Hash      string      `json:"hash"`
	SavedAt   time.Time   `json:"saved_at"`
	SavedBy   string      `json:"saved_by"`
	SavedName string      `json:"saved_by_name"`
	Note      string      `json:"note,omitempty"`
	Draft     LayoutDraft `json:"draft"`
}

type LayoutOrigin struct {
	Kind       string `json:"kind"` // blank | copy | import
	FormatID   string `json:"format_id,omitempty"`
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
	Origin        LayoutOrigin           `json:"origin"`
	Base          *workforce.FormatEntry `json:"base,omitempty"` // copied format as it was (legal-heading diff)
	Draft         LayoutDraft            `json:"draft"`
	Revision      int                    `json:"revision"`
	Hash          string                 `json:"hash"`
	History       []LayoutRevision       `json:"history"`
	Status        string                 `json:"status"` // draft | archived
	CreatedBy     string                 `json:"created_by"`
	CreatedName   string                 `json:"created_by_name"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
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

type ReleaseItem struct {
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
}

type ReleaseEvent struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	ByName string    `json:"by_name"`
	Action string    `json:"action"`
	Note   string    `json:"note,omitempty"`
}

type GovRelease struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Note          string         `json:"note,omitempty"`
	Items         []ReleaseItem  `json:"items"`
	ContentHash   string         `json:"content_hash"`
	Status        string         `json:"status"` // draft | in_review | changes_requested | rejected | approved | published | rolled_back
	MakerID       string         `json:"maker_id"`
	MakerName     string         `json:"maker_name"`
	CheckerID     string         `json:"checker_id,omitempty"`
	CheckerName   string         `json:"checker_name,omitempty"`
	PublisherID   string         `json:"publisher_id,omitempty"`
	PublisherName string         `json:"publisher_name,omitempty"`
	EvidenceID    string         `json:"evidence_id,omitempty"`
	Publications  []string       `json:"publications,omitempty"`
	History       []ReleaseEvent `json:"history"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// LibraryPublication is one published version of a builder format.
type LibraryPublication struct {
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
	Page        LayoutPage            `json:"page"`
	Status      string                `json:"status"` // active | superseded | rolled_back
	PublishedAt time.Time             `json:"published_at"`
	PublishedBy string                `json:"published_by"`
}

// ---------- sandbox evidence (GOV03) ----------

type SandboxRun struct {
	ID          string            `json:"id"`
	ReleaseID   string            `json:"release_id,omitempty"`
	Items       []ReleaseItem     `json:"items"` // kind, id, revision, hash only
	ContentHash string            `json:"content_hash"`
	Datasets    map[string]string `json:"dataset_hashes"`
	Status      string            `json:"status"` // passed | failed | error
	Summary     string            `json:"summary"`
	Layouts     []sandboxLayout   `json:"layouts"`
	Rules       *sandboxRules     `json:"rules,omitempty"`
	Configs     []sandboxConfig   `json:"configs,omitempty"`
	ResultHash  string            `json:"result_hash"`
	RanBy       string            `json:"ran_by"`
	RanByName   string            `json:"ran_by_name"`
	RanAt       time.Time         `json:"ran_at"`
}

// ---------- state ----------

type govState struct {
	Layouts      map[string]GovLayout  `json:"layouts"`
	Rules        map[string]GovRule    `json:"rules"`
	Configs      map[string]GovConfig  `json:"configs"`
	Releases     map[string]GovRelease `json:"releases"`
	Runs         map[string]SandboxRun `json:"runs"`
	Publications []LibraryPublication  `json:"publications"`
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
		g.Runs = map[string]SandboxRun{}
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
