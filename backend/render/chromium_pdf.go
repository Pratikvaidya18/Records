package render

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// PDF engine selection. RECORDS_PDF_ENGINE is explicit; unset keeps the
// historical PyMuPDF path so nothing changes silently.
const (
	EnginePyMuPDF  = "pymupdf"
	EngineChromium = "chromium"
)

// Time limits for one render or print job and its helper processes
// (values unchanged; previously written inline at each call site).
const (
	renderTimeout          = 90 * time.Second // one draft render (PyMuPDF) or one Chromium print
	chromiumVersionTimeout = 15 * time.Second // the `chromium --version` probe
	childWaitDelay         = 2 * time.Second  // grace for a killed child's pipes to close
)

type pdfEngine struct {
	Name         string
	SelectedBy   string
	ChromiumPath string // as configured (absolute)
	Resolved     string // symlink-resolved executable actually run
	SHA256       string // sha256 of Resolved, verified against the pin when set
	Pinned       bool
}

func engineBlocked(field, msg string) *BlockedError {
	return &BlockedError{Blockers: []Blocker{{Code: "PDF_ENGINE_UNAVAILABLE", Field: field, Message: msg}}}
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

func selectPDFEngine() (*pdfEngine, error) {
	v, set := os.LookupEnv("RECORDS_PDF_ENGINE")
	switch {
	case !set || v == "":
		return &pdfEngine{Name: EnginePyMuPDF, SelectedBy: "default"}, nil
	case v == EnginePyMuPDF:
		return &pdfEngine{Name: EnginePyMuPDF, SelectedBy: "RECORDS_PDF_ENGINE"}, nil
	case v != EngineChromium:
		return nil, engineBlocked("RECORDS_PDF_ENGINE", "Unsupported PDF engine; use pymupdf or chromium")
	}
	e := &pdfEngine{Name: EngineChromium, SelectedBy: "RECORDS_PDF_ENGINE", ChromiumPath: os.Getenv("RECORDS_CHROMIUM_PATH")}
	if e.ChromiumPath == "" || !filepath.IsAbs(e.ChromiumPath) {
		return nil, engineBlocked("RECORDS_CHROMIUM_PATH", "Chromium engine requires RECORDS_CHROMIUM_PATH as an absolute executable path")
	}
	resolved, err := filepath.EvalSymlinks(e.ChromiumPath)
	if err != nil {
		return nil, engineBlocked("RECORDS_CHROMIUM_PATH", "Configured Chromium executable does not exist")
	}
	fi, err := os.Stat(resolved)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0111 == 0 {
		return nil, engineBlocked("RECORDS_CHROMIUM_PATH", "Configured Chromium path is not an executable regular file")
	}
	e.Resolved = resolved
	f, err := os.Open(resolved)
	if err != nil {
		return nil, engineBlocked("RECORDS_CHROMIUM_PATH", "Configured Chromium executable is not readable")
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return nil, engineBlocked("RECORDS_CHROMIUM_PATH", "Configured Chromium executable could not be hashed")
	}
	e.SHA256 = hex.EncodeToString(h.Sum(nil))
	// The pin is mandatory: an unpinned browser must not render outputs. It
	// covers the main executable only; its shared libraries and resource packs
	// must come from a root-owned, read-only installation (see README).
	pin := os.Getenv("RECORDS_CHROMIUM_SHA256")
	if !sha256Hex.MatchString(pin) {
		return nil, engineBlocked("RECORDS_CHROMIUM_SHA256", "Chromium engine requires RECORDS_CHROMIUM_SHA256 (64 lowercase hex characters)")
	}
	if pin != e.SHA256 {
		return nil, engineBlocked("RECORDS_CHROMIUM_SHA256", "Chromium executable does not match the pinned SHA-256")
	}
	e.Pinned = true
	return e, nil
}

// EngineIdentity names the configured PDF engine without running or hashing
// anything, so output manifests (and their digests) distinguish engines.
func EngineIdentity() map[string]string {
	v := os.Getenv("RECORDS_PDF_ENGINE")
	if v == "" {
		v = EnginePyMuPDF
	}
	id := map[string]string{"name": v}
	if v == EngineChromium {
		id["chromium_sha256_pin"] = os.Getenv("RECORDS_CHROMIUM_SHA256")
		id["html_grid_version"] = htmlGridVersion
	}
	return id
}

// reverifyPinned re-hashes the resolved executable immediately before it is
// run, narrowing the window between the pin check and execution.
func reverifyPinned(e *pdfEngine) error {
	f, err := os.Open(e.Resolved)
	if err != nil {
		return engineBlocked("RECORDS_CHROMIUM_PATH", "Configured Chromium executable is not readable")
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil || hex.EncodeToString(h.Sum(nil)) != e.SHA256 {
		return engineBlocked("RECORDS_CHROMIUM_SHA256", "Chromium executable changed after its pin was verified")
	}
	return nil
}

// runGroup uses the same process-group kill pattern as the Python helper call.
func runGroup(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = childWaitDelay
	out, err := cmd.CombinedOutput()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return out, err
}

var chromiumVersionRe = regexp.MustCompile(`^(?:Chromium|Google Chrome|Chrome)(?: for Testing)? [0-9]+(?:\.[0-9]+){1,3}\b`)

// chromiumVersionLine returns the first line of a Chromium --version
// transcript that names the browser. Combined stdout and stderr can carry a
// diagnostic ahead of that line.
func chromiumVersionLine(out string) (string, bool) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if chromiumVersionRe.MatchString(line) {
			return line, true
		}
	}
	return "", false
}

