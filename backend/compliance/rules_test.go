// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Table-driven tests for the rule catalogue. Every runnable rule has at
// least one passing and one failing hand-worked case (TestRuleCoverage
// enforces it). All data is synthetic; expected values are worked by hand in
// the case names and comments.

type rfx struct {
	emps    []workforce.Employee
	months  []workforce.MonthRecord
	locs    []workforce.Location
	masters *workforce.OrgMasters
	periods []string // dataset's declared periods
	scope   []string // periods passed to Validate (nil = all)
	origin  string
	notes   []workforce.IntakeNote // dataset intake notes (DQ-016)
	// supplied: the optional upload columns present in the header
	// ("Employees.fnf_status", ...): Dataset.SuppliedColumns.
	supplied []string
}

// rBase: one Karnataka shop (Zone I), two employees (M, F) with complete
// masters, August 2026. Basic 30000 + DA 2000 + HRA 8000 = gross 40000;
// PF 12% × min(32000, 15000) = 1800; PT (KA ≥ 25000) 200; net 38000.
// August 2026: 1 Aug is a Saturday; Sundays 2, 9, 16, 23, 30 are WO;
// 15 Aug is H; 25 days P; days payable 31.
func rcRBase() *rfx {
	loc := workforce.Location{ID: "L1", Name: "Synthetic shop", State: "Karnataka", City: "Bengaluru", MWZone: "Zone I",
		EstablishmentTypes: []string{"shop", "commercial"}, Headcount: 2,
		Registrations: map[string]string{"se": "SYN-SE", "pf_code": "SYN-PF", "esi_code": "SYN-ESI", "pt": "SYN-PT"}}
	mk := func(code, name, g string, i int) workforce.Employee {
		return workforce.Employee{Code: code, Name: name, FatherOrSpouse: "Parent of " + name, Gender: g, DOB: "1990-01-15", DOJ: "2020-01-01",
			Designation: "Clerk", Department: "Accounts", SkillCategory: "skilled", Nature: "permanent", EngagedVia: "direct",
			UAN: fmt.Sprintf("10000000000%d", i), PFNo: "SYN/1", ESINo: fmt.Sprintf("100000000%d", i), PAN: fmt.Sprintf("ABCDE123%dF", i),
			BankAccountMasked: fmt.Sprintf("XXXXXX%04d", i), BankIFSC: "SYNB0000001", Mobile: fmt.Sprintf("900000000%d", i),
			Address: "Synthetic address", Nominee: "Synthetic nominee", AadhaarMasked: fmt.Sprintf("XXXX XXXX 000%d", i), Nationality: "Indian",
			LocationID: "L1"}
	}
	f := &rfx{locs: []workforce.Location{loc}, emps: []workforce.Employee{mk("E1", "Ravi Kumar", "M", 1), mk("E2", "Asha Rao", "F", 2)}}
	for _, e := range f.emps {
		f.months = append(f.months, rcRMonth(e.Code, "2026-08"))
	}
	f.masters = &workforce.OrgMasters{
		ComponentMapping: []workforce.ComponentMapping{
			{SalaryHead: "basic", HeadType: "Earning", IsRegular: "Y", PFIncludible: "Include", ESIIncludible: "Include", MWIncludible: "Include"},
			{SalaryHead: "da", HeadType: "Earning", IsRegular: "Y", PFIncludible: "Include", ESIIncludible: "Include", MWIncludible: "Include"},
			{SalaryHead: "hra", HeadType: "Earning", IsRegular: "Y", PFIncludible: "Exclude", ESIIncludible: "Include", MWIncludible: "Exclude"},
		},
		CompanyPolicy: []workforce.CompanyPolicy{{CompanyCode: "SYN", WagePaymentDueDay: "7"}},
	}
	return f
}

