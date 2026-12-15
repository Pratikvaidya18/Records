// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Bundle output (phase 2 Q): reuse of unchanged items from the previous
// version of the same bundle, plain-words reasons for blocked items,
// progress by long poll, single-file and per-location downloads, and the
// size of the render worker pool.
//
// Naming is the same everywhere: <Location>/<Act>/<Period>/<Form> - <Title>.pdf
// inside every ZIP, and "<Form> - <Title>.pdf" for a single file (a
// contractor's register adds a "Contractor - <name>" folder before the
// period, phase 2 A).

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/render"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// BundleOrigin records how a bundle was asked for and which earlier
// version its unchanged items may be reused from.
type BundleOrigin struct {
	Preset        string     `json:"preset,omitempty"` // quick preset id, "custom", or "" (builder)
	PresetTitle   string     `json:"preset_title,omitempty"`
	SavedPresetID string     `json:"saved_preset_id,omitempty"`
	SavedName     string     `json:"saved_name,omitempty"`
	Scheduled     bool       `json:"scheduled,omitempty"`
	Contractor    string     `json:"contractor,omitempty"`
	Filter        string     `json:"filter,omitempty"`
	PeriodRule    string     `json:"period_rule,omitempty"`
	Key           string     `json:"key"`
	PreviousID    string     `json:"previous_id,omitempty"`
	Reused        int        `json:"reused"`
	FirstDoneAt   *time.Time `json:"first_done_at,omitempty"`
}

// BundleItemMeta is embedded in BundleItem.
type BundleItemMeta struct {
	// Blocked is the plain-words reason an item was refused (it is then
	// "failed" for counting, credits and operations, and "blocked" in
	// index.csv and on screen).
	Blocked    string `json:"blocked,omitempty"`
	InputHash  string `json:"input_hash,omitempty"`
	ReusedFrom string `json:"reused_from,omitempty"`
	RenderMS   int64  `json:"render_ms,omitempty"`
}

const (
	quickManifestHash   = "records_input_sha256"
	quickManifestReused = "records_reused_from"
)

// ---------- worker pool size ----------

// bundleWorkerCount bounds concurrent renders. Each render starts one pinned
// Chromium process (render/chromium_pdf.go re-verifies its sha256 before
// every start), so the bound is CPU-sized: RECORDS_BUNDLE_WORKERS (1..8),
// default the CPU count clamped to 2..4.
func bundleWorkerCount() int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("RECORDS_BUNDLE_WORKERS"))); err == nil && v >= 1 && v <= 8 {
		return v
	}
	return min(4, max(2, runtime.NumCPU()))
}

// ---------- versions and reuse ----------

