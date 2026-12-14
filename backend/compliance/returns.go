package compliance

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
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

// The due-date rules, the unsupported state/obligation pairs and the list of
// researched states are data in returns_due_rules.v1.json (see dueRulesData),
// not code. Changing a due day, cut-over date or state set is a data edit.

// ReturnsCalendar lists due instances for wage periods in [from, to] (YYYY-MM)
// for each location; today (YYYY-MM-DD) sets the computed due/overdue state.
func (e *Engine) ReturnsCalendar(locs []workforce.Location, from, to, today string) ([]workforce.ReturnDue, []workforce.ReturnUnsupported) {
	items := []workforce.ReturnDue{}
	unsupported := []workforce.ReturnUnsupported{}
	periods := periodsBetween(from, to)
	ruleOf := map[string]string{}
	for _, loc := range locs {
		for _, r := range dueRules {
			if r.states != nil && !stateIn(r.states, loc.State) {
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
		for _, u := range dueData.unsupported {
			if stateIn(u.states, loc.State) {
				unsupported = append(unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: u.obligation, Reason: u.reason})
			}
		}
		if !stateIn(dueData.researched, loc.State) {
			for _, o := range dueData.notResearched.Obligations {
				if researchedCovers(loc.State, o) {
					continue // the researched sheet's own rows for this state report it (AI-T-03)
				}
				unsupported = append(unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: o, Reason: strings.ReplaceAll(dueData.notResearched.Reason, "{state}", loc.State)})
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
