// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Phase 2 workstream A — owner sitemap onboarding screens:
//   CL-COMP-03 company settings  GET/PUT /entities/{id}/settings
//   CL-PROF-01/02 profile        GET/PUT /entities/{id}/profile (thresholds inside; "derived" from the latest data)
//   CL-POL-01 policies           GET/PUT /entities/{id}/policies (Company_Policy_Master columns, read by validation)
//   CL-POL-02 wage structure     GET/PUT /entities/{id}/wage-structure (Component_Mapping_Master columns)
//   CL-LOC-01 company locations  GET /entities/{id}/locations
//   CL-LOC-02 bulk upload        GET /templates/locations.xlsx, POST /entities/{id}/locations/upload
//   CL-LOC-03 location detail    GET/PUT /locations/{id}/profile
//   CL-LOC-04 jurisdiction       GET /jurisdictions, POST /locations/{id}/jurisdiction
//   CL-LOC-05 resolver           GET /location-resolver, POST/DELETE /location-aliases
//   CL-TEN-01/02 tenants         GET/POST /tenants, PUT /me/tenant
// Every save appends to the entity's change history. Nothing here sends
// email or SMS. The labour-office directory is not loaded in this build:
// jurisdiction suggestions say so and carry a low confidence.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

func (s *Server) registerOnboardingRoutes() {
	rt := s.router
	rt.addCap("GET", "/entities/{id}/settings", "organization.read", s.docGet("settings"))
	rt.addCap("PUT", "/entities/{id}/settings", "organization.manage", s.docPut("settings"))
	rt.addCap("GET", "/entities/{id}/profile", "organization.read", s.docGet("profile"))
	rt.addCap("PUT", "/entities/{id}/profile", "organization.manage", s.docPut("profile"))
	rt.addCap("GET", "/entities/{id}/policies", "organization.read", s.docGet("policies"))
	rt.addCap("PUT", "/entities/{id}/policies", "policy.write", s.docPut("policies"))
	rt.addCap("GET", "/entities/{id}/wage-structure", "organization.read", s.docGet("wage_structure"))
	rt.addCap("PUT", "/entities/{id}/wage-structure", "policy.write", s.docPut("wage_structure"))
	rt.addCap("GET", "/policies/company-policy-master", "organization.read", s.handlePolicyMaster)
	rt.addCap("GET", "/entities/{id}/locations", "location.read", s.handleEntityLocations)
	rt.addCap("GET", "/templates/locations.xlsx", "location.read", s.handleLocationTemplate)
	rt.addCap("GET", "/weekly-off", "workspace.read", s.handleWeeklyOffGet)
	rt.addCap("PUT", "/weekly-off", "location.manage", s.handleWeeklyOffPut)
	rt.addCap("POST", "/entities/{id}/locations/upload", "location.manage", s.handleLocationUpload)
	rt.addCap("GET", "/locations/{id}/profile", "location.read", s.handleGetLocationProfile)
	rt.addCap("PUT", "/locations/{id}/profile", "location.manage", s.handlePutLocationProfile)
	rt.addCap("GET", "/jurisdictions", "location.read", s.handleJurisdictions)
	rt.addCap("POST", "/locations/{id}/jurisdiction", "location.manage", s.handleJurisdictionDecision)
	rt.addCap("GET", "/location-resolver", "location.read", s.handleResolver)
	rt.addCap("POST", "/location-aliases", "location.manage", s.handleAddAlias)
	rt.addCap("DELETE", "/location-aliases/{id}", "location.manage", s.handleDeleteAlias)
	rt.addCap("GET", "/tenants", "workspace.read", s.handleListTenants)
	rt.addCap("POST", "/tenants", "tenant.create", s.handleCreateTenant)
	rt.addCap("PUT", "/me/tenant", "context.set", s.handleSwitchTenant)
	s.registerOnboardingImportRoutes()
}

// ---------- reference lists ----------

var (
	onboardingIndustryTags     = []string{"manufacturing", "textiles", "pharma", "it_ites", "retail", "warehousing_logistics", "construction", "hospitality", "healthcare", "financial_services", "facility_services", "education", "other"}
	onboardingScenarioFlags    = []string{"principal_employer", "contractor", "bocw", "multi_state"}
	onboardingAGChoices        = []string{"state", "central", "derived"}
	onboardingAGOverridePolicy = []string{"not_allowed", "admin_with_reason", "any_with_reason"}
	onboardingEvidenceItems    = []string{"return_filing_ack", "challan_receipt", "register_signed_copy", "notice_display_photo", "inspection_visit_note"}
	onboardingWeeklyOffs       = []string{"Sunday", "Saturday & Sunday", "2nd & 4th Saturday + Sunday", "Rotational", "Other"}
	onboardingEncashModes      = []string{"SeparationOnly", "AnnualWindow", "NotAllowed"}
	onboardingIncludibility    = []string{"Include", "Exclude", "Conditional", "Review"}
	onboardingActivityTypes    = []string{"office", "factory", "warehouse", "store", "project"}
	onboardingEstCategories    = []string{"se", "factory", "construction", "other"}
	onboardingLocScenarioTags  = []string{"pe", "contractor", "bocw"}
	onboardingHeadcountBands   = []string{"1-9", "10-19", "20-49", "50-99", "100-299", "300-999", "1000+"}
	onboardingActCodeRe        = regexp.MustCompile(`^[a-z][a-z0-9_]{1,23}$`)
	onboardingMonthRe          = regexp.MustCompile(`^(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)(,(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec))*$`)
)

// onboardingPINStates: the first two digits of a PIN code and the states that postal
// region serves (India Post zones). One candidate resolves the state;
// several leave it for the user.
var onboardingPINStates = func() map[string][]string {
	m := map[string][]string{"11": {"Delhi"}, "12": {"Haryana"}, "13": {"Haryana"}, "14": {"Punjab"}, "15": {"Punjab"}, "16": {"Punjab", "Chandigarh"},
		"17": {"Himachal Pradesh"}, "18": {"Jammu and Kashmir"}, "19": {"Jammu and Kashmir", "Ladakh"}, "24": {"Uttar Pradesh", "Uttarakhand"},
		"26": {"Uttar Pradesh", "Uttarakhand"}, "30": {"Rajasthan"}, "31": {"Rajasthan"}, "32": {"Rajasthan"}, "33": {"Rajasthan"}, "34": {"Rajasthan"},
		"36": {"Gujarat"}, "37": {"Gujarat"}, "38": {"Gujarat", "Dadra and Nagar Haveli and Daman and Diu"}, "39": {"Gujarat"},
		"40": {"Maharashtra", "Goa"}, "41": {"Maharashtra"}, "42": {"Maharashtra"}, "43": {"Maharashtra"}, "44": {"Maharashtra"},
		"45": {"Madhya Pradesh"}, "46": {"Madhya Pradesh"}, "47": {"Madhya Pradesh"}, "48": {"Madhya Pradesh"}, "49": {"Chhattisgarh"},
		"50": {"Telangana"}, "51": {"Andhra Pradesh"}, "52": {"Andhra Pradesh"}, "53": {"Andhra Pradesh"},
		"56": {"Karnataka"}, "57": {"Karnataka"}, "58": {"Karnataka"}, "59": {"Karnataka"},
		"60": {"Tamil Nadu", "Puducherry"}, "61": {"Tamil Nadu"}, "62": {"Tamil Nadu"}, "63": {"Tamil Nadu"}, "64": {"Tamil Nadu"},
		"67": {"Kerala"}, "68": {"Kerala"}, "69": {"Kerala"}, "682": {"Kerala", "Lakshadweep"},
		"70": {"West Bengal"}, "71": {"West Bengal"}, "72": {"West Bengal"}, "73": {"West Bengal", "Sikkim"}, "74": {"West Bengal", "Andaman and Nicobar Islands"},
		"75": {"Odisha"}, "76": {"Odisha"}, "77": {"Odisha"}, "78": {"Assam"},
		"79": {"Arunachal Pradesh", "Manipur", "Meghalaya", "Mizoram", "Nagaland", "Tripura"},
		"80": {"Bihar", "Jharkhand"}, "81": {"Bihar", "Jharkhand"}, "82": {"Bihar", "Jharkhand"}, "83": {"Jharkhand"}, "84": {"Bihar"}, "85": {"Bihar"}}
	for _, p := range []string{"20", "21", "22", "23", "25", "27", "28"} {
		m[p] = []string{"Uttar Pradesh"}
	}
	return m
}()

// locationStatesForPIN returns the candidate states for a 6-digit PIN.
func locationStatesForPIN(pin string) []string {
	if !pinRe.MatchString(pin) {
		return nil
	}
	return onboardingPINStates[pin[:2]]
}

// ---------- entity documents ----------

type agOverride struct {
	ActCode    string `json:"act_code"`
	LocationID string `json:"location_id,omitempty"`
	Government string `json:"government"` // state | central
	Reason     string `json:"reason"`
}
type evidenceReq struct {
	Item     string `json:"item"`
	Required bool   `json:"required"`
}
type approvalSettings struct {
	MakerChecker             bool     `json:"maker_checker"`
	PackLockNeedsReviewer    bool     `json:"pack_lock_needs_reviewer"`
	ReturnFiledNeedsEvidence bool     `json:"return_filed_needs_evidence"`
	ReviewerIDs              []string `json:"reviewer_ids"`
}
type companySettings struct {
	AGOverridePolicy string           `json:"ag_override_policy"`
	AGOverrides      []agOverride     `json:"ag_overrides"`
	Evidence         []evidenceReq    `json:"evidence_requirements"`
	Approvals        approvalSettings `json:"approvals"`
}

