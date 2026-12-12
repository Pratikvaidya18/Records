// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "strings"

// Establishment type aliases.
//
// "S&E" (Shops and Establishments Act) is not an internal type. Internally a
// location has establishment types from establishmentTypes (locations.go):
// shop, commercial, factory, contractor_site, bocw_site, ismw, plantation,
// mine, motor_transport, beedi_cigar, other; and bulk location upload takes
// one category from onboardingEstCategories: se (= shop + commercial),
// factory, construction (= bocw_site), other. Teams write S&E, "Shops &
// Establishments", BOCW, Contractor and so on; these map onto the internal
// values here, case and punctuation ignored.

// aliasKey lowercases and drops everything but letters and digits:
// "S & E" → "se", "Shops & Establishments" → "shopsestablishments".
func aliasKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var seAliases = map[string]bool{"se": true, "sande": true, "shopsestablishments": true, "shopsandestablishments": true,
	"shopestablishment": true, "shopandestablishment": true, "shopsandestablishment": true, "shopsestablishment": true,
	"shopcommercial": true, "shopandcommercial": true, "shopscommercial": true, "shopsandcommercial": true, "seact": true}

// establishmentTypeAlias maps one value written for a location's
// establishment types onto internal types (nil when unknown).
func establishmentTypeAlias(v string) []string {
	k := aliasKey(v)
	if seAliases[k] {
		return []string{"shop", "commercial"}
	}
	switch k {
	case "shop", "shops":
		return []string{"shop"}
	case "commercial", "commercialestablishment", "office":
		return []string{"commercial"}
	case "factory", "factories":
		return []string{"factory"}
	case "contractor", "contractorsite", "clra", "contract":
		return []string{"contractor_site"}
	case "bocw", "bocwsite", "construction", "constructionsite", "building":
		return []string{"bocw_site"}
	}
	for _, t := range establishmentTypes {
		if aliasKey(t) == k {
			return []string{t}
		}
	}
	return nil
}

// establishmentCategoryAlias maps the single "Establishment Type" of bulk
// location upload onto onboardingEstCategories ("" when unknown).
func establishmentCategoryAlias(v string) string {
	k := aliasKey(v)
	switch {
	case seAliases[k], k == "shop", k == "shops", k == "commercial":
		return "se"
	case k == "factory" || k == "factories":
		return "factory"
	case k == "construction" || k == "bocw" || k == "bocwsite" || k == "buildingandotherconstruction":
		return "construction"
	case k == "other" || k == "others":
		return "other"
	}
	return ""
}

// establishmentHint is the one-line explanation shown wherever a type is
// chosen or typed.
const establishmentHint = "S&E (Shops and Establishments) is not a separate type: use shop and/or commercial (bulk upload: se). S&E, Shops & Establishments, Shop and Commercial are all accepted and mean the same."
