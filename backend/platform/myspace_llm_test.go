package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// mockLLM is an OpenAI-compatible chat completions endpoint.
type mockLLM struct {
	mu      sync.Mutex
	hits    int
	auth    []string
	bodies  []llmChatRequest
	status  int
	delay   time.Duration
	content string
	srv     *httptest.Server
}

func newMockLLM(t *testing.T) *mockLLM {
	t.Helper()
	m := &mockLLM{status: http.StatusOK, content: `{"title":"Overtime planning","answer":"This is not covered by your active packs; ask your compliance reviewer.","sources":[],"in_active_packs":false}`}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req llmChatRequest
		_ = json.Unmarshal(b, &req)
		m.mu.Lock()
		m.hits++
		m.auth = append(m.auth, r.Header.Get("Authorization"))
		m.bodies = append(m.bodies, req)
		status, delay, content := m.status, m.delay, m.content
		m.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if status != http.StatusOK {
			http.Error(w, "upstream exploded", status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": content}}}})
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockLLM) set(status int, delay time.Duration, content string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status, m.delay = status, delay
	if content != "" {
		m.content = content
	}
}

func (m *mockLLM) count() int { m.mu.Lock(); defer m.mu.Unlock(); return m.hits }

func (m *mockLLM) last(t *testing.T) llmChatRequest {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.bodies) == 0 {
		t.Fatal("LLM was never called")
	}
	return m.bodies[len(m.bodies)-1]
}

const testLLMKey = "sk-test-NEVER-LEAK-4f1c"

// useLLM registers the server's LLM provider against the mock for this test.
func useLLM(t *testing.T, m *mockLLM, timeout time.Duration) {
	t.Helper()
	env := map[string]string{"RECORDS_LLM_API_URL": m.srv.URL + "/v1/chat/completions", "RECORDS_LLM_API_KEY": testLLMKey,
		"RECORDS_LLM_MODEL": "test-model-xyz", "RECORDS_LLM_TIMEOUT_MS": fmt.Sprint(timeout.Milliseconds())}
	if !RegisterLLMProviderFromEnv(func(k string) string { return env[k] }) {
		t.Fatal("provider not registered")
	}
	if timeout < llmMinTimeout { // tests may use a shorter deadline than the env allows
		cfg, _ := LLMConfigFromEnv(func(k string) string { return env[k] })
		cfg.Timeout = timeout
		RegisterAssistantProvider(NewHybridLLMProvider(cfg))
	}
	t.Cleanup(func() { providersMu.Lock(); delete(providers, LLMProviderName); providersMu.Unlock() })
}

func hybridOn(t *testing.T, c *client, mode string, fallback bool, extra map[string]any) {
	t.Helper()
	body := map[string]any{"assistant_mode": mode, "provider_name": LLMProviderName, "provider_enabled": true, "fallback_to_rules": fallback}
	for k, v := range extra {
		body[k] = v
	}
	if r := c.do("PUT", "/myspace/config", body); r.Status != http.StatusOK {
		t.Fatalf("PUT hybrid: %d %s", r.Status, r.Body)
	}
}

const openQuestion = "How should we plan overtime approvals for night shifts?"

func TestLLMConfigFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if _, ok := LLMConfigFromEnv(env(nil)); ok {
		t.Fatal("unset env must not configure a provider")
	}
	if _, ok := LLMConfigFromEnv(env(map[string]string{"RECORDS_LLM_API_URL": "https://api.example.com/v1/chat/completions"})); ok {
		t.Fatal("URL without key must not configure")
	}
	for _, bad := range []string{"http://api.example.com/v1", "ftp://x/y", "not a url", "https://user:pw@api.example.com/v1"} {
		if _, ok := LLMConfigFromEnv(env(map[string]string{"RECORDS_LLM_API_URL": bad, "RECORDS_LLM_API_KEY": "k"})); ok {
			t.Errorf("accepted bad URL %q", bad)
		}
	}
	c, ok := LLMConfigFromEnv(env(map[string]string{"RECORDS_LLM_API_URL": "https://api.example.com/v1/chat/completions", "RECORDS_LLM_API_KEY": "k"}))
	if !ok || c.Model != "gpt-4o-mini" || c.Timeout != 8*time.Second {
		t.Fatalf("defaults: %v %v", ok, c)
	}
	if _, ok := LLMConfigFromEnv(env(map[string]string{"RECORDS_LLM_API_URL": "http://127.0.0.1:8000/v1/chat/completions", "RECORDS_LLM_API_KEY": "k"})); !ok {
		t.Fatal("loopback http (local vLLM) must be allowed")
	}
	lo, _ := LLMConfigFromEnv(env(map[string]string{"RECORDS_LLM_API_URL": "https://a.example/v1", "RECORDS_LLM_API_KEY": "k", "RECORDS_LLM_TIMEOUT_MS": "5"}))
	hi, _ := LLMConfigFromEnv(env(map[string]string{"RECORDS_LLM_API_URL": "https://a.example/v1", "RECORDS_LLM_API_KEY": "k", "RECORDS_LLM_TIMEOUT_MS": "999999"}))
	if lo.Timeout != time.Second || hi.Timeout != 30*time.Second {
		t.Fatalf("timeout bounds: %v %v", lo.Timeout, hi.Timeout)
	}
	full, _ := LLMConfigFromEnv(env(map[string]string{"RECORDS_LLM_API_URL": "https://secret-host.example/v1", "RECORDS_LLM_API_KEY": testLLMKey}))
	for _, s := range []string{full.String(), fmt.Sprintf("%v", full), fmt.Sprintf("%#v", full)} {
		if strings.Contains(s, testLLMKey) || strings.Contains(s, "secret-host") {
			t.Fatalf("config printing leaks secrets: %s", s)
		}
	}
	if b, _ := json.Marshal(full); strings.Contains(string(b), testLLMKey) || strings.Contains(string(b), "secret-host") {
		t.Fatalf("config JSON leaks secrets: %s", b)
	}
}

