// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package docreview

import (
	"context"
	"encoding/json"
	"testing"

	"interim-registers/svc"
	"interim-registers/svc/contract"
)

type stub struct{ got []Caller }

func (s *stub) DocReview(_ context.Context, c Caller, op string, _ json.RawMessage) (any, *svc.Error) {
	s.got = append(s.got, c)
	return map[string]any{"op": op}, nil
}

func TestSpecMatchesRoutes(t *testing.T) {
	sp, err := contract.Parse(Spec())
	if err != nil {
		t.Fatal(err)
	}
	if probs := contract.CheckRoutes(sp, New(&stub{})); len(probs) > 0 {
		t.Fatalf("spec and service differ: %v", probs)
	}
}

func TestOperationsPassTheVerifiedCaller(t *testing.T) {
	b := &stub{}
	s := New(b)
	for _, op := range s.Ops {
		c := &svc.Call{Account: svc.Account{ID: "sa_x_1", Module: "audit-tool", WebhookSecret: "c2VjcmV0"}, Tenant: "org_1", Entitlement: &svc.Entitlement{Tier: "premium"}}
		if _, e := op.Handle(context.Background(), c); e != nil {
			t.Fatal(e)
		}
		if op.Async != (op.Name == "review") {
			t.Errorf("%s async %v", op.Name, op.Async)
		}
	}
	if len(b.got) != len(Ops) || b.got[0].Tenant != "org_1" || b.got[0].Tier != "premium" || b.got[0].Module != "audit-tool" {
		t.Fatalf("callers %+v", b.got)
	}
}
