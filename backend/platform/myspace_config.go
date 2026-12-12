package platform

// MySpace configuration (multi-country, multi-domain). MySpace is the guided
// assistant on /myspace/records. Its intent synonyms, quick prompts and
// knowledge answers come from jurisdiction/domain packs that an organisation
// switches on, plus its own custom prompts and Q&A. The built-in India
// labour pack keeps every existing India answer exactly as before; the
// international packs are configurable starter templates (terminology,
// currency, prompts and general guidance only, never statutory citations).
//
// Storage: one MySpaceConfig per organisation in the admin state
// (store_admin.go, key org id). The admin state is part of the platform
// document, so the JSON FileStore and the Postgres document store (pgdoc.go)
// both persist it with no migration. An organisation with no entry gets the
// defaults (global-core + in-labour, IN, en-IN, rule-based).
//
// Assistant engine: AssistantProvider is the hook for a future SMERA/LLM
// provider. Every request is built from one organisation's own config and
// packs only, so a provider never sees another tenant's data. The
// RuleBasedProvider is always available; the HybridLLMProvider
// (myspace_llm.go) is registered only when the server's RECORDS_LLM_*
// environment is set, and is used only by organisations that opt in.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ---------- domain model ----------

// KnowledgeLink is a link shown under a knowledge answer: an in-app path
// ("/records/...") or an https:// page.
type KnowledgeLink struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

// KnowledgeEntry is one structured Q&A topic.
type KnowledgeEntry struct {
	ID           string          `json:"id"`
	Keywords     []string        `json:"keywords"`
	Title        string          `json:"title"`
	Answer       string          `json:"answer"`
	Links        []KnowledgeLink `json:"links,omitempty"`
	CountryScope string          `json:"country_scope"`     // ISO 3166-1 alpha-2 or GLOBAL
	PackID       string          `json:"pack_id,omitempty"` // set when resolved; "org" for custom entries
}

// MySpacePack is a jurisdiction/domain pack.
type MySpacePack struct {
	ID               string              `json:"id"`
	CountryCode      string              `json:"country_code"` // ISO 3166-1 alpha-2 or GLOBAL
	Domain           string              `json:"domain"`
	Name             string              `json:"name"`
	Description      string              `json:"description"`
	Locale           string              `json:"locale"`
	Currency         string              `json:"currency"`
	QuickPrompts     []string            `json:"quick_prompts"`
	KnowledgeEntries []KnowledgeEntry    `json:"knowledge_entries"`
	IntentAliases    map[string][]string `json:"intent_aliases"`
	// Engine says where the pack's behaviour lives: "core" and "lexicon" are
	// implemented by the built-in assistant (assistant.js LEXICON, role-aware
	// chips); "knowledge" packs are answered from KnowledgeEntries.
	Engine   string `json:"engine"`
	Starter  bool   `json:"starter"`   // configurable starter template, not verified statutory content
	AlwaysOn bool   `json:"always_on"` // cannot be switched off (global-core)
}

// MySpaceConfig is one organisation's stored MySpace settings.
type MySpaceConfig struct {
	EnabledPacks    []string         `json:"enabled_packs"`
	DefaultCountry  string           `json:"default_country"`
	DefaultLocale   string           `json:"default_locale"`
	AssistantMode   string           `json:"assistant_mode"` // rule_based | hybrid | llm_provider
	ProviderName    string           `json:"provider_name,omitempty"`
	ProviderEnabled bool             `json:"provider_enabled"`
	FallbackToRules bool             `json:"fallback_to_rules"`
	CustomPrompts   []string         `json:"custom_prompts"`
	CustomKnowledge []KnowledgeEntry `json:"custom_knowledge"`
	DisabledIntents []string         `json:"disabled_intents"`
	UpdatedAt       *time.Time       `json:"updated_at,omitempty"`
	UpdatedBy       string           `json:"updated_by,omitempty"`
}

const (
	assistantModeRules  = "rule_based"
	assistantModeHybrid = "hybrid"
	assistantModeLLM    = "llm_provider"

	mySpaceMaxPacks         = 12
	mySpaceMaxPrompts       = 12
	mySpaceMaxPromptLen     = 140
	mySpaceMaxKnowledge     = 50
	mySpaceMaxKeywords      = 12
	mySpaceMaxKeywordLen    = 60
	mySpaceMaxTitleLen      = 120
	mySpaceMaxAnswerLen     = 2000
	mySpaceMaxLinks         = 5
	mySpaceMaxLinkLabelLen  = 80
	mySpaceMaxHrefLen       = 300
	mySpaceMaxResolveText   = 4000
	mySpaceKnowledgeMinHits = 1
)

// mySpaceIntents are the canonical intents the browser assistant knows
// (frontend/src/v2/assistant.js LEXICON.intents, plus "knowledge").
var mySpaceIntents = []string{"unanswered", "approve", "approvals", "missing", "explain", "validate", "prepare", "returns",
	"upload", "jobs", "repository", "summary", "karma_status", "karma_help", "portal", "runstart", "holiday", "gate", "knowledge"}

