// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Opening a document review by hand (screen DR-01). A company administrator,
// a preparer, or a Karma operator working in the client under a prepare
// grant (docreview.open) opens a review for the organisation or for one of
// its contracts, from a checklist template, and invites the vendor:
//
//	GET  /api/v2/docreview/templates?state=   docreview.open  the templates, formats resolved in the library
//	POST /api/v2/docreview/submissions        docreview.open  {template_id, items?, title?, period, state?, contract_id?,
//	                                                          participants, auditor_user_id?}
//
// The submission is the same as a calling module's: the service's own
// create path validates the checklist and invites the participants, and
// the review runs from MySpace or this screen.

import (
	"fmt"
	"net/http"
	"strings"

	"interim-registers/docreview"
	"interim-registers/workforce"
)

// drTemplateItem is a checklist item of a template; a table item names the
// library formats it prefers, then a form number to look for.
type drTemplateItem struct {
	drItemInput
	Formats  []string // library ids, first found wins
	FormCode string   // else: an entry with this form number (the state's, then Central)
	TitleHas string   // … whose title contains this
}

type drTemplate struct {
	ID          string
	Label       string
	Description string
	Items       []drTemplateItem
}

func drTbl(key, label, typ, code, title string, ids ...string) drTemplateItem {
	return drTemplateItem{drItemInput: drItemInput{Key: key, Label: label, DocType: typ}, Formats: ids, FormCode: code, TitleHas: title}
}

func drProof(key, label, typ string, fields ...string) drTemplateItem {
	return drTemplateItem{drItemInput: drItemInput{Key: key, Label: label, DocType: typ, Kind: docreview.KindProof, RequiredFields: fields}}
}

func drStat(key, label, typ string) drTemplateItem {
	return drTemplateItem{drItemInput: drItemInput{Key: key, Label: label, DocType: typ}}
}

// drTemplates are the practice checklists; the formats come from the
// register and returns library, never from the template.
var drTemplates = []drTemplate{
	{ID: "contractor_monthly", Label: "Contractor's monthly documents (CLRA)", Description: "Registers in the CLRA formats, PF and ESI files and challans, licence, wage payment proof and insurance.",
		Items: []drTemplateItem{
			drTbl("wage_register", "Register of wages (Form XVII)", "wage_register", "Form XVII", "wages", "karma-ol-central-clra-xvii-register-of-wages"),
			drTbl("muster_roll", "Muster roll (Form XVI)", "attendance_register", "Form XVI", "muster", "karma-ol-central-clra-xvi-muster-roll"),
			drTbl("workmen", "Register of workmen (Form XIII)", "employee_register", "Form XIII", "workmen", "karma-ol-central-clra-xiii-register-of-workmen-employed-by-contract"),
			drStat("pf_ecr", "PF ECR 2.0 file", "ecr"),
			drStat("esi_file", "ESIC monthly contribution file", "esic_contribution"),
			drProof("pf_challan", "PF challan and payment acknowledgement", "pf_challan", "reference", "paid_on"),
			drProof("esi_challan", "ESI challan and acknowledgement", "esi_challan", "reference", "paid_on"),
			drProof("clra_licence", "CLRA licence", "licence", "valid_to"),
			drProof("wage_proof", "Wage payment proof (bank statement or transfer advice)", "other", "amount", "paid_on"),
			drProof("insurance_policy", "Employees' compensation or insurance policy", "insurance_policy", "valid_to"),
		}},
	{ID: "code_wages_audit", Label: "Labour Code registers (Code on Wages)", Description: "Employee register, attendance register cum muster roll and register of wages in the Code on Wages formats, with the PF and ESI files.",
		Items: []drTemplateItem{
			drTbl("employee_register", "Employee register (Form I)", "employee_register", "Form I", "employee register", "karma-lc-central-code-wages-i-employee-register"),
			drTbl("attendance", "Attendance register cum muster roll (Form IX)", "attendance_register", "Form IX", "attendance", "karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll"),
			drTbl("wage_register", "Register of wages, overtime, advances, fines and deductions (Form IV)", "wage_register", "Form IV", "wages", "karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"),
			drStat("pf_ecr", "PF ECR 2.0 file", "ecr"),
			drStat("esi_file", "ESIC monthly contribution file", "esic_contribution"),
			drProof("pf_challan", "PF challan and payment acknowledgement", "pf_challan", "reference", "paid_on"),
			drProof("esi_challan", "ESI challan and acknowledgement", "esi_challan", "reference", "paid_on"),
		}},
	{ID: "vendor_onboarding", Label: "Vendor onboarding", Description: "Registrations, licence and insurance of a new vendor or contractor.",
		Items: []drTemplateItem{
			drProof("establishment_registration", "Shops and establishments or factory registration", "registration", "reference", "valid_to"),
			drProof("pf_registration", "EPFO establishment code allotment", "registration", "reference"),
			drProof("esi_registration", "ESIC employer registration", "registration", "reference"),
			drProof("clra_licence", "CLRA licence", "licence", "reference", "valid_to"),
			drProof("insurance_policy", "Employees' compensation or insurance policy", "insurance_policy", "reference", "valid_to"),
		}},
}

func drTemplateByID(id string) (drTemplate, bool) {
	for _, t := range drTemplates {
		if t.ID == id {
			return t, true
		}
	}
	return drTemplate{}, false
}

