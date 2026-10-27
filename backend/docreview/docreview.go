// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package docreview is the deterministic engine of the Document Review
// service (docs/project/DOC_REVIEW.md). It has no I/O: the platform layer
// reads the files, resolves the prescribed formats from the register and
// returns library, asks the classifier, and stores the results.
//
// One review pass over a submission runs six steps:
//
//  1. Checklist completeness: which required documents are present.
//  2. Format conformance: each document against its prescribed format
//     (form number, required columns), by comparing headings.
//  3. Content completeness: empty required cells, incomplete rows,
//     employees missing, required particulars of a proof document.
//  4. Cross-document reconciliation (Reconciler): attendance and wage
//     register, wage register and ECR / ESIC, headcount, ghost and
//     left-out employees.
//  5. Figures: PF and ESI deductions on the wage register against the
//     ECR / ESIC contribution files, within a tolerance.
//  6. Validation at the caller's tier (run by the platform layer).
//
// Steps 2, 3, 4 and 5 are deterministic: headings are compared with the
// format library and sums are computed in exact paise. A classifier (rules
// here, an AI model in the platform layer) only suggests a document type,
// always with a confidence and reasons; the user's own label wins.
package docreview

import (
	"fmt"
	"sort"
	"strings"
)

// Document kinds of a checklist item.
const (
	KindTable = "table" // a register or return in a prescribed tabular format
	KindECR   = "ecr"   // EPFO ECR 2.0 text file
	KindESIC  = "esic"  // ESIC monthly contribution file
	KindProof = "proof" // a challan receipt, licence, policy: no tabular format
)

// Roles a document plays in the cross-document checks, from its type.
const (
	RoleWage       = "wage_register"
	RoleAttendance = "attendance_register"
	RoleMaster     = "employee_register"
	RoleECR        = "ecr"
	RoleESIC       = "esic_contribution"
)

// DocTypes is the vocabulary of document types the classifier chooses
// from, with the role each plays in reconciliation ("" = none).
var DocTypes = map[string]string{
	"wage_register":       RoleWage,
	"attendance_register": RoleAttendance,
	"muster_roll":         RoleAttendance,
	"employee_register":   RoleMaster,
	"ecr":                 RoleECR,
	"esic_contribution":   RoleESIC,
	"pf_challan":          "",
	"esi_challan":         "",
	"overtime_register":   "",
	"deduction_register":  "",
	"fines_register":      "",
	"advance_register":    "",
	"leave_register":      "",
	"bonus_register":      "",
	"licence":             "",
	"insurance_policy":    "",
	"registration":        "",
	"wage_slip":           "",
	"other":               "",
}

// Column is one column of a prescribed format.
type Column struct {
	Label    string `json:"label"`
	Binding  string `json:"binding,omitempty"` // Records field, e.g. emp.code, deduct.pf
	Required bool   `json:"required"`          // the heading must be present
	// ValueRequired: every row must have a value (identity, days, wages);
	// other required columns may be blank for an employee (no advance,
	// no fine).
	ValueRequired bool   `json:"value_required,omitempty"`
	Repeat        string `json:"repeat,omitempty"` // "days": the 1..31 daily columns
}

// Format is the prescribed ("required") format of a checklist item, taken
// from the register and returns library.
type Format struct {
	ID       string   `json:"id"`
	FormCode string   `json:"form_code,omitempty"`
	Title    string   `json:"title,omitempty"`
	Act      string   `json:"act,omitempty"`
	State    string   `json:"state,omitempty"`
	RuleRef  string   `json:"rule_ref,omitempty"`
	Columns  []Column `json:"columns"`
}

// Item is one entry of a submission's checklist.
type Item struct {
	Key             string   `json:"key"`
	Label           string   `json:"label"`
	DocType         string   `json:"doc_type"`
	Kind            string   `json:"kind"`
	Required        bool     `json:"required"`
	Format          *Format  `json:"format,omitempty"`
	RequireFormCode bool     `json:"require_form_code"`
	RequiredFields  []string `json:"required_fields,omitempty"` // proof: particulars that must be stated (reference, amount, paid_on, valid_to, …)
}

// Role is the reconciliation role of the item.
func (it Item) Role() string { return DocTypes[it.DocType] }

