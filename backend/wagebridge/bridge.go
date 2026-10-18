// Package wagebridge is an unwired, synthetic-only optional Wages review boundary.
// It contains no wage rules, network transport, credentials, HTTP routes or billing.
package wagebridge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"interim-registers/access"
)

const ContractVersion = "records.wages.proposal.v1"

var ErrBlocked = errors.New("wage bridge blocked")

type Scope struct {
	Tenant, Organization, Period string
	Sites                        []string
}
type RuleScope struct {
	Jurisdiction, Category, Version string
	AsOf                            time.Time
}

// Value uses exact nonnegative decimal strings; no float conversion or rounding.
// Money requires a declared currency and scale; quantities require a known unit.
type Value struct {
	Decimal, Unit, Currency string
	Scale                   int
}
type Row struct {
	Token, Site string
	Values      map[string]Value
}

// Input must be assembled by a server-owned mapping adapter. Token is opaque and
// locally generated, never an employee name, PAN, bank account or external ID.
type Input struct {
	Scope                              Scope
	Rules                              RuleScope
	OriginalSourceHash, MappingVersion string
	Rows                               []Row
}
type Snapshot struct {
	ID, Hash, CreatedBy string
	Revision            int
	Input               Input
}
type Capability struct {
	Contract, Provider, EngineVersion, RuleVersion string
	Jurisdiction, Category                         string
	AsOf, ValidUntil                               time.Time
	Fields                                         []string
	Currency                                       string
	MoneyScale                                     int
	Check, Restructure                             bool
}
type Request struct {
	Version, RequestID, SnapshotHash, Mode string
	Scope                                  Scope
	Rules                                  RuleScope
	Capability                             Capability
	Rows                                   []Row
}
type Change struct {
	Token, Field string
	Old, New     Value
	Evidence     []string
}
type Response struct {
	RequestID, SnapshotHash string
	Scope                   Scope
	Rules                   RuleScope
	Capability              Capability
	Changes                 []Change
	Evidence, Warnings      []string
}
type Proposal struct {
	ID, Hash, SnapshotID, SnapshotHash, CreatedBy, Mode string
	Capability                                          Capability
	Scope                                               Scope
	Rules                                               RuleScope
	Changes                                             []Change
	Evidence, Warnings                                  []string
	ExpiresAt                                           time.Time
}
type Approval struct {
	ProposalID, ProposalHash, Reviewer string
	At                                 time.Time
}
type Result struct {
	Snapshot                             Snapshot
	ProposalID                           string
	MappingValidated, OutputsRegenerated bool
	InvalidatedBindings                  []string
}

// Provider must be configured by trusted server code. A future transport must
// authenticate its peer and strictly DecodeResponse before returning typed data.
type Provider interface {
	Capabilities(context.Context) (Capability, error)
	Propose(context.Context, Request) (Response, error)
}

// Pipeline must rerun mapping, data-quality validation AND output generation on
// the candidate. Both callbacks are PREPARATION ONLY: never commit/publish a source,
// output, entitlement, charge or approval. Rebuild may stage disposable artifacts
// keyed by candidate ID, but must remain idempotent and permit abandoned stages.
// Apply rechecks authorization and source/rules after callbacks before local commit.
// A production adapter must atomically bind the final authorization/revision fences
// and publication in its own durable transaction; this in-memory reducer cannot
// provide distributed atomicity or roll back an externally published artifact.
// A nil adapter cannot be used. The current app is deliberately not wired here.
type Pipeline interface {
	Validate(context.Context, Input) error
	Rebuild(context.Context, Snapshot) error
}
type Service struct {
	mu        sync.Mutex
	auth      *access.Service
	provider  Provider
	pipeline  Pipeline
	timeout   time.Duration
	snapshots map[string]Snapshot
	current   map[string]string
	proposals map[string]Proposal
	approvals map[string]Approval
	results   map[string]Result
	keys      map[string]string
}

