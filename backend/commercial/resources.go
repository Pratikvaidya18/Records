package commercial

// ResourceSettlement is a final deliverable unit, not a file format, preview, callback or download.
// Money paid is an allocation awaiting delivery; UnitsConsumed alone records final resource use.
type ResourceSettlement struct {
	ID, Route, State                                string // reserved, released, consumed
	ArtifactHash, CompletionReceipt, IdempotencyKey string
	UnitsConsumed                                   int64
}

func resourceIndex(o Order, id string) int {
	for i, r := range o.Resources {
		if r.ID == id {
			return i
		}
	}
	return -1
}
func finishResource(o *Order, i int, hash, receipt, key string) error {
	r := &o.Resources[i]
	if hash == "" || receipt == "" || key == "" {
		return ErrDenied
	}
	if r.State == "consumed" {
		if r.ArtifactHash == hash && r.CompletionReceipt == receipt && r.IdempotencyKey == key {
			return nil
		}
		return ErrDenied
	}
	if r.State != "reserved" {
		return ErrDenied
	}
	r.State = "consumed"
	r.ArtifactHash = hash
	r.CompletionReceipt = receipt
	r.IdempotencyKey = key
	r.UnitsConsumed = 1
	o.Generation = "partial"
	all := true
	for _, x := range o.Resources {
		if x.State != "consumed" {
			all = false
		}
	}
	if all {
		o.Generation = "ready"
		if len(o.Resources) == 1 {
			o.ArtifactHash = hash
		} else {
			o.ArtifactHash = digest(o.Resources)
		}
	}
	return nil
}

// FinalizeResource is a trusted renderer/reviewer operation after accepted immutable output.
// No preview method consumes units. Payment verification alone never calls this method.
func (s *Store) FinalizeResource(p Principal, id, scopeHash, resourceID, artifactHash, receipt, key string, qualifiedAndAccepted bool) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.orders[id]
	o := clone(stored)
	i := resourceIndex(o, resourceID)
	if !ok || !p.matches(o.Scope) || o.State != "paid" || o.ScopeHash != scopeHash || i < 0 || !qualifiedAndAccepted {
		return Order{}, ErrDenied
	}
	if e := finishResource(&o, i, artifactHash, receipt, key); e != nil {
		return Order{}, e
	}
	s.orders[id] = o
	return clone(o), nil
}

// ReleaseResource releases an unused or failed reservation without consuming a unit or refunding money.
// Paid-but-unfulfilled amounts remain a finance reconciliation obligation.
func (s *Store) ReleaseResource(p Principal, id, scopeHash, resourceID string) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.orders[id]
	o := clone(stored)
	i := resourceIndex(o, resourceID)
	if !ok || !p.matches(o.Scope) || o.ScopeHash != scopeHash || i < 0 || o.Resources[i].State == "consumed" {
		return Order{}, ErrDenied
	}
	o.Resources[i].State = "released"
	if o.Generation == "not_started" {
		o.Generation = "failed"
	}
	s.orders[id] = o
	return clone(o), nil
}

// ReserveResource retries the same paid scope after failure, without another order or payment.
func (s *Store) ReserveResource(p Principal, id, scopeHash, resourceID string) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.orders[id]
	o := clone(stored)
	i := resourceIndex(o, resourceID)
	if !ok || !p.matches(o.Scope) || o.State != "paid" || o.ScopeHash != scopeHash || i < 0 || o.Resources[i].State == "consumed" {
		return Order{}, ErrDenied
	}
	o.Resources[i].State = "reserved"
	s.orders[id] = o
	return clone(o), nil
}

// ResourceDownload supports independent A/B/C completion; unfulfilled sibling routes confer no access.
func (s *Store) ResourceDownload(p Principal, id string, scope Scope, resourceID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	h, e := ScopeHash(scope)
	i := resourceIndex(o, resourceID)
	if !ok || e != nil || !p.matches(o.Scope) || !p.matches(scope) || h != o.ScopeHash || o.State != "paid" || i < 0 || o.Resources[i].State != "consumed" {
		return "", ErrDenied
	}
	return o.Resources[i].ArtifactHash, nil
}
