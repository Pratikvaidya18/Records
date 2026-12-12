// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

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
