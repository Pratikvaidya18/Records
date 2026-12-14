package main

import (
	"context"
	"fmt"
	"interim-registers/internal/objects"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/platform"
	"interim-registers/returnsout"
	"interim-registers/statutory"
)

// databaseDSN is the staging secret file when RECORDS_DATABASE_URL is unset.
// The file is what deploy/compose already mounts. A configured file that
// cannot be read is a startup failure, not a silent fall back to the JSON file.
func databaseDSN(getenv func(string) string) string {
	if s := strings.TrimSpace(getenv("RECORDS_DATABASE_URL")); s != "" {
		return s
	}
	path := strings.TrimSpace(getenv("RECORDS_PG_DSN_FILE"))
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "invalid://" + path
	}
	return strings.TrimSpace(string(b))
}

// buildV2 wires the v2 product API: the embedded format catalogue, the
// compliance engine, the Karma statutory renderer and the platform server.
// Its data lives under DATA_DIR/v2, separate from the legacy workspace store.
// sessionHintShell adds the readable session hint cookie to SPA shell responses.
func sessionHintShell(next http.Handler) http.Handler {
	return platform.SessionHintShell(v2srv, next)
}

// v2srv is the Records v2 server built by buildV2 (nil when it is not built).
var v2srv *platform.Server

func buildV2(dataDir string, getenv func(string) string) (http.Handler, func(), error) {
	lib, err := library.Load()
	if err != nil {
		return nil, nil, fmt.Errorf("format catalogue: %w", err)
	}
	engine, err := compliance.New()
	if err != nil {
		return nil, nil, fmt.Errorf("compliance parameters: %w", err)
	}
	formats := getenv("RECORDS_FORMATS_DIR")
	if formats == "" {
		formats = filepath.Join("..", "formats", "source")
	}
	if formats, err = filepath.Abs(formats); err != nil {
		return nil, nil, err
	}
	if info, err := os.Stat(formats); err != nil || !info.IsDir() {
		return nil, nil, fmt.Errorf("RECORDS_FORMATS_DIR %q is not a directory", formats)
	}
	renderer := statutory.New(statutory.Config{FormatsDir: formats})
	v2dir := filepath.Join(dataDir, "v2")
	if err := os.MkdirAll(v2dir, 0o700); err != nil {
		return nil, nil, err
	}
	testPayments, err := testModePayments(getenv)
	if err != nil {
		return nil, nil, err
	}
	// Artefact object storage (internal/objects; docs/architecture/phase2-next.md (d)).
	// Unset RECORDS_OBJECT_STORE keeps artefacts in DataDir as before.
	objStore, err := objects.FromEnv(getenv)
	if err != nil {
		return nil, nil, err
	}
	srv, err := platform.NewServer(platform.Config{
		Objects:               objStore,
		ObjectsDualWrite:      getenv("RECORDS_OBJECT_DUAL_WRITE") != "off",
		ObjectsNoDiskFallback: getenv("RECORDS_OBJECT_DISK_FALLBACK") == "off",
		DataDir:               v2dir,
		DatabaseURL:           databaseDSN(getenv),
		Clock:                 time.Now,
		SecureCookies:         getenv("RECORDS_SECURE_COOKIES") == "true",
		TrustedProxies:        strings.Split(getenv("RECORDS_TRUSTED_PROXIES"), ","),
		TestModePayments:      testPayments,
	}, lib, renderer, engine)
	if err != nil {
		return nil, nil, err
	}
	// Return upload/statement files (EPF ECR, ESIC, PT) from the same
	// parameters and renderer.
	// The owner's return templates (formats/returns_karma_v0.9) sit next to
	// formats/source unless RECORDS_RETURN_TEMPLATES_DIR says otherwise.
	templates := getenv("RECORDS_RETURN_TEMPLATES_DIR")
	if templates == "" {
		templates = filepath.Join(filepath.Dir(formats), "returns_karma_v0.9")
	}
	if info, err := os.Stat(templates); err != nil || !info.IsDir() {
		templates = "" // template-based files are then reported as unavailable
	}
	srv.SetReturnGenerator(returnsout.New(engine, renderer, returnsout.Config{TemplatesDir: templates}))
	// Statutory display notices and abstracts (notices_wiring.go, D-016).
	wireNotices(srv, formats, getenv)
	// Online payment through Razorpay, only when all three keys are set in
	// the environment (admin_payments.go). Without them the Pay button is
	// disabled and bank-transfer invoices still work.
	if rz, ok := platform.RazorpayConfigFromEnv(getenv); ok {
		srv.SetPaymentProvider(platform.NewRazorpay(rz))
	}
	// MySpace SMERA/LLM assistant (myspace_llm.go), only when RECORDS_LLM_API_URL
	// and RECORDS_LLM_API_KEY are set. Organisations still opt in from MySpace
	// settings; the URL, key and model are never stored or returned.
	platform.RegisterLLMProviderFromEnv(getenv)
	seed, err := seedDemo(getenv)
	if err != nil {
		srv.Close()
		return nil, nil, err
	}
	if seed {
		if err := srv.SeedDemo(); err != nil {
			srv.Close()
			return nil, nil, fmt.Errorf("seeding the synthetic demo organisation: %w", err)
		}
		if err := srv.SeedPlatform(); err != nil { // phase 2: platform org and its personas (seed_platform.go)
			srv.Close()
			return nil, nil, fmt.Errorf("seeding the synthetic platform organisation: %w", err)
		}
	}
	if getenv("RECORDS_PURGE_SYNTHETIC") == "on" {
		if err := srv.FreshKarmaDesk(); err != nil {
			srv.Close()
			return nil, nil, fmt.Errorf("removing invented companies: %w", err)
		}
		if err := srv.PurgeSampleDatasets(); err != nil {
			srv.Close()
			return nil, nil, fmt.Errorf("removing synthetic demo datasets: %w", err)
		}
	}
	// Desk seats are created only when missing, never with a shared password,
	// and an existing password is never reset at start-up.
	if v := getenv("RECORDS_RESET_DESK_PASSWORDS"); v != "" && v != "off" {
		log.Printf("RECORDS_RESET_DESK_PASSWORDS is no longer supported and was ignored; desk passwords are changed by each person (docs/security/STAFF_PASSWORD_ROTATION.md)")
	}
	if err := srv.EnsureKarmaDesk(); err != nil {
		log.Printf("karma desk sign-ins were not checked: %v", err)
	}
	if objStore != nil && getenv("RECORDS_OBJECT_BACKFILL") == "on" {
		// Copy legacy DataDir artefacts into the object store in the
		// background; reads fall back to disk until each file is copied.
		go func() {
			rep, err := srv.BackfillArtifacts(context.Background())
			log.Printf("artefact backfill: scanned=%d uploaded=%d already=%d orphans=%d conflicts=%d failed=%d err=%v",
				rep.Scanned, rep.Uploaded, rep.Already, rep.Orphans, rep.Conflicts, rep.Failed, err)
		}()
	}
	legacyGate = srv.LegacyGate // legacy /api/* requires sign-in (platform/legacy_gate.go)
	v2srv = srv                 // session hint cookie on the SPA shell (platform/session_hint.go)
	return srv.Handler(), srv.Close, nil
}

