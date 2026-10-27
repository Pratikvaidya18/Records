// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Document Review service (workstream DR): storage and settings.
//
// The state is a section of the platform state (drPlatformStore): on files
// it is in platform.json, on PostgreSQL one row per entity with its org_id
// under the platform store's row-level security. File bytes use workstream H's evidence store
// (sha256 integrity check on every read). Round limits, the figures
// tolerance and the classifier's confidence floor are entries of workstream
// K's settings registry, never constants of the checks.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"

	"interim-registers/docreview"
)

// DRDocument is one uploaded version of a document.
type DRDocument struct {
	ID           string                `json:"id"`
	OrgID        string                `json:"org_id"`
	SubmissionID string                `json:"submission_id"`
	Label        string                `json:"label,omitempty"` // the uploader's checklist item key
	FileName     string                `json:"file_name"`
	FileKind     string                `json:"file_kind"`
	ContentType  string                `json:"content_type"`
	Size         int64                 `json:"size"`
	SHA256       string                `json:"sha256"`
	Version      int                   `json:"version"`
	Fields       map[string]string     `json:"fields,omitempty"`
	Suggestion   *docreview.Suggestion `json:"suggestion,omitempty"`
	UploadedBy   string                `json:"uploaded_by"`
	UploadedVia  string                `json:"uploaded_via"` // api | myspace
	UploadedAt   time.Time             `json:"uploaded_at"`
	Superseded   bool                  `json:"superseded"`
}

// DRRound is one review pass, kept for the history.
type DRRound struct {
	N              int                             `json:"n"`
	At             time.Time                       `json:"at"`
	By             string                          `json:"by"`
	Assignments    []docreview.Assignment          `json:"assignments"`
	Docs           map[string]*docreview.DocResult `json:"documents"`
	Reconciliation docreview.Reconciliation        `json:"reconciliation"`
	Figures        docreview.Figures               `json:"figures"`
	Validation     *docreview.Validation           `json:"validation,omitempty"`
	Events         []docreview.Event               `json:"events"`
	States         map[string]docreview.ItemState  `json:"states"`
}

// DRTrailEntry is one line of a submission's audit trail. Each line holds
// the sha256 of the previous one, so a changed or removed line shows.
type DRTrailEntry struct {
	Seq     int       `json:"seq"`
	At      time.Time `json:"at"`
	Actor   string    `json:"actor"`
	Kind    string    `json:"kind"`
	ItemKey string    `json:"item_key,omitempty"`
	Detail  string    `json:"detail"`
	Prev    string    `json:"prev"`
}

func (e DRTrailEntry) hash() string {
	b, _ := json.Marshal(e)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// DRParticipant is a user who may answer the review in MySpace.
type DRParticipant struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Guest  bool   `json:"guest,omitempty"` // invited for this submission only
}

// DRSubmission is one set of documents reviewed against a checklist.
type DRSubmission struct {
	ID           string               `json:"id"`
	OrgID        string               `json:"org_id"`
	AccountID    string               `json:"account_id,omitempty"`
	Module       string               `json:"module"`
	ExternalRef  string               `json:"external_ref,omitempty"`
	Title        string               `json:"title"`
	Period       string               `json:"period,omitempty"`
	State        string               `json:"state,omitempty"` // Indian state, for validation
	Tier         string               `json:"tier"`
	Items        []docreview.Item     `json:"checklist"`
	Roster       []docreview.Employee `json:"roster,omitempty"`
	Participants []DRParticipant      `json:"participants"`
	AuditorID    string               `json:"auditor_user_id,omitempty"`
	CallbackURL  string               `json:"callback_url,omitempty"`
	// CallbackSecret is the calling account's webhook secret, kept to sign
	// the submission's events (never returned by the API).
	CallbackSecret string                         `json:"callback_secret,omitempty"`
	Round          int                            `json:"round"`
	States         map[string]docreview.ItemState `json:"states"`
	Rounds         []DRRound                      `json:"rounds"`
	Status         docreview.Status               `json:"status"`
	Busy           bool                           `json:"busy"`
	Trail          []DRTrailEntry                 `json:"trail"`
	CreatedBy      string                         `json:"created_by"`
	CreatedAt      time.Time                      `json:"created_at"`
	UpdatedAt      time.Time                      `json:"updated_at"`
}

