// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

type wbData struct {
	org     workforce.Org
	loc     workforce.Location
	ds      *workforce.Dataset
	months  []string
	end     time.Time
	emps    map[string]workforce.Employee
	records []workforce.MonthRecord
}

func wbRatStr(r *big.Rat, dp int) string {
	if r.IsInt() {
		return r.Num().String()
	}
	return r.FloatString(dp)
}

func wbParseRat(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	return r, ok
}

func wbAgeAt(dob string, at time.Time) (int, bool) {
	d, err := time.Parse("2006-01-02", dob)
	if err != nil {
		return 0, false
	}
	age := at.Year() - d.Year()
	if at.YearDay() < d.YearDay() {
		age--
	}
	return age, true
}

// genderGroup is men | women | children (under 14 at the end of the period).
func (d *wbData) genderGroup(e workforce.Employee) (string, string) {
	age, ok := wbAgeAt(e.DOB, d.end)
	if !ok {
		return "", "date of birth"
	}
	if age < 14 {
		return "children", ""
	}
	switch e.Gender {
	case "M":
		return "men", ""
	case "F":
		return "women", ""
	}
	return "", "gender (M or F)"
}

type wbFilter func(e workforce.Employee) bool

func wbFilterFor(name string) (wbFilter, string) {
	// Compound filter: parts joined by "+", all must hold, e.g.
	// "direct+skill=highly_skilled" or "contractor+fixed_term".
	if strings.Contains(name, "+") {
		var fs []wbFilter
		var desc []string
		for _, part := range strings.Split(name, "+") {
			f, d := wbFilterFor(part)
			if f == nil {
				return nil, ""
			}
			fs, desc = append(fs, f), append(desc, d)
		}
		return func(e workforce.Employee) bool {
			for _, f := range fs {
				if !f(e) {
					return false
				}
			}
			return true
		}, strings.Join(desc, "")
	}
	if sk, ok := strings.CutPrefix(name, "skill="); ok {
		label := map[string]string{"highly_skilled": "highly skilled ", "skilled": "skilled ", "semi_skilled": "semi-skilled ", "unskilled": "unskilled "}[sk]
		if label == "" {
			return nil, ""
		}
		return func(e workforce.Employee) bool { return e.SkillCategory == sk }, label
	}
	switch name {
	case "fixed_term":
		return func(e workforce.Employee) bool { return e.Nature == "fixed_term" }, "fixed-term "
	case "", "all":
		return func(workforce.Employee) bool { return true }, ""
	case "direct":
		return func(e workforce.Employee) bool { return e.EngagedVia != "contractor" }, "directly employed "
	case "contractor":
		return func(e workforce.Employee) bool { return e.EngagedVia == "contractor" }, "contract labour "
	case "permanent":
		return func(e workforce.Employee) bool { return e.EngagedVia != "contractor" && e.Nature == "permanent" }, "permanent "
	case "temporary":
		return func(e workforce.Employee) bool { return e.EngagedVia != "contractor" && e.Nature == "temporary" }, "temporary "
	case "apprentice":
		return func(e workforce.Employee) bool { return e.EngagedVia != "contractor" && e.Nature == "apprentice" }, "apprentice "
	case "migrant":
		return func(e workforce.Employee) bool { return e.HomeState != "" }, "inter-State migrant "
	}
	return nil, ""
}

// group selection: "total" (everyone), "men", "women", "children", "adults".
func (d *wbData) inGroup(e workforce.Employee, group string) (bool, string) {
	if group == "total" {
		return true, ""
	}
	g, missing := d.genderGroup(e)
	if missing != "" {
		return false, missing
	}
	if group == "adults" {
		return g != "children", ""
	}
	return g == group, ""
}

type wbAgg struct {
	ok      bool
	value   string
	source  string
	missing string
}

func (d *wbData) dsName() string {
	if d.ds == nil {
		return ""
	}
	return d.ds.Name
}

