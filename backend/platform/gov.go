// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"sync"

	"interim-registers/compliance"
	"interim-registers/editor"
	"interim-registers/library"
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
	active   []GovLibraryPublication            // active publications
	versions map[string][]GovLibraryPublication // active publications per format, oldest first (gov_versions.go)
	comp     workforce.Compliance               // layered compliance (or baseComp)
	overlay  []compliance.Param
	labels   map[string]string
	workflow map[string]bool
	config   string     // active configuration id
	rr       govRRCache // obligation library view (gov_rr.go)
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

	// owner sitemap: obligation library, variants, scope rules, templates, resolver (gov_rr.go)
	rt.addCap("GET", "/gov/rr/summary", "layout.read", s.handleGovRRSummary)
	rt.addCap("GET", "/gov/rr/obligations", "layout.read", s.handleGovListObligations)
	rt.addCap("GET", "/gov/rr/obligation", "layout.read", s.handleGovGetObligation)
	rt.addCap("GET", "/gov/rr/changes", "layout.read", s.handleGovListChanges)
	rt.addCap("POST", "/gov/rr/changes", "layout.read", s.handleGovCreateChange) // per-kind write capability checked in the handler
	rt.addCap("PUT", "/gov/rr/changes/{id}", "layout.read", s.handleGovUpdateChange)
	rt.addCap("DELETE", "/gov/rr/changes/{id}", "layout.read", s.handleGovDeleteChange)
	rt.addCap("GET", "/gov/rr/scope-rules", "rule.read", s.handleGovScopeRules)
	rt.addCap("POST", "/gov/rr/scope-test", "rule.read", s.handleGovScopeTest)
	rt.addCap("POST", "/gov/rr/matching/preview", "layout.read", s.handleGovMatchPreview)
	rt.addCap("GET", "/gov/rr/assets", "layout.read", s.handleGovListAssets)
	rt.addCap("POST", "/gov/rr/assets/zip", "layout.write", s.handleGovIngestZip)
	rt.addCap("GET", "/gov/rr/assets/{id}/preview", "layout.read", s.handleGovAssetPreview)
	rt.addCap("POST", "/gov/rr/assets/{id}/layout", "layout.write", s.handleGovAssetLayout)
	rt.addCap("GET", "/gov/rr/queue", "layout.read", s.handleGovResolverQueue)
	// tenant template resolver (CL-RUN-04)
	rt.addCap("GET", "/rr/template-resolver", "output.read", s.handleRRTemplateResolver)
	rt.addCap("POST", "/rr/template-resolver", "output.create", s.handleRRConfirmTemplate)
	rt.addCap("GET", "/rr/template-status", "output.read", s.handleRRTemplateStatus)

	// public: screen label overrides and workflow toggles (GOV05)
	rt.add("GET", "/config/labels", false, s.handleGovConfigLabels)
	// GOV01 builder
	rt.addCap("GET", "/gov/fields", "layout.read", s.handleGovFields)
	rt.addCap("GET", "/gov/test-datasets", "layout.read", s.handleGovTestDatasets)
	rt.addCap("GET", "/gov/orgs", "layout.read", s.handleGovOrgs)
	rt.addCap("GET", "/gov/layouts", "layout.read", s.handleGovListLayouts)
	rt.addCap("POST", "/gov/layouts", "layout.write", s.handleGovCreateLayout)
	rt.addCap("POST", "/gov/layouts/import", "layout.write", s.handleGovImportLayout)
	rt.addCap("GET", "/gov/layouts/{id}", "layout.read", s.handleGovGetLayout)
	rt.addCap("PUT", "/gov/layouts/{id}", "layout.write", s.handleGovSaveLayout)
	rt.addCap("DELETE", "/gov/layouts/{id}", "layout.write", s.handleGovArchiveLayout)
	rt.addCap("GET", "/gov/layouts/{id}/revisions/{rev}", "layout.read", s.handleGovLayoutRevision)
	rt.addCap("POST", "/gov/layouts/{id}/restore", "layout.write", s.handleGovRestoreLayout)
	rt.addCap("GET", "/gov/layouts/{id}/diff", "layout.read", s.handleGovLayoutDiff)
	rt.addCap("POST", "/gov/layouts/{id}/validate", "layout.read", s.handleGovValidateLayout)
	rt.addCap("POST", "/gov/layouts/{id}/preview", "layout.read", s.handleGovPreviewLayout)
	rt.addCap("POST", "/gov/layouts/{id}/edit-published", "layout.write", s.handleGovEditPublished)
	rt.addCap("GET", "/gov/library/needs-bindings", "layout.read", s.handleGovNeedsBindings)
	// 1-C lineage, D2 overlays, 1-F history (editor_inherit.go)
	rt.addCap("GET", "/gov/layouts/{id}/upstream", "layout.read", s.handleGovLayoutUpstream)
	rt.addCap("POST", "/gov/layouts/{id}/rebase", "layout.write", s.handleGovLayoutRebase)
	rt.addCap("POST", "/gov/layouts/{id}/detach", "layout.write", s.handleGovLayoutDetach)
	rt.addCap("GET", "/gov/layouts/{id}/archive", "layout.read", s.handleGovLayoutArchive)
	rt.addCap("GET", "/gov/publications/history", "layout.read", s.handleGovPublicationHistory)
	rt.addCap("GET", "/gov/publications/diff", "layout.read", s.handleGovPublicationDiff)
	// D8: read-only version numbers of a format for the signed-in org (editor_period_version.go)
	rt.addCap("GET", "/library/{id}/versions", "output.read", s.handleLibraryVersions)
	rt.addCap("GET", "/gov/releases/{id}/publish-preview", "release.read", s.handleGovPublishPreview)
	// GOV02 rules
	rt.addCap("GET", "/gov/params", "rule.read", s.handleGovParams)
	rt.addCap("GET", "/gov/rules", "rule.read", s.handleGovListRules)
	rt.addCap("POST", "/gov/rules", "rule.write", s.handleGovCreateRule)
	rt.addCap("GET", "/gov/rules/{id}", "rule.read", s.handleGovGetRule)
	rt.addCap("PUT", "/gov/rules/{id}", "rule.write", s.handleGovUpdateRule)
	rt.addCap("DELETE", "/gov/rules/{id}", "rule.write", s.handleGovDeleteRule)
	// Published metadata overlays on existing catalogue rules (gov_catalogue.go).
	rt.addCap("GET", "/gov/catalogue-overrides", "rule.read", s.handleGovListCatalogueOverrides)
	rt.addCap("PUT", "/gov/catalogue-overrides/{ruleID}", "rule.write", s.handleGovPutCatalogueOverride)
	// GOV03 sandbox
	rt.addCap("GET", "/gov/sandbox/runs", "sandbox.read", s.handleGovListRuns)
	rt.addCap("POST", "/gov/sandbox/runs", "sandbox.run", s.handleGovCreateRun)
	rt.addCap("GET", "/gov/sandbox/runs/{id}", "sandbox.read", s.handleGovGetRun)
	// GOV04 releases (maker rules are checked per action in gov_releases.go)
	rt.addCap("GET", "/gov/releases", "release.read", s.handleGovListReleases)
	rt.addCap("POST", "/gov/releases", "release.read", s.handleGovCreateRelease)
	rt.addCap("GET", "/gov/releases/{id}", "release.read", s.handleGovGetRelease)
	rt.addCap("PUT", "/gov/releases/{id}", "release.read", s.handleGovUpdateRelease)
	rt.addCap("POST", "/gov/releases/{id}/submit", "release.read", s.handleGovSubmitRelease)
	rt.addCap("POST", "/gov/releases/{id}/review", "release.review", s.handleGovReviewRelease)
	rt.addCap("POST", "/gov/releases/{id}/publish", "release.publish", s.handleGovPublishRelease)
	rt.addCap("GET", "/gov/releases/{id}/rollback-preview", "release.read", s.handleGovRollbackPreview)
	rt.addCap("POST", "/gov/releases/{id}/rollback", "release.publish", s.handleGovRollbackRelease)
	rt.addCap("GET", "/gov/publications", "release.read", s.handleGovListPublications)
	// GOV05 configuration
	rt.addCap("GET", "/gov/config", "configuration.read", s.handleGovGetConfig)
	rt.addCap("POST", "/gov/config", "configuration.write", s.handleGovCreateConfig)
	rt.addCap("PUT", "/gov/config/{id}", "configuration.write", s.handleGovUpdateConfig)
	rt.addCap("DELETE", "/gov/config/{id}", "configuration.write", s.handleGovDeleteConfig)
}

