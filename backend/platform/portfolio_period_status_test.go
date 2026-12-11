package platform

import (
	"testing"
)

// Staging spot-check t39 (items 1 and 2): the portfolio gets, per client and
// for the chosen month, the dataset that covers the month, that month's
// pack, the mapping status (an uploaded file not yet converted) and the
// latest check results, so the stage means what the journey screens mean.

func periodStatusByName(t *testing.T, r resp) map[string]map[string]any {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("GET /clients %d %s", r.Status, r.Body)
	}
	out := map[string]map[string]any{}
	for _, x := range orgTestItems(t, r) {
		name := x["client"].(map[string]any)["name"].(string)
		ps, ok := x["period_status"].(map[string]any)
		if !ok {
			t.Fatalf("%s: no period_status in %v", name, x)
		}
		out[name] = ps
	}
	return out
}

const stxName, srlName = "Synthetic Textiles Pvt Ltd", "Synthetic Retail Ltd"

func TestPortfolioPeriodStatusMonthDatasetAndPack(t *testing.T) {
	e, textiles, _ := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)

	if r := adm.do("GET", "/clients?period=2026-13", nil); r.Status != 400 {
		t.Errorf("invalid period: %d %s", r.Status, r.Body)
	}
	// E2E e683c0d item 5: without a month each client is judged on its own
	// latest month (the newest month in its data or packs), not on the
	// client-wide totals that showed "Review the missing facts".
	for _, x := range orgTestItems(t, adm.do("GET", "/clients", nil)) {
		ps, ok := x["period_status"].(map[string]any)
		st, _ := x["stats"].(map[string]any)
		if n, _ := st["employees"].(float64); n == 0 && st["last_bundle"] == nil {
			// No data and no pack: no month to judge, no period_status.
			if ok {
				t.Errorf("period_status for a client without data: %v", ps)
			}
			continue
		}
		if !ok {
			t.Errorf("no period_status for the latest month: %v", x)
			continue
		}
		ds, _ := ps["dataset"].(map[string]any)
		p, _ := ps["period"].(string)
		if ds == nil || !validPeriod(p) {
			t.Errorf("latest-month status %v", ps)
			continue
		}
		latest := ""
		for _, q := range ds["periods"].([]any) {
			if q.(string) > latest {
				latest = q.(string)
			}
		}
		if p != latest {
			t.Errorf("period %s, want the latest month %s", p, latest)
		}
	}

	sep := periodStatusByName(t, adm.do("GET", "/clients?period=2026-09", nil))
	for _, n := range []string{stxName, srlName} {
		ps := sep[n]
		if ps["period"] != "2026-09" {
			t.Errorf("%s period %v", n, ps["period"])
		}
		ds, _ := ps["dataset"].(map[string]any)
		if ds == nil || ds["id"] == "" {
			t.Errorf("%s: no dataset for 2026-09: %v", n, ps)
		}
		if m := ps["mapping"].(map[string]any); m["status"] != "complete" {
			t.Errorf("%s mapping %v, want complete (the month's data is in)", n, m)
		}
		if ps["validation"] != nil {
			t.Errorf("%s: checks reported before any ran: %v", n, ps["validation"])
		}
	}
	far := periodStatusByName(t, adm.do("GET", "/clients?period=2031-01", nil))
	for _, n := range []string{stxName, srlName} {
		ps := far[n]
		if ps["dataset"] != nil || ps["bundle"] != nil || ps["validation"] != nil {
			t.Errorf("%s 2031-01: borrowed another month: %v", n, ps)
		}
		if m := ps["mapping"].(map[string]any); m["status"] != "none" {
			t.Errorf("%s 2031-01 mapping %v, want none", n, m)
		}
	}

	// A pack for Sep belongs to Sep only.
	dsID := sep[stxName]["dataset"].(map[string]any)["id"].(string)
	b := adm.doTab(textiles, "POST", "/bundles", map[string]any{"dataset_id": dsID, "period_from": "2026-09", "period_to": "2026-09"})
	if b.Status != 202 {
		t.Fatalf("produce %d %s", b.Status, b.Body)
	}
	bid, _ := b.json(t)["id"].(string)
	if bid == "" {
		if bb, ok := b.json(t)["bundle"].(map[string]any); ok {
			bid, _ = bb["id"].(string)
		}
	}
	sep = periodStatusByName(t, adm.do("GET", "/clients?period=2026-09", nil))
	pb, _ := sep[stxName]["bundle"].(map[string]any)
	if pb == nil || (bid != "" && pb["id"] != bid) {
		t.Errorf("Sep pack %v, want %s", pb, bid)
	}
	if sep[srlName]["bundle"] != nil {
		t.Errorf("Retail shows Textiles' pack: %v", sep[srlName]["bundle"])
	}
	aug := periodStatusByName(t, adm.do("GET", "/clients?period=2026-08", nil))
	if aug[stxName]["bundle"] != nil {
		t.Errorf("Aug shows the Sep pack: %v", aug[stxName]["bundle"])
	}
}

