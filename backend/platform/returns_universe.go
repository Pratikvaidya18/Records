// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The returns universe as the returns desk sees it: every return with the
// paths it supports, its filing mode and portal, the authority it is filed
// with and the fields of its direct-entry form.
//
//   derived  computed from the registers and the canonical data with a trace
//            (the EPF ECR, ESIC, PT and LWF generators, and the workbench
//            prefill of the owner's templates)
//   direct   a form with exactly the return's fields, validated entry only,
//            saved as versioned drafts and generated
//
// Sources, in order: the owner templates of the workbench, the return-file
// generators, the owner's RETURNS_MASTER rows, then workstream R's returns
// universe (compliance.ReturnsUniverse), deduplicated against the others by
// state, Act and form (or name). A return without its own field list gets a
// generic form that says so; reviewed edits from the returns form editor
// are applied last.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"

	"interim-registers/compliance"
)

// RDPortal is the online filing portal of a return.
type RDPortal struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// RDReturn is one return of the universe.
type RDReturn struct {
	ID          string     `json:"id"` // tpl:<form> | gen:<rule key> | rm:<master row> | ru:<universe key hash>
	Name        string     `json:"name"`
	Form        string     `json:"form"`
	Act         string     `json:"act"`
	ActCode     string     `json:"act_code"`
	State       string     `json:"state"` // "" = central / every state
	Frequency   string     `json:"frequency"`
	Mode        string     `json:"mode"` // online | offline | hybrid
	Portal      *RDPortal  `json:"portal,omitempty"`
	Authority   string     `json:"authority"`
	FiledBy     string     `json:"filed_by"`
	Paths       []string   `json:"paths"`
	Template    string     `json:"template_form,omitempty"` // workbench form id
	Generator   string     `json:"generator,omitempty"`     // return-file rule key
	Fields      []wbField  `json:"fields"`
	Tables      []wbTable  `json:"tables"`
	GenericForm bool       `json:"generic_form"` // the field list is not the return's own yet
	Steps       []string   `json:"steps"`
	Documents   []string   `json:"documents"`
	Copies      string     `json:"copies"`
	Signatures  string     `json:"signatures"`
	Due         string     `json:"due"`
	DueFormula  string     `json:"due_formula,omitempty"` // compliance.ParseDueFormula syntax
	DueConflict bool       `json:"due_conflict,omitempty"`
	Kind        string     `json:"kind,omitempty"` // return | notice
	Threshold   string     `json:"threshold,omitempty"`
	Penalty     string     `json:"penalty,omitempty"`
	Provenance  string     `json:"provenance"`
	Sources     []RDPortal `json:"sources,omitempty"`
	// Set by a reviewed edit from the returns form editor.
	Bindings       map[string]string `json:"bindings,omitempty"` // field id or table.column letter -> dataset field
	Calcs          map[string]string `json:"calcs,omitempty"`
	Layout         *RFLayout         `json:"layout,omitempty"`
	Verified       bool              `json:"verified"`
	VerifiedSource string            `json:"verified_source,omitempty"`
	FormVersion    int               `json:"form_version,omitempty"`
	// FormStatus: generator | owner_template | researched_unverified (a
	// prescribed format transcribed from the rules, not yet verified in the
	// editor) | prescribed (a definition checked against the notified form,
	// returnforms/) | generic (no prescribed format obtained) | verified.
	FormStatus string `json:"form_status,omitempty"`
	// Set by a form definition (returnforms/).
	FormSource   RFSource    `json:"form_source,omitempty"`
	Upload       *RFUpload   `json:"upload,omitempty"`
	MissingFacts []RFMissing `json:"missing_fields,omitempty"`
}

var rdCache struct {
	mu   sync.Mutex
	key  string
	list []RDReturn
	byID map[string]RDReturn
}

func rdField(id, label, kind string, required bool) wbField {
	return wbField{ID: id, Cell: id, Label: label, Line: label, Kind: kind, Required: required, Section: "Return"}
}

func rdTable(id, title string, cols ...string) wbTable {
	t := wbTable{ID: id, Title: title, Section: title, Capacity: 1}
	for i, c := range cols {
		t.Columns = append(t.Columns, wbColumn{Col: i + 1, Letter: string(rune('A' + i)), Label: c, Kind: rdKind(c), Required: true})
	}
	return t
}