// quickBundleKey identifies "the same bundle": the same selection, whatever
// the dataset (a re-upload of the same month is still the same bundle; the
// per-item input hash decides what is unchanged).
func quickBundleKey(req workforce.BundleRequest, o *BundleOrigin) string {
	norm := func(v []string) []string {
		out := append([]string(nil), v...)
		sort.Strings(out)
		return out
	}
	k := struct {
		From, To, Inspection                string
		Acts, Locations, Zones, Formats     []string
		Preset, Contractor, Filter, SavedID string
	}{req.PeriodFrom, req.PeriodTo, req.Inspection, norm(req.ActCodes), norm(req.LocationIDs), norm(req.Zones), norm(req.FormatIDs), "", "", "", ""}
	if o != nil {
		k.Preset, k.Contractor, k.Filter, k.SavedID = o.Preset, strings.ToLower(o.Contractor), o.Filter, o.SavedPresetID
	}
	b, _ := json.Marshal(k)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

// quickPrevious is the newest finished (done or partial) bundle of the org
// with the same key.
func (s *Server) quickPrevious(b Bundle) (Bundle, bool) {
	key := quickBundleKey(b.Request, b.Origin)
	list, err := s.repo.ListBundles(b.OrgID)
	if err != nil {
		return Bundle{}, false
	}
	var best Bundle
	found := false
	for _, x := range list {
		if x.ID == b.ID || x.Origin == nil || x.Origin.Key != key || (x.Status != "done" && x.Status != "partial") {
			continue
		}
		if !found || x.CreatedAt.After(best.CreatedAt) {
			best, found = x, true
		}
	}
	return best, found
}

// quickStamp sets a new bundle's origin: its key and the previous version.
func (s *Server) quickStamp(b *Bundle, origin *BundleOrigin) {
	o := BundleOrigin{}
	if origin != nil {
		o = *origin
	}
	o.Key, o.Reused, o.FirstDoneAt = quickBundleKey(b.Request, &o), 0, nil
	b.Origin = &o
	if prev, ok := s.quickPrevious(*b); ok {
		o.PreviousID = prev.ID
	}
}

// quickInputHash covers everything the renderer reads for one item except
// the preparation time, plus the engine identity, so equal hashes mean the
// same register.
func quickInputHash(req workforce.RenderRequest, page any) string {
	in := struct {
		V         int
		Entry     workforce.FormatEntry
		Org       workforce.Org
		Location  workforce.Location
		Period    string
		Employees []workforce.Employee
		Months    []workforce.MonthRecord
		History   []workforce.MonthRecord
		Watermark bool
		Status    string
		Page      any
		Engine    map[string]string
		Layout    string
		Build     string
		Footer    bool
	}{3, req.Entry, req.Org, req.Location, req.Period, req.Employees, req.Months, req.History, req.Watermark, req.Status, page, render.EngineIdentity(), statutory.LayoutVersion,
		renderBuildID(), statutory.FooterNote}
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(in); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// renderBuildID identifies the running build: the VCS revision when the
// binary carries one, and the SHA-256 of the executable. A render from an
// earlier build is never reused, so a fix to the renderer (for example the
// footer) reaches unchanged data after a deploy (team finding: stale KA
// footers reused from an older build).
var renderBuildID = sync.OnceValue(func() string {
	id := ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, st := range bi.Settings {
			if st.Key == "vcs.revision" || st.Key == "vcs.modified" {
				id += st.Key + "=" + st.Value + ";"
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		if f, err := os.Open(exe); err == nil {
			h := sha256.New()
			if _, err := io.Copy(h, f); err == nil {
				id += "exe=" + hex.EncodeToString(h.Sum(nil))
			}
			f.Close()
		}
	}
	return id
})

// renderOrReuse renders one item, or reuses the previous version's item
// with the same input hash (its stored PDF and XLSX are checked against
// their recorded hashes first).
func (s *Server) renderOrReuse(ctx context.Context, b Bundle, it BundleItem, page any, req workforce.RenderRequest) (*workforce.RenderResult, error) {
	hash := quickInputHash(req, page)
	if res, ok := s.quickReuse(b, hash); ok {
		return res, nil
	}
	res, err := safeRender(ctx, s.rend, req)
	if err == nil && hash != "" {
		if res.Manifest == nil {
			res.Manifest = map[string]any{}
		}
		res.Manifest[quickManifestHash] = hash
	}
	return res, err
}

func (s *Server) quickReuse(b Bundle, hash string) (*workforce.RenderResult, bool) {
	if hash == "" || b.Origin == nil || b.Origin.PreviousID == "" {
		return nil, false
	}
	prev, err := s.repo.Bundle(b.OrgID, b.Origin.PreviousID)
	if err != nil {
		return nil, false
	}
	for _, p := range prev.Items {
		if p.InputHash != hash || p.Status != "done" || p.PDFSHA256 == "" {
			continue
		}
		pdf, err := s.arts.Get(prev.OrgID, itemArtifact(prev.ID, p.N, "pdf"))
		if err != nil || sha256Hex(pdf) != p.PDFSHA256 {
			continue
		}
		var xlsx []byte
		if p.XLSXSHA256 != "" {
			if xlsx, err = s.arts.Get(prev.OrgID, itemArtifact(prev.ID, p.N, "xlsx")); err != nil || sha256Hex(xlsx) != p.XLSXSHA256 {
				continue
			}
		}
		res := &workforce.RenderResult{PDF: pdf, XLSX: xlsx, PDFSHA256: p.PDFSHA256, XLSXSHA256: p.XLSXSHA256, Pages: p.Pages,
			Manifest: map[string]any{quickManifestHash: hash, quickManifestReused: prev.ID}}
		for _, k := range sortedKeys(p.MissingByBinding) {
			for i := 0; i < p.MissingByBinding[k]; i++ {
				res.Missing = append(res.Missing, workforce.MissingFact{FormatID: p.FormatID, Binding: k})
			}
		}
		return res, true
	}
	return nil, false
}

// quickItemOutcome records, under the runner lock, what happened to one
// item: the blocked reason, its input hash, reuse and timing.
func quickItemOutcome(b *Bundle, x *BundleItem, res *workforce.RenderResult, rerr error, took time.Duration) {
	x.RenderMS = took.Milliseconds()
	if rerr != nil {
		x.Blocked = quickBlockedReason(rerr)
		return
	}
	if res == nil {
		return
	}
	x.InputHash, _ = res.Manifest[quickManifestHash].(string)
	x.ReusedFrom, _ = res.Manifest[quickManifestReused].(string)
	if b.Origin != nil {
		if x.ReusedFrom != "" {
			b.Origin.Reused++
		}
		if b.Origin.FirstDoneAt == nil {
			now := time.Now().UTC()
			b.Origin.FirstDoneAt = &now
		}
	}
}

// quickBlockedReason states in plain words why an item was refused rather
// than failed: a layout without data bindings (gaps PG-17), another named
// renderer blocker, or an owner register-blocking validation rule.
func quickBlockedReason(err error) string {
	var be *render.BlockedError
	if errors.As(err, &be) && be != nil {
		for _, b := range be.Blockers {
			if b.Code == "NO_DATA_BINDINGS" {
				return "blocked — layout has no data bindings: no column of this format is linked to employee or wage data, so it would print an empty register. It was not generated."
			}
		}
		msgs := []string{}
		for _, b := range be.Blockers {
			if len(msgs) == 3 {
				break
			}
			msgs = append(msgs, b.Message)
		}
		return "blocked — " + strings.Join(msgs, "; ")
	}
	if m := err.Error(); strings.HasPrefix(m, "blocked by validation rule") {
		return "blocked — " + strings.TrimPrefix(m, "blocked by ")
	}
	return ""
}

func quickIndexStatus(it BundleItem) string {
	if it.Blocked != "" {
		return "blocked"
	}
	return it.Status
}

// quickReadme adds the blocked and reused items to README.txt.
func (s *Server) quickReadme(p func(string, ...any), b Bundle) {
	if b.Origin != nil && (b.Origin.PresetTitle != "" || b.Origin.SavedName != "") {
		p("")
		switch {
		case b.Origin.SavedName != "" && b.Origin.Scheduled:
			p("Prepared by the monthly schedule of the saved preset %q.", b.Origin.SavedName)
		case b.Origin.SavedName != "":
			p("Prepared from the saved preset %q.", b.Origin.SavedName)
		default:
			p("Prepared from the quick bundle %q.", b.Origin.PresetTitle)
		}
		if b.Origin.Contractor != "" {
			p("Contractor: %s", b.Origin.Contractor)
		}
	}
	p("")
	p("Blocked (not generated, with the reason in plain words):")
	n := 0
	for _, it := range b.Items {
		if it.Blocked == "" {
			continue
		}
		n++
		p("  [%d] %s — %s %s %s — %s: %s", it.N, it.LocationName, strings.ToUpper(it.ActCode), it.FormCode, it.Title, it.Period, it.Blocked)
	}
	if n == 0 {
		p("  none")
	}
	if b.Origin != nil && b.Origin.Reused > 0 {
		p("")
		p("Reused unchanged from the previous version %s (same data, format and renderer; the preparation date printed on those pages is the earlier one):", b.Origin.PreviousID)
		for _, it := range b.Items {
			if it.ReusedFrom != "" {
				p("  [%d] %s", it.N, it.PDFPath)
			}
		}
	}
	p("")
	p("File names: <Location>/<Act>/<Period>/<Form> - <Title>.pdf (and .xlsx); a contractor's register sits in a \"Contractor - <name>\" folder before the period.")
}

// ---------- progress ----------

func bundleFingerprint(b Bundle) string {
	running := 0
	for _, it := range b.Items {
		if it.Status == "running" {
			running++
		}
	}
	return fmt.Sprintf("%s.%d.%d.%d.%t.%s", b.Status, b.Done, b.Failed, running, b.ZipSHA256 != "", b.Error)
}

// GET /bundles/{id}/progress?since=<fingerprint>: answers at once when the
// bundle differs from `since` (or is finished), otherwise waits up to 20 s
// for a change. A long poll needs no streaming support from proxies.
func (s *Server) handleBundleProgress(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	since := r.URL.Query().Get("since")
	if len(since) > 200 {
		return errf(http.StatusBadRequest, "bad_since", "since too long")
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		b, err := s.repo.Bundle(a.Org.ID, p["id"])
		if err != nil {
			return repoErr(err)
		}
		if !bundleInScope(a, b) {
			return errNotFoundAPI
		}
		fp := bundleFingerprint(b)
		terminal := b.Status != "queued" && b.Status != "running"
		if fp != since || terminal || time.Now().After(deadline) {
			v := bundleView(b)
			v["fingerprint"], v["origin"] = fp, b.Origin
			writeJSON(w, http.StatusOK, v)
			return nil
		}
		select {
		case <-r.Context().Done():
			return nil
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// ---------- downloads ----------

// contentDisposition names a download with an ASCII fallback and the UTF-8
// name (RFC 6266 / 5987).
func contentDisposition(kind, name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, kind, ascii, rfc5987Escape(name))
}

func (s *Server) bundleForDownload(a *authCtx, id string) (Bundle, *apiError) {
	b, err := s.repo.Bundle(a.Org.ID, id)
	if err != nil {
		return b, repoErr(err)
	}
	if !bundleInScope(a, b) {
		return b, errNotFoundAPI
	}
	return b, nil
}

// GET /bundles/{id}/files/{n}?type=pdf|xlsx&disposition=inline|attachment:
// one register, named "<Form> - <Title>.pdf". Charged like the item PDF.
func (s *Server) handleBundleFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.bundleForDownload(a, p["id"])
	if e != nil {
		return e
	}
	n, err := strconv.Atoi(p["n"])
	if err != nil || n < 1 || n > len(b.Items) {
		return errNotFoundAPI
	}
	it := b.Items[n-1]
	if it.Status != "done" {
		if it.Blocked != "" {
			return errf(http.StatusConflict, "item_blocked", "%s", it.Blocked)
		}
		return errf(http.StatusConflict, "item_not_ready", "item %d is %s", n, it.Status)
	}
	q := r.URL.Query()
	typ, disp := q.Get("type"), q.Get("disposition")
	if typ == "" {
		typ = "pdf"
	}
	if disp == "" {
		disp = "inline"
	}
	if (typ != "pdf" && typ != "xlsx") || (disp != "inline" && disp != "attachment") {
		return errf(http.StatusBadRequest, "bad_request", "type is pdf or xlsx; disposition is inline or attachment")
	}
	sha, name, ctype := it.PDFSHA256, path.Base(it.PDFPath), "application/pdf"
	if typ == "xlsx" {
		if it.XLSXSHA256 == "" {
			return errf(http.StatusNotFound, "no_xlsx", "this register has no spreadsheet copy")
		}
		sha, name, ctype = it.XLSXSHA256, path.Base(it.XLSXPath), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	data, err := s.arts.Get(b.OrgID, itemArtifact(b.ID, n, typ))
	if err != nil {
		return repoErr(err)
	}
	if _, e := s.requireApprovedDownload(a, b); e != nil { // item 3: downloads gated on approval
		return e
	}
	if sha256Hex(data) != sha {
		return errf(http.StatusInternalServerError, "integrity", "stored file failed its integrity check")
	}
	if e := s.chargeDownload(a, b.ID); e != nil {
		return e
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", contentDisposition(disp, name))
	w.Header().Set("X-Content-SHA256", sha)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// GET /bundles/{id}/locations/{locationId}/download.zip: one location's
// registers at their usual paths, with its own index.csv and README.txt.
// Gated and charged like the full ZIP.
func (s *Server) handleBundleLocationZip(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.bundleForDownload(a, p["id"])
	if e != nil {
		return e
	}
	if b.Status != "done" && b.Status != "partial" {
		return errf(http.StatusConflict, "bundle_not_ready", "bundle is %s; download is available when it is done or partial", b.Status)
	}
	locID := p["locationId"]
	var items []BundleItem
	for _, it := range b.Items {
		if it.LocationID == locID {
			items = append(items, it)
		}
	}
	if len(items) == 0 || !a.inScope(locID) {
		return errNotFoundAPI
	}
	if _, e := s.requireApprovedDownload(a, b); e != nil {
		return e
	}
	data, err := s.locationZip(b, items)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "the location archive could not be built: %s", truncate(err.Error(), 200))
	}
	if e := s.chargeDownload(a, b.ID); e != nil {
		return e
	}
	name := "records-bundle-" + b.ID + " - " + sanitizeName(items[0].LocationName) + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", name))
	w.Header().Set("X-Content-SHA256", sha256Hex(data))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

func (s *Server) locationZip(b Bundle, items []BundleItem) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mod := s.now()
	add := func(name string, data []byte) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: mod})
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	var ic bytes.Buffer
	cw := csv.NewWriter(&ic)
	_ = cw.Write([]string{"n", "status", "location", "act_code", "period", "form_code", "title", "pages", "missing_count", "pdf_path", "pdf_sha256", "reason"})
	var readme strings.Builder
	fmt.Fprintf(&readme, "RECORDS BUNDLE %s — %s\n%s\nLocation: %s\nPeriod: %s to %s\n\n", b.ID, bundleStatusText, strings.Repeat("=", 66), items[0].LocationName, b.Request.PeriodFrom, b.Request.PeriodTo)
	for _, it := range items {
		pdfPath := ""
		if it.Status == "done" {
			pdf, err := s.arts.Get(b.OrgID, itemArtifact(b.ID, it.N, "pdf"))
			if err != nil || sha256Hex(pdf) != it.PDFSHA256 {
				return nil, fmt.Errorf("item %d PDF missing or changed", it.N)
			}
			if err := add(it.PDFPath, pdf); err != nil {
				return nil, err
			}
			pdfPath = it.PDFPath
			if it.XLSXSHA256 != "" {
				x, err := s.arts.Get(b.OrgID, itemArtifact(b.ID, it.N, "xlsx"))
				if err != nil || sha256Hex(x) != it.XLSXSHA256 {
					return nil, fmt.Errorf("item %d XLSX missing or changed", it.N)
				}
				if err := add(it.XLSXPath, x); err != nil {
					return nil, err
				}
			}
		}
		reason := it.Blocked
		if reason == "" {
			reason = it.Error
		}
		fmt.Fprintf(&readme, "[%d] %s %s — %s — %s", it.N, strings.ToUpper(it.ActCode), it.FormCode, it.Period, quickIndexStatus(it))
		if reason != "" {
			fmt.Fprintf(&readme, ": %s", reason)
		} else if pdfPath != "" {
			fmt.Fprintf(&readme, " (%d page(s), %d missing fact(s)) %s", it.Pages, it.MissingCount, pdfPath)
		}
		readme.WriteString("\n")
		row := []string{strconv.Itoa(it.N), quickIndexStatus(it), it.LocationName, it.ActCode, it.Period, it.FormCode, it.Title,
			strconv.Itoa(it.Pages), strconv.Itoa(it.MissingCount), pdfPath, it.PDFSHA256, reason}
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		_ = cw.Write(row)
	}
	cw.Flush()
	readme.WriteString("\nThe full bundle ZIP has every location, the validation summary and the complete README.\nOutputs are prepared from the client's data as supplied; they are not legally certified.\n")
	if err := add("index.csv", ic.Bytes()); err != nil {
		return nil, err
	}
	if err := add("README.txt", []byte(readme.String())); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// rfc5987Escape percent-encodes everything outside the RFC 5987 attr-char set,
// so a name with "@" or "," still parses in a strict Content-Disposition reader.
func rfc5987Escape(name string) string {
	var b strings.Builder
	for _, c := range []byte(name) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', strings.IndexByte("!#$&+-.^_`|~", c) >= 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
