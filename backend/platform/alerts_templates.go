// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Reminder message templates (phase 2 workstream N), English and Hindi.
// Content rules (DPDP-minded): no salary figures, employee names or other
// personal data in any message; WhatsApp bodies carry only the obligation
// label, the location, the date, the status and a link into the app, where
// the person signs in to see details. Free text typed by users (request and
// task titles) never reaches a WhatsApp variable. Every message ends with
// opt-out text.

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// alertsReminderKinds are the configurable reminder types.
var alertsReminderKinds = map[string]string{
	"return_due": "Returns and remittances due", "register_pending": "Registers not generated for a closed period",
	"register_lock": "Registers generated but not locked", "licence_expiry": "Licences and registrations expiring",
	"payroll_missing": "Payroll for the period not uploaded", "missing_data": "Missing-information requests unanswered",
	"notice_review": "Notice display reviews", "data_gap": "Data gaps blocking registers or returns (readiness ledger)", "task_overdue": "Tasks overdue (email and WhatsApp; in-app chasers come from Tasks)",
}

// alertsReminderKindOf maps a calendar kind to its reminder type.
func alertsReminderKindOf(calKind string) string {
	switch calKind {
	case "return":
		return "return_due"
	case "register", "register_annual":
		return "register_pending"
	case "register_lock":
		return "register_lock"
	case "licence":
		return "licence_expiry"
	case "payroll_upload":
		return "payroll_missing"
	case "missing_data":
		return "missing_data"
	case "notice":
		return "notice_review"
	case "task":
		return "task_overdue"
	case "data_gap":
		return "data_gap"
	case "mw_revision", "freshness_review":
		return calKind
	case "contractor_item": // workstream Y (ccompliance_alerts.go)
		return "contractor_items"
	}
	return ""
}

// alertsStageClass groups stages: upcoming (T-n and the due day), overdue,
// escalated.
func alertsStageClass(stage string) string {
	switch stage {
	case "overdue", "escalated":
		return stage
	}
	return "upcoming"
}

// alertsWhatsAppTemplate is the pre-approved template name for a type and class.
func alertsWhatsAppTemplate(kind, class string) string {
	return "records_" + kind + "_" + class + "_v1"
}

type alertsLang struct {
	statusIn, statusToday, statusOverdue, escalatedLead, hello, where, due, status, open, exposureLead, optOut, privacy string
	waBody                                                                                                              map[string]string
}

var alertsLangs = map[string]alertsLang{
	"en": {statusIn: "due in %d day(s)", statusToday: "due today", statusOverdue: "overdue by %d day(s)",
		escalatedLead: "Escalated to you as an administrator: ", hello: "Hello %s,", where: "Location", due: "Due date", status: "Status",
		open: "Open in Records", exposureLead: "Penalty reference", optOut: "You receive this because reminders are on for your role. To stop or change them, open Reminder settings: %s",
		privacy: "Reminders never contain salary figures or employee details; sign in to see them.",
		waBody: map[string]string{
			"upcoming":  "Reminder from Records: {{1}} for {{2}} is {{4}} ({{3}}). Details: {{5}}. Reply STOP to opt out.",
			"overdue":   "Records: {{1}} for {{2}} was due on {{3}} and is {{4}}. Please act and record it in the app: {{5}}. Reply STOP to opt out.",
			"escalated": "Records escalation: {{1}} for {{2}} is {{4}} (due {{3}}). Please follow up: {{5}}. Reply STOP to opt out.",
		}},
	"hi": {statusIn: "%d दिन में देय", statusToday: "आज देय", statusOverdue: "%d दिन से बकाया",
		escalatedLead: "प्रशासक के रूप में आपको भेजा गया: ", hello: "नमस्ते %s,", where: "स्थान", due: "देय तिथि", status: "स्थिति",
		open: "Records में खोलें", exposureLead: "दंड संदर्भ", optOut: "आपको यह संदेश इसलिए मिला है क्योंकि आपकी भूमिका के लिए अनुस्मारक चालू हैं। बंद या बदलने के लिए अनुस्मारक सेटिंग खोलें: %s",
		privacy: "अनुस्मारकों में वेतन राशि या कर्मचारी विवरण नहीं होते; देखने के लिए साइन इन करें।",
		waBody: map[string]string{
			"upcoming":  "Records अनुस्मारक: {{2}} के लिए {{1}} {{4}} ({{3}})। विवरण: {{5}}। बंद करने के लिए STOP लिखें।",
			"overdue":   "Records: {{2}} के लिए {{1}} की देय तिथि {{3}} थी, अब {{4}}। कृपया कार्रवाई करें: {{5}}। बंद करने के लिए STOP लिखें।",
			"escalated": "Records एस्केलेशन: {{2}} के लिए {{1}} {{4}} (देय {{3}})। कृपया देखें: {{5}}। बंद करने के लिए STOP लिखें।",
		}},
}

