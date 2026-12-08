// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

// Owner R&R sitemap screens on the mapping layer (workstream B):
//
//	CL-RUN-05 Upload intake: several files per batch, each classified by
//	  data type (employee | earnings | attleave | accident | combined) from
//	  its mapped columns, and recognised against the owner's
//	  RECOGNITION_SCHEMA column fingerprints; per-file override of the data
//	  type, site tags and "ignore". Mapping a batch to a dataset needs the
//	  employee and earnings packs. Attendance/leave and accident packs are
//	  optional: a missing one is "not_supplied" (or "waived" when the
//	  request still waives it) and does not stop the batch.
//	CL-RUN-06 Synonyms dictionary: org synonyms plus the owner's
//	  SYNONYM_DICTIONARY (150 rows, owner_supplied_unverified).
//	CL-RUN-07 Mapping manager: every saved mapping row with data type,
//	  source file/sheet/column, canonical field, transform, mandatory flag,
//	  version and effective month; "Approve mapping vN" is allowed only when
//	  every mandatory field is mapped and there are no conflicts.
//
// The owner reference (INPUT_SCHEMA 131 fields, SYNONYM_DICTIONARY,
// RECOGNITION_SCHEMA, Component_Mapping_Master columns) is embedded from
// ownerref/rr_mapping.v1.json with its source sha256; the crosswalk from
// owner fields to Records input template columns is ours.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed ownerref/rr_mapping.v1.json
var ownerRefJSON []byte

type ownerField struct {
	Domain        string  `json:"domain"`
	Seq           any     `json:"seq"`
	Field         string  `json:"field"`
	Mandatory     bool    `json:"mandatory"`
	DataType      string  `json:"data_type"`
	FormatPattern string  `json:"format_pattern"`
	Validation    string  `json:"validation_rule"`
	Description   string  `json:"description"`
	Target        *string `json:"records_target"`
	Note          *string `json:"crosswalk_note"`
}

type ownerSynonym struct {
	Canonical  string  `json:"canonical_field"`
	Header     string  `json:"synonym_header"`
	Domain     string  `json:"domain"`
	Confidence string  `json:"confidence"`
	Target     *string `json:"records_target"`
}

type ownerRecognition struct {
	ID          string   `json:"id"`
	Act         string   `json:"act_category"`
	Register    string   `json:"register_type"`
	Required    []string `json:"required"`
	Optional    []string `json:"optional"`
	MinMatchPct float64  `json:"min_column_match_pct"`
	Threshold   float64  `json:"confidence_threshold"`
}

type ownerRefDoc struct {
	Version    string             `json:"version"`
	Provenance string             `json:"provenance"`
	Sources    []map[string]any   `json:"sources"`
	Schema     []ownerField       `json:"input_schema"`
	Synonyms   []ownerSynonym     `json:"synonyms"`
	Recognize  []ownerRecognition `json:"recognition"`
	Master     []map[string]any   `json:"component_master_columns"`
}

var rrOwnerRef = func() ownerRefDoc {
	var d ownerRefDoc
	if err := json.Unmarshal(ownerRefJSON, &d); err != nil {
		panic("platform: ownerref/rr_mapping.v1.json: " + err.Error())
	}
	return d
}()

// ownerByTarget lists the owner INPUT_SCHEMA fields crosswalked to each
// Records target.
var ownerByTarget = func() map[string][]ownerField {
	m := map[string][]ownerField{}
	for _, f := range rrOwnerRef.Schema {
		if f.Target == nil {
			continue
		}
		t := *f.Target
		if t == "d1..d31" {
			for d := 1; d <= 31; d++ {
				m["d"+strconv.Itoa(d)] = append(m["d"+strconv.Itoa(d)], f)
			}
			continue
		}
		m[t] = append(m[t], f)
	}
	return m
}()

