// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Returns form editor: an organisation finishes a return's form without a
// code change — its fields, tables and columns (with bindings to dataset
// fields and safe calculations from the register builder's grammar), the
// printed layout, the filing guide, the due-date formula, the filing
// authority and a "verified against the notified form" status with its
// source. Every save is a version; a version reaches the returns desk only
// after an independent reviewer approves that exact version through the
// approvals API (maker and checker differ) and the maker applies it.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
)

type RFField struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Section  string `json:"section,omitempty"`
	Kind     string `json:"kind"` // text | number | money | date
	Required bool   `json:"required"`
	Hint     string `json:"hint,omitempty"`
	Binding  string `json:"binding,omitempty"` // dataset field (library binding grammar)
	Calc     string `json:"calc,omitempty"`    // op.sum|diff|product|count:… (library.ParseOp)
}

type RFColumn struct {
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
	Binding  string `json:"binding,omitempty"`
	Calc     string `json:"calc,omitempty"`
}

type RFTable struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Section  string     `json:"section,omitempty"`
	Capacity int        `json:"capacity"`
	Columns  []RFColumn `json:"columns"`
}

type RFLayout struct {
	Orientation string   `json:"orientation"` // portrait | landscape
	Title       string   `json:"title,omitempty"`
	HeaderLines []string `json:"header_lines"`
	FooterLines []string `json:"footer_lines"`
	FontPt      int      `json:"font_pt"`
}

// RFSpec is the editable definition of one return.
type RFSpec struct {
	Name           string    `json:"name"`
	Form           string    `json:"form"`
	Authority      string    `json:"authority"`
	Mode           string    `json:"mode"`
	Portal         *RDPortal `json:"portal,omitempty"`
	Steps          []string  `json:"steps"`
	Documents      []string  `json:"documents"`
	Copies         string    `json:"copies"`
	Signatures     string    `json:"signatures"`
	Due            string    `json:"due"`
	DueFormula     string    `json:"due_formula"`
	Fields         []RFField `json:"fields"`
	Tables         []RFTable `json:"tables"`
	Layout         RFLayout  `json:"layout"`
	Verified       bool      `json:"verified"`
	VerifiedSource string    `json:"verified_source,omitempty"` // citation of the notified form
	VerifiedURL    string    `json:"verified_url,omitempty"`
	VerifiedOn     string    `json:"verified_on,omitempty"`
}

type ReturnFormVersion struct {
	N         int       `json:"n"`
	Spec      RFSpec    `json:"spec"`
	Hash      string    `json:"hash"`
	SavedBy   string    `json:"saved_by"`
	SavedName string    `json:"saved_name"`
	SavedAt   time.Time `json:"saved_at"`
	Note      string    `json:"note,omitempty"`
}

