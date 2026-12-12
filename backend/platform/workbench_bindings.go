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
