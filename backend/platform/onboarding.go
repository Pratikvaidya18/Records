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
	"regexp"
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
