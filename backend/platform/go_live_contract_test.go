// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestGoLiveSMTPUnsetQueuesMailAndDoesNotDial(t *testing.T) {
	t.Setenv("RECORDS_SMTP_HOST", "")
	t.Setenv("RECORDS_SMTP_PORT", "")
	t.Setenv("RECORDS_SMTP_USERNAME", "")
	t.Setenv("RECORDS_SMTP_PASSWORD", "")
	t.Setenv("RECORDS_SMTP_FROM", "")
	t.Setenv("RECORDS_SMTP_FROM_NAME", "")
	t.Setenv("RECORDS_NOTIFY_LIVE", "")

	n := newSMTPNotifier(os.Getenv)
	if n.Configured() {
		t.Fatal("empty SMTP host was treated as configured")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	id, err := n.Send(ctx, OutboxMessage{Subject: "Welcome"}, "person@example.com")
	if id != "" || err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("empty SMTP host dialled or sent: id=%q err=%v", id, err)
	}

	e := newEnv(t)
	c := e.client().mustRegister("golive-mail@example.com")
	st, err := e.srv.alertsStore(c.org)
	if err != nil {
		t.Fatal(err)
	}
	var found []OutboxMessage
	st.read(func(a *alertsState) {
		for _, m := range a.Outbox {
			if m.OrgID == c.org {
				found = append(found, m)
			}
		}
	})
	if len(found) == 0 {
		t.Fatal("letter was not stored in the outbox")
	}
	for _, m := range found {
		if m.Status == "sent" || m.ProviderID != "" {
			t.Fatalf("letter was sent: %+v", m.Status)
		}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if v, ok := doc["sent_at"]; ok && v != nil && v != "" {
			t.Fatalf("sent_at = %v", v)
		}
		if strings.Contains(string(raw), `"sent_at":"`) {
			t.Fatalf("sent_at was set: %s", raw)
		}
	}

	disk, err := os.ReadFile(e.dir + "/alerts.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(disk), "email_welcome_v1") {
		t.Fatal("outbox file does not contain the queued letter")
	}
	if strings.Contains(string(disk), `"sent_at":"`) {
		t.Fatal("outbox file has a sent_at timestamp")
	}
}