// ownerSynonymIndex: normalised header → owner synonym (first wins).
var ownerSynonymIndex = func() map[string]ownerSynonym {
	m := map[string]ownerSynonym{}
	for _, s := range rrOwnerRef.Synonyms {
		k := mapLabel(s.Header)
		if _, ok := m[k]; !ok {
			m[k] = s
		}
	}
	return m
}()

// ownerCanonical: normalised owner canonical field name → Records target.
var ownerCanonical = func() map[string]string {
	m := map[string]string{}
	for _, f := range rrOwnerRef.Schema {
		if f.Target != nil && *f.Target != "d1..d31" {
			m[mapLabel(f.Field)] = *f.Target
		}
	}
	return m
}()

// ---------- data types ----------

// dataTypeOf names the intake data type a target belongs to.
func dataTypeOf(t mapTarget) string {
	switch {
	case t.Group == "key":
		return "key"
	case t.Sheet == "Employees":
		return "employee"
	case t.Sheet == "Accidents":
		return "accident"
	case t.Sheet == "Attendance", strings.HasPrefix(t.ID, "leave_"), t.ID == "weekly_offs", t.ID == "holidays", t.ID == "ot_dates":
		return "attleave"
	}
	return "earnings"
}

var intakeTypes = []string{"employee", "earnings", "attleave", "accident"}

// detectDataType classifies a file from its proposed targets.
func detectDataType(props []mapProposal) (string, map[string]int) {
	counts := map[string]int{}
	for _, p := range props {
		if p.Target == "" || p.Status != "proposed" {
			continue
		}
		if t, ok := targetIndex[p.Target]; ok {
			counts[dataTypeOf(t)]++
		}
	}
	best, n := "unknown", 0
	for _, k := range intakeTypes {
		if counts[k] > n {
			best, n = k, counts[k]
		}
	}
	if counts["employee"] >= 2 && counts["earnings"] >= 2 {
		best = "combined"
	}
	return best, counts
}

// recognise matches the headers against RECOGNITION_SCHEMA fingerprints.
func recognise(headers []string) map[string]any {
	have := map[string]bool{}
	for _, h := range headers {
		have[mapLabel(h)] = true
	}
	var best *ownerRecognition
	bestPct := -1.0
	for i := range rrOwnerRef.Recognize {
		r := &rrOwnerRef.Recognize[i]
		if len(r.Required) == 0 {
			continue
		}
		hit := 0
		for _, c := range r.Required {
			if have[mapLabel(c)] {
				hit++
			}
		}
		pct := float64(hit) * 100 / float64(len(r.Required))
		if pct > bestPct {
			best, bestPct = r, pct
		}
	}
	if best == nil {
		return map[string]any{"matched": false}
	}
	return map[string]any{"id": best.ID, "act_category": best.Act, "register_type": best.Register, "match_pct": int(bestPct + 0.5),
		"min_match_pct": best.MinMatchPct, "matched": bestPct >= best.MinMatchPct,
		"note": "Recognised from the owner's RECOGNITION_SCHEMA column fingerprints (owner_supplied_unverified)."}
}

// ---------- transforms ----------

// MapTransform is an optional per-target conversion applied to a source cell
// before the template parser validates it.
type MapTransform struct {
	Kind   string            `json:"kind"`             // trim | date | split | merge | month_year | lookup
	Format string            `json:"format,omitempty"` // date: DD-MM-YYYY | DD/MM/YYYY | MM/DD/YYYY | DD-Mon-YYYY | Mon-YYYY | MM/YYYY
	Sep    string            `json:"sep,omitempty"`    // split / merge separator
	Part   int               `json:"part,omitempty"`   // split: 1-based part
	With   string            `json:"with,omitempty"`   // merge / month_year: the other source column
	Table  map[string]string `json:"table,omitempty"`  // lookup: source value → value
}

var mapMonthNames = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "sept": 9, "oct": 10, "nov": 11, "dec": 12,
	"january": 1, "february": 2, "march": 3, "april": 4, "june": 6, "july": 7, "august": 8, "september": 9, "october": 10, "november": 11, "december": 12}

