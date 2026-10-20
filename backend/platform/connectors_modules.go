// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Module connectors to sister ComplyMgmt.ai products (decision D-021):
//
//	platform_inspections  inspection handling        experience platform
//	platform_licences     licences and registrations experience platform
//	payroll_challans      statutory payments/challans Payroll Compliance
//	wages_restructuring   Code on Wages restructuring wages.complymgmt.ai
//
// Each answers one question first: is the organisation subscribed
// (ModuleEntitlements: local plan data now, the platform's entitlement API when
// RECORDS_PLATFORM_ENTITLEMENTS_URL is set)? Subscribed: "Open" mints a
// signed, two-minute hand-off token carrying the context (org, entity,
// location, period: opaque ids only, no personal data) and returns the
// module address with the token in the URL fragment, so it reaches neither
// server logs nor Referer headers; read-only summary cards come back from
// the module's API when it is configured. Not subscribed: a subscribe prompt
// with the value, plan and price (CMS copy when published, otherwise the
// platform pricing page), "Subscribe" and "Request a demo". The same prompt
// is served wherever Records meets the need (GET /modules/prompts?need=).
//
// Token format (complymgmt-module-handoff-v1), documented in CONNECTORS.md:
//
//	<kid>.<base64url(JSON claims)>.<base64url(Ed25519 signature)>
//	signature over "complymgmt-module-handoff-v1:" + kid + "." + payload
//	claims {iss:"records", aud:<module id>, sub:<user id>, org, ent?, loc?,
//	        per?, ctx?, jti, iat, exp}   exp − iat = 120 s
//
// The modules verify with the public key served at GET /modules/handoff/keys.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// moduleDef describes one module connector.
type moduleDef struct {
	ID      string   `json:"id"`
	Product string   `json:"product"`
	Key     string   `json:"product_key"` // platform | payroll | wages
	Item    string   `json:"item"`
	Title   string   `json:"title"`
	Needs   []string `json:"needs"`
	Value   []string `json:"value"`
	Cards   []string `json:"card_ids"`
	Path    string   `json:"path"`
}

type moduleConnector interface {
	Connector
	Module() moduleDef
}

type moduleConn struct{ d moduleDef }

func (m moduleConn) ID() string        { return m.d.ID }
func (m moduleConn) Kind() string      { return "module" }
func (m moduleConn) Module() moduleDef { return m.d }
func (m moduleConn) Schema() []ConnField {
	return nil // deployment-level: addresses and keys come from env / settings, not from the tenant
}
func (m moduleConn) Info() ConnectorInfo {
	k := strings.ToUpper(m.d.Key)
	return ConnectorInfo{ID: m.d.ID, Kind: "module", Name: m.d.Title, Vendor: m.d.Product, Category: "module", Status: "available", StatusLabel: "ComplyMgmt.ai module",
		Summary: m.d.Item + " lives in " + m.d.Product + ". Records links to it and shows its summary here.",
		Notes: []string{"Address: RECORDS_MODULE_" + k + "_URL (or the CMS block module." + m.d.Key + ".url).",
			"Summary cards: RECORDS_MODULE_" + k + "_API_URL and RECORDS_MODULE_" + k + "_API_TOKEN.",
			"Hand-off signing key: RECORDS_MODULE_HANDOFF_KEY (Ed25519 seed, base64) and RECORDS_MODULE_HANDOFF_KID."}}
}
func (m moduleConn) Test(context.Context, *connRun) ConnTestResult {
	return ConnTestResult{Status: "ok", OK: true, Message: "Module connectors are checked per organisation."}
}

