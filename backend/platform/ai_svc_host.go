// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The AI service on the shared service framework (docs/project/SERVICES.md,
// backend/svc): POST /svc/ai/v1/<operation> with a service-account key,
// X-Tenant-ID, scopes ai:<operation>, rate limits, idempotency, audit and
// jobs with signed webhooks for the slow operations. Records registers it
// on its in-process host and calls it through the same client as any other
// module, passing the signed-in user in on_behalf_of so that tools, scope
// and audit follow that user; only Records' own platform account may do
// that. Another module's account acts for its tenant with read-only rights.

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"interim-registers/aisvc"
	"interim-registers/svc"
)

// aiServiceCaps are what another module's account may read when it calls
// the AI service for a tenant: the screens' read rights, never a write.
var aiServiceCaps = func() []string {
	return append(append([]string{}, readCaps...), "alerts.read", "advisory.read", "validation.run")
}()

var aiSvcClients sync.Map // *Server → *aisvc.Client

// UseAIService makes Records' screens call the AI service through c (the
// shared host's client with Records' own account).
func (s *Server) UseAIService(c *svc.Client) {
	aiSvcClients.Store(s, &aisvc.Client{C: c, Options: func(ctx context.Context) svc.CallOptions {
		a := aiCaller(ctx)
		if a == nil {
			return svc.CallOptions{}
		}
		if s.svc != nil {
			if o, e := s.svcCall(a); e == nil {
				return o
			}
		}
		return svc.CallOptions{Tenant: a.Org.ID, RequestID: newID("req_")}
	}})
}

// AIService is the AI service for the shared host.
func (s *Server) AIService() *svc.Service {
	return &svc.Service{Name: aisvc.Name, Version: "v1", Spec: aisvc.OpenAPI, Ops: []svc.Op{
		aiOp(s, aisvc.OpClassifyDocument, false, 1<<20, func(r *aisvc.ClassifyDocumentRequest) string { return r.OnBehalfOf }, aisvc.Service.ClassifyDocument),
		aiOp(s, aisvc.OpExtract, true, 12<<20, func(r *aisvc.ExtractRequest) string { return r.OnBehalfOf }, aisvc.Service.Extract),
		aiOp(s, aisvc.OpCheckFormat, false, 1<<20, func(r *aisvc.CheckFormatRequest) string { return r.OnBehalfOf }, aisvc.Service.CheckFormat),
		aiOp(s, aisvc.OpCheckCompleteness, false, 32<<20, func(r *aisvc.CompletenessRequest) string { return r.OnBehalfOf }, aisvc.Service.CheckCompleteness),
		aiOp(s, aisvc.OpMapHeaders, false, 4<<20, func(r *aisvc.MapHeadersRequest) string { return r.OnBehalfOf }, aisvc.Service.MapHeaders),
		aiOp(s, aisvc.OpClassifyAllowance, false, 1<<20, func(r *aisvc.AllowanceRequest) string { return r.OnBehalfOf }, aisvc.Service.ClassifyAllowance),
		aiOp(s, aisvc.OpAsk, true, 1<<20, func(r *aisvc.AskRequest) string { return r.OnBehalfOf }, aisvc.Service.Ask),
		aiOp(s, aisvc.OpSummarise, true, 1<<20, func(r *aisvc.SummaryRequest) string { return r.OnBehalfOf }, aisvc.Service.Summarise),
	}}
}

func aiOp[Req any, Res any](s *Server, name string, async bool, maxBody int64, acting func(*Req) string,
	fn func(aisvc.Service, context.Context, Req) (aisvc.Response[Res], error)) svc.Op {
	return svc.Op{Name: name, Async: async, MaxBody: maxBody, Handle: func(ctx context.Context, c *svc.Call) (any, *svc.Error) {
		var in Req
		if e := c.Decode(&in); e != nil {
			return nil, e
		}
		a, e := s.aiSvcCaller(c, acting(&in))
		if e != nil {
			return nil, e
		}
		res, err := fn(aiLocal{s: s}, aiWithCaller(ctx, a), in)
		if err != nil {
			var ae *aisvc.Error
			if errors.As(err, &ae) {
				return nil, svc.Errorf(ae.Status, ae.Code, "%s", ae.Msg)
			}
			return nil, svc.Errorf(http.StatusInternalServerError, "ai_failed", "the AI service failed")
		}
		if res.Reasons == nil {
			res.Reasons = []string{}
		}
		if res.Citations == nil {
			res.Citations = []aisvc.Citation{}
		}
		return res, nil
	}}
}

