package notices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// PDF engine (decision D-016): LibreOffice headless, pinned by sha256 like
// the Chromium register engine. RECORDS_SOFFICE_PATH (absolute) and
// RECORDS_SOFFICE_SHA256 are both mandatory; without them generation still
// produces the DOCX files and reports "PDF engine unavailable". The binary
// is re-hashed immediately before every run. Each run gets a fresh
// LibreOffice profile (-env:UserInstallation) and fontconfig cache in a
// temporary directory, a minimal environment without proxy variables, a
// process-group kill on timeout, and only DOCX files this package generated
// from verified pack templates as input.

// Unavailable explains why PDFs cannot be produced.
type Unavailable struct {
	Code    string `json:"code"` // PDF_ENGINE_UNAVAILABLE
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

func (u *Unavailable) Error() string { return "PDF engine unavailable: " + u.Message }

func unavailable(field, msg string) *Unavailable {
	return &Unavailable{Code: "PDF_ENGINE_UNAVAILABLE", Field: field, Message: msg}
}

// Engine is a verified LibreOffice installation plus the PDF checkers.
type Engine struct {
	Path     string   `json:"path"`
	Resolved string   `json:"resolved"`
	SHA256   string   `json:"sha256"`
	FontDirs []string `json:"font_dirs"`
	Timeout  time.Duration
	// Families are the font families visible to LibreOffice through the
	// private fontconfig (fc-list), when fc-list is available.
	Families map[string]bool `json:"-"`
	pdfinfo  string
	pdffonts string
	pdftext  string
	fclist   string
}

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// DefaultFontDirs are used when RECORDS_NOTICE_FONT_DIRS is unset (plus the
// repository's pinned fonts, added by the caller). Only these directories are
// visible to LibreOffice, so no other font can stand in for a missing glyph.
var DefaultFontDirs = []string{"/usr/share/fonts/truetype/noto", "/usr/share/fonts/opentype/noto", "/usr/share/fonts/truetype/dejavu", "/usr/share/fonts/truetype/liberation"}

// NewEngine reads RECORDS_SOFFICE_PATH / RECORDS_SOFFICE_SHA256 (mandatory)
// and RECORDS_NOTICE_FONT_DIRS (optional, colon separated) through getenv.
func NewEngine(getenv func(string) string, extraFontDirs []string) (*Engine, *Unavailable) {
	path := getenv("RECORDS_SOFFICE_PATH")
	pin := getenv("RECORDS_SOFFICE_SHA256")
	if path == "" {
		return nil, unavailable("RECORDS_SOFFICE_PATH", "RECORDS_SOFFICE_PATH is not set; DOCX files are produced, PDFs are not")
	}
	if !filepath.IsAbs(path) {
		return nil, unavailable("RECORDS_SOFFICE_PATH", "RECORDS_SOFFICE_PATH must be an absolute path to the LibreOffice executable")
	}
	if !hex64.MatchString(pin) {
		return nil, unavailable("RECORDS_SOFFICE_SHA256", "RECORDS_SOFFICE_SHA256 (64 lowercase hex characters) is required to pin the LibreOffice executable")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, unavailable("RECORDS_SOFFICE_PATH", "the configured LibreOffice executable does not exist")
	}
	fi, err := os.Stat(resolved)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
		return nil, unavailable("RECORDS_SOFFICE_PATH", "the configured LibreOffice path is not an executable regular file")
	}
	sum, err := hashFile(resolved)
	if err != nil {
		return nil, unavailable("RECORDS_SOFFICE_PATH", "the configured LibreOffice executable could not be hashed")
	}
	if sum != pin {
		return nil, unavailable("RECORDS_SOFFICE_SHA256", "the LibreOffice executable does not match the pinned SHA-256")
	}
	e := &Engine{Path: path, Resolved: resolved, SHA256: sum, Timeout: 4 * time.Minute}
	for _, t := range []struct {
		dst  *string
		name string
	}{{&e.pdfinfo, "pdfinfo"}, {&e.pdffonts, "pdffonts"}, {&e.pdftext, "pdftotext"}} {
		p, err := exec.LookPath(t.name)
		if err != nil {
			return nil, unavailable("", t.name+" (poppler-utils) is required to check generated PDFs")
		}
		*t.dst = p
	}
	e.fclist, _ = exec.LookPath("fc-list")
	dirs := DefaultFontDirs
	if v := getenv("RECORDS_NOTICE_FONT_DIRS"); v != "" {
		dirs = filepath.SplitList(v)
	}
	for _, d := range append(append([]string{}, extraFontDirs...), dirs...) {
		if d == "" || !filepath.IsAbs(d) {
			continue
		}
		if fi, err := os.Stat(d); err == nil && fi.IsDir() && !contains(e.FontDirs, d) {
			e.FontDirs = append(e.FontDirs, d)
		}
	}
	e.Families = e.listFamilies()
	return e, nil
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// fontsConf is a fontconfig file that exposes only the engine's font dirs.
func (e *Engine) fontsConf(dir string) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\"?>\n<!DOCTYPE fontconfig SYSTEM \"urn:fontconfig:fonts.dtd\">\n<fontconfig>\n")
	for _, d := range e.FontDirs {
		b.WriteString("  <dir>" + xmlEscape(d) + "</dir>\n")
	}
	b.WriteString("  <cachedir>" + xmlEscape(filepath.Join(dir, "fc-cache")) + "</cachedir>\n</fontconfig>\n")
	return b.String()
}