func rcRMonth(code, period string) workforce.MonthRecord {
	first, _, dim, _ := periodBounds(period)
	att := make([]string, dim)
	io := make([]string, dim)
	p, wo, h := 0, 0, 0
	for d := 0; d < dim; d++ {
		t, _ := ruleDate(ruleAddDays(first, d))
		switch {
		case t.Weekday() == 0:
			att[d] = "WO"
			wo++
		case t.Format("01-02") == "08-15" || t.Format("01-02") == "10-02" || t.Format("01-02") == "01-26" || t.Format("01-02") == "11-01" || t.Format("01-02") == "05-01":
			att[d] = "H"
			h++
		default:
			att[d] = "P"
			io[d] = "09:30-18:30"
			p++
		}
	}
	m := workforce.MonthRecord{EmployeeCode: code, LocationID: "L1", Period: period, RateOfWages: "32000.00", RateBasis: "monthly",
		DaysPayable: fmt.Sprint(dim), DaysWorked: fmt.Sprint(p), WeeklyOffs: fmt.Sprint(wo), Holidays: fmt.Sprint(h), OTHours: "0",
		Attendance: att, InOut: io, Earnings: map[string]string{"basic": "30000.00", "da": "2000.00", "hra": "8000.00"},
		Deductions: map[string]string{"pf": "1800.00", "pt": "200.00"}, PaymentDate: nextPeriod(period) + "-05", PaymentMode: "bank_transfer",
		PaymentRef: "SYN-UTR", WagePeriodKind: "monthly", Rates: map[string]string{"basic": "30000.00", "da": "2000.00", "allowances": "8000.00"},
		Shift: "General", Source: "synthetic/rules"}
	rcRFix(&m)
	return m
}

// rFix recomputes gross, total deductions and net from the components.
func rcRFix(m *workforce.MonthRecord) {
	g, d := zero(), zero()
	for _, v := range m.Earnings {
		if x, ok := ruleDec(v); ok {
			g = add(g, x)
		}
	}
	for _, v := range m.Deductions {
		if x, ok := ruleDec(v); ok {
			d = add(d, x)
		}
	}
	m.Gross, m.TotalDeduct, m.NetPaid = money(g), money(d), money(sub(g, d))
}

func (f *rfx) m(i int) *workforce.MonthRecord { return &f.months[i] }
func (f *rfx) e(i int) *workforce.Employee    { return &f.emps[i] }
func (f *rfx) l() *workforce.Location         { return &f.locs[0] }
func (f *rfx) addMonth(code, period string) *workforce.MonthRecord {
	f.months = append(f.months, rcRMonth(code, period))
	return &f.months[len(f.months)-1]
}

func (f *rfx) run(t *testing.T) workforce.ValidationReport {
	t.Helper()
	e := eng_(t)
	var c workforce.Compliance = e
	if f.masters != nil {
		c = e.WithMasters(*f.masters)
	}
	d := ds(f.emps, f.months...)
	d.Origin = f.origin
	d.IntakeNotes = f.notes
	d.SuppliedColumns = f.supplied
	if d.Origin == "" {
		d.Origin = "upload"
	}
	d.Periods = f.periods
	return c.Validate(d, f.locs, f.scope, workforce.TierPlatinum)
}

func rcRuleOutcome(rep workforce.ValidationReport, id string) workforce.RuleOutcome {
	for _, o := range rep.Rules {
		if o.ID == id {
			return o
		}
	}
	return workforce.RuleOutcome{}
}

type rcase struct {
	rule, name string
	mut        func(f *rfx)
	want       string // pass | fail | unchecked | na
}

func rcSetE(i int, fn func(e *workforce.Employee)) func(*rfx) { return func(f *rfx) { fn(f.e(i)) } }
func rcSetM(i int, fn func(m *workforce.MonthRecord)) func(*rfx) {
	return func(f *rfx) { fn(f.m(i)) }
}
func rcSetL(fn func(l *workforce.Location)) func(*rfx) { return func(f *rfx) { fn(f.l()) } }
func rcNoop(*rfx)                                      {}
func rcBoth(fns ...func(*rfx)) func(*rfx) {
	return func(f *rfx) {
		for _, fn := range fns {
			fn(f)
		}
	}
}
func rcEarn(i int, k, v string) func(*rfx) {
	return rcSetM(i, func(m *workforce.MonthRecord) {
		if v == "" {
			delete(m.Earnings, k)
		} else {
			m.Earnings[k] = v
		}
		rcRFix(m)
	})
}
func rcDed(i int, k, v string) func(*rfx) {
	return rcSetM(i, func(m *workforce.MonthRecord) {
		if v == "" {
			delete(m.Deductions, k)
		} else {
			m.Deductions[k] = v
		}
		rcRFix(m)
	})
}
func rcToFactory(f *rfx) {
	f.l().State, f.l().MWZone, f.l().EstablishmentTypes = "Maharashtra", "Zone I", []string{"factory"}
	f.l().Registrations["factory_licence"] = "SYN-FAC"
	for i := range f.months {
		f.months[i].Deductions["pt"] = "200.00"
		rcRFix(&f.months[i])
	}
}
func rcToContractor(f *rfx) {
	f.l().State, f.l().MWZone, f.l().EstablishmentTypes = "Tamil Nadu", "Zone A", []string{"contractor_site"}
	f.l().Contractor, f.l().PrincipalEmployer, f.l().NatureOfWork = "Synthetic Contractor LLP", "Synthetic Principal Ltd", "Housekeeping"
	f.l().Registrations["clra_licence"], f.l().Registrations["pe_site_code"] = "SYN-CLRA", "SYN-PE"
	for i := range f.emps {
		f.emps[i].EngagedVia, f.emps[i].Nature = "contractor", "contract"
	}
	for i := range f.months {
		delete(f.months[i].Deductions, "pt")
		rcRFix(&f.months[i])
	}
}
func rcTwoMonths(f *rfx) { // add July 2026 for both employees
	f.addMonth("E1", "2026-07")
	f.addMonth("E2", "2026-07")
}