func mapMonthNum(s string) (int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if n, ok := mapMonthNames[s]; ok {
		return n, true
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1 && n <= 12
}

func validTransform(t MapTransform, headers map[string]int) error {
	switch t.Kind {
	case "", "trim":
	case "date":
		switch t.Format {
		case "YYYY-MM-DD", "DD-MM-YYYY", "DD/MM/YYYY", "MM/DD/YYYY", "DD-Mon-YYYY", "Mon-YYYY", "MM/YYYY", "DD.MM.YYYY":
		default:
			return fmt.Errorf("unsupported date format %q", t.Format)
		}
	case "split":
		if t.Sep == "" || t.Part < 1 || t.Part > 20 {
			return fmt.Errorf("split needs a separator and a part from 1 to 20")
		}
	case "merge", "month_year":
		if _, ok := headers[t.With]; !ok {
			return fmt.Errorf("%s needs another column of the file", t.Kind)
		}
	case "lookup":
		if len(t.Table) == 0 || len(t.Table) > 500 {
			return fmt.Errorf("lookup needs between 1 and 500 entries")
		}
	default:
		return fmt.Errorf("unknown transform %q", t.Kind)
	}
	return nil
}

// apply converts one value; "" message means success.
func (t MapTransform) apply(v string, row []mapCell, headers map[string]int) (string, string) {
	v = strings.TrimSpace(v)
	switch t.Kind {
	case "", "trim":
		return strings.Join(strings.Fields(v), " "), ""
	case "split":
		if v == "" {
			return "", ""
		}
		parts := strings.Split(v, t.Sep)
		if t.Part > len(parts) {
			return "", ""
		}
		return strings.TrimSpace(parts[t.Part-1]), ""
	case "merge":
		o := strings.TrimSpace(row[headers[t.With]].V)
		sep := t.Sep
		if sep == "" {
			sep = " "
		}
		switch {
		case v == "":
			return o, ""
		case o == "":
			return v, ""
		}
		return v + sep + o, ""
	case "month_year":
		y := strings.TrimSpace(row[headers[t.With]].V)
		if v == "" && y == "" {
			return "", ""
		}
		m, ok := mapMonthNum(v)
		yr, err := strconv.Atoi(y)
		if !ok || err != nil || yr < 1900 || yr > 2099 {
			return "", "month and year do not make a wage period (" + v + " / " + y + ")"
		}
		return fmt.Sprintf("%04d-%02d", yr, m), ""
	case "lookup":
		if v == "" {
			return "", ""
		}
		for k, x := range t.Table {
			if strings.EqualFold(strings.TrimSpace(k), v) {
				return x, ""
			}
		}
		return "", "no lookup entry for " + strconvQuote(v)
	case "date":
		if v == "" {
			return "", ""
		}
		return parseDateFormat(t.Format, v)
	}
	return v, ""
}

func strconvQuote(s string) string { return strconv.Quote(truncate(s, 40)) }

func parseDateFormat(format, v string) (string, string) {
	bad := func() (string, string) { return "", "date " + strconvQuote(v) + " does not match " + format }
	sepSplit := func(seps string) []string {
		return strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(seps, r) })
	}
	switch format {
	case "Mon-YYYY", "MM/YYYY":
		p := sepSplit("-/ ")
		if len(p) != 2 {
			return bad()
		}
		m, ok := mapMonthNum(p[0])
		y, err := strconv.Atoi(p[1])
		if !ok || err != nil || y < 1900 {
			return bad()
		}
		return fmt.Sprintf("%04d-%02d", y, m), ""
	}
	// An ISO date is kept as written whatever format was chosen: it is
	// never read day-first. A suffix after a real date (Half Day, (HD), FN,
	// 1st half, a time, trailing text) is carried on after the ISO date so
	// the template reading records it as an intake note.
	tail := ""
	if iso, suf, dayFirst, ok := splitDateSuffix(v); ok {
		if suf.Raw != "" {
			tail = " " + suf.Raw
		}
		if !dayFirst || format != "MM/DD/YYYY" {
			return iso + tail, ""
		}
		v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), suf.Raw))
	}
	p := sepSplit("-/. ")
	if len(p) > 3 && tail == "" {
		// "14-Nov-2026 Half Day": the date is the first three parts
		tail = " " + strings.Join(p[3:], " ")
		p = p[:3]
	}
	if len(p) != 3 {
		return bad()
	}
	var d, m, y int
	var err1, err2 error
	switch format {
	case "MM/DD/YYYY":
		mm, ok := mapMonthNum(p[0])
		if !ok {
			return bad()
		}
		m = mm
		d, err1 = strconv.Atoi(p[1])
	default: // DD-MM-YYYY, DD/MM/YYYY, DD.MM.YYYY, DD-Mon-YYYY
		d, err1 = strconv.Atoi(p[0])
		mm, ok := mapMonthNum(p[1])
		if !ok {
			return bad()
		}
		m = mm
	}
	y, err2 = strconv.Atoi(p[2])
	if err1 != nil || err2 != nil || y < 1900 || y > 2099 {
		return bad()
	}
	out := fmt.Sprintf("%04d-%02d-%02d", y, m, d)
	if _, err := time.Parse("2006-01-02", out); err != nil {
		return "", "date " + strconvQuote(v) + " is not a real date"
	}
	return out + tail, ""
}

