// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Storage of the compliance alerts layer (phase 2 workstream N): reminder
// settings per org, each user's channel preferences, the idempotency log of
// reminders already produced, the email/WhatsApp outbox, calendar feed
// tokens (stored as sha256 only) and run history. Kept in its own file
// (DATA_DIR/alerts.json) behind a small interface so the phase 3
// PostgreSQL store can replace it without touching the handlers.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ReminderKindRule configures one reminder type.
type ReminderKindRule struct {
	Enabled bool     `json:"enabled"`
	Roles   []string `json:"roles"` // recipients by role id; empty = administrators
}

// ReminderSettings is an org's reminder configuration (versioned).
type ReminderSettings struct {
	OrgID             string                      `json:"org_id"`
	Version           int                         `json:"version"`
	LeadDays          []int                       `json:"lead_days"`           // e.g. 7, 3, 1, 0 (0 = due day)
	OverdueDaily      bool                        `json:"overdue_daily"`       // a reminder every day while overdue
	EscalateAfterDays int                         `json:"escalate_after_days"` // overdue days before escalation
	EscalateRoles     []string                    `json:"escalate_roles"`
	QuietStart        string                      `json:"quiet_start"` // HH:MM local; email and WhatsApp wait until it ends
	QuietEnd          string                      `json:"quiet_end"`
	Timezone          string                      `json:"timezone"`
	Channels          map[string]bool             `json:"channels"` // in_app | email | whatsapp: org opt-in
	Kinds             map[string]ReminderKindRule `json:"kinds"`
	RegisterDueDay    int                         `json:"register_due_day"`     // day of the month after the wage period
	PayrollUploadDay  int                         `json:"payroll_upload_day"`   // day of the month after the wage period
	LicenceLeadDays   int                         `json:"licence_lead_days"`    // first reminder before an expiry
	UpdatedBy         string                      `json:"updated_by,omitempty"` // user id
	UpdatedAt         time.Time                   `json:"updated_at"`
}

// ReminderPrefs is one user's channel opt-in.
type ReminderPrefs struct {
	OrgID     string          `json:"org_id"`
	UserID    string          `json:"user_id"`
	Email     bool            `json:"email"`
	WhatsApp  bool            `json:"whatsapp"`
	Phone     string          `json:"phone,omitempty"` // E.164; shown masked
	Language  string          `json:"language"`        // en | hi
	OptOut    map[string]bool `json:"opt_out"`         // reminder kinds the user turned off
	UpdatedAt time.Time       `json:"updated_at"`
}

// SentReminder is the idempotency record: one per item, recipient, stage,
// channel and day.
type SentReminder struct {
	Key     string    `json:"key"`
	OrgID   string    `json:"org_id"`
	ItemID  string    `json:"item_id"`
	UserID  string    `json:"user_id"`
	Kind    string    `json:"kind"`
	Stage   string    `json:"stage"`
	Channel string    `json:"channel"`
	Day     string    `json:"day"`
	Title   string    `json:"title"`
	At      time.Time `json:"at"`
}

// OutboxMessage is a rendered email or WhatsApp message.
type OutboxMessage struct {
	ID          string            `json:"id"`
	OrgID       string            `json:"org_id"`
	Channel     string            `json:"channel"` // email | whatsapp
	MessageType string            `json:"message_type"`
	Template    string            `json:"template"` // WhatsApp pre-approved template name or email template id
	Language    string            `json:"language"`
	ToUserID    string            `json:"to_user_id"`
	ToName      string            `json:"to_name"`
	ToMasked    string            `json:"to_masked"`
	Subject     string            `json:"subject,omitempty"`
	Body        string            `json:"body"`
	Variables   []string          `json:"variables,omitempty"` // WhatsApp template body variables, in order
	Meta        map[string]string `json:"meta,omitempty"`
	Status      string            `json:"status"` // not_sent_channel_not_configured | sent | failed
	StatusLabel string            `json:"status_label"`
	ProviderID  string            `json:"provider_id,omitempty"`
	Error       string            `json:"error,omitempty"`
	ItemID      string            `json:"item_id"`
	Stage       string            `json:"stage"`
	CreatedAt   time.Time         `json:"created_at"`
}

// ICSToken is a revocable calendar feed token (only its hash is stored).
type ICSToken struct {
	Hash      string     `json:"hash"`
	OrgID     string     `json:"org_id"`
	UserID    string     `json:"user_id"`
	Hint      string     `json:"hint"` // last 4 characters, for display
	CreatedAt time.Time  `json:"created_at"`
	LastUsed  *time.Time `json:"last_used,omitempty"`
}

// ReminderRun is one evaluation of an org's rules.
type ReminderRun struct {
	ID       string         `json:"id"`
	OrgID    string         `json:"org_id"`
	By       string         `json:"by"` // user id or "scheduler"
	At       time.Time      `json:"at"`
	Counts   map[string]int `json:"counts"`
	Deferred int            `json:"deferred_quiet_hours"`
}

