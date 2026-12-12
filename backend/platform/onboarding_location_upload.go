// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"interim-registers/workforce"
)

func (s *Server) handleLocationUpload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	if a.roleScopedOnly() {
		return errOutOfScope
	}
	r.Body = http.MaxBytesReader(w, r.Body, onboardingImportMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most 25 MB")
	}
	defer r.MultipartForm.RemoveAll()
	fh, _, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing 'file' field")
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, onboardingImportMaxBytes+1))
	if err != nil || len(data) > onboardingImportMaxBytes {
		return errf(http.StatusBadRequest, "invalid_upload", "file too large (max 25 MB)")
	}
	book, err := readXLSX(data)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", err.Error())
	}
	var rows [][]xcell
	for _, n := range book.Order {
		if strings.EqualFold(n, "Locations") {
			rows = book.Sheets[n]
		}
	}
	if rows == nil && len(book.Order) > 0 {
		rows = book.Sheets[book.Order[0]]
	}
	if len(rows) < 2 {
		return validationErr([]string{"the sheet has no location rows"})
	}
	col := map[string]int{}
	for i, c := range rows[0] {
		col[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.V), "*"))] = i
	}
	var errs []string
	for _, req := range []string{"Location Code", "Location Name", "Address", "Pincode", "Activity Type", "Establishment Type"} {
		if _, ok := col[strings.ToLower(req)]; !ok {
			errs = append(errs, "Missing required column: "+req+".")
		}
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	get := func(r []xcell, name string) string {
		i, ok := col[strings.ToLower(name)]
		if !ok || i >= len(r) {
			return ""
		}
		v := strings.TrimSpace(r[i].V)
		if name == "Start Date" && r[i].Numeric {
			if d, ok := excelSerialDate(v); ok {
				return d
			}
		}
		return v
	}
	existing, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	// Rows upsert by location code (PG-20): a code already in the
	// organisation updates that location, and a row identical to it is
	// reported as unchanged, so the same file can be uploaded again.
	names, byCode := map[string]string{}, map[string]workforce.Location{}
	uncoded := map[string]workforce.Location{} // client + lower(name) → location without a code
	for _, l := range existing {
		names[l.EntityID+"\x00"+strings.ToLower(l.Name)] = l.ID // names are unique per client
		if c := profs[l.ID].Code; c != "" {
			byCode[strings.ToUpper(c)] = l
		} else {
			uncoded[l.EntityID+"\x00"+strings.ToLower(l.Name)] = l
		}
	}
	type uploadRow struct {
		loc    workforce.Location
		prof   LocationProfile
		status string // added | updated | unchanged
	}
	var rowsOut []uploadRow
	plan := OnboardingPlan{OrgID: a.Org.ID}
	clientName := map[string]string{}
	if ents, err := s.repo.ListEntities(a.Org.ID); err == nil {
		for _, e := range ents {
			clientName[e.ID] = e.Name
		}
	}
	var rerrs []onboardingRowError // team gaps item 2: one shape for both importers
	fail := func(n int, col, msg, code string) {
		rerrs = append(rerrs, onboardingRowError{Sheet: "Locations", Row: n, Column: col, Message: msg, Code: code})
	}
	fileNames := map[string]int{} // client + lower(name) -> first row in this file
	counts := map[string]int{"added": 0, "updated": 0, "unchanged": 0}
	now := s.now()
	seen := map[string]int{}
	for i, rw := range rows[1:] {
		n := i + 2
		if get(rw, "Location Code") == "" && get(rw, "Location Name") == "" {
			continue
		}
		in := locationProfileInput{Code: get(rw, "Location Code"), Name: get(rw, "Location Name"), Address: get(rw, "Address"), PIN: get(rw, "Pincode"),
			State: get(rw, "State"), City: get(rw, "City"), District: get(rw, "District"), ActivityType: strings.ToLower(get(rw, "Activity Type")),
			Establishment: strings.ToLower(get(rw, "Establishment Type")), StartDate: get(rw, "Start Date"), HeadcountBand: get(rw, "Headcount band")}
		for _, ignored := range []string{"Department", "Employee Category"} {
			if v := get(rw, ignored); v != "" {
				fail(n, ignored, locationSheetOnlyWeeklyOffsMsg(ignored, v), "column_not_supported")
			}
		}
		woRaw := get(rw, "Weekly Off")
		wo := normaliseWeeklyOffPattern(woRaw)
		if woRaw != "" && wo == "" {
			// G-01: an unrecognised value used to be dropped without a word.
			fail(n, "Weekly Off", locationSheetWeeklyOffUnknownMsg(woRaw), "weekly_off_invalid")
			continue
		}
		if wo != "" && wo != "5-day" && wo != "6-day" && wo != "staggered" {
			fail(n, "Weekly Off", locationSheetWeeklyOffMsg(woRaw), "weekly_off_not_supported")
			continue
		}
		woDay := strings.TrimSpace(get(rw, "Weekly Off Day"))
		if t := get(rw, "Scenario tags"); t != "" {
			in.ScenarioTags = strings.FieldsFunc(t, func(r rune) bool { return r == ';' || r == ',' })
		}
		code := strings.ToUpper(in.Code)
		if prev, dup := seen[code]; dup {
			fail(n, "Location Code", duplicateLocationCodeMsg(code, prev), "duplicate_code")
			continue
		}
		seen[code] = n
		if in.PIN == "" || !pinRe.MatchString(in.PIN) {
			fail(n, "Pincode", invalidPincodeMsg(in.PIN), "invalid_pincode")
			continue
		}
		if in.City == "" {
			in.City = in.District
		}
		cur, updating := byCode[code]
		if updating && cur.EntityID != "" && cur.EntityID != ent.ID {
			// D2b: the code is another client's; never update or move it.
			other := clientName[cur.EntityID]
			if other == "" {
				other = "another client"
			}
			fail(n, "Location Code", codeOfOtherClientMsg(code, other), "code_other_client")
			continue
		}
		if !updating {
			// A location created by a dataset upload has a name but no
			// code; the first bulk row with that name in this client gives
			// it the code instead of failing as a duplicate name.
			if l, ok := uncoded[ent.ID+"\x00"+strings.ToLower(strings.TrimSpace(in.Name))]; ok {
				cur, updating = l, true
				byCode[code] = l
				delete(uncoded, ent.ID+"\x00"+strings.ToLower(strings.TrimSpace(in.Name)))
			}
		}
		var l workforce.Location
		var pr LocationProfile
		if updating {
			l, pr = cur, profs[cur.ID]
		}
		rowErrs := locationApplyProfile(&l, &pr, in, !updating)
		if wo != "" {
			l.WeeklyOff, l.WeeklyOffDay = wo, woDay
		}
		if in.State == "" && len(locationStatesForPIN(in.PIN)) != 1 {
			rowErrs = append(rowErrs, "state is needed: pincode "+in.PIN+" does not identify one state")
		}
		nl, lerrs := normaliseLocation(l)
		rowErrs = append(rowErrs, lerrs...)
		rowEntity := ent.ID
		if updating && cur.EntityID != "" {
			rowEntity = cur.EntityID
		}
		nameKey := rowEntity + "\x00" + strings.ToLower(nl.Name)
		if prev, dup := fileNames[nameKey]; dup && nl.Name != "" {
			rowErrs = append(rowErrs, duplicateLocationNameMsg(nl.Name, prev))
		} else if id, taken := names[nameKey]; taken && id != cur.ID {
			rowErrs = append(rowErrs, "a location named "+quote(nl.Name)+" already exists")
		}
		if nl.Name != "" {
			if _, dup := fileNames[nameKey]; !dup {
				fileNames[nameKey] = n
			}
		}
		for _, m := range rowErrs {
			code := ""
			if strings.HasPrefix(m, "duplicate location \"") || strings.HasPrefix(m, "a location named") {
				code = "duplicate_name"
			}
			fail(n, locationErrColumn(m), m, code)
		}
		if len(rowErrs) > 0 {
			continue
		}
		status := "added"
		if updating {
			nl.ID, nl.OrgID = cur.ID, cur.OrgID
			if nl.EntityID == "" {
				nl.EntityID = ent.ID
			}
			pr.OrgID, pr.LocationID = a.Org.ID, nl.ID
			status = "updated"
			if locationUnchanged(cur, profs[cur.ID], nl, pr) {
				status = "unchanged"
			}
		} else {
			nl.ID, nl.OrgID, nl.EntityID = newID("loc_"), a.Org.ID, ent.ID
			pr.OrgID, pr.LocationID, pr.Jurisdiction = a.Org.ID, nl.ID, Jurisdiction{Status: "unmapped"}
		}
		names[nl.EntityID+"\x00"+strings.ToLower(nl.Name)] = nl.ID
		counts[status]++
		if status != "unchanged" {
			pr.UpdatedAt = now
			plan.Locations, plan.Profiles = append(plan.Locations, nl), append(plan.Profiles, pr)
		}
		rowsOut = append(rowsOut, uploadRow{nl, pr, status})
	}
	// G-01: the Weekly offs sheet is checked before anything is saved; its
	// rows used to be accepted unread.
	sheetCodes := map[string]bool{}
	for code := range seen {
		sheetCodes[code] = true
	}
	for code, l := range byCode {
		if l.EntityID == "" || l.EntityID == ent.ID {
			sheetCodes[strings.ToUpper(code)] = true
		}
	}
	rerrs = append(rerrs, validateWeeklyOffSheet(book, sheetCodes)...)
	if len(rerrs) > 0 {
		// The count is the number of real row problems (it was off by one
		// over 200: the "and N more" line was counted as a problem).
		lines, rowsJSON := splitImportErrors(rerrs)
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_upload", Msg: importErrorSummary(len(rerrs)),
			Extra: map[string]any{"errors": lines, "error_rows": rowsJSON, "error_count": len(rerrs), "errors_csv": string(onboardingErrorCSV(rerrs))}}
	}
	if len(rowsOut) == 0 {
		return validationErr([]string{"the sheet has no location rows"})
	}
	// One store write for the whole file (PG-21): the plan is applied with a
	// name and code index built once, not a scan of the store per row.
	if len(plan.Locations) > 0 {
		if err := s.repo.ApplyOnboardingPlan(plan); err != nil {
			if errors.Is(err, ErrConflict) || errors.Is(err, ErrDuplicateCode) {
				return errf(http.StatusConflict, "duplicate_location", "a location name or code in the file was taken meanwhile; nothing was saved")
			}
			return repoErr(err)
		}
		ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: ent.Version, Action: "locations_uploaded",
			Changes: []FieldChange{{Field: "locations", To: fmt.Sprintf("%d added, %d updated by bulk upload", counts["added"], counts["updated"])}},
			ActorID: a.User.ID, ActorName: a.User.Name, At: now}
		cur, _ := s.repo.Entity(a.Org.ID, ent.ID)
		_ = s.repo.PutEntity(cur, ch, cur.Version) // history only; the entity is unchanged
	}
	out := make([]locationProfileRow, 0, len(rowsOut))
	for _, x := range rowsOut {
		out = append(out, s.locRow(x.loc, x.prof))
	}
	status, msg := http.StatusCreated, "Locations uploaded. Confirm jurisdiction mapping next."
	if counts["added"] == 0 {
		status, msg = http.StatusOK, "No new locations."
		if counts["updated"] == 0 {
			msg = "No change: every location in the file is already up to date."
		}
	}
	s.saveWeeklyOffSheet(a.Org.ID, book)
	writeJSON(w, status, map[string]any{"items": out, "counts": counts, "message": msg})
	return nil
}

