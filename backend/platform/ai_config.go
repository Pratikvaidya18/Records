// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Self-hosted AI (workstream AI, D-026): configuration and status.
//
// The models are open source and run inside the deployment (llama.cpp on
// CPU, vLLM on GPU). Records reaches them only through aiclient, configured
// by the provider settings providers.ai (chat and embeddings) and
// providers.ocr in vision mode (the vision model), with the RECORDS_AI_*
// variables as the environment fallback like every other provider. Each
// organisation may switch AI off (ai.org_enabled); the platform sets rate
// limits. When anything is off, every feature keeps its rule-based path:
// AI only ever adds a labelled draft or suggestion next to it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/aiclient"
)

// aiFeatures are the features AI may assist, in display order.
var aiFeatures = []string{"assistant", "mapping", "ocr", "advisory", "classify", "documents"}

var aiFeatureLabel = map[string]string{
	"assistant": "MySpace assistant answers",
	"mapping":   "Column mapping suggestions",
	"ocr":       "Reading scanned registers (vision)",
	"advisory":  "Advisory summary drafts",
	"classify":  "Allowance classification suggestions",
	"documents": "Document type and format checks",
}

const (
	aiDefaultTimeout     = 60 * time.Second
	aiDefaultUserPerHour = 30
	aiDefaultOrgPerHour  = 300
	aiDefaultMinSimPct   = 55
)

func init() {
	n := len(settingDefs)
	settingDefs = append(settingDefs,
		settingDef{Key: "ai.org_enabled", Area: "AI assistance", Label: "AI assistance for this organisation",
			Description: "Lets this organisation use the self-hosted AI features (assistant answers, mapping suggestions, reading scans, advisory drafts) when the platform has switched the AI models on. Off keeps every feature on its rule-based path. AI output is always labelled, cites its sources and needs a person to accept it.",
			Kind:        settingKindEditable, Class: "org_preference", Type: "bool", Default: func() any { return true },
			Cap: settingsEditCap, OrgCap: "organization.manage", Scopes: settingsAllScopes, Decision: "D-026",
			ReadBy: "platform/ai_config.go aiFor (every AI route)"},
		settingDef{Key: "ai.rate_per_user_hour", Area: "AI assistance", Label: "AI requests per user per hour",
			Description: "Most AI requests one user may make in an hour, across all AI features. Further requests are refused with a retry time and the rule-based answer still works.",
			Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "requests", Min: 1, Max: 500,
			Default: func() any { return aiDefaultUserPerHour }, Cap: settingsEditCap, Scopes: settingsPlatformEnv, Decision: "D-026",
			ReadBy: "platform/ai_guard.go aiAllow"},
		settingDef{Key: "ai.rate_per_org_hour", Area: "AI assistance", Label: "AI requests per organisation per hour",
			Description: "Most AI requests one organisation may make in an hour, so one tenant cannot hold the shared model servers.",
			Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "requests", Min: 10, Max: 5000,
			Default: func() any { return aiDefaultOrgPerHour }, Cap: settingsEditCap, Scopes: settingsPlatformEnv, Decision: "D-026",
			ReadBy: "platform/ai_guard.go aiAllow"},
		settingDef{Key: "ai.mapping_min_similarity", Area: "AI assistance", Label: "Smallest similarity for a mapping suggestion",
			Description: "A column header and a Records field must be at least this similar (embedding cosine, in per cent) before the field is shown as an AI suggestion. Higher shows fewer, safer suggestions.",
			Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "per cent", Min: 30, Max: 95,
			Default: func() any { return aiDefaultMinSimPct }, Cap: settingsEditCap, Scopes: settingsPlatformEnv, Decision: "D-026",
			ReadBy: "platform/ai_mapping.go aiSuggestColumns"},
	)
	for i := n; i < len(settingDefs); i++ {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
	settingDecisions["D-026"] = "Self-hosted open-source AI models; no data to external AI services"
}

// aiCheckProviderField validates the AI-specific provider field kinds.
func aiCheckProviderField(kind, v string) string {
	switch kind {
	case "endpoint":
		return aiclient.CheckEndpoint(v)
	case "model":
		if len(v) > 120 || strings.ContainsAny(v, " <>{}`\\\"'") {
			return "a model name such as qwen2.5-7b-instruct (no spaces)"
		}
	case "seconds":
		n, err := strconv.Atoi(v)
		if err != nil || n < 5 || n > 300 {
			return "must be a whole number of seconds from 5 to 300"
		}
	case "features":
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" && !contains(aiFeatures, x) {
				return "comma-separated: " + strings.Join(aiFeatures, ", ")
			}
		}
	}
	return ""
}

// ---------- resolution ----------