type alertsState struct {
	Version   int                         `json:"version"`
	Settings  map[string]ReminderSettings `json:"settings"`
	Prefs     map[string]ReminderPrefs    `json:"prefs"` // org|user
	Sent      map[string]SentReminder     `json:"sent"`
	Outbox    map[string]OutboxMessage    `json:"outbox"`
	Tokens    map[string]ICSToken         `json:"ics_tokens"` // hash
	Runs      []ReminderRun               `json:"runs"`
	Templates map[string]storedLetter     `json:"templates,omitempty"` // orgID|letterID -> saved wording
}

// alertsRepo is the storage port of the alerts layer.
type alertsRepo interface {
	read(fn func(st *alertsState))
	mutate(fn func(st *alertsState) error) error
}

type alertsFileStore struct {
	mu   sync.RWMutex
	path string
	st   alertsState
}

const (
	alertsOutboxPerOrg = 2000
	alertsRunsPerOrg   = 50
	alertsSentKeepDays = 120
)

func openAlertsStore(dir string) (*alertsFileStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("alerts store dir: %w", err)
	}
	a := &alertsFileStore{path: filepath.Join(dir, "alerts.json")}
	b, err := os.ReadFile(a.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &a.st); err != nil {
			return nil, fmt.Errorf("platform: corrupt %s: %w", a.path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		a.st.Version = 1
	default:
		return nil, fmt.Errorf("read alerts store: %w", err)
	}
	hInitMap(&a.st.Settings)
	hInitMap(&a.st.Prefs)
	hInitMap(&a.st.Sent)
	hInitMap(&a.st.Outbox)
	hInitMap(&a.st.Tokens)
	hInitMap(&a.st.Templates)
	return a, nil
}

func (a *alertsFileStore) read(fn func(st *alertsState)) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	fn(&a.st)
}

// mutate applies fn and persists; on a failed write the previous state is
// restored so memory and disk never disagree.
func (a *alertsFileStore) mutate(fn func(st *alertsState) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	before, err := json.Marshal(&a.st)
	if err != nil {
		return err
	}
	if err := fn(&a.st); err != nil {
		return err
	}
	b, err := json.Marshal(&a.st)
	if err == nil {
		err = writeFileAtomic(a.path, b)
	}
	if err != nil {
		var old alertsState
		if json.Unmarshal(before, &old) == nil {
			a.st = old
		}
		return fmt.Errorf("persist alerts store: %w", err)
	}
	return nil
}

// alertsPrune keeps the outbox, runs and idempotency log bounded.
func alertsPrune(st *alertsState, orgID string, now time.Time) {
	cut := now.AddDate(0, 0, -alertsSentKeepDays)
	for k, v := range st.Sent {
		if v.At.Before(cut) {
			delete(st.Sent, k)
		}
	}
	var mine []OutboxMessage
	for _, m := range st.Outbox {
		if m.OrgID == orgID {
			mine = append(mine, m)
		}
	}
	if len(mine) > alertsOutboxPerOrg {
		sort.Slice(mine, func(i, j int) bool { return mine[i].CreatedAt.After(mine[j].CreatedAt) })
		for _, m := range mine[alertsOutboxPerOrg:] {
			delete(st.Outbox, m.ID)
		}
	}
	n := 0
	for i := len(st.Runs) - 1; i >= 0; i-- {
		if st.Runs[i].OrgID == orgID {
			n++
			if n > alertsRunsPerOrg {
				st.Runs = append(st.Runs[:i], st.Runs[i+1:]...)
			}
		}
	}
}

func alertsPrefKey(orgID, userID string) string { return orgID + "|" + userID }

// alertsHolder is the Server's alerts runtime: the lazily opened store,
// the channel adapters and the optional background scheduler.
type alertsHolder struct {
	once  sync.Once
	store alertsRepo
	pg    *alertsPg
	err   error

	mu        sync.Mutex
	notifiers map[string]Notifier // email | whatsapp (in-app is built in)
	quit      chan struct{}
	wg        sync.WaitGroup
	stopOnce  sync.Once
}

// alertsStore returns the alerts store of one tenant. With Postgres each
// tenant has its own row (RLS); the file store keeps every org in one file.
func (s *Server) alertsStore(orgID string) (alertsRepo, error) {
	h := &s.alerts
	h.once.Do(func() {
		if pool := s.tenantDocPool(); pool != nil { // Phase 2 step 2: shared by every replica
			h.pg = newAlertsPg(pool, s.cfg.DataDir)
			return
		}
		st, err := openAlertsStore(s.cfg.DataDir)
		h.store, h.err = st, err
	})
	if h.pg != nil {
		return h.pg.forTenant(orgID), nil
	}
	return h.store, h.err
}

// alertsTokenOrg resolves an ICS token hash to its tenant before any tenant
// is known ("" with the file store, which holds every org).
func (s *Server) alertsTokenOrg(hash string) string {
	if _, err := s.alertsStore(""); err != nil || s.alerts.pg == nil {
		return ""
	}
	return s.alerts.pg.tokenTenant(hash)
}
