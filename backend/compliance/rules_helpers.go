// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"interim-registers/workforce"
)

// WithMasters returns a copy of the engine that reads the organisation's
// validation masters (Component_Mapping_Master, Company_Policy_Master,
// MW_Rate_Master, Designation_to_MW_Map, Statutory_Rates_Master). The
// receiver is unchanged.
func (e *Engine) WithMasters(m workforce.OrgMasters) workforce.Compliance {
	cp := *e
	mm := m
	cp.masters = &mm
	return &cp
}

var _ workforce.MasterValidator = (*Engine)(nil)

// ruleCleanID reports whether an identifier has no control characters and no
// leading/trailing spaces.
func ruleCleanID(s string) bool {
	if strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ruleDec parses an optional decimal: ok=false when blank or unparseable.
func ruleDec(s string) (*big.Rat, bool) {
	v, ok, err := parseDec(strings.TrimSpace(s))
	if err != nil || !ok {
		return nil, false
	}
	return v, true
}

func ruleDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 10 { // the layout takes exactly ten characters; skip the error value
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// ruleDays returns b − a in days (a, b YYYY-MM-DD).
func ruleDays(a, b string) (int, bool) {
	ta, ok1 := ruleDate(a)
	tb, ok2 := ruleDate(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return int(tb.Sub(ta).Hours() / 24), true
}

func ruleAddDays(d string, n int) string {
	t, ok := ruleDate(d)
	if !ok {
		return ""
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// ruleAge returns completed years on date on.
func ruleAge(dob, on string) (int, bool) {
	b, ok1 := ruleDate(dob)
	o, ok2 := ruleDate(on)
	if !ok1 || !ok2 {
		return 0, false
	}
	y := o.Year() - b.Year()
	if o.Month() < b.Month() || (o.Month() == b.Month() && o.Day() < b.Day()) {
		y--
	}
	return y, true
}

// ruleServiceYears returns completed years and leftover days of service.
func ruleServiceYears(doj, dol string) (years, days int, ok bool) {
	a, ok1 := ruleDate(doj)
	b, ok2 := ruleDate(dol)
	if !ok1 || !ok2 || b.Before(a) {
		return 0, 0, false
	}
	y := b.Year() - a.Year()
	ann := a.AddDate(y, 0, 0)
	if ann.After(b) {
		y--
		ann = a.AddDate(y, 0, 0)
	}
	return y, int(b.Sub(ann).Hours() / 24), true
}

func ruleDayDate(p *prepared, d int) string { // d is 0-based
	return ruleAddDays(p.first, d)
}

var ruleTimeRe = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)\s*-\s*([01]?\d|2[0-3]):([0-5]\d)$`)

// ruleSeg is one in–out segment in minutes from midnight (out may exceed 1440 for overnight).
type ruleSeg struct{ in, out int }

// ruleParseInOut parses "HH:MM-HH:MM" or several segments separated by ';'.
func ruleParseInOut(s string) ([]ruleSeg, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	if segs, ok := ruleInOutCache.Load(s); ok {
		return segs.([]ruleSeg), true
	}
	segs, ok := ruleParseInOutSlow(s)
	if ok && ruleInOutCount.Add(1) <= ruleInOutCacheMax {
		ruleInOutCache.Store(s, segs)
	}
	return segs, ok
}

// Several rules parse the same in–out strings for every day of every
// employee; shifts repeat, so the parsed segments are shared (read-only)
// and the cache is bounded.
var (
	ruleInOutCache sync.Map
	ruleInOutCount atomic.Int64
)

const ruleInOutCacheMax = 50000

func ruleParseInOutSlow(s string) ([]ruleSeg, bool) {
	var segs []ruleSeg
	prevOut, base := -1, 0
	for _, part := range strings.Split(s, ";") {
		m := ruleTimeRe.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return nil, false
		}
		h1, _ := strconv.Atoi(m[1])
		m1, _ := strconv.Atoi(m[2])
		h2, _ := strconv.Atoi(m[3])
		m2, _ := strconv.Atoi(m[4])
		in := base + h1*60 + m1
		if prevOut >= 0 && in < prevOut {
			in += 1440
			base += 1440
		}
		out := base + h2*60 + m2
		if out <= in {
			out += 1440
			base += 1440
		}
		segs = append(segs, ruleSeg{in, out})
		prevOut = out
	}
	if ruleSpread(segs) > 24*60 {
		return nil, false
	}
	return segs, true
}

func ruleSpread(segs []ruleSeg) int { // minutes
	if len(segs) == 0 {
		return 0
	}
	return segs[len(segs)-1].out - segs[0].in
}

// ruleOverlapsNight reports whether a segment overlaps [start, end) hours (end < start = across midnight).
func ruleOverlapsNight(segs []ruleSeg, startH, endH int) bool {
	for _, s := range segs {
		for t := s.in; t < s.out; t += 15 {
			h := (t / 60) % 24
			if startH > endH {
				if h >= startH || h < endH {
					return true
				}
			} else if h >= startH && h < endH {
				return true
			}
		}
	}
	return false
}

func ruleHours(mins int) string {
	return num(quo(big.NewRat(int64(mins), 1), big.NewRat(60, 1)))
}

// ruleScopeEmps returns the employees with a month record in scope, sorted by code.
func (c *vctx) ruleScopeEmps() []*workforce.Employee {
	if c.scopeEmps != nil {
		return c.scopeEmps // per run; callers only read it
	}
	c.scopeEmps = c.ruleScopeEmpsSlow()
	return c.scopeEmps
}

func (c *vctx) ruleScopeEmpsSlow() []*workforce.Employee {
	seen := map[string]bool{}
	var out []*workforce.Employee
	for _, p := range c.recs {
		if p.emp != nil && !seen[p.emp.Code] {
			seen[p.emp.Code] = true
			out = append(out, p.emp)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Code < out[b].Code })
	return out
}

// ruleAllEmps returns every employee row of the dataset (duplicates included) at in-scope locations.
func (c *vctx) ruleAllEmps() []*workforce.Employee {
	var out []*workforce.Employee
	for i := range c.ds.Employees {
		e := &c.ds.Employees[i]
		if len(c.locs) > 0 && e.LocationID != "" && c.locs[e.LocationID] == nil {
			continue
		}
		out = append(out, e)
	}
	return out
}

// ruleActive reports whether employee e was employed at some time in period (first..last).
func ruleActive(e *workforce.Employee, first, last string) bool {
	if e.DOJ != "" && e.DOJ > last {
		return false
	}
	if e.DOL != "" && e.DOL < first {
		return false
	}
	return true
}

// ruleRecsBy groups in-scope records by employee code (sorted by period).
// The map is computed once per run: records are immutable after prepare,
// and several cross-period rules read it per employee.
func (c *vctx) ruleRecsBy() map[string][]*prepared {
	if c.recsBy != nil {
		return c.recsBy
	}
	m := map[string][]*prepared{}
	for _, p := range c.recs {
		if p.okPer {
			m[p.r.EmployeeCode] = append(m[p.r.EmployeeCode], p)
		}
	}
	for _, v := range m {
		sort.Slice(v, func(a, b int) bool { return v[a].r.Period < v[b].r.Period })
	}
	c.recsBy = m
	return m
}

func ruleSortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func ruleAttCount(att []string, codes ...string) int {
	n := 0
	for _, a := range att {
		a = strings.ToUpper(strings.TrimSpace(a))
		for _, c := range codes {
			if a == c {
				n++
			}
		}
	}
	return n
}

func ruleLeaveSum(p *prepared) *big.Rat { return sumMap(p.leave) }

// rulePct returns a × 100 / b.
func rulePct(a, b *big.Rat) *big.Rat { return quo(mul(a, mustDec("100")), b) }

// ruleParamDec looks up a rule parameter as a decimal.
func (c *vctx) ruleParamDec(r *Rule, key, jur, cat, date string) (*big.Rat, bool) {
	p, ok := c.e.rp(key, jur, cat, date)
	if !ok {
		return nil, false
	}
	c.useP(r, p)
	return mustDec(p.Value), true
}

func ruleHasType(loc *workforce.Location, types ...string) bool {
	if loc == nil {
		return false
	}
	for _, t := range loc.EstablishmentTypes {
		for _, x := range types {
			if t == x {
				return true
			}
		}
	}
	return false
}

func ruleQuarter(period string) string {
	if len(period) < 7 {
		return ""
	}
	m, _ := strconv.Atoi(period[5:7])
	return period[:4] + "-Q" + strconv.Itoa((m-1)/3+1)
}

func ruleItoa(n int) string { return strconv.Itoa(n) }
