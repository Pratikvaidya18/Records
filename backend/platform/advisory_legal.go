// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Statute knowledge of the advisory report: how findings group by statute,
// the do's and don'ts and evidence for each, and which penalty reference
// entries apply. The guidance is general practice, labelled advisory; the
// legal basis of each finding always comes from the rule catalogue.

import (
	"regexp"
	"strings"
)

// advisoryStatute is one statute group of section 3.
type advisoryStatute struct {
	Code      string
	Name      string
	Act       string
	Link      string
	LinkLabel string
	Owner     string   // owners key
	Penalties []string // penalty reference entry ids
	Evidence  []string
	Dos       []string
	Donts     []string
	Families  []string // rule families that belong here
	RefWords  []string // legal_ref words that place a finding here
}

const (
	advisoryIndiaCode = "https://www.indiacode.nic.in"
	advisoryLabourMin = "https://labour.gov.in"
)

// advisoryStatutes is the display order of section 3 (owner's list).
var advisoryStatutes = []advisoryStatute{
	{Code: "EPF", Name: "Provident fund", Act: "Employees' Provident Funds and Miscellaneous Provisions Act, 1952; EPF Scheme, 1952; Code on Social Security, 2020",
		Link: "https://www.epfindia.gov.in", LinkLabel: "EPFO official portal", Owner: "payroll", Penalties: []string{"pf-s7q", "pf-s14b"},
		Evidence: []string{"ECR and challan with TRRN for the month", "UAN and KYC status of the employees affected"},
		Dos:      []string{"Deposit contributions and file the ECR by the 15th of the following month.", "Compute contributions on the wages the Act and Scheme define, not on a reduced basic.", "Seed UAN and KYC for every member before the first ECR."},
		Donts:    []string{"Do not split pay into allowances to reduce PF wages.", "Do not recover the employer's share from the employee's pay.", "Do not leave eligible employees unenrolled while documents are pending."},
		Families: []string{"pf_epf"}, RefWords: []string{"EPF", "Provident"}},
	{Code: "ESI", Name: "Employees' State Insurance", Act: "Employees' State Insurance Act, 1948; ESI (Central) Regulations; Code on Social Security, 2020",
		Link: "https://www.esic.gov.in", LinkLabel: "ESIC official portal", Owner: "payroll", Penalties: []string{"esi-interest", "esi-damages"},
		Evidence: []string{"ESI contribution challan for the month", "IP numbers of the employees affected"},
		Dos:      []string{"Pay contributions by the 15th of the following month.", "Register every eligible employee from the date of joining.", "Continue contributions to the end of the contribution period when wages rise above the ceiling."},
		Donts:    []string{"Do not stop contributions in the middle of a contribution period.", "Do not leave new joiners without an IP number."},
		Families: []string{"esi"}, RefWords: []string{"ESI"}},
	{Code: "MW", Name: "Minimum wages", Act: "Minimum Wages Act, 1948 and State notifications; Code on Wages, 2019",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "payroll", Penalties: []string{"reg-mw-s22a", "reg-cow-s54-2"},
		Evidence: []string{"Minimum wage notification in force for the period (with VDA revision)", "Designation to skill-category mapping"},
		Dos:      []string{"Pay at least the notified rate for the skill category, zone and period, including VDA revisions.", "Map every designation to a notified skill category.", "Display the notice of minimum rates at the workplace."},
		Donts:    []string{"Do not count allowances the notification excludes towards the minimum rate.", "Do not pay below the minimum on the ground of the employee's consent."},
		Families: []string{"wages_minimum"}, RefWords: []string{"Minimum Wages"}},
	{Code: "PW", Name: "Payment of wages and Code on Wages", Act: "Payment of Wages Act, 1936; Code on Wages, 2019",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "payroll", Penalties: []string{"reg-pw-s20-3", "reg-cow-s54-2"},
		Evidence: []string{"Wage register and wage slips for the period", "Bank statement showing the date of wage payment", "Authority for each deduction"},
		Dos:      []string{"Pay monthly wages by the 7th day of the following month (Code on Wages s.17).", "Keep deductions to the kinds the law permits and within the overall cap.", "Issue a wage slip for every wage period."},
		Donts:    []string{"Do not make deductions the law does not authorise.", "Do not impose fines without the approved list of acts and a chance to show cause."},
		Families: []string{"wages_payment", "deductions_fines", "arithmetic", "code_on_wages_definition"}, RefWords: []string{"Payment of Wages", "Code on Wages"}},
	{Code: "Bonus", Name: "Bonus", Act: "Payment of Bonus Act, 1965; Code on Wages, 2019",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "payroll",
		Evidence: []string{"Bonus computation for the accounting year", "Proof of bonus payment"},
		Dos:      []string{"Pay at least the minimum statutory bonus within eight months of the close of the accounting year.", "Compute on the wage ceiling the Act prescribes."},
		Donts:    []string{"Do not exclude employees who worked the qualifying days in the year.", "Do not treat ex-gratia as statutory bonus without recording it so."},
		Families: []string{"bonus"}, RefWords: []string{"Bonus"}},
	{Code: "Gratuity", Name: "Gratuity", Act: "Payment of Gratuity Act, 1972; Code on Social Security, 2020",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance",
		Evidence: []string{"Gratuity computation and payment proof", "Service records of the employees affected"},
		Dos:      []string{"Pay gratuity within 30 days of it becoming payable.", "Compute 15 days' wages for each completed year of service."},
		Donts:    []string{"Do not withhold gratuity on grounds the law does not allow.", "Do not overlook the entitlement of fixed-term employees under the Code."},
		Families: []string{"gratuity"}, RefWords: []string{"Gratuity"}},
	{Code: "MB", Name: "Maternity benefit", Act: "Maternity Benefit Act, 1961; Code on Social Security, 2020",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance",
		Evidence: []string{"Maternity benefit register", "Proof of payment at the average daily wage"},
		Dos:      []string{"Allow 26 weeks of maternity benefit for the first two children.", "Pay at the average daily wage for the period of absence."},
		Donts:    []string{"Do not discharge or dismiss a woman during her maternity absence.", "Do not reduce wages on account of nursing breaks."},
		Families: []string{"maternity"}, RefWords: []string{"Maternity"}},
	{Code: "ER", Name: "Equal remuneration", Act: "Equal Remuneration Act, 1976; Code on Wages, 2019 s.3",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance",
		Evidence: []string{"Pay comparison by designation and gender"},
		Dos:      []string{"Pay the same wage for the same or similar work regardless of gender.", "Record the objective reasons for any pay difference."},
		Donts:    []string{"Do not use designations to mask unequal pay for the same work.", "Do not discriminate in recruitment or conditions of service on the ground of gender."},
		Families: []string{"equal_remuneration"}, RefWords: []string{"Equal Remuneration"}},
	{Code: "CLRA", Name: "Contract labour", Act: "Contract Labour (Regulation and Abolition) Act, 1970; OSH and Working Conditions Code, 2020",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance", Penalties: []string{"reg-clra-s24"},
		Evidence: []string{"Principal employer registration and contractor licence", "Contractor's wage register and proof of payment"},
		Dos:      []string{"Hold the principal employer registration and check each contractor's licence.", "Have the contractor's wage payment witnessed and recorded."},
		Donts:    []string{"Do not engage an unlicensed contractor.", "Do not accept contract labour wages below the applicable rate."},
		Families: []string{"contract_labour"}, RefWords: []string{"CLRA", "Contract Labour"}},
	{Code: "BOCW", Name: "Building and construction workers", Act: "Building and Other Construction Workers Act, 1996; OSH and Working Conditions Code, 2020",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance",
		Evidence: []string{"Establishment registration and cess payment proof"},
		Dos:      []string{"Register the establishment before work starts.", "Pay the building workers' cess when due."},
		Donts:    []string{"Do not start work at a site without registration.", "Do not leave building workers unregistered with the welfare board."},
		RefWords: []string{"BOCW", "Building and Other Construction"}},
	{Code: "ISMW", Name: "Inter-State migrant workmen", Act: "Inter-State Migrant Workmen Act, 1979; OSH and Working Conditions Code, 2020",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance",
		Evidence: []string{"Registration and licence for migrant workmen", "Passbooks issued to migrant workmen"},
		Dos:      []string{"Record the home state of every inter-State migrant workman.", "Pay displacement and journey allowance where due."},
		Donts:    []string{"Do not engage migrant workmen through an unlicensed contractor.", "Do not pay migrant workmen less than local workmen for the same work."},
		Families: []string{"migrant"}, RefWords: []string{"Migrant"}},
	{Code: "Factories", Name: "Factories and working hours", Act: "Factories Act, 1948 and State Factories Rules; OSH and Working Conditions Code, 2020",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance", Penalties: []string{"reg-factories-s92"},
		Evidence: []string{"Overtime register and muster roll", "Adult worker register"},
		Dos:      []string{"Pay overtime at twice the ordinary rate of wages.", "Keep weekly hours and spread-over within the limits."},
		Donts:    []string{"Do not employ a child below the permitted age.", "Do not employ women at night without the permitted conditions."},
		Families: []string{"overtime_hours", "women_night_shift", "child_adolescent"}, RefWords: []string{"Factories"}},
	{Code: "S&E", Name: "Shops and establishments", Act: "State Shops and Establishments Acts and Rules",
		Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "compliance",
		Evidence: []string{"Shops and establishments registration", "Attendance and leave registers"},
		Dos:      []string{"Keep the registration current and displayed.", "Grant the weekly holiday and the leave the State Act provides."},
		Donts:    []string{"Do not exceed the daily and weekly hours in the State Act.", "Do not lapse leave the Act lets employees carry forward."},
		Families: []string{"leave", "attendance_time"}, RefWords: []string{"S&E", "Shops"}},
	{Code: "PT", Name: "Professional tax", Act: "State professional tax Acts", Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "payroll",
		Evidence: []string{"PT challan and return for the period", "Enrolment and registration certificates"},
		Dos:      []string{"Deduct at the State slab and remit by the State due date.", "Hold the employer registration and enrolment certificates."},
		Donts:    []string{"Do not deduct professional tax in States that do not levy it.", "Do not deduct above the State slab for the salary band."},
		Families: []string{"professional_tax"}, RefWords: []string{"PT Act", "Professional"}},
	{Code: "LWF", Name: "Labour welfare fund", Act: "State Labour Welfare Fund Acts", Link: advisoryIndiaCode, LinkLabel: "India Code (official text)", Owner: "payroll",
		Evidence: []string{"LWF challan for the contribution period"},
		Dos:      []string{"Remit employee and employer contributions at the State rate and periodicity."},
		Donts:    []string{"Do not miss the half-yearly or annual deadline of the State.", "Do not deduct the employer's share from the employee."},
		Families: []string{"lwf"}, RefWords: []string{"LWF", "Welfare Fund"}},
	{Code: "LC", Name: "Labour Codes and record-keeping", Act: "Code on Wages, 2019 s.50; Code on Social Security, 2020; OSH and Working Conditions Code, 2020 (registers and records)",
		Link: advisoryLabourMin, LinkLabel: "Ministry of Labour and Employment", Owner: "payroll", Penalties: []string{"reg-cow-s54-2"},
		Evidence: []string{"Employee master records (joining forms and identity)", "Register versions generated for the period"},
		Dos:      []string{"Keep the employee master complete: identity, dates, designation and location.", "Keep registers in the prescribed form, electronically where permitted."},
		Donts:    []string{"Do not overwrite a past period's data without a version trail.", "Do not leave mandatory master fields blank or filled with placeholders."},
		Families: []string{"identity_master", "logical_dates", "data_quality", "register_completeness", "returns_reconciliation", "cross_period_anomaly"}},
}

