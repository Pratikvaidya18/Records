// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Chasers for contractor documents (workstream Y) through workstream N's
// reminder rules. Missing, invalid, rejected or not-yet-due checklist items
// become calendar items of kind "contractor_item", addressed to the people
// who owe them (the contractor's team and any invited contractor user on
// that contract) and to the principal employer of the site. N's run then
// applies the org's lead days, quiet hours and channels: in-app goes live,
// email and WhatsApp stay in the outbox until a provider is approved.

import "strings"

func init() {
	alertsReminderKinds["contractor_items"] = "Contractor documents missing, invalid or rejected"
	alertsKindLabels["contractor_item"] = "Contractor compliance"
}

// ccRecipients lists the members a contract's chasers go to.
func (s *Server) ccRecipients(orgID string, c Contract) []string {
	us, err := s.repo.ListUsers(orgID)
	if err != nil {
		return nil
	}
	var out []string
	for _, u := range us {
		d, ok := effectiveRole(u, "contractor")
		if !ok {
			continue
		}
		inScope := !d.Scoped || len(u.LocationIDs) == 0 || contains(u.LocationIDs, c.LocationID)
		switch {
		case d.ID == ccContractorUserRole:
			if contains(s.ccAccessFor(orgID, u.ID), c.ID) {
				out = append(out, u.ID)
			}
		case contains(d.Caps, "cc.portal") || contains(d.Caps, "cc.review"):
			if inScope {
				out = append(out, u.ID)
			}
		}
	}
	return out
}

// ccCalendarItems is the contractor-compliance source of N's calendar.
func (s *Server) ccCalendarItems(in alertsCalendarInput) []CalendarItem {
	org, err := s.repo.Org(in.OrgID)
	if err != nil || org.Kind != "contractor" {
		return nil
	}
	d, err := s.ccLoad(in.OrgID)
	if err != nil || len(d.contracts) == 0 {
		return nil
	}
	d.today = in.Today
	var out []CalendarItem
	periods := periodsBetween(alertsMonthAdd(in.From, -1), alertsMonthAdd(in.To, -1))
	for _, c := range d.contracts {
		var to []string
		for _, p := range periods {
			if !ccActive(c, p) {
				continue
			}
			st := s.ccStatus(in.OrgID, d, c, p)
			for _, it := range st.Items {
				due := it.Due
				switch it.Status {
				case "missing", "invalid", "rejected", "pending":
				default:
					continue
				}
				if due == "" { // a standing document: chase it now
					due = in.Today
				}
				if to == nil {
					to = s.ccRecipients(in.OrgID, c)
				}
				title := "Contractor document: " + it.Label + " — " + st.LocationName + " " + c.WorkOrder + " (" + p + ")"
				if it.Status != "pending" {
					title += ", " + strings.ReplaceAll(it.Status, "_", " ")
				}
				out = append(out, CalendarItem{ID: "cc:" + c.ID + ":" + p + ":" + it.Key, Kind: "contractor_item", Title: title, LocationID: c.LocationID, Period: p,
					DueDate: due, Recurrence: "monthly", Act: "Contract Labour (Regulation and Abolition) Act, 1970", Source: "Contractor compliance",
					Link: "/records/workspace/contractor-compliance?contract=" + c.ID + "&period=" + p, Note: it.Detail, Assignees: to})
			}
		}
	}
	return out
}
