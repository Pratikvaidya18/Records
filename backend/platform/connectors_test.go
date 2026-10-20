// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Connector framework and generic HRMS adapters, against local fakes only
// (synthetic data; no vendor is called).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func connTestEnv(t *testing.T) (*testEnv, *client) {
	t.Helper()
	e := seeded(t)
	if _, err := e.srv.connStore(); err != nil {
		t.Fatal(err)
	}
	e.srv.conns.allowLAN = true
	old := connBackoff
	connBackoff = time.Millisecond
	t.Cleanup(func() { connBackoff = old })
	return e, e.login(personaEmail("company_admin"), DemoPassword)
}

func connWrite(t *testing.T, dir, name, body string, mod time.Time) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func connSync(t *testing.T, c *client, id string) map[string]any {
	t.Helper()
	r := c.do("POST", "/connectors/"+id+"/sync", nil)
	m := r.json(t)
	s, ok := m["sync"].(map[string]any)
	if !ok {
		t.Fatalf("sync %s: %d %s", id, r.Status, r.Body)
	}
	return s
}

func connRes(s map[string]any, res, k string) int {
	return int(s["resources"].(map[string]any)[res].(map[string]any)[k].(float64))
}

func TestConnectorSecretsByReferenceOnly(t *testing.T) {
	e, c := connTestEnv(t)
	tag := connOrgTag(c.org)
	base := map[string]any{"settings": map[string]string{"base_url": "https://hr.example.test", "resources": `{"employees":{"path":"/e"}}`}}
	// A secret value in settings is refused.
	bad := map[string]any{"settings": map[string]string{"base_url": "https://hr.example.test", "resources": `{}`, "token": "s3cr3t-value"}}
	if r := c.do("PUT", "/connectors/rest_json/config", bad); r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Body), "secret") {
		t.Fatalf("raw secret in settings: %d %s", r.Status, r.Body)
	}
	// A field the API does not have is refused, not ignored.
	if r := c.do("PUT", "/connectors/rest_json/config", map[string]any{"token": "s3cr3t-value"}); r.Status != http.StatusBadRequest {
		t.Fatalf("unknown field: %d %s", r.Status, r.Body)
	}
	// A reference to another tenant's or the platform's env name is refused.
	for _, ref := range []string{"s3cr3t-value", "env:RECORDS_RAZORPAY_KEY_SECRET", "env:RECORDS_CONN_00000000_TOKEN"} {
		b := map[string]any{"settings": base["settings"], "secret_refs": map[string]string{"token": ref}}
		if r := c.do("PUT", "/connectors/rest_json/config", b); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("ref %q accepted: %d %s", ref, r.Status, r.Body)
		}
	}
	ref := "env:RECORDS_CONN_" + tag + "_HR_TOKEN"
	b := map[string]any{"settings": base["settings"], "secret_refs": map[string]string{"token": ref}}
	r := c.do("PUT", "/connectors/rest_json/config", b)
	if r.Status != http.StatusOK {
		t.Fatalf("put: %d %s", r.Status, r.Body)
	}
	if st := r.json(t)["status"].(map[string]any); st["state"] != "not_configured" {
		t.Fatalf("unset env should read not configured: %v", st)
	}
	t.Setenv("RECORDS_CONN_"+tag+"_HR_TOKEN", "synthetic-secret-value-123")
	g := c.do("GET", "/connectors/rest_json", nil).json(t)
	if g["status"].(map[string]any)["state"] != "connected" {
		t.Fatalf("with env set: %v", g["status"])
	}
	raw, err := os.ReadFile(filepath.Join(e.dir, "connectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "synthetic-secret-value-123") || !strings.Contains(string(raw), ref) {
		t.Fatal("the store must hold the reference, never the secret")
	}
	// Catalogue lists every connector with a state.
	list := c.do("GET", "/connectors", nil).json(t)
	ids := map[string]bool{}
	for _, it := range list["items"].([]any) {
		ids[it.(map[string]any)["connector"].(map[string]any)["id"].(string)] = true
	}
	for _, id := range []string{"drop_folder", "rest_json", "email_intake", "keka", "darwinbox", "greythr", "zoho_people", "successfactors", "oracle_hcm",
		"platform_inspections", "platform_licences", "payroll_challans", "wages_restructuring"} {
		if !ids[id] {
			t.Errorf("catalogue lacks %s", id)
		}
	}
	if !strings.HasPrefix(list["env_prefix"].(string), "RECORDS_CONN_"+tag) {
		t.Fatalf("env prefix %v", list["env_prefix"])
	}
	// The e-mail intake is a design stub: it cannot be configured or synced.
	if r := c.do("PUT", "/connectors/email_intake/config", map[string]any{}); r.Status != http.StatusConflict {
		t.Fatalf("design stub configured: %d", r.Status)
	}
	if r := c.do("POST", "/connectors/email_intake/sync", nil); r.Status != http.StatusConflict {
		t.Fatalf("design stub synced: %d", r.Status)
	}
}

