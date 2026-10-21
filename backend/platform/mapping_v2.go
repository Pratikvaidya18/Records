// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// RUN05 Map fields and review overrides, RUN06 Input templates and synonyms.
//
// "Map your own file": any XLSX/CSV is staged (POST /mapping/uploads), its
// columns listed with sample values, and every column gets a mapProposal from
// one of these distinct sources, in precedence order:
//
//	template           a saved client mapping template of this organisation
//	synonym            an organisation synonym (org-private)
//	canonical          the header is the canonical field name itself
//	dictionary         the owner's synonym dictionary (owner supplied)
//	records_dictionary the Records header dictionary (research, unverified;
//	                   records_dictionary.go)
//	suggestion         the curated header aliases (rule-based; never AI, never
//	                   a legal classification: mapping "HRA" to earn_hra says
//	                   nothing about its treatment under s.2(y))
//
// Ambiguous headers ("paid days", "salary") get candidates but no pick, and
// two columns proposing one field are both marked as a conflict; nothing is
// committed until the user decides. Converting rebuilds the file as the
// Records template's Employees and Monthly sheets and runs the SAME parser
// (parseUpload), so every upload validation applies; errors point back to
// the client file's own row and column. The ported rules (normalisation,
// ambiguity, duplicate-target conflicts, saved-mapping precedence) follow
// the classic mapping workspace (backend/mapping_proposals.go).
//
// Mapping templates are named and versioned: save new, replace (a new
// version, with confirmation and the expected version), restore (a new
// version copied from an old one) and compare. Synonyms are org-private;
// sharing one globally is only "submitted for review" (governance, D).

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

func (s *Server) registerMappingRoutes() {
	rt := s.router
	rt.addCap("GET", "/mapping/fields", "mapping.read", s.handleMappingFields)
	rt.addCap("POST", "/mapping/uploads", "mapping.write", s.handleMappingUpload)
	rt.addCap("GET", "/mapping/uploads/{id}", "mapping.read", s.handleGetMappingUpload)
	rt.addCap("POST", "/mapping/uploads/{id}/convert", "mapping.write", s.handleMappingConvert)
	rt.addCap("POST", "/mapping/uploads/{id}/header", "mapping.write", s.handleMappingHeaderRow)
	rt.addCap("GET", "/mapping/attendance-codes", "mapping.read", s.handleGetAttendanceCodes)
	rt.addCap("PUT", "/mapping/attendance-codes", "mapping.write", s.handlePutAttendanceCodes)
	rt.addCap("GET", "/mapping/templates", "mapping.read", s.handleListMappingTemplates)
	rt.addCap("POST", "/mapping/templates", "mapping.write", s.handleCreateMappingTemplate)
	rt.addCap("GET", "/mapping/templates/{id}", "mapping.read", s.handleGetMappingTemplate)
	rt.addCap("PUT", "/mapping/templates/{id}", "mapping.write", s.handleReplaceMappingTemplate)
	rt.addCap("POST", "/mapping/templates/{id}/restore", "mapping.write", s.handleRestoreMappingTemplate)
	rt.addCap("GET", "/mapping/templates/{id}/compare", "mapping.read", s.handleCompareMappingTemplate)
	rt.addCap("DELETE", "/mapping/templates/{id}", "mapping.write", s.handleDeleteMappingTemplate)
	rt.addCap("GET", "/mapping/synonyms", "mapping.read", s.handleListSynonyms)
	rt.addCap("POST", "/mapping/synonyms", "mapping.write", s.handleCreateSynonym)
	rt.addCap("DELETE", "/mapping/synonyms/{id}", "mapping.write", s.handleDeleteSynonym)
	rt.addCap("POST", "/mapping/synonyms/{id}/submit", "mapping.write", s.handleSubmitSynonym)
	rt.addCap("PUT", "/mapping/synonyms/{id}", "mapping.write", s.handleUpdateSynonym)
	rt.addCap("GET", "/admin/header-dictionary/candidates", "configuration.read", s.handleListPromotionCandidates)
	rt.addCap("POST", "/admin/header-dictionary/candidates/{id}/approve", "release.review", s.handleDecidePromotion(true))
	rt.addCap("POST", "/admin/header-dictionary/candidates/{id}/reject", "release.review", s.handleDecidePromotion(false))
	rt.addCap("GET", "/mapping/records-dictionary", "mapping.read", s.handleRecordsDictionary)
	s.registerIntakeRoutes() // CL-RUN-05..07 (mapping_rr.go)
}

// ---------- canonical targets ----------

type mapTarget struct {
	ID       string   `json:"id"` // input template column name (Accidents: acc_<column>)
	Sheet    string   `json:"sheet"`
	Group    string   `json:"group"`
	DataType string   `json:"data_type"` // key | employee | earnings | attleave | accident
	Required bool     `json:"required"`
	Kind     string   `json:"kind"`
	Units    string   `json:"units,omitempty"`
	Help     string   `json:"help,omitempty"`
	Enum     []string `json:"enum,omitempty"`
	Example  string   `json:"example,omitempty"`
	Label    string   `json:"label"`
	// Owner INPUT_SCHEMA fields crosswalked to this target
	// (owner_supplied_unverified).
	OwnerFields    []string `json:"owner_fields,omitempty"`
	OwnerMandatory bool     `json:"owner_mandatory,omitempty"`
	OwnerPattern   string   `json:"owner_format_pattern,omitempty"`
	OwnerRule      string   `json:"owner_validation_rule,omitempty"`
	// Summable components accept several source columns: their values are
	// added (PG-L04) and the sum names each column in the trace.
	Summable bool `json:"summable,omitempty"`
	col      string
}

var keyTargets = map[string]bool{"employee_code": true, "location_name": true, "period": true}

// sheetCol is the input template column a target writes.
func (t mapTarget) sheetCol() string {
	if t.col != "" {
		return t.col
	}
	return t.ID
}

func mappingTargets() []mapTarget { return mappingTargetList }

