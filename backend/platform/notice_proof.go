// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Display-notice proof (phase 2 O2). For every notice or abstract the
// notices engine applies to a location, a site user uploads a photograph of
// it on display; a second person accepts or rejects it with a reason.
// Coverage per location says which notices are proven, missing, awaiting
// review, rejected, expiring, expired or need renewal because the notice's
// content changed (new minimum-wage rates, a new holiday list) since the
// photograph was taken. A proof is valid for the cycle in the settings
// registry (notices.proof_cycle_days) and turns "expiring" that many days
// before (notices.proof_reminder_days); missing, expiring and changed
// notices appear in the compliance calendar as "notice" items, so
// workstream N's reminder rules send the reminders. Accepted photographs
// are added to inspection packs as an annexure.
//
// Uploads take the evidence safe-upload path (size cap, type allowlist by
// extension and magic bytes, hDetectKind) and are then decoded and
// re-encoded, which drops every metadata block (EXIF, XMP, ICC, text
// chunks). Only the capture date is kept, read from EXIF before
// re-encoding and stored beside the photo. Images are downscaled so the
// longer side is at most noticeProofMaxSide pixels.
//
//   GET  /notices/proofs/coverage[?location_id=]   coverage per location
//   GET  /notices/proofs[?status=&location_id=]    proofs (review queue)
//   POST /notices/proofs                           multipart upload
//   POST /notices/proofs/{id}/review               accept | reject (reason)
//   GET  /notices/proofs/{id}/photo                the stored photo

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/notices"
	"interim-registers/workforce"
)

const (
	noticeProofMaxBytes  = 8 << 20 // upload cap before re-encoding
	noticeProofMaxSide   = 1600    // stored photo: longer side in pixels
	noticeProofMaxPixels = 50_000_000
	noticeProofQuality   = 80
)

