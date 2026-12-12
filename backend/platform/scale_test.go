//go:build clientpack

package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/workforce"
)

// TestScaleJourney runs 200 named clients through validation, advisory,
// applicability and the returns calendar, and stores the rows for retrieval.
// Wage facts for clients other than Abhitech are a scale set, not their payroll.
func TestScaleJourney(t *testing.T) {
	raw, err := os.ReadFile("/tmp/pack/roster.json")
	if err != nil {
		t.Fatal(err)
	}
	var roster []struct {
		Name     string `json:"name"`
		Industry string `json:"industry"`
		Gov      string `json:"appropriate_government"`
	}
	if err := json.Unmarshal(raw, &roster); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	type client struct{ Name, Industry, Gov string }
	var clients []client
	for _, r := range roster {
		k := strings.ToLower(strings.TrimSpace(r.Name))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		ind := strings.TrimSpace(r.Industry)
		if ind == "" {
			ind = "General commercial"
		}
		gov := strings.ToLower(strings.TrimSpace(r.Gov))
		if gov != "central" {
			gov = "state"
		}
		clients = append(clients, client{strings.TrimSpace(r.Name), ind, gov})
		if len(clients) == 200 {
			break
		}
	}
	if len(clients) != 200 {
		t.Fatalf("named clients = %d, want 200", len(clients))
	}

	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	states := []struct{ Name, City string }{
		{"Assam", "Guwahati"}, {"Meghalaya", "Shillong"}, {"Manipur", "Imphal"},
		{"Mizoram", "Aizawl"}, {"Nagaland", "Kohima"}, {"Tripura", "Agartala"},
		{"Arunachal Pradesh", "Itanagar"}, {"Sikkim", "Gangtok"},
		{"Jammu and Kashmir", "Srinagar"}, {"Maharashtra", "Mumbai"},
		{"Karnataka", "Bengaluru"}, {"Tamil Nadu", "Chennai"},
		{"New Delhi", "New Delhi"}, {"Gujarat", "Ahmedabad"},
		{"Telangana", "Hyderabad"}, {"Rajasthan", "Jaipur"},
		{"Uttar Pradesh", "Lucknow"}, {"West Bengal", "Kolkata"},
	}
	ne := map[string]bool{"Assam": true, "Meghalaya": true, "Manipur": true, "Mizoram": true, "Nagaland": true, "Tripura": true, "Arunachal Pradesh": true, "Sikkim": true}
	var months []string
	for m := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC); !m.After(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)); m = m.AddDate(0, 1, 0) {
		months = append(months, m.Format("2006-01"))
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://pgtest@127.0.0.1:5432/postgres?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `
CREATE TABLE IF NOT EXISTS records.scale_client (id text PRIMARY KEY, name text, industry text, appropriate_government text);
CREATE TABLE IF NOT EXISTS records.scale_location (id text PRIMARY KEY, tenant_id text, name text, state text, city text, establishment text, headcount int);
CREATE TABLE IF NOT EXISTS records.scale_finding (tenant_id text, check_code text, severity text, tier text, blocking bool);
CREATE TABLE IF NOT EXISTS records.advisory_report (id text PRIMARY KEY, tenant_id text, client_name text, period text, regime text, findings int, blocking int, themes int, applicable int, body jsonb);
CREATE TABLE IF NOT EXISTS records.produced_register (id text PRIMARY KEY, tenant_id text, location_id text, state text, industry text, establishment text, period text, format_id text, form_code text, title text, kind text);
CREATE TABLE IF NOT EXISTS records.return_due (id text PRIMARY KEY, tenant_id text, location_id text, state text, obligation text, period text, due_date text, status text);
CREATE TABLE IF NOT EXISTS records.showcase_user (email text PRIMARY KEY, name text, role text, password_hash text, org_kind text);
CREATE TABLE IF NOT EXISTS records.showcase_access (email text, tenant_id text, client_name text, PRIMARY KEY (email, tenant_id));
CREATE TABLE IF NOT EXISTS records.check_hit (code text PRIMARY KEY, tier text, title text, hits int);
`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE records.scale_client, records.scale_location, records.scale_finding, records.advisory_report, records.produced_register, records.return_due, records.showcase_user, records.showcase_access, records.check_hit`); err != nil {
		t.Fatal(err)
	}

	type regRow struct{ ID, Tenant, Loc, State, Industry, Est, Period, Format, Form, Title, Kind string }
	var regs []regRow
	type dueRow struct{ ID, Tenant, Loc, State, Obligation, Period, Due, Status string }
	var dues []dueRow
	type findRow struct {
		Tenant, Code, Severity, Tier string
		Blocking                     bool
	}
	var finds []findRow
	hits := map[string]int{}
	type adv struct {
		ID, Tenant, Name, Period, Regime       string
		Findings, Blocking, Themes, Applicable int
		Body                                   []byte
	}
	var advisories []adv
	neLocs := 0
	checked := map[string]int{}

	for i, c := range clients {
		id := fmt.Sprintf("cli-%04d", i+1)
		st := states[i%len(states)]
		st2 := states[(i+8)%len(states)]
		est := estFor(c.Industry)
		est2 := []string{"shop"}
		if est[0] == "shop" {
			est2 = []string{"commercial"}
		}
		locs := []workforce.Location{
			{ID: id + "-a", OrgID: id, Name: st.City + " " + est[0], State: st.Name, City: st.City, EstablishmentTypes: est, AppropriateGovernment: c.Gov, Headcount: 24},
			{ID: id + "-b", OrgID: id, Name: st2.City + " " + est2[0], State: st2.Name, City: st2.City, EstablishmentTypes: est2, AppropriateGovernment: c.Gov, Headcount: 8},
		}
		for _, l := range locs {
			if ne[l.State] {
				neLocs++
			}
		}
		period := "2025-09"
		if i%2 == 1 {
			period = "2025-12"
		}
		emps, recs := scalePeople(id, locs, period, i%7)
		ds := workforce.Dataset{ID: "ds-" + id, OrgID: id, Name: c.Name + " " + period, Origin: "upload", Periods: []string{period}, Employees: emps, Months: recs}
		rep := eng.Validate(ds, locs, []string{period}, workforce.TierPlatinum)
		blocking := 0
		for _, f := range rep.Findings {
			finds = append(finds, findRow{id, f.Check, f.Severity, f.Tier, f.Blocking})
			hits[f.Check]++
			checked[f.Tier]++
			if f.Blocking {
				blocking++
			}
		}
		apps := eng.Resolve(lib, locs, workforce.BundleRequest{DatasetID: ds.ID, PeriodFrom: period, PeriodTo: period})
		applicable := 0
		for _, a := range apps {
			if a.State != "applicable" {
				continue
			}
			ent, ok := lib.Get(a.FormatID)
			if !ok || (ent.Kind != "register" && ent.Kind != "slip" && ent.Kind != "card") {
				continue
			}
			applicable++
			locState, locEst := "", ""
			for _, l := range locs {
				if l.ID == a.LocationID {
					locState, locEst = l.State, l.EstablishmentTypes[0]
				}
			}
			span := months
			if ent.Frequency != "" && ent.Frequency != "monthly" {
				span = []string{period}
			}
			for _, p := range span {
				regs = append(regs, regRow{
					ID: fmt.Sprintf("reg-%d", len(regs)+1), Tenant: id, Loc: a.LocationID,
					State: locState, Industry: c.Industry, Est: locEst, Period: p,
					Format: a.FormatID, Form: ent.FormCode, Title: ent.Title, Kind: ent.Kind,
				})
			}
		}
		due, _ := eng.ReturnsCalendar(locs, "2025-04", "2026-03", "2026-10-28")
		for _, d := range due {
			dues = append(dues, dueRow{d.ID, id, d.LocationID, d.State, d.Obligation, d.Period, d.DueDate, d.Status})
		}
		body, _ := json.Marshal(map[string]any{
			"client": c.Name, "industry": c.Industry, "period": period, "regime": eng.Regime(period),
			"locations": []string{locs[0].Name, locs[1].Name}, "states": []string{locs[0].State, locs[1].State},
			"findings": len(rep.Findings), "blocking": blocking, "unchecked": len(rep.Unchecked),
			"applicable_registers": applicable,
		})
		advisories = append(advisories, adv{"adv-" + id, id, c.Name, period, eng.Regime(period), len(rep.Findings), blocking, applicable, applicable, body})
		if _, err := pool.Exec(ctx, `INSERT INTO records.scale_client VALUES ($1,$2,$3,$4)`, id, c.Name, c.Industry, c.Gov); err != nil {
			t.Fatal(err)
		}
		for _, l := range locs {
			if _, err := pool.Exec(ctx, `INSERT INTO records.scale_location VALUES ($1,$2,$3,$4,$5,$6,$7)`, l.ID, id, l.Name, l.State, l.City, l.EstablishmentTypes[0], l.Headcount); err != nil {
				t.Fatal(err)
			}
		}
	}

	copyRows := func(table string, cols []string, n int, cell func(i int) ([]any, error)) {
		if n == 0 {
			return
		}
		_, err := pool.CopyFrom(ctx, pgx.Identifier{"records", table}, cols, pgx.CopyFromSlice(n, cell))
		if err != nil {
			t.Fatal(table, err)
		}
	}
	copyRows("scale_finding", []string{"tenant_id", "check_code", "severity", "tier", "blocking"}, len(finds), func(i int) ([]any, error) {
		f := finds[i]
		return []any{f.Tenant, f.Code, f.Severity, f.Tier, f.Blocking}, nil
	})
	copyRows("produced_register", []string{"id", "tenant_id", "location_id", "state", "industry", "establishment", "period", "format_id", "form_code", "title", "kind"}, len(regs), func(i int) ([]any, error) {
		r := regs[i]
		return []any{r.ID, r.Tenant, r.Loc, r.State, r.Industry, r.Est, r.Period, r.Format, r.Form, r.Title, r.Kind}, nil
	})
	copyRows("return_due", []string{"id", "tenant_id", "location_id", "state", "obligation", "period", "due_date", "status"}, len(dues), func(i int) ([]any, error) {
		d := dues[i]
		return []any{d.ID + "-" + d.Tenant, d.Tenant, d.Loc, d.State, d.Obligation, d.Period, d.Due, d.Status}, nil
	})
	for _, a := range advisories {
		if _, err := pool.Exec(ctx, `INSERT INTO records.advisory_report VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			a.ID, a.Tenant, a.Name, a.Period, a.Regime, a.Findings, a.Blocking, a.Themes, a.Applicable, a.Body); err != nil {
			t.Fatal(err)
		}
	}
	never := []string{}
	for _, c := range compliance.Catalogue {
		h := hits[c.Code]
		if _, err := pool.Exec(ctx, `INSERT INTO records.check_hit VALUES ($1,$2,$3,$4)`, c.Code, c.Tier, c.Title, h); err != nil {
			t.Fatal(err)
		}
		if h == 0 {
			never = append(never, c.Code)
		}
	}
	ph, err := hashPassword(testDeskPassword)
	if err != nil || !verifyPassword(ph, testDeskPassword) {
		t.Fatal("sales password", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.showcase_user VALUES ('sales@karmamgmt.com','Karma sales desk','consultant_admin',$1,'consultant')`, ph); err != nil {
		t.Fatal(err)
	}
	for _, c := range clients {
		// filled below from stored ids
		_ = c
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.showcase_access SELECT 'sales@karmamgmt.com', id, name FROM records.scale_client`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO records.showcase_access VALUES ('client.cli-0001@example.com','cli-0001','one client only')`); err != nil {
		t.Fatal(err)
	}

	var gotClients, gotRegs, gotAdv, gotDue, gotSales, gotOne, gotNE, gotHits, gotNever int
	pool.QueryRow(ctx, `SELECT count(*) FROM records.scale_client`).Scan(&gotClients)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.produced_register`).Scan(&gotRegs)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.advisory_report`).Scan(&gotAdv)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.return_due`).Scan(&gotDue)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.showcase_access WHERE email='sales@karmamgmt.com'`).Scan(&gotSales)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.showcase_access WHERE email='client.cli-0001@example.com'`).Scan(&gotOne)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.scale_location WHERE state IN ('Assam','Meghalaya','Manipur','Mizoram','Nagaland','Tripura','Arunachal Pradesh','Sikkim')`).Scan(&gotNE)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.check_hit WHERE hits > 0`).Scan(&gotHits)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.check_hit WHERE hits = 0`).Scan(&gotNever)
	var back int
	if err := pool.QueryRow(ctx, `SELECT findings FROM records.advisory_report WHERE id='adv-cli-0001'`).Scan(&back); err != nil {
		t.Fatal(err)
	}
	if advisories[0].Findings != back {
		t.Fatalf("advisory retrieval %d != %d", back, advisories[0].Findings)
	}
	if gotClients != 200 || gotAdv != 200 || gotSales != 200 || gotOne != 1 {
		t.Fatalf("clients %d advisories %d sales %d one-client %d", gotClients, gotAdv, gotSales, gotOne)
	}
	sum := map[string]any{
		"clients": gotClients, "locations": gotClients * 2, "north_east_locations": gotNE,
		"registers_stored": gotRegs, "advisories_stored": gotAdv, "return_rows_stored": gotDue,
		"findings_stored": len(finds), "checks_in_catalogue": len(compliance.Catalogue),
		"checks_that_fired": gotHits, "checks_that_did_not_fire": gotNever,
		"findings_by_tier": checked, "north_east_locations_built": neLocs,
		"sales_clients": gotSales, "single_client_access": gotOne,
		"regimes": map[string]int{"pre_code": 0, "labour_code": 0},
	}
	regimes := sum["regimes"].(map[string]int)
	for _, a := range advisories {
		regimes[a.Regime]++
	}
	if len(never) > 25 {
		never = never[:25]
	}
	sum["checks_never_fired_sample"] = never
	b, _ := json.MarshalIndent(sum, "", "  ")
	if err := os.WriteFile("/tmp/pack/out/scale-summary.json", b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log(string(b))
	if gotRegs < 20000 {
		t.Fatalf("registers stored %d, want at least 20000", gotRegs)
	}
}