func TestConnectorCapabilityAndAudit(t *testing.T) {
	e, admin := connTestEnv(t)
	prep := e.login(personaEmail("preparer"), DemoPassword)
	aud := e.login(personaEmail("auditor"), DemoPassword)
	if r := aud.do("GET", "/connectors", nil); r.Status != http.StatusOK {
		t.Fatalf("auditor reads the catalogue: %d", r.Status)
	}
	for _, c := range []*client{prep, aud} {
		for _, call := range [][2]string{{"PUT", "/connectors/drop_folder/config"}, {"POST", "/connectors/drop_folder/sync"}, {"POST", "/connectors/drop_folder/test"}} {
			r := c.do(call[0], call[1], map[string]any{"settings": map[string]string{"folder": "hr"}})
			if r.Status != http.StatusForbidden || !strings.Contains(string(r.Body), "connector.manage") {
				t.Fatalf("%s %s by non-admin: %d %s", call[0], call[1], r.Status, r.Body)
			}
		}
	}
	if r := admin.do("PUT", "/connectors/drop_folder/config", map[string]any{"settings": map[string]string{"folder": "hr"}, "schedule": "daily"}); r.Status != http.StatusOK {
		t.Fatalf("admin put: %d %s", r.Status, r.Body)
	}
	// Optimistic concurrency on the configuration.
	if r := admin.do("PUT", "/connectors/drop_folder/config", map[string]any{"settings": map[string]string{"folder": "hr"}, "expected_version": 7}); r.Status != http.StatusConflict {
		t.Fatalf("stale version: %d", r.Status)
	}
	if r := admin.do("PUT", "/connectors/drop_folder/config", map[string]any{"settings": map[string]string{"folder": "../other"}}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("path escape accepted: %d", r.Status)
	}
	month := e.clock.Now().UTC().Format("2006-01")
	b, err := os.ReadFile(filepath.Join(e.dir, "audit", admin.org, month+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "/connectors/{id}/config") {
		t.Fatalf("connector change not audited:\n%s", b)
	}
}

const connEmpCSV = "employee_code,name,location_name,gender,doj\nCX001,Synthetic One,Bengaluru HQ office,F,2024-04-01\nCX002,Synthetic Two,Bengaluru HQ office,M,2024-05-01\n"

func TestDropFolderIncrementalIdempotentAndRecovery(t *testing.T) {
	e, c := connTestEnv(t)
	dir := filepath.Join(e.dir, "connector-drop", connOrgTag(c.org), "hr")
	t0 := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	connWrite(t, dir, "employees_01.csv", connEmpCSV, t0)
	connWrite(t, dir, "employees_01.csv.count", "2\n", t0)
	connWrite(t, dir, "payroll_01.csv", "employee_code,location_name,period,earn_basic,gross,total_deductions,net_paid,days_worked\n"+
		"CX001,Bengaluru HQ office,2026-09,15000.00,20000.00,1800.00,18200.00,26\nCX002,Bengaluru HQ office,2026-09,16000.00,21000.00,1900.00,19100.00,25\n", t0)
	if r := c.do("PUT", "/connectors/drop_folder/config", map[string]any{"name": "Synthetic payroll drop", "settings": map[string]string{"folder": "hr"}}); r.Status != http.StatusOK {
		t.Fatalf("put: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/connectors/drop_folder/test", nil).json(t); r["ok"] != true {
		t.Fatalf("test: %v", r)
	}
	s1 := connSync(t, c, "drop_folder")
	if s1["status"] != "succeeded" || s1["reconciled"] != true {
		t.Fatalf("first sync: %v", s1)
	}
	if connRes(s1, "employees", "reported") != 2 || connRes(s1, "employees", "accepted") != 2 || connRes(s1, "payroll", "fetched") != 2 {
		t.Fatalf("counts: %v", s1["resources"])
	}
	prov := s1["provenance"].(string)
	if prov != "connector SFTP / CSV drop folder "+s1["id"].(string) {
		t.Fatalf("provenance %q", prov)
	}
	if s1["validation"] == nil || s1["readiness"] == nil {
		t.Fatalf("validation and readiness must run: %v", s1)
	}
	ds1 := s1["dataset_id"].(string)
	d := c.do("GET", "/datasets/"+ds1, nil).json(t)
	if d["origin"] != "api" || len(d["employees"].([]any)) != 2 || len(d["months"].([]any)) != 2 {
		t.Fatalf("dataset: %v", d)
	}
	// Nothing new: no new dataset version.
	if s := connSync(t, c, "drop_folder"); s["status"] != "no_changes" || s["dataset_id"] != "" {
		t.Fatalf("idempotent re-sync: %v", s)
	}
	// A re-delivered file with one changed row: one changed, one unchanged,
	// a new version over the first.
	t1 := t0.Add(time.Hour)
	connWrite(t, dir, "payroll_02.csv", "employee_code,location_name,period,earn_basic,gross,total_deductions,net_paid,days_worked\n"+
		"CX001,Bengaluru HQ office,2026-09,15000.00,20000.00,1800.00,18200.00,26\nCX002,Bengaluru HQ office,2026-09,16000.00,22000.00,1900.00,20100.00,25\n", t1)
	s2 := connSync(t, c, "drop_folder")
	if s2["status"] != "succeeded" || connRes(s2, "payroll", "unchanged") != 1 || connRes(s2, "payroll", "changed") != 1 || s2["parent_dataset_id"] != ds1 {
		t.Fatalf("incremental: %v", s2)
	}
	d2 := c.do("GET", "/datasets/"+s2["dataset_id"].(string), nil).json(t)
	if d2["parent_id"] != ds1 || len(d2["employees"].([]any)) != 2 {
		t.Fatalf("version: %v", d2)
	}
	for _, m := range d2["months"].([]any) {
		mm := m.(map[string]any)
		if mm["employee_code"] == "CX002" && mm["gross"] != "22000.00" {
			t.Fatalf("changed row not applied: %v", mm)
		}
		if mm["employee_code"] == "CX001" && mm["earnings"].(map[string]any)["basic"] != "15000.00" {
			t.Fatalf("unchanged row lost: %v", mm)
		}
	}
	// Attendance-only change keeps the stored payroll figures.
	connWrite(t, dir, "attendance_01.csv", "employee_code,location_name,period,days_worked\nCX001,Bengaluru HQ office,2026-09,24\n", t1.Add(time.Minute))
	s3 := connSync(t, c, "drop_folder")
	if s3["status"] != "succeeded" {
		t.Fatalf("attendance sync: %v", s3)
	}
	d3 := c.do("GET", "/datasets/"+s3["dataset_id"].(string), nil).json(t)
	for _, m := range d3["months"].([]any) {
		mm := m.(map[string]any)
		if mm["employee_code"] == "CX001" && (mm["days_worked"] != "24" || mm["gross"] != "20000.00" || mm["earnings"].(map[string]any)["basic"] != "15000.00") {
			t.Fatalf("attendance overlay: %v", mm)
		}
	}
	// A bad file fails the sync, keeps the cursor and the dataset, and is
	// retried once corrected.
	before := c.do("GET", "/connectors/drop_folder", nil).json(t)["config"].(map[string]any)["cursors"].(map[string]any)["payroll"]
	t2 := t1.Add(2 * time.Hour)
	connWrite(t, dir, "payroll_03.csv", "employee_code,location_name,period,gross,total_deductions,net_paid\nCX001,Nowhere synthetic site,2026-10,1.00,0.00,1.00\n", t2)
	r := c.do("POST", "/connectors/drop_folder/sync", nil)
	fs := r.json(t)["sync"].(map[string]any)
	if r.Status != http.StatusUnprocessableEntity || fs["status"] != "failed" || len(fs["errors"].([]any)) == 0 {
		t.Fatalf("bad file: %d %v", r.Status, fs)
	}
	cfg := c.do("GET", "/connectors/drop_folder", nil).json(t)
	if cfg["config"].(map[string]any)["cursors"].(map[string]any)["payroll"] != before || cfg["status"].(map[string]any)["state"] != "error" {
		t.Fatalf("cursor advanced or health not error after failure: %v", cfg["config"])
	}
	connWrite(t, dir, "payroll_03.csv", "employee_code,location_name,period,gross,total_deductions,net_paid\nCX001,Bengaluru HQ office,2026-10,20000.00,1800.00,18200.00\n", t2)
	if s := connSync(t, c, "drop_folder"); s["status"] != "succeeded" {
		t.Fatalf("retry after fix: %v", s)
	}
	// Reconciliation: a control count that disagrees is reported.
	connWrite(t, dir, "employees_02.csv", connEmpCSV+"CX003,Synthetic Three,Bengaluru HQ office,F,2024-06-01\n", t2.Add(time.Hour))
	connWrite(t, dir, "employees_02.csv.count", "5", t2.Add(time.Hour))
	s5 := connSync(t, c, "drop_folder")
	if s5["reconciled"] != false || !strings.Contains(fmt.Sprint(s5["reconciliation"]), "reported 5") {
		t.Fatalf("reconciliation: %v", s5)
	}
	h := c.do("GET", "/connectors/drop_folder/syncs", nil).json(t)["items"].([]any)
	if len(h) != 7 || h[0].(map[string]any)["id"] != s5["id"] {
		t.Fatalf("history: %d", len(h))
	}
}

// restFake is a paged JSON API with bearer auth, a changed-since filter
// and one transient failure.
type restFake struct {
	mu       sync.Mutex
	failNext bool
	calls    []string
	emps     []map[string]any
	pay      []map[string]any
}

func (f *restFake) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, r.URL.RequestURI())
		if r.Header.Get("Authorization") != "Bearer synthetic-api-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if f.failNext {
			f.failNext = false
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		src := f.emps
		if strings.HasPrefix(r.URL.Path, "/v1/payroll") {
			src = f.pay
		}
		since := r.URL.Query().Get("updated_since")
		sel := []map[string]any{}
		for _, x := range src {
			if since == "" || x["updated_at"].(string) > since {
				sel = append(sel, x)
			}
		}
		page, size := 1, 100
		fmt.Sscan(r.URL.Query().Get("page"), &page)
		fmt.Sscan(r.URL.Query().Get("page_size"), &size)
		lo, hi := (page-1)*size, page*size
		if lo > len(sel) {
			lo = len(sel)
		}
		if hi > len(sel) {
			hi = len(sel)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": sel[lo:hi], "meta": map[string]any{"total": len(sel)}})
	})
}

