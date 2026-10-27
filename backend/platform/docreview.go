// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Document Review service (workstream DR; docs/project/DOC_REVIEW.md).
//
// A calling module (the audit tool, contractor compliance, notices,
// onboarding, …) opens a submission with a checklist, the vendor or auditee
// uploads documents (through the API or in MySpace), and each review pass
// runs the deterministic engine in package docreview: completeness, format
// against the register and returns library, content, reconciliation,
// figures, then F's validation engine at the caller's tier. The resubmission
// loop, escalation to a human auditor (H's tasks), the audit trail, webhook
// callbacks and the MySpace card are here.
//
// Reuse: headings resolve through S's header dictionary and B's curated
// aliases (drResolve); tables come from U's intake converters and OCR
// (drExtract); ECR and ESIC files from Y's parsers (ccParseECR,
// ccParseESIC); the prescribed format from D's library (s.lib); validation
// from F (s.compFor); escalations are H's WorkTasks; settings are K's.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"interim-registers/docreview"
	"interim-registers/svc"
	"interim-registers/svc/reconciliation"
	"interim-registers/svc/validation"
	"interim-registers/workforce"
)

// DRClassifier is the AI service's document classifier. It only suggests:
// every answer must carry a confidence and reasons, and the uploader's own
// label always wins. Wire it with SetDocReviewClassifier.
type DRClassifier interface {
	ClassifyDocument(ctx context.Context, orgID string, d docreview.Document, items []docreview.Item) (*docreview.Suggestion, error)
}

// SetDocReviewClassifier installs the AI classifier (nil = rules only).
func (s *Server) SetDocReviewClassifier(c DRClassifier) {
	s.dr.mu.Lock()
	s.dr.ai = c
	s.dr.mu.Unlock()
}

func (s *Server) drClassifier() DRClassifier {
	s.dr.mu.Lock()
	defer s.dr.mu.Unlock()
	return s.dr.ai
}

// drResolve maps a heading to a Records field binding through B's curated
// aliases, the owner's synonym dictionary and S's header dictionary.
func drResolve(h string) string {
	k := mapLabel(h)
	if k == "" {
		return ""
	}
	target := curatedAliases[k]
	if target == "" {
		if sy, ok := ownerSynonymIndex[k]; ok && sy.Target != nil {
			target = *sy.Target
		}
	}
	if target == "" {
		target = ownerCanonical[k]
	}
	if target == "" && recordsDict != nil {
		if m, ok := recordsDict.lookup(k); ok && !m.Ambiguous {
			target = m.Entry.Target
		}
	}
	if target == "" {
		return ""
	}
	return mappedFieldKey(target)
}

// ---------- checklist ----------

type drItemInput struct {
	Key             string   `json:"key"`
	Label           string   `json:"label"`
	DocType         string   `json:"doc_type"`
	Kind            string   `json:"kind"`
	Required        *bool    `json:"required"`
	FormatID        string   `json:"format_id"`
	RequiredColumns []string `json:"required_columns"`
	RequireFormCode *bool    `json:"require_form_code"`
	RequiredFields  []string `json:"required_fields"`
}

var drKeyRe = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// drValueFields must have a value in every row of a register; other
// required columns may be blank for an employee (no advance, no fine).
var drValueFields = map[string]bool{"emp.code": true, "emp.name": true, "emp.father_or_spouse": true, "emp.gender": true, "emp.dob": true, "emp.doj": true,
	"emp.designation": true, "emp.skill_category": true, "month.days_worked": true, "month.rate_of_wages": true, "earn.basic": true, "month.gross": true,
	"month.net_paid": true, "month.payment_date": true}

var drOptionalHeading = regexp.MustCompile(`(?i)^\s*(remarks?|signature|sign|initials?|thumb impression)`)

// drFormat builds the prescribed format of an item from the library entry.
func drFormat(e workforce.FormatEntry, required []string) (*docreview.Format, []string) {
	f := &docreview.Format{ID: e.ID, FormCode: e.FormCode, Title: e.Title, Act: e.Act, State: e.State, RuleRef: e.RuleRef}
	want := map[string]bool{}
	for _, r := range required {
		want[docreview.Norm(r)] = false
	}
	days := false
	for _, c := range e.Columns {
		if c.Repeat == "days" || strings.HasPrefix(c.Binding, "att.day:") || strings.HasPrefix(c.Binding, "att.in:") || strings.HasPrefix(c.Binding, "att.out:") {
			if !days {
				f.Columns = append(f.Columns, docreview.Column{Label: "Daily attendance (1 to 31)", Repeat: "days", Required: len(required) == 0})
				days = true
			}
			continue
		}
		label := strings.TrimSpace(c.Label)
		if label == "" {
			continue
		}
		req := c.Binding != "" && !strings.HasPrefix(c.Binding, "calc.") && !strings.HasPrefix(c.Binding, "sign.") && c.Binding != "blank_by_design" && !drOptionalHeading.MatchString(label)
		if len(required) > 0 {
			_, req = want[docreview.Norm(label)]
			if req {
				want[docreview.Norm(label)] = true
			}
		}
		f.Columns = append(f.Columns, docreview.Column{Label: label, Binding: c.Binding, Required: req, ValueRequired: req && drValueFields[c.Binding]})
	}
	var unknown []string
	for _, r := range required {
		if !want[docreview.Norm(r)] {
			unknown = append(unknown, r)
		}
	}
	return f, unknown
}