// ---------- guards and helpers ----------

// govGuard: governance content is authored inside the platform org, or by
// the Karma desk's seeded system administrator and vertical head, who hold
// the layout and library capabilities and see the governance menu. Neither
// role can be granted from the people screen (members.go assignable), so no
// other tenant reaches the editor. A tenant role that somehow carried a
// governance capability, or a session acting under a support grant, is refused.
func govGuard(a *authCtx) *apiError {
	if a == nil || (a.Org.Kind != "platform" && !karmaDeskGovernor(a)) {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "governance is available to the Records platform team only"}
	}
	return nil
}

// karmaDeskGovernor is the Karma desk's own platform_admin or
// karma_vertical_head, signed in to the desk itself.
func karmaDeskGovernor(a *authCtx) bool {
	if a.Grant != nil || a.Org.ID != karmaDeskOrgID || a.User.OrgID != karmaDeskOrgID {
		return false
	}
	return a.Role.ID == "platform_admin" || a.Role.ID == "karma_vertical_head"
}

func govHashJSON(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func govActorName(a *authCtx) string {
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
	e := v.current()
	if ov := v.s.govCatalogueRuleOverlays(); len(ov) > 0 {
		e = e.WithRuleOverlays(ov)
	}
	return e.Validate(ds, locs, periods, tier)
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
func govPublishedOverlay(g *govState) []compliance.Param {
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
func govActiveConfig(g *govState) (GovConfig, bool) {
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
func govMergeLib(base workforce.Library, extra []workforce.FormatEntry) (workforce.Library, error) {
	if len(extra) == 0 {
		return base, nil
	}
	if c, ok := base.(*library.Catalogue); ok {
		cl := c.Clone()
		if err := cl.Override(extra); err != nil { // replacements keep the catalogue id
			return nil, err
		}
		return cl, nil
	}
	for _, e := range extra {
		if err := library.ValidateEntry(e); err != nil {
			return nil, err
		}
	}
	return govOverlayLib{base: base, extra: extra}, nil
}

type govOverlayLib struct {
	base  workforce.Library
	extra []workforce.FormatEntry
}

func (o govOverlayLib) All() []workforce.FormatEntry {
	ids := map[string]bool{}
	for _, e := range o.extra {
		ids[e.ID] = true
	}
	var out []workforce.FormatEntry
	for _, e := range o.base.All() {
		if !ids[e.ID] {
			out = append(out, e)
		}
	}
	return append(out, o.extra...)
}

func (o govOverlayLib) Get(id string) (workforce.FormatEntry, bool) {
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
	var pubs []GovLibraryPublication
	var retired map[string]string
	var overlay []compliance.Param
	var ruleOvs map[string]compliance.RuleOverlay
	var cfg GovConfig
	var hasCfg bool
	s.repo.GovRead(func(g *govState) {
		for _, p := range g.Publications {
			if p.Status == "active" {
				pubs = append(pubs, p)
			}
		}
		overlay = govPublishedOverlay(g)
		ruleOvs = govCatalogueRuleOverlaysFrom(g)
		retired = govRetirements(g)
		cfg, hasCfg = govActiveConfig(g)
	})
	g := &s.gov
	versions := editor.VersionsByFormat(pubs)
	globalExtra, byOrg := govLibraryEntries(versions, s.now().Format("2006-01-02"), g.baseLib)
	global, err := govMergeLib(g.baseLib, globalExtra)
	if err != nil {
		return err
	}
	if len(retired) > 0 {
		global = govRetiredLib{base: global, retired: retired}
	}
	perOrg := map[string]workforce.Library{}
	for org, extra := range byOrg {
		l, err := govMergeLib(global, extra)
		if err != nil {
			return err
		}
		perOrg[org] = l
	}
	comp := g.baseComp
	if g.engine != nil && (len(overlay) > 0 || len(ruleOvs) > 0) {
		e := g.engine
		if len(overlay) > 0 {
			layered, err := g.engine.WithOverlay(overlay)
			if err != nil {
				return err
			}
			e = layered
		}
		if len(ruleOvs) > 0 {
			e = e.WithRuleOverlays(ruleOvs)
		}
		comp = e
	}
	g.mu.Lock()
	g.global, g.perOrg, g.active, g.comp, g.overlay, g.versions = global, perOrg, pubs, comp, overlay, versions
	g.labels, g.workflow, g.config = map[string]string{}, map[string]bool{}, ""
	if hasCfg {
		g.labels, g.workflow, g.config = cfg.Labels, cfg.Workflow, cfg.ID
	}
	g.mu.Unlock()
	s.govInvalidateRR()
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
func (s *Server) govBaseEngine() (*compliance.Engine, error) {
	if s.gov.engine != nil {
		return s.gov.engine, nil
	}
	return compliance.New()
}
