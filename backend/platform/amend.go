// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Corrections after a pack is locked as final (phase 2 O2; BRD R12, R15).
//
// A locked pack is immutable (workstream H, evidence.go). A correction —
// late data, arrears, a court or inspector direction — is made as an
// amended version: a new bundle generated from the changed source dataset
// with the original's selection, linked to the original by a PackAmendment.
// Every page footer of the amended registers prints "Amended version N of
// <original>, dated …, reason …" and the archive carries AMENDMENT.txt with
// the change summary (rows and fields changed). The original bundle, its
// ZIP and its lock are never touched and stay downloadable.
//
// An amended version is approved through workstream B's approvals
// (subject type pack_amendment, maker ≠ checker, exact-version hash) and
// is delivered through B's delivery links like any approved artefact. The
// chain view names the latest approved version as the delivery target and
// lists every version with its approval and delivery history. Returns
// already filed or acknowledged for the original's locations and periods
// are listed as "may need revision", each with a link to the return.
//
//   POST /packs/{id}/amend        create an amended version (pack.lock)
//   GET  /packs/{id}/amendments   the chain of an original pack
//   GET  /amendments/{id}         one amendment

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"

	"interim-registers/workforce"
)

// AmendRef travels on the amended bundle's origin so the renderer can print
// the amendment line on every page without a store lookup.
type AmendRef struct {
	ID         string `json:"id"`
	Number     int    `json:"number"`
	OriginalID string `json:"original_id"`
	Date       string `json:"date"` // YYYY-MM-DD
	Reason     string `json:"reason"`
	Reference  string `json:"reference"`
}

// amendReferenceKinds are the accepted grounds for an amendment.
var amendReferenceKinds = map[string]string{
	"late_data":           "Late data",
	"arrears":             "Arrears",
	"court_direction":     "Court direction",
	"inspector_direction": "Inspector direction",
	"authority_direction": "Other authority direction",
	"error_correction":    "Correction of an error",
}

const amendMaxExamples = 20

func init() {
	registerApprovalSubject("pack_amendment", (*Server).amendSubject)
}

func (s *Server) registerAmendRoutes() {
	rt := s.router
	rt.addCap("POST", "/packs/{id}/amend", "pack.lock", s.handleAmendPack)
	rt.addCap("GET", "/packs/{id}/amendments", "repository.read", s.handleAmendChain)
	rt.addCap("GET", "/amendments/{id}", "repository.read", s.handleGetAmendment)
}

// amendFooter is the line printed on every page of an amended register.
func amendFooter(r *AmendRef) string {
	reason := r.Reason
	if utf8.RuneCountInString(reason) > 60 {
		reason = string([]rune(reason)[:60]) + "…"
	}
	return fmt.Sprintf("Amended version %d of %s, dated %s, reason: %s", r.Number, r.OriginalID, r.Date, reason)
}

// amendStatusText is the renderer's footer status for a bundle.
func amendStatusText(b Bundle) string {
	if b.Origin == nil || b.Origin.Amends == nil {
		return bundleStatusText
	}
	return bundleStatusText + " · " + amendFooter(b.Origin.Amends)
}

// amendZipNote is AMENDMENT.txt of an amended bundle's archive.
func (s *Server) amendZipNote(b Bundle) ([]byte, bool) {
	if b.Origin == nil || b.Origin.Amends == nil {
		return nil, false
	}
	am, err := s.repo.PackAmendment(b.OrgID, b.Origin.Amends.ID)
	if err != nil {
		return nil, false
	}
	var sb strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&sb, f+"\n", a...) }
	p("%s", amendFooter(b.Origin.Amends))
	p("==================================================================")
	p("Original pack:      %s (locked; unchanged and still retrievable)", am.OriginalBundleID)
	p("Amended pack:       %s", b.ID)
	p("Reference:          %s — %s", amendReferenceKinds[am.ReferenceKind], am.Reference)
	p("Reason:             %s", am.Reason)
	p("Source data:        %s (original: %s)", am.DatasetID, am.OriginalDatasetID)
	p("Period:             %s to %s", am.PeriodFrom, am.PeriodTo)
	p("Raised by:          %s on %s", alertsOr(am.CreatedName, am.CreatedBy), am.CreatedAt.Format("2006-01-02 15:04 MST"))
	p("")
	p("Change summary")
	p("  Rows added:       %d", am.Changes.RowsAdded)
	p("  Rows removed:     %d", am.Changes.RowsRemoved)
	p("  Rows changed:     %d", am.Changes.RowsChanged)
	p("  Employees:        %d", am.Changes.Employees)
	p("  Fields changed (rows):")
	for _, k := range sortedKeys(am.Changes.Fields) {
		p("    %-28s %d", k, am.Changes.Fields[k])
	}
	if len(am.Changes.Examples) > 0 {
		p("  Examples:")
		for _, x := range am.Changes.Examples {
			p("    %s", x)
		}
	}
	p("")
	p("This amended version is valid for delivery only after it is approved (maker and checker differ).")
	return []byte(sb.String()), true
}

