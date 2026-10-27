// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register output packs (owner requirements, phase 2 Q).
//
//  1. Shapes: a single register; Act-wise across locations; location-wise
//     across Acts; purpose packs (the quick presets: labour, factory, PF,
//     ESI, CLRA, BOCW, S&E, annual, audit).
//  2. A pack comes pre-ticked from applicability and the period; the person
//     may untick locations, months, registers or single items. index.csv and
//     README.txt record what was unticked and by whom.
//  3. Duration rule: a pack of up to SyncMaxMonths months and SyncMaxItems
//     registers is generated and downloaded in the portal. A longer or larger
//     pack runs as a background job; when it is ready it is listed under
//     Downloads, an in-app notification is sent, and an e-mail with an
//     expiring link is written to the reminders outbox (workstream N), which
//     sends nothing until a provider is configured.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

// ---------- settings ----------

// packSettings are the duration-rule thresholds. They are read here in one
// place so the settings registry (workstream K) can take them over: until
// it does, the defaults below apply, overridable per deployment by
// RECORDS_PACK_SYNC_MAX_MONTHS, RECORDS_PACK_SYNC_MAX_ITEMS and
// RECORDS_PACK_LINK_TTL_HOURS.
type packSettingsT struct {
	SyncMaxMonths int           `json:"sync_max_months"`
	SyncMaxItems  int           `json:"sync_max_items"`
	LinkTTL       time.Duration `json:"-"`
	LinkTTLHours  int           `json:"link_ttl_hours"`
	Source        string        `json:"source"`
}

const (
	packDefaultSyncMaxMonths = 3
	packDefaultSyncMaxItems  = 150
	packDefaultLinkTTLHours  = 7 * 24
)

func (s *Server) packSettings() packSettingsT {
	env := func(k string, def, lo, hi int) int {
		if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(k))); err == nil && v >= lo && v <= hi {
			return v
		}
		return def
	}
	set := packSettingsT{
		SyncMaxMonths: env("RECORDS_PACK_SYNC_MAX_MONTHS", packDefaultSyncMaxMonths, 1, 36),
		SyncMaxItems:  env("RECORDS_PACK_SYNC_MAX_ITEMS", packDefaultSyncMaxItems, 1, maxBundleItems),
		LinkTTLHours:  env("RECORDS_PACK_LINK_TTL_HOURS", packDefaultLinkTTLHours, 1, 90*24),
		Source:        "deployment defaults (moves to the settings registry, workstream K)",
	}
	m := s.settingIfSet("", "packs.sync_max_months", &set.SyncMaxMonths) // workstream K (settings.go)
	i := s.settingIfSet("", "packs.sync_max_items", &set.SyncMaxItems)
	if h := s.settingIfSet("", "packs.link_ttl_hours", &set.LinkTTLHours); m || i || h {
		set.Source = "settings registry (Settings and decisions)"
	}
	set.LinkTTL = time.Duration(set.LinkTTLHours) * time.Hour
	return set
}

// packBackground applies the duration rule.
func packBackground(set packSettingsT, req workforce.BundleRequest, items int) bool {
	return len(periodsBetween(req.PeriodFrom, req.PeriodTo)) > set.SyncMaxMonths || items > set.SyncMaxItems
}

func packDeliveryText(set packSettingsT, background bool) string {
	if background {
		return fmt.Sprintf("Longer than %d month(s) or more than %d registers: it runs in the background and appears in Downloads, with an in-app notification and an e-mail link (e-mail waits in the outbox until a provider is configured).", set.SyncMaxMonths, set.SyncMaxItems)
	}
	return "Generated here; download it from this page when it is ready."
}

func (s *Server) handlePackSettings(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	writeJSON(w, http.StatusOK, s.packSettings())
	return nil
}

// ---------- shapes ----------

// packShape maps a pack shape onto a preset selection. It returns the
// pack's title when the shape names one.
func packShape(sel *quickSelection) (string, *apiError) {
	switch sel.Shape {
	case "":
		return "", nil
	case "purpose":
		if p, ok := quickPresetByID(sel.Preset); !ok || p.Kind != "registers" || p.ID == "month_registers" {
			return "", errf(http.StatusUnprocessableEntity, "unknown_purpose", "purpose is one of labour, factory, pf, esi, clra, bocw, se, annual or audit")
		}
		return "", nil
	case "act":
		if len(sel.Acts) == 0 || len(sel.Acts) > 30 {
			return "", errf(http.StatusUnprocessableEntity, "acts_required", "choose the Act(s) for an Act-wise pack")
		}
		sel.Preset, sel.LocationID = "custom", ""
		up := make([]string, len(sel.Acts))
		for i, a := range sel.Acts {
			up[i] = strings.ToUpper(strings.TrimSpace(a))
		}
		return "Act-wise pack: " + strings.Join(up, ", "), nil
	case "location":
		if sel.LocationID == "" {
			return "", errf(http.StatusUnprocessableEntity, "location_required", "choose the location for a location-wise pack")
		}
		sel.Preset, sel.LocIDs, sel.Zones = "custom", []string{sel.LocationID}, nil
		return "Location-wise pack", nil
	case "single":
		if sel.LocationID == "" || sel.FormatID == "" {
			return "", errf(http.StatusUnprocessableEntity, "register_required", "choose the location and the register")
		}
		sel.Preset, sel.LocIDs, sel.Zones, sel.Acts, sel.Inspection = "custom", []string{sel.LocationID}, nil, nil, ""
		return "Single register", nil
	}
	return "", errf(http.StatusBadRequest, "unknown_shape", "shape is single, act, location or purpose")
}

