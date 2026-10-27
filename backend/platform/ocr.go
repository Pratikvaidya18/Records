// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: OCR for scanned PDFs and images (BRD R05.07, R05.08, R05.12,
// R05.21, R05.22).
//
// Engines:
//   - Tesseract 5 (Apache-2.0), the default: a deterministic CPU engine,
//     pinned by RECORDS_TESSERACT_PATH and RECORDS_TESSERACT_SHA256 (re-hashed
//     before each run), language packs from the settings registry
//     (intake.ocr_languages: eng, hin, kan, tam, tel, mar, guj, ben). Image-only
//     PDFs are rasterised at 300 dpi with pdftoppm (poppler), 20 pages at most.
//   - A vision-language model (for example Qwen2.5-VL 7B, Apache-2.0) behind
//     an OpenAI-compatible HTTPS endpoint (intake.ocr_vlm_url, sensitive; key in
//     RECORDS_OCR_VLM_KEY), used when the uploader asks for it (form field
//     ocr_engine=vlm, e.g. handwriting) or, when intake.ocr_vlm_for_hard_scans
//     is on, for a page Tesseract reads with low confidence.
//
// Words become a table: lines by Tesseract's layout, phrases split at wide
// gaps, columns from the header line. Every cell keeps its confidence and the
// provenance "read by OCR". A cell under intake.ocr_min_confidence, and every
// cell the language model read, needs confirmation. Such a file can only go
// through column mapping (other upload paths refuse it), and its mapping
// upload cannot be converted until a person confirms or corrects every
// flagged cell (GET /intake/ocr, POST /intake/ocr/{id}/confirm); a correction
// is written into the mapping upload's cells. Records never sends a flagged
// value to a register unconfirmed.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	ocrMaxPages   = 20
	ocrRunLimit   = 3 * time.Minute
	ocrDefaultMin = 85
)