type wageBand struct {
	Label string `json:"label"`
	Min   *int   `json:"min"`
	Max   *int   `json:"max"`
	Count *int   `json:"count"`
}
type complianceProfile struct {
	IndustryTags        []string   `json:"industry_tags"`
	AGDefault           string     `json:"ag_default"`
	ScenarioFlags       []string   `json:"scenario_flags"`
	HeadcountCurrent    *int       `json:"headcount_current"`
	HeadcountPeak       *int       `json:"headcount_peak"`
	WomenPresent        string     `json:"women_present"` // Y | N | ""
	WomenCount          *int       `json:"women_count"`
	ContractLabourCount *int       `json:"contract_labour_count"`
	ContractorsCount    *int       `json:"contractors_count"`
	MigrantWorkersCount *int       `json:"migrant_workers_count"`
	ApprenticesCount    *int       `json:"apprentices_count"`
	WageBands           []wageBand `json:"wage_bands"`
	Notes               string     `json:"notes"`
}

// policyRow uses the Company_Policy_Master columns of the owner's
// Validation_Rule_Library.xlsx, plus the leave defaults of CL-POL-01.
type policyRow struct {
	CompanyCode           string   `json:"company_code"`
	EstablishmentCode     string   `json:"establishment_code"`
	WagePaymentDueDay     *int     `json:"wage_payment_due_day"`
	WeeklyOffPattern      string   `json:"weekly_off_pattern"`
	HolidayCalendarID     string   `json:"holiday_calendar_id"`
	OTRateMultiplier      *float64 `json:"ot_rate_multiplier"`
	LeaveEncashmentMode   string   `json:"leave_encashment_mode"`
	AnnualEncashmentMonth string   `json:"annual_encashment_month"`
	RoundingPolicy        string   `json:"rounding_policy"`
	Notes                 string   `json:"notes"`
	LeaveCLDays           *float64 `json:"leave_cl_days"`
	LeaveSLDays           *float64 `json:"leave_sl_days"`
	LeaveELDays           *float64 `json:"leave_el_days"`
}
type companyPolicies struct {
	Default   policyRow   `json:"default"`
	Overrides []policyRow `json:"location_overrides"`
}

// wageHead uses the Component_Mapping_Master columns.
type wageHead struct {
	SalaryHead      string `json:"salary_head"`
	HeadType        string `json:"head_type"` // Earning | Deduction | Statutory
	IsRegular       string `json:"is_regular"`
	PFIncludible    string `json:"pf_includible"`
	ESIIncludible   string `json:"esi_includible"`
	MWIncludible    string `json:"mw_includible"`
	BonusRelated    string `json:"bonus_related"`
	LeaveEncashment string `json:"leave_encashment"`
	OTRelated       string `json:"ot_related"`
	Notes           string `json:"notes"`
}
type wageStructure struct {
	BasicPercent     *float64   `json:"basic_percent"`
	Heads            []wageHead `json:"heads"`
	SpecialWageHeads string     `json:"special_wage_heads"`
	Notes            string     `json:"notes"`
	// WageInput is how this client sends wages: monthly, a daily rate, or
	// the amount paid each day. DailyLandsIn is basic or gross.
	WageInput    string `json:"wage_input"`
	DailyLandsIn string `json:"daily_lands_in"`
}

func onboardingText(errs *[]string, v *string, max int, what string) {
	x, ok := cleanText(*v, max)
	if !ok {
		*errs = append(*errs, fmt.Sprintf("%s must be plain text (max %d characters)", what, max))
	}
	*v = x
}

func onboardingNonNeg(errs *[]string, v *int, what string) {
	if v != nil && (*v < 0 || *v > 10000000) {
		*errs = append(*errs, what+" must be a number (0 or more).")
	}
}

func onboardingYN(errs *[]string, v *string, what string) {
	*v = strings.ToUpper(strings.TrimSpace(*v))
	if *v != "" && *v != "Y" && *v != "N" {
		*errs = append(*errs, what+" must be Y or N")
	}
}

