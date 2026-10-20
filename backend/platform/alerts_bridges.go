// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Sources of the alerts layer owned by other workstreams: V's parameter
// review workflow (minimum-wage revision cycles, quarterly review items and
// their close-outs; freshness_reviews.go) and T's register readiness ledger
// (pending inputs that block registers or returns; readiness_ledger.go).
// Tests replace these hooks.

import (
	"strings"
	"time"

	"interim-registers/compliance"
)

func init() {
	alertsReviewSource = func(s *Server) alertsReviewState {
		out := alertsReviewState{Link: "/records/admin/freshness?tab=reviews"}
		if _, err := s.FreshnessQuarterlyEnsure(); err != nil {
			return out
		}
		fs, err := s.freshnessReviews()
		if err != nil {
			return out
		}
		var set compliance.ReviewSettings
		var closures []compliance.ReviewClosure
		fs.read(func(st freshnessReviewState) {
			set = st.Settings
			closures = append(closures, st.Closures...)
			for _, r := range st.Quarterly {
				out.Quarterly = append(out.Quarterly, alertsQuarterItem{ID: r.Item.ID, Quarter: r.Item.Quarter, Family: alertsOr(r.Item.FamilyLabel, r.Item.Family),
					State: r.Item.Jurisdiction, Closed: r.Status == "closed"})
			}
		})
		for _, m := range compliance.MWCycleStates(s.now(), set, closures) {
			out.MW = append(out.MW, alertsMWCycle{ItemID: m.ItemID, State: m.Jurisdiction, Label: "MW/VDA revision", Expected: m.Expected, Status: m.Status,
				Source: "Minimum-wage revision calendar (" + alertsOr(m.CycleLabel, m.Cycle) + ")"})
		}
		for _, c := range closures {
			if c.Kind == "mw_cycle" && c.Outcome == "published" && validDate(c.NewAsOf) {
				out.Published = append(out.Published, alertsMWPublication{Key: c.ItemID + "|" + c.ClosedAt.UTC().Format(time.RFC3339), State: c.Jurisdiction, Effective: c.NewAsOf})
			}
		}
		return out
	}
	alertsReadinessSource = func(s *Server, orgID string) []alertsReadinessGap {
		today := s.now().Format("2006-01-02")
		var out []alertsReadinessGap
		for _, it := range s.readinessCalendar(orgID, func(string) bool { return true }, today) {
			id := strings.TrimPrefix(it.ID, "rdy:")
			out = append(out, alertsReadinessGap{ID: id, Title: strings.TrimPrefix(it.Title, "Pending input: "), BlocksKind: "register",
				LocationID: it.LocationID, DueDate: it.DueDate, ChatLink: "/myspace/records?readiness=" + id})
		}
		return out
	}
}