func TestRESTJSONConnectorPagedIncrementalRetry(t *testing.T) {
	_, c := connTestEnv(t)
	f := &restFake{failNext: true}
	for i := 1; i <= 5; i++ {
		f.emps = append(f.emps, map[string]any{"emp": map[string]any{"code": fmt.Sprintf("RJ%03d", i)}, "full_name": fmt.Sprintf("Synthetic Rest %d", i), "site": "Bengaluru HQ office", "updated_at": "2026-10-01T00:00:0" + fmt.Sprint(i) + "Z"})
		f.pay = append(f.pay, map[string]any{"emp": map[string]any{"code": fmt.Sprintf("RJ%03d", i)}, "site": "Bengaluru HQ office", "month": "2026-09", "gross": "20000.00", "ded": "1000.00", "net": "19000.00", "updated_at": "2026-10-01T00:00:0" + fmt.Sprint(i) + "Z"})
	}
	hs := httptest.NewServer(f.handler(t))
	defer hs.Close()
	tag := connOrgTag(c.org)
	t.Setenv("RECORDS_CONN_"+tag+"_REST_TOKEN", "synthetic-api-token")
	res := `{"employees":{"path":"/v1/employees","items_path":"data","total_path":"meta.total","paging":"page","page_size":2,"since_param":"updated_since","updated_field":"updated_at"},` +
		`"payroll":{"path":"/v1/payroll","items_path":"data","total_path":"meta.total","paging":"page","page_size":2,"since_param":"updated_since","updated_field":"updated_at"}}`
	cfg := map[string]any{"settings": map[string]string{"base_url": hs.URL, "auth_kind": "bearer", "resources": res}, "secret_refs": map[string]string{"token": "env:RECORDS_CONN_" + tag + "_REST_TOKEN"},
		"scopes": []string{"employees", "payroll"},
		"field_map": map[string]map[string]string{"employees": {"emp.code": "employee_code", "full_name": "name", "site": "location_name"},
			"payroll": {"emp.code": "employee_code", "site": "location_name", "month": "period", "ded": "total_deductions", "net": "net_paid"}}}
	if r := c.do("PUT", "/connectors/rest_json/config", cfg); r.Status != http.StatusOK {
		t.Fatalf("put: %d %s", r.Status, r.Body)
	}
	s1 := connSync(t, c, "rest_json")
	if s1["status"] != "succeeded" || connRes(s1, "employees", "fetched") != 5 || connRes(s1, "employees", "pages") != 3 || connRes(s1, "employees", "retries") != 1 || s1["reconciled"] != true {
		t.Fatalf("first sync: %v", s1)
	}
	// Incremental: only records changed after the cursor are asked for.
	f.mu.Lock()
	f.pay[4]["gross"], f.pay[4]["net"], f.pay[4]["updated_at"] = "25000.00", "24000.00", "2026-10-02T00:00:00Z"
	f.calls = nil
	f.mu.Unlock()
	s2 := connSync(t, c, "rest_json")
	if s2["status"] != "succeeded" || connRes(s2, "payroll", "fetched") != 1 || connRes(s2, "employees", "fetched") != 0 {
		t.Fatalf("incremental: %v", s2)
	}
	if !strings.Contains(strings.Join(f.calls, " "), "updated_since=2026-10-01T00%3A00%3A05Z") {
		t.Fatalf("cursor not sent: %v", f.calls)
	}
	// Wrong credentials: failed, health error, cursor kept.
	t.Setenv("RECORDS_CONN_"+tag+"_REST_TOKEN", "wrong")
	r := c.do("POST", "/connectors/rest_json/sync", nil)
	if r.Status != http.StatusBadGateway || !strings.Contains(string(r.Body), "refused the credentials") {
		t.Fatalf("401: %d %s", r.Status, r.Body)
	}
	if tr := c.do("POST", "/connectors/rest_json/test", nil).json(t); tr["ok"] != false {
		t.Fatalf("test with wrong token: %v", tr)
	}
}

