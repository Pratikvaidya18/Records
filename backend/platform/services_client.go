// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Records as a client of the reusable services (docs/project/SERVICES.md).
// These routes call the validation and reconciliation services through
// svc.Client exactly as another ComplyMgmt module would: with Records'
// service account, the org as tenant and an entitlement signed for the
// org's own plan. In process the client's transport calls the host
// directly; with RECORDS_SVC_URL it goes over the network to records-svc.

import (
	"context"
	"net/http"
	"time"

	"interim-registers/svc"
	"interim-registers/svc/reconciliation"
	"interim-registers/svc/validation"
)

type serviceClient struct {
	c      *svc.Client
	entKey []byte
}

// SetServices gives the server its service client and the key it signs
// tenant entitlements with.
func (s *Server) SetServices(c *svc.Client, entitlementKey []byte) {
	s.svc = &serviceClient{c: c, entKey: entitlementKey}
}

func (s *Server) registerServiceClientRoutes() {
	s.router.addCap("POST", "/services/validation/remarks", "validation.run", s.handleSvcValidationRemarks)
	s.router.addCap("POST", "/services/reconciliation", "validation.run", s.handleSvcReconcile)
}

// svcCall prepares the call options for the org: its plan tier, signed.
func (s *Server) svcCall(a *authCtx) (svc.CallOptions, *apiError) {
	if s.svc == nil {
		return svc.CallOptions{}, errf(http.StatusServiceUnavailable, "services_unavailable", "the reusable services are not configured")
	}
	tier, _, err := s.effectiveTier(a.Org.ID)
	if err != nil {
		return svc.CallOptions{}, repoErr(err)
	}
	o := svc.CallOptions{Tenant: a.Org.ID, RequestID: newID("req_")}
	if s.svc.entKey != nil {
		tok, err := svc.SignEntitlement(s.svc.entKey, svc.Entitlement{Tenant: a.Org.ID, Tier: tier, Issuer: "records", Expires: s.now().Add(5 * time.Minute)})
		if err != nil {
			return o, errf(http.StatusInternalServerError, "entitlement", "the plan entitlement could not be signed")
		}
		o.Entitlement = tok
	}
	return o, nil
}

func svcAPIError(err error) *apiError {
	if e, ok := err.(*svc.APIError); ok {
		return errf(e.Status, "service_"+e.Code, "%s", e.Message)
	}
	return errf(http.StatusBadGateway, "service_unavailable", "the service could not be reached")
}

// POST /services/validation/remarks {dataset_id, period}: the validation
// service's summary of a dataset, as an external tool would receive it.
func (s *Server) handleSvcValidationRemarks(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		DatasetID string `json:"dataset_id"`
		Period    string `json:"period"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if !validPeriod(in.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	ds, locs, e := s.scopeFor(a, in.DatasetID, nil, nil)
	if e != nil {
		return e
	}
	sub := filterDataset(ds, locs, []string{in.Period})
	o, e := s.svcCall(a)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	var out validation.Response
	if err := s.svc.c.Call(ctx, validation.Name, "validate", o, validation.Request{Dataset: &sub, Locations: locs, Periods: []string{in.Period}}, &out); err != nil {
		return svcAPIError(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tier": out.Tier, "summary": out.Summary, "remarks": out.Remarks, "not_run": out.NotRun})
	return nil
}

// POST /services/reconciliation: the reconciliation service on a dataset
// and the files supplied with the request.
func (s *Server) handleSvcReconcile(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		DatasetID      string                    `json:"dataset_id"`
		Period         string                    `json:"period"`
		LocationID     string                    `json:"location_id"`
		ECR            *reconciliation.File      `json:"ecr"`
		ESIC           *reconciliation.File      `json:"esic"`
		PT             *reconciliation.Statement `json:"pt_statement"`
		LWF            *reconciliation.Statement `json:"lwf_statement"`
		TolerancePaise *int64                    `json:"tolerance_paise"`
		Rules          bool                      `json:"include_rule_findings"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if !validPeriod(in.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	var only []string
	if in.LocationID != "" {
		only = []string{in.LocationID}
	}
	ds, locs, e := s.scopeFor(a, in.DatasetID, only, nil)
	if e != nil {
		return e
	}
	sub := filterDataset(ds, locs, []string{in.Period})
	o, e := s.svcCall(a)
	if e != nil {
		return e
	}
	req := reconciliation.Request{Period: in.Period, LocationID: in.LocationID, WageRegister: sub, Locations: locs, ECR: in.ECR, ESIC: in.ESIC,
		PT: in.PT, LWF: in.LWF, TolerancePaise: in.TolerancePaise, IncludeRuleFindings: in.Rules}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	var out reconciliation.Response
	if err := s.svc.c.Call(ctx, reconciliation.Name, "reconcile", o, req, &out); err != nil {
		return svcAPIError(err)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
