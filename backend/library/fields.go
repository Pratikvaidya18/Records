// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

import (
	"fmt"
	"sort"
	"strings"

	"interim-registers/workforce"
)

// Field is one canonical binding offered by the register builder's field
// picker. The list is generated from the same vocabulary ValidBinding
// accepts, so the picker can never offer a binding the library rejects.
type Field struct {
	Binding     string `json:"binding"`
	Group       string `json:"group"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Numeric     bool   `json:"numeric"`
	Money       bool   `json:"money"`
	Header      bool   `json:"header"` // suited to the header block (one value per register)
}

var groupInfo = map[string][2]string{
	"emp":    {"Employee", "From the employee master: the same value every month."},
	"month":  {"Month", "From the employee's month record for the wage period."},
	"earn":   {"Earnings", "An earning component paid for the wage period (exact rupees)."},
	"deduct": {"Deductions", "A deduction made from wages for the wage period (exact rupees)."},
	"leave":  {"Leave", "Leave days taken in the month, or the leave account by type."},
	"rate":   {"Rates of wages", "The rate of wages by component, as recorded."},
	"att":    {"Attendance", "The attendance code or time for one day of the month."},
	"loc":    {"Establishment", "From the location (establishment) record; printed once in the header."},
	"org":    {"Establishment", "The organisation name."},
	"calc":   {"Computed by Records", "Computed by the renderer from supplied facts with a reviewed rule; blank when a fact is missing."},
	"event":  {"Fines, damages and advances", "Events recorded in the month: one line per event or a summary per employee."},
	"acc":    {"Accidents", "Accident book particulars for the injured employee."},
	"mat":    {"Maternity benefit", "Maternity benefit register particulars."},
	"bonus":  {"Bonus", "Payment of Bonus register particulars for one accounting year."},
	"sign":   {"Signatures", "A blank box for a signature or thumb impression on the printed register."},
	"other":  {"Other", "Columns filled by hand on the printed register."},
}

// Plain-language labels for the commonest fields. Others are derived from
// the field name ("father_or_spouse" → "Father or spouse").
var fieldLabels = map[string]string{
	"emp.code": "Employee code", "emp.name": "Name of employee", "emp.father_or_spouse": "Father's or husband's name",
	"emp.gender": "Sex", "emp.dob": "Date of birth", "emp.doj": "Date of joining", "emp.dol": "Date of leaving",
	"emp.uan": "UAN (PF)", "emp.pf_no": "PF account number", "emp.esi_no": "ESI insurance number", "emp.designation": "Designation",
	"emp.skill_category": "Skill category", "emp.aadhaar_masked": "Aadhaar (masked)", "emp.bank_account_masked": "Bank account (masked)",
	"emp.bank_ifsc": "Bank IFSC", "emp.address": "Present address", "emp.pan": "PAN",
	"month.days_worked": "Days worked", "month.days_payable": "Days payable", "month.gross": "Gross wages (as supplied)",
	"month.total_deductions": "Total deductions (as supplied)", "month.net_paid": "Net wages paid", "month.payment_date": "Date of payment",
	"month.payment_mode": "Mode of payment", "month.ot_hours": "Overtime hours", "month.rate_of_wages": "Rate of wages",
	"month.weekly_offs": "Weekly offs", "month.holidays": "Paid holidays", "month.remarks": "Remarks", "month.period": "Wage period (YYYY-MM)",
	"earn.basic": "Basic wages", "earn.da": "Dearness allowance (DA)", "earn.hra": "House rent allowance (HRA)", "earn.ot_wages": "Overtime wages",
	"earn.special": "Special allowance", "earn.conveyance": "Conveyance allowance", "earn.other_allowance": "Other allowances",
	"deduct.pf": "Provident fund (employee)", "deduct.esi": "ESI (employee)", "deduct.pt": "Professional tax", "deduct.lwf": "Labour welfare fund",
	"deduct.tds": "Income tax (TDS)", "deduct.advance": "Advance recovered", "deduct.fines": "Fines", "deduct.damage": "Deduction for damage or loss",
	"calc.serial": "Serial number", "calc.period": "Wage period (month and year)", "calc.total_earnings": "Total earnings (computed)",
	"calc.total_deductions": "Total deductions (computed)", "calc.basic_da": "Basic + DA (computed)", "calc.age": "Age in years", "calc.service_period": "Total period of service (years, months)",
	"calc.age_sex": "Age and sex", "calc.name_address": "Name and address", "calc.period_from": "Wage period from", "calc.period_to": "Wage period to",
	"calc.period_from_to": "Wage period (from – to)", "calc.period_year": "Year (calendar year of the wage period)", "calc.allowances": "Allowances (sum supplied)", "calc.count_men": "Number of men employed",
	"calc.count_women": "Number of women employed", "calc.period_wages": "Wage period and wages payable", "calc.ot_hours_wages": "Overtime hours and wages",
	"loc.name": "Location (site) name", "loc.establishment": "Name of the establishment (employer and site)", "loc.establishment_address": "Name and address of the establishment", "loc.address": "Establishment address", "loc.state": "State", "loc.city": "City",
	"loc.principal_employer": "Principal employer", "loc.contractor": "Contractor", "loc.nature_of_work": "Nature of work",
	"loc.manager_name": "Manager / employer name", "loc.headcount": "Headcount", "org.name": "Organisation name",
	"sign.employee": "Signature or thumb impression of employee", "sign.employer": "Signature of employer",
	BlankByDesign: "Left blank by design (filled by hand)",
}

var fieldDescriptions = map[string]string{
	"calc.serial":           "Running serial number of the row on the register.",
	"calc.total_earnings":   "Sum of every earning supplied for the month; blank when none is supplied.",
	"calc.total_deductions": "Sum of every deduction supplied for the month.",
	"calc.age":              "Completed years on the last day of the wage period, from the date of birth.",
	"calc.service_period":   "Years and months from the date of joining to the date of leaving (both days counted); blank until a date of leaving is supplied.",
	"month.gross":           "Gross wages exactly as the payroll stated them (Records checks they reconcile).",
	BlankByDesign:           "A column the inspector or employer fills by hand. It prints blank and is never reported as missing data.",
	"emp.aadhaar_masked":    "Stored masked only (XXXX XXXX 1234); the full number is never needed.",
}

func humanize(name string) string {
	s := strings.ReplaceAll(name, "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Fields lists every canonical binding for the builder's searchable picker.
func Fields() []Field {
	var out []Field
	add := func(group, b string, header bool) {
		if !ValidBinding(b) {
			panic("library: Fields offers an invalid binding " + b) // caught by tests
		}
		g := groupInfo[group]
		label := fieldLabels[b]
		if label == "" {
			_, rest, _ := strings.Cut(b, ".")
			label = humanize(strings.ReplaceAll(rest, ".", " "))
		}
		desc := fieldDescriptions[b]
		if desc == "" {
			desc = g[1]
		}
		out = append(out, Field{Binding: b, Group: g[0], Label: label, Description: desc, Numeric: NumericBinding(b), Money: MoneyBinding(b), Header: header})
	}
	first := []string{"code", "name", "father_or_spouse", "gender", "dob", "doj", "dol", "designation", "uan", "pf_no", "esi_no"}
	seen := map[string]bool{}
	for _, f := range first {
		add("emp", "emp."+f, false)
		seen[f] = true
	}
	for _, f := range sortedKeys(empFields) {
		if !seen[f] {
			add("emp", "emp."+f, false)
		}
	}
	for _, f := range sortedKeys(monthFields) {
		add("month", "month."+f, f == "period")
	}
	for _, k := range workforce.EarningKeys {
		add("earn", "earn."+k, false)
	}
	for _, k := range workforce.DeductionKeys {
		add("deduct", "deduct."+k, false)
	}
	for _, k := range []string{"EL", "CL", "SL", "ML", "other"} {
		add("leave", "leave."+k, false)
	}
	for _, k := range []string{"EL", "CL", "SL"} {
		for _, a := range []string{"opening", "earned", "closing"} {
			add("leave", "leave."+k+"."+a, false)
		}
	}
	for _, k := range []string{"EL", "CL", "SL", "ML", "other", "all", "authorised"} {
		for _, a := range []string{"availed", "dates", "from", "to"} {
			add("leave", "leave."+k+"."+a, false)
		}
	}
	for _, k := range sortedKeys(rateKeys) {
		add("rate", "rate."+k, false)
	}
	for n := 1; n <= 31; n++ {
		add("att", fmt.Sprintf("att.day:%d", n), false)
	}
	for _, h := range []string{"day", "day2"} {
		for _, f := range []string{"date", "mark", "in", "out"} {
			add("att", h+"."+f, false)
		}
	}
	for _, f := range sortedKeys(calcKeys) {
		header := strings.HasPrefix(f, "period") || f == "count_men" || f == "count_women"
		add("calc", "calc."+f, header)
	}
	for _, f := range sortedKeys(locFields) {
		add("loc", "loc."+f, true)
	}
	for _, k := range []string{"se", "pf_code", "esi_code", "factory_licence", "clra_licence", "lin"} {
		add("loc", "loc.registrations."+k, true)
	}
	add("org", "org.name", true)
	for _, k := range []string{"fines", "damages", "advances"} {
		for _, f := range []string{"date", "amount", "particulars", "date_amount"} {
			add("event", "event."+k+"."+f, false)
		}
	}
	for _, f := range sortedKeys(accFields) {
		add("acc", "acc."+f, false)
	}
	for _, f := range sortedKeys(matFields) {
		add("mat", "mat."+f, false)
	}
	for _, f := range sortedKeys(bonusFields) {
		add("bonus", "bonus."+f, false)
	}
	add("sign", "sign.employee", false)
	add("sign", "sign.employer", false)
	add("other", BlankByDesign, false)
	for i := range out {
		if strings.HasPrefix(out[i].Binding, "att.day:") {
			out[i].Label = "Attendance day " + strings.TrimPrefix(out[i].Binding, "att.day:")
		}
		if strings.HasPrefix(out[i].Binding, "loc.registrations.") {
			out[i].Label = "Registration number: " + strings.ToUpper(strings.ReplaceAll(strings.TrimPrefix(out[i].Binding, "loc.registrations."), "_", " "))
		}
	}
	return out
}

// Clone returns an independent copy of the catalogue. Merging into the clone
// never changes the original (the embedded catalogues stay immutable).
func (c *Catalogue) Clone() *Catalogue {
	out := &Catalogue{GeneratedFrom: c.GeneratedFrom, entries: append([]workforce.FormatEntry(nil), c.entries...), byID: make(map[string]int, len(c.byID))}
	for k, v := range c.byID {
		out.byID[k] = v
	}
	return out
}