func New(auth *access.Service, p Provider, pipe Pipeline, timeout time.Duration) (*Service, error) {
	if auth == nil || p == nil || pipe == nil || timeout <= 0 || timeout > time.Minute {
		return nil, ErrBlocked
	}
	return &Service{auth: auth, provider: p, pipeline: pipe, timeout: timeout, snapshots: map[string]Snapshot{}, current: map[string]string{}, proposals: map[string]Proposal{}, approvals: map[string]Approval{}, results: map[string]Result{}, keys: map[string]string{}}, nil
}
func hash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func copyOf[T any](v T) T {
	b, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(b, &out)
	return out
}
func scopeKey(s Scope) string { return hash(s) }
func (s *Service) authorize(ctx context.Context, p access.Principal, a access.Action, scope Scope, maker string, now time.Time) error {
	if len(scope.Sites) == 0 {
		return ErrBlocked
	}
	for _, site := range scope.Sites {
		if err := s.auth.Authorize(ctx, p, a, access.Resource{Scope: access.Scope{Tenant: scope.Tenant, Organization: scope.Organization, Site: site}, CreatedBy: maker}, now); err != nil {
			return err
		}
	}
	return nil
}

var tokenRE = regexp.MustCompile(`^row-[a-zA-Z0-9_-]{1,64}$`)
var shaRE = regexp.MustCompile(`^[a-f0-9]{64}$`)
var currencyRE = regexp.MustCompile(`^[A-Z]{3}$`)
var fields = map[string]string{"basic_pay": "money", "gross_pay": "money", "allowance": "money", "deduction": "money", "overtime_pay": "money", "paid_days": "days", "worked_hours": "hours"}

func validValue(field string, v Value) bool {
	unit, ok := fields[field]
	if !ok || v.Unit != unit || v.Scale < 0 || v.Scale > 6 {
		return false
	}
	if unit == "money" {
		if !currencyRE.MatchString(v.Currency) {
			return false
		}
	} else if v.Currency != "" {
		return false
	}
	pattern := `^(0|[1-9][0-9]{0,14})$`
	if v.Scale > 0 {
		pattern = fmt.Sprintf(`^(0|[1-9][0-9]{0,14})\.[0-9]{%d}$`, v.Scale)
	}
	return regexp.MustCompile(pattern).MatchString(v.Decimal)
}
func validateInput(in Input) error {
	if in.Scope.Tenant == "" || in.Scope.Organization == "" || len(in.Scope.Sites) == 0 || !sort.StringsAreSorted(in.Scope.Sites) || in.MappingVersion == "" || !shaRE.MatchString(in.OriginalSourceHash) || in.Rules.Jurisdiction == "" || in.Rules.Category == "" || in.Rules.Version == "" || in.Rules.AsOf.IsZero() || len(in.Rows) == 0 {
		return ErrBlocked
	}
	if _, e := time.Parse("2006-01", in.Scope.Period); e != nil {
		return ErrBlocked
	}
	sites := map[string]bool{}
	for _, v := range in.Scope.Sites {
		if v == "" || sites[v] {
			return ErrBlocked
		}
		sites[v] = true
	}
	tokens := map[string]bool{}
	for _, r := range in.Rows {
		if !tokenRE.MatchString(r.Token) || tokens[r.Token] || !sites[r.Site] || len(r.Values) == 0 {
			return ErrBlocked
		}
		tokens[r.Token] = true
		for f, v := range r.Values {
			if !validValue(f, v) {
				return ErrBlocked
			}
		}
	}
	return nil
}

