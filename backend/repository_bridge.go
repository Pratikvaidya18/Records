package main

import (
	"context"
	"interim-registers/storage"
)

type applicationScopeKey struct{}

// ApplicationStorageAuthenticator is usable only with the private context minted
// after current all-site authorization inside Application.current.
type ApplicationStorageAuthenticator struct{}

func (ApplicationStorageAuthenticator) Authenticate(ctx context.Context) (storage.Scope, error) {
	s, ok := ctx.Value(applicationScopeKey{}).(storage.Scope)
	if !ok || s.Actor == "" || s.Tenant == "" || s.Client == "" {
		return storage.Scope{}, storage.ErrUnauthorized
	}
	return s, nil
}

type applicationBindingKey struct{}

// ApplicationResourceSites resolves from the fenced registry binding, never the
// snapshot's caller-provided site labels. Only the service can mint this context.
type ApplicationResourceSites struct{}

func (ApplicationResourceSites) ResourceSites(ctx context.Context, s storage.Scope, c storage.Change) ([]string, error) {
	b, ok := ctx.Value(applicationBindingKey{}).(ScopeBinding)
	if !ok || b.BatchID != c.BatchID || b.Tenant != s.Tenant || b.Organization != s.Client {
		return nil, storage.ErrUnauthorized
	}
	return append([]string(nil), b.Sites...), nil
}
