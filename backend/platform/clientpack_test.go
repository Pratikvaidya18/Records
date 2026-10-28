//go:build clientpack

package platform

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/workforce"
)

// TestClientPack runs Abhitech's September 2025 salary file through the
// compliance engine, stores the advisory and the applicable-register list,
// and reads the stored PDF back. It is not part of the ordinary test run.
func TestClientPack(t *testing.T) {
	raw, err := os.ReadFile("/tmp/pack/abhitech.json")
	if err != nil {
		t.Fatal(err)
	}
	var in packIn
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	locs := make([]workforce.Location, 0, len(in.Locations))
	for _, l := range in.Locations {
		locs = append(locs, workforce.Location{
			ID: l.ID, OrgID: in.OrgID, Name: l.Name, Address: l.Address,
			State: l.State, City: l.City, Headcount: l.Headcount,
			EstablishmentTypes: l.EstablishmentTypes, AppropriateGovernment: l.AppropriateGovernment,
		})
	}
	emps := make([]workforce.Employee, 0, len(in.Employees))
	for _, e := range in.Employees {
		emps = append(emps, workforce.Employee{
			Code: e.Code, Name: e.Name, FatherOrSpouse: e.Father, Gender: e.Gender,
			DOB: e.DOB, DOJ: e.DOJ, Designation: e.Designation, Department: e.Department,
			UAN: e.UAN, PFNo: e.PFNo, ESINo: e.ESINo, LocationID: e.LocationID,
		})
	}
	months := make([]workforce.MonthRecord, 0, len(in.Months))
	for _, m := range in.Months {
		months = append(months, workforce.MonthRecord{
			EmployeeCode: m.EmployeeCode, LocationID: m.LocationID, Period: m.Period,
			RateBasis: m.RateBasis, WagePeriodKind: m.WagePeriodKind,
			DaysPayable: m.DaysPayable, DaysWorked: m.DaysWorked,
			WeeklyOffs: m.WeeklyOffs, Holidays: m.Holidays, LeaveDays: m.LeaveDays,
			Earnings: m.Earnings, Rates: m.Rates, Deductions: m.Deductions,
			Employer: m.Employer, Gross: m.Gross, TotalDeduct: m.TotalDeduct, NetPaid: m.NetPaid,
		})
	}
	ds := workforce.Dataset{
		ID: in.DatasetID, OrgID: in.OrgID, Name: in.DatasetName, Origin: "upload",
		Periods: []string{in.Period}, Employees: emps, Months: months,
		SourceHash: in.SourceSHA, CreatedAt: time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC),
	}
	rep := eng.Validate(ds, locs, []string{in.Period}, workforce.TierPlatinum)
	info := map[string]compliance.CheckInfo{}
	for _, c := range compliance.Catalogue {
		info[c.Code] = c
	}
	themes := map[string]*advisoryTheme{}
	mandatory := map[string]int{}
	blocking := 0
	for _, f := range rep.Findings {
		if f.Tier == workforce.TierFree || f.Tier == workforce.TierBasic {
			mandatory[f.Severity]++
			if f.Blocking {
				blocking++
			}
			continue
		}
		th := themes[f.Check]
		if th == nil {
			ci := info[f.Check]
			th = &advisoryTheme{Code: f.Check, Tier: f.Tier, Title: ci.Title, Severity: f.Severity, Remedy: ci.Remedy, Rule: ci.Rule, Employees: []string{}, Examples: []string{}}
			if th.Title == "" {
				th.Title = f.Check
			}
			if th.Remedy == "" {
				th.Remedy = f.Remedy
			}
			themes[f.Check] = th
		}
		th.Count++
		if severityRank(f.Severity) < severityRank(th.Severity) {
			th.Severity = f.Severity
		}
		if f.Employee != "" && !contains(th.Employees, f.Employee) && len(th.Employees) < 12 {
			th.Employees = append(th.Employees, f.Employee)
		}
		if len(th.Examples) < 3 {
			th.Examples = append(th.Examples, f.Message)
		}
	}
	out := &advisoryReport{
		Label: advisoryLabel, Disclaimer: advisoryDisclaimer, Tier: workforce.TierPlatinum,
		Period: in.Period, Regime: eng.Regime(in.Period),
		Dataset:     map[string]any{"id": ds.ID, "name": ds.Name, "origin": ds.Origin, "source_hash": ds.SourceHash},
		GeneratedAt: time.Date(2026, 10, 28, 15, 20, 0, 0, time.FixedZone("IST", 5*3600+30*60)),
		Summary:     map[string]int{}, Themes: []advisoryTheme{}, Unchecked: rep.Unchecked, Parameters: rep.Parameters,
		ExpertState: "Not reviewed by an expert.",
		Mandatory:   map[string]any{"by_severity": mandatory, "blocking": blocking},
	}
	for _, l := range locs {
		out.Locations = append(out.Locations, l.Name)
	}
	for _, th := range themes {
		sort.Strings(th.Employees)
		out.Themes = append(out.Themes, *th)
		out.Summary[th.Tier]++
		out.Summary["findings"] += th.Count
	}
	sort.SliceStable(out.Themes, func(i, j int) bool {
		a, b := out.Themes[i], out.Themes[j]
		if severityRank(a.Severity) != severityRank(b.Severity) {
			return severityRank(a.Severity) < severityRank(b.Severity)
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Code < b.Code
	})
	rs := eng.Restructure(ds, in.Period)
	out.Restructure = &rs
	out.Assumptions = []string{
		"Scope: Abhitech Energycon Ltd., wage period September 2025, the eight locations in the salary file.",
		"Facts are the September 2025 salary register as supplied. Blanks are not treated as zero.",
		"Offices and branches are treated as a commercial establishment. No factory licence was in the file, so factory registers are not treated as applicable.",
		"Appropriate government on the onboarding sheet is the State government.",
		"The North office has no state in the file, so state registers are not resolved for it.",
		"This report is advisory and is not legal advice.",
	}
	htmlDoc, pages, err := advisoryHTML(out, in.OrgName)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("/tmp/pack/out", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("/tmp/pack/out/advisory.html", htmlDoc, 0o644); err != nil {
		t.Fatal(err)
	}
	apps := eng.Resolve(lib, locs, workforce.BundleRequest{DatasetID: ds.ID, PeriodFrom: in.Period, PeriodTo: in.Period})
	type appRow struct {
		Location, Format, State, Title, Kind, Form string
	}
	var applicable []appRow
	byLoc := map[string]int{}
	for _, a := range apps {
		if a.State != "applicable" {
			continue
		}
		ent, ok := lib.Get(a.FormatID)
		if !ok {
			continue
		}
		name := a.LocationID
		for _, l := range locs {
			if l.ID == a.LocationID {
				name = l.Name
			}
		}
		applicable = append(applicable, appRow{name, a.FormatID, ent.State, ent.Title, ent.Kind, ent.FormCode})
		byLoc[name]++
	}
	sum, _ := json.MarshalIndent(map[string]any{
		"employees": len(emps), "months": len(months), "findings": len(rep.Findings),
		"blocking": blocking, "mandatory": mandatory, "themes": len(out.Themes),
		"advisory_pages": pages, "applicable": len(applicable), "by_location": byLoc,
		"regime": out.Regime, "unchecked": len(rep.Unchecked),
	}, "", "  ")
	if err := os.WriteFile("/tmp/pack/out/summary.json", sum, 0o644); err != nil {
		t.Fatal(err)
	}
	thJSON, _ := json.Marshal(out.Themes)
	os.WriteFile("/tmp/pack/out/themes.json", thJSON, 0o644)
	appJSON, _ := json.Marshal(applicable)
	os.WriteFile("/tmp/pack/out/applicable.json", appJSON, 0o644)
	// A short wage-register extract per location, for the PDF the screen can reopen.
	type wageRow struct {
		Location, Code, Name, Basic, Gross, PF, ESI, PT, Net string
	}
	names := map[string]string{}
	for _, e := range emps {
		names[e.Code] = e.Name
	}
	locName := map[string]string{}
	for _, l := range locs {
		locName[l.ID] = l.Name
	}
	var wages []wageRow
	for _, m := range months {
		wages = append(wages, wageRow{
			Location: locName[m.LocationID], Code: m.EmployeeCode, Name: names[m.EmployeeCode],
			Basic: m.Earnings["basic"], Gross: m.Gross, PF: m.Deductions["pf"],
			ESI: m.Deductions["esi"], PT: m.Deductions["pt"], Net: m.NetPaid,
		})
	}
	wJSON, _ := json.Marshal(wages)
	os.WriteFile("/tmp/pack/out/wages.json", wJSON, 0o644)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://pgtest@127.0.0.1:5432/postgres?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ddl := `
CREATE SCHEMA IF NOT EXISTS records;
CREATE TABLE IF NOT EXISTS records.tenant (id text PRIMARY KEY, name text, kind text);
CREATE TABLE IF NOT EXISTS records.location (
  id text PRIMARY KEY, tenant_id text, name text, state text, city text,
  establishment text, appropriate_government text, headcount int);
CREATE TABLE IF NOT EXISTS records.dataset (
  id text PRIMARY KEY, tenant_id text, name text, period text, origin text, source_sha256 text, employees int);
CREATE TABLE IF NOT EXISTS records.employee (
  tenant_id text, dataset_id text, code text, name text, location_id text, designation text);
CREATE TABLE IF NOT EXISTS records.month_fact (
  tenant_id text, dataset_id text, employee_code text, location_id text, period text, gross text, net_paid text);
CREATE TABLE IF NOT EXISTS records.validation_finding (
  tenant_id text, dataset_id text, check_code text, severity text, tier text, blocking bool, message text);
CREATE TABLE IF NOT EXISTS records.advisory_letter (
  tenant_id text, id text PRIMARY KEY, period text, pages int, file_sha256 text, pdf bytea);
CREATE TABLE IF NOT EXISTS records.register_output (
  tenant_id text, id text PRIMARY KEY, location_name text, period text, title text, file_sha256 text, pdf bytea);
CREATE TABLE IF NOT EXISTS records.applicability (
  tenant_id text, location_name text, format_id text, kind text, form_code text, title text);
CREATE TABLE IF NOT EXISTS records.onboarding_client (
  source text, name text, industry text, appropriate_government text);
`
	if _, err := pool.Exec(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE records.validation_finding, records.employee, records.month_fact, records.applicability, records.onboarding_client, records.advisory_letter, records.register_output, records.dataset, records.location, records.tenant`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.tenant VALUES ($1,$2,'company')`, in.OrgID, in.OrgName); err != nil {
		t.Fatal(err)
	}
	for _, l := range locs {
		if _, err := pool.Exec(ctx, `INSERT INTO records.location VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			l.ID, in.OrgID, l.Name, l.State, l.City, "commercial", l.AppropriateGovernment, l.Headcount); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.dataset VALUES ($1,$2,$3,$4,'upload',$5,$6)`,
		ds.ID, in.OrgID, ds.Name, in.Period, in.SourceSHA, len(emps)); err != nil {
		t.Fatal(err)
	}
	for _, e := range emps {
		if _, err := pool.Exec(ctx, `INSERT INTO records.employee VALUES ($1,$2,$3,$4,$5,$6)`,
			in.OrgID, ds.ID, e.Code, e.Name, e.LocationID, e.Designation); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range months {
		if _, err := pool.Exec(ctx, `INSERT INTO records.month_fact VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			in.OrgID, ds.ID, m.EmployeeCode, m.LocationID, m.Period, m.Gross, m.NetPaid); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range rep.Findings {
		if _, err := pool.Exec(ctx, `INSERT INTO records.validation_finding VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			in.OrgID, ds.ID, f.Check, f.Severity, f.Tier, f.Blocking, trunc(f.Message, 400)); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range applicable {
		if _, err := pool.Exec(ctx, `INSERT INTO records.applicability VALUES ($1,$2,$3,$4,$5,$6)`,
			in.OrgID, a.Location, a.Format, a.Kind, a.Form, a.Title); err != nil {
			t.Fatal(err)
		}
	}
	rosterRaw, err := os.ReadFile("/tmp/pack/roster.json")
	if err != nil {
		t.Fatal(err)
	}
	var roster2 []struct {
		Source                string `json:"source"`
		Name                  string `json:"name"`
		Industry              string `json:"industry"`
		AppropriateGovernment string `json:"appropriate_government"`
	}
	if err := json.Unmarshal(rosterRaw, &roster2); err != nil {
		t.Fatal(err)
	}
	for _, r := range roster2 {
		if _, err := pool.Exec(ctx, `INSERT INTO records.onboarding_client VALUES ($1,$2,$3,$4)`,
			r.Source, r.Name, r.Industry, r.AppropriateGovernment); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("stored findings %d applicable %d advisory pages %d", len(rep.Findings), len(applicable), pages)
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

type packIn struct {
	OrgID       string `json:"org_id"`
	OrgName     string `json:"org_name"`
	DatasetID   string `json:"dataset_id"`
	DatasetName string `json:"dataset_name"`
	Period      string `json:"period"`
	SourceSHA   string `json:"source_sha256"`
	Locations []struct {
		ID                     string   `json:"id"`
		Name                   string   `json:"name"`
		Address                string   `json:"address"`
		State                  string   `json:"state"`
		City                   string   `json:"city"`
		AppropriateGovernment  string   `json:"appropriate_government"`
		Headcount              int      `json:"headcount"`
		EstablishmentTypes     []string `json:"establishment_types"`
	}
	Employees []struct {
		Code         string `json:"code"`
		Name         string `json:"name"`
		Father       string `json:"father_or_spouse"`
		Gender       string `json:"gender"`
		DOB          string `json:"dob"`
		DOJ          string `json:"doj"`
		Designation  string `json:"designation"`
		Department   string `json:"department"`
		UAN          string `json:"uan"`
		PFNo         string `json:"pf_no"`
		ESINo        string `json:"esi_no"`
		LocationID   string `json:"location_id"`
	}
	Months []struct {
		EmployeeCode   string            `json:"employee_code"`
		LocationID     string            `json:"location_id"`
		Period         string            `json:"period"`
		RateBasis      string            `json:"rate_basis"`
		WagePeriodKind string            `json:"wage_period_kind"`
		DaysPayable    string            `json:"days_payable"`
		DaysWorked     string            `json:"days_worked"`
		WeeklyOffs     string            `json:"weekly_offs"`
		Holidays       string            `json:"holidays"`
		Gross          string            `json:"gross"`
		TotalDeduct    string            `json:"total_deductions"`
		NetPaid        string            `json:"net_paid"`
		LeaveDays      map[string]string `json:"leave_days"`
		Earnings       map[string]string `json:"earnings"`
		Rates          map[string]string `json:"rates"`
		Deductions     map[string]string `json:"deductions"`
		Employer       map[string]string `json:"employer"`
	}
}