func TestConnectorOutboundPolicy(t *testing.T) {
	for _, u := range []string{"http://hr.example.test", "https://127.0.0.1/x", "https://localhost/x", "https://10.1.2.3/x", "https://user:pw@hr.example.test"} {
		if _, err := connGuardURL(u, false); err == nil {
			t.Errorf("%s allowed", u)
		}
	}
	if _, err := connGuardURL("https://api.example.test/v1", false); err != nil {
		t.Fatal(err)
	}
}

func TestScheduledSyncRunsAndAudits(t *testing.T) {
	e, c := connTestEnv(t)
	dir := filepath.Join(e.dir, "connector-drop", connOrgTag(c.org), "sched")
	connWrite(t, dir, "employees_01.csv", connEmpCSV, time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC))
	connWrite(t, dir, "payroll_01.csv", "employee_code,location_name,period,gross,total_deductions,net_paid\nCX001,Bengaluru HQ office,2026-09,20000.00,1800.00,18200.00\n", time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC))
	if r := c.do("PUT", "/connectors/drop_folder/config", map[string]any{"settings": map[string]string{"folder": "sched"}, "schedule": "hourly", "scopes": []string{"employees", "payroll"}}); r.Status != http.StatusOK {
		t.Fatalf("put: %d %s", r.Status, r.Body)
	}
	if n := e.srv.runDueConnectorSyncs(); n != 0 {
		t.Fatalf("ran before due: %d", n)
	}
	e.clock.Advance(2 * time.Hour)
	if n := e.srv.runDueConnectorSyncs(); n != 1 {
		t.Fatalf("due sync not run: %d", n)
	}
	h := c.do("GET", "/connectors/drop_folder/syncs", nil).json(t)["items"].([]any)
	if len(h) != 1 || h[0].(map[string]any)["trigger"] != "schedule" || h[0].(map[string]any)["status"] != "succeeded" {
		t.Fatalf("scheduled run: %v", h)
	}
	b, _ := os.ReadFile(filepath.Join(e.dir, "audit", c.org, e.clock.Now().UTC().Format("2006-01")+".jsonl"))
	if !strings.Contains(string(b), `"action":"connector.sync"`) {
		t.Fatal("scheduled sync not audited")
	}
}