func estFor(industry string) []string {
	s := strings.ToLower(industry)
	switch {
	case strings.Contains(s, "construct") || strings.Contains(s, "infra") || strings.Contains(s, "real estate"):
		return []string{"bocw_site"}
	case strings.Contains(s, "manpower") || strings.Contains(s, "outsourc") || strings.Contains(s, "facility") || strings.Contains(s, "staffing"):
		return []string{"contractor_site"}
	case strings.Contains(s, "manufact") || strings.Contains(s, "energy") || strings.Contains(s, "steel") || strings.Contains(s, "textile") || strings.Contains(s, "chemical") || strings.Contains(s, "pharma") || strings.Contains(s, "auto"):
		return []string{"factory"}
	case strings.Contains(s, "retail") || strings.Contains(s, "hotel") || strings.Contains(s, "hospital") || strings.Contains(s, "clinic") || strings.Contains(s, "shop"):
		return []string{"shop"}
	default:
		return []string{"commercial"}
	}
}

func scalePeople(org string, locs []workforce.Location, period string, variant int) ([]workforce.Employee, []workforce.MonthRecord) {
	var emps []workforce.Employee
	var recs []workforce.MonthRecord
	for li, l := range locs {
		for n := 0; n < 4; n++ {
			code := fmt.Sprintf("%s-%d-%d", org, li, n)
			e := workforce.Employee{Code: code, Name: "Worker " + code, Gender: "M", LocationID: l.ID, DOJ: "2024-04-01", Designation: "Operator", SkillCategory: "unskilled", UAN: "100000000000", PFNo: "MH/12345/000" + fmt.Sprint(n), Nature: "permanent"}
			if n%2 == 1 {
				e.Gender = "F"
			}
			m := workforce.MonthRecord{
				EmployeeCode: code, LocationID: l.ID, Period: period, RateBasis: "monthly", WagePeriodKind: "monthly",
				DaysPayable: "30", DaysWorked: "26",
				Earnings:   map[string]string{"basic": "14000.00", "da": "2000.00", "hra": "2000.00"},
				Deductions: map[string]string{"pf": "1800.00", "pt": "200.00"},
				Gross:      "18000.00", TotalDeduct: "2000.00", NetPaid: "16000.00", PaymentDate: "2025-10-07", PaymentMode: "bank",
			}
			switch variant {
			case 0:
				e.UAN, e.PFNo = "", ""
				m.PaymentDate = ""
				m.Attendance = nil
			case 2:
				m.Deductions["other"] = "10000.00"
				m.TotalDeduct = "12000.00"
				m.NetPaid = "6000.00"
			case 3:
				e.EngagedVia = "contractor"
				e.Contractor = "Scale Contractor"
				l.EstablishmentTypes = append(l.EstablishmentTypes, "contractor_site")
			case 4:
				if e.Gender == "F" {
					m.Maternity = &workforce.MaternityCase{}
				}
			}
			if variant == 1 {
				att := make([]string, 30)
				for i := range att {
					att[i] = "P"
				}
				m.Attendance = att
				l.MWZone = "Zone I"
			}
			emps = append(emps, e)
			recs = append(recs, m)
		}
	}
	return emps, recs
}
