// MySpace beyond India: pack-driven intents, knowledge answers and chips
// from GET /myspace/config (backend/platform/myspace_config.go), the admin
// settings panel (PUT), fallback to the built-in India behaviour, and
// backward compatibility with every India intent.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mountAt as mountRaw, settle, apiCalls} from '../src/v2/testing/harness.js';
import {mockMySpaceView, MOCK_DEFAULT_CONFIG} from '../src/v2/testing/mockApi.js';
import {parse} from '../src/v2/assistant.js';
import {applyPackConfig, resetPackConfig, packState, indiaEnabled, packSummary, extraPrompts} from '../src/v2/myspace-packs.js';

beforeEach(() => { vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 9, 19, 10, 0, 0)}); resetPackConfig(); });
const mounted = [];
afterEach(() => { while (mounted.length) { try { mounted.pop().unmount(); } catch { /* gone */ } } vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetPackConfig(); });
const mountAt = async (...a) => { const r = await mountRaw(...a); mounted.push(r.w); return r; };

const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read'];
const ADMIN = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write'];
const ORG_ADMIN = [...ADMIN, 'organization.manage', 'location.manage', 'access.manage'];
const me = (caps, role = 'company_admin', label = 'Company administrator') => ({me: {role, role_label: label, workspace: 'company', capabilities: caps, location_ids: []}});
const view = cfg => mockMySpaceView({myspace: {...MOCK_DEFAULT_CONFIG(), ...cfg}});
const UAE = {enabled_packs: ['global-core', 'ae-labour'], default_country: 'AE', default_locale: 'en-AE'};

async function ask(w, text) {
  const ta = w.find('textarea#ms-ask');
  await ta.setValue(text);
  await ta.trigger('keydown', {key: 'Enter'});
  await settle(20);
}
const lastAssistant = w => w.findAll('[data-test=msg-assistant]').at(-1);
const chipTexts = w => w.findAll('.r-ms-sugg button').map(b => b.text());

// ---- pure: parse with packs ----
const INDIA_CASES = [
  ["What's due this month?", 'returns'],
  ['check my data for September 2026', 'validate'],
  ['what is the pf wage ceiling', 'explain'],
  ['upload new data', 'upload'],
  ['how do I use this portal', 'portal'],
  ['request help from karma', 'karma_help'],
  ['asdf qwerty', 'unknown'],
];

test('built-in defaults (no config loaded) are the India behaviour', () => {
  expect(packState().source).toBe('builtin');
  expect(indiaEnabled()).toBe(true);
  for (const [text, intent] of INDIA_CASES) expect(parse(text).intent, text).toBe(intent);
  expect(packSummary()).toBe('India · Global');
});

test('default server config keeps every India intent; pack knowledge only fills gaps', () => {
  applyPackConfig(view({}));
  expect(packState().source).toBe('server');
  for (const [text, intent] of INDIA_CASES) expect(parse(text).intent, text).toBe(intent);
  const p = parse('is this legal advice?');
  expect(p.intent).toBe('knowledge');
  expect(p.entities.knowledgeId).toBe('gc-legal');
  expect(extraPrompts()).toEqual({custom: [], pack: []});
});

test('multi-country: UAE pack answers WPS, adds aliases and prompts; India chips switch off', () => {
  applyPackConfig(view(UAE));
  expect(indiaEnabled()).toBe(false);
  expect(packSummary()).toBe('UAE (starter) · Global');
  const p = parse('What is WPS?');
  expect(p.intent).toBe('knowledge');
  expect(p.entities.knowledgeId).toBe('ae-wps');
  expect(parse('send the salary sheet').intent).toBe('upload'); // alias from the pack
  expect(extraPrompts().pack).toEqual(['What is WPS?']);
  // the UK starter instead: RTI, not WPS
  applyPackConfig(view({enabled_packs: ['global-core', 'uk-employment'], default_country: 'GB'}));
  expect(parse('What is WPS?').intent).not.toBe('knowledge'); // the UAE answer is not active
  expect(parse('explain rti').entities.knowledgeId).toBe('uk-rti');
});

test('India + UAE together: India intents unchanged, UAE knowledge available', () => {
  applyPackConfig(view({enabled_packs: ['global-core', 'in-labour', 'ae-labour']}));
  for (const [text, intent] of INDIA_CASES) expect(parse(text).intent, text).toBe(intent);
  expect(parse('wage protection rules').intent).toBe('knowledge');
});

test('org custom knowledge overrides a weaker built-in intent; pack knowledge never does', () => {
  applyPackConfig(view({custom_knowledge: [{id: 'org-leave', title: 'Leave policy', keywords: ['leave policy'], answer: 'See the intranet.', country_scope: 'IN'}]}));
  const p = parse('where is the leave policy');
  expect(p.intent).toBe('knowledge');
  expect(p.entities.knowledgeId).toBe('org-leave');
  expect(parse('upload new data').intent).toBe('upload');
});

test('disabled intents are switched off', () => {
  applyPackConfig(view({disabled_intents: ['karma_help', 'knowledge']}));
  expect(parse('request help from karma').intent).toBe('unknown');
  expect(parse('is this legal advice?').intent).toBe('unknown');
  expect(parse("What's due this month?").intent).toBe('returns');
});

test('malformed config falls back to the defaults', () => {
  applyPackConfig(null);
  applyPackConfig({nope: true});
  expect(packState().source).toBe('builtin');
  applyPackConfig({config: {enabled_packs: []}});
  expect(packState().config.enabled_packs).toEqual(['global-core', 'in-labour']);
});

