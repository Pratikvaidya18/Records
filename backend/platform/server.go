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
	"log"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"interim-registers/internal/identity"
	"interim-registers/internal/objects"
	"interim-registers/workforce"
)

// Config configures the platform server.
type Config struct {
	DataDir          string
	Clock            func() time.Time
	SecureCookies    bool
	TestModePayments bool
	// DatabaseURL is the Postgres DSN. When set, the platform document is
	// stored there and the JSON file is a cache of the last commit.
	DatabaseURL string
	// TrustedProxies lists the reverse proxies (IPs or CIDRs) whose
	// X-Real-IP / X-Forwarded-For headers name the real client. Loopback is
	// always trusted. Empty: only loopback (client_ip.go).
	TrustedProxies []string
	// LoginRateMax sign-in attempts per client IP within LoginRateWindow
	// (auth_sessions.go). Both zero: RECORDS_LOGIN_RATE_LIMIT or the
	// default (100 per 5 minutes). Negative max disables the limit.
	LoginRateMax    int
	LoginRateWindow time.Duration
	// Objects, when set, stores artefacts (bundle PDFs/ZIPs, return files,
	// notice packs) under tenant/<org>/ keys instead of only in DataDir
	// (objects_artifacts.go). Nil keeps the DataDir files exactly as before.
	Objects objects.Store
	// ObjectsDualWrite also writes each artefact to its DataDir path while
	// Objects is set, so switching the store off again loses nothing.
	ObjectsDualWrite bool
	// ObjectsNoDiskFallback stops serving DataDir copies that are missing
	// from the object store (set after a clean backfill).
	ObjectsNoDiskFallback bool
}

