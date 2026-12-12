// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Reminder channels (phase 2 workstream N). Every channel sits behind the
// Notifier interface. In-app reminders are live and use the notifications
// centre (admin_notify.go). Email (SMTP) and WhatsApp (WhatsApp Business
// Cloud API) run in OUTBOX MODE: each message is rendered and stored with
// status "not sent — channel not configured" and shown on the Outbox screen.
// The owner has not approved a provider, so an adapter counts as configured
// only when every RECORDS_SMTP_* or RECORDS_WHATSAPP_* key is set AND
// RECORDS_NOTIFY_LIVE=1; neither is set in any environment of this build.
// Go-live steps: docs/project/GAPS_AND_BLOCKERS.md PG-25.

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// Notifier delivers one rendered message on one channel.
type Notifier interface {
	Channel() string
	// Configured reports whether real delivery is enabled; when false the
	// message stays in the outbox.
	Configured() bool
	// Send delivers m to the raw address (email address or E.164 phone);
	// the outbox keeps only the masked address. It returns a provider id.
	Send(ctx context.Context, m OutboxMessage, to string) (string, error)
}

const (
	outboxNotSent      = "not_sent_channel_not_configured"
	outboxNotSentLabel = "not sent — channel not configured"
	alertsSendTimeout  = 15 * time.Second
)

// alertsLiveApproved is the owner's switch for real delivery.
func alertsLiveApproved(getenv func(string) string) bool { return getenv("RECORDS_NOTIFY_LIVE") == "1" }

// ---------- email (SMTP) ----------

// smtpConfig comes only from the environment.
type smtpConfig struct {
	Host, Port, Username, Password, From, FromName string
}

func smtpConfigFromEnv(getenv func(string) string) smtpConfig {
	return smtpConfig{Host: getenv("RECORDS_SMTP_HOST"), Port: getenv("RECORDS_SMTP_PORT"), Username: getenv("RECORDS_SMTP_USERNAME"),
		Password: getenv("RECORDS_SMTP_PASSWORD"), From: getenv("RECORDS_SMTP_FROM"), FromName: getenv("RECORDS_SMTP_FROM_NAME")}
}

func (c smtpConfig) complete() bool {
	return c.Host != "" && c.Port != "" && c.Username != "" && c.Password != "" && c.From != ""
}

// SMTPNotifier sends email through an SMTP relay (STARTTLS when offered).
type SMTPNotifier struct {
	cfg  smtpConfig
	live bool
}

func newSMTPNotifier(getenv func(string) string) *SMTPNotifier {
	return &SMTPNotifier{cfg: smtpConfigFromEnv(getenv), live: alertsLiveApproved(getenv)}
}

func (n *SMTPNotifier) Channel() string  { return "email" }
func (n *SMTPNotifier) Configured() bool { return n.live && n.cfg.complete() }

