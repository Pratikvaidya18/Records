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
		DatabaseURL:      databaseDSN(getenv),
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
	// The desk seats are created once with the shared password; an existing
	// password is never overwritten unless RECORDS_RESET_DESK_PASSWORDS=on.
	resetDesk, err := resetDeskPasswords(getenv)
	if err != nil {
		srv.Close()
		return nil, nil, err
	}
	if resetDesk {
		log.Printf("RECORDS_RESET_DESK_PASSWORDS=on: every Karma desk sign-in is set back to the shared password; turn it off again")
	}
	if err := srv.EnsureKarmaDesk(resetDesk); err != nil {
		log.Printf("karma desk sign-ins were not checked: %v", err)
	}
	legacyGate = srv.LegacyGate // legacy /api/* requires sign-in (platform/legacy_gate.go)
	return srv.Handler(), srv.Close, nil
}

// resetDeskPasswords reads RECORDS_RESET_DESK_PASSWORDS: "on" puts every
// Karma desk sign-in back to the shared password at start-up; unset or "off"
// (the default) leaves existing passwords alone.
func resetDeskPasswords(getenv func(string) string) (bool, error) {
	switch v := getenv("RECORDS_RESET_DESK_PASSWORDS"); v {
	case "on":
		return true, nil
	case "", "off":
		return false, nil
	default:
		return false, fmt.Errorf("RECORDS_RESET_DESK_PASSWORDS must be on or off, got %q", v)
	}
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
