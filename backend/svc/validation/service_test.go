// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package validation

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/svc"
	"interim-registers/svc/contract"
	"interim-registers/svc/svctest"
	"interim-registers/workforce"
)

var eng = compliance.MustNew()

func TestSpecMatchesRoutes(t *testing.T) {
	sp, err := contract.Parse(Spec())
	if err != nil {
		t.Fatal(err)
	}
	if probs := contract.CheckRoutes(sp, New(eng)); len(probs) > 0 {
		t.Fatalf("spec and service differ: %v", probs)
	}
}

func run(t *testing.T, tier string, req Request) *Response {
	t.Helper()
	out, e := Run(context.Background(), eng, tier, req)
	if e != nil {
		t.Fatal(e)
	}
	return out
}

func TestValidateTiersGroupsCitations(t *testing.T) {
	ds := svctest.Dataset()
	req := Request{Dataset: &ds, Locations: []workforce.Location{svctest.Location()}, Periods: []string{svctest.Period}, IncludeTraces: true}
	free := run(t, workforce.TierFree, req)
	prem := run(t, workforce.TierPremium, req)
	if len(free.NotRun) == 0 || free.Tier != "free" {
		t.Fatalf("free run states no locked tiers: %+v", free.NotRun)
	}
	for _, g := range free.Groups {
		if g.Tier != workforce.TierFree {
			t.Fatalf("free run shows a %s finding %s", g.Tier, g.Code)
		}
	}
	var pf *Group
	for i, g := range prem.Groups {
		if g.Code == "BASIC_PF_AMOUNT" {
			pf = &prem.Groups[i]
		}
	}
	if pf == nil || pf.Count != 1 || len(pf.Samples) != 1 || pf.Samples[0].Employee != "E003" || pf.Samples[0].Expected != "1440.00" {
		t.Fatalf("planted PF finding: %+v", pf)
	}
	if prem.Summary.Records != 5 || prem.Summary.Employees != 5 || prem.Summary.Findings == 0 || prem.Remarks == "" {
		t.Fatalf("summary: %+v remarks %q", prem.Summary, prem.Remarks)
	}
	cited := false
	for _, g := range prem.Groups {
		cited = cited || g.Citation.LegalRef != "" || g.Citation.Source != ""
	}
	if !cited {
		t.Error("no finding carries a citation")
	}
	if !strings.Contains(prem.Remarks, "premium plan") || !strings.Contains(prem.Remarks, "finding") {
		t.Errorf("remarks: %s", prem.Remarks)
	}
}

func TestValidateMappedUpload(t *testing.T) {
	up := MappedUpload{
		Columns: []string{"Emp Code", "Name", "UAN", "Site", "Month", "Basic", "HRA", "Gross", "PF", "Net", "Paid days"},
		Rows:    [][]string{{"U1", "Synthetic Upload", "100900000011", "loc_svc_ka", "2026-08", "12000.00", "2000.00", "14000.00", "1500.00", "12500.00", "31"}},
		Mapping: map[string]string{"Emp Code": "month.employee_code", "Name": "emp.name", "UAN": "emp.uan", "Site": "month.location_id", "Month": "month.period",
			"Basic": "earn.basic", "HRA": "earn.hra", "Gross": "month.gross", "PF": "deduct.pf", "Net": "month.net_paid", "Paid days": "month.days_payable"},
	}
	out := run(t, workforce.TierBasic, Request{Upload: &up, Locations: []workforce.Location{svctest.Location()}})
	found := false
	for _, g := range out.Groups {
		found = found || (g.Code == "BASIC_PF_AMOUNT" && g.Samples[0].Employee == "U1")
	}
	if !found || out.Summary.Records != 1 {
		t.Fatalf("mapped upload: %+v", out.Groups)
	}
	if _, e := Run(context.Background(), eng, "basic", Request{Upload: &MappedUpload{Columns: []string{"x"}, Rows: [][]string{{"1"}}, Mapping: map[string]string{"x": "bogus"}}, Locations: []workforce.Location{svctest.Location()}}); e == nil {
		t.Error("an invalid mapping was accepted")
	}
}

// The response of the real host conforms to the committed spec.
func TestResponsesConformToSpec(t *testing.T) {
	key, hash := svc.NewKey("sa_contract_test")
	acc, _ := svc.NewAccounts([]svc.Account{{ID: "sa_contract_test", Module: "test", Scopes: []string{"validation:*"}, Tenants: []string{"org_t"}, KeyHash: hash}})
	entKey := []byte(strings.Repeat("e", 32))
	host, err := svc.NewHost(svc.HostConfig{Accounts: acc, EntitlementKey: entKey, Audit: &svc.MemoryAuditor{}}, New(eng))
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	hs := httptest.NewServer(host)
	defer hs.Close()
	sp, _ := contract.Parse(Spec())
	ent, _ := svc.SignEntitlement(entKey, svc.Entitlement{Tenant: "org_t", Tier: "premium", Issuer: "billing", Expires: time.Now().Add(time.Minute)})
	ds := svctest.Dataset()
	body, _ := json.Marshal(Request{Dataset: &ds, Locations: []workforce.Location{svctest.Location()}})
	do := func(method, path string, b []byte, k string) (int, []byte) {
		req, _ := http.NewRequest(method, hs.URL+path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+k)
		req.Header.Set("X-Tenant-ID", "org_t")
		req.Header.Set("X-Entitlement", ent)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		rb, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, rb
	}
	check := func(method, path, specPath string, b []byte, k string, want int) []byte {
		st, rb := do(method, path, b, k)
		if st != want {
			t.Fatalf("%s %s: %d %s", method, path, st, rb)
		}
		if err := sp.ValidateResponse(method, specPath, st, rb); err != nil {
			t.Fatalf("%s %s %d does not conform: %v", method, path, st, err)
		}
		return rb
	}
	check("POST", "/svc/validation/v1/validate", "/svc/validation/v1/validate", body, key, 200)
	check("POST", "/svc/validation/v1/validate", "/svc/validation/v1/validate", body, "sa_contract_test.nope", 401)
	check("POST", "/svc/validation/v1/validate", "/svc/validation/v1/validate", []byte(`{"bogus":1}`), key, 400)
	sub, _ := json.Marshal(map[string]any{"operation": "validate", "input": json.RawMessage(body)})
	rb := check("POST", "/svc/validation/v1/jobs", "/svc/validation/v1/jobs", sub, key, 202)
	var js svc.JobStatus
	_ = json.Unmarshal(rb, &js)
	deadline := time.Now().Add(20 * time.Second)
	for {
		rb = check("GET", "/svc/validation/v1/jobs/"+js.ID, "/svc/validation/v1/jobs/{id}", nil, key, 200)
		_ = json.Unmarshal(rb, &js)
		if js.Status == "succeeded" || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if js.Status != "succeeded" {
		t.Fatalf("job %+v", js)
	}
	if err := sp.ValidateResponse("POST", "/svc/validation/v1/validate", 200, js.Result); err != nil {
		t.Fatalf("job result does not conform: %v", err)
	}
	check("GET", "/svc/validation/v1/openapi.json", "/svc/validation/v1/openapi.json", nil, "", 200)
}
