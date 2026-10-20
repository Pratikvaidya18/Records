// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// RUN09 Missing information requests. A bundle's missing facts are grouped
// by field; a preparer turns chosen fields into a request addressed to one
// member of the organisation (in-app only: nothing is emailed). The
// assignee answers per employee and field in a form, validated with the
// input template's own rules. Accepting the answers creates a NEW dataset
// version (the original is never changed) whose provenance reads
// "supplied via request <id> by <user>". Status (R11.06): prepared (a
// draft only collection writers see) → sent (authorised, with the
// authorising user) → answered → validated (answers checked and applied)
// → resolved (the regenerated output uses them), or rejected.

import (
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"interim-registers/workforce"
)

func (s *Server) registerInfoRequestRoutes() {
	rt := s.router
	rt.addCap("GET", "/requests", "collection.read", s.handleListInfoRequests)
	rt.addCap("GET", "/requests/candidates", "collection.read", s.handleRequestCandidates)
	rt.addCap("POST", "/requests", "collection.write", s.handleCreateInfoRequest)
	rt.addCap("GET", "/requests/{id}", "collection.read", s.handleGetInfoRequest)
	rt.addCap("POST", "/requests/{id}/answer", "collection.respond", s.handleAnswerInfoRequest)
	rt.addCap("POST", "/requests/{id}/decision", "collection.write", s.handleDecideInfoRequest)
	rt.addCap("POST", "/requests/{id}/send", "collection.write", s.handleSendInfoRequest)
	rt.addCap("POST", "/facts/classification/requests", "collection.write", s.handleRaiseClassificationRequest)
}

// requestableField describes a binding that can be asked for.
type requestableField struct {
	Binding string
	Label   string
	Sheet   string // Employees | Monthly
	Col     colSpec
	Month   bool
}

// requestable resolves a binding (emp.<field>, month.<field>, earn.<key>,
// deduct.<key>) to its input template column.
func requestable(binding string) (requestableField, bool) {
	kind, name, ok := strings.Cut(binding, ".")
	if !ok || name == "" {
		return requestableField{}, false
	}
	col := func(sheet, c string) (colSpec, bool) {
		sh, _ := sheetByName(sheet)
		if i := sh.col(c); i >= 0 {
			return sh.Cols[i], true
		}
		return colSpec{}, false
	}
	switch kind {
	case "emp":
		if name == "code" || name == "location_id" {
			return requestableField{}, false
		}
		if c, ok := col("Employees", name); ok {
			return requestableField{Binding: binding, Label: name, Sheet: "Employees", Col: c}, true
		}
	case "month":
		switch name {
		case "employee_code", "location_id", "period", "earnings", "deductions":
			return requestableField{}, false
		}
		if c, ok := col("Monthly", name); ok {
			return requestableField{Binding: binding, Label: name, Sheet: "Monthly", Col: c, Month: true}, true
		}
	case "earn":
		if c, ok := col("Monthly", "earn_"+name); ok {
			return requestableField{Binding: binding, Label: earningLabels[name], Sheet: "Monthly", Col: c, Month: true}, true
		}
	case "deduct":
		if c, ok := col("Monthly", "deduct_"+name); ok {
			return requestableField{Binding: binding, Label: deductionLabels[name], Sheet: "Monthly", Col: c, Month: true}, true
		}
	}
	return requestableField{}, false
}

func kindName(c colSpec) string {
	switch c.Kind {
	case kDate:
		return "date"
	case kMoney:
		return "money"
	case kQty, kInt:
		return "number"
	case kEnum:
		return "enum"
	case kTime:
		return "time"
	case kPeriod:
		return "period"
	}
	return "text"
}

