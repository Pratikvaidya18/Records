// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package docreview

// The resubmission loop, the machine-readable status and the remarks.
//
// Every review pass is a round. Steps 1 to 3 each allow Limits rounds
// (the settings docreview.max_rounds_*):
//   - completeness: a required document still missing after the last
//     round is recorded as missing and the submission is non-compliant;
//   - format: a document still not in the prescribed format after the last
//     round goes to a human auditor (status with_auditor);
//   - content: a document still incomplete after the last round is
//     accepted as it is and marked non-compliant where required content is
//     missing.
// Reconciliation, figures and validation findings are reported every
// round; they do not ask for another round, and they make a finished
// submission non-compliant.

import (
	"fmt"
	"strings"
)

// Item statuses.
const (
	StOK                 = "ok"
	StMissing            = "missing"             // awaiting resubmission
	StMissingFinal       = "missing_final"       // rounds used up: non-compliant
	StOptionalMissing    = "optional_not_given"  // not required
	StRejectedFormat     = "rejected_format"     // awaiting resubmission in the prescribed format
	StWithAuditor        = "with_auditor"        // format rounds used up: a human decides
	StIncomplete         = "incomplete"          // awaiting resubmission with the missing content
	StAcceptedIncomplete = "accepted_incomplete" // content rounds used up: accepted, non-compliant
	StAuditorAccepted    = "auditor_accepted"    // the auditor accepted the document
	StAuditorRejected    = "auditor_rejected"    // the auditor rejected it: non-compliant
)

// Awaiting reports whether the status waits for the submitter.
func Awaiting(st string) bool { return st == StMissing || st == StRejectedFormat || st == StIncomplete }

// Limits are the round limits of steps 1 to 3.
type Limits struct {
	Completeness int `json:"completeness"`
	Format       int `json:"format"`
	Content      int `json:"content"`
}

// Max is the largest of the limits (the round counter's denominator).
func (l Limits) Max() int {
	m := l.Completeness
	if l.Format > m {
		m = l.Format
	}
	if l.Content > m {
		m = l.Content
	}
	return m
}

// ItemState is one checklist item's state across rounds.
type ItemState struct {
	Key           string   `json:"key"`
	Label         string   `json:"label"`
	Required      bool     `json:"required"`
	Status        string   `json:"status"`
	DocumentID    string   `json:"document_id,omitempty"`
	FileName      string   `json:"file_name,omitempty"`
	MissingRounds int      `json:"missing_rounds"`
	FormatRounds  int      `json:"format_rounds"`
	ContentRounds int      `json:"content_rounds"`
	Reasons       []string `json:"reasons"`
	TaskID        string   `json:"task_id,omitempty"` // the auditor's task (H)
	Decision      string   `json:"auditor_decision,omitempty"`
	DecisionNote  string   `json:"auditor_note,omitempty"`
}

// Event is one decision of a round, for the audit trail.
type Event struct {
	Kind    string `json:"kind"` // missing | missing_final | format_rejected | escalated | incomplete | accepted_incomplete | accepted | kept_with_auditor
	ItemKey string `json:"item_key"`
	Detail  string `json:"detail"`
}

