// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Contractor compliance for principal employers (workstream Y). CLRA
// ss.20-21 make the principal employer answerable when a contractor does
// not pay wages in time or keep its licence. An engagement is workstream
// A's Contract; the principal employer reads it through A's
// principal_employer role (scoped to its sites) and the contractor's team
// and invited contractor users upload the monthly documents
// (ccompliance_portal.go).
//
// Each contract and month is checked against the configured checklist
// (ccompliance_store.go, K's registry):
//   - each document present, for the period, valid and not rejected;
//   - the CLRA licence in force and the workers deployed within its limit;
//   - PF and ESI challans reconciled with the contributions in the wage
//     records kept in Records;
//   - minimum wages of the contract workers (F's validation engine);
//   - wages paid by the due day.
//
// The result is a RAG status with reasons per contract, per site and per
// month, a six-month trend, and an advisory payment-release
// recommendation (hold / release with conditions / release). Records never
// holds or releases a payment.
//
//	GET /api/v2/cc/dashboard?period=           cc.read
//	GET /api/v2/cc/contracts/{id}?period=      cc.read   drill-down, trend, recommendation
//	GET /api/v2/cc/report.xlsx|report.pdf      cc.read   (ccompliance_report.go)

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

func (s *Server) registerContractorComplianceRoutes() {
	rt := s.router
	rt.addCap("GET", "/cc/dashboard", "cc.read", s.handleCCDashboard)
	rt.addCap("GET", "/cc/contracts/{id}", "cc.read", s.handleCCContract)
	rt.addCap("GET", "/cc/report.xlsx", "cc.read", s.handleCCReportXLSX)
	rt.addCap("GET", "/cc/report.pdf", "cc.read", s.handleCCReportPDF)
	rt.addCap("POST", "/cc/documents/{id}/review", "cc.review", s.handleCCReview)
	s.registerCCPortalRoutes()
	s.registerCCPERoutes() // one principal-employer account across contractor tenants (ccompliance_pe.go)
}

// CCIssue is one reason behind a RAG status.
type CCIssue struct {
	Check    string `json:"check"`    // an item key, or licence_validity | headcount | wage_data | wages_paid | pf_reconcile | esi_reconcile | minimum_wages
	Severity string `json:"severity"` // critical | major | minor
	Message  string `json:"message"`
}

