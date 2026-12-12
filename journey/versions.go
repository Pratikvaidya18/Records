package journey

import "fmt"

// A form version is either the statutory form, dated, or a client's own
// layout based on one statutory version. A client version never replaces
// the statutory form for anyone else, and it is not used outside its dates.
type FormVersion struct {
	ID, FormatID, Kind, Org, From, To, BasedOn string
}

func regimeOf(period string) string {
	switch {
	case period < "2025-11":
		return "pre_code"
	case period == "2025-11":
		return "transition"
	default:
		return "labour_code"
	}
}

func periodCovered(o Obligation, rows []Row) bool {
	for _, r := range rows {
		if r.Period != o.Period {
			continue
		}
		if r.Place != "" && o.ID != "" && !hasPrefix(o.ID, r.Place+"/") {
			continue
		}
		return true
	}
	return false
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

func applicableAcross(in Run) (keep []Obligation, skip []Item) {
	choice := in.FormatChoice
	if choice == "" {
		choice = "applicable"
	}
	for _, p := range in.Places {
		for _, period := range in.Periods {
			for _, form := range formsFor(p) {
				ok, reason := formApplies(choice, form.regime, regimeOf(period), p.State, period, in.Notified)
				ver, note := pickVersion(in.Versions, form.id, period, in.Org)
				o := Obligation{
					ID: p.Name + "/" + form.id, Kind: "register", Act: form.act, Title: form.title + " — " + p.Name,
					State: p.State, Needs: form.needs, Period: period, Regime: form.regime, Version: ver, Note: joinNote(reason, note),
				}
				if !ok {
					skip = append(skip, Item{Obligation: o, Why: reason})
					continue
				}
				keep = append(keep, o)
			}
		}
	}
	return keep, skip
}

type formSpec struct {
	id, act, title, regime string
	needs                  []string
}

func formsFor(p Place) []formSpec {
	wage := []string{"name", "period", "basic"}
	switch p.Kind {
	case "factory":
		return []formSpec{
			{"wages-pre", "factories", "Register of wages (older form)", "pre_code", wage},
			{"wages-lc", "code_wages", "Register of wages (Labour Codes)", "labour_code", wage},
		}
	case "shop":
		return []formSpec{
			{"muster-pre", "se", "Muster roll cum wage register (older form)", "pre_code", append(wage, "days")},
			{"muster-lc", "code_wages", "Muster roll cum wage register (Labour Codes)", "labour_code", append(wage, "days")},
		}
	case "contractor":
		return []formSpec{
			{"wages-pre", "clra", "Register of wages (older form)", "pre_code", wage},
			{"wages-lc", "code_wages", "Register of wages (Labour Codes)", "labour_code", wage},
		}
	case "bocw":
		return []formSpec{
			{"workers-pre", "bocw", "Register of workers (older form)", "pre_code", []string{"name", "period"}},
			{"workers-lc", "osh", "Register of workers (Labour Codes)", "labour_code", []string{"name", "period"}},
		}
	default:
		return []formSpec{{"unknown", "unknown", "Establishment type not recognised", "pre_code", []string{"kind"}}}
	}
}

func formApplies(choice, formRegime, periodRegime, state, period string, notified map[string]string) (bool, string) {
	inForce := notified != nil && notified[state] != "" && period >= notified[state]
	switch choice {
	case "pre_code":
		if formRegime != "pre_code" {
			return false, "not selected: this run asked for the older forms"
		}
		if periodRegime == "labour_code" {
			return true, "Older format. This wage period is under the Labour Codes. This is not the current prescribed form."
		}
		return true, "Older format, in force for this wage period."
	case "labour_code":
		if formRegime != "labour_code" {
			return false, "not selected: this run asked for the Labour Codes pack"
		}
		if periodRegime == "pre_code" {
			return false, "Labour Codes formats are not in force for a wage period ending on or before 20-11-2025."
		}
		if periodRegime == "labour_code" && !inForce {
			return false, "Final Labour Code rules are not notified for " + state + "."
		}
		return true, "Labour Codes format."
	default:
		switch periodRegime {
		case "pre_code":
			if formRegime == "labour_code" {
				return false, "Labour Codes formats are not in force for a wage period ending on or before 20-11-2025."
			}
			return true, "Old law: wage period ends on or before 20-11-2025."
		case "transition":
			if formRegime == "labour_code" {
				return true, "Transition month (contains 21-11-2025): old-law and Labour Code formats both offered."
			}
			return true, "Transition month (contains 21-11-2025): old-law and Labour Code formats both offered."
		default:
			if formRegime == "labour_code" {
				if !inForce {
					return false, "Final Labour Code rules are not notified for " + state + ". The older state form remains."
				}
				return true, "Labour Codes format. The state has notified final rules."
			}
			if inForce {
				return false, "Superseded: the Labour Code format applies for this period."
			}
			return true, "Older state form remains: final Labour Code rules are not notified for " + state + "."
		}
	}
}

func pickVersion(versions []FormVersion, formatID, period, org string) (string, string) {
	statutory := defaultStatutory(formatID)
	var chosen FormVersion
	found := false
	for _, v := range versions {
		if v.Kind != "statutory" || v.FormatID != formatID || !covers(v, period) {
			continue
		}
		if !found || v.From > chosen.From {
			chosen, found = v, true
		}
	}
	if !found {
		chosen = statutory
	}
	var custom FormVersion
	customFound := false
	for _, v := range versions {
		if v.Kind != "custom" || v.Org != org || v.Org == "" || v.BasedOn != chosen.ID || !covers(v, period) {
			continue
		}
		if !customFound || v.From > custom.From {
			custom, customFound = v, true
		}
	}
	if customFound {
		return custom.ID, "Client version of " + chosen.ID + ". The statutory form is unchanged."
	}
	for _, v := range versions {
		if v.Kind == "custom" && v.Org == org && v.Org != "" && v.FormatID == formatID && !covers(v, period) {
			return chosen.ID, "Your version does not cover " + period + ". The statutory form " + chosen.ID + " is used."
		}
	}
	return chosen.ID, "Statutory form " + chosen.ID + "."
}

func defaultStatutory(formatID string) FormVersion {
	if len(formatID) > 3 && formatID[len(formatID)-3:] == "-lc" {
		return FormVersion{ID: "statutory-" + formatID, FormatID: formatID, Kind: "statutory", From: "2025-11"}
	}
	return FormVersion{ID: "statutory-" + formatID, FormatID: formatID, Kind: "statutory", From: "2017-04"}
}

func covers(v FormVersion, period string) bool {
	if v.From != "" && period < v.From {
		return false
	}
	if v.To != "" && period > v.To {
		return false
	}
	return true
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " " + b
}

func Months(from, to string) []string {
	var out []string
	for y := 2000; y <= 2100; y++ {
		for m := 1; m <= 12; m++ {
			p := fmt.Sprintf("%04d-%02d", y, m)
			if p < from || p > to {
				continue
			}
			out = append(out, p)
		}
	}
	return out
}
