// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// External providers in the settings registry (workstream K): email, WhatsApp
// Business, SMS (DLT), OCR, digital signing, two-factor login and hosting.
// Each provider is one registry key "providers.<id>" holding
// {enabled, mode, fields}; it is set per platform or per environment (so UAT
// and production can differ, and either can be switched off), and every
// change waits for a second person. Secrets are never stored: a secret field
// holds a reference (env:NAME, file:/path or vault:path) resolved only when
// the provider is used. When no value is stored the adapters keep reading the
// RECORDS_* environment variables, so existing deployments are unchanged.
// See docs/project/PROVIDERS.md.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"interim-registers/signing"
)

type providerField struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"` // text | host | port | email | url | endpoint | model | seconds | features | enum | secret | secret_file | sender_id | dlt_id | dlt_templates | list
	Env      string   `json:"env,omitempty"`
	Modes    []string `json:"modes,omitempty"` // empty = every mode
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
	Help     string   `json:"help"`
}

type providerDef struct {
	ID       string          `json:"id"`
	Label    string          `json:"label"`
	ModeEnv  string          `json:"mode_env,omitempty"` // env name the mode maps to (signing)
	Modes    []string        `json:"modes"`
	Fields   []providerField `json:"fields"`
	Adapter  string          `json:"adapter"` // wired | configuration_only
	What     string          `json:"what"`
	Where    string          `json:"where"`
	Decision string          `json:"decision"`
	Test     string          `json:"test"`
}

const aiEndpointHelp = "OpenAI-compatible base address inside your deployment, for example http://ai-chat:8080/v1. Plain http only for an internal service name or private address; public AI services are refused."

const providerSecretHelp = "A reference, never the secret: env:NAME (an environment variable of the API process), file:/absolute/path (a file readable only by the API) or vault:path (secret store; not connected in this build)."

