package commercial

import (
	"errors"
	"sync"
	"time"
)

// Principal must be supplied by trusted server authentication, never by request-body tenant IDs.
type Principal struct{ TenantID, OrganizationID string }

func (p Principal) matches(s Scope) bool {
	return p.TenantID != "" && p.OrganizationID != "" && p.TenantID == s.TenantID && p.OrganizationID == s.OrganizationID
}

type Order struct {
	Resources                                []ResourceSettlement
	CatalogVersion                           string
	ID, QuoteID, RateID, ScopeHash, Currency string
	AmountMinor                              int64
	Scope                                    Scope
	State                                    string // pending, paid, failed, cancelled, refunded
	Generation                               string // not_started, failed, ready
	Delivered                                bool
	FixtureOnly                              bool
	ReconciliationRequired                   bool
	ArtifactHash                             string
	ArtifactLineage                          []string
	LastSequence                             uint64
}

// EventVerifier is a trusted adapter boundary. Implementations MUST verify provider signatures,
// merchant account, timestamps and payment/order binding before returning an event.
// This package ships no live verifier and accepts no client 'payment success' signal.
type EventVerifier interface {
	Verify(raw []byte) (PaymentEvent, error)
}
type PaymentEvent struct {
	EventID, OrderID, TenantID, OrganizationID, Currency, Kind string
	AmountMinor                                                int64
	Sequence                                                   uint64 // adapter-normalized monotonic order revision, not webhook arrival order
}
type replay struct{ OrderID, Fingerprint string }
type Store struct {
	mu      sync.Mutex
	quotes  map[string]Quote
	orders  map[string]Order
	keys    map[string]string
	events  map[string]replay
	sandbox bool
}

func NewStore() *Store {
	return &Store{quotes: map[string]Quote{}, orders: map[string]Order{}, keys: map[string]string{}, events: map[string]replay{}}
}

// NewSandboxStore allows fixture-only demonstration orders. It must never serve production artifacts.
func NewSandboxStore() *Store { s := NewStore(); s.sandbox = true; return s }