// ---------- intake (CL-RUN-05) ----------

func (s *Server) registerIntakeRoutes() {
	rt := s.router
	rt.addCap("PATCH", "/mapping/uploads/{id}", "mapping.write", s.handlePatchMappingUpload)
	rt.addCap("GET", "/mapping/batches/{id}", "mapping.read", s.handleGetBatch)
	rt.addCap("POST", "/mapping/batches/{id}/convert", "mapping.write", s.handleConvertBatch)
	rt.addCap("GET", "/mapping/manager", "mapping.read", s.handleMappingManager)
	rt.addCap("POST", "/mapping/templates/{id}/approve", "mapping.write", s.handleApproveMappingTemplate)
	rt.addCap("GET", "/mapping/reference", "mapping.read", s.handleMappingReference)
}

// intakeRow is one file in the upload intake table.
func (s *Server) intakeRow(a *authCtx, ms MappingSession) map[string]any {
	v, _ := s.mappingView(a, ms, ms.TemplateID)
	detected, _ := v["detected_data_type"].(string)
	dt := detected
	if ms.DataType != "" {
		dt = ms.DataType
	}
	eligible := "N"
	if rec, _ := v["recognition"].(map[string]any); detected != "unknown" {
		if share, _ := v["proposed_share"].(int); share >= 60 || rec["matched"] == true {
			eligible = "Y"
		}
	}
	tags := ms.SiteTags
	if len(tags) == 0 {
		tags = v["site_values"].([]string)
	}
	notes := []string{}
	if r, _ := v["recognition"].(map[string]any); r["matched"] == true {
		notes = append(notes, fmt.Sprintf("Looks like %s (%s), %v%% of its required columns", r["register_type"], r["act_category"], r["match_pct"]))
	}
	if ms.DatasetID != "" {
		notes = append(notes, "converted to dataset "+ms.DatasetID)
	}
	return map[string]any{"id": ms.ID, "file_path": ms.Filename + " › " + ms.Sheet, "file_name": ms.Filename, "file_type": fileTypeOf(ms.Filename),
		"detected_data_type": detected, "data_type": dt, "data_type_overridden": ms.DataType != "", "site_tags": tags,
		"site_tags_set": len(ms.SiteTags) > 0, "auto_process_eligible": eligible, "ocr_needed": "N", "ignored": ms.Ignored,
		"notes": strings.Join(notes, "; "), "row_count": len(ms.Cells), "draft_saved": ms.Draft != nil, "created_at": ms.CreatedAt,
		"recognition": v["recognition"], "dataset_id": ms.DatasetID}
}