var rdNumberWords = regexp.MustCompile(`(?i)\b(count|number|no\.|total|amount|wages|days|contribution|tax|rate|salary|deducted|paid|employees|workers|hours)\b`)
var rdTextWords = regexp.MustCompile(`(?i)\b(name|address|code|uan|ip number|registration|licence|reason|nature|period|month|slab)\b`)

func rdKind(label string) string {
	switch {
	case regexp.MustCompile(`(?i)\bdate\b|working day`).MatchString(label):
		return "date"
	case rdTextWords.MatchString(label):
		return "text"
	case rdNumberWords.MatchString(label):
		return "number"
	}
	return "text"
}

// rdGenerators are the derived return files with the exact columns of the
// file, which are also the direct-entry fields.
var rdGenerators = []RDReturn{
	{ID: "gen:pf_ecr", Name: "EPF Electronic Challan cum Return (ECR)", Form: "ECR 2.0", Act: "Employees' Provident Funds and Miscellaneous Provisions Act, 1952", ActCode: "pf",
		Frequency: "monthly", Mode: "online", Portal: &RDPortal{"EPFO Unified Portal (employer)", "https://unifiedportal-emp.epfindia.gov.in/epfo/"}, Authority: "Regional Provident Fund Commissioner", FiledBy: "Employer",
		Generator: "pf_ecr", Due: "15th of the following month",
		Steps: []string{"Sign in to the EPFO Unified Portal with the establishment ID and password.", "Open Payments → ECR/Return Filing and choose the wage month and the return type (Regular).",
			"Upload the ECR text file from this pack and wait for the file validation.", "Correct any rejected member line in Records and regenerate; then verify the summary and choose Prepare Challan.",
			"Generate the challan (TRRN) and pay it online (net banking) before the due date.", "Download the ECR acknowledgement and the payment receipt (challan) and record them in Records."},
		Documents:  []string{"ECR text file (this pack)", "Establishment ID and portal login (DSC or Aadhaar e-sign of the authorised signatory)", "Net-banking access for the payment"},
		Signatures: "Approved by the authorised signatory registered on the portal (DSC or e-sign).", Copies: "Online only; keep the acknowledgement and the challan receipt."},
	{ID: "gen:esi", Name: "ESIC monthly contribution", Form: "Monthly contribution upload", Act: "Employees' State Insurance Act, 1948", ActCode: "esi",
		Frequency: "monthly", Mode: "online", Portal: &RDPortal{"ESIC employer portal", "https://www.esic.gov.in/"}, Authority: "ESIC Regional Office", FiledBy: "Employer",
		Generator: "esi", Due: "15th of the following month",
		Steps: []string{"Sign in to the ESIC employer portal with the employer code.", "Open Monthly Contributions → Upload Monthly Contributions and choose the month.",
			"Upload the contribution sheet from this pack (save it as Excel 97-2003 if the portal asks).", "Check the totals shown, submit, and generate the challan.",
			"Pay the challan online before the due date.", "Download the challan receipt and record it in Records."},
		Documents: []string{"ESIC contribution sheet (this pack)", "Employer code and portal login", "Net-banking access"}, Signatures: "Submitted by the employer's portal user.", Copies: "Online only; keep the challan receipt."},
	{ID: "gen:pt_karnataka", Name: "Professional tax return — Karnataka", Form: "Form 5-A", Act: "Karnataka Tax on Professions, Trades, Callings and Employments Act, 1976", ActCode: "pt", State: "Karnataka",
		Frequency: "monthly", Mode: "online", Portal: &RDPortal{"Karnataka Professional Tax (e-payment)", "https://pt.kar.nic.in/"}, Authority: "Professional Tax Officer", FiledBy: "Employer",
		Generator: "pt_karnataka", Due: "20th of the following month",
		Steps: []string{"Sign in to the Karnataka PT portal with the employer registration number.", "Choose the return month and enter the number of employees in each slab from the statement in this pack.",
			"Check the tax payable against the statement and pay online.", "Download the payment receipt and record it in Records."},
		Documents: []string{"PT statement (this pack)", "PT registration number and portal login"}, Signatures: "Submitted by the employer's portal user.", Copies: "Online only; keep the receipt."},
	{ID: "gen:pt_maharashtra", Name: "Professional tax return — Maharashtra", Form: "Form III-B", Act: "Maharashtra State Tax on Professions, Trades, Callings and Employments Act, 1975", ActCode: "pt", State: "Maharashtra",
		Frequency: "monthly", Mode: "online", Portal: &RDPortal{"MahaGST (Profession Tax)", "https://mahagst.gov.in/"}, Authority: "Profession Tax Officer", FiledBy: "Employer",
		Generator: "pt_maharashtra", Due: "last day of the month (as the employer's liability band requires)",
		Steps: []string{"Sign in to MahaGST with the PTRC number.", "Make the e-payment for the period under the PTRC.", "File the return (Form III-B) with the slab-wise counts from the statement in this pack.",
			"Download the acknowledgement and the payment receipt and record them in Records."},
		Documents: []string{"PT statement (this pack)", "PTRC number and MahaGST login"}, Signatures: "Submitted by the employer's portal user.", Copies: "Online only; keep the acknowledgement."},
	{ID: "gen:lwf_maharashtra", Name: "Labour welfare fund contribution — Maharashtra", Form: "Form A-1 cum return", Act: "Maharashtra Labour Welfare Fund Act, 1953", ActCode: "lwf", State: "Maharashtra",
		Frequency: "half-yearly", Mode: "online", Portal: &RDPortal{"Maharashtra Labour Welfare Board", "https://mlwb.in/"}, Authority: "Welfare Commissioner, Maharashtra Labour Welfare Board", FiledBy: "Employer",
		Generator: "lwf_maharashtra", Due: "15 July and 15 January",
		Steps: []string{"Sign in to the Maharashtra Labour Welfare Board portal with the establishment registration.", "Enter the number of employees and the contributions for the half-year from the statement in this pack.",
			"Pay online and download the receipt.", "Record the receipt in Records."},
		Documents: []string{"LWF statement (this pack)", "Board registration number"}, Signatures: "Submitted by the employer's portal user.", Copies: "Online only; keep the receipt."},
}