// Table is the tabular content read from a document.
type Table struct {
	Sheet   string     `json:"sheet,omitempty"`
	Title   []string   `json:"title,omitempty"` // text above the heading row (form number, title)
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
	Source  string     `json:"source"` // xlsx | csv | docx | pdf | ocr
	// LowConfidence counts cells read by OCR below the confidence floor.
	LowConfidence int `json:"low_confidence,omitempty"`
}

// Member is one line of an ECR or ESIC file. Amounts in paise.
type Member struct {
	ID    string `json:"id"` // UAN or IP number
	Name  string `json:"name"`
	Wages int64  `json:"wages"`
	EE    int64  `json:"employee_share"`
	ER    int64  `json:"employer_share"`
	Days  int    `json:"days,omitempty"`
}

// Suggestion is a classifier's judgement of a document's type. It is a
// suggestion only and always carries a confidence and reasons.
type Suggestion struct {
	DocType    string   `json:"doc_type"`
	Confidence float64  `json:"confidence"`
	Reasons    []string `json:"reasons"`
	Source     string   `json:"source"` // rules | ai
	Model      string   `json:"model,omitempty"`
}

// Document is the current version of one uploaded document.
type Document struct {
	ID          string            `json:"id"`
	FileName    string            `json:"file_name"`
	FileKind    string            `json:"file_kind"`          // pdf | png | jpg | xlsx | docx | csv | txt
	Label       string            `json:"label,omitempty"`    // the user's item key, when given
	ItemKey     string            `json:"item_key,omitempty"` // resolved by Assign
	Version     int               `json:"version"`
	Suggestion  *Suggestion       `json:"suggestion,omitempty"`
	Table       *Table            `json:"-"`
	ReadError   string            `json:"read_error,omitempty"`
	Members     []Member          `json:"-"`
	ParseErrors []string          `json:"parse_errors,omitempty"`
	Fields      map[string]string `json:"fields,omitempty"`
}

// Resolver maps a column heading to a Records field binding ("" = none).
type Resolver func(header string) string

// Employee is an entry of the reference roster a caller may send.
type Employee struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	UAN      string `json:"uan,omitempty"`
	ESINo    string `json:"esi_no,omitempty"`
	Category string `json:"category,omitempty"`
}

// Input is everything one review pass needs.
type Input struct {
	Items     []Item
	Docs      []Document
	Resolve   Resolver
	Roster    []Employee
	Tolerance int64   // paise, for the figures step
	MinAIConf float64 // a classifier suggestion below this does not place a document
	Recon     Reconciler
}

// DocResult is the outcome of steps 2 and 3 for one document.
type DocResult struct {
	DocumentID      string            `json:"document_id"`
	ItemKey         string            `json:"item_key"`
	FileName        string            `json:"file_name"`
	Version         int               `json:"version"`
	FormatOK        bool              `json:"format_ok"`
	FormatReasons   []string          `json:"format_reasons"`
	MissingColumns  []string          `json:"missing_columns,omitempty"`
	FormCodeFound   *bool             `json:"form_code_found,omitempty"`
	ContentComplete bool              `json:"content_complete"`
	ContentChecked  bool              `json:"content_checked"`
	ContentGaps     []ContentGap      `json:"content_gaps"`
	Rows            int               `json:"rows"`
	Employees       int               `json:"employees"`
	Bindings        map[string]string `json:"bindings,omitempty"` // heading → field
	Suggestion      *Suggestion       `json:"suggestion,omitempty"`
}

// ContentGap is one missing or incomplete part of a document.
type ContentGap struct {
	Kind      string   `json:"kind"`             // empty_column | incomplete_rows | missing_employees | no_rows | missing_field | low_confidence
	Column    string   `json:"column,omitempty"` // column label or field name
	Count     int      `json:"count"`
	Rows      []int    `json:"rows,omitempty"`      // 1-based data row numbers (first 20)
	Employees []string `json:"employees,omitempty"` // codes or names (first 20)
	Message   string   `json:"message"`
}

// Assignment says where a document was placed on the checklist and why.
type Assignment struct {
	DocumentID string      `json:"document_id"`
	ItemKey    string      `json:"item_key"` // "" = not placed
	By         string      `json:"by"`       // user_label | classifier | none
	Reason     string      `json:"reason"`
	Conflict   *Suggestion `json:"conflict,omitempty"` // the classifier disagreed with the user's label
}

