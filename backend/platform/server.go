// Package platform is the Records v2 HTTP API (/api/v2): accounts and
// sessions, organisations and locations, workforce datasets (synthetic
// sample, input template, upload), the format library, compliance checks,
// bundle jobs and TEST-MODE checkout. It depends only on the shared
// contracts in package workforce; the catalogue, renderer and compliance
// engine are injected.
package platform

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"interim-registers/workforce"
)

// Config configures the platform server.
type Config struct {
	DataDir          string
	Clock            func() time.Time
	SecureCookies    bool
	TestModePayments bool
	// Store selects files or PostgreSQL (docstore_pg.go). Empty Kind reads
	// RECORDS_STORE / RECORDS_PG_DSN_FILE / RECORDS_PG_NAMESPACE.
	Store StoreConfig
}

// Server serves the v2 API. Create with NewServer; call Close to stop the
// bundle workers.
type Server struct {
	cfg     Config
	repo    Repository
	arts    ArtifactStore
	lib     workforce.Library
	rend    workforce.Renderer
	comp    workforce.Compliance
	router  *router
	limiter *loginLimiter
	jobs    *jobRunner
	retgen  workforce.ReturnGenerator // optional (SetReturnGenerator)
	notices noticeHolder              // notices packs (notices.go; SetNoticeGenerator)
	imports onboardingImports         // onboarding workbook imports (onboarding_import.go)
	gov     govHolder                 // phase 2 D: governance runtime (gov.go)

	checkoutMu sync.Mutex // serialises idempotency-key handling
	chargeMu   sync.Mutex // serialises trial download charging
	bundleMu   sync.Mutex // serialises the per-org active-bundle cap
	membersMu  sync.Mutex // serialises member changes (last-admin rule)
	returnsMu  sync.Mutex // serialises stored return-file generations
	previewSem chan struct{}
	dummyHash  string
	admin      adminRuntime     // phase 2: administration (admin_routes.go)
	quick      quickRuntime     // phase 2 Q: saved preset schedule (bundle_saved.go)
	cc         ccHolder         // workstream Y: contractor compliance (ccompliance*.go)
	dr         drHolder         // workstream DR: document review service (docreview*.go)
	alerts     alertsHolder     // phase 2 N: compliance alerts and reminders (alerts.go)
	conns      connectorsHolder // workstream I: connectors (connectors.go)
	pg         *pgDocs          // PostgreSQL store when RECORDS_STORE=postgres (docstore_pg.go)
	svc        *serviceClient   // reusable services, called through their client (services_client.go)
	closeOnce  sync.Once
}