var moduleDefs = []moduleDef{
	{ID: "platform_inspections", Product: "ComplyMgmt.ai experience platform", Key: "platform", Item: "Inspection handling", Title: "Inspections",
		Needs: []string{"inspection"}, Cards: []string{"open_inspections", "notices_due", "closed_this_year"}, Path: "/inspections",
		Value: []string{"Log an inspection notice the day it arrives and track every query to closure.", "Assemble the inspection pack from your Records registers in one place.",
			"Deadlines and responsibility per notice, visible to your whole team."}},
	{ID: "platform_licences", Product: "ComplyMgmt.ai experience platform", Key: "platform", Item: "Licences and registrations", Title: "Licences and registrations",
		Needs: []string{"licence"}, Cards: []string{"licences_active", "licences_expiring", "licences_expired"}, Path: "/licences",
		Value: []string{"Every licence and registration (S&E, factory, CLRA, PF, ESI, PT, LWF) with its validity.", "Renewal workflow with documents and fees, started ahead of expiry.",
			"Expiring licences flow back to the Records readiness view."}},
	{ID: "payroll_challans", Product: "ComplyMgmt.ai Payroll Compliance", Key: "payroll", Item: "Statutory payments and challans", Title: "Challans and payments",
		Needs: []string{"challan"}, Cards: []string{"challans_due", "challans_overdue", "challans_paid"}, Path: "/challans",
		Value: []string{"PF ECR, ESI, PT and LWF challans prepared from the same payroll data.", "Due dates, payment status and proof of payment for each return pack.",
			"Interest and damages exposure shown before the due date passes."}},
}

func init() {
	for _, d := range moduleDefs {
		registerConnector(moduleConn{d: d})
	}
}

func moduleFor(id string) (moduleConnector, bool) {
	c, ok := connectorByID(id)
	if !ok {
		return nil, false
	}
	m, ok := c.(moduleConnector)
	return m, ok
}

func moduleForNeed(need string) (moduleConnector, bool) {
	for _, c := range connectorList() {
		if m, ok := c.(moduleConnector); ok && contains(m.Module().Needs, need) {
			return m, true
		}
	}
	return nil, false
}

// ---------- addresses ----------

var moduleDefaultURL = map[string]string{"platform": "https://complymgmt.ai"}

// moduleURL is the module's web address: the CMS block module.<key>.url
// when published, else RECORDS_MODULE_<KEY>_URL, else the default ("" when
// none is known).
func (s *Server) moduleURL(key string) string {
	if key == "wages" {
		return s.wagesSiteURL()
	}
	if v := strings.TrimSpace(s.cmsBlock("module." + key + ".url")); v != "" && cmsSafeLink(v) {
		return strings.TrimRight(v, "/")
	}
	if v := s.connSettingURL("integrations.module_" + key + "_url"); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("RECORDS_MODULE_" + strings.ToUpper(key) + "_URL")); v != "" && cmsSafeLink(v) {
		return strings.TrimRight(v, "/")
	}
	return moduleDefaultURL[key]
}

func (s *Server) platformURL() string { return s.moduleURL("platform") }

func (s *Server) pricingURL() string {
	if v := s.connSettingURL("integrations.platform_pricing_url"); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("RECORDS_PLATFORM_PRICING_URL")); v != "" && cmsSafeLink(v) {
		return v
	}
	return s.platformURL() + "/pricing"
}

// ---------- entitlements ----------

// ModuleEntitlement says whether an organisation is subscribed to a module.
type ModuleEntitlement struct {
	Subscribed bool       `json:"subscribed"`
	Plan       string     `json:"plan,omitempty"`
	Source     string     `json:"source"` // local_plan | platform_api
	ValidUntil *time.Time `json:"valid_until,omitempty"`
	CheckedAt  time.Time  `json:"checked_at"`
}

// ModuleEntitlements answers module subscription questions.
type ModuleEntitlements interface {
	Check(ctx context.Context, orgID, moduleID string) (ModuleEntitlement, error)
}