// currentValue reads a binding's value for one employee-month.
func currentValue(f requestableField, e *workforce.Employee, m *workforce.MonthRecord) string {
	kind, name, _ := strings.Cut(f.Binding, ".")
	switch kind {
	case "emp":
		if e == nil {
			return ""
		}
		return structValues(*e)[name]
	case "month":
		if m == nil {
			return ""
		}
		return monthFieldValue(*m, structValues(*m), name)
	case "earn":
		if m != nil {
			return m.Earnings[name]
		}
	case "deduct":
		if m != nil {
			return m.Deductions[name]
		}
	}
	return ""
}

// setValue writes a binding's value (the dataset is a private copy).
func setValue(f requestableField, e *workforce.Employee, m *workforce.MonthRecord, v string) {
	kind, name, _ := strings.Cut(f.Binding, ".")
	switch kind {
	case "emp":
		if e != nil {
			setStructField(e, name, v)
		}
	case "month":
		if m == nil {
			return
		}
		switch name {
		case "gross":
			m.Gross = v
		case "total_deductions":
			m.TotalDeduct = v
		case "net_paid":
			m.NetPaid = v
		default:
			setStructField(m, name, v)
		}
	case "earn":
		if m != nil {
			if m.Earnings == nil {
				m.Earnings = map[string]string{}
			}
			m.Earnings[name] = v
		}
	case "deduct":
		if m != nil {
			if m.Deductions == nil {
				m.Deductions = map[string]string{}
			}
			m.Deductions[name] = v
		}
	}
}

// setStructField sets the string field with json name `name`, whether or
// not it is empty.
func setStructField(p any, name, v string) {
	vals := map[string]string{name: v}
	// clear first so setStructValues (which fills empty fields) applies
	clearStructField(p, name)
	setStructValues(p, vals)
}

// candidateGroup is one field with its employees missing it.
type candidateGroup struct {
	Field     string            `json:"field"`
	Label     string            `json:"label"`
	Kind      string            `json:"kind"`
	Enum      []string          `json:"enum,omitempty"`
	Help      string            `json:"help,omitempty"`
	Registers int               `json:"missing_in_registers"`
	Items     []InfoRequestItem `json:"items"`
	Requested string            `json:"already_requested_in,omitempty"`
}

// candidates computes requestable missing facts of a bundle from its
// dataset: for every reported missing binding, the employees (and months)
// in the bundle's rendered items whose value is blank.
func (s *Server) candidates(a *authCtx, b Bundle) ([]candidateGroup, []map[string]any, *apiError) {
	ds, err := s.repo.Dataset(a.Org.ID, b.Request.DatasetID)
	if err != nil {
		return nil, nil, errf(http.StatusConflict, "dataset_missing", "the bundle's dataset no longer exists")
	}
	agg := map[string]int{}
	type lp struct{ loc, period string }
	scope := map[lp]bool{}
	for _, it := range b.Items {
		if it.Status != "done" {
			continue
		}
		scope[lp{it.LocationID, it.Period}] = true
		for k, n := range it.MissingByBinding {
			agg[k] += n
		}
	}
	emps := map[string]*workforce.Employee{}
	for i := range ds.Employees {
		emps[ds.Employees[i].Code] = &ds.Employees[i]
	}
	var groups []candidateGroup
	var other []map[string]any
	for _, k := range sortedKeys(agg) {
		f, ok := requestable(k)
		if !ok {
			reason := "computed or printed by hand; supply the underlying facts instead"
			if strings.HasPrefix(k, "(unbound)") {
				reason = "the format has no data field for this column yet; it stays blank"
			} else if strings.HasPrefix(k, "att.") || strings.HasPrefix(k, "leave.") || strings.HasPrefix(k, "event.") || strings.HasPrefix(k, "acc.") || strings.HasPrefix(k, "mat.") || strings.HasPrefix(k, "bonus.") {
				reason = "supply this in the input template's own sheet (attendance, leave, events, accidents, maternity or bonus)"
			}
			other = append(other, map[string]any{"binding": k, "missing_in_registers": agg[k], "reason": reason})
			continue
		}
		g := candidateGroup{Field: k, Label: f.Label, Kind: kindName(f.Col), Enum: f.Col.Enum, Help: f.Col.Help, Registers: agg[k], Items: []InfoRequestItem{}}
		seenEmp := map[string]bool{}
		for i := range ds.Months {
			m := &ds.Months[i]
			if !scope[lp{m.LocationID, m.Period}] || !a.inScope(m.LocationID) {
				continue
			}
			e := emps[m.EmployeeCode]
			if !f.Month {
				if seenEmp[m.EmployeeCode] {
					continue
				}
				seenEmp[m.EmployeeCode] = true
			}
			if currentValue(f, e, m) != "" {
				continue
			}
			it := InfoRequestItem{Field: k, Label: f.Label, Kind: g.Kind, Enum: f.Col.Enum, EmployeeCode: m.EmployeeCode, LocationID: m.LocationID}
			if e != nil {
				it.EmployeeName = e.Name
			}
			if f.Month {
				it.Period = m.Period
			}
			g.Items = append(g.Items, it)
		}
		if len(g.Items) == 0 {
			continue
		}
		sort.SliceStable(g.Items, func(i, j int) bool {
			if g.Items[i].EmployeeCode != g.Items[j].EmployeeCode {
				return g.Items[i].EmployeeCode < g.Items[j].EmployeeCode
			}
			return g.Items[i].Period < g.Items[j].Period
		})
		groups = append(groups, g)
	}
	if other == nil {
		other = []map[string]any{}
	}
	if groups == nil {
		groups = []candidateGroup{}
	}
	return groups, other, nil
}