// seedDemo decides whether the fixed synthetic demo organisation and its
// persona accounts (public password, docs/project/PRODUCT_WALKTHROUGH.md)
// are created at start-up. RECORDS_SEED_DEMO is "on" or "off"; when unset
// it is on only in the synthetic-only demo, and it may never be on outside it.
func seedDemo(getenv func(string) string) (bool, error) {
	synthetic := getenv("RECORDS_DEVELOPMENT_MODE") == "synthetic-only"
	switch v := getenv("RECORDS_SEED_DEMO"); v {
	case "", "on":
		if v == "on" && !synthetic {
			return false, fmt.Errorf("RECORDS_SEED_DEMO=on requires RECORDS_DEVELOPMENT_MODE=synthetic-only")
		}
		return synthetic, nil
	case "off":
		return false, nil
	default:
		return false, fmt.Errorf("RECORDS_SEED_DEMO must be on or off, got %q", v)
	}
}

// testModePayments decides whether the TEST MODE checkout (which grants
// entitlements without taking payment) is enabled. RECORDS_TEST_MODE_PAYMENTS
// is "on" or "off"; when unset it is on only in the synthetic-only demo.
func testModePayments(getenv func(string) string) (bool, error) {
	switch v := getenv("RECORDS_TEST_MODE_PAYMENTS"); v {
	case "on":
		return true, nil
	case "off":
		return false, nil
	case "":
		return getenv("RECORDS_DEVELOPMENT_MODE") == "synthetic-only", nil
	default:
		return false, fmt.Errorf("RECORDS_TEST_MODE_PAYMENTS must be on or off, not %q", v)
	}
}