// ---------- change summary ----------

func amendRowFields(m workforce.MonthRecord) map[string]string {
	raw, _ := json.Marshal(m)
	var mm map[string]json.RawMessage
	_ = json.Unmarshal(raw, &mm)
	out := map[string]string{}
	for k, v := range mm {
		if k == "source" { // provenance of the row, not register content
			continue
		}
		out[k] = string(v)
	}
	return out
}

// amendDiff compares the month records of two datasets for the given
// locations and periods. Rows are keyed by employee, location and period.
func amendDiff(oldDS, newDS workforce.Dataset, locs map[string]bool, periods map[string]bool) AmendChangeSummary {
	key := func(m workforce.MonthRecord) string { return m.EmployeeCode + "|" + m.LocationID + "|" + m.Period }
	pick := func(ds workforce.Dataset) map[string]workforce.MonthRecord {
		out := map[string]workforce.MonthRecord{}
		for _, m := range ds.Months {
			if locs[m.LocationID] && periods[m.Period] {
				out[key(m)] = m
			}
		}
		return out
	}
	a, b := pick(oldDS), pick(newDS)
	sum := AmendChangeSummary{Fields: map[string]int{}}
	emps := map[string]bool{}
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	for _, k := range sortedKeys(keys) {
		om, inOld := a[k]
		nm, inNew := b[k]
		code := strings.SplitN(k, "|", 2)[0]
		switch {
		case !inOld:
			sum.RowsAdded++
			emps[code] = true
			if len(sum.Examples) < amendMaxExamples {
				sum.Examples = append(sum.Examples, fmt.Sprintf("%s %s: row added", code, nm.Period))
			}
		case !inNew:
			sum.RowsRemoved++
			emps[code] = true
			if len(sum.Examples) < amendMaxExamples {
				sum.Examples = append(sum.Examples, fmt.Sprintf("%s %s: row removed", code, om.Period))
			}
		default:
			of, nf := amendRowFields(om), amendRowFields(nm)
			var changed []string
			for f := range unionSet(of, nf) {
				if !reflect.DeepEqual(of[f], nf[f]) {
					changed = append(changed, f)
				}
			}
			if len(changed) == 0 {
				continue
			}
			sort.Strings(changed)
			sum.RowsChanged++
			emps[code] = true
			for _, f := range changed {
				sum.Fields[f]++
			}
			if len(sum.Examples) < amendMaxExamples {
				sum.Examples = append(sum.Examples, fmt.Sprintf("%s %s: %s", code, om.Period, strings.Join(changed, ", ")))
			}
		}
	}
	sum.Employees = len(emps)
	return sum
}

