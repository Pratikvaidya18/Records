// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Persistence for workstream H (phase 2): scope versions, scope overrides
// and change requests, run applicability configs, records evidence (with
// versions), pack locks, compliance score configs and snapshots, anomaly
// configs and reports, tasks and in-app chasers. Everything lives in
// fileState.Scope (platform.json, key "scope"); evidence bytes live under
// DataDir/evidence/<org>/<id>.bin. Every read is org-scoped and an id from
// another org is ErrNotFound.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// ---------- scope ----------

// ScopeWhy is the reason an obligation is (or is not) in scope: the
// act rule, the triggers that matched, the variant used and the regime basis
// (DRW-WHY-01).
type ScopeWhy struct {
	ActRule     string   `json:"act_rule"`
	Triggers    []string `json:"triggers"`
	Variant     string   `json:"variant"`
	RegimeBasis string   `json:"regime_basis"`
	Regime      string   `json:"regime,omitempty"`
	Sources     []string `json:"sources"`
}

// ScopeItem is one obligation for one location in a scope version.
type ScopeItem struct {
	ID                    string   `json:"id"`  // stable: sha256(location_id|obligation key)
	Key                   string   `json:"key"` // location_id|obligation key
	ObligationKey         string   `json:"obligation_key"`
	LocationID            string   `json:"location_id"`
	LocationName          string   `json:"location_name"`
	State                 string   `json:"state"`
	ItemType              string   `json:"item_type"` // register | return | record
	Act                   string   `json:"act"`
	ActCode               string   `json:"act_code"`
	Name                  string   `json:"name"`
	FormID                string   `json:"form_id"`
	FormatID              string   `json:"format_id,omitempty"` // library format that generates it
	StateScope            string   `json:"state_scope"`
	Frequency             string   `json:"frequency"`
	AppropriateGovernment string   `json:"appropriate_government"`
	IndustryTags          string   `json:"industry_tags,omitempty"`
	FormatType            string   `json:"format_type,omitempty"`
	MaintainedBy          string   `json:"maintained_by,omitempty"`
	SLADays               int      `json:"sla_days"`
	Retention             string   `json:"retention,omitempty"`
	Authority             string   `json:"authority,omitempty"`
	LabourCodeReady       string   `json:"labour_code_ready,omitempty"`
	LabourCodeMapping     string   `json:"labour_code_mapping,omitempty"`
	AutoGeneration        string   `json:"auto_generation"` // Y | N
	TemplateStatus        string   `json:"template_status"` // mapped | not_found
	Domains               []string `json:"data_domains"`    // Employee | Earnings | AttLeave | Accident
	Status                string   `json:"status"`          // applicable | not_applicable | insufficient_evidence | format_not_supplied | superseded | not_computed
	Remarks               string   `json:"remarks,omitempty"`
	Priority              string   `json:"priority,omitempty"`
	Penalty               string   `json:"penalty,omitempty"`
	Source                string   `json:"source"` // owner_library | format_library | returns_calendar | applicability_matrix
	SourceRow             int      `json:"source_row,omitempty"`
	Why                   ScopeWhy `json:"why"`
}

// ScopeVersion is one generated obligation matrix for an org (optionally
// one company entity) from one library release.
type ScopeVersion struct {
	ID             string      `json:"id"`
	OrgID          string      `json:"org_id"`
	EntityID       string      `json:"entity_id,omitempty"`
	Version        int         `json:"version"`
	LibraryRelease string      `json:"library_release"`
	Period         string      `json:"period"` // effective from (the period the engine resolved)
	LocationIDs    []string    `json:"location_ids"`
	Inputs         ScopeInputs `json:"inputs"`
	Items          []ScopeItem `json:"items"`
	GeneratedBy    string      `json:"generated_by"`
	GeneratedAt    time.Time   `json:"generated_at"`
	Note           string      `json:"note,omitempty"`
}

// ScopeInputs are the facts the builder used (read-only summary).
type ScopeInputs struct {
	LocationCount int                           `json:"location_count"`
	DatasetID     string                        `json:"dataset_id,omitempty"`
	PerLocation   map[string]ScopeLocationFacts `json:"per_location"`
}

// ScopeLocationFacts are the detected applicability triggers for one location.
type ScopeLocationFacts struct {
	Headcount         int      `json:"headcount"`
	HeadcountSource   string   `json:"headcount_source"`
	EstablishmentType []string `json:"establishment_types"`
	Scenarios         []string `json:"scenarios"`
	Registrations     []string `json:"registrations"`
}

// ScopeHistoryEntry is one step in an override, request or task history.
type ScopeHistoryEntry struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	ByName string    `json:"by_name,omitempty"`
	Action string    `json:"action"`
	Note   string    `json:"note,omitempty"`
}

