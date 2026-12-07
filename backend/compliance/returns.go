package compliance

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"

	"interim-registers/workforce"
)

// Statutory remittance and return due dates. Only rules with a recorded
// source are computed; every other state/obligation pair is listed as
// unsupported with the reason, never guessed. Sources were found via web
// search on 18 Oct 2026 (secondary sources; official texts not fetched).

type dueRule struct {
	key, obligation, authority, act string
	states                          map[string]bool // nil = every state (central schemes)
	// instances returns the cycle periods (YYYY-MM, the last wage month of the
	// cycle) in [from, to] and each one's due date.
	due  func(period string) (string, bool)
	prov workforce.Provenance
}

func nextMonthDay(period string, day int) (string, bool) {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return "", false
	}
	return t.AddDate(0, 1, day-1).Format("2006-01-02"), true
}

func endOfNextMonth(period string) (string, bool) {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return "", false
	}
	return t.AddDate(0, 2, -1).Format("2006-01-02"), true
}

// codeFrom is the first wage month the labour codes apply to.
const codeFrom = "2025-11"

var dueRules = []dueRule{
	{key: "pf_ecr", obligation: "EPF contribution and ECR (monthly)", authority: "EPFO", act: "pf",
		due:  func(p string) (string, bool) { return nextMonthDay(p, 15) },
		prov: workforce.Provenance{Source: "EPF Scheme 1952 para 38(1): within 15 days of the close of the month; EPFO circular (2016) removing the 5-day grace period — https://www.taxheal.com/?p=5142 ; https://www.kanakkupillai.com/learn/file-ecr-in-epfo-online/", Status: "corroborated_secondary", Note: "Applies where the establishment is covered by the EPF Act / Code on Social Security; coverage is not inferred here."}},
	{key: "esi", obligation: "ESI contribution (monthly)", authority: "ESIC", act: "esi",
		due:  func(p string) (string, bool) { return nextMonthDay(p, 15) },
		prov: workforce.Provenance{Source: "ESI (General) Regulations 1950 reg. 31: by the 15th of the following month — https://tallysolutions.com/business-guides/esi-return-filing-due-date-process-online-submission-guide/", Status: "corroborated_secondary", Note: "Applies where the establishment is ESI-covered; holiday extension not modelled."}},
	{key: "pt_karnataka", obligation: "Professional tax (monthly)", authority: "Karnataka Commercial Taxes Department", act: "pt",
		states: map[string]bool{"Karnataka": true},
		due:    func(p string) (string, bool) { return nextMonthDay(p, 20) },
		prov:   workforce.Provenance{Source: "Karnataka PT: by the 20th of the following month — https://tallysolutions.com/business-guides/professional-tax-return-due-date-business-compliance-guide/ ; https://zdblogs.zohocorp.com/payroll/academy/in/taxes-and-compliance/professional-tax-rules.html", Status: "corroborated_secondary", Note: "One source gives the last day of the month instead (outlier)."}},
	{key: "pt_maharashtra", obligation: "Professional tax (monthly)", authority: "Maharashtra GST Department (PT)", act: "pt",
		states: map[string]bool{"Maharashtra": true},
		due: func(p string) (string, bool) {
			if p >= "2026-02" {
				return nextMonthDay(p, 15)
			}
			return endOfNextMonth(p)
		},
		prov: workforce.Provenance{Source: "Maharashtra PT: 15th of the following month from March 2026 (previously end of the following month) — https://tallysolutions.com/business-guides/professional-tax-return-due-date-business-compliance-guide/", Status: "corroborated_secondary", Note: "The pre-March-2026 end-of-month rule rests on a single source; annual PTEC (30 June) not listed."}},
	{key: "lwf_maharashtra", obligation: "Labour welfare fund (half-yearly: June, December)", authority: "Maharashtra Labour Welfare Board", act: "lwf",
		states: map[string]bool{"Maharashtra": true},
		due: func(p string) (string, bool) {
			if p[5:] != "06" && p[5:] != "12" {
				return "", false
			}
			return nextMonthDay(p, 15)
		},
		prov: workforce.Provenance{Source: "Maharashtra LWF: deduct in June and December, pay by 15 July and 15 January — https://factohr.com/labour-welfare-fund/maharashtra/ ; https://www.myndsolution.com/complete-guide-to-labour-welfare-fund-return-filing-state-wise-due-dates-and-technology-driven-procedures/", Status: "corroborated_secondary", Note: "The Board has extended deadlines in past cycles; check for a current extension. Applies to establishments with five or more employees."}},
	{key: "lwf_karnataka", obligation: "Labour welfare fund (annual, calendar year)", authority: "Karnataka Labour Welfare Board", act: "lwf",
		states: map[string]bool{"Karnataka": true},
		due: func(p string) (string, bool) {
			if p[5:] != "12" {
				return "", false
			}
			return nextMonthDay(p, 15)
		},
		prov: workforce.Provenance{Source: "Karnataka LWF: annual for the calendar year, due 15 January (docs/research/parameters.json lwf.karnataka)", Status: "corroborated_secondary"}},
	{key: "code_form_xvii", obligation: "Annual return to the Inspector-cum-Facilitator (Form XVII)", authority: "Inspector-cum-Facilitator", act: "code_oshwc",
		due: func(p string) (string, bool) {
			if p < codeFrom || len(p) < 7 || p[5:] != "12" {
				return "", false
			}
			t, err := time.Parse("2006-01", p)
			if err != nil {
				return "", false
			}
			return t.AddDate(1, 2, -1).Format("2006-01-02"), true // 28 Feb, or 29 in a leap year
		},
		prov: workforce.Provenance{Source: "OSH (Central) Rules: Form XVII to reach on or before the last day of February. Confirm the state has notified the rule.", Status: "corroborated_secondary", Note: "Applies to periods from 21 November 2025. Confirm the state rule."}},
	{key: "clra_xxv", obligation: "Half-yearly return by contractor (Form XXIV)", authority: "Licensing officer", act: "clra",
		due: func(p string) (string, bool) {
			// Central Rules r.82(1): within 30 days of the close of the half-year
			// (the key is kept as clra_xxv so existing calendar ids stay stable).
			if len(p) < 7 || (p[5:] != "06" && p[5:] != "12") {
				return "", false
			}
			if cycleStart(p, 6) >= "2025-11-21" {
				return "", false
			}
			return nextMonthDay(p, 30)
		},
		prov: workforce.Provenance{Source: "CLRA Central Rules 1971 r.82(1): half-yearly return in Form XXIV to reach the Licensing Officer not later than 30 days from the close of the half-year — https://www.labour.gov.in/static/uploads/2025/06/8753816f61f0c4e552591579c2b5daa2.pdf (researched row C-CLRA-XXIV).", Status: "official_verified", Note: "Old-law return for the Central sphere; State rules may prescribe other forms or dates. Use Form XVII for periods from 21 November 2025."}},
	{key: "clra_principal", obligation: "Annual return by principal employer (Form XXV)", authority: "Registering officer", act: "clra",
		due: func(p string) (string, bool) {
			if len(p) < 7 || p[5:] != "12" {
				return "", false
			}
			if cycleStart(p, 12) >= "2025-11-21" {
				return "", false
			}
			tm, err := time.Parse("2006-01", p)
			if err != nil {
				return "", false
			}
			return tm.AddDate(1, 0, 0).Format("2006") + "-02-15", true
		},
		prov: workforce.Provenance{Source: "CLRA Central Rules 1971 r.82(2): annual return in Form XXV to reach the Registering Officer not later than 15 February following the year — https://www.labour.gov.in/static/uploads/2025/06/8753816f61f0c4e552591579c2b5daa2.pdf (researched row C-CLRA-XXV).", Status: "official_verified", Note: "Old-law return for the Central sphere; State rules may prescribe other forms or dates. Use Form XVII for periods from 21 November 2025."}},
	{key: "factory_annual", obligation: "Annual return under the Factories Act", authority: "Chief Inspector of Factories", act: "factories",
		due: func(p string) (string, bool) {
			if p >= codeFrom || len(p) < 7 || p[5:] != "12" {
				return "", false
			}
			tm, err := time.Parse("2006-01", p)
			if err != nil {
				return "", false
			}
			return tm.AddDate(1, 1, -1).Format("2006-01-02"), true
		},
		prov: workforce.Provenance{Source: "Factories Act annual return, commonly 31 January for the preceding calendar year. Confirm the state rule. Subsumed by the OSH Code from 21 November 2025.", Status: "corroborated_secondary", Note: "Old-law return. Use Form XVII for periods from 21 November 2025."}},
	{key: "se_annual", obligation: "Annual return under the Shops and Establishments Act", authority: "State labour department", act: "se",
		due: func(p string) (string, bool) {
			if len(p) < 7 || p[5:] != "12" {
				return "", false
			}
			tm, err := time.Parse("2006-01", p)
			if err != nil {
				return "", false
			}
			return tm.AddDate(1, 1, -1).Format("2006-01-02"), true
		},
		prov: workforce.Provenance{Source: "Shops and Establishments annual return, commonly 31 January. The Act continues; confirm the state form and date.", Status: "corroborated_secondary", Note: "Not subsumed by the labour codes. Confirm the state date."}},
	{key: "er1", obligation: "Quarterly employment return (ER-I)", authority: "Employment exchange", act: "eir",
		due: func(p string) (string, bool) {
			// EE(CNV) Rules 1960 r.6: within 30 days of the close of the quarter.
			if len(p) < 7 {
				return "", false
			}
			switch p[5:] {
			case "03", "06", "09", "12":
				if cycleStart(p, 3) >= "2025-11-21" {
					return "", false
				}
				t, err := time.Parse("2006-01", p)
				if err != nil {
					return "", false
				}
				return t.AddDate(0, 1, -1).AddDate(0, 0, 30).Format("2006-01-02"), true
			}
			return "", false
		},
		prov: workforce.Provenance{Source: "Employment Exchanges (Compulsory Notification of Vacancies) Rules, 1960 r.6: ER-I within 30 days of the close of the quarter — https://www.labour.gov.in/static/uploads/2025/06/5298bbfad32d2bbdec9c14521cbfaa25.pdf (researched row C-L-EE-ER1).", Status: "official_verified", Note: "The Act was repealed by the Labour Codes from 21-11-2025; cycles starting after that are not scheduled."}},
	{key: "lwf_tamil_nadu", obligation: "Labour welfare fund (annual)", authority: "Tamil Nadu Labour Welfare Board", act: "lwf",
		states: map[string]bool{"Tamil Nadu": true},
		due: func(p string) (string, bool) {
			if len(p) < 7 || p[5:] != "12" {
				return "", false
			}
			tm, err := time.Parse("2006-01", p)
			if err != nil {
				return "", false
			}
			return tm.AddDate(1, 1, -1).Format("2006-01-02"), true
		},
		prov: workforce.Provenance{Source: "Tamil Nadu LWF: annual, commonly due 31 January. Confirm the current board date.", Status: "corroborated_secondary"}},
	{key: "lwf_gujarat", obligation: "Labour welfare fund (half-yearly)", authority: "Gujarat Labour Welfare Board", act: "lwf",
		states: map[string]bool{"Gujarat": true},
		due: func(p string) (string, bool) {
			if len(p) < 7 {
				return "", false
			}
			tm, err := time.Parse("2006-01", p)
			if err != nil {
				return "", false
			}
			switch p[5:] {
			case "06":
				return tm.Format("2006") + "-07-15", true
			case "12":
				return tm.AddDate(1, 0, 0).Format("2006") + "-01-15", true
			}
			return "", false
		},
		prov: workforce.Provenance{Source: "Gujarat LWF: half-yearly, 15 July and 15 January. Confirm the current board date.", Status: "corroborated_secondary"}},
}