// Advance applies one pass's result to the item states.
func Advance(items []Item, prev map[string]ItemState, res Result, lim Limits) (map[string]ItemState, []Event) {
	next := map[string]ItemState{}
	var ev []Event
	add := func(kind, key, detail string) { ev = append(ev, Event{Kind: kind, ItemKey: key, Detail: detail}) }
	for _, it := range items {
		st := prev[it.Key]
		st.Key, st.Label, st.Required = it.Key, it.Label, it.Required
		st.Reasons = []string{}
		dr := res.Docs[it.Key]
		switch {
		case st.Status == StWithAuditor || st.Status == StAuditorAccepted || st.Status == StAuditorRejected:
			// a human has the item; later uploads do not take it back
			add("kept_with_auditor", it.Key, "the item stays with the auditor ("+st.Status+")")
		case dr == nil && !it.Required:
			st.Status, st.DocumentID, st.FileName = StOptionalMissing, "", ""
		case dr == nil:
			st.MissingRounds++
			st.DocumentID, st.FileName = "", ""
			if st.MissingRounds >= lim.Completeness {
				st.Status = StMissingFinal
				st.Reasons = append(st.Reasons, fmt.Sprintf("not submitted after %d round(s); recorded as missing", st.MissingRounds))
				add("missing_final", it.Key, st.Reasons[0])
			} else {
				st.Status = StMissing
				st.Reasons = append(st.Reasons, "not submitted yet")
				add("missing", it.Key, fmt.Sprintf("round %d of %d: not submitted", st.MissingRounds, lim.Completeness))
			}
		case !dr.FormatOK:
			st.DocumentID, st.FileName = dr.DocumentID, dr.FileName
			st.FormatRounds++
			st.Reasons = append(st.Reasons, dr.FormatReasons...)
			if st.FormatRounds >= lim.Format {
				st.Status = StWithAuditor
				add("escalated", it.Key, fmt.Sprintf("not in the prescribed format after %d round(s); sent to a human auditor: %s", st.FormatRounds, strings.Join(dr.FormatReasons, "; ")))
			} else {
				st.Status = StRejectedFormat
				add("format_rejected", it.Key, fmt.Sprintf("round %d of %d: %s", st.FormatRounds, lim.Format, strings.Join(dr.FormatReasons, "; ")))
			}
		case !dr.ContentComplete:
			st.DocumentID, st.FileName = dr.DocumentID, dr.FileName
			st.ContentRounds++
			for _, g := range dr.ContentGaps {
				st.Reasons = append(st.Reasons, g.Message)
			}
			if st.ContentRounds >= lim.Content {
				st.Status = StAcceptedIncomplete
				add("accepted_incomplete", it.Key, fmt.Sprintf("still incomplete after %d round(s); accepted as submitted and marked non-compliant: %s", st.ContentRounds, strings.Join(st.Reasons, "; ")))
			} else {
				st.Status = StIncomplete
				add("incomplete", it.Key, fmt.Sprintf("round %d of %d: %s", st.ContentRounds, lim.Content, strings.Join(st.Reasons, "; ")))
			}
		default:
			st.DocumentID, st.FileName = dr.DocumentID, dr.FileName
			if st.Status != StOK {
				add("accepted", it.Key, "in the prescribed format and complete")
			}
			st.Status = StOK
		}
		next[it.Key] = st
	}
	return next, ev
}

// Validation is step 6's summary, filled by the platform layer.
type Validation struct {
	Tier          string   `json:"tier"`
	RequestedTier string   `json:"requested_tier,omitempty"`
	Ran           bool     `json:"ran"`
	Service       string   `json:"service,omitempty"` // svc/validation/v1, or the engine when the services are not configured
	Employees     int      `json:"employees"`
	ChecksRun     int      `json:"checks_run"`
	ChecksPassed  int      `json:"checks_passed"`
	Findings      int      `json:"findings"`
	Blocking      int      `json:"blocking"` // critical or error findings
	Remarks       []string `json:"remarks"`
	NotOnPlan     string   `json:"not_on_plan,omitempty"`
	Note          string   `json:"note,omitempty"`
}

// Status is the machine-readable status of a submission.
type Status struct {
	State           string          `json:"state"`      // draft | in_review | awaiting_resubmission | with_auditor | completed
	Compliance      string          `json:"compliance"` // pending | compliant | non_compliant | with_auditor
	Round           int             `json:"round"`
	MaxRounds       int             `json:"max_rounds"`
	Limits          Limits          `json:"limits"`
	Required        int             `json:"required"`
	Submitted       int             `json:"submitted"`
	FormatOK        int             `json:"format_ok"`
	ContentComplete int             `json:"content_complete"`
	Remaining       []Ref           `json:"remaining"`
	Rejected        []Ref           `json:"rejected"`
	Incomplete      []Ref           `json:"incomplete"`
	WithAuditor     []Ref           `json:"with_auditor"`
	Items           []ItemState     `json:"items"`
	Reconciliation  *Reconciliation `json:"reconciliation,omitempty"`
	Figures         *Figures        `json:"figures,omitempty"`
	Validation      *Validation     `json:"validation,omitempty"`
	Reasons         []string        `json:"non_compliance_reasons"`
}