func chromiumArgs(dir string, root bool) []string {
	args := []string{"--headless"}
	if root {
		// Only when running as uid 0, where Chromium refuses to start sandboxed.
		// Production must run as a non-root user with the sandbox enabled.
		args = append(args, "--no-sandbox")
	}
	return append(args,
		"--disable-gpu",
		"--no-pdf-header-footer",
		// Let the embedded @font-face data finish loading before printing; without
		// this, Kannada could intermittently print before its font was ready.
		"--virtual-time-budget=10000",
		"--run-all-compositor-stages-before-draw",
		"--disable-extensions",
		"--disable-background-networking",
		"--host-resolver-rules=MAP * ~NOTFOUND",
		"--proxy-server=127.0.0.1:9", // closed port: IP literals cannot reach the network either
		"--disable-crash-reporter",
		"--disable-breakpad",
		"--no-first-run",
		"--no-default-browser-check",
		"--user-data-dir="+filepath.Join(dir, "chromium-profile"),
		"--print-to-pdf="+filepath.Join(dir, "draft.pdf"),
		(&url.URL{Scheme: "file", Path: filepath.Join(dir, "draft.html")}).String(),
	)
}

type chromiumOutcome struct {
	PDF        []byte
	HTMLSHA256 string
	Version    string
	Sandbox    bool
	Stats      *gridStats
	Fonts      map[string]string
	PageSizes  [][2]float64
	PDFFonts   []string
	Duration   float64
}

