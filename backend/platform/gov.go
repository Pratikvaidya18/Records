package platform

// Governance (phase 2, workstream D): GOV01 register and layout builder,
// GOV02 legal sources and effective-dated rules, GOV03 sandbox and
// regression evidence, GOV04 review, publication and rollback, GOV05 screen
// and workflow configuration. Routes live under /gov (platform org only)
// plus the public GET /config/labels.
//
// Runtime layering: published builder formats are merged into the format
// library (library.Clone + Merge; the embedded catalogues are never
// mutated) and published rule versions are layered over the embedded
// params.v1.json (compliance.Overlay). Both views are rebuilt from the
// governance store at start-up and after every publication or rollback.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"sync"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// govHolder is the Server's governance runtime (server.go holds one).
type govHolder struct {
	mu       sync.RWMutex
	ready    bool
	baseLib  workforce.Library
	baseComp workforce.Compliance
	engine   *compliance.Engine // base engine when the injected one is the real engine
	global   workforce.Library  // base + global publications
	perOrg   map[string]workforce.Library
	active   []LibraryPublication // active publications
	pages    map[string]LayoutPage
	comp     workforce.Compliance // layered compliance (or baseComp)
	overlay  []compliance.Param
	labels   map[string]string
	workflow map[string]bool
	config   string // active configuration id
}

func (s *Server) registerGovernanceRoutes(rt *router) {
	g := &s.gov
	g.baseLib, g.baseComp = s.lib, s.comp
	g.global, g.comp = s.lib, s.comp
	if e, ok := s.comp.(*compliance.Engine); ok {
		g.engine = e
		s.comp = govEngineView{s}
	}
	s.lib = govLibView{s}
	g.ready = true
	if err := s.govReload(); err != nil {
		log.Printf("governance: published content could not be loaded: %v", err)
	}

	// public: screen label overrides and workflow toggles (GOV05)
	rt.add("GET", "/config/labels", false, s.handleConfigLabels)
	// GOV01 builder
	rt.addCap("GET", "/gov/fields", "layout.read", s.handleGovFields)
	rt.addCap("GET", "/gov/test-datasets", "layout.read", s.handleGovTestDatasets)
	rt.addCap("GET", "/gov/orgs", "layout.read", s.handleGovOrgs)
	rt.addCap("GET", "/gov/layouts", "layout.read", s.handleListLayouts)
	rt.addCap("POST", "/gov/layouts", "layout.write", s.handleCreateLayout)
	rt.addCap("POST", "/gov/layouts/import", "layout.write", s.handleImportLayout)
	rt.addCap("GET", "/gov/layouts/{id}", "layout.read", s.handleGetLayout)
	rt.addCap("PUT", "/gov/layouts/{id}", "layout.write", s.handleSaveLayout)
	rt.addCap("DELETE", "/gov/layouts/{id}", "layout.write", s.handleArchiveLayout)
	rt.addCap("GET", "/gov/layouts/{id}/revisions/{rev}", "layout.read", s.handleLayoutRevision)
	rt.addCap("POST", "/gov/layouts/{id}/restore", "layout.write", s.handleRestoreLayout)
	rt.addCap("GET", "/gov/layouts/{id}/diff", "layout.read", s.handleLayoutDiff)
	rt.addCap("POST", "/gov/layouts/{id}/validate", "layout.read", s.handleValidateLayout)
	rt.addCap("POST", "/gov/layouts/{id}/preview", "layout.read", s.handlePreviewLayout)
	// GOV02 rules
	rt.addCap("GET", "/gov/params", "rule.read", s.handleGovParams)
	rt.addCap("GET", "/gov/rules", "rule.read", s.handleListRules)
	rt.addCap("POST", "/gov/rules", "rule.write", s.handleCreateRule)
	rt.addCap("GET", "/gov/rules/{id}", "rule.read", s.handleGetRule)
	rt.addCap("PUT", "/gov/rules/{id}", "rule.write", s.handleUpdateRule)
	rt.addCap("DELETE", "/gov/rules/{id}", "rule.write", s.handleDeleteRule)
	// GOV03 sandbox
	rt.addCap("GET", "/gov/sandbox/runs", "sandbox.read", s.handleListRuns)
	rt.addCap("POST", "/gov/sandbox/runs", "sandbox.run", s.handleCreateRun)
	rt.addCap("GET", "/gov/sandbox/runs/{id}", "sandbox.read", s.handleGetRun)
	// GOV04 releases (maker rules are checked per action in gov_releases.go)
	rt.addCap("GET", "/gov/releases", "release.read", s.handleListReleases)
	rt.addCap("POST", "/gov/releases", "release.read", s.handleCreateRelease)
	rt.addCap("GET", "/gov/releases/{id}", "release.read", s.handleGetRelease)
	rt.addCap("PUT", "/gov/releases/{id}", "release.read", s.handleUpdateRelease)
	rt.addCap("POST", "/gov/releases/{id}/submit", "release.read", s.handleSubmitRelease)
	rt.addCap("POST", "/gov/releases/{id}/review", "release.review", s.handleReviewRelease)
	rt.addCap("POST", "/gov/releases/{id}/publish", "release.publish", s.handlePublishRelease)
	rt.addCap("GET", "/gov/releases/{id}/rollback-preview", "release.read", s.handleRollbackPreview)
	rt.addCap("POST", "/gov/releases/{id}/rollback", "release.publish", s.handleRollbackRelease)
	rt.addCap("GET", "/gov/publications", "release.read", s.handleListPublications)
	// GOV05 configuration
	rt.addCap("GET", "/gov/config", "configuration.read", s.handleGetConfig)
	rt.addCap("POST", "/gov/config", "configuration.write", s.handleCreateConfig)
	rt.addCap("PUT", "/gov/config/{id}", "configuration.write", s.handleUpdateConfig)
	rt.addCap("DELETE", "/gov/config/{id}", "configuration.write", s.handleDeleteConfig)
}