// ---------- unticking ----------

// packExclude is what the person unticked: whole locations, months or
// registers (format ids), or single items ("format|location|period").
type packExclude struct {
	Locations []string `json:"location_ids,omitempty"`
	Periods   []string `json:"periods,omitempty"`
	Formats   []string `json:"format_ids,omitempty"`
	Items     []string `json:"items,omitempty"`
}

// PackUntick is one register left out of a pack, and why.
type PackUntick struct {
	FormatID   string `json:"format_id"`
	LocationID string `json:"location_id"`
	Period     string `json:"period"`
	Contractor string `json:"contractor,omitempty"`
	What       string `json:"what"` // location | month | register | item
}

func (x packExclude) empty() bool {
	return len(x.Locations)+len(x.Periods)+len(x.Formats)+len(x.Items) == 0
}

func (x packExclude) normalised() packExclude {
	clean := func(v []string) []string {
		out := []string{}
		for _, s := range v {
			if s = strings.TrimSpace(s); s != "" && len(s) <= 300 && !contains(out, s) && len(out) < maxBundleItems {
				out = append(out, s)
			}
		}
		sort.Strings(out)
		return out
	}
	return packExclude{clean(x.Locations), clean(x.Periods), clean(x.Formats), clean(x.Items)}
}

func (x packExclude) key() string {
	h := sha256.Sum256([]byte(strings.Join([]string{strings.Join(x.Locations, ","), strings.Join(x.Periods, ","), strings.Join(x.Formats, ","), strings.Join(x.Items, ",")}, "|")))
	return hex.EncodeToString(h[:8])
}

func (x *packExclude) match(ap workforce.Applicability) string {
	switch {
	case x == nil:
		return ""
	case contains(x.Locations, ap.LocationID):
		return "location"
	case contains(x.Periods, ap.Period):
		return "month"
	case contains(x.Formats, ap.FormatID):
		return "register"
	case contains(x.Items, ap.FormatID+"|"+ap.LocationID+"|"+ap.Period):
		return "item"
	}
	return ""
}

// quickIndexUnticked adds the unticked registers to index.csv (same columns
// as bundles.go: status "unticked", the reason column names the person).
func quickIndexUnticked(cw *csv.Writer, b Bundle, label func(orgID, id string) string) {
	if b.Origin == nil {
		return
	}
	for _, u := range b.Origin.Unticked {
		row := []string{"", "unticked", label(b.OrgID, u.LocationID), "", u.Period, "", "", "", u.FormatID, "", "", "", "", "", "",
			"unticked " + u.What + " by " + b.Origin.UntickedBy}
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		_ = cw.Write(row)
	}
}

// ---------- background delivery ----------

