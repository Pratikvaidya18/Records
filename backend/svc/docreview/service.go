// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package docreview is the Document Review service (/svc/docreview/v1) on
// the service framework (docs/project/SERVICES.md, docs/project/DOC_REVIEW.md).
// A calling module opens a submission with a checklist, uploads documents,
// and runs review passes (synchronously or as a job with a signed
// callback); the submitters answer in Records' MySpace. The submissions,
// files, MySpace cards and human escalation live in Records, so the
// operations are carried out by a Backend that Records provides; the
// service is therefore hosted in process with Records, not in records-svc.
package docreview

import (
	"context"
	_ "embed"
	"encoding/json"

	"interim-registers/svc"
)

// Name of the service.
const Name = "docreview"

//go:embed openapi.json
var spec []byte

// Spec returns the committed OpenAPI document.
func Spec() []byte { return spec }

// Caller is the authenticated, tenant-bound caller of one operation.
type Caller struct {
	Tenant        string // the Records organisation
	AccountID     string
	Module        string
	Tier          string // verified plan tier
	WebhookSecret string // signs the submission's event callbacks
	RequestID     string
}

// Backend carries out the operations (Records' platform.Server).
type Backend interface {
	DocReview(ctx context.Context, c Caller, op string, input json.RawMessage) (any, *svc.Error)
}

// Ops are the operations; review also runs as a job.
var Ops = []string{"open", "upload", "invite", "review", "status", "remarks", "trail", "deliveries", "sample"}

// New returns the service over b.
func New(b Backend) *svc.Service {
	s := &svc.Service{Name: Name, Version: "v1", Spec: spec}
	for _, name := range Ops {
		op := name
		max := int64(1 << 20)
		if op == "upload" {
			max = 16 << 20 // a 10 MB file, base64
		}
		s.Ops = append(s.Ops, svc.Op{Name: op, Async: op == "review", MaxBody: max, Handle: func(ctx context.Context, c *svc.Call) (any, *svc.Error) {
			return b.DocReview(ctx, Caller{Tenant: c.Tenant, AccountID: c.Account.ID, Module: c.Account.Module, Tier: c.Tier(), WebhookSecret: c.Account.WebhookSecret, RequestID: c.RequestID}, op, c.Input)
		}})
	}
	return s
}