// ReturnFormEdit holds an org's versions of one return's form; Applied is
// the version in use (0: the built-in definition).
type ReturnFormEdit struct {
	ID        string              `json:"id"`
	OrgID     string              `json:"org_id"`
	ReturnID  string              `json:"return_id"`
	Versions  []ReturnFormVersion `json:"versions"`
	Applied   int                 `json:"applied"`
	AppliedBy string              `json:"applied_by,omitempty"`
	AppliedAt *time.Time          `json:"applied_at,omitempty"`
	CreatedBy string              `json:"created_by"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

const rfSubject = "return_form"

func init() { registerApprovalSubject(rfSubject, (*Server).rfSubject) }

var (
	rfIDRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)
	rfKinds   = []string{"text", "number", "money", "date"}
	rfModes   = []string{"online", "offline", "hybrid"}
	rfMaxText = 300
)

func rfHash(sp RFSpec) string {
	b, _ := json.Marshal(sp)
	h := sha256.Sum256(append([]byte("return-form-v1\x00"), b...))
	return hex.EncodeToString(h[:])
}

// rfSpecOf is the editable view of a universe return.
func rfSpecOf(r RDReturn) RFSpec {
	sp := RFSpec{Name: r.Name, Form: r.Form, Authority: r.Authority, Mode: r.Mode, Portal: r.Portal, Steps: append([]string{}, r.Steps...),
		Documents: append([]string{}, r.Documents...), Copies: r.Copies, Signatures: r.Signatures, Due: r.Due, DueFormula: r.DueFormula,
		Fields: []RFField{}, Tables: []RFTable{}, Layout: RFLayout{Orientation: "portrait", HeaderLines: []string{}, FooterLines: []string{}, FontPt: 9},
		Verified: r.Verified, VerifiedSource: r.VerifiedSource}
	if r.Layout != nil {
		sp.Layout = *r.Layout
	}
	for _, f := range r.Fields {
		sp.Fields = append(sp.Fields, RFField{ID: f.ID, Label: f.Label, Section: f.Section, Kind: rfKindOf(f.Kind), Required: f.Required, Hint: f.Hint,
			Binding: r.Bindings[f.ID], Calc: r.Calcs[f.ID]})
	}
	for _, t := range r.Tables {
		rt := RFTable{ID: t.ID, Title: t.Title, Section: t.Section, Capacity: max(t.Capacity, 1), Columns: []RFColumn{}}
		for _, c := range t.Columns {
			k := t.ID + "." + c.Letter
			rt.Columns = append(rt.Columns, RFColumn{Label: c.Label, Kind: rfKindOf(c.Kind), Required: c.Required, Binding: r.Bindings[k], Calc: r.Calcs[k]})
		}
		sp.Tables = append(sp.Tables, rt)
	}
	return sp
}

func rfKindOf(k string) string {
	if contains(rfKinds, k) {
		return k
	}
	if k == "integer" || k == "decimal" {
		return "number"
	}
	return "text"
}

// rfColLetter names column i (0-based) as the workbench does.
func rfColLetter(i int) string {
	s := ""
	for n := i + 1; n > 0; n = (n - 1) / 26 {
		s = string(rune('A'+(n-1)%26)) + s
	}
	return s
}

// rfApply lays a reviewed spec over a universe return.
func rfApply(r RDReturn, sp RFSpec, version int) RDReturn {
	r.Name, r.Form, r.Authority, r.Mode, r.Portal = sp.Name, sp.Form, sp.Authority, sp.Mode, sp.Portal
	r.Steps, r.Documents, r.Copies, r.Signatures, r.Due, r.DueFormula = sp.Steps, sp.Documents, sp.Copies, sp.Signatures, sp.Due, sp.DueFormula
	r.Bindings, r.Calcs = map[string]string{}, map[string]string{}
	base := map[string]wbField{}
	for _, f := range r.Fields {
		base[f.ID] = f
	}
	r.Fields = nil
	for _, f := range sp.Fields {
		x := base[f.ID]
		if x.ID == "" {
			x = wbField{ID: f.ID, Cell: f.ID}
		}
		x.Label, x.Line, x.Section, x.Kind, x.Required, x.Hint = f.Label, f.Label, f.Section, f.Kind, f.Required, f.Hint
		r.Fields = append(r.Fields, x)
		rfBind(r.Bindings, r.Calcs, f.ID, f.Binding, f.Calc)
	}
	r.Tables = nil
	for _, t := range sp.Tables {
		wt := wbTable{ID: t.ID, Title: t.Title, Section: t.Section, Capacity: t.Capacity}
		for i, c := range t.Columns {
			wt.Columns = append(wt.Columns, wbColumn{Col: i + 1, Letter: rfColLetter(i), Label: c.Label, Kind: c.Kind, Required: c.Required})
			rfBind(r.Bindings, r.Calcs, t.ID+"."+rfColLetter(i), c.Binding, c.Calc)
		}
		r.Tables = append(r.Tables, wt)
	}
	if len(r.Bindings)+len(r.Calcs) > 0 && !contains(r.Paths, "derived") {
		r.Paths = append([]string{"derived"}, r.Paths...)
	}
	l := sp.Layout
	r.Layout = &l
	r.Verified, r.VerifiedSource, r.FormVersion = sp.Verified, sp.VerifiedSource, version
	if sp.Verified {
		r.GenericForm = false
		r.Provenance = "verified against the notified form: " + sp.VerifiedSource
	}
	return r
}

func rfBind(b, c map[string]string, key, binding, calc string) {
	if binding != "" {
		b[key] = binding
	}
	if calc != "" {
		c[key] = calc
	}
}

// ---------- validation ----------

type rfErrs map[string]string

func (e rfErrs) add(k, msg string) {
	if _, ok := e[k]; !ok {
		e[k] = msg
	}
}

func rfText(e rfErrs, k, v string, min, max int) {
	if n := len([]rune(strings.TrimSpace(v))); n < min || n > max || strings.ContainsAny(v, "\x00\r") {
		e.add(k, fmt.Sprintf("Enter %d to %d characters of plain text.", min, max))
	}
}

func rfLines(e rfErrs, k string, v []string, maxN, maxLen int) {
	if len(v) > maxN {
		e.add(k, fmt.Sprintf("At most %d lines.", maxN))
	}
	for i, x := range v {
		rfText(e, fmt.Sprintf("%s.%d", k, i), x, 1, maxLen)
	}
}

func rfHTTPS(e rfErrs, k, v string) {
	if v == "" {
		return
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(v) > 300 {
		e.add(k, "Enter an https:// address.")
	}
}

func rfBindingCheck(e rfErrs, k, binding, calc string) {
	if binding != "" && calc != "" {
		e.add(k, "Use a dataset field or a calculation, not both.")
	}
	if binding != "" && (strings.HasPrefix(binding, "op.") || !library.ValidBinding(binding)) {
		e.add(k+".binding", "Choose a dataset field from the list.")
	}
	if calc != "" {
		if _, _, ok := library.ParseOp(calc); !ok {
			e.add(k+".calc", "Calculations are op.sum, op.diff or op.product of numeric fields, or op.count:att=<code>.")
		}
	}
}

func rfValidateFields(e rfErrs, sp RFSpec) {
	if len(sp.Fields)+len(sp.Tables) == 0 || len(sp.Fields) > 300 {
		e.add("fields", "Give the form 1 to 300 fields, or at least one table.")
	}
	seen := map[string]bool{}
	for i, f := range sp.Fields {
		k := fmt.Sprintf("fields.%d", i)
		if !rfIDRe.MatchString(f.ID) || seen[f.ID] {
			e.add(k+".id", "Field ids are unique: a letter, then letters, digits or _ (at most 32).")
		}
		seen[f.ID] = true
		rfText(e, k+".label", f.Label, 1, rfMaxText)
		rfText(e, k+".section", f.Section, 0, 120)
		rfText(e, k+".hint", f.Hint, 0, rfMaxText)
		if !contains(rfKinds, f.Kind) {
			e.add(k+".kind", "Kind is text, number, money or date.")
		}
		rfBindingCheck(e, k, f.Binding, f.Calc)
	}
	if len(sp.Tables) > 20 {
		e.add("tables", "At most 20 tables.")
	}
	for i, t := range sp.Tables {
		k := fmt.Sprintf("tables.%d", i)
		if !rfIDRe.MatchString(t.ID) || seen[t.ID] {
			e.add(k+".id", "Table ids are unique and follow the field id rule.")
		}
		seen[t.ID] = true
		rfText(e, k+".title", t.Title, 1, 200)
		if t.Capacity < 1 || t.Capacity > 1000 {
			e.add(k+".capacity", "Capacity is 1 to 1000 rows.")
		}
		if len(t.Columns) == 0 || len(t.Columns) > 30 {
			e.add(k+".columns", "Give the table 1 to 30 columns.")
		}
		for j, c := range t.Columns {
			ck := fmt.Sprintf("%s.columns.%d", k, j)
			rfText(e, ck+".label", c.Label, 1, 200)
			if !contains(rfKinds, c.Kind) {
				e.add(ck+".kind", "Kind is text, number, money or date.")
			}
			rfBindingCheck(e, ck, c.Binding, c.Calc)
		}
	}
}

// rfValidateTemplateShape keeps an owner template's cells: its fields and
// tables can be relabelled and bound but not added or removed.
func rfValidateTemplateShape(e rfErrs, sp RFSpec, base RDReturn) {
	if base.Template == "" {
		return
	}
	want := map[string]bool{}
	for _, f := range base.Fields {
		want[f.ID] = true
	}
	got := map[string]bool{}
	for _, f := range sp.Fields {
		got[f.ID] = true
	}
	if len(want) != len(got) || !rfSameKeys(want, got) {
		e.add("fields", "This return fills the owner's template: fields can be edited but not added or removed.")
	}
	cols := map[string]int{}
	for _, t := range base.Tables {
		cols[t.ID] = len(t.Columns)
	}
	if len(cols) != len(sp.Tables) {
		e.add("tables", "This return fills the owner's template: tables can be edited but not added or removed.")
	}
	for _, t := range sp.Tables {
		if n, ok := cols[t.ID]; !ok || n != len(t.Columns) {
			e.add("tables", "This return fills the owner's template: keep each table's columns.")
		}
	}
}

func rfSameKeys(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func rfValidate(sp RFSpec, base RDReturn) rfErrs {
	e := rfErrs{}
	rfText(e, "name", sp.Name, 1, 200)
	rfText(e, "form", sp.Form, 0, 120)
	rfText(e, "authority", sp.Authority, 0, rfMaxText)
	if !contains(rfModes, sp.Mode) {
		e.add("mode", "Filing mode is online, offline or hybrid.")
	}
	if sp.Portal != nil {
		rfText(e, "portal.name", sp.Portal.Name, 1, 120)
		rfHTTPS(e, "portal.url", sp.Portal.URL)
	}
	if sp.Mode == "online" && (sp.Portal == nil || sp.Portal.URL == "") {
		e.add("portal.url", "An online return needs the portal address.")
	}
	rfLines(e, "steps", sp.Steps, 30, 500)
	rfLines(e, "documents", sp.Documents, 30, rfMaxText)
	rfText(e, "copies", sp.Copies, 0, rfMaxText)
	rfText(e, "signatures", sp.Signatures, 0, rfMaxText)
	rfText(e, "due", sp.Due, 0, rfMaxText)
	if sp.DueFormula != "" {
		if _, err := compliance.ParseDueFormula(sp.DueFormula); err != nil {
			e.add("due_formula", "Not a due-date formula: "+err.Error())
		}
	}
	rfValidateFields(e, sp)
	rfValidateTemplateShape(e, sp, base)
	l := sp.Layout
	if l.Orientation != "portrait" && l.Orientation != "landscape" {
		e.add("layout.orientation", "Orientation is portrait or landscape.")
	}
	if l.FontPt < 7 || l.FontPt > 14 {
		e.add("layout.font_pt", "Font size is 7 to 14 pt.")
	}
	rfText(e, "layout.title", l.Title, 0, 200)
	rfLines(e, "layout.header_lines", l.HeaderLines, 10, rfMaxText)
	rfLines(e, "layout.footer_lines", l.FooterLines, 10, rfMaxText)
	if sp.Verified {
		rfText(e, "verified_source", sp.VerifiedSource, 5, rfMaxText)
		rfHTTPS(e, "verified_url", sp.VerifiedURL)
		if !validDate(sp.VerifiedOn) {
			e.add("verified_on", "Give the date the form was checked (YYYY-MM-DD).")
		}
	}
	return e
}

// rfNormalise trims text so the same content always hashes the same.
func rfNormalise(sp *RFSpec) {
	t := strings.TrimSpace
	sp.Name, sp.Form, sp.Authority, sp.Copies, sp.Signatures, sp.Due, sp.DueFormula = t(sp.Name), t(sp.Form), t(sp.Authority), t(sp.Copies), t(sp.Signatures), t(sp.Due), t(sp.DueFormula)
	sp.VerifiedSource, sp.VerifiedURL, sp.VerifiedOn = t(sp.VerifiedSource), t(sp.VerifiedURL), t(sp.VerifiedOn)
	if !sp.Verified {
		sp.VerifiedSource, sp.VerifiedURL, sp.VerifiedOn = "", "", ""
	}
	for _, l := range []*[]string{&sp.Steps, &sp.Documents, &sp.Layout.HeaderLines, &sp.Layout.FooterLines} {
		out := []string{}
		for _, x := range *l {
			if x = t(x); x != "" {
				out = append(out, x)
			}
		}
		*l = out
	}
	if sp.Portal != nil && t(sp.Portal.Name) == "" && t(sp.Portal.URL) == "" {
		sp.Portal = nil
	}
	if sp.Fields == nil {
		sp.Fields = []RFField{}
	}
	if sp.Tables == nil {
		sp.Tables = []RFTable{}
	}
}

// ---------- state ----------

func rfKey(orgID, retID string) string { return orgID + "|" + retID }

// rfApplied returns the org's applied specs by return id (one read).
func (s *Server) rfApplied(orgID string) map[string]ReturnFormVersion {
	out := map[string]ReturnFormVersion{}
	s.repo.ServiceRead(func(st *serviceState) {
		for _, x := range st.FormEdits {
			if x.OrgID == orgID && x.Applied > 0 && x.Applied <= len(x.Versions) {
				out[x.ReturnID] = x.Versions[x.Applied-1]
			}
		}
	})
	return out
}

func (s *Server) rfEdit(orgID, retID string) (ReturnFormEdit, bool) {
	var x ReturnFormEdit
	var ok bool
	s.repo.ServiceRead(func(st *serviceState) { x, ok = st.FormEdits[rfKey(orgID, retID)] })
	return x, ok
}

func (s *Server) rfEditByID(orgID, id string) (ReturnFormEdit, bool) {
	var x ReturnFormEdit
	var ok bool
	s.repo.ServiceRead(func(st *serviceState) {
		for _, e := range st.FormEdits {
			if e.ID == id && e.OrgID == orgID {
				x, ok = e, true
			}
		}
	})
	return x, ok
}

// rfSubject is the approvable version of an edit: its latest saved version.
func (s *Server) rfSubject(a *authCtx, id string) (reviewSubject, *apiError) {
	x, ok := s.rfEditByID(a.Org.ID, id)
	if !ok {
		return reviewSubject{}, errNotFoundAPI
	}
	sub := reviewSubject{Type: rfSubject, ID: x.ID, CreatedBy: x.CreatedBy}
	if n := len(x.Versions); n > 0 {
		v := x.Versions[n-1]
		sub.Title = fmt.Sprintf("Return form %s · version %d", v.Spec.Name, v.N)
		sub.VersionHash = bHashParts(rfSubject, x.ID, fmt.Sprint(v.N), v.Hash)
	}
	return sub, nil
}

// ---------- handlers ----------

func (s *Server) rfBase(a *authCtx, retID string) (RDReturn, *apiError) {
	_, by := s.rdUniverseFor(a.Org.ID)
	r, ok := by[retID]
	if !ok {
		return RDReturn{}, errNotFoundAPI
	}
	return r, nil
}

func (s *Server) rfView(a *authCtx, r RDReturn, x ReturnFormEdit, has bool) map[string]any {
	view := map[string]any{"return_id": r.ID, "current": rfSpecOf(r), "applied_version": 0, "versions": []map[string]any{}, "review": nil,
		"template_locked": r.Template != "", "generic_form": r.GenericForm,
		"options": map[string]any{"fields": library.Fields(), "operations": library.Operations, "attendance_codes": library.AttendanceCodes, "kinds": rfKinds, "modes": rfModes}}
	if !has {
		return view
	}
	vs := []map[string]any{}
	for _, v := range x.Versions {
		vs = append(vs, map[string]any{"n": v.N, "saved_at": v.SavedAt, "saved_name": v.SavedName, "note": v.Note, "hash": v.Hash, "verified": v.Spec.Verified})
	}
	view["id"], view["versions"], view["applied_version"] = x.ID, vs, x.Applied
	if n := len(x.Versions); n > 0 {
		view["latest"] = x.Versions[n-1].Spec
		view["latest_version"] = x.Versions[n-1].N
		if sub, e := s.rfSubject(a, x.ID); e == nil {
			view["review"] = s.reviewState(a, sub)
			_, approved := s.approvedApproval(a.Org.ID, sub)
			view["approved"] = approved
		}
	}
	return view
}

// GET /returns/forms/{rid}
func (s *Server) handleRFGet(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	base, e := s.rfBase(a, p["rid"])
	if e != nil {
		return e
	}
	x, has := s.rfEdit(a.Org.ID, base.ID)
	writeJSON(w, http.StatusOK, s.rfView(a, base, x, has))
	return nil
}

// PUT /returns/forms/{rid} {spec, base_version, note}: a new version.
func (s *Server) handleRFSave(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		Spec        RFSpec `json:"spec"`
		BaseVersion int    `json:"base_version"`
		Note        string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	base, e := s.rfBase(a, p["rid"])
	if e != nil {
		return e
	}
	rfNormalise(&in.Spec)
	note, ok := cleanNote(in.Note, 500)
	if !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "the note is at most 500 characters of plain text")
	}
	if errs := rfValidate(in.Spec, base); len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted entries", Extra: map[string]any{"fields": map[string]string(errs)}}
	}
	hash := rfHash(in.Spec)
	var out ReturnFormEdit
	var conflict, unchanged bool
	err := s.repo.ServiceMutate(func(st *serviceState) error {
		k := rfKey(a.Org.ID, base.ID)
		x, ok := st.FormEdits[k]
		if !ok {
			x = ReturnFormEdit{ID: newID("rfe_"), OrgID: a.Org.ID, ReturnID: base.ID, Versions: []ReturnFormVersion{}, CreatedBy: a.User.ID, CreatedAt: s.now()}
		}
		if in.BaseVersion != len(x.Versions) {
			conflict = true
			return errNoChange
		}
		if n := len(x.Versions); n > 0 && x.Versions[n-1].Hash == hash {
			unchanged, out = true, x
			return errNoChange
		}
		x.Versions = append(x.Versions, ReturnFormVersion{N: len(x.Versions) + 1, Spec: in.Spec, Hash: hash, SavedBy: a.User.ID, SavedName: svcDisplayName(a.User), SavedAt: s.now(), Note: note})
		x.UpdatedAt = s.now()
		st.FormEdits[k] = x
		out = x
		return nil
	})
	if conflict {
		return errf(http.StatusConflict, "stale_version", "someone saved a newer version; reload the form")
	}
	if err != nil && err != errNoChange {
		return repoErr(fmt.Errorf("save return form %s: %w", base.ID, err))
	}
	view := s.rfView(a, base, out, true)
	view["unchanged"] = unchanged
	writeJSON(w, http.StatusOK, view)
	return nil
}

// POST /returns/forms/{rid}/submit {reviewer_id, note}: requests review of
// the latest version through the approvals API.
func (s *Server) handleRFSubmit(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var in struct {
		ReviewerID string `json:"reviewer_id"`
		Note       string `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	base, e := s.rfBase(a, p["rid"])
	if e != nil {
		return e
	}
	x, has := s.rfEdit(a.Org.ID, base.ID)
	if !has || len(x.Versions) == 0 {
		return errf(http.StatusConflict, "not_ready", "save a version of the form before asking for review")
	}
	if x.Applied == len(x.Versions) {
		return errf(http.StatusConflict, "already_applied", "this version is already in use")
	}
	ap, e := s.requestApproval(a, approvalReq{SubjectType: rfSubject, SubjectID: x.ID, ReviewerID: in.ReviewerID, Note: in.Note})
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusCreated, map[string]any{"approval_id": ap.ID, "status": ap.Status, "version": len(x.Versions)})
	return nil
}