func fileTypeOf(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".xlsx"):
		return "XLSX"
	case strings.HasSuffix(n, ".csv"), strings.HasSuffix(n, ".txt"):
		return "CSV"
	}
	return "other"
}

func (s *Server) batchSessions(a *authCtx, batchID string) ([]MappingSession, *apiError) {
	list, err := s.repo.ListMappingSessions(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	var out []MappingSession
	now := s.now()
	for _, ms := range list {
		if ms.BatchID == batchID && ms.ExpiresAt.After(now) {
			out = append(out, ms)
		}
	}
	if len(out) == 0 {
		return nil, errNotFoundAPI
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// packStatus applies the hard rule: employee and earnings packs are
// required. Attendance/leave and accident packs are optional: a missing one
// is "not_supplied" and does not stop mapping. A waive in the request is
// still accepted and shown as "waived" (older clients send it).
func packStatus(rows []map[string]any, waived []string) (map[string]any, bool) {
	have := map[string]bool{}
	for _, r := range rows {
		if r["ignored"] == true {
			continue
		}
		switch r["data_type"] {
		case "combined":
			have["employee"], have["earnings"] = true, true
		default:
			have[r["data_type"].(string)] = true
		}
	}
	packs := []map[string]any{}
	ok := true
	for _, t := range intakeTypes {
		st := "missing"
		switch {
		case have[t]:
			st = "uploaded"
		case contains(waived, t) && (t == "attleave" || t == "accident"):
			st = "waived"
		case t == "attleave" || t == "accident":
			// Optional packs: a month without a leave register or an accident
			// is usual. Not supplied is advisory and holds nothing up.
			st = "not_supplied"
		}
		blocking := st == "missing"
		if blocking {
			ok = false
		}
		packs = append(packs, map[string]any{"data_type": t, "status": st, "waivable": t == "attleave" || t == "accident", "blocking": blocking})
	}
	return map[string]any{"packs": packs, "ready": ok}, ok
}

func (s *Server) handleGetBatch(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	list, e := s.batchSessions(a, p["id"])
	if e != nil {
		return e
	}
	rows := []map[string]any{}
	for _, ms := range list {
		rows = append(rows, s.intakeRow(a, ms))
	}
	waived := strings.Split(r.URL.Query().Get("waive"), ",")
	st, _ := packStatus(rows, waived)
	writeJSON(w, http.StatusOK, map[string]any{"batch_id": p["id"], "files": rows, "pack_status": st,
		"hard_rule": "Mapping cannot proceed until the employee and earnings packs are uploaded. The attendance/leave and accident packs are optional; a missing one is not supplied and does not stop mapping."})
	return nil
}

func (s *Server) handlePatchMappingUpload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		DataType   *string                 `json:"data_type"`
		SiteTags   []string                `json:"site_tags"`
		Ignored    *bool                   `json:"ignored"`
		TemplateID *string                 `json:"template_id"`
		Mappings   map[string]string       `json:"mappings"`
		Defaults   map[string]string       `json:"defaults"`
		Transforms map[string]MapTransform `json:"transforms"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	ms, e := s.mappingSessionFor(a, p["id"])
	if e != nil {
		return e
	}
	if req.DataType != nil {
		if *req.DataType != "" && !contains(append([]string{"combined"}, intakeTypes...), *req.DataType) {
			return errf(http.StatusBadRequest, "invalid_data_type", "data_type must be employee, earnings, attleave, accident or combined")
		}
		ms.DataType = *req.DataType
	}
	if req.SiteTags != nil {
		if len(req.SiteTags) > 20 {
			return errf(http.StatusBadRequest, "invalid_tags", "at most 20 site tags")
		}
		var tags []string
		for _, t := range req.SiteTags {
			if t, ok := cleanText(t, 80); ok && t != "" {
				tags = append(tags, t)
			}
		}
		ms.SiteTags = tags
	}
	if req.Ignored != nil {
		ms.Ignored = *req.Ignored
	}
	if req.TemplateID != nil {
		if *req.TemplateID != "" {
			if _, err := s.repo.MappingTemplate(a.Org.ID, *req.TemplateID); err != nil {
				return repoErr(err)
			}
		}
		ms.TemplateID = *req.TemplateID
	}
	if req.Mappings != nil {
		fm, errs := s.fileMapping(ms, convertReq{Mappings: req.Mappings, Defaults: req.Defaults, Transforms: req.Transforms}, true)
		if len(errs) > 0 {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_mapping", Msg: itoa(len(errs)) + " mapping problem(s); the draft was not saved",
				Extra: map[string]any{"errors": errs}}
		}
		_ = fm
		ms.Draft = &MappingDraft{Mappings: req.Mappings, Defaults: req.Defaults, Transforms: req.Transforms, SavedBy: a.User.ID, SavedAt: s.now()}
	}
	if err := s.repo.PutMappingSession(ms); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.intakeRow(a, ms))
	return nil
}

func (s *Server) handleConvertBatch(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if !a.can("source.write") {
		return errForbidden("source.write")
	}
	if e := s.contextGate("source.write", a); e != nil { // creates a dataset: client data
		return e
	}
	var req struct {
		Name   string   `json:"name"`
		Waive  []string `json:"waive"`
		DryRun bool     `json:"dry_run"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	list, e := s.batchSessions(a, p["id"])
	if e != nil {
		return e
	}
	rows := []map[string]any{}
	for _, ms := range list {
		rows = append(rows, s.intakeRow(a, ms))
	}
	st, ready := packStatus(rows, req.Waive)
	if !ready {
		return &apiError{Status: http.StatusConflict, Code: "packs_missing", Msg: "upload the missing packs or waive the optional ones before mapping",
			Extra: map[string]any{"pack_status": st}}
	}
	var files []mapFile
	var errs []uploadError
	for _, ms := range list {
		if ms.Ignored {
			continue
		}
		if ms.Draft == nil {
			errs = append(errs, uploadError{Sheet: ms.Filename, Column: "", Message: "no saved mapping for this file; map it and save the draft"})
			continue
		}
		fm, ferrs := s.fileMapping(ms, convertReq{Mappings: ms.Draft.Mappings, Defaults: ms.Draft.Defaults, Transforms: ms.Draft.Transforms}, true)
		errs = append(errs, ferrs...)
		files = append(files, fm)
	}
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_mapping", Msg: itoa(len(errs)) + " mapping problem(s); nothing was saved",
			Extra: map[string]any{"errors": errs}}
	}
	name := req.Name
	if name == "" {
		name = "Intake batch " + p["id"]
	}
	return s.convertFiles(w, a, files, name, "", 0, req.DryRun, "intake batch "+p["id"])
}

