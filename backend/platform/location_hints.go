package platform

import (
	"regexp"
	"strings"
)

// One source for the hints the single-location form, the bulk template's
// README and the row errors show, so they never disagree. S&E is
// explained by establishmentHint and recognised by seAliases/aliasKey
// (establishment_alias.go); this file adds the location code format and
// the industry and scenario tag lists, and words the row errors from both.
const (
	// locationCodeHint is entityCodeRe in words.
	locationCodeHint = "2 to 20 characters: letters, digits, - and _, no spaces (e.g. PNQ01). Stored in capitals"

	// seCategoryNote is decision D3 (9 Dec 2026): in the single-category
	// Establishment Type column, shop, commercial and S&E all mean se.
	seCategoryNote = "In this column, shop, commercial and S&E all mean se (shop and commercial)."

	// dateFormatHint is the date help on inputs and the template README
	// (team gaps item 7, D4: an ambiguous day/month is still refused).
	dateFormatHint = "Dates: DD-MM-YYYY or YYYY-MM-DD. Write month names in full (10 Oct 2024) if the day could be mistaken for the month."

	// mwZoneReadme tells the two zone columns apart (team gaps item 10).
	mwZoneReadme = "mw_zone: the state's minimum-wage zone for this place. zone: your own grouping and is not used for wages."
)

var nonAlnumRun = regexp.MustCompile(`[^a-z0-9]+`)

// isSEAlias reports whether a typed type or tag means "S&E".
func isSEAlias(t string) bool { return seAliases[aliasKey(t)] }

// unknownEstablishmentTypeMsg is the error for a type that is neither an
// internal type nor an alias (establishmentTypeAlias).
func unknownEstablishmentTypeMsg(t string) string {
	return "unknown establishment type " + quote(t) + "; allowed: " + strings.Join(establishmentTypes, ", ") + ". " + establishmentHint
}

func unknownIndustryTagMsg(t string) string {
	return "unknown industry tag " + quote(t) + "; allowed: " + strings.Join(onboardingIndustryTags, ", ")
}

func unknownScenarioTagMsg(t string) string {
	m := "unknown scenario tag " + quote(t) + "; allowed: " + strings.Join(onboardingLocScenarioTags, ", ")
	if isSEAlias(t) {
		m += ". S&E goes under Establishment Types, not scenario tags: " + establishmentHint
	}
	return m
}

func locationCodeMsg(c string) string {
	if c == "" {
		return "location code is required (" + locationCodeHint + ")"
	}
	return "location code " + quote(c) + " is not valid: " + locationCodeHint
}

// industryTagKey turns "IT/ITES" or "Financial services" into the stored
// key (it_ites, financial_services).
func industryTagKey(t string) string {
	return strings.Trim(nonAlnumRun.ReplaceAllString(strings.ToLower(strings.TrimSpace(t)), "_"), "_")
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := in[:0:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// rowErrorsOnce drops repeats and, when a typed establishment type was
// rejected, the follow-on "at least one type is required" lines that the
// profile and the location checks would both add for the same cell.
func rowErrorsOnce(errs []string) []string {
	errs = dedupeStrings(errs)
	typed := false
	for _, m := range errs {
		if strings.HasPrefix(m, "establishment type ") || strings.HasPrefix(m, "unknown establishment type ") {
			typed = true
		}
	}
	if !typed {
		return errs
	}
	out := errs[:0:0]
	for _, m := range errs {
		if strings.HasPrefix(m, "at least one establishment type is required") || strings.HasPrefix(m, "establishment_types requires at least one") {
			continue
		}
		out = append(out, m)
	}
	return out
}