func rdGeneratorTables(key string) ([]wbField, []wbTable) {
	switch key {
	case "pf_ecr":
		return []wbField{rdField("H1", "Establishment ID (PF code)", "text", true), rdField("H2", "Wage month (MM-YYYY)", "text", true)},
			[]wbTable{rdTable("T1", "Member lines", "UAN", "Member name", "Gross wages", "EPF wages", "EPS wages", "EDLI wages", "EPF contribution (EE)", "EPS contribution", "EPF-EPS difference (ER)", "NCP days", "Refund of advances")}
	case "esi":
		return []wbField{rdField("H1", "Employer code", "text", true), rdField("H2", "Contribution month (MM-YYYY)", "text", true)},
			[]wbTable{rdTable("T1", "Insured persons", "IP number", "IP name", "No. of days for which wages paid or payable", "Total monthly wages", "Reason code for zero working days", "Last working day")}
	case "pt_karnataka", "pt_maharashtra":
		return []wbField{rdField("H1", "PT registration number", "text", true), rdField("H2", "Return month (MM-YYYY)", "text", true)},
			[]wbTable{rdTable("T1", "Slab-wise statement", "Slab (monthly salary)", "Rate per employee", "Number of employees", "Tax deductible", "Tax deducted")}
	case "lwf_maharashtra":
		return []wbField{rdField("H1", "Board registration number", "text", true), rdField("H2", "Half-year ending (MM-YYYY)", "text", true),
			rdField("H3", "Number of employees", "number", true), rdField("H4", "Employees' contribution", "number", true), rdField("H5", "Employer's contribution", "number", true), rdField("H6", "Total contribution", "number", true)}, nil
	}
	return nil, nil
}

// rdGenericFields is the form of a return whose own field list is not encoded yet.
func rdGenericFields() []wbField {
	return []wbField{rdField("G1", "Name and address of the establishment", "text", true), rdField("G2", "Name of the employer / occupier", "text", true),
		rdField("G3", "Registration or licence number", "text", false), rdField("G4", "Return period (from – to)", "text", true),
		rdField("G5", "Number of persons employed", "number", true), rdField("G6", "Total wages paid", "number", false),
		rdField("G7", "Particulars required by the form", "text", true), rdField("G8", "Place", "text", true), rdField("G9", "Date", "date", true)}
}