var unsupportedRules = []struct {
	states             map[string]bool
	obligation, reason string
}{
	{map[string]bool{"Tamil Nadu": true}, "Professional tax", "Half-yearly schedule and due date unresolved from public sources (conflicting); the owner's pack gives a Greater Chennai rule, listed as an owner_pack_rule item."},
	{map[string]bool{"Tamil Nadu": true}, "Labour welfare fund", "Frequency unresolved from public sources (annual by 31 Jan vs half-yearly); the owner's pack gives 31 January (lead), listed as an owner_pack_rule item."},
	{map[string]bool{"Haryana": true}, "Labour welfare fund", "Contribution schedule not researched from public sources; the owner's pack gives a monthly lead rule, listed as an owner_pack_rule item."},
	{map[string]bool{"Haryana": true}, "Professional tax", "Not applicable: Haryana levies no professional tax (corroborated_secondary)."},
}

var researchedStates = map[string]bool{"Karnataka": true, "Maharashtra": true, "Tamil Nadu": true, "Haryana": true}

// ReturnsCalendar lists due instances for wage periods in [from, to] (YYYY-MM)
// for each location; today (YYYY-MM-DD) sets the computed due/overdue state.
func (e *Engine) ReturnsCalendar(locs []workforce.Location, from, to, today string) ([]workforce.ReturnDue, []workforce.ReturnUnsupported) {
	items := []workforce.ReturnDue{}
	unsupported := []workforce.ReturnUnsupported{}
	periods := periodsBetween(from, to)
	ruleOf := map[string]string{}
	for _, loc := range locs {
		for _, r := range dueRules {
			if r.states != nil && !r.states[loc.State] {
				continue
			}
			for _, p := range periods {
				due, ok := r.due(p)
				if !ok {
					continue
				}
				st := "due"
				if today > due {
					st = "overdue"
				}
				id := ReturnID(r.key, loc.ID, p)
				ruleOf[id] = r.key
				items = append(items, workforce.ReturnDue{
					ID: id, LocationID: loc.ID, LocationName: loc.Name, State: loc.State,
					Obligation: r.obligation, Authority: r.authority, ActCode: r.act, Period: p, DueDate: due,
					Status: st, ComputedStatus: st, Provenance: r.prov, Origin: "sourced_rule",
				})
			}
		}
		for _, u := range unsupportedRules {
			if u.states[loc.State] {
				unsupported = append(unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: u.obligation, Reason: u.reason})
			}
		}
		if !researchedStates[loc.State] {
			for _, o := range []string{"Professional tax", "Labour welfare fund"} {
				unsupported = append(unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: o, Reason: "Not yet researched for " + loc.State + " from public sources; any rule from the owner's pack is listed as an owner_pack_rule item."})
			}
		}
	}
	addPack(locs, periods, from, to, today, e.commencement, &items, &unsupported, ruleOf)
	addResearched(locs, periods, today, e.commencement, &items, &unsupported, ruleOf)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].DueDate != items[j].DueDate {
			return items[i].DueDate < items[j].DueDate
		}
		return items[i].ID < items[j].ID
	})
	return items, unsupported
}

// ReturnID is stable for an obligation, location and period, so recorded
// filing status survives recomputation of the calendar.
func ReturnID(rule, locationID, period string) string {
	h := sha256.Sum256([]byte(rule + "|" + locationID + "|" + period))
	return "ret_" + hex.EncodeToString(h[:10])
}