var rcRcases = []rcase{
	// ---------- identity_master ----------
	{"INTE-001", "baseline codes present", rcNoop, "pass"},
	{"INTE-001", "month code not in master", rcSetM(0, func(m *workforce.MonthRecord) { m.EmployeeCode = "E9" }), "fail"},
	{"INTE-001", "code with trailing space", rcSetM(0, func(m *workforce.MonthRecord) { m.EmployeeCode = "E1 " }), "fail"},
	{"INTE-002", "name present", rcNoop, "pass"},
	{"INTE-002", "name blank", rcSetE(0, func(e *workforce.Employee) { e.Name = "" }), "fail"},
	{"INTE-002", "name is the employee code", rcSetE(0, func(e *workforce.Employee) { e.Name = e.Code }), "fail"},
	{"INTE-002", "placeholder name", rcSetE(0, func(e *workforce.Employee) { e.Name = "NA" }), "fail"},
	{"INTE-003", "location supplied", rcNoop, "pass"},
	{"INTE-003", "location blank", rcSetM(0, func(m *workforce.MonthRecord) { m.LocationID = "" }), "fail"},
	{"INTE-004", "Karnataka", rcNoop, "pass"},
	{"INTE-004", "unknown state", rcSetL(func(l *workforce.Location) { l.State = "Atlantis" }), "fail"},
	{"INTE-005", "DOJ valid", rcNoop, "pass"},
	{"INTE-005", "DOJ 31 Sep", rcSetE(0, func(e *workforce.Employee) { e.DOJ = "2020-09-31" }), "fail"},
	{"INTE-006", "M and F", rcNoop, "pass"},
	{"INTE-006", "gender X", rcSetE(0, func(e *workforce.Employee) { e.Gender = "X" }), "fail"},
	{"INTE-007", "father present", rcNoop, "pass"},
	{"INTE-007", "father blank", rcSetE(1, func(e *workforce.Employee) { e.FatherOrSpouse = "" }), "fail"},
	{"INTE-008", "designation present", rcNoop, "pass"},
	{"INTE-008", "designation blank", rcSetE(0, func(e *workforce.Employee) { e.Designation = "" }), "fail"},
	{"INTE-009", "department present", rcNoop, "pass"},
	{"INTE-009", "department blank", rcSetE(0, func(e *workforce.Employee) { e.Department = "" }), "fail"},
	{"INTE-010", "PAN ABCDE1231F", rcNoop, "pass"},
	{"INTE-010", "PAN lower case", rcSetE(0, func(e *workforce.Employee) { e.PAN = "abcde1231f" }), "fail"},
	{"INTE-011", "12-digit UAN", rcNoop, "pass"},
	{"INTE-011", "11-digit UAN", rcSetE(0, func(e *workforce.Employee) { e.UAN = "10000000000" }), "fail"},
	{"INTE-012", "ESI deducted with IP", rcDed(0, "esi", "300.00"), "pass"},
	{"INTE-012", "ESI deducted without IP", rcBoth(rcDed(0, "esi", "300.00"), rcSetE(0, func(e *workforce.Employee) { e.ESINo = "" })), "fail"},
	{"INTE-013", "bank account present", rcNoop, "pass"},
	{"INTE-013", "bank account blank", rcSetE(0, func(e *workforce.Employee) { e.BankAccountMasked = "" }), "fail"},
	{"INTE-014", "mobile 9000000001", rcNoop, "pass"},
	{"INTE-014", "mobile +91 90000 00001 normalised", rcSetE(0, func(e *workforce.Employee) { e.Mobile = "+91 90000 00001" }), "pass"},
	{"INTE-014", "mobile starting 5", rcSetE(0, func(e *workforce.Employee) { e.Mobile = "5000000001" }), "fail"},
	{"INTE-015", "PANs distinct", rcNoop, "pass"},
	{"INTE-015", "same PAN twice", rcSetE(1, func(e *workforce.Employee) { e.PAN = "ABCDE1231F" }), "fail"},
	{"INTE-016", "UANs distinct", rcNoop, "pass"},
	{"INTE-016", "same UAN on two people", rcSetE(1, func(e *workforce.Employee) { e.UAN = "100000000001" }), "fail"},
	{"INTE-017", "IPs distinct", rcNoop, "pass"},
	{"INTE-017", "same IP twice", rcSetE(1, func(e *workforce.Employee) { e.ESINo = "1000000001" }), "fail"},
	{"INTE-018", "accounts distinct", rcNoop, "pass"},
	{"INTE-018", "same account and IFSC", rcSetE(1, func(e *workforce.Employee) { e.BankAccountMasked = "XXXXXX0001" }), "fail"},
	{"ID-002", "codes unique", rcNoop, "pass"},
	{"ID-002", "E1 twice in master", func(f *rfx) { f.emps = append(f.emps, f.emps[0]) }, "fail"},
	{"ID-006", "distinct masked Aadhaar", rcNoop, "pass"},
	{"ID-006", "same masked Aadhaar, different names", rcSetE(1, func(e *workforce.Employee) { e.AadhaarMasked = "XXXX XXXX 0001" }), "fail"},
	{"ID-008", "different people", rcNoop, "pass"},
	{"ID-008", "same name, DOB, father under two codes", rcSetE(1, func(e *workforce.Employee) { e.Name, e.FatherOrSpouse = "Ravi Kumar", "Parent of Ravi Kumar" }), "fail"},
	{"ID-011", "same location", rcNoop, "pass"},
	{"ID-011", "master at another location", rcSetE(0, func(e *workforce.Employee) { e.LocationID = "L2" }), "fail"},
	{"ID-013", "father differs", rcNoop, "pass"},
	{"ID-013", "father equals own name", rcSetE(0, func(e *workforce.Employee) { e.FatherOrSpouse = "Ravi Kumar" }), "fail"},

	// ---------- arithmetic ----------
	{"ARITH-001", "gross 40000 = Σ", rcNoop, "pass"},
	{"ARITH-001", "gross 40000.01", rcSetM(0, func(m *workforce.MonthRecord) { m.Gross = "40000.01"; m.NetPaid = "38000.01" }), "fail"},
	{"ARITH-002", "deductions 2000 = Σ", rcNoop, "pass"},
	{"ARITH-002", "deductions 1999", rcSetM(0, func(m *workforce.MonthRecord) { m.TotalDeduct = "1999.00"; m.NetPaid = "38001.00" }), "fail"},
	{"PAYR-027", "net exact", rcNoop, "pass"},
	{"PAYR-027", "net off by 0.50 (warning)", rcSetM(0, func(m *workforce.MonthRecord) { m.NetPaid = "38000.50" }), "fail"},
	{"PAYR-027", "net off by 2.00 (error)", rcSetM(0, func(m *workforce.MonthRecord) { m.NetPaid = "38002.00" }), "fail"},
	{"PAYR-026", "gross positive", rcNoop, "pass"},
	{"PAYR-026", "gross negative", rcSetM(0, func(m *workforce.MonthRecord) { m.Gross = "-1.00" }), "fail"},
	{"PAYR-028", "deductions positive", rcNoop, "pass"},
	{"PAYR-028", "deductions negative", rcSetM(0, func(m *workforce.MonthRecord) { m.TotalDeduct = "-1.00" }), "fail"},
	{"PAYR-032", "net positive", rcNoop, "pass"},
	{"PAYR-032", "net negative", rcSetM(0, func(m *workforce.MonthRecord) { m.NetPaid = "-5.00" }), "fail"},
	{"PAYR-033", "arrears with reference", rcBoth(rcEarn(0, "arrears", "500.00"), rcSetM(0, func(m *workforce.MonthRecord) { m.Remarks = "Arrears for 2026-06" })), "pass"},
	{"PAYR-033", "arrears without reference", rcEarn(0, "arrears", "500.00"), "fail"},
	{"PAYR-035", "deductions below gross", rcNoop, "pass"},
	{"PAYR-035", "deductions above gross", rcSetM(0, func(m *workforce.MonthRecord) { m.TotalDeduct = "40000.01" }), "fail"},
	{"ARITH-004", "basic 30000 × 31/31", rcNoop, "pass"},
	{"ARITH-004", "26 of 31 days: 30000×26/31 = 25161.29", rcBoth(rcSetM(0, func(m *workforce.MonthRecord) {
		m.DaysPayable = "26"
		m.Earnings["basic"] = "25161.29"
		m.Earnings["da"] = "1677.42"
		rcRFix(m)
	})), "pass"},
	{"ARITH-004", "basic 29000 for a full month", rcEarn(0, "basic", "29000.00"), "fail"},
	{"ARITH-006", "4 h × 250 = 1000", rcSetM(0, func(m *workforce.MonthRecord) {
		m.OTHours, m.OTRate = "4", "250.00"
		m.Earnings["ot_wages"] = "1000.00"
		rcRFix(m)
	}), "pass"},
	{"ARITH-006", "4 h × 250 ≠ 900", rcSetM(0, func(m *workforce.MonthRecord) {
		m.OTHours, m.OTRate = "4", "250.00"
		m.Earnings["ot_wages"] = "900.00"
		rcRFix(m)
	}), "fail"},
	{"ARITH-007", "10 + 1.5 − 0 = 11.5", rcSetM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "11.5" }), "pass"},
	{"ARITH-007", "10 + 1.5 ≠ 12.5", rcSetM(0, func(m *workforce.MonthRecord) { m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "12.5" }), "fail"},
	{"ARITH-008", "CL 6 + 0 − 1 = 5", rcSetM(0, func(m *workforce.MonthRecord) {
		m.LeaveOpeningBy, m.LeaveClosingBy, m.LeaveDays = map[string]string{"CL": "6"}, map[string]string{"CL": "5"}, map[string]string{"CL": "1"}
	}), "pass"},
	{"ARITH-008", "CL 6 − 1 ≠ 6", rcSetM(0, func(m *workforce.MonthRecord) {
		m.LeaveOpeningBy, m.LeaveClosingBy, m.LeaveDays = map[string]string{"CL": "6"}, map[string]string{"CL": "6"}, map[string]string{"CL": "1"}
	}), "fail"},
	{"ARITH-009", "6997.20 − 0", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Bonus = &workforce.BonusCase{AccountingYear: "2024-25", Amount: "6997.20", PujaInterimPaid: "1000.00", NetPayable: "5997.20"}
	}), "pass"},
	{"ARITH-009", "net payable wrong", rcSetM(0, func(m *workforce.MonthRecord) {
		m.Bonus = &workforce.BonusCase{AccountingYear: "2024-25", Amount: "6997.20", PujaInterimPaid: "1000.00", NetPayable: "6997.20"}
	}), "fail"},
	{"ARITH-010", "650 + 650 = 1300", rcSetE(0, func(e *workforce.Employee) {
		e.JourneyOutwardFare, e.JourneyReturnFare, e.JourneyAllowance = "650.00", "650.00", "1300.00"
	}), "pass"},
	{"ARITH-010", "650 + 650 ≠ 650", rcSetE(0, func(e *workforce.Employee) {
		e.JourneyOutwardFare, e.JourneyReturnFare, e.JourneyAllowance = "650.00", "650.00", "650.00"
	}), "fail"},
}

