// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/base64"
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/svc"
	"interim-registers/svc/catalog"
	"interim-registers/svc/svctest"
)

// Records calls the services through the same client and host checks as an
// external module: its own service account, the org as tenant, and an
// entitlement it signs for the org's plan.
func TestRecordsCallsServicesThroughTheClient(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	ds := admin.do("GET", "/datasets", nil).json(t)["datasets"].([]any)[0].(map[string]any)
	period := ds["periods"].([]any)[0].(string)
	body := map[string]any{"dataset_id": ds["id"], "period": period}
	if r := admin.do("POST", "/services/validation/remarks", body); r.Status != 503 {
		t.Fatalf("without services: %d %s", r.Status, r.Body)
	}
	key, hash := svc.NewKey("sa_records_platform")
	acc, _ := svc.NewAccounts([]svc.Account{{ID: "sa_records_platform", Module: "records", Scopes: []string{"validation:*", "reconciliation:*"}, Tenants: []string{"*"}, KeyHash: hash}})
	audit := &svc.MemoryAuditor{}
	entKey := []byte(strings.Repeat("r", 32))
	services, _ := catalog.Services(compliance.MustNew(), "all")
	host, err := svc.NewHost(svc.HostConfig{Accounts: acc, EntitlementKey: entKey, Audit: audit, Now: e.clock.Now}, services...)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	e.srv.SetServices(&svc.Client{Key: key, HTTP: svc.InProcess(host)}, entKey)

	r := admin.do("POST", "/services/validation/remarks", body)
	if r.Status != 200 {
		t.Fatalf("remarks: %d %s", r.Status, r.Body)
	}
	if rem := r.json(t)["remarks"].(string); !strings.HasPrefix(rem, "Records validation (") {
		t.Fatalf("remarks %q", rem)
	}
	r = admin.do("POST", "/services/reconciliation", map[string]any{"dataset_id": ds["id"], "period": period,
		"ecr": map[string]string{"file_name": "ecr.txt", "content_base64": base64.StdEncoding.EncodeToString(svctest.ECR())}})
	if r.Status != 200 {
		t.Fatalf("reconcile: %d %s", r.Status, r.Body)
	}
	if c := r.json(t)["comparisons"].([]any); len(c) == 0 {
		t.Fatal("no comparisons")
	}
	recs := audit.Records()
	if len(recs) != 2 || recs[0].Tenant != admin.org || recs[0].Module != "records" || recs[0].Tier == "" {
		t.Fatalf("service audit %+v", recs)
	}
}
