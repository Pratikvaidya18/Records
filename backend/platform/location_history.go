// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Location and address history (BRD R03.06). Every change to a location's
// name, address, state, establishment types, contract-labour parties or
// registrations is appended to the location's history with the date it took
// effect; the previous value is never lost. Registers for a past period are
// prepared with the address that was in force then (locationAsOf).
//
//	GET /api/v2/locations/{id}/history   location.read, paged (limit, after)

import (
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

// locationTracked lists the history fields and how to read and restore them.
// Restore is used by locationAsOf; registrations and lists are recorded but
// only scalar address fields are restored for past periods.
var locationTracked = []struct {
	field   string
	get     func(l workforce.Location, p LocationProfile) string
	restore func(l *workforce.Location, v string)
}{
	{"name", func(l workforce.Location, _ LocationProfile) string { return l.Name }, func(l *workforce.Location, v string) { l.Name = v }},
	{"address", func(l workforce.Location, _ LocationProfile) string { return l.Address }, func(l *workforce.Location, v string) { l.Address = v }},
	{"pin", func(l workforce.Location, _ LocationProfile) string { return l.PIN }, func(l *workforce.Location, v string) { l.PIN = v }},
	{"city", func(l workforce.Location, _ LocationProfile) string { return l.City }, func(l *workforce.Location, v string) { l.City = v }},
	{"state", func(l workforce.Location, _ LocationProfile) string { return l.State }, func(l *workforce.Location, v string) { l.State = v }},
	{"district", func(_ workforce.Location, p LocationProfile) string { return p.District }, nil},
	{"zone", func(l workforce.Location, _ LocationProfile) string { return l.Zone }, func(l *workforce.Location, v string) { l.Zone = v }},
	{"mw_zone", func(l workforce.Location, _ LocationProfile) string { return l.MWZone }, func(l *workforce.Location, v string) { l.MWZone = v }},
	{"establishment_types", func(l workforce.Location, _ LocationProfile) string { return strings.Join(l.EstablishmentTypes, ";") },
		func(l *workforce.Location, v string) { l.EstablishmentTypes = locationSplitList(v) }},
	{"appropriate_government", func(l workforce.Location, _ LocationProfile) string { return l.AppropriateGovernment },
		func(l *workforce.Location, v string) { l.AppropriateGovernment = v }},
	{"principal_employer", func(l workforce.Location, _ LocationProfile) string { return l.PrincipalEmployer },
		func(l *workforce.Location, v string) { l.PrincipalEmployer = v }},
	{"contractor", func(l workforce.Location, _ LocationProfile) string { return l.Contractor }, func(l *workforce.Location, v string) { l.Contractor = v }},
	{"manager_name", func(l workforce.Location, _ LocationProfile) string { return l.ManagerName }, func(l *workforce.Location, v string) { l.ManagerName = v }},
	{"code", func(_ workforce.Location, p LocationProfile) string { return p.Code }, nil},
	{"entity_id", func(l workforce.Location, _ LocationProfile) string { return l.EntityID }, nil},
	{"registrations", func(l workforce.Location, _ LocationProfile) string { return locationRegString(l.Registrations) }, nil},
	{"contractors", func(_ workforce.Location, p LocationProfile) string { return locationContractorNames(p.Contractors) }, nil},
}

func locationSplitList(v string) []string {
	if v == "" {
		return []string{}
	}
	return strings.Split(v, ";")
}

func locationRegString(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v != "" {
			keys = append(keys, k+"="+v)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, "; ")
}

func locationContractorNames(cs []LocationContractor) string {
	names := make([]string, 0, len(cs))
	for _, c := range cs {
		names = append(names, c.Name)
	}
	return strings.Join(names, "; ")
}

// locationDiff lists the tracked fields that differ between two states.
func locationDiff(before workforce.Location, bp LocationProfile, after workforce.Location, ap LocationProfile) []FieldChange {
	var out []FieldChange
	for _, t := range locationTracked {
		if from, to := t.get(before, bp), t.get(after, ap); from != to {
			out = append(out, FieldChange{Field: t.field, From: from, To: to})
		}
	}
	return out
}

// locationChange builds a history entry for a write by a; ok is false when
// nothing tracked changed. effective is YYYY-MM-DD (blank: today).
func (s *Server) locationChange(a *authCtx, before workforce.Location, bp LocationProfile, after workforce.Location, ap LocationProfile,
	creating bool, effective, source string) (LocationChange, bool) {
	ch := LocationChange{ID: newID("lch_"), OrgID: after.OrgID, LocationID: after.ID, Action: "updated", Source: source, At: s.now(),
		EffectiveFrom: effective}
	if ch.EffectiveFrom == "" {
		ch.EffectiveFrom = s.now().Format("2006-01-02")
	}
	if a != nil {
		ch.ActorID, ch.ActorName = a.User.ID, a.User.Name
	}
	if creating {
		ch.Action = "created"
		ch.Changes = locationDiff(workforce.Location{}, LocationProfile{}, after, ap)
		return ch, true
	}
	ch.Changes = locationDiff(before, bp, after, ap)
	return ch, len(ch.Changes) > 0
}

// locationEffectiveDate validates an optional "effective from" date.
func locationEffectiveDate(v string) (string, string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", ""
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return "", "effective_from must be a real date, YYYY-MM-DD"
	}
	return v, ""
}