func (e *Engine) env(dir string) []string {
	return []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "TMPDIR=" + dir, "LANG=C.UTF-8", "LC_ALL=C.UTF-8",
		"FONTCONFIG_FILE=" + filepath.Join(dir, "fonts.conf"), "SAL_USE_VCLPLUGIN=svp"}
}

func (e *Engine) listFamilies() map[string]bool {
	out := map[string]bool{}
	if e.fclist == "" {
		return nil
	}
	dir, err := os.MkdirTemp("", "records-fc-")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	if os.WriteFile(filepath.Join(dir, "fonts.conf"), []byte(e.fontsConf(dir)), 0o600) != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := runGroup(ctx, dir, e.env(dir), e.fclist, ":", "family")
	if err != nil {
		return nil
	}
	for _, ln := range strings.Split(string(b), "\n") {
		for _, f := range strings.Split(ln, ",") {
			if f = strings.TrimSpace(strings.ReplaceAll(f, `\-`, "-")); f != "" {
				out[f] = true
			}
		}
	}
	return out
}

// ScriptFont is the Noto family each Indic language needs.
var ScriptFont = map[string]string{
	"hi": "Noto Sans Devanagari", "mr": "Noto Sans Devanagari", "kn": "Noto Sans Kannada", "ta": "Noto Sans Tamil",
	"te": "Noto Sans Telugu", "gu": "Noto Sans Gujarati", "bn": "Noto Sans Bengali", "ml": "Noto Sans Malayalam",
	"pa": "Noto Sans Gurmukhi", "or": "Noto Sans Oriya",
}

// FontMissing reports the missing font family for a language ("" if the
// language can be rendered). English needs Liberation Sans.
func (e *Engine) FontMissing(lang string) string {
	need := "Liberation Sans"
	if f, ok := ScriptFont[lang]; ok {
		need = f
	}
	if e.Families == nil || e.Families[need] {
		return ""
	}
	return need
}

func (e *Engine) reverify() error {
	sum, err := hashFile(e.Resolved)
	if err != nil || sum != e.SHA256 {
		return unavailable("RECORDS_SOFFICE_SHA256", "the LibreOffice executable changed after its pin was verified")
	}
	return nil
}