func TestMySpaceLLMRuleBasedNeverCallsLLM(t *testing.T) {
	m := newMockLLM(t)
	useLLM(t, m, 2*time.Second)
	e := newEnv(t)
	c := e.client().mustRegister("llm-rules@example.com")
	// default config is rule_based
	r := c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion})
	if r.Status != http.StatusOK || r.json(t)["provider"] != "rules" {
		t.Fatalf("rule_based: %d %s", r.Status, r.Body)
	}
	// explicitly rule_based, even after naming the provider
	if x := c.do("PUT", "/myspace/config", map[string]any{"assistant_mode": "rule_based", "provider_name": LLMProviderName}); x.Status != http.StatusOK {
		t.Fatalf("PUT: %d %s", x.Status, x.Body)
	}
	c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion})
	if m.count() != 0 {
		t.Fatalf("rule_based mode called the LLM %d times", m.count())
	}
}

func TestMySpaceLLMHybridRoutingAndTenantScope(t *testing.T) {
	m := newMockLLM(t)
	useLLM(t, m, 2*time.Second)
	e := newEnv(t)
	a := e.client().mustRegister("llm-org-a@example.com")
	b := e.client().mustRegister("llm-org-b@example.com")
	hybridOn(t, a, "hybrid", true, map[string]any{"enabled_packs": []string{"ae-labour"}, "default_country": "AE",
		"custom_knowledge": []map[string]any{{"title": "Alpha shift policy", "keywords": []string{"alpha shift"}, "answer": "Org A night shifts need two approvers.",
			"links": []map[string]any{{"label": "Policy", "href": "/records/help"}}}}})
	hybridOn(t, b, "hybrid", true, map[string]any{"custom_knowledge": []map[string]any{{"title": "Bravo confidential", "keywords": []string{"bravo"}, "answer": "Org B secret answer BRAVO-77."}}})

	// exact knowledge and intent aliases stay deterministic: no LLM call
	if r := a.do("POST", "/myspace/resolve", map[string]any{"text": "What is WPS?"}).json(t); r["provider"] != "rules" || r["knowledge_id"] != "ae-wps" {
		t.Fatalf("hybrid knowledge: %v", r)
	}
	if r := a.do("POST", "/myspace/resolve", map[string]any{"text": "upload our salary sheet"}).json(t); r["provider"] != "rules" || r["intent"] != "upload" {
		t.Fatalf("hybrid alias: %v", r)
	}
	if m.count() != 0 {
		t.Fatalf("deterministic matches called the LLM %d times", m.count())
	}

	// open-ended: the LLM answers, grounded in org A's packs only
	m.set(http.StatusOK, 0, "```json\n"+`{"title":"Night shift approvals","answer":"Your organisation requires two approvers for night shifts.","sources":["org-alpha-shift-policy","made-up-id"],"in_active_packs":true}`+"\n```")
	r := a.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion})
	res := r.json(t)
	if r.Status != http.StatusOK || res["provider"] != LLMProviderName || res["intent"] != "answer" || res["grounded"] != true ||
		!strings.Contains(res["text"].(string), "two approvers") || res["title"] != "Night shift approvals" {
		t.Fatalf("hybrid LLM answer: %d %s", r.Status, r.Body)
	}
	if got := strs(res["sources"]); strings.Join(got, ",") != "org-alpha-shift-policy" {
		t.Fatalf("sources must be the org's own entries only: %v", got)
	}
	if links, _ := res["links"].([]any); len(links) != 1 || links[0].(map[string]any)["href"] != "/records/help" {
		t.Fatalf("links: %v", res["links"])
	}
	if m.count() != 1 {
		t.Fatalf("want 1 LLM call, got %d", m.count())
	}
	m.mu.Lock()
	auth := m.auth[0]
	m.mu.Unlock()
	if auth != "Bearer "+testLLMKey {
		t.Fatalf("auth header: %q", auth)
	}
	body := m.last(t)
	if body.Model != "test-model-xyz" || len(body.Messages) != 2 || body.Messages[0].Role != "system" || body.Messages[1].Content != openQuestion || body.Stream {
		t.Fatalf("request shape: %+v", body)
	}
	sys := body.Messages[0].Content
	for _, want := range []string{"ae-labour", "ae-wps", "Org A night shifts need two approvers.", "Never invent", "not covered by the organisation's active packs", "STARTER TEMPLATE"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
	for _, leak := range []string{"Bravo confidential", "BRAVO-77", "llm-org-a@example.com", "llm-org-b@example.com", testLLMKey, "in-labour"} {
		if strings.Contains(sys, leak) || strings.Contains(body.Messages[1].Content, leak) {
			t.Errorf("system prompt leaks %q", leak)
		}
	}
	// org B's call carries org B's entry and never org A's
	b.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion})
	sysB := m.last(t).Messages[0].Content
	if !strings.Contains(sysB, "BRAVO-77") || strings.Contains(sysB, "Alpha shift") || strings.Contains(sysB, "two approvers") || strings.Contains(sysB, "ae-wps") {
		t.Fatalf("org B prompt not tenant-scoped:\n%s", sysB)
	}
	// llm_provider mode goes straight to the LLM, even for a rule match
	hybridOn(t, a, "llm_provider", true, nil)
	before := m.count()
	if r := a.do("POST", "/myspace/resolve", map[string]any{"text": "What is WPS?"}).json(t); r["provider"] != LLMProviderName {
		t.Fatalf("llm_provider mode: %v", r)
	}
	if m.count() != before+1 {
		t.Fatal("llm_provider mode did not call the LLM")
	}
}

