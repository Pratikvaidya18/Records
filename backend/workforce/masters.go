// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package workforce

// Organisation-level validation masters (owner's Validation_Rule_Library.xlsx,
// sheets Component_Mapping_Master, Statutory_Rates_Master,
// Company_Policy_Master, MW_Rate_Master and Designation_to_MW_Map). JSON
// names follow the owner's column names exactly. Values are kept as text as
// entered (numbers as plain decimals, dates YYYY-MM-DD, Y/N flags); blank =
// not supplied.

// ComponentMapping is one Component_Mapping_Master row.
type ComponentMapping struct {
	SalaryHead      string `json:"salary_head"`      // * exact head name from payroll export (Records earning/deduction key)
	HeadType        string `json:"head_type"`        // * Earning | Deduction | Statutory
	IsRegular       string `json:"is_regular"`       // * Y | N
	PFIncludible    string `json:"pf_includible"`    // * Include | Exclude | Conditional | Review
	ESIIncludible   string `json:"esi_includible"`   // * Include | Exclude | Conditional | Review
	MWIncludible    string `json:"mw_includible"`    // * Include | Exclude | Conditional | Review
	BonusRelated    string `json:"bonus_related"`    // Y | N
	LeaveEncashment string `json:"leave_encashment"` // Y | N
	OTRelated       string `json:"ot_related"`       // Y | N
	Notes           string `json:"notes"`
}

// StatutoryRate is one Statutory_Rates_Master row (rates as decimals, e.g. 0.0075).
type StatutoryRate struct {
	EffectiveFrom   string `json:"effective_from"` // *
	EffectiveTo     string `json:"effective_to"`
	ESIWageCeiling  string `json:"esi_wage_ceiling"` // *
	ESIEmpRate      string `json:"esi_emp_rate"`     // *
	ESIErRate       string `json:"esi_er_rate"`      // *
	PFEmpRate       string `json:"pf_emp_rate"`      // *
	PFErRate        string `json:"pf_er_rate"`       // *
	PFEPSRate       string `json:"pf_eps_rate"`
	PFCeiling       string `json:"pf_ceiling"`
	BonusMinPercent string `json:"bonus_min_percent"`
	BonusMaxPercent string `json:"bonus_max_percent"`
	Notes           string `json:"notes"`
}

// CompanyPolicy is one Company_Policy_Master row (company or establishment override).
type CompanyPolicy struct {
	CompanyCode           string `json:"company_code"` // *
	EstablishmentCode     string `json:"establishment_code"`
	WagePaymentDueDay     string `json:"wage_payment_due_day"` // *
	WeeklyOffPattern      string `json:"weekly_off_pattern"`
	HolidayCalendarID     string `json:"holiday_calendar_id"`
	OTRateMultiplier      string `json:"ot_rate_multiplier"`
	RestDayPayMultiplier  string `json:"rest_day_pay_multiplier"` // PAY-007: used only when above the statutory floor
	HolidayPayMultiplier  string `json:"holiday_pay_multiplier"`  // PAY-007: used only when above the statutory floor
	LeaveEncashmentMode   string `json:"leave_encashment_mode"`   // SeparationOnly | AnnualWindow | NotAllowed
	AnnualEncashmentMonth string `json:"annual_encashment_month"`
	RoundingPolicy        string `json:"rounding_policy"`
	Notes                 string `json:"notes"`
}

// MWRate is one MW_Rate_Master row.
type MWRate struct {
	State               string `json:"state"` // *
	Zone                string `json:"zone"`
	ScheduledEmployment string `json:"scheduled_employment"`
	SkillCategory       string `json:"skill_category"` // *
	EffectiveFrom       string `json:"effective_from"` // *
	EffectiveTo         string `json:"effective_to"`
	MWRateDaily         string `json:"mw_rate_daily"`
	MWRateMonthly       string `json:"mw_rate_monthly"`
	BasicDASplit        string `json:"basic_da_split"`
	SourceRef           string `json:"source_ref"`
}

// DesignationMW is one Designation_to_MW_Map row.
type DesignationMW struct {
	CompanyCode        string `json:"company_code"` // *
	State              string `json:"state"`        // *
	Zone               string `json:"zone"`
	CompanyDesignation string `json:"company_designation"` // *
	MWSkillCategory    string `json:"mw_skill_category"`   // *
	Confidence         string `json:"confidence"`          // High | Medium | Low
	Reviewer           string `json:"reviewer"`
	ApprovedOn         string `json:"approved_on"`
}

// OrgMasters holds an organisation's validation masters.
type OrgMasters struct {
	ComponentMapping []ComponentMapping `json:"component_mapping"`
	StatutoryRates   []StatutoryRate    `json:"statutory_rates"`
	CompanyPolicy    []CompanyPolicy    `json:"company_policy"`
	MWRates          []MWRate           `json:"mw_rates"`
	DesignationMW    []DesignationMW    `json:"designation_mw"`
	// MWRatesLog records every change to MWRates (who, when, what), oldest
	// first; a revision supersedes the earlier row instead of overwriting it.
	MWRatesLog []MasterChange `json:"mw_rates_log,omitempty"`
}

// MasterChange is one saved change to a master.
type MasterChange struct {
	Version    int      `json:"version"`
	At         string   `json:"at"` // RFC 3339
	ByID       string   `json:"by_id"`
	By         string   `json:"by"`               // e-mail
	Action     string   `json:"action"`           // add | replace
	Source     string   `json:"source,omitempty"` // uploaded file name
	Added      int      `json:"added"`
	Superseded int      `json:"superseded"`
	Unchanged  int      `json:"unchanged"`
	Rows       int      `json:"rows"`               // rows saved after the change
	Previous   []MWRate `json:"previous,omitempty"` // the table a replace removed
}

// MasterValidator is optionally implemented by a Compliance engine: it
// returns a copy that reads the organisation's validation masters.
type MasterValidator interface {
	WithMasters(OrgMasters) Compliance
}
