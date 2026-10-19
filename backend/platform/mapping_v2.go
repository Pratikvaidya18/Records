package platform

// RUN05 Map fields and review overrides, RUN06 Input templates and synonyms.
//
// "Map your own file": any XLSX/CSV is staged (POST /mapping/uploads), its
// columns listed with sample values, and every column gets a proposal from
// one of four distinct sources, in precedence order:
//
//	template   a saved client mapping template of this organisation
//	synonym    an organisation synonym (org-private)
//	canonical  the header is the canonical field name itself
//	suggestion the curated header dictionary (rule-based; never AI, never a
//	           legal classification: mapping "HRA" to earn_hra says nothing
//	           about its treatment under s.2(y))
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
}

// ---------- canonical targets ----------

type mapTarget struct {
	ID       string   `json:"id"` // input template column name
	Sheet    string   `json:"sheet"`
	Group    string   `json:"group"`
	Required bool     `json:"required"`
	Kind     string   `json:"kind"`
	Units    string   `json:"units,omitempty"`
	Help     string   `json:"help,omitempty"`
	Enum     []string `json:"enum,omitempty"`
	Example  string   `json:"example,omitempty"`
	Label    string   `json:"label"`
}

var keyTargets = map[string]bool{"employee_code": true, "location_name": true, "period": true}

func mappingTargets() []mapTarget {
	var out []mapTarget
	seen := map[string]bool{}
	for _, name := range []string{"Employees", "Monthly"} {
		sh, _ := sheetByName(name)
		for _, c := range sh.Cols {
			if seen[c.Name] {
				continue
			}
			seen[c.Name] = true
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
			}
			req := c.Req == "required"
			if name == "Employees" && c.Name != "employee_code" && c.Name != "name" && c.Name != "location_name" {
				req = false
			}
			out = append(out, mapTarget{ID: c.Name, Sheet: name, Group: group, Required: req, Kind: kindName(c), Units: c.Units, Help: c.Help,
				Enum: c.Enum, Example: c.Example, Label: label})
		}
	}
	return out
}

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
	maxMapRows    = 5000
	mappingTTL    = 24 * time.Hour
	maxSampleVals = 5
)

