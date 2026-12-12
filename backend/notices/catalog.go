// Package notices turns the owner-supplied "Records — Abstracts & Notices
// pack v1.0" (formats/notices_karma_v1.0) into per-location statutory
// display notices and abstracts: which items apply (README §6 of the pack),
// in which languages, filled from workspace data by replacing the Word
// MERGEFIELDs of the pack's mail-merge templates, converted to PDF with a
// pinned LibreOffice and checked before they are shipped.
//
// The pack's own Python tools are never executed; their applicability and
// merge rules are reimplemented here. Every template is verified against
// SOURCE_MANIFEST.json and scanned for external references, macros and
// non-MERGEFIELD fields when the pack is loaded.
package notices

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// PackVersion is the version of the supplied pack this code was written for.
const PackVersion = "v1.0"

// Language codes used by the pack (file names use the upper-case form).
var langNames = map[string]string{
	"en": "English", "hi": "Hindi", "mr": "Marathi", "kn": "Kannada", "ta": "Tamil", "te": "Telugu",
	"gu": "Gujarati", "bn": "Bengali", "ml": "Malayalam", "pa": "Punjabi", "or": "Odia",
}

// LangName returns the English name of a language code ("" if unknown).
func LangName(code string) string { return langNames[code] }

// LangCodes lists every language code the pack uses, English first.
func LangCodes() []string {
	return []string{"en", "hi", "mr", "kn", "ta", "te", "gu", "bn", "ml", "pa", "or"}
}

func langCode(name string) string {
	for c, n := range langNames {
		if strings.EqualFold(n, strings.TrimSpace(name)) {
			return c
		}
	}
	return ""
}

// Template is one mail-merge template (one item in one language).
type Template struct {
	Path   string   `json:"path"` // relative to the pack directory
	Slug   string   `json:"slug"`
	Lang   string   `json:"lang"`
	SHA256 string   `json:"sha256"`
	Title  string   `json:"title"`
	Fields []string `json:"fields"` // MERGEFIELD names, sorted
}

// Item is one production item of the pack (CATALOG.csv in_production_pack = Y).
type Item struct {
	ID              string               `json:"id"`
	Jurisdiction    string               `json:"jurisdiction"`
	Regime          string               `json:"regime"`
	Act             string               `json:"act"`
	RulesInstrument string               `json:"rules_instrument"`
	ItemType        string               `json:"item_type"`
	FormNo          string               `json:"form_no,omitempty"`
	DisplayRule     string               `json:"display_rule"`
	LanguageRule    string               `json:"language_requirement"`
	CatalogStatus   string               `json:"catalog_status"`
	Draft           bool                 `json:"draft"`
	OldLaw          bool                 `json:"old_law"`
	Poster          bool                 `json:"poster_a3"`
	Languages       []string             `json:"languages"`   // codes, in catalogue order
	TextStatus      map[string]string    `json:"text_status"` // code → status wording, verbatim
	TableData       []string             `json:"table_data,omitempty"`
	Title           string               `json:"title"`
	Templates       map[string]*Template `json:"-"`
}

// Central reports whether the item belongs to the Central / All-India set
// (languages chosen by the establishment's state); state items print every
// language version the pack has.
func (it *Item) Central() bool {
	return it.Jurisdiction == "Central" || it.Jurisdiction == "All India"
}

// Pack is the loaded notices pack.
type Pack struct {
	Dir      string
	Items    map[string]*Item
	Calendar *Calendar // default: the latest year in Calendars
	// Calendars are the per-year holiday calendars (holiday_calendar_<year>.json).
	Calendars map[int]*Calendar
	// Applicability is the notice applicability tree; nil uses the embedded
	// applicability.v1.json (DefaultApplicability).
	Applicability *ApplicabilityConfig
	manifest      map[string]string // relative path → sha256
	posters       map[string]string // item|lang → Blank_Pack A3 poster PDF (relative)
}

var templateNameRe = regexp.MustCompile(`^([A-Z]+-[A-Z]+-[A-Z]+-[0-9]{2})_(.+)_([A-Z]{2})_A4_MERGE\.docx$`)
var posterNameRe = regexp.MustCompile(`^([A-Z]+-[A-Z]+-[A-Z]+-[0-9]{2})_(.+)_([A-Z]{2})_A3_poster\.pdf$`)