// rdFieldsFromList turns an owner field list ("contractor_name, licence_no, …") into fields.
func rdFieldsFromList(list string) []wbField {
	var out []wbField
	for i, raw := range strings.Split(list, ",") {
		name := strings.TrimSpace(raw)
		if name == "" || len(out) >= 40 {
			continue
		}
		label := strings.ReplaceAll(name, "_", " ")
		label = strings.ToUpper(label[:1]) + label[1:]
		out = append(out, rdField(fmt.Sprintf("L%d", i+1), label, rdKind(label), true))
	}
	return out
}

func rdModeOf(onlineFlag, templateMode string) string {
	o := strings.ToLower(onlineFlag + " " + templateMode)
	switch {
	case strings.Contains(o, "varies"), strings.Contains(o, "hybrid"):
		return "hybrid"
	case strings.Contains(o, "paper"), strings.HasPrefix(strings.ToLower(onlineFlag), "n"):
		return "offline"
	case strings.Contains(o, "online"), strings.Contains(o, "portal"), strings.HasPrefix(strings.ToLower(onlineFlag), "y"):
		return "online"
	}
	return "offline"
}

func rdOfflineSteps(authority string) []string {
	return []string{"Check every value against your records and sign each page (with the establishment seal where the form asks for it).",
		"Make the number of copies listed below and sign the covering letter in this pack.",
		"Deliver the return with the covering letter to the " + svcOrDash(authority) + " — in person (ask for the receipt stamp on the acknowledgement slip) or by registered post with acknowledgement due.",
		"Keep the stamped acknowledgement slip or the postal receipt and the AD card, and record them in Records with the date of filing."}
}

// rdAssemble builds the universe from the templates, generators and owner master rows.
func (s *Server) rdAssemble() []RDReturn {
	var out []RDReturn
	_, forms, order, e := s.wbEngine()
	ref := s.rrReference()
	checklist := func(act string) map[string]any {
		if ref == nil {
			return nil
		}
		for _, c := range ref.Checklist {
			if rrStr(c, "act_key") == act {
				return c
			}
		}
		return nil
	}
	masterFor := func(formID string) map[string]any {
		if ref == nil {
			return nil
		}
		for _, m := range ref.Master {
			if rrHasForm(m, formID) {
				return m
			}
		}
		return nil
	}
	if e == nil {
		for _, id := range order {
			f := forms[id]
			if !f.Supported {
				continue
			}
			m := masterFor(id)
			act := f.Reference
			r := RDReturn{ID: "tpl:" + id, Name: f.Title, Form: f.Form, Act: act, Frequency: f.Frequency, FiledBy: f.FiledBy, Template: id,
				Mode: rdModeOf("", f.Mode), Due: f.Due, Fields: f.Fields, Tables: f.Tables, Provenance: "owner template (Karma Returns Pack); filing details owner_supplied_unverified"}
			r.Paths = []string{"direct"}
			if b, _ := wbBindings(id); len(b) > 0 {
				r.Paths = []string{"derived", "direct"}
			}
			if m != nil {
				r.Authority, r.ActCode, r.Penalty = rrStr(m, "filing_authority"), rrStr(m, "act_key"), rrStr(m, "penalty_for_late_filing")
				if rrStr(m, "applicable_act") != "" {
					r.Act = rrStr(m, "applicable_act")
				}
				if u := rrStr(m, "portal_url"); strings.HasPrefix(u, "http") {
					r.Portal = &RDPortal{Name: "Filing portal", URL: u}
				}
			}
			if r.ActCode == "" {
				r.ActCode = rdActFromForm(id)
			}
			if strings.HasPrefix(id, "MH-") {
				r.State = "Maharashtra"
			}
			if strings.Contains(strings.ToLower(f.Mode), "online") && r.Mode == "offline" {
				r.Mode = "hybrid"
			}
			rdFillOffline(&r, checklist(r.ActCode), f.Mode)
			out = append(out, r)
		}
	}
	for _, g := range rdGenerators {
		g.Fields, g.Tables = rdGeneratorTables(g.Generator)
		g.Paths = []string{"derived", "direct"}
		g.Provenance = "return-file generator (returnsout); portal steps from the public portal, verify before filing"
		g.Sources = []RDPortal{*g.Portal}
		out = append(out, g)
	}
	if ref != nil {
		logic := map[string]string{}
		for _, l := range ref.Logic {
			logic[rrStr(l, "act_key")+"|"+strings.ToLower(rrStr(l, "filing_frequency"))] = rrStr(l, "data_fields_required")
		}
		for _, m := range ref.Master {
			if wf, _ := m["workbench_forms"].([]any); len(wf) > 0 {
				continue // prepared through its template above
			}
			row := fmt.Sprintf("%v", m["row"])
			r := RDReturn{ID: "rm:" + row, Name: rrStr(m, "return_name"), Form: rrStr(m, "form_id"), Act: rrStr(m, "applicable_act"), ActCode: rrStr(m, "act_key"),
				Frequency: strings.ToLower(rrStr(m, "filing_frequency")), Authority: rrStr(m, "filing_authority"), FiledBy: "Employer", Due: rrStr(m, "due_date_formula"),
				Penalty: rrStr(m, "penalty_for_late_filing"), Mode: rdModeOf(rrStr(m, "online_filing_available"), ""), Paths: []string{"direct"},
				Provenance: "owner's returns universe (Engine Repository RETURNS_MASTER), owner_supplied_unverified"}
			if st := rrStr(m, "state_scope"); st != "Common" {
				r.State = st
			}
			if u := rrStr(m, "portal_url"); strings.HasPrefix(u, "http") {
				r.Portal = &RDPortal{Name: "Filing portal", URL: u}
			}
			if l := logic[r.ActCode+"|"+r.Frequency]; l != "" {
				r.Fields = rdFieldsFromList(l)
			} else {
				r.Fields, r.GenericForm = rdGenericFields(), true
			}
			rdFillOffline(&r, checklist(r.ActCode), "")
			out = append(out, r)
		}
	}
	obs, _ := compliance.ReturnsUniverse()
	return rdApplyResearched(rdMergeUniverse(out, obs, checklist))
}