// ---------- guards and helpers ----------

// govGuard: governance content is authored only inside the platform org.
// A tenant role that somehow carried a governance capability is refused.
func govGuard(a *authCtx) *apiError {
	if a == nil || a.Org.Kind != "platform" {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "governance is available to the Records platform team only"}
	}
	return nil
}

func hashJSON(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func actorName(a *authCtx) string {
	if a.User.Name != "" {
		return a.User.Name
	}
	return a.User.Email
}

// ---------- runtime views ----------

// govLibView is s.lib after registration: the base catalogue plus global
// publications. Tenant-scoped publications are only visible through libFor.
type govLibView struct{ s *Server }

func (v govLibView) All() []workforce.FormatEntry {
	v.s.gov.mu.RLock()
	defer v.s.gov.mu.RUnlock()
	return v.s.gov.global.All()
}

func (v govLibView) Get(id string) (workforce.FormatEntry, bool) {
	v.s.gov.mu.RLock()
	defer v.s.gov.mu.RUnlock()
	return v.s.gov.global.Get(id)
}

// libFor is the library as one organisation sees it: the base catalogue,
// global publications and the publications scoped to that org.
func (s *Server) libFor(orgID string) workforce.Library {
	g := &s.gov
	if !g.ready {
		return s.lib
	}
	g.mu.RLock()
	l, ok := g.perOrg[orgID]
	g.mu.RUnlock()
	if ok {
		return l
	}
	return govLibView{s}
}

// optionalOrgID is the signed-in caller's org on a public route ("" when
// signed out).
func (s *Server) optionalOrgID(r *http.Request) string {
	if a, err := s.authenticate(r); err == nil && a != nil {
		return a.Org.ID
	}
	return ""
}

// govRenderContext applies a builder format's page setup to a render.
func (s *Server) govRenderContext(ctx context.Context, formatID string) context.Context {
	s.gov.mu.RLock()
	p, ok := s.gov.pages[formatID]
	s.gov.mu.RUnlock()
	if !ok {
		return ctx
	}
	return statutory.WithPageSetup(ctx, p.setup())
}

// govEngineView is s.comp when the injected engine is the real compliance
// engine: every call goes to the engine layered with published rules.
type govEngineView struct{ s *Server }

func (v govEngineView) current() *compliance.Engine {
	v.s.gov.mu.RLock()
	defer v.s.gov.mu.RUnlock()
	if e, ok := v.s.gov.comp.(*compliance.Engine); ok {
		return e
	}
	return v.s.gov.engine
}

func (v govEngineView) Regime(period string) string { return v.current().Regime(period) }
func (v govEngineView) Validate(ds workforce.Dataset, locs []workforce.Location, periods []string, tier string) workforce.ValidationReport {
	return v.current().Validate(ds, locs, periods, tier)
}
func (v govEngineView) Resolve(lib workforce.Library, locs []workforce.Location, req workforce.BundleRequest) []workforce.Applicability {
	return v.current().Resolve(lib, locs, req)
}
func (v govEngineView) Restructure(ds workforce.Dataset, period string) workforce.RestructureReport {
	return v.current().Restructure(ds, period)
}
func (v govEngineView) Parameters(date string) []workforce.ParamUse {
	return v.current().Parameters(date)
}
func (v govEngineView) ReturnsCalendar(locs []workforce.Location, from, to, today string) ([]workforce.ReturnDue, []workforce.ReturnUnsupported) {
	return v.current().ReturnsCalendar(locs, from, to, today)
}

// Engine returns the layered engine (for packages that need the concrete type).
func (v govEngineView) Engine() *compliance.Engine { return v.current() }

// ---------- reload ----------

// publishedOverlay returns the published rule versions in publication order.
func publishedOverlay(g *govState) []compliance.Param {
	var rules []GovRule
	for _, r := range g.Rules {
		if r.Status == "published" && r.PublishedAt != nil {
			rules = append(rules, r)
		}
	}
	sort.Slice(rules, func(i, j int) bool {
		if !rules[i].PublishedAt.Equal(*rules[j].PublishedAt) {
			return rules[i].PublishedAt.Before(*rules[j].PublishedAt)
		}
		return rules[i].ID < rules[j].ID
	})
	out := make([]compliance.Param, 0, len(rules))
	for _, r := range rules {
		out = append(out, r.Param)
	}
	return out
}

// activeConfig is the latest published configuration.
func activeConfig(g *govState) (GovConfig, bool) {
	var best GovConfig
	found := false
	for _, c := range g.Configs {
		if c.Status != "published" || c.PublishedAt == nil {
			continue
		}
		if !found || c.PublishedAt.After(*best.PublishedAt) || (c.PublishedAt.Equal(*best.PublishedAt) && c.ID > best.ID) {
			best, found = c, true
		}
	}
	return best, found
}

// mergeLib returns base with extra merged. A real catalogue is cloned and
// merged with library.Merge (validating every entry); other libraries are
// wrapped.
func mergeLib(base workforce.Library, extra []workforce.FormatEntry) (workforce.Library, error) {
	if len(extra) == 0 {
		return base, nil
	}
	if c, ok := base.(*library.Catalogue); ok {
		cl := c.Clone()
		if err := cl.Merge(extra); err != nil {
			return nil, err
		}
		return cl, nil
	}
	for _, e := range extra {
		if err := library.ValidateEntry(e); err != nil {
			return nil, err
		}
		if _, dup := base.Get(e.ID); dup {
			return nil, errDuplicateFormat(e.ID)
		}
	}
	return overlayLib{base: base, extra: extra}, nil
}

type errDuplicateFormat string

func (e errDuplicateFormat) Error() string { return "duplicate format id " + string(e) }

type overlayLib struct {
	base  workforce.Library
	extra []workforce.FormatEntry
}

func (o overlayLib) All() []workforce.FormatEntry {
	return append(o.base.All(), o.extra...)
}

func (o overlayLib) Get(id string) (workforce.FormatEntry, bool) {
	for _, e := range o.extra {
		if e.ID == id {
			return e, true
		}
	}
	return o.base.Get(id)
}

// govReload rebuilds the layered library, compliance engine and
// configuration from the governance store.
func (s *Server) govReload() error {
	var pubs []LibraryPublication
	var overlay []compliance.Param
	var cfg GovConfig
	var hasCfg bool
	s.repo.GovRead(func(g *govState) {
		for _, p := range g.Publications {
			if p.Status == "active" {
				pubs = append(pubs, p)
			}
		}
		overlay = publishedOverlay(g)
		cfg, hasCfg = activeConfig(g)
	})
	sort.Slice(pubs, func(i, j int) bool { return pubs[i].FormatID < pubs[j].FormatID })
	var globalExtra []workforce.FormatEntry
	byOrg := map[string][]workforce.FormatEntry{}
	pages := map[string]LayoutPage{}
	for _, p := range pubs {
		pages[p.FormatID] = p.Page
		if p.Scope == "org" {
			byOrg[p.TargetOrgID] = append(byOrg[p.TargetOrgID], p.Entry)
		} else {
			globalExtra = append(globalExtra, p.Entry)
		}
	}
	g := &s.gov
	global, err := mergeLib(g.baseLib, globalExtra)
	if err != nil {
		return err
	}
	perOrg := map[string]workforce.Library{}
	for org, extra := range byOrg {
		l, err := mergeLib(global, extra)
		if err != nil {
			return err
		}
		perOrg[org] = l
	}
	comp := g.baseComp
	if g.engine != nil && len(overlay) > 0 {
		e, err := g.engine.WithOverlay(overlay)
		if err != nil {
			return err
		}
		comp = e
	}
	g.mu.Lock()
	g.global, g.perOrg, g.active, g.pages, g.comp, g.overlay = global, perOrg, pubs, pages, comp, overlay
	g.labels, g.workflow, g.config = map[string]string{}, map[string]bool{}, ""
	if hasCfg {
		g.labels, g.workflow, g.config = cfg.Labels, cfg.Workflow, cfg.ID
	}
	g.mu.Unlock()
	return nil
}

// GovWorkflowToggle reports a published workflow toggle (GOV05), for
// example "require_approval_before_download" (read by workstream B).
func (s *Server) GovWorkflowToggle(key string) bool {
	s.gov.mu.RLock()
	defer s.gov.mu.RUnlock()
	return s.gov.workflow[key]
}

// baseRegistry is the registry rule drafts are checked against: the
// injected engine's (or the embedded params.v1.json) plus published rules.
func (s *Server) baseEngine() (*compliance.Engine, error) {
	if s.gov.engine != nil {
		return s.gov.engine, nil
	}
	return compliance.New()
}
