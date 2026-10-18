package main

import (
	"context"
	"encoding/hex"
	"reflect"

	"interim-registers/access"
	"interim-registers/privacy"
)

// PrivacyVersionRef identifies exact historical dependencies, not their latest head.
type PrivacyVersionRef struct {
	ID       string
	Revision int64
	Digest   string
}
type PrivacyVersion struct {
	Ref          PrivacyVersionRef
	Resource     privacy.Resource
	Dependencies []PrivacyVersionRef
}
type PrivacySnapshot struct {
	Binding  ScopeBinding
	Source   PrivacyVersionRef
	Roots    []PrivacyVersionRef
	Versions []PrivacyVersion
}

// PrivacyLeaseAuthority is an authoritative integration seam, NOT a local lookup.
// It must hold every source/scope/inventory, policy, approval, evidence, grant and
// session revision stable across the callback, including durable effect/disclosure.
// Roots must include source bytes, permitted derivative and all egress/telemetry
// flows. Versions carry complete historical lineage, including restricted sources.
// All mutations/revocations must share this lease boundary. No implementation is
// configured in production; a process-local test lock is not a distributed fence.
type PrivacyLeaseAuthority interface {
	WithPrivacySnapshot(context.Context, access.Principal, access.Action, ScopeBinding, func(PrivacySnapshot) error) error
}

// PolicyCurrentFence joins the Go evaluator to the actual Application boundary.
// The lease authority remains required; an evaluator alone cannot fence races.
type PolicyCurrentFence struct {
	Authority PrivacyLeaseAuthority
	Evaluator *privacy.Evaluator
}

var _ CurrentFence = (*PolicyCurrentFence)(nil)

func (f *PolicyCurrentFence) WithCurrent(ctx context.Context, p access.Principal, action access.Action, b ScopeBinding, fn func() error) error {
	if f == nil || f.Authority == nil || f.Evaluator == nil || fn == nil || p.Subject() == "" || !b.Synthetic {
		return errApplication
	}
	operation := ""
	switch action {
	case access.Read:
		operation = "read"
	case access.Edit, access.Approve:
		operation = "write"
	default:
		return errApplication
	}
	return f.Authority.WithPrivacySnapshot(ctx, p, action, b, func(s PrivacySnapshot) error {
		if ctx.Err() != nil || !reflect.DeepEqual(s.Binding, b) || len(s.Roots) == 0 {
			return errApplication
		}
		if s.Source.Revision != b.SourceRevision || s.Source.Digest != b.SourceDigest {
			return errApplication
		}
		sourceRoot := false
		for _, root := range s.Roots {
			if root == s.Source {
				sourceRoot = true
			}
		}
		if !sourceRoot {
			return errApplication
		}
		resources, err := privacyClosure(s)
		if err != nil {
			return err
		}
		collection, err := checkCollectionPrivacy(ctx, b, s, f)
		if err != nil {
			return err
		}
		actor := privacy.Actor{Subject: p.Subject(), Binding: privacy.Binding{Tenant: b.Tenant, Organization: b.Organization}}
		if err = f.Evaluator.Check(actor, operation, resources, resources[0].Privacy); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if collection != nil {
			collection.verified = true
			defer func() { collection.verified = false; collection.versions = nil }()
		}
		return fn()
	})
}
func privacyClosure(s PrivacySnapshot) ([]privacy.Resource, error) {
	versions := map[PrivacyVersionRef]PrivacyVersion{}
	for _, v := range s.Versions {
		_, hexErr := hex.DecodeString(v.Ref.Digest)
		if hexErr != nil || v.Ref.ID == "" || v.Ref.Revision < 1 || len(v.Ref.Digest) != 64 || v.Resource.ID != v.Ref.ID {
			return nil, errApplication
		}
		if _, exists := versions[v.Ref]; exists {
			return nil, errApplication
		}
		versions[v.Ref] = v
	}
	seen := map[PrivacyVersionRef]bool{}
	visiting := map[PrivacyVersionRef]bool{}
	resources := []privacy.Resource{}
	var visit func(PrivacyVersionRef) error
	visit = func(ref PrivacyVersionRef) error {
		if visiting[ref] {
			return errApplication
		}
		if seen[ref] {
			return nil
		}
		v, ok := versions[ref]
		if !ok {
			return errApplication
		}
		visiting[ref] = true
		resources = append(resources, v.Resource)
		for _, d := range v.Dependencies {
			if err := visit(d); err != nil {
				return err
			}
		}
		delete(visiting, ref)
		seen[ref] = true
		return nil
	}
	for _, r := range s.Roots {
		if err := visit(r); err != nil {
			return nil, err
		}
	}
	// Unreachable versions suggest a malformed/partial authoritative snapshot.
	if len(seen) != len(versions) {
		return nil, errApplication
	}
	return resources, nil
}