// advisoryStatuteFor places a finding by family first, then by the words
// of its legal reference; record-keeping is the fallback.
func advisoryStatuteFor(family, legalRef string) advisoryStatute {
	for _, st := range advisoryStatutes {
		for _, f := range st.Families {
			if f == family {
				if st.Code == "S&E" && strings.Contains(legalRef, "Factories") {
					return advisoryStatuteByCode("Factories")
				}
				if st.Code == "LC" && strings.Contains(legalRef, "EPF") {
					return advisoryStatuteByCode("EPF")
				}
				return st
			}
		}
	}
	for _, st := range advisoryStatutes {
		for _, w := range st.RefWords {
			if strings.Contains(legalRef, w) {
				return st
			}
		}
	}
	return advisoryStatuteByCode("LC")
}

func advisoryStatuteByCode(code string) advisoryStatute {
	for _, st := range advisoryStatutes {
		if st.Code == code {
			return st
		}
	}
	return advisoryStatutes[len(advisoryStatutes)-1]
}

var advisoryURLRe = regexp.MustCompile(`https?://[^\s;,)]+`)

// advisoryCitationLink is the URL named in the rule's source, else the
// official portal for the statute.
func advisoryCitationLink(source string, st advisoryStatute) (string, string) {
	if u := advisoryURLRe.FindString(source); u != "" {
		return strings.TrimRight(u, "."), "Source named on the rule"
	}
	return st.Link, st.LinkLabel
}