var mappingTargetList = func() []mapTarget {
	var out []mapTarget
	seen := map[string]bool{}
	for _, name := range []string{"Employees", "Monthly", "Attendance", "Accidents"} {
		sh, _ := sheetByName(name)
		for _, c := range sh.Cols {
			id := c.Name
			if name == "Attendance" && !(strings.HasPrefix(c.Name, "d") && c.Kind == kAtt) {
				continue
			}
			if name == "Accidents" && !keyTargets[c.Name] {
				id = "acc_" + c.Name
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			group := strings.ToLower(name)
			switch {
			case keyTargets[c.Name]:
				group = "key"
			case strings.HasPrefix(c.Name, "earn_"):
				group = "earnings"
			case strings.HasPrefix(c.Name, "deduct_"):
				group = "deductions"
			case name == "Monthly":
				group = "month"
			case name == "Employees":
				group = "employee"
			}
			label := strings.ReplaceAll(c.Name, "_", " ")
			if k := strings.TrimPrefix(c.Name, "earn_"); k != c.Name {
				label = "Earning: " + earningLabels[k]
			} else if k := strings.TrimPrefix(c.Name, "deduct_"); k != c.Name {
				label = "Deduction: " + deductionLabels[k]
			} else if name == "Accidents" && id != c.Name {
				label = "Accident: " + label
			} else if name == "Attendance" {
				label = "Attendance day " + strings.TrimPrefix(c.Name, "d")
			}
			req := c.Req == "required"
			if (name == "Employees" && c.Name != "employee_code" && c.Name != "name" && c.Name != "location_name") || name == "Attendance" || name == "Accidents" && c.Name != "date" {
				req = false
			}
			t := mapTarget{ID: id, Sheet: name, Group: group, Required: req, Kind: kindName(c), Units: c.Units, Help: c.Help,
				Enum: c.Enum, Example: c.Example, Label: label}
			if id != c.Name {
				t.col = c.Name
			}
			t.DataType = dataTypeOf(t)
			t.Summable = (group == "earnings" || group == "deductions") && c.Kind == kMoney
			for _, of := range ownerByTarget[id] {
				t.OwnerFields = append(t.OwnerFields, of.Field)
				t.OwnerMandatory = t.OwnerMandatory || of.Mandatory
				if t.OwnerPattern == "" && of.FormatPattern != "-" {
					t.OwnerPattern = of.FormatPattern
				}
				if t.OwnerRule == "" {
					t.OwnerRule = of.Validation
				}
			}
			out = append(out, t)
		}
	}
	return out
}()

var targetIndex = func() map[string]mapTarget {
	m := map[string]mapTarget{}
	for _, t := range mappingTargets() {
		m[t.ID] = t
	}
	return m
}()

// ---------- normalisation and dictionaries ----------

var labelPunct = strings.NewReplacer("_", " ", "-", " ", ".", " ", "/", " ", "'", "", "’", "", "(", " ", ")", " ", ":", " ", "#", " no ", "&", " and ")

// mapLabel normalises a header for lookup only (never for values).
func mapLabel(s string) string {
	return strings.Join(strings.Fields(labelPunct.Replace(strings.ToLower(strings.TrimSpace(s)))), " ")
}

var curatedAliases = func() map[string]string {
	m := map[string]string{}
	add := func(target string, labels ...string) {
		for _, l := range labels {
			m[mapLabel(l)] = target
		}
	}
	add("employee_code", "emp code", "employee code", "emp no", "employee no", "employee number", "emp id", "employee id", "staff id", "worker id", "personnel no", "pers no", "emp number", "staff code")
	add("name", "employee name", "emp name", "full name", "worker name", "staff name", "name of employee", "name of the employee", "employee full name")
	add("father_or_spouse", "father name", "fathers name", "father's name", "father/husband name", "father or husband name", "father or spouse name", "father spouse name", "guardian name")
	add("gender", "sex", "gender")
	add("dob", "date of birth", "birth date", "birthdate")
	add("doj", "date of joining", "joining date", "date joined", "join date")
	add("dol", "date of leaving", "leaving date", "exit date", "relieving date", "date of exit")
	add("designation", "job title", "position", "designation")
	add("department", "dept", "department")
	add("skill_category", "skill", "skill category", "skill level")
	add("mw_scheduled_employment", "scheduled employment", "mw scheduled employment", "minimum wage employment")
	add("mw_appropriate_government", "mw appropriate government", "minimum wage government", "mw government")
	add("uan", "uan no", "uan number", "universal account number")
	add("pf_no", "pf no", "pf number", "pf account no", "pf account number")
	add("esi_no", "esi no", "esic no", "ip number", "esi number", "esic number", "esi ip no")
	add("bank_account_masked", "bank account", "account no masked")
	add("bank_ifsc", "ifsc", "ifsc code")
	add("location_name", "branch", "location", "site", "work location", "establishment", "branch name", "location name", "unit")
	add("period", "salary month", "pay month", "wage month", "pay period", "wage period", "salary period")
	add("rate_of_wages", "rate of wages", "wage rate", "monthly rate")
	add("earn_basic", "basic", "basic pay", "basic salary", "basic wages")
	add("earn_da", "da", "dearness allowance", "d a", "vda", "variable dearness allowance")
	add("earn_hra", "hra", "house rent allowance", "house rent")
	add("earn_conveyance", "conveyance", "conveyance allowance", "transport allowance")
	add("earn_special", "special allowance", "spl allowance", "special")
	add("earn_other_allowance", "other allowance", "other allowances")
	add("earn_ot_wages", "overtime", "ot amount", "overtime pay", "overtime wages", "ot wages", "overtime amount")
	add("earn_bonus", "bonus", "statutory bonus")
	add("earn_arrears", "arrears", "salary arrears")
	add("earn_incentive", "incentive", "incentives")
	add("earn_leave_encashment", "leave encashment")
	add("earn_washing_allowance", "washing allowance")
	add("earn_medical_allowance", "medical allowance")
	add("gross", "gross", "gross salary", "gross pay", "gross earnings", "gross wages", "gross amount")
	add("deduct_pf", "pf", "provident fund", "epf", "pf deduction", "employee pf", "pf employee")
	add("deduct_esi", "esi", "esic", "esi deduction", "employee esi")
	add("deduct_pt", "pt", "prof tax", "professional tax", "p tax", "profession tax")
	add("deduct_lwf", "lwf", "labour welfare fund", "labor welfare fund")
	add("deduct_tds", "tds", "income tax")
	add("deduct_advance", "advance", "salary advance", "advance recovery")
	add("total_deductions", "total deductions", "total deduction", "deductions total")
	add("net_paid", "net pay", "net salary", "net wages", "net paid", "take home", "net amount", "net salary paid")
	add("days_worked", "days worked", "worked days")
	add("ot_hours", "ot hours", "overtime hours")
	add("weekly_offs", "weekly off", "weekly offs")
	add("holidays", "holidays", "paid holidays")
	add("payment_date", "payment date", "pay date", "date of payment", "paid on", "salary paid on")
	add("payment_mode", "payment mode", "mode of payment", "pay mode")
	add("remarks", "remarks", "remark", "notes")
	return m
}()

// ambiguousHeader (ported from the classic workspace) names headers whose
// meaning needs a person's decision, with candidate targets.
func ambiguousHeader(label string) (string, []string) {
	switch label {
	case "name", "employee":
		return "A generic label: confirm the column holds the employee's full name.", []string{"name"}
	case "first name", "given name", "last name", "surname", "sur name", "family name":
		return "A name component: combining names needs a reviewed transform; map the full-name column instead.", []string{"surname"}
	case "salary", "wage", "wages", "pay", "amount", "total earnings", "total":
		return "Confirm whether this is basic, gross, net or another amount, including its period and units.", []string{"gross", "earn_basic", "net_paid"}
	case "days", "paid days", "payable days", "present days", "days present", "working days", "leave":
		return "Paid, worked, attendance and leave days mean different things. Choose after checking the source definition.", []string{"days_payable", "days_worked"}
	case "month", "date":
		return "Confirm whether this is the wage month (YYYY-MM) or a date.", []string{"period", "payment_date"}
	}
	return "", nil
}

var periodValueRe = regexp.MustCompile(`^(19|20)[0-9]{2}-(0[1-9]|1[0-2])$`)

// ---------- staged uploads ----------

type mapCell struct {
	V string `json:"v"`
	N bool   `json:"n,omitempty"` // numeric cell (xlsx)
	F bool   `json:"f,omitempty"` // formula
	E bool   `json:"e,omitempty"` // error value
}

const (
	mappingTTL    = 24 * time.Hour
	maxSampleVals = 5
)

func (s *Server) handleMappingUpload(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !a.can("source.write") {
		return errForbidden("source.write")
	}
	maxUploadBytes := s.kUploadMax(a.Org.ID) // workstream K: uploads.max_bytes (settings.go)
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+64<<10)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most %d bytes", maxUploadBytes)
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, fh, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing 'file' field")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err != nil || int64(len(data)) > maxUploadBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "file exceeds %d bytes", maxUploadBytes)
	}
	if len(data) == 0 {
		return errf(http.StatusBadRequest, "invalid_upload", "file is empty")
	}
	if e := mapRefuseEncrypted(fh.Filename, data); e != nil { // PG-L07
		return e
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	var order []string
	sheets := map[string][][]xcell{}
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		if ext == ".xlsm" || ext == ".xltm" {
			return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", errMacro.Error())
		}
		// Parse only the chosen sheet when one is named, so a broken or
		// over-wide sheet elsewhere does not block it (PG-L03).
		want := strings.TrimSpace(r.FormValue("sheet"))
		var only func(string) bool
		if want != "" {
			only = func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), want) }
		}
		book, err := readXLSXSheets(data, only, s.uploadLimits(a.Org.ID)) // workstream U: the organisation's caps (D-028)
		if err != nil {
			return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", err.Error())
		}
		order, sheets = book.Order, book.Sheets
	case ext == ".csv" || ext == ".txt":
		rs, err := csvToRaw(data, s.uploadLimits(a.Org.ID))
		if err != nil {
			return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", err.Error())
		}
		order, sheets = []string{"CSV"}, map[string][][]xcell{"CSV": rs.rows}
	default:
		return errf(http.StatusUnsupportedMediaType, "unsupported_file", "upload an .xlsx workbook or a .csv file")
	}
	want := strings.TrimSpace(r.FormValue("sheet"))
	sheet := mapFindSheet(order, want)
	if want != "" && sheet == "" {
		return errf(http.StatusBadRequest, "unknown_sheet", "the file has no sheet %q", want)
	}
	var choices []MapSheetChoice
	if sheet == "" { // PG-L11: the payroll-looking sheet, not the largest
		sheet, choices = mapPickSheet(order, mapCellsOf(sheets))
	}
	rows := xcellsToMap(sheets[sheet])
	tplID := strings.TrimSpace(r.FormValue("template_id"))
	hdr, chosen, e := s.mapHeaderFor(a, r.FormValue("header_row"), tplID, rows)
	if e != nil {
		return e
	}
	headers, data2, e := mapStageRows(rows, hdr, sheet, s.uploadLimits(a.Org.ID).Rows)
	if e != nil {
		return e
	}
	name, _ := cleanText(filepath.Base(fh.Filename), 160)
	now := s.now()
	batch := strings.TrimSpace(r.FormValue("batch_id"))
	if batch == "" {
		batch = newID("bat_")
	} else if !validID(batch) {
		return errf(http.StatusBadRequest, "invalid_batch", "batch_id is not valid")
	} else if _, e := s.batchSessions(a, batch); e != nil {
		return errf(http.StatusBadRequest, "invalid_batch", "no such intake batch (it may have expired)")
	}
	ms := MappingSession{ID: newID("map_"), OrgID: a.Org.ID, Filename: name, SHA256: sha256Hex(data), Sheet: sheet, Sheets: order,
		Headers: headers, HeaderRow: hdr + 1, HeaderChosen: chosen, Cells: data2, Raw: rows, SheetChoices: choices, CreatedBy: a.User.ID, CreatedAt: now, ExpiresAt: now.Add(mappingTTL),
		BatchID: batch, TemplateID: tplID}
	if err := s.repo.PutMappingSession(ms); err != nil {
		return repoErr(err)
	}
	v, e := s.mappingView(a, ms, tplID)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusCreated, v)
	return nil
}

