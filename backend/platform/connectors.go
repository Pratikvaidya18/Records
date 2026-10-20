// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Connector framework (workstream I, decision D-021). Two kinds share it:
//
//	hrms    HRMS / payroll sources that Records pulls employees, attendance
//	        and payroll from (connectors_hrms.go, connectors_vendors.go). A
//	        pull goes through the same mapping and upload parser as a file
//	        upload and becomes a dataset version (connectors_intake.go).
//	module  sister ComplyMgmt.ai products that own a need Records meets
//	        (inspections and licences on the experience platform, challans
//	        in Payroll Compliance, restructuring on wages.complymgmt.ai):
//	        an entitlement check, a signed hand-off or a subscribe prompt
//	        (connectors_modules.go, connectors_wages.go).
//
// Configuration is per organisation. Secrets are never stored: a config
// holds only references ("env:RECORDS_CONN_<ORGTAG>_<NAME>" or
// "setting:connectors.<name>") that are resolved when a call is made. The
// env reference must carry the organisation's own tag so one tenant cannot
// point its connector at another tenant's (or the platform's) secret.
//
// Routes (all /api/v2, capability-checked, audited by E's middleware):
//
//	GET    /connectors                      catalogue with this org's status
//	GET    /connectors/{id}                 schema, config, status, history
//	PUT    /connectors/{id}/config          create or update (connector.manage)
//	DELETE /connectors/{id}/config          remove (connector.manage)
//	POST   /connectors/{id}/test            test connection (connector.manage)
//	POST   /connectors/{id}/sync            sync now (connector.manage)
//	GET    /connectors/{id}/syncs           sync history

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Connector is one source or sister module Records can be connected to.
type Connector interface {
	ID() string
	Kind() string // hrms | module
	Info() ConnectorInfo
	// Schema lists the settings an organisation fills in. Fields of kind
	// secret_ref take a reference, never a value.
	Schema() []ConnField
	// Test checks configuration and reachability without changing anything.
	Test(ctx context.Context, rc *connRun) ConnTestResult
}

// hrmsConnector is a Connector that can pull records.
type hrmsConnector interface {
	Connector
	// Resources this adapter can pull (employees, attendance, payroll).
	Resources() []string
	// Pull fetches the records of one resource changed after cursor. It
	// returns every page or an error; a partial pull is never returned.
	Pull(ctx context.Context, rc *connRun, resource, cursor string) (ConnPull, error)
	// DefaultFieldMap is the per-connector mapping template: source field →
	// Records input field, per resource.
	DefaultFieldMap() map[string]map[string]string
}

// ConnectorInfo describes a connector in the catalogue.
type ConnectorInfo struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Vendor      string   `json:"vendor,omitempty"`
	Category    string   `json:"category"` // generic | vendor | module
	Status      string   `json:"status"`   // available | shell | design_stub
	StatusLabel string   `json:"status_label"`
	Summary     string   `json:"summary"`
	Docs        string   `json:"docs,omitempty"`
	Endpoints   []ConnEP `json:"endpoints,omitempty"`
	Notes       []string `json:"notes,omitempty"`
}

// ConnEP is one expected vendor endpoint and how sure Records is of it.
type ConnEP struct {
	Resource   string `json:"resource"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	DocsStatus string `json:"docs_status"` // public_docs_unverified | needs_vendor_api_spec
	Note       string `json:"note,omitempty"`
}

// ConnField is one configuration field.
type ConnField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"` // text | url | secret_ref | select | path | json
	Required bool     `json:"required"`
	Help     string   `json:"help,omitempty"`
	Options  []string `json:"options,omitempty"`
	Default  string   `json:"default,omitempty"`
}

// ConnTestResult is the outcome of a connection test.
type ConnTestResult struct {
	OK      bool     `json:"ok"`
	Status  string   `json:"status"` // ok | not_configured | failed | design_stub | needs_vendor_api_spec
	Message string   `json:"message"`
	Checks  []string `json:"checks,omitempty"`
}

// ConnRecord is one pulled record: flat field → value strings.
type ConnRecord map[string]string

// ConnPull is the complete result of pulling one resource.
type ConnPull struct {
	Records  []ConnRecord
	Reported int    // the source's own total when it states one, else -1
	Pages    int    // pages fetched
	Cursor   string // the cursor to store once the sync has committed
	Retries  int
	Notes    []string
}