// normaliseDoc validates a document body for kind; locCodes are the codes
// and ids of the entity's locations, members the org's member ids.
func (s *Server) normaliseDoc(kind string, raw json.RawMessage, ent Entity, locIDs map[string]bool, locCodes map[string]bool, members map[string]portfolioMemberRef) (any, []string) {
	var errs []string
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	switch kind {
	case "settings":
		var d companySettings
		if err := dec.Decode(&d); err != nil {
			return nil, []string{"invalid body: " + err.Error()}
		}
		if d.AGOverridePolicy == "" {
			d.AGOverridePolicy = "admin_with_reason"
		}
		if !contains(onboardingAGOverridePolicy, d.AGOverridePolicy) {
			errs = append(errs, "ag_override_policy must be one of "+strings.Join(onboardingAGOverridePolicy, ", "))
		}
		if len(d.AGOverrides) > 200 {
			errs = append(errs, "at most 200 appropriate-government overrides")
		}
		if d.AGOverridePolicy == "not_allowed" && len(d.AGOverrides) > 0 {
			errs = append(errs, "overrides are not allowed by the chosen policy; remove them or change the policy")
		}
		for i := range d.AGOverrides {
			o := &d.AGOverrides[i]
			o.ActCode = strings.ToLower(strings.TrimSpace(o.ActCode))
			if !onboardingActCodeRe.MatchString(o.ActCode) {
				errs = append(errs, "override "+itoa(i+1)+": act_code is required (e.g. clra, factories, se)")
			}
			if o.Government != "state" && o.Government != "central" {
				errs = append(errs, "override "+itoa(i+1)+": government must be state or central")
			}
			if o.LocationID != "" && !locIDs[o.LocationID] {
				errs = append(errs, "override "+itoa(i+1)+": location is not one of this company's locations")
			}
			onboardingText(&errs, &o.Reason, 300, "override reason")
			if o.Reason == "" {
				errs = append(errs, "override "+itoa(i+1)+": a reason is required")
			}
		}
		seen := map[string]bool{}
		for _, e := range d.Evidence {
			if !contains(onboardingEvidenceItems, e.Item) || seen[e.Item] {
				errs = append(errs, "evidence item must be one of "+strings.Join(onboardingEvidenceItems, ", ")+" (each once)")
			}
			seen[e.Item] = true
		}
		if d.AGOverrides == nil {
			d.AGOverrides = []agOverride{}
		}
		if d.Evidence == nil {
			d.Evidence = []evidenceReq{}
		}
		if d.Approvals.ReviewerIDs == nil {
			d.Approvals.ReviewerIDs = []string{}
		}
		for _, id := range d.Approvals.ReviewerIDs {
			if _, ok := members[id]; !ok {
				errs = append(errs, "reviewer "+quote(id)+" is not a member of this organisation")
			}
		}
		return d, errs
	case "profile":
		var d complianceProfile
		if err := dec.Decode(&d); err != nil {
			if strings.Contains(err.Error(), "cannot unmarshal") {
				return nil, []string{"Headcount must be a number."}
			}
			return nil, []string{"invalid body: " + err.Error()}
		}
		if len(d.IndustryTags) == 0 {
			errs = append(errs, "choose at least one industry tag")
		}
		for _, t := range d.IndustryTags {
			if !contains(onboardingIndustryTags, t) {
				errs = append(errs, unknownIndustryTagMsg(t))
			}
		}
		if !contains(onboardingAGChoices, d.AGDefault) {
			errs = append(errs, "appropriate government default must be state, central or derived")
		}
		for _, f := range d.ScenarioFlags {
			if !contains(onboardingScenarioFlags, f) {
				errs = append(errs, "unknown scenario flag "+quote(f))
			}
		}
		for _, x := range []struct {
			v *int
			n string
		}{{d.HeadcountCurrent, "Headcount"}, {d.HeadcountPeak, "Peak headcount"}, {d.WomenCount, "Women count"}, {d.ContractLabourCount, "Contract labour count"},
			{d.ContractorsCount, "Contractors count"}, {d.MigrantWorkersCount, "Migrant workers count"}, {d.ApprenticesCount, "Apprentices count"}} {
			onboardingNonNeg(&errs, x.v, x.n)
		}
		if d.HeadcountCurrent != nil && d.HeadcountPeak != nil && *d.HeadcountPeak < *d.HeadcountCurrent {
			errs = append(errs, "peak headcount must not be below the current headcount")
		}
		onboardingYN(&errs, &d.WomenPresent, "women_present")
		if d.WomenPresent == "N" && d.WomenCount != nil && *d.WomenCount > 0 {
			errs = append(errs, "women count is above 0 but women employees present is N")
		}
		if len(d.WageBands) > 12 {
			errs = append(errs, "at most 12 wage bands")
		}
		for i := range d.WageBands {
			b := &d.WageBands[i]
			onboardingText(&errs, &b.Label, 60, "wage band label")
			onboardingNonNeg(&errs, b.Min, "wage band minimum")
			onboardingNonNeg(&errs, b.Max, "wage band maximum")
			onboardingNonNeg(&errs, b.Count, "wage band count")
			if b.Min != nil && b.Max != nil && *b.Max < *b.Min {
				errs = append(errs, "wage band "+itoa(i+1)+": maximum below minimum")
			}
		}
		onboardingText(&errs, &d.Notes, 600, "notes")
		if d.ScenarioFlags == nil {
			d.ScenarioFlags = []string{}
		}
		if d.WageBands == nil {
			d.WageBands = []wageBand{}
		}
		return d, errs
	case "policies":
		var d companyPolicies
		if err := dec.Decode(&d); err != nil {
			return nil, []string{"invalid body: " + err.Error()}
		}
		check := func(p *policyRow, where string, def bool) {
			p.CompanyCode = ent.Code
			if def {
				p.EstablishmentCode = ""
				if p.WagePaymentDueDay == nil {
					errs = append(errs, "wage_payment_due_day is required for the company default")
				}
			}
			if p.WagePaymentDueDay != nil && (*p.WagePaymentDueDay < 1 || *p.WagePaymentDueDay > 31) {
				errs = append(errs, where+": wage_payment_due_day must be 1 to 31")
			}
			if p.WeeklyOffPattern != "" && !contains(onboardingWeeklyOffs, p.WeeklyOffPattern) {
				errs = append(errs, where+": weekly_off_pattern must be one of "+strings.Join(onboardingWeeklyOffs, ", "))
			}
			if p.OTRateMultiplier != nil && (*p.OTRateMultiplier < 1 || *p.OTRateMultiplier > 4) {
				errs = append(errs, where+": ot_rate_multiplier must be between 1 and 4")
			}
			if p.LeaveEncashmentMode != "" && !contains(onboardingEncashModes, p.LeaveEncashmentMode) {
				errs = append(errs, where+": leave_encashment_mode must be SeparationOnly, AnnualWindow or NotAllowed")
			}
			if p.LeaveEncashmentMode == "AnnualWindow" && !onboardingMonthRe.MatchString(p.AnnualEncashmentMonth) {
				errs = append(errs, where+": annual_encashment_month is required for AnnualWindow (e.g. Mar or Mar,Sep)")
			}
			for _, v := range []*float64{p.LeaveCLDays, p.LeaveSLDays, p.LeaveELDays} {
				if v != nil && (*v < 0 || *v > 60) {
					errs = append(errs, where+": leave days must be 0 to 60")
					break
				}
			}
			onboardingText(&errs, &p.HolidayCalendarID, 60, "holiday_calendar_id")
			onboardingText(&errs, &p.RoundingPolicy, 60, "rounding_policy")
			onboardingText(&errs, &p.Notes, 300, "notes")
		}
		check(&d.Default, "company default", true)
		seen := map[string]bool{}
		for i := range d.Overrides {
			o := &d.Overrides[i]
			o.EstablishmentCode = strings.TrimSpace(o.EstablishmentCode)
			where := "location override " + itoa(i+1)
			if !locCodes[strings.ToUpper(o.EstablishmentCode)] {
				errs = append(errs, where+": establishment_code must be the code of one of this company's locations")
			}
			if seen[strings.ToUpper(o.EstablishmentCode)] {
				errs = append(errs, where+": a location may have one override")
			}
			seen[strings.ToUpper(o.EstablishmentCode)] = true
			o.EstablishmentCode = strings.ToUpper(o.EstablishmentCode)
			check(o, where, false)
		}
		if d.Overrides == nil {
			d.Overrides = []policyRow{}
		}
		return d, errs
	case "wage_structure":
		var d wageStructure
		if err := dec.Decode(&d); err != nil {
			return nil, []string{"invalid body: " + err.Error()}
		}
		if d.BasicPercent != nil && (*d.BasicPercent < 0 || *d.BasicPercent > 100) {
			errs = append(errs, "basic_percent must be 0 to 100")
		}
		switch strings.ToLower(strings.TrimSpace(d.WageInput)) {
		case "", "monthly":
			d.WageInput = "monthly"
		case "daily_rate":
			d.WageInput = "daily_rate"
		case "daily_paid":
			d.WageInput = "daily_paid"
		default:
			errs = append(errs, "wage_input must be monthly, daily_rate or daily_paid")
		}
		switch strings.ToLower(strings.TrimSpace(d.DailyLandsIn)) {
		case "", "basic":
			d.DailyLandsIn = "basic"
		case "gross":
			d.DailyLandsIn = "gross"
		default:
			errs = append(errs, "daily_lands_in must be basic or gross")
		}
		if len(d.Heads) > 100 {
			errs = append(errs, "at most 100 salary heads")
		}
		seen := map[string]bool{}
		for i := range d.Heads {
			h := &d.Heads[i]
			where := "salary head " + itoa(i+1)
			onboardingText(&errs, &h.SalaryHead, 80, where+" name")
			if h.SalaryHead == "" {
				errs = append(errs, where+": salary_head is required")
			}
			if seen[strings.ToLower(h.SalaryHead)] {
				errs = append(errs, where+": "+quote(h.SalaryHead)+" is listed twice")
			}
			seen[strings.ToLower(h.SalaryHead)] = true
			if !contains([]string{"Earning", "Deduction", "Statutory"}, h.HeadType) {
				errs = append(errs, where+": head_type must be Earning, Deduction or Statutory")
			}
			for _, x := range []struct {
				v *string
				n string
			}{{&h.PFIncludible, "pf_includible"}, {&h.ESIIncludible, "esi_includible"}, {&h.MWIncludible, "mw_includible"}} {
				if *x.v == "" {
					*x.v = "Review"
				}
				if !contains(onboardingIncludibility, *x.v) {
					errs = append(errs, where+": "+x.n+" must be Include, Exclude, Conditional or Review")
				}
			}
			for _, x := range []struct {
				v *string
				n string
			}{{&h.IsRegular, "is_regular"}, {&h.BonusRelated, "bonus_related"}, {&h.LeaveEncashment, "leave_encashment"}, {&h.OTRelated, "ot_related"}} {
				onboardingYN(&errs, x.v, where+" "+x.n)
			}
			onboardingText(&errs, &h.Notes, 300, where+" notes")
		}
		onboardingText(&errs, &d.SpecialWageHeads, 600, "special_wage_heads")
		onboardingText(&errs, &d.Notes, 600, "notes")
		if d.Heads == nil {
			d.Heads = []wageHead{}
		}
		return d, errs
	}
	return nil, []string{"unknown document"}
}

// onboardingFlatten turns a JSON document into dotted keys for the change history.
func onboardingFlatten(prefix string, v any, out map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			onboardingFlatten(prefix+"."+k, y, out)
		}
	case []any:
		for i, y := range x {
			onboardingFlatten(prefix+"["+strconv.Itoa(i)+"]", y, out)
		}
	case nil:
		out[prefix] = ""
	default:
		out[prefix] = fmt.Sprint(x)
	}
}

func onboardingDiffDocs(kind string, a, b json.RawMessage) []FieldChange {
	var x, y any
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	fa, fb := map[string]string{}, map[string]string{}
	onboardingFlatten(kind, x, fa)
	onboardingFlatten(kind, y, fb)
	keys := map[string]bool{}
	for k := range fa {
		keys[k] = true
	}
	for k := range fb {
		keys[k] = true
	}
	var out []FieldChange
	for _, k := range sortedKeys(keys) {
		if fa[k] != fb[k] {
			out = append(out, FieldChange{Field: k, From: fa[k], To: fb[k]})
		}
	}
	if len(out) > 60 {
		out = append(out[:60], FieldChange{Field: kind, To: fmt.Sprintf("and %d more changes", len(out)-60)})
	}
	return out
}

// entityLocs: the entity's locations the caller may see, with profiles.
func (s *Server) entityLocs(a *authCtx, e Entity, f entityOrgFacts) ([]workforce.Location, map[string]LocationProfile, error) {
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return nil, nil, err
	}
	in := a.visibleLocs(entityLocations(e, f.all, f.locs))
	var out []workforce.Location
	for _, l := range f.locs {
		if in[l.ID] {
			out = append(out, l)
		}
	}
	return out, profs, nil
}

// derivedProfile: what the latest data says about the entity (CL-PROF-02).
func (s *Server) derivedProfile(a *authCtx, e Entity, f entityOrgFacts) map[string]any {
	in := a.visibleLocs(entityLocations(e, f.all, f.locs))
	states := map[string]bool{}
	for _, l := range f.locs {
		if in[l.ID] {
			states[l.State] = true
		}
	}
	out := map[string]any{"locations": len(in), "states": sortedKeys(states), "multi_state": len(states) > 1}
	for _, d := range f.datasets {
		var emps []workforce.Employee
		for _, x := range d.Employees {
			if in[x.LocationID] {
				emps = append(emps, x)
			}
		}
		if len(emps) == 0 {
			continue
		}
		women, contract, apprentices := 0, 0, 0
		for _, x := range emps {
			if x.Gender == "F" {
				women++
			}
			if x.EngagedVia == "contractor" || x.Nature == "contract" {
				contract++
			}
			if x.Nature == "apprentice" {
				apprentices++
			}
		}
		latest := ""
		for _, p := range d.Periods {
			if p > latest {
				latest = p
			}
		}
		bands := []int{0, 0, 0}
		for _, m := range d.Months {
			if m.Period != latest || !in[m.LocationID] {
				continue
			}
			g, err := parseMoney(m.Gross)
			if err != nil {
				continue
			}
			switch r := g / 100; {
			case r <= 15000:
				bands[0]++
			case r <= 21000:
				bands[1]++
			default:
				bands[2]++
			}
		}
		out["dataset_id"], out["dataset_name"], out["period"] = d.ID, d.Name, latest
		out["headcount"], out["women_count"], out["contract_labour_count"], out["apprentices_count"] = len(emps), women, contract, apprentices
		out["wage_bands"] = []map[string]any{
			{"label": "Up to ₹15,000 gross", "min": 0, "max": 15000, "count": bands[0]},
			{"label": "₹15,001 to ₹21,000 gross", "min": 15001, "max": 21000, "count": bands[1]},
			{"label": "Above ₹21,000 gross", "min": 21001, "max": nil, "count": bands[2]},
		}
		break
	}
	return out
}