// Server serves the v2 API. Create with NewServer; call Close to stop the
// bundle workers.
type Server struct {
	mfaMu         sync.Mutex
	mfaChallenges map[string]mfaChallenge
	cfg           Config
	repo          Repository
	arts          ArtifactStore
	lib           workforce.Library
	rend          workforce.Renderer
	comp          workforce.Compliance
	router        *router
	limiter       *loginLimiter
	limits        identity.LimiterStore // sign-in window, lockout, shared links (limiter_store.go)
	proxies       []*net.IPNet          // trusted reverse proxies (client_ip.go)
	jobs          *jobRunner
	retgen        workforce.ReturnGenerator // optional (SetReturnGenerator)
	notices       noticeHolder              // notices packs (notices.go; SetNoticeGenerator)
	imports       onboardingImports         // onboarding workbook imports (onboarding_import.go)
	gov           govHolder                 // phase 2 D: governance runtime (gov.go)
	security      securityHolder            // session-cookie flags (admin_security_settings.go)
	sessMeta      sessionMetaHolder         // session list, last seen, sign-in rate window (auth_sessions.go)

	checkoutMu sync.Mutex // serialises idempotency-key handling
	chargeMu   sync.Mutex // serialises trial download charging
	bundleMu   sync.Mutex // serialises the per-org active-bundle cap
	membersMu  sync.Mutex // serialises member changes (last-admin rule)
	returnsMu  sync.Mutex // serialises stored return-file generations
	previewSem chan struct{}
	dummyHash  string
	admin      adminRuntime  // phase 2: administration (admin_routes.go)
	quick      quickRuntime  // phase 2 Q: saved preset schedule (bundle_saved.go)
	alerts     alertsHolder  // phase 2 N: compliance alerts and reminders (alerts.go)
	holidays   holidayHolder // configurable holiday calendar (holiday_calendar.go)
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
	repo, err := OpenFileStoreDSN(cfg.DataDir, cfg.Clock, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	s := &Server{previewSem: make(chan struct{}, maxConcurrentPreviews),
		cfg:  cfg,
		repo: repo,
		arts: fsArtifacts{root: filepath.Clean(cfg.DataDir)},
		lib:  lib,
		rend: r,
		comp: c,
	}
	if cfg.Objects != nil {
		oa := newObjectArtifacts(cfg.Objects, cfg.DataDir, cfg.ObjectsDualWrite)
		oa.fallback = !cfg.ObjectsNoDiskFallback
		oa.owns = s.artifactOwner
		s.arts = oa
	}
	s.limits = limiterStoreFor(repo)
	s.limiter = newLoginLimiter(s.limits, cfg.Clock)
	if s.proxies, err = parseTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, err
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
func (s *Server) Handler() http.Handler {
	// Phase 2 step 2: with 2+ replicas, pick up commits made by another
	// replica before serving, so every request sees the latest revision.
	type refresher interface{ Refresh(context.Context) error }
	f, ok := s.repo.(refresher)
	if !ok {
		return s.router
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := f.Refresh(r.Context()); err != nil {
			log.Printf("platform: refresh document: %v", err)
		}
		s.router.ServeHTTP(w, r)
	})
}

// Close stops the bundle workers (in-flight items finish first).
func (s *Server) Close() {
	s.stopQuick() // phase 2 Q: before the workers, so no scheduled bundle is queued after they stop
	s.jobs.stop()
	s.stopNotices()
	s.imports.stop()
	s.stopAdmin()
	s.stopAlerts() // phase 2 N: reminder scheduler (alerts.go)
}

func (s *Server) now() time.Time { return s.cfg.Clock().UTC() }

func (s *Server) routes() {
	rt := s.router
	// auth
	rt.add("POST", "/auth/register", false, s.handleRegister)
	rt.add("POST", "/auth/login", false, s.handleLogin)
	s.registerMFARoutes(rt)
	s.registerSessionRoutes(rt) // session list and revocation (auth_sessions.go)
	rt.add("POST", "/auth/forgot-password", false, s.handleForgotPassword)
	rt.add("POST", "/auth/reset-password", false, s.handleResetPassword)
	rt.addCap("POST", "/auth/change-password", "workspace.read", s.handleChangePassword)
	rt.routes = append(rt.routes, route{method: "POST", segs: splitPath("/auth/logout"), csrf: true, logoutSoftCSRF: true, h: s.handleLogout})
	rt.add("GET", "/me", true, s.handleMe)
	// Every other signed-in route names the capability it needs
	// (roles.go); TestEveryRouteDeclaresCapability enforces this.
	// members and roles
	rt.addCap("GET", "/roles", "organization.read", s.handleRoles)
	rt.addCap("GET", "/members", "organization.read", s.handleListMembers)
	rt.addCap("POST", "/members", "access.manage", s.handleCreateMember)
	rt.addCap("PATCH", "/members/{id}", "access.manage", s.handleUpdateMember)
	rt.addCap("DELETE", "/members/{id}", "access.manage", s.handleDeleteMember)
	rt.addCap("GET", "/uam/catalogue", "workspace.read", s.handleUAMCatalogue)
	rt.addCap("GET", "/members/{id}/grants", "workspace.read", s.handleUAMGet)
	rt.addCap("PUT", "/members/{id}/grants", "workspace.read", s.handleUAMPut)
	rt.addCap("GET", "/uam/roles", "workspace.read", s.handleUAMRoles)
	rt.addCap("PUT", "/uam/roles", "workspace.read", s.handleUAMRolePut)
	// plans and orders
	rt.add("GET", "/plans", false, s.handlePlans)
	rt.addCap("POST", "/checkout", "billing.manage", s.handleCheckout)
	rt.addCap("GET", "/orders", "billing.read", s.handleOrders)
	// locations
	rt.addCap("GET", "/locations", "location.read", s.handleListLocations)
	rt.addCap("POST", "/locations", "location.manage", s.handleCreateLocation)
	rt.addCap("POST", "/locations/merge", "location.manage", s.handleMergeLocations)
	rt.addCap("POST", "/locations/unmerge", "location.manage", s.handleUnmergeLocations)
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
	rt.addCap("GET", "/validation/trainee-register", "validation.read", s.handleTraineeRegisterGet)
	rt.addCap("PUT", "/validation/trainee-register", "rule.write", s.handleTraineeRegisterPut)
	rt.addCap("POST", "/restructure", "validation.run", s.handleRestructure)
	// Applicability computes without storing anything; reviewers and
	// auditors may ask it.
	rt.addCap("POST", "/applicability", "applicability.read", s.handleApplicability)
	// bundles
	rt.addCap("POST", "/bundles", "output.create", s.handleCreateBundle)
	rt.addCap("GET", "/runs/{id}", "output.read", s.handleGetScaleRun)
	rt.addCap("GET", "/bundles", "output.read", s.handleListBundles)
	rt.addCap("GET", "/bundles/{id}", "output.read", s.handleGetBundle)
	rt.addCap("GET", "/bundles/{id}/download.zip", "output.read", s.handleDownloadBundle)
	rt.addCap("GET", "/bundles/{id}/advisory.pdf", "output.read", s.handleBundleAdvisoryPDF)
	rt.addCap("GET", "/bundles/{id}/items/{file}", "output.read", s.handleBundleItemPDF)
	rt.addCap("GET", "/mandates/signatories", "organization.read", s.handleListSignatories)
	rt.addCap("POST", "/mandates/signatories", "organization.manage", s.handleAssignSignatory)
	rt.addCap("POST", "/mandates/signatures", "output.create", s.handleSignMandate)
	rt.addCap("GET", "/mandates/check", "output.read", s.handleCheckMandate)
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
	rt.addCap("GET", "/myspace/conversation", "workspace.read", s.handleGetConversation)
	rt.addCap("POST", "/myspace/messages", "workspace.read", s.handlePostMessage)
	rt.addCap("DELETE", "/myspace/conversation", "workspace.read", s.handleClearConversation)
	// MySpace packs and per-organisation configuration (myspace_config.go)
	s.registerMySpaceConfigRoutes(rt)
	// statutory display notices and abstracts (notices.go)
	s.noticeRoutes()
	s.registerServiceRoutes()      // phase 2 C: managed service and return workbench (service.go, workbench.go)
	s.registerAdminRoutes(rt)      // phase 2: administration (admin_routes.go)
	s.registerGovernanceRoutes(rt) // phase 2 D: governance GOV01–GOV05 (gov.go)
	s.registerReviewRoutes()       // phase 2 B: approvals, facts, requests, advisory, delivery, mapping
	s.registerOrgRoutes()          // phase 2 A: entities, portfolios, contracts, work context
	s.registerScopeRoutes()        // phase 2 H: scope, evidence, insights, tasks (scope.go)
	s.registerRuleRoutes(rt)       // workstream F: rule catalogue and validation masters (rules_catalogue.go)
	s.registerAlertRoutes()        // phase 2 N: compliance calendar, reminders, outbox, penalty reference (alerts.go)
	s.registerExcelRoutes(rt)
	s.registerPayrollRoutes(rt)
	s.registerQuickRoutes(rt)   // phase 2 Q: quick bundles, saved presets, bundle output (bundle_quick.go)
	s.registerTemplateRoutes()  // workstream T: tailored input template (template_tailored.go)
	s.registerHolidayRoutes(rt) // Settings → Holiday calendar (holiday_calendar.go)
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
		return storageErr(err)
	}
}
