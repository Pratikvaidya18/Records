// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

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
