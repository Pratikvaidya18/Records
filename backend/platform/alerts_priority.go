// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Return priority and data-gap chasers (phase 2 workstream N).
//
// The priority score is defined once here and shared: the compliance
// calendar, the reminders and workstream C's returns queue all call
// ReturnPriorityScore with the org's weights (ReminderSettings.Priority).
// It ranks; it does not estimate a liability. Components, each 0..1:
//   urgency   — 1 when overdue, otherwise 1 − days_to_due / horizon (floor 0)
//   exposure  — 1 for a sourced interest or damages provision (PF, ESI),
//               0.7 for another sourced penalty, 0.4 when unsourced
//   readiness — 1 when the data the return needs is pending, 0.2 when ready
//   mode      — 1 for an offline (paper or in-person) filing, 0.5 online
// score = 100 × Σ weight × component / Σ weight, rounded; band high ≥ 70,
// medium ≥ 40, low otherwise.
//
// Data gaps: workstream T's readiness ledger lists the inputs that block a
// register or return. Until it is wired in (alertsReadinessSource), the
// gaps Records already knows are used: missing-information requests (B)
// and payroll not uploaded for a closed period.

import (
	"math"
	"net/http"
	"sort"
	"strings"
)

// PriorityWeights are the org's weights and the urgency horizon.
type PriorityWeights struct {
	Urgency     float64 `json:"urgency"`
	Exposure    float64 `json:"exposure"`
	Readiness   float64 `json:"readiness"`
	Mode        float64 `json:"mode"`
	HorizonDays int     `json:"horizon_days"`
}

// PriorityScore is the result with its components (for "why this rank").
type PriorityScore struct {
	Score      int                `json:"score"`
	Band       string             `json:"band"` // high | medium | low
	Components map[string]float64 `json:"components"`
	Readiness  string             `json:"readiness"` // data_ready | data_pending | unknown
	Mode       string             `json:"mode"`      // online | offline
}

// PriorityInput is what the score needs about one return.
type PriorityInput struct {
	DaysUntil     int
	PenaltyFamily string
	Readiness     string // data_ready | data_pending | unknown
	Online        bool
}

func alertsDefaultPriority() PriorityWeights {
	return PriorityWeights{Urgency: 0.4, Exposure: 0.25, Readiness: 0.25, Mode: 0.1, HorizonDays: 30}
}

// penaltyExposureWeight grades a family by what the library holds.
func penaltyExposureWeight(family string) float64 {
	if family == "pf_late" || family == "esi_late" {
		if penaltyExposure(family) != "" {
			return 1
		}
	}
	if penaltyExposure(family) != "" {
		return 0.7
	}
	return 0.4
}

// ReturnPriorityScore ranks one return. Shared with the returns queue.
func ReturnPriorityScore(in PriorityInput, w PriorityWeights) PriorityScore {
	if w.HorizonDays <= 0 {
		w.HorizonDays = 30
	}
	urg := 1.0
	if in.DaysUntil >= 0 {
		urg = math.Max(0, 1-float64(in.DaysUntil)/float64(w.HorizonDays))
	}
	ready := 0.6 // unknown
	switch in.Readiness {
	case "data_pending":
		ready = 1
	case "data_ready":
		ready = 0.2
	}
	mode, modeName := 1.0, "offline"
	if in.Online {
		mode, modeName = 0.5, "online"
	}
	exp := penaltyExposureWeight(in.PenaltyFamily)
	comp := map[string]float64{"urgency": round2(urg), "exposure": round2(exp), "readiness": round2(ready), "mode": round2(mode)}
	total := w.Urgency + w.Exposure + w.Readiness + w.Mode
	score := 0
	if total > 0 {
		score = int(math.Round(100 * (w.Urgency*urg + w.Exposure*exp + w.Readiness*ready + w.Mode*mode) / total))
	}
	band := "low"
	switch {
	case score >= 70:
		band = "high"
	case score >= 40:
		band = "medium"
	}
	rd := in.Readiness
	if rd == "" {
		rd = "unknown"
	}
	return PriorityScore{Score: score, Band: band, Components: comp, Readiness: rd, Mode: modeName}
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// alertsReadinessGap is one pending input from the readiness ledger.
type alertsReadinessGap struct {
	ID          string // stable id within the org
	Title       string // what is missing (system label, no personal data)
	BlocksKind  string // register | return
	BlocksRef   string // calendar item id it blocks (e.g. "ret:<return id>"), optional
	LocationID  string
	Period      string
	OwnerUserID string // the person who owes the input
	DueDate     string // when the input is needed (YYYY-MM-DD)
	ChatLink    string // /myspace/records?... link to the exact chat card, optional
}

// alertsReadinessSource reads workstream T's readiness ledger. It is nil
// until T lands; the calendar then uses only the gaps Records already has.
var alertsReadinessSource func(s *Server, orgID string) []alertsReadinessGap

// alertsLedgerItems turns ledger gaps into calendar items.
func (s *Server) alertsLedgerItems(in alertsCalendarInput, inWindow func(string) bool) []CalendarItem {
	if alertsReadinessSource == nil {
		return nil
	}
	var out []CalendarItem
	for _, g := range alertsReadinessSource(s, in.OrgID) {
		if !validDate(g.DueDate) || (!inWindow(g.DueDate) && g.DueDate >= in.Today) {
			continue
		}
		link := g.ChatLink
		if !strings.HasPrefix(link, "/myspace/") && !strings.HasPrefix(link, "/records/") {
			link = "/myspace/records"
		}
		it := CalendarItem{ID: "gap:" + g.ID, Kind: "data_gap", Title: "Data needed: " + truncate(g.Title, 120), LocationID: g.LocationID, Period: g.Period,
			DueDate: g.DueDate, State: "pending", Recurrence: "once", Link: link, Source: "Readiness ledger", BlocksRef: g.BlocksRef}
		if g.OwnerUserID != "" {
			it.Assignees = []string{g.OwnerUserID}
		}
		out = append(out, it)
	}
	return out
}

// alertsApplyPriority sets readiness, mode and the score on return items.
// A return is data_pending when a ledger gap blocks it, or (without a
// ledger entry) when payroll for its period and location is not uploaded.
func alertsApplyPriority(items []CalendarItem, w PriorityWeights) {
	blocked := map[string]bool{}
	payroll := map[string]string{} // period|location -> data_ready | data_pending
	for _, it := range items {
		if it.Kind == "data_gap" && it.BlocksRef != "" {
			blocked[it.BlocksRef] = true
		}
		if it.Kind == "payroll_upload" {
			payroll[it.Period+"|"+it.LocationID] = map[bool]string{true: "data_ready", false: "data_pending"}[it.Done]
		}
	}
	for i := range items {
		it := &items[i]
		if it.Kind != "return" {
			continue
		}
		rd := payroll[it.Period+"|"+it.LocationID]
		if blocked[it.ID] {
			rd = "data_pending"
		}
		if rd == "" {
			rd = "unknown"
		}
		p := ReturnPriorityScore(PriorityInput{DaysUntil: it.DaysUntil, PenaltyFamily: it.PenaltyFamily, Readiness: rd, Online: it.Online}, w)
		it.Priority = &p
	}
}

// GET /alerts/priority/returns?days= — open returns ranked by the shared score.
func (s *Server) handleAlertsReturnPriority(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	set, e := s.alertsSettingsFor(a.Org.ID)
	if e != nil {
		return e
	}
	local, today := alertsToday(s.now(), set)
	items, notes := s.buildCalendar(alertsCalendarInput{OrgID: a.Org.ID, From: alertsMonthAdd(local.Format("2006-01"), -3),
		To: local.AddDate(0, 0, set.Priority.HorizonDays).Format("2006-01"), Today: today, Settings: set})
	out := []CalendarItem{}
	for _, it := range items {
		if it.Kind == "return" && !it.Done && it.Priority != nil && alertsVisible(a, it, r.URL.Query().Get("entity_id"), r.URL.Query().Get("location_id"), "") {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority.Score != out[j].Priority.Score {
			return out[i].Priority.Score > out[j].Priority.Score
		}
		return out[i].DueDate < out[j].DueDate
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "weights": set.Priority, "notes": notes,
		"method": "score = 100 × Σ weight × component / Σ weight; components urgency, exposure, readiness and mode (alerts_priority.go). It ranks work; it does not estimate a liability."})
	return nil
}

// AlertsSettingSpec describes one configurable setting so a settings
// registry (workstream K) can list, validate and edit it.
type AlertsSettingSpec struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Type    string `json:"type"` // int_list | int | number | bool | time | string | map
	Default any    `json:"default"`
	Min     any    `json:"min,omitempty"`
	Max     any    `json:"max,omitempty"`
	Help    string `json:"help,omitempty"`
}

