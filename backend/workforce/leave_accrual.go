package workforce

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed rules/computation.v1.json
var computationJSON []byte

// AnnualLeaveRule is one set of annual-leave-with-wages conditions
// (rules/computation.v1.json). Numbers are exact decimals as strings.
type AnnualLeaveRule struct {
	ID                 string   `json:"id"`
	Regime             string   `json:"regime"`
	FromYear           int      `json:"from_year"`
	AppliesTo          []string `json:"applies_to"`
	DaysPerLeaveDay    string   `json:"days_per_leave_day"`
	AdolescentDays     string   `json:"adolescent_days_per_leave_day"`
	AdolescentBelowAge int      `json:"adolescent_below_age"`
	EligibilityDays    string   `json:"eligibility_days"`
	JoinerFraction     string   `json:"joiner_fraction"`
	CarryForwardMax    string   `json:"carry_forward_max"`
	Credit             string   `json:"credit"` // year_end | monthly
	Provenance         struct {
		Source string `json:"source"`
		Status string `json:"status"`
	} `json:"provenance"`
}

// ComputationRules is rules/computation.v1.json.
type ComputationRules struct {
	HalfDay struct {
		WorkedHalves       int `json:"worked_halves"`
		PaidLeaveHalves    int `json:"paid_leave_halves"`
		UnmarkedPaidHalves int `json:"unmarked_paid_halves"`
	} `json:"half_day"`
	AnnualLeave []AnnualLeaveRule `json:"annual_leave"`
}

// Computation is the embedded rule set. It is read once at start-up; a
// broken file stops the program rather than computing with guessed values.
var Computation = func() ComputationRules {
	var c ComputationRules
	if err := json.Unmarshal(computationJSON, &c); err != nil {
		panic("workforce: rules/computation.v1.json: " + err.Error())
	}
	return c
}()

func init() {
	DefaultHalfDayRule = HalfDayRule{
		WorkedHalves:       Computation.HalfDay.WorkedHalves,
		PaidLeaveHalves:    Computation.HalfDay.PaidLeaveHalves,
		UnmarkedPaidHalves: Computation.HalfDay.UnmarkedPaidHalves,
	}
}

// AnnualLeaveRuleFor returns the annual-leave rule for a location and
// calendar year, if one applies.
func AnnualLeaveRuleFor(loc Location, year int) (AnnualLeaveRule, bool) {
	for _, r := range Computation.AnnualLeave {
		if r.Provenance.Status != "official_source_verified" || year < r.FromYear {
			continue
		}
		for _, t := range loc.EstablishmentTypes {
			for _, a := range r.AppliesTo {
				if t == a {
					return r, true
				}
			}
		}
	}
	return AnnualLeaveRule{}, false
}