// ConnectorConfig is an organisation's configuration of one connector.
type ConnectorConfig struct {
	OrgID       string            `json:"org_id"`
	ConnectorID string            `json:"connector_id"`
	Name        string            `json:"name"`
	Enabled     bool              `json:"enabled"`
	Settings    map[string]string `json:"settings"`
	SecretRefs  map[string]string `json:"secret_refs"` // key → env:… | setting:… (never a value)
	Scopes      []string          `json:"scopes"`      // resources to pull
	Schedule    string            `json:"schedule"`    // off | hourly | daily | weekly
	// MappingTemplateID uses a saved mapping template (RUN06) instead of the
	// connector's default field map; FieldMap overrides single fields.
	MappingTemplateID string                       `json:"mapping_template_id,omitempty"`
	FieldMap          map[string]map[string]string `json:"field_map,omitempty"`
	Defaults          map[string]string            `json:"defaults,omitempty"` // period, location_name
	Cursors           map[string]string            `json:"cursors,omitempty"`
	// RecordHashes keys sha256(resource|record key) → sha256(record): the
	// idempotency ledger. Neither side holds a readable identifier.
	RecordHashes map[string]string `json:"record_hashes,omitempty"`
	DatasetID    string            `json:"dataset_id,omitempty"` // latest dataset version produced
	Health       ConnHealth        `json:"health"`
	LastSyncID   string            `json:"last_sync_id,omitempty"`
	NextSyncAt   *time.Time        `json:"next_sync_at,omitempty"`
	Version      int               `json:"version"`
	UpdatedBy    string            `json:"updated_by"`
	UpdatedAt    time.Time         `json:"updated_at"`
	CreatedAt    time.Time         `json:"created_at"`
}

// ConnHealth is the last known state of a configured connector.
type ConnHealth struct {
	Status  string     `json:"status"` // never | ok | error | not_configured
	Message string     `json:"message,omitempty"`
	At      *time.Time `json:"at,omitempty"`
}

// ConnResourceCount reconciles one resource of a sync.
type ConnResourceCount struct {
	Reported  int `json:"reported"` // the source's total; -1 when it states none
	Fetched   int `json:"fetched"`
	Unchanged int `json:"unchanged"`
	Changed   int `json:"changed"`
	Accepted  int `json:"accepted"`
	Rejected  int `json:"rejected"`
	Pages     int `json:"pages"`
	Retries   int `json:"retries"`
}

// ConnectorSync is one sync run.
type ConnectorSync struct {
	ID              string                       `json:"id"`
	OrgID           string                       `json:"org_id"`
	ConnectorID     string                       `json:"connector_id"`
	Trigger         string                       `json:"trigger"` // manual | schedule
	By              string                       `json:"by"`      // user id or "scheduler"
	StartedAt       time.Time                    `json:"started_at"`
	FinishedAt      *time.Time                   `json:"finished_at,omitempty"`
	Status          string                       `json:"status"` // succeeded | no_changes | failed
	Resources       map[string]ConnResourceCount `json:"resources"`
	Reconciled      bool                         `json:"reconciled"`
	Reconciliation  []string                     `json:"reconciliation,omitempty"`
	DatasetID       string                       `json:"dataset_id,omitempty"`
	ParentDatasetID string                       `json:"parent_dataset_id,omitempty"`
	Provenance      string                       `json:"provenance,omitempty"`
	Validation      *ConnValidation              `json:"validation,omitempty"`
	Readiness       *ConnReadiness               `json:"readiness,omitempty"`
	Errors          []uploadError                `json:"errors,omitempty"`
	Error           string                       `json:"error,omitempty"`
	CursorsBefore   map[string]string            `json:"cursors_before,omitempty"`
	CursorsAfter    map[string]string            `json:"cursors_after,omitempty"`
}