func (s *Server) drItem(in drItemInput) (docreview.Item, error) {
	it := docreview.Item{Key: strings.TrimSpace(in.Key), DocType: strings.TrimSpace(in.DocType), Kind: strings.TrimSpace(in.Kind), Required: in.Required == nil || *in.Required}
	if !drKeyRe.MatchString(it.Key) {
		return it, fmt.Errorf("item key %q must be 1-40 lower-case letters, digits or _", in.Key)
	}
	label, ok := cleanText(in.Label, 160)
	if !ok || label == "" {
		return it, fmt.Errorf("item %s: label is required (plain text, at most 160 characters)", it.Key)
	}
	it.Label = label
	if _, ok := docreview.DocTypes[it.DocType]; !ok {
		return it, fmt.Errorf("item %s: doc_type must be one of %s", it.Key, strings.Join(drDocTypeList(), ", "))
	}
	if it.Kind == "" {
		switch {
		case it.DocType == "ecr":
			it.Kind = docreview.KindECR
		case it.DocType == "esic_contribution":
			it.Kind = docreview.KindESIC
		case in.FormatID != "":
			it.Kind = docreview.KindTable
		default:
			it.Kind = docreview.KindProof
		}
	}
	switch it.Kind {
	case docreview.KindTable:
		e, ok := s.lib.Get(strings.TrimSpace(in.FormatID))
		if !ok {
			return it, fmt.Errorf("item %s: format_id %q is not in the register and returns library (GET /api/v2/library)", it.Key, in.FormatID)
		}
		f, unknown := drFormat(e, in.RequiredColumns)
		if len(unknown) > 0 {
			return it, fmt.Errorf("item %s: required_columns not in %s: %s", it.Key, e.ID, strings.Join(unknown, ", "))
		}
		it.Format = f
		it.RequireFormCode = in.RequireFormCode == nil || *in.RequireFormCode
	case docreview.KindECR, docreview.KindESIC:
	case docreview.KindProof:
		for _, f := range in.RequiredFields {
			if !drKeyRe.MatchString(f) {
				return it, fmt.Errorf("item %s: required field %q must be a lower-case name", it.Key, f)
			}
			it.RequiredFields = append(it.RequiredFields, f)
		}
	default:
		return it, fmt.Errorf("item %s: kind must be table, ecr, esic or proof", it.Key)
	}
	return it, nil
}

func drDocTypeList() []string {
	out := make([]string, 0, len(docreview.DocTypes))
	for k := range docreview.DocTypes {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func drItemByKey(sub DRSubmission, key string) (docreview.Item, bool) {
	for _, it := range sub.Items {
		if it.Key == key {
			return it, true
		}
	}
	return docreview.Item{}, false
}

// ---------- reading documents ----------

// drFileKind checks an upload: H's evidence rules for PDF, images and
// Office files; plain text for an ECR (.txt) or a CSV.
func drFileKind(name string, b []byte) (string, error) {
	ext := strings.ToLower(name)
	if i := strings.LastIndex(ext, "."); i >= 0 {
		ext = ext[i+1:]
	}
	if ext == "txt" || ext == "csv" {
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return "", fmt.Errorf("the .%s file is not plain text", ext)
		}
		if len(b) > ccStatMaxBytes {
			return "", fmt.Errorf("the .%s file is larger than %d MB", ext, ccStatMaxBytes>>20)
		}
		return ext, nil
	}
	return hDetectKind(name, b)
}

var drContentTypes = map[string]string{"txt": "text/plain; charset=utf-8", "csv": "text/csv; charset=utf-8"}

func drContentType(kind string) string {
	if c := drContentTypes[kind]; c != "" {
		return c
	}
	return hEvidenceKinds[kind]
}

// drTableFromRows finds the heading row (the row matching most columns of
// the format, else the first row with three or more text cells), the title
// lines above it and the data rows below.
func drTableFromRows(sheet string, rows [][]string, f *docreview.Format) *docreview.Table {
	best, bestScore := -1, 0
	for i := 0; i < len(rows) && i < 25; i++ {
		filled := 0
		for _, c := range rows[i] {
			if strings.TrimSpace(c) != "" {
				filled++
			}
		}
		if filled < 2 {
			continue
		}
		score := filled
		if f != nil {
			score = 0
			for _, c := range f.Columns {
				for _, h := range rows[i] {
					if docreview.Norm(h) != "" && (docreview.Norm(h) == docreview.Norm(c.Label) || docreview.Similarity(h, c.Label) >= 0.75) {
						score += 10
						break
					}
				}
			}
			score += filled
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return nil
	}
	t := &docreview.Table{Sheet: sheet, Headers: append([]string{}, rows[best]...), Rows: [][]string{}}
	for _, r := range rows[:best] {
		line := strings.TrimSpace(strings.Join(r, " "))
		if line != "" {
			t.Title = append(t.Title, line)
		}
	}
	for _, r := range rows[best+1:] {
		empty := true
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				empty = false
				break
			}
		}
		if !empty {
			t.Rows = append(t.Rows, r)
		}
	}
	return t
}

