// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Self-hosted AI (D-026): the MySpace fallback asks the model only when the
// rule-based intents do not recognise a question and AI is on; answers are
// labelled and cited; mapping suggestions apply only when chosen; advisory
// drafts enter the report only when accepted; scan values need confirmation.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mount, flushPromises} from '@vue/test-utils';
import {mountAt as mountRaw, settle, apiCalls} from '../src/v2/testing/harness.js';
import {createMockApi} from '../src/v2/testing/mockApi.js';
import {session} from '../src/v2/api.js';
import {resetAIStatus, scanCSV} from '../src/v2/ai.js';
import {aiAnswerCard} from '../src/v2/chat.js';
import AiMappingHint from '../src/v2/components/review/AiMappingHint.vue';
import AiAdvisoryDraft from '../src/v2/components/review/AiAdvisoryDraft.vue';
import AiScanReader from '../src/v2/components/AiScanReader.vue';
import ChatAIAnswer from '../src/v2/components/ChatAIAnswer.vue';

const json = (status, body) => ({status, body, headers: {}});
const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read', 'advisory.read'];
const ADMIN = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write', 'advisory.request', 'mapping.write'];
const me = caps => ({'GET /me': () => json(200, {user: {id: 'u1', name: 'Priya Rao', email: 'priya@example.test'}, org: {id: 'org-1', name: 'Rao Textiles', kind: 'company'}, csrf: 'csrf-token-1',
  role: 'company_admin', role_label: 'Company administrator', workspace: 'company', capabilities: caps, location_ids: []})});
const status = (on = true, feats = {assistant: true, mapping: true, ocr: true, advisory: true}) => ({'GET /ai/status': () => json(200, {on, platform_on: on, org_enabled: true,
  features: Object.fromEntries(Object.entries(feats).map(([k, v]) => [k, {on: on && v, reason: v ? '' : 'off'}]))})});

const mounted = [];
beforeEach(() => { resetAIStatus(); vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 9, 19, 10, 0, 0)}); });
afterEach(() => { while (mounted.length) { try { mounted.pop().unmount(); } catch { /* gone */ } } vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });
const mountAt = async (...a) => { const r = await mountRaw(...a); mounted.push(r.w); return r; };

async function ask(w, text) {
  const ta = w.find('textarea#ms-ask');
  await ta.setValue(text);
  await ta.trigger('keydown', {key: 'Enter'});
  await settle(30);
}
const lastAssistant = w => w.findAll('[data-test=msg-assistant]').at(-1);
const ANSWER = {status: 'answered', answer: 'A stop-run failure blocks every register for the affected location and period.', label: 'AI answer: drafted by a self-hosted model from the Records sources cited. Check them before relying on it; it is not legal advice.',
  model: 'qwen2.5-7b-instruct', citations: [{id: 'S1', kind: 'help', title: 'Stop-run and register-blocking rules', ref: 'Help: Stop-run', href: '/records/help/rules'}], tools_used: []};

test('unrecognised question with AI on: the model answers, labelled and cited; the turn is saved', async () => {
  const {w, mock} = await mountAt('/myspace/records', {routes: {...me(ADMIN), ...status(true), 'POST /ai/ask': () => json(200, ANSWER)}});
  expect(w.find('[data-test=ms-foot-ai]').text()).toContain('self-hosted AI model');
  await ask(w, 'What happens when a stop-run rule fails?');
  expect(apiCalls(mock, 'POST', '/ai/ask')).toHaveLength(1);
  expect(JSON.parse(apiCalls(mock, 'POST', '/ai/ask')[0].body)).toEqual({question: 'What happens when a stop-run rule fails?'});
  const card = lastAssistant(w);
  expect(card.text()).toContain('blocks every register');
  expect(card.find('[data-test=ai-badge]').text()).toBe('AI answer');
  expect(card.find('[data-test=ai-label]').text()).toContain('Check them before relying on it');
  expect(card.find('[data-test=ai-citations] a').attributes('href')).toBe('/records/help/rules');
  const saved = apiCalls(mock, 'POST', '/myspace/messages').map(c => JSON.parse(c.body));
  expect(saved.at(-1).card.type).toBe('ai_answer');
});

test('recognised intents never reach the model; with AI off the rule-based fallback answers', async () => {
  const {w, mock} = await mountAt('/myspace/records', {routes: {...me(ADMIN), ...status(true), 'POST /ai/ask': () => json(200, ANSWER)}});
  await ask(w, "What's due this month?");
  expect(apiCalls(mock, 'POST', '/ai/ask')).toHaveLength(0);
  w.unmount(); mounted.pop();
  resetAIStatus();
  const off = await mountAt('/myspace/records', {routes: {...me(ADMIN), ...status(false), 'POST /ai/ask': () => json(200, ANSWER)}});
  expect(off.w.text()).toContain('No AI service is connected');
  await ask(off.w, 'What happens when a stop-run rule fails?');
  expect(apiCalls(off.mock, 'POST', '/ai/ask')).toHaveLength(0);
  expect(lastAssistant(off.w).text()).toContain('did not recognise that request');
});