func (s *Server) mappingSessionFor(a *authCtx, id string) (MappingSession, *apiError) {
	ms, err := s.repo.MappingSession(a.Org.ID, id)
	if err != nil {
		return ms, repoErr(err)
	}
	if !ms.ExpiresAt.After(s.now()) {
		return ms, errf(http.StatusGone, "expired", "this staged file expired; upload it again")
	}
	return ms, nil
}

func (s *Server) handleGetMappingUpload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ms, e := s.mappingSessionFor(a, p["id"])
	if e != nil {
		return e
	}
	tpl := ms.TemplateID
	if q, ok := r.URL.Query()["template_id"]; ok {
		tpl = q[0]
	}
	v, e := s.mappingView(a, ms, tpl)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// mapProposal is the centre column of the mapping screen.
type mapProposal struct {
	Header     string   `json:"header"`
	Index      int      `json:"index"`
	Samples    []string `json:"samples"`
	Filled     int      `json:"filled"`
	Target     string   `json:"target"`
	Source     string   `json:"source"` // template | synonym | canonical | suggestion | none
	Status     string   `json:"status"` // proposed | unused | ambiguous | conflict | unresolved
	Confidence float64  `json:"confidence"`
	Rationale  string   `json:"rationale"`
	Candidates []string `json:"candidates,omitempty"`
	Synonym    string   `json:"synonym_id,omitempty"`
}

func (s *Server) mappingView(a *authCtx, ms MappingSession, templateID string) (map[string]any, *apiError) {
	var tpl *MappingTemplate
	var tv *MappingVersion
	if templateID != "" {
		t, err := s.scopedTemplate(a, templateID)
		if err != nil {
			return nil, repoErr(err)
		}
		tpl = &t
		tv = &t.Versions[len(t.Versions)-1]
	}
	synBy := s.scopedSynonyms(a) // manual and learned (mapping_learning.go)
	promoted := s.promotedIndex()
	names := s.memberNames(a.Org.ID)
	canon := map[string]string{}
	for k, id := range ownerCanonical {
		if !strings.HasPrefix(id, "d1..") {
			canon[k] = id
		}
	}
	for id, t := range targetIndex {
		canon[mapLabel(id)] = id
		canon[mapLabel(t.Label)] = id
	}
	props := make([]mapProposal, 0, len(ms.Headers))
	for i, h := range ms.Headers {
		p := mapProposal{Header: h, Index: i, Samples: []string{}, Source: "none", Status: "unresolved",
			Rationale: "No saved mapping, synonym or dictionary entry matches this header. Choose a field or leave the column unused."}
		seen := map[string]bool{}
		periodLike := 0
		for _, row := range ms.Cells {
			v := strings.TrimSpace(row[i].V)
			if v == "" {
				continue
			}
			p.Filled++
			if periodValueRe.MatchString(v) {
				periodLike++
			}
			if !seen[v] && len(p.Samples) < maxSampleVals {
				seen[v] = true
				p.Samples = append(p.Samples, truncate(v, 60))
			}
		}
		key := mapLabel(h)
		amb, cands := ambiguousHeader(key)
		// Where the curated alias already names the same field the curated
		// suggestion stands; the Records dictionary decides only the headers
		// the curated list does not cover or where it disagrees.
		rd, rdOK := recordsDict.lookup(key)
		if pm, ok := promoted[key]; ok && (!rdOK || rd.Fuzzy) {
			rd, rdOK = pm, true
		}
		if rdOK && !rd.Ambiguous && curatedAliases[key] == rd.Entry.Target {
			rdOK = false
		}
		switch {
		case tv != nil && bHasKey(tv.Mappings, key):
			p.Target, p.Source, p.Confidence = tv.Mappings[key], "template", 0.97
			p.Status = "proposed"
			p.Rationale = "Saved mapping “" + tpl.Name + "” v" + strconv.Itoa(tv.Version) + " maps this column."
			if p.Target == "" {
				p.Status, p.Rationale = "unused", "Saved mapping “"+tpl.Name+"” leaves this column unused."
			}
		case synBy[key].ID != "":
			proposeFromSynonym(&p, synBy[key], names)
		case canon[key] != "" && amb == "":
			p.Target, p.Source, p.Confidence, p.Status = canon[key], "canonical", 0.95, "proposed"
			p.Rationale = "The header is a canonical field name (Records input template or the owner's input schema)."
		case amb != "":
			p.Status, p.Rationale, p.Candidates, p.Confidence = "ambiguous", amb, cands, 0
			if os, ok := ownerSynonymIndex[key]; ok && os.Target != nil {
				if !contains(p.Candidates, *os.Target) {
					p.Candidates = append([]string{*os.Target}, p.Candidates...)
				}
				p.Rationale += " The owner's synonym dictionary lists “" + os.Header + "” as " + os.Canonical + " (" + os.Confidence + ", unverified); confirm before choosing."
			}
			if key == "month" && periodLike == p.Filled && p.Filled > 0 {
				p.Target, p.Source, p.Status, p.Confidence = "period", "suggestion", "proposed", 0.6
				p.Rationale = "Every value looks like a wage month (YYYY-MM), so the dictionary suggests the wage period. Confirm it."
				p.Candidates = nil
			}
		case ownerSynonymIndex[key].Target != nil:
			os := ownerSynonymIndex[key]
			p.Target, p.Source, p.Status = *os.Target, "dictionary", "proposed"
			p.Confidence = map[string]float64{"HIGH": 0.85, "MEDIUM": 0.6}[os.Confidence]
			if p.Confidence == 0 {
				p.Confidence = 0.5
			}
			p.Rationale = "Owner synonym dictionary: “" + os.Header + "” → " + os.Canonical + " (" + os.Confidence + " confidence, owner supplied, unverified)."
		case rdOK:
			rd.propose(&p)
		case curatedAliases[key] != "":
			p.Target, p.Source, p.Confidence, p.Status = curatedAliases[key], "suggestion", 0.75, "proposed"
			p.Rationale = "Suggested by the curated header dictionary (rule-based, not AI). Check meaning, units and period before accepting."
		case p.Filled > 0 && periodLike == p.Filled:
			p.Target, p.Source, p.Confidence, p.Status = "period", "suggestion", 0.5, "proposed"
			p.Rationale = "Every value looks like a wage month (YYYY-MM). Confirm this column is the wage period."
		}
		if p.Target != "" {
			if t, ok := targetIndex[p.Target]; ok && (t.Group == "earnings" || t.Group == "deductions") {
				p.Rationale += " Mapping a component says nothing about its statutory treatment; classify it in Facts and classification."
			}
		}
		props = append(props, p)
	}
	// Two columns proposing one field: both become a conflict.
	byTarget := map[string][]int{}
	for i, p := range props {
		if p.Target != "" && p.Status == "proposed" {
			byTarget[p.Target] = append(byTarget[p.Target], i)
		}
	}
	for t, idx := range byTarget {
		if len(idx) < 2 {
			continue
		}
		if summableTargets[t] {
			for _, i := range idx {
				props[i].Rationale += " Several columns point to " + t + ": they are added together (the sum names each column in the trace). Leave a column unused if it should not count."
			}
			continue
		}
		if keep := conflictKeeper(t, props, idx); keep >= 0 {
			for _, i := range idx {
				if i == keep {
					continue
				}
				props[i].Status, props[i].Candidates, props[i].Target, props[i].Confidence = "ambiguous", []string{t}, "", 0
				props[i].Rationale = "Column “" + props[keep].Header + "” is proposed for " + t + ". Choose this column instead only if it is the authoritative one; otherwise leave it unused."
			}
			props[keep].Rationale += " Other columns also matched " + t + "; this one is proposed because " + conflictReason + "."
			continue
		}
		for _, i := range idx {
			props[i].Status, props[i].Candidates = "conflict", []string{t}
			props[i].Rationale = "More than one column points to " + t + ". Choose the authoritative column; no collision is resolved automatically."
			props[i].Target, props[i].Confidence = "", 0
		}
	}
	// Template matches by header overlap, and the drift of an applied one.
	tpls, _ := s.visibleTemplates(a)
	fileKeys := map[string]bool{}
	for _, h := range ms.Headers {
		fileKeys[mapLabel(h)] = true
	}
	matches := []map[string]any{}
	for _, t := range tpls {
		v := t.Versions[len(t.Versions)-1]
		hit := 0
		for k := range v.Mappings {
			if fileKeys[k] {
				hit++
			}
		}
		if n := len(v.Mappings); n > 0 && hit*100/n >= 50 {
			matches = append(matches, map[string]any{"id": t.ID, "name": t.Name, "version": v.Version, "overlap_pct": hit * 100 / n})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i]["overlap_pct"].(int) > matches[j]["overlap_pct"].(int) })
	detected, counts := detectDataType(props)
	proposed, siteVals := 0, []string{}
	for _, p := range props {
		if p.Status == "proposed" {
			proposed++
		}
		if p.Target == "location_name" && p.Status == "proposed" {
			seen := map[string]bool{}
			for _, row := range ms.Cells {
				v := strings.TrimSpace(row[p.Index].V)
				if v != "" && !seen[v] && len(siteVals) < 10 {
					seen[v] = true
					siteVals = append(siteVals, v)
				}
			}
		}
	}
	share := 0
	if len(props) > 0 {
		share = proposed * 100 / len(props)
	}
	out := map[string]any{"batch_id": ms.BatchID, "detected_data_type": detected, "type_counts": counts, "recognition": recognise(ms.Headers),
		"proposed_share": share, "site_values": siteVals, "data_type": ms.DataType, "site_tags": ms.SiteTags, "ignored": ms.Ignored, "draft": ms.Draft,
		"owner_reference": map[string]any{"version": rrOwnerRef.Version, "provenance": rrOwnerRef.Provenance}}
	for k, v := range map[string]any{"id": ms.ID, "filename": ms.Filename, "sha256": ms.SHA256, "sheet": ms.Sheet, "sheets": ms.Sheets,
		"header_row": ms.HeaderRow, "header_chosen": ms.HeaderChosen, "header_candidates": mapHeaderChoices(ms.Raw, ms.HeaderRow), "row_count": len(ms.Cells), "columns": props, "expires_at": ms.ExpiresAt, "dataset_id": ms.DatasetID,
		"template_matches": matches, "targets": mappingTargets(),
		"precedence": []string{"template", "synonym", "canonical", "dictionary", "records_dictionary", "suggestion"},
		"note":       "Nothing is saved until you convert. Suggestions are rule-based and never decide statutory treatment."} {
		out[k] = v
	}
	if tpl != nil {
		out["template"] = map[string]any{"id": tpl.ID, "name": tpl.Name, "version": tv.Version, "defaults": tv.Defaults, "drift": mapDrift(tv, ms)}
	}
	out["sheet_choices"] = ms.SheetChoices
	return out, nil
}

func bHasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// conflictSourceRank orders proposal sources by precedence.
var conflictSourceRank = map[string]int{"template": 0, "synonym": 1, "canonical": 2, "dictionary": 3, "records_dictionary": 4, "suggestion": 5}

// conflictPreference lists, for fields that registers often carry under
// several headers at once, the headers in the order that names the field
// most directly (live regression PG-L04: "Location" with "Site", "Total paid
// days" with "Pay days").
var conflictPreference = map[string][]string{
	"location_name": {"location name", "work location", "location", "branch name", "branch", "establishment name", "establishment",
		"name of the establishment", "unit name", "unit", "plant name", "plant", "factory", "office location", "office", "site name", "site",
		"work site", "project site", "client site", "project"},
	"days_payable": {"days payable", "total payable days", "total paid days", "no of payable days", "no of paid days", "payable days",
		"paid days", "net paid days", "net payable days", "salary days", "days paid", "pay days", "paydays"},
}

const conflictReason = "it names the field most directly or has the stronger source"

// conflictKeeper picks the one proposal of a collision to keep: for the
// fields in conflictPreference the header that names the field most
// directly, otherwise the one with a strictly better source; -1 keeps the
// collision for the user.
func conflictKeeper(target string, props []mapProposal, idx []int) int {
	pos := func(i int) int {
		for n, l := range conflictPreference[target] {
			if mapLabel(props[i].Header) == l {
				return n
			}
		}
		return 1 << 20
	}
	if k := conflictUnique(idx, pos); k >= 0 && pos(k) < 1<<20 {
		return k
	}
	return conflictUnique(idx, func(i int) int { return conflictSourceRank[props[i].Source] })
}

// conflictUnique is the index with the strictly lowest score, or -1 on a tie.
func conflictUnique(idx []int, score func(int) int) int {
	best, tie := -1, false
	for _, i := range idx {
		switch {
		case best < 0 || score(i) < score(best):
			best, tie = i, false
		case score(i) == score(best):
			tie = true
		}
	}
	if tie {
		return -1
	}
	return best
}

// ---------- convert ----------

type convertReq struct {
	Mappings        map[string]string       `json:"mappings"` // source header → target ("" = unused)
	Defaults        map[string]string       `json:"defaults"` // period, location_name for every row
	Transforms      map[string]MapTransform `json:"transforms"`
	Name            string                  `json:"name"`
	TemplateID      string                  `json:"template_id"`
	TemplateVersion int                     `json:"template_version"`
	DryRun          bool                    `json:"dry_run"`
}

// mapFile is one staged file with its validated mapping.
type mapFile struct {
	ms         MappingSession
	colOf      map[string]int    // target → source column
	sumOf      map[string][]int  // target → further columns added to colOf's (summable targets)
	derived    []string          // targets computed, not read (PG-L12)
	traces     []string          // how each derived target is computed
	attCodes   map[string]string // attendance code table (PG-L13)
	srcOf      map[string]string // target → source header (or "default …")
	defaults   map[string]string
	transforms map[string]MapTransform
	headers    map[string]int
	unused     map[string]bool // headers explicitly left unused (learned as "ignore")
}