// drResolveFormat finds an item's library format for a state.
func (s *Server) drResolveFormat(it drTemplateItem, state string) string {
	for _, id := range it.Formats {
		if _, ok := s.lib.Get(id); ok {
			return id
		}
	}
	if it.FormCode == "" {
		return ""
	}
	want := docreview.Norm(it.FormCode)
	pick := ""
	for _, e := range s.lib.All() {
		if docreview.Norm(e.FormCode) != want || (e.Kind != "" && e.Kind != "register") {
			continue
		}
		if it.TitleHas != "" && !strings.Contains(strings.ToLower(e.Title), it.TitleHas) {
			continue
		}
		if state != "" && e.State == state {
			return e.ID
		}
		if e.State == "Central" && pick == "" {
			pick = e.ID
		}
	}
	return pick
}

// drTemplateItems resolves a template for a state: table items whose format
// is not in the library become proofs, and say so.
func (s *Server) drTemplateItems(t drTemplate, state string) ([]drItemInput, []map[string]any) {
	var items []drItemInput
	var view []map[string]any
	for _, it := range t.Items {
		in := it.drItemInput
		v := map[string]any{"key": in.Key, "label": in.Label, "doc_type": in.DocType}
		switch {
		case it.FormCode != "" || len(it.Formats) > 0:
			if id := s.drResolveFormat(it, state); id != "" {
				in.FormatID, in.Kind = id, docreview.KindTable
				e, _ := s.lib.Get(id)
				v["kind"], v["format_id"], v["format"] = docreview.KindTable, id, strings.TrimSpace(e.FormCode+" · "+e.Title+" · "+e.State)
			} else {
				in.Kind = docreview.KindProof
				v["kind"], v["note"] = docreview.KindProof, "the prescribed format is not in the library; the document is checked as a proof"
			}
		case in.DocType == "ecr":
			v["kind"] = docreview.KindECR
		case in.DocType == "esic_contribution":
			v["kind"] = docreview.KindESIC
		default:
			v["kind"], v["required_fields"] = docreview.KindProof, in.RequiredFields
		}
		items = append(items, in)
		view = append(view, v)
	}
	return items, view
}

func (s *Server) drHandleTemplates(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	state, _ := cleanText(r.URL.Query().Get("state"), 60)
	out := []map[string]any{}
	for _, t := range drTemplates {
		_, view := s.drTemplateItems(t, state)
		out = append(out, map[string]any{"id": t.ID, "label": t.Label, "description": t.Description, "items": view})
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": out, "note": "Formats come from the register and returns library; Records sends no email, so hand the invited vendor their password yourself."})
	return nil
}

// drContractRoster lists the workers assigned to a contract in a month.
func (s *Server) drContractRoster(orgID string, c Contract, period string) []docreview.Employee {
	d, err := s.ccLoad(orgID)
	if err != nil {
		return nil
	}
	emps := map[string]workforce.Employee{}
	if ds := d.dataset(period); ds != nil {
		for _, x := range ds.Employees {
			emps[x.Code] = x
		}
	}
	var out []docreview.Employee
	for _, x := range d.assigns {
		if x.ContractID == c.ID && x.PeriodFrom <= period && period <= x.PeriodTo {
			e := emps[x.EmployeeCode]
			out = append(out, docreview.Employee{Code: x.EmployeeCode, Name: x.EmployeeName, UAN: e.UAN, ESINo: e.ESINo, Category: e.SkillCategory})
		}
	}
	return out
}

func (s *Server) drHandleOpen(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		TemplateID    string               `json:"template_id"`
		Items         []string             `json:"items"`
		Title         string               `json:"title"`
		Period        string               `json:"period"`
		State         string               `json:"state"`
		ContractID    string               `json:"contract_id"`
		Participants  []drParticipantInput `json:"participants"`
		AuditorUserID string               `json:"auditor_user_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	t, ok := drTemplateByID(in.TemplateID)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_template", "choose one of the checklist templates")
	}
	if !validPeriod(in.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	req := drCreateReq{Title: in.Title, Period: in.Period, State: in.State, Participants: in.Participants, AuditorUserID: in.AuditorUserID}
	if in.ContractID != "" {
		c, e := s.contractFromPath(a, in.ContractID)
		if e != nil {
			return e
		}
		loc, _ := s.repo.Location(a.Org.ID, c.LocationID)
		if req.State == "" {
			req.State = loc.State
		}
		if req.Title == "" {
			req.Title = fmt.Sprintf("%s · %s · %s", c.WorkOrder, loc.Name, in.Period)
		}
		req.ExternalRef = "contract:" + c.ID + ":" + in.Period
		req.Roster = s.drContractRoster(a.Org.ID, c, in.Period)
	} else {
		req.ExternalRef = "org:" + a.Org.ID + ":" + in.Period
	}
	if req.Title == "" {
		req.Title = t.Label + " · " + in.Period
	}
	all, _ := s.drTemplateItems(t, req.State)
	keep := map[string]bool{}
	for _, k := range in.Items {
		keep[k] = true
	}
	for _, it := range all {
		if len(in.Items) == 0 || keep[it.Key] {
			req.Checklist = append(req.Checklist, it)
		}
	}
	if len(req.Checklist) == 0 {
		return errf(http.StatusBadRequest, "invalid_items", "choose at least one checklist item of the template")
	}
	p := &drPrincipal{OrgID: a.Org.ID, ActorID: a.User.ID, ActorName: a.User.Name, User: a}
	out, e := s.drCreate(p, req)
	if e != nil {
		return e
	}
	s.auditSystem(a.Org.ID, "docreview.opened_by_hand", fmt.Sprint(out["id"]), t.ID+" "+req.ExternalRef)
	writeJSON(w, http.StatusCreated, out)
	return nil
}