// advisorySectionOf pulls the section or rule out of a legal reference.
var advisorySectionRe = regexp.MustCompile(`(?i)\b(ss?\.\s?[0-9][0-9A-Za-z()\-–]*|para\s?[0-9][0-9A-Za-z]*|r(?:ule)?\.\s?[0-9][0-9A-Za-z()]*|reg\.\s?[0-9]+[A-Z]?)`)

func advisorySectionOf(ref string) string {
	m := advisorySectionRe.FindAllString(ref, 4)
	if len(m) == 0 {
		return "No section is named on the rule; see the source."
	}
	return strings.Join(m, ", ")
}

var advisoryInspection = map[string]string{
	"payroll":    "An inspector can call for the wage and contribution records of the period; differences found are usually raised in the inspection report with a time to comply.",
	"compliance": "An inspector can call for the registration, registers and returns; a gap found on inspection is usually recorded with a direction to comply.",
}

var advisoryReputational = map[string]string{
	"EPF": "Employees see contribution gaps in their passbook; grievances and claims follow.", "ESI": "Employees may be refused benefit at the dispensary; grievances follow.",
	"MW": "Underpayment can lead to claims for the difference, with compensation, and complaints from employees or unions.",
	"PW": "Late or short payment affects employee trust and can lead to claims before the authority.",
	"ER": "Unequal pay findings attract complaints and adverse attention.",
}