var (
	reCountry  = regexp.MustCompile(`^[A-Z]{2}$`)
	reLocale   = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)
	reProvider = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	reEntryID  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,59}$`)
)

func validCountry(c string) bool { return c == "GLOBAL" || reCountry.MatchString(c) }

func isMySpaceIntent(id string) bool {
	for _, x := range mySpaceIntents {
		if x == id {
			return true
		}
	}
	return false
}

// ---------- built-in pack registry ----------

const starterNote = " Starter template: terminology, currency and prompts only. Add your organisation's verified guidance; it contains no statutory citations."

var builtinPacks = []MySpacePack{
	{
		ID: "global-core", CountryCode: "GLOBAL", Domain: "general", Name: "Global core",
		Description: "Universal portal, workflow, document and help answers. Always on.",
		Locale:      "en", Currency: "", Engine: "core", AlwaysOn: true,
		QuickPrompts: []string{"How do I use this portal?", "What documents do I need?"},
		KnowledgeEntries: []KnowledgeEntry{
			{ID: "gc-myspace", Keywords: []string{"what is myspace", "about myspace", "myspace assistant"}, Title: "What MySpace does",
				Answer:       "MySpace is your guided assistant. It answers from your own workspace data and from the packs your organisation has switched on. By default it is rule-based. If your organisation switches on the hybrid assistant, open questions the rules cannot match may be answered by an AI model that sees only your active packs and your organisation's own answers, never your employee or wage data. Nothing is submitted from here.",
				Links:        []KnowledgeLink{{Label: "Help", Href: "/records/help"}},
				CountryScope: "GLOBAL"},
			{ID: "gc-packs", Keywords: []string{"myspace settings", "myspace packs", "country pack", "country packs", "change country", "jurisdiction"}, Title: "Country and domain packs",
				Answer:       "Your organisation chooses which country and domain packs MySpace uses. An organisation administrator can switch packs on or off and add the organisation's own questions and answers from MySpace settings.",
				CountryScope: "GLOBAL"},
			{ID: "gc-legal", Keywords: []string{"legal advice", "is this advice", "can i rely"}, Title: "Is this legal advice?",
				Answer:       "No. MySpace explains what Records holds and how the portal works. Legal certification stays with your compliance reviewer.",
				CountryScope: "GLOBAL"},
		},
		IntentAliases: map[string][]string{},
	},
	{
		ID: "in-labour", CountryCode: "IN", Domain: "labour_compliance", Name: "India: labour compliance and registers",
		Description: "India statutory labour registers, returns, the Labour Codes and the rules library. This is the existing Records assistant behaviour.",
		Locale:      "en-IN", Currency: "INR", Engine: "lexicon",
		QuickPrompts:     []string{"What is the PF wage ceiling?", "Prepare labour inspection registers"},
		KnowledgeEntries: []KnowledgeEntry{},
		IntentAliases:    map[string][]string{},
	},
	{
		ID: "ae-labour", CountryCode: "AE", Domain: "labour_compliance", Name: "UAE: employment records (starter)",
		Description: "UAE terminology for payroll and employment records." + starterNote,
		Locale:      "en-AE", Currency: "AED", Engine: "knowledge", Starter: true,
		QuickPrompts: []string{"What is WPS?", "Which employee documents should we keep in the UAE?"},
		KnowledgeEntries: []KnowledgeEntry{
			{ID: "ae-wps", Keywords: []string{"wps", "wage protection", "salary transfer file"}, Title: "Wage Protection System (WPS)",
				Answer:       "In the UAE many private-sector salaries are paid through the Wage Protection System (WPS). Records does not create or submit WPS salary files; it keeps your payroll records and registers organised. Confirm the current requirements with official guidance and add your organisation's own process here.",
				CountryScope: "AE"},
			{ID: "ae-docs", Keywords: []string{"uae documents", "employee documents", "work permit", "labour card", "employment contract"}, Title: "Employee documents (UAE starter)",
				Answer:       "Keep each employee's contract, work permit details and payroll records together, and upload the month's payroll file to Records. This starter answer is general; replace it with your organisation's verified checklist.",
				CountryScope: "AE"},
		},
		IntentAliases: map[string][]string{"upload": {"salary sheet", "payroll sheet"}, "returns": {"wps due", "salary file due"}},
	},
	{
		ID: "sg-employment", CountryCode: "SG", Domain: "payroll_records", Name: "Singapore: employment and payroll records (starter)",
		Description: "Singapore terminology for payroll and employment records." + starterNote,
		Locale:      "en-SG", Currency: "SGD", Engine: "knowledge", Starter: true,
		QuickPrompts: []string{"What is CPF?", "What should an itemised payslip show?"},
		KnowledgeEntries: []KnowledgeEntry{
			{ID: "sg-cpf", Keywords: []string{"cpf", "central provident fund"}, Title: "Central Provident Fund (CPF)",
				Answer:       "CPF is Singapore's mandatory savings scheme, with contributions computed from wages. Records keeps the payroll data; it does not compute or submit CPF contributions. Confirm current rates with official CPF guidance and add your organisation's process here.",
				CountryScope: "SG"},
			{ID: "sg-payslip", Keywords: []string{"itemised payslip", "payslip", "key employment terms", "kets"}, Title: "Payslips and key employment terms (starter)",
				Answer:       "Singapore's Ministry of Manpower publishes what payslips and key employment terms should contain. This starter answer is general; replace it with your organisation's verified checklist.",
				CountryScope: "SG"},
		},
		IntentAliases: map[string][]string{"upload": {"payroll file", "salary sheet"}},
	},
	{
		ID: "uk-employment", CountryCode: "GB", Domain: "hr_ops", Name: "United Kingdom: employment records (starter)",
		Description: "UK terminology for payroll and HR records." + starterNote,
		Locale:      "en-GB", Currency: "GBP", Engine: "knowledge", Starter: true,
		QuickPrompts: []string{"What is RTI payroll reporting?", "What records support right to work checks?"},
		KnowledgeEntries: []KnowledgeEntry{
			{ID: "uk-rti", Keywords: []string{"rti", "real time information", "hmrc", "payroll reporting"}, Title: "Real Time Information (RTI)",
				Answer:       "UK employers report pay to HMRC through Real Time Information (RTI) from their payroll software. Records does not submit RTI; it keeps your payroll records organised. Confirm current requirements with HMRC guidance and add your organisation's process here.",
				CountryScope: "GB"},
			{ID: "uk-rtw", Keywords: []string{"right to work", "rtw check", "holiday pay"}, Title: "Right to work and holiday records (starter)",
				Answer:       "Keep evidence of right to work checks and holiday records with each employee's file. This starter answer is general; replace it with your organisation's verified checklist.",
				CountryScope: "GB"},
		},
		IntentAliases: map[string][]string{"upload": {"payroll file"}, "returns": {"submission due"}},
	},
}

var builtinPackIndex = func() map[string]MySpacePack {
	m := map[string]MySpacePack{}
	for _, p := range builtinPacks {
		m[p.ID] = p
	}
	return m
}()

// clonePack deep-copies a pack so callers cannot change the registry.
func clonePack(p MySpacePack) MySpacePack {
	b, _ := json.Marshal(p)
	var c MySpacePack
	_ = json.Unmarshal(b, &c)
	if c.IntentAliases == nil {
		c.IntentAliases = map[string][]string{}
	}
	if c.KnowledgeEntries == nil {
		c.KnowledgeEntries = []KnowledgeEntry{}
	}
	if c.QuickPrompts == nil {
		c.QuickPrompts = []string{}
	}
	for i := range c.KnowledgeEntries {
		c.KnowledgeEntries[i].PackID = c.ID
	}
	return c
}

// MySpacePackCatalog lists every built-in pack (deep copies).
func MySpacePackCatalog() []MySpacePack {
	out := make([]MySpacePack, 0, len(builtinPacks))
	for _, p := range builtinPacks {
		out = append(out, clonePack(p))
	}
	return out
}

// DefaultMySpaceConfig is what an organisation with no stored entry gets.
func DefaultMySpaceConfig() MySpaceConfig {
	return MySpaceConfig{EnabledPacks: []string{"global-core", "in-labour"}, DefaultCountry: "IN", DefaultLocale: "en-IN",
		AssistantMode: assistantModeRules, FallbackToRules: true,
		CustomPrompts: []string{}, CustomKnowledge: []KnowledgeEntry{}, DisabledIntents: []string{}}
}

func (c *MySpaceConfig) fill() {
	if c.EnabledPacks == nil {
		c.EnabledPacks = []string{}
	}
	if c.CustomPrompts == nil {
		c.CustomPrompts = []string{}
	}
	if c.CustomKnowledge == nil {
		c.CustomKnowledge = []KnowledgeEntry{}
	}
	if c.DisabledIntents == nil {
		c.DisabledIntents = []string{}
	}
	if c.AssistantMode == "" {
		c.AssistantMode = assistantModeRules
	}
}

// mySpaceConfigFor returns the organisation's stored config or the defaults.
func (s *Server) mySpaceConfigFor(orgID string) MySpaceConfig {
	c := DefaultMySpaceConfig()
	_ = s.repo.AdminRead(func(st *adminState) {
		if x, ok := st.MySpace[orgID]; ok {
			c = x
		}
	})
	c.fill()
	return c
}

// MySpaceEffective is the merged view the browser uses.
type MySpaceEffective struct {
	Config          MySpaceConfig       `json:"config"`
	Packs           []MySpacePack       `json:"packs"`   // active packs, resolved
	Catalog         []MySpacePack       `json:"catalog"` // every built-in pack
	QuickPrompts    []string            `json:"quick_prompts"`
	CustomPrompts   []string            `json:"custom_prompts"`
	Knowledge       []KnowledgeEntry    `json:"knowledge"`
	IntentAliases   map[string][]string `json:"intent_aliases"`
	DisabledIntents []string            `json:"disabled_intents"`
	Locale          string              `json:"locale"`
	Currency        string              `json:"currency"`
	Engine          string              `json:"engine"` // the provider that answers now
	ProviderStatus  string              `json:"provider_status"`
	Intents         []string            `json:"intents"`
	CanEdit         bool                `json:"can_edit"`
	Limits          map[string]int      `json:"limits"`
	// LLMAvailable says whether the server has an LLM provider configured
	// (RECORDS_LLM_*). Only this boolean is exposed: never the URL, model or key.
	LLMAvailable bool `json:"llm_available"`
}

// resolveMySpace merges the enabled packs and the organisation's custom
// entries. Unknown pack ids in old stored data are skipped; global-core is
// always included first.
func resolveMySpace(cfg MySpaceConfig) MySpaceEffective {
	cfg.fill()
	ids := []string{"global-core"}
	for _, id := range cfg.EnabledPacks {
		if id != "global-core" {
			ids = append(ids, id)
		}
	}
	eff := MySpaceEffective{Config: cfg, Packs: []MySpacePack{}, Catalog: MySpacePackCatalog(), QuickPrompts: []string{},
		CustomPrompts: append([]string{}, cfg.CustomPrompts...), Knowledge: []KnowledgeEntry{}, IntentAliases: map[string][]string{},
		DisabledIntents: append([]string{}, cfg.DisabledIntents...), Locale: cfg.DefaultLocale, Intents: append([]string{}, mySpaceIntents...),
		Limits: map[string]int{"packs": mySpaceMaxPacks, "custom_prompts": mySpaceMaxPrompts, "prompt_length": mySpaceMaxPromptLen,
			"custom_knowledge": mySpaceMaxKnowledge, "keywords": mySpaceMaxKeywords, "answer_length": mySpaceMaxAnswerLen, "links": mySpaceMaxLinks}}
	seenPrompt := map[string]bool{}
	seenAlias := map[string]map[string]bool{}
	for _, id := range ids {
		p, ok := builtinPackIndex[id]
		if !ok {
			continue
		}
		p = clonePack(p)
		eff.Packs = append(eff.Packs, p)
		if p.Engine == "knowledge" {
			for _, q := range p.QuickPrompts {
				if !seenPrompt[q] {
					seenPrompt[q] = true
					eff.QuickPrompts = append(eff.QuickPrompts, q)
				}
			}
		}
		eff.Knowledge = append(eff.Knowledge, p.KnowledgeEntries...)
		for intent, terms := range p.IntentAliases {
			if seenAlias[intent] == nil {
				seenAlias[intent] = map[string]bool{}
			}
			for _, t := range terms {
				if !seenAlias[intent][t] {
					seenAlias[intent][t] = true
					eff.IntentAliases[intent] = append(eff.IntentAliases[intent], t)
				}
			}
		}
		if eff.Currency == "" && p.CountryCode == cfg.DefaultCountry {
			eff.Currency = p.Currency
		}
	}
	for _, k := range cfg.CustomKnowledge {
		k.PackID = "org"
		eff.Knowledge = append(eff.Knowledge, k)
	}
	eff.Engine, eff.ProviderStatus = engineStatus(cfg)
	eff.LLMAvailable = LLMAvailable()
	return eff
}

// ---------- assistant provider contract ----------

// AssistantRequest is one question, scoped to one organisation and user.
// Config and Packs are that organisation's own; nothing from another tenant
// is ever placed here.
type AssistantRequest struct {
	OrgID   string
	UserID  string
	Text    string
	Country string
	Locale  string
	Config  MySpaceConfig
	Packs   []MySpacePack
	// Knowledge is the merged pack + custom knowledge of the same organisation.
	Knowledge     []KnowledgeEntry
	IntentAliases map[string][]string
}

// AssistantResponse is a provider's answer: an intent the browser can run
// with real API calls, or a knowledge answer.
type AssistantResponse struct {
	Intent      string   `json:"intent"`
	KnowledgeID string   `json:"knowledge_id,omitempty"`
	PackID      string   `json:"pack_id,omitempty"`
	Title       string   `json:"title,omitempty"`
	Text        string   `json:"text,omitempty"`
	Matched     []string `json:"matched"`
	Score       int      `json:"score"`
	Provider    string   `json:"provider"`
	// LLM answers only: the cited knowledge ids of the same organisation,
	// links taken from those entries, and whether the model found the answer
	// in the active packs.
	Sources  []string        `json:"sources,omitempty"`
	Links    []KnowledgeLink `json:"links,omitempty"`
	Grounded *bool           `json:"grounded,omitempty"`
}

// AssistantProvider answers a MySpace question. Implementations must use only
// the request's own data (tenant isolation) and must not log the text.
type AssistantProvider interface {
	Name() string
	Resolve(ctx context.Context, req AssistantRequest) (AssistantResponse, error)
}

// ErrProviderUnavailable is returned when a configured provider is not
// registered or not reachable; the caller falls back to rules when allowed.
var ErrProviderUnavailable = errors.New("myspace: assistant provider unavailable")

var (
	providersMu sync.RWMutex
	providers   = map[string]AssistantProvider{}
)

// RegisterAssistantProvider adds a provider (e.g. a future SMERA adapter)
// under its Name(). It is process-wide; the organisation's config decides
// whether it is used.
func RegisterAssistantProvider(p AssistantProvider) {
	if p == nil || !reProvider.MatchString(p.Name()) || p.Name() == "rules" {
		return
	}
	providersMu.Lock()
	providers[p.Name()] = p
	providersMu.Unlock()
}

func lookupProvider(name string) AssistantProvider {
	providersMu.RLock()
	defer providersMu.RUnlock()
	return providers[name]
}

// engineStatus names the provider that answers for this config and why.
func engineStatus(cfg MySpaceConfig) (string, string) {
	if cfg.AssistantMode == assistantModeRules || !cfg.ProviderEnabled || cfg.ProviderName == "" {
		return "rules", "rules_only"
	}
	if lookupProvider(cfg.ProviderName) == nil {
		if cfg.FallbackToRules {
			return "rules", "provider_not_connected_fallback"
		}
		return "none", "provider_not_connected"
	}
	if cfg.AssistantMode == assistantModeHybrid {
		return cfg.ProviderName, "hybrid"
	}
	return cfg.ProviderName, "connected"
}

// RuleBasedProvider matches the question against the request's knowledge
// keywords and intent aliases. Deterministic; no network.
type RuleBasedProvider struct{}

func (RuleBasedProvider) Name() string { return "rules" }

var reNonWord = regexp.MustCompile(`[^\p{L}\p{N}&%]+`)

func normaliseWords(s string) string {
	return " " + strings.Join(strings.Fields(reNonWord.ReplaceAllString(strings.ToLower(s), " ")), " ") + " "
}

func (RuleBasedProvider) Resolve(ctx context.Context, req AssistantRequest) (AssistantResponse, error) {
	if err := ctx.Err(); err != nil {
		return AssistantResponse{}, err
	}
	text := normaliseWords(req.Text)
	out := AssistantResponse{Intent: "unknown", Matched: []string{}, Provider: "rules"}
	disabled := map[string]bool{}
	for _, d := range req.Config.DisabledIntents {
		disabled[d] = true
	}
	// knowledge: 6 points per keyword phrase; custom entries win ties, then the default country
	bestScore, best := 0, -1
	var bestMatched []string
	for i, k := range req.Knowledge {
		score := 0
		var matched []string
		for _, kw := range k.Keywords {
			n := strings.TrimSpace(normaliseWords(kw))
			if n != "" && strings.Contains(text, " "+n+" ") {
				score += 6
				matched = append(matched, kw)
			}
		}
		if len(matched) < mySpaceKnowledgeMinHits {
			continue
		}
		if k.PackID == "org" {
			score += 2
		}
		if k.CountryScope == req.Country {
			score++
		}
		if score > bestScore {
			bestScore, best, bestMatched = score, i, matched
		}
	}
	// intent aliases: 6 points per alias
	aliasIntent, aliasScore := "", 0
	var aliasMatched []string
	intents := make([]string, 0, len(req.IntentAliases))
	for k := range req.IntentAliases {
		intents = append(intents, k)
	}
	sort.Strings(intents)
	for _, intent := range intents {
		if disabled[intent] {
			continue
		}
		score := 0
		var matched []string
		for _, a := range req.IntentAliases[intent] {
			n := strings.TrimSpace(normaliseWords(a))
			if n != "" && strings.Contains(text, " "+n+" ") {
				score += 6
				matched = append(matched, a)
			}
		}
		if score > aliasScore {
			aliasIntent, aliasScore, aliasMatched = intent, score, matched
		}
	}
	if best >= 0 && !disabled["knowledge"] && bestScore >= aliasScore {
		k := req.Knowledge[best]
		out.Intent, out.KnowledgeID, out.PackID, out.Title, out.Text, out.Matched, out.Score = "knowledge", k.ID, k.PackID, k.Title, k.Answer, bestMatched, bestScore
		return out, nil
	}
	if aliasIntent != "" {
		out.Intent, out.Matched, out.Score = aliasIntent, aliasMatched, aliasScore
	}
	return out, nil
}

// ---------- validation ----------

type mySpaceFieldErrors map[string]string

func (f mySpaceFieldErrors) apiError() *apiError {
	if len(f) == 0 {
		return nil
	}
	msg := "MySpace settings are not valid."
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	msg += " " + keys[0] + ": " + f[keys[0]]
	return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: msg, Extra: map[string]any{"fields": map[string]string(f)}}
}

func msClean(s string) string { return strings.Join(strings.Fields(s), " ") }

func okLen(s string, max int) bool { return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max }

func validHref(h string) bool {
	if !okLen(h, mySpaceMaxHrefLen) || strings.ContainsAny(h, " \t\r\n\"'<>") {
		return false
	}
	if strings.HasPrefix(h, "/") && !strings.HasPrefix(h, "//") {
		return true
	}
	return strings.HasPrefix(h, "https://") && len(h) > len("https://")
}

func slugID(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// validateKnowledge cleans and checks custom entries in place.
func validateKnowledge(in []KnowledgeEntry, errs mySpaceFieldErrors) []KnowledgeEntry {
	if len(in) > mySpaceMaxKnowledge {
		errs["custom_knowledge"] = "At most 50 custom questions and answers."
		return nil
	}
	out := make([]KnowledgeEntry, 0, len(in))
	ids := map[string]bool{}
	for i, k := range in {
		at := func(f string) string { return "custom_knowledge[" + itoa(i) + "]." + f }
		k.Title, k.Answer = msClean(k.Title), strings.TrimSpace(k.Answer)
		if k.Title == "" || !okLen(k.Title, mySpaceMaxTitleLen) {
			errs[at("title")] = "A title of 1 to 120 characters is required."
		}
		if k.Answer == "" || !okLen(k.Answer, mySpaceMaxAnswerLen) {
			errs[at("answer")] = "An answer of 1 to 2000 characters is required."
		}
		kws := []string{}
		seen := map[string]bool{}
		for _, w := range k.Keywords {
			w = strings.ToLower(msClean(w))
			if w == "" || seen[w] {
				continue
			}
			if !okLen(w, mySpaceMaxKeywordLen) {
				errs[at("keywords")] = "Each keyword is at most 60 characters."
			}
			seen[w] = true
			kws = append(kws, w)
		}
		if len(kws) == 0 || len(kws) > mySpaceMaxKeywords {
			errs[at("keywords")] = "Give 1 to 12 keywords or phrases that should bring up this answer."
		}
		k.Keywords = kws
		if len(k.Links) > mySpaceMaxLinks {
			errs[at("links")] = "At most 5 links."
		}
		for j := range k.Links {
			k.Links[j].Label, k.Links[j].Href = msClean(k.Links[j].Label), strings.TrimSpace(k.Links[j].Href)
			if k.Links[j].Label == "" || !okLen(k.Links[j].Label, mySpaceMaxLinkLabelLen) || !validHref(k.Links[j].Href) {
				errs[at("links")] = "Each link needs a label and an in-app path (/records/...) or an https:// address."
			}
		}
		k.CountryScope = strings.ToUpper(strings.TrimSpace(k.CountryScope))
		if k.CountryScope == "" {
			k.CountryScope = "GLOBAL"
		}
		if !validCountry(k.CountryScope) {
			errs[at("country_scope")] = "Use a two-letter ISO country code (AE, GB, IN, SG, US...) or GLOBAL."
		}
		k.ID = strings.ToLower(strings.TrimSpace(k.ID))
		if k.ID == "" {
			base := slugID(k.Title)
			if base == "" {
				base = "entry"
			}
			k.ID = "org-" + base
			for n := 2; ids[k.ID]; n++ {
				k.ID = "org-" + base + "-" + itoa(n)
			}
		}
		if !reEntryID.MatchString(k.ID) {
			errs[at("id")] = "Use lower-case letters, digits, - or _ (up to 60)."
		} else if ids[k.ID] {
			errs[at("id")] = "Each entry needs a different id."
		}
		ids[k.ID] = true
		k.PackID = ""
		out = append(out, k)
	}
	return out
}

// mySpacePutAllowed are the only keys PUT accepts; anything else (an API key,
// a secret, an endpoint) is refused so no secret is ever stored or echoed.
var mySpacePutAllowed = map[string]bool{"enabled_packs": true, "default_country": true, "default_locale": true, "assistant_mode": true,
	"provider_name": true, "provider_enabled": true, "fallback_to_rules": true, "custom_prompts": true, "custom_knowledge": true,
	"disabled_intents": true, "reset": true}

type mySpacePut struct {
	EnabledPacks    *[]string         `json:"enabled_packs"`
	DefaultCountry  *string           `json:"default_country"`
	DefaultLocale   *string           `json:"default_locale"`
	AssistantMode   *string           `json:"assistant_mode"`
	ProviderName    *string           `json:"provider_name"`
	ProviderEnabled *bool             `json:"provider_enabled"`
	FallbackToRules *bool             `json:"fallback_to_rules"`
	CustomPrompts   *[]string         `json:"custom_prompts"`
	CustomKnowledge *[]KnowledgeEntry `json:"custom_knowledge"`
	DisabledIntents *[]string         `json:"disabled_intents"`
	Reset           bool              `json:"reset"`
}

// applyMySpacePut validates req against cur and returns the next config.
func applyMySpacePut(cur MySpaceConfig, req mySpacePut) (MySpaceConfig, *apiError) {
	errs := mySpaceFieldErrors{}
	next := cur
	if req.Reset {
		next = DefaultMySpaceConfig()
	}
	if req.EnabledPacks != nil {
		ids := []string{"global-core"}
		seen := map[string]bool{"global-core": true}
		for _, id := range *req.EnabledPacks {
			id = strings.ToLower(strings.TrimSpace(id))
			if seen[id] {
				continue
			}
			if _, ok := builtinPackIndex[id]; !ok {
				errs["enabled_packs"] = "Unknown pack " + truncate(id, 40) + ". Choose packs from GET /myspace/packs."
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
		if len(ids) > mySpaceMaxPacks {
			errs["enabled_packs"] = "At most 12 packs."
		}
		next.EnabledPacks = ids
	}
	if req.DefaultCountry != nil {
		c := strings.ToUpper(strings.TrimSpace(*req.DefaultCountry))
		if c == "UK" {
			c = "GB" // ISO 3166-1 code for the United Kingdom
		}
		if !validCountry(c) {
			errs["default_country"] = "Use a two-letter ISO country code (AE, GB, IN, SG, US...) or GLOBAL."
		}
		next.DefaultCountry = c
	}
	if req.DefaultLocale != nil {
		l := strings.TrimSpace(*req.DefaultLocale)
		if !reLocale.MatchString(l) {
			errs["default_locale"] = "Use a locale such as en-IN, en-GB, en-US or en-AE."
		}
		next.DefaultLocale = l
	}
	if req.AssistantMode != nil {
		m := strings.TrimSpace(*req.AssistantMode)
		if m != assistantModeRules && m != assistantModeHybrid && m != assistantModeLLM {
			errs["assistant_mode"] = "assistant_mode must be rule_based, hybrid or llm_provider."
		}
		next.AssistantMode = m
	}
	if req.ProviderName != nil {
		n := strings.ToLower(strings.TrimSpace(*req.ProviderName))
		if n != "" && !reProvider.MatchString(n) {
			errs["provider_name"] = "Use a short provider name (letters, digits, - or _)."
		}
		next.ProviderName = n
	}
	if req.ProviderEnabled != nil {
		next.ProviderEnabled = *req.ProviderEnabled
	}
	if req.FallbackToRules != nil {
		next.FallbackToRules = *req.FallbackToRules
	}
	if next.ProviderEnabled && next.ProviderName == "" {
		errs["provider_name"] = "Name the provider before enabling it."
	}
	if next.AssistantMode == assistantModeRules {
		next.ProviderEnabled = false
	}
	if req.CustomPrompts != nil {
		out := []string{}
		seen := map[string]bool{}
		for _, p := range *req.CustomPrompts {
			p = msClean(p)
			if p == "" || seen[p] {
				continue
			}
			if !okLen(p, mySpaceMaxPromptLen) {
				errs["custom_prompts"] = "Each quick prompt is at most 140 characters."
			}
			seen[p] = true
			out = append(out, p)
		}
		if len(out) > mySpaceMaxPrompts {
			errs["custom_prompts"] = "At most 12 quick prompts."
		}
		next.CustomPrompts = out
	}
	if req.CustomKnowledge != nil {
		next.CustomKnowledge = validateKnowledge(*req.CustomKnowledge, errs)
	}
	if req.DisabledIntents != nil {
		out := []string{}
		seen := map[string]bool{}
		for _, d := range *req.DisabledIntents {
			d = strings.TrimSpace(d)
			if seen[d] {
				continue
			}
			if !isMySpaceIntent(d) {
				errs["disabled_intents"] = "Unknown intent " + truncate(d, 40) + "."
				continue
			}
			seen[d] = true
			out = append(out, d)
		}
		next.DisabledIntents = out
	}
	if e := errs.apiError(); e != nil {
		return cur, e
	}
	next.fill()
	return next, nil
}

// ---------- handlers ----------

func (s *Server) mySpaceView(a *authCtx) MySpaceEffective {
	eff := resolveMySpace(s.mySpaceConfigFor(a.Org.ID))
	eff.CanEdit = a.can("organization.manage")
	return eff
}

// GET /myspace/config (workspace.read): the effective config for the caller's
// organisation. No secrets: only the provider's name and switches are shown.
func (s *Server) handleGetMySpaceConfig(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, s.mySpaceView(a))
	return nil
}

// GET /myspace/packs (workspace.read): the built-in pack catalogue.
func (s *Server) handleGetMySpacePacks(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"packs": MySpacePackCatalog()})
	return nil
}

var mySpaceMu sync.Mutex // serialises config read-modify-write per server

// PUT /myspace/config (organization.manage): partial update; only the keys
// sent change. {"reset": true} restores the defaults.
func (s *Server) handlePutMySpaceConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var raw map[string]json.RawMessage
	if e := decodeJSON(r, &raw); e != nil {
		return e
	}
	if raw == nil {
		return errf(http.StatusBadRequest, "invalid_json", "body must be a JSON object")
	}
	for k := range raw {
		if !mySpacePutAllowed[k] {
			return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "Unknown field " + truncate(k, 40) + ". Provider keys and secrets are never stored here.",
				Extra: map[string]any{"fields": map[string]string{k: "Not a MySpace setting."}}}
		}
	}
	if len(raw) == 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "Send at least one MySpace setting, or reset.",
			Extra: map[string]any{"fields": map[string]string{"enabled_packs": "Send at least one setting."}}}
	}
	b, _ := json.Marshal(raw)
	var req mySpacePut
	if err := json.Unmarshal(b, &req); err != nil {
		return errf(http.StatusBadRequest, "invalid_json", "invalid JSON body: %v", err)
	}
	now := s.now()
	mySpaceMu.Lock()
	var next MySpaceConfig
	var verr *apiError
	err := s.repo.AdminMutate(func(st *adminState) error {
		cur := DefaultMySpaceConfig()
		if x, ok := st.MySpace[a.Org.ID]; ok {
			cur = x
		}
		cur.fill()
		n, e := applyMySpacePut(cur, req)
		if e != nil {
			verr = e
			return errMySpaceInvalid
		}
		n.UpdatedAt, n.UpdatedBy = &now, a.User.Email
		if st.MySpace == nil {
			st.MySpace = map[string]MySpaceConfig{}
		}
		st.MySpace[a.Org.ID] = n
		next = n
		return nil
	})
	mySpaceMu.Unlock()
	if verr != nil {
		return verr
	}
	if err != nil {
		return repoErr(err)
	}
	detail := "packs=" + strings.Join(next.EnabledPacks, ",") + " country=" + next.DefaultCountry + " mode=" + next.AssistantMode +
		" prompts=" + itoa(len(next.CustomPrompts)) + " knowledge=" + itoa(len(next.CustomKnowledge))
	if req.Reset {
		detail = "reset to defaults; " + detail
	}
	s.writeAudit(AuditEntry{Time: now, RequestID: newID("req_"), OrgID: a.Org.ID, ActorID: a.User.ID, ActorEmail: a.User.Email,
		ActorRole: a.Role.ID, ActorOrgID: a.User.OrgID, Method: "PUT", Route: "/myspace/config", Action: "myspace.config_update",
		SubjectID: a.Org.ID, Detail: truncate(detail, 300), Status: http.StatusOK})
	writeJSON(w, http.StatusOK, s.mySpaceView(a))
	return nil
}

var errMySpaceInvalid = errors.New("myspace: invalid config")

// POST /myspace/resolve (workspace.read, computes only): answers one
// question with the caller's organisation's assistant engine.
//
//   - rule_based (or no provider enabled): RuleBasedProvider only; no external
//     call is ever made.
//   - hybrid: the deterministic rules first; a match (an intent alias or a
//     knowledge keyword) is returned as is. Only an unmatched, open-ended
//     question goes to the configured provider.
//   - llm_provider: the configured provider answers directly.
//
// When the provider is not connected, times out or fails, the answer comes
// from the rules (provider "rule_based_fallback") if the organisation allows
// fallback, else 503. The request carries only this organisation's packs and
// knowledge; the question text is never logged.
func (s *Server) handleMySpaceResolve(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Text string `json:"text"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || !okLen(in.Text, mySpaceMaxResolveText) {
		return errf(http.StatusBadRequest, "bad_text", "text must be 1 to %d characters", mySpaceMaxResolveText)
	}
	cfg := s.mySpaceConfigFor(a.Org.ID)
	eff := resolveMySpace(cfg)
	req := AssistantRequest{OrgID: a.Org.ID, UserID: a.User.ID, Text: in.Text, Country: cfg.DefaultCountry, Locale: cfg.DefaultLocale,
		Config: cfg, Packs: eff.Packs, Knowledge: eff.Knowledge, IntentAliases: eff.IntentAliases}
	res, err := resolveWithMode(r.Context(), cfg, req)
	if err != nil {
		return errf(http.StatusServiceUnavailable, "provider_unavailable", "the configured assistant provider is not available and fallback to rules is off")
	}
	if res.Matched == nil {
		res.Matched = []string{}
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

// resolveWithMode applies the organisation's assistant mode (see
// handleMySpaceResolve). It returns ErrProviderUnavailable only when the
// provider cannot answer and fallback to rules is off.
func resolveWithMode(ctx context.Context, cfg MySpaceConfig, req AssistantRequest) (AssistantResponse, error) {
	rules := RuleBasedProvider{}
	if cfg.AssistantMode == assistantModeRules || !cfg.ProviderEnabled || cfg.ProviderName == "" {
		return rules.Resolve(ctx, req)
	}
	if cfg.AssistantMode == assistantModeHybrid {
		rr, err := rules.Resolve(ctx, req)
		if err != nil {
			return AssistantResponse{}, err
		}
		if rr.Intent != "unknown" && rr.Score > 0 {
			return rr, nil // a deterministic match: no external call
		}
	}
	fallback := func() (AssistantResponse, error) {
		if !cfg.FallbackToRules {
			return AssistantResponse{}, ErrProviderUnavailable
		}
		// the provider's own deadline may have expired; the rules need only the request
		rr, err := rules.Resolve(context.WithoutCancel(ctx), req)
		if err != nil {
			return AssistantResponse{}, err
		}
		rr.Provider = ProviderRuleFallback
		return rr, nil
	}
	p := lookupProvider(cfg.ProviderName)
	if p == nil {
		return fallback()
	}
	res, err := p.Resolve(ctx, req)
	if err != nil {
		return fallback()
	}
	if res.Provider == "" {
		res.Provider = p.Name()
	}
	return res, nil
}

func (s *Server) registerMySpaceConfigRoutes(rt *router) {
	rt.addCap("GET", "/myspace/config", "workspace.read", s.handleGetMySpaceConfig)
	rt.addCap("PUT", "/myspace/config", "organization.manage", s.handlePutMySpaceConfig)
	rt.addCap("GET", "/myspace/packs", "workspace.read", s.handleGetMySpacePacks)
	rt.addCap("POST", "/myspace/resolve", "workspace.read", s.handleMySpaceResolve)
}
