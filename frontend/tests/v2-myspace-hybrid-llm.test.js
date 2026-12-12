// MySpace hybrid assistant: chat.js asks POST /myspace/resolve only when the
// organisation opted in (assistant_mode hybrid/llm_provider with the server's
// LLM provider enabled) and the local rules did not match; rule_based never
// calls it; any server failure keeps the local fallback. MySpaceSettings
// shows llm_available and switches rule_based <-> hybrid without secrets.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mountAt as mountRaw, settle, apiCalls} from '../src/v2/testing/harness.js';
import {mockMySpaceView, MOCK_DEFAULT_CONFIG} from '../src/v2/testing/mockApi.js';
import {applyPackConfig, resetPackConfig, packState, hybridEnabled} from '../src/v2/myspace-packs.js';
import {AI_LINE} from '../src/v2/chat.js';
import {parse} from '../src/v2/assistant.js';

beforeEach(() => { vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 9, 19, 10, 0, 0)}); resetPackConfig(); });
const mounted = [];
afterEach(() => { while (mounted.length) { try { mounted.pop().unmount(); } catch { /* gone */ } } vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetPackConfig(); });
const mountAt = async (...a) => { const r = await mountRaw(...a); mounted.push(r.w); return r; };

const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read'];
const ADMIN = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write'];
const ORG_ADMIN = [...ADMIN, 'organization.manage', 'location.manage', 'access.manage'];
const me = caps => ({me: {role: 'company_admin', role_label: 'Company administrator', workspace: 'company', capabilities: caps, location_ids: []}});
const HYBRID = {...MOCK_DEFAULT_CONFIG(), assistant_mode: 'hybrid', provider_name: 'llm', provider_enabled: true, fallback_to_rules: true};
const OPEN_Q = 'How should we onboard seasonal staff?';
const AI_REPLY = {intent: 'answer', provider: 'llm', title: 'Night shift approvals', text: 'Your organisation requires two approvers for night shifts.', matched: [], score: 0,
  sources: ['gc-legal'], links: [{label: 'Help', href: '/records/help'}, {label: 'Bad', href: 'javascript:alert(1)'}], grounded: true};
const reply = body => () => ({status: 200, body, headers: {}});

async function ask(w, text) {
  const ta = w.find('textarea#ms-ask');
  await ta.setValue(text);
  await ta.trigger('keydown', {key: 'Enter'});
  await settle(20);
}
const lastAssistant = w => w.findAll('[data-test=msg-assistant]').at(-1);
const resolves = mock => apiCalls(mock, 'POST', '/myspace/resolve').map(c => JSON.parse(c.body));

test('the test questions are not matched by the local rules', () => {
  for (const q of [OPEN_Q, 'can my team treat these notes as counsel?', 'what does the release step need before I can get the file?']) expect(parse(q).intent, q).toBe('unknown');
});

test('hybridEnabled follows the server config; llm_available is read as a boolean only', () => {
  expect(hybridEnabled()).toBe(false); // built-in defaults
  applyPackConfig(mockMySpaceView({myspace: HYBRID}));
  expect(hybridEnabled()).toBe(true);
  expect(packState().llmAvailable).toBe(false);
  applyPackConfig({...mockMySpaceView({myspace: HYBRID}), llm_available: true});
  expect(packState().llmAvailable).toBe(true);
  applyPackConfig({...mockMySpaceView({myspace: HYBRID}), llm_available: 'yes'});
  expect(packState().llmAvailable).toBe(false);
  applyPackConfig(mockMySpaceView({myspace: {...HYBRID, provider_enabled: false}}));
  expect(hybridEnabled()).toBe(false);
  applyPackConfig(mockMySpaceView({myspace: {...HYBRID, assistant_mode: 'rule_based'}}));
  expect(hybridEnabled()).toBe(false);
  applyPackConfig(mockMySpaceView({myspace: {...HYBRID, assistant_mode: 'llm_provider'}}));
  expect(hybridEnabled()).toBe(true);
});

test('hybrid: an unmatched open question goes to /myspace/resolve and renders the AI answer card', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), myspace: HYBRID, llmAvailable: true, routes: {'POST /myspace/resolve': reply(AI_REPLY)}});
  await ask(w, OPEN_Q);
  expect(resolves(mock)).toEqual([{text: OPEN_Q}]);
  const a = lastAssistant(w);
  expect(a.text()).toContain('two approvers for night shifts');
  expect(a.text()).toContain('Night shift approvals');
  expect(a.text()).toContain('MySpace assistant (AI, from your packs)');
  expect(a.find('[data-test=cc-note]').text()).toBe(AI_LINE);
  const links = a.find('[data-test=cc-links]');
  expect(links.text()).toContain('Help');
  expect(links.text()).not.toContain('Bad'); // only in-app or https links
  expect(a.text()).not.toContain('I did not recognise');
});

test('hybrid: locally matched intents and pack knowledge never call /myspace/resolve', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), myspace: HYBRID, llmAvailable: true, routes: {'POST /myspace/resolve': reply(AI_REPLY)}});
  await ask(w, 'upload new data');
  await ask(w, 'is this legal advice?');
  await ask(w, 'how do I use this portal');
  expect(resolves(mock)).toHaveLength(0);
});