// ---------- mapping manager (CL-RUN-07) ----------

// mandatoryFor lists the targets that must be mapped (or defaulted) for
// the data types a mapping covers.
func mandatoryFor(types map[string]bool) []string {
	out := []string{"employee_code", "location_name", "period"}
	if types["employee"] || types["combined"] {
		out = append(out, "name")
	}
	if types["earnings"] || types["combined"] {
		out = append(out, "gross", "total_deductions", "net_paid")
	}
	// Accident columns are optional: a date is needed only on the rows
	// that record an accident (checked as REG-009, not here).
	return out
}

func versionGate(v MappingVersion) map[string]any {
	types := map[string]bool{}
	mapped := map[string]bool{}
	targetCount := map[string]int{}
	for _, t := range v.Mappings {
		if t == "" {
			continue
		}
		mapped[t] = true
		targetCount[t]++
		if mt, ok := targetIndex[t]; ok {
			types[dataTypeOf(mt)] = true
		}
	}
	for k := range v.Defaults {
		mapped[k] = true
	}
	need := mandatoryFor(types)
	have := 0
	var missing []string
	for _, n := range need {
		if mapped[n] {
			have++
		} else {
			missing = append(missing, n)
		}
	}
	conflicts := 0
	for _, n := range targetCount {
		if n > 1 {
			conflicts++
		}
	}
	if missing == nil {
		missing = []string{}
	}
	return map[string]any{"mandatory_mapped": have, "mandatory_total": len(need), "missing": missing, "conflicts": conflicts,
		"saved": true, "can_approve": have == len(need) && conflicts == 0}
}

