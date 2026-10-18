package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
)

const FormTCompleteProfileID = "synthetic-september-complete-source-v1"
const FormTCompleteSchema = "form-t-complete-reviewed-source-v2"
const FormTCompleteMode = "reviewed_synthetic_uploads_only"
const formTCompletePeriod = "2026-09"
const formTCompleteFirst = "2026-09-01"
const formTCompleteNext = "2026-10-01"
const formTCompleteVersion = "form-t-complete-source-semantics-v2"

// This versioned contract is an optional synthetic example, never a required
// user upload format. It is separate from every accepted v1 policy and catalog.
//
//go:embed formt_complete_profile.v1.json
var formTCompleteProfileBytes []byte

type formTCompleteProfile struct {
	Payroll struct {
		Headers      []string            `json:"headers"`
		HeaderGroups map[string][]string `json:"header_groups"`
	} `json:"payroll"`
	Attendance struct {
		Headers []string          `json:"headers"`
		Codes   map[string]string `json:"allowed_code_dictionary"`
	} `json:"attendance"`
	Identity        map[string]string            `json:"identity"`
	LiteralPolicies map[string]string            `json:"literal_policies"`
	ScopeText       map[string]string            `json:"scope_text"`
	MasterText      map[string]string            `json:"master_text"`
	Fixtures        map[string]map[string]string `json:"fixtures"`
}

func formTCompleteProfileValue() formTCompleteProfile {
	var p formTCompleteProfile
	if json.Unmarshal(formTCompleteProfileBytes, &p) != nil {
		panic("invalid embedded complete source profile")
	}
	return p
}

