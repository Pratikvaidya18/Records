package compliance

import "interim-registers/workforce"

// CheckInfo describes one check for the catalogue (README, /plans tiers).
type CheckInfo struct {
	Code   string               `json:"code"`
	Tier   string               `json:"tier"`
	Title  string               `json:"title"`
	Inputs string               `json:"inputs"`
	Remedy string               `json:"remedy"`
	Rule   workforce.Provenance `json:"rule"`
}

func eng(src, note string) workforce.Provenance {
	return workforce.Provenance{Source: src, Status: "engineering_default", Note: note}
}

func sec(src, note string) workforce.Provenance {
	return workforce.Provenance{Source: src, Status: "corroborated_secondary", Note: note}
}

const (
	srcPoW   = "Payment of Wages Act 1936 s.5/s.7 and register rules; Code on Wages 2019 ss.17–18 (from 2025-11-21)"
	srcData  = "Records data-integrity rule (arithmetic and identity consistency of the supplied register data)"
	srcEPF   = "EPF & MP Act 1952 s.6 / EPF Scheme 1952 paras 26, 29; Code on Social Security 2020 s.16 (from 2025-11-21); ceiling S.O. 5109(E) 17 Sep 2026"
	srcESI   = "ESI Act 1948 s.2(9), s.39–40; ESI (Central) Rules r.50–51; Code on Social Security 2020 Ch. IV (from 2025-11-21)"
	srcCoW2y = "Code on Wages 2019 s.2(y) first proviso (50% rule); Code on Social Security 2020 s.2(88)"
)

// Catalogue lists every check code (derived from rules/catalogue.v1.json at
// init, see rules_catalogue.go): the legacy code where a rule has one, else
// the rule id.
var Catalogue []CheckInfo

var catalogueByCode = map[string]CheckInfo{}

// ChecksForTier lists the check codes of one tier (for /plans).
func ChecksForTier(tier string) []string {
	var out []string
	for _, c := range Catalogue {
		if c.Tier == tier {
			out = append(out, c.Code)
		}
	}
	return out
}