// fileMapping validates a mapping against a staged file. strict adds the
// per-file required fields of a single-file conversion.
func (s *Server) fileMapping(ms MappingSession, req convertReq, batch bool) (mapFile, []uploadError) {
	fm := mapFile{ms: ms, attCodes: s.attendanceCodes(ms.OrgID), colOf: map[string]int{}, sumOf: map[string][]int{}, srcOf: map[string]string{}, defaults: map[string]string{}, transforms: map[string]MapTransform{}, headers: map[string]int{}, unused: map[string]bool{}}
	for i, h := range ms.Headers {
		fm.headers[h] = i
	}
	sheet := ms.Sheet
	if batch {
		sheet = ms.Filename + " › " + ms.Sheet
	}
	var errs []uploadError
	add := func(col, msg string) {
		errs = append(errs, uploadError{Sheet: sheet, Row: ms.HeaderRow, Column: col, Message: msg})
	}
	for _, h := range sortedKeys(req.Mappings) {
		t := req.Mappings[h]
		i, ok := fm.headers[h]
		if !ok {
			add(h, "no such column in the file")
			continue
		}
		if t == "" {
			fm.unused[h] = true
			continue
		}
		if _, ok := targetIndex[t]; !ok {
			add(h, "unknown field "+t)
			continue
		}
		if prev, dup := fm.srcOf[t]; dup {
			if !summableTargets[t] {
				add(h, "duplicate target "+t+" (also "+prev+")")
				continue
			}
			fm.sumOf[t] = append(fm.sumOf[t], i)
			fm.srcOf[t] = prev + " + " + h
			continue
		}
		fm.colOf[t], fm.srcOf[t] = i, h
	}
	for t, tr := range req.Transforms {
		if _, ok := fm.colOf[t]; !ok {
			add(t, "a transform is set for a field that is not mapped")
			continue
		}
		if len(fm.sumOf[t]) > 0 {
			add(fm.srcOf[t], "a field added from several columns cannot have a transform")
			continue
		}
		if err := validTransform(tr, fm.headers); err != nil {
			add(fm.srcOf[t], err.Error())
			continue
		}
		fm.transforms[t] = tr
	}
	for k, v := range req.Defaults {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		switch k {
		case "period":
			if !validPeriod(v) {
				add("period", "the default period must be YYYY-MM")
				continue
			}
		case "location_name":
		default:
			add(k, "defaults may set period and location_name only")
			continue
		}
		if _, mapped := fm.colOf[k]; mapped {
			add(k, k+" is mapped to a column; remove the default or the mapping")
			continue
		}
		fm.defaults[k] = v
		fm.srcOf[k] = "default " + k
	}
	if tr := fm.deriveTotalDeductions(); tr != "" { // PG-L12
		fm.traces = append(fm.traces, tr)
	}
	need := []string{"employee_code", "name", "gross", "total_deductions", "net_paid", "period", "location_name"}
	if batch {
		// per file: the key; the rest is checked when the files are combined
		need = []string{"employee_code"}
		if fm.maps("Monthly", "Attendance", "Accidents") {
			need = append(need, "period", "location_name")
		} else if fm.maps("Employees") {
			need = append(need, "location_name")
		}
	}
	for _, k := range need {
		if _, ok := fm.colOf[k]; !ok && fm.defaults[k] == "" {
			add(k, "required field is not mapped to any column"+map[bool]string{true: " (or set a default for every row)", false: ""}[k == "period" || k == "location_name"])
		}
	}
	sort.SliceStable(errs, func(i, j int) bool { return errs[i].Column < errs[j].Column })
	return fm, errs
}

// maps reports whether the file maps a non-key target of one of the sheets.
func (fm mapFile) maps(sheets ...string) bool {
	for t := range fm.colOf {
		mt := targetIndex[t]
		if !keyTargets[t] && contains(sheets, mt.Sheet) {
			return true
		}
	}
	return false
}

// value is the transformed cell of target t in a row.
func (fm mapFile) value(row []mapCell, t string) (xcell, string) {
	i, ok := fm.colOf[t]
	if !ok {
		return xcell{V: fm.defaults[t]}, ""
	}
	if extra := fm.sumOf[t]; len(extra) > 0 {
		return mapSumCells(row, append([]int{i}, extra...))
	}
	c := row[i]
	x := xcell{V: c.V, Numeric: c.N, Formula: c.F, Error: c.E}
	tr, has := fm.transforms[t]
	if !has && targetIndex[t].Sheet == "Attendance" && !c.F && !c.E { // PG-L13: the organisation's code table
		x.V = mapAttendanceCode(x.V, fm.attCodes)
		return x, ""
	}
	if !has || c.F || c.E {
		return x, ""
	}
	if c.N && tr.Kind == "date" {
		if d, ok := excelSerialDate(c.V); ok {
			return xcell{V: d}, ""
		}
	}
	v, msg := tr.apply(c.V, row, fm.headers)
	return xcell{V: v}, msg
}

type mapCellOrigin struct {
	sheet, header string
	row           int
}

type mapRowOrigin struct {
	first mapCellOrigin
	cols  map[string]mapCellOrigin
}

func (s *Server) handleMappingConvert(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if !a.can("source.write") {
		return errForbidden("source.write")
	}
	var req convertReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	ms, e := s.mappingSessionFor(a, p["id"])
	if e != nil {
		return e
	}
	fm, errs := s.fileMapping(ms, req, false)
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_mapping", Msg: itoa(len(errs)) + " mapping problem(s); nothing was saved",
			Extra: map[string]any{"errors": errs}}
	}
	return s.convertFiles(w, a, []mapFile{fm}, req.Name, req.TemplateID, req.TemplateVersion, req.DryRun, "")
}

// convertFiles rebuilds the files as the template's sheets, parses them
// with the upload parser and (unless dryRun) stores the dataset.
func (s *Server) convertFiles(w http.ResponseWriter, a *authCtx, files []mapFile, name, templateID string, templateVersion int, dryRun bool, provNote string) *apiError {
	raw, origins, berrs := buildCanonical(files)
	existing, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var errs []uploadError
	var pu *parsedUpload
	if len(berrs) == 0 {
		pu, errs = parseUpload(raw, existing, "mapped;sha256="+files[0].ms.SHA256, false)
		if len(errs) == 0 && len(pu.newLocs) > 0 {
			errs = append(errs, uploadError{Sheet: "Monthly", Column: "location_name", Message: "unknown location"})
		}
	}
	multi := len(files) > 1
	for i := range errs {
		x := &errs[i]
		field := x.Column
		var co mapCellOrigin
		if o := origins[x.Sheet]; x.Row >= 2 && x.Row-2 < len(o) {
			co = o[x.Row-2].first
			if c, ok := o[x.Row-2].cols[field]; ok {
				co = c
			}
		} else {
			co = mapCellOrigin{sheet: files[0].ms.Sheet, row: x.Row}
			if multi {
				co.sheet = files[0].ms.Filename + " › " + files[0].ms.Sheet
			}
			for _, f := range files {
				for t, h := range f.srcOf {
					if targetIndex[t].sheetCol() == field && targetIndex[t].Sheet == x.Sheet {
						co.header = h
					}
				}
			}
		}
		if co.header == "" {
			co.header = field
		}
		x.Message = x.Message + " (field " + field + ")"
		x.Sheet, x.Row, x.Column = co.sheet, co.row, co.header
	}
	errs = append(berrs, errs...)
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_upload", Msg: "the mapped file has " + itoa(len(errs)) + " problem(s); nothing was saved",
			Extra: map[string]any{"errors": errs}}
	}
	if a.scoped() {
		for _, m := range pu.months {
			if !a.inScope(m.LocationID) {
				return errOutOfScope
			}
		}
	}
	rows := 0
	for _, f := range files {
		rows += len(f.ms.Cells)
	}
	summary := map[string]any{"employees": len(pu.employees), "month_records": len(pu.months), "periods": sortedPeriods(pu.months), "rows": rows, "files": len(files)}
	sums := mapSumTrace(files)
	summary["sums"] = sums
	var derived []string
	for _, f := range files {
		derived = append(derived, f.traces...)
	}
	summary["derived"] = append([]string{}, derived...)
	if dryRun {
		writeJSON(w, http.StatusOK, map[string]any{"valid": true, "summary": summary})
		return nil
	}
	ms := files[0].ms
	name, _ = cleanText(name, 160)
	if name == "" {
		name, _ = cleanText(strings.TrimSuffix(ms.Filename, filepath.Ext(ms.Filename)), 160)
	}
	if name == "" {
		name = "Mapped dataset"
	}
	var fnames []string
	for _, f := range files {
		fnames = append(fnames, f.ms.Filename+" ("+f.ms.Sheet+")")
	}
	prov := "mapped from " + strings.Join(fnames, ", ") + " with manual decisions"
	if provNote != "" {
		prov += "; " + provNote
	}
	tplVer := 0
	if templateID != "" {
		if t, err := s.scopedTemplate(a, templateID); err == nil {
			ver := templateVersion
			if ver == 0 {
				ver = t.Versions[len(t.Versions)-1].Version
			}
			tplVer = ver
			prov = "mapped from " + strings.Join(fnames, ", ") + " with mapping template “" + t.Name + "” v" + strconv.Itoa(ver)
			now := s.now()
			t.LastUsedAt = &now
			_ = s.repo.PutMappingTemplate(t)
		}
	}
	src := ms.SHA256
	if multi {
		var hs []string
		for _, f := range files {
			hs = append(hs, f.ms.SHA256)
		}
		src = bHashParts(append([]string{"mapped-batch-v1"}, hs...)...)
	}
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: a.Org.ID, Name: name, Origin: "upload", Periods: sortedPeriods(pu.months),
		Employees: pu.employees, Months: pu.months, SourceHash: "sha256:" + src, CreatedAt: s.now(), Provenance: prov + mapSumNote(sums) + mapDerivedNote(derived),
		MappedFields: filesMappedFields(files)}
	if err := s.repo.PutDataset(ds); err != nil {
		return repoErr(err)
	}
	learned := s.learnFromFiles(a, files) // before the staged cells are released
	// R08.06: paid components nobody has classified raise a prepared
	// classification request; the dataset is stored either way.
	classReq := ""
	if rq, err := s.raiseClassificationRequest(a, ds, ""); err == nil && rq != nil {
		classReq = rq.ID
	}
	for _, f := range files {
		x := f.ms
		x.DatasetID = ds.ID
		if tplVer > 0 {
			x.TemplateID, x.TemplateVersion = templateID, tplVer
		}
		x.Cells, x.Raw = nil, nil // the client cells are no longer needed
		_ = s.repo.PutMappingSession(x)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"dataset": summarise(ds), "summary": summary, "learned": learnedSummary(learned), "classification_request_id": classReq})
	return nil
}