// NoticeProof is one photograph of a displayed notice.
type NoticeProof struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	LocationID  string     `json:"location_id"`
	ItemID      string     `json:"item_id"`
	Title       string     `json:"title"`
	Lang        string     `json:"lang"`
	DisplayedOn string     `json:"displayed_on"`          // YYYY-MM-DD (from the user, else the capture date)
	CapturedAt  string     `json:"captured_at,omitempty"` // EXIF DateTimeOriginal, the only metadata kept
	Fingerprint string     `json:"fingerprint"`           // notice content at upload time
	ContentType string     `json:"content_type"`
	Size        int        `json:"size"`
	Width       int        `json:"width"`
	Height      int        `json:"height"`
	SHA256      string     `json:"sha256"`
	Status      string     `json:"status"` // pending | accepted | rejected
	UploadedBy  string     `json:"uploaded_by"`
	UploadName  string     `json:"uploaded_name,omitempty"`
	UploadedAt  time.Time  `json:"uploaded_at"`
	ReviewedBy  string     `json:"reviewed_by,omitempty"`
	ReviewName  string     `json:"reviewed_name,omitempty"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
	ReviewNote  string     `json:"review_note,omitempty"`
}

type noticeProofState struct {
	Proofs map[string]NoticeProof `json:"proofs"`
}

func (s *noticeProofState) init() {
	if s.Proofs == nil {
		s.Proofs = map[string]NoticeProof{}
	}
}

type noticeProofRepository interface {
	PutNoticeProof(p NoticeProof) error
	NoticeProof(orgID, id string) (NoticeProof, error)
	ListNoticeProofs(orgID string) ([]NoticeProof, error) // newest first
}

func (f *FileStore) PutNoticeProof(p NoticeProof) error {
	return f.mutate(func(st *fileState) (func(), error) {
		st.Proofs.init()
		if old, ok := st.Proofs.Proofs[p.ID]; ok && old.OrgID != p.OrgID {
			return nil, ErrNotFound
		}
		u := restoreKey(st.Proofs.Proofs, p.ID)
		st.Proofs.Proofs[p.ID] = p
		return u, nil
	})
}

func (f *FileStore) NoticeProof(orgID, id string) (NoticeProof, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	p, ok := f.st.Proofs.Proofs[id]
	if !ok || p.OrgID != orgID {
		return NoticeProof{}, ErrNotFound
	}
	return p, nil
}

func (f *FileStore) ListNoticeProofs(orgID string) ([]NoticeProof, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []NoticeProof{}
	for _, p := range f.st.Proofs.Proofs {
		if p.OrgID == orgID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].UploadedAt.Equal(out[j].UploadedAt) {
			return out[i].UploadedAt.After(out[j].UploadedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (s *Server) registerNoticeProofRoutes() {
	rt := s.router
	rt.addCap("GET", "/notices/proofs/coverage", "repository.read", s.handleNoticeProofCoverage)
	rt.addCap("GET", "/notices/proofs", "repository.read", s.handleListNoticeProofs)
	rt.addCap("POST", "/notices/proofs", "evidence.write", s.handleUploadNoticeProof)
	rt.addCap("POST", "/notices/proofs/{id}/review", "pack.lock", s.handleReviewNoticeProof)
	rt.addCap("GET", "/notices/proofs/{id}/photo", "repository.read", s.handleNoticeProofPhoto)
}

// ---------- policy (settings registry, workstream K) ----------

type noticeProofPolicy struct {
	CycleDays    int `json:"cycle_days"`
	ReminderDays int `json:"reminder_days"`
}

func (s *Server) noticeProofPolicy(orgID string) noticeProofPolicy {
	return noticeProofPolicy{CycleDays: s.settingInt(orgID, "notices.proof_cycle_days"), ReminderDays: s.settingInt(orgID, "notices.proof_reminder_days")}
}

// ---------- applicable notices and content fingerprint ----------

// noticeProofNeed is one notice that applies to a location.
type noticeProofNeed struct {
	ItemID      string   `json:"item_id"`
	Title       string   `json:"title"`
	Act         string   `json:"act"`
	FormNo      string   `json:"form_no,omitempty"`
	DisplayRule string   `json:"display_rule"`
	Languages   []string `json:"languages"`
	Fingerprint string   `json:"fingerprint"`
}

var noticeProofListField = regexp.MustCompile(`^([a-z_]+?)_[0-9]+_[a-z0-9_]+$`)

// noticeFingerprint hashes the data a notice prints (its templates' merge
// fields), so a change of minimum-wage rates, holidays, address or any other
// printed value means the displayed copy must be renewed.
func noticeFingerprint(it *notices.Item, eff notices.Effective) string {
	names := map[string]bool{}
	if it != nil {
		for _, t := range it.Templates {
			for _, f := range t.Fields {
				names[f] = true
			}
		}
	}
	h := sha256.New()
	h.Write([]byte("notice-content-v1\x00"))
	if it != nil {
		h.Write([]byte(it.ID + "\x00"))
	}
	lists := map[string]bool{}
	for _, n := range sortedKeys(names) {
		if m := noticeProofListField.FindStringSubmatch(n); m != nil {
			if _, ok := eff.Lists[m[1]]; ok {
				lists[m[1]] = true
				continue
			}
		}
		fmt.Fprintf(h, "%s=%s\x00", n, eff.Fields[n].Value)
	}
	for _, l := range sortedKeys(lists) {
		b, _ := json.Marshal(eff.Lists[l])
		fmt.Fprintf(h, "list:%s=%s\x00", l, b)
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// noticeProofNeeds lists the notices the engine applies to a location.
func (s *Server) noticeProofNeeds(orgID string, loc workforce.Location) ([]noticeProofNeed, error) {
	g := s.noticeGen()
	if g == nil || g.Pack == nil {
		return nil, errors.New("the notices pack is not configured on this server")
	}
	src, err := s.noticeSource(orgID, loc)
	if err != nil {
		return nil, err
	}
	var eff notices.Effective
	app, err := safeCall(func() notices.Applicability {
		eff = notices.Resolve(src, g.Pack.Calendar)
		return g.Pack.Decide(eff, notices.Options{})
	})
	if err != nil {
		return nil, err
	}
	out := []noticeProofNeed{}
	for _, n := range app.Items {
		it := g.Pack.Items[n.ItemID]
		need := noticeProofNeed{ItemID: n.ItemID, Title: n.Title, DisplayRule: n.DisplayRule, Fingerprint: noticeFingerprint(it, eff)}
		if it != nil {
			need.Act, need.FormNo = it.Act, it.FormNo
		}
		for _, l := range n.Languages {
			if l.Include {
				need.Languages = append(need.Languages, l.Lang)
			}
		}
		out = append(out, need)
	}
	return out, nil
}

// ---------- coverage ----------

type noticeProofCover struct {
	noticeProofNeed
	Status    string       `json:"status"` // proven | expiring | expired | renewal_needed | pending_review | rejected | missing
	Reason    string       `json:"reason"`
	ExpiresOn string       `json:"expires_on,omitempty"`
	Proof     *NoticeProof `json:"proof,omitempty"`  // the accepted proof in force
	Latest    *NoticeProof `json:"latest,omitempty"` // the newest upload
	History   int          `json:"uploads"`
}

func noticeAddDays(d string, n int) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// noticeProofStatus decides the coverage of one notice from its proofs
// (newest first), the notice's current fingerprint, today and the policy.
func noticeProofStatus(need noticeProofNeed, proofs []NoticeProof, today string, pol noticeProofPolicy) noticeProofCover {
	c := noticeProofCover{noticeProofNeed: need, Status: "missing", Reason: "No photograph of this notice on display has been uploaded.", History: len(proofs)}
	if len(proofs) > 0 {
		p := proofs[0]
		c.Latest = &p
	}
	var acc *NoticeProof
	for i := range proofs {
		if proofs[i].Status == "accepted" {
			acc = &proofs[i]
			break
		}
	}
	if acc != nil {
		c.Proof = acc
		c.ExpiresOn = noticeAddDays(acc.DisplayedOn, pol.CycleDays)
		switch {
		case acc.Fingerprint != need.Fingerprint:
			c.Status, c.Reason = "renewal_needed", "The notice's content changed after this photograph (for example new wage rates or holidays): display the new notice and upload a new photograph."
		case c.ExpiresOn < today:
			c.Status, c.Reason = "expired", fmt.Sprintf("The display proof is older than the %d-day cycle.", pol.CycleDays)
		case noticeAddDays(today, pol.ReminderDays) >= c.ExpiresOn:
			c.Status, c.Reason = "expiring", "The display proof expires on "+c.ExpiresOn+"."
		default:
			c.Status, c.Reason = "proven", "Accepted photograph on display since "+acc.DisplayedOn+"."
		}
	}
	// Only an upload made after the accepted one can replace it.
	if c.Latest != nil && (acc == nil || c.Latest.UploadedAt.After(acc.UploadedAt)) && c.Status != "proven" {
		switch c.Latest.Status {
		case "pending":
			c.Status, c.Reason = "pending_review", "A photograph uploaded on "+c.Latest.UploadedAt.Format("2006-01-02")+" waits for review."
		case "rejected":
			if acc == nil {
				c.Status, c.Reason = "rejected", "The last photograph was rejected: "+c.Latest.ReviewNote
			}
		}
	}
	return c
}

type noticeProofLocCover struct {
	LocationID   string             `json:"location_id"`
	LocationName string             `json:"location_name"`
	State        string             `json:"state"`
	Items        []noticeProofCover `json:"items"`
	Counts       map[string]int     `json:"counts"`
	Error        string             `json:"error,omitempty"`
}

func (s *Server) noticeProofCoverage(orgID string, locs []workforce.Location) []noticeProofLocCover {
	proofs, _ := s.repo.ListNoticeProofs(orgID)
	by := map[string][]NoticeProof{}
	for _, p := range proofs {
		k := p.LocationID + "|" + p.ItemID
		by[k] = append(by[k], p)
	}
	pol := s.noticeProofPolicy(orgID)
	today := s.now().Format("2006-01-02")
	out := []noticeProofLocCover{}
	for _, l := range locs {
		lc := noticeProofLocCover{LocationID: l.ID, LocationName: l.Name, State: l.State, Items: []noticeProofCover{}, Counts: map[string]int{}}
		needs, err := s.noticeProofNeeds(orgID, l)
		if err != nil {
			lc.Error = err.Error()
		}
		for _, n := range needs {
			c := noticeProofStatus(n, by[l.ID+"|"+n.ItemID], today, pol)
			lc.Items = append(lc.Items, c)
			lc.Counts[c.Status]++
		}
		out = append(out, lc)
	}
	return out
}

func (s *Server) scopedLocations(a *authCtx, only string) ([]workforce.Location, *apiError) {
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	out := []workforce.Location{}
	for _, l := range all {
		if a.inScope(l.ID) && (only == "" || l.ID == only) {
			out = append(out, l)
		}
	}
	if only != "" && len(out) == 0 {
		return nil, errNotFoundAPI
	}
	return out, nil
}

func (s *Server) handleNoticeProofCoverage(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	locs, e := s.scopedLocations(a, r.URL.Query().Get("location_id"))
	if e != nil {
		return e
	}
	cov := s.noticeProofCoverage(a.Org.ID, locs)
	tot := map[string]int{}
	for _, l := range cov {
		for k, v := range l.Counts {
			tot[k] += v
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"locations": cov, "totals": tot, "policy": s.noticeProofPolicy(a.Org.ID),
		"can_upload": a.can("evidence.write"), "can_review": a.can("pack.lock"), "today": s.now().Format("2006-01-02"),
		"note": "Photographs are stored without metadata except the capture date. The cycle and reminder days are set in Settings (notices.proof_cycle_days, notices.proof_reminder_days)."})
	return nil
}

func (s *Server) handleListNoticeProofs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	list, err := s.repo.ListNoticeProofs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []NoticeProof{}
	for _, p := range list {
		if !a.inScope(p.LocationID) || (q.Get("status") != "" && p.Status != q.Get("status")) || (q.Get("location_id") != "" && p.LocationID != q.Get("location_id")) {
			continue
		}
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// ---------- upload ----------

// noticeExifDate reads DateTimeOriginal (or DateTime) from a JPEG's EXIF
// block as YYYY-MM-DD; "" when absent or malformed.
func noticeExifDate(b []byte) string {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return ""
	}
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return ""
		}
		marker := b[i+1]
		if marker == 0xDA || marker == 0xD9 { // start of scan: no more metadata
			return ""
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if n < 2 || i+2+n > len(b) {
			return ""
		}
		seg := b[i+4 : i+2+n]
		if marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return exifTIFFDate(seg[6:])
		}
		i += 2 + n
	}
	return ""
}

func exifTIFFDate(t []byte) string {
	if len(t) < 8 {
		return ""
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return ""
	}
	type entry struct{ tag, typ, count, val uint32 }
	readIFD := func(off uint32) []entry {
		if int(off)+2 > len(t) {
			return nil
		}
		n := int(bo.Uint16(t[off:]))
		var out []entry
		for i := 0; i < n && i < 512; i++ {
			p := int(off) + 2 + i*12
			if p+12 > len(t) {
				break
			}
			out = append(out, entry{uint32(bo.Uint16(t[p:])), uint32(bo.Uint16(t[p+2:])), bo.Uint32(t[p+4:]), bo.Uint32(t[p+8:])})
		}
		return out
	}
	str := func(e entry) string {
		if e.typ != 2 || e.count < 19 || int(e.val)+19 > len(t) {
			return ""
		}
		v := string(t[e.val : e.val+19]) // "YYYY:MM:DD HH:MM:SS"
		d := strings.ReplaceAll(v[:10], ":", "-")
		if !validDate(d) {
			return ""
		}
		return d
	}
	var fallback string
	for _, e := range readIFD(bo.Uint32(t[4:])) {
		switch e.tag {
		case 0x0132:
			fallback = str(e)
		case 0x8769:
			for _, x := range readIFD(e.val) {
				if x.tag == 0x9003 {
					if d := str(x); d != "" {
						return d
					}
				}
			}
		}
	}
	return fallback
}

// noticeReencode decodes the image and encodes it again, downscaled, with
// no metadata.
func noticeReencode(kind string, data []byte) ([]byte, int, int, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, errors.New("the image could not be read")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > noticeProofMaxPixels {
		return nil, 0, 0, errors.New("the image is too large in pixels")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, errors.New("the image could not be decoded")
	}
	img = noticeDownscale(img, noticeProofMaxSide)
	var buf bytes.Buffer
	if kind == "png" {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: noticeProofQuality})
	}
	if err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	return buf.Bytes(), b.Dx(), b.Dy(), nil
}

// noticeDownscale averages source pixels into a smaller RGBA image.
func noticeDownscale(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return out
	}
	nw, nh := maxSide, h*maxSide/w
	if h > w {
		nw, nh = w*maxSide/h, maxSide
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	out := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		y0, y1 := y*h/nh, (y+1)*h/nh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < nw; x++ {
			x0, x1 := x*w/nw, (x+1)*w/nw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, al, n uint64
			for sy := y0; sy < y1; sy += 1 + (y1-y0)/4 { // sample at most ~4×4 per output pixel
				for sx := x0; sx < x1; sx += 1 + (x1-x0)/4 {
					cr, cg, cb, ca := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, al, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), al+uint64(ca), n+1
				}
			}
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = uint8(r/n>>8), uint8(g/n>>8), uint8(bl/n>>8), uint8(al/n>>8)
		}
	}
	return out
}

// Photos live beside the evidence vault: DATA_DIR/notice-proofs/<org>/<id>.bin.
func (s *Server) noticeProofPath(orgID, id string) (string, error) {
	if !validID(orgID) || !validID(id) {
		return "", fmt.Errorf("platform: invalid notice proof id")
	}
	return filepath.Join(filepath.Clean(s.cfg.DataDir), "notice-proofs", orgID, id+".bin"), nil
}

func (s *Server) putNoticeProofBytes(orgID, id string, data []byte) error {
	p, err := s.noticeProofPath(orgID, id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(p, data)
}

// noticeProofBytes reads a stored photo and checks its hash.
func (s *Server) noticeProofBytes(p NoticeProof) ([]byte, error) {
	path, err := s.noticeProofPath(p.OrgID, p.ID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path) // #nosec G304 -- path built from validated ids under DATA_DIR
	if err != nil {
		return nil, err
	}
	if sha256Hex(data) != p.SHA256 {
		return nil, errors.New("notice proof failed its integrity check")
	}
	return data, nil
}

func noticeProofExt(p NoticeProof) string {
	if p.ContentType == "image/png" {
		return "png"
	}
	return "jpg"
}

func (s *Server) handleUploadNoticeProof(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	r.Body = http.MaxBytesReader(w, r.Body, noticeProofMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return errf(http.StatusRequestEntityTooLarge, "too_large", "the photograph is larger than %d MB", noticeProofMaxBytes>>20)
		}
		return errf(http.StatusBadRequest, "invalid_upload", "send the photograph as multipart/form-data")
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "file_required", "Choose a photograph of the displayed notice.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, noticeProofMaxBytes+1))
	if err != nil || len(data) == 0 {
		return errf(http.StatusBadRequest, "file_required", "the photograph is empty or could not be read")
	}
	if len(data) > noticeProofMaxBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "the photograph is larger than %d MB", noticeProofMaxBytes>>20)
	}
	kind, kerr := hDetectKind(hdr.Filename, data) // the evidence safe-upload checks
	if kerr == nil && kind != "jpg" && kind != "png" {
		kerr = errors.New("upload a JPG or PNG photograph")
	}
	if kerr != nil {
		return errf(http.StatusUnprocessableEntity, "rejected_file", "%s", kerr.Error())
	}
	locID, itemID, lang, displayed := r.FormValue("location_id"), r.FormValue("item_id"), r.FormValue("lang"), r.FormValue("displayed_on")
	loc, err := s.repo.Location(a.Org.ID, locID)
	if err != nil || !a.inScope(locID) {
		return errNotFoundAPI
	}
	needs, nerr := s.noticeProofNeeds(a.Org.ID, loc)
	if nerr != nil {
		return errf(http.StatusServiceUnavailable, "notices_unavailable", "%s", nerr.Error())
	}
	var need *noticeProofNeed
	for i := range needs {
		if needs[i].ItemID == itemID {
			need = &needs[i]
		}
	}
	fields := map[string]string{}
	if need == nil {
		fields["item_id"] = "Choose a notice that applies to this location."
	} else if lang == "" && len(need.Languages) > 0 {
		lang = need.Languages[0]
	} else if need != nil && len(need.Languages) > 0 && !contains(need.Languages, lang) {
		fields["lang"] = "Choose one of the languages this notice is displayed in: " + strings.Join(need.Languages, ", ")
	}
	captured := ""
	if kind == "jpg" {
		captured = noticeExifDate(data)
	}
	today := s.now().Format("2006-01-02")
	if displayed == "" {
		displayed = captured
	}
	if displayed == "" {
		displayed = today
	}
	if !validDate(displayed) || displayed > today {
		fields["displayed_on"] = "Give the date the photograph was taken (YYYY-MM-DD, not in the future)."
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": fields}}
	}
	clean, wd, ht, rerr := noticeReencode(kind, data)
	if rerr != nil {
		return errf(http.StatusUnprocessableEntity, "rejected_file", "%s", rerr.Error())
	}
	p := NoticeProof{ID: newID("ntp_"), OrgID: a.Org.ID, LocationID: loc.ID, ItemID: need.ItemID, Title: need.Title, Lang: lang, DisplayedOn: displayed,
		CapturedAt: captured, Fingerprint: need.Fingerprint, ContentType: hEvidenceKinds[kind], Size: len(clean), Width: wd, Height: ht,
		SHA256: sha256Hex(clean), Status: "pending", UploadedBy: a.User.ID, UploadName: a.User.Name, UploadedAt: s.now()}
	if err := s.putNoticeProofBytes(a.Org.ID, p.ID, clean); err != nil {
		return errf(http.StatusInternalServerError, "storage", "the photograph could not be stored")
	}
	if err := s.repo.PutNoticeProof(p); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, p)
	return nil
}

func (s *Server) handleReviewNoticeProof(w http.ResponseWriter, r *http.Request, pp params, a *authCtx) *apiError {
	var in struct {
		Decision string `json:"decision"` // accept | reject
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	p, err := s.repo.NoticeProof(a.Org.ID, pp["id"])
	if err != nil || !a.inScope(p.LocationID) {
		return errNotFoundAPI
	}
	note, ok := cleanNote(in.Note, 500)
	switch {
	case in.Decision != "accept" && in.Decision != "reject":
		return errf(http.StatusBadRequest, "invalid_decision", "decision must be accept or reject")
	case !ok:
		return errf(http.StatusBadRequest, "invalid_note", "the note must be at most 500 characters of plain text")
	case in.Decision == "reject" && note == "":
		return errf(http.StatusUnprocessableEntity, "reason_required", "give the reason for rejecting the photograph")
	case p.Status != "pending":
		return errf(http.StatusConflict, "already_reviewed", "this photograph was already %s", p.Status)
	case p.UploadedBy == a.User.ID:
		return errf(http.StatusForbidden, "maker_checker", "the person who uploaded the photograph cannot review it")
	}
	now := s.now()
	p.Status = map[string]string{"accept": "accepted", "reject": "rejected"}[in.Decision]
	p.ReviewedBy, p.ReviewName, p.ReviewedAt, p.ReviewNote = a.User.ID, a.User.Name, &now, note
	if err := s.repo.PutNoticeProof(p); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (s *Server) handleNoticeProofPhoto(w http.ResponseWriter, r *http.Request, pp params, a *authCtx) *apiError {
	p, err := s.repo.NoticeProof(a.Org.ID, pp["id"])
	if err != nil || !a.inScope(p.LocationID) {
		return errNotFoundAPI
	}
	kind := noticeProofExt(p)
	data, err := s.noticeProofBytes(p)
	if err != nil {
		return errf(http.StatusInternalServerError, "integrity", "the stored photograph failed its integrity check")
	}
	w.Header().Set("Content-Type", p.ContentType)
	w.Header().Set("Content-Disposition", contentDisposition("inline", p.ID+"."+kind))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data)
	return nil
}

// ---------- calendar (workstream N) and inspection-pack annexure ----------

// noticeProofCalendar turns missing, expiring, expired, changed and
// rejected display proofs into calendar items of kind "notice", so N's
// reminder rules and lead days apply to them.
func (s *Server) noticeProofCalendar(in alertsCalendarInput, locs []workforce.Location, inWindow func(string) bool) []CalendarItem {
	if s.noticeGen() == nil {
		return nil
	}
	var out []CalendarItem
	for _, lc := range s.noticeProofCoverage(in.OrgID, locs) {
		for _, c := range lc.Items {
			due := in.Today
			switch c.Status {
			case "proven", "pending_review":
				continue
			case "expiring", "expired":
				due = c.ExpiresOn
			}
			if !inWindow(due) && due >= in.Today {
				continue
			}
			out = append(out, CalendarItem{ID: "nproof:" + lc.LocationID + ":" + c.ItemID, Kind: "notice", Title: "Display proof — " + c.Title + " (" + strings.ReplaceAll(c.Status, "_", " ") + ")",
				LocationID: lc.LocationID, DueDate: due, Recurrence: "annual", State: c.Status, PenaltyFamily: "notice_not_displayed",
				Link: "/records/workspace/notices/proof?location_id=" + lc.LocationID, Source: "Display-notice proof", Note: c.Reason})
		}
	}
	return out
}

// noticeProofAnnexure adds the accepted display photographs of the
// bundle's locations to an inspection pack (annexure/display-proof/...).
func (s *Server) noticeProofAnnexure(b Bundle, add func(name string, data []byte) error) error {
	if b.Request.Inspection == "" {
		return nil
	}
	locs := map[string]bool{}
	for _, id := range bundleLocations(b) {
		locs[id] = true
	}
	proofs, err := s.repo.ListNoticeProofs(b.OrgID)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var idx bytes.Buffer
	idx.WriteString("Display-notice proof (accepted photographs, newest per notice)\n\n")
	for _, p := range proofs {
		k := p.LocationID + "|" + p.ItemID + "|" + p.Lang
		if p.Status != "accepted" || !locs[p.LocationID] || seen[k] {
			continue
		}
		seen[k] = true
		kind := noticeProofExt(p)
		data, err := s.noticeProofBytes(p)
		if err != nil {
			continue
		}
		name := "annexure/display-proof/" + sanitizeName(s.locationLabel(b.OrgID, p.LocationID)) + "/" + sanitizeName(p.ItemID+"_"+p.Lang+"_"+p.DisplayedOn) + "." + kind
		if err := add(name, data); err != nil {
			return err
		}
		fmt.Fprintf(&idx, "%s — %s (%s), displayed %s, accepted by %s; %s\n", s.locationLabel(b.OrgID, p.LocationID), p.Title, p.Lang, p.DisplayedOn, alertsOr(p.ReviewName, p.ReviewedBy), name)
	}
	if len(seen) == 0 {
		return nil
	}
	return add("annexure/display-proof/INDEX.txt", idx.Bytes())
}