func rat(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

func ratText(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	return strings.TrimRight(strings.TrimRight(r.FloatString(2), "0"), ".")
}

func floorRat(r *big.Rat) *big.Rat {
	q := new(big.Int).Quo(r.Num(), r.Denom())
	if r.Sign() < 0 && !r.IsInt() {
		q.Sub(q, big.NewInt(1))
	}
	return new(big.Rat).SetInt(q)
}

// monthWorked is the month's days worked: the wage row's figure, or the
// muster's count in half days.
func monthWorked(m *MonthRecord) (*big.Rat, bool) {
	if v, ok := rat(m.DaysWorked); ok {
		return v, true
	}
	if len(m.Attendance) == 0 {
		return nil, false
	}
	w, _ := dayHalves(m)
	return big.NewRat(int64(w), 2), true
}

// leaveDays is the days of one leave type taken in the month: the Leave
// sheet figure, or the day marks (a half day of that type is 0.5).
func leaveDays(m *MonthRecord, typ string) *big.Rat {
	if v, ok := rat(m.LeaveDays[typ]); ok {
		return v
	}
	n := 0
	for i, c := range m.Attendance {
		switch {
		case c == typ:
			n += 2
		case c == "HD" && m.LeaveHalfDay[strconv.Itoa(i+1)] == typ:
			n++
		}
	}
	return big.NewRat(int64(n), 2)
}

// FillEarnedLeave completes the earned-leave account (opening, earned,
// closing) of the given months from the employee's calendar year in
// history, under the location's annual-leave rule. A month whose account is
// partly supplied is left as it is; a month whose opening cannot be traced
// (no supplied opening, no earlier month, not the joining month) is left
// blank. It returns the months it filled ("CODE YYYY-MM").
func FillEarnedLeave(months []MonthRecord, history []MonthRecord, emps []Employee, loc Location) []string {
	empBy := map[string]Employee{}
	for _, e := range emps {
		empBy[e.Code] = e
	}
	all := map[string]map[string]*MonthRecord{}
	add := func(m *MonthRecord) {
		if all[m.EmployeeCode] == nil {
			all[m.EmployeeCode] = map[string]*MonthRecord{}
		}
		if _, dup := all[m.EmployeeCode][m.Period]; !dup {
			all[m.EmployeeCode][m.Period] = m
		}
	}
	for i := range months {
		add(&months[i])
	}
	for i := range history {
		h := history[i]
		add(&h)
	}
	var filled []string
	for i := range months {
		m := &months[i]
		if m.LeaveOpening != "" || m.LeaveEarned != "" || m.LeaveClosing != "" {
			continue
		}
		t, err := time.Parse("2006-01", m.Period)
		if err != nil {
			continue
		}
		rule, ok := AnnualLeaveRuleFor(loc, t.Year())
		if !ok {
			continue
		}
		acc, ok := yearAccount(rule, empBy[m.EmployeeCode], all[m.EmployeeCode], t)
		if !ok {
			continue
		}
		m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = ratText(acc[0]), ratText(acc[1]), ratText(acc[2])
		filled = append(filled, m.EmployeeCode+" "+m.Period)
	}
	sort.Strings(filled)
	return filled
}

// yearAccount walks the calendar year up to the target month and returns
// its opening, earned and closing earned-leave balance.
func yearAccount(rule AnnualLeaveRule, emp Employee, recs map[string]*MonthRecord, target time.Time) ([3]*big.Rat, bool) {
	var out [3]*big.Rat
	year := target.Year()
	var doj time.Time
	if emp.DOJ != "" {
		doj, _ = time.Parse("2006-01-02", emp.DOJ)
	}
	per, ok := rat(rule.DaysPerLeaveDay)
	if !ok {
		return out, false
	}
	if rule.AdolescentBelowAge > 0 && emp.DOB != "" {
		if dob, err := time.Parse("2006-01-02", emp.DOB); err == nil {
			if dob.AddDate(rule.AdolescentBelowAge, 0, 0).After(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)) {
				if a, ok := rat(rule.AdolescentDays); ok {
					per = a
				}
			}
		}
	}
	var bal *big.Rat
	worked, counted := new(big.Rat), new(big.Rat)
	for mon := time.January; mon <= target.Month(); mon++ {
		start := time.Date(year, mon, 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, -1)
		if !doj.IsZero() && doj.After(end) {
			continue // not yet employed
		}
		m := recs[start.Format("2006-01")]
		if m == nil {
			return out, false // a month of the year is missing: the account cannot be traced
		}
		opening, ok := rat(m.LeaveOpening)
		switch {
		case ok:
		case bal != nil:
			opening = bal
		case !doj.IsZero() && !doj.Before(start):
			opening = new(big.Rat) // joined this month
		case mon == time.January:
			prev := recs[start.AddDate(0, -1, 0).Format("2006-01")]
			cl, ok := (*big.Rat)(nil), false
			if prev != nil {
				cl, ok = rat(prev.LeaveClosing)
			}
			if !ok {
				return out, false
			}
			opening = cl
			if mx, ok := rat(rule.CarryForwardMax); ok && opening.Cmp(mx) > 0 {
				opening = mx
			}
		default:
			return out, false
		}
		w, ok := monthWorked(m)
		if !ok {
			return out, false
		}
		prevWorked := new(big.Rat).Set(worked)
		worked.Add(worked, w)
		el := leaveDays(m, "EL")
		counted.Add(counted, w)
		counted.Add(counted, el)
		counted.Add(counted, leaveDays(m, "ML"))
		earned, ok := rat(m.LeaveEarned)
		if !ok {
			earned = new(big.Rat)
			switch rule.Credit {
			case "monthly":
				earned.Sub(floorRat(new(big.Rat).Quo(worked, per)), floorRat(new(big.Rat).Quo(prevWorked, per)))
			default: // year_end: credited in December when the year's conditions are met
				if mon == time.December && eligible(rule, counted, worked, doj, year) {
					earned = floorRat(new(big.Rat).Quo(worked, per))
				}
			}
		}
		closing, ok := rat(m.LeaveClosing)
		if !ok {
			closing = new(big.Rat).Add(opening, earned)
			closing.Sub(closing, el)
		}
		bal = closing
		if mon == target.Month() {
			out = [3]*big.Rat{opening, earned, closing}
			return out, true
		}
	}
	return out, false
}

// eligible applies the year's qualifying condition: the eligibility days
// (work plus leave and maternity days, which count but earn nothing), or,
// for a worker who joined after 1 January, work on the joiner fraction of
// the remaining days of the year.
func eligible(rule AnnualLeaveRule, counted, worked *big.Rat, doj time.Time, year int) bool {
	jan1 := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	if !doj.IsZero() && doj.After(jan1) {
		f, ok := rat(rule.JoinerFraction)
		if !ok {
			return false
		}
		dec31 := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
		rem := int64(dec31.Sub(doj).Hours()/24) + 1
		need := new(big.Rat).Mul(f, big.NewRat(rem, 1))
		return worked.Cmp(need) >= 0
	}
	need, ok := rat(rule.EligibilityDays)
	return ok && counted.Cmp(need) >= 0
}

// String describes the rule for a computation note.
func (r AnnualLeaveRule) String() string {
	return fmt.Sprintf("%s: 1 day per %s days worked, %s qualifying days, carry forward up to %s", r.ID, r.DaysPerLeaveDay, r.EligibilityDays, r.CarryForwardMax)
}