// NewServer opens the store under cfg.DataDir and starts the bundle worker
// pool (bundleWorkerCount, bundle_output.go) and the saved preset schedule.
func NewServer(cfg Config, lib workforce.Library, r workforce.Renderer, c workforce.Compliance) (*Server, error) {
	if cfg.DataDir == "" {
		return nil, errors.New("platform: Config.DataDir is required")
	}
	if lib == nil || r == nil || c == nil {
		return nil, errors.New("platform: Library, Renderer and Compliance are required")
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	if cfg.Store.Kind == "" {
		sc, err := StoreConfigFromEnv(os.Getenv)
		if err != nil {
			return nil, err
		}
		cfg.Store = sc
	}
	var pg *pgDocs
	if cfg.Store.Kind == "postgres" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		d, err := openPGDocs(ctx, cfg.Store, cfg.DataDir)
		cancel()
		if err != nil {
			return nil, err
		}
		pg = d
		registerDocRoot(cfg.DataDir, d)
	}
	repo, err := OpenFileStore(cfg.DataDir, cfg.Clock)
	if err != nil {
		if pg != nil {
			unregisterDocRoot(cfg.DataDir)
			pg.close()
		}
		return nil, err
	}
	s := &Server{previewSem: make(chan struct{}, maxConcurrentPreviews),
		pg:      pg,
		cfg:     cfg,
		repo:    repo,
		arts:    fsArtifacts{root: filepath.Clean(cfg.DataDir)},
		lib:     lib,
		rend:    r,
		comp:    c,
		limiter: newLoginLimiter(cfg.Clock),
	}
	s.dummyHash, err = hashPassword("platform-dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	s.router = &router{s: s}
	s.routes()
	s.jobs = newJobRunner(s, bundleWorkerCount()) // phase 2 Q: bounded by the renderer (bundle_output.go)
	if err := s.recoverInterruptedBundles(); err != nil {
		s.jobs.stop()
		return nil, err
	}
	s.startQuick() // phase 2 Q (bundle_saved.go)
	return s, nil
}

// Handler serves every route under /api/v2. It may be mounted with or
// without the /api/v2 prefix stripped.
func (s *Server) Handler() http.Handler { return s.router }

// Close stops the bundle workers (in-flight items finish first). It may be
// called more than once.
func (s *Server) Close() { s.closeOnce.Do(s.close) }

func (s *Server) close() {
	s.stopQuick() // phase 2 Q: before the workers, so no scheduled bundle is queued after they stop
	s.jobs.stop()
	s.stopNotices()
	s.imports.stop()
	s.stopAdmin()
	s.stopAlerts()     // phase 2 N: reminder scheduler (alerts.go)
	s.stopBulk()       // workstream U: bulk import jobs (bulk_import.go)
	s.stopConnectors() // workstream I: scheduled connector syncs (connectors.go)
	s.stopDocReview()  // workstream DR: review passes and webhook deliveries (docreview_store.go)
	if s.pg != nil {   // after every writer has stopped
		unregisterDocRoot(s.cfg.DataDir)
		s.pg.close()
	}
}

func (s *Server) now() time.Time { return s.cfg.Clock().UTC() }

func (s *Server) routes() {
	rt := s.router
	// auth
	rt.add("POST", "/auth/register", false, s.handleRegister)
	rt.add("POST", "/auth/login", false, s.handleLogin)
	rt.routes = append(rt.routes, route{method: "POST", segs: splitPath("/auth/logout"), csrf: true, h: s.handleLogout})
	rt.add("GET", "/me", true, s.handleMe)
	// the caller's own preferences (user_prefs.go): no org data, no other user
	rt.add("GET", "/me/preferences", true, s.handleGetUserPrefs)
	rt.add("PUT", "/me/preferences", true, s.handlePutUserPrefs)
	// Every other signed-in route names the capability it needs
	// (roles.go); TestEveryRouteDeclaresCapability enforces this.
	// members and roles
	rt.addCap("GET", "/roles", "organization.read", s.handleRoles)
	rt.addCap("GET", "/members", "organization.read", s.handleListMembers)
	rt.addCap("POST", "/members", "access.manage", s.handleCreateMember)
	rt.addCap("PATCH", "/members/{id}", "access.manage", s.handleUpdateMember)
	rt.addCap("DELETE", "/members/{id}", "access.manage", s.handleDeleteMember)
	// plans and orders
	rt.add("GET", "/plans", false, s.handlePlans)
	rt.addCap("POST", "/checkout", "billing.manage", s.handleCheckout)
	rt.addCap("GET", "/orders", "billing.read", s.handleOrders)
	// locations
	rt.addCap("GET", "/locations", "location.read", s.handleListLocations)
	rt.addCap("POST", "/locations", "location.manage", s.handleCreateLocation)
	rt.addCap("GET", "/locations/{id}", "location.read", s.handleGetLocation)
	rt.addCap("PUT", "/locations/{id}", "location.manage", s.handleUpdateLocation)
	rt.addCap("DELETE", "/locations/{id}", "location.manage", s.handleDeleteLocation)
	// datasets
	rt.addCap("GET", "/datasets", "source.read", s.handleListDatasets)
	rt.addCap("POST", "/datasets/sample", "source.write", s.handleSampleDataset)
	rt.addCap("POST", "/datasets/upload", "source.write", s.handleUploadDataset)
	rt.addCap("GET", "/datasets/{id}", "source.read", s.handleGetDataset)
	rt.addCap("GET", "/templates/input.xlsx", "source.read", s.handleInputTemplate)
	// library
	// Catalogue metadata is product information, not tenant data, so the
	// listing and entries are public (landing/coverage pages). Rendering a
	// preview costs compute and stays behind a session.
	rt.add("GET", "/library", false, s.handleLibrary)
	rt.add("GET", "/library/{id}", false, s.handleLibraryEntry)
	rt.addCap("GET", "/library/{id}/preview.pdf", "output.read", s.handleLibraryPreview)
	// compliance
	rt.addCap("GET", "/regime", "workspace.read", s.handleRegime)
	rt.addCap("GET", "/parameters", "workspace.read", s.handleParameters)
	rt.addCap("POST", "/validations", "validation.run", s.handleValidations)
	rt.addCap("POST", "/restructure", "validation.run", s.handleRestructure)
	// Applicability computes without storing anything; reviewers and
	// auditors may ask it.
	rt.addCap("POST", "/applicability", "applicability.read", s.handleApplicability)
	// bundles
	rt.addCap("POST", "/bundles", "output.create", s.handleCreateBundle)
	rt.addCap("GET", "/bundles", "output.read", s.handleListBundles)
	rt.addCap("GET", "/bundles/{id}", "output.read", s.handleGetBundle)
	rt.addCap("GET", "/bundles/{id}/download.zip", "output.read", s.handleDownloadBundle)
	rt.addCap("GET", "/bundles/{id}/items/{file}", "output.read", s.handleBundleItemPDF)
	// returns and remittance calendar
	rt.addCap("GET", "/returns", "return.read", s.handleListReturns)
	rt.addCap("POST", "/returns/{id}/status", "return.write", s.handleSetReturnStatus)
	// generated return files (returns_generate.go): creating one is an
	// output, downloading it is charged like a bundle download.
	rt.addCap("POST", "/returns/{id}/generate", "output.create", s.handleGenerateReturn)
	rt.addCap("GET", "/returns/{id}/generation", "output.read", s.handleGetReturnGeneration)
	rt.addCap("GET", "/returns/{id}/files/{name}", "output.read", s.handleReturnFile)
	// MySpace conversation: each user's own transcript (myspace.go). Every
	// signed-in role, auditors included, may keep their own history.
	rt.addCap("GET", "/myspace/conversation", "myspace.use", s.handleGetConversation)
	rt.addCap("POST", "/myspace/messages", "myspace.use", s.handlePostMessage)
	rt.addCap("DELETE", "/myspace/conversation", "myspace.use", s.handleClearConversation)
	// statutory display notices and abstracts (notices.go)
	s.noticeRoutes()
	s.registerServiceRoutes()      // phase 2 C: managed service and return workbench (service.go, workbench.go)
	s.registerAdminRoutes(rt)      // phase 2: administration (admin_routes.go)
	s.registerGovernanceRoutes(rt) // phase 2 D: governance GOV01–GOV05 (gov.go)
	s.registerReviewRoutes()       // phase 2 B: approvals, facts, requests, advisory, delivery, mapping
	s.registerOrgRoutes()          // phase 2 A: entities, portfolios, contracts, work context
	s.registerScopeRoutes()        // phase 2 H: scope, evidence, insights, tasks (scope.go)
	s.registerRuleRoutes(rt)       // workstream F: rule catalogue and validation masters (rules_catalogue.go)
	s.registerAmendRoutes()        // phase 2 O2: amendments after lock (amend.go)
	s.registerNoticeProofRoutes()  // phase 2 O2: display-notice proof (notice_proof.go)
	s.registerYearEndRoutes()      // phase 2 O2: year-end consolidation (yearend.go)
	s.registerAlertRoutes()        // phase 2 N: compliance calendar, reminders, outbox, penalty reference (alerts.go)
	s.registerQuickRoutes(rt)      // phase 2 Q: quick bundles, saved presets, bundle output (bundle_quick.go)
	s.registerTemplateRoutes()     // workstream T: tailored input template (template_tailored.go)
	s.registerReadinessRoutes()    // workstream T: register readiness ledger (readiness_ledger.go)
	s.registerBulkRoutes()         // workstream U: bulk uploads and intake formats (bulk_import.go, intake_formats.go)
	s.registerLayersRoutes()       // workstream P: layered applicability (applicability_layers.go)
	s.registerConnectorRoutes()    // workstream I: HRMS connectors and sister-module connectors (connectors.go)
	s.registerFreshnessRoutes(rt)  // workstream V: parameter freshness (freshness.go)
	s.registerSettingsRoutes(rt)   // workstream K: settings and decisions registry (settings.go)
	s.registerEmpDocRoutes(rt)     // workstream O1: employee documents, signing, print profiles (empdocs.go)

	// workstream Y: contractor compliance (ccompliance.go)
	s.registerContractorComplianceRoutes()
	s.registerServiceClientRoutes() // reusable services called through their client (services_client.go)
	s.registerAIRoutes()            // workstream AI: self-hosted models, assistant fallback, mapping assist, OCR vision, advisory drafts (ai_*.go)
	s.registerDocReviewRoutes()     // workstream DR: document review service (docreview_http.go)
}

// repoErr maps repository errors to API errors (ErrNotFound → 404).
func repoErr(err error) *apiError {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return errNotFoundAPI
	case errors.Is(err, ErrConflict):
		return errf(http.StatusConflict, "conflict", "conflict")
	default:
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
}