func init() {
	n := len(settingDefs)
	settingDefs = append(settingDefs,
		settingDef{Key: "intake.ocr_languages", Area: "Uploads", Label: "OCR languages",
			Description: "Tesseract language packs used to read scans, joined with + (eng, hin, kan, tam, tel, mar, guj, ben). More languages are slower.",
			Kind:        settingKindEditable, Class: "business", Type: "text", MaxLen: 60, Default: func() any { return "eng" },
			Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/ocr.go ocrTesseract"},
		settingDef{Key: "intake.ocr_min_confidence", Area: "Uploads", Label: "OCR confidence needing no confirmation",
			Description: "A cell read by OCR with a lower confidence is flagged 'needs confirmation' and cannot reach a register until a person confirms it.",
			Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "%", Min: 50, Max: 100,
			Default: func() any { return ocrDefaultMin }, Cap: settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true,
			ReadBy: "platform/ocr.go ocrTable"},
		settingDef{Key: "intake.ocr_vlm_url", Area: "Uploads", Label: "Vision-language OCR endpoint",
			Description: "OpenAI-compatible chat-completions address of a vision-language model (e.g. Qwen2.5-VL 7B) for hard scans and handwriting. Blank: off. Every value it reads needs confirmation.",
			Kind:        settingKindEditable, Class: "business", Type: "url", MaxLen: 200, Default: func() any { return "" },
			Cap: settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true, ReadBy: "platform/ocr.go ocrVLM"},
		settingDef{Key: "intake.ocr_vlm_model", Area: "Uploads", Label: "Vision-language OCR model",
			Description: "Model name sent to the endpoint.",
			Kind:        settingKindEditable, Class: "business", Type: "text", MaxLen: 80, Default: func() any { return "qwen2.5-vl-7b-instruct" },
			Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/ocr.go ocrVLM"},
		settingDef{Key: "intake.ocr_vlm_for_hard_scans", Area: "Uploads", Label: "Use the language model for hard scans",
			Description: "When on (and an endpoint is set), a page Tesseract reads with a mean confidence under the threshold is read again by the language model.",
			Kind:        settingKindEditable, Class: "business", Type: "bool", Default: func() any { return false },
			Cap: settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true, ReadBy: "platform/ocr.go intakeOCR"},
	)
	for i := n; i < len(settingDefs); i++ {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
}

// ---------- engine ----------

var ocrLangRe = regexp.MustCompile(`^[a-z_]{3,8}(\+[a-z_]{3,8}){0,8}$`)

// ocrTesseractBin returns the pinned Tesseract executable.
func ocrTesseractBin() (string, bool) {
	path, pin := os.Getenv("RECORDS_TESSERACT_PATH"), os.Getenv("RECORDS_TESSERACT_SHA256")
	if path == "" || !filepath.IsAbs(path) || !intakeHex64.MatchString(pin) {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	f, err := os.Open(resolved)
	if err != nil {
		return "", false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil || hex.EncodeToString(h.Sum(nil)) != pin {
		return "", false
	}
	return resolved, true
}

// ocrCheckTessdata verifies the language packs in use against the manifest
// named by RECORDS_TESSDATA_MANIFEST ("sha256  name.traineddata" lines, as
// written by the image build). Without a manifest nothing is checked.
func ocrCheckTessdata(langs string) string {
	manifest := os.Getenv("RECORDS_TESSDATA_MANIFEST")
	if manifest == "" {
		return ""
	}
	b, err := os.ReadFile(manifest)
	if err != nil {
		return "manifest unreadable"
	}
	want := map[string]string{}
	for _, ln := range strings.Split(string(b), "\n") {
		if f := strings.Fields(ln); len(f) == 2 {
			want[strings.TrimPrefix(f[1], "*")] = f[0]
		}
	}
	dir := os.Getenv("TESSDATA_PREFIX")
	if dir == "" {
		dir = "/usr/share/tesseract-ocr/5/tessdata"
	}
	for _, l := range strings.Split(langs, "+") {
		name := l + ".traineddata"
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return name + " missing"
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil || want[name] == "" || hex.EncodeToString(h.Sum(nil)) != want[name] {
			return name + " does not match the manifest"
		}
	}
	return ""
}

// ocrWord is one word Tesseract read, in page pixels.
type ocrWord struct {
	Page, Block, Par, Line int
	Left, Top, W, H        int
	Conf                   float64
	Text                   string
}

// ocrTesseract reads one image (PNG, JPEG, TIFF) into words.
func ocrTesseract(ctx context.Context, bin, dir, img, langs string, page int) ([]ocrWord, error) {
	out, err := intakeRun(ctx, dir, []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "LANG=C.UTF-8", "OMP_THREAD_LIMIT=1"}, bin,
		img, "stdout", "-l", langs, "--psm", "6", "-c", "preserve_interword_spaces=1", "tsv")
	if err != nil {
		return nil, fmt.Errorf("tesseract: %w", err)
	}
	cr := csv.NewReader(bytes.NewReader(out))
	cr.Comma, cr.LazyQuotes, cr.FieldsPerRecord = '\t', true, -1
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("tesseract output: %w", err)
	}
	var words []ocrWord
	for i, r := range recs {
		if i == 0 || len(r) < 12 || r[0] != "5" {
			continue
		}
		t := strings.TrimSpace(r[11])
		if t == "" {
			continue
		}
		n := func(j int) int { v, _ := strconv.Atoi(r[j]); return v }
		conf, _ := strconv.ParseFloat(r[10], 64)
		if conf < 60 && !ocrHasAlnum(t) {
			continue // specks and rules read as punctuation
		}
		words = append(words, ocrWord{Page: page, Block: n(2), Par: n(3), Line: n(4), Left: n(6), Top: n(7), W: n(8), H: n(9), Conf: conf, Text: t})
	}
	return words, nil
}

func ocrHasAlnum(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// OCRCell is one table cell read by OCR.
type OCRCell struct {
	Sheet       string   `json:"sheet"`
	Row         int      `json:"row"` // spreadsheet row in the converted sheet (1 = header)
	Col         int      `json:"col"` // 0-based
	Value       string   `json:"value"`
	Confidence  *float64 `json:"confidence,omitempty"` // 0-100; absent for the language model
	Engine      string   `json:"engine"`               // tesseract | vlm
	Provenance  string   `json:"provenance"`           // "read by OCR"
	Page        int      `json:"page"`
	NeedsCheck  bool     `json:"needs_confirmation"`
	Confirmed   bool     `json:"confirmed,omitempty"`
	ConfirmedBy string   `json:"confirmed_by,omitempty"`
	Original    string   `json:"original,omitempty"` // the value as read, when a person corrected it
}

// ocrTable turns words into rows of cells: lines in reading order, phrases
// split where the gap is wider than about two characters, columns from the
// widest of the first lines (the header).
func ocrTable(words []ocrWord) ([][]string, [][]float64) {
	if len(words) == 0 {
		return nil, nil
	}
	type line struct {
		key   string
		top   int
		words []ocrWord
	}
	byKey := map[string]*line{}
	var lines []*line
	var charWs []float64
	for _, w := range words {
		k := fmt.Sprintf("%d/%d/%d/%d", w.Page, w.Block, w.Par, w.Line)
		l, ok := byKey[k]
		if !ok {
			l = &line{key: k, top: w.Top + w.Page*1_000_000}
			byKey[k] = l
			lines = append(lines, l)
		}
		l.words = append(l.words, w)
		if n := len([]rune(w.Text)); n > 0 {
			charWs = append(charWs, float64(w.W)/float64(n))
		}
	}
	sort.Float64s(charWs)
	charW := math.Max(charWs[len(charWs)/2], 1)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].top < lines[j].top })
	type phrase struct {
		left, right int
		text        string
		conf        float64
	}
	phrases := make([][]phrase, len(lines))
	for i, l := range lines {
		sort.Slice(l.words, func(a, b int) bool { return l.words[a].Left < l.words[b].Left })
		var cur *phrase
		for _, w := range l.words {
			if cur != nil && float64(w.Left-cur.right) <= 1.8*charW {
				cur.text += " " + w.Text
				cur.right = w.Left + w.W
				cur.conf = math.Min(cur.conf, w.Conf)
				continue
			}
			phrases[i] = append(phrases[i], phrase{left: w.Left, right: w.Left + w.W, text: w.Text, conf: w.Conf})
			cur = &phrases[i][len(phrases[i])-1]
		}
	}
	head := 0
	for i := 0; i < len(phrases) && i < 6; i++ {
		if len(phrases[i]) > len(phrases[head]) {
			head = i
		}
	}
	hp := phrases[head]
	if len(hp) < 2 {
		return nil, nil
	}
	// column boundaries halfway between header phrase centres
	centre := func(p phrase) float64 { return float64(p.left+p.right) / 2 }
	bounds := make([]float64, len(hp)-1)
	for j := range bounds {
		bounds[j] = (float64(hp[j].right) + float64(hp[j+1].left)) / 2
	}
	colOf := func(p phrase) int {
		c := centre(p)
		for j, b := range bounds {
			if c < b {
				return j
			}
		}
		return len(hp) - 1
	}
	var rows [][]string
	var confs [][]float64
	for i := head; i < len(phrases); i++ {
		if len(phrases[i]) == 0 {
			continue
		}
		row := make([]string, len(hp))
		conf := make([]float64, len(hp))
		for j := range conf {
			conf[j] = -1
		}
		for _, p := range phrases[i] {
			j := colOf(p)
			if row[j] != "" {
				row[j] += " "
				conf[j] = math.Min(conf[j], p.conf)
			} else {
				conf[j] = p.conf
			}
			row[j] += p.text
		}
		rows = append(rows, row)
		confs = append(confs, conf)
	}
	return rows, confs
}

// ---------- language model ----------

// ocrVLMClient is the HTTP client for the language-model endpoint (tests
// replace it to trust their TLS server).
var ocrVLMClient = &http.Client{Timeout: 2 * time.Minute}

var ocrJSONRe = regexp.MustCompile(`(?s)\{.*\}`)

// ocrVLM asks the model for the table in one page image.
func ocrVLM(ctx context.Context, url, key, model string, png []byte) ([][]string, error) {
	prompt := "Read the table in this image of a salary sheet or register. Reply with JSON only: {\"rows\": [[\"cell\", ...], ...]} with the header row first. " +
		"Copy every value exactly as written; use \"\" for a blank cell; never compute, complete or guess a value."
	body, _ := json.Marshal(map[string]any{"model": model, "temperature": 0, "messages": []map[string]any{{"role": "user", "content": []map[string]any{
		{"type": "text", "text": prompt},
		{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}}}}}})
	// The provider's vision endpoint is an OpenAI-compatible base (…/v1, D-026);
	// the intake setting may name the full chat-completions address.
	if !strings.HasSuffix(strings.TrimRight(url, "/"), "/chat/completions") {
		url = strings.TrimRight(url, "/") + "/chat/completions"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("vlm request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := ocrVLMClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("vlm call: %w", err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vlm status %d", res.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(b, &out); err != nil || len(out.Choices) == 0 {
		return nil, fmt.Errorf("vlm reply not understood")
	}
	var tbl struct {
		Rows [][]string `json:"rows"`
	}
	if err := json.Unmarshal([]byte(ocrJSONRe.FindString(out.Choices[0].Message.Content)), &tbl); err != nil || len(tbl.Rows) < 2 {
		return nil, fmt.Errorf("vlm returned no table")
	}
	return intakeSquare(tbl.Rows), nil
}

// ocrAvailable reports whether Tesseract and the language model are set up.
func (s *Server) ocrAvailable() (bool, bool) {
	_, ok := ocrTesseractBin()
	url := ""
	_ = s.settingIfSet("", "intake.ocr_vlm_url", &url)
	return ok, url != ""
}

// ---------- the intake step ----------

// OCRRecord is one OCR'd upload and the state of its confirmations.
type OCRRecord struct {
	ID         string    `json:"id"`
	OrgID      string    `json:"org_id"`
	Filename   string    `json:"filename"`
	Engine     string    `json:"engine"` // tesseract | vlm | tesseract+vlm
	Languages  string    `json:"languages,omitempty"`
	MinConf    int       `json:"min_confidence"`
	Pages      int       `json:"pages"`
	MeanConf   float64   `json:"mean_confidence"`
	Cells      []OCRCell `json:"cells"`
	Flagged    int       `json:"flagged"`
	Confirmed  int       `json:"confirmed"`
	Status     string    `json:"status"` // pending | confirmed | clean
	UploadID   string    `json:"mapping_upload_id,omitempty"`
	CreatedBy  string    `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
	DurationMS int64     `json:"duration_ms"`
}

func (r *OCRRecord) recount() {
	r.Flagged, r.Confirmed = 0, 0
	for _, c := range r.Cells {
		if c.NeedsCheck {
			r.Flagged++
			if c.Confirmed {
				r.Confirmed++
			}
		}
	}
	switch {
	case r.Flagged == 0:
		r.Status = "clean"
	case r.Confirmed == r.Flagged:
		r.Status = "confirmed"
	default:
		r.Status = "pending"
	}
}

var ocrStoreMu sync.Mutex

func (s *Server) ocrPath(orgID, id string) (string, error) {
	if !validID(orgID) || !validID(id) {
		return "", fmt.Errorf("ocr: invalid id")
	}
	return filepath.Join(s.cfg.DataDir, "ocr", orgID, id+".json"), nil
}

func (s *Server) ocrSave(r *OCRRecord) error {
	p, err := s.ocrPath(r.OrgID, r.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return fmt.Errorf("ocr dir: %w", err)
	}
	b, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("ocr encode: %w", err)
	}
	ocrStoreMu.Lock()
	defer ocrStoreMu.Unlock()
	return writeDoc(p, b)
}

func (s *Server) ocrLoad(orgID, id string) (*OCRRecord, error) {
	p, err := s.ocrPath(orgID, id)
	if err != nil {
		return nil, err
	}
	ocrStoreMu.Lock()
	b, err := readDoc(p)
	ocrStoreMu.Unlock()
	if err != nil {
		return nil, ErrNotFound
	}
	var r OCRRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("ocr decode: %w", err)
	}
	return &r, nil
}

func (s *Server) ocrList(orgID string) []*OCRRecord {
	if !validID(orgID) {
		return nil
	}
	paths, _ := listDocs(filepath.Join(s.cfg.DataDir, "ocr", orgID))
	var out []*OCRRecord
	for _, p := range paths {
		if filepath.Ext(p) != ".json" {
			continue
		}
		if r, err := s.ocrLoad(orgID, strings.TrimSuffix(filepath.Base(p), ".json")); err == nil {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// ocrPages turns the upload into page images: an image is one page; a PDF
// is rasterised at 300 dpi.
func ocrPages(ctx context.Context, dir, kind string, data []byte) ([]string, error) {
	if kind == "image" {
		p := filepath.Join(dir, "page-1.img")
		return []string{p}, os.WriteFile(p, data, 0o600)
	}
	bin, err := exec.LookPath("pdftoppm")
	if err != nil {
		return nil, fmt.Errorf("pdftoppm (poppler) is not installed")
	}
	in := filepath.Join(dir, "scan.pdf")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, fmt.Errorf("write scan: %w", err)
	}
	if _, err := intakeRun(ctx, dir, []string{"PATH=/usr/bin:/bin", "HOME=" + dir}, bin, "-r", "300", "-gray", "-png", "-l", strconv.Itoa(ocrMaxPages), in, filepath.Join(dir, "page")); err != nil {
		return nil, fmt.Errorf("rasterise: %w", err)
	}
	pages, _ := filepath.Glob(filepath.Join(dir, "page-*.png"))
	sort.Strings(pages)
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages")
	}
	return pages, nil
}

// intakeOCR reads a scan or image into an .xlsx and its OCR record.
func (s *Server) intakeOCR(ctx context.Context, a *authCtx, name, kind string, data []byte, wantVLM bool) (intakeResult, *OCRRecord, *apiError) {
	bin, ok := ocrTesseractBin()
	vlmURL, vlmKey, vlmModel := "", os.Getenv("RECORDS_OCR_VLM_KEY"), ""
	_ = s.settingIfSet("", "intake.ocr_vlm_url", &vlmURL)
	langs := "eng"
	_ = s.settingIfSet("", "intake.ocr_languages", &langs)
	// K's OCR provider (providers_send.go), when stored, wins: it can turn
	// OCR off, choose the languages, or send every scan to the vision model.
	if o, stored := s.OCRSettings(); stored {
		if !o.Enabled {
			return intakeResult{}, nil, errf(http.StatusUnprocessableEntity, "ocr_unavailable", "text recognition is turned off in the OCR provider settings; export or type the data into the template (.xlsx or .csv)")
		}
		if o.Languages != "" {
			langs = o.Languages
		}
		if o.Mode == "vision" && o.VisionURL != "" {
			vlmURL, vlmKey, wantVLM = o.VisionURL, o.VisionKey, true
			vlmModel = o.VisionModel
		}
	}
	if !ok && (vlmURL == "" || !wantVLM) {
		return intakeResult{}, nil, errf(http.StatusUnprocessableEntity, "ocr_unavailable",
			"text recognition is not configured on this server (RECORDS_TESSERACT_PATH and RECORDS_TESSERACT_SHA256); export or type the data into the template (.xlsx or .csv)")
	}
	if wantVLM && vlmURL == "" {
		return intakeResult{}, nil, errf(http.StatusUnprocessableEntity, "ocr_vlm_unavailable", "no language-model OCR endpoint is configured (setting intake.ocr_vlm_url); upload without ocr_engine=vlm to use Tesseract")
	}
	if !ocrLangRe.MatchString(langs) {
		langs = "eng"
	}
	if ok {
		if msg := ocrCheckTessdata(langs); msg != "" {
			log.Printf("platform: ocr language packs: %s", msg)
			return intakeResult{}, nil, errf(http.StatusUnprocessableEntity, "ocr_unavailable", "the OCR language packs do not match their pinned checksums; OCR is off until they are restored")
		}
	}
	minConf := s.settingInt("", "intake.ocr_min_confidence")
	if minConf <= 0 {
		minConf = ocrDefaultMin
	}
	hard := false
	_ = s.settingIfSet("", "intake.ocr_vlm_for_hard_scans", &hard)
	model := "qwen2.5-vl-7b-instruct"
	_ = s.settingIfSet("", "intake.ocr_vlm_model", &model)
	if vlmModel != "" {
		model = vlmModel
	}

	select {
	case intakeSem <- struct{}{}:
		defer func() { <-intakeSem }()
	case <-ctx.Done():
		return intakeResult{}, nil, errf(http.StatusServiceUnavailable, "busy", "the converter is busy; try again shortly")
	}
	start := time.Now()
	work, err := os.MkdirTemp("", "records-ocr-")
	if err != nil {
		return intakeResult{}, nil, errf(http.StatusInternalServerError, "internal", "could not prepare OCR")
	}
	defer os.RemoveAll(work)
	cctx, cancel := context.WithTimeout(ctx, ocrRunLimit)
	defer cancel()
	pages, err := ocrPages(cctx, work, kind, data)
	if err != nil {
		return intakeResult{}, nil, errf(http.StatusUnprocessableEntity, "ocr_failed", "the scan could not be prepared for OCR")
	}
	rec := &OCRRecord{ID: newID("ocr_"), OrgID: a.Org.ID, Filename: name, Languages: langs, MinConf: minConf, Pages: len(pages), CreatedBy: a.User.ID, CreatedAt: s.now()}
	var sheets []xlsxSheet
	engines := map[string]bool{}
	var confSum float64
	var confN int
	for pi, page := range pages {
		sheet := fmt.Sprintf("Page %d", pi+1)
		var rows [][]string
		var confs [][]float64
		engine := "tesseract"
		if ok && !wantVLM {
			words, err := ocrTesseract(cctx, bin, work, page, langs, pi+1)
			if err != nil {
				log.Printf("platform: ocr page %d: %v", pi+1, err)
				return intakeResult{}, nil, errf(http.StatusUnprocessableEntity, "ocr_failed", "OCR could not read page %d", pi+1)
			}
			rows, confs = ocrTable(words)
			mean := ocrMean(confs)
			if hard && vlmURL != "" && (len(rows) < 2 || mean < float64(minConf)) {
				if img, err := os.ReadFile(page); err == nil {
					if vr, err := ocrVLM(cctx, vlmURL, vlmKey, model, img); err == nil {
						rows, confs, engine = vr, nil, "vlm"
					}
				}
			}
		} else {
			img, err := os.ReadFile(page)
			if err == nil {
				rows, err = ocrVLM(cctx, vlmURL, vlmKey, model, img)
			}
			if err != nil {
				log.Printf("platform: ocr vlm page %d: %v", pi+1, err)
				return intakeResult{}, nil, errf(http.StatusBadGateway, "ocr_vlm_failed", "the language-model OCR endpoint could not read page %d", pi+1)
			}
			engine = "vlm"
		}
		engines[engine] = true
		pageMean := ocrMean(confs)
		if len(rows) < 2 {
			continue
		}
		sheets = append(sheets, xlsxSheet{Name: sheet, Rows: rows, Bold: 1})
		for ri, row := range rows {
			for ci, v := range row {
				if v == "" {
					continue
				}
				c := OCRCell{Sheet: sheet, Row: ri + 1, Col: ci, Value: v, Engine: engine, Provenance: "read by OCR", Page: pi + 1}
				if engine == "tesseract" && confs != nil && confs[ri][ci] >= 0 {
					cf := confs[ri][ci]
					c.Confidence = &cf
					c.NeedsCheck = ocrNeedsCheck(cf, pageMean, minConf)
					confSum += cf
					confN++
				} else {
					c.NeedsCheck = true // a language model gives no calibrated confidence
				}
				rec.Cells = append(rec.Cells, c)
			}
		}
	}
	if len(sheets) == 0 {
		return intakeResult{}, nil, errf(http.StatusUnprocessableEntity, "no_tables", "OCR found no table in the scan; check the scan quality (300 dpi, straight, good contrast) or type the data into the template")
	}
	var names []string
	for e := range engines {
		names = append(names, e)
	}
	sort.Strings(names)
	rec.Engine = strings.Join(names, "+")
	if confN > 0 {
		rec.MeanConf = math.Round(confSum/float64(confN)*10) / 10
	}
	rec.DurationMS = time.Since(start).Milliseconds()
	rec.recount()
	out, err := writeXLSX(sheets)
	if err != nil {
		return intakeResult{}, nil, errf(http.StatusInternalServerError, "internal", "could not convert the scan")
	}
	return intakeResult{format: "xlsx", from: kind + " (OCR)", how: "read by OCR (" + rec.Engine + "); every cell keeps its confidence", filename: intakeXLSXName(name), data: out}, rec, nil
}

// ocrNeedsCheck: a cell under the threshold needs confirmation, and so does
// every cell of a page whose mean confidence is under it (on the benchmark,
// handwriting-style pages produced confident wrong values).
func ocrNeedsCheck(cell, pageMean float64, minConf int) bool {
	return cell < float64(minConf) || pageMean < float64(minConf)
}

func ocrMean(confs [][]float64) float64 {
	sum, n := 0.0, 0
	for _, r := range confs {
		for _, c := range r {
			if c >= 0 {
				sum += c
				n++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func ocrSummary(r *OCRRecord) map[string]any {
	return map[string]any{"id": r.ID, "engine": r.Engine, "cells": len(r.Cells), "needs_confirmation": r.Flagged, "confirmed": r.Confirmed,
		"mean_confidence": r.MeanConf, "min_confidence": r.MinConf, "status": r.Status, "provenance": "read by OCR"}
}

// ocrGate refuses converting a mapping upload (or batch) whose OCR cells
// still need confirmation.
func (s *Server) ocrGate(a *authCtx, key, id string) *apiError {
	ids := map[string]bool{}
	switch key {
	case "mapping/uploads/{id}/convert":
		ids[id] = true
	case "mapping/batches/{id}/convert":
		list, err := s.repo.ListMappingSessions(a.Org.ID)
		if err != nil {
			return nil
		}
		for _, m := range list {
			if m.BatchID == id {
				ids[m.ID] = true
			}
		}
	default:
		return nil
	}
	for _, r := range s.ocrList(a.Org.ID) {
		if r.UploadID != "" && ids[r.UploadID] && r.Status == "pending" {
			e := errf(http.StatusConflict, "ocr_unconfirmed", "%d value(s) read by OCR from %s need confirmation before this file can be converted; confirm them on the mapping screen", r.Flagged-r.Confirmed, r.Filename)
			e.Extra = map[string]any{"ocr": ocrSummary(r)}
			return e
		}
	}
	return nil
}

// ---------- routes ----------

func (s *Server) registerOCRRoutes() {
	rt := s.router
	rt.addCap("GET", "/intake/ocr", "mapping.read", s.handleOCRList)
	rt.addCap("GET", "/intake/ocr/{id}", "mapping.read", s.handleOCRGet)
	rt.addCap("POST", "/intake/ocr/{id}/confirm", "mapping.write", s.handleOCRConfirm)
}

func (s *Server) handleOCRList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	out := []map[string]any{}
	for _, x := range s.ocrList(a.Org.ID) {
		if st := r.URL.Query().Get("status"); st != "" && x.Status != st {
			continue
		}
		m := ocrSummary(x)
		m["filename"], m["created_at"], m["mapping_upload_id"] = x.Filename, x.CreatedAt, x.UploadID
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Server) handleOCRGet(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	rec, err := s.ocrLoad(a.Org.ID, p["id"])
	if err != nil {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, rec)
	return nil
}

// handleOCRConfirm confirms or corrects flagged cells; a correction is
// written into the mapping upload's cells.
func (s *Server) handleOCRConfirm(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Cells []struct {
			Sheet string `json:"sheet"`
			Row   int    `json:"row"`
			Col   int    `json:"col"`
			Value string `json:"value"`
		} `json:"cells"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if len(in.Cells) == 0 || len(in.Cells) > 20000 {
		return errf(http.StatusBadRequest, "invalid_cells", "send between 1 and 20,000 cells")
	}
	rec, err := s.ocrLoad(a.Org.ID, p["id"])
	if err != nil {
		return errNotFoundAPI
	}
	idx := map[string]int{}
	for i, c := range rec.Cells {
		idx[fmt.Sprintf("%s|%d|%d", c.Sheet, c.Row, c.Col)] = i
	}
	type fix struct {
		sheet    string
		row, col int
		v        string
	}
	var fixes []fix
	for _, c := range in.Cells {
		i, ok := idx[fmt.Sprintf("%s|%d|%d", c.Sheet, c.Row, c.Col)]
		if !ok {
			return errf(http.StatusBadRequest, "unknown_cell", "no OCR cell %s row %d column %d", c.Sheet, c.Row, c.Col+1)
		}
		v, ok := cleanText(c.Value, 300)
		if !ok {
			return errf(http.StatusBadRequest, "invalid_value", "row %d column %d: plain text of at most 300 characters", c.Row, c.Col+1)
		}
		cell := &rec.Cells[i]
		if v != cell.Value {
			if cell.Original == "" {
				cell.Original = cell.Value
			}
			cell.Value = v
			fixes = append(fixes, fix{c.Sheet, c.Row, c.Col, v})
		}
		cell.Confirmed, cell.ConfirmedBy = true, a.User.ID
	}
	if len(fixes) > 0 && rec.UploadID != "" {
		ms, err := s.repo.MappingSession(a.Org.ID, rec.UploadID)
		if err != nil {
			return repoErr(err)
		}
		if ms.DatasetID != "" {
			return errf(http.StatusConflict, "already_converted", "the mapping upload was already converted")
		}
		for _, f := range fixes {
			if f.sheet != ms.Sheet {
				continue
			}
			if ri := f.row - 1; ri < len(ms.Raw) && f.col < len(ms.Raw[ri]) {
				ms.Raw[ri][f.col].V = f.v
			}
			if ri := f.row - ms.HeaderRow - 1; ri >= 0 && ri < len(ms.Cells) && f.col < len(ms.Cells[ri]) {
				ms.Cells[ri][f.col].V = f.v
			}
			if f.row == ms.HeaderRow && f.col < len(ms.Headers) {
				ms.Headers[f.col] = f.v
			}
		}
		if err := s.repo.PutMappingSession(ms); err != nil {
			return repoErr(err)
		}
	}
	rec.recount()
	if err := s.ocrSave(rec); err != nil {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	s.auditSystem(a.Org.ID, "intake.ocr.confirm", rec.ID, fmt.Sprintf("%d cell(s) confirmed by %s, %d corrected", len(in.Cells), a.User.Email, len(fixes)))
	writeJSON(w, http.StatusOK, rec)
	return nil
}