// buildCanonical rebuilds the client files as the Records template's
// Employees, Monthly, Attendance and Accidents sheets. Rows of the same
// employee (Employees) or employee-location-period (Monthly, Attendance)
// from several files are merged; a conflicting value is an error.
func buildCanonical(files []mapFile) (map[string]rawSheet, map[string][]mapRowOrigin, []uploadError) {
	sheets := []string{"Employees", "Monthly", "Attendance", "Accidents"}
	cols := map[string][]string{}
	for _, t := range mappingTargets() {
		used := false
		for _, f := range files {
			_, m := f.colOf[t.ID]
			if m || f.defaults[t.ID] != "" {
				used = true
			}
		}
		if keyTargets[t.ID] {
			continue
		}
		if used {
			cols[t.Sheet] = append(cols[t.Sheet], t.ID)
		}
	}
	keyCols := map[string][]string{"Employees": {"employee_code", "location_name"}, "Monthly": {"employee_code", "location_name", "period"},
		"Attendance": {"employee_code", "location_name", "period"}, "Accidents": {"employee_code", "location_name", "period"}}
	type built struct {
		rows    []map[string]xcell
		origins []mapRowOrigin
		index   map[string]int
	}
	out := map[string]*built{}
	for _, sh := range sheets {
		out[sh] = &built{index: map[string]int{}}
	}
	var errs []uploadError
	for _, f := range files {
		multi := len(files) > 1
		sheetLabel := f.ms.Sheet
		if multi {
			sheetLabel = f.ms.Filename + " › " + f.ms.Sheet
		}
		for ri, row := range f.ms.Cells {
			srcRow := f.ms.HeaderRow + ri + 1
			vals := map[string]xcell{}
			for t := range targetIndex {
				if _, m := f.colOf[t]; !m && f.defaults[t] == "" {
					continue
				}
				x, msg := f.value(row, t)
				if msg != "" {
					errs = append(errs, uploadError{Sheet: sheetLabel, Row: srcRow, Column: f.srcOf[t], Message: msg})
					continue
				}
				vals[t] = x
			}
			for _, sh := range sheets {
				if !f.maps(sh) {
					continue
				}
				b := out[sh]
				rec := map[string]xcell{}
				for _, k := range keyCols[sh] {
					rec[k] = vals[k]
				}
				orig := mapRowOrigin{first: mapCellOrigin{sheet: sheetLabel, row: srcRow, header: f.srcOf["employee_code"]}, cols: map[string]mapCellOrigin{}}
				for _, k := range keyCols[sh] {
					orig.cols[k] = mapCellOrigin{sheet: sheetLabel, row: srcRow, header: f.srcOf[k]}
				}
				for _, t := range cols[sh] {
					if x, ok := vals[t]; ok {
						rec[targetIndex[t].sheetCol()] = x
						orig.cols[targetIndex[t].sheetCol()] = mapCellOrigin{sheet: sheetLabel, row: srcRow, header: f.srcOf[t]}
					}
				}
				if strings.TrimSpace(rec["employee_code"].V) == "" {
					continue
				}
				key := ""
				switch sh {
				case "Employees":
					key = strings.TrimSpace(rec["employee_code"].V)
				case "Monthly", "Attendance":
					key = strings.TrimSpace(rec["employee_code"].V) + "|" + strings.ToLower(strings.TrimSpace(rec["location_name"].V)) + "|" + strings.TrimSpace(rec["period"].V)
				}
				if i, ok := b.index[key]; ok && key != "" {
					prev := b.rows[i]
					for c, x := range rec {
						if strings.TrimSpace(x.V) == "" {
							continue
						}
						if p, has := prev[c]; !has || strings.TrimSpace(p.V) == "" {
							prev[c] = x
							b.origins[i].cols[c] = orig.cols[c]
						} else if sh != "Employees" && strings.TrimSpace(p.V) != strings.TrimSpace(x.V) && !(p.Numeric || x.Numeric) {
							po := b.origins[i].cols[c]
							errs = append(errs, uploadError{Sheet: sheetLabel, Row: srcRow, Column: orig.cols[c].header,
								Message: fmt.Sprintf("%s %q conflicts with %q in %s row %d", c, x.V, p.V, po.sheet, po.row)})
						}
					}
					continue
				}
				if key != "" {
					b.index[key] = len(b.rows)
				}
				b.rows = append(b.rows, rec)
				b.origins = append(b.origins, orig)
			}
		}
	}
	raw := map[string]rawSheet{}
	origins := map[string][]mapRowOrigin{}
	for _, sh := range sheets {
		b := out[sh]
		if len(b.rows) == 0 && sh != "Employees" && sh != "Monthly" {
			continue
		}
		hdr := append([]string{}, keyCols[sh]...)
		for _, t := range cols[sh] {
			hdr = append(hdr, targetIndex[t].sheetCol())
		}
		if sh == "Employees" {
			hdr = []string{"employee_code", "location_name"}
			for _, t := range cols[sh] {
				hdr = append(hdr, t)
			}
		}
		rows := [][]xcell{make([]xcell, len(hdr))}
		for i, h := range hdr {
			rows[0][i] = xcell{V: h}
		}
		for _, rec := range b.rows {
			r := make([]xcell, len(hdr))
			for i, h := range hdr {
				r[i] = rec[h]
			}
			rows = append(rows, r)
		}
		raw[sh] = rawSheet{name: sh, rows: rows}
		origins[sh] = b.origins
	}
	return raw, origins, errs
}

// ---------- templates ----------

func cleanMappings(in map[string]string) (map[string]string, *apiError) {
	if len(in) == 0 || len(in) > 4096 { // the widest sheet any organisation may be allowed (uploads.max_columns range)
		return nil, errf(http.StatusBadRequest, "invalid_mappings", "mappings must list between 1 and %d columns", 4096)
	}
	out := map[string]string{}
	used := map[string]string{}
	for h, t := range in {
		k := mapLabel(h)
		if k == "" || len(k) > 120 {
			return nil, errf(http.StatusBadRequest, "invalid_mappings", "a column header is empty or too long")
		}
		if t != "" {
			if _, ok := targetIndex[t]; !ok {
				return nil, errf(http.StatusBadRequest, "invalid_mappings", "unknown field %q", t)
			}
			if prev, dup := used[t]; dup && prev != k && !summableTargets[t] {
				return nil, errf(http.StatusBadRequest, "invalid_mappings", "%s is mapped from two columns (%s, %s)", t, prev, k)
			}
			used[t] = k
		}
		out[k] = t
	}
	return out, nil
}