test('rate limit or model failure falls back to the rule-based suggestions', async () => {
  const {w} = await mountAt('/myspace/records', {routes: {...me(ADMIN), ...status(true),
    'POST /ai/ask': () => json(429, {error: 'AI request limit reached; try again in 12 min. Everything else keeps working without AI.', code: 'ai_rate_limited'})}});
  await ask(w, 'What happens when a stop-run rule fails?');
  const t = lastAssistant(w).text();
  expect(t).toContain('AI request limit reached');
  expect(t).toContain('did not recognise that request');
});

test('a withheld or refused answer lists the matching sources and the suggestions, never the model text', () => {
  const r = aiAnswerCard({status: 'ungrounded', answer: 'I could not give an answer I can back with Records’ sources.', label: 'AI answer', model: 'm',
    citations: [], sources: [{id: 'S1', kind: 'tool', title: 'Governed statutory parameters', href: '/records/coverage'}]});
  expect(r.card.citations).toHaveLength(0);
  expect(r.card.sources[0].title).toBe('Governed statutory parameters');
  const w = mount(ChatAIAnswer, {props: {card: {...r.card, chips: ['Upload new data']}}, global: {stubs: {RLink: {props: ['to'], template: '<a :href="to"><slot /></a>'}}}});
  expect(w.find('[data-test=ai-sources]').text()).toContain('Your workspace: Governed statutory parameters');
  w.find('.r-chip').trigger('click');
  expect(w.emitted('ask')[0][0]).toEqual({text: 'Upload new data'});
});

test('mapping hint: shown apart from the proposal, applied only when the user chooses it', async () => {
  const sg = {header: 'Zqx Base', target: 'earn_basic', label: 'Earning: Basic pay', similarity: 0.81, confidence: 0.49, rationale: 'AI suggestion: the header means much the same as this field.',
    alternatives: [{target: 'earn_da', label: 'Earning: Dearness allowance', similarity: '0.62'}]};
  const w = mount(AiMappingHint, {props: {sg, chosen: ''}});
  expect(w.text()).toContain('AI suggestion');
  expect(w.text()).toContain('confidence 49%');
  expect(w.emitted('use')).toBeUndefined();
  await w.find('[data-test=ai-use]').trigger('click');
  expect(w.emitted('use')[0]).toEqual(['earn_basic']);
  await w.setProps({chosen: 'earn_basic'});
  expect(w.find('[data-test=ai-use]').exists()).toBe(false);
  expect(w.text()).toContain('Chosen by you');
});

function stubApi(routes) {
  session.user = {id: 'u1', name: 'Priya Rao'}; session.org = {id: 'org-1'}; session.csrf = 'csrf-token-1';
  session.access = {role: 'company_admin', capabilities: ADMIN, workspace: 'company', location_ids: []};
  const mock = createMockApi({routes});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  return mock;
}
const settleAll = async () => { for (let i = 0; i < 20; i++) await flushPromises(); };

test('advisory draft: labelled, accepted by a person, then shown as the report summary', async () => {
  const drafts = [];
  let accepted = null;
  const mock = stubApi({...status(true),
    'POST /ai/advisory/drafts': ({query}) => { const d = {id: 'aid_1', status: 'draft', label: 'AI draft, review before issue', summary: 'Fix the red findings first.', model: 'qwen2.5-7b-instruct', created_by: 'Priya Rao',
      paragraphs: [{para: '3.1', text: 'PF is short for two employees.', citation: {rule_id: 'PF-001', legal_ref: 'EPF Scheme para 29'}}], query}; drafts.push(d); return json(201, d); },
    'GET /ai/advisory/drafts': () => json(200, {drafts}),
    'POST /ai/advisory/drafts/:id/decision': ({body}) => { drafts[0].status = body.decision === 'accept' ? 'accepted' : 'discarded'; accepted = drafts[0]; return json(200, drafts[0]); },
  });
  const report = {data_snapshot_hash: 'snap-1', ai_narrative: null};
  const w = mount(AiAdvisoryDraft, {props: {report, datasetId: 'ds-1', period: '2026-08', audience: 'compliance'}, attachTo: document.body});
  mounted.push(w);
  await settleAll();
  expect(w.find('[data-test=ai-accepted]').exists()).toBe(false);
  await w.find('[data-test=ai-draft-btn]').trigger('click');
  await settleAll();
  expect(apiCalls(mock, 'POST', '/ai/advisory/drafts')[0].url).toContain('dataset_id=ds-1');
  expect(w.find('[data-test=ai-draft-label]').text()).toBe('AI draft, review before issue');
  expect(w.find('[data-test=ai-draft]').text()).toContain('EPF Scheme para 29');
  await w.find('[data-test=ai-accept]').trigger('click');
  await settleAll();
  expect(accepted.status).toBe('accepted');
  expect(w.emitted('accepted')).toHaveLength(1);
  await w.setProps({report: {data_snapshot_hash: 'snap-1', ai_narrative: {label: 'Plain-language summary drafted by the self-hosted AI model … accepted by Priya Rao on 19-10-2026.', summary: 'Fix the red findings first.', paragraphs: accepted.paragraphs}}});
  expect(w.find('[data-test=ai-accepted]').text()).toContain('accepted by Priya Rao');
});