func (s *Server) handleRequestCandidates(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, r.URL.Query().Get("bundle_id"))
	if err != nil {
		return repoErr(err)
	}
	if !bundleInScope(a, b) {
		return errNotFoundAPI
	}
	groups, other, e := s.candidates(a, b)
	if e != nil {
		return e
	}
	reqs, _ := s.repo.ListInfoRequests(a.Org.ID)
	for i := range groups {
		for _, rq := range reqs {
			if rq.BundleID == b.ID && reqPending(rq) && contains(rq.Fields, groups[i].Field) {
				groups[i].Requested = rq.ID
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"bundle_id": b.ID, "dataset_id": b.Request.DatasetID, "groups": groups, "not_requestable": other})
	return nil
}

func (s *Server) infoView(rq InfoRequest, names map[string]string, a *authCtx) map[string]any {
	answered := 0
	for _, it := range rq.Items {
		if it.Value != "" {
			answered++
		}
	}
	hist := make([]map[string]any, 0, len(rq.History))
	for _, h := range rq.History {
		hist = append(hist, map[string]any{"at": h.At, "by": h.By, "by_name": names[h.By], "action": h.Action, "note": h.Note})
	}
	return map[string]any{"id": rq.ID, "bundle_id": rq.BundleID, "dataset_id": rq.DatasetID, "title": rq.Title, "message": rq.Message,
		"assignee_id": rq.AssigneeID, "assignee_name": names[rq.AssigneeID], "due_date": rq.DueDate, "fields": rq.Fields,
		"items": rq.Items, "item_count": len(rq.Items), "answered_count": answered, "status": reqStatus(rq), "kind": reqKind(rq),
		"authorised_by_name": names[rq.AuthorisedBy], "authorised_at": rq.AuthorisedAt, "resolved_by_name": names[rq.ResolvedBy], "resolved_at": rq.ResolvedAt,
		"resolved_bundle_id": rq.ResolvedBundleID, "period": rq.Period, "steps": reqSteps(rq),
		"created_by": rq.CreatedBy, "created_by_name": names[rq.CreatedBy], "created_at": rq.CreatedAt,
		"answered_by_name": names[rq.AnsweredBy], "answered_at": rq.AnsweredAt, "decided_by_name": names[rq.DecidedBy], "decided_at": rq.DecidedAt,
		"decision_note": rq.DecisionNote, "result_dataset_id": rq.ResultDatasetID, "history": hist,
		"assigned_to_me": rq.AssigneeID == a.User.ID, "created_by_me": rq.CreatedBy == a.User.ID,
		"note": reqNote(rq)}
}