type templateReq struct {
	Name            string                  `json:"name"`
	Mappings        map[string]string       `json:"mappings"`
	Defaults        map[string]string       `json:"defaults"`
	Transforms      map[string]MapTransform `json:"transforms"`
	EffectiveFrom   string                  `json:"effective_from"`
	SourceFile      string                  `json:"source_file"`
	SourceSheet     string                  `json:"source_sheet"`
	HeaderRow       int                     `json:"header_row"`
	Columns         []string                `json:"columns"` // every source header in order (drift)
	Note            string                  `json:"note"`
	ExpectedVersion int                     `json:"expected_version"`
	Confirm         bool                    `json:"confirm"`
}

func (s *Server) newVersion(a *authCtx, req templateReq, n int) (MappingVersion, *apiError) {
	m, e := cleanMappings(req.Mappings)
	if e != nil {
		return MappingVersion{}, e
	}
	note, ok := cleanNote(req.Note, 500)
	if !ok {
		return MappingVersion{}, errf(http.StatusBadRequest, "invalid_note", "note must be at most 500 characters")
	}
	if req.EffectiveFrom != "" && !validPeriod(req.EffectiveFrom) {
		return MappingVersion{}, errf(http.StatusBadRequest, "invalid_effective_from", "effective_from must be YYYY-MM")
	}
	defs := map[string]string{}
	for k, v := range req.Defaults {
		if (k == "period" && validPeriod(v)) || (k == "location_name" && v != "" && len(v) <= 160) {
			defs[k] = v
		}
	}
	mapped := map[string]bool{}
	for _, t := range m {
		mapped[t] = true
	}
	trs := map[string]MapTransform{}
	hdrs := map[string]int{}
	for h := range m {
		hdrs[h] = 0
	}
	for t, tr := range req.Transforms {
		if !mapped[t] {
			return MappingVersion{}, errf(http.StatusBadRequest, "invalid_transform", "transform for %s, which is not mapped", t)
		}
		w := tr
		w.With = strings.TrimSpace(tr.With)
		h2 := map[string]int{w.With: 0}
		if w.With == "" {
			h2 = hdrs
		}
		if err := validTransform(w, h2); err != nil {
			return MappingVersion{}, errf(http.StatusBadRequest, "invalid_transform", "%s: %v", t, err)
		}
		trs[t] = w
	}
	var headers []string
	for h := range req.Mappings {
		headers = append(headers, h)
	}
	sort.Strings(headers)
	sf, _ := cleanText(req.SourceFile, 160)
	ss, _ := cleanText(req.SourceSheet, 80)
	return MappingVersion{Version: n, Mappings: m, Headers: headers, Defaults: defs, SavedBy: a.User.ID, SavedAt: s.now(), Note: note,
		Transforms: trs, EffectiveFrom: req.EffectiveFrom, SourceFile: sf, SourceSheet: ss, HeaderRow: max(0, min(req.HeaderRow, mapHeaderScan)), Columns: mapCleanColumns(req.Columns)}, nil
}

func (s *Server) templateView(t MappingTemplate, full bool, names map[string]string) map[string]any {
	cur := t.Versions[len(t.Versions)-1]
	mapped := 0
	for _, x := range cur.Mappings {
		if x != "" {
			mapped++
		}
	}
	v := map[string]any{"id": t.ID, "name": t.Name, "version": cur.Version, "versions_count": len(t.Versions), "created_by_name": names[t.CreatedBy],
		"created_at": t.CreatedAt, "last_used_at": t.LastUsedAt, "saved_at": cur.SavedAt, "saved_by_name": names[cur.SavedBy], "columns": len(cur.Mappings),
		"mapped": mapped, "scope": "organisation (private)", "effective_from": cur.EffectiveFrom, "approved": cur.ApprovedAt != nil,
		"approved_at": cur.ApprovedAt, "approved_by_name": names[cur.ApprovedBy], "gate": versionGate(cur)}
	if full {
		vs := []map[string]any{}
		for i := len(t.Versions) - 1; i >= 0; i-- {
			x := t.Versions[i]
			vs = append(vs, map[string]any{"version": x.Version, "mappings": x.Mappings, "defaults": x.Defaults, "saved_at": x.SavedAt,
				"saved_by_name": names[x.SavedBy], "note": x.Note, "transforms": x.Transforms, "effective_from": x.EffectiveFrom,
				"source_file": x.SourceFile, "source_sheet": x.SourceSheet, "header_row": x.HeaderRow, "approved_at": x.ApprovedAt, "approved_by_name": names[x.ApprovedBy]})
		}
		v["versions"] = vs
		v["mappings"], v["defaults"], v["transforms"] = cur.Mappings, cur.Defaults, cur.Transforms
	}
	return v
}

func (s *Server) handleListMappingTemplates(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	off, lim, pe := reviewPage(r)
	if pe != nil {
		return pe
	}
	list, err := s.visibleTemplates(a)
	if err != nil {
		return repoErr(err)
	}
	list, page := reviewSlice(list, off, lim)
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	for _, t := range list {
		out = append(out, s.templateView(t, false, names))
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": out, "page": page})
	return nil
}

func (s *Server) handleCreateMappingTemplate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req templateReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	name, ok := cleanText(req.Name, 120)
	if !ok || name == "" {
		return errf(http.StatusBadRequest, "invalid_name", "a template needs a name of at most 120 characters")
	}
	v, e := s.newVersion(a, req, 1)
	if e != nil {
		return e
	}
	t := MappingTemplate{ID: newID("mpt_"), OrgID: a.Org.ID, EntityID: s.clientScope(a), Name: name, Versions: []MappingVersion{v}, Current: 1, CreatedBy: a.User.ID, CreatedAt: s.now()}
	if err := s.repo.PutMappingTemplate(t); err != nil {
		if err == ErrConflict {
			return errf(http.StatusConflict, "name_taken", "a mapping template named %q already exists; replace it or choose another name", name)
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, s.templateView(t, true, s.memberNames(a.Org.ID)))
	return nil
}

func (s *Server) handleGetMappingTemplate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	t, err := s.scopedTemplate(a, p["id"])
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.templateView(t, true, s.memberNames(a.Org.ID)))
	return nil
}

const maxTemplateVersions = 50

func (s *Server) appendVersion(a *authCtx, id string, expected int, build func(t MappingTemplate) (MappingVersion, *apiError)) (MappingTemplate, *apiError) {
	t, err := s.scopedTemplate(a, id)
	if err != nil {
		return t, repoErr(err)
	}
	cur := t.Versions[len(t.Versions)-1].Version
	if expected != cur {
		return t, &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "the template changed since you opened it (now v" + strconv.Itoa(cur) + "); review and try again",
			Extra: map[string]any{"current_version": cur}}
	}
	if len(t.Versions) >= maxTemplateVersions {
		return t, errf(http.StatusConflict, "too_many_versions", "this template has %d versions; save a new template instead", maxTemplateVersions)
	}
	v, e := build(t)
	if e != nil {
		return t, e
	}
	t.Versions = append(append([]MappingVersion(nil), t.Versions...), v)
	t.Current = v.Version
	if err := s.repo.PutMappingTemplate(t); err != nil {
		return t, repoErr(err)
	}
	return t, nil
}

func (s *Server) handleReplaceMappingTemplate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req templateReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if !req.Confirm {
		return errf(http.StatusPreconditionRequired, "confirm_required", "replacing a template saves a new version; confirm to continue")
	}
	t, e := s.appendVersion(a, p["id"], req.ExpectedVersion, func(t MappingTemplate) (MappingVersion, *apiError) {
		return s.newVersion(a, req, t.Versions[len(t.Versions)-1].Version+1)
	})
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.templateView(t, true, s.memberNames(a.Org.ID)))
	return nil
}