func drXLSXTable(data []byte, f *docreview.Format) (*docreview.Table, error) {
	book, err := readXLSX(data)
	if err != nil {
		return nil, err
	}
	var pick *docreview.Table
	for _, name := range book.Order {
		var rows [][]string
		for _, r := range book.Sheets[name] {
			row := make([]string, len(r))
			for i, c := range r {
				row[i] = c.V
			}
			rows = append(rows, row)
		}
		t := drTableFromRows(name, rows, f)
		if t != nil && (pick == nil || len(t.Rows) > len(pick.Rows) && pick.Sheet == "") {
			pick = t
		}
		if pick != nil {
			break
		}
	}
	return pick, nil
}

// drExtract reads a document's content for the engine.
func (s *Server) drExtract(ctx context.Context, orgID string, sub DRSubmission, d DRDocument, data []byte) docreview.Document {
	out := docreview.Document{ID: d.ID, FileName: d.FileName, FileKind: d.FileKind, Label: d.Label, Version: d.Version, Fields: d.Fields}
	it, labelled := drItemByKey(sub, d.Label)
	var f *docreview.Format
	if labelled {
		f = it.Format
	}
	esicLike := func(name string, b []byte) {
		at := ccMonthEnd(firstNonEmptyStr(sub.Period, time.Now().UTC().Format("2006-01")))
		ee, er, ok := s.ccESIRates(at)
		if !ok {
			at = ""
		}
		sf, errs := ccParseESIC(name, b, ee, er, at)
		drMembers(&out, sf, errs)
	}
	switch d.FileKind {
	case "txt":
		sf, errs := ccParseECR(d.FileName, data)
		drMembers(&out, sf, errs)
		return out
	case "csv":
		if labelled && it.Kind == docreview.KindESIC {
			esicLike(d.FileName, data)
			return out
		}
		r := csv.NewReader(bytes.NewReader(data))
		r.FieldsPerRecord, r.LazyQuotes = -1, true
		rows, err := r.ReadAll()
		if err != nil {
			out.ReadError = "the CSV file could not be read"
			return out
		}
		out.Table = drTableFromRows("", rows, f)
		out.Table = drSourced(out.Table, "csv")
	case "xlsx":
		if labelled && it.Kind == docreview.KindESIC {
			esicLike(d.FileName, data)
			return out
		}
		t, err := drXLSXTable(data, f)
		if err != nil {
			out.ReadError = "the workbook could not be read: " + err.Error()
			return out
		}
		out.Table = drSourced(t, "xlsx")
	case "docx", "pdf":
		if labelled && it.Kind == docreview.KindProof {
			return out // proofs are not read as tables
		}
		res, ae := intakeNormalise(ctx, d.FileName, data)
		if ae == nil && res.format == "xlsx" {
			t, err := drXLSXTable(res.data, f)
			if err == nil {
				out.Table = drSourced(t, d.FileKind)
			}
		} else if ae != nil && d.FileKind == "pdf" {
			out.ReadError = "no table could be read from the PDF (" + ae.Msg + ")"
			s.drOCR(ctx, orgID, &out, d, data, f)
		} else if ae != nil {
			out.ReadError = ae.Msg
		}
	case "png", "jpg":
		if labelled && it.Kind == docreview.KindProof {
			return out
		}
		s.drOCR(ctx, orgID, &out, d, data, f)
	}
	// an unlabelled spreadsheet that looks like the ESIC template
	if out.Table != nil && !labelled && (d.FileKind == "xlsx" || d.FileKind == "csv") && drLooksESIC(out.Table.Headers) {
		esicLike(d.FileName, data)
		out.Table = nil
	}
	return out
}

func drSourced(t *docreview.Table, src string) *docreview.Table {
	if t != nil {
		t.Source = src
	}
	return t
}

// drESICHeads are the ESIC monthly contribution template's columns (the
// same as statfiles' parser; headings compare without a parenthesised note).
var drESICHeads = []string{"IP Number", "IP Name", "No of Days for which wages paid/payable during the month", "Total Monthly Wages",
	"Reason Code for Zero workings days", "Last Working Day"}

var drParenRe = regexp.MustCompile(`\([^)]*\)`)

func drNormHead(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(drParenRe.ReplaceAllString(s, " "))), " ")
}

func drLooksESIC(h []string) bool {
	hit := 0
	for _, x := range h {
		n := drNormHead(x)
		for _, c := range drESICHeads {
			if n == drNormHead(c) {
				hit++
			}
		}
	}
	return hit >= 4
}

// drOCR reads a scan through U's OCR when it is configured; values below
// the confidence floor are counted and reported as needing confirmation.
func (s *Server) drOCR(ctx context.Context, orgID string, out *docreview.Document, d DRDocument, data []byte, f *docreview.Format) {
	a := &authCtx{User: User{ID: "system", Name: "Document review"}, Org: orgView{ID: orgID}, caps: map[string]bool{}}
	res, rec, ae := s.intakeOCR(ctx, a, d.FileName, d.FileKind, data, false)
	if ae != nil {
		if out.ReadError == "" {
			out.ReadError = "the scan could not be read: " + ae.Msg
		}
		return
	}
	t, err := drXLSXTable(res.data, f)
	if err != nil || t == nil {
		return
	}
	t.Source = "ocr"
	if rec != nil {
		t.LowConfidence = rec.Flagged
	}
	out.Table, out.ReadError = t, ""
}

