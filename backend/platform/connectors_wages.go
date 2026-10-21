// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Module connector to wages.complymgmt.ai (Code on Wages restructuring),
// built on the wagebridge proposal contract (backend/wagebridge):
//
//	Register  Records assembles a minimised snapshot of one dataset and
//	          period: per employee-month an opaque row-… token, the location
//	          id and only the wage values the provider advertises (basic,
//	          gross, deduction, paid days). No names, codes, PAN, bank, UAN.
//	          The token → employee map stays in Records.
//	Propose   the provider returns changes with evidence (maker: a user with
//	          source.write).
//	Review    a different user with approval.decide approves the exact
//	          proposal hash (maker ≠ checker is enforced by the bridge).
//	Apply     the same reviewer applies: the candidate is rebuilt and
//	          validated, then stored as a NEW dataset version (the original is
//	          never changed) with provenance naming the proposal. It is a
//	          restructuring scenario, not actual payroll.
//
// The bridge is used only when the wages API is configured
// (RECORDS_MODULE_WAGES_API_URL / _TOKEN). Otherwise the connector falls back
// to F's manual three steps: GET /restructure/handoff, GET
// /restructure/workbook.xlsx and POST /restructure/import. The bridge keeps
// proposals in memory (its contract is synthetic-only): a restart loses open
// proposals, which are then proposed again.
//
// Routes (/api/v2):
//
//	GET  /modules/wages_restructuring/restructure          mode, steps, runs
//	POST /modules/wages_restructuring/proposals            register + propose
//	POST /modules/wages_restructuring/proposals/{id}/review   approve the hash
//	POST /modules/wages_restructuring/proposals/{id}/apply    new dataset version

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/access"
	"interim-registers/wagebridge"
	"interim-registers/workforce"
)

const wagesModuleID = "wages_restructuring"

func init() {
	registerConnector(moduleConn{d: moduleDef{ID: wagesModuleID, Product: "wages.complymgmt.ai", Key: "wages", Item: "Code on Wages restructuring",
		Title: "Wage restructuring", Needs: []string{"restructuring"}, Path: "/",
		Value: []string{"Restructure pay components so that wages meet the 50% rule of the Code on Wages.",
			"Proposals come back with evidence; a second person approves before anything changes.",
			"The approved structure returns to Records as a new dataset version and is re-validated."}}})
}

// wagesRowRef is what an opaque row token stands for (kept in Records only).
type wagesRowRef struct {
	OrgID        string `json:"org_id"`
	DatasetID    string `json:"dataset_id"`
	EmployeeCode string `json:"employee_code"`
	LocationID   string `json:"location_id"`
	Period       string `json:"period"`
}

// WagesRun is one proposal as Records records it.
type WagesRun struct {
	ID            string              `json:"id"` // the bridge proposal id
	OrgID         string              `json:"org_id"`
	DatasetID     string              `json:"dataset_id"`
	Period        string              `json:"period"`
	Mode          string              `json:"mode"`
	SnapshotID    string              `json:"snapshot_id"`
	ProposalHash  string              `json:"proposal_hash"`
	Status        string              `json:"status"` // proposed | approved | applied
	CreatedBy     string              `json:"created_by"`
	ReviewedBy    string              `json:"reviewed_by,omitempty"`
	Changes       []map[string]string `json:"changes"`
	Evidence      []string            `json:"evidence"`
	Warnings      []string            `json:"warnings,omitempty"`
	ExpiresAt     time.Time           `json:"expires_at"`
	ResultDataset string              `json:"result_dataset_id,omitempty"`
	Invalidated   []string            `json:"invalidated_bindings,omitempty"`
	Provider      string              `json:"provider"`
	EngineVersion string              `json:"engine_version"`
	RuleVersion   string              `json:"rule_version"`
	Rows          int                 `json:"rows"`
	CreatedAt     time.Time           `json:"created_at"`
	UpdatedAt     time.Time           `json:"updated_at"`
}