func (s *Server) handleMappingUpload(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !a.can("source.write") {
		return errForbidden("source.write")
	}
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
	if err != nil || len(data) > maxUploadBytes {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "file exceeds %d bytes", maxUploadBytes)
	}
	if len(data) == 0 {
		return errf(http.StatusBadRequest, "invalid_upload", "file is empty")
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	var order []string
	sheets := map[string][][]xcell{}
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		if ext == ".xlsm" || ext == ".xltm" {
			return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", errMacro.Error())
		}
		book, err := readXLSX(data)
		if err != nil {
			return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", err.Error())
		}
		order, sheets = book.Order, book.Sheets
	case ext == ".csv" || ext == ".txt":
		rs, err := csvToRaw(data)
		if err != nil {
			return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", err.Error())
		}
		order, sheets = []string{"CSV"}, map[string][][]xcell{"CSV": rs.rows}
	default:
		return errf(http.StatusUnsupportedMediaType, "unsupported_file", "upload an .xlsx workbook or a .csv file")
	}
	want := strings.TrimSpace(r.FormValue("sheet"))
	sheet := ""
	for _, n := range order {
		if want != "" && strings.EqualFold(n, want) {
			sheet = n
		}
	}
	if want != "" && sheet == "" {
		return errf(http.StatusBadRequest, "unknown_sheet", "the file has no sheet %q", want)
	}
	if sheet == "" {
		best := -1
		for _, n := range order {
			if strings.EqualFold(n, "README") {
				continue
			}
			if len(sheets[n]) > best {
				best, sheet = len(sheets[n]), n
			}
		}
	}
	rows := sheets[sheet]
	hdr := -1
	for i := 0; i < len(rows) && i < 10; i++ {
		n := 0
		for _, c := range rows[i] {
			if strings.TrimSpace(c.V) != "" {
				n++
			}
		}
		if n >= 2 {
			hdr = i
			break
		}
	}
	if hdr < 0 {
		return errf(http.StatusUnprocessableEntity, "no_header", "no header row was found in the first 10 rows of sheet %q", sheet)
	}
	var headers []string
	for _, c := range rows[hdr] {
		headers = append(headers, strings.TrimSpace(c.V))
	}
	for len(headers) > 0 && headers[len(headers)-1] == "" {
		headers = headers[:len(headers)-1]
	}
	seen := map[string]int{}
	for i, h := range headers {
		if h == "" {
			headers[i] = "Column " + colName(i)
		}
		k := strings.ToLower(headers[i])
		seen[k]++
		if seen[k] > 1 {
			headers[i] = headers[i] + " (" + strconv.Itoa(seen[k]) + ")"
		}
	}
	var data2 [][]mapCell
	for _, row := range rows[hdr+1:] {
		empty := true
		out := make([]mapCell, len(headers))
		for i := range headers {
			if i < len(row) {
				out[i] = mapCell{V: row[i].V, N: row[i].Numeric, F: row[i].Formula, E: row[i].Error}
				if strings.TrimSpace(row[i].V) != "" {
					empty = false
				}
			}
		}
		if empty {
			continue
		}
		if len(data2) >= maxMapRows {
			return errf(http.StatusUnprocessableEntity, "too_many_rows", "the sheet has more than %d data rows; split the file", maxMapRows)
		}
		data2 = append(data2, out)
	}
	if len(data2) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_rows", "sheet %q has a header but no data rows", sheet)
	}
	name, _ := cleanText(filepath.Base(fh.Filename), 160)
	now := s.now()
	ms := MappingSession{ID: newID("map_"), OrgID: a.Org.ID, Filename: name, SHA256: sha256Hex(data), Sheet: sheet, Sheets: order,
		Headers: headers, HeaderRow: hdr + 1, Cells: data2, CreatedBy: a.User.ID, CreatedAt: now, ExpiresAt: now.Add(mappingTTL)}
	if err := s.repo.PutMappingSession(ms); err != nil {
		return repoErr(err)
	}
	v, e := s.mappingView(a, ms, r.FormValue("template_id"))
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
	v, e := s.mappingView(a, ms, r.URL.Query().Get("template_id"))
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// proposal is the centre column of the mapping screen.
type proposal struct {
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
		t, err := s.repo.MappingTemplate(a.Org.ID, templateID)
		if err != nil {
			return nil, repoErr(err)
		}
		tpl = &t
		tv = &t.Versions[len(t.Versions)-1]
	}
	syns, _ := s.repo.ListSynonyms(a.Org.ID)
	synBy := map[string]Synonym{}
	for _, x := range syns {
		synBy[x.Label] = x
	}
	names := s.memberNames(a.Org.ID)
	canon := map[string]string{}
	for id, t := range targetIndex {
		canon[mapLabel(id)] = id
		canon[mapLabel(t.Label)] = id
	}
	props := make([]proposal, 0, len(ms.Headers))
	for i, h := range ms.Headers {
		p := proposal{Header: h, Index: i, Samples: []string{}, Source: "none", Status: "unresolved",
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
		switch {
		case tv != nil && hasKey(tv.Mappings, key):
			p.Target, p.Source, p.Confidence = tv.Mappings[key], "template", 0.97
			p.Status = "proposed"
			p.Rationale = "Saved mapping “" + tpl.Name + "” v" + strconv.Itoa(tv.Version) + " maps this column."
			if p.Target == "" {
				p.Status, p.Rationale = "unused", "Saved mapping “"+tpl.Name+"” leaves this column unused."
			}
		case synBy[key].ID != "":
			x := synBy[key]
			p.Target, p.Source, p.Confidence, p.Status, p.Synonym = x.Target, "synonym", 0.9, "proposed", x.ID
			p.Rationale = "Your organisation's synonym “" + x.Label + "” → " + x.Target + " (added by " + names[x.CreatedBy] + ")."
		case canon[key] != "" && amb == "":
			p.Target, p.Source, p.Confidence, p.Status = canon[key], "canonical", 0.95, "proposed"
			p.Rationale = "The header is the Records field name itself."
		case amb != "":
			p.Status, p.Rationale, p.Candidates, p.Confidence = "ambiguous", amb, cands, 0
			if key == "month" && periodLike == p.Filled && p.Filled > 0 {
				p.Target, p.Source, p.Status, p.Confidence = "period", "suggestion", "proposed", 0.6
				p.Rationale = "Every value looks like a wage month (YYYY-MM), so the dictionary suggests the wage period. Confirm it."
				p.Candidates = nil
			}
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
		for _, i := range idx {
			props[i].Status, props[i].Candidates = "conflict", []string{t}
			props[i].Rationale = "More than one column points to " + t + ". Choose the authoritative column; no collision is resolved automatically."
			props[i].Target, props[i].Confidence = "", 0
		}
	}
	// Template matches by header overlap, and the drift of an applied one.
	tpls, _ := s.repo.ListMappingTemplates(a.Org.ID)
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
	out := map[string]any{"id": ms.ID, "filename": ms.Filename, "sha256": ms.SHA256, "sheet": ms.Sheet, "sheets": ms.Sheets,
		"header_row": ms.HeaderRow, "row_count": len(ms.Cells), "columns": props, "expires_at": ms.ExpiresAt, "dataset_id": ms.DatasetID,
		"template_matches": matches, "targets": mappingTargets(),
		"precedence": []string{"template", "synonym", "canonical", "suggestion"},
		"note":       "Nothing is saved until you convert. Suggestions are rule-based and never decide statutory treatment."}
	if tpl != nil {
		var missing, added []string
		for k := range tv.Mappings {
			if !fileKeys[k] {
				missing = append(missing, k)
			}
		}
		for _, h := range ms.Headers {
			if !hasKey(tv.Mappings, mapLabel(h)) {
				added = append(added, h)
			}
		}
		sort.Strings(missing)
		if missing == nil {
			missing = []string{}
		}
		if added == nil {
			added = []string{}
		}
		out["template"] = map[string]any{"id": tpl.ID, "name": tpl.Name, "version": tv.Version, "defaults": tv.Defaults,
			"drift": map[string]any{"missing_in_file": missing, "new_in_file": added, "changed": len(missing)+len(added) > 0}}
	}
	return out, nil
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// ---------- convert ----------

type convertReq struct {
	Mappings        map[string]string `json:"mappings"` // source header → target ("" = unused)
	Defaults        map[string]string `json:"defaults"` // period, location_name for every row
	Name            string            `json:"name"`
	TemplateID      string            `json:"template_id"`
	TemplateVersion int               `json:"template_version"`
	DryRun          bool              `json:"dry_run"`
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
	colOf := map[string]int{}    // target → source column
	srcOf := map[string]string{} // target → source header (for errors)
	known := map[string]int{}
	for i, h := range ms.Headers {
		known[h] = i
	}
	var mapErrs []uploadError
	for h, t := range req.Mappings {
		i, ok := known[h]
		if !ok {
			mapErrs = append(mapErrs, uploadError{Sheet: ms.Sheet, Row: ms.HeaderRow, Column: h, Message: "no such column in the file"})
			continue
		}
		if t == "" {
			continue
		}
		if _, ok := targetIndex[t]; !ok {
			mapErrs = append(mapErrs, uploadError{Sheet: ms.Sheet, Row: ms.HeaderRow, Column: h, Message: "unknown field " + t})
			continue
		}
		if prev, dup := srcOf[t]; dup {
			mapErrs = append(mapErrs, uploadError{Sheet: ms.Sheet, Row: ms.HeaderRow, Column: h, Message: "duplicate target " + t + " (also " + prev + ")"})
			continue
		}
		colOf[t], srcOf[t] = i, h
	}
	defaults := map[string]string{}
	for k, v := range req.Defaults {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		switch k {
		case "period":
			if !validPeriod(v) {
				return errf(http.StatusBadRequest, "invalid_default", "the default period must be YYYY-MM")
			}
		case "location_name":
		default:
			return errf(http.StatusBadRequest, "invalid_default", "defaults may set period and location_name only")
		}
		if _, mapped := colOf[k]; mapped {
			return errf(http.StatusBadRequest, "invalid_default", "%s is mapped to a column; remove the default or the mapping", k)
		}
		defaults[k] = v
		srcOf[k] = "default " + k
	}
	for _, k := range []string{"employee_code", "name", "gross", "total_deductions", "net_paid", "period", "location_name"} {
		if _, ok := colOf[k]; !ok && defaults[k] == "" {
			mapErrs = append(mapErrs, uploadError{Sheet: ms.Sheet, Row: ms.HeaderRow, Column: k, Message: "required field is not mapped to any column" +
				map[bool]string{true: " (or set a default for every row)", false: ""}[k == "period" || k == "location_name"]})
		}
	}
	if len(mapErrs) > 0 {
		sort.SliceStable(mapErrs, func(i, j int) bool { return mapErrs[i].Column < mapErrs[j].Column })
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_mapping", Msg: itoa(len(mapErrs)) + " mapping problem(s); nothing was saved",
			Extra: map[string]any{"errors": mapErrs}}
	}
	raw, empRow := buildCanonicalSheets(ms, colOf, defaults)
	existing, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	pu, errs := parseUpload(raw, existing, "mapped:"+ms.Filename+";sha256="+ms.SHA256, false)
	if len(errs) == 0 && len(pu.newLocs) > 0 {
		errs = append(errs, uploadError{Sheet: "Monthly", Column: "location_name", Message: "unknown location"})
	}
	if len(errs) > 0 {
		// point every error at the client file
		for i := range errs {
			x := &errs[i]
			col := srcOf[x.Column]
			if col == "" {
				col = x.Column
			}
			row := x.Row
			if x.Sheet == "Employees" && row >= 2 && row-2 < len(empRow) {
				row = empRow[row-2]
			} else if x.Sheet == "Monthly" && row >= 2 {
				row = ms.HeaderRow + row - 1
			}
			x.Message = x.Message + " (field " + x.Column + ")"
			x.Sheet, x.Row, x.Column = ms.Sheet, row, col
		}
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
	summary := map[string]any{"employees": len(pu.employees), "month_records": len(pu.months), "periods": sortedPeriods(pu.months), "rows": len(ms.Cells)}
	if req.DryRun {
		writeJSON(w, http.StatusOK, map[string]any{"valid": true, "summary": summary})
		return nil
	}
	name, _ := cleanText(req.Name, 160)
	if name == "" {
		name, _ = cleanText(strings.TrimSuffix(ms.Filename, filepath.Ext(ms.Filename)), 160)
	}
	if name == "" {
		name = "Mapped dataset"
	}
	prov := "mapped from " + ms.Filename + " (" + ms.Sheet + ") with manual decisions"
	if req.TemplateID != "" {
		if t, err := s.repo.MappingTemplate(a.Org.ID, req.TemplateID); err == nil {
			ver := req.TemplateVersion
			if ver == 0 {
				ver = t.Versions[len(t.Versions)-1].Version
			}
			prov = "mapped from " + ms.Filename + " (" + ms.Sheet + ") with mapping template “" + t.Name + "” v" + strconv.Itoa(ver)
			now := s.now()
			t.LastUsedAt = &now
			_ = s.repo.PutMappingTemplate(t)
		}
	}
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: a.Org.ID, Name: name, Origin: "upload", Periods: sortedPeriods(pu.months),
		Employees: pu.employees, Months: pu.months, SourceHash: "sha256:" + ms.SHA256, CreatedAt: s.now(), Provenance: prov}
	if err := s.repo.PutDataset(ds); err != nil {
		return repoErr(err)
	}
	ms.DatasetID = ds.ID
	ms.Cells = nil // the client cells are no longer needed
	_ = s.repo.PutMappingSession(ms)
	out := summarise(ds)
	writeJSON(w, http.StatusCreated, map[string]any{"dataset": out, "summary": summary})
	return nil
}

// buildCanonicalSheets rebuilds the client sheet as the Records template's
// Employees and Monthly sheets. empRow[i] is the client row of the i-th
// Employees row (first occurrence of the employee code).
func buildCanonicalSheets(ms MappingSession, colOf map[string]int, defaults map[string]string) (map[string]rawSheet, []int) {
	var empCols, monCols []string
	for _, t := range mappingTargets() {
		_, mapped := colOf[t.ID]
		if !mapped && defaults[t.ID] == "" {
			continue
		}
		emp, _ := sheetByName("Employees")
		mon, _ := sheetByName("Monthly")
		if emp.col(t.ID) >= 0 {
			empCols = append(empCols, t.ID)
		}
		if mon.col(t.ID) >= 0 {
			monCols = append(monCols, t.ID)
		}
	}
	header := func(cols []string) []xcell {
		out := make([]xcell, len(cols))
		for i, c := range cols {
			out[i] = xcell{V: c}
		}
		return out
	}
	cell := func(row []mapCell, t string) xcell {
		if i, ok := colOf[t]; ok {
			c := row[i]
			return xcell{V: c.V, Numeric: c.N, Formula: c.F, Error: c.E}
		}
		return xcell{V: defaults[t]}
	}
	emp := [][]xcell{header(empCols)}
	mon := [][]xcell{header(monCols)}
	var empRow []int
	seen := map[string]bool{}
	for ri, row := range ms.Cells {
		code := strings.TrimSpace(cell(row, "employee_code").V)
		if code != "" && !seen[code] {
			seen[code] = true
			er := make([]xcell, len(empCols))
			for i, c := range empCols {
				er[i] = cell(row, c)
			}
			emp = append(emp, er)
			empRow = append(empRow, ms.HeaderRow+ri+1)
		}
		mr := make([]xcell, len(monCols))
		for i, c := range monCols {
			mr[i] = cell(row, c)
		}
		mon = append(mon, mr)
	}
	return map[string]rawSheet{"Employees": {name: "Employees", rows: emp}, "Monthly": {name: "Monthly", rows: mon}}, empRow
}

// ---------- templates ----------

func cleanMappings(in map[string]string) (map[string]string, *apiError) {
	if len(in) == 0 || len(in) > xlsxMaxCols {
		return nil, errf(http.StatusBadRequest, "invalid_mappings", "mappings must list between 1 and %d columns", xlsxMaxCols)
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
			if prev, dup := used[t]; dup && prev != k {
				return nil, errf(http.StatusBadRequest, "invalid_mappings", "%s is mapped from two columns (%s, %s)", t, prev, k)
			}
			used[t] = k
		}
		out[k] = t
	}
	return out, nil
}