// infoVisible: in scope, or addressed to the caller. A prepared request is
// a draft: only members who can write requests see it (R11.06).
func infoVisible(a *authCtx, rq InfoRequest) bool {
	if reqStatus(rq) == reqPrepared && !a.can("collection.write") {
		return false
	}
	return rq.AssigneeID == a.User.ID || scopeCovers(a, rq.LocationIDs)
}

func (s *Server) handleListInfoRequests(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	list, err := s.repo.ListInfoRequests(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	q := r.URL.Query()
	off, lim, pe := reviewPage(r)
	if pe != nil {
		return pe
	}
	names := s.memberNames(a.Org.ID)
	out := []map[string]any{}
	counts := map[string]int{}
	for _, rq := range list {
		if !infoVisible(a, rq) {
			continue
		}
		st := reqStatus(rq)
		counts[st]++
		if rq.AssigneeID == a.User.ID && st == reqSent {
			counts["open_for_me"]++
		}
		switch q.Get("box") {
		case "assigned_to_me":
			if rq.AssigneeID != a.User.ID {
				continue
			}
		case "created_by_me":
			if rq.CreatedBy != a.User.ID {
				continue
			}
		}
		if want := q.Get("status"); want != "" && !reqStatusMatches(rq, want) {
			continue
		}
		if b := q.Get("bundle_id"); b != "" && rq.BundleID != b {
			continue
		}
		v := s.infoView(rq, names, a)
		delete(v, "items")
		out = append(out, v)
	}
	out, page := reviewSlice(out, off, lim)
	writeJSON(w, http.StatusOK, map[string]any{"requests": out, "counts": counts, "page": page})
	return nil
}

func (s *Server) handleCreateInfoRequest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		BundleID   string   `json:"bundle_id"`
		Fields     []string `json:"fields"`
		AssigneeID string   `json:"assignee_id"`
		Title      string   `json:"title"`
		Message    string   `json:"message"`
		DueDate    string   `json:"due_date"`
		// Prepare keeps the request as a draft until it is sent (R11.06).
		Prepare bool `json:"prepare"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if len(req.Fields) == 0 || len(req.Fields) > 40 {
		return errf(http.StatusBadRequest, "invalid_fields", "choose between 1 and 40 fields to request")
	}
	title, ok := cleanText(req.Title, 160)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_title", "title must be at most 160 characters")
	}
	msg, ok := cleanNote(req.Message, 2000)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_message", "message must be at most 2000 characters")
	}
	if req.DueDate != "" && !validDate(req.DueDate) {
		return errf(http.StatusBadRequest, "invalid_due_date", "due_date must be YYYY-MM-DD")
	}
	u, err := s.repo.UserByID(req.AssigneeID)
	if err != nil || u.OrgID != a.Org.ID {
		return errf(http.StatusBadRequest, "invalid_assignee", "the request must be addressed to a member of this organisation")
	}
	if !userCan(u, a.Org.Kind, "collection.respond") {
		return errf(http.StatusBadRequest, "invalid_assignee", "%s's role cannot answer requests", u.Name)
	}
	b, err := s.repo.Bundle(a.Org.ID, req.BundleID)
	if err != nil {
		return repoErr(err)
	}
	if !bundleInScope(a, b) {
		return errNotFoundAPI
	}
	groups, _, e := s.candidates(a, b)
	if e != nil {
		return e
	}
	byField := map[string]candidateGroup{}
	for _, g := range groups {
		byField[g.Field] = g
	}
	existing, _ := s.repo.ListInfoRequests(a.Org.ID)
	var items []InfoRequestItem
	locSet := map[string]bool{}
	for _, f := range req.Fields {
		g, ok := byField[f]
		if !ok {
			return errf(http.StatusBadRequest, "not_missing", "%q is not a requestable missing field of this bundle", f)
		}
		for _, x := range existing {
			if x.BundleID == b.ID && reqPending(x) && contains(x.Fields, f) {
				return &apiError{Status: http.StatusConflict, Code: "duplicate_request", Msg: fmt.Sprintf("%s is already requested in %s", f, x.ID),
					Extra: map[string]any{"request_id": x.ID}}
			}
		}
		for _, it := range g.Items {
			locSet[it.LocationID] = true
		}
		items = append(items, g.Items...)
	}
	if title == "" {
		title = fmt.Sprintf("Missing information for bundle %s (%d field(s))", b.ID, len(req.Fields))
	}
	now := s.now()
	rq := InfoRequest{ID: newID("req_"), OrgID: a.Org.ID, Kind: reqKindFacts, BundleID: b.ID, DatasetID: b.Request.DatasetID, Title: title, Message: msg,
		AssigneeID: u.ID, DueDate: req.DueDate, Fields: req.Fields, Items: items, LocationIDs: sortedKeys(locSet),
		CreatedBy: a.User.ID, CreatedAt: now, History: []ApprovalEvent{{At: now, By: a.User.ID, Action: "created", Note: "addressed to " + u.Name}}}
	reqOpen(&rq, a.User.ID, now, req.Prepare)
	if err := s.repo.PutInfoRequest(rq); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, s.infoView(rq, s.memberNames(a.Org.ID), a))
	return nil
}

func (s *Server) infoFor(a *authCtx, id string) (InfoRequest, *apiError) {
	rq, err := s.repo.InfoRequest(a.Org.ID, id)
	if err != nil {
		return rq, repoErr(err)
	}
	if !infoVisible(a, rq) {
		return rq, errNotFoundAPI
	}
	return rq, nil
}

func (s *Server) handleGetInfoRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	rq, e := s.infoFor(a, p["id"])
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, s.infoView(rq, s.memberNames(a.Org.ID), a))
	return nil
}

func (s *Server) handleAnswerInfoRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Answers []struct {
			Index int    `json:"index"`
			Value string `json:"value"`
		} `json:"answers"`
		Submit bool `json:"submit"` // false = save draft (status stays open)
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	rq, e := s.infoFor(a, p["id"])
	if e != nil {
		return e
	}
	if rq.AssigneeID != a.User.ID {
		return errf(http.StatusForbidden, "not_assignee", "only %s can answer this request", s.memberNames(a.Org.ID)[rq.AssigneeID])
	}
	if st := reqStatus(rq); st != reqSent && st != reqAnswered {
		return errf(http.StatusConflict, "request_closed", "this request is %s", st)
	}
	var errs []uploadError
	vals := map[int]string{}
	for _, an := range req.Answers {
		if an.Index < 0 || an.Index >= len(rq.Items) {
			return errf(http.StatusBadRequest, "invalid_index", "answer index %d is out of range", an.Index)
		}
		it := rq.Items[an.Index]
		raw := strings.TrimSpace(an.Value)
		if raw == "" {
			vals[an.Index] = ""
			continue
		}
		if reqKind(rq) == reqKindClass {
			if !contains(it.Enum, raw) {
				errs = append(errs, uploadError{Sheet: "classification", Row: an.Index, Column: it.Field, Message: "choose one of " + strings.Join(it.Enum, ", ")})
				continue
			}
			vals[an.Index] = raw
			continue
		}
		f, _ := requestable(it.Field)
		v, msg := normCell(f.Col, xcell{V: raw})
		if msg != "" {
			errs = append(errs, uploadError{Sheet: it.EmployeeCode, Row: an.Index, Column: it.Field, Message: msg})
			continue
		}
		if it.Field == "emp.uan" && !uanRe(v) {
			errs = append(errs, uploadError{Sheet: it.EmployeeCode, Row: an.Index, Column: it.Field, Message: "UAN must be 12 digits"})
			continue
		}
		vals[an.Index] = v
	}
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_answers", Msg: fmt.Sprintf("%d answer(s) need correcting; nothing was saved", len(errs)),
			Extra: map[string]any{"errors": errs}}
	}
	now := s.now()
	rq, err := s.repo.UpdateInfoRequest(a.Org.ID, rq.ID, func(x *InfoRequest) error {
		if st := reqStatus(*x); st != reqSent && st != reqAnswered {
			return errAlreadyDecided
		}
		for i, v := range vals {
			x.Items[i].Value = v
		}
		if req.Submit {
			n := 0
			for _, it := range x.Items {
				if it.Value != "" {
					n++
				}
			}
			if n == 0 {
				return errNoAnswers
			}
			x.Status, x.AnsweredBy, x.AnsweredAt = reqAnswered, a.User.ID, &now
			x.History = append(x.History, ApprovalEvent{At: now, By: a.User.ID, Action: "answered", Note: fmt.Sprintf("%d of %d values supplied", n, len(x.Items))})
		}
		return nil
	})
	switch err {
	case nil:
	case errAlreadyDecided:
		return errf(http.StatusConflict, "request_closed", "this request was already decided")
	case errNoAnswers:
		return errf(http.StatusUnprocessableEntity, "no_answers", "supply at least one value before submitting")
	default:
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.infoView(rq, s.memberNames(a.Org.ID), a))
	return nil
}

var errNoAnswers = errNoChangeT("no answers")

// handleDecideInfoRequest moves an answered request on: validate (the
// answers are checked and applied: a new dataset version for facts, the
// organisation's decisions for a classification request), reject (with a
// reason), or resolve a validated request.
func (s *Server) handleDecideInfoRequest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Decision string `json:"decision"` // validate (or accept) | reject | resolve
		Note     string `json:"note"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if req.Decision == "accept" {
		req.Decision = "validate"
	}
	if req.Decision != "validate" && req.Decision != "reject" && req.Decision != "resolve" {
		return errf(http.StatusBadRequest, "invalid_decision", "decision must be validate, reject or resolve")
	}
	note, ok := cleanNote(req.Note, 1000)
	if !ok || (req.Decision == "reject" && note == "") {
		return errf(http.StatusBadRequest, "note_required", "a rejection needs a reason (at most 1000 characters)")
	}
	rq, e := s.infoFor(a, p["id"])
	if e != nil {
		return e
	}
	if req.Decision == "resolve" {
		return s.resolveInfoRequest(w, a, rq, note)
	}
	if reqStatus(rq) != reqAnswered {
		return errf(http.StatusConflict, "not_answered", "only an answered request can be validated or rejected (it is %s)", reqStatus(rq))
	}
	now := s.now()
	newDS := ""
	if req.Decision == "validate" {
		var e *apiError
		if newDS, e = s.applyInfoRequest(a, rq); e != nil {
			return e
		}
	}
	status := map[string]string{"validate": reqValidated, "reject": reqRejected}[req.Decision]
	rq, err := s.repo.UpdateInfoRequest(a.Org.ID, rq.ID, func(x *InfoRequest) error {
		if reqStatus(*x) != reqAnswered {
			return errAlreadyDecided
		}
		x.Status, x.DecidedBy, x.DecidedAt, x.DecisionNote, x.ResultDatasetID = status, a.User.ID, &now, note, newDS
		x.History = append(x.History, ApprovalEvent{At: now, By: a.User.ID, Action: status, Note: note})
		return nil
	})
	if err == errAlreadyDecided {
		return errf(http.StatusConflict, "already_decided", "this request was already decided")
	}
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.infoView(rq, s.memberNames(a.Org.ID), a))
	return nil
}