// wagesRuntime holds the bridge when the wages API is configured.
type wagesRuntime struct {
	svc      *wagebridge.Service
	auth     *access.Service
	provider wagebridge.Provider
	mu       sync.Mutex
	tokens   map[string]wagesRowRef       // token → ref (every open snapshot)
	staged   map[string]workforce.Dataset // snapshot id → candidate (Rebuild)
}

// wagesProviderOverride lets tests supply a fake provider.
var wagesProviderOverride wagebridge.Provider

func (s *Server) wagesBridge() (*wagesRuntime, error) {
	if _, err := s.connStore(); err != nil {
		return nil, err
	}
	h := &s.conns
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.wages != nil {
		return h.wages, nil
	}
	p := wagesProviderOverride
	if p == nil {
		api := strings.TrimSpace(os.Getenv("RECORDS_MODULE_WAGES_API_URL"))
		if api == "" {
			return nil, nil
		}
		u, err := connGuardURL(strings.TrimRight(api, "/"), h.allowLAN)
		if err != nil {
			return nil, fmt.Errorf("wages API address: %w", err)
		}
		p = &wagesHTTPProvider{base: u.String(), token: os.Getenv("RECORDS_MODULE_WAGES_API_TOKEN"), client: h.client}
	}
	rt := &wagesRuntime{provider: p, tokens: map[string]wagesRowRef{}, staged: map[string]workforce.Dataset{}}
	auth, err := access.New(access.Config{Issuer: "records", Audience: "records-wagebridge", Adapter: wagesIdentityAdapter{},
		Directory: wagesDirectory{s: s}, Assurance: wagesAssurance{}})
	if err != nil {
		return nil, err
	}
	svc, err := wagebridge.New(auth, p, &wagesPipeline{s: s, rt: rt}, 20*time.Second)
	if err != nil {
		return nil, err
	}
	rt.svc, rt.auth = svc, auth
	if err := s.wagesRestore(rt); err != nil {
		return nil, err
	}
	h.wages = rt
	return rt, nil
}

// wagesStatePath holds the bridge's lifecycle state (snapshots, proposals,
// approvals, results), so a proposal survives a restart between proposing,
// reviewing and applying.
func (s *Server) wagesStatePath() string {
	return filepath.Join(s.cfg.DataDir, "connectors", "wagebridge.json")
}

// wagesRestore reloads the bridge state and the row tokens of every open
// snapshot (kept with the runs in the connector store).
func (s *Server) wagesRestore(rt *wagesRuntime) error {
	b, err := readDoc(s.wagesStatePath())
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("wages bridge state: %w", err)
	default:
		var st wagebridge.State
		if err := json.Unmarshal(b, &st); err != nil {
			return fmt.Errorf("wages bridge state: %w", err)
		}
		rt.svc.Restore(st)
	}
	cs, err := s.connStore()
	if err != nil {
		return err
	}
	cs.read(func(x *connectorsState) {
		for _, toks := range x.WageTokens {
			for k, v := range toks {
				rt.tokens[k] = v
			}
		}
	})
	return nil
}

// wagesSave persists the bridge state after a lifecycle step.
func (s *Server) wagesSave(rt *wagesRuntime) error {
	b, err := json.Marshal(rt.svc.Export())
	if err != nil {
		return err
	}
	return writeDoc(s.wagesStatePath(), b)
}

// ---------- identity bridge ----------

type wagesIdentityKey struct{}

// wagesIdentityAdapter turns the identity Records has already authenticated
// (session cookie, CSRF, capability checks) into a bridge identity. It reads
// only a value Records' own handler put on the request context — never a
// header, query or body field.
type wagesIdentityAdapter struct{}

func (wagesIdentityAdapter) ValidateConfiguration() error { return nil }
func (wagesIdentityAdapter) Authenticate(ctx context.Context, r *http.Request) (access.Identity, error) {
	id, ok := r.Context().Value(wagesIdentityKey{}).(access.Identity)
	if !ok {
		return access.Identity{}, access.ErrDenied
	}
	return id, nil
}

