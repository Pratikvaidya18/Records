// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Analysis of a wage restructuring proposal for the review screen: the Code
// on Wages s.2(y) 50% test and the PF / ESI effect, before and after the
// proposed changes, computed by the same engine as F's restructuring report
// (Restructure). "After" is the applied dataset version once applied,
// otherwise the original with the proposal's changes laid over it in memory
// (nothing is stored). ESI: the base today is gross less the earnings the
// validator excludes (compliance.ESIExcludedEarnings); under the Code on
// Social Security s.2(88) it is the 50%-rule wages, compared with the ESI
// wage ceiling in force. Figures are for review only, not legal advice.
//
//	GET /modules/wages_restructuring/proposals/{id}/analysis   (module.read)

import (
	"math/big"
	"net/http"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

func (s *Server) registerWagesAnalysisRoutes() {
	s.router.addCap("GET", "/modules/"+wagesModuleID+"/proposals/{id}/analysis", "module.read", s.handleWagesAnalysis)
}

// wagesApplyChanges lays a proposal's changes over a copy of the dataset.
func wagesApplyChanges(ds workforce.Dataset, period string, changes []map[string]string) workforce.Dataset {
	out := ds
	out.Months = append([]workforce.MonthRecord(nil), ds.Months...)
	for _, c := range changes {
		for i, m := range out.Months {
			if m.EmployeeCode != c["employee_code"] || m.LocationID != c["location_id"] || m.Period != period {
				continue
			}
			m.Earnings = copyStrMap(m.Earnings)
			switch c["field"] {
			case "basic_pay":
				m.Earnings["basic"] = c["new"]
			case "gross_pay":
				m.Gross = c["new"]
			case "deduction":
				m.TotalDeduct = c["new"]
			case "paid_days":
				m.DaysPayable = c["new"]
			}
			out.Months[i] = m
		}
	}
	return out
}

func (s *Server) wagesParam(key, date string) string {
	if pl, ok := s.comp.(ParamLister); ok {
		for _, p := range pl.Parameters(date) {
			if p.Key == key {
				return p.Value
			}
		}
	}
	return ""
}

type wagesESIRow struct {
	Employee      string `json:"employee"`
	ESIBaseNow    string `json:"esi_base_now"`
	CoveredNow    bool   `json:"covered_now"`
	ESIBaseBefore string `json:"esi_base_per_code_before"`
	ESIBaseAfter  string `json:"esi_base_per_code_after"`
	CoveredAfter  *bool  `json:"covered_after"` // nil: the 50% test was not computed for this employee
	EmployerNow   string `json:"employer_esi_now,omitempty"`
	EmployerAfter string `json:"employer_esi_after,omitempty"`
}

func (s *Server) handleWagesAnalysis(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	run, e := s.wagesRunFor(a, p["id"])
	if e != nil {
		return e
	}
	orig, err := s.repo.Dataset(a.Org.ID, run.DatasetID)
	if err != nil {
		return repoErr(err)
	}
	after := wagesApplyChanges(orig, run.Period, run.Changes)
	afterSource := "proposal laid over the original (not stored)"
	if run.ResultDataset != "" {
		if d, err := s.repo.Dataset(a.Org.ID, run.ResultDataset); err == nil {
			after, afterSource = d, "applied dataset version "+d.ID
		}
	}
	if a.scoped() {
		orig, after = s.scopedDataset(a, orig), s.scopedDataset(a, after)
	}
	comp := s.compFor(a.Org.ID)
	before, err1 := safeCall(func() workforce.RestructureReport { return comp.Restructure(orig, run.Period) })
	afterRep, err2 := safeCall(func() workforce.RestructureReport { return comp.Restructure(after, run.Period) })
	if err1 != nil || err2 != nil {
		return errf(http.StatusInternalServerError, "compliance_failed", "the 50%% test could not be computed")
	}
	date := run.Period + "-01"
	ceil := s.wagesParam("esi.wage_ceiling", date)
	erRate := s.wagesParam("esi.employer_rate", date)
	perCode := func(rep workforce.RestructureReport) map[string]string {
		m := map[string]string{}
		for _, l := range rep.Employees {
			m[l.Employee] = l.WagesPerCode
		}
		return m
	}
	pb, pa := perCode(before), perCode(afterRep)
	covered := func(v string) bool { return ceil != "" && v != "" && ratOrZero(v).Cmp(ratOrZero(ceil)) <= 0 }
	contrib := func(v string, cov bool) string {
		if !cov || erRate == "" || v == "" {
			return ""
		}
		r := new(big.Rat).Mul(ratOrZero(v), ratOrZero(erRate))
		r.Quo(r, big.NewRat(100, 1))
		return r.FloatString(2)
	}
	var esi []wagesESIRow
	for _, m := range after.Months {
		if m.Period != run.Period {
			continue
		}
		var om *workforce.MonthRecord
		for i := range orig.Months {
			if o := orig.Months[i]; o.EmployeeCode == m.EmployeeCode && o.LocationID == m.LocationID && o.Period == m.Period {
				om = &orig.Months[i]
			}
		}
		if om == nil || om.Gross == "" {
			continue
		}
		now := ratOrZero(om.Gross)
		for _, k := range compliance.ESIExcludedEarnings {
			if v, ok := om.Earnings[k]; ok {
				now.Sub(now, ratOrZero(v))
			}
		}
		r := wagesESIRow{Employee: m.EmployeeCode, ESIBaseNow: now.FloatString(2), ESIBaseBefore: pb[m.EmployeeCode], ESIBaseAfter: pa[m.EmployeeCode]}
		r.CoveredNow = covered(r.ESIBaseNow)
		r.EmployerNow = contrib(r.ESIBaseNow, r.CoveredNow)
		if r.ESIBaseAfter != "" {
			c := covered(r.ESIBaseAfter)
			r.CoveredAfter, r.EmployerAfter = &c, contrib(r.ESIBaseAfter, c)
		}
		esi = append(esi, r)
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposal": run, "period": run.Period, "before": before, "after": afterRep, "after_source": afterSource,
		"esi": map[string]any{"wage_ceiling": ceil, "employer_rate_pct": erRate, "rows": esi,
			"basis": "Today: gross less overtime, bonus, arrears and leave encashment. Under the Code on Social Security s.2(88): wages with the 50% rule, as computed for PF."},
		"note": "For review only: computed by Records from your data and the proposal; not legal advice."})
	return nil
}