// ScopeOverride holds or excludes one obligation at one location. It is
// never deleted: revoking keeps it in history.
type ScopeOverride struct {
	ID            string              `json:"id"`
	OrgID         string              `json:"org_id"`
	ItemKey       string              `json:"item_key"`
	ObligationKey string              `json:"obligation_key"`
	LocationID    string              `json:"location_id"`
	FormatID      string              `json:"format_id,omitempty"`
	Name          string              `json:"name"`
	Action        string              `json:"action"` // hold | exclude
	Reason        string              `json:"reason"`
	Notes         string              `json:"notes"`
	EvidenceID    string              `json:"evidence_id,omitempty"`
	Status        string              `json:"status"` // active | revoked
	CreatedBy     string              `json:"created_by"`
	CreatedAt     time.Time           `json:"created_at"`
	RevokedBy     string              `json:"revoked_by,omitempty"`
	RevokedAt     *time.Time          `json:"revoked_at,omitempty"`
	History       []ScopeHistoryEntry `json:"history"`
}

// ScopeChangeRequest is a client dispute of one obligation, reviewed by Karma
// (OPS-SCOPE-01, workstream C) through the decision endpoint.
type ScopeChangeRequest struct {
	ID            string              `json:"id"`
	OrgID         string              `json:"org_id"`
	ItemKey       string              `json:"item_key"`
	ObligationKey string              `json:"obligation_key"`
	LocationID    string              `json:"location_id"`
	Name          string              `json:"name"`
	Kind          string              `json:"kind"` // should_not_apply | should_apply | details_wrong
	Message       string              `json:"message"`
	EvidenceID    string              `json:"evidence_id,omitempty"`
	Status        string              `json:"status"` // open | under_review | accepted | rejected | withdrawn
	CreatedBy     string              `json:"created_by"`
	CreatedAt     time.Time           `json:"created_at"`
	DecidedBy     string              `json:"decided_by,omitempty"`
	DecidedAt     *time.Time          `json:"decided_at,omitempty"`
	Decision      string              `json:"decision,omitempty"`
	OverrideID    string              `json:"override_id,omitempty"`
	TaskID        string              `json:"task_id,omitempty"`
	History       []ScopeHistoryEntry `json:"history"`
}

// ScopeRunApplicability is the finalized applicability for one run (CL-RUN-03).
type ScopeRunApplicability struct {
	ID             string              `json:"id"`
	OrgID          string              `json:"org_id"`
	ScopeVersionID string              `json:"scope_version_id"`
	Period         string              `json:"period"`
	LocationIDs    []string            `json:"location_ids"`
	Included       []string            `json:"included"` // item keys
	Excluded       []ScopeRunExclusion `json:"excluded"`
	FormatIDs      []string            `json:"format_ids"`
	FinalizedBy    string              `json:"finalized_by"`
	FinalizedAt    time.Time           `json:"finalized_at"`
	Counts         map[string]int      `json:"counts"`
	Meta           map[string]string   `json:"meta,omitempty"`
}

// ScopeRunExclusion is one excluded row of a run.
type ScopeRunExclusion struct {
	ItemKey    string `json:"item_key"`
	Reason     string `json:"reason"`
	Notes      string `json:"notes"`
	EvidenceID string `json:"evidence_id,omitempty"`
}

// ---------- evidence ----------

// RecordEvidence is one stored version of an uploaded evidence file. Versions
// of the same subject share SubjectKey; Version increases from 1.
type RecordEvidence struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id"`
	SubjectType  string    `json:"subject_type"` // record | override | scope_request | task | return
	SubjectKey   string    `json:"subject_key"`
	LocationID   string    `json:"location_id,omitempty"`
	Version      int       `json:"version"`
	FileName     string    `json:"file_name"`
	ContentType  string    `json:"content_type"`
	Kind         string    `json:"kind"` // pdf | png | jpg | xlsx | docx
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
	EvidenceType string    `json:"evidence_type,omitempty"` // photograph | scan_copy | signed_policy | display_proof | licence | other
	Notes        string    `json:"notes,omitempty"`
	ValidUntil   string    `json:"valid_until,omitempty"` // YYYY-MM-DD (licences)
	ScanResult   string    `json:"scan_result"`           // clean
	UploadedBy   string    `json:"uploaded_by"`
	UploadedAt   time.Time `json:"uploaded_at"`
	Superseded   bool      `json:"superseded"`
}