var providerDefs = []providerDef{
	{ID: "email", Label: "Email", Modes: []string{"smtp", "api"}, Adapter: "wired",
		What:     "Sends reminders, chasers, sign-in codes and the outbox's email messages, by SMTP or by a generic HTTPS JSON email API ({from, to, subject, text} with the key in an auth header). Messages stay in the outbox until RECORDS_NOTIFY_LIVE=1.",
		Where:    "From your email service (for example Amazon SES, Microsoft 365, Zoho or SendGrid): SMTP host, port 587 with STARTTLS, a sending user and its password or API key, and a verified From address (SPF and DKIM set on the domain).",
		Decision: "Owner approval of a provider and of live sending (RECORDS_NOTIFY_LIVE=1); until then messages stay in the outbox (tracker: Needs the owner).",
		Test:     "Checks the fields and connects to the SMTP host. With live sending approved it sends a test message to you.",
		Fields: []providerField{
			{Name: "host", Label: "SMTP host", Kind: "host", Env: "RECORDS_SMTP_HOST", Modes: []string{"smtp"}, Required: true, Help: "For example email-smtp.ap-south-1.amazonaws.com."},
			{Name: "port", Label: "SMTP port", Kind: "port", Env: "RECORDS_SMTP_PORT", Modes: []string{"smtp"}, Required: true, Help: "587 (STARTTLS) or 465 (TLS)."},
			{Name: "username", Label: "SMTP user", Kind: "text", Env: "RECORDS_SMTP_USERNAME", Modes: []string{"smtp"}, Required: true, Help: "The sending account or access key id."},
			{Name: "password", Label: "SMTP password", Kind: "secret", Env: "RECORDS_SMTP_PASSWORD", Modes: []string{"smtp"}, Required: true, Help: providerSecretHelp},
			{Name: "api_url", Label: "Email API address", Kind: "url", Modes: []string{"api"}, Required: true, Help: "The provider's HTTPS send endpoint."},
			{Name: "api_key", Label: "Email API key", Kind: "secret", Modes: []string{"api"}, Required: true, Help: providerSecretHelp},
			{Name: "auth_header", Label: "Auth header", Kind: "header", Modes: []string{"api"}, Help: "Header that carries the key; default Authorization (sent as \"Bearer <key>\"). Use for example X-Api-Key for services that expect the bare key."},
			{Name: "from", Label: "From address", Kind: "email", Env: "RECORDS_SMTP_FROM", Required: true, Help: "A verified sender, for example records@complymgmt.ai."},
		}},
	{ID: "whatsapp", Label: "WhatsApp Business (Cloud API)", Modes: []string{"cloud_api"}, Adapter: "wired",
		What:     "Sends reminder templates through Meta's WhatsApp Business Cloud API.",
		Where:    "Meta Business Manager → WhatsApp → API setup: the phone number id, a permanent system-user access token, and approved message templates.",
		Decision: "Owner's WhatsApp Business account, display name and template approval; live sending approval (RECORDS_NOTIFY_LIVE=1).",
		Test:     "Checks the fields. With live sending approved it sends the test template to the number you give.",
		Fields: []providerField{
			{Name: "phone_number_id", Label: "Phone number id", Kind: "text", Env: "RECORDS_WHATSAPP_PHONE_NUMBER_ID", Required: true, Help: "The numeric id shown under API setup (not the phone number)."},
			{Name: "token", Label: "Access token", Kind: "secret", Env: "RECORDS_WHATSAPP_TOKEN", Required: true, Help: providerSecretHelp},
			{Name: "api_base", Label: "API base", Kind: "url", Env: "RECORDS_WHATSAPP_API_BASE", Help: "Default https://graph.facebook.com."},
			{Name: "api_version", Label: "API version", Kind: "text", Env: "RECORDS_WHATSAPP_API_VERSION", Help: "For example v21.0."},
		}},
	{ID: "sms", Label: "SMS (DLT registered)", Modes: []string{"http_api"}, Adapter: "wired",
		What:     "Text messages for reminders and one-time passwords. Indian commercial SMS needs DLT registration: the sender id (header) and each template id must be registered by the principal entity.",
		Where:    "Your DLT operator portal (Jio, Airtel, Vi or BSNL): principal entity id, 6-letter header, template ids; the SMS gateway (for example MSG91 or Gupshup) gives the API address and key.",
		Decision: "Owner choice of SMS gateway and DLT registration (tracker: Needs the owner). The generic adapter posts {sender, to, message, template_id, entity_id} as JSON; messages stay in the outbox until RECORDS_NOTIFY_LIVE=1.",
		Test:     "Checks the DLT fields. With live sending approved it sends the otp template to the number you give.",
		Fields: []providerField{
			{Name: "gateway", Label: "Gateway", Kind: "enum", Options: []string{"msg91", "gupshup", "textlocal", "other"}, Required: true, Help: "The SMS gateway contracted."},
			{Name: "api_url", Label: "Gateway API address", Kind: "url", Required: true, Help: "HTTPS send endpoint of the gateway."},
			{Name: "api_key", Label: "Gateway API key", Kind: "secret", Required: true, Help: providerSecretHelp},
			{Name: "auth_header", Label: "Auth header", Kind: "header", Help: "Header that carries the key; default Authorization (Bearer)."},
			{Name: "sender_id", Label: "DLT sender id (header)", Kind: "sender_id", Required: true, Help: "Six capital letters registered on DLT, for example CMPLMG."},
			{Name: "principal_entity_id", Label: "DLT principal entity id", Kind: "dlt_id", Required: true, Help: "The 19-digit PE id from the DLT portal."},
			{Name: "template_ids", Label: "DLT template ids", Kind: "dlt_templates", Required: true, Help: "One per line: name=19-digit template id, for example reminder_due=1107160000000000001."},
		}},
	{ID: "ocr", Label: "OCR", Modes: []string{"default", "vision"}, Adapter: "configuration_only",
		What:     "Reads scanned registers and PDFs. The default engine runs inside the deployment; the optional vision mode also asks the self-hosted vision model (providers.ai, D-026), and every value it reads waits for a person to confirm it.",
		Where:    "Default: nothing to obtain. Vision: the address of the vision model server in your deployment (the optional ai-vision service in deploy/compose.yaml) and the model name it serves.",
		Decision: "The vision model runs on the owner's own infrastructure (D-026); a public AI service is refused. Switching vision on still needs the second approver.",
		Test:     "Checks the fields and, in vision mode, asks the vision server which models it serves. No document is sent.",
		Fields: []providerField{
			{Name: "languages", Label: "Languages", Kind: "text", Help: "Tesseract language codes, for example eng+hin+kan."},
			{Name: "vision_url", Label: "Vision endpoint", Kind: "endpoint", Env: "RECORDS_AI_VISION_URL", Modes: []string{"vision"}, Required: true, Help: aiEndpointHelp},
			{Name: "vision_model", Label: "Vision model", Kind: "model", Env: "RECORDS_AI_VISION_MODEL", Modes: []string{"vision"}, Help: "The model name the vision server serves; default qwen2.5-vl-7b-instruct."},
			{Name: "vision_key", Label: "Vision API key", Kind: "secret", Env: "RECORDS_AI_VISION_KEY", Modes: []string{"vision"}, Help: "Optional. " + providerSecretHelp},
		}},
	{ID: "ai", Label: "AI models (self-hosted)", Modes: []string{"self_hosted"}, Adapter: "wired",
		What:     "Open-source language and embedding models served inside the deployment (llama.cpp on CPU or vLLM on GPU). They draft answers in MySpace when the rule-based assistant does not recognise a question, suggest fields for unmatched columns, and draft plain-language advisory summaries. Every output is labelled, cites its sources and needs a person to accept it; switched off, every feature keeps its rule-based path.",
		Where:    "The optional ai-chat and ai-embed services in deploy/compose.yaml (models and checksums in DEPENDENCIES.md). Give the addresses as the API sees them, for example http://ai-chat:8080/v1.",
		Decision: "D-026: models run on the owner's infrastructure only; no employee or client data goes to an external AI service. Each organisation can switch AI off (ai.org_enabled).",
		Test:     "Lists the models each server serves, runs one short completion and one embedding with synthetic text, and reports the time taken. No client data is sent.",
		Fields: []providerField{
			{Name: "chat_url", Label: "Chat endpoint", Kind: "endpoint", Env: "RECORDS_AI_URL", Required: true, Help: aiEndpointHelp},
			{Name: "chat_model", Label: "Chat model", Kind: "model", Env: "RECORDS_AI_CHAT_MODEL", Required: true, Help: "The name the server serves: qwen2.5-7b-instruct (production, GPU) or qwen2.5-1.5b-instruct (CPU, UAT)."},
			{Name: "embed_url", Label: "Embedding endpoint", Kind: "endpoint", Env: "RECORDS_AI_EMBED_URL", Help: "Optional. " + aiEndpointHelp + " Without it, mapping suggestions are off and the assistant searches by words only."},
			{Name: "embed_model", Label: "Embedding model", Kind: "model", Env: "RECORDS_AI_EMBED_MODEL", Help: "For example bge-m3 (covers Hindi and other Indian scripts)."},
			{Name: "api_key", Label: "API key", Kind: "secret", Env: "RECORDS_AI_API_KEY", Help: "Optional: the key the model servers were started with (--api-key). " + providerSecretHelp},
			{Name: "timeout_seconds", Label: "Timeout (seconds)", Kind: "seconds", Env: "RECORDS_AI_TIMEOUT_SECONDS", Help: "Longest wait for one model call, 5 to 300 (default 60). CPU servers need longer than GPU ones."},
			{Name: "features", Label: "Features", Kind: "features", Env: "RECORDS_AI_FEATURES", Help: "Comma-separated: assistant, mapping, ocr, advisory, classify, documents. Empty means all six."},
		}},
	{ID: "signing", Label: "Digital signing", ModeEnv: "RECORDS_SIGN_PROVIDER", Modes: []string{"pkcs12", "pem", "service", "esign_asp"}, Adapter: "wired",
		What:     "Signs employee documents and register packs (PAdES). pkcs12 and pem use a certificate held by the deployment (UAT); service calls a DSC or HSM signing service; esign_asp is Aadhaar eSign through a licensed ESP.",
		Where:    "A Class 3 document-signer certificate from a licensed Certifying Authority (eMudhra, Sify, Capricorn and others), or the URL and token of your signing service; eSign needs an ESP agreement.",
		Decision: "Owner's choice of certificate or eSign provider and who signs on the client's behalf.",
		Test:     "Loads the certificate or service with these settings and signs a test digest.",
		Fields: []providerField{
			{Name: "p12_file", Label: "PKCS#12 file", Kind: "secret_file", Env: "RECORDS_SIGN_P12_FILE", Modes: []string{"pkcs12"}, Required: true, Help: "file:/path to the .p12, or env:NAME holding that path."},
			{Name: "p12_password_file", Label: "PKCS#12 password file", Kind: "secret_file", Env: "RECORDS_SIGN_P12_PASSWORD_FILE", Modes: []string{"pkcs12"}, Required: true, Help: "file:/path to a file holding the password."},
			{Name: "cert_file", Label: "Certificate (PEM)", Kind: "secret_file", Env: "RECORDS_SIGN_CERT_FILE", Modes: []string{"pem"}, Required: true, Help: "file:/path to the certificate chain."},
			{Name: "key_file", Label: "Private key (PEM)", Kind: "secret_file", Env: "RECORDS_SIGN_KEY_FILE", Modes: []string{"pem"}, Required: true, Help: "file:/path to the key."},
			{Name: "service_url", Label: "Signing service address", Kind: "url", Env: "RECORDS_SIGN_SERVICE_URL", Modes: []string{"service"}, Required: true, Help: "HTTPS address of the signing service."},
			{Name: "service_token_file", Label: "Service token file", Kind: "secret_file", Env: "RECORDS_SIGN_SERVICE_TOKEN_FILE", Modes: []string{"service"}, Required: true, Help: "file:/path to the bearer token."},
			{Name: "service_reference", Label: "Signer reference", Kind: "text", Env: "RECORDS_SIGN_SERVICE_REFERENCE", Modes: []string{"service"}, Help: "The key or signer id at the service."},
			{Name: "service_cert_file", Label: "Service certificate (PEM)", Kind: "secret_file", Env: "RECORDS_SIGN_SERVICE_CERT_FILE", Modes: []string{"service"}, Help: "Optional: the signer certificate."},
		}},
	{ID: "two_factor", Label: "Two-factor login", Modes: []string{"totp", "sms_otp", "email_otp"}, Adapter: "wired",
		What:     "A second factor at sign-in: an authenticator app (TOTP, built in), or a one-time code by email or SMS through the providers above. Who must use it is the Security policy (security.mfa_policy).",
		Where:    "TOTP needs nothing external. SMS and email OTP use the SMS (with a DLT OTP template) and email providers.",
		Decision: "Owner's MFA rollout: the default policy requires it for approvers, administrators and sensitive capabilities; blocking unenrolled users is a separate switch (security.mfa_enforce_unenrolled).",
		Test:     "Checks the fields and that the chosen channel's provider is configured.",
		Fields: []providerField{
			{Name: "issuer", Label: "Issuer name", Kind: "text", Required: true, Help: "Shown in the authenticator app, for example ComplyMgmt Records."},
			{Name: "required_roles", Label: "Roles that must use it", Kind: "list", Help: "Comma-separated role ids, for example platform_admin,company_admin."},
		}},
	{ID: "hosting", Label: "Hosting and deployment", Modes: []string{"deployment"}, Adapter: "wired",
		What:     "The public address used in links in messages and the expectations checked at go-live. Secure cookies are set when the API starts (RECORDS_SECURE_COOKIES) and cannot change at run time; retention bounds are under Privacy and retention.",
		Where:    "Your DNS and TLS certificate for the public address.",
		Decision: "Owner's hosting decision (tracker: Needs the owner).",
		Test:     "Checks that the address is HTTPS and that this API runs with secure cookies.",
		Fields: []providerField{
			{Name: "public_base_url", Label: "Public address", Kind: "url", Env: "RECORDS_PUBLIC_BASE_URL", Required: true, Help: "For example https://records.complymgmt.ai."},
		}},
}