func (n *SMTPNotifier) Send(ctx context.Context, m OutboxMessage, to string) (string, error) {
	if !n.Configured() {
		return "", fmt.Errorf("email channel not configured")
	}
	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(m.Subject, "\r\n") {
		return "", fmt.Errorf("email header contains a line break")
	}
	ctx, cancel := context.WithTimeout(ctx, alertsSendTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(n.cfg.Host, n.cfg.Port))
	if err != nil {
		return "", fmt.Errorf("dial smtp %s: %w", n.cfg.Host, err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, n.cfg.Host)
	if err != nil {
		conn.Close()
		return "", fmt.Errorf("smtp hello: %w", err)
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(alertsTLSConfig(n.cfg.Host)); err != nil {
			return "", fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if err := c.Auth(smtp.PlainAuth("", n.cfg.Username, n.cfg.Password, n.cfg.Host)); err != nil {
		return "", fmt.Errorf("smtp auth: %w", err)
	}
	env, header := smtpFrom(n.cfg.From, n.cfg.FromName)
	if env == "" || strings.ContainsAny(header, "\r\n") {
		return "", fmt.Errorf("smtp from address is not usable")
	}
	if err := c.Mail(env); err != nil {
		return "", fmt.Errorf("smtp mail from: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return "", fmt.Errorf("smtp rcpt: %w", err)
	}
	wc, err := c.Data()
	if err != nil {
		return "", fmt.Errorf("smtp data: %w", err)
	}
	id := newID("eml_")
	msg := mailCompose(header, to, m.Subject, m.Body, id)
	if _, err := io.WriteString(wc, msg); err != nil {
		wc.Close()
		return "", fmt.Errorf("smtp write: %w", err)
	}
	if err := wc.Close(); err != nil {
		return "", fmt.Errorf("smtp end data: %w", err)
	}
	return id, c.Quit()
}

// smtpFrom splits the mailbox (MAIL FROM) from the visible header.
// RECORDS_SMTP_FROM_NAME, or a "Name <mailbox>" value, becomes the display name.
func smtpFrom(from, name string) (envelope, header string) {
	from = strings.TrimSpace(from)
	if i := strings.Index(from, "<"); i >= 0 && strings.HasSuffix(from, ">") {
		if name == "" {
			name = strings.Trim(strings.TrimSpace(from[:i]), `"`)
		}
		from = strings.TrimSpace(strings.TrimSuffix(from[i+1:], ">"))
	}
	if from == "" || strings.ContainsAny(from, " \t\r\n<>") {
		return "", ""
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\r\n") {
		return from, from
	}
	name = strings.ReplaceAll(name, `"`, "")
	return from, `"` + name + `" <` + from + `>`
}

// ---------- WhatsApp Business Cloud API ----------

type whatsAppConfig struct {
	Token, PhoneNumberID, APIBase, APIVersion string
}

func whatsAppConfigFromEnv(getenv func(string) string) whatsAppConfig {
	c := whatsAppConfig{Token: getenv("RECORDS_WHATSAPP_TOKEN"), PhoneNumberID: getenv("RECORDS_WHATSAPP_PHONE_NUMBER_ID"),
		APIBase: getenv("RECORDS_WHATSAPP_API_BASE"), APIVersion: getenv("RECORDS_WHATSAPP_API_VERSION")}
	if c.APIBase == "" {
		c.APIBase = "https://graph.facebook.com"
	}
	if c.APIVersion == "" {
		c.APIVersion = "v21.0"
	}
	return c
}

// WhatsAppNotifier sends pre-approved template messages.
type WhatsAppNotifier struct {
	cfg    whatsAppConfig
	live   bool
	client *http.Client
}

func newWhatsAppNotifier(getenv func(string) string) *WhatsAppNotifier {
	return &WhatsAppNotifier{cfg: whatsAppConfigFromEnv(getenv), live: alertsLiveApproved(getenv), client: &http.Client{Timeout: alertsSendTimeout}}
}

func (n *WhatsAppNotifier) Channel() string { return "whatsapp" }
func (n *WhatsAppNotifier) Configured() bool {
	return n.live && n.cfg.Token != "" && n.cfg.PhoneNumberID != ""
}

// whatsAppPayload is the Cloud API template message body.
func whatsAppPayload(m OutboxMessage, to string) map[string]any {
	params := make([]map[string]string, 0, len(m.Variables))
	for _, v := range m.Variables {
		params = append(params, map[string]string{"type": "text", "text": v})
	}
	lang := "en"
	if m.Language == "hi" {
		lang = "hi"
	}
	return map[string]any{"messaging_product": "whatsapp", "to": strings.TrimPrefix(to, "+"), "type": "template",
		"template": map[string]any{"name": m.Template, "language": map[string]string{"code": lang},
			"components": []map[string]any{{"type": "body", "parameters": params}}}}
}

func (n *WhatsAppNotifier) Send(ctx context.Context, m OutboxMessage, to string) (string, error) {
	if !n.Configured() {
		return "", fmt.Errorf("whatsapp channel not configured")
	}
	b, err := json.Marshal(whatsAppPayload(m, to))
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, alertsSendTimeout)
	defer cancel()
	url := strings.TrimRight(n.cfg.APIBase, "/") + "/" + n.cfg.APIVersion + "/" + n.cfg.PhoneNumberID + "/messages"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+n.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := n.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("whatsapp send: %w", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("whatsapp send: status %d", res.StatusCode)
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &out); err != nil || len(out.Messages) == 0 {
		return "", fmt.Errorf("whatsapp send: unexpected response")
	}
	return out.Messages[0].ID, nil
}

// alertsNotifiers returns the email and WhatsApp adapters, built from the
// environment on first use (tests replace them).
func (s *Server) alertsNotifiers() map[string]Notifier {
	h := &s.alerts
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.notifiers == nil {
		h.notifiers = map[string]Notifier{"email": newSMTPNotifier(os.Getenv), "whatsapp": newWhatsAppNotifier(os.Getenv)}
	}
	return h.notifiers
}

// alertsChannelStatus describes each channel for the settings and outbox screens.
func (s *Server) alertsChannelStatus() []map[string]any {
	ns := s.alertsNotifiers()
	out := []map[string]any{{"channel": "in_app", "label": "In-app", "configured": true, "mode": "live",
		"note": "Shown in the notifications centre to the addressed members."}}
	for _, ch := range []string{"email", "whatsapp"} {
		n := ns[ch]
		mode := "outbox"
		if n != nil && n.Configured() {
			mode = "live"
		}
		label := map[string]string{"email": "Email", "whatsapp": "WhatsApp"}[ch]
		out = append(out, map[string]any{"channel": ch, "label": label, "configured": mode == "live", "mode": mode,
			"note": "Outbox mode: messages are rendered and stored, not sent. No provider is approved yet."})
	}
	return out
}

func alertsTLSConfig(host string) *tls.Config {
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}