func unionSet(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// ---------- create ----------

func (s *Server) handleAmendPack(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Reason        string `json:"reason"`
		ReferenceKind string `json:"reference_kind"`
		Reference     string `json:"reference"`
		DatasetID     string `json:"dataset_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	fields := map[string]string{}
	reason, ok := cleanNote(in.Reason, 1000)
	if !ok || reason == "" {
		fields["reason"] = "State why the locked pack is being amended (at most 1000 characters)."
	}
	if amendReferenceKinds[in.ReferenceKind] == "" {
		fields["reference_kind"] = "Choose the ground: late data, arrears, a court, inspector or authority direction, or an error correction."
	}
	ref, ok := cleanText(in.Reference, 200)
	if !ok || ref == "" {
		fields["reference"] = "Give the reference (letter, order or ticket number, or a short description; at most 200 characters)."
	}
	if in.DatasetID == "" {
		fields["dataset_id"] = "Choose the changed source data version."
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": fields}}
	}
	orig, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil || !bundleInScope(a, orig) {
		return errNotFoundAPI
	}
	if orig.Origin != nil && orig.Origin.Amends != nil {
		return errf(http.StatusConflict, "amend_original", "amend the original pack %s; every amended version is linked to it", orig.Origin.Amends.OriginalID)
	}
	if _, err := s.repo.FinalPackLock(a.Org.ID, orig.ID); err != nil {
		return errf(http.StatusConflict, "not_locked", "only a pack locked as final is amended; an unlocked pack is simply regenerated")
	}
	if in.DatasetID == orig.Request.DatasetID {
		return errf(http.StatusUnprocessableEntity, "same_dataset", "the amendment needs the changed source data version, not the dataset the original was prepared from")
	}
	newDS, err := s.repo.Dataset(a.Org.ID, in.DatasetID)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "unknown_dataset", "the source data version was not found")
	}
	oldDS, _ := s.repo.Dataset(a.Org.ID, orig.Request.DatasetID)
	locs := map[string]bool{}
	for _, id := range bundleLocations(orig) {
		locs[id] = true
	}
	periods := map[string]bool{}
	held := false
	for _, per := range periodsBetween(orig.Request.PeriodFrom, orig.Request.PeriodTo) {
		periods[per] = true
		held = held || contains(newDS.Periods, per)
	}
	if !held {
		return errf(http.StatusUnprocessableEntity, "period_not_in_dataset", "the source data version holds none of the pack's periods (%s to %s)", orig.Request.PeriodFrom, orig.Request.PeriodTo)
	}
	changes := amendDiff(oldDS, newDS, locs, periods)
	if changes.RowsAdded+changes.RowsRemoved+changes.RowsChanged == 0 {
		return errf(http.StatusUnprocessableEntity, "no_changes", "the source data version has no changed rows for this pack's locations and periods")
	}
	prior, err := s.repo.ListPackAmendments(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	n := 1
	for _, x := range prior {
		if x.OriginalBundleID == orig.ID {
			n++
		}
	}
	now := s.now()
	am := PackAmendment{ID: newID("amd_"), OrgID: a.Org.ID, OriginalBundleID: orig.ID, Number: n, Reason: reason, ReferenceKind: in.ReferenceKind,
		Reference: ref, DatasetID: newDS.ID, OriginalDatasetID: orig.Request.DatasetID, Changes: changes, LocationIDs: bundleLocations(orig),
		PeriodFrom: orig.Request.PeriodFrom, PeriodTo: orig.Request.PeriodTo, CreatedBy: a.User.ID, CreatedName: a.User.Name, CreatedAt: now}
	origin := BundleOrigin{}
	if orig.Origin != nil { // keep a preset's selection (contractor, register kinds)
		origin = *orig.Origin
	}
	origin.Amends = &AmendRef{ID: am.ID, Number: n, OriginalID: orig.ID, Date: now.Format("2006-01-02"), Reason: reason, Reference: ref}
	// The record is stored before the bundle is queued: the archive step reads it.
	if err := s.repo.PutPackAmendment(am); err != nil {
		return repoErr(err)
	}
	req := orig.Request
	req.DatasetID = newDS.ID
	b, e := s.createBundle(w, a, req, &origin)
	if e != nil {
		return e // the unlinked record is harmless: the chain lists only amendments with a bundle
	}
	am.AmendedBundleID = b.ID
	if err := s.repo.PutPackAmendment(am); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "pack.amend", orig.ID, fmt.Sprintf("amended version %d (%s) from dataset %s: %s — %s", n, b.ID, newDS.ID, in.ReferenceKind, ref))
	writeJSON(w, http.StatusAccepted, s.amendView(a, am, nil))
	return nil
}

// ---------- approval subject ----------

func amendVersionHash(am PackAmendment, b Bundle) string {
	mh := bundleManifestHash(b)
	if mh == "" {
		return ""
	}
	return bHashParts("pack-amendment-v1", am.ID, am.OriginalBundleID, mh, am.Reason, am.ReferenceKind, am.Reference)
}

func (s *Server) amendSubject(a *authCtx, id string) (reviewSubject, *apiError) {
	am, err := s.repo.PackAmendment(a.Org.ID, id)
	if err != nil || am.AmendedBundleID == "" {
		return reviewSubject{}, errNotFoundAPI
	}
	sub, e := s.bundleSubject(a, am.AmendedBundleID)
	if e != nil {
		return reviewSubject{}, e
	}
	b, _ := s.repo.Bundle(a.Org.ID, am.AmendedBundleID)
	sub.Type, sub.ID = "pack_amendment", am.ID
	sub.Title = fmt.Sprintf("Amended version %d of %s · %s", am.Number, am.OriginalBundleID, am.Reason)
	sub.VersionHash = amendVersionHash(am, b)
	sub.Filename = "records-bundle-" + b.ID + "-amended-v" + itoa(am.Number) + ".zip"
	return sub, nil
}

// ---------- views ----------

// amendApproval is the newest approval of the amendment and whether it
// binds the current version.
func amendApproval(list []Approval, am PackAmendment, hash string) (*Approval, bool) {
	var best *Approval
	for i := range list {
		x := list[i]
		if x.SubjectType != "pack_amendment" || x.SubjectID != am.ID || x.Status == "withdrawn" {
			continue
		}
		if best == nil || x.RequestedAt.After(best.RequestedAt) {
			best = &x
		}
	}
	return best, best != nil && hash != "" && best.VersionHash == hash
}

func (s *Server) amendView(a *authCtx, am PackAmendment, apps []Approval) map[string]any {
	b, berr := s.repo.Bundle(a.Org.ID, am.AmendedBundleID)
	hash := ""
	bstatus := "missing"
	if berr == nil {
		hash, bstatus = amendVersionHash(am, b), b.Status
	}
	status := "generating"
	switch {
	case berr != nil:
		status = "failed"
	case bstatus == "failed" || bstatus == "cancelled":
		status = "failed"
	case hash != "":
		status = "ready_for_approval"
	}
	var apv any
	if ap, current := amendApproval(apps, am, hash); ap != nil {
		apv = map[string]any{"id": ap.ID, "status": ap.Status, "current": current, "decided_by": ap.DecidedBy, "decided_at": ap.DecidedAt}
		if current {
			switch ap.Status {
			case "pending":
				status = "pending_approval"
			case "approved":
				status = "approved"
			case "rejected", "changes_requested":
				status = ap.Status
			}
		}
	}
	return map[string]any{"id": am.ID, "number": am.Number, "original_bundle_id": am.OriginalBundleID, "amended_bundle_id": am.AmendedBundleID,
		"reason": am.Reason, "reference_kind": am.ReferenceKind, "reference_label": amendReferenceKinds[am.ReferenceKind], "reference": am.Reference,
		"dataset_id": am.DatasetID, "original_dataset_id": am.OriginalDatasetID, "changes": am.Changes, "period_from": am.PeriodFrom,
		"period_to": am.PeriodTo, "created_by": am.CreatedBy, "created_name": am.CreatedName, "created_at": am.CreatedAt,
		"bundle_status": bstatus, "version_hash": hash, "status": status, "approval": apv,
		"printed_as": amendFooter(&AmendRef{Number: am.Number, OriginalID: am.OriginalBundleID, Date: am.CreatedAt.Format("2006-01-02"), Reason: am.Reason})}
}

func (s *Server) handleGetAmendment(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	am, err := s.repo.PackAmendment(a.Org.ID, p["id"])
	if err != nil || am.AmendedBundleID == "" || !scopeCovers(a, am.LocationIDs) {
		return errNotFoundAPI
	}
	apps, _ := s.repo.ListApprovals(a.Org.ID)
	writeJSON(w, http.StatusOK, s.amendView(a, am, apps))
	return nil
}

// amendFlaggedReturns lists returns recorded as filed or acknowledged for
// the original pack's locations and periods.
func (s *Server) amendFlaggedReturns(a *authCtx, orig Bundle) []map[string]any {
	items, _, e := s.calendar(a.Org.ID, orig.Request.PeriodFrom, orig.Request.PeriodTo)
	if e != nil {
		return []map[string]any{}
	}
	return amendFlagReturns(items, bundleLocations(orig), orig.Request.PeriodFrom, orig.Request.PeriodTo, a.inScope)
}

func amendFlagReturns(items []workforce.ReturnDue, locIDs []string, from, to string, inScope func(string) bool) []map[string]any {
	out := []map[string]any{}
	locs := map[string]bool{}
	for _, id := range locIDs {
		locs[id] = true
	}
	for _, it := range items {
		if (it.Status != "filed" && it.Status != "acknowledged") || !locs[it.LocationID] || !inScope(it.LocationID) {
			continue
		}
		if it.Period < from || it.Period > to {
			continue
		}
		out = append(out, map[string]any{"return_id": it.ID, "obligation": it.Obligation, "location_id": it.LocationID, "location_name": it.LocationName,
			"period": it.Period, "status": it.Status, "reference": it.Reference, "flag": "may_need_revision",
			"message": "Filed from the original pack; the amended data may need a revised return.",
			"link":    "/records/workspace/returns/reminders?return=" + it.ID})
	}
	return out
}

func (s *Server) handleAmendChain(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	orig, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil || !bundleInScope(a, orig) {
		return errNotFoundAPI
	}
	if orig.Origin != nil && orig.Origin.Amends != nil { // asked from an amended version: show its chain
		if o, err := s.repo.Bundle(a.Org.ID, orig.Origin.Amends.OriginalID); err == nil {
			orig = o
		}
	}
	var lock any
	if l, err := s.repo.FinalPackLock(a.Org.ID, orig.ID); err == nil {
		lock = map[string]any{"locked_at": l.LockedAt, "locked_by": alertsOr(l.LockedName, l.LockedBy), "version": l.Version, "comment": l.Comment,
			"intact": s.hLockIntact(l) && orig.ZipSHA256 == l.ZipSHA256}
	}
	list, err := s.repo.ListPackAmendments(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	apps, _ := s.repo.ListApprovals(a.Org.ID)
	links, _ := s.repo.ListDeliveryLinks(a.Org.ID)
	linksFor := func(typ, id string) []map[string]any {
		out := []map[string]any{}
		for _, l := range links {
			if l.SubjectType == typ && l.SubjectID == id {
				out = append(out, map[string]any{"id": l.ID, "recipient": l.Recipient.Name, "created_at": l.CreatedAt, "expires_at": l.ExpiresAt,
					"status": linkStatus(l, s.now()), "downloads": l.Downloads})
			}
		}
		return out
	}
	origApproved := false
	if sub, e := s.bundleSubject(a, orig.ID); e == nil {
		_, origApproved = s.approvedApproval(a.Org.ID, sub)
	}
	versions := []map[string]any{{"kind": "original", "bundle_id": orig.ID, "status": map[bool]string{true: "locked", false: "not_locked"}[lock != nil],
		"approved": origApproved, "dataset_id": orig.Request.DatasetID, "created_at": orig.CreatedAt, "deliveries": linksFor("bundle", orig.ID)}}
	target := map[string]any{"subject_type": "bundle", "subject_id": orig.ID, "label": "Original", "approved": origApproved}
	for _, am := range list {
		if am.OriginalBundleID != orig.ID || am.AmendedBundleID == "" {
			continue
		}
		v := s.amendView(a, am, apps)
		v["kind"] = "amendment"
		v["deliveries"] = linksFor("pack_amendment", am.ID)
		versions = append(versions, v)
		if v["status"] == "approved" {
			target = map[string]any{"subject_type": "pack_amendment", "subject_id": am.ID, "label": fmt.Sprintf("Amended version %d", am.Number), "approved": true}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"original_bundle_id": orig.ID, "lock": lock, "versions": versions, "delivery_target": target,
		"flagged_returns": s.amendFlaggedReturns(a, orig), "reference_kinds": amendReferenceKinds, "can_amend": a.can("pack.lock") && lock != nil,
		"note": "The original locked pack is never changed. Deliver the latest approved version; earlier links keep pointing at the version they were made for."})
	return nil
}