// Result is the outcome of one review pass (before the round rules).
type Result struct {
	Assignments    []Assignment           `json:"assignments"`
	Present        map[string]string      `json:"-"` // item key → document id
	Docs           map[string]*DocResult  `json:"-"` // item key → result
	Reconciliation Reconciliation         `json:"reconciliation"`
	Figures        Figures                `json:"figures"`
	Rows           map[string][]RowRecord `json:"-"` // role → records (for validation)
}

// ---------- step 1: completeness (placing documents on the checklist) ----------

// Assign places each document on a checklist item: the user's label first,
// otherwise the classifier's suggestion when its confidence is high enough.
// When a document of an item was uploaded twice, the newest version wins.
func Assign(items []Item, docs []Document, minConf float64) ([]Assignment, map[string]int) {
	byKey := map[string]Item{}
	byType := map[string][]string{}
	for _, it := range items {
		byKey[it.Key] = it
		byType[it.DocType] = append(byType[it.DocType], it.Key)
	}
	out := make([]Assignment, 0, len(docs))
	placed := map[string]int{} // item key → index into docs
	for i, d := range docs {
		a := Assignment{DocumentID: d.ID, By: "none"}
		sug := d.Suggestion
		switch {
		case d.Label != "" && byKey[d.Label].Key != "":
			a.ItemKey, a.By = d.Label, "user_label"
			a.Reason = "placed on “" + byKey[d.Label].Label + "” by the uploader's label"
			if sug != nil && sug.DocType != "" && sug.DocType != byKey[d.Label].DocType && sug.Confidence >= 0.8 {
				c := *sug
				a.Conflict = &c
				a.Reason += fmt.Sprintf("; the classifier suggests it is a %s (confidence %.0f%%), so please check the label", TypeLabel(sug.DocType), sug.Confidence*100)
			}
		case sug != nil && sug.Confidence >= minConf && len(byType[sug.DocType]) > 0:
			key := byType[sug.DocType][0]
			for _, k := range byType[sug.DocType] { // the first item of that type still empty
				if _, taken := placed[k]; !taken {
					key = k
					break
				}
			}
			a.ItemKey, a.By = key, "classifier"
			a.Reason = fmt.Sprintf("recognised as %s (%s, confidence %.0f%%): %s", TypeLabel(sug.DocType), sug.Source, sug.Confidence*100, strings.Join(sug.Reasons, "; "))
		case sug != nil && sug.DocType != "":
			a.Reason = fmt.Sprintf("not placed: the classifier's best guess is %s at %.0f%% confidence, below the %.0f%% needed; label the document", TypeLabel(sug.DocType), sug.Confidence*100, minConf*100)
		default:
			a.Reason = "not placed: the document type was not recognised; label the document with its checklist item"
		}
		if a.ItemKey != "" {
			if j, ok := placed[a.ItemKey]; !ok || docs[j].Version < d.Version || (docs[j].Version == d.Version && j < i) {
				placed[a.ItemKey] = i
			}
		}
		out = append(out, a)
	}
	return out, placed
}

// TypeLabel is the display name of a document type.
func TypeLabel(t string) string {
	if t == "" {
		return "unknown document"
	}
	return strings.ReplaceAll(t, "_", " ")
}

// ---------- the pass ----------

