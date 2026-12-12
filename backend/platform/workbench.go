// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// RET02 standalone return workbench (phase 2, workstream C).
//
// Annual and half-yearly returns whose owner templates are in the Karma
// Returns Pack (formats/returns_karma_v0.9) are prepared field by field: the
// field schema is read from each template at build time (returnsout/
// workbench_schema.v1.json), the fields are prefilled from the workspace
// (organisation, location and the dataset's month records) where a binding
// exists, the user edits and saves versions, mandatory fields and totals are
// checked, and generation fills the owner's template with the saved values
// (returnsout.FillWorkbench: text cells, never formulas). The download is
// charged like any other return file (chargeDownload, once per generation).
// Prepared from your data; Records does not file returns. The schema and
// filling are injected through the return generator (SetReturnGenerator).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"interim-registers/workforce"
)

const workbenchLabel = "Prepared from your data; Records does not file returns."

type workbenchEngine interface {
	WorkbenchSchema() []byte
	FillWorkbench(ctx context.Context, formID string, values map[string]string, tables map[string][][]string, preparedAt time.Time) ([]byte, string, error)
}

type wbField struct {
	ID             string `json:"id"`
	Cell           string `json:"cell"`
	Label          string `json:"label"`
	Line           string `json:"line"`
	Column         string `json:"column"`
	Section        string `json:"section"`
	Kind           string `json:"kind"`
	Required       bool   `json:"required"`
	OptionalReason string `json:"optional_reason,omitempty"`
	Hint           string `json:"hint,omitempty"`
	Group          string `json:"group,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Printed        string `json:"printed,omitempty"`
}

type wbColumn struct {
	Col      int    `json:"col"`
	Letter   string `json:"letter"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
}

type wbTable struct {
	ID             string     `json:"id"`
	StartRow       int        `json:"start_row"`
	Capacity       int        `json:"capacity"`
	Title          string     `json:"title"`
	Section        string     `json:"section"`
	Columns        []wbColumn `json:"columns"`
	OptionalReason string     `json:"optional_reason,omitempty"`
}

type wbCheck struct {
	Kind  string   `json:"kind"`
	Total string   `json:"total"`
	Parts []string `json:"parts"`
}

type wbForm struct {
	ID                string    `json:"id"`
	Supported         bool      `json:"supported"`
	UnsupportedReason string    `json:"unsupported_reason"`
	Path              string    `json:"path"`
	SHA256            string    `json:"sha256"`
	Form              string    `json:"form"`
	Title             string    `json:"title"`
	Frequency         string    `json:"frequency"`
	FiledBy           string    `json:"filed_by"`
	PackRow           string    `json:"pack_row"`
	Reference         string    `json:"reference"`
	Applicable        string    `json:"applicable"`
	Due               string    `json:"due"`
	Mode              string    `json:"mode"`
	Status            string    `json:"status"`
	Fields            []wbField `json:"fields"`
	Tables            []wbTable `json:"tables"`
	Checks            []wbCheck `json:"checks"`
	Notes             []string  `json:"notes"`
}

var wbCache struct {
	mu    sync.Mutex
	src   []byte
	forms map[string]wbForm
	order []string
}

func (s *Server) wbEngine() (workbenchEngine, map[string]wbForm, []string, *apiError) {
	eng, ok := s.retgen.(workbenchEngine)
	if !ok || eng == nil {
		return nil, nil, nil, errf(http.StatusNotImplemented, "workbench_unavailable", "the return workbench is not available in this build")
	}
	src := eng.WorkbenchSchema()
	wbCache.mu.Lock()
	defer wbCache.mu.Unlock()
	if wbCache.forms == nil || !bytes.Equal(wbCache.src, src) {
		var doc struct {
			Forms []wbForm `json:"forms"`
		}
		if err := json.Unmarshal(src, &doc); err != nil {
			return nil, nil, nil, errf(http.StatusInternalServerError, "workbench_schema", "the workbench schema could not be read")
		}
		wbCache.src, wbCache.forms, wbCache.order = src, map[string]wbForm{}, nil
		for _, f := range doc.Forms {
			wbCache.forms[f.ID] = f
			wbCache.order = append(wbCache.order, f.ID)
		}
	}
	return eng, wbCache.forms, wbCache.order, nil
}

// ---------- periods ----------

// wbMonths is the return period: 6 months for a half-yearly return, 12 for
// an annual one, ending with the draft's period month.
func wbMonths(f wbForm, period string) []string {
	n := 12
	if f.Frequency == "half-yearly" {
		n = 6
	}
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return nil
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = t.AddDate(0, i-n+1, 0).Format("2006-01")
	}
	return out
}

func wbCalendarYearForm(f wbForm) bool {
	for _, x := range f.Fields {
		if x.Kind == "year" {
			return true
		}
	}
	return false
}

func checkWBPeriod(f wbForm, period string) string {
	if !periodParam.MatchString(period) {
		return "Use YYYY-MM: the last month of the return period."
	}
	switch {
	case f.Frequency == "half-yearly" && period[5:] != "06" && period[5:] != "12":
		return "A half-yearly return ends in June or December: use YYYY-06 or YYYY-12."
	case f.Frequency == "annual" && wbCalendarYearForm(f) && period[5:] != "12":
		return "This return is for the year ending 31 December: use YYYY-12."
	}
	return ""
}

func wbPeriodEnd(period string) time.Time {
	t, _ := time.Parse("2006-01", period)
	return t.AddDate(0, 1, -1)
}

func wbPeriodLabel(f wbForm, period string) string {
	ms := wbMonths(f, period)
	if len(ms) == 0 {
		return period
	}
	a, _ := time.Parse("2006-01", ms[0])
	return a.Format("Jan 2006") + " – " + wbPeriodEnd(period).Format("02 Jan 2006")
}

// ---------- prefill ----------

type wbPrefill struct {
	Value  string `json:"value"`
	Source string `json:"source"`
}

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