func drMembers(out *docreview.Document, sf *CCStatFile, errs []string) {
	if len(errs) > 0 || sf == nil {
		out.ParseErrors = errs
		return
	}
	for _, m := range sf.Members {
		out.Members = append(out.Members, docreview.Member{ID: m.ID, Name: m.Name, Wages: m.Wages, EE: m.EE, ER: m.ER, Days: m.Days})
	}
}

func firstNonEmptyStr(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// drClassify asks the rules, then the AI classifier when the rules are not
// sure. The more confident suggestion is kept; either is only a suggestion.
func (s *Server) drClassify(ctx context.Context, orgID string, d docreview.Document, items []docreview.Item) *docreview.Suggestion {
	sug := docreview.ClassifyRules(d, items, drResolve)
	if ai := s.drClassifier(); ai != nil && sug.Confidence < 0.9 {
		if got, err := ai.ClassifyDocument(ctx, orgID, d, items); err == nil && got != nil && got.Confidence > 0 && got.Confidence <= 1 && len(got.Reasons) > 0 {
			if _, ok := docreview.DocTypes[got.DocType]; ok && got.Confidence > sug.Confidence {
				g := *got
				g.Source = "ai"
				return &g
			}
		} else if err != nil {
			log.Printf("platform: docreview AI classifier: %v", err)
		}
	}
	return &sug
}

// ---------- the review pass ----------

// drCurrentDocs returns the submission's current document versions.
func drCurrentDocs(x *drState, orgID, subID string) []DRDocument {
	var out []DRDocument
	for _, d := range x.Documents {
		if d.OrgID == orgID && d.SubmissionID == subID && !d.Superseded {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UploadedAt.Before(out[j].UploadedAt) || out[i].UploadedAt.Equal(out[j].UploadedAt) && out[i].ID < out[j].ID
	})
	return out
}

// drRunRound runs one review pass and everything that follows it: the
// round rules, escalations, the trail, MySpace and the webhook.
func (s *Server) drRunRound(orgID, subID, actor string) (docreview.Status, error) {
	st, err := s.drStore()
	if err != nil {
		return docreview.Status{}, err
	}
	var sub DRSubmission
	var docs []DRDocument
	st.read(func(x *drState) {
		sub = x.Submissions[subID]
		docs = drCurrentDocs(x, orgID, subID)
	})
	if sub.ID == "" || sub.OrgID != orgID {
		return docreview.Status{}, ErrNotFound
	}
	pol := s.drPolicyFor(orgID)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var in docreview.Input
	in.Items, in.Resolve, in.Roster, in.Tolerance, in.MinAIConf = sub.Items, drResolve, sub.Roster, pol.Tolerance, pol.MinConf
	sugs := map[string]*docreview.Suggestion{}
	raw, rawNames := map[string][]byte{}, map[string]string{} // document id → bytes of the statutory files, for the reconciliation service
	for _, d := range docs {
		data, err := s.hEvidenceBytes(RecordEvidence{ID: d.ID, OrgID: orgID, SHA256: d.SHA256})
		ed := docreview.Document{ID: d.ID, FileName: d.FileName, FileKind: d.FileKind, Label: d.Label, Version: d.Version, Fields: d.Fields}
		if err != nil {
			ed.ReadError = "the stored file failed its integrity check; upload it again"
		} else {
			ed = s.drExtract(ctx, orgID, sub, d, data)
		}
		if d.Label == "" { // unlabelled: the classifier suggests where it belongs
			ed.Suggestion = s.drClassify(ctx, orgID, ed, sub.Items)
			if it := drItemForType(sub.Items, ed.Suggestion); it != nil && it.Kind == docreview.KindESIC && len(ed.Members) == 0 && err == nil {
				d2 := d
				d2.Label = it.Key
				ed2 := s.drExtract(ctx, orgID, sub, d2, data)
				ed.Members, ed.ParseErrors, ed.Table = ed2.Members, ed2.ParseErrors, nil
			}
			sugs[d.ID] = ed.Suggestion
		} else {
			sg := docreview.ClassifyRules(ed, sub.Items, drResolve) // recorded for the conflict check only
			ed.Suggestion = &sg
			sugs[d.ID] = &sg
		}
		if err == nil && (d.FileKind == "txt" || d.FileKind == "csv" || d.FileKind == "xlsx") {
			raw[d.ID], rawNames[d.ID] = data, d.FileName
		}
		in.Docs = append(in.Docs, ed)
	}
	res := docreview.Review(in)
	files, names := map[string][]byte{}, map[string]string{}
	for _, it := range sub.Items {
		if dr := res.Docs[it.Key]; dr != nil && dr.FormatOK && (it.Kind == docreview.KindECR || it.Kind == docreview.KindESIC) {
			files[it.Key], names[it.Key] = raw[dr.DocumentID], rawNames[dr.DocumentID]
		}
	}
	s.drReconcileService(orgID, sub, &res, files, names, pol.Tolerance)
	round := sub.Round + 1
	states, events := docreview.Advance(sub.Items, sub.States, res, pol.Limits)
	val := s.drValidate(orgID, sub, res)
	status := docreview.Summarize(sub.Items, states, &res, val, round, pol.Limits)
	now := s.now()

	err = st.mutate(func(x *drState) error {
		cur := x.Submissions[subID]
		cur.Round, cur.States, cur.Status, cur.Busy, cur.UpdatedAt = round, states, status, false, now
		cur.Rounds = append(cur.Rounds, DRRound{N: round, At: now, By: actor, Assignments: res.Assignments, Docs: res.Docs, Reconciliation: res.Reconciliation, Figures: res.Figures, Validation: val, Events: events, States: states})
		if len(cur.Rounds) > 20 {
			cur.Rounds = cur.Rounds[len(cur.Rounds)-20:]
		}
		cur.trail(now, actor, "round_started", "", fmt.Sprintf("round %d of %d with %d document(s)", round, pol.Limits.Max(), len(docs)))
		for _, a := range res.Assignments {
			detail := a.Reason
			if s := sugs[a.DocumentID]; s != nil {
				detail += fmt.Sprintf(" [classifier %s: %s, confidence %.2f]", s.Source, firstNonEmptyStr(s.DocType, "none"), s.Confidence)
			}
			cur.trail(now, actor, "document_placed", a.ItemKey, a.DocumentID+": "+detail)
		}
		for _, e := range events {
			cur.trail(now, "docreview", e.Kind, e.ItemKey, e.Detail)
		}
		cur.trail(now, "docreview", "reconciliation", "", res.Reconciliation.Service+": "+res.Reconciliation.Status)
		cur.trail(now, "docreview", "figures", "", res.Figures.Status)
		if val != nil {
			cur.trail(now, "docreview", "validation", "", fmt.Sprintf("tier %s: ran %v, %d finding(s), %d error(s)", val.Tier, val.Ran, val.Findings, val.Blocking))
		}
		cur.trail(now, "docreview", "outcome", "", status.State+" / "+status.Compliance)
		x.Submissions[subID] = cur
		sub = cur
		return nil
	})
	if err != nil {
		return status, err
	}
	for _, e := range events {
		if e.Kind == "escalated" {
			s.drEscalate(orgID, subID, e.ItemKey, e.Detail)
		}
	}
	s.auditSystem(orgID, "docreview.round", subID, fmt.Sprintf("round %d: %s / %s", round, status.State, status.Compliance))
	s.drNotifyParticipants(sub, status)
	event := "docreview.round_completed"
	switch status.State {
	case "completed":
		event = "docreview.completed"
	case "with_auditor":
		event = "docreview.escalated"
	}
	s.drQueueWebhook(sub, event)
	return status, nil
}

func drItemForType(items []docreview.Item, sg *docreview.Suggestion) *docreview.Item {
	if sg == nil {
		return nil
	}
	for i := range items {
		if items[i].DocType == sg.DocType {
			return &items[i]
		}
	}
	return nil
}

// drDataset builds the canonical wage register of a submission: the wage
// register's rows, days from the attendance register when the wage register
// has none, and particulars from the employee register.
func drDataset(orgID string, sub DRSubmission, res docreview.Result) (workforce.Dataset, workforce.Location, string) {
	loc := workforce.Location{ID: "drloc", OrgID: orgID, Name: sub.Title, State: sub.State, EstablishmentTypes: []string{"shop", "commercial"}}
	ds := workforce.Dataset{ID: "dr_" + sub.ID, OrgID: orgID, Name: "Document review " + sub.ID, Origin: "api", Periods: []string{sub.Period}}
	wage := res.Rows[docreview.RoleWage]
	if len(wage) == 0 {
		return ds, loc, "no wage register in the prescribed format was submitted"
	}
	if !validPeriod(sub.Period) {
		return ds, loc, "the submission has no wage period"
	}
	att := map[string]docreview.RowRecord{}
	for _, r := range res.Rows[docreview.RoleAttendance] {
		att[strings.ToLower(firstNonEmptyStr(r.Code, r.Name))] = r
	}
	master := map[string]docreview.RowRecord{}
	for _, r := range res.Rows[docreview.RoleMaster] {
		master[strings.ToLower(firstNonEmptyStr(r.Code, r.Name))] = r
	}
	seen := map[string]bool{}
	for i, r := range wage {
		code := firstNonEmptyStr(r.Code, r.UAN, r.ESINo, fmt.Sprintf("ROW%d", i+1))
		if seen[code] {
			continue
		}
		seen[code] = true
		emp := workforce.Employee{Code: code, Name: r.Name, UAN: r.UAN, ESINo: r.ESINo, SkillCategory: drSkill(r.Category), LocationID: loc.ID}
		drFillEmployee(&emp, r.Raw)
		if m, ok := master[strings.ToLower(firstNonEmptyStr(r.Code, r.Name))]; ok { // particulars from the employee register
			drFillEmployee(&emp, m.Raw)
		}
		ds.Employees = append(ds.Employees, emp)
		m := workforce.MonthRecord{EmployeeCode: code, LocationID: loc.ID, Period: sub.Period, Earnings: map[string]string{}, Deductions: map[string]string{}}
		days := r.Days
		if !r.HasDays {
			if a, ok := att[strings.ToLower(firstNonEmptyStr(r.Code, r.Name))]; ok && a.HasDays {
				days = a.Days
			}
		}
		if days > 0 || r.HasDays {
			m.DaysWorked = trimFloat(days)
		}
		for k, val := range r.Raw {
			amt, ok := docreview.ParseAmount(val)
			if !ok {
				continue
			}
			switch {
			case strings.HasPrefix(k, "earn."):
				m.Earnings[strings.TrimPrefix(k, "earn.")] = fmtMoney(amt)
			case strings.HasPrefix(k, "deduct."):
				m.Deductions[strings.TrimPrefix(k, "deduct.")] = fmtMoney(amt)
			case k == "month.gross":
				m.Gross = fmtMoney(amt)
			case k == "month.net_paid":
				m.NetPaid = fmtMoney(amt)
			case k == "month.rate_of_wages":
				m.RateOfWages = fmtMoney(amt)
			}
		}
		ds.Months = append(ds.Months, m)
	}
	return ds, loc, ""
}

// drSvcOptions are Records' call options for the tenant at the
// submission's verified tier (the entitlement is signed by Records).
func (s *Server) drSvcOptions(orgID, tier string) (svc.CallOptions, bool) {
	if s.svc == nil {
		return svc.CallOptions{}, false
	}
	o := svc.CallOptions{Tenant: orgID, RequestID: newID("req_")}
	if s.svc.entKey != nil && validTier(tier) {
		if tok, err := svc.SignEntitlement(s.svc.entKey, svc.Entitlement{Tenant: orgID, Tier: tier, Issuer: "records-docreview", Expires: s.now().Add(5 * time.Minute)}); err == nil {
			o.Entitlement = tok
		}
	}
	return o, true
}

// drValidate is step 6: the validation service (workstream F's engine) at
// the submission's tier, capped at the organisation's plan, over the wage
// register. Without the services it calls the engine directly and says so.
func (s *Server) drValidate(orgID string, sub DRSubmission, res docreview.Result) *docreview.Validation {
	v := &docreview.Validation{Tier: sub.Tier, RequestedTier: sub.Tier, Remarks: []string{}}
	have, _, err := s.effectiveTier(orgID)
	if err == nil && tierRank[have] < tierRank[sub.Tier] {
		v.Tier = have
		v.NotOnPlan = fmt.Sprintf("Validation ran at the %s tier: the %s tier was asked for but the organisation's plan is %s.", have, sub.Tier, have)
	}
	if v.Tier == "" {
		v.Tier = workforce.TierFree
	}
	ds, loc, why := drDataset(orgID, sub, res)
	if why != "" {
		v.Note = "not run: " + why
		return v
	}
	v.Employees = len(ds.Employees)
	if o, ok := s.drSvcOptions(orgID, v.Tier); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var out validation.Response
		if err := s.svc.c.Call(ctx, validation.Name, "validate", o, validation.Request{Dataset: &ds, Locations: []workforce.Location{loc}, Periods: []string{sub.Period}}, &out); err != nil {
			v.Note = "not run: the validation service failed (" + err.Error() + ")"
			return v
		}
		v.Ran, v.Service, v.Tier = true, "svc/validation/v1", out.Tier
		v.ChecksRun, v.ChecksPassed, v.Findings = out.Summary.ChecksRun, out.Summary.ChecksPassed, out.Summary.Findings
		v.Blocking = out.Summary.BySeverity["critical"] + out.Summary.BySeverity["error"]
		for _, g := range out.Groups {
			if len(v.Remarks) == 12 {
				v.Remarks = append(v.Remarks, fmt.Sprintf("and %d more group(s) of findings", len(out.Groups)-12))
				break
			}
			sev := g.Severity
			if sev != "" {
				sev = strings.ToUpper(sev[:1]) + sev[1:]
			}
			line := sev + ": " + g.Message
			if g.Count > 1 {
				line += fmt.Sprintf(" (%d employees)", g.Count)
			} else if len(g.Employees) == 1 {
				line += " (" + g.Employees[0] + ")"
			}
			v.Remarks = append(v.Remarks, line)
		}
		if len(out.NotRun) > 0 && v.NotOnPlan == "" {
			var parts []string
			for _, n := range out.NotRun {
				parts = append(parts, fmt.Sprintf("%d %s-tier rule(s)", n.Rules, n.Tier))
			}
			v.NotOnPlan = "Not run on this plan: " + strings.Join(parts, ", ") + "."
		}
		return v
	}
	rep, err := safeCall(func() workforce.ValidationReport {
		return s.compFor(orgID).Validate(ds, []workforce.Location{loc}, []string{sub.Period}, v.Tier)
	})
	if err != nil {
		v.Note = "not run: the validation engine failed (" + err.Error() + ")"
		return v
	}
	v.Ran, v.Service, v.ChecksRun, v.ChecksPassed, v.Findings = true, "engine (services not configured)", rep.ChecksRun, rep.ChecksPassed, len(rep.Findings)
	for _, f := range rep.Findings {
		if f.Severity == "critical" || f.Severity == "error" {
			v.Blocking++
		}
		if len(v.Remarks) < 12 {
			who := ""
			if f.Employee != "" {
				who = " (" + f.Employee + ")"
			}
			v.Remarks = append(v.Remarks, strings.ToUpper(f.Severity[:1])+f.Severity[1:]+": "+f.Message+who)
		}
	}
	if len(rep.Findings) > len(v.Remarks) {
		v.Remarks = append(v.Remarks, fmt.Sprintf("and %d more finding(s)", len(rep.Findings)-len(v.Remarks)))
	}
	if rep.PlanStatement != "" && v.NotOnPlan == "" {
		v.NotOnPlan = rep.PlanStatement
	}
	return v
}

