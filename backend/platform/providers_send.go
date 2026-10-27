// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Generic HTTPS adapters for the email API and DLT SMS providers, the public
// address and the OCR settings other workstreams read (workstream K). Both
// adapters send only when RECORDS_NOTIFY_LIVE=1 (owner approval); otherwise
// they report "not configured" and messages stay in the outbox.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// providerHTTPClient sends provider requests; tests replace it.
var providerHTTPClient = &http.Client{Timeout: alertsSendTimeout}

func providerPost(ctx context.Context, endpoint, header, key string, payload any) (string, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, alertsSendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	if header == "" || strings.EqualFold(header, "Authorization") {
		req.Header.Set("Authorization", "Bearer "+key)
	} else {
		req.Header.Set(header, key)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := providerHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("provider unreachable")
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("provider answered status %d", res.StatusCode)
	}
	var out struct {
		ID        string `json:"id"`
		MessageID string `json:"message_id"`
		RequestID string `json:"request_id"`
	}
	_ = json.Unmarshal(body, &out)
	for _, id := range []string{out.ID, out.MessageID, out.RequestID} {
		if id != "" {
			return truncate(id, 120), nil
		}
	}
	return "accepted", nil
}

// ---------- email API ----------

type emailAPIConfig struct{ URL, Key, Header, From string }

func (c emailAPIConfig) complete() bool { return c.URL != "" && c.Key != "" && c.From != "" }

// EmailAPINotifier posts {from, to, subject, text} to an HTTPS email API.
type EmailAPINotifier struct {
	cfg  emailAPIConfig
	live bool
}

func newEmailAPINotifier(getenv func(string) string, c ProviderConfig) *EmailAPINotifier {
	cfg := emailAPIConfig{URL: c.Fields["api_url"], Header: c.Fields["auth_header"], From: c.Fields["from"]}
	if c.Enabled && c.Fields["api_key"] != "" {
		cfg.Key = providerResolveRef(c.Fields["api_key"], false)
	}
	if !c.Enabled {
		cfg = emailAPIConfig{}
	}
	return &EmailAPINotifier{cfg: cfg, live: alertsLiveApproved(getenv)}
}

func (n *EmailAPINotifier) Channel() string  { return "email" }
func (n *EmailAPINotifier) Configured() bool { return n.live && n.cfg.complete() }

func (n *EmailAPINotifier) Send(ctx context.Context, m OutboxMessage, to string) (string, error) {
	if !n.Configured() {
		return "", fmt.Errorf("email channel not configured")
	}
	if strings.ContainsAny(m.Subject+to, "\r\n") {
		return "", fmt.Errorf("email: line break in a header")
	}
	return providerPost(ctx, n.cfg.URL, n.cfg.Header, n.cfg.Key, map[string]any{"from": n.cfg.From, "to": to, "subject": m.Subject, "text": m.Body})
}

// ---------- SMS (DLT) ----------

type smsConfig struct {
	URL, Key, Header, Sender, Entity string
	Templates                        map[string]string
}

func (c smsConfig) complete() bool {
	return c.URL != "" && c.Key != "" && c.Sender != "" && c.Entity != "" && len(c.Templates) > 0
}

// SMSNotifier posts DLT-compliant messages to a generic HTTPS gateway:
// {sender, to, message, template_id, entity_id}. A message whose template
// has no registered DLT id is refused (operators drop unregistered text).
type SMSNotifier struct {
	cfg  smsConfig
	live bool
}

func newSMSNotifier(getenv func(string) string, c ProviderConfig) *SMSNotifier {
	cfg := smsConfig{Templates: map[string]string{}}
	if c.Enabled {
		cfg.URL, cfg.Header, cfg.Sender, cfg.Entity = c.Fields["api_url"], c.Fields["auth_header"], c.Fields["sender_id"], c.Fields["principal_entity_id"]
		cfg.Key = providerResolveRef(c.Fields["api_key"], false)
		for _, l := range strings.Split(c.Fields["template_ids"], "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
				cfg.Templates[k] = v
			}
		}
	}
	return &SMSNotifier{cfg: cfg, live: alertsLiveApproved(getenv)}
}

func (n *SMSNotifier) Channel() string  { return "sms" }
func (n *SMSNotifier) Configured() bool { return n.live && n.cfg.complete() }

func (n *SMSNotifier) Send(ctx context.Context, m OutboxMessage, to string) (string, error) {
	if !n.Configured() {
		return "", fmt.Errorf("sms channel not configured")
	}
	if !alertsPhoneRe.MatchString(to) {
		return "", fmt.Errorf("sms: the number must be in international format")
	}
	tpl := n.cfg.Templates[m.Template]
	if tpl == "" {
		return "", fmt.Errorf("sms: no DLT template id registered for %q", m.Template)
	}
	return providerPost(ctx, n.cfg.URL, n.cfg.Header, n.cfg.Key, map[string]any{"sender": n.cfg.Sender, "to": to, "message": m.Body,
		"template_id": tpl, "entity_id": n.cfg.Entity, "variables": m.Variables})
}

// smsNotifier is the SMS adapter from the stored provider (SMS has no
// environment fallback).
func (s *Server) smsNotifier() *SMSNotifier {
	c, _ := s.providerConfig("sms")
	return newSMSNotifier(s.providerGetenv("sms"), c)
}

// emailNotifier is the email adapter: the API mode when stored, else SMTP
// (stored settings or the environment).
func (s *Server) emailNotifier() Notifier {
	if c, ok := s.providerConfig("email"); ok && c.Mode == "api" {
		return newEmailAPINotifier(s.providerGetenv("email"), c)
	}
	return newSMTPNotifier(s.providerGetenv("email"))
}

// ---------- public address and OCR ----------

// publicBaseURL is the address used in links: the hosting provider's when
// stored and on, else RECORDS_PUBLIC_BASE_URL, else the placeholder.
func (s *Server) publicBaseURL() string {
	if c, ok := s.providerConfig("hosting"); ok && c.Enabled {
		if u := strings.TrimRight(c.Fields["public_base_url"], "/"); strings.HasPrefix(u, "https://") {
			return u
		}
	}
	return alertsBaseURL()
}

// OCRSettings is what the OCR engine (workstream U) reads; see
// CONTRACTS_PHASE2.md, workstream K notes.
type OCRSettings struct {
	Enabled     bool   `json:"enabled"`
	Mode        string `json:"mode"` // default | vision
	Languages   string `json:"languages"`
	VisionURL   string `json:"vision_url,omitempty"`
	VisionModel string `json:"vision_model,omitempty"` // workstream AI: the model the vision server serves
	VisionKey   string `json:"-"`                      // resolved from its reference; never logged or returned
}

// OCRSettings returns the stored OCR provider; ok=false when none is stored
// (the engine then keeps its own defaults).
func (s *Server) OCRSettings() (OCRSettings, bool) {
	c, ok := s.providerConfig("ocr")
	if !ok {
		return OCRSettings{}, false
	}
	o := OCRSettings{Enabled: c.Enabled, Mode: c.Mode, Languages: c.Fields["languages"]}
	if c.Enabled && c.Mode == "vision" {
		o.VisionURL, o.VisionKey = c.Fields["vision_url"], providerResolveRef(c.Fields["vision_key"], false)
		o.VisionModel = c.Fields["vision_model"]
	}
	return o, true
}