// aiState is the AI configuration in force for one organisation.
type aiState struct {
	Client   *aiclient.Client
	Platform bool            // the platform has the chat model configured and on
	OrgOn    bool            // the organisation allows AI
	Features map[string]bool // features the platform enabled
	Source   string          // settings | environment
	Reason   string          // why AI is off ("" when on)
}

// on reports whether feature may run for this organisation, else why not.
func (st aiState) on(feature string) (bool, string) {
	switch {
	case !st.Platform:
		return false, st.Reason
	case !st.OrgOn:
		return false, "AI assistance is switched off for this organisation (Settings and decisions → AI assistance)."
	case !st.Features[feature]:
		return false, aiFeatureLabel[feature] + " is not switched on by the platform."
	}
	switch feature {
	case "mapping":
		if !st.Client.HasEmbed() {
			return false, "No embedding model is configured."
		}
	case "ocr":
		if !st.Client.HasVision() {
			return false, "No vision model is configured (OCR provider, vision mode)."
		}
	}
	return true, ""
}

var aiClients sync.Map // config fingerprint → *aiclient.Client (keeps connection pools)

// aiFor resolves the AI state for orgID ("" = platform view).
func (s *Server) aiFor(orgID string) aiState {
	get := s.providerGetenv("ai")
	vis := s.providerGetenv("ocr")
	_, stored := s.providerConfig("ai")
	st := aiState{Source: map[bool]string{true: "settings", false: "environment"}[stored], Features: map[string]bool{}}
	cfg := aiclient.Config{
		ChatURL: get("RECORDS_AI_URL"), ChatModel: get("RECORDS_AI_CHAT_MODEL"),
		EmbedURL: get("RECORDS_AI_EMBED_URL"), EmbedModel: get("RECORDS_AI_EMBED_MODEL"), APIKey: get("RECORDS_AI_API_KEY"),
		VisionURL: vis("RECORDS_AI_VISION_URL"), VisionModel: vis("RECORDS_AI_VISION_MODEL"), VisionKey: vis("RECORDS_AI_VISION_KEY"),
		Timeout: aiDefaultTimeout,
	}
	if cfg.VisionURL != "" && cfg.VisionModel == "" {
		cfg.VisionModel = "qwen2.5-vl-7b-instruct"
	}
	if n, err := strconv.Atoi(get("RECORDS_AI_TIMEOUT_SECONDS")); err == nil && n >= 5 && n <= 300 {
		cfg.Timeout = time.Duration(n) * time.Second
	}
	for _, u := range []*string{&cfg.ChatURL, &cfg.EmbedURL, &cfg.VisionURL} {
		if *u != "" && aiclient.CheckEndpoint(*u) != "" {
			*u = "" // an endpoint the policy refuses is treated as absent
		}
	}
	feats := strings.TrimSpace(get("RECORDS_AI_FEATURES"))
	for _, f := range aiFeatures {
		st.Features[f] = feats == ""
	}
	for _, f := range strings.Split(feats, ",") {
		if f = strings.TrimSpace(f); contains(aiFeatures, f) {
			st.Features[f] = true
		}
	}
	st.Client = aiCachedClient(cfg)
	st.Platform = st.Client.HasChat()
	if !st.Platform {
		st.Reason = "AI models are not switched on for this deployment; the rule-based features work as before."
	}
	st.OrgOn = true
	if orgID != "" {
		var on bool
		s.settingDecode(orgID, "ai.org_enabled", &on)
		st.OrgOn = on
	}
	return st
}

func aiCachedClient(cfg aiclient.Config) *aiclient.Client {
	h := sha256.Sum256([]byte(fmt.Sprintf("%q|%q|%q|%q|%q|%q|%q|%q|%d", cfg.ChatURL, cfg.ChatModel, cfg.EmbedURL, cfg.EmbedModel,
		cfg.VisionURL, cfg.VisionModel, cfg.APIKey, cfg.VisionKey, cfg.Timeout)))
	key := hex.EncodeToString(h[:])
	if c, ok := aiClients.Load(key); ok {
		return c.(*aiclient.Client)
	}
	c, _ := aiClients.LoadOrStore(key, aiclient.New(cfg, nil))
	return c.(*aiclient.Client)
}

// ---------- routes ----------