func TestConnectorSecretFromSettingsRegistry(t *testing.T) {
	_, c := connTestEnv(t)
	tag := connOrgTag(c.org)
	t.Setenv("RECORDS_CONN_"+tag+"_K_TOKEN", "synthetic-k-secret")
	put := func(v string) resp {
		return c.do("PUT", "/settings/integrations.hrms_secret_ref", map[string]any{"scope": "org", "value": v, "reason": "synthetic connector test"})
	}
	cfg := map[string]any{"settings": map[string]string{"base_url": "https://hr.example.test", "resources": `{"employees":{"path":"/e"}}`},
		"secret_refs": map[string]string{"token": "setting:integrations.hrms_secret_ref"}}
	if r := c.do("PUT", "/connectors/rest_json/config", cfg); r.Status != http.StatusOK {
		t.Fatalf("put: %d %s", r.Status, r.Body)
	}
	state := func() string {
		return c.do("GET", "/connectors/rest_json", nil).json(t)["status"].(map[string]any)["state"].(string)
	}
	if state() != "not_configured" {
		t.Fatal("unset setting must read not configured")
	}
	// A plain value in the registry is never used as a secret.
	if r := put("synthetic-plain-secret"); r.Status != http.StatusOK {
		t.Fatalf("setting put: %d %s", r.Status, r.Body)
	}
	if state() != "not_configured" {
		t.Fatal("a plain registry value was used as a secret")
	}
	if r := put("env:RECORDS_CONN_" + tag + "_K_TOKEN"); r.Status != http.StatusOK {
		t.Fatalf("setting put: %d %s", r.Status, r.Body)
	}
	if state() != "connected" {
		t.Fatal("env reference through the registry not resolved")
	}
}