func FormTCompleteCatalog() []FormTSemanticDefinition {
	definitions := []FormTSemanticDefinition{
		{ID: "pilot.serial", Version: "form-t-complete-source-semantics-v2", ValueType: "generated_integer", Unit: "sequence", Grain: "employee_establishment_month", OutputSlots: 2, Support: "GENERATED_AFTER_POPULATION_REVIEW"},
		{ID: "pilot.employee_id", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_month", OutputSlots: 2, Support: "LITERAL"},
		{ID: "pilot.employee_name", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_month", OutputSlots: 2, Support: "LITERAL"},
		{ID: "pilot.parent_spouse_name", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.sex_as_recorded", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.designation_department", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.date_of_joining", Version: "form-t-complete-source-semantics-v2", ValueType: "iso_date", Unit: "YYYY-MM-DD", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.esic_number", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.pf_number", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.uan_number", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.fixed_wages_including_vda", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.attendance_code", Version: "form-t-complete-source-semantics-v2", ValueType: "attendance_code", Unit: "reviewed_code", Grain: "employee_establishment_date", OutputSlots: 31, Support: "DAILY_CODE"},
		{ID: "pilot.suspension_dates", Version: "form-t-complete-source-semantics-v2", ValueType: "iso_date_list", Unit: "zero_or_more_YYYY-MM-DD", Grain: "employee_establishment_event_date", OutputSlots: 1, Support: "EVENT_REVIEW_REQUIRED"},
		{ID: "pilot.payable_days", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_quantity", Unit: "days", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_QUANTITY_LITERAL"},
		{ID: "pilot.overtime_hours", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_quantity", Unit: "hours", Grain: "employee_establishment_month", OutputSlots: 1, Support: "ALLOCATION_REVIEW_REQUIRED"},
		{ID: "pilot.basic_plus_da", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.vda", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.hra", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.conveyance", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.medical_allowance", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.bonus", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.special_allowance", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.overtime_wages", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.national_festival_allowance", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.maternity_benefit", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.service_weightage", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.other_earnings", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.subsistence_allowance", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.arrears", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.gross", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.esi", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.pf", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.professional_tax", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.income_tax", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.society_deduction", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.insurance_deduction", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.salary_advance_deduction", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.fines", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.damage_loss_deduction", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.other_deductions", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.total_deductions", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.net_payable", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.payment_mode_cheque", Version: "form-t-complete-source-semantics-v2", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_month", OutputSlots: 1, Support: "LITERAL"},
		{ID: "pilot.employee_signature", Version: "form-t-complete-source-semantics-v2", ValueType: "signature_capture_required", Unit: "authentication_event", Grain: "employee_establishment_period_capture_event", OutputSlots: 1, Support: "CAPTURE_REQUIRED"},
		{ID: "pilot.basic_wages", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 0, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.dearness_allowance", Version: "form-t-complete-source-semantics-v2", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 0, Support: "MONTHLY_MONEY_LITERAL"},
	}
	// Internal leaves and scope facts do not inflate the 44 body requirement or
	// 77 body slot denominators. Their semantics are nevertheless catalog-pinned.
	for _, entry := range []struct{ id, typ, unit, grain string }{
		{"other_earnings_component", "decimal_money", "declared_currency_major_units", "employee_establishment_month"},
		{"other_deductions_component", "decimal_money", "declared_currency_major_units", "employee_establishment_month"},
		{"daily_payable_units", "decimal_quantity", "days", "employee_establishment_date"},
		{"daily_overtime_hours", "decimal_quantity", "hours", "employee_establishment_date"},
		{"daily_overtime_wages", "decimal_money", "declared_currency_major_units", "employee_establishment_date"},
		{"daily_nfh_allowance", "decimal_money", "declared_currency_major_units", "employee_establishment_date"},
		{"payment_amount", "decimal_money", "declared_currency_major_units", "employee_establishment_payment_event"},
	} {
		definitions = append(definitions, FormTSemanticDefinition{ID: "pilot." + entry.id, Version: formTCompleteVersion, ValueType: entry.typ, Unit: entry.unit, Grain: entry.grain, Support: "REVIEWED_SOURCE_SUPPORT_LEAF"})
	}
	for _, s := range []string{"period", "establishment_name_address", "employer_name_address", "location"} {
		typ, unit := "literal_text", "text"
		if s == "period" {
			typ = "period"
			unit = "YYYY-MM"
		}
		definitions = append(definitions, FormTSemanticDefinition{ID: "scope." + s, Version: formTCompleteVersion, ValueType: typ, Unit: unit, Grain: "establishment_effective_period", Support: "REVIEWED_FULL_PERIOD_SCOPE"})
	}
	for i := range definitions {
		d := &definitions[i]
		switch d.ID {
		case "pilot.serial":
			d.Support = "GENERATED_AFTER_COMPLETE_POPULATION"
		case "pilot.employee_signature":
			d.Support = "REVIEWED_UNCAPTURED_REQUIREMENT"
		case "pilot.suspension_dates":
			d.Support = "REVIEWED_FULL_PERIOD_NONE_CONFIRMED"
		case "pilot.payment_mode_cheque":
			d.Grain = "employee_establishment_payment_event"
			d.Support = "RECONCILED_SOURCE_PAYMENT_EVENT"
		default:
			if d.OutputSlots > 0 {
				d.Support = "REGISTERED_COMPLETE_SOURCE_TRANSFORM"
			}
		}
	}
	return definitions
}

var formTCompleteMoneyColumns = map[string]string{
	"BasicWages": "basic_wages", "DearnessAllowance": "dearness_allowance", "VDA": "vda", "HRA": "hra", "Conveyance": "conveyance", "MedicalAllowance": "medical_allowance", "Bonus": "bonus", "SpecialAllowance": "special_allowance", "MaternityBenefit": "maternity_benefit", "ServiceWeightage": "service_weightage", "OtherEarningsComponentAmount": "other_earnings_component", "SubsistenceAllowance": "subsistence_allowance", "Arrears": "arrears", "ESI": "esi", "PF": "pf", "ProfessionalTax": "professional_tax", "IncomeTax": "income_tax", "SocietyDeduction": "society_deduction", "InsuranceDeduction": "insurance_deduction", "SalaryAdvanceRecovery": "salary_advance_deduction", "Fines": "fines", "DamageLossDeduction": "damage_loss_deduction", "OtherDeductionsComponentAmount": "other_deductions_component",
}
var formTCompleteEarnings = []string{"basic_plus_da", "vda", "hra", "conveyance", "medical_allowance", "bonus", "special_allowance", "overtime_wages", "national_festival_allowance", "maternity_benefit", "service_weightage", "other_earnings", "subsistence_allowance", "arrears"}
var formTCompleteDeductions = []string{"esi", "pf", "professional_tax", "income_tax", "society_deduction", "insurance_deduction", "salary_advance_deduction", "fines", "damage_loss_deduction", "other_deductions"}

// SampleFormTCompleteCSV produces actual source bytes. Nothing in runtime
// extraction reads these fixture amounts or repairs missing uploaded values.
func SampleFormTCompleteCSV(layout, kind string) ([]byte, error) {
	layout = strings.ToUpper(strings.TrimPrefix(layout, "layout-"))
	if layout != "A" && layout != "B" {
		return nil, fmt.Errorf("unknown complete sample")
	}
	p := formTCompleteProfileValue()
	var headers []string
	var rows []map[string]string
	switch kind {
	case "payroll":
		headers = append([]string(nil), p.Payroll.Headers...)
		row := map[string]string{}
		for k, v := range p.Identity {
			row[k] = v
		}
		for k, v := range p.LiteralPolicies {
			row[k] = v
		}
		for k, v := range p.ScopeText {
			row[k] = v
		}
		for k, v := range p.MasterText {
			row[k] = v
		}
		for k := range formTCompleteMoneyColumns {
			row[k] = "0.00"
		}
		for _, k := range []string{"OvertimeWagesControl", "NFHAllowanceControl"} {
			row[k] = "0.00"
		}
		row["ProfileId"] = FormTCompleteProfileID
		row["Period"] = formTCompletePeriod
		for _, k := range []string{"ScopeEffectiveFrom", "MasterEffectiveFrom", "CoverageStart"} {
			row[k] = formTCompleteFirst
		}
		for _, k := range []string{"ScopeEffectiveToExclusive", "MasterEffectiveToExclusive", "CoverageEndExclusive"} {
			row[k] = formTCompleteNext
		}
		row["JoiningDate"] = "2026-01-01"
		row["FixedWagesIncludingVDA"] = "0.00"
		row["OvertimeHoursControl"] = "0.000"
		row["AssertionId"] = "SYN-COVERAGE-SEP-001"
		row["PaymentEventId"] = "SYN-PAY-SEP-001"
		row["PaymentDate"] = "2026-10-05"
		row["PaymentWagePeriod"] = formTCompletePeriod
		row["PaymentReference"] = "SYN-REF-SEP-001"
		for k, v := range p.Fixtures[layout] {
			row[k] = v
		}
		rows = []map[string]string{row}
	case "attendance":
		headers = append([]string(nil), p.Attendance.Headers...)
		for day := 1; day <= 30; day++ {
			code := "P"
			if day == 15 {
				code = p.Fixtures[layout]["day15"]
			}
			rows = append(rows, map[string]string{"EmployeeKey": p.Identity["EmployeeKey"], "SourceSiteKey": p.Identity["SourceSiteKey"], "Period": formTCompletePeriod, "Date": fmt.Sprintf("2026-09-%02d", day), "AttendanceCode": code, "PayableUnits": "1.000", "PayableUnit": "days", "OvertimeHours": "0.000", "HourUnit": "hours", "OvertimeWagesAllocated": "0.00", "NFHAllowanceAllocated": "0.00", "Currency": "INR", "MoneyScale": "2", "AllocationBasis": p.LiteralPolicies["AllocationBasis"]})
		}
	default:
		return nil, fmt.Errorf("unknown complete source kind")
	}
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	if layout == "B" {
		for i, j := 0, len(headers)-1; i < j; i, j = i+1, j-1 {
			headers[i], headers[j] = headers[j], headers[i]
		}
		title := make([]string, len(headers))
		title[0] = "SYNTHETIC COMPLETE EXAMPLE - REVIEW AND EXCLUDE THIS TITLE ROW"
		_ = writer.Write(title)
		_ = writer.Write(make([]string, len(headers)))
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
	}
	_ = writer.Write(headers)
	for _, row := range rows {
		values := make([]string, len(headers))
		for i, h := range headers {
			values[i] = row[h]
		}
		_ = writer.Write(values)
	}
	writer.Flush()
	return out.Bytes(), writer.Error()
}