// ModuleSubscription is local plan data for one organisation and module,
// recorded by the platform billing administrator.
type ModuleSubscription struct {
	OrgID      string     `json:"org_id"`
	ModuleID   string     `json:"module_id"`
	Subscribed bool       `json:"subscribed"`
	Plan       string     `json:"plan,omitempty"`
	ValidUntil *time.Time `json:"valid_until,omitempty"`
	UpdatedBy  string     `json:"updated_by"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type localEntitlements struct{ s *Server }

func (l localEntitlements) Check(_ context.Context, orgID, moduleID string) (ModuleEntitlement, error) {
	now := l.s.now()
	st, err := l.s.connStore()
	if err != nil {
		return ModuleEntitlement{}, err
	}
	var sub ModuleSubscription
	var ok bool
	st.read(func(x *connectorsState) { sub, ok = x.Subscriptions[connKey(orgID, moduleID)] })
	e := ModuleEntitlement{Source: "local_plan", CheckedAt: now}
	if ok && sub.Subscribed && (sub.ValidUntil == nil || sub.ValidUntil.After(now)) {
		e.Subscribed, e.Plan, e.ValidUntil = true, sub.Plan, sub.ValidUntil
		return e, nil
	}
	if moduleID == wagesModuleID {
		// The Platinum plan includes the restructuring hand-off (F).
		if tier, _, err := l.s.effectiveTier(orgID); err == nil && tier == "platinum" {
			e.Subscribed, e.Plan = true, "Records Platinum"
		}
	}
	return e, nil
}

// platformEntitlements asks the platform's entitlement API.
type platformEntitlements struct {
	url, token string
	client     *http.Client
	allowLAN   bool
	now        func() time.Time
	mu         sync.Mutex
	cache      map[string]ModuleEntitlement
}

const entitlementCacheTTL = 5 * time.Minute

func (p *platformEntitlements) Check(ctx context.Context, orgID, moduleID string) (ModuleEntitlement, error) {
	k := connKey(orgID, moduleID)
	p.mu.Lock()
	if e, ok := p.cache[k]; ok && p.now().Sub(e.CheckedAt) < entitlementCacheTTL {
		p.mu.Unlock()
		return e, nil
	}
	p.mu.Unlock()
	u, err := connGuardURL(p.url, p.allowLAN)
	if err != nil {
		return ModuleEntitlement{}, fmt.Errorf("entitlement address: %w", err)
	}
	body, _ := json.Marshal(map[string]string{"org_id": orgID, "module": moduleID})
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return ModuleEntitlement{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.token)
	res, err := p.client.Do(req)
	if err != nil {
		return ModuleEntitlement{}, fmt.Errorf("entitlement check failed: %w", connScrub(err))
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK {
		return ModuleEntitlement{}, fmt.Errorf("entitlement check answered %d", res.StatusCode)
	}
	var r struct {
		Subscribed bool       `json:"subscribed"`
		Plan       string     `json:"plan"`
		ValidUntil *time.Time `json:"valid_until"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return ModuleEntitlement{}, errors.New("entitlement response not understood")
	}
	plan, _ := cleanText(r.Plan, 80)
	e := ModuleEntitlement{Subscribed: r.Subscribed, Plan: plan, ValidUntil: r.ValidUntil, Source: "platform_api", CheckedAt: p.now()}
	p.mu.Lock()
	p.cache[k] = e
	p.mu.Unlock()
	return e, nil
}

func (s *Server) entitlements() ModuleEntitlements {
	_, _ = s.connStore()
	h := &s.conns
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ents == nil {
		u := s.connSettingURL("integrations.platform_entitlements_url")
		if u == "" {
			u = strings.TrimSpace(os.Getenv("RECORDS_PLATFORM_ENTITLEMENTS_URL"))
		}
		if u != "" {
			h.ents = &platformEntitlements{url: u, token: os.Getenv("RECORDS_PLATFORM_ENTITLEMENTS_TOKEN"), client: h.client, allowLAN: h.allowLAN, now: s.now, cache: map[string]ModuleEntitlement{}}
		} else {
			h.ents = localEntitlements{s: s}
		}
	}
	return h.ents
}

// ---------- hand-off token ----------

const (
	moduleHandoffFormat = "complymgmt-module-handoff-v1"
	moduleHandoffTTL    = 120 * time.Second
)