// Issue saves a deep immutable snapshot; callers cannot mutate the payable quote through returned slices.
func (s *Store) Issue(p Principal, scope Scope, c Catalog, now time.Time, ttl time.Duration) (Quote, error) {
	if !p.matches(scope) {
		return Quote{}, ErrDenied
	}
	q, e := BuildQuote(scope, c, now, ttl)
	if e != nil {
		return Quote{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotes[q.ID] = clone(q)
	return q, nil
}
func (s *Store) CreateOrder(p Principal, quoteID, rateID, key string, scope Scope, now time.Time) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.quotes[quoteID]
	if !ok || !p.matches(q.Scope) || !p.matches(scope) || key == "" {
		return Order{}, ErrDenied
	}
	if q.FixtureOnly && !s.sandbox {
		return Order{}, ErrDenied
	}
	h, e := ScopeHash(scope)
	if e != nil || h != q.ScopeHash {
		return Order{}, ErrRequote
	}
	k := digest(struct {
		P   Principal
		Key string
	}{p, key})
	if id, ok := s.keys[k]; ok {
		o := s.orders[id]
		if o.QuoteID != quoteID || o.RateID != rateID {
			return Order{}, ErrDenied
		}
		return clone(o), nil
	}
	if now.Before(q.CreatedAt) || !now.Before(q.ExpiresAt) {
		return Order{}, ErrRequote
	}
	// Never create a second active checkout for already reserved/paid identical scope.
	// Overlapping final resources require explicit reconciliation rather than silent rebilling.
	for _, existing := range s.orders {
		if !p.matches(existing.Scope) || existing.State == "cancelled" || existing.State == "refunded" {
			continue
		}
		if existing.ScopeHash == h {
			if existing.QuoteID == quoteID && existing.RateID == rateID {
				s.keys[k] = existing.ID
				return clone(existing), nil
			}
			return Order{}, ErrDenied
		}
		if existing.Scope.BatchManifestHash == scope.BatchManifestHash && existing.Scope.ReportPeriod == scope.ReportPeriod {
			for _, a := range existing.Scope.Resources {
				for _, b := range scope.Resources {
					if a == b {
						return Order{}, ErrDenied
					}
				}
			}
		}
	}
	var chosen *Option
	for i := range q.Options {
		if q.Options[i].RateID == rateID {
			chosen = &q.Options[i]
			break
		}
	}
	if chosen == nil {
		return Order{}, ErrDenied
	}
	o := Order{ID: "order_" + k, QuoteID: q.ID, RateID: rateID, ScopeHash: h, Currency: q.Currency, AmountMinor: chosen.TotalMinor, Scope: clone(q.Scope), State: "pending", Generation: "not_started", FixtureOnly: q.FixtureOnly}
	o.CatalogVersion = q.CatalogVersion
	for _, r := range q.Scope.Resources {
		o.Resources = append(o.Resources, ResourceSettlement{ID: r.ID, Route: r.Route, State: "reserved"})
	}
	s.orders[o.ID] = o
	s.keys[k] = o.ID
	return clone(o), nil
}
func (s *Store) Read(p Principal, id string) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok || !p.matches(o.Scope) {
		return Order{}, ErrDenied
	}
	return clone(o), nil
}
func (s *Store) Apply(raw []byte, v EventVerifier) (Order, error) {
	if v == nil {
		return Order{}, ErrDenied
	}
	ev, e := v.Verify(raw)
	if e != nil {
		return Order{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[ev.OrderID]
	if !ok || ev.EventID == "" || ev.Sequence == 0 || ev.TenantID != o.Scope.TenantID || ev.OrganizationID != o.Scope.OrganizationID || ev.Currency != o.Currency || ev.AmountMinor != o.AmountMinor {
		return Order{}, ErrDenied
	}
	fingerprint := digest(ev)
	if previous, ok := s.events[ev.EventID]; ok {
		if previous.OrderID != o.ID || previous.Fingerprint != fingerprint {
			return Order{}, ErrDenied
		}
		return clone(o), nil
	}
	// Verified order-bound terminal evidence is revocation evidence even when an
	// adapter supplies a contradictory older revision. Fail closed, then reconcile;
	// arrival order must never preserve a payable entitlement over a known refund.
	if ev.Kind == "refunded" || ev.Kind == "cancelled" {
		o = clone(o)
		for i := range o.Resources {
			if o.Resources[i].State == "reserved" {
				o.Resources[i].State = "released"
			}
		}
		if ev.Sequence <= o.LastSequence || (ev.Kind == "cancelled" && o.State == "paid") {
			o.ReconciliationRequired = true
		}
		if ev.Kind == "refunded" || o.State != "refunded" {
			o.State = ev.Kind
		}
		if ev.Sequence > o.LastSequence {
			o.LastSequence = ev.Sequence
		}
		s.orders[o.ID] = o
		s.events[ev.EventID] = replay{o.ID, fingerprint}
		return clone(o), nil
	}
	if ev.Sequence <= o.LastSequence {
		return Order{}, errors.New("stale payment event")
	}
	switch ev.Kind {
	case "paid":
		if o.State != "pending" && o.State != "failed" && o.State != "paid" {
			return Order{}, ErrDenied
		}
		o.State = "paid"
	case "failed":
		if o.State != "pending" && o.State != "failed" {
			return Order{}, ErrDenied
		}
		o.State = "failed"
	default:
		return Order{}, ErrDenied
	}
	o.LastSequence = ev.Sequence
	s.orders[o.ID] = o
	s.events[ev.EventID] = replay{o.ID, fingerprint}
	return clone(o), nil
}

// RecordGeneration is for a trusted internal renderer only. Payment alone is never delivery.
func (s *Store) RecordGeneration(p Principal, id, scopeHash, artifactHash string, success, qualifiedAndReviewed bool) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.orders[id]
	o := clone(stored)
	if !ok || len(o.Resources) != 1 || !p.matches(o.Scope) || o.ScopeHash != scopeHash || o.State != "paid" {
		return Order{}, ErrDenied
	}
	if success {
		if !qualifiedAndReviewed || artifactHash == "" {
			return Order{}, ErrDenied
		}
		if o.Generation == "ready" && o.ArtifactHash != artifactHash {
			return Order{}, ErrDenied
		}
		if o.Resources[0].State == "released" {
			o.Resources[0].State = "reserved"
		}
		if e := finishResource(&o, 0, artifactHash, "legacy-internal:"+artifactHash, "legacy-internal:"+artifactHash); e != nil {
			return Order{}, e
		}
	} else {
		if o.Generation == "ready" {
			return Order{}, ErrDenied
		}
		o.Generation = "failed"
		o.Resources[0].State = "released"
	}
	s.orders[id] = o
	return clone(o), nil
}

// Download authorizes the exact same artifact repeatedly; changed manifest/content is a new scope.
// The caller must record successful transport separately with MarkDelivered.
func (s *Store) Download(p Principal, id string, scope Scope) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	h, e := ScopeHash(scope)
	if !ok || e != nil || !p.matches(o.Scope) || !p.matches(scope) || h != o.ScopeHash || o.State != "paid" || o.Generation != "ready" {
		return "", ErrDenied
	}
	return o.ArtifactHash, nil
}
func (s *Store) MarkDelivered(p Principal, id, artifactHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok || !p.matches(o.Scope) || o.State != "paid" || o.Generation != "ready" || artifactHash != o.ArtifactHash {
		return ErrDenied
	}
	o.Delivered = true
	s.orders[id] = o
	return nil
}

// CorrectArtifact replaces a qualified artifact without rebilling only when purchased scope
// is unchanged. The trusted renderer must provide the expected predecessor (CAS) and approval.
// Manifest/data changes are material scope changes and cannot use this method.
func (s *Store) CorrectArtifact(p Principal, id, scopeHash, previousHash, newHash string, qualifiedAndReviewed bool) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok || len(o.Resources) != 1 || !p.matches(o.Scope) || o.State != "paid" || o.Generation != "ready" || scopeHash != o.ScopeHash || !qualifiedAndReviewed || previousHash != o.ArtifactHash || newHash == "" || newHash == previousHash {
		return Order{}, ErrDenied
	}
	o.ArtifactLineage = append(o.ArtifactLineage, previousHash)
	o.Resources = append([]ResourceSettlement(nil), o.Resources...)
	o.Resources[0].ArtifactHash = newHash
	o.ArtifactHash = newHash
	o.Delivered = false
	s.orders[id] = o
	return clone(o), nil
}
