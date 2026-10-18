// Package platform is the Records v2 HTTP API (/api/v2): accounts and
// sessions, organisations and locations, workforce datasets (synthetic
// sample, input template, upload), the format library, compliance checks,
// bundle jobs and TEST-MODE checkout. It depends only on the shared
// contracts in package workforce; the catalogue, renderer and compliance
// engine are injected.
package platform

import (
	"errors"
	"net/http"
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

	checkoutMu sync.Mutex // serialises idempotency-key handling
	chargeMu   sync.Mutex // serialises trial download charging
	bundleMu   sync.Mutex // serialises the per-org active-bundle cap
	previewSem chan struct{}
	dummyHash  string
}

// NewServer opens the store under cfg.DataDir and starts the bundle worker
// pool (2 workers).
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
	repo, err := OpenFileStore(cfg.DataDir, cfg.Clock)
	if err != nil {
		return nil, err
	}
	s := &Server{previewSem: make(chan struct{}, maxConcurrentPreviews),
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
	s.jobs = newJobRunner(s, 2)
	if err := s.recoverInterruptedBundles(); err != nil {
		s.jobs.stop()
		return nil, err
	}
	return s, nil
}

// Handler serves every route under /api/v2. It may be mounted with or
// without the /api/v2 prefix stripped.
func (s *Server) Handler() http.Handler { return s.router }

// Close stops the bundle workers (in-flight items finish first).
func (s *Server) Close() { s.jobs.stop() }

func (s *Server) now() time.Time { return s.cfg.Clock().UTC() }

func (s *Server) routes() {
	rt := s.router
	// auth
	rt.add("POST", "/auth/register", false, s.handleRegister)
	rt.add("POST", "/auth/login", false, s.handleLogin)
	rt.routes = append(rt.routes, route{method: "POST", segs: splitPath("/auth/logout"), csrf: true, h: s.handleLogout})
	rt.add("GET", "/me", true, s.handleMe)
	// plans and orders
	rt.add("GET", "/plans", false, s.handlePlans)
	rt.add("POST", "/checkout", true, s.handleCheckout)
	rt.add("GET", "/orders", true, s.handleOrders)
	// locations
	rt.add("GET", "/locations", true, s.handleListLocations)
	rt.add("POST", "/locations", true, s.handleCreateLocation)
	rt.add("GET", "/locations/{id}", true, s.handleGetLocation)
	rt.add("PUT", "/locations/{id}", true, s.handleUpdateLocation)
	rt.add("DELETE", "/locations/{id}", true, s.handleDeleteLocation)
	// datasets
	rt.add("GET", "/datasets", true, s.handleListDatasets)
	rt.add("POST", "/datasets/sample", true, s.handleSampleDataset)
	rt.add("POST", "/datasets/upload", true, s.handleUploadDataset)
	rt.add("GET", "/datasets/{id}", true, s.handleGetDataset)
	rt.add("GET", "/templates/input.xlsx", true, s.handleInputTemplate)
	// library
	// Catalogue metadata is product information, not tenant data, so the
	// listing and entries are public (landing/coverage pages). Rendering a
	// preview costs compute and stays behind a session.
	rt.add("GET", "/library", false, s.handleLibrary)
	rt.add("GET", "/library/{id}", false, s.handleLibraryEntry)
	rt.add("GET", "/library/{id}/preview.pdf", true, s.handleLibraryPreview)
	// compliance
	rt.add("GET", "/regime", true, s.handleRegime)
	rt.add("GET", "/parameters", true, s.handleParameters)
	rt.add("POST", "/validations", true, s.handleValidations)
	rt.add("POST", "/restructure", true, s.handleRestructure)
	rt.add("POST", "/applicability", true, s.handleApplicability)
	// bundles
	rt.add("POST", "/bundles", true, s.handleCreateBundle)
	rt.add("GET", "/bundles", true, s.handleListBundles)
	rt.add("GET", "/bundles/{id}", true, s.handleGetBundle)
	rt.add("GET", "/bundles/{id}/download.zip", true, s.handleDownloadBundle)
	rt.add("GET", "/bundles/{id}/items/{file}", true, s.handleBundleItemPDF)
	// returns and remittance calendar
	rt.add("GET", "/returns", true, s.handleListReturns)
	rt.add("POST", "/returns/{id}/status", true, s.handleSetReturnStatus)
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