// POST /returns/forms/{rid}/apply: puts the latest version in use once an
// independent reviewer has approved exactly that version.
func (s *Server) handleRFApply(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	base, e := s.rfBase(a, p["rid"])
	if e != nil {
		return e
	}
	x, has := s.rfEdit(a.Org.ID, base.ID)
	if !has || len(x.Versions) == 0 {
		return errNotFoundAPI
	}
	sub, e := s.rfSubject(a, x.ID)
	if e != nil {
		return e
	}
	ap, ok := s.approvedApproval(a.Org.ID, sub)
	if !ok {
		return errf(http.StatusConflict, "approval_required", "an independent reviewer must approve this exact version before it is used")
	}
	n := len(x.Versions)
	err := s.repo.ServiceMutate(func(st *serviceState) error {
		cur := st.FormEdits[rfKey(a.Org.ID, base.ID)]
		if len(cur.Versions) != n {
			return ErrConflict
		}
		now := s.now()
		cur.Applied, cur.AppliedBy, cur.AppliedAt, cur.UpdatedAt = n, a.User.ID, &now, now
		st.FormEdits[rfKey(a.Org.ID, base.ID)] = cur
		return nil
	})
	if err == ErrConflict {
		return errf(http.StatusConflict, "stale_version", "a newer version was saved after the approval; ask for review again")
	}
	if err != nil {
		return repoErr(fmt.Errorf("apply return form %s: %w", base.ID, err))
	}
	s.auditSystem(a.Org.ID, "return_form.applied", x.ID, fmt.Sprintf("return %s version %d applied by %s after approval %s", base.ID, n, a.User.ID, ap.ID))
	nb, _ := s.rfBase(a, base.ID)
	x, _ = s.rfEdit(a.Org.ID, base.ID)
	writeJSON(w, http.StatusOK, s.rfView(a, nb, x, true))
	return nil
}

func (s *Server) registerReturnFormRoutes() {
	rt := s.router
	rt.addCap("GET", "/returns/forms/{rid}", "return.read", s.handleRFGet)
	rt.addCap("PUT", "/returns/forms/{rid}", "return.write", s.handleRFSave)
	rt.addCap("POST", "/returns/forms/{rid}/submit", "approval.request", s.handleRFSubmit)
	rt.addCap("POST", "/returns/forms/{rid}/apply", "return.write", s.handleRFApply)
}