var providerByID = func() map[string]*providerDef {
	m := map[string]*providerDef{}
	for i := range providerDefs {
		m[providerDefs[i].ID] = &providerDefs[i]
	}
	return m
}()

// ProviderConfig is the stored value of providers.<id>.
type ProviderConfig struct {
	Enabled bool              `json:"enabled"`
	Mode    string            `json:"mode"`
	Fields  map[string]string `json:"fields"`
}

var (
	providerRefRe      = regexp.MustCompile(`^(env:[A-Z][A-Z0-9_]{1,80}|file:/[A-Za-z0-9._/\-]{1,200}|vault:[a-z0-9][a-z0-9/_.\-]{1,120})$`)
	providerHostRe     = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9\-]{0,62}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9\-]{0,62}[A-Za-z0-9])?)+$`)
	providerEmailRe    = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
	providerSenderRe   = regexp.MustCompile(`^[A-Z]{6}$`)
	providerDLTRe      = regexp.MustCompile(`^[0-9]{19}$`)
	providerTplLineRe  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}=[0-9]{19}$`)
	providerListItemRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)
	providerHeaderRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{1,40}$`)
)

func (f providerField) inMode(mode string) bool { return len(f.Modes) == 0 || contains(f.Modes, mode) }

// providerValidate checks a provider value; the message names the field.
func providerValidate(id string, raw json.RawMessage) (json.RawMessage, string) {
	p := providerByID[id]
	if p == nil {
		return nil, "unknown provider"
	}
	var c ProviderConfig
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, "must be {enabled, mode, fields}"
	}
	if !contains(p.Modes, c.Mode) {
		return nil, "mode must be one of " + strings.Join(p.Modes, ", ")
	}
	known := map[string]providerField{}
	for _, f := range p.Fields {
		if f.inMode(c.Mode) {
			known[f.Name] = f
		}
	}
	out := map[string]string{}
	for k, v := range c.Fields {
		f, ok := known[k]
		if !ok {
			return nil, k + ": not a field of " + p.Label + " in mode " + c.Mode
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if msg := providerCheckField(f, v); msg != "" {
			return nil, f.Label + ": " + msg
		}
		out[k] = v
	}
	if c.Enabled {
		for _, f := range known {
			if f.Required && out[f.Name] == "" {
				return nil, f.Label + ": required when the provider is on"
			}
		}
	}
	c.Fields = out
	b, err := json.Marshal(c)
	if err != nil {
		return nil, "cannot encode"
	}
	return b, ""
}

func providerCheckField(f providerField, v string) string {
	if len(v) > 600 || strings.IndexFunc(v, func(r rune) bool { return r < 0x20 && r != '\n' }) >= 0 {
		return "too long or has control characters"
	}
	switch f.Kind {
	case "secret", "secret_file":
		if !providerRefRe.MatchString(v) || strings.Contains(v, "..") {
			return "give a reference (env:NAME, file:/path or vault:path), never the secret itself"
		}
	case "host":
		if !providerHostRe.MatchString(v) {
			return "must be a host name such as smtp.example.com"
		}
	case "port":
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil || fmt.Sprint(n) != v || n < 1 || n > 65535 {
			return "must be a port number"
		}
	case "email":
		if !providerEmailRe.MatchString(v) {
			return "must be an email address"
		}
	case "url":
		if !cmsSafeLink(v) || !strings.HasPrefix(v, "https://") || strings.Contains(v, "@") {
			return "must be an https:// address without credentials"
		}
	case "endpoint", "model", "seconds", "features":
		return aiCheckProviderField(f.Kind, v)
	case "enum":
		if !contains(f.Options, v) {
			return "must be one of " + strings.Join(f.Options, ", ")
		}
	case "sender_id":
		if !providerSenderRe.MatchString(v) {
			return "must be six capital letters"
		}
	case "dlt_id":
		if !providerDLTRe.MatchString(v) {
			return "must be 19 digits"
		}
	case "dlt_templates":
		for _, l := range strings.Split(v, "\n") {
			if l = strings.TrimSpace(l); l != "" && !providerTplLineRe.MatchString(l) {
				return "each line must be name=19-digit id"
			}
		}
	case "header":
		if !providerHeaderRe.MatchString(v) {
			return "must be an HTTP header name such as Authorization or X-Api-Key"
		}
	case "list":
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" && !providerListItemRe.MatchString(x) {
				return "comma-separated ids (lower case)"
			}
		}
	default:
		if strings.ContainsAny(v, "<>{}`\\") {
			return "plain text only"
		}
	}
	return ""
}

