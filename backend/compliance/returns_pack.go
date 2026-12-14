package compliance

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// The owner's returns universe and 2026 calendar (Karma Returns Pack),
// encoded by tools/returns_pack/convert_pack.py into returns_pack.v1.json.
// Every item computed from it carries the pack row as its source with status
// owner_supplied_unverified. Where a pack rule or calendar date gives the same
// due date as a researched rule (dueRules), it is recorded as a corroboration
// of that item; where it differs, both items are kept and each names the
// conflict. Nothing is chosen silently.

//go:embed returns_pack.v1.json
var returnsPackJSON []byte

type packSchedule struct {
	Label        string          `json:"label"`
	Periods      json.RawMessage `json:"periods"` // "monthly" or ["06","12"]
	OffsetMonths int             `json:"offset_months"`
	Day          int             `json:"day"` // -1 = last day of the month
	From         string          `json:"from,omitempty"`
	To           string          `json:"to,omitempty"`
	Years        []int           `json:"years,omitempty"`
	Conflict     bool            `json:"conflict,omitempty"`
	Window       string          `json:"window,omitempty"` // "due_date": applicability window read against the due date
	monthly      bool
	months       map[string]bool
}

type packStatutory struct {
	ID               string         `json:"id"`
	Row              int            `json:"row"`
	Jurisdiction     string         `json:"jurisdiction"`
	Act              string         `json:"act"`
	Return           string         `json:"return"`
	Form             string         `json:"form"`
	Frequency        string         `json:"frequency"`
	DueRule          string         `json:"due_rule"`
	DueConflict      string         `json:"due_conflict"`
	ApplicableFrom   string         `json:"applicable_from"`
	ApplicableTo     string         `json:"applicable_to"`
	Portal           string         `json:"portal"`
	FiledBy          string         `json:"filed_by"`
	Status           string         `json:"status"`
	LegalEffect      string         `json:"legal_effect"`
	Formats          string         `json:"formats"`
	OfficialSource   string         `json:"official_source"`
	PortalOnly       bool           `json:"portal_only"`
	Applies          string         `json:"applies"`
	Schedules        []packSchedule `json:"schedules"`
	NoScheduleReason string         `json:"no_schedule_reason"`
}

type packCalendar struct {
	Row      int    `json:"row"`
	DueDate  string `json:"due_date"`
	Family   string `json:"family"`
	Activity string `json:"activity"`
	Act      string `json:"act"`
	State    string `json:"state"` // "*" = all states
	Who      string `json:"who"`
	Mode     string `json:"mode"`
	Penalty  string `json:"penalty"`
	Status   string `json:"status"`
}

type packCoverage struct {
	Row          int    `json:"row"`
	Jurisdiction string `json:"jurisdiction"`
	Domain       string `json:"domain"`
	Form         string `json:"form"`
	Return       string `json:"return"`
	Frequency    string `json:"frequency"`
	DueRule      string `json:"due_rule"`
	Status       string `json:"status"`
}

type returnsPack struct {
	Version        string          `json:"version"`
	Note           string          `json:"note"`
	Workbook       string          `json:"workbook"`
	WorkbookSHA256 string          `json:"workbook_sha256"`
	Statutory      []packStatutory `json:"statutory"`
	Calendar       []packCalendar  `json:"calendar"`
	Coverage       []packCoverage  `json:"coverage"`
}

var pack = func() *returnsPack {
	var p returnsPack
	if err := json.Unmarshal(returnsPackJSON, &p); err != nil {
		panic("compliance: returns_pack.v1.json: " + err.Error())
	}
	for i := range p.Statutory {
		for j := range p.Statutory[i].Schedules {
			s := &p.Statutory[i].Schedules[j]
			var one string
			var list []string
			if json.Unmarshal(s.Periods, &one) == nil && one == "monthly" {
				s.monthly = true
			} else if json.Unmarshal(s.Periods, &list) == nil {
				s.months = map[string]bool{}
				for _, m := range list {
					s.months[m] = true
				}
			} else {
				panic("compliance: returns pack schedule periods for " + p.Statutory[i].ID)
			}
		}
	}
	canonicalCalendarActs(p.Calendar)
	return &p
}()

var packActYear = regexp.MustCompile(`\d{4}`)