// locationAsOf returns l as it was on date (YYYY-MM-DD): every change that
// took effect after date is undone, newest first. Fields that are not
// restorable (lists kept on the profile) stay as they are now.
func locationAsOf(l workforce.Location, hist []LocationChange, date string) workforce.Location {
	if date == "" || len(hist) == 0 {
		return l
	}
	regs := make(map[string]string, len(l.Registrations))
	for k, v := range l.Registrations {
		regs[k] = v
	}
	l.Registrations = regs
	l.EstablishmentTypes = append([]string{}, l.EstablishmentTypes...)
	ordered := append([]LocationChange{}, hist...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].EffectiveFrom != ordered[j].EffectiveFrom {
			return ordered[i].EffectiveFrom > ordered[j].EffectiveFrom
		}
		return ordered[i].Version > ordered[j].Version
	})
	for _, ch := range ordered {
		if ch.EffectiveFrom <= date || ch.Action != "updated" {
			continue
		}
		for _, fc := range ch.Changes {
			for _, t := range locationTracked {
				if t.field == fc.Field && t.restore != nil {
					t.restore(&l, fc.From)
				}
			}
		}
	}
	return l
}

// locationForPeriod is the location as it stood on the last day of a
// YYYY-MM period, from its history.
func (s *Server) locationForPeriod(orgID string, l workforce.Location, period string) workforce.Location {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return l
	}
	hist, err := s.repo.LocationHistory(orgID, l.ID)
	if err != nil {
		return l
	}
	return locationAsOf(l, hist, t.AddDate(0, 1, -1).Format("2006-01-02"))
}

func (s *Server) handleLocationHistory(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	l, err := s.repo.Location(a.Org.ID, p["id"])
	if err != nil || !a.inScope(l.ID) {
		return errNotFoundAPI
	}
	hist, err := s.repo.LocationHistory(a.Org.ID, l.ID)
	if err != nil {
		return repoErr(err)
	}
	// newest first for display
	for i, j := 0, len(hist)-1; i < j; i, j = i+1, j-1 {
		hist[i], hist[j] = hist[j], hist[i]
	}
	page, next := entityPage(hist, r, func(c LocationChange) string { return c.ID }, 50, 200)
	out := map[string]any{"items": page, "next": next, "total": len(hist)}
	if d := r.URL.Query().Get("as_of"); d != "" {
		if _, msg := locationEffectiveDate(d); msg != "" {
			return validationErr([]string{"as_of must be a real date, YYYY-MM-DD"})
		}
		out["as_of"] = locationAsOf(l, hist, d)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// noteLocationChange appends the history entry of a plain location write
// (POST/PUT /locations). The location and the entry are two writes here;
// a failed entry is logged, never silently dropped, and the profile and
// upload paths write both in one ApplyOnboardingPlan.
func (s *Server) noteLocationChange(a *authCtx, before, after workforce.Location, creating bool, effective, source string) {
	profs, _ := s.repo.LocationProfiles(a.Org.ID)
	p := profs[after.ID]
	ch, ok := s.locationChange(a, before, p, after, p, creating, effective, source)
	if !ok {
		return
	}
	if err := s.repo.AppendLocationChanges([]LocationChange{ch}); err != nil {
		log.Printf("platform: location %s history: %v", after.ID, err)
	}
}
