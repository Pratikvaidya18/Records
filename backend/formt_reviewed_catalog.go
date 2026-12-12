package main

// FormTSemanticDefinition describes a reviewed-fact candidate and its admission path.
// Support is an implementation classification, not approval of a source value,
// statutory equivalence, or permission to generate an output.
type FormTSemanticDefinition struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	ValueType   string `json:"value_type"`
	Unit        string `json:"unit"`
	Grain       string `json:"grain"`
	OutputSlots int    `json:"output_slots"`
	Support     string `json:"support"`
}

// formTSemanticDefinitions preserves source order for all 44 candidates covering
// 77 output slots, followed by the two separately witnessed component facts.
// Source: SEMANTIC_COVERAGE.v1.json (form-t-source-semantic-gap-design-1.0.0).
// Source SHA-256: b8127f81098229488a933deb557d9ad4ef66290651a4fb9319b53e9f5a5a2a84.
// A fresh slice prevents callers from modifying another caller's catalog.
func formTSemanticDefinitions() []FormTSemanticDefinition {
	return []FormTSemanticDefinition{
		{ID: "pilot.serial", Version: "supplied-form-t-pilot-1.0.0", ValueType: "generated_integer", Unit: "sequence", Grain: "employee_establishment_month", OutputSlots: 2, Support: "GENERATED_AFTER_POPULATION_REVIEW"},
		{ID: "pilot.employee_id", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_month", OutputSlots: 2, Support: "LITERAL"},
		{ID: "pilot.employee_name", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_month", OutputSlots: 2, Support: "LITERAL"},
		{ID: "pilot.parent_spouse_name", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.sex_as_recorded", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.designation_department", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.date_of_joining", Version: "supplied-form-t-pilot-1.0.0", ValueType: "iso_date", Unit: "YYYY-MM-DD", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.esic_number", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.pf_number", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.uan_number", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "opaque_identifier", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.fixed_wages_including_vda", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_effective_date", OutputSlots: 1, Support: "EFFECTIVE_REVIEW_REQUIRED"},
		{ID: "pilot.attendance_code", Version: "supplied-form-t-pilot-1.0.0", ValueType: "attendance_code", Unit: "reviewed_code", Grain: "employee_establishment_date", OutputSlots: 31, Support: "DAILY_CODE"},
		{ID: "pilot.suspension_dates", Version: "supplied-form-t-pilot-1.0.0", ValueType: "iso_date_list", Unit: "zero_or_more_YYYY-MM-DD", Grain: "employee_establishment_event_date", OutputSlots: 1, Support: "EVENT_REVIEW_REQUIRED"},
		{ID: "pilot.payable_days", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_quantity", Unit: "days", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_QUANTITY_LITERAL"},
		{ID: "pilot.overtime_hours", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_quantity", Unit: "hours", Grain: "employee_establishment_month", OutputSlots: 1, Support: "ALLOCATION_REVIEW_REQUIRED"},
		{ID: "pilot.basic_plus_da", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.vda", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.hra", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.conveyance", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.medical_allowance", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.bonus", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.special_allowance", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.overtime_wages", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.national_festival_allowance", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.maternity_benefit", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.service_weightage", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.other_earnings", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.subsistence_allowance", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.arrears", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.gross", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.esi", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.pf", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.professional_tax", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.income_tax", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.society_deduction", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.insurance_deduction", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.salary_advance_deduction", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.fines", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.damage_loss_deduction", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.other_deductions", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.total_deductions", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.net_payable", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 1, Support: "COMPONENT_REVIEW_REQUIRED"},
		{ID: "pilot.payment_mode_cheque", Version: "supplied-form-t-pilot-1.0.0", ValueType: "literal_text", Unit: "text", Grain: "employee_establishment_month", OutputSlots: 1, Support: "LITERAL"},
		{ID: "pilot.employee_signature", Version: "supplied-form-t-pilot-1.0.0", ValueType: "signature_capture_required", Unit: "authentication_event", Grain: "employee_establishment_period_capture_event", OutputSlots: 1, Support: "CAPTURE_REQUIRED"},
		{ID: "pilot.basic_wages", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 0, Support: "MONTHLY_MONEY_LITERAL"},
		{ID: "pilot.dearness_allowance", Version: "supplied-form-t-pilot-1.0.0", ValueType: "decimal_money", Unit: "declared_currency_major_units", Grain: "employee_establishment_month", OutputSlots: 0, Support: "MONTHLY_MONEY_LITERAL"},
	}
}