type templateReq struct {
	Name            string            `json:"name"`
	Mappings        map[string]string `json:"mappings"`
	Defaults        map[string]string `json:"defaults"`
	Note            string            `json:"note"`
	ExpectedVersion int               `json:"expected_version"`
	Confirm         bool              `json:"confirm"`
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
	defs := map[string]string{}
	for k, v := range req.Defaults {
		if (k == "period" && validPeriod(v)) || (k == "location_name" && v != "" && len(v) <= 160) {
			defs[k] = v
		}
	}
	var headers []string
	for h := range req.Mappings {
		headers = append(headers, h)
	}
	sort.Strings(headers)
	return MappingVersion{Version: n, Mappings: m, Headers: headers, Defaults: defs, SavedBy: a.User.ID, SavedAt: s.now(), Note: note}, nil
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
		"mapped": mapped, "scope": "organisation (private)"}
	if full {
		vs := []map[string]any{}
		for i := len(t.Versions) - 1; i >= 0; i-- {
			x := t.Versions[i]
			vs = append(vs, map[string]any{"version": x.Version, "mappings": x.Mappings, "defaults": x.Defaults, "saved_at": x.SavedAt,
				"saved_by_name": names[x.SavedBy], "note": x.Note})
		}
		v["versions"] = vs
		v["mappings"], v["defaults"] = cur.Mappings, cur.Defaults
	}
	return v
}