// moduleHandoffClaims are the signed hand-off context. Only opaque ids.
type moduleHandoffClaims struct {
	Iss string `json:"iss"`
	Aud string `json:"aud"`
	Sub string `json:"sub"`
	Org string `json:"org"`
	Ent string `json:"ent,omitempty"`
	Loc string `json:"loc,omitempty"`
	Per string `json:"per,omitempty"`
	Ctx string `json:"ctx,omitempty"`
	Jti string `json:"jti"`
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
}

// moduleHandoffKey reads the signing key (nil when not configured).
func moduleHandoffKey() (string, ed25519.PrivateKey) {
	raw := strings.TrimSpace(os.Getenv("RECORDS_MODULE_HANDOFF_KEY"))
	if raw == "" {
		return "", nil
	}
	var seed []byte
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(raw); err == nil && len(b) == ed25519.SeedSize {
			seed = b
			break
		}
	}
	if seed == nil {
		return "", nil
	}
	kid := strings.TrimSpace(os.Getenv("RECORDS_MODULE_HANDOFF_KID"))
	if kid == "" || strings.ContainsAny(kid, ". ") || len(kid) > 64 {
		kid = "records-1"
	}
	return kid, ed25519.NewKeyFromSeed(seed)
}

func signModuleHandoff(kid string, key ed25519.PrivateKey, c moduleHandoffClaims) string {
	b, _ := json.Marshal(c)
	payload := base64.RawURLEncoding.EncodeToString(b)
	sig := ed25519.Sign(key, []byte(moduleHandoffFormat+":"+kid+"."+payload))
	return kid + "." + payload + "." + base64.RawURLEncoding.EncodeToString(sig)
}

var errHandoffInvalid = errors.New("hand-off token invalid")

// verifyModuleHandoff is the check a module performs (and Records' tests):
// known key, valid signature, expected audience, not expired, TTL bounded.
func verifyModuleHandoff(token string, keys map[string]ed25519.PublicKey, aud string, now time.Time) (moduleHandoffClaims, error) {
	var c moduleHandoffClaims
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(token) > 4096 {
		return c, errHandoffInvalid
	}
	pub, ok := keys[parts[0]]
	if !ok {
		return c, errHandoffInvalid
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !ed25519.Verify(pub, []byte(moduleHandoffFormat+":"+parts[0]+"."+parts[1]), sig) {
		return c, errHandoffInvalid
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, errHandoffInvalid
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&c) != nil {
		return moduleHandoffClaims{}, errHandoffInvalid
	}
	if c.Iss != "records" || c.Aud != aud || c.Sub == "" || c.Org == "" || c.Jti == "" || c.Iat > now.Unix() || c.Exp <= now.Unix() ||
		c.Exp-c.Iat > int64(moduleHandoffTTL/time.Second) {
		return moduleHandoffClaims{}, errHandoffInvalid
	}
	return c, nil
}

// ---------- views ----------

// moduleView is what the catalogue, Home cards and prompts show.
func (s *Server) moduleView(a *authCtx, m moduleConnector, withCards bool) map[string]any {
	d := m.Module()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	out := map[string]any{"id": d.ID, "product": d.Product, "title": d.Title, "item": d.Item, "needs": d.Needs, "module_url": s.moduleURL(d.Key)}
	ent, err := s.entitlements().Check(ctx, a.Org.ID, d.ID)
	if err != nil {
		out["entitlement"] = map[string]any{"subscribed": false, "unknown": true, "error": "The subscription could not be checked: " + err.Error()}
		out["state"] = "unknown"
		out["prompt"] = s.modulePrompt(d)
		return out
	}
	out["entitlement"] = ent
	if !ent.Subscribed {
		out["state"] = "not_subscribed"
		out["prompt"] = s.modulePrompt(d)
		return out
	}
	out["state"] = "subscribed"
	kid, _ := moduleHandoffKey()
	switch {
	case s.moduleURL(d.Key) == "":
		out["open"] = map[string]any{"available": false, "reason": "The module address is not configured (RECORDS_MODULE_" + strings.ToUpper(d.Key) + "_URL)."}
	case kid == "":
		out["open"] = map[string]any{"available": false, "plain_url": s.moduleURL(d.Key) + d.Path,
			"reason": "Hand-off signing key not configured: the module opens without your context."}
	default:
		out["open"] = map[string]any{"available": true, "context": []string{"organisation", "company or client", "location", "period"}}
	}
	if withCards {
		out["cards"] = s.moduleCards(ctx, a, d)
	}
	return out
}

func (s *Server) modulePrompt(d moduleDef) map[string]any {
	plan := strings.TrimSpace(s.cmsBlock("module." + d.ID + ".plan"))
	price := strings.TrimSpace(s.cmsBlock("module." + d.ID + ".price"))
	base := s.platformURL()
	subscribe := s.connSettingURL("integrations.platform_subscribe_url")
	if subscribe == "" {
		subscribe = strings.TrimSpace(os.Getenv("RECORDS_PLATFORM_SUBSCRIBE_URL"))
	}
	if subscribe == "" || !cmsSafeLink(subscribe) {
		subscribe = base + "/subscribe"
	}
	q := url.Values{"module": {d.ID}}.Encode()
	p := map[string]any{"title": d.Title + " is part of " + d.Product, "item": d.Item, "value": d.Value, "plan": plan, "price": price,
		"pricing_url": s.pricingURL() + "?" + q, "subscribe_url": subscribe + "?" + q, "demo_url": base + "/demo?" + q,
		"demo_request": map[string]any{"type": "other", "title": "Demo request: " + d.Title + " (" + d.Product + ")"}}
	if price == "" {
		p["price_note"] = "See plans and prices on the ComplyMgmt.ai pricing page."
	}
	return p
}

// moduleCardSpec is the strict shape of a module's summary card.
type moduleCard struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Value  int    `json:"value"`
	Status string `json:"status,omitempty"` // ok | warn | err
	Detail string `json:"detail,omitempty"`
}

