// M-04 (Records Workflow, staging dd4e63b): with the UAE pack on, its own quick prompt
// "Which employee documents should we keep in the UAE?" was answered with the generic
// "recent finished bundles" repository card, because the built-in "documents" intent
// (weight 3) outranked the pack's knowledge entry ae-docs ("employee documents", 6),
// which was only used when nothing else matched.
// Fix: assistant.js parse() lets any active pack's (or the organisation's) knowledge entry
// win over a built-in intent it outscores. The fixture below mirrors every starter pack in
// backend/platform/myspace_config.go; a drift guard reads that file.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {mountAt as mountRaw, settle} from '../src/v2/testing/harness.js';
import {MOCK_DEFAULT_CONFIG} from '../src/v2/testing/mockApi.js';
import {parse} from '../src/v2/assistant.js';
import {applyPackConfig, resetPackConfig, extraPrompts} from '../src/v2/myspace-packs.js';

beforeEach(() => { vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 9, 19, 10, 0, 0)}); resetPackConfig(); });
const mounted = [];
afterEach(() => { while (mounted.length) { try { mounted.pop().unmount(); } catch { /* gone */ } } vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetPackConfig(); });
const mountAt = async (...a) => { const r = await mountRaw(...a); mounted.push(r.w); return r; };

const ANSWER = {'ae-docs': "Keep each employee's contract, work permit details and payroll records together."};
const k = (id, pack_id, keywords, title, country_scope) => ({id, pack_id, keywords, title, answer: ANSWER[id] || 'Answer for ' + title + '.', country_scope});
const PACKS = [
  {id: 'global-core', country_code: 'GLOBAL', engine: 'core', always_on: true, name: 'Global core', quick_prompts: ['How do I use this portal?', 'What documents do I need?'], intent_aliases: {},
    knowledge_entries: [
      k('gc-myspace', 'global-core', ['what is myspace', 'about myspace', 'myspace assistant'], 'What MySpace does', 'GLOBAL'),
      k('gc-packs', 'global-core', ['myspace settings', 'myspace packs', 'country pack', 'country packs', 'change country', 'jurisdiction'], 'Country and domain packs', 'GLOBAL'),
      k('gc-legal', 'global-core', ['legal advice', 'is this advice', 'can i rely'], 'Is this legal advice?', 'GLOBAL')]},
  {id: 'in-labour', country_code: 'IN', engine: 'lexicon', name: 'India: labour compliance and registers', quick_prompts: ['What is the PF wage ceiling?', 'Prepare labour inspection registers'], intent_aliases: {}, knowledge_entries: []},
  {id: 'ae-labour', country_code: 'AE', engine: 'knowledge', starter: true, name: 'UAE: employment records (starter)', quick_prompts: ['What is WPS?', 'Which employee documents should we keep in the UAE?'],
    intent_aliases: {upload: ['salary sheet', 'payroll sheet'], returns: ['wps due', 'salary file due']},
    knowledge_entries: [
      k('ae-wps', 'ae-labour', ['wps', 'wage protection', 'salary transfer file'], 'Wage Protection System (WPS)', 'AE'),
      k('ae-docs', 'ae-labour', ['uae documents', 'employee documents', 'work permit', 'labour card', 'employment contract'], 'Employee documents (UAE starter)', 'AE')]},
  {id: 'sg-employment', country_code: 'SG', engine: 'knowledge', starter: true, name: 'Singapore: employment and payroll records (starter)', quick_prompts: ['What is CPF?', 'What should an itemised payslip show?'],
    intent_aliases: {upload: ['payroll file', 'salary sheet']},
    knowledge_entries: [
      k('sg-cpf', 'sg-employment', ['cpf', 'central provident fund'], 'Central Provident Fund (CPF)', 'SG'),
      k('sg-payslip', 'sg-employment', ['itemised payslip', 'payslip', 'key employment terms', 'kets'], 'Payslips and key employment terms (starter)', 'SG')]},
  {id: 'uk-employment', country_code: 'GB', engine: 'knowledge', starter: true, name: 'United Kingdom: employment records (starter)', quick_prompts: ['What is RTI payroll reporting?', 'What records support right to work checks?'],
    intent_aliases: {upload: ['payroll file'], returns: ['submission due']},
    knowledge_entries: [
      k('uk-rti', 'uk-employment', ['rti', 'real time information', 'hmrc', 'payroll reporting'], 'Real Time Information (RTI)', 'GB'),
      k('uk-rtw', 'uk-employment', ['right to work', 'rtw check', 'holiday pay'], 'Right to work and holiday records (starter)', 'GB')]},
];
// every starter pack's quick prompt -> the entry it is written for
const PROMPT_TARGET = {
  'What is WPS?': 'ae-wps',
  'Which employee documents should we keep in the UAE?': 'ae-docs',
  'What is CPF?': 'sg-cpf',
  'What should an itemised payslip show?': 'sg-payslip',
  'What is RTI payroll reporting?': 'uk-rti',
  'What records support right to work checks?': 'uk-rtw',
};
const ALL_ON = ['global-core', 'in-labour', 'ae-labour', 'sg-employment', 'uk-employment'];