// trail appends an entry to the submission's chained audit trail.
func (sub *DRSubmission) trail(at time.Time, actor, kind, item, detail string) {
	prev := "genesis:" + sub.ID
	if n := len(sub.Trail); n > 0 {
		prev = sub.Trail[n-1].hash()
	}
	sub.Trail = append(sub.Trail, DRTrailEntry{Seq: len(sub.Trail) + 1, At: at, Actor: actor, Kind: kind, ItemKey: item, Detail: truncate(detail, 2000), Prev: prev})
}

// drVerifyTrail reports the first broken line (0 = intact).
func drVerifyTrail(sub DRSubmission) int {
	prev := "genesis:" + sub.ID
	for i, e := range sub.Trail {
		if e.Prev != prev || e.Seq != i+1 {
			return i + 1
		}
		prev = e.hash()
	}
	return 0
}

// DRJob is an asynchronous review pass.
type DRJob struct {
	ID           string     `json:"id"`
	OrgID        string     `json:"org_id"`
	SubmissionID string     `json:"submission_id"`
	Status       string     `json:"status"` // queued | running | done | failed
	Round        int        `json:"round,omitempty"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

// DRDelivery is one webhook callback and its attempts.
type DRDelivery struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id"`
	SubmissionID string    `json:"submission_id"`
	Event        string    `json:"event"`
	Target       string    `json:"target"`
	Status       string    `json:"status"` // pending | delivered | failed
	Attempts     int       `json:"attempts"`
	LastError    string    `json:"last_error,omitempty"`
	LastStatus   int       `json:"last_status,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type drState struct {
	Version     int                     `json:"version"`
	Submissions map[string]DRSubmission `json:"submissions"`
	Documents   map[string]DRDocument   `json:"documents"`
	Jobs        map[string]DRJob        `json:"jobs"`
	Deliveries  map[string]DRDelivery   `json:"deliveries"`
}

func (x *drState) init() {
	hInitMap(&x.Submissions)
	hInitMap(&x.Documents)
	hInitMap(&x.Jobs)
	hInitMap(&x.Deliveries)
	if x.Version == 0 {
		x.Version = 1
	}
}

// drRepo is the storage port of the document review layer.
type drRepo interface {
	read(fn func(st *drState))
	mutate(fn func(st *drState) error) error
}

// drPlatformStore keeps the document review state in the platform state
// (fileState.DR, key "docreview"): in platform.json on files, and on
// PostgreSQL (RECORDS_STORE=postgres) as one entity row per submission,
// document, job and delivery, each carrying its org_id, so the platform
// store's row-level security applies per tenant. A mutation is one
// transaction of the changed rows, as for every other section.
type drPlatformStore struct{ f *FileStore }

func (d drPlatformStore) read(fn func(st *drState)) {
	d.f.mu.RLock()
	defer d.f.mu.RUnlock()
	fn(&d.f.st.DR)
}

// mutate applies fn; a failed fn or write restores the previous maps.
// fn must not call the repository (the store's lock is held).
func (d drPlatformStore) mutate(fn func(st *drState) error) error {
	return d.f.mutate(func(st *fileState) (func(), error) {
		before := drState{Version: st.DR.Version, Submissions: maps.Clone(st.DR.Submissions), Documents: maps.Clone(st.DR.Documents),
			Jobs: maps.Clone(st.DR.Jobs), Deliveries: maps.Clone(st.DR.Deliveries)}
		if err := fn(&st.DR); err != nil {
			st.DR = before
			return nil, err
		}
		return func() { st.DR = before }, nil
	})
}

// drLegacyFile is where the first release kept the state (one JSON file);
// it is imported once into the platform state and then removed.
const drLegacyFile = "docreview.json"

func (s *Server) drImportLegacy(st drRepo) error {
	path := filepath.Join(s.cfg.DataDir, drLegacyFile)
	b, err := readDoc(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var old drState
	if err := json.Unmarshal(b, &old); err != nil {
		return fmt.Errorf("platform: corrupt %s: %w", path, err)
	}
	err = st.mutate(func(x *drState) error {
		for k, v := range old.Submissions {
			if _, ok := x.Submissions[k]; !ok {
				x.Submissions[k] = v
			}
		}
		for k, v := range old.Documents {
			if _, ok := x.Documents[k]; !ok {
				x.Documents[k] = v
			}
		}
		for k, v := range old.Deliveries {
			if _, ok := x.Deliveries[k]; !ok {
				x.Deliveries[k] = v
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return removeDoc(path)
}

// drHolder is the Server's lazily opened store, job pool and the
// in-process callbacks of Records' own modules.
type drHolder struct {
	once     sync.Once
	store    drRepo
	err      error
	sem      chan struct{}
	wg       sync.WaitGroup
	mu       sync.Mutex
	stopped  bool
	internal map[string]func(orgID string, payload []byte) // "internal:<module>" callback targets
	ai       DRClassifier                                  // the AI service's classifier (nil = rules only)
}

func (s *Server) drStore() (drRepo, error) {
	h := &s.dr
	h.once.Do(func() {
		h.sem = make(chan struct{}, 2)
		f, ok := s.repo.(*FileStore)
		if !ok {
			h.err = errors.New("platform: document review needs the platform store")
			return
		}
		h.store = drPlatformStore{f: f}
		h.err = s.drImportLegacy(h.store)
	})
	return h.store, h.err
}

// stopDocReview waits for running review passes and callbacks.
func (s *Server) stopDocReview() {
	s.dr.mu.Lock()
	s.dr.stopped = true
	s.dr.mu.Unlock()
	s.dr.wg.Wait()
}

// drGo runs fn in the background unless the server is closing.
func (s *Server) drGo(fn func()) bool {
	s.dr.mu.Lock()
	defer s.dr.mu.Unlock()
	if s.dr.stopped {
		return false
	}
	s.dr.wg.Add(1)
	go func() {
		defer s.dr.wg.Done()
		fn()
	}()
	return true
}

// ---------- settings (K's registry) ----------

const drSettingsArea = "Document review"

func drSettingDefs() []settingDef {
	read := "platform/docreview.go drRunRound (every review pass, all modules)"
	rounds := func(key, label, desc string) settingDef {
		return settingDef{Key: key, Area: drSettingsArea, Label: label, Description: desc, Kind: settingKindEditable, Class: "org_preference", Type: "int", Unit: "rounds",
			Min: 1, Max: 10, Default: func() any { return 3 }, Cap: settingsEditCap, OrgCap: "docreview.manage", Scopes: settingsAllScopes, ReadBy: read}
	}
	return []settingDef{
		rounds("docreview.max_rounds_completeness", "Rounds for missing documents",
			"Review rounds a submitter has to supply every required document. After the last round a document still missing is recorded as missing and the submission is non-compliant."),
		rounds("docreview.max_rounds_format", "Rounds for the prescribed format",
			"Review rounds a document has to come in the prescribed format. After the last round a non-conforming document goes to a human auditor as a task."),
		rounds("docreview.max_rounds_content", "Rounds for complete content",
			"Review rounds a document has to be completed. After the last round it is accepted as submitted and marked non-compliant where required content is missing."),
		{Key: "docreview.figure_tolerance_inr", Area: drSettingsArea, Label: "Tolerance for matching figures",
			Description: "Largest difference in rupees accepted between the PF or ESI deductions on the wage register and the ECR or ESIC file, in total and per employee.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "INR", Min: 0, Max: 100000,
			Default: func() any { return 1 }, Cap: settingsEditCap, OrgCap: "docreview.manage", Scopes: settingsAllScopes, ReadBy: read},
		{Key: "docreview.classifier_min_confidence", Area: drSettingsArea, Label: "Confidence needed to place an unlabelled document",
			Description: "A document the uploader did not label is placed on a checklist item only when the classifier (rules or AI) is at least this confident (percent). The uploader's own label always wins; the classifier only suggests.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "%", Min: 50, Max: 100,
			Default: func() any { return 70 }, Cap: settingsEditCap, OrgCap: "docreview.manage", Scopes: settingsAllScopes, ReadBy: read},
	}
}

func init() {
	settingDefs = append(settingDefs, drSettingDefs()...)
	for i := range settingDefs {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
}

// drPolicy is the review policy in force for an organisation.
type drPolicy struct {
	Limits    docreview.Limits
	Tolerance int64 // paise
	MinConf   float64
}

func (s *Server) drPolicyFor(orgID string) drPolicy {
	p := drPolicy{Limits: docreview.Limits{Completeness: s.settingInt(orgID, "docreview.max_rounds_completeness"),
		Format: s.settingInt(orgID, "docreview.max_rounds_format"), Content: s.settingInt(orgID, "docreview.max_rounds_content")},
		Tolerance: int64(s.settingInt(orgID, "docreview.figure_tolerance_inr")) * 100,
		MinConf:   float64(s.settingInt(orgID, "docreview.classifier_min_confidence")) / 100}
	for _, n := range []*int{&p.Limits.Completeness, &p.Limits.Format, &p.Limits.Content} {
		if *n < 1 {
			*n = 3
		}
	}
	if p.MinConf <= 0 {
		p.MinConf = 0.7
	}
	return p
}