// Register stores a detached validated source version; registering changed input
// stales every proposal against the previous current snapshot for this scope.
func (s *Service) Register(ctx context.Context, p access.Principal, in Input, now time.Time) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	in = copyOf(in)
	if e := validateInput(in); e != nil {
		return Snapshot{}, e
	}
	if e := s.authorize(ctx, p, access.Edit, in.Scope, "", now); e != nil {
		return Snapshot{}, e
	}
	if e := s.pipeline.Validate(ctx, copyOf(in)); e != nil {
		return Snapshot{}, e
	}
	key := scopeKey(in.Scope)
	h := hash(in)
	if old, ok := s.snapshots[s.current[key]]; ok && old.Hash == h {
		return copyOf(old), nil
	}
	rev := 1
	if old, ok := s.snapshots[s.current[key]]; ok {
		rev = old.Revision + 1
	}
	snap := Snapshot{ID: hash([]any{key, h, rev}), Hash: h, CreatedBy: p.Subject(), Revision: rev, Input: in}
	s.snapshots[snap.ID] = copyOf(snap)
	s.current[key] = snap.ID
	return copyOf(snap), nil
}
func compatible(c Capability, in Input, mode string, now time.Time) bool {
	if c.Contract != ContractVersion || c.Provider == "" || c.EngineVersion == "" || c.RuleVersion != in.Rules.Version || c.Jurisdiction != in.Rules.Jurisdiction || c.Category != in.Rules.Category || !c.AsOf.Equal(in.Rules.AsOf) || c.AsOf.After(now) || !c.ValidUntil.After(now) || !currencyRE.MatchString(c.Currency) || c.MoneyScale < 0 || c.MoneyScale > 6 || !(mode == "check" && c.Check || mode == "restructure" && c.Restructure) {
		return false
	}
	allowed := map[string]bool{}
	for _, f := range c.Fields {
		if _, ok := fields[f]; !ok || allowed[f] {
			return false
		}
		allowed[f] = true
	}
	if len(allowed) == 0 {
		return false
	}
	for _, r := range in.Rows {
		for f, v := range r.Values {
			if !allowed[f] || v.Unit == "money" && (v.Currency != c.Currency || v.Scale != c.MoneyScale) {
				return false
			}
		}
	}
	return true
}
func (s *Service) Propose(ctx context.Context, p access.Principal, snapshotID, mode, key string, now time.Time) (Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, ok := s.snapshots[snapshotID]
	if !ok || key == "" || len(key) > 128 {
		return Proposal{}, ErrBlocked
	}
	if e := s.authorize(ctx, p, access.Edit, snap.Input.Scope, "", now); e != nil {
		return Proposal{}, e
	}
	if s.current[scopeKey(snap.Input.Scope)] != snapshotID {
		return Proposal{}, ErrBlocked
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	c, e := s.provider.Capabilities(ctx)
	if e != nil {
		return Proposal{}, e
	}
	if ctx.Err() != nil {
		return Proposal{}, ctx.Err()
	}
	c = copyOf(c)
	if !compatible(c, snap.Input, mode, now) {
		return Proposal{}, ErrBlocked
	}
	requestID := hash([]any{snapshotID, mode, c})
	idem := hash([]string{scopeKey(snap.Input.Scope), key})
	if prev, ok := s.keys[idem]; ok {
		if prev != requestID {
			return Proposal{}, ErrBlocked
		}
		return copyOf(s.proposals[requestID]), nil
	}
	if previous, exists := s.proposals[requestID]; exists {
		s.keys[idem] = requestID
		return copyOf(previous), nil
	}
	req := Request{Version: ContractVersion, RequestID: requestID, SnapshotHash: snap.Hash, Mode: mode, Scope: copyOf(snap.Input.Scope), Rules: snap.Input.Rules, Capability: copyOf(c), Rows: copyOf(snap.Input.Rows)}
	response, e := s.provider.Propose(ctx, copyOf(req))
	if e != nil {
		return Proposal{}, e
	}
	if ctx.Err() != nil {
		return Proposal{}, ctx.Err()
	}
	response = copyOf(response)
	if e = validateResponse(req, response); e != nil {
		return Proposal{}, e
	}
	proposal := Proposal{ID: requestID, SnapshotID: snapshotID, SnapshotHash: snap.Hash, CreatedBy: p.Subject(), Mode: mode, Capability: c, Scope: copyOf(snap.Input.Scope), Rules: snap.Input.Rules, Changes: response.Changes, Evidence: response.Evidence, Warnings: response.Warnings, ExpiresAt: c.ValidUntil}
	proposal.Hash = hash(proposal)
	s.proposals[proposal.ID] = copyOf(proposal)
	s.keys[idem] = requestID
	return copyOf(proposal), nil
}
func validateResponse(q Request, r Response) error {
	if r.RequestID != q.RequestID || r.SnapshotHash != q.SnapshotHash || hash(r.Scope) != hash(q.Scope) || hash(r.Rules) != hash(q.Rules) || hash(r.Capability) != hash(q.Capability) || len(r.Evidence) == 0 || q.Mode == "check" && len(r.Changes) != 0 {
		return ErrBlocked
	}
	rows := map[string]Row{}
	for _, row := range q.Rows {
		rows[row.Token] = row
	}
	seen := map[string]bool{}
	for _, d := range r.Changes {
		row, ok := rows[d.Token]
		old, exists := row.Values[d.Field]
		k := d.Token + "/" + d.Field
		if !ok || !exists || seen[k] || old != d.Old || old == d.New || !validValue(d.Field, d.New) || d.New.Unit != old.Unit || d.New.Currency != old.Currency || d.New.Scale != old.Scale || len(d.Evidence) == 0 {
			return ErrBlocked
		}
		for _, evidence := range d.Evidence {
			if strings.TrimSpace(evidence) == "" || len(evidence) > 2048 {
				return ErrBlocked
			}
		}
		seen[k] = true
	}
	for _, ev := range append(append([]string{}, r.Evidence...), r.Warnings...) {
		if strings.TrimSpace(ev) == "" || len(ev) > 2048 {
			return ErrBlocked
		}
	}
	return nil
}

// DecodeResponse rejects accidental extra fields (including incidental PII).
func DecodeResponse(b []byte) (Response, error) {
	var r Response
	if len(b) > 1<<20 {
		return r, ErrBlocked
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&r); e != nil {
		return r, e
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return Response{}, ErrBlocked
	}
	return r, nil
}
func (s *Service) currentProposal(ctx context.Context, id, digest string, now time.Time) (Proposal, Snapshot, error) {
	p, ok := s.proposals[id]
	if !ok || p.Hash != digest || !p.ExpiresAt.After(now) {
		return Proposal{}, Snapshot{}, ErrBlocked
	}
	snap := s.snapshots[p.SnapshotID]
	if snap.Hash != p.SnapshotHash || s.current[scopeKey(p.Scope)] != snap.ID {
		return Proposal{}, Snapshot{}, ErrBlocked
	}
	c, e := s.provider.Capabilities(ctx)
	if e != nil {
		return Proposal{}, Snapshot{}, e
	}
	if ctx.Err() != nil {
		return Proposal{}, Snapshot{}, ctx.Err()
	}
	if hash(c) != hash(p.Capability) || !compatible(c, snap.Input, p.Mode, now) {
		return Proposal{}, Snapshot{}, ErrBlocked
	}
	return p, snap, nil
}

// Review is a separate explicit approval operation, bound to the exact immutable
// proposal hash. A request-body reviewer string or approved=true cannot approve.
func (s *Service) Review(ctx context.Context, actor access.Principal, id, digest string, now time.Time) (Approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	stored, exists := s.proposals[id]
	if !exists || stored.Hash != digest {
		return Approval{}, ErrBlocked
	}
	if err := s.authorize(ctx, actor, access.Approve, stored.Scope, stored.CreatedBy, now); err != nil {
		return Approval{}, err
	}
	p, _, e := s.currentProposal(ctx, id, digest, now)
	if e != nil {
		return Approval{}, e
	}
	if e = s.authorize(ctx, actor, access.Approve, p.Scope, p.CreatedBy, now); e != nil {
		return Approval{}, e
	}
	a := Approval{ProposalID: id, ProposalHash: digest, Reviewer: actor.Subject(), At: now}
	s.approvals[id] = a
	return a, nil
}

// Apply requires the same currently authorized reviewer and stored approval.
// The new version is committed only after mapping validation and output rebuild.
func (s *Service) Apply(ctx context.Context, actor access.Principal, id, digest string, now time.Time) (Result, error) {
	started := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, exists := s.proposals[id]
	if !exists || p.Hash != digest {
		return Result{}, ErrBlocked
	}
	if e := s.authorize(ctx, actor, access.Approve, p.Scope, p.CreatedBy, now); e != nil {
		return Result{}, e
	}
	a, ok := s.approvals[id]
	if !ok || a.ProposalHash != digest || a.Reviewer != actor.Subject() {
		return Result{}, ErrBlocked
	}
	if done, ok := s.results[id]; ok {
		return copyOf(done), nil
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	p, old, e := s.currentProposal(ctx, id, digest, now)
	if e != nil {
		return Result{}, e
	}
	if p.Mode != "restructure" || len(p.Changes) == 0 {
		return Result{}, ErrBlocked
	}
	next := copyOf(old)
	for _, d := range p.Changes {
		for i := range next.Input.Rows {
			if next.Input.Rows[i].Token == d.Token {
				next.Input.Rows[i].Values[d.Field] = d.New
			}
		}
	}
	next.Revision++
	next.Hash = hash(next.Input)
	next.ID = hash([]any{old.ID, p.Hash, next.Hash, next.Revision})
	next.CreatedBy = actor.Subject()
	if e = validateInput(next.Input); e != nil {
		return Result{}, e
	}
	if e = s.pipeline.Validate(ctx, copyOf(next.Input)); e != nil {
		return Result{}, e
	}
	if e = s.pipeline.Rebuild(ctx, copyOf(next)); e != nil {
		return Result{}, e
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	// Every callback above can outlive membership/rule/source validity. Recheck
	// provider applicability first, then current authorization as the final external
	// callback. Include elapsed monotonic time so a long rebuild cannot reuse the
	// request-start expiry/assurance decision.
	finalNow := now.Add(time.Since(started))
	fresh, freshSource, err := s.currentProposal(ctx, id, digest, finalNow)
	if err != nil {
		return Result{}, err
	}
	if freshSource.ID != old.ID || freshSource.Hash != old.Hash {
		return Result{}, ErrBlocked
	}
	if err = s.authorize(ctx, actor, access.Approve, fresh.Scope, fresh.CreatedBy, now.Add(time.Since(started))); err != nil {
		return Result{}, err
	}
	// No more provider/pipeline callbacks after this local commit fence. Public
	// mutations are serialized by mu; explicit checks also fail closed if a trusted
	// adapter has violated the preparation-only contract in this process.
	stored, exists := s.proposals[id]
	approval, approved := s.approvals[id]
	if !exists || stored.Hash != digest || !stored.ExpiresAt.After(now.Add(time.Since(started))) || !approved || approval != a || s.current[scopeKey(p.Scope)] != old.ID || s.snapshots[old.ID].Hash != old.Hash {
		return Result{}, ErrBlocked
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	result := Result{Snapshot: next, ProposalID: id, MappingValidated: true, OutputsRegenerated: true, InvalidatedBindings: []string{"quote:" + old.Hash, "review:" + old.Hash, "preview:" + old.Hash, "output-eligibility:" + old.Hash}}
	s.snapshots[next.ID] = copyOf(next)
	s.current[scopeKey(p.Scope)] = next.ID
	s.results[id] = copyOf(result)
	return copyOf(result), nil
}