// locationSheetWeeklyOffMsg explains why a rich weekly-off pattern is refused
// in the Weekly Off column of the Locations sheet.
func locationSheetWeeklyOffMsg(v string) string {
	return "Weekly Off " + quote(v) + " is not accepted on the Locations sheet: use 5-day, 6-day or staggered here. Put patterns such as 2nd-4th-sat, two-saturdays, half-saturday or alternate on the Weekly offs sheet."
}

func locationSheetWeeklyOffUnknownMsg(v string) string {
	return "Weekly Off " + quote(v) + " is not a weekly-off pattern: leave it blank or use 5-day, 6-day or staggered on the Locations sheet."
}

// weeklyOffAppliesTo are the values of the Applies to column on the Weekly offs sheet.
var weeklyOffAppliesTo = []string{"company", "location", "department", "category"}

// validateWeeklyOffSheet checks every row of the Weekly offs sheet of a
// Locations upload (G-01). codes holds the upper-cased location codes the
// sheet may name: the codes in the same file and the client's existing ones.
// A missing sheet, or one with only a header, is fine. A blank row is skipped.
func validateWeeklyOffSheet(book *xlsxBook, codes map[string]bool) []onboardingRowError {
	var rows [][]xcell
	for _, n := range book.Order {
		if strings.EqualFold(strings.TrimSpace(n), "Weekly offs") {
			rows = book.Sheets[n]
		}
	}
	if len(rows) < 2 {
		return nil
	}
	const sheet = "Weekly offs"
	col := map[string]int{}
	for i, c := range rows[0] {
		col[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.V), "*"))] = i
	}
	var out []onboardingRowError
	for _, req := range []string{"weekly off"} {
		if _, ok := col[req]; !ok {
			return []onboardingRowError{{Sheet: sheet, Row: 1, Column: "Weekly Off", Code: "missing_column",
				Message: "the Weekly offs sheet needs a Weekly Off column"}}
		}
	}
	get := func(r []xcell, name string) string {
		i, ok := col[name]
		if !ok || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i].V)
	}
	bad := func(n int, column, msg, code string) {
		out = append(out, onboardingRowError{Sheet: sheet, Row: n, Column: column, Message: msg, Code: code})
	}
	for i, rw := range rows[1:] {
		n := i + 2
		blank := true
		for _, c := range rw {
			if strings.TrimSpace(c.V) != "" {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		applies := strings.ToLower(get(rw, "applies to"))
		if applies == "" {
			applies = "location" // the importer's long-standing default
		}
		if !contains(weeklyOffAppliesTo, applies) {
			bad(n, "Applies to", "Applies to "+quote(get(rw, "applies to"))+" is not recognised: use company, location, department or category.", "invalid_applies_to")
			continue
		}
		raw := get(rw, "weekly off")
		pat := normaliseWeeklyOffPattern(raw)
		switch {
		case raw == "":
			bad(n, "Weekly Off", "Weekly Off is required on every row of the Weekly offs sheet: use one of "+strings.Join(weeklyOffPatterns, ", ")+".", "weekly_off_required")
		case pat == "":
			bad(n, "Weekly Off", "Weekly Off "+quote(raw)+" is not a weekly-off pattern: use one of "+strings.Join(weeklyOffPatterns, ", ")+".", "weekly_off_invalid")
		}
		day := get(rw, "weekly off day")
		if day != "" && workforce.CanonicalWeekday(day) == "" {
			bad(n, "Weekly Off Day", "Weekly Off Day "+quote(day)+" is not a weekday.", "invalid_weekday")
		} else if pat == "staggered" && day == "" {
			bad(n, "Weekly Off Day", "Weekly Off Day is needed when Weekly Off is staggered (for example Wednesday).", "weekly_off_day_required")
		}
		code := strings.ToUpper(get(rw, "location code"))
		switch applies {
		case "location":
			if code == "" {
				bad(n, "Location Code", "Location Code is required when Applies to is location.", "location_code_required")
			}
		case "department":
			if get(rw, "department") == "" {
				bad(n, "Department", "Department is required when Applies to is department.", "department_required")
			}
		case "category":
			if get(rw, "employee category") == "" {
				bad(n, "Employee Category", "Employee Category is required when Applies to is category.", "employee_category_required")
			}
		}
		if code != "" && !codes[code] {
			bad(n, "Location Code", "Location Code "+quote(get(rw, "location code"))+" is not a location of this company: it is neither on the Locations sheet of this file nor already uploaded.", "unknown_location_code")
		}
	}
	return out
}

// locationSheetOnlyWeeklyOffsMsg: Department and Employee Category are read
// only from the Weekly offs sheet; a value on the Locations sheet would be
// silently ignored, so it is refused instead.
func locationSheetOnlyWeeklyOffsMsg(col, v string) string {
	return col + " " + quote(v) + " on the Locations sheet would be ignored: " + col + " is read only from the Weekly offs sheet. Clear it here and add a row on the Weekly offs sheet."
}

// saveWeeklyOffSheet keeps department and category rules from the Weekly offs sheet.
func (s *Server) saveWeeklyOffSheet(orgID string, book *xlsxBook) {
	var rows [][]xcell
	for _, n := range book.Order {
		if strings.EqualFold(n, "Weekly offs") || strings.EqualFold(n, "Weekly Offs") {
			rows = book.Sheets[n]
		}
	}
	if len(rows) < 2 {
		return
	}
	col := map[string]int{}
	for i, c := range rows[0] {
		col[strings.ToLower(strings.TrimSpace(c.V))] = i
	}
	get := func(r []xcell, name string) string {
		i, ok := col[name]
		if !ok || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i].V)
	}
	pol := s.readWeeklyOff(orgID)
	var rules []weeklyOffRule
	for _, rw := range rows[1:] {
		pat := normaliseWeeklyOffPattern(get(rw, "weekly off"))
		if pat == "" {
			continue
		}
		applies := strings.ToLower(get(rw, "applies to"))
		if applies == "company" {
			pol.Grain, pol.Pattern = "company", pat
			continue
		}
		if applies == "" {
			applies = "location"
		}
		rules = append(rules, weeklyOffRule{Applies: applies, LocationCode: get(rw, "location code"),
			Department: get(rw, "department"), Category: get(rw, "employee category"), Pattern: pat, Day: get(rw, "weekly off day")})
	}
	if len(rules) > 0 {
		pol.Rules = rules
		if pol.Grain == "" {
			pol.Grain = "department"
		}
	}
	_ = s.writeWeeklyOff(orgID, pol)
}