// onboardingProfileGaps lists what an incomplete profile is missing ("Incomplete
// profile" warnings for scope generation).
func onboardingProfileGaps(d *complianceProfile) []string {
	if d == nil {
		return []string{"Compliance profile not saved"}
	}
	g := []string{}
	if len(d.IndustryTags) == 0 {
		g = append(g, "Industry tags")
	}
	if d.AGDefault == "" {
		g = append(g, "Appropriate government default")
	}
	if d.HeadcountCurrent == nil {
		g = append(g, "Current headcount")
	}
	if d.WomenPresent == "" {
		g = append(g, "Women employees present")
	}
	return g
}

func (s *Server) docGet(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		e, f, ae := s.entityFromPathLite(a, p["id"])
		if ae != nil {
			return ae
		}
		if kind == "profile" {
			ds, err := s.repo.ListDatasets(a.Org.ID)
			if err != nil {
				return repoErr(err)
			}
			sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt.After(ds[j].CreatedAt) })
			f.datasets = ds
		}
		d, err := s.repo.EntityDoc(a.Org.ID, e.ID, kind)
		var data any
		version := 0
		if err == nil {
			data, version = d.Data, d.Version
		} else if !errors.Is(err, ErrNotFound) {
			return repoErr(err)
		}
		locs, profs, err := s.entityLocs(a, e, f)
		if err != nil {
			return repoErr(err)
		}
		type locRef struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Code string `json:"code"`
		}
		lr := []locRef{}
		for _, l := range locs {
			lr = append(lr, locRef{ID: l.ID, Name: l.Name, Code: profs[l.ID].Code})
		}
		out := map[string]any{"entity": e, "kind": kind, "data": data, "version": version, "locations": lr,
			"updated_at": d.UpdatedAt, "updated_by": d.UpdatedBy}
		switch kind {
		case "settings":
			_, list, _ := s.memberRefs(a.Org.ID, a.Org.Kind)
			out["members"], out["ag_override_policies"], out["evidence_items"] = list, onboardingAGOverridePolicy, onboardingEvidenceItems
		case "profile":
			var cp *complianceProfile
			if data != nil {
				var x complianceProfile
				if json.Unmarshal(d.Data, &x) == nil {
					cp = &x
				}
			}
			out["industry_tags"], out["scenario_flags"], out["ag_choices"] = onboardingIndustryTags, onboardingScenarioFlags, onboardingAGChoices
			out["derived"], out["gaps"] = s.derivedProfile(a, e, f), onboardingProfileGaps(cp)
		case "policies":
			out["weekly_off_patterns"], out["encashment_modes"] = onboardingWeeklyOffs, onboardingEncashModes
			out["columns"] = []string{"company_code", "establishment_code", "wage_payment_due_day", "weekly_off_pattern", "holiday_calendar_id", "ot_rate_multiplier",
				"leave_encashment_mode", "annual_encashment_month", "rounding_policy", "notes", "leave_cl_days", "leave_sl_days", "leave_el_days"}
		case "wage_structure":
			out["includibility"] = onboardingIncludibility
		}
		writeJSON(w, http.StatusOK, out)
		return nil
	}
}

func (s *Server) docPut(kind string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
		e, f, ae := s.entityFromPathLite(a, p["id"])
		if ae != nil {
			return ae
		}
		var in struct {
			Data    json.RawMessage `json:"data"`
			Version int             `json:"version"`
			Note    string          `json:"note"`
		}
		if e := decodeJSON(r, &in); e != nil {
			return e
		}
		if len(in.Data) == 0 || string(in.Data) == "null" {
			return validationErr([]string{"data is required"})
		}
		locs, profs, err := s.entityLocs(a, e, f)
		if err != nil {
			return repoErr(err)
		}
		ids, codes := map[string]bool{}, map[string]bool{}
		for _, l := range locs {
			ids[l.ID] = true
			if c := profs[l.ID].Code; c != "" {
				codes[strings.ToUpper(c)] = true
			}
		}
		members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
		if err != nil {
			return repoErr(err)
		}
		if kind == "policies" && e.Code == "" {
			return validationErr([]string{"give the company a code first (Company code is the policy master key)"})
		}
		doc, errs := s.normaliseDoc(kind, in.Data, e, ids, codes, members)
		if len(errs) > 0 {
			return validationErr(errs)
		}
		note, _ := cleanText(in.Note, 300)
		data, _ := json.Marshal(doc)
		old, _ := s.repo.EntityDoc(a.Org.ID, e.ID, kind)
		now := s.now()
		d := EntityDoc{OrgID: a.Org.ID, EntityID: e.ID, Kind: kind, Data: data, Version: old.Version + 1, UpdatedAt: now, UpdatedBy: a.User.Name}
		ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: e.ID, Version: e.Version, Action: kind + "_updated",
			Changes: onboardingDiffDocs(kind, old.Data, data), Note: note, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
		if err := s.repo.PutEntityDoc(d, ch, in.Version); err != nil {
			if errors.Is(err, ErrVersionConflict) {
				return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: "someone else saved this meanwhile; reload and apply your change again",
					Extra: map[string]any{"current_version": old.Version}}
			}
			return repoErr(err)
		}
		writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "data": doc, "version": d.Version, "updated_at": now})
		return nil
	}
}

// CompanyPolicyMaster returns the org's policies as Company_Policy_Master
// rows (company default first, then location overrides), for validation
// rules that read wage_payment_due_day, weekly_off_pattern,
// ot_rate_multiplier, leave_encashment_mode and the leave defaults.
func (s *Server) CompanyPolicyMaster(orgID string) ([]policyRow, error) {
	docs, err := s.repo.ListEntityDocs(orgID, "policies")
	if err != nil {
		return nil, err
	}
	var out []policyRow
	for _, d := range docs {
		var p companyPolicies
		if json.Unmarshal(d.Data, &p) != nil {
			continue
		}
		out = append(out, p.Default)
		out = append(out, p.Overrides...)
	}
	return out, nil
}

