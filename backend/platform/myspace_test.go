package platform

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func chatMessages(t *testing.T, c *client) []map[string]any {
	t.Helper()
	r := c.do("GET", "/myspace/conversation", nil)
	if r.Status != http.StatusOK {
		t.Fatalf("conversation: %d %s", r.Status, r.Body)
	}
	var out []map[string]any
	for _, m := range r.json(t)["messages"].([]any) {
		out = append(out, m.(map[string]any))
	}
	return out
}

func TestMySpaceConversationRequiresSignInAndCSRF(t *testing.T) {
	e := newEnv(t)
	anon := e.client()
	if r := anon.do("GET", "/myspace/conversation", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("anonymous read: %d", r.Status)
	}
	if r := anon.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "hi"}); r.Status != http.StatusUnauthorized {
		t.Fatalf("anonymous write: %d", r.Status)
	}
	c := e.client().mustRegister("chat-csrf@example.com")
	tok := c.csrf
	c.csrf = ""
	if r := c.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "hi"}); r.Status != http.StatusForbidden {
		t.Fatalf("write without CSRF: %d", r.Status)
	}
	if r := c.do("DELETE", "/myspace/conversation", nil); r.Status != http.StatusForbidden {
		t.Fatalf("clear without CSRF: %d", r.Status)
	}
	c.csrf = tok
	if got := chatMessages(t, c); len(got) != 0 {
		t.Fatalf("a new user has an empty conversation, got %v", got)
	}
}

func TestMySpaceConversationRoundTripAndValidation(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("chat-rt@example.com")
	if r := c.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "  What's due this month?  "}); r.Status != http.StatusCreated {
		t.Fatalf("user message: %d %s", r.Status, r.Body)
	}
	card := map[string]any{"type": "returns", "count": 3, "refs": []string{"ret-1", "ret-2"}}
	if r := c.do("POST", "/myspace/messages", map[string]any{"role": "assistant", "text": "3 returns are open.", "card": card, "source": "rail"}); r.Status != http.StatusCreated {
		t.Fatalf("assistant message: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "Returns overview", "source": "menu"}); r.Status != http.StatusCreated {
		t.Fatalf("menu message: %d %s", r.Status, r.Body)
	}
	got := chatMessages(t, c)
	if len(got) != 3 || got[0]["text"] != "What's due this month?" || got[0]["role"] != "user" || got[0]["source"] != "typed" {
		t.Fatalf("first message: %v", got)
	}
	if got[1]["role"] != "assistant" || got[1]["card"].(map[string]any)["type"] != "returns" || got[1]["source"] != nil {
		t.Fatalf("assistant card not kept, or assistant given a source: %v", got[1])
	}
	if got[2]["source"] != "menu" {
		t.Fatalf("menu source not kept: %v", got[2])
	}
	for _, m := range got {
		if _, ok := m["org_id"]; ok {
			t.Fatalf("org id leaked: %v", m)
		}
		if _, ok := m["user_id"]; ok {
			t.Fatalf("user id leaked: %v", m)
		}
	}

	bad := []map[string]any{
		{"role": "system", "text": "x"},
		{"role": "user", "text": ""},
		{"role": "user", "text": "x", "source": "api"},
		{"role": "user", "text": strings.Repeat("a", chatMaxText+1)},
		{"role": "assistant", "text": "x", "card": []any{1, 2}},
		{"role": "assistant", "text": "x", "card": "a string"},
	}
	for _, b := range bad {
		if r := c.do("POST", "/myspace/messages", b); r.Status != http.StatusBadRequest {
			t.Errorf("accepted %v: %d %s", b, r.Status, r.Body)
		}
	}
	big := map[string]any{"type": "x", "pad": strings.Repeat("b", chatMaxCardSize)}
	if r := c.do("POST", "/myspace/messages", map[string]any{"role": "assistant", "text": "x", "card": big}); r.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized card: %d", r.Status)
	}
	ok := map[string]any{"type": "x", "pad": strings.Repeat("b", chatMaxCardSize-100)}
	if r := c.do("POST", "/myspace/messages", map[string]any{"role": "assistant", "text": "x", "card": ok}); r.Status != http.StatusCreated {
		t.Fatalf("card just under the limit: %d %s", r.Status, r.Body)
	}
	if n := len(chatMessages(t, c)); n != 4 {
		t.Fatalf("rejected messages were stored: %d", n)
	}
}

func TestMySpaceConversationLimits(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("chat-limit@example.com")
	for i := 0; i < chatListLimit+5; i++ {
		if r := c.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "m" + strconv.Itoa(i)}); r.Status != http.StatusCreated {
			t.Fatalf("message %d: %d", i, r.Status)
		}
	}
	got := chatMessages(t, c)
	if len(got) != chatListLimit || got[0]["text"] != "m5" || got[len(got)-1]["text"] != "m"+strconv.Itoa(chatListLimit+4) {
		t.Fatalf("want the last %d messages in order, got %d (%v … %v)", chatListLimit, len(got), got[0]["text"], got[len(got)-1]["text"])
	}
}

func TestMySpaceConversationIsolatedAcrossUsersAndOrgs(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	auditor := e.login(personaEmail("auditor"), DemoPassword)
	other := e.client().mustRegister("chat-other-org@example.com")

	if r := admin.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "admin secret question"}); r.Status != http.StatusCreated {
		t.Fatalf("admin: %d %s", r.Status, r.Body)
	}
	// The read-only auditor keeps their own conversation.
	if r := auditor.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "auditor question"}); r.Status != http.StatusCreated {
		t.Fatalf("auditor write: %d %s", r.Status, r.Body)
	}
	if r := other.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "other org question"}); r.Status != http.StatusCreated {
		t.Fatalf("other org: %d", r.Status)
	}
	only := func(c *client, want string) {
		t.Helper()
		got := chatMessages(t, c)
		if len(got) != 1 || got[0]["text"] != want {
			t.Fatalf("want only %q, got %v", want, got)
		}
	}
	only(admin, "admin secret question")
	only(auditor, "auditor question")
	only(other, "other org question")

	// Clearing removes only the caller's own history.
	if r := auditor.do("DELETE", "/myspace/conversation", nil); r.Status != http.StatusNoContent {
		t.Fatalf("auditor clear: %d %s", r.Status, r.Body)
	}
	if got := chatMessages(t, auditor); len(got) != 0 {
		t.Fatalf("auditor history not cleared: %v", got)
	}
	only(admin, "admin secret question")
	only(other, "other org question")
}

func TestMySpaceConversationPersists(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("chat-persist@example.com")
	c.do("POST", "/myspace/messages", map[string]any{"role": "user", "text": "kept"})
	e.srv.Close()
	e2 := newEnvAt(t, e.dir, e.clock)
	c2 := e2.client()
	r := c2.do("POST", "/auth/login", map[string]any{"email": "chat-persist@example.com", "password": "correct horse battery"})
	if r.Status != 200 {
		t.Fatalf("login: %d", r.Status)
	}
	if got := chatMessages(t, c2); len(got) != 1 || got[0]["text"] != "kept" {
		t.Fatalf("not persisted: %v", got)
	}
}