// canonicalCalendarActs repairs a spreadsheet drag-fill defect in the owner's
// Calendar_2026 sheet: for a repeating activity (e.g. Telangana "Monthly PT
// Remittance/Return") the Act / Code cell was auto-incremented month by month,
// so the Act year runs 1987, 1988 … 1998 (Telangana PT, which also leaked into
// the PTEC row), "Rules 1977 … 1988" (Kerala LWF) or "Rules 1966 … 1977"
// (Haryana/Punjab LWF). Within one state and family, Act texts that differ only
// in their 4-digit numbers are the same Act, so every such row takes the Act
// text of its earliest-dated row (the value typed before the fill). Genuinely
// different Acts (different wording) are never merged.
func canonicalCalendarActs(cal []packCalendar) {
	type grp struct{ idx []int }
	groups := map[string]*grp{}
	for i, c := range cal {
		k := c.State + "\x00" + c.Family + "\x00" + packActYear.ReplaceAllString(c.Act, "#")
		g := groups[k]
		if g == nil {
			g = &grp{}
			groups[k] = g
		}
		g.idx = append(g.idx, i)
	}
	for _, g := range groups {
		if len(g.idx) < 2 {
			continue
		}
		sort.SliceStable(g.idx, func(a, b int) bool {
			ca, cb := cal[g.idx[a]], cal[g.idx[b]]
			if ca.DueDate != cb.DueDate {
				return ca.DueDate < cb.DueDate
			}
			return ca.Row < cb.Row
		})
		act := cal[g.idx[0]].Act
		for _, i := range g.idx[1:] {
			cal[i].Act = act
		}
	}
}

// Pack rows that state the same obligation as a researched rule.
var packEquivalent = map[string]string{
	"C-EPF-ECR#0": "pf_ecr", "C-ESI-MC#0": "esi", "KA-PT-RET#0": "pt_karnataka", "MH-PT-RET#0": "pt_maharashtra",
	"KA-LWF-RET#0": "lwf_karnataka", "MH-LWF-RET#0": "lwf_maharashtra",
}

// Calendar activities that are instances of a researched rule.
func calendarRule(c packCalendar, state string) string {
	switch {
	case c.Family == "PF" && c.Activity == "PF Remittance":
		return "pf_ecr"
	case c.Family == "ESI" && c.Activity == "ESIC Remittance":
		return "esi"
	case c.Family == "PT" && c.Activity == "Monthly PT Remittance/Return" && state == "Karnataka":
		return "pt_karnataka"
	case c.Family == "PT" && c.Activity == "Monthly PT Remittance/Return" && state == "Maharashtra":
		return "pt_maharashtra"
	case c.Family == "LWF" && c.Activity == "LWF Remittance" && state == "Karnataka":
		return "lwf_karnataka"
	case c.Family == "LWF" && c.Activity == "LWF Remittance" && state == "Maharashtra":
		return "lwf_maharashtra"
	}
	return ""
}

func packActCode(act string) string {
	switch act {
	case "PF":
		return "pf"
	case "ESI":
		return "esi"
	case "PT":
		return "pt"
	case "LWF":
		return "lwf"
	case "S&E":
		return "se"
	case "NFH":
		return "nfh"
	case "Consolidated Annual Returns", "Multiple Common":
		return "multiple"
	}
	a := strings.ToLower(act)
	for _, m := range [][2]string{
		{"labour welfare", "lwf"}, {"professional tax", "pt"}, {"psdt", "pt"}, {"clra", "clra"}, {"contract labour", "clra"},
		{"ismw", "ismw"}, {"osh", "code_oshwc"}, {"ss code", "code_ss"}, {"ir code", "code_ir"}, {"code on wages", "code_wages"},
		{"minimum wages", "mw"}, {"shops", "se"}, {"posh", "posh"}, {"bonus", "bonus"}, {"factories", "factories"},
		{"maternity", "mb"}, {"payment of wages", "pow"}, {"esi", "esi"}, {"epf", "pf"},
	} {
		if strings.Contains(a, m[0]) {
			return m[1]
		}
	}
	return "other"
}

// appliesTo reports whether a pack obligation concerns the location; ok=false
// with a reason when Records cannot tell (the fact is not held).
func packApplies(kind string, loc workforce.Location) (bool, string) {
	has := func(t ...string) bool {
		for _, x := range loc.EstablishmentTypes {
			for _, y := range t {
				if x == y {
					return true
				}
			}
		}
		return false
	}
	switch kind {
	case "", "all":
		return true, ""
	case "contract_labour":
		return has("contractor_site") || loc.Registrations["clra_licence"] != "", ""
	case "factory":
		return has("factory"), ""
	case "shop":
		return has("shop", "commercial"), ""
	case "bocw":
		return has("bocw_site"), ""
	case "trade_union":
		return false, "applies to registered trade unions; Records does not hold that fact"
	case "aggregator":
		return false, "applies to gig/platform aggregators; Records does not hold that fact"
	case "international_workers":
		return false, "applies only where international workers are employed; Records does not hold that fact"
	}
	return false, "applicability " + kind + " not recognised"
}