// binding resolves one prefill key.
func (d *wbData) binding(key string) wbAgg {
	l, o := d.loc, d.org
	locSrc := "From the location “" + l.Name + "”"
	orgSrc := "From the organisation profile"
	text := func(v, src string) wbAgg {
		if strings.TrimSpace(v) == "" {
			return wbAgg{missing: "not recorded in Records"}
		}
		return wbAgg{ok: true, value: strings.TrimSpace(v), source: src}
	}
	address := wbJoinNonEmpty(", ", l.Address, l.City, wbJoinNonEmpty(" ", l.State, l.PIN))
	switch {
	case key == "org.name":
		return text(o.Name, orgSrc)
	case key == "org.name_address":
		return text(wbJoinNonEmpty(", ", o.Name, l.Name, address), orgSrc+" and the location address")
	case key == "loc.name":
		return text(l.Name, locSrc)
	case key == "loc.name_address":
		return text(wbJoinNonEmpty(", ", l.Name, address), locSrc)
	case key == "loc.address":
		return text(address, locSrc)
	case key == "loc.city":
		return text(l.City, locSrc)
	case key == "loc.state":
		return text(l.State, locSrc)
	case key == "loc.pin":
		return text(l.PIN, locSrc)
	case key == "loc.contractor":
		return text(l.Contractor, locSrc+" (contractor)")
	case key == "loc.principal_employer":
		return text(l.PrincipalEmployer, locSrc+" (principal employer)")
	case key == "loc.nature_of_work":
		return text(l.NatureOfWork, locSrc+" (nature of work)")
	case key == "loc.manager":
		return text(l.ManagerName, locSrc+" (manager)")
	case key == "loc.contract_work":
		if l.NatureOfWork == "" {
			return wbAgg{missing: "nature of work not recorded for the location"}
		}
		return text(l.NatureOfWork+", "+l.Name+", "+l.City, locSrc)
	case strings.HasPrefix(key, "loc.reg:"):
		return text(l.Registrations[strings.TrimPrefix(key, "loc.reg:")], locSrc+" (registrations)")
	case key == "period.end_date":
		return wbAgg{ok: true, value: d.end.Format("02-01-2006"), source: "The return period you chose"}
	case key == "period.year":
		return wbAgg{ok: true, value: strconv.Itoa(d.end.Year()), source: "The return period you chose"}
	case key == "period.from_to":
		a, _ := time.Parse("2006-01", d.months[0])
		return wbAgg{ok: true, value: a.Format("02-01-2006") + " to " + d.end.Format("02-01-2006"), source: "The return period you chose"}
	case key == "bonus.employees" || key == "bonus.benefited" || key == "bonus.payable" || key == "bonus.percentage" || key == "bonus.paid" || key == "bonus.dates" || key == "bonus.all_paid":
		cases, ay := d.bonusCases()
		src := fmt.Sprintf("From dataset “%s”: the bonus register (Form C) entries for accounting year %s at %s, %d employees", d.dsName(), ay, l.Name, len(cases))
		if len(cases) == 0 {
			return wbAgg{missing: "no bonus register entries for accounting year " + ay + " at this location"}
		}
		eligible, benefited := 0, 0
		payable, paid := new(big.Rat), new(big.Rat)
		pct := map[string]bool{}
		dates := map[string]bool{}
		unpaid := 0
		for _, b := range cases {
			if b.Eligible != "Y" {
				continue
			}
			eligible++
			if v, ok := wbParseRat(b.Amount); ok {
				payable.Add(payable, v)
			}
			if b.Percentage != "" {
				pct[b.Percentage] = true
			}
			if b.PaymentDate == "" {
				unpaid++
				continue
			}
			benefited++
			dates[wbDMY(b.PaymentDate)] = true
			for _, x := range []string{b.PujaInterimPaid, b.NetPayable} {
				if v, ok := wbParseRat(x); ok {
					paid.Add(paid, v)
				}
			}
		}
		switch key {
		case "bonus.employees":
			return wbAgg{ok: true, value: strconv.Itoa(len(cases)), source: src}
		case "bonus.benefited":
			return wbAgg{ok: true, value: strconv.Itoa(benefited), source: src + "; eligible employees with a payment date"}
		case "bonus.payable":
			return wbAgg{ok: true, value: payable.FloatString(2), source: src + "; sum of the bonus payable of eligible employees"}
		case "bonus.percentage":
			if len(pct) != 1 {
				return wbAgg{missing: "the register shows more than one percentage, or none"}
			}
			for p := range pct {
				return wbAgg{ok: true, value: p, source: src}
			}
		case "bonus.paid":
			return wbAgg{ok: true, value: paid.FloatString(2), source: src + "; sum of puja/interim bonus and net amount paid"}
		case "bonus.dates":
			if len(dates) == 0 {
				return wbAgg{missing: "no payment date in the register"}
			}
			var ds []string
			for x := range dates {
				ds = append(ds, x)
			}
			sort.Strings(ds)
			return wbAgg{ok: true, value: strings.Join(ds, ", "), source: src}
		case "bonus.all_paid":
			if unpaid == 0 {
				return wbAgg{ok: true, value: "Yes", source: src + "; every eligible employee has a payment date"}
			}
			return wbAgg{ok: true, value: fmt.Sprintf("No — %d eligible employees have no payment date in the register", unpaid), source: src}
		}
	case strings.HasPrefix(key, "annual."):
		return d.annualBinding(key)
	case strings.HasPrefix(key, "ds."):
		// ds.<metric>[:<filter>]:<group>
		parts := strings.Split(strings.TrimPrefix(key, "ds."), ":")
		metric, filter, group := parts[0], "all", "total"
		switch len(parts) {
		case 2:
			group = parts[1]
		case 3:
			filter, group = parts[1], parts[2]
		}
		return d.aggregate(metric, filter, group)
	case strings.HasPrefix(key, "month:"):
		// month:<i>:<metric> — i-th month (0-based) of the period, contract labour site
		parts := strings.Split(key, ":")
		i, _ := strconv.Atoi(parts[1])
		if i >= len(d.months) {
			return wbAgg{missing: "outside the period"}
		}
		sub := &wbData{org: d.org, loc: d.loc, ds: d.ds, months: d.months[i : i+1], end: wbPeriodEnd(d.months[i]), emps: d.emps}
		for _, m := range d.records {
			if m.Period == d.months[i] {
				sub.records = append(sub.records, m)
			}
		}
		if len(sub.records) == 0 {
			return wbAgg{missing: "no month records for " + d.months[i]}
		}
		if parts[2] == "paid_by_7th" {
			for _, m := range sub.records {
				pd, err := time.Parse("2006-01-02", m.PaymentDate)
				if err != nil {
					return wbAgg{missing: "payment date not supplied for " + m.EmployeeCode}
				}
				t, _ := time.Parse("2006-01", m.Period)
				if pd.After(t.AddDate(0, 1, 6)) {
					return wbAgg{ok: true, value: "No", source: fmt.Sprintf("From dataset “%s”: %s was paid on %s", d.dsName(), m.EmployeeCode, wbDMY(m.PaymentDate))}
				}
			}
			return wbAgg{ok: true, value: "Yes", source: fmt.Sprintf("From dataset “%s”: every payment date of %s is on or before the 7th of the next month", d.dsName(), d.months[i])}
		}
		if parts[2] == "earn:ot_wages" || parts[2] == "earn:bonus" {
			k := strings.TrimPrefix(parts[2], "earn:")
			total := new(big.Rat)
			for _, m := range sub.records {
				if v, ok := wbParseRat(m.Earnings[k]); ok {
					total.Add(total, v)
				}
			}
			return wbAgg{ok: true, value: wbRatStr(total, 2), source: fmt.Sprintf("From dataset “%s”, %s: sum of earnings “%s” (absent = 0)", d.dsName(), d.months[i], k)}
		}
		return sub.aggregate(parts[2], "all", "total")
	}
	return wbAgg{missing: "no binding"}
}

// genderTriple binds Men / Women / children / Total cells of one item.
func wbGenderTriple(b map[string]string, metric, filter string, cells ...string) {
	groups := []string{"men", "women", "children", "total"}
	for i, c := range cells {
		if c == "" {
			continue
		}
		if filter == "" {
			b[c] = "ds." + metric + ":" + groups[i]
		} else {
			b[c] = "ds." + metric + ":" + filter + ":" + groups[i]
		}
	}
}

