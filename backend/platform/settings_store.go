// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Persistence of settings values and their change history (workstream K):
// one JSON document under DATA_DIR/settings/, read once and kept in memory
// because effective values are read on hot paths (every validation, upload
// and task). Handlers depend on settingsRepo only, so the PostgreSQL store
// can replace the file. The history is append-only: values are never edited
// in place; a rollback is a new change.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// SettingVersion is one value of one slot (scope + key). Value null means
// "inherit" (the override was removed). EffectiveFrom (YYYY-MM-DD) may lie
// in the future: the version is then scheduled.
type SettingVersion struct {
	ChangeID      string          `json:"change_id"`
	Value         json.RawMessage `json:"value"`
	EffectiveFrom string          `json:"effective_from"`
	At            time.Time       `json:"at"`
	By            string          `json:"by"`
}

// SettingChange is one requested change and what became of it.
type SettingChange struct {
	ID             string          `json:"id"`
	Key            string          `json:"key"`
	Scope          string          `json:"scope"`    // platform | environment | org
	ScopeID        string          `json:"scope_id"` // uat | prod | org id; "" for platform
	Action         string          `json:"action"`   // set | reset | rollback | import
	Old            json.RawMessage `json:"old"`      // slot value when requested (null = inherited)
	New            json.RawMessage `json:"new"`      // null = remove the override (inherit)
	EffectiveFrom  string          `json:"effective_from"`
	Reason         string          `json:"reason"`
	Note           string          `json:"decision_note,omitempty"`
	Decision       string          `json:"decision,omitempty"`
	Sensitive      bool            `json:"sensitive"`
	Status         string          `json:"status"` // applied | pending | rejected | withdrawn | stale
	RequestedBy    string          `json:"requested_by"`
	RequestedEmail string          `json:"requested_email"`
	RequestedOrg   string          `json:"requested_org"`
	RequestedAt    time.Time       `json:"requested_at"`
	DecidedBy      string          `json:"decided_by,omitempty"`
	DecidedEmail   string          `json:"decided_email,omitempty"`
	DecidedAt      *time.Time      `json:"decided_at,omitempty"`
	DecisionNote   string          `json:"review_note,omitempty"`
	BaseHash       string          `json:"base_hash"`
	RollbackOf     string          `json:"rollback_of,omitempty"`
}

type settingsDoc struct {
	Slots   map[string][]SettingVersion `json:"slots"` // slotID → versions, oldest first
	Changes []SettingChange             `json:"changes"`
}

type settingsRepo interface {
	read(fn func(d *settingsDoc))
	mutate(fn func(d *settingsDoc) error) error
}

type settingsFileStore struct {
	mu     sync.RWMutex
	path   string
	doc    settingsDoc
	loaded bool
	err    error
}

var settingsStores sync.Map // DataDir → *settingsFileStore

func (s *Server) settingsStore() settingsRepo {
	v, _ := settingsStores.LoadOrStore(s.cfg.DataDir, &settingsFileStore{path: filepath.Join(s.cfg.DataDir, "settings", "settings.json")})
	st := v.(*settingsFileStore)
	st.ensure()
	return st
}

func (f *settingsFileStore) ensure() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loaded {
		return
	}
	f.loaded = true
	f.doc = settingsDoc{Slots: map[string][]SettingVersion{}}
	b, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		err = json.Unmarshal(b, &f.doc)
	}
	if err != nil {
		f.err = fmt.Errorf("read settings: %w", err)
	}
	if f.doc.Slots == nil {
		f.doc.Slots = map[string][]SettingVersion{}
	}
}

func (f *settingsFileStore) read(fn func(d *settingsDoc)) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	fn(&f.doc)
}

// mutate applies fn to a copy and persists it; on any error nothing changes.
func (f *settingsFileStore) mutate(fn func(d *settingsDoc) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err // never overwrite a file that could not be read
	}
	raw, err := json.Marshal(f.doc)
	if err != nil {
		return err
	}
	var work settingsDoc
	if err := json.Unmarshal(raw, &work); err != nil {
		return err
	}
	if work.Slots == nil {
		work.Slots = map[string][]SettingVersion{}
	}
	if err := fn(&work); err != nil {
		return err
	}
	b, err := json.MarshalIndent(work, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	if err := writeFileAtomic(f.path, b); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	f.doc = work
	return nil
}

// ---------- slots and values ----------

func settingSlotID(scope, scopeID, key string) string { return scope + ":" + scopeID + "|" + key }

func settingInherit(v json.RawMessage) bool { return len(v) == 0 || string(v) == "null" }

// slotValue is the version in force on day (YYYY-MM-DD): the latest-recorded
// version whose effective date has come. ok is false when the slot inherits.
func slotValue(vs []SettingVersion, day string) (SettingVersion, bool) {
	for i := len(vs) - 1; i >= 0; i-- {
		if vs[i].EffectiveFrom == "" || vs[i].EffectiveFrom <= day {
			if settingInherit(vs[i].Value) {
				return vs[i], false
			}
			return vs[i], true
		}
	}
	return SettingVersion{}, false
}

// slotScheduled lists versions that take effect after day.
func slotScheduled(vs []SettingVersion, day string) []SettingVersion {
	out := []SettingVersion{}
	for _, v := range vs {
		if v.EffectiveFrom > day {
			out = append(out, v)
		}
	}
	return out
}

func settingHash(v json.RawMessage) string {
	if settingInherit(v) {
		v = json.RawMessage("null")
	}
	h := sha256.Sum256(v)
	return hex.EncodeToString(h[:8])
}