// drReconcileService is step 4 through the reconciliation service: the
// wage register against the attendance summary, the ECR and the ESIC file
// as uploaded. Its comparisons are added to the built-in checks, which
// keep the employee-register and roster checks the service does not make.
func (s *Server) drReconcileService(orgID string, sub DRSubmission, res *docreview.Result, files map[string][]byte, names map[string]string, tol int64) {
	ds, loc, why := drDataset(orgID, sub, *res)
	o, ok := s.drSvcOptions(orgID, sub.Tier)
	if why != "" || !ok {
		return
	}
	req := reconciliation.Request{Period: sub.Period, WageRegister: ds, Locations: []workforce.Location{loc}}
	req.TolerancePaise = &tol
	if rows := res.Rows[docreview.RoleAttendance]; len(rows) > 0 {
		att := &reconciliation.Attendance{}
		for _, r := range rows {
			if r.HasDays {
				att.Rows = append(att.Rows, reconciliation.AttendanceRow{EmployeeCode: firstNonEmptyStr(r.Code, r.Name), DaysPresent: r.Days, Category: drSkill(r.Category)})
			}
		}
		req.Attendance = att
	}
	for _, it := range sub.Items {
		data, ok := files[it.Key]
		if !ok {
			continue
		}
		f := &reconciliation.File{FileName: names[it.Key], ContentBase64: base64.StdEncoding.EncodeToString(data)}
		switch it.Kind {
		case docreview.KindECR:
			req.ECR = f
		case docreview.KindESIC:
			req.ESIC = f
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var out reconciliation.Response
	if err := s.svc.c.Call(ctx, reconciliation.Name, "reconcile", o, req, &out); err != nil {
		res.Reconciliation.Checks = append(res.Reconciliation.Checks, docreview.Check{ID: "svc_reconciliation", Label: "Reconciliation service", Status: "not_run",
			Detail: "not run: the reconciliation service failed (" + err.Error() + ")", Issues: []docreview.Issue{}})
		return
	}
	res.Reconciliation.Service = "svc/reconciliation/v1 + " + res.Reconciliation.Service
	for _, c := range out.Comparisons {
		ch := docreview.Check{ID: "svc:" + c.Pair, Label: strings.ReplaceAll(c.Left, "_", " ") + " and " + strings.ReplaceAll(c.Right, "_", " ") + " (reconciliation service)",
			Status: "ok", Detail: fmt.Sprintf("%d and %d, %d matched", c.LeftCount, c.RightCount, c.Matched), Issues: []docreview.Issue{}}
		for _, d := range c.Differences {
			kind := d.Kind
			switch d.Kind {
			case "extra":
				kind = "ghost_employee"
				if c.Pair != "attendance~wage_register" {
					kind = "not_in_wage_register"
				}
			case "mismatch":
				kind = "mismatch_" + firstNonEmptyStr(d.Field, "value")
			}
			ch.Issues = append(ch.Issues, docreview.Issue{Kind: kind, Employee: d.Employee, Detail: d.Message})
		}
		if len(ch.Issues) > 0 {
			ch.Status = "mismatch"
			res.Reconciliation.Status = "mismatch"
		} else if res.Reconciliation.Status == "not_run" {
			res.Reconciliation.Status = "ok"
		}
		res.Reconciliation.Checks = append(res.Reconciliation.Checks, ch)
	}
	for _, p := range out.Problems {
		res.Reconciliation.Checks = append(res.Reconciliation.Checks, docreview.Check{ID: "svc:file_problem", Label: "Reconciliation service: file problem", Status: "not_run", Detail: p, Issues: []docreview.Issue{}})
	}
}

// drFillEmployee copies an employee's particulars read from a register
// into the validation record; values already set are kept.
func drFillEmployee(e *workforce.Employee, raw map[string]string) {
	set := func(dst *string, v string) {
		if *dst == "" {
			*dst = v
		}
	}
	for k, v := range raw {
		switch k {
		case "emp.father_or_spouse":
			set(&e.FatherOrSpouse, v)
		case "emp.gender":
			set(&e.Gender, strings.ToUpper(v[:1]))
		case "emp.dob":
			set(&e.DOB, v)
		case "emp.doj":
			set(&e.DOJ, v)
		case "emp.dol":
			set(&e.DOL, v)
		case "emp.designation":
			set(&e.Designation, v)
		case "emp.department":
			set(&e.Department, v)
		case "emp.uan":
			set(&e.UAN, v)
		case "emp.esi_no":
			set(&e.ESINo, v)
		case "emp.pf_no":
			set(&e.PFNo, v)
		case "emp.address":
			set(&e.Address, v)
		case "emp.skill_category":
			set(&e.SkillCategory, drSkill(v))
		}
	}
}

func drSkill(c string) string {
	n := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(c)), "-", " ")
	switch n {
	case "unskilled", "semi skilled", "skilled", "highly skilled":
		return strings.ReplaceAll(n, " ", "_")
	}
	// the Code on Wages employee register's codes (Form I: HS/S/SS/US)
	return map[string]string{"hs": "highly_skilled", "s": "skilled", "ss": "semi_skilled", "us": "unskilled"}[n]
}

