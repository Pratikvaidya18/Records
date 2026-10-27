// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Document Review's AI classifier (DRClassifier, docreview.go): the AI
// service suggests a document's type from its file name, title text and
// headings, with a confidence and reasons. Document Review keeps the
// uploader's label above any suggestion and falls back to its rule
// classifier when AI is off, unavailable or unsure (drClassify).

import (
	"context"
	"errors"
	"sort"
	"strings"

	"interim-registers/aisvc"
	"interim-registers/docreview"
)

// aiDocTypeText describes Document Review's types for the classifier.
var aiDocTypeText = map[string]string{
	"wage_register":       "register of wages: employee code and name, days worked, rate of wages, basic, dearness allowance, HRA, overtime, gross wages, deductions PF ESI PT, net wages paid, payment date",
	"attendance_register": "attendance register: employee, days 1 to 31 present or absent, leave, weekly off, holidays, days worked, overtime hours",
	"muster_roll":         "muster roll: employees, daily attendance marks for the month, days present",
	"employee_register":   "register of employees (employee master): name, father's or spouse's name, date of birth, date of joining, designation, address, UAN, ESI number",
	"ecr":                 "EPF electronic challan cum return (ECR): UAN, member name, gross wages, EPF wages, EPS wages, EDLI wages, EE share, EPS share, ER share, NCP days",
	"esic_contribution":   "ESIC monthly contribution: IP number, IP name, number of days, total monthly wages, employee contribution",
	"pf_challan":          "PF challan or TRRN payment receipt: EPFO, challan number, amount paid, payment date, account 1 2 10 21 22",
	"esi_challan":         "ESI challan payment receipt: ESIC, challan number, contribution amount, payment date",
	"overtime_register":   "overtime register: employee, date, hours of overtime, rate, overtime earnings",
	"deduction_register":  "register of deductions for damage or loss: employee, deduction amount, reason, date",
	"fines_register":      "register of fines: employee, act or omission, fine amount, date realised",
	"advance_register":    "register of advances: employee, advance amount, purpose, instalments, recovered",
	"leave_register":      "leave register: employee, leave earned, availed, balance, earned leave, casual leave, sick leave",
	"bonus_register":      "bonus register (Form C/D): employee, wages, bonus payable, amount paid, accounting year",
	"licence":             "licence or certificate: licence number, valid from, valid to, issuing authority, establishment",
	"insurance_policy":    "insurance policy: policy number, insurer, sum insured, period of insurance, premium",
	"registration":        "registration certificate: registration number, Shops and Establishments, PF code, ESI code, date of registration",
	"wage_slip":           "wage slip or pay slip of one employee: earnings, deductions, net pay for the month",
}

type aiDocClassifier struct{ s *Server }

var errAIDocOff = errors.New("ai: document classification is off")

// ClassifyDocument asks the AI service for the closest Document Review type.
func (c aiDocClassifier) ClassifyDocument(ctx context.Context, orgID string, d docreview.Document, items []docreview.Item) (*docreview.Suggestion, error) {
	if on, _ := c.s.aiFor(orgID).on("documents"); !on {
		return nil, errAIDocOff
	}
	o, err := c.s.repo.Org(orgID)
	if err != nil {
		return nil, err
	}
	a := &authCtx{User: User{ID: "docreview", OrgID: orgID, Name: "Document Review"}, Org: orgView(o), Role: roleDef{ID: "service_account"}, caps: map[string]bool{}}
	for _, x := range aiServiceCaps {
		a.caps[x] = true
	}
	// the checklist's own types first, then the rest
	want := map[string]bool{}
	for _, it := range items {
		want[it.DocType] = true
	}
	ids := make([]string, 0, len(aiDocTypeText))
	for id := range aiDocTypeText {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if want[ids[i]] != want[ids[j]] {
			return want[ids[i]]
		}
		return ids[i] < ids[j]
	})
	req := aisvc.ClassifyDocumentRequest{Title: strings.TrimSpace(d.FileName)}
	for _, id := range ids {
		req.Types = append(req.Types, aisvc.TypeOption{ID: id, Description: aiDocTypeText[id]})
	}
	if t := d.Table; t != nil {
		req.Title += " " + strings.Join(t.Title, " ")
		req.Headers = t.Headers
	}
	for k, v := range d.Fields {
		req.Text += k + " " + v + "\n"
	}
	res, err := c.s.aiService().ClassifyDocument(aiWithCaller(ctx, a), req)
	if err != nil {
		return nil, err
	}
	if res.Status != "ok" || res.Result.Type == "" {
		return nil, nil
	}
	return &docreview.Suggestion{DocType: res.Result.Type, Confidence: res.Confidence, Reasons: res.Reasons, Source: "ai", Model: res.Model}, nil
}
