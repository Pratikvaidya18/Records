package platform

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func msConfig(t *testing.T, c *client) map[string]any {
	t.Helper()
	r := c.do("GET", "/myspace/config", nil)
	if r.Status != http.StatusOK {
		t.Fatalf("GET /myspace/config: %d %s", r.Status, r.Body)
	}
	return r.json(t)
}

func strs(v any) []string {
	out := []string{}
	if a, ok := v.([]any); ok {
		for _, x := range a {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func packIDs(v any) []string {
	out := []string{}
	for _, p := range v.([]any) {
		out = append(out, p.(map[string]any)["id"].(string))
	}
	return out
}

func TestMySpaceConfigDefaultsAreIndiaBackwardCompatible(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("ms-default@example.com")
	m := msConfig(t, c)
	cfg := m["config"].(map[string]any)
	if got := strs(cfg["enabled_packs"]); strings.Join(got, ",") != "global-core,in-labour" {
		t.Fatalf("default packs: %v", got)
	}
	if cfg["default_country"] != "IN" || cfg["default_locale"] != "en-IN" || cfg["assistant_mode"] != "rule_based" {
		t.Fatalf("defaults: %v", cfg)
	}
	if got := packIDs(m["packs"]); strings.Join(got, ",") != "global-core,in-labour" {
		t.Fatalf("active packs: %v", got)
	}
	if len(packIDs(m["catalog"])) < 5 {
		t.Fatalf("catalog too small: %v", packIDs(m["catalog"]))
	}
	if len(strs(m["quick_prompts"])) != 0 {
		t.Fatalf("default config must add no pack chips (India chips stay role-aware in the browser): %v", m["quick_prompts"])
	}
	if m["currency"] != "INR" || m["engine"] != "rules" || m["provider_status"] != "rules_only" || m["can_edit"] != true {
		t.Fatalf("effective: currency=%v engine=%v status=%v can_edit=%v", m["currency"], m["engine"], m["provider_status"], m["can_edit"])
	}
	body := string(c.do("GET", "/myspace/config", nil).Body)
	for _, bad := range []string{"api_key", "secret", "token", "password"} {
		if strings.Contains(strings.ToLower(body), bad) {
			t.Fatalf("config response mentions %q", bad)
		}
	}
	r := c.do("GET", "/myspace/packs", nil)
	if r.Status != http.StatusOK {
		t.Fatalf("packs: %d", r.Status)
	}
	ids := packIDs(r.json(t)["packs"])
	for _, want := range []string{"global-core", "in-labour", "ae-labour", "sg-employment", "uk-employment"} {
		if !strings.Contains(","+strings.Join(ids, ",")+",", ","+want+",") {
			t.Fatalf("pack %s missing from %v", want, ids)
		}
	}
}

func TestMySpaceConfigRequiresSignInAndCSRF(t *testing.T) {
	e := newEnv(t)
	anon := e.client()
	for _, p := range []string{"/myspace/config", "/myspace/packs"} {
		if r := anon.do("GET", p, nil); r.Status != http.StatusUnauthorized {
			t.Fatalf("anonymous %s: %d", p, r.Status)
		}
	}
	c := e.client().mustRegister("ms-csrf@example.com")
	c.csrf = ""
	if r := c.do("PUT", "/myspace/config", map[string]any{"default_country": "AE"}); r.Status != http.StatusForbidden {
		t.Fatalf("PUT without CSRF: %d", r.Status)
	}
}

func TestMySpaceConfigPutPersistsAndAudits(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("ms-put@example.com")
	r := c.do("PUT", "/myspace/config", map[string]any{
		"enabled_packs":   []string{"ae-labour", "in-labour", "ae-labour"},
		"default_country": "ae", "default_locale": "en-AE",
		"custom_prompts": []string{"  Where is our WPS file?  ", "Where is our WPS file?", "Show our leave policy"},
		"custom_knowledge": []map[string]any{{"title": "Leave policy", "keywords": []string{"Leave Policy", "annual leave"},
			"answer": "Our leave policy is on the intranet.", "links": []map[string]any{{"label": "Help", "href": "/records/help"}}, "country_scope": "ae"}},
		"disabled_intents": []string{"karma_help"},
	})
	if r.Status != http.StatusOK {
		t.Fatalf("PUT: %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	cfg := m["config"].(map[string]any)
	if got := strings.Join(strs(cfg["enabled_packs"]), ","); got != "global-core,ae-labour,in-labour" {
		t.Fatalf("packs not deduped with global-core first: %s", got)
	}
	if cfg["default_country"] != "AE" || cfg["updated_by"] != "ms-put@example.com" {
		t.Fatalf("config: %v", cfg)
	}
	if got := strs(m["custom_prompts"]); len(got) != 2 || got[0] != "Where is our WPS file?" {
		t.Fatalf("custom prompts: %v", got)
	}
	if m["currency"] != "AED" {
		t.Fatalf("currency follows default country: %v", m["currency"])
	}
	if got := strs(m["quick_prompts"]); len(got) == 0 || got[0] != "What is WPS?" {
		t.Fatalf("starter pack prompts: %v", got)
	}
	var custom map[string]any
	for _, k := range m["knowledge"].([]any) {
		km := k.(map[string]any)
		if km["pack_id"] == "org" {
			custom = km
		}
	}
	if custom == nil || custom["id"] != "org-leave-policy" || custom["country_scope"] != "AE" || strings.Join(strs(custom["keywords"]), ",") != "leave policy,annual leave" {
		t.Fatalf("custom knowledge: %v", custom)
	}
	if strs(m["intent_aliases"].(map[string]any)["upload"])[0] != "salary sheet" {
		t.Fatalf("aliases: %v", m["intent_aliases"])
	}
	// persisted: a fresh server on the same data dir sees it
	again := msConfig(t, c)
	if again["config"].(map[string]any)["default_country"] != "AE" {
		t.Fatalf("not persisted: %v", again["config"])
	}
	e2 := newEnvAt(t, e.dir, e.clock)
	var stored MySpaceConfig
	_ = e2.srv.repo.AdminRead(func(st *adminState) {
		for _, v := range st.MySpace {
			stored = v
		}
	})
	if stored.DefaultCountry != "AE" || len(stored.CustomKnowledge) != 1 {
		t.Fatalf("reopened store: %+v", stored)
	}
	// audit
	found := false
	for _, org := range e.srv.auditLog().orgs() {
		for _, month := range e.srv.auditLog().months(org) {
			entries, _ := e.srv.auditLog().read(org, month)
			for _, a := range entries {
				if a.Action == "myspace.config_update" && a.ActorEmail == "ms-put@example.com" && strings.Contains(a.Detail, "country=AE") {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("no myspace.config_update audit entry")
	}
	// partial update keeps the rest; reset restores defaults
	r = c.do("PUT", "/myspace/config", map[string]any{"default_locale": "en-GB"})
	if r.Status != http.StatusOK || r.json(t)["config"].(map[string]any)["default_country"] != "AE" {
		t.Fatalf("partial update: %d %s", r.Status, r.Body)
	}
	r = c.do("PUT", "/myspace/config", map[string]any{"reset": true})
	if r.Status != http.StatusOK {
		t.Fatalf("reset: %d", r.Status)
	}
	if cfg := r.json(t)["config"].(map[string]any); cfg["default_country"] != "IN" || strings.Join(strs(cfg["enabled_packs"]), ",") != "global-core,in-labour" {
		t.Fatalf("reset: %v", cfg)
	}
}

func TestMySpaceConfigValidation(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("ms-val@example.com")
	long := strings.Repeat("x", 141)
	many := make([]string, 13)
	for i := range many {
		many[i] = "prompt " + string(rune('a'+i))
	}
	kb := make([]map[string]any, 51)
	for i := range kb {
		kb[i] = map[string]any{"title": "t", "keywords": []string{"k"}, "answer": "a"}
	}
	bad := []map[string]any{
		{},
		{"enabled_packs": []string{"zz-unknown"}},
		{"default_country": "INDIA"},
		{"default_country": "1N"},
		{"default_locale": "english"},
		{"assistant_mode": "magic"},
		{"assistant_mode": "llm_provider", "provider_enabled": true},
		{"provider_name": "Bad Name!"},
		{"custom_prompts": []string{long}},
		{"custom_prompts": many},
		{"custom_knowledge": kb},
		{"custom_knowledge": []map[string]any{{"title": "", "keywords": []string{"k"}, "answer": "a"}}},
		{"custom_knowledge": []map[string]any{{"title": "t", "keywords": []string{}, "answer": "a"}}},
		{"custom_knowledge": []map[string]any{{"title": "t", "keywords": []string{"k"}, "answer": ""}}},
		{"custom_knowledge": []map[string]any{{"title": "t", "keywords": []string{"k"}, "answer": "a", "links": []map[string]any{{"label": "x", "href": "javascript:alert(1)"}}}}},
		{"custom_knowledge": []map[string]any{{"title": "t", "keywords": []string{"k"}, "answer": "a", "links": []map[string]any{{"label": "x", "href": "//evil.example"}}}}},
		{"custom_knowledge": []map[string]any{{"title": "t", "keywords": []string{"k"}, "answer": "a", "country_scope": "Mars"}}},
		{"custom_knowledge": []map[string]any{{"id": "dup", "title": "t", "keywords": []string{"k"}, "answer": "a"}, {"id": "dup", "title": "u", "keywords": []string{"k"}, "answer": "a"}}},
		{"disabled_intents": []string{"launch_missiles"}},
		{"api_key": "sk-123"},
		{"provider_secret": "x"},
	}
	for _, b := range bad {
		r := c.do("PUT", "/myspace/config", b)
		if r.Status != http.StatusUnprocessableEntity {
			t.Errorf("accepted %v: %d %s", b, r.Status, r.Body)
		}
	}
	// nothing was stored by the rejected writes
	if cfg := msConfig(t, c)["config"].(map[string]any); cfg["updated_by"] != nil {
		t.Fatalf("a rejected PUT stored something: %v", cfg)
	}
	// UK is accepted as an alias for ISO GB; llm_provider without a registered provider falls back to rules
	r := c.do("PUT", "/myspace/config", map[string]any{"default_country": "uk", "assistant_mode": "llm_provider", "provider_name": "smera", "provider_enabled": true, "fallback_to_rules": true})
	if r.Status != http.StatusOK {
		t.Fatalf("provider config: %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if m["config"].(map[string]any)["default_country"] != "GB" || m["engine"] != "rules" || m["provider_status"] != "provider_not_connected_fallback" {
		t.Fatalf("provider fallback: %v %v %v", m["config"], m["engine"], m["provider_status"])
	}
}

func TestMySpaceConfigTenantIsolation(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("ms-org-a@example.com")
	b := e.client().mustRegister("ms-org-b@example.com")
	r := a.do("PUT", "/myspace/config", map[string]any{"enabled_packs": []string{"sg-employment"}, "default_country": "SG",
		"custom_knowledge": []map[string]any{{"title": "Org A secret process", "keywords": []string{"alpha process"}, "answer": "Only org A sees this."}}})
	if r.Status != http.StatusOK {
		t.Fatalf("PUT A: %d %s", r.Status, r.Body)
	}
	mb := msConfig(t, b)
	if mb["config"].(map[string]any)["default_country"] != "IN" {
		t.Fatalf("org B sees org A's country: %v", mb["config"])
	}
	if strings.Contains(string(b.do("GET", "/myspace/config", nil).Body), "Org A secret process") {
		t.Fatal("org B sees org A's custom knowledge")
	}
	rb := b.do("POST", "/myspace/resolve", map[string]any{"text": "tell me the alpha process"})
	if rb.Status != http.StatusOK || rb.json(t)["intent"] == "knowledge" {
		t.Fatalf("org B resolved org A's knowledge: %d %s", rb.Status, rb.Body)
	}
	ra := a.do("POST", "/myspace/resolve", map[string]any{"text": "tell me the alpha process"})
	if ra.Status != http.StatusOK || ra.json(t)["knowledge_id"] != "org-org-a-secret-process" {
		t.Fatalf("org A resolve: %d %s", ra.Status, ra.Body)
	}
}

func TestMySpaceConfigRBAC(t *testing.T) {
	e := seeded(t)
	for _, p := range DemoPersonas {
		c := e.login(p.Email, DemoPassword)
		m := msConfig(t, c) // every role may read
		has := false
		for _, x := range roleTable[p.Role].Caps {
			if x == "organization.manage" {
				has = true
			}
		}
		if m["can_edit"] != has {
			t.Errorf("%s: can_edit=%v want %v", p.Role, m["can_edit"], has)
		}
		r := c.do("PUT", "/myspace/config", map[string]any{"default_country": "AE"})
		if has && r.Status != http.StatusOK {
			t.Errorf("%s: PUT %d %s", p.Role, r.Status, r.Body)
		}
		if !has && r.Status != http.StatusForbidden {
			t.Errorf("%s: PUT allowed without organization.manage: %d", p.Role, r.Status)
		}
	}
}

func TestMySpaceResolveRules(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("ms-resolve@example.com")
	if r := c.do("POST", "/myspace/resolve", map[string]any{"text": ""}); r.Status != http.StatusBadRequest {
		t.Fatalf("empty text: %d", r.Status)
	}
	// default (India) config: the AE starter knowledge is not active
	if r := c.do("POST", "/myspace/resolve", map[string]any{"text": "what is wps"}); r.json(t)["intent"] != "unknown" {
		t.Fatalf("inactive pack answered: %s", r.Body)
	}
	if r := c.do("PUT", "/myspace/config", map[string]any{"enabled_packs": []string{"ae-labour"}, "default_country": "AE"}); r.Status != http.StatusOK {
		t.Fatalf("PUT: %d", r.Status)
	}
	r := c.do("POST", "/myspace/resolve", map[string]any{"text": "What is WPS?"})
	m := r.json(t)
	if m["intent"] != "knowledge" || m["knowledge_id"] != "ae-wps" || m["pack_id"] != "ae-labour" || m["provider"] != "rules" {
		t.Fatalf("WPS: %v", m)
	}
	if r := c.do("POST", "/myspace/resolve", map[string]any{"text": "upload our salary sheet"}); r.json(t)["intent"] != "upload" {
		t.Fatalf("alias: %s", r.Body)
	}
	if r := c.do("PUT", "/myspace/config", map[string]any{"disabled_intents": []string{"upload", "knowledge"}}); r.Status != http.StatusOK {
		t.Fatalf("PUT disabled: %d", r.Status)
	}
	if r := c.do("POST", "/myspace/resolve", map[string]any{"text": "upload our salary sheet, what is wps"}); r.json(t)["intent"] != "unknown" {
		t.Fatalf("disabled intents still answered: %s", r.Body)
	}
}

type fakeProvider struct{ seen []string }

func (f *fakeProvider) Name() string { return "fake-llm" }
func (f *fakeProvider) Resolve(_ context.Context, req AssistantRequest) (AssistantResponse, error) {
	f.seen = append(f.seen, req.OrgID)
	return AssistantResponse{Intent: "summary", Provider: "fake-llm", Matched: []string{}}, nil
}

func TestMySpaceAssistantProviderHook(t *testing.T) {
	fp := &fakeProvider{}
	RegisterAssistantProvider(fp)
	t.Cleanup(func() { providersMu.Lock(); delete(providers, "fake-llm"); providersMu.Unlock() })
	RegisterAssistantProvider(RuleBasedProvider{}) // "rules" is reserved and ignored
	if lookupProvider("rules") != nil {
		t.Fatal("rules must not be registrable")
	}
	e := newEnv(t)
	a := e.client().mustRegister("ms-prov-a@example.com")
	b := e.client().mustRegister("ms-prov-b@example.com")
	if r := a.do("PUT", "/myspace/config", map[string]any{"assistant_mode": "hybrid", "provider_name": "fake-llm", "provider_enabled": true}); r.Status != http.StatusOK {
		t.Fatalf("PUT: %d %s", r.Status, r.Body)
	}
	m := msConfig(t, a)
	if m["engine"] != "fake-llm" || m["provider_status"] != "hybrid" {
		t.Fatalf("engine: %v %v", m["engine"], m["provider_status"])
	}
	if r := a.do("POST", "/myspace/resolve", map[string]any{"text": "anything"}); r.json(t)["provider"] != "fake-llm" {
		t.Fatalf("provider not used: %s", r.Body)
	}
	if r := b.do("POST", "/myspace/resolve", map[string]any{"text": "anything"}); r.json(t)["provider"] != "rules" {
		t.Fatalf("org B must stay on rules: %s", r.Body)
	}
	if len(fp.seen) != 1 {
		t.Fatalf("provider called %d times, want only for org A", len(fp.seen))
	}
	// switching mode back to rule_based turns the provider off
	if r := a.do("PUT", "/myspace/config", map[string]any{"assistant_mode": "rule_based"}); r.json(t)["config"].(map[string]any)["provider_enabled"] != false {
		t.Fatalf("rule_based keeps provider enabled: %s", r.Body)
	}
	// provider off and no fallback: 503
	if r := a.do("PUT", "/myspace/config", map[string]any{"assistant_mode": "llm_provider", "provider_name": "missing", "provider_enabled": true, "fallback_to_rules": false}); r.Status != http.StatusOK {
		t.Fatalf("PUT: %d", r.Status)
	}
	if r := a.do("POST", "/myspace/resolve", map[string]any{"text": "anything"}); r.Status != http.StatusServiceUnavailable {
		t.Fatalf("no provider, no fallback: %d", r.Status)
	}
}

func TestMySpacePackCatalogIsImmutableAndHonest(t *testing.T) {
	c := MySpacePackCatalog()
	c[0].Name = "changed"
	c[0].KnowledgeEntries[0].Answer = "changed"
	if MySpacePackCatalog()[0].Name == "changed" || MySpacePackCatalog()[0].KnowledgeEntries[0].Answer == "changed" {
		t.Fatal("catalog is shared with callers")
	}
	for _, p := range MySpacePackCatalog() {
		if !validCountry(p.CountryCode) || p.Name == "" || p.Domain == "" {
			t.Errorf("pack %s incomplete", p.ID)
		}
		if p.Starter && !strings.Contains(p.Description, "no statutory citations") {
			t.Errorf("starter pack %s must say it has no statutory citations", p.ID)
		}
		for intent := range p.IntentAliases {
			if !isMySpaceIntent(intent) {
				t.Errorf("pack %s aliases unknown intent %s", p.ID, intent)
			}
		}
		for _, k := range p.KnowledgeEntries {
			if strings.Contains(strings.ToLower(k.Answer), "section ") || strings.Contains(k.Answer, " s.") {
				t.Errorf("pack %s entry %s cites a section", p.ID, k.ID)
			}
		}
	}
}
