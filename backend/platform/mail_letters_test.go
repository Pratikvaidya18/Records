// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"strings"
	"testing"
)

func TestSMTPFromSplitsDisplayName(t *testing.T) {
	env, header := smtpFrom("notification@complymgmt.ai", "Records Notification")
	if env != "notification@complymgmt.ai" || header != `"Records Notification" <notification@complymgmt.ai>` {
		t.Fatalf("named from %q %q", env, header)
	}
	env, header = smtpFrom("Records Notification <notification@complymgmt.ai>", "")
	if env != "notification@complymgmt.ai" || !strings.Contains(header, "Records Notification") {
		t.Fatalf("angle from %q %q", env, header)
	}
	if env, _ := smtpFrom("not an address", ""); env != "" {
		t.Fatal("rejected a display name with no mailbox")
	}
}

func TestLettersAreEditablePerOrg(t *testing.T) {
	e := newEnv(t)
	admin := e.client().mustRegister("letters@example.com")
	list := admin.do("GET", "/alerts/templates", nil)
	if list.Status != 200 {
		t.Fatalf("list %d %s", list.Status, list.Body)
	}
	items := list.json(t)["items"].([]any)
	var welcome bool
	for _, raw := range items {
		row := raw.(map[string]any)
		if row["id"] == "email_welcome_v1" && row["editable"] == true {
			welcome = true
		}
		if row["id"] == "whatsapp_preview_v1" && row["editable"] == true {
			t.Fatal("whatsapp wording must stay fixed")
		}
	}
	if !welcome {
		t.Fatal("welcome letter missing")
	}
	bad := admin.do("PUT", "/alerts/templates/email_welcome_v1", map[string]any{"subject": "Hi {{salary}}", "body": "x"})
	if bad.Status != 422 {
		t.Fatalf("unknown placeholder %d %s", bad.Status, bad.Body)
	}
	ok := admin.do("PUT", "/alerts/templates/email_welcome_v1", map[string]any{"subject": "Hello {{name}}", "body": "Org {{org}}\n{{link}}\n"})
	if ok.Status != 200 || ok.json(t)["overridden"] != true {
		t.Fatalf("save %d %s", ok.Status, ok.Body)
	}
	again := admin.do("GET", "/alerts/templates", nil).json(t)["items"].([]any)
	for _, raw := range again {
		row := raw.(map[string]any)
		if row["id"] == "email_welcome_v1" && row["subject"] != "Hello {{name}}" {
			t.Fatalf("override not stored: %v", row["subject"])
		}
	}
	reset := admin.do("PUT", "/alerts/templates/email_welcome_v1", map[string]any{"subject": "", "body": ""})
	if reset.Status != 200 || reset.json(t)["overridden"] == true {
		t.Fatalf("reset %d %s", reset.Status, reset.Body)
	}
}

func TestConsultantCanBeGrantedClientAccess(t *testing.T) {
	e := newEnv(t)
	company := e.client().mustRegister("clientco@example.com")
	cons := e.client()
	r := cons.do("POST", "/auth/register", map[string]any{"consent": true, "notice_version": PrivacyNoticeVersion, "name": "Sales", "email": "sales.letters@example.com", "password": "correct horse battery", "org_name": "Karma sales test", "org_kind": "consultant"})
	if r.Status != 201 {
		t.Fatalf("consultant %d %s", r.Status, r.Body)
	}
	cons.csrf = r.json(t)["csrf"].(string)
	cons.org = r.json(t)["org"].(map[string]any)["id"].(string)
	me := cons.do("GET", "/me", nil).json(t)
	caps, _ := me["capabilities"].([]any)
	var access bool
	for _, c := range caps {
		if c == "support.access" {
			access = true
		}
	}
	if !access {
		t.Fatalf("consultant admin missing support.access: %v", me["capabilities"])
	}
	grant := company.do("POST", "/support/grants", map[string]any{"grantee_org_id": cons.org, "scope": "read", "hours": 4, "reason": "Consultant follows this client"})
	if grant.Status != 201 {
		t.Fatalf("grant %d %s", grant.Status, grant.Body)
	}
	opened := cons.acting("GET", "/locations", company.org, nil)
	if opened.Status != 200 {
		t.Fatalf("acting %d %s", opened.Status, opened.Body)
	}
}

func TestMailHTMLUsesTheLogoAndEscapes(t *testing.T) {
	page := mailHTML("Hello <b>Asha</b>\n\nOpen https://staging.karmamgmt.in/records now.")
	if !strings.Contains(page, "cid:"+mailLogoCID) || !strings.Contains(page, "alt=\"ComplyMgmt.ai\"") || !strings.Contains(page, "Open in Records") {
		t.Fatal("branded shell missing")
	}
	esc := "&" + "lt;b" + "&" + "gt;Asha"
	if strings.Contains(page, "<b>Asha</b>") || !strings.Contains(page, esc) {
		t.Fatal("letter text was not escaped")
	}
	raw := mailCompose(`"Records Notification" <notification@complymgmt.ai>`, "a@b.c", "Welcome", "Hello\n\nhttps://staging.karmamgmt.in/records", "eml_test")
	if !strings.Contains(raw, "multipart/related") || !strings.Contains(raw, "image/png") || len(mailLogoPNG) < 1000 {
		t.Fatal("logo was not attached")
	}
}
