package storage

import (
	"context"
	"reflect"
	"testing"
)

func TestCanonicalSites(t *testing.T) {
	got, e := canonicalSites([]string{"b", "a", "a"})
	if e != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatal(got, e)
	}
	for _, ids := range [][]string{{""}, {" a"}, {"a "}} {
		if _, e = canonicalSites(ids); e == nil {
			t.Fatal("ambiguous site accepted", ids)
		}
	}
}
func TestAllSitesRequired(t *testing.T) {
	limited := Scope{AllowedSites: []string{"a"}}
	for _, sites := range [][]string{nil, {}, {"b"}, {"a", "b"}} {
		if permitsSites(limited, sites) {
			t.Fatal("unauthorized full snapshot", sites)
		}
	}
	if !permitsSites(limited, []string{"a"}) {
		t.Fatal("authorized denied")
	}
	if !permitsSites(Scope{OrganizationWide: true}, nil) {
		t.Fatal("org-wide denied")
	}
}
func TestMissingTrustedResolverFailsClosed(t *testing.T) {
	if _, e := Open(context.Background(), "postgres://localhost/ignored", fixedAuth{Tenant: "t", Client: "c", Actor: "a", OrganizationWide: true}); e != ErrUnauthorized {
		t.Fatal(e)
	}
}