// Ref names an item in a status list.
type Ref struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	DocumentID string   `json:"document_id,omitempty"`
	FileName   string   `json:"file_name,omitempty"`
	Reasons    []string `json:"reasons,omitempty"`
}

// Summarize builds the status from the item states and the last result.
func Summarize(items []Item, states map[string]ItemState, res *Result, val *Validation, round int, lim Limits) Status {
	st := Status{Round: round, MaxRounds: lim.Max(), Limits: lim, Remaining: []Ref{}, Rejected: []Ref{}, Incomplete: []Ref{}, WithAuditor: []Ref{}, Items: []ItemState{}, Reasons: []string{}}
	awaiting, auditor := false, false
	for _, it := range items {
		s, ok := states[it.Key]
		if !ok {
			s = ItemState{Key: it.Key, Label: it.Label, Required: it.Required, Status: StMissing, Reasons: []string{"not submitted yet"}}
			if !it.Required {
				s.Status = StOptionalMissing
			}
		}
		st.Items = append(st.Items, s)
		ref := Ref{Key: it.Key, Label: it.Label, DocumentID: s.DocumentID, FileName: s.FileName, Reasons: s.Reasons}
		if it.Required {
			st.Required++
		}
		if s.DocumentID != "" {
			st.Submitted++
		}
		dr := (*DocResult)(nil)
		if res != nil {
			dr = res.Docs[it.Key]
		}
		formatOK := (dr != nil && dr.FormatOK) || s.Status == StAuditorAccepted
		if formatOK && s.DocumentID != "" {
			st.FormatOK++
		}
		if (dr != nil && dr.FormatOK && dr.ContentComplete) || s.Status == StAuditorAccepted {
			st.ContentComplete++
		}
		switch s.Status {
		case StMissing, StMissingFinal:
			if it.Required {
				st.Remaining = append(st.Remaining, ref)
			}
		case StRejectedFormat:
			st.Rejected = append(st.Rejected, ref)
		case StIncomplete, StAcceptedIncomplete:
			st.Incomplete = append(st.Incomplete, ref)
		case StWithAuditor:
			st.WithAuditor = append(st.WithAuditor, ref)
		}
		if Awaiting(s.Status) {
			awaiting = true
		}
		if s.Status == StWithAuditor {
			auditor = true
		}
		switch s.Status {
		case StMissingFinal:
			st.Reasons = append(st.Reasons, it.Label+": not submitted")
		case StAcceptedIncomplete:
			st.Reasons = append(st.Reasons, it.Label+": incomplete ("+strings.Join(s.Reasons, "; ")+")")
		case StAuditorRejected:
			st.Reasons = append(st.Reasons, it.Label+": rejected by the auditor"+noteSuffix(s.DecisionNote))
		}
	}
	if res != nil {
		r, f := res.Reconciliation, res.Figures
		st.Reconciliation, st.Figures = &r, &f
		for _, c := range r.Checks {
			if c.Status == "mismatch" {
				st.Reasons = append(st.Reasons, c.Label+": "+issueSummary(c.Issues))
			}
		}
		for _, c := range f.Checks {
			if c.Status == "mismatch" {
				st.Reasons = append(st.Reasons, c.Label+": "+c.Detail)
			}
		}
	}
	if val != nil {
		st.Validation = val
		if val.Blocking > 0 {
			st.Reasons = append(st.Reasons, fmt.Sprintf("validation at the %s tier: %d error(s)", val.Tier, val.Blocking))
		}
	}
	switch {
	case round == 0:
		st.State, st.Compliance = "draft", "pending"
	case awaiting:
		st.State, st.Compliance = "awaiting_resubmission", "pending"
	case auditor:
		st.State, st.Compliance = "with_auditor", "with_auditor"
	case len(st.Reasons) > 0:
		st.State, st.Compliance = "completed", "non_compliant"
	default:
		st.State, st.Compliance = "completed", "compliant"
	}
	return st
}

