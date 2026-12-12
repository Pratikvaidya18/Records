package platform

import (
	"fmt"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

func parseUploadScopedRows(raw map[string]rawSheet, existing, outside []workforce.Location, ctxEntity, sourceTag string, csvMonthly bool) (*parsedUpload, []uploadError) {
	el := &errList{}
	for name := range raw {
		if _, ok := sheetByName(name); !ok && !strings.EqualFold(name, "README") {
			el.add(name, 0, "", "unknown sheet (expected Locations, Employees, Monthly, Attendance, Leave, Events, Accidents, Maternity, Bonus)")
		}
	}
	get := func(n string) (rawSheet, bool) {
		for k, v := range raw {
			if strings.EqualFold(k, n) {
				return v, true
			}
		}
		return rawSheet{}, false
	}
	pu := &parsedUpload{locByName: map[string]string{}, supplied: suppliedColumns(raw)}
	entityOf := map[string]string{}
	// Location names are unique per client, so a name may belong to places
	// of two clients: it then means the upload's client's place, and is
	// refused as ambiguous when that client has none (or the name is not
	// unique in it, through an alias).
	cands := map[string][]string{}
	existingByID := map[string]workforce.Location{}
	for _, l := range existing {
		existingByID[l.ID] = l
		key := strings.ToLower(l.Name)
		entityOf[l.ID] = l.EntityID
		if !contains(cands[key], l.ID) {
			cands[key] = append(cands[key], l.ID)
		}
	}
	ambiguous := map[string]bool{}
	otherClient := map[string]bool{} // the name is only a place outside the caller's scope
	for _, l := range outside {
		if _, mine := cands[strings.ToLower(l.Name)]; !mine {
			otherClient[strings.ToLower(l.Name)] = true
		}
	}
	for key, ids := range cands {
		if len(ids) == 1 {
			pu.locByName[key] = ids[0]
			continue
		}
		var mine []string
		for _, id := range ids {
			if entityOf[id] == ctxEntity && ctxEntity != "" {
				mine = append(mine, id)
			}
		}
		if len(mine) == 1 {
			pu.locByName[key] = mine[0]
		} else {
			ambiguous[key] = true
		}
	}
	// Locations
	if rs, ok := get("Locations"); ok {
		sh, _ := sheetByName("Locations")
		seen := map[string]int{}
		for _, r := range readSheet(sh, rs, el) {
			v := r.vals
			name := v["location_name"]
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if prev, dup := seen[key]; dup {
				el.add(sh.Name, r.rowNo, "location_name", "duplicate location (also on row %d)", prev)
				continue
			}
			seen[key] = r.rowNo
			if ambiguous[key] {
				el.add(sh.Name, r.rowNo, "location_name", "location %q is the name of places of more than one client: upload in that client, or use the location code", name)
				continue
			}
			if id, exists := pu.locByName[key]; exists {
				// An existing location keeps its profile, except registration
				// numbers and the MW zone the sheet supplies (team finding:
				// reg_lin was ignored for an existing location).
				cur := existingByID[id]
				var up locUpdate
				for _, rc := range locRegCols {
					if nv := strings.TrimSpace(v[rc.col]); nv != "" && nv != cur.Registrations[rc.key] {
						if up.Registrations == nil {
							up.Registrations = map[string]string{}
						}
						up.Registrations[rc.key] = nv
					}
				}
				if z := strings.TrimSpace(v["mw_zone"]); z != "" && z != cur.MWZone {
					up.MWZone = z
				}
				if up.Registrations != nil || up.MWZone != "" {
					if pu.locUpdates == nil {
						pu.locUpdates = map[string]locUpdate{}
					}
					pu.locUpdates[id] = up
				}
				continue
			}
			l := workforce.Location{Name: name, State: v["state"], City: v["city"], Address: v["address"], Zone: v["zone"], PIN: v["pin"],
				PrincipalEmployer: v["principal_employer"], Contractor: v["contractor"], NatureOfWork: v["nature_of_work"], ManagerName: v["manager_name"],
				WeeklyOff: v["weekly_off"], WeeklyOffDay: v["weekly_off_day"], MWZone: v["mw_zone"]}
			if v["establishment_types"] != "" {
				l.EstablishmentTypes = strings.Split(v["establishment_types"], ";")
			}
			if v["headcount"] != "" {
				l.Headcount, _ = strconv.Atoi(v["headcount"])
			}
			for _, rc := range locRegCols {
				if v[rc.col] != "" {
					if l.Registrations == nil {
						l.Registrations = map[string]string{}
					}
					l.Registrations[rc.key] = v[rc.col]
				}
			}
			if contains(l.EstablishmentTypes, "contractor_site") && (l.PrincipalEmployer == "" || l.Contractor == "") {
				// Contractor particulars are listed on the advisory (CONT-095, CONT-096).
				el.note(sh.Name, r.rowNo, "principal_employer", "principal_employer and contractor are not both given for a contractor_site; the CLRA registers print without them")
			}
			nl, errs := normaliseLocation(l)
			for _, m := range errs {
				el.add(sh.Name, r.rowNo, "", "%s", m)
			}
			if len(errs) == 0 {
				pu.locByName[key] = fmt.Sprintf("new:%d", len(pu.newLocs))
				pu.newLocs = append(pu.newLocs, nl)
			}
		}
	}
	// soleLocation is the one establishment of this upload, when there is
	// exactly one (a new location of the file, or else the one existing).
	soleLocation := func() string {
		if len(pu.newLocs) == 1 {
			return pu.newLocs[0].Name
		}
		if len(pu.newLocs) == 0 {
			names := map[string]string{}
			for _, l := range existing {
				names[pu.locByName[strings.ToLower(l.Name)]] = l.Name
			}
			delete(names, "")
			if len(names) == 1 {
				for _, n := range names {
					return n
				}
			}
		}
		return ""
	}
	empLocName := map[string]string{} // employee code -> location name on the Employees sheet ("" when two)
	// placeRow fills a blank or remote (WFH) location: the person stays on
	// the registers of the establishment that keeps their records. It is a
	// note. A row that cannot be placed is an error: no register can hold it.
	placeRow := func(sheet string, r sheetRow) bool {
		v := r.vals
		cur := v["location_name"]
		if cur != "" && !remoteLocation(cur) {
			return true
		}
		if v["employee_code"] == "" {
			return false
		}
		name := ""
		how := ""
		if n, ok := empLocName[v["employee_code"]]; ok && n != "" && !strings.EqualFold(sheet, "Employees") {
			name, how = n, "the location on the Employees sheet"
		} else if n := soleLocation(); n != "" {
			name, how = n, "the only establishment in the upload"
		}
		if name == "" {
			if cur == "" {
				el.add(sheet, r.rowNo, "location_name", "required value is missing (a remote or work-from-home person is kept on the registers of the establishment that keeps their records: give that location)")
			} else {
				el.add(sheet, r.rowNo, "location_name", "location %q is not an establishment: give the location that keeps this person's records", cur)
			}
			return false
		}
		if cur == "" {
			el.note(sheet, r.rowNo, "location_name", "location is blank; placed on %s (%s)", name, how)
		} else {
			el.note(sheet, r.rowNo, "location_name", "location %q is remote or work from home; placed on %s (%s)", cur, name, how)
		}
		v["location_name"] = name
		v["location_name#placed"] = "1"
		return true
	}
	resolveLoc := func(sheet string, row int, name string) (string, bool) {
		id, ok := pu.locByName[strings.ToLower(name)]
		if !ok && ambiguous[strings.ToLower(name)] {
			el.add(sheet, row, "location_name", "location %q is the name of places of more than one client: upload in that client, or use the location code", name)
			return "", false
		}
		if !ok && otherClient[strings.ToLower(name)] {
			el.add(sheet, row, "location_name", "location %q is a place of another client (or outside your access): switch to that client to upload its records, or add the place to this file's Locations sheet to create it in the current client", name)
			return "", false
		}
		if !ok {
			el.add(sheet, row, "location_name", "unknown location %q (add it to Locations or create it in Records first)", name)
		}
		return id, ok
	}
	// Employees: one code per client (the client of the employee's location;
	// new locations of this file belong to ctxEntity).
	empIdx := map[string]int{}
	empKey := func(lid, code string) string {
		ent := entityOf[lid]
		if ent == "" { // a new location, or one not yet in a client
			ent = ctxEntity
		}
		return ent + "\x00" + code
	}
	if rs, ok := get("Employees"); ok {
		sh, _ := sheetByName("Employees")
		for _, r := range readSheet(sh, rs, el) {
			v := r.vals
			code := v["employee_code"]
			if code == "" {
				continue
			}
			if !placeRow(sh.Name, r) {
				continue
			}
			if prev, seen := empLocName[code]; !seen {
				empLocName[code] = v["location_name"]
			} else if !strings.EqualFold(prev, v["location_name"]) {
				empLocName[code] = ""
			}
			lid, _ := resolveLoc(sh.Name, r.rowNo, v["location_name"])
			if prev, dup := empIdx[empKey(lid, code)]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate employee code for this client (also on row %d)", pu.employeesRow(prev))
				continue
			}
			// A bad UAN is kept. The advisory reports it. It does not reject the file.
			e := workforce.Employee{Code: code, Name: v["name"], FatherOrSpouse: v["father_or_spouse"], Gender: v["gender"], DOB: v["dob"],
				DOJ: v["doj"], DOL: v["dol"], Designation: v["designation"], Department: v["department"], SkillCategory: v["skill_category"],
				Nature: v["nature"], EngagedVia: v["engaged_via"], UAN: v["uan"], PFNo: v["pf_no"], ESINo: v["esi_no"], Address: v["address"],
				LocationID: lid}
			setStructValues(&e, v)
			empIdx[empKey(lid, code)] = len(pu.employees)
			pu.employees = append(pu.employees, e)
			pu.empRows = append(pu.empRows, r.rowNo)
		}
	} else if !csvMonthly {
		el.add("Employees", 0, "", "sheet Employees is required")
	}
	// Monthly
	type mkey struct{ code, loc, period string }
	monthIdx := map[mkey]int{}
	if rs, ok := get("Monthly"); ok {
		sh, _ := sheetByName("Monthly")
		for _, r := range readSheet(sh, rs, el) {
			v := r.vals
			if v["employee_code"] != "" && v["period"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" {
				continue
			}
			lid, ok := resolveLoc(sh.Name, r.rowNo, v["location_name"])
			if !ok {
				continue
			}
			if _, known := empIdx[empKey(lid, v["employee_code"])]; !known {
				if csvMonthly {
					empIdx[empKey(lid, v["employee_code"])] = len(pu.employees)
					pu.employees = append(pu.employees, workforce.Employee{Code: v["employee_code"], LocationID: lid})
					pu.empRows = append(pu.empRows, r.rowNo)
				} else {
					el.add(sh.Name, r.rowNo, "employee_code", "employee %q is not in the Employees sheet", v["employee_code"])
					continue
				}
			}
			k := mkey{v["employee_code"], lid, v["period"]}
			if prev, dup := monthIdx[k]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate row for this employee, location and period (also on row %d)", pu.monthRows[prev])
				continue
			}
			m := workforce.MonthRecord{EmployeeCode: v["employee_code"], LocationID: lid, Period: v["period"],
				RateOfWages: v["rate_of_wages"], RateBasis: v["rate_basis"], DaysPayable: v["days_payable"], DaysWorked: v["days_worked"],
				DailyPaid:  splitDailyWages(v["daily_wages"]),
				WeeklyOffs: v["weekly_offs"], Holidays: v["holidays"], OTHours: v["ot_hours"],
				Earnings: map[string]string{}, Deductions: map[string]string{},
				Gross: v["gross"], TotalDeduct: v["total_deductions"], NetPaid: v["net_paid"],
				PaymentDate: v["payment_date"], PaymentMode: v["payment_mode"], Remarks: v["remarks"],
				OTRate: v["ot_rate"], OTDates: v["ot_dates"], OTExtent: v["ot_extent"], OTPaymentDate: v["ot_payment_date"],
				NormalHours: v["normal_hours"], UnitsWorked: v["units_worked"],
				LeaveOpening: v["leave_opening"], LeaveEarned: v["leave_earned"], LeaveClosing: v["leave_closing"],
				LeaveEncashmentDays: v["leave_encashment_days"],
				Source:              fmt.Sprintf("%s/Monthly/%d", sourceTag, r.rowNo)}
			for _, l := range leaveColumns {
				if v[l.col] != "" {
					if m.LeaveDays == nil {
						m.LeaveDays = map[string]string{}
					}
					m.LeaveDays[l.key] = v[l.col]
				}
			}
			for _, l := range leaveAccountColumns {
				if x := v[l.col]; x != "" {
					mp := map[string]*map[string]string{"opening": &m.LeaveOpeningBy, "earned": &m.LeaveEarnedBy, "closing": &m.LeaveClosingBy}[l.field]
					if *mp == nil {
						*mp = map[string]string{}
					}
					(*mp)[l.typ] = x
				}
			}
			m.WagePeriodKind, m.PaymentRef, m.Shift, m.TourDetails = v["wage_period_kind"], v["payment_ref"], v["shift"], v["tour_details"]
			for _, rc := range rateColumns {
				if x := v[rc.col]; x != "" {
					if m.Rates == nil {
						m.Rates = map[string]string{}
					}
					m.Rates[rc.key] = x
				}
			}
			for _, kk := range workforce.EarningKeys {
				if x := v["earn_"+kk]; x != "" {
					m.Earnings[kk] = x
				}
			}
			for _, kk := range workforce.DeductionKeys {
				if x := v["deduct_"+kk]; x != "" {
					m.Deductions[kk] = x
				}
			}
			monthIdx[k] = len(pu.months)
			pu.months = append(pu.months, m)
			pu.monthRows = append(pu.monthRows, r.rowNo)
		}
	} else {
		el.add("Monthly", 0, "", "sheet Monthly is required")
	}
	findMonth := func(sheet string, r sheetRow) (int, bool) {
		lid, ok := resolveLoc(sheet, r.rowNo, r.vals["location_name"])
		if !ok {
			return 0, false
		}
		i, ok := monthIdx[mkey{r.vals["employee_code"], lid, r.vals["period"]}]
		if !ok {
			if r.vals["location_name#placed"] != "" {
				el.note(sheet, r.rowNo, "employee_code", "no Monthly row for this employee at %s for this period; the row was not used", r.vals["location_name"])
			} else {
				el.add(sheet, r.rowNo, "employee_code", "no Monthly row for this employee, location and period")
			}
		}
		return i, ok
	}
	// Attendance
	if rs, ok := get("Attendance"); ok {
		sh, _ := sheetByName("Attendance")
		seen := map[int]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			if r.vals["employee_code"] == "" || r.vals["period"] == "" || r.vals["location_name"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			if prev, dup := seen[i]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate attendance row (also on row %d)", prev)
				continue
			}
			seen[i] = r.rowNo
			dim := daysInPeriod(r.vals["period"])
			att := make([]string, dim)
			any := false
			for d := 1; d <= 31; d++ {
				c := r.vals[fmt.Sprintf("d%d", d)]
				if c == "" {
					continue
				}
				if d > dim {
					el.add(sh.Name, r.rowNo, fmt.Sprintf("d%d", d), "day %d does not exist in %s", d, r.vals["period"])
					continue
				}
				att[d-1] = c
				any = true
			}
			if any {
				pu.months[i].Attendance = att
			}
			times := make([]string, dim)
			anyTime := false
			for d := 1; d <= 31; d++ {
				t := r.vals[fmt.Sprintf("t%d", d)]
				if t == "" {
					continue
				}
				if d > dim {
					el.add(sh.Name, r.rowNo, fmt.Sprintf("t%d", d), "day %d does not exist in %s", d, r.vals["period"])
					continue
				}
				times[d-1] = t
				anyTime = true
			}
			if anyTime {
				pu.months[i].InOut = times
			}
		}
	}
	// A leave register, when that is all the client keeps. Each spell marks
	// its dates. The weekly off comes from the location. Every other day
	// is present, then brought into line with the wage row's day count.
	if rs, ok := get("Leave"); ok {
		sh, _ := sheetByName("Leave")
		rs = resolveLeaveDates(sh, rs, pu.employeeMonths) // leave_dates.go: an ambiguous dd/mm date settled by the muster
		painted := map[mkey]map[string]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			if r.vals["employee_code"] == "" || r.vals["location_name"] == "" || r.vals["from_date"] == "" || r.vals["to_date"] == "" {
				continue
			}
			// "CL Half Day" / "CL HD": every day of the spell is a half day.
			abbr, allHalf := splitHalfDay(r.vals["abbreviation"])
			mark, why := workforce.NormaliseAttendance(abbr)
			if allHalf && abbr == "" {
				mark, why = "HD", "" // the mark is only "Half Day"
			}
			if why != "" || mark == "" {
				el.note(sh.Name, r.rowNo, "abbreviation", "leave mark %s is not a short code such as CL or SL; this spell is not on the muster", strconvQuote(r.vals["abbreviation"]))
				continue
			}
			if mark == "HD" {
				allHalf = true
			}
			from, to := r.vals["from_date"], r.vals["to_date"]
			if to < from {
				el.note(sh.Name, r.rowNo, "to_date", "the end date is before the start date; this spell is not on the muster")
				continue
			}
			days := leaveDates(from, to)
			if len(days) == 0 || len(days) > 366 {
				el.note(sh.Name, r.rowNo, "from_date", "a leave spell must be between 1 and 366 days; this spell is not on the muster")
				continue
			}
			// Half days, as on the Attendance sheet: the day is marked HD
			// and counts 0.5 towards the leave type. A half-day marker on
			// from_date halves the first day, on to_date the last day.
			half := map[string]bool{}
			for i, day := range days {
				if allHalf || (i == 0 && r.vals["from_date"+halfDaySuffix] != "") || (i == len(days)-1 && r.vals["to_date"+halfDaySuffix] != "") {
					half[day] = true
				}
			}
			halves := 2*len(days) - len(half) // in half days
			if r.vals["days"] != "" {
				if got, ok := halfDays(r.vals["days"]); !ok || got != halves {
					el.note(sh.Name, r.rowNo, "days", "the leave register says %s days but the dates cover %s; the dates are used", r.vals["days"], fmtHalfDays(halves))
				}
			}
			for _, day := range days {
				dayMark := mark
				if half[day] {
					dayMark = "HD"
				}
				period := day[:7]
				i, ok := findMonth(sh.Name, sheetRow{rowNo: r.rowNo, vals: map[string]string{
					"employee_code": r.vals["employee_code"], "location_name": r.vals["location_name"], "period": period,
				}})
				if !ok {
					continue
				}
				m := &pu.months[i]
				dim := daysInPeriod(period)
				n, _ := strconv.Atoi(day[8:10])
				if n < 1 || n > dim {
					continue
				}
				if len(m.Attendance) < dim {
					att := make([]string, dim)
					copy(att, m.Attendance)
					m.Attendance = att
				}
				if cur := m.Attendance[n-1]; cur != "" && cur != dayMark {
					// An advisory, not a rejection: the muster mark stays and
					// this day of the spell is not counted; the month record says so.
					m.MusterNote = appendNote(m.MusterNote, "Leave row "+strconv.Itoa(r.rowNo)+": day "+day+" is already marked "+cur+", so "+dayMark+" was not written over it.")
					continue
				}
				m.Attendance[n-1] = dayMark
				if painted[mkey{m.EmployeeCode, m.LocationID, m.Period}] == nil {
					painted[mkey{m.EmployeeCode, m.LocationID, m.Period}] = map[string]int{}
				}
				if mark == "HD" { // a half day with no leave type: attendance only
					continue
				}
				if half[day] {
					painted[mkey{m.EmployeeCode, m.LocationID, m.Period}][mark]++
					if m.LeaveHalfDay == nil {
						m.LeaveHalfDay = map[string]string{}
					}
					m.LeaveHalfDay[strconv.Itoa(n)] = mark
				} else {
					painted[mkey{m.EmployeeCode, m.LocationID, m.Period}][mark] += 2
				}
			}
		}
		for k, counts := range painted {
			i, ok := monthIdx[k]
			if !ok {
				continue
			}
			m := &pu.months[i]
			if m.LeaveDays == nil {
				m.LeaveDays = map[string]string{}
			}
			for mark, n := range counts { // n in half days
				if m.LeaveDays[mark] == "" {
					m.LeaveDays[mark] = fmtHalfDays(n)
				}
			}
			loc := locationByID(pu, existing, m.LocationID)
			emp := employeeByCode(pu, m.EmployeeCode)
			note, why := workforce.CompleteFromLeave(m, loc.WeeklyOff, loc.WeeklyOffDay, emp.WeeklyOffDay, emp.DOJ, emp.DOL)
			if why != "" {
				el.add("Leave", 0, "weekly_off", "%s (%s, %s)", why, m.EmployeeCode, m.Period)
				continue
			}
			if note != "" {
				// How the muster was completed is a data note, not the
				// employer's remark: it is kept off the printed Remarks.
				if m.MusterNote != "" {
					m.MusterNote += " "
				}
				m.MusterNote += note
			}
		}
	}
	// Events
	if rs, ok := get("Events"); ok {
		sh, _ := sheetByName("Events")
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" || v["type"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			ev := workforce.Event{Date: v["date"], Amount: v["amount"], Particulars: v["particulars"], Installment: v["installment"],
				ShowedCause: v["showed_cause"], HeardBy: v["heard_by"], FirstRecovery: v["first_recovery"], LastRecovery: v["last_recovery"],
				Repaid: v["repaid"], RealisedOn: v["realised_on"]}
			switch v["type"] {
			case "fine":
				pu.months[i].Fines = append(pu.months[i].Fines, ev)
			case "damage":
				pu.months[i].Damages = append(pu.months[i].Damages, ev)
			case "advance":
				pu.months[i].Advances = append(pu.months[i].Advances, ev)
			}
		}
	}
	// Accidents (optional sheet)
	if rs, ok := get("Accidents"); ok {
		sh, _ := sheetByName("Accidents")
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" || !hasEventValue(v) {
				continue // no accident on this row
			}
			if v["date"] == "" {
				el.note(sh.Name, r.rowNo, "date", "an accident is reported without a valid date; it is on the accident register without one")
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			var a workforce.Accident
			setStructValues(&a, v)
			pu.months[i].Accidents = append(pu.months[i].Accidents, a)
		}
	}
	// Maternity (optional sheet)
	if rs, ok := get("Maternity"); ok {
		sh, _ := sheetByName("Maternity")
		seen := map[int]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			if prev, dup := seen[i]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate maternity row for this employee, location and period (also on row %d)", prev)
				continue
			}
			seen[i] = r.rowNo
			var mc workforce.MaternityCase
			setStructValues(&mc, v)
			if mc != (workforce.MaternityCase{}) {
				pu.months[i].Maternity = &mc
			}
		}
	}
	// Bonus (optional sheet)
	if rs, ok := get("Bonus"); ok {
		sh, _ := sheetByName("Bonus")
		seen := map[int]int{}
		for _, r := range readSheet(sh, rs, el) {
			if r.vals["employee_code"] != "" && !placeRow(sh.Name, r) {
				continue
			}
			v := r.vals
			if v["employee_code"] == "" || v["period"] == "" || v["location_name"] == "" {
				continue
			}
			i, ok := findMonth(sh.Name, r)
			if !ok {
				continue
			}
			if prev, dup := seen[i]; dup {
				el.add(sh.Name, r.rowNo, "employee_code", "duplicate bonus row for this employee, location and period (also on row %d)", prev)
				continue
			}
			seen[i] = r.rowNo
			if ay := v["accounting_year"]; ay != "" && !validAccountingYear(ay) {
				el.note(sh.Name, r.rowNo, "accounting_year", "accounting year %s is not YYYY-YY (e.g. 2024-25); not read", strconvQuote(ay))
				delete(v, "accounting_year")
			}
			var bc workforce.BonusCase
			setStructValues(&bc, v)
			if bc != (workforce.BonusCase{}) {
				pu.months[i].Bonus = &bc
			}
		}
	}
	if len(el.list) == 0 && len(pu.months) == 0 {
		el.add("Monthly", 0, "", "no monthly rows found")
	}
	if len(el.list) > 0 {
		// The parsed rows are returned with the errors; callers use them only
		// when there are no errors (contractorSiteAdvisories may clear the
		// contractor-site refusal and then needs them).
		return pu, el.list
	}
	pu.notes = el.notes
	return pu, nil
}