// wagesDirectory reads current membership and role from the Records store.
// Subject is "<org id>/<user id>"; the session id is the Records session hash.
type wagesDirectory struct{ s *Server }

func (d wagesDirectory) SessionActive(_ context.Context, subject, session string) (bool, error) {
	sess, err := d.s.repo.SessionByHash(session)
	if err != nil {
		return false, nil
	}
	return sess.OrgID+"/"+sess.UserID == subject && sess.ExpiresAt.After(d.s.now()), nil
}

func (d wagesDirectory) Lookup(_ context.Context, subject string) ([]access.Grant, error) {
	orgID, userID, ok := strings.Cut(subject, "/")
	if !ok {
		return nil, access.ErrDenied
	}
	u, err := d.s.repo.UserByID(userID)
	if err != nil || u.OrgID != orgID {
		return nil, access.ErrDenied
	}
	org, err := d.s.repo.Org(orgID)
	if err != nil {
		return nil, access.ErrDenied
	}
	role, ok := effectiveRole(u, org.Kind)
	if !ok {
		return nil, access.ErrDenied
	}
	exp := d.s.now().Add(time.Hour)
	var roles []access.Role
	if contains(role.Caps, "source.write") {
		roles = append(roles, access.Maker)
	}
	if contains(role.Caps, "approval.decide") {
		roles = append(roles, access.Reviewer)
	}
	var out []access.Grant
	for _, r := range roles {
		if role.Scoped {
			for _, l := range u.LocationIDs {
				out = append(out, access.Grant{Scope: access.Scope{Tenant: "records", Organization: orgID, Site: l}, Role: r, ExpiresAt: exp})
			}
			continue
		}
		out = append(out, access.Grant{Scope: access.Scope{Tenant: "records", Organization: orgID}, Role: r, OrganizationWide: true, ExpiresAt: exp})
	}
	return out, nil
}

// wagesAssurance: Records has no MFA yet (it waits for the owner's OTP
// provider decision), so approval relies on the signed-in session and the
// separate reviewer. Recorded as a go-live item in CONNECTORS.md.
type wagesAssurance struct{}

func (wagesAssurance) Check(access.Action, access.Identity, time.Time) error { return nil }

func (s *Server) wagesPrincipal(rt *wagesRuntime, r *http.Request, a *authCtx) (access.Principal, error) {
	now := s.now()
	id := access.Identity{Subject: a.Org.ID + "/" + a.User.ID, Issuer: "records", Audience: "records-wagebridge", SessionID: a.Session.Hash,
		ExpiresAt: a.Session.ExpiresAt, AuthenticatedAt: a.Session.CreatedAt}
	if id.AuthenticatedAt.After(now) {
		id.AuthenticatedAt = now
	}
	ir, _ := http.NewRequestWithContext(context.WithValue(r.Context(), wagesIdentityKey{}, id), http.MethodPost, "http://records.internal/wagebridge", nil)
	return rt.auth.Authenticate(r.Context(), ir, now)
}

// ---------- provider over HTTP ----------

type wagesHTTPProvider struct {
	base, token string
	client      *http.Client
}

func (p *wagesHTTPProvider) do(ctx context.Context, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := p.client.Do(req)
	if err != nil {
		return errors.New("the wages API could not be reached")
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("wages API answered %d", res.StatusCode)
	}
	switch o := out.(type) {
	case *wagebridge.Response:
		r, err := wagebridge.DecodeResponse(b)
		if err != nil {
			return errors.New("wages API response not understood")
		}
		*o = r
	default:
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(out); err != nil {
			return errors.New("wages API response not understood")
		}
	}
	return nil
}

func (p *wagesHTTPProvider) Capabilities(ctx context.Context) (wagebridge.Capability, error) {
	var c wagebridge.Capability
	return c, p.do(ctx, http.MethodGet, "/v1/capabilities", nil, &c)
}

func (p *wagesHTTPProvider) Propose(ctx context.Context, q wagebridge.Request) (wagebridge.Response, error) {
	var r wagebridge.Response
	return r, p.do(ctx, http.MethodPost, "/v1/proposals", q, &r)
}