func (s *Server) handlePolicyMaster(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	rows, err := s.CompanyPolicyMaster(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	all, locs, _ := s.orgEntities(a.Org.ID)
	visible := map[string]bool{}
	for _, e := range all {
		if s.entityAllowed(a, e, all, locs) {
			visible[e.Code] = true
		}
	}
	out := []policyRow{}
	for _, p := range rows {
		if visible[p.CompanyCode] {
			out = append(out, p)
		}
	}
	if out == nil {
		out = []policyRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": "Company_Policy_Master", "items": out})
	return nil
}

// ---------- locations (CL-LOC) ----------

type locationProfileRow struct {
	workforce.Location
	Profile              LocationProfile `json:"profile"`
	PINStates            []string        `json:"pin_states"`
	Suggestion           Jurisdiction    `json:"jurisdiction_suggestion"`
	MissingRegistrations []string        `json:"missing_registrations"`
}

// locationSuggestJurisdiction: no labour-office directory is loaded, so the
// suggestion names the district's labour office generically and says so.
func locationSuggestJurisdiction(l workforce.Location, p LocationProfile) Jurisdiction {
	j := Jurisdiction{State: l.State, District: p.District}
	switch {
	case p.District != "" && l.State != "":
		j.SuggestedOffice = "Labour office for " + p.District + " district, " + l.State
		j.SuggestedCircle = p.District
		j.Confidence = 55
		j.Basis = "From the location's district and state. The labour-office directory is not loaded in this build; confirm the office named on your registration certificate."
	case l.State != "":
		j.SuggestedOffice = "State labour department, " + l.State
		j.Confidence = 25
		j.Basis = "Only the state is known. Add the district (or override with the office on your registration certificate)."
	default:
		j.Basis = "State and district are unknown."
	}
	return j
}

func (s *Server) locRow(l workforce.Location, p LocationProfile) locationProfileRow {
	if z := strings.TrimSpace(l.MWZone); z != "" { // the profile shows the zone the registers use
		p.MWZone = z
	}
	if p.ScenarioTags == nil {
		p.ScenarioTags = []string{}
	}
	if p.Jurisdiction.Status == "" {
		p.Jurisdiction.Status = "unmapped"
	}
	if p.IndustryTags == nil {
		p.IndustryTags = []string{}
	}
	if p.Contractors == nil {
		p.Contractors = []LocationContractor{}
	}
	if p.RegValidTo == nil {
		p.RegValidTo = map[string]string{}
	}
	if p.CountryCode == "" {
		p.CountryCode = "IN"
	}
	p.LocationID, p.OrgID = l.ID, l.OrgID
	ps := locationStatesForPIN(l.PIN)
	if ps == nil {
		ps = []string{}
	}
	miss := locationMissingRegistrations(l)
	if miss == nil {
		miss = []string{}
	}
	return locationProfileRow{Location: l, Profile: p, PINStates: ps, Suggestion: locationSuggestJurisdiction(l, p), MissingRegistrations: miss}
}

func (s *Server) handleEntityLocations(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	e, f, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	locs, profs, err := s.entityLocs(a, e, f)
	if err != nil {
		return repoErr(err)
	}
	page, next := entityPage(locs, r, func(x workforce.Location) string { return x.ID }, 500, 2000)
	rows := make([]locationProfileRow, 0, len(page))
	for _, l := range page {
		rows = append(rows, s.locRow(l, profs[l.ID]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"entity": e, "items": rows, "next": next, "total": len(locs), "activity_types": onboardingActivityTypes, "establishment_categories": onboardingEstCategories,
		"scenario_tags": onboardingLocScenarioTags, "headcount_bands": onboardingHeadcountBands,
		"industry_tags": onboardingIndustryTags, "establishment_types": establishmentTypes, "location_code_hint": locationCodeHint, "se_hint": establishmentHint})
	return nil
}

func (s *Server) locationFromPath(a *authCtx, id string) (workforce.Location, LocationProfile, *apiError) {
	l, err := s.repo.Location(a.Org.ID, id)
	if err != nil {
		return l, LocationProfile{}, errNotFoundAPI
	}
	// Company screens follow the company, not the header context: the
	// caller needs access to the location's entity (and, for a
	// location-scoped role, to the location itself).
	all, locs, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return l, LocationProfile{}, repoErr(err)
	}
	allowed := false
	for _, e := range all {
		if (e.ID == l.EntityID || (l.EntityID == "" && e.IsDefault)) && s.entityAllowed(a, e, all, locs) {
			allowed = true
		}
	}
	if !allowed || (a.Role.Scoped && !contains(a.roleLocs, l.ID)) {
		return l, LocationProfile{}, errNotFoundAPI
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return l, LocationProfile{}, repoErr(err)
	}
	return l, profs[l.ID], nil
}

func (s *Server) handleGetLocationProfile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, pr, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	ent := ""
	if e, err := s.repo.Entity(a.Org.ID, l.EntityID); err == nil {
		ent = e.Name
	}
	ests, _ := s.repo.ListEstablishments(a.Org.ID)
	mine := []Establishment{}
	for _, x := range ests {
		if x.EntityID == l.EntityID {
			mine = append(mine, x)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"location": s.locRow(l, pr), "entity_name": ent, "activity_types": onboardingActivityTypes,
		"establishment_categories": onboardingEstCategories, "establishment_types": establishmentTypes, "registration_keys": registrationKeys,
		"type_registrations": locationTypeRegistrations, "industry_tags": onboardingIndustryTags, "establishments": mine,
		"scenario_tags": onboardingLocScenarioTags, "headcount_bands": onboardingHeadcountBands, "states": indianStates,
		"location_code_hint": locationCodeHint, "se_hint": establishmentHint})
	return nil
}

func (s *Server) handlePutLocationProfile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, pr, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in locationProfileInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	errs := locationApplyProfile(&l, &pr, in, false)
	nl, lerrs := normaliseLocation(l)
	errs = append(errs, lerrs...)
	if len(errs) > 0 {
		return validationErr(errs)
	}
	nl.ID, nl.OrgID, nl.EntityID = l.ID, l.OrgID, l.EntityID
	pr.OrgID, pr.LocationID, pr.UpdatedAt = a.Org.ID, l.ID, s.now()
	if pr.Jurisdiction.Status == "" {
		pr.Jurisdiction.Status = "unmapped"
	}
	if err := s.repo.PutLocationProfile(pr); err != nil {
		if errors.Is(err, ErrDuplicateCode) {
			return errf(http.StatusConflict, "duplicate_location_code", "Duplicate location code found: %s.", pr.Code)
		}
		return repoErr(err)
	}
	if err := s.repo.PutLocation(nl); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "duplicate_location", "a location named %q already exists", nl.Name)
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.locRow(nl, pr))
	return nil
}

func (s *Server) handleJurisdictions(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	ents, _ := s.repo.ListEntities(a.Org.ID)
	en := map[string]string{}
	for _, e := range ents {
		en[e.ID] = e.Name
	}
	type row struct {
		locationProfileRow
		EntityName string `json:"entity_name"`
	}
	rows := []row{}
	counts := map[string]int{}
	for _, l := range locs {
		if !a.inScope(l.ID) {
			continue
		}
		lr := s.locRow(l, profs[l.ID])
		counts[lr.Profile.Jurisdiction.Status]++
		rows = append(rows, row{locationProfileRow: lr, EntityName: en[l.EntityID]})
	}
	rows, next := entityPage(rows, r, func(x row) string { return x.ID }, 500, 2000)
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "next": next, "counts": counts, "states": indianStates,
		"note": "The labour-office directory is not loaded in this build: suggestions come from the district and state you enter. Accept, override with the office on your registration certificate, or defer."})
	return nil
}