// FinalPackLock marks a generated bundle as final. A locked pack is immutable: its
// ZIP hash is bound at lock time and re-checked on every read.
type FinalPackLock struct {
	BundleID    string    `json:"bundle_id"`
	OrgID       string    `json:"org_id"`
	ZipSHA256   string    `json:"zip_sha256"`
	ManifestSHA string    `json:"manifest_sha256"`
	PackKey     string    `json:"pack_key"`
	Version     int       `json:"version"`
	LockedBy    string    `json:"locked_by"`
	LockedName  string    `json:"locked_name,omitempty"`
	LockedAt    time.Time `json:"locked_at"`
	Comment     string    `json:"comment"`
}

// ---------- insights ----------

// InsightScoreConfig is one version of an org's compliance score configuration
// (ADM-SCORE-01).
type InsightScoreConfig struct {
	ID            string            `json:"id"`
	OrgID         string            `json:"org_id"`
	Version       int               `json:"version"`
	Start         int               `json:"start"`
	Deductions    map[string]int    `json:"deductions"`     // critical | high | medium | low → points per open finding
	SeverityMap   map[string]string `json:"severity_map"`   // engine severity → score severity
	StopRunCap    int               `json:"stop_run_cap"`   // max score while a blocking finding is unresolved
	CriticalCap   int               `json:"critical_cap"`   // max score while any critical finding is open
	OverdueReturn int               `json:"overdue_return"` // points per overdue return
	OverdueCap    int               `json:"overdue_cap"`    // max points for overdue returns
	MissingRecord int               `json:"missing_record"` // points per maintain-only record without evidence
	MissingCap    int               `json:"missing_cap"`    // max points for missing records
	Note          string            `json:"note,omitempty"`
	CreatedBy     string            `json:"created_by"`
	CreatedAt     time.Time         `json:"created_at"`
}

// InsightScoreFinding is one finding counted in a score snapshot.
type InsightScoreFinding struct {
	Key        string `json:"key"`
	Check      string `json:"check"`
	Severity   string `json:"severity"` // score severity: critical | high | medium | low
	EngineSev  string `json:"engine_severity"`
	Blocking   bool   `json:"blocking"`
	LocationID string `json:"location_id,omitempty"`
	Employee   string `json:"employee,omitempty"`
	Period     string `json:"period,omitempty"`
	Field      string `json:"field,omitempty"`
	Act        string `json:"act"`
	Domain     string `json:"domain"`
	RuleGroup  string `json:"rule_group"`
	Message    string `json:"message"`
	Remedy     string `json:"remedy,omitempty"`
	Rule       string `json:"rule,omitempty"`
}

// InsightScoreComponent is one line behind a score: what was deducted and why.
type InsightScoreComponent struct {
	Label  string `json:"label"`
	Kind   string `json:"kind"` // findings | overdue_returns | missing_records | cap
	Count  int    `json:"count"`
	Each   int    `json:"each"`
	Points int    `json:"points"` // deducted (positive)
	Note   string `json:"note,omitempty"`
}

// InsightScoreBreakdown is a score for one entity (company, location, act, domain).
type InsightScoreBreakdown struct {
	EntityType string                  `json:"entity_type"`
	EntityID   string                  `json:"entity_id"`
	EntityName string                  `json:"entity_name"`
	Score      int                     `json:"score"`
	Raw        int                     `json:"raw"`
	Critical   int                     `json:"open_critical"`
	High       int                     `json:"open_high"`
	Medium     int                     `json:"open_medium"`
	Low        int                     `json:"open_low"`
	CappedBy   string                  `json:"capped_by,omitempty"`
	Components []InsightScoreComponent `json:"components"`
}

// InsightScoreSnapshot is a stored score for one dataset period.
type InsightScoreSnapshot struct {
	ID             string                  `json:"id"`
	OrgID          string                  `json:"org_id"`
	DatasetID      string                  `json:"dataset_id"`
	Period         string                  `json:"period"`
	Tier           string                  `json:"tier"`
	ConfigID       string                  `json:"config_id"`
	ConfigVersion  int                     `json:"config_version"`
	Company        InsightScoreBreakdown   `json:"company"`
	Locations      []InsightScoreBreakdown `json:"locations"`
	Acts           []InsightScoreBreakdown `json:"acts"`
	Domains        []InsightScoreBreakdown `json:"domains"`
	Findings       []InsightScoreFinding   `json:"findings"`
	OverdueReturns []string                `json:"overdue_returns"`
	MissingRecords []string                `json:"missing_records"`
	ChecksRun      int                     `json:"checks_run"`
	ChecksPassed   int                     `json:"checks_passed"`
	LockedByTier   map[string]int          `json:"locked_by_tier"`
	Unchecked      []string                `json:"unchecked"`
	ComputedBy     string                  `json:"computed_by"`
	ComputedAt     time.Time               `json:"computed_at"`
}

