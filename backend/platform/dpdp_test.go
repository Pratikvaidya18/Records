// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"

	"interim-registers/workforce"
	"net/url"
	"strings"
	"testing"
)

func TestDPDPPolicy(t *testing.T) {
	e := platformEnv(t)
	tenant := e.client().mustRegister("dpdp-policy@example.com")
	if r := tenant.do("GET", "/admin/dpdp-policy", nil); r.Status != http.StatusForbidden {
		t.Fatalf("tenant GET %d", r.Status)
	}
	pv := e.login(adminEmail("privacy_admin"), DemoPassword)
	if r := pv.do("PUT", "/admin/dpdp-policy", map[string]any{"payroll_retention_days": 2000}); r.Status != http.StatusForbidden {
		t.Fatalf("privacy_admin PUT %d", r.Status)
	}
	pa := e.login(adminEmail("platform_admin"), DemoPassword)
	g := pa.do("GET", "/admin/dpdp-policy", nil).json(t)
	pol := g["policy"].(map[string]any)
	if g["source"] != "default" || pol["payroll_retention_days"] != float64(dpdpDefaultRetentionDays) || pol["erasure_mode"] != "anonymize" {
		t.Fatalf("defaults %v", g)
	}
	for _, body := range []map[string]any{
		{},
		{"payroll_retention_days": 100},
		{"register_retention_days": 99999},
		{"erasure_mode": "delete"},
		{"dpo_email": "not an email"},
	} {
		if r := pa.do("PUT", "/admin/dpdp-policy", body); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("%v: %d %s", body, r.Status, r.Body)
		}
	}
	r := pa.do("PUT", "/admin/dpdp-policy", map[string]any{"payroll_retention_days": 2555, "register_retention_days": 1095, "dpo_email": " DPO@Example.com "})
	if r.Status != 200 {
		t.Fatalf("PUT %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	pol = m["policy"].(map[string]any)
	if m["source"] != "setting" || pol["payroll_retention_days"] != float64(2555) || pol["register_retention_days"] != float64(1095) || pol["dpo_email"] != "dpo@example.com" || pol["updated_by"] != adminEmail("platform_admin") {
		t.Fatalf("after PUT %v", m)
	}
	// stored, per organisation
	if g := pa.do("GET", "/admin/dpdp-policy", nil).json(t); g["policy"].(map[string]any)["payroll_retention_days"] != float64(2555) {
		t.Fatalf("not stored %v", g)
	}
	if p, set := e.srv.dpdpPolicy(tenant.org); set || p.PayrollRetentionDays != dpdpDefaultRetentionDays {
		t.Fatalf("leaked into another org: %+v", p)
	}
	orgID := pa.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	if hasAudit(auditEvents(t, e, orgID), "dpdp.policy_changed") == nil {
		t.Fatal("no dpdp.policy_changed audit event")
	}
}

func TestDPDPExportAndErase(t *testing.T) {
	e := platformEnv(t)
	c := e.client().mustRegister("dpdp-admin@example.com") // company_admin: privacy.manage
	dsID := c.sample()
	ds, err := e.srv.repo.Dataset(c.org, dsID)
	if err != nil || len(ds.Employees) < 2 {
		t.Fatalf("sample dataset: %v %d", err, len(ds.Employees))
	}
	emp := ds.Employees[0]
	code := emp.Code
	var grossBefore []string
	rowsBefore := 0
	for _, m := range ds.Months {
		if m.EmployeeCode == code {
			grossBefore = append(grossBefore, m.Gross)
			rowsBefore++
		}
	}
	q := "/admin/dpdp/export?employee_code=" + url.QueryEscape(code)

	// another organisation cannot reach this organisation's employee
	other := e.client().mustRegister("dpdp-other@example.com")
	if r := other.do("GET", q, nil); r.Status != http.StatusNotFound {
		t.Fatalf("other org sees the employee: %d", r.Status) // own org has no such employee
	}

	if r := c.do("GET", "/admin/dpdp/export?employee_code=", nil); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("blank code %d", r.Status)
	}
	r := c.do("GET", q, nil)
	if r.Status != 200 || r.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("export %d %s", r.Status, r.Body)
	}
	ex := r.json(t)
	if ex["format"] != "records.dpdp.export.v1" || ex["employee_code"] != code || int(ex["counts"].(map[string]any)["wage_rows"].(float64)) != rowsBefore {
		t.Fatalf("export body %v", ex)
	}
	if !strings.Contains(string(r.Body), emp.Name) {
		t.Fatal("export lacks the employee master")
	}
	ref := ex["subject_ref"].(string)
	ev := hasAudit(auditEvents(t, e, c.org), "dpdp.data_export")
	if ev == nil || ev.SubjectID != ref || strings.Contains(ev.Detail, emp.Name) || strings.Contains(ev.Detail, code) {
		t.Fatalf("export audit %+v", ev)
	}

	// erase: confirmation phrase, legal hold, then anonymise
	if r := c.do("POST", "/admin/dpdp/erase", map[string]any{"employee_code": code, "confirm": "yes"}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("no phrase %d", r.Status)
	}
	setHold := func(on bool) {
		if err := e.srv.repo.AdminMutate(func(st *adminState) error {
			x := st.Retention[c.org]
			x.OrgID, x.LegalHold = c.org, on
			st.Retention[c.org] = x
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	setHold(true)
	if r := c.do("POST", "/admin/dpdp/erase", map[string]any{"employee_code": code, "confirm": "ERASE " + code}); r.Status != http.StatusConflict {
		t.Fatalf("legal hold %d %s", r.Status, r.Body)
	}
	setHold(false)
	r = c.do("POST", "/admin/dpdp/erase", map[string]any{"employee_code": code, "confirm": "ERASE " + code})
	if r.Status != 200 {
		t.Fatalf("erase %d %s", r.Status, r.Body)
	}
	er := r.json(t)
	pseudo := er["pseudonym"].(string)
	if er["subject_ref"] != ref || !strings.HasPrefix(pseudo, "ERASED-") || int(er["counts"].(map[string]any)["wage_rows"].(float64)) != rowsBefore {
		t.Fatalf("erase body %v", er)
	}
	after, _ := e.srv.repo.Dataset(c.org, dsID)
	if len(after.Employees) != len(ds.Employees) || len(after.Months) != len(ds.Months) {
		t.Fatal("erasure changed the number of records")
	}
	var grossAfter []string
	for _, x := range after.Employees {
		if x.Code == code {
			t.Fatal("original code still in the master")
		}
		if x.Code == pseudo {
			if x.Name == emp.Name || x.FatherOrSpouse != "" || x.DOB != "" || x.Address != "" || x.UAN != "" || x.Mobile != "" || x.PAN != "" || x.BankAccountMasked != "" || x.AadhaarMasked != "" {
				t.Fatalf("personal fields kept: %+v", x)
			}
			if x.DOJ != emp.DOJ || x.LocationID != emp.LocationID || x.Designation != emp.Designation {
				t.Fatalf("register classification lost: %+v", x)
			}
		}
	}
	for _, m := range after.Months {
		if m.EmployeeCode == code {
			t.Fatal("original code still in a wage row")
		}
		if m.EmployeeCode == pseudo {
			grossAfter = append(grossAfter, m.Gross)
		}
	}
	if strings.Join(grossAfter, ",") != strings.Join(grossBefore, ",") {
		t.Fatalf("wage figures changed: %v -> %v", grossBefore, grossAfter)
	}
	// the other employees are untouched
	if after.Employees[1] != ds.Employees[1] {
		t.Fatal("another employee was changed")
	}
	if r := c.do("GET", q, nil); r.Status != http.StatusNotFound {
		t.Fatalf("export after erase %d", r.Status)
	}
	ev = hasAudit(auditEvents(t, e, c.org), "dpdp.data_erase")
	if ev == nil || ev.SubjectID != ref || strings.Contains(ev.Detail, emp.Name) || ev.ActorEmail != "dpdp-admin@example.com" {
		t.Fatalf("erase audit %+v", ev)
	}
	// the audit chain still verifies
	l := e.srv.auditLog()
	for _, m := range l.months(c.org) {
		if v := l.verify(c.org, m); !v.OK {
			t.Fatalf("audit chain %+v", v)
		}
	}
}

func TestDPDPRightsGate(t *testing.T) {
	if dpdpRightsOnly(&authCtx{caps: map[string]bool{"security.manage": true}, Grant: &SupportGrant{}}) == nil {
		t.Error("a support grant passed")
	}
	if dpdpRightsOnly(&authCtx{caps: map[string]bool{"privacy.manage": true}, Role: roleDef{Scoped: true}, LocationIDs: []string{"loc1"}}) == nil {
		t.Error("a location-scoped caller passed")
	}
	if dpdpRightsOnly(&authCtx{caps: map[string]bool{"workspace.read": true}}) == nil {
		t.Error("a caller without security.manage/privacy.manage passed")
	}
	if dpdpRightsOnly(&authCtx{caps: map[string]bool{"privacy.manage": true}}) != nil {
		t.Error("an org administrator was refused")
	}
	e := anonymizeEmployee(workforceEmployeeFixture(), "ERASED-x")
	if e.Name != "Erased employee ERASED-x" || e.Mobile != "" || e.HomeState != "" || e.Department != "Ops" {
		t.Errorf("anonymize %+v", e)
	}
}

func workforceEmployeeFixture() workforce.Employee {
	return workforce.Employee{Code: "E1", Name: "Asha", Mobile: "9999999999", HomeState: "Bihar", Department: "Ops"}
}