// chromiumPDF builds the controlled HTML from the exact returned XLSX and
// prints it with Chromium, then verifies the PDF against the page plan.
func chromiumPDF(ctx context.Context, eng *pdfEngine, dir string, xlsx []byte) (*chromiumOutcome, error) {
	started := time.Now()
	fonts, err := loadPinnedFonts(dir)
	if err != nil {
		return nil, mapLayout(err)
	}
	wb, err := parseWorkbook(xlsx)
	if err != nil {
		return nil, err
	}
	doc, stats, err := buildHTML(wb, fonts)
	if err != nil {
		return nil, mapLayout(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "draft.html"), doc, 0600); err != nil {
		return nil, err
	}
	for _, d := range []string{"chromium-profile", "home", "cache", "config"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0700); err != nil {
			return nil, err
		}
	}
	env := []string{"HOME=" + filepath.Join(dir, "home"), "XDG_CACHE_HOME=" + filepath.Join(dir, "cache"), "XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "TMPDIR=" + dir, "PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	vctx, vcancel := context.WithTimeout(ctx, chromiumVersionTimeout)
	vout, err := runGroup(vctx, dir, env, eng.Resolved, "--version")
	vcancel()
	version, ok := chromiumVersionLine(string(vout))
	if err != nil || !ok {
		return nil, engineBlocked("RECORDS_CHROMIUM_PATH", fmt.Sprintf("Chromium --version failed or was unrecognised: %.200s", strings.TrimSpace(string(vout))))
	}
	root := noSandbox()
	if err := reverifyPinned(eng); err != nil {
		return nil, err
	}
	pdf, err := printChromium(ctx, eng, dir, env, root) // pdf_slots.go: one retry on a clean exit with no PDF
	if err != nil {
		return nil, err
	}
	sizes, pdfFonts, err := verifyPDF(pdf, stats)
	if err != nil {
		return nil, err
	}
	return &chromiumOutcome{PDF: pdf, HTMLSHA256: Hash(doc), Version: version, Sandbox: !root, Stats: stats, Fonts: fonts.hashes, PageSizes: sizes, PDFFonts: pdfFonts, Duration: time.Since(started).Seconds()}, nil
}

// mapLayout converts the layout subset that render.go's layoutFailure maps for
// Python into the same BlockedError; anything else stays an engine failure.
func mapLayout(err error) error {
	var le *layoutError
	if errors.As(err, &le) {
		switch le.Code {
		case "LAYOUT_AMOUNT_WIDTH", "NUMERIC_CELL_WIDTH_EXCEEDED", "CELL_TEXT_OVERFLOW":
			return &BlockedError{Blockers: []Blocker{{Code: le.Code, Field: le.Coord, Message: "This exact value cannot be rendered legibly in the current draft cell; use a separately reviewed layout. No value was truncated or rounded."}}}
		}
		return fmt.Errorf("draft renderer unavailable or failed: %w", err)
	}
	return err
}

var (
	pageObjRe   = regexp.MustCompile(`/Type\s*/Page\b`)
	pagesCount  = regexp.MustCompile(`/Type\s*/Pages\b[^>]*?/Count\s+(\d+)|/Count\s+(\d+)[^>]*?/Type\s*/Pages\b`)
	mediaBoxRe  = regexp.MustCompile(`/MediaBox\s*\[\s*([-0-9.]+)\s+([-0-9.]+)\s+([-0-9.]+)\s+([-0-9.]+)\s*\]`)
	baseFontRe  = regexp.MustCompile(`/BaseFont\s*/([^\s/<>\[\]()]+)`)
	allowedFont = regexp.MustCompile(`^(?:[A-Z]{6}\+)?(?:LiberationSans|NotoSansKannada)(?:-Regular|-Bold)?$`)
	objStmRe    = regexp.MustCompile(`/Type\s*/ObjStm\b`)
	type3Re     = regexp.MustCompile(`/Subtype\s*/Type3\b`)
)

