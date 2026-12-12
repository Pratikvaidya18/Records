// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// GOV01 register and layout builder: drafts with autosave history, column
// blocks, the canonical field picker, safe calculations, page setup,
// validation with stored test cases, and server-side preview through the
// real statutory renderer on synthetic data.

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"

	"interim-registers/library"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

const (
	govMaxLayoutColumns  = 120
	govMaxLayoutHeader   = 40
	govMaxLayoutLines    = 12
	govMaxLayoutTests    = 20
	govMaxLayoutExpect   = 60
	govMaxLayoutHistory  = 60
	govMaxLayoutLabelLen = 200
	govMaxLayoutLineLen  = 1000
)

// ---------- picker: fields, operations, blocks ----------

type govColumnBlock struct {
	ID          string             `json:"id"`
	Label       string             `json:"label"`
	Description string             `json:"description"`
	Columns     []workforce.Column `json:"columns"`
}

func govCol(label, binding, group string) workforce.Column {
	return workforce.Column{Label: label, Binding: binding, Group: group, Confidence: 1}
}

var govBlocks = func() []govColumnBlock {
	att := []workforce.Column{}
	for n := 1; n <= 31; n++ {
		c := govCol(strconv.Itoa(n), fmt.Sprintf("att.day:%d", n), "Attendance on each day of the month")
		c.Repeat = "days"
		att = append(att, c)
	}
	att = append(att, govCol("Days present", "op.count:att=P", ""), govCol("Days worked", "month.days_worked", ""))
	return []govColumnBlock{
		{ID: "employee_identity", Label: "Employee identity", Description: "Serial number, code, name, father's or husband's name, sex, age, designation and date of joining.",
			Columns: []workforce.Column{govCol("Sl. No.", "calc.serial", ""), govCol("Employee code", "emp.code", ""), govCol("Name of employee", "emp.name", ""),
				govCol("Father's / husband's name", "emp.father_or_spouse", ""), govCol("Sex", "emp.gender", ""), govCol("Age", "calc.age", ""),
				govCol("Designation", "emp.designation", ""), govCol("Date of joining", "emp.doj", "")}},
		{ID: "attendance_days", Label: "Attendance days 1–31", Description: "One column per day of the month (days after the month's end print blank), then days present (counted) and days worked.",
			Columns: att},
		{ID: "wage_components", Label: "Wage components", Description: "Earnings (basic, DA, HRA, overtime, others), gross, deductions (PF, ESI, PT, advances), total deductions and net wages paid.",
			Columns: []workforce.Column{govCol("Basic", "earn.basic", "Wages earned"), govCol("Dearness allowance", "earn.da", "Wages earned"),
				govCol("Basic + DA", "op.sum:earn.basic,earn.da", "Wages earned"), govCol("HRA", "earn.hra", "Wages earned"),
				govCol("Overtime wages", "earn.ot_wages", "Wages earned"), govCol("Other allowances", "calc.allowances", "Wages earned"),
				govCol("Gross wages", "calc.total_earnings", "Wages earned"), govCol("Provident fund", "deduct.pf", "Deductions"),
				govCol("ESI", "deduct.esi", "Deductions"), govCol("Professional tax", "deduct.pt", "Deductions"), govCol("Advances", "deduct.advance", "Deductions"),
				govCol("Total deductions", "calc.total_deductions", "Deductions"), govCol("Net wages paid", "month.net_paid", "")}},
		{ID: "payment_signature", Label: "Payment and signature", Description: "Date and mode of payment and the employee's signature or thumb impression.",
			Columns: []workforce.Column{govCol("Date of payment", "month.payment_date", ""), govCol("Mode of payment", "month.payment_mode", ""),
				govCol("Signature or thumb impression of employee", "sign.employee", "")}},
		{ID: "social_security", Label: "PF and ESI numbers", Description: "UAN, PF account number and ESI insurance number.",
			Columns: []workforce.Column{govCol("UAN", "emp.uan", ""), govCol("PF account number", "emp.pf_no", ""), govCol("ESI insurance number", "emp.esi_no", "")}},
		{ID: "leave_account", Label: "Earned leave account", Description: "Earned leave opening balance, earned in the month, taken and closing balance.",
			Columns: []workforce.Column{govCol("Opening balance", "leave.EL.opening", "Earned leave"), govCol("Earned", "leave.EL.earned", "Earned leave"),
				govCol("Taken", "leave.EL", "Earned leave"), govCol("Closing balance", "leave.EL.closing", "Earned leave")}},
		{ID: "inspector_remarks", Label: "Inspector's remarks", Description: "A column left blank by design for the inspector to fill by hand.",
			Columns: []workforce.Column{govCol("Remarks of the Inspector", library.BlankByDesign, "")}},
	}
}()

var govHeaderPresets = []workforce.HeaderField{
	{Label: "Name of the establishment", Binding: "loc.name"}, {Label: "Address", Binding: "loc.address"},
	{Label: "Name of the employer", Binding: "org.name"}, {Label: "Wage period", Binding: "calc.period_from_to"},
	{Label: "Registration number", Binding: "loc.registrations.se"},
}

var (
	govKinds       = []string{"register", "return", "notice", "abstract", "card", "slip", "statement"}
	govFrequencies = []string{"monthly", "event", "annual", "once"}
	govRegimes     = []string{"pre_code", "labour_code", "any"}
	govDocTypes    = []string{"statutory", "client", "hybrid"}
	govEstTypes    = []string{"shop", "commercial", "factory", "contractor_site", "bocw_site"}
	govLanguages   = map[string]string{"kn": "Kannada", "hi": "Hindi", "mr": "Marathi", "ta": "Tamil", "te": "Telugu", "gu": "Gujarati", "bn": "Bengali", "ml": "Malayalam", "pa": "Punjabi", "or": "Odia"}
)

func (s *Server) govScopeOptions() (acts map[string]string, states []string) {
	acts = map[string]string{}
	st := map[string]bool{}
	for _, e := range s.gov.baseLib.All() {
		if acts[e.ActCode] == "" || len(e.Act) < len(acts[e.ActCode]) {
			acts[e.ActCode] = e.Act
		}
		st[e.State] = true
	}
	for k := range st {
		states = append(states, k)
	}
	sort.Strings(states)
	return acts, states
}

func (s *Server) handleGovFields(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	acts, states := s.govScopeOptions()
	writeJSON(w, http.StatusOK, map[string]any{
		"fields": library.Fields(), "operations": library.Operations, "attendance_codes": library.AttendanceCodes,
		"blocks": govBlocks, "header_presets": govHeaderPresets,
		"scope": map[string]any{"acts": acts, "states": states, "kinds": govKinds, "frequencies": govFrequencies, "regimes": govRegimes,
			"doc_types": govDocTypes, "establishment_types": govEstTypes, "languages": govLanguages, "print_languages": govPrintLanguages},
		"standard_margins_mm": statutory.StandardMarginsMM,
		"note":                "Every field comes from the canonical binding grammar. Calculations are typed operations from a fixed list; nothing an author types is ever run as code.",
	})
	return nil
}

func (s *Server) handleGovTestDatasets(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, govDemoSet().view())
	return nil
}

func (s *Server) handleGovOrgs(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := govGuard(a); e != nil {
		return e
	}
	orgs, err := s.repo.GovOrgs()
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]string{}
	for _, o := range orgs {
		if o.Kind != "platform" {
			out = append(out, map[string]string{"id": o.ID, "name": o.Name, "kind": o.Kind})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}
