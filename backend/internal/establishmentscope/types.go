// Package establishmentscope resolves exact, versioned synthetic source aliases.
// It contains no identity provider, authorization grant, legal rule or I/O.
package establishmentscope

const SchemaVersion = "synthetic-establishment-resolution/v1"
const MaxRows = 20000
const MaxVersions = 50000
const MaxMatchesPerRow = 64
const MaxFieldsPerRow = 32
const MaxSegmentsTotal = 100000
const MaxEvidenceRefs = 200000
const MaxHistoryVersions = 200000

type Scope struct {
	Tenant       string `json:"tenant"`
	Organization string `json:"organization"`
}
type Ref struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}
type Interval struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type ReviewState string

const (
	Reviewed ReviewState = "reviewed"
	Proposed ReviewState = "proposed"
	Revoked  ReviewState = "revoked"
)

// Metadata is a trusted caller's assertion, not authentication or approval.
// New verifies structure and content pins only. Durable append-only admission,
// review mandates and currentness must be provided by a future integration.
type Metadata struct {
	Ref        Ref         `json:"ref"`
	Valid      Interval    `json:"valid"`
	RecordedAt string      `json:"recorded_at"`
	State      ReviewState `json:"state"`
	Evidence   []Ref       `json:"evidence"`
	Review     Ref         `json:"review"`
	Supersedes *Ref        `json:"supersedes,omitempty"`
}
type EntityVersion struct {
	Meta  Metadata `json:"meta"`
	Scope Scope    `json:"scope"`
}
type GeographyVersion struct {
	Meta       Metadata `json:"meta"`
	Scope      Scope    `json:"scope"`
	Country    string   `json:"country"`
	State      string   `json:"state"`
	District   string   `json:"district"`
	LocalArea  string   `json:"local_area"`
	PostalCode string   `json:"postal_code"`
	// These are declared location facts, not a legal jurisdiction classification.
}
type EstablishmentVersion struct {
	Meta      Metadata `json:"meta"`
	Scope     Scope    `json:"scope"`
	Entity    Ref      `json:"entity"`
	Geography Ref      `json:"geography"`
}
type AliasKind string

const (
	EstablishmentLabel AliasKind = "establishment_label"
	LocationCode       AliasKind = "location_code"
	LegacyCode         AliasKind = "legacy_code"
)

type AliasVersion struct {
	Meta          Metadata  `json:"meta"`
	Scope         Scope     `json:"scope"`
	SourceSystem  string    `json:"source_system"`
	Kind          AliasKind `json:"kind"`
	Lexeme        string    `json:"lexeme"`
	Establishment Ref       `json:"establishment"`
}

// Snapshot is an explicitly selected as-of view, not an automatic latest-head
// query. Older registry objects remain unchanged when a new snapshot is built.
type Snapshot struct {
	Schema         string                 `json:"schema"`
	TestOnly       bool                   `json:"test_only"`
	Scope          Scope                  `json:"scope"`
	Ref            Ref                    `json:"ref"`
	AsOf           string                 `json:"as_of"`
	Entities       []EntityVersion        `json:"entities"`
	Geographies    []GeographyVersion     `json:"geographies"`
	Establishments []EstablishmentVersion `json:"establishments"`
	Aliases        []AliasVersion         `json:"aliases"`
}
type RowRef struct {
	TableID string `json:"table_id"`
	Row     int    `json:"row"`
}
type Row struct {
	Ref          RowRef    `json:"ref"`
	SourceSystem string    `json:"source_system"`
	Kind         AliasKind `json:"kind"`
	Alias        string    `json:"alias"`
	Interval     Interval  `json:"interval"`
	// SubjectKey is a trusted caller's scoped record join key, not a person-ID
	// proof. The resolver neither discovers employee identities nor joins names.
	SubjectKey     string   `json:"subject_key"`
	Grain          string   `json:"grain"`
	SemanticFields []string `json:"semantic_fields"`
}
type Request struct {
	Scope                 Scope    `json:"scope"`
	ExpectedSnapshot      Ref      `json:"expected_snapshot"`
	Source                Ref      `json:"source"`
	Period                Interval `json:"period"`
	AllowedEstablishments []string `json:"allowed_establishments"`
	Rows                  []Row    `json:"rows"`
}
type State string

const (
	Resolved       State = "resolved"
	Missing        State = "missing_alias"
	Ambiguous      State = "ambiguous_alias"
	Unverified     State = "unverified"
	OutsideScope   State = "outside_allowed_scope"
	IntervalChange State = "interval_change_requires_allocation"
	Collision      State = "canonical_authority_collision"
	Bounded        State = "candidate_limit_exceeded"
)

type Canonical struct {
	Entity        Ref `json:"entity"`
	Establishment Ref `json:"establishment"`
	Geography     Ref `json:"geography"`
}
type Segment struct {
	Interval  Interval   `json:"interval"`
	State     State      `json:"state"`
	Alias     Ref        `json:"alias,omitempty"`
	Canonical *Canonical `json:"canonical,omitempty"`
}
type RowResolution struct {
	Ref       RowRef     `json:"ref"`
	State     State      `json:"state"`
	Canonical *Canonical `json:"canonical,omitempty"`
	Segments  []Segment  `json:"segments"`
}
type Counts struct {
	Total          int `json:"total"`
	Resolved       int `json:"resolved"`
	Missing        int `json:"missing"`
	Ambiguous      int `json:"ambiguous"`
	Unverified     int `json:"unverified"`
	OutsideScope   int `json:"outside_scope"`
	IntervalChange int `json:"interval_change"`
	Collision      int `json:"collision"`
	Bounded        int `json:"bounded"`
}
type Result struct {
	Schema             string          `json:"schema"`
	TestOnly           bool            `json:"test_only"`
	LegalQualification bool            `json:"legal_qualification"`
	AuthorizesAccess   bool            `json:"authorizes_access"`
	Scope              Scope           `json:"scope"`
	Snapshot           Ref             `json:"snapshot"`
	Source             Ref             `json:"source"`
	Digest             string          `json:"digest"`
	Complete           bool            `json:"complete"`
	Counts             Counts          `json:"counts"`
	Rows               []RowResolution `json:"rows"`
}

// PostalSuggestion never resolves an establishment and deliberately has no
// canonical entity/establishment, law, government, role or access-grant field.
type PostalSuggestion struct {
	Geography      Ref         `json:"geography"`
	Valid          Interval    `json:"valid"`
	Country        string      `json:"country"`
	State          string      `json:"state"`
	District       string      `json:"district"`
	LocalArea      string      `json:"local_area"`
	PostalCode     string      `json:"postal_code"`
	ReviewState    ReviewState `json:"review_state"`
	RequiresReview bool        `json:"requires_review"`
}
type V1Row struct {
	TableID  string `json:"table_id"`
	Row      int    `json:"row"`
	EntityID string `json:"entity_id"`
	SiteID   string `json:"site_id"`
}