// moduleCards pulls the read-only summary from the module's API.
func (s *Server) moduleCards(ctx context.Context, a *authCtx, d moduleDef) map[string]any {
	k := strings.ToUpper(d.Key)
	if len(d.Cards) == 0 {
		return map[string]any{"configured": false, "note": "This module has no summary cards."}
	}
	api := strings.TrimSpace(os.Getenv("RECORDS_MODULE_" + k + "_API_URL"))
	if api == "" {
		return map[string]any{"configured": false, "note": "Summary not configured (RECORDS_MODULE_" + k + "_API_URL)."}
	}
	_, _ = s.connStore()
	u, err := connGuardURL(strings.TrimRight(api, "/")+"/v1/records/summary", s.conns.allowLAN)
	if err != nil {
		return map[string]any{"configured": false, "note": "Summary address refused: " + err.Error()}
	}
	body, _ := json.Marshal(map[string]string{"module": d.ID, "org_id": a.Org.ID, "entity_id": a.Ctx.EntityID, "period": a.Ctx.Period})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return map[string]any{"configured": true, "error": "request failed"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+os.Getenv("RECORDS_MODULE_"+k+"_API_TOKEN"))
	res, err := s.conns.client.Do(req)
	if err != nil {
		return map[string]any{"configured": true, "error": "The module could not be reached."}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK {
		return map[string]any{"configured": true, "error": fmt.Sprintf("The module answered %d.", res.StatusCode)}
	}
	var r struct {
		AsOf  string       `json:"as_of"`
		Cards []moduleCard `json:"cards"`
		Link  string       `json:"link,omitempty"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return map[string]any{"configured": true, "error": "The module's summary was not understood."}
	}
	var cards []moduleCard
	for _, c := range r.Cards {
		if !contains(d.Cards, c.ID) || len(cards) >= 10 {
			continue
		}
		c.Label, _ = cleanText(c.Label, 80)
		c.Detail, _ = cleanText(c.Detail, 160)
		if !contains([]string{"ok", "warn", "err"}, c.Status) {
			c.Status = ""
		}
		cards = append(cards, c)
	}
	asOf, _ := cleanText(r.AsOf, 40)
	return map[string]any{"configured": true, "as_of": asOf, "items": cards, "read_only": true}
}

func (s *Server) moduleTest(ctx context.Context, a *authCtx, m moduleConnector) ConnTestResult {
	d := m.Module()
	v := s.moduleView(a, m, true)
	var checks []string
	if ent, ok := v["entitlement"].(ModuleEntitlement); ok {
		checks = append(checks, fmt.Sprintf("Subscription (%s): %v", ent.Source, ent.Subscribed))
	}
	if u := s.moduleURL(d.Key); u != "" {
		checks = append(checks, "Address: "+u)
	} else {
		checks = append(checks, "Address: not configured")
	}
	if kid, _ := moduleHandoffKey(); kid != "" {
		checks = append(checks, "Hand-off key: "+kid)
	} else {
		checks = append(checks, "Hand-off key: not configured")
	}
	if c, ok := v["cards"].(map[string]any); ok {
		if e, bad := c["error"].(string); bad {
			return ConnTestResult{Status: "failed", Message: e, Checks: checks}
		}
	}
	_ = ctx
	return ConnTestResult{OK: true, Status: "ok", Message: "Module connector checked.", Checks: checks}
}

// ---------- routes ----------

func (s *Server) registerModuleRoutes() {
	rt := s.router
	rt.addCap("GET", "/modules", "module.read", s.handleModules)
	rt.addCap("GET", "/modules/prompts", "module.read", s.handleModulePrompts)
	rt.addCap("GET", "/modules/{id}", "module.read", s.handleModuleGet)
	rt.addCap("POST", "/modules/{id}/handoff", "module.open", s.handleModuleHandoff)
	rt.addCap("GET", "/modules/{id}/subscriptions", "module.entitle", s.handleModuleSubscriptions)
	rt.addCap("PUT", "/modules/{id}/subscriptions/{org}", "module.entitle", s.handleModuleSubscribe)
	// Public: the modules verify hand-off tokens with this key.
	rt.add("GET", "/modules-handoff/keys", false, s.handleModuleHandoffKeys)
}

func (s *Server) moduleIDs() []moduleConnector {
	var out []moduleConnector
	for _, c := range connectorList() {
		if m, ok := c.(moduleConnector); ok {
			out = append(out, m)
		}
	}
	return out
}

func (s *Server) handleModules(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	var items []map[string]any
	for _, m := range s.moduleIDs() {
		items = append(items, s.moduleView(a, m, true))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Server) handleModuleGet(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	m, ok := moduleFor(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, s.moduleView(a, m, true))
	return nil
}

var moduleNeeds = []string{"inspection", "licence", "challan", "restructuring"}

func (s *Server) handleModulePrompts(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	need := r.URL.Query().Get("need")
	if !contains(moduleNeeds, need) {
		return errf(http.StatusBadRequest, "invalid_need", "need must be one of %s", strings.Join(moduleNeeds, ", "))
	}
	m, ok := moduleForNeed(need)
	if !ok {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, map[string]any{"need": need, "module": s.moduleView(a, m, false)})
	return nil
}

func (s *Server) handleModuleHandoff(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	m, ok := moduleFor(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	d := m.Module()
	var req struct {
		EntityID   string `json:"entity_id"`
		LocationID string `json:"location_id"`
		Period     string `json:"period"`
		Context    string `json:"context"`
	}
	if r.ContentLength != 0 {
		if e := decodeJSONStrict(r, &req); e != nil {
			return e
		}
	}
	if req.Period != "" && !validPeriod(req.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	if req.Context != "" && !contains(moduleNeeds, req.Context) {
		return errf(http.StatusBadRequest, "invalid_context", "context must be one of %s", strings.Join(moduleNeeds, ", "))
	}
	if req.EntityID == "" {
		req.EntityID = a.Ctx.EntityID
	}
	if req.EntityID != "" {
		if _, err := s.repo.Entity(a.Org.ID, req.EntityID); err != nil {
			return errf(http.StatusNotFound, "unknown_entity", "no such company or client in this organisation")
		}
	}
	if req.LocationID != "" {
		if _, err := s.repo.Location(a.Org.ID, req.LocationID); err != nil {
			return errf(http.StatusNotFound, "unknown_location", "no such location in this organisation")
		}
		if a.scoped() && !a.inScope(req.LocationID) {
			return errOutOfScope
		}
	}
	ent, err := s.entitlements().Check(r.Context(), a.Org.ID, d.ID)
	if err != nil {
		return errf(http.StatusBadGateway, "entitlement_unavailable", "the subscription could not be checked")
	}
	if !ent.Subscribed {
		return &apiError{Status: http.StatusPaymentRequired, Code: "subscription_required", Msg: d.Title + " needs a " + d.Product + " subscription",
			Extra: map[string]any{"prompt": s.modulePrompt(d)}}
	}
	base := s.moduleURL(d.Key)
	if base == "" {
		return errf(http.StatusServiceUnavailable, "module_not_configured", "the %s address is not configured", d.Product)
	}
	kid, key := moduleHandoffKey()
	if key == nil {
		return &apiError{Status: http.StatusServiceUnavailable, Code: "handoff_not_configured", Msg: "the hand-off signing key is not configured",
			Extra: map[string]any{"plain_url": base + d.Path}}
	}
	now := s.now()
	c := moduleHandoffClaims{Iss: "records", Aud: d.ID, Sub: a.User.ID, Org: a.Org.ID, Ent: req.EntityID, Loc: req.LocationID, Per: req.Period,
		Ctx: req.Context, Jti: newID("hof_"), Iat: now.Unix(), Exp: now.Add(moduleHandoffTTL).Unix()}
	tok := signModuleHandoff(kid, key, c)
	writeJSON(w, http.StatusOK, map[string]any{"url": base + "/records-handoff" + "#token=" + tok, "expires_at": time.Unix(c.Exp, 0).UTC(),
		"format": moduleHandoffFormat, "context": map[string]string{"entity_id": c.Ent, "location_id": c.Loc, "period": c.Per}})
	return nil
}

func (s *Server) handleModuleHandoffKeys(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	kid, key := moduleHandoffKey()
	keys := []map[string]string{}
	if key != nil {
		keys = append(keys, map[string]string{"kid": kid, "alg": "Ed25519", "format": moduleHandoffFormat,
			"public_key": base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))})
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
	return nil
}

func (s *Server) handleModuleSubscriptions(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	if a.Org.Kind != "platform" {
		return errf(http.StatusForbidden, "platform_only", "only the platform organisation records module subscriptions")
	}
	m, ok := moduleFor(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	st, err := s.connStore()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	items := []ModuleSubscription{}
	st.read(func(x *connectorsState) {
		for _, v := range x.Subscriptions {
			if v.ModuleID == m.ID() {
				items = append(items, v)
			}
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Server) handleModuleSubscribe(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if a.Org.Kind != "platform" {
		return errf(http.StatusForbidden, "platform_only", "only the platform organisation records module subscriptions")
	}
	m, ok := moduleFor(p["id"])
	if !ok {
		return errNotFoundAPI
	}
	if _, err := s.repo.Org(p["org"]); err != nil {
		return errNotFoundAPI
	}
	var req struct {
		Subscribed bool       `json:"subscribed"`
		Plan       string     `json:"plan"`
		ValidUntil *time.Time `json:"valid_until"`
	}
	if e := decodeJSONStrict(r, &req); e != nil {
		return e
	}
	plan, _ := cleanText(req.Plan, 80)
	sub := ModuleSubscription{OrgID: p["org"], ModuleID: m.ID(), Subscribed: req.Subscribed, Plan: plan, ValidUntil: req.ValidUntil, UpdatedBy: a.User.ID, UpdatedAt: s.now()}
	st, err := s.connStore()
	if err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	if err := st.mutate(func(x *connectorsState) error { x.Subscriptions[connKey(sub.OrgID, sub.ModuleID)] = sub; return nil }); err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "subscription could not be saved")
	}
	writeJSON(w, http.StatusOK, sub)
	return nil
}