func rdFillOffline(r *RDReturn, c map[string]any, templateMode string) {
	if r.Mode != "online" && len(r.Steps) == 0 {
		r.Steps = rdOfflineSteps(r.Authority)
	}
	if c != nil {
		for _, k := range []string{"Document 1", "Document 2", "Document 3", "Document 4", "Document 5", "Document 6"} {
			if v := rrStr(c, k); v != "" && v != "—" {
				r.Documents = append(r.Documents, v)
			}
		}
		r.Copies = rrStr(c, "Copies Required")
		r.Signatures = rrStr(c, "Signatory Requirements")
	}
	if r.Copies == "" {
		if strings.Contains(strings.ToLower(templateMode), "duplicate") {
			r.Copies = "In duplicate (two copies)"
		} else {
			r.Copies = "As the rule requires; at least one office copy for acknowledgement — verify"
		}
	}
	if r.Signatures == "" {
		r.Signatures = "Signature of the " + strings.ToLower(svcOrDash(r.FiledBy)) + " (name and designation) on every page, with the establishment seal"
	}
	if len(r.Documents) == 0 {
		r.Documents = []string{"The return (this pack)", "Covering letter (this pack, for offline filing)", "Registration or licence certificate (copy)"}
	}
}

// rdUniverse is the cached universe (R's loader overrides by id).
func (s *Server) rdUniverse() ([]RDReturn, map[string]RDReturn) {
	key := s.rdCacheKey()
	rdCache.mu.Lock()
	defer rdCache.mu.Unlock()
	if rdCache.list != nil && rdCache.key == key {
		return rdCache.list, rdCache.byID
	}
	list := s.rdAssemble()
	defs, _ := s.rdDefs()
	list, _ = s.rdApplyDefs(list, defs)
	sort.SliceStable(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	by := map[string]RDReturn{}
	for _, r := range list {
		by[r.ID] = r
	}
	rdCache.list, rdCache.byID, rdCache.key = list, by, key
	return list, by
}

// rdForItem finds the universe entry of a calendar item: its generator, the
// owner template named in its format note, or none.
func (s *Server) rdForItem(orgID string, it rdItem) (RDReturn, bool) {
	_, by := s.rdUniverseFor(orgID)
	if it.generator != "" {
		if r, ok := by["gen:"+it.generator]; ok {
			return r, true
		}
	}
	for _, f := range it.forms {
		if r, ok := by["tpl:"+f]; ok {
			return r, true
		}
	}
	return RDReturn{}, false
}

func rdSummary(r RDReturn) map[string]any {
	return map[string]any{"id": r.ID, "name": r.Name, "form": r.Form, "act": r.Act, "act_code": r.ActCode, "state": r.State, "frequency": r.Frequency,
		"mode": r.Mode, "portal": r.Portal, "authority": r.Authority, "paths": r.Paths, "template_form": r.Template, "generator": r.Generator,
		"fields": len(r.Fields), "tables": len(r.Tables), "generic_form": r.GenericForm, "verified": r.Verified, "form_version": r.FormVersion, "due_formula": r.DueFormula, "kind": r.Kind, "due": r.Due, "penalty": r.Penalty, "provenance": r.Provenance,
		"form_status": rdFormStatus(r), "form_source": r.FormSource, "upload_format": rdUploadFormat(r), "missing_fields": r.MissingFacts}
}

// GET /returns/universe?q=&state=&path=&mode=&act=
func (s *Server) handleRDUniverse(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, _ := s.rdUniverseFor(a.Org.ID)
	q := r.URL.Query()
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	items := []map[string]any{}
	counts := map[string]int{"derived": 0, "direct": 0, "online": 0, "offline": 0, "hybrid": 0}
	for _, x := range list {
		for _, p := range x.Paths {
			counts[p]++
		}
		counts[x.Mode]++
		if (q.Get("state") != "" && x.State != "" && x.State != q.Get("state")) || (q.Get("path") != "" && !contains(x.Paths, q.Get("path"))) ||
			(q.Get("mode") != "" && x.Mode != q.Get("mode")) || (q.Get("act") != "" && x.ActCode != q.Get("act")) {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(x.Name+" "+x.Form+" "+x.Act), text) {
			continue
		}
		items = append(items, rdSummary(x))
	}
	from, to, next, pe := svcPage(r, len(items))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items[from:to], "next_cursor": next, "matched": len(items), "total": len(list), "counts": counts,
		"note": "Derived returns are computed from your registers and data with a trace; direct returns are entered field by field. Records does not file returns."})
	return nil
}

