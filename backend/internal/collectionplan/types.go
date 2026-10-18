// Package collectionplan computes a read-only collection proposal. It contains no
// approved legal requirements, commercial products, field mappings, or HTTP route.
package collectionplan

const SchemaVersion = "collection-plan/v1"

type Pin struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// Scope identifiers are opaque and compared exactly. They are never inferred
// from source labels, employee names, or work-location codes.
type Scope struct {
	TenantID        string `json:"tenant_id"`
	ClientID        string `json:"client_id"`
	EntityID        string `json:"entity_id"`
	EstablishmentID string `json:"establishment_id"`
}

// Period is a half-open range of ISO dates [Start, End), not an upload date.
type Period struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type Target struct {
	Scope  Scope  `json:"scope"`
	Period Period `json:"period"`
}

type FieldDefinition struct {
	ID              string `json:"id"`
	SemanticVersion string `json:"semantic_version"`
	Meaning         string `json:"meaning"`
	ValueType       string `json:"value_type"`
	Unit            string `json:"unit"`
}
type GrainDefinition struct {
	ID           string   `json:"id"`
	JoinFieldIDs []string `json:"join_field_ids"`
}

type RequirementMode string

const (
	AllOf RequirementMode = "all_of"
	AnyOf RequirementMode = "any_of"
)

// A clause is evaluated for every record of its declared grain. AnyOf requires
// one field, never all alternatives. Conditions are explicitly supplied per row.
type Clause struct {
	ID          string          `json:"id"`
	GrainID     string          `json:"grain_id"`
	Mode        RequirementMode `json:"mode"`
	FieldIDs    []string        `json:"field_ids"`
	Optional    bool            `json:"optional"`
	ConditionID string          `json:"condition_id,omitempty"`
}
type Register struct {
	Pin          Pin      `json:"pin"`
	LawID        string   `json:"law_id"`
	Jurisdiction string   `json:"jurisdiction"`
	Clauses      []Clause `json:"clauses"`
}

// Pack is a caller-configured commercial grouping; membership is not evidence
// that a law applies, that a product was purchased, or that a register is legal.
type Pack struct {
	Pin       Pin   `json:"pin"`
	Registers []Pin `json:"registers"`
}
type Catalog struct {
	Pin       Pin               `json:"pin"`
	TestOnly  bool              `json:"test_only"`
	Fields    []FieldDefinition `json:"fields"`
	Grains    []GrainDefinition `json:"grains"`
	Registers []Register        `json:"registers"`
	Packs     []Pack            `json:"packs"`
}

type Applicability string

const (
	Applicable               Applicability = "applicable"
	NotApplicable            Applicability = "not_applicable"
	ApplicabilityUnknown     Applicability = "unknown"
	ApplicabilityUnsupported Applicability = "unsupported"
)

type Qualification string

const (
	Qualified            Qualification = "qualified"
	NotQualified         Qualification = "not_qualified"
	QualificationUnknown Qualification = "unknown"
)

type Support string

const (
	Supported      Support = "supported"
	Unsupported    Support = "unsupported"
	SupportUnknown Support = "unknown"
)

type Assessment struct {
	DecisionVersion       string        `json:"decision_version"`
	Register              Pin           `json:"register"`
	Target                Target        `json:"target"`
	Applicability         Applicability `json:"applicability"`
	ApplicabilityEvidence string        `json:"applicability_evidence,omitempty"`
	Qualification         Qualification `json:"qualification"`
	QualificationEvidence string        `json:"qualification_evidence,omitempty"`
	Generator             Support       `json:"generator"`
	GeneratorEvidence     string        `json:"generator_evidence,omitempty"`
}

// Complete requires current evidence, including when there are zero records.
// An absent or stale population never becomes an empty, complete population.
type Population struct {
	Target            Target   `json:"target"`
	GrainID           string   `json:"grain_id"`
	RecordKeys        []string `json:"record_keys"`
	Complete          bool     `json:"complete"`
	EvidenceRef       string   `json:"evidence_ref,omitempty"`
	ValidationVersion string   `json:"validation_version"`
}

type ValueState string

const (
	Confirmed  ValueState = "confirmed"
	Missing    ValueState = "missing"
	Invalid    ValueState = "invalid"
	Unmapped   ValueState = "unmapped"
	Unverified ValueState = "unverified"
	Cached     ValueState = "cached"
)

type FieldKey struct {
	Target    Target `json:"target"`
	GrainID   string `json:"grain_id"`
	RecordKey string `json:"record_key"`
	FieldID   string `json:"field_id"`
}

// This is field-level validator evidence, not a source column inventory. No raw
// personal values are needed by the planner. Cached/blank/stale claims fail closed.
type FieldState struct {
	Key               FieldKey   `json:"key"`
	State             ValueState `json:"state"`
	ValuePresent      bool       `json:"value_present"`
	SemanticVersion   string     `json:"semantic_version"`
	ValidationVersion string     `json:"validation_version"`
	EvidenceRef       string     `json:"evidence_ref,omitempty"`
}

type Truth string

const (
	True    Truth = "true"
	False   Truth = "false"
	Unknown Truth = "unknown"
)

type ConditionDecision struct {
	Register          Pin    `json:"register"`
	Target            Target `json:"target"`
	ConditionID       string `json:"condition_id"`
	GrainID           string `json:"grain_id"`
	RecordKey         string `json:"record_key"`
	State             Truth  `json:"state"`
	EvidenceRef       string `json:"evidence_ref,omitempty"`
	ValidationVersion string `json:"validation_version"`
}

// Universe is a trusted upstream claim covering the full register universe for
// these targets. Without it the exact applicable denominator remains unknown,
// even if every item in this (possibly partial) catalog has been evaluated.
type Universe struct {
	Complete    bool   `json:"complete"`
	EvidenceRef string `json:"evidence_ref,omitempty"`
}

