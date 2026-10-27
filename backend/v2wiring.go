package main

import (
	"fmt"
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

// buildV2 wires the v2 product API: the embedded format catalogue, the
// compliance engine, the Karma statutory renderer and the platform server.
// Its data lives under DATA_DIR/v2, separate from the legacy workspace store.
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
	srv, err := platform.NewServer(platform.Config{
		DataDir:          v2dir,
		Clock:            time.Now,
		SecureCookies:    getenv("RECORDS_SECURE_COOKIES") == "true",
		TestModePayments: testPayments,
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
	// A named platform administrator for a staging or production deployment
	// (deploy/staging/install.sh): e-mail in RECORDS_BOOTSTRAP_ADMIN_EMAIL,
	// password in the secret file RECORDS_BOOTSTRAP_ADMIN_PASSWORD_FILE.
	// Created once; an existing account is never changed.
	if email := getenv("RECORDS_BOOTSTRAP_ADMIN_EMAIL"); email != "" {
		pw, err := os.ReadFile(getenv("RECORDS_BOOTSTRAP_ADMIN_PASSWORD_FILE"))
		if err != nil {
			srv.Close()
			return nil, nil, fmt.Errorf("RECORDS_BOOTSTRAP_ADMIN_EMAIL is set but its password file cannot be read: %w", err)
		}
		created, err := srv.BootstrapAdmin(email, getenv("RECORDS_BOOTSTRAP_ADMIN_NAME"), strings.TrimRight(string(pw), "\r\n"))
		if err != nil {
			srv.Close()
			return nil, nil, err
		}
		if created {
			log.Printf("bootstrap: platform administrator %s created", email)
		}
	}
	h, closeSvc, err := wireServices(srv, engine, getenv)
	if err != nil {
		srv.Close()
		return nil, nil, err
	}
	return h, func() { closeSvc(); srv.Close() }, nil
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