// alertsDigits finds long digit runs and currency marks that could carry
// amounts or identifiers.
var alertsUnsafeRe = regexp.MustCompile(`(₹|Rs\.?\s*\d|INR|\d{5,})`)

// alertsSafeLabel is the WhatsApp-safe description of an item: a system
// label, never free text typed by a user.
func alertsSafeLabel(it CalendarItem) string {
	switch it.Kind {
	case "missing_data":
		return "A missing-information request"
	case "task":
		return "A task assigned to you"
	case "data_gap":
		return "Data needed for your registers or returns"
	case "licence":
		return "A licence or registration renewal"
	case "return":
		t := truncate(it.Title, 70)
		if alertsUnsafeRe.MatchString(t) {
			return "A return or remittance"
		}
		return t
	}
	l := alertsKindLabels[it.Kind]
	if it.Period != "" {
		l += " " + it.Period
	}
	return l
}

// alertsSafeLocation is the location name, or a neutral label when the
// name looks like it carries numbers or personal text.
func alertsSafeLocation(it CalendarItem) string {
	n := truncate(it.LocationName, 50)
	if n == "" {
		return "your organisation"
	}
	if alertsUnsafeRe.MatchString(n) {
		return "one of your locations"
	}
	return n
}

func alertsStatusPhrase(l alertsLang, days int) string {
	switch {
	case days > 0:
		return fmt.Sprintf(l.statusIn, days)
	case days == 0:
		return l.statusToday
	}
	return fmt.Sprintf(l.statusOverdue, -days)
}

// alertsBaseURL is the public address used in links (environment only).
func alertsBaseURL() string {
	if b := strings.TrimRight(os.Getenv("RECORDS_PUBLIC_BASE_URL"), "/"); strings.HasPrefix(b, "https://") {
		return b
	}
	return "https://records.example"
}

// alertsRender renders one message for a channel.
type alertsRenderInput struct {
	Channel string // email | whatsapp
	Item    CalendarItem
	Stage   string
	Lang    string
	ToName  string
	BaseURL string
}

func alertsRender(in alertsRenderInput) OutboxMessage {
	lang := in.Lang
	if _, ok := alertsLangs[lang]; !ok {
		lang = "en"
	}
	l := alertsLangs[lang]
	kind := alertsReminderKindOf(in.Item.Kind)
	class := alertsStageClass(in.Stage)
	link := in.BaseURL + in.Item.Link
	settings := in.BaseURL + "/records/workspace/alerts/settings"
	status := alertsStatusPhrase(l, in.Item.DaysUntil)
	m := OutboxMessage{Channel: in.Channel, MessageType: kind + "_" + class, Language: lang, ItemID: in.Item.ID, Stage: in.Stage,
		Meta: map[string]string{"kind": kind, "class": class, "due_date": in.Item.DueDate}}
	if in.Channel == "whatsapp" {
		vars := []string{alertsSafeLabel(in.Item), alertsSafeLocation(in.Item), in.Item.DueDate, status, link}
		body := l.waBody[class]
		for i, v := range vars {
			body = strings.ReplaceAll(body, fmt.Sprintf("{{%d}}", i+1), v)
		}
		m.Template, m.Variables, m.Body = alertsWhatsAppTemplate(kind, class), vars, body
		return m
	}
	title := truncate(in.Item.Title, 140)
	lead := ""
	if class == "escalated" {
		lead = l.escalatedLead
	}
	m.Template = "email_" + kind + "_" + class + "_v1"
	m.Subject = truncate("Records: "+lead+title+" — "+status, 180)
	var b strings.Builder
	first := strings.Fields(in.ToName)
	name := "there"
	if len(first) > 0 {
		name = first[0]
	}
	fmt.Fprintf(&b, l.hello+"\n\n", name)
	b.WriteString(lead + title + "\n")
	if in.Item.LocationName != "" {
		b.WriteString(l.where + ": " + truncate(in.Item.LocationName, 80) + "\n")
	}
	b.WriteString(l.due + ": " + in.Item.DueDate + "\n" + l.status + ": " + status + "\n")
	if in.Item.Note != "" && lang == "en" {
		b.WriteString(in.Item.Note + "\n")
	}
	if class != "upcoming" {
		if x := penaltyExposure(in.Item.PenaltyFamily); x != "" {
			b.WriteString("\n" + l.exposureLead + ": " + x + "\n")
		}
	}
	b.WriteString("\n" + l.open + ": " + link + "\n\n" + l.privacy + "\n" + fmt.Sprintf(l.optOut, settings) + "\n")
	m.Body = b.String()
	return m
}

// alertsMaskEmail keeps the first character and the domain.
func alertsMaskEmail(e string) string {
	at := strings.LastIndex(e, "@")
	if at < 1 {
		return "•••"
	}
	return e[:1] + "•••" + e[at:]
}

// alertsMaskPhone keeps the last 4 digits.
func alertsMaskPhone(p string) string {
	if len(p) < 4 {
		return "•••"
	}
	return "•••• " + p[len(p)-4:]
}