// Request is a trusted, server-assembled snapshot, NEVER a public API body.
// Only pack choices and user-owned context originate in a public request; the
// server resolves and verifies every catalog, decision and evidence item.
type Request struct {
	SnapshotID        string              `json:"snapshot_id"`
	Schema            string              `json:"schema"`
	Catalog           Catalog             `json:"catalog"`
	Targets           []Target            `json:"targets"`
	Universe          Universe            `json:"universe"`
	SelectedPacks     []Pin               `json:"selected_packs"`
	PurchasedPacks    []Pin               `json:"purchased_packs"`
	ValidationVersion string              `json:"validation_version"`
	Assessments       []Assessment        `json:"assessments"`
	Populations       []Population        `json:"populations"`
	Fields            []FieldState        `json:"fields"`
	Conditions        []ConditionDecision `json:"conditions"`
}

type DataReadiness string

const (
	Ready            DataReadiness = "ready"
	Incomplete       DataReadiness = "incomplete"
	ReadinessUnknown DataReadiness = "unknown"
)

type RequirementRef struct {
	Register Pin    `json:"register"`
	Target   Target `json:"target"`
	ClauseID string `json:"clause_id"`
}
type Issue struct {
	Code      string `json:"code"`
	GrainID   string `json:"grain_id,omitempty"`
	RecordKey string `json:"record_key,omitempty"`
	ClauseID  string `json:"clause_id,omitempty"`
	FieldID   string `json:"field_id,omitempty"`
}
type RegisterResult struct {
	DecisionVersion       string        `json:"decision_version"`
	ApplicabilityEvidence string        `json:"applicability_evidence,omitempty"`
	QualificationEvidence string        `json:"qualification_evidence,omitempty"`
	GeneratorEvidence     string        `json:"generator_evidence,omitempty"`
	Register              Pin           `json:"register"`
	Target                Target        `json:"target"`
	LawID                 string        `json:"law_id"`
	Jurisdiction          string        `json:"jurisdiction"`
	Applicability         Applicability `json:"applicability"`
	DataReady             DataReadiness `json:"data_ready"`
	LegallyQualified      Qualification `json:"legally_qualified"`
	Generator             Support       `json:"generator"`
	Generatable           bool          `json:"generatable"`
	Selected              bool          `json:"selected"`
	Purchased             bool          `json:"purchased"`
	Issues                []Issue       `json:"issues"`
}
type Summary struct {
	// UnknownApplicability counts only catalog register/target instances. The
	// number of unenumerated requirements cannot be estimated here.
	UnenumeratedApplicabilityUnknown bool `json:"unenumerated_applicability_unknown"`
	KnownApplicable                  int  `json:"known_applicable"`
	DataReadyApplicable              int  `json:"data_ready_applicable"`
	UnknownApplicability             int  `json:"unknown_applicability"`
	ApplicableTotal                  *int `json:"applicable_total"` // null means no authoritative Y.
	ApplicableOutsideSelection       int  `json:"applicable_outside_selection"`
	ApplicableNotPurchased           int  `json:"applicable_not_purchased"`
}

// Roles are required, conditional, applicability_unknown, alternative, or join.
// A candidate template column is not proof it is required in every row.
type TemplateColumn struct {
	FieldID         string           `json:"field_id"`
	SemanticVersion string           `json:"semantic_version"`
	GrainID         string           `json:"grain_id"`
	Roles           []string         `json:"roles"`
	RequiredBy      []RequirementRef `json:"required_by"`
}
type KeyContext struct {
	FieldID        string     `json:"field_id"`
	State          ValueState `json:"state"`
	ReuseConfirmed bool       `json:"reuse_confirmed"`
}
type Gap struct {
	Key         FieldKey         `json:"key"`
	State       ValueState       `json:"state"`
	Reason      string           `json:"reason"`
	RequiredBy  []RequirementRef `json:"required_by"`
	JoinContext []KeyContext     `json:"join_context"`
}
type AlternativeOption struct {
	Key    FieldKey   `json:"key"`
	State  ValueState `json:"state"`
	Reason string     `json:"reason"`
}
type AlternativeGap struct {
	RequiredBy  []RequirementRef    `json:"required_by"`
	GrainID     string              `json:"grain_id"`
	RecordKey   string              `json:"record_key"`
	Choose      int                 `json:"choose"`
	Options     []AlternativeOption `json:"options"`
	JoinContext []KeyContext        `json:"join_context"`
}
type DecisionGap struct {
	Requirement RequirementRef `json:"requirement"`
	Code        string         `json:"code"`
	GrainID     string         `json:"grain_id,omitempty"`
	RecordKey   string         `json:"record_key,omitempty"`
	ConditionID string         `json:"condition_id,omitempty"`
}
type Plan struct {
	SnapshotID        string           `json:"snapshot_id"`
	Universe          Universe         `json:"universe"`
	Schema            string           `json:"schema"`
	Catalog           Pin              `json:"catalog"`
	TestOnly          bool             `json:"test_only"`
	ValidationVersion string           `json:"validation_version"`
	Summary           Summary          `json:"summary"`
	Registers         []RegisterResult `json:"registers"`
	TemplateColumns   []TemplateColumn `json:"template_columns"`
	MetadataKeys      []string         `json:"metadata_keys"`
	Gaps              []Gap            `json:"gaps"`
	Alternatives      []AlternativeGap `json:"alternatives"`
	Decisions         []DecisionGap    `json:"decisions"`
	PreserveConfirmed []FieldKey       `json:"preserve_confirmed"`
	UpdatePolicy      string           `json:"update_policy"`
}