// PackLink is an expiring download link for one background pack, bound to
// the person who asked for it. Only the token's hash is stored.
type PackLink struct {
	Hash      string    `json:"hash"`
	OrgID     string    `json:"org_id"`
	UserID    string    `json:"user_id"`
	BundleID  string    `json:"bundle_id"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

func packTokenHash(tok string) string {
	h := sha256.Sum256([]byte("records-pack-link:" + tok))
	return hex.EncodeToString(h[:])
}

// packDelivered runs once when a background pack finishes: link, in-app
// notification to the requester, and the e-mail written to the outbox.
func (s *Server) packDelivered(b Bundle) {
	if b.Origin.RequestedBy == "" || (b.Status != "done" && b.Status != "partial") {
		if b.Origin.RequestedBy != "" {
			s.alertsNotify(b.OrgID, "Background pack failed: nothing to download", fmt.Sprintf("%s · %s", b.Origin.PresetTitle, rangeWords(b.Request)), "/records/workspace/runs/"+b.ID+"/preview", b.Origin.RequestedBy)
		}
		return
	}
	u, err := s.repo.UserByID(b.Origin.RequestedBy)
	if err != nil {
		return
	}
	set := s.packSettings()
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return
	}
	tok := hex.EncodeToString(raw)
	now := s.now()
	link := PackLink{Hash: packTokenHash(tok), OrgID: b.OrgID, UserID: u.ID, BundleID: b.ID, ExpiresAt: now.Add(set.LinkTTL), CreatedAt: now}
	if err := s.repo.PutPackLink(link); err != nil {
		return
	}
	exp := link.ExpiresAt
	title := b.Origin.PresetTitle
	if b.Origin.SavedName != "" {
		title = b.Origin.SavedName
	}
	what := fmt.Sprintf("%s · %s · %d of %d registers", title, rangeWords(b.Request), b.Done, b.Total)
	s.alertsNotify(b.OrgID, "Your pack is ready in Downloads", what, "/records/workspace?downloads=1", u.ID)
	url := s.publicBaseURL() + apiPrefix + "/pack-links/" + tok + "/download.zip"
	first := strings.Fields(u.Name)
	name := "there"
	if len(first) > 0 {
		name = first[0]
	}
	body := fmt.Sprintf("Hello %s,\n\nYour register pack is ready: %s.\n\nDownload it (sign in as yourself; the link expires on %s):\n%s\n\nIt is also listed under Downloads in Records.\nPrepared from your data; not legally certified.\n",
		name, what, exp.Format("2 Jan 2006 15:04 MST"), url)
	m := OutboxMessage{ID: newID("obx_"), OrgID: b.OrgID, Channel: "email", MessageType: "pack_ready", Template: "email_pack_ready_v1", Language: "en",
		ToUserID: u.ID, ToName: u.Name, ToMasked: alertsMaskEmail(u.Email), Subject: truncate("Records: your pack is ready — "+title, 180), Body: body,
		Meta: map[string]string{"bundle_id": b.ID, "expires_at": exp.Format(time.RFC3339)}, Status: outboxNotSent, StatusLabel: outboxNotSentLabel,
		ItemID: b.ID, Stage: "ready", CreatedAt: now}
	if st, err := s.alertsStore(); err == nil {
		if err := st.mutate(func(x *alertsState) error { x.Outbox[m.ID] = m; return nil }); err == nil {
			s.alertsDispatch(b.OrgID, []OutboxMessage{m}, s.alertsMembers(b.OrgID))
		}
	}
	// Last step: the pack is listed as ready in Downloads (link expiry set)
	// only after the notification and the outbox e-mail exist.
	_, _ = s.jobs.update(b.OrgID, b.ID, func(x *Bundle) {
		if x.Origin != nil {
			o := *x.Origin // copy on write: readers may be encoding the previous Origin
			o.LinkExpires = &exp
			x.Origin = &o
		}
	})
}

func rangeWords(r workforce.BundleRequest) string {
	if r.PeriodFrom == r.PeriodTo {
		return periodWords(r.PeriodFrom)
	}
	return periodWords(r.PeriodFrom) + " to " + periodWords(r.PeriodTo)
}

// GET /packs/downloads: the caller's background packs, newest first.
func (s *Server) handlePackDownloads(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	bs, err := s.repo.ListBundles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	sort.Slice(bs, func(i, j int) bool { return bs[i].CreatedAt.After(bs[j].CreatedAt) })
	out := []map[string]any{}
	for _, b := range bs {
		if b.Origin == nil || !b.Origin.Background || b.Origin.RequestedBy != a.User.ID || !bundleInScope(a, b) {
			continue
		}
		title := b.Origin.PresetTitle
		if b.Origin.SavedName != "" {
			title = b.Origin.SavedName
		}
		if title == "" {
			title = "Register pack"
		}
		v := map[string]any{"id": b.ID, "title": title, "status": b.Status, "done": b.Done, "failed": b.Failed, "total": b.Total,
			"period_from": b.Request.PeriodFrom, "period_to": b.Request.PeriodTo, "created_at": b.CreatedAt, "finished_at": b.FinishedAt,
			"link_expires_at": b.Origin.LinkExpires, "unticked": len(b.Origin.Unticked)}
		if b.ZipSHA256 != "" && (b.Status == "done" || b.Status == "partial") {
			v["download_path"] = "/bundles/" + b.ID + "/download.zip"
		}
		v["signed_pack"], _ = s.bundleSignatures(b) // the in-app download is then the unsigned working copy
		out = append(out, v)
		if len(out) == 50 {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"downloads": out, "settings": s.packSettings()})
	return nil
}

// GET /pack-links/{token}/download.zip: the e-mailed link. It works only for
// the person it was sent to, signed in, before it expires; the download
// itself is the bundle ZIP with its usual approval and charging rules.
func (s *Server) handlePackLink(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	tok := p["token"]
	if len(tok) != 48 {
		return errNotFoundAPI
	}
	l, err := s.repo.PackLink(packTokenHash(tok))
	if err != nil || l.OrgID != a.Org.ID || l.UserID != a.User.ID {
		return errNotFoundAPI
	}
	if !s.now().Before(l.ExpiresAt) {
		return errf(http.StatusGone, "link_expired", "this download link has expired; the pack is still listed under Downloads")
	}
	// D-025: once any register is signed, the link delivers the signed pack (delivery_signed.go)
	if b, err := s.repo.Bundle(a.Org.ID, l.BundleID); err == nil && bundleInScope(a, b) && b.ZipSHA256 != "" {
		if signed, at := s.bundleSignatures(b); signed {
			return s.servePackLinkSigned(w, r, a, b, at)
		}
	}
	return s.handleDownloadBundle(w, r, params{"id": l.BundleID}, a)
}