func advisoryReputationFor(code string) string {
	if t := advisoryReputational[code]; t != "" {
		return t
	}
	return "Repeated gaps weaken the organisation's position in an inspection or audit and in client and contractor due diligence."
}

// advisoryGlossary explains the terms the report uses.
var advisoryGlossary = []map[string]string{
	{"term": "RAG", "meaning": "Red, amber, green rating. Red: act now (blocking, critical, or a widespread error). Amber: act within 30 days. Green: improve within 90 days. Each rating is also printed as a word."},
	{"term": "Likelihood", "meaning": "How widespread the finding is in the scope: high when 20% or more of the employees are affected, medium from 5%, low below that."},
	{"term": "Possible exposure", "meaning": "The penalty the reference library records for the provision. It is not a calculation of liability; verify with your adviser."},
	{"term": "Blocking", "meaning": "A finding that stops the registers or returns of the period from being generated until it is fixed."},
	{"term": "s.2(y)", "meaning": "The definition of wages in the Code on Wages, 2019, including the rule that excluded components above half of the remuneration are added back."},
	{"term": "ECR", "meaning": "Electronic challan-cum-return filed with the EPFO each month."},
	{"term": "UAN / IP number", "meaning": "Universal Account Number (EPF) and Insurance Number (ESI) of an employee."},
	{"term": "VDA", "meaning": "Variable dearness allowance revised under minimum wage notifications, usually twice a year."},
	{"term": "Data snapshot hash", "meaning": "A fingerprint of the dataset, period, scope, tier and classification decisions the report was built from; two prints with the same hash used the same data."},
}