func noteSuffix(n string) string {
	if n == "" {
		return ""
	}
	return " (" + n + ")"
}

func issueSummary(is []Issue) string {
	count := map[string]int{}
	var order []string
	for _, i := range is {
		if count[i.Kind] == 0 {
			order = append(order, i.Kind)
		}
		count[i.Kind]++
	}
	var parts []string
	for _, k := range order {
		parts = append(parts, fmt.Sprintf("%d %s", count[k], strings.ReplaceAll(k, "_", " ")))
	}
	return strings.Join(parts, ", ")
}

func names(rs []Ref) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Label)
	}
	return strings.Join(out, "; ")
}

// Remarks turns a status into lines ready for a "remarks" field.
func Remarks(st Status) []string {
	var out []string
	if st.Round == 0 {
		return []string{fmt.Sprintf("%d of %d required documents uploaded; not reviewed yet.", st.Submitted, st.Required)}
	}
	n := st.Required
	out = append(out, fmt.Sprintf("Round %d of %d.", st.Round, st.MaxRounds))
	if len(st.Remaining) == 0 {
		out = append(out, fmt.Sprintf("All %d required documents submitted.", n))
	} else {
		out = append(out, fmt.Sprintf("%d of %d documents submitted; %d remaining: %s.", n-len(st.Remaining), n, len(st.Remaining), names(st.Remaining)))
	}
	if bad := len(st.Rejected) + len(st.WithAuditor); bad > 0 {
		out = append(out, fmt.Sprintf("%d of %d documents are not in the prescribed format.", bad, st.Submitted))
		for _, r := range append(append([]Ref{}, st.Rejected...), st.WithAuditor...) {
			out = append(out, "- "+r.Label+": "+strings.Join(r.Reasons, "; "))
		}
	}
	if len(st.Incomplete) > 0 {
		out = append(out, fmt.Sprintf("%d document(s) are incomplete:", len(st.Incomplete)))
		for _, r := range st.Incomplete {
			out = append(out, "- "+r.Label+": "+strings.Join(r.Reasons, "; "))
		}
	}
	if len(st.WithAuditor) > 0 {
		out = append(out, fmt.Sprintf("%d document(s) are with a human auditor after %d rounds: %s.", len(st.WithAuditor), st.Limits.Format, names(st.WithAuditor)))
	}
	if r := st.Reconciliation; r != nil {
		if len(r.Ghosts) > 0 {
			out = append(out, fmt.Sprintf("Possible ghost employees (%d): %s.", len(r.Ghosts), strings.Join(r.Ghosts, ", ")))
		}
		if len(r.LeftOut) > 0 {
			out = append(out, fmt.Sprintf("Employees left out (%d): %s.", len(r.LeftOut), strings.Join(r.LeftOut, ", ")))
		}
		for _, c := range r.Checks {
			if c.Status == "mismatch" {
				out = append(out, c.Label+": "+issueSummary(c.Issues)+".")
			}
		}
	}
	if f := st.Figures; f != nil {
		for _, c := range f.Checks {
			if c.Status == "mismatch" {
				out = append(out, c.Label+": "+c.Detail+".")
			}
		}
	}
	if v := st.Validation; v != nil {
		if v.Ran {
			out = append(out, fmt.Sprintf("Validation (%s tier): %d of %d checks passed, %d finding(s), %d error(s).", v.Tier, v.ChecksPassed, v.ChecksRun, v.Findings, v.Blocking))
			for _, r := range v.Remarks {
				out = append(out, "- "+r)
			}
		} else if v.Note != "" {
			out = append(out, "Validation: "+v.Note)
		}
		if v.NotOnPlan != "" {
			out = append(out, v.NotOnPlan)
		}
	}
	switch st.Compliance {
	case "compliant":
		out = append(out, "Outcome: compliant.")
	case "non_compliant":
		out = append(out, "Outcome: non-compliant ("+strings.Join(st.Reasons, "; ")+").")
	case "with_auditor":
		out = append(out, "Outcome: with the auditor.")
	default:
		out = append(out, "Outcome: waiting for resubmission.")
	}
	return out
}

// ---------- rule classifier ----------