func calendarFamilyApplies(family string, loc workforce.Location) bool {
	switch family {
	case "CLRA":
		ok, _ := packApplies("contract_labour", loc)
		return ok
	case "Factories":
		ok, _ := packApplies("factory", loc)
		return ok
	case "S&E":
		ok, _ := packApplies("shop", loc)
		return ok
	}
	return true
}

func scheduleDue(s packSchedule, period string) (string, bool) {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return "", false
	}
	if !s.monthly && !s.months[period[5:]] {
		return "", false
	}
	if s.From != "" && period < s.From || s.To != "" && period > s.To {
		return "", false
	}
	if len(s.Years) > 0 {
		ok := false
		for _, y := range s.Years {
			if y == t.Year() {
				ok = true
			}
		}
		if !ok {
			return "", false
		}
	}
	m := t.AddDate(0, s.OffsetMonths, 0)
	last := m.AddDate(0, 1, -1).Day()
	d := s.Day
	if d < 0 || d > last {
		d = last
	}
	return time.Date(m.Year(), m.Month(), d, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), true
}

func packRowProv(r packStatutory, s *packSchedule) workforce.Provenance {
	src := fmt.Sprintf("Owner's Karma Returns Pack, %s Universe_Statutory row %d (%s): %s", pack.Workbook, r.Row, r.ID, r.DueRule)
	if r.OfficialSource != "" {
		src += " — official source cited by the pack: " + r.OfficialSource
	}
	note := "Pack status: " + r.Status
	if s != nil {
		note += "; read as " + s.Label
	}
	if r.LegalEffect != "" {
		note += "; legal effect: " + r.LegalEffect
	}
	if r.ApplicableFrom != "" || r.ApplicableTo != "" {
		note += fmt.Sprintf("; applicable %s to %s", orDash(r.ApplicableFrom), orDash(r.ApplicableTo))
	}
	return workforce.Provenance{Source: src, Status: "owner_supplied_unverified", Note: note}
}