func TestMySpaceLLMFallbackAnd503(t *testing.T) {
	m := newMockLLM(t)
	useLLM(t, m, 150*time.Millisecond)
	e := newEnv(t)
	c := e.client().mustRegister("llm-fallback@example.com")
	hybridOn(t, c, "hybrid", true, nil)

	m.set(http.StatusInternalServerError, 0, "")
	r := c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion})
	if r.Status != http.StatusOK || r.json(t)["provider"] != ProviderRuleFallback {
		t.Fatalf("500 with fallback: %d %s", r.Status, r.Body)
	}
	if strings.Contains(string(r.Body), "upstream exploded") {
		t.Fatal("upstream error body leaked to the client")
	}
	m.set(http.StatusOK, time.Second, "")
	start := time.Now()
	r = c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion})
	if r.Status != http.StatusOK || r.json(t)["provider"] != ProviderRuleFallback {
		t.Fatalf("timeout with fallback: %d %s", r.Status, r.Body)
	}
	if time.Since(start) > 900*time.Millisecond {
		t.Fatalf("timeout not enforced: %v", time.Since(start))
	}
	m.set(http.StatusOK, 0, "   ") // empty answer is a failure
	if r = c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion}); r.json(t)["provider"] != ProviderRuleFallback {
		t.Fatalf("empty reply: %s", r.Body)
	}

	hybridOn(t, c, "hybrid", false, nil)
	m.set(http.StatusInternalServerError, 0, "")
	if r = c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion}); r.Status != http.StatusServiceUnavailable {
		t.Fatalf("500 without fallback: %d %s", r.Status, r.Body)
	}
	m.set(http.StatusOK, time.Second, "")
	if r = c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion}); r.Status != http.StatusServiceUnavailable {
		t.Fatalf("timeout without fallback: %d %s", r.Status, r.Body)
	}
	// a rule match still answers in hybrid mode with fallback off
	if r = c.do("POST", "/myspace/resolve", map[string]any{"text": "is this legal advice?"}); r.Status != http.StatusOK || r.json(t)["provider"] != "rules" {
		t.Fatalf("hybrid rule match with fallback off: %d %s", r.Status, r.Body)
	}
}

