// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Org-editable letters. The wording ships in code. An administrator can
// replace the subject and body for their own organisation; an empty body
// restores the shipped wording. Placeholders are {{name}} style. Salary
// figures are never filled in.

import (
	"net/http"
	"os"
	"regexp"
	"strings"
)

// MailLetter is one email (or a WhatsApp preview that cannot be sent as free text).
type MailLetter struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Group        string   `json:"group"` // welcome | want | chaser | reminder
	Channel      string   `json:"channel"`
	Subject      string   `json:"subject"`
	Body         string   `json:"body"`
	Placeholders []string `json:"placeholders"`
	Editable     bool     `json:"editable"`
	Overridden   bool     `json:"overridden"`
	Note         string   `json:"note,omitempty"`
}

type storedLetter struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

var mailPlaceholderRe = regexp.MustCompile(`\{\{([a-z_]+)\}\}`)

func mailDefaults() []MailLetter {
	rem := func(id, label, class string) MailLetter {
		lead := ""
		if class == "escalated" {
			lead = "Escalated to you as an administrator: "
		}
		return MailLetter{
			ID: id, Label: label, Group: "reminder", Channel: "email", Editable: true,
			Subject:      "Records: " + lead + "{{title}} — {{status}}",
			Body:         "Hello {{name}},\n\n" + lead + "{{title}}\nLocation: {{location}}\nDue date: {{due}}\nStatus: {{status}}\n{{note}}\n\nOpen in Records: {{link}}\n\nReminders never contain salary figures or employee details; sign in to see them.\nTo stop or change them, open Reminder settings: {{settings}}\n",
			Placeholders: []string{"name", "title", "location", "due", "status", "note", "link", "settings"},
		}
	}
	out := []MailLetter{
		{ID: "email_welcome_v1", Label: "Welcome", Group: "welcome", Channel: "email", Editable: true,
			Subject:      "Welcome to Records",
			Body:         "Hello {{name}},\n\n{{org}} is set up on Records. Sign in to see the places, registers and returns for your organisation.\n\n{{link}}\n\nThis message is from Records Notification. It will never ask for your password.\n",
			Placeholders: []string{"name", "org", "link"}},
		{ID: "email_password_reset_v1", Label: "Password reset", Group: "welcome", Channel: "email", Editable: false,
			Subject:      "Reset your Records password",
			Body:         "Hello {{name}},\n\nA password reset was requested for this email. The link works once and expires in 30 minutes.\n\n{{link}}\n\nIf you did not ask for this, ignore the message. Your password stays as it is. This message will never ask you to reply with your password.\n",
			Placeholders: []string{"name", "link"}},
		{ID: "email_want_documents_v1", Label: "Want of documents", Group: "want", Channel: "email", Editable: true,
			Subject:      "Records: documents still needed — {{title}}",
			Body:         "Hello {{name}},\n\nThe registers cannot be completed until the items below are supplied.\n\n{{title}}\n{{items}}\nDue: {{due}}\n\n{{note}}\n\nOpen the request: {{link}}\n\nNo salary figures are included. Sign in to see the fields.\n",
			Placeholders: []string{"name", "title", "items", "due", "note", "link"}},
		{ID: "email_chaser_v1", Label: "Chaser", Group: "chaser", Channel: "email", Editable: true,
			Subject:      "Records: follow-up — {{title}}",
			Body:         "Hello {{name}},\n\nThis is a follow-up. {{note}}\n\n{{title}}\nDue: {{due}}\nStatus: {{status}}\n\nOpen it: {{link}}\n",
			Placeholders: []string{"name", "title", "note", "due", "status", "link"}},
	}
	for _, k := range []struct{ id, label string }{
		{"return_due", "Return or remittance due"},
		{"register_pending", "Registers not generated"},
		{"register_lock", "Registers not locked"},
		{"licence_expiry", "Licence or registration expiring"},
		{"payroll_missing", "Payroll not uploaded"},
		{"missing_data", "Missing-information request"},
		{"notice_review", "Notice display review"},
		{"task_overdue", "Task overdue"},
	} {
		for _, class := range []string{"upcoming", "overdue", "escalated"} {
			out = append(out, rem("email_"+k.id+"_"+class+"_v1", k.label+" ("+class+")", class))
		}
	}
	out = append(out, MailLetter{
		ID: "whatsapp_preview_v1", Label: "WhatsApp", Group: "reminder", Channel: "whatsapp", Editable: false,
		Subject: "", Body: "WhatsApp uses a pre-approved business template. Free-typed wording is not sent. The channel stays off until a WhatsApp Business token is configured on the server.",
		Note: "Not connected.",
	})
	return out
}

func mailDefault(id string) (MailLetter, bool) {
	for _, l := range mailDefaults() {
		if l.ID == id {
			return l, true
		}
	}
	return MailLetter{}, false
}

func mailFill(text string, vars map[string]string) string {
	return mailPlaceholderRe.ReplaceAllStringFunc(text, func(m string) string {
		key := mailPlaceholderRe.FindStringSubmatch(m)
		if len(key) != 2 {
			return ""
		}
		return strings.ReplaceAll(vars[key[1]], "\r", "")
	})
}

func mailUnknownPlaceholders(text string, allowed []string) []string {
	var bad []string
	seen := map[string]bool{}
	for _, m := range mailPlaceholderRe.FindAllStringSubmatch(text, -1) {
		if len(m) != 2 || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		if !contains(allowed, m[1]) {
			bad = append(bad, m[1])
		}
	}
	return bad
}

