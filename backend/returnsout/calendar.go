package returnsout

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// masterRow is one researched return. DueDateFormula is free text.
type masterRow struct {
	StateScope      string `json:"state_scope"`
	ApplicableAct   string `json:"applicable_act"`
	ReturnName      string `json:"return_name"`
	FormID          string `json:"form_id"`
	FilingAuthority string `json:"filing_authority"`
	FilingFrequency string `json:"filing_frequency"`
	DueDateFormula  string `json:"due_date_formula"`
	Regime          string `json:"regime"`
	ApplicableFrom  string `json:"applicable_from"`
	ApplicableTo    string `json:"applicable_to"`
}

// MasterCalendar adds the researched returns to a calendar. A formula that
// gives a date becomes a due item. A formula that says "as the state rule"
// or "on event" becomes an unsupported reason. It never invents a date.
func MasterCalendar(locs []workforce.Location, from, to, today string) ([]workforce.ReturnDue, []workforce.ReturnUnsupported) {
	var rows []masterRow
	var wrap struct {
		Master []masterRow `json:"returns_master"`
	}
	if err := json.Unmarshal(returnsReferenceJSON, &wrap); err != nil {
		return nil, nil
	}
	rows = wrap.Master
	var items []workforce.ReturnDue
	var unsupported []workforce.ReturnUnsupported
	for _, loc := range locs {
		seenUn := map[string]bool{}
		for _, r := range rows {
			if !masterApplies(r, loc.State) {
				continue
			}
			name := r.ReturnName
			if r.FormID != "" && r.FormID != "-" {
				name += " (" + r.FormID + ")"
			}
			for _, p := range periodsIn(from, to) {
				if !regimeAllows(r, p) {
					continue
				}
				due, ok := dueFor(r.DueDateFormula, p)
				if !ok {
					if supersededByResearch(r, loc.State) {
						continue
					}
					if !seenUn[name] {
						unsupported = append(unsupported, workforce.ReturnUnsupported{
							LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: name,
							Reason: "Due date not computed: " + r.DueDateFormula + ". Confirm the state rule before filing.",
						})
						seenUn[name] = true
					}
					continue
				}
				st := "due"
				if today > due {
					st = "overdue"
				}
				items = append(items, workforce.ReturnDue{
					ID: masterID(r, loc.ID, p), LocationID: loc.ID, LocationName: loc.Name, State: loc.State,
					Obligation: name, Authority: r.FilingAuthority, ActCode: r.ApplicableAct, Period: p, DueDate: due,
					Status: st, ComputedStatus: st, Origin: "returns_master",
					Provenance: workforce.Provenance{Source: "returns master, row researched", Status: "owner_supplied_unverified",
						Note: r.Regime + ". Formula: " + r.DueDateFormula + ". Confirm before filing."},
				})
			}
		}
	}
	return items, unsupported
}

func masterApplies(r masterRow, state string) bool {
	s := strings.TrimSpace(r.StateScope)
	if s == "" || strings.EqualFold(s, "Common") || strings.EqualFold(s, "Central") || strings.EqualFold(s, "(all states)") {
		return true
	}
	return strings.EqualFold(s, state) || compliance.SameState(s, state)
}

// masterActs maps the generic master rows "as the state PT rule" / "as the
// state LWF board" to the researched sheet's act code.
var masterActs = map[string]string{"Professional Tax": "pt", "Labour Welfare Fund": "lwf"}

// supersededByResearch reports whether a generic master row with no due date
// is covered by the researched sheet's own rows for the state: those rows are
// scheduled or say themselves why not, so the generic line is stale (AI-T-03).
func supersededByResearch(r masterRow, state string) bool {
	act, ok := masterActs[r.ApplicableAct]
	return ok && compliance.ResearchedHas(state, act)
}

func regimeAllows(r masterRow, period string) bool {
	if r.ApplicableFrom != "" && r.ApplicableFrom != "-" && period < r.ApplicableFrom[:7] {
		return false
	}
	if r.ApplicableTo != "" && r.ApplicableTo != "-" && period > r.ApplicableTo[:7] {
		return false
	}
	return true
}

var (
	reDayMonth = regexp.MustCompile(`(?i)(\d{1,2})(?:st|nd|rd|th)?\s+(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:tember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`)
	months     = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}
)

// dueFor computes a due date for a period from a formula. False when the
// formula does not give a date, or does not apply to this period.
func dueFor(formula, period string) (string, bool) {
	f := strings.ToLower(strings.TrimSpace(formula))
	if f == "" || strings.HasPrefix(f, "as the ") || strings.HasPrefix(f, "as prescribed") || strings.Contains(f, "on event") || strings.Contains(f, "within ") {
		return "", false
	}
	year, mon, err := parsePeriod(period)
	if err != nil {
		return "", false
	}
	if strings.Contains(f, "following month") || strings.Contains(f, "of the following month") {
		return dateOf(year, mon+1, 15), true
	}
	if strings.Contains(f, "/") && (strings.Contains(f, "feb") && strings.Contains(f, "aug") || strings.Contains(f, "jan") && strings.Contains(f, "jul")) {
		// Half year: Jan-Jun due in the second date, Jul-Dec due in the first.
		m := reDayMonth.FindAllStringSubmatch(f, 2)
		if len(m) == 2 {
			if mon <= 6 {
				return dateOf(year, monthNum(m[1][2]), atoi(m[1][1])), true
			}
			return dateOf(year+1, monthNum(m[0][2]), atoi(m[0][1])), true
		}
	}
	// Annual: only the December period produces an item.
	if mon != 12 {
		return "", false
	}
	if strings.Contains(f, "last day of february") {
		return dateOf(year+1, 2, 28), true
	}
	m := reDayMonth.FindStringSubmatch(f)
	if m == nil {
		return "", false
	}
	return dateOf(year+1, monthNum(m[2]), atoi(m[1])), true
}

func dateOf(year, month, day int) string {
	for month > 12 {
		month -= 12
		year++
	}
	t := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	last := t.AddDate(0, 1, -1).Day()
	if day > last {
		day = last
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
}

func monthNum(s string) int {
	s = strings.ToLower(s)
	if len(s) >= 3 {
		s = s[:3]
	}
	return months[s]
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func parsePeriod(p string) (int, int, error) {
	var y, m int
	if _, err := fmt.Sscanf(p, "%d-%d", &y, &m); err != nil || m < 1 || m > 12 {
		return 0, 0, fmt.Errorf("bad period")
	}
	return y, m, nil
}

func periodsIn(from, to string) []string {
	var out []string
	y, m, err := parsePeriod(from)
	if err != nil {
		return nil
	}
	for len(out) < 40 {
		p := fmt.Sprintf("%04d-%02d", y, m)
		if p > to {
			break
		}
		out = append(out, p)
		m++
		if m > 12 {
			m = 1
			y++
		}
	}
	return out
}

func masterID(r masterRow, loc, period string) string {
	h := sha256.Sum256([]byte(r.ApplicableAct + "|" + r.ReturnName + "|" + r.FormID + "|" + loc + "|" + period))
	return "ret_" + hex.EncodeToString(h[:10])
}