func trimFloat(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" {
		return "0"
	}
	return s
}

// drEscalate opens H's task for the auditor; the task id is kept on the item.
func (s *Server) drEscalate(orgID, subID, key, detail string) {
	st, err := s.drStore()
	if err != nil {
		return
	}
	var sub DRSubmission
	st.read(func(x *drState) { sub = x.Submissions[subID] })
	if sub.States[key].TaskID != "" {
		return
	}
	owner, ok := s.drAuditor(sub)
	if !ok {
		log.Printf("platform: docreview %s: no auditor to escalate %s to", subID, key)
		return
	}
	it, _ := drItemByKey(sub, key)
	days := s.kTaskSLA(orgID).Days["high"]
	if days <= 0 {
		days = 5
	}
	now := s.now()
	t := WorkTask{ID: newID("tsk_"), OrgID: orgID, Title: truncate("Document review: decide on “"+it.Label+"” ("+sub.Title+")", 200), Type: "audit_fix", Severity: "high", Status: "new",
		Period: sub.Period, Link: WorkTaskLink{Type: "none", ID: subID, Label: "Document review " + subID + " · item " + key},
		Checklist: []string{"Open the document in MySpace (Document review card)", "Accept or reject it with a note"},
		Summary:   truncate(detail, 2000), OwnerID: owner.ID, OwnerName: owner.Name, DueDate: now.AddDate(0, 0, days).Format("2006-01-02"), SLADays: days,
		Comments: []WorkTaskComment{}, Attachments: []string{}, CreatedBy: "system", CreatedAt: now, UpdatedAt: now,
		History: []ScopeHistoryEntry{{At: now, By: "system", ByName: "Document review", Action: "created", Note: "escalated after the format rounds were used up"}}}
	if err := s.repo.PutWorkTask(t); err != nil {
		log.Printf("platform: docreview escalation task: %v", err)
		return
	}
	_ = st.mutate(func(x *drState) error {
		cur := x.Submissions[subID]
		is := cur.States[key]
		is.TaskID = t.ID
		cur.States[key] = is
		for i := range cur.Status.Items {
			if cur.Status.Items[i].Key == key {
				cur.Status.Items[i].TaskID = t.ID
			}
		}
		cur.trail(now, "docreview", "task_created", key, "task "+t.ID+" for "+owner.Name)
		x.Submissions[subID] = cur
		return nil
	})
	_ = s.repo.AppendChat(ChatMessage{ID: newID("msg_"), OrgID: orgID, UserID: owner.ID, Role: "assistant",
		Text: "“" + it.Label + "” in " + sub.Title + " was not in the prescribed format after the last round. It is with you to decide.",
		Card: drCard(sub), CreatedAt: now}, chatKeep)
}