// applyInfoRequest applies validated answers: a new dataset version for a
// facts request (the original is never changed), the organisation's
// decisions for a classification request. It returns the new dataset id.
func (s *Server) applyInfoRequest(a *authCtx, rq InfoRequest) (string, *apiError) {
	if reqKind(rq) == reqKindClass {
		return "", s.applyClassificationAnswers(a, rq)
	}
	ds, err := s.repo.Dataset(a.Org.ID, rq.DatasetID)
	if err != nil {
		return "", errf(http.StatusConflict, "dataset_missing", "the request's dataset no longer exists")
	}
	names := s.memberNames(a.Org.ID)
	v, n := applyAnswers(ds, rq)
	if n == 0 {
		return "", errf(http.StatusUnprocessableEntity, "no_answers", "the request has no supplied values")
	}
	v.ID, v.CreatedAt, v.ParentID = newID("ds_"), s.now(), ds.ID
	v.Provenance = fmt.Sprintf("supplied via request %s by %s", rq.ID, names[rq.AnsweredBy])
	v.Name = truncate(ds.Name+" · v"+fmt.Sprint(datasetVersionNumber(s, a.Org.ID, ds)+1)+" (request "+rq.ID+")", 160)
	v.SourceHash = "sha256:" + bHashParts("dataset-version-v1", ds.SourceHash, rq.ID, rq.AnsweredBy)
	if err := s.repo.PutDataset(v); err != nil {
		return "", repoErr(err)
	}
	return v.ID, nil
}