test('rule_based: unmatched questions keep the local fallback and never call /myspace/resolve', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), llmAvailable: true, routes: {'POST /myspace/resolve': reply(AI_REPLY)}});
  await ask(w, OPEN_Q);
  expect(resolves(mock)).toHaveLength(0);
  expect(lastAssistant(w).text()).toContain('I did not recognise that request');
});

test('hybrid: server errors, 503 and unmatched rule fallbacks end in the local fallback', async () => {
  for (const route of [
    () => ({status: 503, body: {error: 'the configured assistant provider is not available', code: 'provider_unavailable'}, headers: {}}),
    () => ({status: 500, body: {error: 'boom'}, headers: {}}),
    () => { throw new TypeError('network down'); },
    reply({intent: 'unknown', provider: 'rule_based_fallback', matched: [], score: 0}),
    reply({intent: 'answer', provider: 'llm', text: '   '}),
    reply({intent: 'prepare', provider: 'llm'}), // needs detail the server cannot give: not run
  ]) {
    const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), myspace: HYBRID, routes: {'POST /myspace/resolve': route}});
    await ask(w, OPEN_Q);
    expect(resolves(mock)).toHaveLength(1);
    const t = lastAssistant(w).text();
    expect(t).toContain('I did not recognise that request');
    expect(t).not.toContain('That did not work');
    w.unmount(); mounted.pop();
  }
});

test('hybrid: server-named knowledge and portal intents run the normal answers', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), myspace: HYBRID, routes: {'POST /myspace/resolve': reply({intent: 'knowledge', knowledge_id: 'gc-legal', pack_id: 'global-core', provider: 'llm', matched: []})}});
  await ask(w, 'can my team treat these notes as counsel?');
  expect(resolves(mock)).toHaveLength(1);
  expect(lastAssistant(w).text()).toContain('No. MySpace explains what Records holds.');
  const r2 = await mountAt('/myspace/records', {...me(ADMIN), myspace: HYBRID, routes: {'POST /myspace/resolve': reply({intent: 'gate', provider: 'llm', matched: []})}});
  await ask(r2.w, 'what does the release step need before I can get the file?');
  expect(lastAssistant(r2.w).text()).toContain('download approval gate');
});

test('hybrid answer marked not grounded says the packs do not cover it', async () => {
  const {w} = await mountAt('/myspace/records', {...me(ADMIN), myspace: HYBRID, routes: {'POST /myspace/resolve': reply({...AI_REPLY, grounded: false, sources: [], links: []})}});
  await ask(w, OPEN_Q);
  expect(lastAssistant(w).find('[data-test=cc-note]').text()).toContain('Your active packs do not cover this');
});

async function openSettings(w) {
  await w.find('[data-test=ms-settings-open]').trigger('click');
  await settle();
  return w.find('[data-test=ms-settings]');
}

test('settings: no server AI provider -> status says so and hybrid cannot be chosen', async () => {
  const {w} = await mountAt('/myspace/records', {...me(ORG_ADMIN), llmAvailable: false});
  const panel = await openSettings(w);
  expect(panel.find('[data-test=ms-llm-status]').text()).toContain('No AI provider is configured');
  expect(panel.find('[data-test=ms-mode-rules]').element.checked).toBe(true);
  expect(panel.find('[data-test=ms-mode-hybrid]').element.disabled).toBe(true);
  expect(panel.text()).not.toMatch(/api[_ ]?key|RECORDS_LLM|https?:\/\/api\./i);
});

test('settings: admin switches to hybrid and back; only mode/provider switches are sent, never secrets', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ORG_ADMIN), llmAvailable: true});
  let panel = await openSettings(w);
  expect(panel.find('[data-test=ms-llm-status]').text()).toContain('An AI provider is configured on the server');
  // a plain save leaves the engine alone
  await panel.find('[data-test=ms-save]').trigger('click');
  await settle(20);
  let puts = apiCalls(mock, 'PUT', '/myspace/config').map(c => JSON.parse(c.body));
  expect(puts[0]).not.toHaveProperty('assistant_mode');
  await panel.find('[data-test=ms-mode-hybrid]').setValue(true);
  expect(panel.find('[data-test=ms-fallback]').exists()).toBe(true);
  await panel.find('[data-test=ms-save]').trigger('click');
  await settle(20);
  puts = apiCalls(mock, 'PUT', '/myspace/config').map(c => JSON.parse(c.body));
  expect(puts[1]).toMatchObject({assistant_mode: 'hybrid', provider_name: 'llm', provider_enabled: true, fallback_to_rules: true});
  for (const p of puts) expect(Object.keys(p).filter(k => /key|secret|url|model|token/i.test(k))).toEqual([]);
  expect(hybridEnabled()).toBe(true);
  // the chat now asks the server for open questions
  await ask(w, OPEN_Q);
  expect(resolves(mock)).toHaveLength(1);
  // and back to rule-based
  panel = w.find('[data-test=ms-settings]').exists() ? w.find('[data-test=ms-settings]') : await openSettings(w);
  await panel.find('[data-test=ms-mode-rules]').setValue(true);
  await panel.find('[data-test=ms-save]').trigger('click');
  await settle(20);
  puts = apiCalls(mock, 'PUT', '/myspace/config').map(c => JSON.parse(c.body));
  expect(puts.at(-1)).toMatchObject({assistant_mode: 'rule_based'});
  expect(hybridEnabled()).toBe(false);
  await ask(w, OPEN_Q);
  expect(resolves(mock)).toHaveLength(1);
});