// aiSvcCaller is the caller of one service call: the Records user named in
// on_behalf_of (Records' own account only) or the calling module acting for
// its tenant with read-only rights.
func (s *Server) aiSvcCaller(c *svc.Call, userID string) (*authCtx, *svc.Error) {
	o, err := s.repo.Org(c.Tenant)
	if err != nil {
		return nil, svc.Errorf(http.StatusForbidden, "unknown_tenant", "the tenant is not a Records organisation")
	}
	if userID != "" {
		if c.Account.Module != "records" || !contains(c.Account.Tenants, "*") {
			return nil, svc.Errorf(http.StatusForbidden, "on_behalf_of_refused", "on_behalf_of is accepted only from Records' own account")
		}
		u, err := s.repo.UserByID(userID)
		if err != nil {
			return nil, svc.Errorf(http.StatusForbidden, "unknown_user", "unknown user")
		}
		if u, err = s.asTenantMember(u, o.ID); err != nil {
			return nil, svc.Errorf(http.StatusForbidden, "not_a_member", "the user is not a member of the tenant")
		}
		a := newAuthCtx(u, o, Session{})
		s.applyWorkContext(a)
		return a, nil
	}
	a := &authCtx{User: User{ID: c.Account.ID, OrgID: o.ID, Name: c.Account.Module + " (service account)"}, Org: orgView(o),
		Role: roleDef{ID: "service_account", Label: "Service account"}, caps: map[string]bool{}}
	for _, x := range aiServiceCaps {
		a.caps[x] = true
	}
	return a, nil
}

// aiRecordsClient is Records' own client: each request names the signed-in
// user, so the service acts with that user's rights.
type aiRecordsClient struct{ c *aisvc.Client }

func aiUserOf(ctx context.Context) string {
	if a := aiCaller(ctx); a != nil {
		return a.User.ID
	}
	return ""
}

func (r aiRecordsClient) ClassifyDocument(ctx context.Context, q aisvc.ClassifyDocumentRequest) (aisvc.Response[aisvc.DocumentType], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.ClassifyDocument(ctx, q)
}
func (r aiRecordsClient) Extract(ctx context.Context, q aisvc.ExtractRequest) (aisvc.Response[aisvc.Table], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.Extract(ctx, q)
}
func (r aiRecordsClient) CheckFormat(ctx context.Context, q aisvc.CheckFormatRequest) (aisvc.Response[aisvc.FormatCheck], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.CheckFormat(ctx, q)
}
func (r aiRecordsClient) CheckCompleteness(ctx context.Context, q aisvc.CompletenessRequest) (aisvc.Response[aisvc.Completeness], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.CheckCompleteness(ctx, q)
}
func (r aiRecordsClient) MapHeaders(ctx context.Context, q aisvc.MapHeadersRequest) (aisvc.Response[aisvc.HeaderMapping], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.MapHeaders(ctx, q)
}
func (r aiRecordsClient) ClassifyAllowance(ctx context.Context, q aisvc.AllowanceRequest) (aisvc.Response[aisvc.Allowance], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.ClassifyAllowance(ctx, q)
}
func (r aiRecordsClient) Ask(ctx context.Context, q aisvc.AskRequest) (aisvc.Response[aisvc.Answer], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.Ask(ctx, q)
}
func (r aiRecordsClient) Summarise(ctx context.Context, q aisvc.SummaryRequest) (aisvc.Response[aisvc.Summary], error) {
	q.OnBehalfOf = aiUserOf(ctx)
	return r.c.Summarise(ctx, q)
}