// rdActFromForm maps owner template ids to act keys when no master row names
// the act, so the penalty reference and checklists still resolve.
func rdActFromForm(id string) string {
	tok := "-" + strings.ToUpper(id) + "-"
	for _, p := range []struct{ token, act string }{{"-CLRA-", "clra"}, {"-ISMW-", "ismw"}, {"-MW-", "mw"}, {"-BONUS-", "bonus"},
		{"-SE-", "se"}, {"-OSH-", "code_oshwc"}, {"-SS-", "code_ss"}} {
		if strings.Contains(tok, p.token) {
			return p.act
		}
	}
	return ""
}

var rdNormRe = regexp.MustCompile(`[^a-z0-9]+`)

// rdNorm compares form and return names loosely: case, punctuation and the
// word "form" do not distinguish two returns.
func rdNorm(s string) string {
	return rdNormRe.ReplaceAllString(strings.ReplaceAll(strings.ToLower(s), "form", ""), "")
}

func rdDedupKeys(state, act, form, name, freq string) []string {
	if state == compliance.UniverseAllIndia || state == "Common" {
		state = ""
	}
	f := rdNorm(strings.ToLower(freq))
	var out []string
	if c := rdFormCore(form); c != "" {
		out = append(out, state+"|"+act+"|f:"+c+"|"+f)
	}
	if n := rdNorm(name); n != "" {
		out = append(out, state+"|"+act+"|n:"+n+"|"+f)
	}
	return out
}

// rdFormCore is the form number without qualifiers: "Form XXV (Central) /
// State Form" and "Form XXV" are the same form.
func rdFormCore(form string) string {
	if i := strings.IndexAny(form, "(/;"); i >= 0 {
		form = form[:i]
	}
	return rdNorm(form)
}

