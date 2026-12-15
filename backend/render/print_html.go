package render

// PrintHTML prints a caller-built, self-contained HTML document with the same
// pinned headless-Chromium engine used by Generate, then verifies the PDF
// against the caller's page plan (generic documents, not the Form XVII grid).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PrintHTMLVersion identifies the generic print/verify adapter in manifests.
const PrintHTMLVersion = "print-html-1.0"

// PrintCSP is the exact Content-Security-Policy every document must declare.
const PrintCSP = "default-src 'none'; style-src 'unsafe-inline'; font-src data:; img-src data:"

// PageSize is a page box in PostScript points.
type PageSize struct {
	Name string  `json:"name"` // a4_portrait | a4_landscape | a3_portrait | a3_landscape
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

var (
	A4Portrait  = PageSize{"a4_portrait", 595.28, 841.89}
	A4Landscape = PageSize{"a4_landscape", 841.89, 595.28}
	A3Portrait  = PageSize{"a3_portrait", 841.89, 1190.55}
	A3Landscape = PageSize{"a3_landscape", 1190.55, 841.89}
	// Legal is 8.5 x 14 in and Foolscap 8.5 x 13 in, in PostScript points.
	LegalPortrait     = PageSize{"legal_portrait", 612, 1008}
	LegalLandscape    = PageSize{"legal_landscape", 1008, 612}
	FoolscapPortrait  = PageSize{"foolscap_portrait", 612, 936}
	FoolscapLandscape = PageSize{"foolscap_landscape", 936, 612}
)

// knownPageSizes lists every page box the print check accepts.
var knownPageSizes = []PageSize{A4Portrait, A4Landscape, A3Portrait, A3Landscape,
	LegalPortrait, LegalLandscape, FoolscapPortrait, FoolscapLandscape}

// PrintPlan is what the caller promises the printed PDF will contain.
type PrintPlan struct {
	// Pages lists the planned page box of every page, in order. The PDF must
	// have exactly len(Pages) pages with the same multiset of sizes.
	Pages []PageSize
	// AllowedFonts are font family names as they appear in a PDF /BaseFont
	// without subset prefix or style suffix, e.g. "LiberationSans",
	// "NotoSansKannada", "NotoSansDevanagari". Any other embedded font fails.
	AllowedFonts []string
	// RequiredFonts must be embedded (for example because the text contains
	// that script). Each must also be allowed.
	RequiredFonts []string
}

// PrintInfo describes the engine run for output manifests.
type PrintInfo struct {
	Engine          string        `json:"name"`
	SelectedBy      string        `json:"selected_by"`
	ChromiumVersion string        `json:"chromium_version"`
	ChromiumSHA256  string        `json:"chromium_sha256"`
	Pinned          bool          `json:"chromium_sha256_pinned"`
	Sandbox         bool          `json:"chromium_sandbox"`
	HTMLSHA256      string        `json:"html_sha256"`
	PageSizes       [][2]float64  `json:"page_sizes_pt"`
	Fonts           []string      `json:"pdf_embedded_fonts"`
	DurationSeconds float64       `json:"duration_seconds"`
	Version         string        `json:"print_html_version"`
	Planned         int           `json:"planned_pages"`
	PlannedSizes    []PageSize    `json:"planned_page_sizes"`
	Timeout         time.Duration `json:"-"`
}

var (
	scriptTagRe   = regexp.MustCompile(`(?i)<\s*script\b|\bon[a-z]+\s*=|javascript:`)
	externalRefRe = regexp.MustCompile(`(?i)\b(?:src|href|action|srcset|poster|data)\s*=\s*["']?\s*([a-z][a-z0-9+.-]*:)?`)
	cssURLRe      = regexp.MustCompile(`(?i)url\(\s*["']?\s*([a-z][a-z0-9+.-]*:)?`)
	cssImportRe   = regexp.MustCompile(`(?i)@import\b`)
	cspMetaRe     = regexp.MustCompile(`<meta http-equiv="Content-Security-Policy" content="([^"]*)">`)
)

// CheckPrintableHTML enforces the document rules shared by every PrintHTML
// caller: no scripts or event handlers, the exact CSP, and every resource
// (fonts, images) inline as a data: URI.
func CheckPrintableHTML(doc []byte) error {
	// Text nodes are HTML-escaped by every renderer, so they cannot contain a
	// raw '<' and cannot start markup. Scanning only tags and <style> bodies
	// keeps ordinary user text ("Onsite=Gate 2", "action = warning") printable
	// while anything that could load or run something is still checked.
	doc = markupOnly(doc)
	if scriptTagRe.Match(doc) {
		return fmt.Errorf("PRINT_HTML_REJECTED: scripts, event handlers and javascript: URLs are not allowed")
	}
	m := cspMetaRe.FindAllSubmatch(doc, -1)
	if len(m) != 1 || string(m[0][1]) != PrintCSP {
		return fmt.Errorf("PRINT_HTML_REJECTED: document must declare exactly one CSP meta %q", PrintCSP)
	}
	for _, re := range []*regexp.Regexp{externalRefRe, cssURLRe} {
		for _, sm := range re.FindAllSubmatch(doc, -1) {
			if !strings.EqualFold(string(sm[1]), "data:") {
				return fmt.Errorf("PRINT_HTML_REJECTED: only data: resources are allowed (%.60s)", sm[0])
			}
		}
	}
	if cssImportRe.Match(doc) {
		return fmt.Errorf("PRINT_HTML_REJECTED: @import is not allowed")
	}
	return nil
}

// markupOnly returns the tag regions ('<' through the next '>') and the
// bodies of <style> elements, separated by newlines; character data is dropped.
func markupOnly(doc []byte) []byte {
	var out []byte
	lower := bytes.ToLower(doc)
	for i := 0; i < len(doc); {
		lt := bytes.IndexByte(doc[i:], '<')
		if lt < 0 {
			break
		}
		start := i + lt
		gt := bytes.IndexByte(doc[start:], '>')
		if gt < 0 {
			out = append(append(out, doc[start:]...), '\n')
			break
		}
		end := start + gt + 1
		out = append(append(out, doc[start:end]...), '\n')
		i = end
		if bytes.HasPrefix(lower[start:], []byte("<style")) {
			close := bytes.Index(lower[end:], []byte("</style"))
			if close < 0 {
				out = append(append(out, doc[end:]...), '\n')
				break
			}
			out = append(append(out, doc[end:end+close]...), '\n')
			i = end + close
		}
	}
	return out
}

// PrintHTML prints doc with the pinned Chromium engine. RECORDS_PDF_ENGINE
// must be "chromium" (with RECORDS_CHROMIUM_PATH and the mandatory
// RECORDS_CHROMIUM_SHA256 pin); otherwise it returns a BlockedError with code
// PDF_ENGINE_UNAVAILABLE. The returned PDF has been verified against plan.
func PrintHTML(ctx context.Context, doc []byte, plan PrintPlan) ([]byte, PrintInfo, error) {
	info := PrintInfo{Version: PrintHTMLVersion, Planned: len(plan.Pages), PlannedSizes: plan.Pages}
	eng, err := selectPDFEngine()
	if err != nil {
		return nil, info, err
	}
	if eng.Name != EngineChromium {
		return nil, info, engineBlocked("RECORDS_PDF_ENGINE", "HTML printing requires RECORDS_PDF_ENGINE=chromium with a pinned Chromium executable")
	}
	info.Engine, info.SelectedBy, info.ChromiumSHA256, info.Pinned = eng.Name, eng.SelectedBy, eng.SHA256, eng.Pinned
	if len(plan.Pages) == 0 {
		return nil, info, fmt.Errorf("PRINT_PLAN_INVALID: no pages planned")
	}
	if len(plan.AllowedFonts) == 0 {
		return nil, info, fmt.Errorf("PRINT_PLAN_INVALID: font allowlist is empty")
	}
	for _, f := range append(append([]string{}, plan.AllowedFonts...), plan.RequiredFonts...) {
		if !fontFamilyName.MatchString(f) {
			return nil, info, fmt.Errorf("PRINT_PLAN_INVALID: bad font family %q", f)
		}
	}
	if err := CheckPrintableHTML(doc); err != nil {
		return nil, info, err
	}
	started := time.Now()
	release, err := acquirePDFSlot(ctx) // pdf_slots.go: bounded Chromium processes
	if err != nil {
		return nil, info, err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "records-print-")
	if err != nil {
		return nil, info, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "draft.html"), doc, 0600); err != nil {
		return nil, info, err
	}
	for _, d := range []string{"chromium-profile", "home", "cache", "config"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0700); err != nil {
			return nil, info, err
		}
	}
	env := []string{"HOME=" + filepath.Join(dir, "home"), "XDG_CACHE_HOME=" + filepath.Join(dir, "cache"), "XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "TMPDIR=" + dir, "PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	vctx, vcancel := context.WithTimeout(ctx, chromiumVersionTimeout)
	vout, err := runGroup(vctx, dir, env, eng.Resolved, "--version")
	vcancel()
	version, ok := chromiumVersionLine(string(vout))
	if err != nil || !ok {
		return nil, info, engineBlocked("RECORDS_CHROMIUM_PATH", fmt.Sprintf("Chromium --version failed or was unrecognised: %.200s", strings.TrimSpace(string(vout))))
	}
	info.ChromiumVersion = version
	root := noSandbox()
	info.Sandbox = !root
	if err := reverifyPinned(eng); err != nil {
		return nil, info, err
	}
	pdf, err := printChromium(ctx, eng, dir, env, root) // pdf_slots.go: one retry on a clean exit with no PDF
	if err != nil {
		return nil, info, err
	}
	sizes, fonts, err := VerifyPrintedPDF(pdf, plan)
	if err != nil {
		return nil, info, err
	}
	info.HTMLSHA256 = Hash(doc)
	info.PageSizes, info.Fonts = sizes, fonts
	info.DurationSeconds = time.Since(started).Seconds()
	return pdf, info, nil
}