// workbenchBindings maps form → field id → binding key, and table → row
// bindings. A field with no binding is entered by the user.
func wbBindings(formID string) (map[string]string, map[string][]string) {
	b := map[string]string{}
	t := map[string][]string{}
	switch formID {
	case "C-L-CLRA-XXIV", "C-L-ISMW-XXIII":
		b["A5"] = "period.end_date"
		b["E8"] = "loc.contractor"
		b["E9"] = "loc.name_address"
		b["E10"] = "loc.principal_employer"
		filter := ""
		if formID == "C-L-ISMW-XXIII" {
			filter = "migrant"
		}
		b["E14"] = "ds.days_worked:total"
		wbGenderTriple(b, "max_daily", filter, "A17", "C17", "D17", "E17")
		b["E21"] = "ds.ot_hours:total"
		wbGenderTriple(b, "mandays", filter, "A24", "C24", "D24", "E24")
		wbGenderTriple(b, "wages", filter, "A27", "C27", "D27", "E27")
		if formID == "C-L-CLRA-XXIV" {
			wbGenderTriple(b, "deductions", filter, "A30", "C30", "D30", "E30")
			b["C40"] = "loc.city"
		} else {
			wbGenderTriple(b, "deductions", filter, "A31", "C31", "D31", "E31")
			b["C60"] = "loc.city"
		}
	case "C-L-CLRA-XXV", "C-L-ISMW-XXIV":
		b["A5"] = "period.year"
		b["F8"] = "org.name_address"
		b["F9"] = "loc.name"
		b["F10"] = "loc.city"
		b["F11"] = "loc.address"
		b["F12"] = "loc.nature_of_work"
		b["F13"] = "loc.manager"
		if formID == "C-L-CLRA-XXV" {
			b["F14"] = "annual.contractors"
			b["F15"] = "loc.nature_of_work"
		}
		labour := "contractor"
		if formID == "C-L-ISMW-XXIV" {
			labour = "migrant"
		}
		b["F16"] = "ds.days_worked:" + labour + ":total"
		b["F17"] = "ds.mandays:" + labour + ":total"
		b["F18"] = "ds.max_daily:direct:total"
		b["F19"] = "ds.days_worked:direct:total"
		b["F20"] = "ds.mandays:direct:total"
		b["D24"] = "loc.city"
	case "C-L-MW-III":
		b["A5"] = "period.year"
		b["E8"] = "loc.name_address"
		b["E9"] = "org.name"
		b["E12"] = "ds.days_worked:total"
		b["E13"] = "ds.mandays:total"
		b["E14"] = "ds.avg_daily:total"
		b["E15"] = "ds.avg_daily:adults"
		b["E16"] = "ds.avg_daily:children"
		b["E10"] = "loc.manager"
		b["E17"] = "ds.wages_cash:total"
		b["E18"] = "ds.wages_kind:total"
		b["D21"], b["E21"] = "ds.fines_count:total", "ds.fines_amount:total"
		b["D22"], b["E22"] = "ds.damages_count:total", "ds.damages_amount:total"
	case "C-L-BONUS-D":
		b["A4"] = "period.end_date"
		b["E7"] = "loc.name_address"
		b["E8"] = "loc.nature_of_work"
		b["E9"] = "org.name"
		b["E10"] = "bonus.employees"
		b["E11"] = "bonus.benefited"
		t["T14"] = []string{"bonus.payable", "", "bonus.percentage", "bonus.paid", "bonus.dates", "bonus.all_paid", ""}
	case "MH-SE-R":
		b["A5"] = "period.year"
		b["E8"] = "loc.name"
		b["E9"] = "org.name"
		b["E10"] = "loc.manager"
		for i, f := range []string{"permanent", "contractor", "temporary", "", "apprentice"} {
			if f == "" {
				continue
			}
			row := strconv.Itoa(13 + i)
			b["D"+row], b["E"+row] = "ds.headcount:"+f+":men", "ds.headcount:"+f+":women"
		}
		b["D18"], b["E18"] = "ds.headcount:men", "ds.headcount:women"
		b["E20"] = "loc.nature_of_work"
		b["E21"] = "loc.reg:se"
		b["E27"] = "ds.headcount:women"
		b["C56"] = "loc.city"
	case "C-OSH-XVII", "C-SS-XXIII":
		// The two templates place the same items one row apart (Part A
		// starts at row 16 in OSH XVII, row 17 in SS XXIII), so every other
		// field is bound by its label in wbAnnualReturnLabels.
		b["A5"] = "period.year"
	case "C-OSH-XVIII":
		b["H7"] = "loc.contractor"
		b["H8"] = "loc.principal_employer"
		b["H9"] = "loc.reg:lin"
		b["H10"] = "loc.reg:clra_licence"
		b["H11"] = "loc.contract_work"
		for i := 0; i < 6; i++ {
			row := strconv.Itoa(14 + i)
			p := "month:" + strconv.Itoa(i) + ":"
			b["C"+row] = p + "headcount"
			b["D"+row] = p + "wages"
			b["E"+row] = p + "earn:ot_wages"
			b["F"+row] = p + "earn:bonus"
			b["J"+row] = p + "paid_by_7th"
		}
	case "C-SS-XXVI":
		b["D9"] = "org.name_address"
		b["D12"] = "loc.name"
		b["D18"] = "loc.nature_of_work"
		b["D19"] = "loc.reg:lin"
	}
	return b, t
}

// ---------- data for a draft ----------