// InsightAnomalyCategory is one configurable anomaly bucket (ADM-ANOM-01).
type InsightAnomalyCategory struct {
	Key       string  `json:"key"`
	Label     string  `json:"label"`
	Enabled   bool    `json:"enabled"`
	Severity  string  `json:"severity"` // high | medium | low (warnings, never failures)
	Threshold float64 `json:"threshold"`
	Unit      string  `json:"unit,omitempty"`
	Help      string  `json:"help,omitempty"`
}

// InsightAnomalyConfig is one version of an org's anomaly categories.
type InsightAnomalyConfig struct {
	ID         string                   `json:"id"`
	OrgID      string                   `json:"org_id"`
	Version    int                      `json:"version"`
	Categories []InsightAnomalyCategory `json:"categories"`
	Note       string                   `json:"note,omitempty"`
	CreatedBy  string                   `json:"created_by"`
	CreatedAt  time.Time                `json:"created_at"`
}

// InsightAnomalyRow is one impacted row of an anomaly.
type InsightAnomalyRow struct {
	Employee     string            `json:"emp_code"`
	EmployeeName string            `json:"employee_name"`
	LocationID   string            `json:"location_id"`
	LocationName string            `json:"location_name"`
	Period       string            `json:"period"`
	Fields       map[string]string `json:"fields"`
	RuleID       string            `json:"rule_id"`
}

// InsightAnomaly is one card of the variance report (a warning, never a failure).
type InsightAnomaly struct {
	Key          string              `json:"key"`
	Category     string              `json:"category"`
	Label        string              `json:"label"`
	Severity     string              `json:"severity"`
	Finding      string              `json:"what_we_found"`
	Fix          string              `json:"recommended_fix"`
	Source       string              `json:"source"` // engine_check | computed
	RuleID       string              `json:"rule_id"`
	Employees    int                 `json:"impacted_employees"`
	Locations    int                 `json:"impacted_locations"`
	Rows         []InsightAnomalyRow `json:"rows"`
	Acknowledged bool                `json:"acknowledged"`
	AckBy        string              `json:"ack_by,omitempty"`
	AckAt        *time.Time          `json:"ack_at,omitempty"`
	AckNote      string              `json:"ack_note,omitempty"`
}

// InsightAnomalyReport is a stored variance report for one dataset.
type InsightAnomalyReport struct {
	ID            string           `json:"id"`
	OrgID         string           `json:"org_id"`
	DatasetID     string           `json:"dataset_id"`
	Periods       []string         `json:"periods"`
	ConfigVersion int              `json:"config_version"`
	Anomalies     []InsightAnomaly `json:"anomalies"`
	NotChecked    []string         `json:"not_checked"`
	ComputedBy    string           `json:"computed_by"`
	ComputedAt    time.Time        `json:"computed_at"`
}

// ---------- tasks ----------

// WorkTaskLink is what a task is about.
type WorkTaskLink struct {
	Type  string `json:"type"` // finding | missing_fact | scope_request | return | anomaly | recommendation | record | override
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
}

// WorkTaskComment is one comment on a task.
type WorkTaskComment struct {
	ID     string    `json:"id"`
	By     string    `json:"by"`
	ByName string    `json:"by_name"`
	At     time.Time `json:"at"`
	Text   string    `json:"text"`
}