function view(enabled, extra = {}) {
  const cfg = {...MOCK_DEFAULT_CONFIG(), enabled_packs: enabled, ...extra};
  const packs = PACKS.filter(p => enabled.includes(p.id));
  const aliases = {};
  for (const p of packs) for (const [a, v] of Object.entries(p.intent_aliases)) aliases[a] = [...(aliases[a] || []), ...v];
  return {config: cfg, packs, catalog: PACKS, quick_prompts: packs.filter(p => p.engine === 'knowledge').flatMap(p => p.quick_prompts), custom_prompts: cfg.custom_prompts,
    knowledge: [...packs.flatMap(p => p.knowledge_entries), ...(cfg.custom_knowledge || []).map(x => ({...x, pack_id: 'org'}))],
    intent_aliases: aliases, disabled_intents: cfg.disabled_intents, locale: cfg.default_locale, currency: '', engine: 'rules', provider_status: 'rules_only', can_edit: false, limits: {}};
}

test('M-04: the UAE documents prompt resolves to ae-docs, not the repository ("recent finished bundles") intent', () => {
  applyPackConfig(view(['global-core', 'in-labour', 'ae-labour']));
  const p = parse('Which employee documents should we keep in the UAE?');
  expect(p.intent).toBe('knowledge');
  expect(p.entities.knowledgeId).toBe('ae-docs');
  // the repository intent still scores for the bare word, so this is precedence, not absence
  expect(p.scores.repository).toBeGreaterThan(0);
  for (const t of ['employee documents for the UAE', 'what is a work permit', 'do we need a labour card']) {
    expect(parse(t).entities.knowledgeId, t).toBe('ae-docs');
  }
  // UAE off: the same words are the repository question again
  applyPackConfig(view(['global-core', 'in-labour']));
  expect(parse('Which employee documents should we keep in the UAE?').intent).toBe('repository');
});

test('every starter pack quick prompt resolves to its own knowledge entry when its pack is on', () => {
  for (const enabled of [['global-core', 'ae-labour'], ['global-core', 'in-labour', 'ae-labour'], ['global-core', 'sg-employment'], ['global-core', 'uk-employment'], ALL_ON]) {
    applyPackConfig(view(enabled));
    const shown = extraPrompts().pack;
    for (const [prompt, id] of Object.entries(PROMPT_TARGET)) {
      const packId = PACKS.find(p => p.knowledge_entries.some(e => e.id === id)).id;
      if (!enabled.includes(packId)) { expect(shown, prompt).not.toContain(prompt); continue; }
      expect(shown, prompt).toContain(prompt);
      const p = parse(prompt);
      expect([p.intent, p.entities.knowledgeId], enabled.join('+') + ': ' + prompt).toEqual(['knowledge', id]);
    }
  }
});

test('the quick prompts of global-core and in-labour keep their built-in intents', () => {
  applyPackConfig(view(ALL_ON));
  expect(parse('How do I use this portal?').intent).toBe('portal');
  expect(parse('What documents do I need?').intent).toBe('portal');
  expect(parse('What is the PF wage ceiling?').intent).toBe('explain');
  expect(parse('Prepare labour inspection registers').intent).toBe('prepare');
});

test('existing intents are unchanged with every pack on', () => {
  applyPackConfig(view(ALL_ON));
  const cases = [
    ['Open the holiday calendar', 'holiday'], ['What is the download approval gate?', 'gate'], ["What's due this month?", 'returns'],
    ['show my recent bundles', 'repository'], ['download registers', 'repository'], ['past bundles', 'repository'],
    ['show my documents', 'repository'], ['pending approvals', 'approvals'], ['upload new data', 'upload'], ['check my data for September 2026', 'validate'],
    ['request help from karma', 'karma_help'], ['asdf qwerty', 'unknown'], ['how do I use this portal', 'portal'],
  ];
  for (const [text, intent] of cases) expect(parse(text).intent, text).toBe(intent);
  // pack aliases still route to the canonical intent
  expect(parse('send the salary sheet').intent).toBe('upload');
});