var nameHints = []struct {
	words []string
	typ   string
}{
	{[]string{"ecr"}, "ecr"},
	{[]string{"esic contribution", "esi contribution", "monthly contribution", "esic mc"}, "esic_contribution"},
	{[]string{"pf challan", "epf challan", "trrn"}, "pf_challan"},
	{[]string{"esi challan", "esic challan"}, "esi_challan"},
	{[]string{"muster", "attendance"}, "attendance_register"},
	{[]string{"wage register", "register of wages", "salary register", "wages", "payroll"}, "wage_register"},
	{[]string{"register of employee", "employee register", "register of workmen", "employee master", "workmen"}, "employee_register"},
	{[]string{"overtime"}, "overtime_register"},
	{[]string{"deduction"}, "deduction_register"},
	{[]string{"fine"}, "fines_register"},
	{[]string{"advance"}, "advance_register"},
	{[]string{"leave"}, "leave_register"},
	{[]string{"bonus"}, "bonus_register"},
	{[]string{"licence", "license"}, "licence"},
	{[]string{"insurance", "policy"}, "insurance_policy"},
	{[]string{"registration", "certificate"}, "registration"},
	{[]string{"payslip", "pay slip", "wage slip"}, "wage_slip"},
}

// ClassifyRules suggests a document's type from deterministic signals: a
// parsed statutory file, the headings against each item's prescribed
// format, then words in the file name and title.
func ClassifyRules(d Document, items []Item, resolve Resolver) Suggestion {
	if len(d.Members) > 0 && len(d.ParseErrors) == 0 {
		for _, it := range items {
			if (it.Kind == KindECR && d.FileKind == "txt") || (it.Kind == KindESIC && d.FileKind != "txt") {
				return Suggestion{DocType: it.DocType, Confidence: 0.98, Source: "rules", Reasons: []string{"the file parses as the " + map[string]string{KindECR: "EPFO ECR 2.0 format", KindESIC: "ESIC monthly contribution template"}[it.Kind]}}
			}
		}
	}
	best := Suggestion{Source: "rules", Reasons: []string{}}
	if d.Table != nil && len(d.Table.Headers) > 0 {
		for _, it := range items {
			if it.Format == nil || it.Kind != KindTable {
				continue
			}
			req, hit := 0, 0
			for _, c := range it.Format.Columns {
				if !c.Required || c.Repeat != "" {
					continue
				}
				req++
				for _, h := range d.Table.Headers {
					if ok, _ := headingMatches(h, c, resolve); ok {
						hit++
						break
					}
				}
			}
			if req == 0 {
				continue
			}
			conf := 0.9 * float64(hit) / float64(req)
			why := fmt.Sprintf("%d of %d headings of %s found", hit, req, formatName(it.Format))
			if it.Format.FormCode != "" && containsFormCode(append([]string{d.Table.Sheet, d.FileName}, d.Table.Title...), it.Format.FormCode) {
				conf += 0.08
				why += "; form number printed"
			}
			if conf > best.Confidence {
				best = Suggestion{DocType: it.DocType, Confidence: conf, Source: "rules", Reasons: []string{why}}
			}
		}
	}
	text := Norm(d.FileName)
	if d.Table != nil {
		text += " " + Norm(strings.Join(d.Table.Title, " "))
	}
	for _, h := range nameHints {
		for _, w := range h.words {
			if strings.Contains(" "+text+" ", " "+Norm(w)) {
				if best.DocType == h.typ {
					best.Confidence += 0.05
					best.Reasons = append(best.Reasons, "the file name or title mentions “"+w+"”")
				} else if best.Confidence < 0.6 {
					best = Suggestion{DocType: h.typ, Confidence: 0.6, Source: "rules", Reasons: []string{"the file name or title mentions “" + w + "”"}}
				}
				goto next
			}
		}
	next:
		if best.Confidence >= 0.6 && best.DocType == h.typ {
			break
		}
	}
	if best.Confidence > 0.99 {
		best.Confidence = 0.99
	}
	if best.DocType == "" {
		best.Reasons = append(best.Reasons, "no heading or name matched a checklist item")
	}
	return best
}