// Convert turns DOCX files (in dir, generated by this package) into PDFs
// next to them with one LibreOffice run. It returns the PDF bytes by input
// base name; a file that did not convert is absent.
func (e *Engine) Convert(ctx context.Context, dir string, docx []string) (map[string][]byte, error) {
	if len(docx) == 0 {
		return map[string][]byte{}, nil
	}
	if err := e.reverify(); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(dir, "lo-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	if err := os.WriteFile(filepath.Join(work, "fonts.conf"), []byte(e.fontsConf(work)), 0o600); err != nil {
		return nil, err
	}
	out := filepath.Join(work, "out")
	if err := os.Mkdir(out, 0o700); err != nil {
		return nil, err
	}
	args := []string{"--headless", "--norestore", "--nolockcheck",
		"-env:UserInstallation=file://" + filepath.ToSlash(filepath.Join(work, "profile")),
		"--convert-to", "pdf", "--outdir", out}
	for _, d := range docx {
		if filepath.Dir(d) != filepath.Clean(dir) || !strings.HasSuffix(d, ".docx") {
			return nil, fmt.Errorf("notices: refusing to convert %s", d)
		}
		args = append(args, d)
	}
	timeout := e.Timeout + time.Duration(len(docx))*20*time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := e.reverify(); err != nil {
			return nil, err
		}
		// A first run on a fresh profile may only initialise it (exit 81).
		_, lastErr = runGroup(ctx, work, e.env(work), e.Resolved, args...)
		if ctx.Err() != nil {
			return nil, fmt.Errorf("LibreOffice timed out after %s", timeout)
		}
		if allExist(out, docx) {
			break
		}
	}
	res := map[string][]byte{}
	for _, d := range docx {
		base := strings.TrimSuffix(filepath.Base(d), ".docx")
		if b, err := os.ReadFile(filepath.Join(out, base+".pdf")); err == nil && len(b) > 0 {
			res[base] = b
		}
	}
	if len(res) == 0 && lastErr != nil {
		return nil, fmt.Errorf("LibreOffice conversion failed: %v", lastErr)
	}
	return res, nil
}

func allExist(out string, docx []string) bool {
	for _, d := range docx {
		if _, err := os.Stat(filepath.Join(out, strings.TrimSuffix(filepath.Base(d), ".docx")+".pdf")); err != nil {
			return false
		}
	}
	return true
}

// runGroup runs a command in its own process group and kills the group when
// the context ends.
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
	cmd.WaitDelay = 2 * time.Second
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return buf.Bytes(), err
}

// ---------- PDF checks ----------

// PDFCheck is the result of checking one generated PDF.
type PDFCheck struct {
	Pages int      `json:"pages"`
	Paper string   `json:"paper"`
	Fonts []string `json:"fonts"`
	Text  string   `json:"-"`
}

var scriptRanges = []struct {
	font   string
	lo, hi rune
}{
	{"NotoSansDevanagari", 0x0900, 0x097F}, {"NotoSansBengali", 0x0980, 0x09FF}, {"NotoSansGurmukhi", 0x0A00, 0x0A7F},
	{"NotoSansGujarati", 0x0A80, 0x0AFF}, {"NotoSansOriya", 0x0B00, 0x0B7F}, {"NotoSansTamil", 0x0B80, 0x0BFF},
	{"NotoSansTelugu", 0x0C00, 0x0C7F}, {"NotoSansKannada", 0x0C80, 0x0CFF}, {"NotoSansMalayalam", 0x0D00, 0x0D7F},
}

// allowedFont lists the font families a notice may embed: Liberation Sans
// (body), the Noto families (scripts and symbols) and DejaVu Sans (symbols
// such as ₹ and ▼ that Liberation Sans lacks), all from the pinned font dirs.
func allowedFont(base string) bool {
	for _, p := range []string{"LiberationSans", "NotoSans", "NotoSerif", "DejaVuSans", "OpenSymbol"} {
		if strings.HasPrefix(base, p) {
			return true
		}
	}
	return false
}

var pagesRe = regexp.MustCompile(`(?m)^Pages:\s+([0-9]+)`)
var pageSizeRe = regexp.MustCompile(`(?m)^Page\s+[0-9]+\s+size:\s+([0-9.]+) x ([0-9.]+) pts`)

