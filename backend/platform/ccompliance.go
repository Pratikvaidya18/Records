// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Contractor compliance status for the principal employer (workstream Y,
// first slice). CLRA ss.20-21 make the principal employer answerable when
// a contractor does not pay wages in time or keep its licence; this view
// gives the principal-employer login of a contractor tenant (workstream A's
// principal_employer role, scoped to its sites) a RAG status per contract,
// per site and per month, with the reasons, computed from the data the
// contractor keeps in Records: the CLRA licence and its validity on the
// site profile, workers assigned to the contract in the month against the
// licence's worker limit, and the wage payment dates of those workers.
//
//	GET /api/v2/cc/dashboard?period=YYYY-MM   cc.read
//
// The RAG thresholds, wage due day and expiry warning come from the
// organisation's contractor-compliance settings (ccompliance_store.go);
// they are not constants here. Document uploads, challan reconciliation,
// minimum-wage checks and the payment-release recommendation are later
// slices (docs/project/CONTRACTS_PHASE2.md, workstream Y).

import (
	"net/http"
	"sort"
	"time"

	"interim-registers/workforce"
)

func (s *Server) registerContractorComplianceRoutes() {
	s.router.addCap("GET", "/cc/dashboard", "cc.read", s.handleCCDashboard)
}

// CCIssue is one reason behind a RAG status.
type CCIssue struct {
	Check    string `json:"check"`    // licence | licence_validity | headcount | wage_data | wages_paid
	Severity string `json:"severity"` // critical | major | minor
	Message  string `json:"message"`
}

// CCContractStatus is one contract's status for one month.
type CCContractStatus struct {
	ContractID      string    `json:"contract_id"`
	WorkOrder       string    `json:"work_order"`
	LocationID      string    `json:"location_id"`
	LocationName    string    `json:"location_name"`
	LicenceNo       string    `json:"licence_no"`
	LicenceValidTo  string    `json:"licence_valid_to"`
	HeadcountCap    int       `json:"headcount_cap"`
	Deployed        int       `json:"deployed"`
	WorkersWithWage int       `json:"workers_with_wages"`
	PaidLate        int       `json:"paid_late"`
	RAG             string    `json:"rag"`
	Issues          []CCIssue `json:"issues"`
}

// ccInput is everything one contract's check needs (pure function input).
type ccInput struct {
	Contract     Contract
	Period       string
	Today        string
	LicenceTo    string
	Assigned     []string // employee codes on the contract in the month
	Months       map[string]workforce.MonthRecord
	Settings     CCSettings
	LocationName string
}

// ccWageDue is the date wages for period must be paid by.
func ccWageDue(period string, day int) string {
	return periodStart(period).AddDate(0, 1, day-1).Format("2006-01-02")
}