func (d *wbData) monthsLabel() string {
	if len(d.months) == 0 {
		return ""
	}
	a, _ := time.Parse("2006-01", d.months[0])
	b, _ := time.Parse("2006-01", d.months[len(d.months)-1])
	return a.Format("Jan 2006") + "–" + b.Format("Jan 2006")
}

// recordsFor returns the period's month records of employees matching f and
// group, and a reason when some employee cannot be placed in the group.
func (d *wbData) recordsFor(f wbFilter, group string) ([]workforce.MonthRecord, string) {
	var out []workforce.MonthRecord
	missing := map[string]int{}
	for _, m := range d.records {
		e, ok := d.emps[m.EmployeeCode]
		if !ok || !f(e) {
			continue
		}
		in, why := d.inGroup(e, group)
		if why != "" {
			missing[why]++
			continue
		}
		if in {
			out = append(out, m)
		}
	}
	if len(missing) > 0 {
		var parts []string
		for k, n := range missing {
			parts = append(parts, fmt.Sprintf("%s missing on %d month records", k, n))
		}
		sort.Strings(parts)
		return nil, strings.Join(parts, "; ")
	}
	return out, ""
}

func wbPresent(code string) bool { return code == "P" || code == "HD" }

// aggregate computes one binding over the period's records.
func (d *wbData) aggregate(metric, filter, group string) wbAgg {
	if d.ds == nil {
		return wbAgg{missing: "no dataset holds this location's wages"}
	}
	f, fdesc := wbFilterFor(filter)
	if f == nil {
		return wbAgg{missing: "unknown filter"}
	}
	if strings.Contains(filter, "skill=") {
		// A record without a skill category cannot be placed in a column:
		// never count it silently in none.
		n := 0
		for _, m := range d.records {
			if e, ok := d.emps[m.EmployeeCode]; ok && e.SkillCategory == "" {
				n++
			}
		}
		if n > 0 {
			return wbAgg{missing: fmt.Sprintf("cannot split by skill category: skill category missing on %d month records", n)}
		}
	}
	recs, why := d.recordsFor(f, group)
	if why != "" {
		return wbAgg{missing: "cannot split by men, women and children: " + why}
	}
	who := fdesc + map[string]string{"total": "employees", "men": "men", "women": "women", "children": "children (under 14)", "adults": "adults"}[group]
	src := func(what string) string {
		return fmt.Sprintf("From dataset “%s”, %s: %s of %s, %d month records", d.dsName(), d.monthsLabel(), what, who, len(recs))
	}
	sum := func(get func(workforce.MonthRecord) string, what string) wbAgg {
		total := new(big.Rat)
		for _, m := range recs {
			v, ok := wbParseRat(get(m))
			if !ok {
				return wbAgg{missing: fmt.Sprintf("%s is not supplied for %s %s", what, m.EmployeeCode, m.Period)}
			}
			total.Add(total, v)
		}
		return wbAgg{ok: true, value: wbRatStr(total, 2), source: src("sum of " + what)}
	}
	switch metric {
	case "mandays":
		return sum(func(m workforce.MonthRecord) string { return m.DaysWorked }, "days worked")
	case "wages":
		return sum(func(m workforce.MonthRecord) string { return m.Gross }, "gross wages")
	case "wages_kind", "wages_cash":
		// Wages paid in kind are the cash value of concessional supplies
		// (earning key concessional_supply); a record without the key paid
		// none in kind. Cash wages are gross less that value.
		kind, gross := new(big.Rat), new(big.Rat)
		for _, m := range recs {
			g, ok := wbParseRat(m.Gross)
			if !ok {
				return wbAgg{missing: fmt.Sprintf("gross wages is not supplied for %s %s", m.EmployeeCode, m.Period)}
			}
			gross.Add(gross, g)
			if v, ok := wbParseRat(m.Earnings["concessional_supply"]); ok {
				kind.Add(kind, v)
			}
		}
		if metric == "wages_kind" {
			return wbAgg{ok: true, value: wbRatStr(kind, 2), source: src("sum of the cash value of concessional supplies (earning concessional_supply; absent = none paid in kind)")}
		}
		return wbAgg{ok: true, value: wbRatStr(new(big.Rat).Sub(gross, kind), 2), source: src("sum of gross wages less the cash value of concessional supplies")}
	case "deductions":
		return sum(func(m workforce.MonthRecord) string { return m.TotalDeduct }, "total deductions")
	case "ot_hours":
		return sum(func(m workforce.MonthRecord) string { return m.OTHours }, "overtime hours")
	case "headcount":
		seen := map[string]bool{}
		for _, m := range recs {
			seen[m.EmployeeCode] = true
		}
		return wbAgg{ok: true, value: strconv.Itoa(len(seen)), source: src("number of distinct")}
	case "max_daily", "days_worked", "avg_daily":
		perDay := map[string]int{}
		for _, m := range recs {
			if len(m.Attendance) == 0 {
				return wbAgg{missing: fmt.Sprintf("daily attendance is not supplied for %s %s", m.EmployeeCode, m.Period)}
			}
			for i, c := range m.Attendance {
				if wbPresent(c) {
					perDay[fmt.Sprintf("%s-%02d", m.Period, i+1)]++
				}
			}
		}
		switch metric {
		case "max_daily":
			mx := 0
			for _, n := range perDay {
				if n > mx {
					mx = n
				}
			}
			return wbAgg{ok: true, value: strconv.Itoa(mx), source: src("highest number present on any day (attendance P or HD)")}
		case "days_worked":
			return wbAgg{ok: true, value: strconv.Itoa(len(perDay)), source: src("days on which anyone was present")}
		default:
			if len(perDay) == 0 {
				return wbAgg{missing: "no day with attendance in the period"}
			}
			att := 0
			for _, n := range perDay {
				att += n
			}
			// The aggregate attendance divided by the days worked (Form III note 3).
			all, _ := d.recordsFor(func(workforce.Employee) bool { return true }, "total")
			days := map[string]bool{}
			for _, m := range all {
				for i, c := range m.Attendance {
					if wbPresent(c) {
						days[fmt.Sprintf("%s-%02d", m.Period, i+1)] = true
					}
				}
			}
			r := new(big.Rat).SetFrac64(int64(att), int64(len(days)))
			return wbAgg{ok: true, value: r.FloatString(2), source: src(fmt.Sprintf("aggregate attendance %d ÷ %d days worked", att, len(days)))}
		}
	case "fines_count", "fines_amount", "damages_count", "damages_amount":
		n := 0
		total := new(big.Rat)
		for _, m := range recs {
			evs := m.Fines
			if strings.HasPrefix(metric, "damages") {
				evs = m.Damages
			}
			for _, ev := range evs {
				n++
				if v, ok := wbParseRat(ev.Amount); ok {
					total.Add(total, v)
				}
			}
		}
		if strings.HasSuffix(metric, "count") {
			return wbAgg{ok: true, value: strconv.Itoa(n), source: src("number of " + strings.TrimSuffix(metric, "_count") + " entries")}
		}
		return wbAgg{ok: true, value: wbRatStr(total, 2), source: src("sum of " + strings.TrimSuffix(metric, "_amount") + " amounts")}
	}
	return wbAgg{missing: "unknown metric " + metric}
}

func wbDMY(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return ""
	}
	return t.Format("02-01-2006")
}

func wbJoinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// bonusYear is the Payment of Bonus register (Form C) of the accounting year
// ending with the period month: "2024-25" for 2025-03.
func (d *wbData) bonusCases() (map[string]workforce.BonusCase, string) {
	start := d.end.Year()
	if d.end.Month() < 4 {
		start--
	}
	ay := fmt.Sprintf("%d-%02d", start, (start+1)%100)
	out := map[string]workforce.BonusCase{}
	if d.ds == nil {
		return out, ay
	}
	for _, m := range d.ds.Months {
		if m.LocationID == d.loc.ID && m.Bonus != nil && m.Bonus.AccountingYear == ay {
			out[m.EmployeeCode] = *m.Bonus
		}
	}
	return out, ay
}