// Check opens a PDF with poppler and verifies: it parses; it has between 1
// and maxPages pages, all of the paper size; every font is embedded and is
// an allowed family; the script font of every Indic script in its text (and
// of lang) is embedded, so no glyph fell back to a missing-glyph box; and no
// placeholder ({{ }}, «field», MERGEFIELD) or U+FFFD is left in the text.
func (e *Engine) Check(ctx context.Context, dir string, pdf []byte, paper, lang string, maxPages int) (PDFCheck, error) {
	var c PDFCheck
	f, err := os.CreateTemp(dir, "check-*.pdf")
	if err != nil {
		return c, err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(pdf); err != nil {
		f.Close()
		return c, err
	}
	f.Close()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	env := []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	info, err := runGroup(ctx, dir, env, e.pdfinfo, "-f", "1", "-l", "200", f.Name())
	if err != nil {
		return c, fmt.Errorf("the PDF does not open: %s", firstLine(info))
	}
	m := pagesRe.FindSubmatch(info)
	if m == nil {
		return c, errors.New("pdfinfo reported no page count")
	}
	c.Pages, _ = strconv.Atoi(string(m[1]))
	if c.Pages < 1 || c.Pages > maxPages {
		return c, fmt.Errorf("unexpected page count %d (expected 1 to %d)", c.Pages, maxPages)
	}
	wantW, wantH := 595.3, 841.9
	if paper == "A3" {
		wantW, wantH = 841.9, 1190.6
	}
	sizes := pageSizeRe.FindAllSubmatch(info, -1)
	if len(sizes) != c.Pages {
		return c, fmt.Errorf("pdfinfo listed %d page sizes for %d pages", len(sizes), c.Pages)
	}
	for i, s := range sizes {
		w, _ := strconv.ParseFloat(string(s[1]), 64)
		h, _ := strconv.ParseFloat(string(s[2]), 64)
		if abs(w-wantW) > 3 || abs(h-wantH) > 3 {
			return c, fmt.Errorf("page %d is %.0f x %.0f pt, not %s", i+1, w, h, paper)
		}
	}
	c.Paper = paper
	fonts, err := runGroup(ctx, dir, env, e.pdffonts, f.Name())
	if err != nil {
		return c, fmt.Errorf("pdffonts failed: %s", firstLine(fonts))
	}
	embedded := map[string]bool{}
	for i, ln := range strings.Split(strings.TrimSpace(string(fonts)), "\n") {
		if i < 2 || strings.TrimSpace(ln) == "" {
			continue
		}
		fs := strings.Fields(ln)
		if len(fs) < 6 {
			continue
		}
		name := fs[0]
		if j := strings.IndexByte(name, '+'); j >= 0 {
			name = name[j+1:]
		}
		if fs[len(fs)-5] != "yes" {
			return c, fmt.Errorf("font %s is not embedded", name)
		}
		if !allowedFont(name) {
			return c, fmt.Errorf("fallback font %s was used (a glyph was missing from the pinned fonts)", name)
		}
		embedded[name] = true
		c.Fonts = append(c.Fonts, name)
	}
	sort.Strings(c.Fonts)
	txt, err := runGroup(ctx, dir, env, e.pdftext, "-enc", "UTF-8", f.Name(), "-")
	if err != nil {
		return c, fmt.Errorf("pdftotext failed: %s", firstLine(txt))
	}
	c.Text = string(txt)
	if strings.ContainsRune(c.Text, unicode.ReplacementChar) {
		return c, errors.New("the text contains U+FFFD (an unmapped glyph)")
	}
	for _, bad := range []string{"{{", "}}", "MERGEFIELD"} {
		if strings.Contains(c.Text, bad) {
			return c, fmt.Errorf("unresolved placeholder %q in the PDF text", bad)
		}
	}
	if m := leftoverMarker.FindString(c.Text); m != "" {
		return c, fmt.Errorf("unresolved placeholder %s in the PDF text", m)
	}
	hasFont := func(prefix string) bool {
		for n := range embedded {
			if strings.HasPrefix(n, prefix) {
				return true
			}
		}
		return false
	}
	for _, sr := range scriptRanges {
		found := false
		for _, r := range c.Text {
			if r >= sr.lo && r <= sr.hi {
				found = true
				break
			}
		}
		if found && !hasFont(sr.font) {
			return c, fmt.Errorf("text in %s's script is not set in %s (missing-glyph boxes)", sr.font[len("NotoSans"):], sr.font)
		}
	}
	if f, ok := ScriptFont[lang]; ok && !hasFont(strings.ReplaceAll(f, " ", "")) {
		return c, fmt.Errorf("%s is not embedded for %s", f, LangName(lang))
	}
	return c, nil
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func firstLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