// ccCheckContract computes the issues and RAG of one contract and month.
func ccCheckContract(in ccInput) CCContractStatus {
	c, set := in.Contract, in.Settings
	out := CCContractStatus{ContractID: c.ID, WorkOrder: c.WorkOrder, LocationID: c.LocationID, LocationName: in.LocationName,
		LicenceNo: c.Licences["clra_licence"], LicenceValidTo: in.LicenceTo, HeadcountCap: c.HeadcountCap, Deployed: len(in.Assigned), Issues: []CCIssue{}}
	add := func(check, sev, msg string) {
		out.Issues = append(out.Issues, CCIssue{Check: check, Severity: sev, Message: msg})
	}
	monthEnd := periodStart(in.Period).AddDate(0, 1, -1).Format("2006-01-02")
	switch {
	case out.LicenceNo == "":
		add("licence", "critical", "No CLRA licence number is recorded for this contract.")
	case in.LicenceTo == "":
		add("licence_validity", "major", "The CLRA licence's validity is not recorded on the site profile.")
	case in.LicenceTo < monthEnd:
		add("licence_validity", "critical", "The CLRA licence expired on "+in.LicenceTo+", before the end of "+in.Period+".")
	default:
		warn := time.Now().UTC()
		if t, err := time.Parse("2006-01-02", in.Today); err == nil {
			warn = t
		}
		if in.LicenceTo < warn.AddDate(0, 0, set.ExpiryWarnDays).Format("2006-01-02") {
			add("licence_validity", "minor", "The CLRA licence expires on "+in.LicenceTo+"; apply for renewal.")
		}
	}
	if c.HeadcountCap > 0 && out.Deployed > c.HeadcountCap {
		add("headcount", "critical", "Workers deployed ("+itoaH(out.Deployed)+") exceed the licence limit ("+itoaH(c.HeadcountCap)+").")
	}
	due := ccWageDue(in.Period, set.WageDueDay)
	noDate := 0
	for _, code := range in.Assigned {
		m, ok := in.Months[code]
		if !ok {
			continue
		}
		out.WorkersWithWage++
		switch {
		case m.PaymentDate == "":
			noDate++
		case m.PaymentDate > due:
			out.PaidLate++
		}
	}
	switch {
	case out.Deployed == 0:
		add("wage_data", "major", "No workers are assigned to this contract for "+in.Period+".")
	case out.WorkersWithWage < out.Deployed:
		add("wage_data", "major", itoaH(out.Deployed-out.WorkersWithWage)+" assigned worker(s) have no wage record for "+in.Period+".")
	}
	if out.PaidLate > 0 {
		add("wages_paid", "critical", itoaH(out.PaidLate)+" worker(s) were paid after the due date "+due+".")
	}
	if noDate > 0 {
		add("wages_paid", "minor", itoaH(noDate)+" wage record(s) have no payment date.")
	}
	out.RAG = ccRAG(out.Issues, set)
	return out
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

// ccLatestMonths returns the latest dataset's month records for period.
func (s *Server) ccLatestMonths(orgID, period string) (map[string]workforce.MonthRecord, error) {
	dss, err := s.repo.ListDatasets(orgID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(dss, func(i, j int) bool { return dss[i].CreatedAt.After(dss[j].CreatedAt) })
	out := map[string]workforce.MonthRecord{}
	for _, d := range dss {
		for _, m := range d.Months {
			if m.Period == period {
				out[m.EmployeeCode] = m
			}
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return out, nil
}

func (s *Server) handleCCDashboard(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	period := r.URL.Query().Get("period")
	if period == "" {
		period = s.now().AddDate(0, -1, 0).Format("2006-01")
	}
	if !validPeriod(period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	cs, err := s.repo.ListContracts(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	as, err := s.repo.ListAssignments(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	profiles, _ := s.repo.LocationProfiles(a.Org.ID)
	months, err := s.ccLatestMonths(a.Org.ID, period)
	if err != nil {
		return repoErr(err)
	}
	locName := map[string]string{}
	for _, l := range locs {
		locName[l.ID] = l.Name
	}
	set := s.ccSettingsFor(a.Org.ID)
	today := s.now().Format("2006-01-02")
	type siteView struct {
		LocationID   string `json:"location_id"`
		LocationName string `json:"location_name"`
		RAG          string `json:"rag"`
		Contracts    int    `json:"contracts"`
		Issues       int    `json:"issues"`
	}
	sites := map[string]*siteView{}
	rows := []CCContractStatus{}
	counts := map[string]int{"green": 0, "amber": 0, "red": 0}
	start, end := period+"-01", periodStart(period).AddDate(0, 1, -1).Format("2006-01-02")
	for _, c := range cs {
		if !a.inScope(c.LocationID) || !contractPeriodsOverlap(c.StartDate, c.EndDate, start, end) {
			continue
		}
		var assigned []string
		for _, x := range as {
			if x.ContractID == c.ID && x.PeriodFrom <= period && period <= x.PeriodTo {
				assigned = append(assigned, x.EmployeeCode)
			}
		}
		st := ccCheckContract(ccInput{Contract: c, Period: period, Today: today, LicenceTo: profiles[c.LocationID].RegValidTo["clra_licence"],
			Assigned: assigned, Months: months, Settings: set, LocationName: locName[c.LocationID]})
		rows = append(rows, st)
		counts[st.RAG]++
		sv := sites[c.LocationID]
		if sv == nil {
			sv = &siteView{LocationID: c.LocationID, LocationName: locName[c.LocationID], RAG: "green"}
			sites[c.LocationID] = sv
		}
		sv.RAG = ccWorse(sv.RAG, st.RAG)
		sv.Contracts++
		sv.Issues += len(st.Issues)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if ccRAGRank[rows[i].RAG] != ccRAGRank[rows[j].RAG] {
			return ccRAGRank[rows[i].RAG] > ccRAGRank[rows[j].RAG]
		}
		return rows[i].LocationName+rows[i].WorkOrder < rows[j].LocationName+rows[j].WorkOrder
	})
	siteList := []siteView{}
	for _, v := range sites {
		siteList = append(siteList, *v)
	}
	sort.Slice(siteList, func(i, j int) bool { return siteList[i].LocationName < siteList[j].LocationName })
	writeJSON(w, http.StatusOK, map[string]any{"period": period, "contracts": rows, "sites": siteList, "counts": counts,
		"settings": map[string]any{"version": set.Version, "wage_due_day": set.WageDueDay, "expiry_warn_days": set.ExpiryWarnDays,
			"red_critical": set.RedCritical, "red_major": set.RedMajor, "amber_major": set.AmberMajor, "amber_minor": set.AmberMinor},
		"note": "Status from the data kept in Records: licence and validity, workers assigned against the licence limit, and wage payment dates. Document uploads and challan checks are not part of this view yet."})
	return nil
}