// ---------- pipeline ----------

// wagesPipeline is preparation only: Validate checks every row maps back to
// a known employee-month; Rebuild stages the candidate dataset in memory
// keyed by snapshot id. Nothing is stored until the handler commits after a
// successful Apply.
type wagesPipeline struct {
	s  *Server
	rt *wagesRuntime
}

func (p *wagesPipeline) Validate(_ context.Context, in wagebridge.Input) error {
	p.rt.mu.Lock()
	defer p.rt.mu.Unlock()
	for _, row := range in.Rows {
		ref, ok := p.rt.tokens[row.Token]
		if !ok || ref.OrgID != in.Scope.Organization || ref.LocationID != row.Site || ref.Period != in.Scope.Period {
			return errors.New("row does not map back to a known employee-month")
		}
	}
	return nil
}

func (p *wagesPipeline) Rebuild(_ context.Context, snap wagebridge.Snapshot) error {
	p.rt.mu.Lock()
	defer p.rt.mu.Unlock()
	if len(snap.Input.Rows) == 0 {
		return errors.New("empty snapshot")
	}
	first := p.rt.tokens[snap.Input.Rows[0].Token]
	ds, err := p.s.repo.Dataset(first.OrgID, first.DatasetID)
	if err != nil {
		return err
	}
	cand := ds
	cand.Months = append([]workforce.MonthRecord(nil), ds.Months...)
	idx := map[string]int{}
	for i, m := range cand.Months {
		idx[m.EmployeeCode+"|"+m.LocationID+"|"+m.Period] = i
	}
	for _, row := range snap.Input.Rows {
		ref := p.rt.tokens[row.Token]
		i, ok := idx[ref.EmployeeCode+"|"+ref.LocationID+"|"+ref.Period]
		if !ok {
			return errors.New("employee-month no longer in the dataset")
		}
		m := cand.Months[i]
		m.Earnings = copyStrMap(m.Earnings)
		for f, v := range row.Values {
			switch f {
			case "basic_pay":
				m.Earnings["basic"] = v.Decimal
			case "gross_pay":
				m.Gross = v.Decimal
			case "deduction":
				m.TotalDeduct = v.Decimal
			case "paid_days":
				m.DaysPayable = v.Decimal
			}
		}
		cand.Months[i] = m
	}
	p.rt.staged[snap.ID] = cand
	return nil
}

// ---------- routes ----------

func (s *Server) registerWagesModuleRoutes() {
	rt := s.router
	base := "/modules/" + wagesModuleID
	rt.addCap("GET", base+"/restructure", "module.read", s.handleWagesModule)
	rt.addCap("POST", base+"/proposals", "source.write", s.handleWagesPropose)
	rt.addCap("POST", base+"/proposals/{id}/review", "approval.decide", s.handleWagesReview)
	rt.addCap("POST", base+"/proposals/{id}/apply", "approval.decide", s.handleWagesApply)
	s.registerWagesAnalysisRoutes() // connectors_wages_analysis.go
}

func wagesManualSteps() map[string]any {
	return map[string]any{"handoff": "/api/v2/restructure/handoff", "workbook": "/api/v2/restructure/workbook.xlsx", "import": "/api/v2/restructure/import",
		"note": "The wages API is not configured: restructure in three steps (download the workbook, restructure on the wages site, bring the structure back)."}
}