test('an intent that outscores the pack keyword still wins (precedence is by score)', () => {
  applyPackConfig(view(ALL_ON));
  // "repository" (5) + "documents" (3) = 8 > one UAE phrase (6)
  const p = parse('open the repository of employee documents');
  expect(p.intent).toBe('repository');
  // a custom organisation entry still beats a weaker built-in intent
  applyPackConfig(view(ALL_ON, {custom_knowledge: [{id: 'org-docs', title: 'Our documents', keywords: ['employee documents'], answer: 'See HR.', country_scope: 'IN'}]}));
  expect(parse('Which employee documents should we keep?').entities.knowledgeId).toBe('org-docs');
});

test('drift guard: the fixture matches the starter packs in backend/platform/myspace_config.go', () => {
  const go = readFileSync(resolve(process.cwd(), '../backend/platform/myspace_config.go'), 'utf8');
  const quoted = s => [...s.matchAll(/"((?:[^"\\]|\\.)*)"/g)].map(m => m[1]);
  const start = go.indexOf('var builtinPacks'), end = go.indexOf('var builtinPackIndex');
  const src = go.slice(start, end);
  const goPrompts = [...src.matchAll(/QuickPrompts:\s*\[\]string\{([^}]*)\}/g)].map(m => quoted(m[1]));
  const goEntries = [...src.matchAll(/\{ID: "([a-z0-9_-]+)", Keywords: \[\]string\{([^}]*)\}/g)].map(m => [m[1], quoted(m[2])]);
  expect(goPrompts).toEqual(PACKS.map(p => p.quick_prompts));
  expect(goEntries).toEqual(PACKS.flatMap(p => p.knowledge_entries).map(e => [e.id, e.keywords]));
});

// ---- mounted MySpace: the exact staging repro ----
const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read'];
const me = {me: {role: 'company_admin', role_label: 'Company administrator', workspace: 'company', capabilities: [...READ, 'source.write', 'validation.run', 'output.create', 'return.write'], location_ids: []}};
async function ask(w, text) {
  const ta = w.find('textarea#ms-ask');
  await ta.setValue(text);
  await ta.trigger('keydown', {key: 'Enter'});
  await settle(20);
}
const lastAssistant = w => w.findAll('[data-test=msg-assistant]').at(-1);
const config = enabled => ({'GET /myspace/config': () => ({status: 200, body: view(enabled, {default_country: 'AE', default_locale: 'en-AE'}), headers: {}})});

test('M-04 on screen: typing the UAE prompt shows the ae-docs answer, not the bundles card', async () => {
  const {w} = await mountAt('/myspace/records', {...me, routes: config(['global-core', 'ae-labour'])});
  await ask(w, 'Which employee documents should we keep in the UAE?');
  const t = lastAssistant(w).text();
  expect(t).toContain('Employee documents (UAE starter)');
  expect(t).toMatch(/contract|work permit/i);
  expect(t).not.toMatch(/finished bundle/i);
});

test('M-04 on screen: clicking each pack chip shows that pack\'s answer (MySpace shows six chips, so one pack at a time)', async () => {
  for (const pack of ['ae-labour', 'sg-employment', 'uk-employment']) {
    const {w} = await mountAt('/myspace/records', {...me, routes: config(['global-core', 'in-labour', pack])});
    const chips = () => w.findAll('.r-ms-sugg button');
    const mine = PACKS.find(p => p.id === pack);
    for (const prompt of mine.quick_prompts) {
      const id = PROMPT_TARGET[prompt];
      const title = mine.knowledge_entries.find(e => e.id === id).title;
      const chip = chips().find(b => b.text() === prompt);
      expect(chip, 'chip: ' + prompt).toBeTruthy();
      await chip.trigger('click');
      await settle(20);
      const text = lastAssistant(w).text();
      expect(text, prompt).toContain(title);
      expect(text, prompt).not.toMatch(/finished bundle/i);
    }
    w.unmount(); mounted.pop();
  }
});