// rdModeOfFiling reads the universe's filing mode ("Online", "Offline (urgent)",
// "Online/Offline (varies)").
func rdModeOfFiling(v string) string {
	l := strings.ToLower(v)
	on := strings.Contains(l, "online") || strings.Contains(l, "portal")
	off := strings.Contains(l, "offline") || strings.Contains(l, "paper") || strings.Contains(l, "physical")
	switch {
	case on && off, strings.Contains(l, "varies"):
		return "hybrid"
	case on:
		return "online"
	}
	return "offline"
}

// rdMergeUniverse adds R's obligations that the earlier sources do not hold
// and gives the matching ones the due formula, kind and threshold they lack.
func rdMergeUniverse(out []RDReturn, obs []compliance.UniverseObligation, checklist func(string) map[string]any) []RDReturn {
	idx := map[string]int{}
	for i, r := range out {
		for _, k := range rdDedupKeys(r.State, r.ActCode, r.Form, r.Name, r.Frequency) {
			if _, dup := idx[k]; !dup {
				idx[k] = i
			}
		}
	}
	for _, o := range obs {
		due, formula := "", ""
		if len(o.Due) > 0 {
			due, formula = o.Due[0].Text, o.Due[0].Formula
		}
		match := -1
		for _, k := range rdDedupKeys(o.State, o.ActCode, o.Form, o.Return, o.Frequency) {
			if i, ok := idx[k]; ok {
				match = i
				break
			}
		}
		if match >= 0 {
			r := &out[match]
			if r.DueFormula == "" {
				r.DueFormula, r.DueConflict = formula, o.DueConflict
			}
			if r.Kind == "" {
				r.Kind = o.Kind
			}
			if r.Threshold == "" {
				r.Threshold = o.Threshold
			}
			continue
		}
		h := sha256.Sum256([]byte(o.Key))
		r := RDReturn{ID: "ru:" + hex.EncodeToString(h[:8]), Name: o.Return, Form: o.Form, Act: o.Act, ActCode: o.ActCode, Frequency: strings.ToLower(o.Frequency),
			Mode: rdModeOfFiling(o.FilingMode), Authority: o.FilingAuthority, FiledBy: rdTitle(o.Filer), Paths: []string{"direct"}, Due: due, DueFormula: formula,
			DueConflict: o.DueConflict, Kind: o.Kind, Threshold: o.Threshold, Penalty: o.Penalty, Fields: rdGenericFields(), GenericForm: true,
			Provenance: "returns universe (" + o.Provenance + ")"}
		if o.State != compliance.UniverseAllIndia {
			r.State = o.State
		}
		if p := strings.TrimSpace(o.Portal); strings.HasPrefix(p, "http") {
			r.Portal = &RDPortal{Name: "Filing portal", URL: p}
		} else if p != "" {
			r.Portal = &RDPortal{Name: p}
		}
		rdFillOffline(&r, checklist(r.ActCode), o.FilingMode)
		out = append(out, r) // R's obligations are unique among themselves; only the earlier sources are matched

	}
	return out
}

func rdTitle(s string) string {
	if s == "" {
		return "Employer"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// rdUniverseFor is the universe as an organisation sees it: the shared list
// with the form versions its reviewers approved and it applied.
func (s *Server) rdUniverseFor(orgID string) ([]RDReturn, map[string]RDReturn) {
	list, by := s.rdUniverse()
	applied := s.rfApplied(orgID)
	if len(applied) == 0 {
		return list, by
	}
	out := make([]RDReturn, len(list))
	by2 := make(map[string]RDReturn, len(by))
	for i, r := range list {
		if v, ok := applied[r.ID]; ok {
			r = rfApply(r, v.Spec, v.N)
		}
		out[i] = r
		by2[r.ID] = r
	}
	return out, by2
}

func rdUploadFormat(r RDReturn) string {
	if r.Upload == nil {
		return ""
	}
	return r.Upload.Format
}

// rdCacheKey identifies what the universe is assembled from on this server:
// the owner templates come from its workbench engine, so a server without
// one (or with another schema) must not reuse a universe built elsewhere.
func (s *Server) rdCacheKey() string {
	eng, ok := s.retgen.(workbenchEngine)
	if !ok || eng == nil {
		return "no-workbench"
	}
	h := sha256.Sum256(eng.WorkbenchSchema())
	return hex.EncodeToString(h[:])
}