func TestRuleCases(t *testing.T) {
	all := append(append(append(append(append(append(append([]rcase{}, rcRcases...), rcRcases2...), rcRcases3...), rcRcases4...), rcRcasesWages...), rcRcasesBlood...), rcRcasesIntake...)
	for _, c := range all {
		c := c
		t.Run(c.rule+"/"+c.name, func(t *testing.T) {
			f := rcRBase()
			c.mut(f)
			rep := f.run(t)
			o := rcRuleOutcome(rep, c.rule)
			ok := false
			switch c.want {
			case "pass":
				ok = o.Status == workforce.RulePassed || o.Status == workforce.RulePartial
			case "fail":
				ok = o.Status == workforce.RuleFailed
			case "unchecked":
				ok = o.Status == workforce.RuleNotChecked || o.Status == workforce.RulePartial
			case "na":
				ok = o.Status == workforce.RuleNotApplicable
			}
			if !ok {
				var fs []string
				for _, x := range rep.Findings {
					if x.RuleID == c.rule {
						fs = append(fs, x.Field+"="+x.Observed+" exp "+x.Expected+": "+x.Message)
					}
				}
				t.Errorf("%s %q: want %s, got %s (unchecked %v, reason %q) findings %v", c.rule, c.name, c.want, o.Status, o.Unchecked, o.Reason, fs)
			}
		})
	}
}

