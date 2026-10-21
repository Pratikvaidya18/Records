// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Defects of the synthetic look-alike run (docs/project/LIVE_REGRESSION.md):
//
//	PG-L11  with no sheet chosen, the payroll-looking sheet is staged (its
//	        header matched against the dictionaries), not the largest one;
//	        the choice and the alternatives are shown with a switcher
//	PG-L12  conversion derives total deductions from the mapped deduction
//	        columns when the file has no total column (traced as derived)
//	PG-L13  standard attendance codes are recognised on every day column
//	        through an organisation code table, editable on the mapping step
//	PG-L06  template drift reports real additions and removals only:
//	        columns are matched by header text, then by position for a
//	        renamed column, and new columns with no values are counted apart
//	PG-L07  a password-protected file is refused as password_protected on
//	        every intake path

import (
	"bytes"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ---------- PG-L11: which sheet looks like payroll ----------

var mapCanonLabels = func() map[string]string {
	out := map[string]string{}
	for id, t := range targetIndex {
		out[mapLabel(id)] = id
		out[mapLabel(t.Label)] = id
	}
	return out
}()

// mapGuessTarget is the field a header names in the curated aliases, the
// canonical names, the owner's synonyms or the Records dictionary ("" none).
func mapGuessTarget(key string) string {
	if t := curatedAliases[key]; t != "" {
		return t
	}
	if t := mapCanonLabels[key]; t != "" {
		return t
	}
	if os, ok := ownerSynonymIndex[key]; ok && os.Target != nil {
		return *os.Target
	}
	if rd, ok := recordsDict.lookup(key); ok && !rd.Ambiguous && !rd.Fuzzy {
		return rd.Entry.Target
	}
	return ""
}

// mapPayrollTarget: the fields a wage register carries and other files do not.
func mapPayrollTarget(t string) bool {
	switch t {
	case "gross", "net_paid", "total_deductions", "days_payable", "rate_of_wages":
		return true
	}
	return strings.HasPrefix(t, "earn_") || strings.HasPrefix(t, "deduct_")
}

// mapSheetScore rates one sheet: header columns the dictionaries recognise,
// payroll fields counting three times.
func mapSheetScore(rows [][]mapCell) (score, matched, payroll, header int) {
	header = mapDetectHeader(rows)
	if header < 0 {
		return 0, 0, 0, -1
	}
	for _, c := range rows[header] {
		t := mapGuessTarget(mapLabel(c.V))
		if t == "" {
			continue
		}
		matched++
		if mapPayrollTarget(t) {
			payroll++
		}
	}
	return matched + 2*payroll, matched, payroll, header
}

// mapPickSheet chooses the sheet to stage when none is named: the best
// score; the largest sheet only breaks ties. It returns the choices.
func mapPickSheet(order []string, sheets map[string][][]mapCell) (string, []MapSheetChoice) {
	best, bestScore, bestRows := "", -1, -1
	var choices []MapSheetChoice
	for _, n := range order {
		rows := sheets[n]
		score, matched, payroll, hdr := mapSheetScore(rows)
		choices = append(choices, MapSheetChoice{Sheet: n, Score: score, Matched: matched, Payroll: payroll, HeaderRow: hdr + 1, Rows: len(rows)})
		if strings.EqualFold(strings.TrimSpace(n), "README") {
			continue
		}
		if score > bestScore || (score == bestScore && len(rows) > bestRows) {
			best, bestScore, bestRows = n, score, len(rows)
		}
	}
	for i := range choices {
		choices[i].Chosen = choices[i].Sheet == best
	}
	return best, choices
}

// MapSheetChoice is one sheet of an upload as the sheet switcher shows it.
type MapSheetChoice struct {
	Sheet     string `json:"sheet"`
	Score     int    `json:"score"`
	Matched   int    `json:"matched_columns"`
	Payroll   int    `json:"payroll_columns"`
	HeaderRow int    `json:"header_row"`
	Rows      int    `json:"rows"`
	Chosen    bool   `json:"chosen"`
}

func mapCellsOf(sheets map[string][][]xcell) map[string][][]mapCell {
	out := make(map[string][][]mapCell, len(sheets))
	for n, rows := range sheets {
		out[n] = xcellsToMap(rows)
	}
	return out
}

func xcellsToMap(rows [][]xcell) [][]mapCell {
	out := make([][]mapCell, 0, len(rows))
	for _, row := range rows {
		r := make([]mapCell, len(row))
		for i, c := range row {
			r[i] = mapCell{V: c.V, N: c.Numeric, F: c.Formula, E: c.Error}
		}
		out = append(out, r)
	}
	return out
}

// ---------- PG-L12: derived total deductions ----------

// deriveTotalDeductions binds total_deductions to the sum of the mapped
// deduction columns when the file has no total column. It reports the
// trace ("" when nothing was derived).
func (fm *mapFile) deriveTotalDeductions() string {
	if _, ok := fm.colOf["total_deductions"]; ok || fm.defaults["total_deductions"] != "" {
		return ""
	}
	var idx []int
	var names []string
	for _, t := range sortedKeys(fm.colOf) {
		if !strings.HasPrefix(t, "deduct_") {
			continue
		}
		idx = append(idx, fm.colOf[t])
		idx = append(idx, fm.sumOf[t]...)
		names = append(names, fm.srcOf[t])
	}
	if len(idx) == 0 {
		return ""
	}
	sort.Ints(idx)
	fm.colOf["total_deductions"], fm.sumOf["total_deductions"] = idx[0], idx[1:]
	fm.derived = append(fm.derived, "total_deductions")
	trace := "total_deductions = " + strings.Join(names, " + ") + " (derived: the file has no total deductions column)"
	fm.srcOf["total_deductions"] = "derived from " + strings.Join(names, " + ")
	return trace
}

// ---------- PG-L13: attendance codes ----------

// defaultAttendanceCodes map the codes registers use to the Records codes
// (P, A, L, WO, H, HD). Leave of any kind is L, on duty is present, loss of
// pay is absent.
var defaultAttendanceCodes = map[string]string{
	"P": "P", "A": "A", "L": "L", "WO": "WO", "H": "H", "HD": "HD",
	"CL": "L", "SL": "L", "PL": "L", "EL": "L", "ML": "L", "CO": "L",
	"OD": "P", "LOP": "A", "LWP": "A",
}

var attCodeKeyRe = regexp.MustCompile(`^[A-Z0-9/.\-]{1,8}$`)

// attendanceCodes is the organisation's table: the defaults with its own
// entries over them.
func (s *Server) attendanceCodes(orgID string) map[string]string {
	out := map[string]string{}
	for k, v := range defaultAttendanceCodes {
		out[k] = v
	}
	if rs, err := s.repo.ReviewSettings(orgID); err == nil {
		for k, v := range rs.AttendanceCodes {
			out[k] = v
		}
	}
	return out
}

// mapAttendanceCode translates one day cell through the table; a value the
// table does not know is left for the parser to report.
func mapAttendanceCode(v string, table map[string]string) string {
	k := strings.ToUpper(strings.TrimSpace(v))
	if c, ok := table[k]; ok {
		return c
	}
	return v
}

func (s *Server) handleGetAttendanceCodes(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rs, _ := s.repo.ReviewSettings(a.Org.ID)
	writeJSON(w, http.StatusOK, map[string]any{"codes": s.attendanceCodes(a.Org.ID), "defaults": defaultAttendanceCodes,
		"organisation": rs.AttendanceCodes, "records_codes": attCodes,
		"note": "Every day column reads these codes; a column's own lookup transform still wins."})
	return nil
}

// PUT /mapping/attendance-codes {codes: {code: records_code}} replaces the
// organisation's own entries (the defaults stay underneath).
func (s *Server) handlePutAttendanceCodes(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		Codes map[string]string `json:"codes"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if len(req.Codes) > 100 {
		return errf(http.StatusBadRequest, "invalid_codes", "at most 100 codes")
	}
	own := map[string]string{}
	for k, v := range req.Codes {
		k, v = strings.ToUpper(strings.TrimSpace(k)), strings.ToUpper(strings.TrimSpace(v))
		if !attCodeKeyRe.MatchString(k) {
			return errf(http.StatusBadRequest, "invalid_codes", "%q is not a code (1 to 8 letters or digits)", k)
		}
		if !contains(attCodes, v) {
			return errf(http.StatusBadRequest, "invalid_codes", "%s must map to one of %s", k, strings.Join(attCodes, ", "))
		}
		if defaultAttendanceCodes[k] != v {
			own[k] = v
		}
	}
	rs, err := s.repo.ReviewSettings(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	now := time.Now()
	rs.OrgID, rs.AttendanceCodes, rs.UpdatedBy, rs.UpdatedAt = a.Org.ID, own, a.User.ID, &now
	if err := s.repo.PutReviewSettings(rs); err != nil {
		return repoErr(err)
	}
	return s.handleGetAttendanceCodes(w, r, nil, a)
}

// ---------- PG-L06: template drift ----------

var mapLooseRe = regexp.MustCompile(`[^a-z]+`)

// mapLoose drops digits and punctuation, so "BASIC (R)" and "basic r" and
// "Basic 2" compare equal.
func mapLoose(key string) string { return mapLooseRe.ReplaceAllString(key, "") }

// mapDrift compares a file's columns with a template version. A column is
// known when its header (or loose header) is among the template's saved
// columns or mappings; a mapped column missing from the file is matched
// to a new header at the same position as renamed. New columns without any
// value are counted apart: they cannot change a mapping.
func mapDrift(tv *MappingVersion, ms MappingSession) map[string]any {
	known, loose := map[string]bool{}, map[string]bool{}
	for k := range tv.Mappings {
		known[k], loose[mapLoose(k)] = true, true
	}
	pos := map[string]int{}
	for i, k := range tv.Columns {
		known[k], loose[mapLoose(k)] = true, true
		pos[k] = i
	}
	fileKeys, fileLoose := map[string]bool{}, map[string]bool{}
	for _, h := range ms.Headers {
		fileKeys[mapLabel(h)], fileLoose[mapLoose(mapLabel(h))] = true, true
	}
	var added []int
	emptyNew := 0
	for i, h := range ms.Headers {
		k := mapLabel(h)
		if known[k] || loose[mapLoose(k)] {
			continue
		}
		if !mapColumnHasValue(ms.Cells, i) {
			emptyNew++
			continue
		}
		added = append(added, i)
	}
	var missing []string
	renamed := []map[string]string{}
	for _, k := range sortedKeys(tv.Mappings) {
		if tv.Mappings[k] == "" || fileKeys[k] || fileLoose[mapLoose(k)] {
			continue // unused columns may go; present columns are fine
		}
		if p, ok := pos[k]; ok {
			if j := mapIndexIn(added, p); j >= 0 {
				renamed = append(renamed, map[string]string{"from": k, "to": ms.Headers[added[j]], "field": tv.Mappings[k]})
				added = append(added[:j], added[j+1:]...)
				continue
			}
		}
		missing = append(missing, k)
	}
	addedNames := make([]string, 0, len(added))
	for _, i := range added {
		addedNames = append(addedNames, ms.Headers[i])
	}
	if missing == nil {
		missing = []string{}
	}
	return map[string]any{"missing_in_file": missing, "new_in_file": addedNames, "renamed": renamed, "new_empty_columns": emptyNew,
		"changed": len(missing)+len(addedNames)+len(renamed) > 0}
}

func mapIndexIn(list []int, v int) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

// mapColumnHasValue: some cell of the column is neither blank nor zero.
func mapColumnHasValue(rows [][]mapCell, i int) bool {
	for _, r := range rows {
		if i >= len(r) {
			continue
		}
		v := strings.TrimSpace(r[i].V)
		if v != "" && strings.Trim(v, "0.-") != "" {
			return true
		}
	}
	return false
}

// ---------- PG-L07: password-protected files ----------

// mapRefuseEncrypted names a password-protected file on intake paths that
// read the bytes themselves (the intake middleware already does).
func mapRefuseEncrypted(name string, data []byte) *apiError {
	if intakeSniff(name, data) == "encrypted" {
		return errIntakePwd
	}
	return nil
}

// intakeCFBEncrypted: an Office Open XML file (.xlsx, .docx, …) that arrives
// as an OLE container is encrypted; Office wraps password-protected files
// that way even when the stream names cannot be read.
func intakeCFBEncrypted(name string, b []byte) bool {
	if !bytes.HasPrefix(b, intakeCFBMagic) {
		return false
	}
	switch strings.ToLower(extOf(name)) {
	case ".xlsx", ".xlsm", ".xlsb", ".docx", ".pptx":
		return true
	}
	return false
}

func extOf(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i:]
	}
	return ""
}

func mapDerivedNote(traces []string) string {
	if len(traces) == 0 {
		return ""
	}
	return "; derived: " + strings.Join(traces, "; ")
}

// mapCleanColumns normalises a template's saved column list.
func mapCleanColumns(in []string) []string {
	var out []string
	for _, h := range in {
		if k := mapLabel(h); k != "" && len(k) <= 120 && len(out) < 600 {
			out = append(out, k)
		}
	}
	return out
}