func (s *Server) registerAIRoutes() {
	s.SetDocReviewClassifier(aiDocClassifier{s: s}) // ai_docreview.go: suggestions only; rules when AI is off
	rt := s.router
	rt.addCap("GET", "/ai/status", "workspace.read", s.handleAIStatus)
	rt.addCap("POST", "/ai/ask", "workspace.read", s.handleAIAsk)                                        // ai_assistant.go
	rt.addCap("POST", "/ai/mapping/uploads/{id}/suggest", "mapping.read", s.handleAIMappingSuggest)      // ai_mapping.go
	rt.addCap("POST", "/ai/ocr/read", "source.write", s.handleAIOCRRead)                                 // ai_ocr.go
	rt.addCap("POST", "/ai/advisory/drafts", "advisory.request", s.handleAIAdvisoryDraft)                // ai_advisory.go
	rt.addCap("POST", "/ai/classify", "fact.read", s.handleAIClassify)                                   // ai_classify.go
	rt.addCap("GET", "/ai/advisory/drafts", "advisory.read", s.handleAIAdvisoryList)                     // ai_advisory.go
	rt.addCap("POST", "/ai/advisory/drafts/{id}/decision", "advisory.request", s.handleAIAdvisoryDecide) // ai_advisory.go
}

// handleAIStatus tells the screens which AI features may run for the
// caller's organisation, and why not. It never returns an address or key.
func (s *Server) handleAIStatus(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	st := s.aiFor(a.Org.ID)
	feats := map[string]any{}
	for _, f := range aiFeatures {
		on, why := st.on(f)
		feats[f] = map[string]any{"on": on, "reason": why, "label": aiFeatureLabel[f]}
	}
	cfg := st.Client.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"on": st.Platform && st.OrgOn, "platform_on": st.Platform, "org_enabled": st.OrgOn, "reason": st.Reason, "source": st.Source,
		"features": feats, "models": map[string]string{"chat": cfg.ChatModel, "embed": cfg.EmbedModel, "vision": cfg.VisionModel},
		"self_hosted": true,
		"note":        "Models run on this deployment's own servers; no data is sent to an external AI service. AI output is labelled, cites Records sources and is never applied without a person accepting it.",
	})
	return nil
}

// aiProviderTest is Test connection for providers.ai and providers.ocr: it
// lists the served models and runs one short call with synthetic text.
func (s *Server) aiProviderTest(ctx context.Context, id string, get func(string) string, add func(string, bool, string)) {
	timeout := aiDefaultTimeout
	if n, err := strconv.Atoi(get("RECORDS_AI_TIMEOUT_SECONDS")); err == nil && n >= 5 && n <= 300 {
		timeout = time.Duration(n) * time.Second
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	served := func(label, base, key, model string) bool {
		if base == "" || model == "" {
			add(label, false, "address and model name are needed")
			return false
		}
		if msg := aiclient.CheckEndpoint(base); msg != "" {
			add(label, false, msg)
			return false
		}
		ids, err := aiclient.New(aiclient.Config{Timeout: timeout}, nil).Models(ctx, base, key)
		if err != nil {
			add(label, false, "cannot list models: "+err.Error())
			return false
		}
		ok := contains(ids, model) || len(ids) == 1 // llama.cpp serves one model under its alias
		add(label, ok, map[bool]string{true: "serves " + model, false: "serves " + strings.Join(ids, ", ") + ", not " + model}[ok])
		return ok
	}
	if id == "ocr" {
		u, m := get("RECORDS_AI_VISION_URL"), get("RECORDS_AI_VISION_MODEL")
		if u == "" {
			add("adapter", true, "default engine: settings are valid; nothing was sent")
			return
		}
		served("vision model", u, get("RECORDS_AI_VISION_KEY"), m)
		return
	}
	cfg := aiclient.Config{ChatURL: get("RECORDS_AI_URL"), ChatModel: get("RECORDS_AI_CHAT_MODEL"), EmbedURL: get("RECORDS_AI_EMBED_URL"),
		EmbedModel: get("RECORDS_AI_EMBED_MODEL"), APIKey: get("RECORDS_AI_API_KEY"), Timeout: timeout}
	if served("chat model", cfg.ChatURL, cfg.APIKey, cfg.ChatModel) {
		c := aiclient.New(cfg, nil)
		res, err := c.Chat(ctx, aiclient.ChatRequest{Messages: []aiclient.Message{{Role: "user", Content: "Reply with the single word: ready"}}, MaxTokens: 8})
		if err != nil {
			add("test completion", false, err.Error())
		} else {
			add("test completion", true, fmt.Sprintf("answered in %d ms (synthetic text)", res.Latency.Milliseconds()))
		}
	}
	if cfg.EmbedURL != "" && served("embedding model", cfg.EmbedURL, cfg.APIKey, cfg.EmbedModel) {
		start := time.Now()
		if _, err := aiclient.New(cfg, nil).Embed(ctx, []string{"Basic pay"}); err != nil {
			add("test embedding", false, err.Error())
		} else {
			add("test embedding", true, fmt.Sprintf("embedded in %d ms (synthetic text)", time.Since(start).Milliseconds()))
		}
	}
}