func (s *Server) wbPickDataset(orgID, locationID string, months []string) (*workforce.Dataset, error) {
	list, err := s.repo.ListDatasets(orgID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	in := map[string]bool{}
	for _, m := range months {
		in[m] = true
	}
	best, bestN := -1, 0
	for i := len(list) - 1; i >= 0; i-- {
		n := 0
		for _, m := range list[i].Months {
			if m.LocationID == locationID && in[m.Period] {
				n++
			}
		}
		if n > bestN {
			best, bestN = i, n
		}
	}
	if best < 0 {
		// No month record in the period (an annual return whose register
		// entries sit in a later month, e.g. bonus paid after the year):
		// the newest dataset holding the location.
		for i := len(list) - 1; i >= 0 && best < 0; i-- {
			for _, m := range list[i].Months {
				if m.LocationID == locationID {
					best = i
					break
				}
			}
		}
		if best < 0 {
			return nil, nil
		}
	}
	ds := list[best]
	return &ds, nil
}

func (s *Server) wbLoadData(orgID string, f wbForm, locationID, period string) (*wbData, error) {
	org, err := s.repo.Org(orgID)
	if err != nil {
		return nil, err
	}
	loc, err := s.repo.Location(orgID, locationID)
	if err != nil {
		return nil, err
	}
	d := &wbData{org: org, loc: loc, months: wbMonths(f, period), end: wbPeriodEnd(period), emps: map[string]workforce.Employee{}}
	ds, err := s.wbPickDataset(orgID, locationID, d.months)
	if err != nil {
		return nil, err
	}
	d.ds = ds
	if ds != nil {
		for _, e := range ds.Employees {
			d.emps[e.Code] = e
		}
		in := map[string]bool{}
		for _, m := range d.months {
			in[m] = true
		}
		for _, m := range ds.Months {
			if m.LocationID == loc.ID && in[m.Period] {
				d.records = append(d.records, m)
			}
		}
	}
	return d, nil
}

// computePrefill resolves every binding of the form.
func wbComputePrefill(f wbForm, d *wbData) (map[string]wbPrefill, map[string]string, map[string][]string) {
	fb, tb := wbBindings(f.ID)
	if f.ID == "C-OSH-XVII" || f.ID == "C-SS-XXIII" {
		wbAnnualReturnLabels(f, fb)
		wbEmploymentMatrix(f, fb)
	}
	pre := map[string]wbPrefill{}
	why := map[string]string{}
	for _, fl := range f.Fields {
		key, ok := fb[fl.ID]
		if !ok {
			continue
		}
		if r := d.binding(key); r.ok {
			pre[fl.ID] = wbPrefill{Value: r.value, Source: r.source}
		} else {
			why[fl.ID] = r.missing
		}
	}
	rows := map[string][]string{}
	for tid, keys := range tb {
		row := make([]string, len(keys))
		any := false
		for i, k := range keys {
			if k == "" {
				continue
			}
			if r := d.binding(k); r.ok {
				row[i], any = r.value, true
			}
		}
		if any {
			rows[tid] = row
		}
	}
	return pre, why, rows
}

// ---------- validation ----------

var (
	wbNumberRe = regexp.MustCompile(`^\d{1,13}(\.\d{1,2})?$`)
	wbDateRe   = regexp.MustCompile(`^(\d{2})[-/](\d{2})[-/](\d{4})$`)
	wbYearRe   = regexp.MustCompile(`^(19|20)\d{2}$`)
	wbYesNoRe  = regexp.MustCompile(`(?i)^(yes|no|n\.?a\.?)\b`)
)

type wbIssue struct {
	Field    string `json:"field"`
	Table    string `json:"table,omitempty"`
	Row      int    `json:"row,omitempty"`
	Label    string `json:"label"`
	Section  string `json:"section,omitempty"`
	Message  string `json:"message"`
	Guidance string `json:"guidance,omitempty"`
}

func wbCheckValue(kind, v string) string {
	if utf8.RuneCountInString(v) > 500 {
		return "At most 500 characters."
	}
	for _, r := range v {
		if r < 0x20 && r != '\n' {
			return "Remove control characters."
		}
	}
	switch kind {
	case "number":
		if !wbNumberRe.MatchString(v) {
			return "Enter a number (digits, up to 2 decimals, no commas)."
		}
	case "date":
		m := wbDateRe.FindStringSubmatch(v)
		if m == nil {
			return "Enter a date as DD-MM-YYYY."
		}
		if _, err := time.Parse("02-01-2006", m[1]+"-"+m[2]+"-"+m[3]); err != nil {
			return "That date does not exist."
		}
	case "year":
		if !wbYearRe.MatchString(v) {
			return "Enter the year as YYYY."
		}
	case "yesno":
		if !wbYesNoRe.MatchString(v) {
			return "Start with Yes, No or N.A.; add details after it if the line asks for them."
		}
	}
	return ""
}

type wbValidation struct {
	Complete bool      `json:"complete"`
	Missing  []wbIssue `json:"missing"`
	Errors   []wbIssue `json:"errors"`
	Filled   int       `json:"filled"`
	Required int       `json:"required"`
}

func wbValidate(f wbForm, values map[string]string, tables map[string][][]string, why map[string]string) wbValidation {
	v := wbValidation{Missing: []wbIssue{}, Errors: []wbIssue{}}
	byID := map[string]wbField{}
	for _, fl := range f.Fields {
		byID[fl.ID] = fl
		val := strings.TrimSpace(values[fl.ID])
		if fl.Required {
			v.Required++
		}
		if val == "" {
			if fl.Required {
				g := "Not in your data: enter it from your records."
				if w := why[fl.ID]; w != "" {
					g = "Not prefilled: " + w + ". Enter it from your records."
				}
				v.Missing = append(v.Missing, wbIssue{Field: fl.ID, Label: fl.Label, Section: fl.Section, Message: "Required", Guidance: g})
			}
			continue
		}
		if fl.Required {
			v.Filled++
		}
		if msg := wbCheckValue(fl.Kind, val); msg != "" {
			v.Errors = append(v.Errors, wbIssue{Field: fl.ID, Label: fl.Label, Section: fl.Section, Message: msg})
		}
	}
	for _, c := range f.Checks {
		if c.Kind != "sum" {
			continue
		}
		tot, ok := wbParseRat(values[c.Total])
		if !ok {
			continue
		}
		// A maximum or an average on any day is not the sum of its parts.
		if l := strings.ToLower(byID[c.Total].Label); strings.Contains(l, "maximum") || strings.Contains(l, "average") {
			continue
		}
		sum := new(big.Rat)
		complete := true
		for _, p := range c.Parts {
			x, ok := wbParseRat(values[p])
			if !ok {
				complete = false
				break
			}
			sum.Add(sum, x)
		}
		if complete && sum.Cmp(tot) != 0 {
			fl := byID[c.Total]
			v.Errors = append(v.Errors, wbIssue{Field: c.Total, Label: fl.Label, Section: fl.Section,
				Message: fmt.Sprintf("Total %s does not equal the sum of its parts (%s).", values[c.Total], wbRatStr(sum, 2))})
		}
	}
	for _, t := range f.Tables {
		rows := tables[t.ID]
		for i, row := range rows {
			blank := true
			for _, x := range row {
				if strings.TrimSpace(x) != "" {
					blank = false
				}
			}
			if blank {
				continue
			}
			for j, c := range t.Columns {
				x := ""
				if j < len(row) {
					x = strings.TrimSpace(row[j])
				}
				if x == "" {
					if c.Required && t.OptionalReason == "" {
						v.Missing = append(v.Missing, wbIssue{Table: t.ID, Row: i + 1, Field: c.Letter, Label: c.Label, Section: t.Title, Message: "Required in each row", Guidance: "Fill this column or remove the row."})
					}
					continue
				}
				if c.Kind != "serial" {
					if msg := wbCheckValue(c.Kind, x); msg != "" {
						v.Errors = append(v.Errors, wbIssue{Table: t.ID, Row: i + 1, Field: c.Letter, Label: c.Label, Section: t.Title, Message: msg})
					}
				}
			}
		}
	}
	if f.ID == "C-L-BONUS-D" && len(wbNonBlankRows(tables["T14"])) == 0 {
		v.Missing = append(v.Missing, wbIssue{Table: "T14", Field: "T14", Label: "Bonus paid (columns 1–7)", Message: "Enter at least one row", Guidance: "Form D needs the bonus payable, percentage, amount paid and payment date."})
	}
	v.Complete = len(v.Missing) == 0 && len(v.Errors) == 0
	return v
}

func wbNonBlankRows(rows [][]string) [][]string {
	var out [][]string
	for _, r := range rows {
		for _, x := range r {
			if strings.TrimSpace(x) != "" {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// ---------- views ----------

func wbValuesHash(values map[string]string, tables map[string][][]string) string {
	b, _ := json.Marshal(struct {
		V map[string]string
		T map[string][][]string
	}{values, tables})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// current is the draft's latest values: the last saved version, else the prefill.
func (d WorkbenchDraft) wbCurrent() (map[string]string, map[string][][]string, int) {
	if n := len(d.Versions); n > 0 {
		v := d.Versions[n-1]
		return v.Values, v.Tables, v.N
	}
	vals := map[string]string{}
	for k, v := range d.Prefill {
		if !strings.HasPrefix(k, "table:") {
			vals[k] = v
		}
	}
	tables := map[string][][]string{}
	for k, v := range d.Prefill {
		if strings.HasPrefix(k, "table:") {
			var row []string
			_ = json.Unmarshal([]byte(v), &row)
			tables[strings.TrimPrefix(k, "table:")] = [][]string{row}
		}
	}
	return vals, tables, 0
}

func (s *Server) wbDraftView(a *authCtx, f wbForm, d WorkbenchDraft) (map[string]any, error) {
	data, err := s.wbLoadData(d.OrgID, f, d.LocationID, d.Period)
	if err != nil {
		return nil, err
	}
	pre, why, _ := wbComputePrefill(f, data)
	values, tables, n := d.wbCurrent()
	if values == nil {
		values = map[string]string{}
	}
	if tables == nil {
		tables = map[string][][]string{}
	}
	val := wbValidate(f, values, tables, why)
	prefillView := map[string]any{}
	for id, p := range pre {
		prefillView[id] = p
	}
	edited := []string{}
	for id, v := range values {
		if p, ok := d.Prefill[id]; ok && p != v {
			edited = append(edited, id)
		} else if !ok && v != "" {
			edited = append(edited, id)
		}
	}
	sort.Strings(edited)
	// Stale: the data the prefill came from changed (another dataset now
	// holds the period, or a value it gave differs).
	stale := []string{}
	for id, p := range pre {
		if old, ok := d.Prefill[id]; ok && old != p.Value {
			stale = append(stale, id)
		}
	}
	sort.Strings(stale)
	dsID := ""
	if data.ds != nil {
		dsID = data.ds.ID
	}
	versions := []map[string]any{}
	for i := len(d.Versions) - 1; i >= 0; i-- {
		x := d.Versions[i]
		versions = append(versions, map[string]any{"n": x.N, "saved_at": x.SavedAt, "saved_by": x.SavedName, "note": x.Note, "hash": x.Hash, "edited": len(x.Edited)})
	}
	gens := []map[string]any{}
	for i := len(d.Generations) - 1; i >= 0; i-- {
		g := d.Generations[i]
		gens = append(gens, map[string]any{"id": g.ID, "version": g.Version, "name": g.Name, "sha256": g.SHA256, "size": g.Size, "created_at": g.CreatedAt,
			"template_sha256": g.Template, "download_url": apiPrefix + "/workbench/drafts/" + d.ID + "/files/" + g.ID})
	}
	why2 := map[string]string{}
	for k, v := range why {
		why2[k] = v
	}
	// Fields Records has no data for at all: entered by hand, and marked so.
	hand := []string{}
	for _, fl := range f.Fields {
		if _, ok := pre[fl.ID]; !ok && why[fl.ID] == "" {
			hand = append(hand, fl.ID)
		}
	}
	return map[string]any{
		"id": d.ID, "form_id": f.ID, "form": wbFormSummary(f), "fields": f.Fields, "tables": f.Tables, "checks": f.Checks, "notes": f.Notes,
		"location_id": d.LocationID, "location_name": data.loc.Name, "state": data.loc.State, "period": d.Period, "period_label": wbPeriodLabel(f, d.Period),
		"months": data.months, "return_id": d.ReturnID,
		"values": values, "table_rows": tables, "version": n, "prefill": prefillView, "not_prefilled": why2, "hand_entered": hand, "edited": edited,
		"dataset": map[string]any{"id": dsID, "name": data.dsName(), "records": len(data.records)},
		"stale":   len(stale) > 0 || (d.PrefillFrom != "" && d.PrefillFrom != dsID), "stale_fields": stale,
		"validation": val, "versions": versions, "generations": gens,
		"can":   map[string]bool{"write": a.can("return.write"), "generate": a.can("output.create")},
		"label": workbenchLabel, "created_at": d.CreatedAt, "updated_at": d.UpdatedAt, "reference": s.wbReferenceFor(f.ID),
	}, nil
}

func wbFormSummary(f wbForm) map[string]any {
	req := 0
	for _, x := range f.Fields {
		if x.Required {
			req++
		}
	}
	return map[string]any{"id": f.ID, "form": f.Form, "title": f.Title, "frequency": f.Frequency, "filed_by": f.FiledBy, "pack_row": f.PackRow,
		"reference": f.Reference, "applicable": f.Applicable, "due": f.Due, "mode": f.Mode, "status": f.Status, "supported": f.Supported,
		"unsupported_reason": f.UnsupportedReason, "fields": len(f.Fields), "required": req, "tables": len(f.Tables),
		"calendar_year": wbCalendarYearForm(f)}
}

// ---------- handlers ----------

func (s *Server) handleWBWorkbenchForms(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	_, forms, order, e := s.wbEngine()
	if e != nil {
		return e
	}
	items := []map[string]any{}
	for _, id := range order {
		items = append(items, wbFormSummary(forms[id]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "label": workbenchLabel,
		"note": "Field labels are copied from the owner's templates (Karma Returns Pack). Generated files are prepared from your data for you to check, sign and file; Records does not file returns."})
	return nil
}

func (s *Server) handleWBListDrafts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	_, forms, _, e := s.wbEngine()
	if e != nil {
		return e
	}
	list, err := s.repo.ListDrafts(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	q := r.URL.Query()
	names := map[string]string{}
	if locs, err := s.repo.ListLocations(a.Org.ID); err == nil {
		for _, l := range locs {
			names[l.ID] = l.Name
		}
	}
	items := []map[string]any{}
	for _, d := range list {
		if !a.inScope(d.LocationID) {
			continue
		}
		if (q.Get("form") != "" && d.FormID != q.Get("form")) || (q.Get("location_id") != "" && d.LocationID != q.Get("location_id")) || (q.Get("period") != "" && d.Period != q.Get("period")) {
			continue
		}
		f := forms[d.FormID]
		_, _, n := d.wbCurrent()
		items = append(items, map[string]any{"id": d.ID, "form_id": d.FormID, "form": f.Form, "title": f.Title, "location_id": d.LocationID,
			"location_name": names[d.LocationID], "period": d.Period, "period_label": wbPeriodLabel(f, d.Period), "version": n,
			"generated": len(d.Generations) > 0, "updated_at": d.UpdatedAt})
	}
	from, to, next, pe := svcPage(r, len(items))
	if pe != nil {
		return pe
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items[from:to], "next_cursor": next, "total": len(items)})
	return nil
}

// POST /workbench/drafts {form_id, location_id, period, return_id}: opens the
// draft for that return, creating it (prefilled) when there is none.
func (s *Server) handleWBOpenDraft(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	_, forms, _, e := s.wbEngine()
	if e != nil {
		return e
	}
	var in struct {
		FormID     string `json:"form_id"`
		LocationID string `json:"location_id"`
		Period     string `json:"period"`
		ReturnID   string `json:"return_id"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	f, ok := forms[in.FormID]
	fields := map[string]string{}
	if !ok {
		fields["form_id"] = "Choose a return form."
	} else if !f.Supported {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "format_not_supported", Msg: f.UnsupportedReason}
	}
	if ok {
		if msg := checkWBPeriod(f, in.Period); msg != "" {
			fields["period"] = msg
		}
	}
	if _, err := s.repo.Location(a.Org.ID, in.LocationID); err != nil || !a.inScope(in.LocationID) {
		fields["location_id"] = "Choose one of your locations."
	}
	if in.ReturnID != "" && (!strings.HasPrefix(in.ReturnID, "ret_") || len(in.ReturnID) != 24 || !isLowerHex(in.ReturnID[4:])) {
		fields["return_id"] = "Unknown return."
	}
	if len(fields) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": fields}}
	}
	data, err := s.wbLoadData(a.Org.ID, f, in.LocationID, in.Period)
	if err != nil {
		return repoErr(err)
	}
	pre, _, rows := wbComputePrefill(f, data)
	now := s.now()
	d := WorkbenchDraft{ID: newID("wbd_"), OrgID: a.Org.ID, FormID: f.ID, LocationID: in.LocationID, Period: in.Period, ReturnID: in.ReturnID,
		Prefill: map[string]string{}, PrefillAt: now, CreatedBy: a.User.ID, CreatedAt: now, UpdatedAt: now, Versions: []WorkbenchVersion{}, Generations: []WorkbenchGeneration{}}
	for id, p := range pre {
		d.Prefill[id] = p.Value
	}
	for tid, row := range rows {
		b, _ := json.Marshal(row)
		d.Prefill["table:"+tid] = string(b)
	}
	if data.ds != nil {
		d.PrefillFrom = data.ds.ID
	}
	status := http.StatusCreated
	got, err := s.repo.PutDraft(d)
	if errors.Is(err, ErrConflict) {
		status = http.StatusOK
	} else if err != nil {
		return repoErr(err)
	}
	v, err := s.wbDraftView(a, f, got)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, status, v)
	return nil
}

func (s *Server) wbScopedDraft(a *authCtx, id string) (WorkbenchDraft, wbForm, workbenchEngine, *apiError) {
	eng, forms, _, e := s.wbEngine()
	if e != nil {
		return WorkbenchDraft{}, wbForm{}, nil, e
	}
	d, err := s.repo.Draft(a.Org.ID, id)
	if err != nil || !a.inScope(d.LocationID) {
		return WorkbenchDraft{}, wbForm{}, nil, errNotFoundAPI
	}
	f, ok := forms[d.FormID]
	if !ok {
		return WorkbenchDraft{}, wbForm{}, nil, errf(http.StatusGone, "form_retired", "this return form is no longer in the workbench")
	}
	return d, f, eng, nil
}

func (s *Server) handleWBGetDraft(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	v, err := s.wbDraftView(a, f, d)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) handleWBDraftVersion(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, _, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	n, err := strconv.Atoi(p["n"])
	if err != nil || n < 1 || n > len(d.Versions) {
		return errNotFoundAPI
	}
	v := d.Versions[n-1]
	writeJSON(w, http.StatusOK, map[string]any{"n": v.N, "saved_at": v.SavedAt, "saved_by": v.SavedName, "note": v.Note, "values": v.Values, "table_rows": v.Tables, "hash": v.Hash, "edited": v.Edited})
	return nil
}

const maxDraftVersions = 100

// PUT /workbench/drafts/{id} {values, table_rows, base_version, note}
func (s *Server) handleWBSaveDraft(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	var in struct {
		Values      map[string]string     `json:"values"`
		TableRows   map[string][][]string `json:"table_rows"`
		BaseVersion int                   `json:"base_version"`
		Note        string                `json:"note"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	note, ok := cleanText(in.Note, 200)
	if !ok {
		return errf(http.StatusUnprocessableEntity, "validation_failed", "a version note is at most 200 characters on one line")
	}
	known := map[string]bool{}
	for _, fl := range f.Fields {
		known[fl.ID] = true
	}
	values := map[string]string{}
	for k, v := range in.Values {
		if !known[k] {
			for _, t := range f.Tables {
				if t.ID == k { // a table's rows go in table_rows, not values
					return errf(http.StatusUnprocessableEntity, "unknown_field", "%q is a table of %s, not a field: send its rows in table_rows", k, f.ID)
				}
			}
			return errf(http.StatusUnprocessableEntity, "unknown_field", "%q is not a field of %s", k, f.ID)
		}
		v = strings.TrimSpace(v)
		if utf8.RuneCountInString(v) > 500 {
			return errf(http.StatusUnprocessableEntity, "too_long", "%s: at most 500 characters", k)
		}
		if v != "" {
			values[k] = v
		}
	}
	tables := map[string][][]string{}
	for _, t := range f.Tables {
		rows := wbNonBlankRows(in.TableRows[t.ID])
		if len(rows) > 200 {
			return errf(http.StatusUnprocessableEntity, "too_many_rows", "%s: at most 200 rows", t.ID)
		}
		for i := range rows {
			if len(rows[i]) > len(t.Columns) {
				rows[i] = rows[i][:len(t.Columns)]
			}
			for j := range rows[i] {
				rows[i][j] = strings.TrimSpace(rows[i][j])
				if utf8.RuneCountInString(rows[i][j]) > 500 {
					return errf(http.StatusUnprocessableEntity, "too_long", "%s row %d: at most 500 characters per cell", t.ID, i+1)
				}
			}
		}
		if len(rows) > 0 {
			tables[t.ID] = rows
		}
	}
	for k := range in.TableRows {
		found := false
		for _, t := range f.Tables {
			found = found || t.ID == k
		}
		if !found {
			return errf(http.StatusUnprocessableEntity, "unknown_table", "%q is not a table of %s", k, f.ID)
		}
	}
	hash := wbValuesHash(values, tables)
	var edited []string
	for k, v := range values {
		if d.Prefill[k] != v {
			edited = append(edited, k)
		}
	}
	sort.Strings(edited)
	unchanged := false
	out, err := s.repo.UpdateDraft(a.Org.ID, d.ID, func(x *WorkbenchDraft) error {
		if len(x.Versions) != in.BaseVersion {
			return &apiError{Status: http.StatusConflict, Code: "version_conflict", Msg: fmt.Sprintf("version %d was saved meanwhile; reload to see it before saving", len(x.Versions)),
				Extra: map[string]any{"latest_version": len(x.Versions)}}
		}
		if n := len(x.Versions); n > 0 && x.Versions[n-1].Hash == hash {
			unchanged = true
			return nil
		}
		if len(x.Versions) >= maxDraftVersions {
			return errf(http.StatusConflict, "too_many_versions", "this draft has %d versions; start a new draft for the next period", maxDraftVersions)
		}
		x.Versions = append(x.Versions, WorkbenchVersion{N: len(x.Versions) + 1, SavedAt: s.now(), SavedBy: a.User.ID, SavedName: svcDisplayName(a.User),
			Note: note, Values: values, Tables: tables, Edited: edited, Hash: hash})
		x.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	v, err := s.wbDraftView(a, f, out)
	if err != nil {
		return repoErr(err)
	}
	v["unchanged"] = unchanged
	writeJSON(w, http.StatusOK, v)
	return nil
}

// POST /workbench/drafts/{id}/prefill: takes the current workspace data as
// the new prefill. Fields the user changed keep the user's value; the others
// take the new data, saved as a new version.
func (s *Server) handleWBRefreshPrefill(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	data, err := s.wbLoadData(a.Org.ID, f, d.LocationID, d.Period)
	if err != nil {
		return repoErr(err)
	}
	pre, _, rows := wbComputePrefill(f, data)
	out, err := s.repo.UpdateDraft(a.Org.ID, d.ID, func(x *WorkbenchDraft) error {
		values, tables, _ := x.wbCurrent()
		nv := map[string]string{}
		for k, v := range values {
			nv[k] = v
		}
		changed := 0
		for id, pv := range pre {
			old, had := x.Prefill[id]
			userEdited := had && values[id] != old || !had && values[id] != ""
			if !userEdited && values[id] != pv.Value {
				nv[id] = pv.Value
				changed++
			}
		}
		for id, old := range x.Prefill {
			if strings.HasPrefix(id, "table:") {
				continue
			}
			if _, still := pre[id]; !still && values[id] == old {
				delete(nv, id)
				changed++
			}
		}
		x.Prefill = map[string]string{}
		for id, pv := range pre {
			x.Prefill[id] = pv.Value
		}
		for tid, row := range rows {
			b, _ := json.Marshal(row)
			x.Prefill["table:"+tid] = string(b)
		}
		x.PrefillAt = s.now()
		x.PrefillFrom = ""
		if data.ds != nil {
			x.PrefillFrom = data.ds.ID
		}
		if len(x.Versions) > 0 && changed > 0 {
			if len(x.Versions) >= maxDraftVersions {
				return errf(http.StatusConflict, "too_many_versions", "this draft has %d versions", maxDraftVersions)
			}
			x.Versions = append(x.Versions, WorkbenchVersion{N: len(x.Versions) + 1, SavedAt: s.now(), SavedBy: a.User.ID, SavedName: svcDisplayName(a.User),
				Note: fmt.Sprintf("Refreshed %d prefilled fields from the data", changed), Values: nv, Tables: tables, Hash: wbValuesHash(nv, tables)})
		}
		x.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	v, err := s.wbDraftView(a, f, out)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

var wbFileNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (s *Server) wbFilePath(orgID, draftID, genID string) (string, error) {
	// The Karma desk org has a fixed id (validOrgID); draft and file ids are generated.
	if !validOrgID(orgID) {
		return "", fmt.Errorf("platform: invalid workbench artefact id %q", orgID)
	}
	for _, id := range []string{draftID, genID} {
		if !validID(id) {
			return "", fmt.Errorf("platform: invalid workbench artefact id %q", id)
		}
	}
	return filepath.Join(filepath.Clean(s.cfg.DataDir), "workbench", orgID, draftID, genID+".xlsx"), nil
}

// POST /workbench/drafts/{id}/generate {version}: fills the owner's template
// with a saved version. Blocked while a required field is missing or invalid.
func (s *Server) handleWBGenerateDraft(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, eng, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	if len(d.Versions) == 0 {
		return errf(http.StatusConflict, "not_saved", "save the return first: a file is generated from a saved version")
	}
	ver := d.Versions[len(d.Versions)-1]
	data, err := s.wbLoadData(a.Org.ID, f, d.LocationID, d.Period)
	if err != nil {
		return repoErr(err)
	}
	_, why, _ := wbComputePrefill(f, data)
	val := wbValidate(f, ver.Values, ver.Tables, why)
	if !val.Complete {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "incomplete", Msg: fmt.Sprintf("%d required fields are missing and %d values need correcting", len(val.Missing), len(val.Errors)),
			Extra: map[string]any{"validation": val}}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	out, tsha, err := eng.FillWorkbench(ctx, f.ID, ver.Values, ver.Tables, s.now())
	if err != nil {
		return errf(http.StatusInternalServerError, "generation_failed", "the return could not be generated: %s", truncate(err.Error(), 300))
	}
	gen := WorkbenchGeneration{ID: newID("wbg_"), Version: ver.N, SHA256: sha256Hex(out), Size: len(out), CreatedAt: s.now(), CreatedBy: a.User.ID, Template: tsha}
	gen.Name = wbFileNameRe.ReplaceAllString(fmt.Sprintf("%s_%s_%s_v%d.xlsx", f.ID, strings.ReplaceAll(data.loc.Name, " ", "-"), d.Period, ver.N), "")
	path, err := s.wbFilePath(a.Org.ID, d.ID, gen.ID)
	if err != nil {
		return storageErr(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return storageErr(err)
	}
	if err := writeFileAtomic(path, out); err != nil {
		return storageErr(err)
	}
	got, err := s.repo.UpdateDraft(a.Org.ID, d.ID, func(x *WorkbenchDraft) error {
		if len(x.Generations) >= 50 {
			x.Generations = x.Generations[1:]
		}
		x.Generations = append(x.Generations, gen)
		x.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return svcAPIErr(err)
	}
	v, err := s.wbDraftView(a, f, got)
	if err != nil {
		return repoErr(err)
	}
	v["generated"] = map[string]any{"id": gen.ID, "name": gen.Name, "sha256": gen.SHA256, "version": gen.Version,
		"download_url": apiPrefix + "/workbench/drafts/" + d.ID + "/files/" + gen.ID}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// GET /workbench/drafts/{id}/files/{gen}: charged like a return file, once per generation.
func (s *Server) handleWBDraftFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, _, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	var gen *WorkbenchGeneration
	for i := range d.Generations {
		if d.Generations[i].ID == p["gen"] {
			gen = &d.Generations[i]
		}
	}
	if gen == nil {
		return errNotFoundAPI
	}
	path, err := s.wbFilePath(a.Org.ID, d.ID, gen.ID)
	if err != nil {
		return errNotFoundAPI
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return errNotFoundAPI
	}
	if sha256Hex(data) != gen.SHA256 {
		return errf(http.StatusInternalServerError, "integrity", "stored return file failed its integrity check")
	}
	if e := s.requireApprovedWorkbenchDownload(a, d); e != nil { // item 3: downloads gated on approval
		return e
	}
	if e := s.chargeDownload(a, gen.ID); e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, gen.Name))
	w.Header().Set("X-Content-SHA256", gen.SHA256)
	w.Header().Set("X-Records-Note", workbenchLabel)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

func (s *Server) registerWorkbenchRoutes() {
	rt := s.router
	rt.addCap("GET", "/workbench/forms", "return.read", s.handleWBWorkbenchForms)
	rt.addCap("GET", "/workbench/reference", "return.read", s.handleWBReference)
	rt.addCap("GET", "/workbench/drafts", "return.read", s.handleWBListDrafts)
	rt.addCap("POST", "/workbench/drafts", "return.write", s.handleWBOpenDraft)
	rt.addCap("GET", "/workbench/drafts/{id}", "return.read", s.handleWBGetDraft)
	rt.addCap("PUT", "/workbench/drafts/{id}", "return.write", s.handleWBSaveDraft)
	rt.addCap("GET", "/workbench/drafts/{id}/versions/{n}", "return.read", s.handleWBDraftVersion)
	rt.addCap("POST", "/workbench/drafts/{id}/prefill", "return.write", s.handleWBRefreshPrefill)
	rt.addCap("POST", "/workbench/drafts/{id}/generate", "output.create", s.handleWBGenerateDraft)
	rt.addCap("GET", "/workbench/drafts/{id}/files/{gen}", "output.read", s.handleWBDraftFile)
}

// wbEmploymentMatrix binds Part C "Employment" of the Labour Code annual
// return (OSH Form XVII / SS Form XXIII): rows (i) maximum employed on any
// day, (ii) average employed, (iii) maximum inter-State migrant workers and
// (iv) fixed-term employees engaged, each split by directly employed /
// through contractor, skill category and M / F / T, with grand totals. The
// cells are read from the form's field labels, so a template change that
// moves them cannot bind a wrong cell.
func wbEmploymentMatrix(f wbForm, b map[string]string) {
	rows := []struct{ prefix, metric, filter string }{
		{"(i) Maximum No. of employees employed in the establishment in any day during the year — ", "max_daily", ""},
		{"(ii) Average No. of employees employed in the establishment during the year (No. to be indicated) — ", "avg_daily", ""},
		{"(iii) Maximum number of Migrant Worker during the year (Section 59 of OSH&WC Code) — ", "max_daily", "migrant"},
		{"(iv) Number of fixed term employee engaged — ", "headcount", "fixed_term"},
	}
	engage := map[string]string{"Directly employed": "direct", "Employed through Contractor": "contractor"}
	skill := map[string]string{"Highly Skilled": "highly_skilled", "Skilled": "skilled", "Semi-Skilled": "semi_skilled", "Un-Skilled": "unskilled"}
	gender := map[string]string{"M": "men", "F": "women", "T": "total"}
	for _, fl := range f.Fields {
		for _, r := range rows {
			rest, ok := strings.CutPrefix(fl.Label, r.prefix)
			if !ok {
				continue
			}
			col, g, ok := strings.Cut(rest, " / ")
			grp := gender[g]
			if !ok || grp == "" {
				continue
			}
			var parts []string
			if r.filter != "" {
				parts = append(parts, r.filter)
			}
			if col != "Grand Total" {
				eng, sk, ok := strings.Cut(col, " - ")
				if !ok || engage[eng] == "" || skill[sk] == "" {
					continue
				}
				parts = append(parts, engage[eng], "skill="+skill[sk])
			}
			filter := strings.Join(parts, "+")
			if filter == "" {
				b[fl.ID] = "ds." + r.metric + ":" + grp
			} else {
				b[fl.ID] = "ds." + r.metric + ":" + filter + ":" + grp
			}
		}
	}
}

// wbAnnualReturnLabels binds the identification items of the Labour Code
// annual return (OSH Form XVII / SS Form XXIII) by their printed label.
func wbAnnualReturnLabels(f wbForm, b map[string]string) {
	byLabel := map[string]string{
		"1. Labour Identification Number [EPFO, ESIC, MCA, MoLE (LIN)]":      "loc.reg:lin",
		"2. Period of the Return From - To (Period should be calendar year)": "period.from_to",
		"3. Name of the Establishment":                                       "loc.name",
		"7. Premise name":                                                    "loc.address",
		"9. District":                                                        "loc.city",
		"10. State":                                                          "loc.state",
		"11. Pin Code":                                                       "loc.pin",
		"1. Name of the principal employer:":                                 "loc.principal_employer",
		"2. Name of the establishment:":                                      "loc.name",
		"3. Registration number (LIN) of the establishment:":                 "loc.reg:lin",
		"Year:":                "period.year",
		"LIN:(Auto-Populated)": "loc.reg:lin",
		"EPF Code No. (Auto-Populated)(Editable):": "loc.reg:pf_code",
		"ESI Code No.(Auto-Populated)(Editable):":  "loc.reg:esi_code",
		// F. Industrial relations: exits in the year by the recorded reason.
		"6. Number of workers discharged/dismissed, retrenched or whose services were terminated during the year:": "annual.exits:all",
		"F. The Industrial Relations: — Dismissed":                                                                 "annual.exits:dismissed",
		"F. The Industrial Relations: — Retrenched":                                                                "annual.exits:retrenched",
		"F. The Industrial Relations: — Discharged /Terminated or Removed":                                         "annual.exits:discharged",
		"F. The Industrial Relations: — Grand Total":                                                               "annual.exits:all",
		"G. Details pertaining to maternity benefit: — No. of female employees":                                    "ds.headcount:women",
		"G. Details pertaining to maternity benefit: — No. of female employees availed maternity leave":            "annual.maternity:leave",
		"G. Details pertaining to maternity benefit: — No. of female employees paid medical bonus":                 "annual.maternity:medical_bonus",
		"H. Details of payment of bonus: — No. of employees covered under the Bonus provision":                     "annual.bonus:covered",
		"H. Details of payment of bonus: — Total amount of bonus actually paid":                                    "annual.bonus:paid",
		"H. Details of payment of bonus: — Date on which the Bonus paid":                                           "annual.bonus:dates",
		"I. Details of accidents, dangerous occurrence and notifiable diseases: — Total number of accidents by which a person injured is prevented from working for a period of 48 hours or more as per section 10 of the OSH&WC Code, 2020.": "annual.accidents",
	}
	for _, fl := range f.Fields {
		if k, ok := byLabel[strings.TrimSpace(fl.Label)]; ok {
			b[fl.ID] = k
		}
	}
}

// wbExitClass sorts a recorded reason for leaving into the return's
// industrial-relations columns. Resignation, retirement, death and any other
// reason are not counted in any of them.
func wbExitClass(reason string) string {
	r := strings.ToLower(reason)
	switch {
	case strings.Contains(r, "dismiss"):
		return "dismissed"
	case strings.Contains(r, "retrench"):
		return "retrenched"
	case strings.Contains(r, "discharg"), strings.Contains(r, "terminat"), strings.Contains(r, "removed"), strings.Contains(r, "removal"):
		return "discharged"
	}
	return ""
}

// annualBinding resolves the Labour Code annual return items computed over
// the whole return period (OSH Form XVII / SS Form XXIII sections F-I).
func (d *wbData) annualBinding(key string) wbAgg {
	if d.ds == nil {
		return wbAgg{missing: "no dataset holds this location's records"}
	}
	first, _ := time.Parse("2006-01", d.months[0])
	inPeriod := func(iso string) bool {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(iso))
		return err == nil && !t.Before(first) && !t.After(d.end)
	}
	src := func(what string) string {
		return fmt.Sprintf("From dataset “%s”, %s: %s", d.dsName(), d.monthsLabel(), what)
	}
	kind, arg, _ := strings.Cut(strings.TrimPrefix(key, "annual."), ":")
	switch kind {
	case "exits":
		// Employees of this location whose date of leaving falls in the period.
		seen := map[string]bool{}
		for _, m := range d.records {
			seen[m.EmployeeCode] = true
		}
		n, noReason := 0, 0
		for code := range seen {
			e, ok := d.emps[code]
			if !ok || !inPeriod(e.DOL) {
				continue
			}
			if strings.TrimSpace(e.TerminationReason) == "" {
				noReason++
				continue
			}
			c := wbExitClass(e.TerminationReason)
			if c != "" && (arg == "all" || arg == c) {
				n++
			}
		}
		if noReason > 0 {
			return wbAgg{missing: fmt.Sprintf("reason for leaving not recorded for %d employees who left in the period", noReason)}
		}
		what := map[string]string{"all": "dismissed, retrenched, discharged or terminated", "dismissed": "dismissed", "retrenched": "retrenched", "discharged": "discharged, terminated or removed"}[arg]
		return wbAgg{ok: true, value: strconv.Itoa(n), source: src("employees who left in the period with the reason for leaving recorded as " + what + " (resignation, retirement and death are not counted)")}
	case "maternity":
		got := map[string]bool{}
		for _, m := range d.records {
			if e, ok := d.emps[m.EmployeeCode]; !ok || e.Gender != "F" {
				continue
			}
			switch arg {
			case "leave":
				ml := false
				for _, c := range m.Attendance {
					if c == "ML" {
						ml = true
					}
				}
				if v, ok := wbParseRat(m.LeaveDays["ML"]); ok && v.Sign() > 0 {
					ml = true
				}
				if mc := m.Maternity; mc != nil && (strings.TrimSpace(mc.AdvanceAmount) != "" || strings.TrimSpace(mc.SubsequentAmount) != "") {
					ml = true
				}
				if ml {
					got[m.EmployeeCode] = true
				}
			case "medical_bonus":
				if mc := m.Maternity; mc != nil {
					if v, ok := wbParseRat(mc.BonusAmount); ok && v.Sign() > 0 {
						got[m.EmployeeCode] = true
					}
				}
			}
		}
		what := map[string]string{"leave": "women with maternity leave (ML day marks or days) or a maternity benefit payment", "medical_bonus": "women paid a medical bonus (maternity register)"}[arg]
		return wbAgg{ok: true, value: strconv.Itoa(len(got)), source: src("number of " + what)}
	case "bonus":
		// Bonus register entries of this location paid within the period
		// (any accounting year), read from every month record of the dataset.
		paid := new(big.Rat)
		covered := map[string]bool{}
		dates := map[string]bool{}
		for _, m := range d.ds.Months {
			b := m.Bonus
			if m.LocationID != d.loc.ID || b == nil || b.Eligible != "Y" || !inPeriod(b.PaymentDate) {
				continue
			}
			covered[m.EmployeeCode] = true
			dates[wbDMY(b.PaymentDate)] = true
			for _, x := range []string{b.PujaInterimPaid, b.NetPayable} {
				if v, ok := wbParseRat(x); ok {
					paid.Add(paid, v)
				}
			}
		}
		if len(covered) == 0 {
			return wbAgg{missing: "no bonus register entry paid in the period at this location"}
		}
		s := src(fmt.Sprintf("bonus register entries paid in the period, %d eligible employees", len(covered)))
		switch arg {
		case "covered":
			return wbAgg{ok: true, value: strconv.Itoa(len(covered)), source: s}
		case "paid":
			return wbAgg{ok: true, value: wbRatStr(paid, 2), source: s + "; sum of puja/interim bonus and net amount paid"}
		case "dates":
			var ds []string
			for x := range dates {
				ds = append(ds, x)
			}
			sort.Strings(ds)
			return wbAgg{ok: true, value: strings.Join(ds, ", "), source: s}
		}
	case "contractors":
		// Distinct contractors whose workers have month records at this
		// location in the period (the worker's contractor, else the
		// location's single contractor).
		names := map[string]bool{}
		unnamed := 0
		for _, m := range d.records {
			e, ok := d.emps[m.EmployeeCode]
			if !ok || e.EngagedVia != "contractor" {
				continue
			}
			c := strings.TrimSpace(e.Contractor)
			if c == "" {
				c = strings.TrimSpace(d.loc.Contractor)
			}
			if c == "" {
				unnamed++
				continue
			}
			names[strings.ToLower(c)] = true
		}
		if unnamed > 0 {
			return wbAgg{missing: fmt.Sprintf("contractor not named on %d contract-labour month records", unnamed)}
		}
		return wbAgg{ok: true, value: strconv.Itoa(len(names)), source: src("number of distinct contractors of the contract labour with records in the period")}
	case "accidents":
		// Accidents in the period that kept the injured person from work for
		// 48 hours or more (OSH Code s.10): days absent >= 2, or a return to
		// work two or more days after the accident.
		n, unknown := 0, 0
		for _, m := range d.records {
			for _, a := range m.Accidents {
				if !inPeriod(a.Date) {
					continue
				}
				if v, ok := wbParseRat(a.DaysAbsent); ok {
					if v.Cmp(big.NewRat(2, 1)) >= 0 {
						n++
					}
					continue
				}
				at, err1 := time.Parse("2006-01-02", a.Date)
				back, err2 := time.Parse("2006-01-02", strings.TrimSpace(a.ReturnDate))
				if err1 != nil || err2 != nil {
					unknown++
					continue
				}
				if back.Sub(at) >= 48*time.Hour {
					n++
				}
			}
		}
		if unknown > 0 {
			return wbAgg{missing: fmt.Sprintf("days absent or return date not recorded for %d accidents in the period", unknown)}
		}
		return wbAgg{ok: true, value: strconv.Itoa(n), source: src("accident register entries in the period with 2 or more days absent, or a return to work 2 or more days later (fatal accidents, dangerous occurrences and notifiable diseases are entered by hand)")}
	}
	return wbAgg{missing: "unknown item " + key}
}
