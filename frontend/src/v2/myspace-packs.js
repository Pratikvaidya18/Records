// MySpace packs: the organisation's active jurisdiction/domain packs and
// custom entries, as returned by GET /api/v2/myspace/config
// (backend/platform/myspace_config.go). Pure module: no API, no Vue, no DOM,
// so assistant.js stays unit-testable. chat.js loads the config and calls
// applyPackConfig; until then (or offline) the built-in defaults apply, which
// are exactly the India behaviour Records always had.
//
// Packs with engine "core" or "lexicon" are implemented by the built-in
// assistant (assistant.js LEXICON and role-aware chips). Packs with engine
// "knowledge" (UAE, Singapore, UK starters, ...) add intent aliases, quick
// prompts and knowledge answers. Org custom entries come last and win ties.

export const DEFAULT_PACKS = ['global-core', 'in-labour'];
export const INDIA_PACK = 'in-labour';
export const ORG_PACK = 'org';

function defaults() {
  return {
    loaded: false,
    source: 'builtin', // builtin | server
    config: {enabled_packs: [...DEFAULT_PACKS], default_country: 'IN', default_locale: 'en-IN', assistant_mode: 'rule_based', provider_enabled: false, fallback_to_rules: true, custom_prompts: [], custom_knowledge: [], disabled_intents: []},
    packs: [
      {id: 'global-core', country_code: 'GLOBAL', domain: 'general', name: 'Global core', engine: 'core', always_on: true, quick_prompts: [], knowledge_entries: [], intent_aliases: {}},
      {id: 'in-labour', country_code: 'IN', domain: 'labour_compliance', name: 'India: labour compliance and registers', locale: 'en-IN', currency: 'INR', engine: 'lexicon', quick_prompts: [], knowledge_entries: [], intent_aliases: {}},
    ],
    catalog: [],
    quickPrompts: [],
    customPrompts: [],
    knowledge: [],
    intentAliases: {},
    disabledIntents: [],
    locale: 'en-IN',
    currency: 'INR',
    engine: 'rules',
    providerStatus: 'rules_only',
    llmAvailable: false, // the server has an LLM provider (RECORDS_LLM_*); never the URL, model or key
    canEdit: false,
    limits: {},
    version: 0,
  };
}

const state = defaults();

/** The current pack state (read-only by convention). */
export function packState() { return state; }

const list = v => (Array.isArray(v) ? v : []);
const strList = v => list(v).filter(x => typeof x === 'string' && x.trim()).map(x => x.trim());

/** Apply a GET/PUT /myspace/config response. Unknown or malformed parts fall back to defaults. */
export function applyPackConfig(resp) {
  if (!resp || typeof resp !== 'object' || !resp.config) return state;
  const d = defaults();
  const cfg = {...d.config, ...resp.config};
  cfg.enabled_packs = strList(cfg.enabled_packs);
  if (!cfg.enabled_packs.length) cfg.enabled_packs = [...DEFAULT_PACKS];
  const aliases = {};
  for (const [k, v] of Object.entries(resp.intent_aliases || {})) { const t = strList(v); if (t.length) aliases[k] = t; }
  Object.assign(state, {
    loaded: true,
    source: 'server',
    config: cfg,
    packs: list(resp.packs).length ? list(resp.packs) : d.packs,
    catalog: list(resp.catalog),
    quickPrompts: strList(resp.quick_prompts),
    customPrompts: strList(resp.custom_prompts ?? cfg.custom_prompts),
    knowledge: list(resp.knowledge).filter(k => k && k.id && list(k.keywords).length && k.answer),
    intentAliases: aliases,
    disabledIntents: strList(resp.disabled_intents ?? cfg.disabled_intents),
    locale: resp.locale || cfg.default_locale || d.locale,
    currency: resp.currency || '',
    engine: resp.engine || 'rules',
    providerStatus: resp.provider_status || 'rules_only',
    llmAvailable: resp.llm_available === true,
    canEdit: resp.can_edit === true,
    limits: resp.limits || {},
    version: state.version + 1,
  });
  return state;
}

/** Back to the built-in defaults (tests, sign-out). */
export function resetPackConfig() {
  const v = state.version;
  Object.assign(state, defaults(), {version: v + 1});
  return state;
}

/** Modes that may ask the server (POST /myspace/resolve) when the local rules do not match. */
export const HYBRID_MODES = ['hybrid', 'llm_provider'];
export const LLM_PROVIDER = 'llm';
/** True when the organisation opted in to the hybrid/LLM assistant (loaded from the server). */
export function hybridEnabled() {
  return state.source === 'server' && HYBRID_MODES.includes(state.config.assistant_mode) && state.config.provider_enabled === true;
}

export const indiaEnabled = () => state.config.enabled_packs.includes(INDIA_PACK);
export const intentDisabled = id => state.disabledIntents.includes(id);
export const aliasTermsFor = id => state.intentAliases[id] || [];
export const packById = id => state.packs.find(p => p.id === id) || state.catalog.find(p => p.id === id) || null;

/** Quick prompts beyond the built-in role-aware chips: the org's own first, then knowledge packs'. */
export function extraPrompts() {
  return {custom: [...state.customPrompts], pack: [...state.quickPrompts]};
}

/** Short label for the active packs: "India · UAE (starter) · Global". */
export function packSummary() {
  const names = state.packs.filter(p => p.id !== 'global-core').map(p => shortName(p));
  names.push('Global');
  return names.join(' · ');
}
export function shortName(p) {
  const n = String(p?.name || p?.id || '').split(':')[0].trim();
  return p?.starter ? n + ' (starter)' : n;
}