func init() {
	n := len(settingDefs)
	for _, p := range providerDefs {
		p := p
		settingDefs = append(settingDefs, settingDef{Key: "providers." + p.ID, Area: "Providers", Label: p.Label,
			Description: p.What, Kind: settingKindEditable, Class: "business", Type: "provider",
			Default: func() any { return ProviderConfig{Enabled: false, Mode: p.Modes[0], Fields: map[string]string{}} },
			Cap:     settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true,
			ReadBy: map[string]string{"wired": "the " + p.Label + " adapter (environment variables are the fallback)", "configuration_only": "stored for the adapter; no adapter in this build"}[p.Adapter]})
	}
	for i := n; i < len(settingDefs); i++ {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
}

// ---------- resolution ----------

// providerConfig is the stored configuration in force, or ok=false when
// none is stored (the adapter then reads the environment).
func (s *Server) providerConfig(id string) (ProviderConfig, bool) {
	var c ProviderConfig
	if !s.settingIfSet("", "providers."+id, &c) {
		return c, false
	}
	return c, true
}

// providerResolveRef reads a secret reference ("" when it cannot be read).
// For a secret_file field it returns the path instead of the contents.
func providerResolveRef(ref string, asPath bool) string {
	switch {
	case strings.HasPrefix(ref, "env:"):
		return os.Getenv(strings.TrimPrefix(ref, "env:"))
	case strings.HasPrefix(ref, "file:"):
		p := filepath.Clean(strings.TrimPrefix(ref, "file:"))
		if asPath {
			return p
		}
		b, err := os.ReadFile(p) // #nosec G304 -- administrator-configured reference, validated
		if err != nil {
			return ""
		}
		return strings.TrimRight(string(b), "\r\n")
	}
	return "" // vault: no secret store is connected in this build
}

// providerGetenv returns the lookup an adapter reads its RECORDS_* names
// through: the stored provider when there is one (all names empty when it is
// switched off), else the process environment.
func (s *Server) providerGetenv(id string) func(string) string {
	c, ok := s.providerConfig(id)
	if !ok {
		return os.Getenv
	}
	return providerLookup(providerByID[id], c)
}

func providerLookup(p *providerDef, c ProviderConfig) func(string) string {
	m := map[string]string{}
	if c.Enabled {
		if p.ModeEnv != "" {
			m[p.ModeEnv] = c.Mode
		}
		for _, f := range p.Fields {
			v := c.Fields[f.Name]
			if f.Env == "" || v == "" || !f.inMode(c.Mode) {
				continue
			}
			switch f.Kind {
			case "secret":
				v = providerResolveRef(v, false)
			case "secret_file":
				v = providerResolveRef(v, true)
			}
			m[f.Env] = v
		}
	}
	return func(name string) string {
		if v, ok := m[name]; ok {
			return v
		}
		for _, f := range p.Fields {
			if f.Env == name {
				return "" // a stored provider never falls back field by field
			}
		}
		if name == p.ModeEnv {
			return ""
		}
		return os.Getenv(name) // switches outside the provider (RECORDS_NOTIFY_LIVE)
	}
}

// providerVersion identifies the stored configuration of some providers, so
// adapters built from them are rebuilt after a change.
func (s *Server) providerVersion(ids ...string) string {
	var parts []string
	for _, id := range ids {
		if c, ok := s.providerConfig(id); ok {
			b, _ := json.Marshal(c)
			parts = append(parts, id+string(b))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	h := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return fmt.Sprintf("%x", h[:8])
}

var providerNotifierVersions sync.Map // *Server → version of the notifiers in use

// empDocSignerFor is the signer for this server: the stored signing provider
// when there is one, else the deployment's (empDocSigner, which tests replace).
func empDocSignerFor(s *Server) signing.Signer {
	if _, ok := s.providerConfig("signing"); ok {
		return signing.FromLookup(s.providerGetenv("signing"))
	}
	return empDocSigner()
}

// ---------- API ----------

func (s *Server) registerProviderRoutes(rt *router) {
	rt.addCap("GET", "/settings/providers", "settings.read", s.handleProvidersList)
	rt.addCap("POST", "/settings/providers/{id}/test", settingsEditCap, s.handleProviderTest)
}

func (s *Server) handleProvidersList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !settingIsPlatform(a) {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "providers are configured by the Records platform team"}
	}
	out := []map[string]any{}
	for _, p := range providerDefs {
		c, stored := s.providerConfig(p.ID)
		src := "environment variables"
		if stored {
			src = "settings"
		}
		out = append(out, map[string]any{"provider": p, "key": "providers." + p.ID, "stored": stored, "source": src, "enabled": stored && c.Enabled})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "environment": settingsEnv(), "secret_reference_help": providerSecretHelp})
	return nil
}

type providerCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// handleProviderTest checks a provider: the proposed value in the body when
// given, else the configuration in force. It sends at most one test message,
// only to the caller (or a number they give) and only when live sending is
// approved; it never returns a secret.
func (s *Server) handleProviderTest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if !settingIsPlatform(a) {
		return &apiError{Status: http.StatusForbidden, Code: "platform_only", Msg: "providers are tested by the Records platform team"}
	}
	def := providerByID[p["id"]]
	if def == nil {
		return errNotFoundAPI
	}
	var req struct {
		Value json.RawMessage `json:"value"`
		To    string          `json:"to"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	var c ProviderConfig
	var stored bool
	if len(req.Value) > 0 && string(req.Value) != "null" {
		v, msg := providerValidate(def.ID, req.Value)
		if msg != "" {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: msg, Extra: map[string]any{"fields": map[string]string{"value": msg}}}
		}
		_ = json.Unmarshal(v, &c)
		stored = true
	} else {
		c, stored = s.providerConfig(def.ID)
	}
	var get func(string) string
	if stored {
		get = providerLookup(def, c)
	} else {
		get = os.Getenv
	}
	checks := []providerCheck{}
	add := func(name string, ok bool, detail string) { checks = append(checks, providerCheck{name, ok, detail}) }
	if stored {
		add("switched on", c.Enabled, map[bool]string{true: "on for this layer", false: "off: the adapter treats the provider as not configured"}[c.Enabled])
		for _, f := range def.Fields {
			if !f.inMode(c.Mode) || (f.Kind != "secret" && f.Kind != "secret_file") || c.Fields[f.Name] == "" {
				continue
			}
			ref := c.Fields[f.Name]
			val := providerResolveRef(ref, f.Kind == "secret_file")
			ok := val != ""
			if ok && f.Kind == "secret_file" {
				_, err := os.Stat(val)
				ok = err == nil
			}
			add(f.Label, ok, map[bool]string{true: "reference resolves", false: "reference " + strings.SplitN(ref, ":", 2)[0] + ": cannot be read on this server"}[ok])
		}
	} else {
		add("source", true, "no stored settings: the environment variables are used")
	}
	sent := false
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	switch def.ID {
	case "email":
		if stored && c.Mode == "api" {
			n := newEmailAPINotifier(get, c)
			add("settings", n.cfg.complete(), "API address, key and From")
			if !n.Configured() {
				add("send", true, "not sent: live sending is not approved or the settings are incomplete")
				break
			}
			if _, err := n.Send(ctx, OutboxMessage{Channel: "email", Subject: "Records: test message", Body: "This is a test of the email provider settings."}, a.User.Email); err != nil {
				add("send", false, err.Error())
			} else {
				sent = true
				add("send", true, "test message sent to "+a.User.Email)
			}
			break
		}
		cfg := smtpConfigFromEnv(get)
		if !cfg.complete() {
			add("SMTP settings", false, "host, port, user, password and From are needed")
			break
		}
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(cfg.Host, cfg.Port))
		if err != nil {
			add("connect", false, "cannot reach "+cfg.Host+":"+cfg.Port)
			break
		}
		_ = conn.Close()
		add("connect", true, "reached "+cfg.Host+":"+cfg.Port)
		n := newSMTPNotifier(get)
		if !n.Configured() {
			add("send", true, "not sent: live sending is not approved (RECORDS_NOTIFY_LIVE)")
			break
		}
		if _, err := n.Send(ctx, OutboxMessage{Channel: "email", Subject: "Records: test message", Body: "This is a test of the email provider settings."}, a.User.Email); err != nil {
			add("send", false, "the server refused the test message")
		} else {
			sent = true
			add("send", true, "test message sent to "+a.User.Email)
		}
	case "sms":
		n := newSMSNotifier(get, c)
		add("settings", n.cfg.complete(), "gateway address, key, sender id, entity id and templates")
		if !n.Configured() {
			add("send", true, "not sent: live sending is not approved or the settings are incomplete")
			break
		}
		if !alertsPhoneRe.MatchString(req.To) {
			add("send", false, "give your own number in international format (+91…) to receive the test")
			break
		}
		if _, err := n.Send(ctx, OutboxMessage{Channel: "sms", Template: "otp", Variables: []string{"123456"}, Body: "Records test: 123456"}, req.To); err != nil {
			add("send", false, err.Error())
		} else {
			sent = true
			add("send", true, "test message sent")
		}
	case "whatsapp":
		n := newWhatsAppNotifier(get)
		cfg := whatsAppConfigFromEnv(get)
		add("settings", cfg.Token != "" && cfg.PhoneNumberID != "", "token and phone number id")
		if !n.Configured() {
			add("send", true, "not sent: live sending is not approved or the settings are incomplete")
			break
		}
		if !alertsPhoneRe.MatchString(req.To) {
			add("send", false, "give your own number in international format (+91…) to receive the test")
			break
		}
		if _, err := n.Send(ctx, OutboxMessage{Channel: "whatsapp", Body: "Records: test message"}, req.To); err != nil {
			add("send", false, "Meta refused the test message")
		} else {
			sent = true
			add("send", true, "test message sent")
		}
	case "signing":
		sg := signing.FromLookup(get)
		st := sg.Status()
		add("signer", st.Available, st.Reason)
		if st.Available {
			dg := sha256.Sum256([]byte("records provider test"))
			if _, err := sg.SignDigest(ctx, dg[:]); err != nil {
				add("test signature", false, "signing the test digest failed")
			} else {
				add("test signature", true, "a test digest was signed")
			}
		}
	case "ai", "ocr":
		s.aiProviderTest(ctx, def.ID, get, add)
	case "two_factor":
		if stored && c.Mode != "totp" {
			ch := map[string]string{"sms_otp": "sms", "email_otp": "email"}[c.Mode]
			_, ok := s.providerConfig(ch)
			add(ch+" provider", ok, map[bool]string{true: "stored", false: "configure the " + ch + " provider first"}[ok])
		}
		add("sign-in", true, "enrolled users are asked for a second factor at sign-in; the issuer shown in apps is "+s.mfaIssuer())
	case "hosting":
		u := get("RECORDS_PUBLIC_BASE_URL")
		add("public address", strings.HasPrefix(u, "https://"), map[bool]string{true: u, false: "not set or not https"}[strings.HasPrefix(u, "https://")])
		add("secure cookies", s.cfg.SecureCookies, map[bool]string{true: "this API sets Secure cookies", false: "RECORDS_SECURE_COOKIES is not true on this API (required behind TLS)"}[s.cfg.SecureCookies])
	default:
		add("adapter", true, "settings are valid; no adapter in this build, nothing was sent")
	}
	ok := true
	for _, x := range checks {
		ok = ok && x.OK
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": def.ID, "ok": ok, "sent": sent, "checks": checks, "adapter": def.Adapter})
	return nil
}