// WorkTask is one action item (CL-TASK-01..03).
type WorkTask struct {
	ID          string              `json:"id"`
	OrgID       string              `json:"org_id"`
	Title       string              `json:"title"`
	Type        string              `json:"type"`     // data_gap | mapping | template | audit_fix | return_evidence | scope | record_evidence | other
	Severity    string              `json:"severity"` // critical | high | medium | low
	Status      string              `json:"status"`   // new | in_progress | waiting | done
	LocationID  string              `json:"location_id,omitempty"`
	Period      string              `json:"period,omitempty"`
	RunID       string              `json:"run_id,omitempty"`
	Link        WorkTaskLink        `json:"link"`
	Checklist   []string            `json:"checklist,omitempty"`
	Summary     string              `json:"summary,omitempty"`
	OwnerID     string              `json:"owner_id"`
	OwnerName   string              `json:"owner_name"`
	DueDate     string              `json:"due_date"` // YYYY-MM-DD
	SLADays     int                 `json:"sla_days"`
	Escalation  int                 `json:"escalation_level"` // 0 none, 1 chaser sent, 2 escalated to admin
	Comments    []WorkTaskComment   `json:"comments"`
	Attachments []string            `json:"attachments"` // evidence ids
	CreatedBy   string              `json:"created_by"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
	DoneAt      *time.Time          `json:"done_at,omitempty"`
	History     []ScopeHistoryEntry `json:"history"`
}

// TaskChaser is an in-app reminder about a task (no email or SMS is ever sent).
type TaskChaser struct {
	ID      string     `json:"id"`
	OrgID   string     `json:"org_id"`
	TaskID  string     `json:"task_id"`
	UserID  string     `json:"user_id"`
	Level   int        `json:"level"`
	Kind    string     `json:"kind"` // due_soon | overdue | escalated
	Message string     `json:"message"`
	Day     string     `json:"day"` // YYYY-MM-DD: at most one chaser per task/user/kind/day
	At      time.Time  `json:"at"`
	ReadAt  *time.Time `json:"read_at,omitempty"`
}

// ---------- repository ----------

// scopeRepository is embedded in Repository (phase 2 workstream H).
type scopeRepository interface {
	PutScopeVersion(v ScopeVersion) error
	ScopeVersion(orgID, id string) (ScopeVersion, error)
	ListScopeVersions(orgID string) ([]ScopeVersion, error)

	PutScopeOverride(o ScopeOverride) error
	ScopeOverride(orgID, id string) (ScopeOverride, error)
	ListScopeOverrides(orgID string) ([]ScopeOverride, error)

	PutScopeRequest(c ScopeChangeRequest) error
	ScopeRequest(orgID, id string) (ScopeChangeRequest, error)
	ListScopeRequests(orgID string) ([]ScopeChangeRequest, error)
	// ListOpenScopeRequestsAll lists open requests across orgs for the
	// Karma ops queue (OPS-SCOPE-01, workstream C filters by grant).
	ListScopeRequestsAll(status string) ([]ScopeChangeRequest, error)

	PutScopeRunApplicability(r ScopeRunApplicability) error
	ScopeRunApplicability(orgID, id string) (ScopeRunApplicability, error)
	ListScopeRunApplicability(orgID string) ([]ScopeRunApplicability, error)

	PutRecordEvidence(e RecordEvidence) error
	RecordEvidence(orgID, id string) (RecordEvidence, error)
	ListRecordEvidence(orgID string) ([]RecordEvidence, error)

	// LockFinalPack stores a lock; ErrConflict when the bundle is already locked.
	LockFinalPack(l FinalPackLock) error
	FinalPackLock(orgID, bundleID string) (FinalPackLock, error)
	ListFinalPackLocks(orgID string) ([]FinalPackLock, error)

	PutInsightScoreConfig(c InsightScoreConfig) error
	ListInsightScoreConfigs(orgID string) ([]InsightScoreConfig, error)
	PutInsightScoreSnapshot(s InsightScoreSnapshot) error
	InsightScoreSnapshot(orgID, id string) (InsightScoreSnapshot, error)
	ListInsightScoreSnapshots(orgID string) ([]InsightScoreSnapshot, error)

	PutInsightAnomalyConfig(c InsightAnomalyConfig) error
	ListInsightAnomalyConfigs(orgID string) ([]InsightAnomalyConfig, error)
	PutInsightAnomalyReport(r InsightAnomalyReport) error
	InsightAnomalyReport(orgID, id string) (InsightAnomalyReport, error)
	ListInsightAnomalyReports(orgID string) ([]InsightAnomalyReport, error)
	UpdateInsightAnomalyReport(orgID, id string, fn func(*InsightAnomalyReport) error) (InsightAnomalyReport, error)

	PutWorkTask(t WorkTask) error
	WorkTask(orgID, id string) (WorkTask, error)
	ListWorkTasks(orgID string) ([]WorkTask, error)
	UpdateWorkTask(orgID, id string, fn func(*WorkTask) error) (WorkTask, error)

	// AddTaskChaser stores a chaser unless one with the same task/user/kind/day
	// exists (then it reports false).
	AddTaskChaser(c TaskChaser) (bool, error)
	ListTaskChasers(orgID string) ([]TaskChaser, error)
	MarkTaskChaserRead(orgID, userID, id string, at time.Time) error
}

type scopeState struct {
	Versions       map[string]ScopeVersion          `json:"versions"`
	Overrides      map[string]ScopeOverride         `json:"overrides"`
	Requests       map[string]ScopeChangeRequest    `json:"requests"`
	RunConfigs     map[string]ScopeRunApplicability `json:"run_configs"`
	RecordEvidence map[string]RecordEvidence        `json:"evidence"`
	Locks          map[string]FinalPackLock         `json:"locks"` // bundle id
	ScoreCfgs      map[string]InsightScoreConfig    `json:"score_configs"`
	Scores         map[string]InsightScoreSnapshot  `json:"scores"`
	AnomCfgs       map[string]InsightAnomalyConfig  `json:"anomaly_configs"`
	Anomalies      map[string]InsightAnomalyReport  `json:"anomaly_reports"`
	Tasks          map[string]WorkTask              `json:"tasks"`
	Chasers        map[string]TaskChaser            `json:"chasers"`
}

func (s *scopeState) init() {
	hInitMap(&s.Versions)
	hInitMap(&s.Overrides)
	hInitMap(&s.Requests)
	hInitMap(&s.RunConfigs)
	hInitMap(&s.RecordEvidence)
	hInitMap(&s.Locks)
	hInitMap(&s.ScoreCfgs)
	hInitMap(&s.Scores)
	hInitMap(&s.AnomCfgs)
	hInitMap(&s.Anomalies)
	hInitMap(&s.Tasks)
	hInitMap(&s.Chasers)
}

func hInitMap[K comparable, V any](m *map[K]V) {
	if *m == nil {
		*m = map[K]V{}
	}
}

// ---------- generic helpers ----------

type hOrgOwned interface{ hOrgOf() string }

func (v ScopeVersion) hOrgOf() string          { return v.OrgID }
func (v ScopeOverride) hOrgOf() string         { return v.OrgID }
func (v ScopeChangeRequest) hOrgOf() string    { return v.OrgID }
func (v ScopeRunApplicability) hOrgOf() string { return v.OrgID }
func (v RecordEvidence) hOrgOf() string        { return v.OrgID }
func (v FinalPackLock) hOrgOf() string         { return v.OrgID }
func (v InsightScoreConfig) hOrgOf() string    { return v.OrgID }
func (v InsightScoreSnapshot) hOrgOf() string  { return v.OrgID }
func (v InsightAnomalyConfig) hOrgOf() string  { return v.OrgID }
func (v InsightAnomalyReport) hOrgOf() string  { return v.OrgID }
func (v WorkTask) hOrgOf() string              { return v.OrgID }
func (v TaskChaser) hOrgOf() string            { return v.OrgID }

func hsGet[T hOrgOwned](f *FileStore, m func(*scopeState) map[string]T, orgID, id string) (T, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	v, ok := m(&f.st.Scope)[id]
	if !ok || v.hOrgOf() != orgID {
		var zero T
		return zero, ErrNotFound
	}
	return v, nil
}

func hsList[T hOrgOwned](f *FileStore, m func(*scopeState) map[string]T, orgID string, less func(a, b T) bool) []T {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []T{}
	for _, v := range m(&f.st.Scope) {
		if orgID == "*" || v.hOrgOf() == orgID {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return less(out[i], out[j]) })
	return out
}

func hsPut[T hOrgOwned](f *FileStore, m func(*scopeState) map[string]T, id string, v T) error {
	return f.mutate(func(st *fileState) (func(), error) {
		mm := m(&st.Scope)
		if old, ok := mm[id]; ok && old.hOrgOf() != v.hOrgOf() {
			return nil, ErrNotFound
		}
		u := restoreKey(mm, id)
		mm[id] = v
		return u, nil
	})
}

func hsUpdate[T hOrgOwned](f *FileStore, m func(*scopeState) map[string]T, orgID, id string, fn func(*T) error) (T, error) {
	var out T
	err := f.mutate(func(st *fileState) (func(), error) {
		mm := m(&st.Scope)
		v, ok := mm[id]
		if !ok || v.hOrgOf() != orgID {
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

var (
	hmVersions  = func(s *scopeState) map[string]ScopeVersion { return s.Versions }
	hmOverrides = func(s *scopeState) map[string]ScopeOverride { return s.Overrides }
	hmRequests  = func(s *scopeState) map[string]ScopeChangeRequest { return s.Requests }
	hmRunCfgs   = func(s *scopeState) map[string]ScopeRunApplicability { return s.RunConfigs }
	hmEvidence  = func(s *scopeState) map[string]RecordEvidence { return s.RecordEvidence }
	hmLocks     = func(s *scopeState) map[string]FinalPackLock { return s.Locks }
	hmScoreCfgs = func(s *scopeState) map[string]InsightScoreConfig { return s.ScoreCfgs }
	hmScores    = func(s *scopeState) map[string]InsightScoreSnapshot { return s.Scores }
	hmAnomCfgs  = func(s *scopeState) map[string]InsightAnomalyConfig { return s.AnomCfgs }
	hmAnomalies = func(s *scopeState) map[string]InsightAnomalyReport { return s.Anomalies }
	hmTasks     = func(s *scopeState) map[string]WorkTask { return s.Tasks }
	hmChasers   = func(s *scopeState) map[string]TaskChaser { return s.Chasers }
)

func (f *FileStore) PutScopeVersion(v ScopeVersion) error { return hsPut(f, hmVersions, v.ID, v) }
func (f *FileStore) ScopeVersion(orgID, id string) (ScopeVersion, error) {
	return hsGet(f, hmVersions, orgID, id)
}
func (f *FileStore) ListScopeVersions(orgID string) ([]ScopeVersion, error) {
	return hsList(f, hmVersions, orgID, func(a, b ScopeVersion) bool { return a.Version > b.Version }), nil
}

func (f *FileStore) PutScopeOverride(o ScopeOverride) error { return hsPut(f, hmOverrides, o.ID, o) }
func (f *FileStore) ScopeOverride(orgID, id string) (ScopeOverride, error) {
	return hsGet(f, hmOverrides, orgID, id)
}
func (f *FileStore) ListScopeOverrides(orgID string) ([]ScopeOverride, error) {
	return hsList(f, hmOverrides, orgID, func(a, b ScopeOverride) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}

func (f *FileStore) PutScopeRequest(c ScopeChangeRequest) error { return hsPut(f, hmRequests, c.ID, c) }
func (f *FileStore) ScopeRequest(orgID, id string) (ScopeChangeRequest, error) {
	return hsGet(f, hmRequests, orgID, id)
}
func (f *FileStore) ListScopeRequests(orgID string) ([]ScopeChangeRequest, error) {
	return hsList(f, hmRequests, orgID, func(a, b ScopeChangeRequest) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}
func (f *FileStore) ListScopeRequestsAll(status string) ([]ScopeChangeRequest, error) {
	all := hsList(f, hmRequests, "*", func(a, b ScopeChangeRequest) bool { return a.CreatedAt.Before(b.CreatedAt) })
	out := []ScopeChangeRequest{}
	for _, r := range all {
		if status == "" || r.Status == status {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *FileStore) PutScopeRunApplicability(r ScopeRunApplicability) error {
	return hsPut(f, hmRunCfgs, r.ID, r)
}
func (f *FileStore) ScopeRunApplicability(orgID, id string) (ScopeRunApplicability, error) {
	return hsGet(f, hmRunCfgs, orgID, id)
}
func (f *FileStore) ListScopeRunApplicability(orgID string) ([]ScopeRunApplicability, error) {
	return hsList(f, hmRunCfgs, orgID, func(a, b ScopeRunApplicability) bool { return a.FinalizedAt.After(b.FinalizedAt) }), nil
}

func (f *FileStore) PutRecordEvidence(e RecordEvidence) error { return hsPut(f, hmEvidence, e.ID, e) }
func (f *FileStore) RecordEvidence(orgID, id string) (RecordEvidence, error) {
	return hsGet(f, hmEvidence, orgID, id)
}
func (f *FileStore) ListRecordEvidence(orgID string) ([]RecordEvidence, error) {
	return hsList(f, hmEvidence, orgID, func(a, b RecordEvidence) bool {
		if a.SubjectKey != b.SubjectKey {
			return a.SubjectKey < b.SubjectKey
		}
		return a.Version > b.Version
	}), nil
}

func (f *FileStore) LockFinalPack(l FinalPackLock) error {
	return f.mutate(func(st *fileState) (func(), error) {
		if _, ok := st.Scope.Locks[l.BundleID]; ok {
			return nil, ErrConflict
		}
		u := restoreKey(st.Scope.Locks, l.BundleID)
		st.Scope.Locks[l.BundleID] = l
		return u, nil
	})
}
func (f *FileStore) FinalPackLock(orgID, bundleID string) (FinalPackLock, error) {
	return hsGet(f, hmLocks, orgID, bundleID)
}
func (f *FileStore) ListFinalPackLocks(orgID string) ([]FinalPackLock, error) {
	return hsList(f, hmLocks, orgID, func(a, b FinalPackLock) bool { return a.LockedAt.After(b.LockedAt) }), nil
}

func (f *FileStore) PutInsightScoreConfig(c InsightScoreConfig) error {
	return hsPut(f, hmScoreCfgs, c.ID, c)
}
func (f *FileStore) ListInsightScoreConfigs(orgID string) ([]InsightScoreConfig, error) {
	return hsList(f, hmScoreCfgs, orgID, func(a, b InsightScoreConfig) bool { return a.Version > b.Version }), nil
}
func (f *FileStore) PutInsightScoreSnapshot(s InsightScoreSnapshot) error {
	return hsPut(f, hmScores, s.ID, s)
}
func (f *FileStore) InsightScoreSnapshot(orgID, id string) (InsightScoreSnapshot, error) {
	return hsGet(f, hmScores, orgID, id)
}
func (f *FileStore) ListInsightScoreSnapshots(orgID string) ([]InsightScoreSnapshot, error) {
	return hsList(f, hmScores, orgID, func(a, b InsightScoreSnapshot) bool { return a.ComputedAt.After(b.ComputedAt) }), nil
}

func (f *FileStore) PutInsightAnomalyConfig(c InsightAnomalyConfig) error {
	return hsPut(f, hmAnomCfgs, c.ID, c)
}
func (f *FileStore) ListInsightAnomalyConfigs(orgID string) ([]InsightAnomalyConfig, error) {
	return hsList(f, hmAnomCfgs, orgID, func(a, b InsightAnomalyConfig) bool { return a.Version > b.Version }), nil
}
func (f *FileStore) PutInsightAnomalyReport(r InsightAnomalyReport) error {
	return hsPut(f, hmAnomalies, r.ID, r)
}
func (f *FileStore) InsightAnomalyReport(orgID, id string) (InsightAnomalyReport, error) {
	return hsGet(f, hmAnomalies, orgID, id)
}
func (f *FileStore) ListInsightAnomalyReports(orgID string) ([]InsightAnomalyReport, error) {
	return hsList(f, hmAnomalies, orgID, func(a, b InsightAnomalyReport) bool { return a.ComputedAt.After(b.ComputedAt) }), nil
}
func (f *FileStore) UpdateInsightAnomalyReport(orgID, id string, fn func(*InsightAnomalyReport) error) (InsightAnomalyReport, error) {
	return hsUpdate(f, hmAnomalies, orgID, id, fn)
}

func (f *FileStore) PutWorkTask(t WorkTask) error                { return hsPut(f, hmTasks, t.ID, t) }
func (f *FileStore) WorkTask(orgID, id string) (WorkTask, error) { return hsGet(f, hmTasks, orgID, id) }
func (f *FileStore) ListWorkTasks(orgID string) ([]WorkTask, error) {
	return hsList(f, hmTasks, orgID, func(a, b WorkTask) bool { return a.CreatedAt.After(b.CreatedAt) }), nil
}
func (f *FileStore) UpdateWorkTask(orgID, id string, fn func(*WorkTask) error) (WorkTask, error) {
	return hsUpdate(f, hmTasks, orgID, id, fn)
}

func (f *FileStore) AddTaskChaser(c TaskChaser) (bool, error) {
	added := false
	err := f.mutate(func(st *fileState) (func(), error) {
		for _, x := range st.Scope.Chasers {
			if x.OrgID == c.OrgID && x.TaskID == c.TaskID && x.UserID == c.UserID && x.Kind == c.Kind && x.Day == c.Day {
				return nil, errNoChange
			}
		}
		u := restoreKey(st.Scope.Chasers, c.ID)
		st.Scope.Chasers[c.ID] = c
		added = true
		return u, nil
	})
	if errors.Is(err, errNoChange) {
		return false, nil
	}
	return added, err
}
func (f *FileStore) ListTaskChasers(orgID string) ([]TaskChaser, error) {
	return hsList(f, hmChasers, orgID, func(a, b TaskChaser) bool { return a.At.After(b.At) }), nil
}
func (f *FileStore) MarkTaskChaserRead(orgID, userID, id string, at time.Time) error {
	_, err := hsUpdate(f, hmChasers, orgID, id, func(c *TaskChaser) error {
		if c.UserID != userID {
			return ErrNotFound
		}
		if c.ReadAt == nil {
			c.ReadAt = &at
		}
		return nil
	})
	return err
}

// ---------- evidence bytes ----------

// hEvidencePath is DataDir/evidence/<org>/<evidence id>.bin; both ids are
// validated so no caller-controlled text reaches the path.
func (s *Server) hEvidencePath(orgID, id string) (string, error) {
	if !validOrgID(orgID) || !validID(id) {
		return "", fmt.Errorf("platform: invalid evidence id")
	}
	return filepath.Join(filepath.Clean(s.cfg.DataDir), "evidence", orgID, id+".bin"), nil
}

func (s *Server) hPutEvidenceBytes(orgID, id string, data []byte) error {
	p, err := s.hEvidencePath(orgID, id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(p, data)
}

func (s *Server) hEvidenceBytes(e RecordEvidence) ([]byte, error) {
	p, err := s.hEvidencePath(e.OrgID, e.ID)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if sha256Hex(b) != e.SHA256 {
		return nil, fmt.Errorf("platform: evidence %s failed its integrity check", e.ID)
	}
	return b, nil
}