// ---- mounted MySpace ----
test('MySpace loads the config; default org shows India chips and no settings for a non-admin', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  expect(apiCalls(mock, 'GET', '/myspace/config')).toHaveLength(1);
  expect(w.find('[data-test=ms-packs]').text()).toBe('Packs: India · Global');
  expect(chipTexts(w)).toContain("What's due this month?");
  expect(chipTexts(w)).toContain('What is the PF wage ceiling?');
  expect(w.find('[data-test=ms-settings-open]').exists()).toBe(false);
  expect(apiCalls(mock, 'PUT', '/myspace/config')).toHaveLength(0);
});

test('UAE org: pack chips, a WPS knowledge card with the starter note, saved to the transcript', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), myspace: {...MOCK_DEFAULT_CONFIG(), ...UAE}});
  expect(w.find('[data-test=ms-packs]').text()).toBe('Packs: UAE (starter) · Global');
  const chips = chipTexts(w);
  expect(chips).toContain('What is WPS?');
  expect(chips).not.toContain('What is the PF wage ceiling?');
  expect(chips.some(c => c.startsWith('Prepare labour inspection'))).toBe(false);
  await ask(w, 'What is WPS?');
  const a = lastAssistant(w);
  expect(a.text()).toContain('Wage Protection System');
  expect(a.text()).toContain('UAE (starter)');
  expect(a.find('[data-test=cc-note]').text()).toContain('not legal advice');
  const saved = apiCalls(mock, 'POST', '/myspace/messages').map(c => JSON.parse(c.body));
  expect(saved.at(-1).card).toMatchObject({type: 'guide', knowledge: true, knowledgeId: 'ae-wps', packId: 'ae-labour', country: 'AE'});
});

test('custom org prompts come first and custom answers show their links', async () => {
  const myspace = {...MOCK_DEFAULT_CONFIG(), custom_prompts: ['Where is our leave policy?'],
    custom_knowledge: [{id: 'org-leave', title: 'Leave policy', keywords: ['leave policy'], answer: 'Our leave policy is on Help.', country_scope: 'IN', links: [{label: 'Open Help', href: '/records/help'}]}]};
  const {w} = await mountAt('/myspace/records', {...me(ADMIN), myspace});
  expect(chipTexts(w)[0]).toBe('Where is our leave policy?');
  await w.findAll('.r-ms-sugg button')[0].trigger('click');
  await settle(20);
  const a = lastAssistant(w);
  expect(a.text()).toContain('Our leave policy is on Help.');
  expect(a.text()).toContain('Your organisation');
  expect(a.find('[data-test=cc-links]').text()).toContain('Open Help');
  expect(a.find('[data-test=cc-note]').exists()).toBe(false);
});

test('config endpoint failing: built-in India behaviour, no error shown', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), routes: {'GET /myspace/config': () => ({status: 500, body: {error: 'down', code: 'storage_error'}, headers: {}})}});
  expect(apiCalls(mock, 'GET', '/myspace/config')).toHaveLength(1);
  expect(w.find('[data-test=ms-packs]').text()).toBe('Packs: India · Global');
  expect(chipTexts(w)).toContain('What is the PF wage ceiling?');
  await ask(w, "what's due this month?");
  expect(lastAssistant(w).text()).not.toContain('That did not work');
});

test('organisation admin switches to UAE in MySpace settings; the chat follows', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ORG_ADMIN));
  const open = w.find('[data-test=ms-settings-open]');
  expect(open.exists()).toBe(true);
  await open.trigger('click');
  await settle();
  const panel = w.find('[data-test=ms-settings]');
  expect(panel.find('[data-test=pack-global-core]').element.disabled).toBe(true);
  await panel.find('[data-test=pack-in-labour]').setValue(false);
  await panel.find('[data-test=pack-ae-labour]').setValue(true);
  await panel.find('[data-test=ms-country]').setValue('AE');
  expect(panel.find('[data-test=ms-locale]').element.value).toBe('en-AE');
  await panel.find('[data-test=ms-prompts]').setValue('Our payroll calendar');
  await panel.find('[data-test=ms-add-kb]').trigger('click');
  const kb = panel.find('[data-test=kb-0]');
  await kb.find('input[aria-label=Title]').setValue('Payroll calendar');
  await kb.find('input[aria-label=Keywords]').setValue('payroll calendar, pay day');
  await kb.find('textarea[aria-label=Answer]').setValue('Salaries are paid on the 28th.');
  await panel.find('[data-test=ms-save]').trigger('click');
  await settle(20);
  const puts = apiCalls(mock, 'PUT', '/myspace/config').map(c => JSON.parse(c.body));
  expect(puts).toHaveLength(1);
  expect(puts[0]).toMatchObject({enabled_packs: ['global-core', 'ae-labour'], default_country: 'AE', default_locale: 'en-AE', custom_prompts: ['Our payroll calendar']});
  expect(puts[0].custom_knowledge[0]).toMatchObject({title: 'Payroll calendar', keywords: ['payroll calendar', 'pay day'], country_scope: 'AE'});
  expect(w.find('[data-test=ms-packs]').text()).toBe('Packs: UAE (starter) · Global');
  expect(chipTexts(w)[0]).toBe('Our payroll calendar');
  expect(chipTexts(w)).toContain('What is WPS?');
  await ask(w, 'when is pay day?');
  expect(lastAssistant(w).text()).toContain('Salaries are paid on the 28th.');
});

test('server says can_edit false: no settings button even with organization.manage', async () => {
  const {w, mock} = await mountAt('/myspace/records', {...me(ORG_ADMIN), myspaceCanEdit: false});
  expect(w.find('[data-test=ms-settings-open]').exists()).toBe(false);
  expect(apiCalls(mock, 'PUT', '/myspace/config')).toHaveLength(0);
});