// TestRuleCoverage: every runnable rule has a passing and a failing case.
func TestRuleCoverage(t *testing.T) {
	all := append(append(append(append(append(append(append([]rcase{}, rcRcases...), rcRcases2...), rcRcases3...), rcRcases4...), rcRcasesWages...), rcRcasesBlood...), rcRcasesIntake...)
	pass, fail := map[string]bool{}, map[string]bool{}
	for _, c := range all {
		if _, ok := ruleByID[c.rule]; !ok {
			t.Errorf("case for unknown rule %s", c.rule)
		}
		switch c.want {
		case "pass", "na":
			pass[c.rule] = true
		case "fail":
			fail[c.rule] = true
		}
	}
	// rules that can only be reported "not checked" on the data Records holds
	// (none: SEPA-093, LEAV-087 and RETN-149 are checkable when their optional
	// upload column is present)
	onlyUnchecked := map[string]string{}
	// rules that no longer have a failing outcome by owner decision
	noFail := map[string]string{
		"PF-001": "PR #26 (2026-12-11): the EPF ceiling in force on the period's last day applies, so a month containing a ceiling change is no longer flagged; the PF amount on that base is checked by PF-057",
	}
	var missing []string
	for _, r := range ruleCat.Rules {
		if onlyUnchecked[r.ID] != "" {
			continue
		}
		if r.ImplementationStatus != "implemented" || !r.Flags.Active {
			continue
		}
		if r.Severity == "info" {
			// info flags never fail a rule: a flagged and an unflagged case are required instead
			if !pass[r.ID] {
				missing = append(missing, r.ID+"(pass)")
			}
			continue
		}
		if !pass[r.ID] {
			missing = append(missing, r.ID+"(pass)")
		}
		if !fail[r.ID] && noFail[r.ID] == "" {
			missing = append(missing, r.ID+"(fail)")
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("%d rules lack cases: %s", len(missing), strings.Join(missing, " "))
	}
}

// TestRuleCatalogue checks the catalogue's integrity.
func TestRuleCatalogue(t *testing.T) {
	owner := 0
	for _, r := range ruleCat.Rules {
		if r.Origin == "owner" {
			owner++
		}
		if r.Origin != "owner" && r.Origin != "records_extension" {
			t.Errorf("%s origin %q", r.ID, r.Origin)
		}
		if r.LegalRef == "" || r.Provenance.Source == "" || !validStatus[r.Provenance.Status] {
			t.Errorf("%s: legal_ref/provenance missing", r.ID)
		}
		if r.Provenance.Status == "official_verified" {
			t.Errorf("%s claims official_verified", r.ID)
		}
		if _, ok := tierRank[r.Tier]; !ok {
			t.Errorf("%s tier %q", r.ID, r.Tier)
		}
		if r.ImplementationStatus == "implemented" && strings.HasPrefix(r.Impl, "rule") && ruleImpls[r.Impl] == nil {
			t.Errorf("%s impl %s missing", r.ID, r.Impl)
		}
		if r.ImplementationStatus != "implemented" && r.StatusReason == "" {
			t.Errorf("%s %s without a reason", r.ID, r.ImplementationStatus)
		}
		for _, p := range r.Params {
			if strings.Contains(p, ".v2") || strings.HasPrefix(p, "masters.") || p == "min_wage.v2" {
				continue
			}
			if !rcE0.reg.HasKey(p, "Central") && !ruleParamReg.HasKey(p, "Central") && !ruleAnyJur(p) {
				t.Errorf("%s: param %s not in any registry", r.ID, p)
			}
		}
	}
	// 130 owner rules minus RETN-141..143, which belong to the Payroll
	// Compliance Engine and are not in the Records catalogue.
	if owner != 127 {
		t.Errorf("owner rules = %d, want 127", owner)
	}
	for _, id := range []string{"RETN-141", "RETN-142", "RETN-143"} {
		if _, ok := ruleByID[id]; ok {
			t.Errorf("%s is payroll-engine scope and must not be in the Records catalogue", id)
		}
	}
	// owner flags: the five stop-run rules
	var stop []string
	for _, r := range ruleCat.Rules {
		if r.Flags.StopRun {
			stop = append(stop, r.ID)
		}
	}
	sort.Strings(stop)
	if strings.Join(stop, ",") != "INTE-001,INTE-002,MAPP-021,MAPP-023,PAYR-026" {
		t.Errorf("stop-run rules %v", stop)
	}
	rep := rcRBase().run(t)
	// the mapping-workspace rules have nothing to assess in validation: not applicable, with the reason
	for _, id := range []string{"MAPP-022", "MAPP-024", "MAPP-025"} {
		if o := rcRuleOutcome(rep, id); o.Status != workforce.RuleNotApplicable || o.Reason == "" {
			t.Errorf("%s should be not applicable with a reason: %+v", id, o)
		}
	}
	// without their optional upload column these rules are not checked, never passed
	for _, id := range []string{"LEAV-087", "SEPA-093", "RETN-147"} {
		if o := rcRuleOutcome(rep, id); o.Status != workforce.RuleNotChecked {
			t.Errorf("%s should be not checked without its column: %+v", id, o)
		}
	}
	// rule parameters load and none claims official_verified
	for _, p := range ruleParamReg.Params {
		if p.Provenance.Status == "official_verified" {
			t.Errorf("rule param %s claims official_verified", p.Key)
		}
		if _, dup := rcE0.reg.Lookup(p.Key, p.Jurisdiction, p.Category, "9999-12-31"); dup && p.EffectiveTo == "" {
			t.Errorf("rule param %s duplicates params.v1.json", p.Key)
		}
	}
}

var rcE0 = MustNew()

func ruleAnyJur(key string) bool {
	for _, p := range ruleParamReg.Params {
		if p.Key == key {
			return true
		}
	}
	for _, p := range rcE0.reg.Params {
		if p.Key == key {
			return true
		}
	}
	return false
}

// TestRuleReportReconciles: per-family counts add up to the totals and to
// the number of rules; stop-run and register blocks follow the owner flags.
func TestRuleReportReconciles(t *testing.T) {
	f := rcRBase()
	f.m(0).EmployeeCode = "E9"  // INTE-001 (stop-run)
	f.e(1).UAN = "100000000001" // INTE-016 (register-blocking: PF Register)
	for _, tier := range []string{workforce.TierFree, workforce.TierPlatinum} {
		e := eng_(t)
		rep := e.WithMasters(*f.masters).Validate(ds(f.emps, f.months...), f.locs, nil, tier)
		tot := rep.RuleTotals
		if tot == nil || tot.Rules != len(ruleCat.Rules) || len(rep.Rules) != len(ruleCat.Rules) {
			t.Fatalf("%s totals %+v", tier, tot)
		}
		sum := workforce.RuleFamilySummary{}
		for _, fs := range rep.Families {
			if fs.Rules != fs.Passed+fs.Failed+fs.Partial+fs.NotChecked+fs.NotApplicable+fs.Locked+fs.Inactive || fs.Run != fs.Passed+fs.Failed+fs.Partial {
				t.Errorf("%s family %s does not reconcile: %+v", tier, fs.Family, fs)
			}
			sum.Rules += fs.Rules
			sum.Failed += fs.Failed
			sum.Locked += fs.Locked
		}
		if sum.Rules != tot.Rules || sum.Failed != tot.Failed || sum.Locked != tot.Locked {
			t.Errorf("%s families %+v ≠ totals %+v", tier, sum, tot)
		}
		if tier == workforce.TierFree && tot.Locked == 0 {
			t.Error("free run shows no locked rules")
		}
		if !rep.RunBlocked || len(rep.StopRunBy) == 0 || rep.StopRunBy[0].RuleID != "INTE-001" {
			t.Errorf("%s stop-run: %+v", tier, rep.StopRunBy)
		}
		// register_blocks lists only what is withheld (WithholdsRegister: a
		// missing name). INTE-016 is flagged register-blocking in the owner's
		// sheet but advisory, so it is a finding and not a register block.
		for _, b := range rep.RegisterBlocks {
			if !WithholdsRegister(b.RuleID) {
				t.Errorf("%s register_blocks lists %s, which withholds nothing", tier, b.RuleID)
			}
		}
		dup := false
		for _, x := range rep.Findings {
			dup = dup || x.RuleID == "INTE-016"
		}
		if !dup {
			t.Errorf("%s: INTE-016 is no longer a finding", tier)
		}
		if len(rep.Buckets) == 0 {
			t.Error("no exception buckets")
		}
		for _, x := range rep.Findings {
			if x.RuleID == "" || x.LegalRef == "" || x.Rule.Status == "" {
				t.Errorf("finding without rule metadata: %+v", x)
				break
			}
		}
	}
	// a PF register is blocked by INTE-016; a wage register is not
	blocks := []workforce.RuleBlock{{RuleID: "INTE-016", Registers: []string{"PF Register"}, LocationID: "L1", Period: "2026-08"}}
	if len(RegisterBlockedBy(blocks, workforce.FormatEntry{ActCode: "pf", Title: "PF register", Kind: "register"}, "L1", "2026-08")) != 1 {
		t.Error("PF register not blocked")
	}
	if len(RegisterBlockedBy(blocks, workforce.FormatEntry{ActCode: "se", Title: "Register of wages", Kind: "register"}, "L1", "2026-08")) != 0 {
		t.Error("wage register wrongly blocked")
	}
	if len(RegisterBlockedBy(blocks, workforce.FormatEntry{ActCode: "pf", Title: "PF register", Kind: "register"}, "L2", "2026-08")) != 0 {
		t.Error("other location wrongly blocked")
	}
}

// TestRuleDocs regenerates docs/research/VALIDATION_RULES.md tables when
// RECORDS_UPDATE_DOCS=1 and otherwise checks that the committed table
// lists every rule id.
func TestRuleDocs(t *testing.T) {
	path := "../../docs/research/VALIDATION_RULES.md"
	if os.Getenv("RECORDS_UPDATE_DOCS") == "1" {
		if err := os.WriteFile(path, []byte(RuleDocMarkdown()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Skip("docs not generated")
	}
	for _, r := range ruleCat.Rules {
		if !strings.Contains(string(b), "| "+r.ID+" |") {
			t.Errorf("%s missing from VALIDATION_RULES.md (run with RECORDS_UPDATE_DOCS=1)", r.ID)
		}
	}
}

func TestRuleTablesLoad(t *testing.T) {
	if n := len(ruleMW.Entries); n < 1000 {
		t.Errorf("owner minimum-wage rows %d", n)
	}
	// Maharashtra Shops & Commercial Zone I unskilled, Jul–Dec 2026: 14155 in the
	// owner's matrix (and in docs/research/parameters.json).
	fl, ok := ruleMWLookup("Maharashtra", "Zone I", "unskilled", "", ruleSchedShops, "2026-08-01")
	if !ok || fl.monthly == nil {
		t.Fatal("MH lookup failed")
	}
	if got := money(fl.monthly); got != "13921.00" && got != "14155.00" {
		t.Errorf("MH shops unskilled Zone I = %s", got)
	}
	if _, ok := ruleMWLookup("Lakshadweep", "", "unskilled", "", "", "2026-08-01"); ok {
		t.Error("Lakshadweep has no owner table")
	}
	cur, _ := ruleLWFFor("Maharashtra")
	if cur == nil || cur.Employee == nil || *cur.Employee != 25 || fmt.Sprint(cur.DeductionMonths) != "[6 12]" {
		t.Errorf("MH LWF %+v", cur)
	}
	if lp := ruleLeaveFor("Karnataka"); lp == nil || lp.DaysPerLeaveDay != "20" || !lp.ActVerified {
		t.Errorf("KA leave %+v", lp)
	}
	if n := ruleNFHFor("Karnataka"); n == nil || len(n.FixedDates) == 0 {
		t.Errorf("KA NFH %+v", n)
	}
	var doc map[string]any
	if err := json.Unmarshal(ruleCatalogueJSON, &doc); err != nil {
		t.Fatal(err)
	}
}