// LoadPack reads and verifies the pack in dir (formats/notices_karma_v1.0).
func LoadPack(dir string) (*Pack, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	p := &Pack{Dir: dir, Items: map[string]*Item{}, manifest: map[string]string{}, posters: map[string]string{}}
	if err := p.loadManifest(); err != nil {
		return nil, err
	}
	if err := p.loadCatalog(); err != nil {
		return nil, err
	}
	if err := p.loadTemplates(); err != nil {
		return nil, err
	}
	for id, it := range p.Items {
		for _, l := range it.Languages {
			if it.Templates[l] == nil {
				return nil, fmt.Errorf("notices: %s has no %s mail-merge template", id, LangName(l))
			}
		}
		if t := it.Templates["en"]; t != nil {
			it.Title = t.Title
		} else if id == "LC-ALL-COW-01" {
			// regional versions only; the English title is the national notice's
			it.Title = "Notice under section 50(2) of the Code on Wages, 2019 (regional language version)"
		} else if len(it.Languages) > 0 {
			it.Title = it.Templates[it.Languages[0]].Title
		}
	}
	if err := p.loadCalendars(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Pack) loadManifest() error {
	b, err := os.ReadFile(filepath.Join(p.Dir, "SOURCE_MANIFEST.json"))
	if err != nil {
		return fmt.Errorf("notices: %w", err)
	}
	var m struct {
		Files []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("notices: SOURCE_MANIFEST.json: %w", err)
	}
	for _, f := range m.Files {
		p.manifest[f.Path] = f.SHA256
	}
	if len(p.manifest) == 0 {
		return errors.New("notices: SOURCE_MANIFEST.json lists no files")
	}
	return nil
}

// readVerified reads a pack file and checks it against the manifest.
func (p *Pack) readVerified(rel string) ([]byte, error) {
	want, ok := p.manifest[rel]
	if !ok {
		return nil, fmt.Errorf("notices: %s is not in SOURCE_MANIFEST.json", rel)
	}
	if strings.Contains(rel, "..") || filepath.IsAbs(rel) {
		return nil, fmt.Errorf("notices: invalid pack path %q", rel)
	}
	b, err := os.ReadFile(filepath.Join(p.Dir, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	if sha256Hex(b) != want {
		return nil, fmt.Errorf("notices: %s does not match its SOURCE_MANIFEST.json hash", rel)
	}
	return b, nil
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func (p *Pack) loadCatalog() error {
	b, err := p.readVerified("CATALOG.csv")
	if err != nil {
		return err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return fmt.Errorf("notices: CATALOG.csv: %w", err)
	}
	if len(rows) < 2 {
		return errors.New("notices: CATALOG.csv is empty")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(h)] = i
	}
	for _, need := range []string{"cat_id", "jurisdiction", "in_production_pack", "languages_in_pack", "text_status_by_language", "posters_A3"} {
		if _, ok := col[need]; !ok {
			return fmt.Errorf("notices: CATALOG.csv has no %s column", need)
		}
	}
	get := func(row []string, k string) string {
		i, ok := col[k]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	for _, row := range rows[1:] {
		if get(row, "in_production_pack") != "Y" {
			continue
		}
		it := &Item{ID: get(row, "cat_id"), Jurisdiction: get(row, "jurisdiction"), Regime: get(row, "regime"), Act: get(row, "act_code"),
			RulesInstrument: get(row, "rules_instrument"), ItemType: get(row, "item_type"), FormNo: get(row, "form_no"),
			DisplayRule: get(row, "display_rule"), LanguageRule: get(row, "language_requirement"), CatalogStatus: get(row, "status"),
			Poster: get(row, "posters_A3") == "Y", TextStatus: map[string]string{}, Templates: map[string]*Template{}}
		it.Draft = strings.Contains(strings.ToLower(it.CatalogStatus), "draft")
		it.OldLaw = strings.EqualFold(it.Regime, "old law")
		for _, n := range strings.Split(get(row, "languages_in_pack"), ",") {
			if c := langCode(n); c != "" {
				it.Languages = append(it.Languages, c)
			} else if strings.TrimSpace(n) != "" {
				return fmt.Errorf("notices: %s: unknown language %q", it.ID, n)
			}
		}
		for _, part := range strings.Split(get(row, "text_status_by_language"), " | ") {
			name, status, ok := strings.Cut(part, ": ")
			if !ok {
				continue
			}
			if c := langCode(name); c != "" {
				it.TextStatus[c] = strings.TrimSpace(status)
			}
		}
		for _, t := range strings.Split(get(row, "table_data_sheets"), ",") {
			if t = strings.TrimSpace(t); t != "" {
				it.TableData = append(it.TableData, t)
			}
		}
		if it.ID == "" || len(it.Languages) == 0 {
			return fmt.Errorf("notices: CATALOG.csv production row without id or languages")
		}
		for _, l := range it.Languages {
			if it.TextStatus[l] == "" {
				return fmt.Errorf("notices: %s has no text status for %s", it.ID, LangName(l))
			}
		}
		p.Items[it.ID] = it
	}
	if len(p.Items) == 0 {
		return errors.New("notices: CATALOG.csv has no production items")
	}
	return nil
}

func (p *Pack) loadTemplates() error {
	root := filepath.Join(p.Dir, "MailMerge_Templates")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(p.Dir, path)
		rel = filepath.ToSlash(rel)
		m := templateNameRe.FindStringSubmatch(d.Name())
		if m == nil {
			return fmt.Errorf("notices: unexpected file %s", rel)
		}
		it := p.Items[m[1]]
		if it == nil {
			return nil // not a production item
		}
		lang := strings.ToLower(m[3])
		if LangName(lang) == "" {
			return fmt.Errorf("notices: %s: unknown language code", rel)
		}
		b, err := p.readVerified(rel)
		if err != nil {
			return err
		}
		fields, title, err := inspectTemplate(b)
		if err != nil {
			return fmt.Errorf("notices: %s: %w", rel, err)
		}
		it.Templates[lang] = &Template{Path: rel, Slug: m[2], Lang: lang, SHA256: sha256Hex(b), Title: title, Fields: fields}
		return nil
	})
	if err != nil {
		return err
	}
	return filepath.WalkDir(filepath.Join(p.Dir, "Blank_Pack"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if m := posterNameRe.FindStringSubmatch(d.Name()); m != nil {
			rel, _ := filepath.Rel(p.Dir, path)
			p.posters[m[1]+"|"+strings.ToLower(m[3])] = filepath.ToSlash(rel)
		}
		return nil
	})
}

// Template returns the verified bytes of an item's template in a language.
func (p *Pack) Template(itemID, lang string) (*Template, []byte, error) {
	it := p.Items[itemID]
	if it == nil || it.Templates[lang] == nil {
		return nil, nil, fmt.Errorf("notices: no template for %s %s", itemID, lang)
	}
	t := it.Templates[lang]
	b, err := p.readVerified(t.Path)
	if err != nil {
		return nil, nil, err
	}
	return t, b, nil
}

// BlankPoster returns the pack's blank A3 poster PDF path (relative) for
// an item and language, if the pack has one.
func (p *Pack) BlankPoster(itemID, lang string) string { return p.posters[itemID+"|"+lang] }

// ItemIDs returns the production item ids, sorted.
func (p *Pack) ItemIDs() []string {
	out := make([]string, 0, len(p.Items))
	for id := range p.Items {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// ---------- template inspection ----------

var (
	instrAttrRe   = regexp.MustCompile(`w:instr="([^"]*)"`)
	instrTextRe   = regexp.MustCompile(`<w:instrText(?:\s[^>]*)?>([^<]*)</w:instrText>`)
	titleRe       = regexp.MustCompile(`<dc:title>([^<]*)</dc:title>`)
	forbiddenPart = regexp.MustCompile(`(?i)(vbaProject|\.bin$|activeX|embeddings/|oleObject)`)
	forbiddenXML  = regexp.MustCompile(`<w:altChunk|<w:attachedTemplate|<w:subDoc|<w:object\b|<o:OLEObject|<w:control\b`)
)

const maxTemplateBytes = 8 << 20

// inspectTemplate checks that a DOCX is a plain mail-merge template (no
// macros, OLE objects, external relationships or non-MERGEFIELD fields)
// and returns its MERGEFIELD names and document title.
func inspectTemplate(b []byte) ([]string, string, error) {
	parts, _, err := readZip(b)
	if err != nil {
		return nil, "", err
	}
	if _, ok := parts["word/document.xml"]; !ok {
		return nil, "", errors.New("not a Word document")
	}
	names := map[string]bool{}
	title := ""
	for name, data := range parts {
		if forbiddenPart.MatchString(name) {
			return nil, "", fmt.Errorf("forbidden part %s", name)
		}
		s := string(data)
		if strings.HasSuffix(name, ".rels") && strings.Contains(s, `TargetMode="External"`) {
			return nil, "", fmt.Errorf("external relationship in %s", name)
		}
		if !strings.HasSuffix(name, ".xml") {
			continue
		}
		if forbiddenXML.MatchString(s) {
			return nil, "", fmt.Errorf("embedded object or external content in %s", name)
		}
		var instrs []string
		for _, m := range instrAttrRe.FindAllStringSubmatch(s, -1) {
			instrs = append(instrs, xmlUnescape(m[1]))
		}
		for _, m := range instrTextRe.FindAllStringSubmatch(s, -1) {
			instrs = append(instrs, xmlUnescape(m[1]))
		}
		for _, in := range instrs {
			f, ok := mergeFieldName(in)
			if !ok {
				return nil, "", fmt.Errorf("field %q in %s is not a MERGEFIELD", strings.TrimSpace(in), name)
			}
			names[f] = true
		}
		if name == "docProps/core.xml" {
			if m := titleRe.FindStringSubmatch(s); m != nil {
				title = xmlUnescape(m[1])
			}
		}
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out, title, nil
}

// mergeFieldName parses " MERGEFIELD name \* MERGEFORMAT ".
func mergeFieldName(instr string) (string, bool) {
	f := strings.Fields(instr)
	if len(f) < 2 || !strings.EqualFold(f[0], "MERGEFIELD") {
		return "", false
	}
	n := strings.Trim(f[1], `"`)
	if n == "" {
		return "", false
	}
	return n, true
}

type zipEntry struct {
	name   string
	method uint16
}

// readZip returns every part of a DOCX and the original entry order.
func readZip(b []byte) (map[string][]byte, []zipEntry, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, nil, fmt.Errorf("not a ZIP container: %w", err)
	}
	if len(zr.File) > 400 {
		return nil, nil, errors.New("too many parts")
	}
	parts := map[string][]byte{}
	var order []zipEntry
	total := 0
	for _, f := range zr.File {
		if strings.Contains(f.Name, "..") || strings.HasPrefix(f.Name, "/") {
			return nil, nil, fmt.Errorf("unsafe part name %q", f.Name)
		}
		if _, dup := parts[f.Name]; dup {
			return nil, nil, fmt.Errorf("duplicate part %q", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxTemplateBytes+1))
		rc.Close()
		if err != nil {
			return nil, nil, err
		}
		total += len(data)
		if len(data) > maxTemplateBytes || total > 4*maxTemplateBytes {
			return nil, nil, errors.New("part too large")
		}
		parts[f.Name] = data
		order = append(order, zipEntry{name: f.Name, method: f.Method})
	}
	return parts, order, nil
}

func writeZip(parts map[string][]byte, order []zipEntry) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	seen := map[string]bool{}
	write := func(name string, method uint16) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			return err
		}
		_, err = w.Write(parts[name])
		return err
	}
	for _, e := range order {
		if _, ok := parts[e.name]; !ok {
			continue
		}
		seen[e.name] = true
		if err := write(e.name, e.method); err != nil {
			return nil, err
		}
	}
	var rest []string
	for n := range parts {
		if !seen[n] {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	for _, n := range rest {
		if err := write(n, zip.Deflate); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var xmlUnescaper = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'", "&amp;", "&")

func xmlUnescape(s string) string { return xmlUnescaper.Replace(s) }

// xmlEscape escapes text for element content and attribute values, and
// drops characters XML 1.0 cannot carry.
func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\'':
			b.WriteString("&apos;")
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteRune(r)
		case r < 0x20 || (r >= 0xD800 && r <= 0xDFFF) || r == 0xFFFE || r == 0xFFFF:
			// not allowed in XML 1.0
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
