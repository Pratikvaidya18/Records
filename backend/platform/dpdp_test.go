// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"

	"interim-registers/workforce"
	"net/url"
	"strings"
	"testing"
	"time"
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

// ---------- DPDP retention days in the daily sweep ----------

// dpdpSweepFixture is one org with a sample dataset and a finished
// register pack (bundle), both created at the test clock's start.
type dpdpSweepFixture struct {
	e        *testEnv
	org      string
	dataset  string
	bundle   string
	startsAt time.Time
}

func newDPDPSweepFixture(t *testing.T, email string) *dpdpSweepFixture {
	t.Helper()
	e := platformEnv(t)
	c := e.client().mustRegister(email)
	ds := c.sample()
	id := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"}).json(t)["id"].(string)
	if st := c.waitBundle(id)["status"]; st != "done" && st != "partial" {
		t.Fatalf("bundle status %v", st)
	}
	return &dpdpSweepFixture{e: e, org: c.org, dataset: ds, bundle: id, startsAt: e.clock.Now()}
}

func (f *dpdpSweepFixture) setRetention(t *testing.T, bundlesMonths, datasetsMonths int, hold bool) {
	t.Helper()
	if err := f.e.srv.repo.AdminMutate(func(st *adminState) error {
		if st.Retention == nil {
			st.Retention = map[string]RetentionSettings{}
		}
		x := st.Retention[f.org]
		x.OrgID, x.BundlesMonths, x.DatasetsMonths, x.LegalHold = f.org, bundlesMonths, datasetsMonths, hold
		if hold {
			x.HoldReason = "Synthetic legal hold"
		}
		st.Retention[f.org] = x
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *dpdpSweepFixture) setDPDP(t *testing.T, payrollDays, registerDays int) {
	t.Helper()
	if err := f.e.srv.repo.AdminMutate(func(st *adminState) error {
		if st.DPDP == nil {
			st.DPDP = map[string]DPDPPolicy{}
		}
		p := defaultDPDPPolicy(f.org)
		p.PayrollRetentionDays, p.RegisterRetentionDays = payrollDays, registerDays
		st.DPDP[f.org] = p
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// at moves the clock to the given number of days after the records were made.
func (f *dpdpSweepFixture) at(days int) {
	f.e.clock.Advance(f.startsAt.AddDate(0, 0, days).Sub(f.e.clock.Now()))
}

// plan returns kind -> reason for what the sweep would delete / hold for the org.
func (f *dpdpSweepFixture) plan(t *testing.T) (del, held map[string]string) {
	t.Helper()
	p, err := f.e.srv.planSweep(f.org)
	if err != nil {
		t.Fatal(err)
	}
	del, held = map[string]string{}, map[string]string{}
	for _, it := range p.Delete {
		if it.OrgID != f.org {
			t.Fatalf("plan for %s lists another org's item %+v", f.org, it)
		}
		del[it.Kind] = it.Reason
	}
	for _, it := range p.Held {
		held[it.Kind] = it.Reason
	}
	return del, held
}

func (f *dpdpSweepFixture) sweep(t *testing.T) SweepRun {
	t.Helper()
	run, err := f.e.srv.runSweep("schedule", "system", f.org)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func (f *dpdpSweepFixture) exists(t *testing.T) (dataset, bundle bool) {
	t.Helper()
	_, err := f.e.srv.repo.Dataset(f.org, f.dataset)
	dataset = err == nil
	bs, err := f.e.srv.repo.ListBundles(f.org)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.ID == f.bundle {
			bundle = true
		}
	}
	return dataset, bundle
}

func TestDPDPRetentionSweepUsesPolicyDays(t *testing.T) {
	f := newDPDPSweepFixture(t, "dpdp-sweep@example.com")
	// Month settings that would delete both after a month; the saved DPDP
	// policy takes precedence with its exact day cutoffs.
	f.setRetention(t, 1, 1, false)
	f.setDPDP(t, 1200, 1100)

	f.at(40)
	if del, _ := f.plan(t); len(del) != 0 {
		t.Fatalf("day 40: DPDP days must override the 1-month settings, plan %v", del)
	}
	f.at(1100) // exactly at the register cutoff: not older yet
	if del, _ := f.plan(t); len(del) != 0 {
		t.Fatalf("day 1100: nothing is older than its cutoff yet, plan %v", del)
	}
	f.at(1101)
	del, _ := f.plan(t)
	if len(del) != 1 || !strings.Contains(del["bundle"], "1100 day(s) (DPDP policy)") {
		t.Fatalf("day 1101: only the register pack is due, plan %v", del)
	}
	if run := f.sweep(t); run.Deleted["bundles"] != 1 || run.Deleted["datasets"] != 0 {
		t.Fatalf("day 1101 sweep %+v", run)
	}
	if ds, b := f.exists(t); !ds || b {
		t.Fatalf("day 1101: dataset kept=%v, bundle kept=%v", ds, b)
	}
	f.at(1200)
	if del, _ := f.plan(t); len(del) != 0 {
		t.Fatalf("day 1200: payroll dataset not older than 1200 days yet, plan %v", del)
	}
	f.at(1201)
	del, _ = f.plan(t)
	if len(del) != 1 || !strings.Contains(del["dataset"], "1200 day(s) (DPDP policy)") {
		t.Fatalf("day 1201: payroll dataset due, plan %v", del)
	}
	if run := f.sweep(t); run.Deleted["datasets"] != 1 || run.Deleted["bundles"] != 0 {
		t.Fatalf("day 1201 sweep %+v", run)
	}
	if ds, b := f.exists(t); ds || b {
		t.Fatalf("day 1201: dataset kept=%v, bundle kept=%v", ds, b)
	}
}

func TestDPDPRetentionSweepPolicyWithoutMonthSettings(t *testing.T) {
	// A saved DPDP policy alone (no month retention row) drives the sweep.
	f := newDPDPSweepFixture(t, "dpdp-sweep-only@example.com")
	f.setDPDP(t, 1095, 1095)
	f.at(1094)
	if del, _ := f.plan(t); len(del) != 0 {
		t.Fatalf("day 1094 plan %v", del)
	}
	f.at(1096)
	if del, _ := f.plan(t); len(del) != 2 {
		t.Fatalf("day 1096: dataset and bundle due, plan %v", del)
	}
	if run := f.sweep(t); run.Deleted["datasets"] != 1 || run.Deleted["bundles"] != 1 {
		t.Fatalf("sweep %+v", run)
	}
}

func TestDPDPRetentionSweepFallsBackToMonths(t *testing.T) {
	t.Run("no policy saved", func(t *testing.T) {
		f := newDPDPSweepFixture(t, "dpdp-fallback@example.com")
		f.setRetention(t, 1, 2, false)
		if _, set := f.e.srv.dpdpPolicy(f.org); set {
			t.Fatal("unexpected saved DPDP policy")
		}
		f.at(40)
		del, _ := f.plan(t)
		if len(del) != 1 || del["bundle"] != "older than 1 month(s)" {
			t.Fatalf("day 40: bundle due by months, plan %v", del)
		}
		f.at(70)
		del, _ = f.plan(t)
		if len(del) != 2 || del["dataset"] != "older than 2 month(s)" {
			t.Fatalf("day 70: both due by months, plan %v", del)
		}
		if run := f.sweep(t); run.Deleted["bundles"] != 1 || run.Deleted["datasets"] != 1 {
			t.Fatalf("sweep %+v", run)
		}
		if ds, b := f.exists(t); ds || b {
			t.Fatalf("dataset kept=%v, bundle kept=%v", ds, b)
		}
	})
	t.Run("out-of-range policy days are ignored", func(t *testing.T) {
		f := newDPDPSweepFixture(t, "dpdp-invalid@example.com")
		f.setRetention(t, 1, 0, false)
		f.setDPDP(t, 30, 0) // below the statutory floor: never used as a cutoff
		f.at(40)
		del, _ := f.plan(t)
		if len(del) != 1 || del["bundle"] != "older than 1 month(s)" {
			t.Fatalf("plan %v", del)
		}
	})
	t.Run("nothing configured keeps everything", func(t *testing.T) {
		f := newDPDPSweepFixture(t, "dpdp-keep@example.com")
		f.at(4000)
		if del, held := f.plan(t); len(del) != 0 || len(held) != 0 {
			t.Fatalf("plan %v held %v", del, held)
		}
		if run := f.sweep(t); len(run.Deleted) != 0 {
			t.Fatalf("sweep %+v", run)
		}
	})
}

func TestDPDPRetentionSweepRespectsLegalHold(t *testing.T) {
	f := newDPDPSweepFixture(t, "dpdp-hold@example.com")
	f.setDPDP(t, 1095, 1095)
	f.setRetention(t, 1, 1, true)
	f.at(1500)
	del, held := f.plan(t)
	if len(del) != 0 || len(held) != 2 || !strings.Contains(held["dataset"], "excluded: legal hold") || !strings.Contains(held["bundle"], "DPDP policy") {
		t.Fatalf("held plan delete %v held %v", del, held)
	}
	run := f.sweep(t)
	if run.Deleted["bundles"] != 0 || run.Deleted["datasets"] != 0 || len(run.Held) != 1 || run.Held[0] != f.org {
		t.Fatalf("held sweep %+v", run)
	}
	if ds, b := f.exists(t); !ds || !b {
		t.Fatalf("legal hold: dataset kept=%v, bundle kept=%v", ds, b)
	}
	// lifting the hold makes the same records due
	f.setRetention(t, 1, 1, false)
	if del, _ := f.plan(t); len(del) != 2 {
		t.Fatalf("after hold lifted, plan %v", del)
	}
}