// ConnValidation summarises the validation run triggered by a sync.
type ConnValidation struct {
	Tier     string `json:"tier"`
	Findings int    `json:"findings"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
	Blocked  bool   `json:"run_blocked"`
}

// ConnReadiness summarises the readiness check against the scope (T).
type ConnReadiness struct {
	Forms    int    `json:"forms"`
	Ready    int    `json:"ready"`
	NotReady int    `json:"not_ready"`
	Note     string `json:"note,omitempty"`
}

// ---------- registry ----------

var (
	connRegistryMu sync.RWMutex
	connRegistry   = map[string]Connector{}
)

func registerConnector(c Connector) {
	connRegistryMu.Lock()
	defer connRegistryMu.Unlock()
	connRegistry[c.ID()] = c
}

func connectorByID(id string) (Connector, bool) {
	connRegistryMu.RLock()
	defer connRegistryMu.RUnlock()
	c, ok := connRegistry[id]
	return c, ok
}

func connectorList() []Connector {
	connRegistryMu.RLock()
	defer connRegistryMu.RUnlock()
	out := make([]Connector, 0, len(connRegistry))
	for _, c := range connRegistry {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Info(), out[j].Info()
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Category != b.Category {
			return connCategoryRank[a.Category] < connCategoryRank[b.Category]
		}
		return a.Name < b.Name
	})
	return out
}

var connCategoryRank = map[string]int{"generic": 0, "vendor": 1, "module": 2}

// ---------- storage ----------

type connectorsState struct {
	Version int                        `json:"version"`
	Configs map[string]ConnectorConfig `json:"configs"` // org|connector
	Syncs   map[string][]ConnectorSync `json:"syncs"`   // org|connector, newest last
	// Module subscriptions recorded by the platform billing administrator
	// (local plan data until the platform entitlement API is configured).
	Subscriptions map[string]ModuleSubscription `json:"subscriptions"` // org|module
	// Wage restructuring token maps: opaque row token → employee and
	// location, per proposal snapshot (never sent to the provider).
	WageTokens map[string]map[string]wagesRowRef `json:"wage_tokens"`
	WageRuns   map[string]WagesRun               `json:"wage_runs"`
}

type connectorsRepo interface {
	read(fn func(st *connectorsState))
	mutate(fn func(st *connectorsState) error) error
}

type connectorsFileStore struct {
	mu   sync.RWMutex
	path string
	st   connectorsState
}

func openConnectorsStore(dir string) (*connectorsFileStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("connectors store dir: %w", err)
	}
	c := &connectorsFileStore{path: filepath.Join(dir, "connectors.json")}
	b, err := os.ReadFile(c.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &c.st); err != nil {
			return nil, fmt.Errorf("platform: corrupt %s: %w", c.path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		c.st.Version = 1
	default:
		return nil, fmt.Errorf("read connectors store: %w", err)
	}
	hInitMap(&c.st.Configs)
	hInitMap(&c.st.Syncs)
	hInitMap(&c.st.Subscriptions)
	hInitMap(&c.st.WageTokens)
	hInitMap(&c.st.WageRuns)
	return c, nil
}

func (c *connectorsFileStore) read(fn func(st *connectorsState)) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	fn(&c.st)
}

// mutate applies fn and persists; a failed write restores the previous state.
func (c *connectorsFileStore) mutate(fn func(st *connectorsState) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	before, err := json.Marshal(&c.st)
	if err != nil {
		return err
	}
	if err := fn(&c.st); err != nil {
		var old connectorsState
		if json.Unmarshal(before, &old) == nil {
			c.st = old
		}
		return err
	}
	b, err := json.Marshal(&c.st)
	if err == nil {
		err = writeFileAtomic(c.path, b)
	}
	if err != nil {
		var old connectorsState
		if json.Unmarshal(before, &old) == nil {
			c.st = old
		}
		return fmt.Errorf("persist connectors store: %w", err)
	}
	return nil
}

const connSyncsKept = 50

// connectorsHolder is the server's connector runtime.
type connectorsHolder struct {
	once  sync.Once
	store connectorsRepo
	err   error

	mu       sync.Mutex
	running  map[string]bool // org|connector: one sync at a time
	client   *http.Client
	allowLAN bool // tests and local fakes: plain http and loopback hosts
	ents     ModuleEntitlements
	wages    *wagesRuntime
	quit     chan struct{}
	wg       sync.WaitGroup
	stopOnce sync.Once
}

func (s *Server) connStore() (connectorsRepo, error) {
	h := &s.conns
	h.once.Do(func() {
		h.store, h.err = openConnectorsStore(s.cfg.DataDir)
		h.running = map[string]bool{}
		h.allowLAN = os.Getenv("RECORDS_CONNECTORS_ALLOW_LOCAL") == "1"
		h.client = connHTTPClient()
	})
	return h.store, h.err
}

func connKey(orgID, id string) string { return orgID + "|" + id }

// ---------- secret references ----------

var (
	connEnvRefRe     = regexp.MustCompile(`^env:(RECORDS_CONN_[A-Z0-9]{8}_[A-Z0-9_]{1,64})$`)
	connSettingRefRe = regexp.MustCompile(`^setting:(connectors\.[a-z0-9_.-]{1,96})$`)
)

// connOrgTag is the tag an organisation's env references must carry
// (RECORDS_CONN_<TAG>_…): the first 8 hex digits of sha256(org id).
func connOrgTag(orgID string) string {
	h := sha256.Sum256([]byte("records-connector-env:" + orgID))
	return strings.ToUpper(hex.EncodeToString(h[:4]))
}

// connectorSettingLookup resolves "setting:" references from the settings
// registry (workstream K) when that registry is wired; until then such a
// reference resolves to nothing and the connector reports not configured.
var connectorSettingLookup func(s *Server, orgID, key string) (string, bool)

// connCheckRef validates one reference for an organisation.
func connCheckRef(orgID, ref string) string {
	if m := connEnvRefRe.FindStringSubmatch(ref); m != nil {
		if !strings.HasPrefix(m[1], "RECORDS_CONN_"+connOrgTag(orgID)+"_") {
			return "an env reference must start with RECORDS_CONN_" + connOrgTag(orgID) + "_ (this organisation's tag)"
		}
		return ""
	}
	if connSettingRefRe.MatchString(ref) {
		return ""
	}
	return "a secret is given by reference only: env:RECORDS_CONN_" + connOrgTag(orgID) + "_<NAME> or setting:connectors.<name>"
}

// connResolveRef returns the secret a reference points to ("" if unset).
func (s *Server) connResolveRef(orgID, ref string) string {
	if connCheckRef(orgID, ref) != "" {
		return ""
	}
	if m := connEnvRefRe.FindStringSubmatch(ref); m != nil {
		return os.Getenv(m[1])
	}
	if m := connSettingRefRe.FindStringSubmatch(ref); m != nil && connectorSettingLookup != nil {
		if v, ok := connectorSettingLookup(s, orgID, m[1]); ok {
			return v
		}
	}
	return ""
}

// connRun is what an adapter sees for one call: settings, resolved secrets
// and the outbound HTTP policy.
type connRun struct {
	orgID    string
	settings map[string]string
	secrets  map[string]string
	missing  []string // secret keys whose reference resolved to nothing
	client   *http.Client
	allowLAN bool
	now      time.Time
	dataDir  string
}

func (rc *connRun) setting(k string) string { return strings.TrimSpace(rc.settings[k]) }

func (s *Server) connRunFor(cfg ConnectorConfig, c Connector) *connRun {
	h := &s.conns
	rc := &connRun{orgID: cfg.OrgID, settings: map[string]string{}, secrets: map[string]string{}, client: h.client, allowLAN: h.allowLAN, now: s.now(), dataDir: s.cfg.DataDir}
	for _, f := range c.Schema() {
		if f.Kind == "secret_ref" {
			ref := cfg.SecretRefs[f.Key]
			if ref == "" {
				if f.Required {
					rc.missing = append(rc.missing, f.Key)
				}
				continue
			}
			v := s.connResolveRef(cfg.OrgID, ref)
			if v == "" {
				rc.missing = append(rc.missing, f.Key)
				continue
			}
			rc.secrets[f.Key] = v
			continue
		}
		v := cfg.Settings[f.Key]
		if v == "" {
			v = f.Default
		}
		rc.settings[f.Key] = v
	}
	return rc
}

// ---------- routes ----------

func (s *Server) registerConnectorRoutes() {
	rt := s.router
	rt.addCap("GET", "/connectors", "connector.read", s.handleConnectorList)
	rt.addCap("GET", "/connectors/{id}", "connector.read", s.handleConnectorGet)
	rt.addCap("PUT", "/connectors/{id}/config", "connector.manage", s.handleConnectorPut)
	rt.addCap("DELETE", "/connectors/{id}/config", "connector.manage", s.handleConnectorDelete)
	rt.addCap("POST", "/connectors/{id}/test", "connector.manage", s.handleConnectorTest)
	rt.addCap("POST", "/connectors/{id}/sync", "connector.manage", s.handleConnectorSync)
	rt.addCap("GET", "/connectors/{id}/syncs", "connector.read", s.handleConnectorSyncs)
	s.registerModuleRoutes() // connectors_modules.go
	s.registerWagesModuleRoutes()
	s.startConnectorScheduler(os.Getenv("RECORDS_CONNECTOR_INTERVAL"))
}

func (s *Server) connCfg(orgID, id string) (ConnectorConfig, bool, *apiError) {
	st, err := s.connStore()
	if err != nil {
		return ConnectorConfig{}, false, errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	var cfg ConnectorConfig
	var ok bool
	st.read(func(x *connectorsState) { cfg, ok = x.Configs[connKey(orgID, id)] })
	return cfg, ok, nil
}

// connStatus is the catalogue status of a connector for an organisation.
func (s *Server) connStatus(orgID string, c Connector, cfg ConnectorConfig, configured bool) map[string]any {
	info := c.Info()
	out := map[string]any{"configured": configured, "enabled": configured && cfg.Enabled}
	switch {
	case info.Status == "design_stub":
		out["state"], out["state_label"] = "design_stub", "Design only — not available"
	case !configured:
		out["state"], out["state_label"] = "not_configured", "Not configured"
	default:
		rc := s.connRunFor(cfg, c)
		if len(rc.missing) > 0 {
			out["state"], out["state_label"] = "not_configured", "Not configured — secret reference not set on the server"
			out["missing_secrets"] = rc.missing
		} else if cfg.Health.Status == "error" {
			out["state"], out["state_label"] = "error", "Error"
		} else if !cfg.Enabled {
			out["state"], out["state_label"] = "paused", "Paused"
		} else {
			out["state"], out["state_label"] = "connected", "Configured"
		}
	}
	if configured {
		out["health"] = cfg.Health
		out["schedule"] = cfg.Schedule
		out["dataset_id"] = cfg.DatasetID
		out["next_sync_at"] = cfg.NextSyncAt
	}
	return out
}

func (s *Server) handleConnectorList(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	st, err := s.connStore()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	var items []map[string]any
	for _, c := range connectorList() {
		var cfg ConnectorConfig
		var ok bool
		var last *ConnectorSync
		st.read(func(x *connectorsState) {
			cfg, ok = x.Configs[connKey(a.Org.ID, c.ID())]
			if h := x.Syncs[connKey(a.Org.ID, c.ID())]; len(h) > 0 {
				l := h[len(h)-1]
				last = &l
			}
		})
		item := map[string]any{"connector": c.Info(), "status": s.connStatus(a.Org.ID, c, cfg, ok)}
		if last != nil {
			item["last_sync"] = connSyncView(*last)
		}
		if mc, isMod := c.(moduleConnector); isMod {
			item["module"] = s.moduleView(a, mc, false)
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "env_prefix": "RECORDS_CONN_" + connOrgTag(a.Org.ID) + "_",
		"note": "Secrets are given by reference: set the value on the server (env) or in settings, and enter only its name here."})
	return nil
}

func connSyncView(x ConnectorSync) map[string]any {
	return map[string]any{"id": x.ID, "trigger": x.Trigger, "by": x.By, "started_at": x.StartedAt, "finished_at": x.FinishedAt, "status": x.Status,
		"resources": x.Resources, "reconciled": x.Reconciled, "reconciliation": x.Reconciliation, "dataset_id": x.DatasetID,
		"parent_dataset_id": x.ParentDatasetID, "provenance": x.Provenance, "validation": x.Validation, "readiness": x.Readiness,
		"errors": x.Errors, "error": x.Error}
}

func (s *Server) handleConnectorGet(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	c, ok := connectorByID(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	cfg, configured, e := s.connCfg(a.Org.ID, c.ID())
	if e != nil {
		return e
	}
	out := map[string]any{"connector": c.Info(), "schema": c.Schema(), "status": s.connStatus(a.Org.ID, c, cfg, configured),
		"env_prefix": "RECORDS_CONN_" + connOrgTag(a.Org.ID) + "_"}
	if hc, isH := c.(hrmsConnector); isH {
		out["resources"] = hc.Resources()
		out["default_field_map"] = hc.DefaultFieldMap()
	}
	if configured {
		out["config"] = connConfigView(cfg)
	}
	if mc, isMod := c.(moduleConnector); isMod {
		out["module"] = s.moduleView(a, mc, true)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// connConfigView never includes the idempotency ledger.
func connConfigView(cfg ConnectorConfig) map[string]any {
	return map[string]any{"name": cfg.Name, "enabled": cfg.Enabled, "settings": cfg.Settings, "secret_refs": cfg.SecretRefs, "scopes": cfg.Scopes,
		"schedule": cfg.Schedule, "mapping_template_id": cfg.MappingTemplateID, "field_map": cfg.FieldMap, "defaults": cfg.Defaults,
		"cursors": cfg.Cursors, "dataset_id": cfg.DatasetID, "health": cfg.Health, "version": cfg.Version, "updated_by": cfg.UpdatedBy,
		"updated_at": cfg.UpdatedAt, "records_tracked": len(cfg.RecordHashes)}
}

var connSchedules = []string{"off", "hourly", "daily", "weekly"}

type connPutReq struct {
	Name              string                       `json:"name"`
	Enabled           *bool                        `json:"enabled"`
	Settings          map[string]string            `json:"settings"`
	SecretRefs        map[string]string            `json:"secret_refs"`
	Scopes            []string                     `json:"scopes"`
	Schedule          string                       `json:"schedule"`
	MappingTemplateID string                       `json:"mapping_template_id"`
	FieldMap          map[string]map[string]string `json:"field_map"`
	Defaults          map[string]string            `json:"defaults"`
	ExpectedVersion   int                          `json:"expected_version"`
	ResetCursors      bool                         `json:"reset_cursors"`
}

func (s *Server) handleConnectorPut(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ok := connectorByID(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	if c.Info().Status == "design_stub" {
		return errf(http.StatusConflict, "design_stub", "%s is a design stub and cannot be configured yet", c.Info().Name)
	}
	var req connPutReq
	if e := decodeJSONStrict(r, &req); e != nil {
		return e
	}
	errs := connValidate(a.Org.ID, c, req)
	if req.MappingTemplateID != "" {
		if _, err := s.repo.MappingTemplate(a.Org.ID, req.MappingTemplateID); err != nil {
			errs["mapping_template_id"] = "no such mapping template in this organisation"
		}
	}
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_config", Msg: "the configuration has problems; nothing was saved", Extra: map[string]any{"fields": errs}}
	}
	st, err := s.connStore()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	now := s.now()
	var saved ConnectorConfig
	err = st.mutate(func(x *connectorsState) error {
		k := connKey(a.Org.ID, c.ID())
		cur, exists := x.Configs[k]
		if exists && req.ExpectedVersion != 0 && req.ExpectedVersion != cur.Version {
			return errConnStale
		}
		if !exists {
			cur = ConnectorConfig{OrgID: a.Org.ID, ConnectorID: c.ID(), CreatedAt: now, Health: ConnHealth{Status: "never"}, Enabled: true}
		}
		name, _ := cleanText(req.Name, 120)
		if name == "" {
			name = c.Info().Name
		}
		cur.Name = name
		if req.Enabled != nil {
			cur.Enabled = *req.Enabled
		}
		cur.Settings, cur.SecretRefs = req.Settings, req.SecretRefs
		cur.Scopes, cur.Schedule = req.Scopes, req.Schedule
		if cur.Schedule == "" {
			cur.Schedule = "off"
		}
		if hc, isH := c.(hrmsConnector); isH && len(cur.Scopes) == 0 {
			cur.Scopes = hc.Resources()
		}
		cur.MappingTemplateID, cur.FieldMap, cur.Defaults = req.MappingTemplateID, req.FieldMap, req.Defaults
		if req.ResetCursors {
			cur.Cursors, cur.RecordHashes = nil, nil
		}
		cur.NextSyncAt = connNextRun(cur.Schedule, now)
		cur.Version++
		cur.UpdatedBy, cur.UpdatedAt = a.User.ID, now
		x.Configs[k] = cur
		saved = cur
		return nil
	})
	if errors.Is(err, errConnStale) {
		return errf(http.StatusConflict, "stale_version", "the configuration changed since you opened it; reload and try again")
	}
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "configuration could not be saved")
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": connConfigView(saved), "status": s.connStatus(a.Org.ID, c, saved, true)})
	return nil
}

var errConnStale = errors.New("stale connector config")

// decodeJSONStrict is decodeJSON with unknown fields rejected, so a secret
// sent in a field the API does not have is refused rather than ignored.
func decodeJSONStrict(r *http.Request, v any) *apiError {
	var raw json.RawMessage
	if e := decodeJSON(r, &raw); e != nil {
		return e
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errf(http.StatusBadRequest, "invalid_json", "invalid request: %v", err)
	}
	return nil
}

var connSecretWords = regexp.MustCompile(`(?i)(secret|password|passwd|token|api[_-]?key|private[_-]?key|client[_-]?secret)`)

// connValidate checks a configuration against the connector's schema.
func connValidate(orgID string, c Connector, req connPutReq) map[string]string {
	errs := map[string]string{}
	schema := map[string]ConnField{}
	for _, f := range c.Schema() {
		schema[f.Key] = f
	}
	for k, v := range req.Settings {
		f, ok := schema[k]
		switch {
		case !ok:
			errs["settings."+k] = "unknown setting"
		case f.Kind == "secret_ref":
			errs["settings."+k] = "this is a secret: give it in secret_refs as a reference, never as a value"
		case len(v) > 2000:
			errs["settings."+k] = "too long"
		case f.Kind == "url" && v != "" && !cmsSafeLink(v):
			errs["settings."+k] = "an absolute http(s) address without credentials"
		case f.Kind == "select" && v != "" && !contains(f.Options, v):
			errs["settings."+k] = "one of " + strings.Join(f.Options, ", ")
		case f.Kind == "path" && v != "" && !connSafeRelPath(v):
			errs["settings."+k] = "a folder name inside the connector drop area (no .. or absolute paths)"
		case f.Kind == "json" && v != "" && !json.Valid([]byte(v)):
			errs["settings."+k] = "valid JSON"
		}
	}
	for k, f := range schema {
		if f.Required && f.Kind != "secret_ref" && strings.TrimSpace(req.Settings[k]) == "" && f.Default == "" {
			errs["settings."+k] = "required"
		}
		if f.Required && f.Kind == "secret_ref" && req.SecretRefs[k] == "" {
			errs["secret_refs."+k] = "required (a reference)"
		}
	}
	for k, ref := range req.SecretRefs {
		f, ok := schema[k]
		if !ok || f.Kind != "secret_ref" {
			errs["secret_refs."+k] = "unknown secret"
			continue
		}
		if msg := connCheckRef(orgID, ref); msg != "" {
			errs["secret_refs."+k] = msg
		}
	}
	if req.Schedule != "" && !contains(connSchedules, req.Schedule) {
		errs["schedule"] = "one of off, hourly, daily, weekly"
	}
	if hc, isH := c.(hrmsConnector); isH {
		for _, sc := range req.Scopes {
			if !contains(hc.Resources(), sc) {
				errs["scopes"] = "this connector pulls " + strings.Join(hc.Resources(), ", ")
			}
		}
		for res, m := range req.FieldMap {
			if !contains(hc.Resources(), res) {
				errs["field_map."+res] = "unknown resource"
				continue
			}
			for src, tgt := range m {
				if _, ok := targetIndex[tgt]; tgt != "" && !ok {
					errs["field_map."+res+"."+src] = "unknown Records field " + tgt
				}
			}
		}
	} else if len(req.Scopes) > 0 || len(req.FieldMap) > 0 {
		errs["scopes"] = "a module connector pulls no records"
	}
	for k, v := range req.Defaults {
		switch k {
		case "period":
			if v != "" && !validPeriod(v) {
				errs["defaults.period"] = "YYYY-MM"
			}
		case "location_name":
		default:
			errs["defaults."+k] = "defaults may set period and location_name only"
		}
	}
	return errs
}

func connSafeRelPath(p string) bool {
	if p == "" || filepath.IsAbs(p) || strings.Contains(p, "\\") {
		return false
	}
	c := filepath.Clean(p)
	return c != ".." && !strings.HasPrefix(c, "../") && c != "."
}

func (s *Server) handleConnectorDelete(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	c, ok := connectorByID(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	st, err := s.connStore()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	found := false
	err = st.mutate(func(x *connectorsState) error {
		k := connKey(a.Org.ID, c.ID())
		_, found = x.Configs[k]
		delete(x.Configs, k)
		return nil
	})
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "configuration could not be removed")
	}
	if !found {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "note": "Sync history and the datasets already produced are kept."})
	return nil
}

func (s *Server) handleConnectorTest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ok := connectorByID(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	cfg, configured, e := s.connCfg(a.Org.ID, c.ID())
	if e != nil {
		return e
	}
	var res ConnTestResult
	switch {
	case c.Info().Status == "design_stub":
		res = ConnTestResult{Status: "design_stub", Message: c.Info().Name + " is a design stub: nothing is connected."}
	case !configured:
		if mc, isMod := c.(moduleConnector); isMod {
			res = s.moduleTest(r.Context(), a, mc)
		} else {
			res = ConnTestResult{Status: "not_configured", Message: "Configure the connector first."}
		}
	default:
		rc := s.connRunFor(cfg, c)
		if len(rc.missing) > 0 {
			res = ConnTestResult{Status: "not_configured", Message: "Secret reference not set on the server: " + strings.Join(rc.missing, ", ")}
		} else {
			ctx, cancel := context.WithTimeout(r.Context(), connCallTimeout)
			res = c.Test(ctx, rc)
			cancel()
		}
		s.connSetHealth(a.Org.ID, c.ID(), res)
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (s *Server) connSetHealth(orgID, id string, res ConnTestResult) {
	st, err := s.connStore()
	if err != nil {
		return
	}
	now := s.now()
	_ = st.mutate(func(x *connectorsState) error {
		k := connKey(orgID, id)
		cur, ok := x.Configs[k]
		if !ok {
			return nil
		}
		status := "ok"
		switch {
		case res.Status == "not_configured":
			status = "not_configured"
		case !res.OK:
			status = "error"
		}
		cur.Health = ConnHealth{Status: status, Message: truncate(res.Message, 300), At: &now}
		x.Configs[k] = cur
		return nil
	})
}

func (s *Server) handleConnectorSyncs(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	c, ok := connectorByID(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	st, err := s.connStore()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	var list []ConnectorSync
	st.read(func(x *connectorsState) { list = append(list, x.Syncs[connKey(a.Org.ID, c.ID())]...) })
	out := make([]map[string]any, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		out = append(out, connSyncView(list[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) handleConnectorSync(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	c, ok := connectorByID(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	hc, isH := c.(hrmsConnector)
	if !isH || c.Info().Status == "design_stub" {
		return errf(http.StatusConflict, "not_syncable", "%s does not pull records", c.Info().Name)
	}
	if a.roleScopedOnly() {
		return errOutOfScope // a pull may cover every location of the organisation
	}
	cfg, configured, e := s.connCfg(a.Org.ID, c.ID())
	if e != nil {
		return e
	}
	if !configured {
		return errf(http.StatusConflict, "not_configured", "configure %s first", c.Info().Name)
	}
	run, e := s.connSync(r.Context(), hc, cfg, "manual", a.User.ID, a)
	if e != nil {
		return e
	}
	status := http.StatusOK
	if run.Status == "failed" {
		status = http.StatusBadGateway
		if len(run.Errors) > 0 {
			status = http.StatusUnprocessableEntity
		}
	}
	writeJSON(w, status, map[string]any{"sync": connSyncView(run)})
	return nil
}

// ---------- schedule ----------

func connNextRun(schedule string, now time.Time) *time.Time {
	var d time.Duration
	switch schedule {
	case "hourly":
		d = time.Hour
	case "daily":
		d = 24 * time.Hour
	case "weekly":
		d = 7 * 24 * time.Hour
	default:
		return nil
	}
	t := now.Add(d)
	return &t
}

// startConnectorScheduler runs due scheduled syncs every interval
// (RECORDS_CONNECTOR_INTERVAL, e.g. 5m; off when unset or below a minute).
func (s *Server) startConnectorScheduler(interval string) {
	d, err := time.ParseDuration(strings.TrimSpace(interval))
	if err != nil || d < time.Minute {
		return
	}
	h := &s.conns
	h.quit = make(chan struct{})
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-h.quit:
				return
			case <-t.C:
				s.runDueConnectorSyncs()
			}
		}
	}()
}

// runDueConnectorSyncs syncs every enabled, scheduled configuration whose
// next run has passed. Scheduled runs are audited as system entries.
func (s *Server) runDueConnectorSyncs() int {
	st, err := s.connStore()
	if err != nil {
		return 0
	}
	now := s.now()
	var due []ConnectorConfig
	st.read(func(x *connectorsState) {
		for _, c := range x.Configs {
			if c.Enabled && c.Schedule != "off" && c.NextSyncAt != nil && !c.NextSyncAt.After(now) {
				due = append(due, c)
			}
		}
	})
	n := 0
	for _, cfg := range due {
		c, ok := connectorByID(cfg.ConnectorID)
		hc, isH := c.(hrmsConnector)
		if !ok || !isH {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		run, _ := s.connSync(ctx, hc, cfg, "schedule", "scheduler", nil)
		cancel()
		s.auditSystem(cfg.OrgID, "connector.sync", run.ID, cfg.ConnectorID+" "+run.Status)
		n++
	}
	return n
}

func (s *Server) stopConnectors() {
	h := &s.conns
	h.stopOnce.Do(func() {
		if h.quit != nil {
			close(h.quit)
			h.wg.Wait()
		}
	})
}