var fontFamilyName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{1,63}$`)

// VerifyPrintedPDF fails closed unless pdf is structurally plausible, has
// exactly the planned pages with the planned sizes (1 pt tolerance) and embeds
// only allowed, non-Type3 fonts including every required family.
func VerifyPrintedPDF(pdf []byte, plan PrintPlan) ([][2]float64, []string, error) {
	if len(pdf) < 100 || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return nil, nil, fmt.Errorf("PDF_INVALID: output does not start with %%PDF-")
	}
	if !bytes.Contains(pdf[max(0, len(pdf)-2048):], []byte("%%EOF")) {
		return nil, nil, fmt.Errorf("PDF_INVALID: missing %%%%EOF trailer")
	}
	if objStmRe.Match(pdf) {
		return nil, nil, fmt.Errorf("PDF_UNVERIFIABLE: compressed object streams prevent page verification")
	}
	want := len(plan.Pages)
	if got := len(pageObjRe.FindAll(pdf, -1)); got != want {
		return nil, nil, fmt.Errorf("PDF_PAGE_COUNT_MISMATCH: planned %d pages, PDF has %d page objects", want, got)
	}
	maxCount := -1
	for _, m := range pagesCount.FindAllSubmatch(pdf, -1) {
		if n, err := strconv.Atoi(string(m[1]) + string(m[2])); err == nil && n > maxCount {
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
	// Compare as multisets: the order of MediaBox objects in the file need not
	// follow page order.
	remaining := map[string]int{}
	for _, p := range plan.Pages {
		remaining[p.Name]++
	}
	for _, s := range sizes {
		matched := ""
		for _, p := range knownPageSizes {
			if near(s[0], p.W) && near(s[1], p.H) {
				matched = p.Name
			}
		}
		if matched == "" || remaining[matched] == 0 {
			return nil, nil, fmt.Errorf("PDF_PAGE_SIZE_MISMATCH: unexpected page size %.2fx%.2f", s[0], s[1])
		}
		remaining[matched]--
	}
	allowed := regexp.MustCompile(`^(?:[A-Z]{6}\+)?(?:` + strings.Join(plan.AllowedFonts, "|") + `)(?:-[A-Za-z]+)?$`)
	seen := map[string]bool{}
	var fonts []string
	for _, m := range baseFontRe.FindAllSubmatch(pdf, -1) {
		n := string(m[1])
		if !allowed.MatchString(n) {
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
	for _, req := range plan.RequiredFonts {
		re := regexp.MustCompile(`^(?:[A-Z]{6}\+)?` + req + `(?:-[A-Za-z]+)?$`)
		found := false
		for _, n := range fonts {
			found = found || re.MatchString(n)
		}
		if !found {
			return nil, nil, fmt.Errorf("PDF_FONT_NOT_PINNED: required font family %s not embedded", req)
		}
	}
	return sizes, fonts, nil
}

// PinnedFontFiles returns the hash-verified bytes of the pinned Liberation
// Sans and Noto Sans Kannada faces (keyed by file name) and their SHA-256.
func PinnedFontFiles() (map[string][]byte, map[string]string, error) {
	raw := map[string][]byte{}
	for _, n := range fontNames {
		b, err := assets.ReadFile("fonts/" + n)
		if err != nil {
			return nil, nil, err
		}
		raw[n] = b
	}
	p, err := pinnedFontsFromBytes(raw)
	if err != nil {
		return nil, nil, err
	}
	return p.raw, p.hashes, nil
}

// FontMetrics measures text with the pinned faces' unkerned advances (the
// HTML disables kerning and ligatures so Chromium matches for Latin text).
type FontMetrics struct{ p *pinnedFonts }

// PinnedMetrics loads metrics from the verified pinned fonts.
func PinnedMetrics() (*FontMetrics, error) {
	raw := map[string][]byte{}
	for _, n := range fontNames {
		b, err := assets.ReadFile("fonts/" + n)
		if err != nil {
			return nil, err
		}
		raw[n] = b
	}
	p, err := pinnedFontsFromBytes(raw)
	if err != nil {
		return nil, err
	}
	return &FontMetrics{p}, nil
}

// HasGlyph reports whether a pinned Latin or Kannada face maps r.
func (m *FontMetrics) HasGlyph(r rune) bool {
	return m.p.regular.hasGlyph(r) || m.p.kannadaReg.hasGlyph(r)
}

// LatinHasGlyph reports whether pinned Liberation Sans maps r.
func (m *FontMetrics) LatinHasGlyph(r rune) bool { return m.p.regular.hasGlyph(r) }

// RuneWidth returns the advance of r in em units, or ok=false when no pinned
// face maps it (the caller then estimates).
func (m *FontMetrics) RuneWidth(r rune, bold bool) (float64, bool) {
	lat, kn := m.p.regular, m.p.kannadaReg
	if bold {
		lat, kn = m.p.bold, m.p.kannadaBold
	}
	if lat.hasGlyph(r) {
		return lat.advance(r), true
	}
	if kn.hasGlyph(r) {
		return kn.advance(r), true
	}
	return 0, false
}