// CCItemStatus is one checklist item's state for one contract and month.
type CCItemStatus struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Status     string `json:"status"` // ok | pending | missing | invalid | rejected | from_records | not_applicable | off
	Due        string `json:"due,omitempty"`
	DocumentID string `json:"document_id,omitempty"`
	FileName   string `json:"file_name,omitempty"`
	Review     string `json:"review,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

// CCContractStatus is one contract's status for one month.
type CCContractStatus struct {
	ContractID      string         `json:"contract_id"`
	WorkOrder       string         `json:"work_order"`
	PrincipalName   string         `json:"principal_employer_name"`
	LocationID      string         `json:"location_id"`
	LocationName    string         `json:"location_name"`
	Period          string         `json:"period"`
	LicenceNo       string         `json:"licence_no"`
	LicenceValidTo  string         `json:"licence_valid_to"`
	HeadcountCap    int            `json:"headcount_cap"`
	Deployed        int            `json:"deployed"`
	WorkersWithWage int            `json:"workers_with_wages"`
	PaidLate        int            `json:"paid_late"`
	MWFindings      int            `json:"minimum_wage_findings"`
	MWChecked       bool           `json:"minimum_wages_checked"`
	PFExpected      string         `json:"pf_expected,omitempty"`
	ESIExpected     string         `json:"esi_expected,omitempty"`
	Items           []CCItemStatus `json:"items"`
	Missing         int            `json:"missing"`
	RAG             string         `json:"rag"`
	Issues          []CCIssue      `json:"issues"`
}

// ccInput is everything one contract's check needs (pure function input).
type ccInput struct {
	Contract     Contract
	Period       string
	Today        string
	LicenceTo    string // from the site profile; an uploaded licence's validity wins
	Assigned     []string
	Months       map[string]workforce.MonthRecord
	Employees    map[string]workforce.Employee // assigned workers' masters (UAN, ESI number)
	Docs         []CCDocument                  // the contract's current documents, any period
	MWFindings   int
	MWChecked    bool
	Settings     CCSettings
	LocationName string
}

// ccDue is day `day` of the month after period.
func ccDue(period string, day int) string {
	return periodStart(period).AddDate(0, 1, day-1).Format("2006-01-02")
}

func ccMonthEnd(period string) string {
	return periodStart(period).AddDate(0, 1, -1).Format("2006-01-02")
}

// ccSum adds exact INR amounts from records; ok is false when any amount
// for key is present but malformed.
func ccSum(ms []workforce.MonthRecord, get func(workforce.MonthRecord) []string) (int64, bool) {
	var t int64
	for _, m := range ms {
		for _, v := range get(m) {
			if v == "" {
				continue
			}
			p, err := parseMoney(v)
			if err != nil {
				return 0, false
			}
			t += p
		}
	}
	return t, true
}

// ccLatestDoc picks the newest document for an item: for a monthly item
// one of the period, for a standing document the newest of any period.
func ccLatestDoc(docs []CCDocument, key, period string, monthly bool) *CCDocument {
	var best *CCDocument
	for i := range docs {
		d := &docs[i]
		if d.ItemKey != key || (monthly && d.Period != period) || (!monthly && d.Period > period) {
			continue
		}
		if best == nil || d.UploadedAt.After(best.UploadedAt) {
			best = d
		}
	}
	return best
}

func ccApplies(it CCChecklistItem, c Contract) bool {
	switch it.Applies {
	case "bocw":
		return c.Licences["bocw_registration"] != ""
	case "ismw":
		return c.Licences["ismw_licence"] != ""
	}
	return true
}

// ccCheckContract computes items, issues and RAG of one contract and month.
func ccCheckContract(in ccInput) CCContractStatus {
	c, set := in.Contract, in.Settings
	out := CCContractStatus{ContractID: c.ID, WorkOrder: c.WorkOrder, PrincipalName: c.PrincipalEmployerName, LocationID: c.LocationID, LocationName: in.LocationName,
		Period: in.Period, LicenceNo: c.Licences["clra_licence"], LicenceValidTo: in.LicenceTo, HeadcountCap: c.HeadcountCap, Deployed: len(in.Assigned),
		MWFindings: in.MWFindings, MWChecked: in.MWChecked, Items: []CCItemStatus{}, Issues: []CCIssue{}}
	add := func(check, sev, msg string) {
		out.Issues = append(out.Issues, CCIssue{Check: check, Severity: sev, Message: msg})
	}
	monthStart, monthEnd := in.Period+"-01", ccMonthEnd(in.Period)
	today := in.Today
	warnBy := today
	if t, err := time.Parse("2006-01-02", today); err == nil {
		warnBy = t.AddDate(0, 0, set.ExpiryWarnDays).Format("2006-01-02")
	}

	// wage data of the assigned workers
	var recs []workforce.MonthRecord
	noDate := 0
	wageDue := ccDue(in.Period, set.WageDueDay)
	for _, code := range in.Assigned {
		m, ok := in.Months[code]
		if !ok {
			continue
		}
		recs = append(recs, m)
		switch {
		case m.PaymentDate == "":
			noDate++
		case m.PaymentDate > wageDue:
			out.PaidLate++
		}
	}
	out.WorkersWithWage = len(recs)

	// licence: an uploaded licence (accepted or pending) overrides the profile
	if d := ccLatestDoc(in.Docs, "clra_licence", in.Period, false); d != nil && d.Review != "rejected" {
		if d.ValidTo != "" {
			out.LicenceValidTo = d.ValidTo
		}
		if d.Reference != "" {
			out.LicenceNo = d.Reference
		}
		if d.Headcount > 0 {
			out.HeadcountCap = d.Headcount
		}
	}
	switch {
	case out.LicenceNo == "":
		add("licence_validity", "critical", "No CLRA licence number is recorded for this contract.")
	case out.LicenceValidTo == "":
		add("licence_validity", "major", "The CLRA licence's validity is not recorded.")
	case out.LicenceValidTo < monthEnd:
		add("licence_validity", "critical", "The CLRA licence expired on "+out.LicenceValidTo+", before the end of "+in.Period+".")
	case out.LicenceValidTo < warnBy:
		add("licence_validity", "minor", "The CLRA licence expires on "+out.LicenceValidTo+"; apply for renewal.")
	}

	// checklist
	for _, it := range set.Checklist {
		st := CCItemStatus{Key: it.Key, Label: it.Label}
		monthly := it.DueDay > 0
		if monthly {
			st.Due = ccDue(in.Period, it.DueDay)
		}
		switch {
		case !it.Enabled:
			st.Status = "off"
			out.Items = append(out.Items, st)
			continue
		case !ccApplies(it, c):
			st.Status = "not_applicable"
			out.Items = append(out.Items, st)
			continue
		}
		d := ccLatestDoc(in.Docs, it.Key, in.Period, monthly)
		if d != nil {
			st.DocumentID, st.FileName, st.Review = d.ID, d.FileName, d.Review
		}
		fail := func(status, msg string) {
			st.Status, st.Detail = status, msg
			add(it.Key, it.Severity, msg)
		}
		switch {
		case d == nil && it.Key == "registers" && len(recs) > 0:
			st.Status, st.Detail = "from_records", "Wage and attendance data for "+itoaH(len(recs))+" worker(s) is in Records; the registers are generated from it."
		case d == nil && it.Key == "headcount" && out.Deployed > 0:
			st.Status, st.Detail = "from_records", itoaH(out.Deployed)+" worker(s) assigned to the contract in Records."
		case d == nil && monthly && today <= st.Due:
			st.Status, st.Detail = "pending", "Due "+st.Due+"."
		case d == nil && monthly:
			fail("missing", it.Label+" not uploaded (due "+st.Due+").")
		case d == nil:
			fail("missing", it.Label+" not uploaded.")
		case d.Review == "rejected":
			fail("rejected", it.Label+" was rejected by the principal employer"+ccNote(d.ReviewNote)+".")
		case it.Fields == "validity" && (d.ValidTo == "" || d.ValidTo < monthEnd || (d.ValidFrom != "" && d.ValidFrom > monthStart)):
			fail("invalid", it.Label+" does not cover "+in.Period+" (valid "+ccOr(d.ValidFrom, "?")+" to "+ccOr(d.ValidTo, "?")+").")
		case it.Fields == "amount_paid" && (d.PaidOn == "" || d.PaidOn < monthStart || d.PaidOn > ccDue(in.Period, 28)):
			fail("invalid", it.Label+": payment date "+ccOr(d.PaidOn, "missing")+" is not for "+in.Period+".")
		default:
			st.Status = "ok"
			if d.StatementOnly {
				st.Detail = "Details loaded in bulk; the proof file is still to be uploaded."
				add(it.Key, "minor", it.Label+": details given, proof file not uploaded yet.")
			}
			if it.Fields == "validity" && d.ValidTo < warnBy {
				st.Detail = "Expires " + d.ValidTo + "."
				add(it.Key, "minor", it.Label+" expires on "+d.ValidTo+".")
			}
			if it.Fields == "amount_paid" && monthly && d.PaidOn > st.Due {
				sev := "major"
				if it.Key == "wage_proof" {
					sev = "critical"
				}
				st.Detail = "Paid " + d.PaidOn + ", after the due date " + st.Due + "."
				add(it.Key, sev, it.Label+": paid on "+d.PaidOn+", after the due date "+st.Due+".")
			}
			if it.Key == "headcount" && d.Headcount > out.Deployed {
				out.Deployed = d.Headcount
			}
		}
		if st.Status == "missing" || st.Status == "invalid" || st.Status == "rejected" {
			out.Missing++
		}
		out.Items = append(out.Items, st)
	}

	if out.HeadcountCap > 0 && out.Deployed > out.HeadcountCap {
		add("headcount", "critical", "Workers deployed ("+itoaH(out.Deployed)+") exceed the licence limit ("+itoaH(out.HeadcountCap)+").")
	}
	switch {
	case len(in.Assigned) == 0:
		add("wage_data", "major", "No workers are assigned to this contract for "+in.Period+".")
	case len(recs) < len(in.Assigned):
		add("wage_data", "major", itoaH(len(in.Assigned)-len(recs))+" assigned worker(s) have no wage record for "+in.Period+".")
	}
	if out.PaidLate > 0 {
		add("wages_paid", "critical", itoaH(out.PaidLate)+" worker(s) were paid after the due date "+wageDue+".")
	}
	if noDate > 0 {
		add("wages_paid", "minor", itoaH(noDate)+" wage record(s) have no payment date.")
	}
	if in.MWFindings > 0 {
		add("minimum_wages", "critical", itoaH(in.MWFindings)+" minimum-wage finding(s) for the contract workers in "+in.Period+".")
	}
	if len(recs) > 0 {
		ccReconcile(&out, in, recs, add)
	}
	out.RAG = ccRAG(out.Issues, set)
	return out
}

// ccReconcile compares the PF and ESI challans with the contributions in
// the wage records: employee deductions plus the employer contributions
// when the data carries them (EPF account share, pension and EDLI for PF).
// Without employer figures only the employees' share can be checked, so
// the challan must be at least that.
func ccReconcile(out *CCContractStatus, in ccInput, recs []workforce.MonthRecord, add func(string, string, string)) {
	type part struct {
		item, check, label string
		emp                []string
	}
	for _, p := range []part{{"pf_challan", "pf_reconcile", "PF", []string{"pf_epf", "eps", "edli"}}, {"esi_challan", "esi_reconcile", "ESI", []string{"esi"}}} {
		ee, ok1 := ccSum(recs, func(m workforce.MonthRecord) []string {
			return []string{m.Deductions[strings.TrimSuffix(p.item, "_challan")]}
		})
		er, ok2 := ccSum(recs, func(m workforce.MonthRecord) []string {
			var v []string
			for _, k := range p.emp {
				v = append(v, m.Employer[k])
			}
			return v
		})
		if !ok1 || !ok2 || ee+er == 0 {
			continue
		}
		expected := ee + er
		if p.item == "pf_challan" {
			out.PFExpected = fmtMoney(expected)
		} else {
			out.ESIExpected = fmtMoney(expected)
		}
		d := ccLatestDoc(in.Docs, p.item, in.Period, true)
		if d != nil && d.Review != "rejected" && d.Statutory != nil {
			if probs := ccReconcileStat(d.Statutory, p.label+" "+map[string]string{ccFormatECR: "ECR", ccFormatESIC: "contribution file"}[d.Statutory.Format], in.Employees, ccRecsByCode(recs), in.Settings.ChallanTolerance); len(probs) > 0 {
				msg := fmt.Sprintf("%d difference(s) between the %s file and the wage records: %s", len(probs), p.label, strings.Join(ccFirst(probs, 5), "; "))
				add(p.check, "major", truncate(msg, 900))
			}
			continue
		}
		if d == nil || d.Review == "rejected" || d.Amount == "" {
			continue
		}
		got, err := parseMoney(d.Amount)
		if err != nil {
			continue
		}
		tol := in.Settings.ChallanTolerance
		switch {
		case er == 0 && got+tol < ee:
			add(p.check, "major", p.label+" challan ₹"+fmtMoney(got)+" is less than the employees' share ₹"+fmtMoney(ee)+" deducted in the wage records (employer share not in the data).")
		case er > 0 && (got-expected > tol || expected-got > tol):
			add(p.check, "major", p.label+" challan ₹"+fmtMoney(got)+" differs from ₹"+fmtMoney(expected)+" computed from the wage records (tolerance ₹"+fmtMoney(tol)+").")
		}
	}
}

func ccRecsByCode(recs []workforce.MonthRecord) map[string]workforce.MonthRecord {
	out := make(map[string]workforce.MonthRecord, len(recs))
	for _, r := range recs {
		out[r.EmployeeCode] = r
	}
	return out
}

func ccFirst(xs []string, n int) []string {
	if len(xs) <= n {
		return xs
	}
	return append(append([]string(nil), xs[:n]...), fmt.Sprintf("and %d more", len(xs)-n))
}

func ccNote(n string) string {
	if n == "" {
		return ""
	}
	return ": " + n
}

func ccOr(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// ccRAG applies the settings' thresholds.
func ccRAG(issues []CCIssue, set CCSettings) string {
	n := map[string]int{}
	for _, i := range issues {
		n[i.Severity]++
	}
	switch {
	case n["critical"] >= set.RedCritical || n["major"] >= set.RedMajor:
		return "red"
	case n["major"] >= set.AmberMajor || n["minor"] >= set.AmberMinor:
		return "amber"
	}
	return "green"
}

var ccRAGRank = map[string]int{"green": 0, "amber": 1, "red": 2}

func ccWorse(a, b string) string {
	if ccRAGRank[b] > ccRAGRank[a] {
		return b
	}
	return a
}

// CCRecommendation is advisory only: payment decisions stay with the
// principal employer.
type CCRecommendation struct {
	Action     string   `json:"action"` // hold | release_with_conditions | release
	Label      string   `json:"label"`
	Reasons    []string `json:"reasons"`
	Conditions []string `json:"conditions,omitempty"`
	Advisory   string   `json:"advisory"`
}

const ccAdvisory = "Advisory only. Records does not hold or release payments; the decision stays with the principal employer."

func ccRecommend(st CCContractStatus, set CCSettings) CCRecommendation {
	r := CCRecommendation{Advisory: ccAdvisory, Reasons: []string{}}
	var crit, other []string
	for _, i := range st.Issues {
		if i.Severity == "critical" {
			crit = append(crit, i.Message)
		} else {
			other = append(other, i.Message)
		}
	}
	switch {
	case st.RAG == "red" && set.HoldOnRed:
		r.Action, r.Label = "hold", "Hold payment"
		r.Reasons = append(crit, other...)
	case st.RAG == "green":
		r.Action, r.Label = "release", "Release"
		r.Reasons = []string{"Every configured check passed for " + st.Period + "."}
	default:
		r.Action, r.Label = "release_with_conditions", "Release with conditions"
		r.Reasons = append(crit, other...)
		r.Conditions = append(append([]string(nil), crit...), other...)
	}
	return r
}

// ---------- data loading ----------

// ccMWCheck runs F's validation engine on the contract workers' records
// and counts the minimum-wage findings. Tests replace it.
var ccMWCheck = func(s *Server, orgID string, ds workforce.Dataset, locs []workforce.Location, period string) (int, bool) {
	rep, err := safeCall(func() workforce.ValidationReport {
		return s.compFor(orgID).Validate(ds, locs, []string{period}, workforce.TierPremium)
	})
	if err != nil {
		return 0, false
	}
	n := 0
	for _, f := range rep.Findings {
		if f.Family == "wages_minimum" || strings.HasPrefix(f.Check, "min_wage") {
			n++
		}
	}
	return n, true
}

// ccOrgData is one org's data for the checks, loaded once per request.
type ccOrgData struct {
	contracts []Contract
	assigns   []Assignment
	locs      map[string]workforce.Location
	profiles  map[string]LocationProfile
	docs      []CCDocument
	datasets  []workforce.Dataset
	set       CCSettings
	today     string
}

func (s *Server) ccLoad(orgID string) (*ccOrgData, error) {
	d := &ccOrgData{locs: map[string]workforce.Location{}, today: s.now().Format("2006-01-02"), set: s.ccSettingsFor(orgID)}
	var err error
	if d.contracts, err = s.repo.ListContracts(orgID); err != nil {
		return nil, err
	}
	if d.assigns, err = s.repo.ListAssignments(orgID); err != nil {
		return nil, err
	}
	ls, err := s.repo.ListLocations(orgID)
	if err != nil {
		return nil, err
	}
	for _, l := range ls {
		d.locs[l.ID] = l
	}
	d.profiles, _ = s.repo.LocationProfiles(orgID)
	if d.docs, err = s.ccDocuments(orgID, ""); err != nil {
		return nil, err
	}
	if d.datasets, err = s.repo.ListDatasets(orgID); err != nil {
		return nil, err
	}
	sort.SliceStable(d.datasets, func(i, j int) bool { return d.datasets[i].CreatedAt.After(d.datasets[j].CreatedAt) })
	return d, nil
}

// dataset returns the newest dataset with records for period.
func (d *ccOrgData) dataset(period string) *workforce.Dataset {
	for i := range d.datasets {
		for _, m := range d.datasets[i].Months {
			if m.Period == period {
				return &d.datasets[i]
			}
		}
	}
	return nil
}

func (s *Server) ccStatus(orgID string, d *ccOrgData, c Contract, period string) CCContractStatus {
	var assigned []string
	for _, x := range d.assigns {
		if x.ContractID == c.ID && x.PeriodFrom <= period && period <= x.PeriodTo {
			assigned = append(assigned, x.EmployeeCode)
		}
	}
	months := map[string]workforce.MonthRecord{}
	emps := map[string]workforce.Employee{}
	mw, checked := 0, false
	if ds := d.dataset(period); ds != nil {
		in := map[string]bool{}
		for _, a := range assigned {
			in[a] = true
		}
		sub := workforce.Dataset{ID: ds.ID, OrgID: ds.OrgID, Name: ds.Name, Origin: ds.Origin, Periods: []string{period}, CreatedAt: ds.CreatedAt}
		for _, m := range ds.Months {
			if m.Period == period && in[m.EmployeeCode] {
				months[m.EmployeeCode] = m
				sub.Months = append(sub.Months, m)
			}
		}
		for _, e := range ds.Employees {
			if in[e.Code] {
				sub.Employees = append(sub.Employees, e)
				emps[e.Code] = e
			}
		}
		if len(sub.Months) > 0 {
			var locs []workforce.Location
			seen := map[string]bool{}
			for _, m := range sub.Months {
				if l, ok := d.locs[m.LocationID]; ok && !seen[l.ID] {
					seen[l.ID] = true
					locs = append(locs, l)
				}
			}
			mw, checked = ccMWCheck(s, orgID, sub, locs, period)
		}
	}
	var docs []CCDocument
	for _, x := range d.docs {
		if x.ContractID == c.ID {
			docs = append(docs, x)
		}
	}
	return ccCheckContract(ccInput{Contract: c, Period: period, Today: d.today, LicenceTo: d.profiles[c.LocationID].RegValidTo["clra_licence"],
		Assigned: assigned, Months: months, Employees: emps, Docs: docs, MWFindings: mw, MWChecked: checked, Settings: d.set, LocationName: d.locs[c.LocationID].Name})
}

// ccVisible lists the contracts the caller may read: in scope, and for an
// invited contractor user only those on their access list.
func (s *Server) ccVisible(a *authCtx, cs []Contract) []Contract {
	var allow map[string]bool
	if a.Role.ID == ccContractorUserRole {
		allow = map[string]bool{}
		for _, id := range s.ccAccessFor(a.Org.ID, a.User.ID) {
			allow[id] = true
		}
	}
	var out []Contract
	for _, c := range cs {
		if a.inScope(c.LocationID) && (allow == nil || allow[c.ID]) {
			out = append(out, c)
		}
	}
	return out
}

func (s *Server) ccPeriod(r *http.Request) (string, *apiError) {
	p := r.URL.Query().Get("period")
	if p == "" {
		p = s.now().AddDate(0, -1, 0).Format("2006-01")
	}
	if !validPeriod(p) {
		return "", errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	return p, nil
}

// ccTrendPeriods are the six months ending at period.
func ccTrendPeriods(period string) []string {
	t := periodStart(period)
	var out []string
	for i := 5; i >= 0; i-- {
		out = append(out, t.AddDate(0, -i, 0).Format("2006-01"))
	}
	return out
}

func ccActive(c Contract, period string) bool {
	return contractPeriodsOverlap(c.StartDate, c.EndDate, period+"-01", ccMonthEnd(period))
}

// ccDashboardData builds the dashboard body (also used by the report).
type ccSiteView struct {
	LocationID   string   `json:"location_id"`
	LocationName string   `json:"location_name"`
	RAG          string   `json:"rag"`
	Contracts    int      `json:"contracts"`
	Issues       int      `json:"issues"`
	Missing      int      `json:"missing"`
	Trend        []string `json:"trend"`
}

type ccDashboard struct {
	Period    string                      `json:"period"`
	OrgName   string                      `json:"org_name"`
	Contracts []CCContractStatus          `json:"contracts"`
	Sites     []ccSiteView                `json:"sites"`
	Counts    map[string]int              `json:"counts"`
	Expiring  []map[string]string         `json:"expiring"`
	Trend     map[string][]string         `json:"trend"` // contract id → RAG for each trend period ("" when not active)
	Periods   []string                    `json:"trend_periods"`
	Recommend map[string]CCRecommendation `json:"-"`
	Settings  CCSettings                  `json:"settings"`
	Note      string                      `json:"note"`
}

func (s *Server) ccBuildDashboard(a *authCtx, period string) (*ccDashboard, *apiError) {
	d, err := s.ccLoad(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	out := &ccDashboard{Period: period, OrgName: a.Org.Name, Contracts: []CCContractStatus{}, Sites: []ccSiteView{}, Counts: map[string]int{"green": 0, "amber": 0, "red": 0},
		Expiring: []map[string]string{}, Trend: map[string][]string{}, Periods: ccTrendPeriods(period), Recommend: map[string]CCRecommendation{}, Settings: d.set,
		Note: "Advisory status from the documents uploaded and the data kept in Records. It is not a legal opinion; verify with your adviser."}
	sites := map[string]*ccSiteView{}
	siteTrend := map[string][]string{}
	for _, c := range s.ccVisible(a, d.contracts) {
		trend := make([]string, len(out.Periods))
		for i, p := range out.Periods {
			if ccActive(c, p) {
				trend[i] = s.ccStatus(a.Org.ID, d, c, p).RAG
			}
		}
		if !ccActive(c, period) {
			continue
		}
		st := s.ccStatus(a.Org.ID, d, c, period)
		out.Contracts = append(out.Contracts, st)
		out.Trend[c.ID] = trend
		out.Recommend[c.ID] = ccRecommend(st, d.set)
		out.Counts[st.RAG]++
		for _, i := range st.Issues {
			if i.Check == "licence_validity" && st.LicenceValidTo != "" {
				out.Expiring = append(out.Expiring, map[string]string{"contract_id": c.ID, "location_name": st.LocationName, "work_order": c.WorkOrder, "valid_to": st.LicenceValidTo, "message": i.Message})
				break
			}
		}
		sv := sites[c.LocationID]
		if sv == nil {
			sv = &ccSiteView{LocationID: c.LocationID, LocationName: st.LocationName, RAG: "green"}
			sites[c.LocationID] = sv
			siteTrend[c.LocationID] = make([]string, len(out.Periods))
		}
		sv.RAG = ccWorse(sv.RAG, st.RAG)
		sv.Contracts++
		sv.Issues += len(st.Issues)
		sv.Missing += st.Missing
		for i, r := range trend {
			if r != "" {
				siteTrend[c.LocationID][i] = ccWorse(ccOr(siteTrend[c.LocationID][i], "green"), r)
			}
		}
	}
	sort.SliceStable(out.Contracts, func(i, j int) bool {
		x, y := out.Contracts[i], out.Contracts[j]
		if ccRAGRank[x.RAG] != ccRAGRank[y.RAG] {
			return ccRAGRank[x.RAG] > ccRAGRank[y.RAG]
		}
		return x.LocationName+x.WorkOrder < y.LocationName+y.WorkOrder
	})
	for id, v := range sites {
		v.Trend = siteTrend[id]
		out.Sites = append(out.Sites, *v)
	}
	sort.Slice(out.Sites, func(i, j int) bool { return out.Sites[i].LocationName < out.Sites[j].LocationName })
	return out, nil
}

func (s *Server) handleCCDashboard(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	period, e := s.ccPeriod(r)
	if e != nil {
		return e
	}
	db, e := s.ccBuildDashboard(a, period)
	if e != nil {
		return e
	}
	recs := map[string]string{}
	for id, rc := range db.Recommend {
		recs[id] = rc.Action
	}
	writeJSON(w, http.StatusOK, map[string]any{"period": period, "contracts": db.Contracts, "sites": db.Sites, "counts": db.Counts, "expiring": db.Expiring,
		"trend": db.Trend, "trend_periods": db.Periods, "recommendations": recs, "settings": db.Settings, "note": db.Note})
	return nil
}

func (s *Server) handleCCContract(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	period, e := s.ccPeriod(r)
	if e != nil {
		return e
	}
	d, err := s.ccLoad(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	var c *Contract
	for _, x := range s.ccVisible(a, d.contracts) {
		if x.ID == p["id"] {
			x := x
			c = &x
		}
	}
	if c == nil {
		return errNotFoundAPI
	}
	st := s.ccStatus(a.Org.ID, d, *c, period)
	trend := []map[string]string{}
	for _, tp := range ccTrendPeriods(period) {
		rag := ""
		if ccActive(*c, tp) {
			rag = s.ccStatus(a.Org.ID, d, *c, tp).RAG
		}
		trend = append(trend, map[string]string{"period": tp, "rag": rag})
	}
	docs := []CCDocument{}
	for _, x := range d.docs {
		if x.ContractID == c.ID {
			docs = append(docs, x)
		}
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].UploadedAt.After(docs[j].UploadedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"status": st, "trend": trend, "recommendation": ccRecommend(st, d.set), "documents": docs,
		"contract": map[string]any{"id": c.ID, "work_order": c.WorkOrder, "principal_employer_name": c.PrincipalEmployerName, "start_date": c.StartDate, "end_date": c.EndDate,
			"nature_of_work": c.NatureOfWork, "headcount_cap": c.HeadcountCap, "location_name": st.LocationName}})
	return nil
}