func TestPortfolioPeriodStatusChecksAndReview(t *testing.T) {
	e, textiles, _ := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	sep := periodStatusByName(t, adm.do("GET", "/clients?period=2026-09", nil))
	dsID := sep[stxName]["dataset"].(map[string]any)["id"].(string)

	v := adm.doTab(textiles, "POST", "/validations", map[string]any{"dataset_id": dsID, "periods": []string{"2026-09"}})
	if v.Status != 200 {
		t.Fatalf("validate %d %s", v.Status, v.Body)
	}
	rep := v.json(t)
	runID, _ := rep["run_id"].(string)
	if runID == "" {
		t.Fatalf("validation response has no run_id")
	}
	blocking := 0
	if fs, ok := rep["findings"].([]any); ok {
		for _, f := range fs {
			if m, _ := f.(map[string]any); m["blocking"] == true {
				blocking++
			}
		}
	}
	sep = periodStatusByName(t, adm.do("GET", "/clients?period=2026-09", nil))
	val, _ := sep[stxName]["validation"].(map[string]any)
	if val == nil || val["ran"] != true || int(val["blocking"].(float64)) != blocking {
		t.Fatalf("Textiles checks %v, want ran with %d blocking", val, blocking)
	}
	if (blocking == 0) != (val["reviewed"] == true) {
		t.Errorf("reviewed %v with %d blocking", val["reviewed"], blocking)
	}
	if sep[srlName]["validation"] != nil {
		t.Errorf("Retail shows Textiles' checks: %v", sep[srlName]["validation"])
	}
	// The checks were for Sep; Aug has none.
	if aug := periodStatusByName(t, adm.do("GET", "/clients?period=2026-08", nil)); aug[stxName]["validation"] != nil {
		t.Errorf("Aug shows Sep checks: %v", aug[stxName]["validation"])
	}
	// Marking the failures reviewed is kept for the portfolio.
	if r := adm.doTab(textiles, "POST", "/validations/"+runID+"/reviewed", nil); r.Status != 200 {
		t.Fatalf("mark reviewed %d %s", r.Status, r.Body)
	}
	sep = periodStatusByName(t, adm.do("GET", "/clients?period=2026-09", nil))
	if val, _ := sep[stxName]["validation"].(map[string]any); val == nil || val["reviewed"] != true {
		t.Errorf("after review: %v", val)
	}
	if r := adm.doTab(textiles, "POST", "/validations/vrun_nope/reviewed", nil); r.Status != 404 {
		t.Errorf("unknown run: %d", r.Status)
	}
}

func TestPortfolioPeriodStatusMappingIncomplete(t *testing.T) {
	e, _, retail := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	body, ct := bMultipartFile("client.csv", []byte(clientCSV), nil)
	up := adm.raw("POST", "/mapping/uploads", body, ct, map[string]string{"X-CSRF-Token": adm.csrf, clientHeader: retail})
	if up.Status != 201 {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	nov := periodStatusByName(t, adm.do("GET", "/clients?period=2026-11", nil))
	m := nov[srlName]["mapping"].(map[string]any)
	if m["status"] != "incomplete" || m["pending_files"].(float64) != 1 {
		t.Errorf("Retail mapping %v, want incomplete with 1 pending file", m)
	}
	if m := nov[stxName]["mapping"].(map[string]any); m["status"] != "none" {
		t.Errorf("Textiles mapping %v, want none (the file is Retail's)", m)
	}
	// Sep's data is already in, so the month's mapping is complete.
	if m := periodStatusByName(t, adm.do("GET", "/clients?period=2026-09", nil))[srlName]["mapping"].(map[string]any); m["status"] != "complete" {
		t.Errorf("Retail Sep mapping %v, want complete", m)
	}
}