func (s *Server) handleListMappingTemplates(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListMappingTemplates(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	for _, t := range list {
		out = append(out, s.templateView(t, false, names))
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": out})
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
	t := MappingTemplate{ID: newID("mpt_"), OrgID: a.Org.ID, Name: name, Versions: []MappingVersion{v}, Current: 1, CreatedBy: a.User.ID, CreatedAt: s.now()}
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
	t, err := s.repo.MappingTemplate(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.templateView(t, true, s.memberNames(a.Org.ID)))
	return nil
}

const maxTemplateVersions = 50

func (s *Server) appendVersion(a *authCtx, id string, expected int, build func(t MappingTemplate) (MappingVersion, *apiError)) (MappingTemplate, *apiError) {
	t, err := s.repo.MappingTemplate(a.Org.ID, id)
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
				nv.Mappings, nv.Defaults = cloneMap(v.Mappings), cloneMap(v.Defaults)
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
	t, err := s.repo.MappingTemplate(a.Org.ID, p["id"])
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

func (s *Server) handleDeleteMappingTemplate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if err := s.repo.DeleteMappingTemplate(a.Org.ID, p["id"]); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p["id"], "deleted": true})
	return nil
}

// ---------- synonyms ----------

func (s *Server) synonymView(x Synonym, names map[string]string) map[string]any {
	return map[string]any{"id": x.ID, "label": x.Label, "target": x.Target, "created_by_name": names[x.CreatedBy], "created_at": x.CreatedAt,
		"sharing": x.Sharing, "submitted_at": x.SubmittedAt, "submitted_by_name": names[x.SubmittedBy], "scope": "organisation (private)"}
}

func (s *Server) handleListSynonyms(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListSynonyms(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	for _, x := range list {
		out = append(out, s.synonymView(x, names))
	}
	writeJSON(w, http.StatusOK, map[string]any{"synonyms": out,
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
	x := Synonym{ID: newID("syn_"), OrgID: a.Org.ID, Label: label, Target: req.Target, CreatedBy: a.User.ID, CreatedAt: s.now(), Sharing: "private"}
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