func TestMySpaceLLMUnconfiguredFallsBack(t *testing.T) {
	providersMu.Lock()
	delete(providers, LLMProviderName)
	providersMu.Unlock()
	e := newEnv(t)
	c := e.client().mustRegister("llm-unset@example.com")
	if m := msConfig(t, c); m["llm_available"] != false {
		t.Fatalf("llm_available without env: %v", m["llm_available"])
	}
	hybridOn(t, c, "hybrid", true, nil)
	if r := c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion}); r.Status != http.StatusOK || r.json(t)["provider"] != ProviderRuleFallback {
		t.Fatalf("unconfigured with fallback: %d %s", r.Status, r.Body)
	}
	hybridOn(t, c, "llm_provider", false, nil)
	if r := c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion}); r.Status != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured without fallback: %d %s", r.Status, r.Body)
	}
}

func TestMySpaceConfigExposesOnlyLLMAvailable(t *testing.T) {
	m := newMockLLM(t)
	useLLM(t, m, 2*time.Second)
	e := newEnv(t)
	c := e.client().mustRegister("llm-config@example.com")
	hybridOn(t, c, "hybrid", true, nil)
	for _, path := range []string{"/myspace/config", "/myspace/packs"} {
		r := c.do("GET", path, nil)
		if r.Status != http.StatusOK {
			t.Fatalf("%s: %d", path, r.Status)
		}
		for _, leak := range []string{testLLMKey, m.srv.URL, strings.TrimPrefix(m.srv.URL, "http://"), "test-model-xyz", "RECORDS_LLM"} {
			if strings.Contains(string(r.Body), leak) {
				t.Fatalf("%s leaks %q", path, leak)
			}
		}
	}
	mc := msConfig(t, c)
	if mc["llm_available"] != true || mc["engine"] != LLMProviderName || mc["provider_status"] != "hybrid" {
		t.Fatalf("config: llm_available=%v engine=%v status=%v", mc["llm_available"], mc["engine"], mc["provider_status"])
	}
	// secrets can never be stored through the config API
	for _, k := range []string{"api_key", "llm_api_key", "api_url", "model"} {
		if r := c.do("PUT", "/myspace/config", map[string]any{k: "x"}); r.Status != http.StatusUnprocessableEntity {
			t.Errorf("PUT %s accepted: %d", k, r.Status)
		}
	}
	// the resolve answer never echoes the key or endpoint either
	r := c.do("POST", "/myspace/resolve", map[string]any{"text": openQuestion})
	if strings.Contains(string(r.Body), testLLMKey) || strings.Contains(string(r.Body), m.srv.URL) {
		t.Fatalf("resolve leaks secrets: %s", r.Body)
	}
}

func TestHybridLLMProviderUnit(t *testing.T) {
	// redirects are not followed, so the bearer token never leaves the configured host
	var sawAuth string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sawAuth = r.Header.Get("Authorization") }))
	defer other.Close()
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer redir.Close()
	p := NewHybridLLMProvider(LLMConfig{URL: redir.URL, APIKey: testLLMKey, Model: "m", Timeout: time.Second})
	if _, err := p.Resolve(context.Background(), AssistantRequest{Text: "q"}); err == nil {
		t.Fatal("redirect must fail")
	}
	if sawAuth != "" {
		t.Fatal("bearer token followed a redirect")
	}
	// plain-text replies are accepted; unknown sources are dropped
	req := AssistantRequest{Knowledge: []KnowledgeEntry{{ID: "gc-legal", PackID: "global-core", Title: "t", Answer: "a"}}}
	res, err := parseLLMAnswer("Just a plain answer.", req)
	if err != nil || res.Text != "Just a plain answer." || res.Intent != "answer" || len(res.Sources) != 0 || res.Grounded == nil || !*res.Grounded {
		t.Fatalf("plain: %+v %v", res, err)
	}
	res, _ = parseLLMAnswer(`{"answer":"x","sources":["gc-legal","evil"],"in_active_packs":false}`, req)
	if strings.Join(res.Sources, ",") != "gc-legal" || res.PackID != "global-core" || *res.Grounded {
		t.Fatalf("json: %+v", res)
	}
	if _, err := parseLLMAnswer("", req); err == nil {
		t.Fatal("empty answer accepted")
	}
	long := strings.Repeat("é", 5000)
	if res, _ := parseLLMAnswer(long, req); len([]rune(res.Text)) != llmMaxAnswerRunes {
		t.Fatalf("answer not clipped: %d", len([]rune(res.Text)))
	}
	// the prompt is bounded even with many large entries
	big := AssistantRequest{}
	for i := 0; i < 200; i++ {
		big.Knowledge = append(big.Knowledge, KnowledgeEntry{ID: fmt.Sprintf("org-%d", i), PackID: "org", Title: "T", Answer: strings.Repeat("word ", 400)})
	}
	if sp := buildLLMSystemPrompt(big); len(sp) > llmMaxPromptBytes+200 || !strings.Contains(sp, llmPromptTruncateTag) {
		t.Fatalf("prompt not bounded: %d bytes", len(sp))
	}
}