func calProv(c packCalendar) workforce.Provenance {
	note := "Pack status: " + c.Status
	if c.Who != "" {
		note += "; filed by " + c.Who
	}
	if c.Mode != "" {
		note += "; mode " + c.Mode
	}
	return workforce.Provenance{Source: fmt.Sprintf("Owner's Karma Returns Pack, %s Calendar_2026 row %d: %s — %s (%s), due %s", pack.Workbook, c.Row, c.Family, c.Activity, c.Act, c.DueDate),
		Status: "owner_supplied_unverified", Note: note}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func periodFirstLast(p string) (string, string) {
	f, l, _, _ := periodBounds(p)
	return f, l
}

func dueStatus(due, today string) string {
	if today > due {
		return "overdue"
	}
	return "due"
}

// addPack extends the calendar with the owner's pack. ruleOf maps the id of
// each researched item to its rule key.
func addPack(locs []workforce.Location, periods []string, from, to, today, commencement string, items *[]workforce.ReturnDue, unsupported *[]workforce.ReturnUnsupported, ruleOf map[string]string) {
	type lk struct{ loc, rule string }
	byRule := map[lk][]int{}
	for i, it := range *items {
		if k := ruleOf[it.ID]; k != "" {
			byRule[lk{it.LocationID, k}] = append(byRule[lk{it.LocationID, k}], i)
		}
	}
	add := func(it workforce.ReturnDue) int {
		*items = append(*items, it)
		return len(*items) - 1
	}
	conflict := func(a, b int, msg string) {
		for _, i := range []int{a, b} {
			it := &(*items)[i]
			if it.Conflict == "" {
				it.Conflict = msg
			} else if !strings.Contains(it.Conflict, msg) {
				it.Conflict += " | " + msg
			}
		}
	}
	for _, loc := range locs {
		// 1. Universe_Statutory rules
		for _, r := range pack.Statutory {
			if r.Jurisdiction != "Central" && !SameState(r.Jurisdiction, loc.State) && r.Jurisdiction != "(all states)" {
				continue
			}
			name := r.Return
			if r.Form != "" && r.Form != "-" {
				name += " (" + r.Form + ")"
			}
			ok, why := packApplies(r.Applies, loc)
			if !ok {
				if why != "" {
					*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: name,
						Reason: fmt.Sprintf("Owner pack %s (Universe_Statutory row %d): %s.", r.ID, r.Row, why)})
				}
				continue
			}
			if len(r.Schedules) == 0 {
				*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: name,
					Reason: fmt.Sprintf("Owner pack %s (Universe_Statutory row %d, %s): no due date computed — %s.", r.ID, r.Row, r.Status, r.NoScheduleReason)})
				continue
			}
			for si := range r.Schedules {
				s := r.Schedules[si]
				eq := packEquivalent[fmt.Sprintf("%s#%d", r.ID, si)]
				for _, p := range periods {
					due, ok := scheduleDue(s, p)
					if !ok {
						continue
					}
					first, last := periodFirstLast(p)
					if s.Window == "due_date" {
						first, last = due, due
					}
					if r.ApplicableFrom != "" && last < r.ApplicableFrom || r.ApplicableTo != "" && first > r.ApplicableTo {
						continue
					}
					prov := packRowProv(r, &s)
					if eq != "" {
						matched := -1
						for _, i := range byRule[lk{loc.ID, eq}] {
							if (*items)[i].Period == p {
								matched = i
							}
						}
						if matched >= 0 && (*items)[matched].DueDate == due {
							(*items)[matched].Corroborations = append((*items)[matched].Corroborations, prov)
							continue
						}
						j := add(packItem(r, si, s, loc, p, due, today, prov))
						if matched >= 0 {
							conflict(matched, j, fmt.Sprintf("researched rule gives %s; owner pack %s gives %s for period %s", (*items)[matched].DueDate, r.ID, due, p))
						}
						continue
					}
					j := add(packItem(r, si, s, loc, p, due, today, prov))
					if s.Conflict {
						(*items)[j].Conflict = "the pack's notified text gives two dates (" + r.DueRule + "); both are listed — file by the earlier unless clarified"
					}
				}
			}
		}
		// 2. Calendar_2026 dated entries
		for _, c := range pack.Calendar {
			if c.State != "*" && !SameState(c.State, loc.State) {
				continue
			}
			if !calendarFamilyApplies(c.Family, loc) {
				continue
			}
			dm := c.DueDate[:7]
			if dm < from || dm > to {
				continue
			}
			if start, ok := repealedCalendarStart(c); ok && commencement != "" && start >= commencement {
				*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: c.Activity + " — " + c.Act,
					Reason: fmt.Sprintf("Owner calendar row %d (due %s): the Act was repealed by the Labour Codes from %s and the period it covers starts %s, wholly after that; not scheduled — file the Code return instead.", c.Row, c.DueDate, commencement, start)})
				continue
			}
			prov := calProv(c)
			act := packActCode(c.Family)
			if rk := calendarRule(c, loc.State); rk != "" {
				exact, sameMonth := -1, -1
				for _, i := range byRule[lk{loc.ID, rk}] {
					switch {
					case (*items)[i].DueDate == c.DueDate:
						exact = i
					case (*items)[i].DueDate[:7] == dm:
						sameMonth = i
					}
				}
				if exact >= 0 {
					(*items)[exact].Corroborations = append((*items)[exact].Corroborations, prov)
					continue
				}
				j := add(calItem(c, loc, act, today, prov))
				if sameMonth >= 0 {
					conflict(sameMonth, j, fmt.Sprintf("researched rule gives %s; owner calendar row %d gives %s", (*items)[sameMonth].DueDate, c.Row, c.DueDate))
				}
				continue
			}
			dup := -1
			for i := range *items {
				it := &(*items)[i]
				if it.LocationID == loc.ID && it.Origin == "owner_pack_rule" && it.ActCode == act && it.DueDate == c.DueDate {
					dup = i
				}
			}
			if dup >= 0 {
				(*items)[dup].Corroborations = append((*items)[dup].Corroborations, prov)
				continue
			}
			add(calItem(c, loc, act, today, prov))
		}
		// 3. Universe rows with no due-date rule
		for _, cv := range pack.Coverage {
			if cv.Jurisdiction != "Central" && !SameState(cv.Jurisdiction, loc.State) {
				continue
			}
			name := cv.Return
			if cv.Form != "" {
				name += " (" + cv.Form + ")"
			}
			reason := "no due-date rule in the pack"
			if cv.DueRule != "" {
				reason = "due-date text not machine-readable: " + cv.DueRule
			}
			*unsupported = append(*unsupported, workforce.ReturnUnsupported{LocationID: loc.ID, LocationName: loc.Name, State: loc.State, Obligation: name,
				Reason: fmt.Sprintf("Owner pack universe (Universe_All_Jurisdictions row %d, %s, %s): %s.", cv.Row, cv.Domain, orDash(cv.Status), reason)})
		}
	}
}

