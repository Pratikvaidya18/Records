// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

func TestConsultantChasersStayQueued(t *testing.T) {
	e := newEnv(t)
	adm := e.client().registerKind("chase.synthetic@example.test", "consultant")
	created := orgMustStatus(t, adm.do("POST", "/clients", map[string]any{
		"name": "Synthetic Loom Pvt Ltd", "code": "LOOM01", "legal_form": "private_limited", "state": "Tamil Nadu",
		"engagement": map[string]any{
			"start_date": "2025-04-01", "services": []string{"registers"},
			"client_contacts": []map[string]string{{"name": "Synthetic HR", "email": "hr@loom.example", "phone": "+91 90000 00001"}},
		},
	}), 201, "create client")
	id := created["client"].(map[string]any)["id"].(string)
	orgMustStatus(t, adm.do("PUT", "/me/context", map[string]any{"entity_id": id, "period": "2026-09"}), 200, "choose client")
	loc := orgMustStatus(t, adm.do("POST", "/locations", map[string]any{
		"name": "Tiruppur unit (synthetic)", "state": "Tamil Nadu", "city": "Tiruppur", "establishment_types": []string{"factory"},
	}), 201, "location")
	locID := loc["id"].(string)

	desk := orgMustStatus(t, adm.do("GET", "/clients/desk?period=2025-09", nil), 200, "desk")
	if desk["delivery_note"] != deliveryQueued {
		t.Fatalf("delivery note %v", desk["delivery_note"])
	}
	if desk["suggested_period"] != "" {
		t.Fatalf("no payroll yet, suggested %v", desk["suggested_period"])
	}
	open := desk["open"].([]any)
	if len(open) != 1 {
		t.Fatalf("open items %v", open)
	}
	item := open[0].(map[string]any)
	if item["kind"] != "missing_upload" || item["client_id"] != id || item["location_id"] != locID || item["location_name"] != "Tiruppur unit (synthetic)" {
		t.Fatalf("item %v", item)
	}
	if item["days"].(float64) < 300 || !strings.Contains(item["summary"].(string), "September 2025") {
		t.Fatalf("overdue %v", item)
	}

	staff := adm.do("POST", "/clients/chasers", map[string]any{
		"client_id": id, "location_id": locID, "kind": "missing_upload", "period": "2025-09",
		"channel": "email", "to_email": "staff.synthetic@example.test", "subject": "Payroll", "body": "Please upload.",
	})
	if staff.Status != 422 || !strings.Contains(string(staff.Body), "client contact") {
		t.Fatalf("staff recipient %d %s", staff.Status, staff.Body)
	}

	queued := orgMustStatus(t, adm.do("POST", "/clients/chasers", map[string]any{
		"client_id": id, "location_id": locID, "kind": "missing_upload", "period": "2025-09",
		"channel": "email", "to_email": "hr@loom.example", "subject": "September 2025 payroll",
		"body": "Please upload the September 2025 payroll.\nThank you.",
	}), 201, "queue email")
	if queued["status"] != "queued" || queued["delivery"] != deliveryQueued || queued["to_name"] != "Synthetic HR" || queued["to_email"] != "hr@loom.example" {
		t.Fatalf("queued %v", queued)
	}
	wa := orgMustStatus(t, adm.do("POST", "/clients/chasers", map[string]any{
		"client_id": id, "location_id": locID, "kind": "missing_upload", "period": "2025-09",
		"channel": "whatsapp", "to_phone": "919000000001", "subject": "September payroll", "body": "Please upload the file.",
	}), 201, "queue whatsapp")
	if wa["status"] != "queued" || wa["delivery"] != deliveryQueued || wa["to_phone"] != "+91 90000 00001" {
		t.Fatalf("whatsapp %v", wa)
	}

	hist := orgMustStatus(t, adm.do("GET", "/clients/chasers", nil), 200, "history")
	items := hist["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("history %v", items)
	}
	body := string(adm.do("GET", "/clients/chasers", nil).Body)
	if strings.Contains(body, "delivered") || strings.Contains(body, `"status":"sent"`) {
		t.Fatalf("history claims delivery: %s", body)
	}
	for _, raw := range items {
		row := raw.(map[string]any)
		if row["delivery"] != deliveryQueued || row["status"] != "queued" || row["to_name"] != "Synthetic HR" {
			t.Fatalf("history row %v", row)
		}
	}

	orgMustStatus(t, adm.do("POST", "/clients/chasers/snooze", map[string]any{
		"client_id": id, "location_id": locID, "kind": "missing_upload", "period": "2025-09", "until": "2026-10-25",
	}), 201, "snooze")
	again := orgMustStatus(t, adm.do("GET", "/clients/desk?period=2025-09", nil), 200, "after snooze")
	if len(again["open"].([]any)) != 0 {
		t.Fatalf("snoozed item still open %v", again["open"])
	}
	if len(again["snoozed"].([]any)) != 1 || again["history"].([]any) == nil || len(again["history"].([]any)) != 2 {
		t.Fatalf("snooze view %v", again)
	}

	co := e.client().mustRegister("chase-co@example.test")
	// A company role has no client.read, so the desk is refused before the
	// consultant check. A consultant-shaped role on a company org would get
	// 404 not_a_consultant from the handler.
	if r := co.do("GET", "/clients/desk", nil); r.Status != 403 {
		t.Fatalf("company desk %d %s", r.Status, r.Body)
	}
}