// Review runs steps 1 to 5 of one pass.
func Review(in Input) Result {
	res := Result{Present: map[string]string{}, Docs: map[string]*DocResult{}, Rows: map[string][]RowRecord{}}
	assign, placed := Assign(in.Items, in.Docs, in.MinAIConf)
	res.Assignments = assign
	tables := map[string]*matchedTable{}
	members := map[string][]Member{}
	for _, it := range in.Items {
		i, ok := placed[it.Key]
		if !ok {
			continue
		}
		d := in.Docs[i]
		res.Present[it.Key] = d.ID
		dr := &DocResult{DocumentID: d.ID, ItemKey: it.Key, FileName: d.FileName, Version: d.Version, ContentGaps: []ContentGap{}, FormatReasons: []string{}, Suggestion: d.Suggestion}
		res.Docs[it.Key] = dr
		switch it.Kind {
		case KindTable:
			mt := checkTableFormat(it, d, in.Resolve, dr)
			if dr.FormatOK {
				checkTableContent(it, mt, in.Roster, dr)
				tables[it.Key] = mt
			}
		case KindECR, KindESIC:
			checkStatFile(it, d, dr)
			if dr.FormatOK {
				members[it.Key] = d.Members
			}
		default:
			checkProof(it, d, dr)
		}
	}
	// records per reconciliation role (format-conforming documents only)
	for _, it := range in.Items {
		role := it.Role()
		if role == "" {
			continue
		}
		if mt := tables[it.Key]; mt != nil {
			res.Rows[role] = append(res.Rows[role], mt.records(it.Key)...)
		}
		if ms, ok := members[it.Key]; ok {
			for _, m := range ms {
				res.Rows[role] = append(res.Rows[role], RowRecord{Doc: it.Key, ID: m.ID, Name: m.Name, Wages: m.Wages, EE: m.EE, ER: m.ER, Days: float64(m.Days), HasDays: m.Days > 0})
			}
		}
	}
	rec := in.Recon
	if rec == nil {
		rec = Builtin{}
	}
	res.Reconciliation = rec.Reconcile(ReconInput{Rows: res.Rows, Roster: in.Roster, Present: rolesPresent(in.Items, res.Docs)})
	res.Figures = CheckFigures(res.Rows, in.Tolerance, rolesPresent(in.Items, res.Docs))
	return res
}

func rolesPresent(items []Item, docs map[string]*DocResult) map[string]bool {
	out := map[string]bool{}
	for _, it := range items {
		if dr := docs[it.Key]; dr != nil && dr.FormatOK && it.Role() != "" {
			out[it.Role()] = true
		}
	}
	return out
}

// ---------- step 2 and 3 for statutory files and proofs ----------

func checkStatFile(it Item, d Document, dr *DocResult) {
	name := map[string]string{KindECR: "EPFO ECR 2.0 text file", KindESIC: "ESIC monthly contribution file"}[it.Kind]
	switch {
	case len(d.ParseErrors) > 0:
		dr.FormatReasons = append(dr.FormatReasons, "not in the "+name+" format: "+strings.Join(first(d.ParseErrors, 5), "; "))
	case len(d.Members) == 0:
		dr.FormatReasons = append(dr.FormatReasons, "no member lines were read; upload the "+name)
	default:
		dr.FormatOK = true
	}
	if !dr.FormatOK {
		return
	}
	dr.ContentChecked = true
	dr.Rows, dr.Employees = len(d.Members), len(d.Members)
	var zero []string
	for _, m := range d.Members {
		if m.Wages == 0 && m.EE == 0 {
			zero = append(zero, m.ID)
		}
	}
	if len(zero) > 0 {
		dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "zero_wages", Count: len(zero), Employees: first(zero, 20),
			Message: fmt.Sprintf("%d member(s) with no wages and no contribution: give the reason (absent, left) or remove them", len(zero))})
	}
	dr.ContentComplete = len(dr.ContentGaps) == 0
}

var fieldLabels = map[string]string{"reference": "reference number (TRRN, challan or policy number)", "amount": "amount", "paid_on": "date of payment",
	"valid_from": "valid from date", "valid_to": "valid to date", "headcount": "number of workers", "licence_no": "licence number"}

// FieldLabel is the display name of a required particular.
func FieldLabel(f string) string {
	if l := fieldLabels[f]; l != "" {
		return l
	}
	return strings.ReplaceAll(f, "_", " ")
}

func checkProof(it Item, d Document, dr *DocResult) {
	switch d.FileKind {
	case "pdf", "png", "jpg", "docx", "xlsx":
		dr.FormatOK = true
	default:
		dr.FormatReasons = append(dr.FormatReasons, "a ."+d.FileKind+" file is not accepted as proof; upload the receipt or certificate as PDF or an image")
		return
	}
	dr.ContentChecked = true
	for _, f := range it.RequiredFields {
		if strings.TrimSpace(d.Fields[f]) == "" {
			dr.ContentGaps = append(dr.ContentGaps, ContentGap{Kind: "missing_field", Column: f, Count: 1, Message: "the " + FieldLabel(f) + " is not stated"})
		}
	}
	dr.ContentComplete = len(dr.ContentGaps) == 0
}

func first(xs []string, n int) []string {
	if len(xs) > n {
		return append(append([]string{}, xs[:n]...), fmt.Sprintf("and %d more", len(xs)-n))
	}
	return xs
}

// sortedKeys returns the keys of m in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