// drAuditor is the named auditor, else the organisation's first
// administrator who may decide (docreview.audit).
func (s *Server) drAuditor(sub DRSubmission) (User, bool) {
	if sub.AuditorID != "" {
		if u, ok := s.hMember(sub.OrgID, sub.AuditorID); ok {
			return u, true
		}
	}
	users, err := s.repo.ListUsers(sub.OrgID)
	if err != nil {
		return User{}, false
	}
	o, err := s.repo.Org(sub.OrgID)
	if err != nil {
		return User{}, false
	}
	sort.Slice(users, func(i, j int) bool { return users[i].CreatedAt.Before(users[j].CreatedAt) })
	for _, u := range users {
		if d, ok := effectiveRole(u, o.Kind); ok && contains(d.Caps, "docreview.audit") {
			return u, true
		}
	}
	return User{}, false
}

func drCard(sub DRSubmission) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"type": "doc_review", "submission_id": sub.ID, "title": truncate(sub.Title, 120), "module": sub.Module})
	return b
}

// drNotifyParticipants puts the review card in each participant's MySpace.
func (s *Server) drNotifyParticipants(sub DRSubmission, st docreview.Status) {
	lines := docreview.Remarks(st)
	text := sub.Title + ": " + strings.Join(lines[:min(len(lines), 3)], " ")
	for _, p := range sub.Participants {
		_ = s.repo.AppendChat(ChatMessage{ID: newID("msg_"), OrgID: sub.OrgID, UserID: p.UserID, Role: "assistant", Text: truncate(text, chatMaxText), Card: drCard(sub), CreatedAt: s.now()}, chatKeep)
	}
}