func (s *Server) letterOverride(orgID, id string) (storedLetter, bool) {
	var got storedLetter
	var ok bool
	st, err := s.alertsStore(orgID)
	if err != nil {
		return got, false
	}
	st.read(func(a *alertsState) {
		got, ok = a.Templates[orgID+"|"+id]
	})
	return got, ok && (got.Subject != "" || got.Body != "")
}

// applyLetterOverride replaces a rendered reminder when the org has saved wording.
func (s *Server) applyLetterOverride(orgID, id string, vars map[string]string) (subject, body string, ok bool) {
	stored, found := s.letterOverride(orgID, id)
	if !found {
		return "", "", false
	}
	return truncate(mailFill(stored.Subject, vars), 180), mailFill(stored.Body, vars), true
}

// queueLetter stores one letter and sends it when the org has email on and SMTP is configured.
// A failure never fails the action that asked for the letter.
func (s *Server) queueLetter(orgID string, to User, templateID string, vars map[string]string) {
	if strings.TrimSpace(to.Email) == "" {
		return
	}
	base, ok := mailDefault(templateID)
	if !ok || base.Channel != "email" {
		return
	}
	subject, body := base.Subject, base.Body
	if stored, found := s.letterOverride(orgID, templateID); found {
		subject, body = stored.Subject, stored.Body
	}
	if vars == nil {
		vars = map[string]string{}
	}
	if vars["name"] == "" {
		first := strings.Fields(to.Name)
		if len(first) > 0 {
			vars["name"] = first[0]
		} else {
			vars["name"] = "there"
		}
	}
	subject = truncate(strings.Join(strings.Fields(mailFill(subject, vars)), " "), 180)
	body = mailFill(body, vars)
	if strings.ContainsAny(subject, "\r\n") || strings.ContainsAny(to.Email, "\r\n") {
		return
	}
	set, e := s.alertsSettingsFor(orgID)
	if e != nil {
		return
	}
	st, err := s.alertsStore(orgID)
	if err != nil {
		return
	}
	now := s.now()
	m := OutboxMessage{ID: newID("obx_"), OrgID: orgID, Channel: "email", MessageType: templateID, Template: templateID,
		Language: "en", ToUserID: to.ID, ToName: to.Name, ToMasked: alertsMaskEmail(to.Email), Subject: subject, Body: body,
		ItemID: templateID, Stage: "letter", CreatedAt: now}
	emailOn := set.Channels["email"]
	smtpUnset := strings.TrimSpace(os.Getenv("RECORDS_SMTP_HOST")) == ""
	n := s.alertsNotifiers()["email"]
	switch {
	case !emailOn:
		m.Status, m.StatusLabel = "held_email_off", "not sent — email is off for this organisation"
	case smtpUnset || n == nil || !n.Configured():
		// Host empty: keep the letter in the outbox. Do not dial, and do not set sent_at.
		m.Status, m.StatusLabel = outboxNotSent, outboxNotSentLabel
	default:
		m.Status, m.StatusLabel = "queued", "queued"
	}
	_ = st.mutate(func(a *alertsState) error {
		if a.Outbox == nil {
			a.Outbox = map[string]OutboxMessage{}
		}
		a.Outbox[m.ID] = m
		return nil
	})
	journalLetter(s.repo, MailJournal{ID: m.ID, TenantID: orgID, ToEmail: to.Email, Subject: subject, Body: body})
	if m.Status != "queued" {
		return
	}
	s.alertsDispatch(orgID, []OutboxMessage{m}, []alertsMember{{User: to}})
}

func (s *Server) handleListLetters(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	items := mailDefaults()
	for i := range items {
		if items[i].Channel != "email" {
			continue
		}
		if stored, ok := s.letterOverride(a.Org.ID, items[i].ID); ok {
			items[i].Subject, items[i].Body, items[i].Overridden = stored.Subject, stored.Body, true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items,
		"note": "Editing a letter changes only this organisation. Placeholders in {{ }} are filled when the letter is sent. WhatsApp is not connected."})
	return nil
}

func (s *Server) handlePutLetter(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	base, ok := mailDefault(p["id"])
	if !ok || !base.Editable {
		return errNotFoundAPI
	}
	var in struct {
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	st, err := s.alertsStore(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	key := a.Org.ID + "|" + base.ID
	if strings.TrimSpace(in.Body) == "" && strings.TrimSpace(in.Subject) == "" {
		_ = st.mutate(func(aState *alertsState) error {
			delete(aState.Templates, key)
			return nil
		})
		base.Overridden = false
		writeJSON(w, http.StatusOK, base)
		return nil
	}
	subject := strings.TrimSpace(in.Subject)
	if subject == "" || strings.ContainsAny(subject, "\r\n") || len(subject) > 180 {
		return errf(http.StatusUnprocessableEntity, "invalid_subject", "subject is required, one line, at most 180 characters")
	}
	body := strings.ReplaceAll(in.Body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	if len(body) > 4000 {
		return errf(http.StatusUnprocessableEntity, "invalid_body", "body is at most 4000 characters")
	}
	if bad := mailUnknownPlaceholders(subject+"\n"+body, base.Placeholders); len(bad) > 0 {
		return errf(http.StatusUnprocessableEntity, "unknown_placeholder", "unknown placeholder {{%s}}", bad[0])
	}
	_ = st.mutate(func(aState *alertsState) error {
		if aState.Templates == nil {
			aState.Templates = map[string]storedLetter{}
		}
		aState.Templates[key] = storedLetter{Subject: subject, Body: body}
		return nil
	})
	base.Subject, base.Body, base.Overridden = subject, body, true
	writeJSON(w, http.StatusOK, base)
	return nil
}