func (s *Server) handleRestoreMappingTemplate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Version         int    `json:"version"`
		ExpectedVersion int    `json:"expected_version"`
		Note            string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	t, e := s.appendVersion(a, p["id"], req.ExpectedVersion, func(t MappingTemplate) (MappingVersion, *apiError) {
		for _, v := range t.Versions {
			if v.Version == req.Version {
				note, _ := cleanNote(req.Note, 400)
				nv := v
				nv.Mappings, nv.Defaults = bCloneMap(v.Mappings), bCloneMap(v.Defaults)
				nv.Version, nv.SavedBy, nv.SavedAt = t.Versions[len(t.Versions)-1].Version+1, a.User.ID, s.now()
				nv.Note = strings.TrimSpace("Restored from v" + strconv.Itoa(v.Version) + ". " + note)
				return nv, nil
			}
		}
		return MappingVersion{}, errf(http.StatusNotFound, "not_found", "version %d not found", req.Version)
	})
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.templateView(t, true, s.memberNames(a.Org.ID)))
	return nil
}

func (s *Server) handleCompareMappingTemplate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	t, err := s.scopedTemplate(a, p["id"])
	if err != nil {
		return repoErr(err)
	}
	find := func(q string) (MappingVersion, bool) {
		n, err := strconv.Atoi(q)
		if err != nil {
			return MappingVersion{}, false
		}
		for _, v := range t.Versions {
			if v.Version == n {
				return v, true
			}
		}
		return MappingVersion{}, false
	}
	from, ok1 := find(r.URL.Query().Get("from"))
	to, ok2 := find(r.URL.Query().Get("to"))
	if !ok1 || !ok2 {
		return errf(http.StatusBadRequest, "invalid_versions", "from and to must be existing version numbers")
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from.Version, "to": to.Version, "changes": diffMappings(from.Mappings, to.Mappings)})
	return nil
}

func diffMappings(a, b map[string]string) []map[string]string {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	out := []map[string]string{}
	for _, k := range sortedKeys(keys) {
		x, inA := a[k]
		y, inB := b[k]
		switch {
		case inA && !inB:
			out = append(out, map[string]string{"column": k, "change": "removed", "from": x})
		case !inA && inB:
			out = append(out, map[string]string{"column": k, "change": "added", "to": y})
		case x != y:
			out = append(out, map[string]string{"column": k, "change": "changed", "from": x, "to": y})
		}
	}
	return out
}

// visibleTemplates are the templates of the caller's scope (R06.08): the
// organisation's own plus, for a consultant in a client, that client's;
// other clients' templates are never listed or matched.
func (s *Server) visibleTemplates(a *authCtx) ([]MappingTemplate, error) {
	list, err := s.repo.ListMappingTemplates(a.Org.ID)
	if err != nil {
		return nil, fmt.Errorf("list mapping templates: %w", err)
	}
	scope := s.clientScope(a)
	out := make([]MappingTemplate, 0, len(list))
	for _, t := range list {
		if t.EntityID == "" || t.EntityID == scope {
			out = append(out, t)
		}
	}
	// A client's template is offered before an organisation-wide one.
	sort.SliceStable(out, func(i, j int) bool { return out[i].EntityID != "" && out[j].EntityID == "" })
	return out, nil
}

// scopedTemplate is one template of the caller's scope; another client's
// template is not found.
func (s *Server) scopedTemplate(a *authCtx, id string) (MappingTemplate, error) {
	t, err := s.repo.MappingTemplate(a.Org.ID, id)
	if err != nil {
		return t, err
	}
	if t.EntityID != "" && t.EntityID != s.clientScope(a) {
		return MappingTemplate{}, ErrNotFound
	}
	return t, nil
}

func (s *Server) handleDeleteMappingTemplate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if _, err := s.scopedTemplate(a, p["id"]); err != nil {
		return repoErr(err)
	}
	if err := s.repo.DeleteMappingTemplate(a.Org.ID, p["id"]); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p["id"], "deleted": true})
	return nil
}

// ---------- synonyms ----------

func (s *Server) synonymView(x Synonym, names map[string]string) map[string]any {
	origin, scope := "manual", "organisation (private)"
	if x.Origin != "" {
		origin = x.Origin
	}
	if x.EntityID != "" {
		scope = "client (private)"
	}
	return map[string]any{"id": x.ID, "label": x.Label, "target": x.Target, "created_by_name": names[x.CreatedBy], "created_at": x.CreatedAt,
		"sharing": x.Sharing, "submitted_at": x.SubmittedAt, "submitted_by_name": names[x.SubmittedBy], "scope": scope, "entity_id": x.EntityID,
		"origin": origin, "ignore": x.Ignore, "status": x.Status, "candidates": x.Candidates, "confirmations": x.Confirmations,
		"confidence": x.Confidence, "provenance": x.Provenance, "last_confirmed_by_name": names[x.LastConfirmedBy],
		"last_confirmed_at": x.LastConfirmedAt, "history": synonymHistoryView(x, names)}
}

func (s *Server) handleListSynonyms(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	off, lim, pe := reviewPage(r)
	if pe != nil {
		return pe
	}
	all, err := s.repo.ListSynonyms(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	origin, scope := r.URL.Query().Get("origin"), s.synonymScope(a)
	list := []Synonym{}
	for _, x := range all {
		if x.EntityID != "" && x.EntityID != scope || origin == "learned" && x.Origin != "learned" || origin == "manual" && x.Origin != "" {
			continue
		}
		list = append(list, x)
	}
	list, page := reviewSlice(list, off, lim)
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	for _, x := range list {
		out = append(out, s.synonymView(x, names))
	}
	writeJSON(w, http.StatusOK, map[string]any{"synonyms": out, "page": page,
		"note": "Synonyms stay inside this organisation. Sharing one with every organisation needs governed review; no client values or personal details are shared."})
	return nil
}

func (s *Server) handleCreateSynonym(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Label  string `json:"label"`
		Target string `json:"target"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	label := mapLabel(req.Label)
	if label == "" || len(label) > 120 {
		return errf(http.StatusBadRequest, "invalid_label", "a synonym needs a header label of at most 120 characters")
	}
	if _, ok := targetIndex[req.Target]; !ok {
		return errf(http.StatusBadRequest, "invalid_target", "unknown field %q", req.Target)
	}
	if amb, _ := ambiguousHeader(label); amb != "" {
		return errf(http.StatusUnprocessableEntity, "ambiguous_label", "“%s” is ambiguous and cannot be a synonym: %s", label, amb)
	}
	x := Synonym{ID: newID("syn_"), OrgID: a.Org.ID, Label: label, Target: req.Target, CreatedBy: a.User.ID, CreatedAt: s.now(), Sharing: "private",
		EntityID: s.synonymScope(a)}
	if err := s.repo.PutSynonym(x); err != nil {
		if err == ErrConflict {
			return errf(http.StatusConflict, "synonym_exists", "a synonym for “%s” already exists; delete it first to change its field", label)
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, s.synonymView(x, s.memberNames(a.Org.ID)))
	return nil
}

func (s *Server) handleDeleteSynonym(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if err := s.repo.DeleteSynonym(a.Org.ID, p["id"]); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p["id"], "deleted": true})
	return nil
}

func (s *Server) handleSubmitSynonym(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	list, err := s.repo.ListSynonyms(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	for _, x := range list {
		if x.ID != p["id"] {
			continue
		}
		if x.Sharing == "submitted_for_review" {
			return errf(http.StatusConflict, "already_submitted", "this synonym is already submitted for review")
		}
		now := s.now()
		x.Sharing, x.SubmittedAt, x.SubmittedBy = "submitted_for_review", &now, a.User.ID
		if err := s.repo.PutSynonym(x); err != nil {
			return repoErr(err)
		}
		v := s.synonymView(x, s.memberNames(a.Org.ID))
		v["review_note"] = "Submitted for governed review. It stays private to this organisation until a platform reviewer publishes it; only the header label and field are shared, never values."
		writeJSON(w, http.StatusOK, v)
		return nil
	}
	return errNotFoundAPI
}

func (s *Server) handleMappingFields(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"fields": mappingTargets(),
		"note": "Records fields from the input template. Mapping a component to a field never decides its statutory treatment."})
	return nil
}