// applyAnswers returns a deep copy of ds with the supplied values set and
// the number of values applied. Month records carry the provenance.
func applyAnswers(ds workforce.Dataset, rq InfoRequest) (workforce.Dataset, int) {
	v := ds
	v.Employees = append([]workforce.Employee(nil), ds.Employees...)
	v.Months = make([]workforce.MonthRecord, len(ds.Months))
	for i, m := range ds.Months {
		m.Earnings = bCloneMap(m.Earnings)
		m.Deductions = bCloneMap(m.Deductions)
		v.Months[i] = m
	}
	v.Periods = append([]string(nil), ds.Periods...)
	n := 0
	for _, it := range rq.Items {
		if it.Value == "" {
			continue
		}
		f, ok := requestable(it.Field)
		if !ok {
			continue
		}
		var e *workforce.Employee
		for i := range v.Employees {
			if v.Employees[i].Code == it.EmployeeCode {
				e = &v.Employees[i]
				break
			}
		}
		var m *workforce.MonthRecord
		if f.Month {
			for i := range v.Months {
				x := &v.Months[i]
				if x.EmployeeCode == it.EmployeeCode && x.LocationID == it.LocationID && x.Period == it.Period {
					m = x
					break
				}
			}
			if m == nil {
				continue
			}
			m.Source = strings.TrimSpace(m.Source + "; " + it.Field + " supplied via request " + rq.ID)
		} else if e == nil {
			continue
		}
		setValue(f, e, m, it.Value)
		n++
	}
	return v, n
}

func bCloneMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// datasetVersionNumber counts the dataset's ancestors (v1 = original).
func datasetVersionNumber(s *Server, orgID string, ds workforce.Dataset) int {
	n := 1
	for p := ds.ParentID; p != "" && n < 100; n++ {
		x, err := s.repo.Dataset(orgID, p)
		if err != nil {
			break
		}
		p = x.ParentID
	}
	return n
}

// clearStructField empties the string field with json name `name`.
func clearStructField(p any, name string) {
	rv := reflect.ValueOf(p).Elem()
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		if strings.Split(rt.Field(i).Tag.Get("json"), ",")[0] == name && rt.Field(i).Type.Kind() == reflect.String {
			rv.Field(i).SetString("")
		}
	}
}