func packItem(r packStatutory, si int, s packSchedule, loc workforce.Location, p, due, today string, prov workforce.Provenance) workforce.ReturnDue {
	ob := r.Return
	if r.Form != "" && r.Form != "-" {
		ob += " (" + r.Form + ")"
	}
	if len(r.Schedules) > 1 {
		ob += " — " + s.Label
	}
	st := dueStatus(due, today)
	it := workforce.ReturnDue{ID: ReturnID(fmt.Sprintf("pack:%s#%d", r.ID, si), loc.ID, p), LocationID: loc.ID, LocationName: loc.Name, State: loc.State,
		Obligation: ob, Authority: r.Portal, ActCode: packActCode(r.Act), Period: p, DueDate: due, Status: st, ComputedStatus: st,
		Provenance: prov, Origin: "owner_pack_rule"}
	if r.PortalOnly {
		it.PortalOnly, it.FormatNote = true, "portal only, no printable format"
	} else if r.Formats != "" {
		it.FormatNote = "pack format(s): " + r.Formats
	}
	return it
}

func calItem(c packCalendar, loc workforce.Location, act, today string, prov workforce.Provenance) workforce.ReturnDue {
	st := dueStatus(c.DueDate, today)
	auth := c.Mode
	return workforce.ReturnDue{ID: ReturnID(fmt.Sprintf("cal:%d", c.Row), loc.ID, c.DueDate[:7]), LocationID: loc.ID, LocationName: loc.Name, State: loc.State,
		Obligation: c.Activity + " — " + c.Act, Authority: auth, ActCode: act, Period: c.DueDate[:7], PeriodBasis: "due_month", DueDate: c.DueDate,
		Status: st, ComputedStatus: st, Provenance: prov, Origin: "owner_calendar"}
}

// PackInfo describes the encoded owner pack (for docs and tests).
func PackInfo() (version, workbook, sha string, statutory, calendar, coverage int) {
	return pack.Version, pack.Workbook, pack.WorkbookSHA256, len(pack.Statutory), len(pack.Calendar), len(pack.Coverage)
}

// Acts repealed by the four Labour Codes (s.142 OSH Code, s.164 SS Code,
// s.69 Wages Code, s.104 IR Code) whose returns the owner's 2026 calendar
// still lists. ESI and EPF are left out: their schemes and portal filings
// continue under the SS Code. Consolidated multi-Act returns are left out too.
var repealedCalendarActs = []string{
	"factories act, 1948", "minimum wages act", "payment of wages act", "paymemt of wages act",
	"maternity benefit act", "payment of bonus act", "employee compensation act", "employees' compensation act",
	"workmen's compensation act", "employment exchange", "contract labour", "inter-state migrant",
	"building and other construction", "equal remuneration act", "payment of gratuity act",
	"industrial disputes act", "trade unions act", "industrial employment (standing orders)",
	"plantations labour act", "mines act", "motor transport workers", "beedi and cigar",
	"sales promotion employees", "working journalists", "dock workers", "cine-workers",
	"unorganised workers social security",
}

// repealedCalendarStart gives the first day of the period a dated calendar
// entry of a repealed Act covers (reckoned back from its due month by the
// frequency in its activity), and false when the Act is not repealed or the
// frequency is unknown. Entries whose period starts on/after the Codes'
// commencement are not scheduled; ones that cover pre-Code wage periods
// (e.g. the 2025 annual return due in January 2026) still are.
func repealedCalendarStart(c packCalendar) (string, bool) {
	act := strings.ToLower(c.Act)
	repealed := false
	for _, a := range repealedCalendarActs {
		if strings.Contains(act, a) {
			repealed = true
			break
		}
	}
	if !repealed || len(c.DueDate) < 7 {
		return "", false
	}
	activity := strings.ToLower(c.Activity)
	months := 0
	switch {
	case strings.Contains(activity, "quarterly") || strings.HasPrefix(activity, "er-1"):
		months = 3
	case strings.Contains(activity, "half yearly") || strings.Contains(activity, "half-yearly"):
		months = 6
	case strings.Contains(activity, "annual"):
		months = 12
	case strings.Contains(activity, "monthly") || strings.Contains(activity, "remittance"):
		months = 1
	default:
		return "", false
	}
	t, err := time.Parse("2006-01", c.DueDate[:7])
	if err != nil {
		return "", false
	}
	return t.AddDate(0, -months, 0).Format("2006-01-02"), true
}