func (s *Server) handleMappingManager(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListMappingTemplates(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	names := s.memberNames(a.Org.ID)
	tab := r.URL.Query().Get("data_type")
	rows := []map[string]any{}
	tpls := []map[string]any{}
	for _, t := range list {
		v := t.Versions[len(t.Versions)-1]
		g := versionGate(v)
		g["id"], g["name"], g["version"], g["approved"] = t.ID, t.Name, v.Version, v.ApprovedAt != nil
		g["approved_by_name"], g["approved_at"], g["effective_from"] = names[v.ApprovedBy], v.ApprovedAt, v.EffectiveFrom
		tpls = append(tpls, g)
		for _, h := range sortedKeys(v.Mappings) {
			tg := v.Mappings[h]
			if tg == "" {
				continue
			}
			mt := targetIndex[tg]
			dt := dataTypeOf(mt)
			if tab != "" && dt != tab && !(dt == "key" && tab != "") {
				continue
			}
			tr := v.Transforms[tg]
			owner := ""
			if of := ownerByTarget[tg]; len(of) > 0 {
				owner = of[0].Field
			}
			rows = append(rows, map[string]any{"template_id": t.ID, "template_name": t.Name, "company_code": a.Org.Name, "data_type": dt,
				"source_file": v.SourceFile, "source_sheet": v.SourceSheet, "source_column": h, "canonical_field": tg, "owner_field": owner,
				"transform": tr.Kind, "transform_detail": tr, "is_mandatory": map[bool]string{true: "Y", false: "N"}[contains(mandatoryFor(map[string]bool{dt: true, "combined": dt == "key"}), tg) || mt.Required],
				"mapping_version": v.Version, "effective_from": v.EffectiveFrom, "approved": v.ApprovedAt != nil})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "templates": tpls, "tabs": intakeTypes})
	return nil
}

func (s *Server) handleApproveMappingTemplate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Version int `json:"version"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	t, err := s.repo.MappingTemplate(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	cur := &t.Versions[len(t.Versions)-1]
	if req.Version != cur.Version {
		return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "only the latest saved version can be approved (v" + strconv.Itoa(cur.Version) + ")",
			Extra: map[string]any{"current_version": cur.Version}}
	}
	if cur.ApprovedAt != nil {
		return errf(http.StatusConflict, "already_approved", "v%d is already approved", cur.Version)
	}
	g := versionGate(*cur)
	if g["can_approve"] != true {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "gate_not_met", Msg: "map every mandatory field and resolve conflicts before approving",
			Extra: map[string]any{"gate": g}}
	}
	now := s.now()
	t.Versions = append([]MappingVersion(nil), t.Versions...)
	t.Versions[len(t.Versions)-1].ApprovedBy, t.Versions[len(t.Versions)-1].ApprovedAt = a.User.ID, &now
	if err := s.repo.PutMappingTemplate(t); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.templateView(t, true, s.memberNames(a.Org.ID)))
	return nil
}

func (s *Server) handleMappingReference(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"version": rrOwnerRef.Version, "provenance": rrOwnerRef.Provenance, "sources": rrOwnerRef.Sources,
		"input_schema": rrOwnerRef.Schema, "synonyms": rrOwnerRef.Synonyms, "recognition": rrOwnerRef.Recognize, "component_master_columns": rrOwnerRef.Master})
	return nil
}
