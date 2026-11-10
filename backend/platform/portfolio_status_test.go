package platform

import (
	"testing"

	"interim-registers/workforce"
)

func pfRows(t *testing.T, c *client, q string) (map[string]any, []map[string]any) {
	t.Helper()
	r := c.do("GET", "/portfolio/status"+q, nil)
	if r.Status != 200 {
		t.Fatalf("portfolio status %s: %d %s", q, r.Status, r.Body)
	}
	m := r.json(t)
	var out []map[string]any
	for _, it := range m["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return m, out
}

func TestPortfolioStatusAcrossClients(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	prep := e.login(ConsultantDemoPersonas[1].Email, DemoPassword)

	m, rows := pfRows(t, adm, "?from=2026-07&to=2026-09")
	if len(rows) != 15 || m["totals"].(map[string]any)["clients"].(float64) != 3 {
		t.Fatalf("rows %d totals %v", len(rows), m["totals"])
	}
	// before any run: data received, registers due on day 10 of the next month
	var textiles string
	for _, x := range rows {
		if x["client_name"] == "Synthetic Textiles Pvt Ltd" {
			textiles = x["client_id"].(string)
			if x["period"] == "2026-09" && (x["stage"] != "data_received" || x["next_due"] != "2026-10-10" || x["overdue_count"].(float64) != 1) {
				t.Fatalf("textiles september %v", x)
			}
		}
		if x["client_name"] == "Synthetic Software Services LLP" && x["stage"] != "awaiting_data" {
			t.Fatalf("no data yet %v", x)
		}
	}

	// a run with blanks, chased with a due date already past
	orgMustStatus(t, adm.do("PUT", "/me/context", map[string]any{"entity_id": textiles}), 200, "choose client")
	ds := adm.do("GET", "/datasets", nil).json(t)["datasets"].([]any)[0].(map[string]any)["id"].(string)
	// the fake library has no format for these states, so the finished run is stored directly
	var locIDs []string
	for _, x := range rows {
		if x["client_id"] == textiles && x["period"] == "2026-08" {
			locIDs = append(locIDs, x["location_id"].(string))
		}
	}
	b := Bundle{ID: newID("bun_"), OrgID: adm.org, Status: "done", Done: len(locIDs), Total: len(locIDs), CreatedAt: e.srv.now(),
		Request: workforce.BundleRequest{DatasetID: ds, PeriodFrom: "2026-08", PeriodTo: "2026-08", LocationIDs: locIDs}}
	for i, l := range locIDs {
		b.Items = append(b.Items, BundleItem{N: i + 1, FormatID: "fmt_test", LocationID: l, Period: "2026-08", Status: "done", MissingCount: 2,
			MissingByBinding: map[string]int{"emp.blood_group": 2}})
	}
	if err := e.srv.repo.PutBundle(b); err != nil {
		t.Fatal(err)
	}
	bid := b.ID
	ch := adm.do("POST", "/bundles/"+bid+"/chases", map[string]any{"due_date": "2026-10-15", "to_name": "Synthetic Contact"})
	if ch.Status != 201 {
		t.Fatalf("chase %d %s", ch.Status, ch.Body)
	}

	_, rows = pfRows(t, adm, "?from=2026-07&to=2026-09&sort=missing&order=desc")
	top := rows[0]
	if top["client_id"] != textiles || top["period"] != "2026-08" || top["stage"] != "missing_info" || top["missing_count"].(float64) == 0 ||
		top["last_chased_at"] == nil || top["chase_count"].(float64) != 1 || top["bundle_id"] != bid || top["next_due"] != "2026-09-10" {
		t.Fatalf("missing first %v", top)
	}
	// the chase due date counts as overdue too (registers 2026-09-10 and chase 2026-10-15)
	if top["overdue_count"].(float64) != 2 || top["link"] != "/records/workspace/runs/"+bid+"/requests" {
		t.Fatalf("overdue %v", top)
	}

	// filters
	_, rows = pfRows(t, adm, "?from=2026-07&to=2026-09&stage=missing_info")
	if len(rows) != 2 {
		t.Fatalf("stage filter %d", len(rows))
	}
	_, rows = pfRows(t, adm, "?period=2026-08&q=tiruppur")
	if len(rows) != 1 || rows[0]["location_name"] != "Tiruppur knitting unit" {
		t.Fatalf("text filter %v", rows)
	}
	_, rows = pfRows(t, adm, "?from=2026-07&to=2026-09&missing_only=1&client_id="+textiles)
	for _, x := range rows {
		if x["client_id"] != textiles || (x["stage"] != "missing_info" && x["stage"] != "awaiting_data") {
			t.Fatalf("missing only %v", x)
		}
	}
	m, rows = pfRows(t, adm, "?from=2026-07&to=2026-09&limit=4")
	if len(rows) != 4 || m["next_offset"].(float64) != 4 || m["total"].(float64) != 15 {
		t.Fatalf("paging %v", m["next_offset"])
	}
	_, rows = pfRows(t, adm, "?from=2026-07&to=2026-09&sort=next_due")
	for i := 1; i < len(rows); i++ {
		if a, b := rows[i-1]["next_due"].(string), rows[i]["next_due"].(string); a > b {
			t.Fatalf("next_due sort %s > %s", a, b)
		}
	}
	if r := adm.do("GET", "/portfolio/status?period=08-2026", nil); r.Status != 400 {
		t.Fatalf("bad period %d", r.Status)
	}
	if r := adm.do("GET", "/portfolio/status?from=2025-01&to=2026-09", nil); r.Status != 400 {
		t.Fatalf("too many months %d", r.Status)
	}

	// scope: the preparer sees only the client their engagement names
	m, rows = pfRows(t, prep, "?from=2026-07&to=2026-09")
	for _, x := range rows {
		if x["client_id"] != textiles {
			t.Fatalf("preparer sees %v", x["client_name"])
		}
	}
	if len(rows) != 6 || len(m["clients"].([]any)) != 1 {
		t.Fatalf("preparer rows %d", len(rows))
	}
	// a company org has no client portfolio
	co := e.client().mustRegister("co-status@example.com")
	if r := co.do("GET", "/portfolio/status", nil); r.Status != 403 {
		t.Fatalf("company org %d %s", r.Status, r.Body)
	}
}