func (s *Server) wagesRuns(orgID string) []WagesRun {
	st, err := s.connStore()
	if err != nil {
		return nil
	}
	var out []WagesRun
	st.read(func(x *connectorsState) {
		for _, r := range x.WageRuns {
			if r.OrgID == orgID {
				out = append(out, r)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

func (s *Server) handleWagesModule(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	m, _ := moduleFor(wagesModuleID)
	rt, err := s.wagesBridge()
	mode := "manual"
	out := map[string]any{"module": s.moduleView(a, m, false), "runs": s.wagesRuns(a.Org.ID)}
	if err != nil {
		out["bridge_error"] = err.Error()
	} else if rt != nil {
		mode = "bridge"
	}
	out["mode"] = mode
	if mode == "manual" {
		out["manual"] = wagesManualSteps()
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func wagesErr(err error) *apiError {
	switch {
	case errors.Is(err, access.ErrDenied):
		return errf(http.StatusForbidden, "maker_checker", "this step needs a different person (maker and checker differ) or a role that may take it")
	case errors.Is(err, wagebridge.ErrBlocked):
		return errf(http.StatusConflict, "blocked", "the proposal is blocked: the data, the rules or the provider's capability changed, it expired, or the response failed the contract checks")
	case errors.Is(err, context.DeadlineExceeded):
		return errf(http.StatusGatewayTimeout, "timeout", "the wages API did not answer in time")
	}
	return errf(http.StatusBadGateway, "wages_api", "%s", truncate(err.Error(), 200))
}

var wagesDaysRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})(\.([0-9]{1,2}))?$`)

func wagesMoney(v string, scale int) (wagebridge.Value, bool) {
	if v == "" || scale != 2 {
		return wagebridge.Value{}, false
	}
	p, err := parseMoney(v)
	if err != nil || p < 0 {
		return wagebridge.Value{}, false
	}
	return wagebridge.Value{Decimal: strconv.FormatInt(p/100, 10) + "." + fmt.Sprintf("%02d", p%100), Unit: "money", Currency: "INR", Scale: 2}, true
}

func wagesDays(v string) (wagebridge.Value, bool) {
	m := wagesDaysRe.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return wagebridge.Value{}, false
	}
	return wagebridge.Value{Decimal: m[0], Unit: "days", Scale: len(m[3])}, true
}

func (s *Server) handleWagesPropose(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		DatasetID string `json:"dataset_id"`
		Period    string `json:"period"`
		Mode      string `json:"mode"`
	}
	if e := decodeJSONStrict(r, &req); e != nil {
		return e
	}
	if req.Mode == "" {
		req.Mode = "restructure"
	}
	if req.Mode != "restructure" && req.Mode != "check" {
		return errf(http.StatusBadRequest, "invalid_mode", "mode must be restructure or check")
	}
	if !validPeriod(req.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	m, _ := moduleFor(wagesModuleID)
	ent, err := s.entitlements().Check(r.Context(), a.Org.ID, wagesModuleID)
	if err != nil {
		return errf(http.StatusBadGateway, "entitlement_unavailable", "the subscription could not be checked")
	}
	if !ent.Subscribed {
		return &apiError{Status: http.StatusPaymentRequired, Code: "subscription_required", Msg: "restructuring needs a wages.complymgmt.ai subscription",
			Extra: map[string]any{"prompt": s.modulePrompt(m.Module())}}
	}
	rt, err := s.wagesBridge()
	if err != nil {
		return errf(http.StatusServiceUnavailable, "wages_api", "the wages API is misconfigured: %s", err.Error())
	}
	if rt == nil {
		return &apiError{Status: http.StatusConflict, Code: "manual_mode", Msg: "the wages API is not configured; use the three-step workbook hand-off", Extra: map[string]any{"manual": wagesManualSteps()}}
	}
	ds, _, e := s.scopeFor(a, req.DatasetID, nil, nil)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	capab, err := rt.provider.Capabilities(ctx)
	if err != nil {
		return wagesErr(err)
	}
	allowed := map[string]bool{}
	for _, f := range capab.Fields {
		allowed[f] = true
	}
	tokens := map[string]wagesRowRef{}
	var rows []wagebridge.Row
	sites := map[string]bool{}
	for _, mr := range ds.Months {
		if mr.Period != req.Period || (a.scoped() && !a.inScope(mr.LocationID)) {
			continue
		}
		vals := map[string]wagebridge.Value{}
		if allowed["basic_pay"] {
			if v, ok := wagesMoney(mr.Earnings["basic"], capab.MoneyScale); ok {
				vals["basic_pay"] = v
			}
		}
		if allowed["gross_pay"] {
			if v, ok := wagesMoney(mr.Gross, capab.MoneyScale); ok {
				vals["gross_pay"] = v
			}
		}
		if allowed["deduction"] {
			if v, ok := wagesMoney(mr.TotalDeduct, capab.MoneyScale); ok {
				vals["deduction"] = v
			}
		}
		if allowed["paid_days"] {
			if v, ok := wagesDays(mr.DaysPayable); ok {
				vals["paid_days"] = v
			}
		}
		if len(vals) == 0 {
			continue
		}
		tok := "row-" + strings.TrimPrefix(newID("w_"), "w_")
		tokens[tok] = wagesRowRef{OrgID: a.Org.ID, DatasetID: ds.ID, EmployeeCode: mr.EmployeeCode, LocationID: mr.LocationID, Period: mr.Period}
		rows = append(rows, wagebridge.Row{Token: tok, Site: mr.LocationID, Values: vals})
		sites[mr.LocationID] = true
	}
	if len(rows) == 0 {
		return errf(http.StatusUnprocessableEntity, "no_rows", "the dataset has no wage values for %s that the wages API accepts", req.Period)
	}
	srcHash := strings.TrimPrefix(ds.SourceHash, "sha256:")
	if len(srcHash) != 64 {
		b, _ := json.Marshal(ds.Months)
		srcHash = sha256Hex(b)
	}
	in := wagebridge.Input{Scope: wagebridge.Scope{Tenant: "records", Organization: a.Org.ID, Period: req.Period, Sites: sortedKeys(sites)},
		Rules:              wagebridge.RuleScope{Jurisdiction: capab.Jurisdiction, Category: capab.Category, Version: capab.RuleVersion, AsOf: capab.AsOf},
		OriginalSourceHash: srcHash, MappingVersion: "records-wages-rows-v1", Rows: rows}
	rt.mu.Lock()
	for k, v := range tokens {
		rt.tokens[k] = v
	}
	rt.mu.Unlock()
	pr, err := s.wagesPrincipal(rt, r, a)
	if err != nil {
		return wagesErr(err)
	}
	now := s.now()
	snap, err := rt.svc.Register(ctx, pr, in, now)
	if err != nil {
		return wagesErr(err)
	}
	prop, err := rt.svc.Propose(ctx, pr, snap.ID, req.Mode, sha256Hex([]byte(ds.ID+"|"+req.Period+"|"+req.Mode+"|"+snap.Hash)), now)
	if err != nil {
		return wagesErr(err)
	}
	run := WagesRun{ID: prop.ID, OrgID: a.Org.ID, DatasetID: ds.ID, Period: req.Period, Mode: req.Mode, SnapshotID: snap.ID, ProposalHash: prop.Hash,
		Status: "proposed", CreatedBy: a.User.ID, Evidence: prop.Evidence, Warnings: prop.Warnings, ExpiresAt: prop.ExpiresAt, Provider: prop.Capability.Provider,
		EngineVersion: prop.Capability.EngineVersion, RuleVersion: prop.Rules.Version, Rows: len(snap.Input.Rows), CreatedAt: now, UpdatedAt: now}
	rt.mu.Lock()
	for _, c := range prop.Changes {
		ref := rt.tokens[c.Token]
		run.Changes = append(run.Changes, map[string]string{"employee_code": ref.EmployeeCode, "location_id": ref.LocationID, "field": c.Field,
			"old": c.Old.Decimal, "new": c.New.Decimal, "evidence": strings.Join(c.Evidence, "; ")})
	}
	snapTokens := map[string]wagesRowRef{}
	for _, row := range snap.Input.Rows {
		snapTokens[row.Token] = rt.tokens[row.Token]
	}
	rt.mu.Unlock()
	if err := s.wagesSave(rt); err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "the proposal could not be recorded")
	}
	st, _ := s.connStore()
	if err := st.mutate(func(x *connectorsState) error {
		if prev, ok := x.WageRuns[run.ID]; ok {
			run.Status, run.ReviewedBy, run.ResultDataset, run.CreatedAt = prev.Status, prev.ReviewedBy, prev.ResultDataset, prev.CreatedAt
		}
		x.WageRuns[run.ID] = run
		x.WageTokens[snap.ID] = snapTokens
		return nil
	}); err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "the proposal could not be recorded")
	}
	writeJSON(w, http.StatusCreated, map[string]any{"proposal": run, "sent": map[string]any{"rows": len(snap.Input.Rows), "fields": capab.Fields,
		"note": "Only opaque row tokens, location ids and the listed wage values were sent; no names, codes or identity numbers."}})
	return nil
}

func (s *Server) wagesRunFor(a *authCtx, id string) (WagesRun, *apiError) {
	st, err := s.connStore()
	if err != nil {
		return WagesRun{}, errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	var run WagesRun
	var ok bool
	st.read(func(x *connectorsState) { run, ok = x.WageRuns[id] })
	if !ok || run.OrgID != a.Org.ID {
		return WagesRun{}, errNotFoundAPI
	}
	return run, nil
}

func (s *Server) wagesStep(w http.ResponseWriter, r *http.Request, p params, a *authCtx, apply bool) *apiError {
	var req struct {
		Hash string `json:"proposal_hash"`
	}
	if e := decodeJSONStrict(r, &req); e != nil {
		return e
	}
	run, e := s.wagesRunFor(a, p["id"])
	if e != nil {
		return e
	}
	if req.Hash != run.ProposalHash {
		return errf(http.StatusConflict, "stale_proposal", "the proposal changed; reload it and review the exact version")
	}
	rt, err := s.wagesBridge()
	if err != nil || rt == nil {
		return errf(http.StatusConflict, "manual_mode", "the wages API is not configured")
	}
	pr, err := s.wagesPrincipal(rt, r, a)
	if err != nil {
		return wagesErr(err)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	now := s.now()
	if !apply {
		if _, err := rt.svc.Review(ctx, pr, run.ID, run.ProposalHash, now); err != nil {
			return wagesErr(err)
		}
		run.Status, run.ReviewedBy, run.UpdatedAt = "approved", a.User.ID, now
	} else {
		if run.Status == "applied" {
			writeJSON(w, http.StatusOK, map[string]any{"proposal": run})
			return nil
		}
		res, err := rt.svc.Apply(ctx, pr, run.ID, run.ProposalHash, now)
		if err != nil {
			return wagesErr(err)
		}
		rt.mu.Lock()
		cand, ok := rt.staged[res.Snapshot.ID]
		delete(rt.staged, res.Snapshot.ID)
		rt.mu.Unlock()
		if !ok {
			return errf(http.StatusConflict, "blocked", "the candidate was not prepared")
		}
		cand.ID, cand.CreatedAt, cand.ParentID = newID("ds_"), now, run.DatasetID
		cand.Name = truncate(cand.Name+" — restructuring scenario "+run.Period, 160)
		cand.Provenance = "connector wages.complymgmt.ai proposal " + run.ID + " (restructuring scenario, approved by " + a.User.Name + ")"
		b, _ := json.Marshal(cand.Months)
		cand.SourceHash = "sha256:" + sha256Hex(b)
		if err := s.repo.PutDataset(cand); err != nil {
			return repoErr(err)
		}
		run.Status, run.ResultDataset, run.Invalidated, run.UpdatedAt = "applied", cand.ID, res.InvalidatedBindings, now
	}
	if err := s.wagesSave(rt); err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "the proposal could not be updated")
	}
	st, _ := s.connStore()
	if err := st.mutate(func(x *connectorsState) error { x.WageRuns[run.ID] = run; return nil }); err != nil {
		return errf(http.StatusInternalServerError, "store_failed", "the proposal could not be updated")
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposal": run})
	return nil
}

func (s *Server) handleWagesReview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	return s.wagesStep(w, r, p, a, false)
}

func (s *Server) handleWagesApply(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	return s.wagesStep(w, r, p, a, true)
}