// AlertsSettingsSchema is the registerable schema of ReminderSettings.
func AlertsSettingsSchema() []AlertsSettingSpec {
	d := alertsDefaultSettings("")
	return []AlertsSettingSpec{
		{Key: "lead_days", Label: "Lead times (days before due)", Type: "int_list", Default: d.LeadDays, Min: 0, Max: 90},
		{Key: "overdue_daily", Label: "Remind daily while overdue", Type: "bool", Default: d.OverdueDaily},
		{Key: "escalate_after_days", Label: "Escalate after (days overdue)", Type: "int", Default: d.EscalateAfterDays, Min: 0, Max: 60},
		{Key: "escalate_roles", Label: "Escalate to roles", Type: "string_list", Default: d.EscalateRoles, Help: "empty: administrators"},
		{Key: "quiet_start", Label: "Quiet hours start", Type: "time", Default: d.QuietStart},
		{Key: "quiet_end", Label: "Quiet hours end", Type: "time", Default: d.QuietEnd},
		{Key: "timezone", Label: "Time zone", Type: "string", Default: d.Timezone},
		{Key: "channels", Label: "Channels", Type: "map", Default: d.Channels},
		{Key: "kinds", Label: "Reminder types and recipients", Type: "map", Default: d.Kinds},
		{Key: "register_due_day", Label: "Registers due on day", Type: "int", Default: d.RegisterDueDay, Min: 1, Max: 28},
		{Key: "payroll_upload_day", Label: "Payroll upload due on day", Type: "int", Default: d.PayrollUploadDay, Min: 1, Max: 28},
		{Key: "licence_lead_days", Label: "Licence first reminder (days)", Type: "int", Default: d.LicenceLeadDays, Min: 0, Max: 180},
		{Key: "priority.urgency", Label: "Priority weight: urgency", Type: "number", Default: d.Priority.Urgency, Min: 0, Max: 1},
		{Key: "priority.exposure", Label: "Priority weight: penalty exposure", Type: "number", Default: d.Priority.Exposure, Min: 0, Max: 1},
		{Key: "priority.readiness", Label: "Priority weight: data readiness", Type: "number", Default: d.Priority.Readiness, Min: 0, Max: 1},
		{Key: "priority.mode", Label: "Priority weight: offline filing", Type: "number", Default: d.Priority.Mode, Min: 0, Max: 1},
		{Key: "priority.horizon_days", Label: "Priority urgency horizon (days)", Type: "int", Default: d.Priority.HorizonDays, Min: 1, Max: 120},
	}
}

func (s *Server) handleAlertsSettingsSchema(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"area": "alerts", "endpoint": apiPrefix + "/alerts/settings", "settings": AlertsSettingsSchema()})
	return nil
}