// verifyPDF fails closed unless the PDF is structurally plausible, has exactly
// the planned number of page objects with the planned page sizes, and embeds
// only the pinned font families (no silent system-font fallback).
func verifyPDF(pdf []byte, st *gridStats) ([][2]float64, []string, error) {
	if len(pdf) < 100 || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, nil, fmt.Errorf("PDF_INVALID: output does not start with %%PDF-")
	}
	tail := pdf[max(0, len(pdf)-2048):]
	if !bytes.Contains(tail, []byte("%%EOF")) {
		return nil, nil, fmt.Errorf("PDF_INVALID: missing %%%%EOF trailer")
	}
	if objStmRe.Match(pdf) {
		return nil, nil, fmt.Errorf("PDF_UNVERIFIABLE: compressed object streams prevent page verification")
	}
	want := len(st.Pages)
	got := len(pageObjRe.FindAll(pdf, -1))
	if got != want {
		return nil, nil, fmt.Errorf("PDF_PAGE_COUNT_MISMATCH: planned %d pages, PDF has %d page objects", want, got)
	}
	maxCount := -1
	for _, m := range pagesCount.FindAllSubmatch(pdf, -1) {
		v := string(m[1]) + string(m[2])
		if n, err := strconv.Atoi(v); err == nil && n > maxCount {
			maxCount = n
		}
	}
	if maxCount != want {
		return nil, nil, fmt.Errorf("PDF_PAGE_COUNT_MISMATCH: planned %d pages, page tree /Count %d", want, maxCount)
	}
	var sizes [][2]float64
	for _, m := range mediaBoxRe.FindAllSubmatch(pdf, -1) {
		var v [4]float64
		for i := range v {
			v[i], _ = strconv.ParseFloat(string(m[i+1]), 64)
		}
		sizes = append(sizes, [2]float64{v[2] - v[0], v[3] - v[1]})
	}
	if len(sizes) != want {
		return nil, nil, fmt.Errorf("PDF_PAGE_SIZE_UNVERIFIED: %d MediaBox entries for %d pages", len(sizes), want)
	}
	plannedA4 := 0
	for _, p := range st.Pages {
		if p.Sheet == "DRAFT_STATUS" {
			plannedA4++
		}
	}
	gotA4 := 0
	for _, s := range sizes {
		switch {
		case near(s[0], 841.89) && near(s[1], 595.28):
			gotA4++
		case near(s[0], 1190.55) && near(s[1], 841.89):
		default:
			return nil, nil, fmt.Errorf("PDF_PAGE_SIZE_MISMATCH: unexpected page size %.2fx%.2f", s[0], s[1])
		}
	}
	if gotA4 != plannedA4 {
		return nil, nil, fmt.Errorf("PDF_PAGE_SIZE_MISMATCH: planned %d A4 pages, PDF has %d", plannedA4, gotA4)
	}
	seen := map[string]bool{}
	var fonts []string
	for _, m := range baseFontRe.FindAllSubmatch(pdf, -1) {
		n := string(m[1])
		if !allowedFont.MatchString(n) {
			return nil, nil, fmt.Errorf("PDF_FONT_NOT_PINNED: unexpected embedded font %q", n)
		}
		if !seen[n] {
			seen[n] = true
			fonts = append(fonts, n)
		}
	}
	if type3Re.Match(pdf) {
		return nil, nil, fmt.Errorf("PDF_FONT_NOT_PINNED: Type3 font present")
	}
	family := func(f string) bool {
		for _, n := range fonts {
			if strings.Contains(n, f) {
				return true
			}
		}
		return false
	}
	if !family("LiberationSans") {
		return nil, nil, fmt.Errorf("PDF_FONT_NOT_PINNED: pinned Latin font not embedded")
	}
	// Shaped Kannada text must actually be set in the pinned Kannada font, not
	// fall back to .notdef boxes in the Latin font.
	if st.Shaped > 0 && !family("NotoSansKannada") {
		return nil, nil, fmt.Errorf("PDF_FONT_NOT_PINNED: Kannada text present but pinned Kannada font not embedded")
	}
	return sizes, fonts, nil
}

// Chromium lays pages out in CSS pixels (1/96in); allow 1pt of rounding.
func near(a, b float64) bool { return a-b < 1 && b-a < 1 }

// noSandbox reports whether Chromium must run without its internal sandbox.
// That is forced as uid 0 (Chromium refuses to sandbox as root) and allowed
// otherwise only by the explicit operator acknowledgement below, for container
// runtimes whose default seccomp profile blocks the namespaces the sandbox
// needs. Chromium here only prints Go-generated, escaped, script-free HTML
// under a strict CSP with networking disabled; manifests record the choice.
func noSandbox() bool {
	return os.Geteuid() == 0 || os.Getenv("RECORDS_CHROMIUM_NO_SANDBOX") == "acknowledged-controlled-html"
}