test('advisory draft is hidden when AI is off and nothing was accepted', async () => {
  stubApi({...status(false)});
  const w = mount(AiAdvisoryDraft, {props: {report: {data_snapshot_hash: 's', ai_narrative: null}}});
  mounted.push(w);
  await settleAll();
  expect(w.find('[data-test=ai-advisory]').exists()).toBe(false);
});

test('scan reader: every value starts unconfirmed; only confirmed rows are saved, formula-neutralised', async () => {
  stubApi({...status(true), 'POST /ai/ocr/read': () => json(200, {engine: 'vision', label: 'Read from a scan: every value needs confirmation against the page before Records uses it.', notes: [],
    headers: [{text: 'Emp Code', needs_confirmation: true}, {text: 'Basic', needs_confirmation: true}],
    rows: [[{text: 'SYN001', needs_confirmation: true}, {text: '12000', needs_confirmation: true}], [{text: 'SYN002', needs_confirmation: true}, {text: '=1+1', needs_confirmation: true}]]})});
  const w = mount(AiScanReader, {attachTo: document.body});
  mounted.push(w);
  await settleAll();
  const input = w.find('input[type=file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['x'], 'page.png', {type: 'image/png'})]});
  await input.trigger('change');
  await settleAll();
  expect(w.find('[data-test=ai-scan-label]').text()).toContain('needs confirmation');
  expect(w.findAll('.ai-unconfirmed')).toHaveLength(4);
  expect(w.find('[data-test=ai-scan-csv]').attributes('disabled')).toBeDefined();
  await w.findAll('[data-test=ai-scan-row] input[type=checkbox]')[0].setValue(true);
  expect(w.find('[data-test=ai-scan-csv]').text()).toContain('Save 1 confirmed row');
  expect(scanCSV(['Emp Code', 'Basic'], [['SYN002', '=1+1']])).toBe("Emp Code,Basic\nSYN002,'=1+1\n");
});

test('allowance classification: suggestion with s.2(y), PF and ESI citations only fills the form', async () => {
  const AiClassifyHint = (await import('../src/v2/components/review/AiClassifyHint.vue')).default;
  const mock = stubApi({...status(true, {assistant: true, mapping: true, ocr: true, advisory: true, classify: true}), 'POST /ai/classify': ({body}) => json(200, {name: body.name, component: 'hra', component_label: 'House rent allowance',
    confidence: 0.74, s2y: {class: 'excluded', clause: 'f', cite: 'Code on Wages 2019 s.2(y)(f): house rent allowance'}, pf: {treatment: 'Exclude', cite: 'EPF & MP Act s.2(b)(ii)'},
    esi: {treatment: 'Include', cite: 'ESI Act 1948 s.2(22) wages'}, reasoning: ['The name is closest in meaning to House rent allowance.'], label: 'AI suggestion', needs_human_confirmation: true})});
  const w = mount(AiClassifyHint, {props: {componentKey: 'other_allowance', name: 'Makan Bhada Bhatta', datasetId: 'ds-1'}, attachTo: document.body});
  mounted.push(w);
  await settleAll();
  await w.find('[data-test=ai-classify-btn]').trigger('click');
  await settleAll();
  expect(JSON.parse(apiCalls(mock, 'POST', '/ai/classify')[0].body)).toEqual({name: 'Makan Bhada Bhatta', key: 'other_allowance', dataset_id: 'ds-1', period: ''});
  const r = w.find('[data-test=ai-classify-result]').text();
  expect(r).toContain('s.2(y)(f)');
  expect(r).toContain('EPF & MP Act s.2(b)(ii)');
  expect(apiCalls(mock, 'PUT', '/facts/classification/other_allowance')).toHaveLength(0);
  await w.find('[data-test=ai-classify-use]').trigger('click');
  const x = w.emitted('apply')[0][0];
  expect(x).toMatchObject({name: 'Makan Bhada Bhatta', class: 'excluded', clause: 'f', pf_includible: 'Exclude', esi_includible: 'Include'});
  expect(x.note).toContain('Reviewed AI suggestion');
  expect(apiCalls(mock, 'PUT', '/facts/classification/other_allowance')).toHaveLength(0);
});