func (s *Server) handleJurisdictionDecision(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, pr, ae := s.locationFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	var in struct {
		Action   string `json:"action"` // accept | override | defer | reset
		State    string `json:"state"`
		District string `json:"district"`
		Office   string `json:"office"`
		Circle   string `json:"circle"`
		Reason   string `json:"reason"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	sug := locationSuggestJurisdiction(l, pr)
	now := s.now()
	j := sug
	j.DecidedBy, j.DecidedAt = a.User.Name, &now
	var errs []string
	switch in.Action {
	case "accept":
		if sug.SuggestedOffice == "" {
			return validationErr([]string{"there is no suggestion to accept: add the state and district, or override"})
		}
		j.Status, j.Office, j.Circle = "accepted", sug.SuggestedOffice, sug.SuggestedCircle
	case "override":
		st, ok := canonicalState(in.State)
		if !ok {
			errs = append(errs, "choose the state")
		}
		var ok1, ok2, ok3, ok4 bool
		j.District, ok1 = cleanText(in.District, 80)
		j.Office, ok2 = cleanText(in.Office, 160)
		j.Circle, ok3 = cleanText(in.Circle, 120)
		j.Reason, ok4 = cleanText(in.Reason, 300)
		if !ok1 || !ok2 || !ok3 || !ok4 || j.District == "" || j.Office == "" {
			errs = append(errs, "district and office are required (plain text)")
		}
		j.Status, j.State = "overridden", st
	case "defer":
		j.Status = "deferred"
		j.Reason, _ = cleanText(in.Reason, 300)
	case "reset":
		j = sug
		j.Status = "unmapped"
	default:
		errs = append(errs, "action must be accept, override, defer or reset")
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	pr.OrgID, pr.LocationID, pr.Jurisdiction, pr.UpdatedAt = a.Org.ID, l.ID, j, now
	if pr.ScenarioTags == nil {
		pr.ScenarioTags = []string{}
	}
	if err := s.repo.PutLocationProfile(pr); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.locRow(l, pr))
	return nil
}

// ---------- bulk upload (CL-LOC-02) ----------

var locationTemplateCols = []string{"Location Code*", "Location Name*", "Address*", "Pincode*", "State", "City", "District", "Activity Type*", "Establishment Type*", "Start Date", "Scenario tags", "Headcount band", "Weekly Off", "Weekly Off Day"}

func (s *Server) handleLocationTemplate(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	b, err := writeXLSX([]xlsxSheet{
		{Name: "Locations", Rows: [][]string{locationTemplateCols,
			{"SYN001", "Synthetic Pune office", "Synthetic address: 1 Demo Road", "411001", "Maharashtra", "Pune", "Pune", "office", "se", "2026-04-01", "", "10-19", "5-day", ""}},
			Bold: 1, Widths: []float64{14, 28, 34, 10, 16, 14, 14, 14, 18, 12, 18, 14, 16, 16}},
		{Name: "Weekly offs", Rows: [][]string{
			{"Applies to", "Location Code", "Department", "Employee Category", "Weekly Off", "Weekly Off Day"},
			{"company", "", "", "", "6-day", ""},
			{"location", "SYN001", "", "", "5-day", ""},
			{"department", "SYN001", "Finance", "", "2nd-4th-sat", ""},
			{"category", "SYN001", "", "Housekeeping", "6-day", ""},
		}},
		{Name: "README", Rows: [][]string{{"Columns marked * are required. State is optional when the pincode identifies it."},
			{"Location Code: " + locationCodeHint + ". Unique across the workspace, not only the client: a code already used by another client is refused."},
			{"Activity Type: " + strings.Join(onboardingActivityTypes, ", ")}, {"Establishment Type: one of " + strings.Join(onboardingEstCategories, ", ") + ". se = Shops & Establishments (shop and commercial); construction = BOCW site. " + establishmentHint + " " + seCategoryNote},
			{"Scenario tags: any of pe, contractor, bocw separated by ;"}, {"Headcount band: " + strings.Join(onboardingHeadcountBands, ", ")},
			{"Weekly Off (Locations sheet): only 5-day, 6-day or staggered are accepted here, one value per location. Weekly Off Day is needed only for staggered (for example Wednesday)."},
			{"Richer patterns (2nd-4th-sat, two-saturdays, half-saturday, alternate) and rules by department or employee category go on the Weekly offs sheet, not in the Weekly Off column of the Locations sheet (a row with such a pattern there is rejected)."},
			{"Weekly offs sheet columns: Applies to (company, location, department or category), Location Code, Department, Employee Category, Weekly Off, Weekly Off Day. Department and Employee Category exist only on that sheet; they are rejected if filled on the Locations sheet."},
			{"This is the single-company template (Locations + Weekly offs). To load several companies, contractors and registrations in one file, use the Onboarding workbook (Entities, Locations, Contractors, Registrations) instead."},
			{"Start Date: YYYY-MM-DD. Use synthetic or your own data only."}}},
	})
	if err != nil {
		return errf(http.StatusInternalServerError, "internal", "could not build template").withCause(err)
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="records-locations-template.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

func (s *Server) handleLocationUpload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.entityFromPathLite(a, p["id"])
	if ae != nil {
		return ae
	}
	if a.roleScopedOnly() {
		return errOutOfScope
	}
	r.Body = http.MaxBytesReader(w, r.Body, onboardingImportMaxBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "expected multipart/form-data with a 'file' field of at most 25 MB")
	}
	defer r.MultipartForm.RemoveAll()
	fh, _, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "invalid_upload", "missing 'file' field")
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, onboardingImportMaxBytes+1))
	if err != nil || len(data) > onboardingImportMaxBytes {
		return errf(http.StatusBadRequest, "invalid_upload", "file too large (max 25 MB)")
	}
	book, err := readXLSX(data)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", err.Error())
	}
	var rows [][]xcell
	for _, n := range book.Order {
		if strings.EqualFold(n, "Locations") {
			rows = book.Sheets[n]
		}
	}
	if rows == nil && len(book.Order) > 0 {
		rows = book.Sheets[book.Order[0]]
	}
	if len(rows) < 2 {
		return validationErr([]string{"the sheet has no location rows"})
	}
	col := map[string]int{}
	for i, c := range rows[0] {
		col[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.V), "*"))] = i
	}
	var errs []string
	for _, req := range []string{"Location Code", "Location Name", "Address", "Pincode", "Activity Type", "Establishment Type"} {
		if _, ok := col[strings.ToLower(req)]; !ok {
			errs = append(errs, "Missing required column: "+req+".")
		}
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	get := func(r []xcell, name string) string {
		i, ok := col[strings.ToLower(name)]
		if !ok || i >= len(r) {
			return ""
		}
		v := strings.TrimSpace(r[i].V)
		if name == "Start Date" && r[i].Numeric {
			if d, ok := excelSerialDate(v); ok {
				return d
			}
		}
		return v
	}
	existing, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	// Rows upsert by location code (PG-20): a code already in the
	// organisation updates that location, and a row identical to it is
	// reported as unchanged, so the same file can be uploaded again.
	names, byCode := map[string]string{}, map[string]workforce.Location{}
	uncoded := map[string]workforce.Location{} // client + lower(name) → location without a code
	for _, l := range existing {
		names[l.EntityID+"\x00"+strings.ToLower(l.Name)] = l.ID // names are unique per client
		if c := profs[l.ID].Code; c != "" {
			byCode[strings.ToUpper(c)] = l
		} else {
			uncoded[l.EntityID+"\x00"+strings.ToLower(l.Name)] = l
		}
	}
	type uploadRow struct {
		loc    workforce.Location
		prof   LocationProfile
		status string // added | updated | unchanged
	}
	var rowsOut []uploadRow
	plan := OnboardingPlan{OrgID: a.Org.ID}
	clientName := map[string]string{}
	if ents, err := s.repo.ListEntities(a.Org.ID); err == nil {
		for _, e := range ents {
			clientName[e.ID] = e.Name
		}
	}
	var rerrs []onboardingRowError // team gaps item 2: one shape for both importers
	fail := func(n int, col, msg, code string) {
		rerrs = append(rerrs, onboardingRowError{Sheet: "Locations", Row: n, Column: col, Message: msg, Code: code})
	}
	fileNames := map[string]int{} // client + lower(name) -> first row in this file
	counts := map[string]int{"added": 0, "updated": 0, "unchanged": 0}
	now := s.now()
	seen := map[string]int{}
	for i, rw := range rows[1:] {
		n := i + 2
		if get(rw, "Location Code") == "" && get(rw, "Location Name") == "" {
			continue
		}
		in := locationProfileInput{Code: get(rw, "Location Code"), Name: get(rw, "Location Name"), Address: get(rw, "Address"), PIN: get(rw, "Pincode"),
			State: get(rw, "State"), City: get(rw, "City"), District: get(rw, "District"), ActivityType: strings.ToLower(get(rw, "Activity Type")),
			Establishment: strings.ToLower(get(rw, "Establishment Type")), StartDate: get(rw, "Start Date"), HeadcountBand: get(rw, "Headcount band")}
		for _, ignored := range []string{"Department", "Employee Category"} {
			if v := get(rw, ignored); v != "" {
				fail(n, ignored, locationSheetOnlyWeeklyOffsMsg(ignored, v), "column_not_supported")
			}
		}
		woRaw := get(rw, "Weekly Off")
		wo := normaliseWeeklyOffPattern(woRaw)
		if woRaw != "" && wo == "" {
			// G-01: an unrecognised value used to be dropped without a word.
			fail(n, "Weekly Off", locationSheetWeeklyOffUnknownMsg(woRaw), "weekly_off_invalid")
			continue
		}
		if wo != "" && wo != "5-day" && wo != "6-day" && wo != "staggered" {
			fail(n, "Weekly Off", locationSheetWeeklyOffMsg(woRaw), "weekly_off_not_supported")
			continue
		}
		woDay := strings.TrimSpace(get(rw, "Weekly Off Day"))
		if t := get(rw, "Scenario tags"); t != "" {
			in.ScenarioTags = strings.FieldsFunc(t, func(r rune) bool { return r == ';' || r == ',' })
		}
		code := strings.ToUpper(in.Code)
		if prev, dup := seen[code]; dup {
			fail(n, "Location Code", duplicateLocationCodeMsg(code, prev), "duplicate_code")
			continue
		}
		seen[code] = n
		if in.PIN == "" || !pinRe.MatchString(in.PIN) {
			fail(n, "Pincode", invalidPincodeMsg(in.PIN), "invalid_pincode")
			continue
		}
		if in.City == "" {
			in.City = in.District
		}
		cur, updating := byCode[code]
		if updating && cur.EntityID != "" && cur.EntityID != ent.ID {
			// D2b: the code is another client's; never update or move it.
			other := clientName[cur.EntityID]
			if other == "" {
				other = "another client"
			}
			fail(n, "Location Code", codeOfOtherClientMsg(code, other), "code_other_client")
			continue
		}
		if !updating {
			// A location created by a dataset upload has a name but no
			// code; the first bulk row with that name in this client gives
			// it the code instead of failing as a duplicate name.
			if l, ok := uncoded[ent.ID+"\x00"+strings.ToLower(strings.TrimSpace(in.Name))]; ok {
				cur, updating = l, true
				byCode[code] = l
				delete(uncoded, ent.ID+"\x00"+strings.ToLower(strings.TrimSpace(in.Name)))
			}
		}
		var l workforce.Location
		var pr LocationProfile
		if updating {
			l, pr = cur, profs[cur.ID]
		}
		rowErrs := locationApplyProfile(&l, &pr, in, !updating)
		if wo != "" {
			l.WeeklyOff, l.WeeklyOffDay = wo, woDay
		}
		if in.State == "" && len(locationStatesForPIN(in.PIN)) != 1 {
			rowErrs = append(rowErrs, "state is needed: pincode "+in.PIN+" does not identify one state")
		}
		nl, lerrs := normaliseLocation(l)
		rowErrs = append(rowErrs, lerrs...)
		rowEntity := ent.ID
		if updating && cur.EntityID != "" {
			rowEntity = cur.EntityID
		}
		nameKey := rowEntity + "\x00" + strings.ToLower(nl.Name)
		if prev, dup := fileNames[nameKey]; dup && nl.Name != "" {
			rowErrs = append(rowErrs, duplicateLocationNameMsg(nl.Name, prev))
		} else if id, taken := names[nameKey]; taken && id != cur.ID {
			rowErrs = append(rowErrs, "a location named "+quote(nl.Name)+" already exists")
		}
		if nl.Name != "" {
			if _, dup := fileNames[nameKey]; !dup {
				fileNames[nameKey] = n
			}
		}
		for _, m := range rowErrs {
			code := ""
			if strings.HasPrefix(m, "duplicate location \"") || strings.HasPrefix(m, "a location named") {
				code = "duplicate_name"
			}
			fail(n, locationErrColumn(m), m, code)
		}
		if len(rowErrs) > 0 {
			continue
		}
		status := "added"
		if updating {
			nl.ID, nl.OrgID = cur.ID, cur.OrgID
			if nl.EntityID == "" {
				nl.EntityID = ent.ID
			}
			pr.OrgID, pr.LocationID = a.Org.ID, nl.ID
			status = "updated"
			if locationUnchanged(cur, profs[cur.ID], nl, pr) {
				status = "unchanged"
			}
		} else {
			nl.ID, nl.OrgID, nl.EntityID = newID("loc_"), a.Org.ID, ent.ID
			pr.OrgID, pr.LocationID, pr.Jurisdiction = a.Org.ID, nl.ID, Jurisdiction{Status: "unmapped"}
		}
		names[nl.EntityID+"\x00"+strings.ToLower(nl.Name)] = nl.ID
		counts[status]++
		if status != "unchanged" {
			pr.UpdatedAt = now
			plan.Locations, plan.Profiles = append(plan.Locations, nl), append(plan.Profiles, pr)
		}
		rowsOut = append(rowsOut, uploadRow{nl, pr, status})
	}
	// G-01: the Weekly offs sheet is checked before anything is saved; its
	// rows used to be accepted unread.
	sheetCodes := map[string]bool{}
	for code := range seen {
		sheetCodes[code] = true
	}
	for code, l := range byCode {
		if l.EntityID == "" || l.EntityID == ent.ID {
			sheetCodes[strings.ToUpper(code)] = true
		}
	}
	rerrs = append(rerrs, validateWeeklyOffSheet(book, sheetCodes)...)
	if len(rerrs) > 0 {
		// The count is the number of real row problems (it was off by one
		// over 200: the "and N more" line was counted as a problem).
		lines, rowsJSON := splitImportErrors(rerrs)
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid_upload", Msg: importErrorSummary(len(rerrs)),
			Extra: map[string]any{"errors": lines, "error_rows": rowsJSON, "error_count": len(rerrs), "errors_csv": string(onboardingErrorCSV(rerrs))}}
	}
	if len(rowsOut) == 0 {
		return validationErr([]string{"the sheet has no location rows"})
	}
	// One store write for the whole file (PG-21): the plan is applied with a
	// name and code index built once, not a scan of the store per row.
	if len(plan.Locations) > 0 {
		if err := s.repo.ApplyOnboardingPlan(plan); err != nil {
			if errors.Is(err, ErrConflict) || errors.Is(err, ErrDuplicateCode) {
				return errf(http.StatusConflict, "duplicate_location", "a location name or code in the file was taken meanwhile; nothing was saved")
			}
			return repoErr(err)
		}
		ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: ent.Version, Action: "locations_uploaded",
			Changes: []FieldChange{{Field: "locations", To: fmt.Sprintf("%d added, %d updated by bulk upload", counts["added"], counts["updated"])}},
			ActorID: a.User.ID, ActorName: a.User.Name, At: now}
		cur, _ := s.repo.Entity(a.Org.ID, ent.ID)
		_ = s.repo.PutEntity(cur, ch, cur.Version) // history only; the entity is unchanged
	}
	out := make([]locationProfileRow, 0, len(rowsOut))
	for _, x := range rowsOut {
		out = append(out, s.locRow(x.loc, x.prof))
	}
	status, msg := http.StatusCreated, "Locations uploaded. Confirm jurisdiction mapping next."
	if counts["added"] == 0 {
		status, msg = http.StatusOK, "No new locations."
		if counts["updated"] == 0 {
			msg = "No change: every location in the file is already up to date."
		}
	}
	s.saveWeeklyOffSheet(a.Org.ID, book)
	writeJSON(w, status, map[string]any{"items": out, "counts": counts, "message": msg})
	return nil
}

// locationSheetWeeklyOffMsg explains why a rich weekly-off pattern is refused
// in the Weekly Off column of the Locations sheet.
func locationSheetWeeklyOffMsg(v string) string {
	return "Weekly Off " + quote(v) + " is not accepted on the Locations sheet: use 5-day, 6-day or staggered here. Put patterns such as 2nd-4th-sat, two-saturdays, half-saturday or alternate on the Weekly offs sheet."
}

func locationSheetWeeklyOffUnknownMsg(v string) string {
	return "Weekly Off " + quote(v) + " is not a weekly-off pattern: leave it blank or use 5-day, 6-day or staggered on the Locations sheet."
}

// weeklyOffAppliesTo are the values of the Applies to column on the Weekly offs sheet.
var weeklyOffAppliesTo = []string{"company", "location", "department", "category"}

// validateWeeklyOffSheet checks every row of the Weekly offs sheet of a
// Locations upload (G-01). codes holds the upper-cased location codes the
// sheet may name: the codes in the same file and the client's existing ones.
// A missing sheet, or one with only a header, is fine. A blank row is skipped.
func validateWeeklyOffSheet(book *xlsxBook, codes map[string]bool) []onboardingRowError {
	var rows [][]xcell
	for _, n := range book.Order {
		if strings.EqualFold(strings.TrimSpace(n), "Weekly offs") {
			rows = book.Sheets[n]
		}
	}
	if len(rows) < 2 {
		return nil
	}
	const sheet = "Weekly offs"
	col := map[string]int{}
	for i, c := range rows[0] {
		col[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.V), "*"))] = i
	}
	var out []onboardingRowError
	for _, req := range []string{"weekly off"} {
		if _, ok := col[req]; !ok {
			return []onboardingRowError{{Sheet: sheet, Row: 1, Column: "Weekly Off", Code: "missing_column",
				Message: "the Weekly offs sheet needs a Weekly Off column"}}
		}
	}
	get := func(r []xcell, name string) string {
		i, ok := col[name]
		if !ok || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i].V)
	}
	bad := func(n int, column, msg, code string) {
		out = append(out, onboardingRowError{Sheet: sheet, Row: n, Column: column, Message: msg, Code: code})
	}
	for i, rw := range rows[1:] {
		n := i + 2
		blank := true
		for _, c := range rw {
			if strings.TrimSpace(c.V) != "" {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		applies := strings.ToLower(get(rw, "applies to"))
		if applies == "" {
			applies = "location" // the importer's long-standing default
		}
		if !contains(weeklyOffAppliesTo, applies) {
			bad(n, "Applies to", "Applies to "+quote(get(rw, "applies to"))+" is not recognised: use company, location, department or category.", "invalid_applies_to")
			continue
		}
		raw := get(rw, "weekly off")
		pat := normaliseWeeklyOffPattern(raw)
		switch {
		case raw == "":
			bad(n, "Weekly Off", "Weekly Off is required on every row of the Weekly offs sheet: use one of "+strings.Join(weeklyOffPatterns, ", ")+".", "weekly_off_required")
		case pat == "":
			bad(n, "Weekly Off", "Weekly Off "+quote(raw)+" is not a weekly-off pattern: use one of "+strings.Join(weeklyOffPatterns, ", ")+".", "weekly_off_invalid")
		}
		day := get(rw, "weekly off day")
		if day != "" && workforce.CanonicalWeekday(day) == "" {
			bad(n, "Weekly Off Day", "Weekly Off Day "+quote(day)+" is not a weekday.", "invalid_weekday")
		} else if pat == "staggered" && day == "" {
			bad(n, "Weekly Off Day", "Weekly Off Day is needed when Weekly Off is staggered (for example Wednesday).", "weekly_off_day_required")
		}
		code := strings.ToUpper(get(rw, "location code"))
		switch applies {
		case "location":
			if code == "" {
				bad(n, "Location Code", "Location Code is required when Applies to is location.", "location_code_required")
			}
		case "department":
			if get(rw, "department") == "" {
				bad(n, "Department", "Department is required when Applies to is department.", "department_required")
			}
		case "category":
			if get(rw, "employee category") == "" {
				bad(n, "Employee Category", "Employee Category is required when Applies to is category.", "employee_category_required")
			}
		}
		if code != "" && !codes[code] {
			bad(n, "Location Code", "Location Code "+quote(get(rw, "location code"))+" is not a location of this company: it is neither on the Locations sheet of this file nor already uploaded.", "unknown_location_code")
		}
	}
	return out
}

// locationSheetOnlyWeeklyOffsMsg: Department and Employee Category are read
// only from the Weekly offs sheet; a value on the Locations sheet would be
// silently ignored, so it is refused instead.
func locationSheetOnlyWeeklyOffsMsg(col, v string) string {
	return col + " " + quote(v) + " on the Locations sheet would be ignored: " + col + " is read only from the Weekly offs sheet. Clear it here and add a row on the Weekly offs sheet."
}

// saveWeeklyOffSheet keeps department and category rules from the Weekly offs sheet.
func (s *Server) saveWeeklyOffSheet(orgID string, book *xlsxBook) {
	var rows [][]xcell
	for _, n := range book.Order {
		if strings.EqualFold(n, "Weekly offs") || strings.EqualFold(n, "Weekly Offs") {
			rows = book.Sheets[n]
		}
	}
	if len(rows) < 2 {
		return
	}
	col := map[string]int{}
	for i, c := range rows[0] {
		col[strings.ToLower(strings.TrimSpace(c.V))] = i
	}
	get := func(r []xcell, name string) string {
		i, ok := col[name]
		if !ok || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i].V)
	}
	pol := s.readWeeklyOff(orgID)
	var rules []weeklyOffRule
	for _, rw := range rows[1:] {
		pat := normaliseWeeklyOffPattern(get(rw, "weekly off"))
		if pat == "" {
			continue
		}
		applies := strings.ToLower(get(rw, "applies to"))
		if applies == "company" {
			pol.Grain, pol.Pattern = "company", pat
			continue
		}
		if applies == "" {
			applies = "location"
		}
		rules = append(rules, weeklyOffRule{Applies: applies, LocationCode: get(rw, "location code"),
			Department: get(rw, "department"), Category: get(rw, "employee category"), Pattern: pat, Day: get(rw, "weekly off day")})
	}
	if len(rules) > 0 {
		pol.Rules = rules
		if pol.Grain == "" {
			pol.Grain = "department"
		}
	}
	_ = s.writeWeeklyOff(orgID, pol)
}

// ---------- location resolver (CL-LOC-05) ----------

type locationAliasSuggestion struct {
	LocationID string `json:"location_id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	Score      int    `json:"score"`
	Why        string `json:"why"`
}

func locationSuggest(raw string, locs []workforce.Location, profs map[string]LocationProfile) []locationAliasSuggestion {
	n := locationNormCode(raw)
	var out []locationAliasSuggestion
	for _, l := range locs {
		code := profs[l.ID].Code
		nc, nn := locationNormCode(code), locationNormCode(l.Name)
		sc, why := 0, ""
		switch {
		case n == "":
		case nc != "" && n == nc:
			sc, why = 95, "matches the location code"
		case n == nn:
			sc, why = 90, "matches the location name"
		case nc != "" && (strings.Contains(n, nc) || strings.Contains(nc, n)):
			sc, why = 70, "contains the location code"
		case strings.Contains(nn, n) || strings.Contains(n, nn):
			sc, why = 60, "part of the location name"
		case locationNormCode(l.City) != "" && strings.Contains(n, locationNormCode(l.City)):
			sc, why = 40, "mentions the city "+l.City
		}
		if sc > 0 {
			out = append(out, locationAliasSuggestion{LocationID: l.ID, Name: l.Name, Code: code, Score: sc, Why: why})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > 3 {
		out = out[:3]
	}
	if out == nil {
		out = []locationAliasSuggestion{}
	}
	return out
}

func (s *Server) handleResolver(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	all, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var locs []workforce.Location
	for _, l := range all {
		if a.inScope(l.ID) {
			locs = append(locs, l)
		}
	}
	profs, _ := s.repo.LocationProfiles(a.Org.ID)
	aliases, err := s.repo.ListAliases(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	mapped := map[string]bool{}
	for _, x := range aliases {
		mapped[x.Norm] = true
	}
	for _, l := range locs {
		mapped[locationNormCode(l.Name)] = true
		if c := profs[l.ID].Code; c != "" {
			mapped[locationNormCode(c)] = true
		}
	}
	un, err := s.repo.ListUnresolved(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	type pending struct {
		UnresolvedCode
		Suggestions []locationAliasSuggestion `json:"suggestions"`
	}
	open := []pending{}
	for _, u := range un {
		if !mapped[u.Norm] {
			open = append(open, pending{UnresolvedCode: u, Suggestions: locationSuggest(u.RawCode, locs, profs)})
		}
	}
	// ?test=a,b,c checks raw values without an upload
	tested := []map[string]any{}
	if t := r.URL.Query().Get("test"); t != "" {
		for i, raw := range strings.Split(t, ",") {
			if i >= 50 {
				break
			}
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			tested = append(tested, map[string]any{"raw_code": raw, "resolved": mapped[locationNormCode(raw)], "suggestions": locationSuggest(raw, locs, profs)})
		}
	}
	vis := []LocationAlias{}
	for _, x := range aliases {
		if a.inScope(x.LocationID) {
			vis = append(vis, x)
		}
	}
	type locRef struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Code string `json:"code"`
	}
	lr := []locRef{}
	for _, l := range locs {
		lr = append(lr, locRef{ID: l.ID, Name: l.Name, Code: profs[l.ID].Code})
	}
	open, _ = entityPage(open, r, func(x pending) string { return x.Norm }, 200, 1000)
	writeJSON(w, http.StatusOK, map[string]any{"unresolved": open, "aliases": vis, "locations": lr, "tested": tested,
		"note": "Uploads resolve a location by its name, its code or a saved alias. Values an upload could not match are listed here."})
	return nil
}

func (s *Server) handleAddAlias(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		RawCode    string `json:"raw_code"`
		LocationID string `json:"location_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	raw, ok := cleanText(in.RawCode, 120)
	if !ok || locationNormCode(raw) == "" {
		return validationErr([]string{"raw_code is required (plain text, max 120 characters)"})
	}
	if l, err := s.repo.Location(a.Org.ID, in.LocationID); err != nil || !a.inScope(l.ID) {
		return validationErr([]string{"location_id must be one of your locations"})
	}
	al := LocationAlias{ID: newID("lal_"), OrgID: a.Org.ID, RawCode: raw, Norm: locationNormCode(raw), LocationID: in.LocationID, CreatedBy: a.User.Name, CreatedAt: s.now()}
	if err := s.repo.PutAlias(al); err != nil {
		if errors.Is(err, ErrConflict) {
			return errf(http.StatusConflict, "alias_exists", "%q is already mapped; remove that mapping first", raw)
		}
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, al)
	return nil
}

func (s *Server) handleDeleteAlias(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if err := s.repo.DeleteAlias(a.Org.ID, p["id"]); err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// withLocationAliases adds location codes and saved aliases as extra names
// for upload matching (called before parseUpload). Each extra entry carries
// the real location id, so rows resolve to the known location.
func (s *Server) withLocationAliases(orgID string, existing []workforce.Location) []workforce.Location {
	profs, _ := s.repo.LocationProfiles(orgID)
	aliases, _ := s.repo.ListAliases(orgID)
	byID := map[string]workforce.Location{}
	names := map[string]bool{}
	for _, l := range existing {
		byID[l.ID] = l
		names[strings.ToLower(l.Name)] = true
	}
	out := append([]workforce.Location{}, existing...)
	add := func(id, name string) {
		if l, ok := byID[id]; ok && name != "" && !names[strings.ToLower(name)] {
			l.Name = name
			out = append(out, l)
			names[strings.ToLower(name)] = true
		}
	}
	for id, p := range profs {
		add(id, p.Code)
	}
	for _, al := range aliases {
		add(al.LocationID, al.RawCode)
	}
	return out
}

var onboardingUnknownLocRe = regexp.MustCompile(`unknown location "([^"]{1,120})"`)

// noteUnresolvedLocations records location values an upload could not match
// (from its errors) for the resolver.
func (s *Server) noteUnresolvedLocations(orgID string, errs []uploadError) {
	seen := map[string]bool{}
	var raw []string
	for _, e := range errs {
		if m := onboardingUnknownLocRe.FindStringSubmatch(e.Message); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			raw = append(raw, m[1])
		}
	}
	_ = s.repo.NoteUnresolved(orgID, raw, "upload", s.now())
}

// ---------- tenants (CL-TEN-01/02) ----------

// asTenantMember resolves a user acting in another tenant through a
// membership (called by authenticate when the session's org is not the
// user's home org).
func (s *Server) asTenantMember(u User, orgID string) (User, error) {
	if u.OrgID == orgID {
		return u, nil
	}
	m, err := s.repo.Membership(u.ID, orgID)
	if err != nil {
		return u, err
	}
	u.OrgID, u.Role, u.LocationIDs = orgID, m.Role, m.LocationIDs
	return u, nil
}

type onboardingTenantView struct {
	OrgID       string     `json:"org_id"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	Role        string     `json:"role"`
	RoleLabel   string     `json:"role_label"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	Current     bool       `json:"current"`
	Home        bool       `json:"home"`
	BillingMode string     `json:"billing_mode"`
	Companies   int        `json:"companies"`
}

func (s *Server) handleListTenants(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	home, err := s.repo.UserByID(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	ms, err := s.repo.ListMemberships(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	view := func(orgID, role string, last *time.Time, isHome bool) (onboardingTenantView, bool) {
		o, err := s.repo.Org(orgID)
		if err != nil {
			return onboardingTenantView{}, false
		}
		d, _ := effectiveRole(User{Role: role}, o.Kind)
		ts, _ := s.repo.TenantSettings(orgID)
		if ts.BillingMode == "" {
			ts.BillingMode = "tenant"
		}
		ents, _ := s.repo.ListEntities(orgID)
		return onboardingTenantView{OrgID: o.ID, Name: o.Name, Kind: orgKindOr(o.Kind), Role: d.ID, RoleLabel: d.Label, LastUsedAt: last,
			Current: o.ID == a.Org.ID, Home: isHome, BillingMode: ts.BillingMode, Companies: len(ents)}, true
	}
	out := []onboardingTenantView{}
	if v, ok := view(home.OrgID, home.Role, home.LastLoginAt, true); ok {
		out = append(out, v)
	}
	for _, m := range ms {
		if v, ok := view(m.OrgID, m.Role, m.LastUsedAt, false); ok {
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "can_create": a.can("tenant.create"),
		"note": "A group (tenant) holds one or more companies. People added under People and access belong to one group; the group's creator joins it as group administrator."})
	return nil
}

func (s *Server) handleCreateTenant(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Name        string `json:"name"`
		BillingMode string `json:"billing_mode"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	name, ok := cleanText(in.Name, 160)
	var errs []string
	if !ok || name == "" {
		errs = append(errs, "Group name is required.")
	}
	if in.BillingMode != "tenant" && in.BillingMode != "company" {
		errs = append(errs, "billing mode must be tenant or company")
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	if e := s.refuseDuplicateGroup(a.User.ID, name); e != nil {
		return e
	}
	now := s.now()
	org := workforce.Org{ID: newID("org_"), Name: name, Kind: "company", CreatedAt: now}
	sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: trialBundleCap, CreatedAt: now}
	ts := TenantSettings{OrgID: org.ID, BillingMode: in.BillingMode, Timezone: "Asia/Kolkata", Currency: "INR", CreatedBy: a.User.ID, CreatedAt: now}
	def := Entity{ID: newID("ent_"), OrgID: org.ID, Kind: "company", Name: name, Registrations: map[string]string{}, Status: "active", IsDefault: true,
		Version: 1, CreatedAt: now, UpdatedAt: now}
	m := Membership{ID: newID("mem_"), UserID: a.User.ID, OrgID: org.ID, Role: "group_admin", CreatedAt: now}
	if err := s.repo.CreateTenant(org, sub, ts, def, m); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"org": org, "settings": ts, "message": "Group created. Add your first company."})
	return nil
}

func (s *Server) handleSwitchTenant(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		OrgID string `json:"org_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	home, err := s.repo.UserByID(a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	if in.OrgID != home.OrgID {
		if _, err := s.repo.Membership(a.User.ID, in.OrgID); err != nil {
			return errNotFoundAPI
		}
		_ = s.repo.TouchMembership(a.User.ID, in.OrgID, s.now())
	}
	if err := s.repo.SetSessionOrg(a.Session.Hash, in.OrgID); err != nil {
		return repoErr(err)
	}
	o, _ := s.repo.Org(in.OrgID)
	writeJSON(w, http.StatusOK, map[string]any{"org": o})
	return nil
}
