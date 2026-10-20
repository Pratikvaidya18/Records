// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream T: register readiness ledger (applicable / possible / pending with
// fix paths, none-this-period, requests, unlock banner) and the MySpace
// conversational completion card. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mount} from '@vue/test-utils';
import {settle, apiCalls, mountAt} from '../src/v2/testing/harness.js';
import {createMockApi} from '../src/v2/testing/mockApi.js';
import {session} from '../src/v2/api.js';
import {resetContext} from '../src/v2/workContext.js';
import ReadinessLedger from '../src/v2/components/ReadinessLedger.vue';
import ReadinessChat from '../src/v2/components/ReadinessChat.vue';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'source.read', 'source.write', 'collection.write', 'output.create', 'output.read', 'location.read'];

function ledger(state) {
  const groups = [];
  if (!state.designation) groups.push({id: 'col:Employees.designation', kind: 'missing_column', title: 'designation blank for 12 employees', sheet: 'Employees', column: 'designation',
    forms: ['Form XIII (CLRA, Tamil Nadu)', 'Form T (S&E, Karnataka)'], format_ids: ['f-13', 'f-t'], items: [], requestable: true,
    fixes: [{action: 'chat', label: 'Answer in MySpace'}, {action: 'request', label: 'Send a request'}, {action: 'upload', label: 'Upload a corrected file', link: '/records/workspace/data'}]});
  if (!state.declared) groups.push({id: 'event:Accidents', kind: 'no_event_data', title: 'no accident data for 1 location-month(s)', sheet: 'Accidents', forms: ['Form 18 (Factories, Maharashtra)'],
    format_ids: ['f-18'], items: [], fixes: [{action: 'declare_none', label: 'None this period'}, {action: 'upload', label: 'Fill only if it happened', link: '/records/workspace/data'}]});
  const out = (id, label, kind = 'register') => ({format_id: id, label, title: label, kind, location_ids: ['loc-1']});
  const possible = [out('f-a', 'Form A (Bonus, Central)'), out('f-r', 'Form ER-1 (EPF, Central)', 'return')];
  const pending = [];
  (state.designation ? possible : pending).push(out('f-13', 'Form XIII (CLRA, Tamil Nadu)'), out('f-t', 'Form T (S&E, Karnataka)'));
  (state.declared ? possible : pending).push(out('f-18', 'Form 18 (Factories, Maharashtra)'));
  return {dataset_id: state.ds || 'ds-1', dataset_name: 'Synthetic payroll', provenance: state.designation ? 'supplied in chat by Priya Rao' : '', scope: {period_from: '2025-10', period_to: '2025-10'},
    applicable: {registers: 4, returns: 1}, possible, pending, groups, counts: {applicable: 5, possible: possible.length, pending: pending.length},
    newly_possible: state.unlocked || [], declarations: []};
}

function routes(state) {
  return {
    'GET /me/context': () => ok(200, {context: {entity_id: '', location_ids: [], period: '2025-10'}, entities: [], locations: [], periods: ['2025-10'], org_kind: 'company'}),
    'GET /readiness/ledger': () => ok(200, ledger(state)),
    'POST /readiness/refresh': () => ok(200, ledger(state)),
    'POST /readiness/declarations': () => { state.declared = true; const l = ledger(state); return ok(201, {declarations: [{id: 'dcl-1', evidence_id: 'evd-1'}], ledger: l, message: '1 more register is now possible: Form 18 (Factories, Maharashtra).'}); },
    'GET /members': () => ok(200, {items: [{id: 'u-hr', name: 'Hari HR', role: 'preparer', role_label: 'Preparer'}]}),
    'POST /readiness/requests': () => ok(201, {id: 'req_1', status: 'open'}),
    'POST /bundles': () => ok(202, {id: 'bdl_1', status: 'queued'}),
    'GET /readiness/question': ({query}) => {
      const skip = (query.skip || '').split(',');
      if (!state.designation && !skip.includes('col:Employees.designation')) return ok(200, {dataset_id: state.ds || 'ds-1', counts: {possible: 2, applicable: 5, pending: 3}, question: {group_id: 'col:Employees.designation', kind: 'fill',
        prompt: 'For 2 employees at Pune factory I need designation — pick from the list or type it.', sheet: 'Employees', column: 'designation', label: 'Designation', input_kind: 'text',
        suggestions: ['Fitter', 'Helper'], location_id: 'loc-p', location: 'Pune factory', forms: ['Form T (S&E, Karnataka)'], remaining_groups: 2,
        items: [{employee_code: 'E1', employee_name: 'Asha', location_id: 'loc-p'}, {employee_code: 'E2', employee_name: 'Ravi', location_id: 'loc-p'}]}});
      if (!state.declared) return ok(200, {dataset_id: state.ds || 'ds-1', counts: {}, question: {group_id: 'event:Accidents', kind: 'yes_no', prompt: 'Any accidents at Pune factory in September 2026? Yes or No.',
        sheet: 'Accidents', location_id: 'loc-p', location: 'Pune factory', period: '2026-09', forms: ['Form 18 (Factories, Maharashtra)'], remaining_groups: 1, items: [{location_id: 'loc-p', period: '2026-09'}]}});
      return ok(200, {dataset_id: state.ds || 'ds-1', counts: {possible: 5, applicable: 5, pending: 0}, question: null});
    },
    'POST /readiness/answers': () => { state.designation = true; state.ds = 'ds-2'; const l = ledger(state);
      return ok(201, {dataset_id: 'ds-2', provenance: 'supplied in chat by Priya Rao', ledger: l, unlocked: [], message: '2 more registers are now possible: Form XIII (CLRA, Tamil Nadu), Form T (S&E, Karnataka).'}); },
  };
}

function mountWith(Comp, state, props = {}) {
  const mock = createMockApi({routes: routes(state), me: {me: {capabilities: CAPS}}});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  session.csrf = mock.state.csrf;
  session.access = {capabilities: CAPS};
  return {mock, w: mount(Comp, {props, attachTo: document.body})};
}

test('ledger: applicable, possible with Generate, pending grouped by input with fix paths', async () => {
  const state = {};
  const {w, mock} = mountWith(ReadinessLedger, state, {datasetId: 'ds-1', periods: ['2025-10']});
  await settle();
  expect(w.find('[data-test=rl-applicable]').text()).toContain('4 registers, 1 returns');
  expect(w.find('[data-test=rl-possible]').text()).toContain('1 registers, 1 returns');
  expect(w.find('[data-test=rl-pending]').text()).toContain('3');
  const g = w.find('[data-test="rl-group-col:Employees.designation"]');
  expect(g.text()).toContain('designation blank for 12 employees → Form XIII (CLRA, Tamil Nadu), Form T (S&E, Karnataka)');
  expect(g.text()).toContain('Answer in MySpace');
  expect(w.find('[data-test="rl-group-event:Accidents"]').text()).toContain('none this period');
  expect(apiCalls(mock, 'GET', '/readiness/ledger')).toHaveLength(1);
  // Generate posts one format
  await w.find('[data-test=rl-gen-f-a]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/bundles')[0].body)).toMatchObject({dataset_id: 'ds-1', format_ids: ['f-a'], period_from: '2025-10'});
});

test('ledger: none this period unlocks the event register; request goes to a member', async () => {
  const state = {};
  const {w, mock} = mountWith(ReadinessLedger, state, {datasetId: 'ds-1', periods: ['2025-10'], refresh: true});
  await settle();
  expect(apiCalls(mock, 'POST', '/readiness/refresh')).toHaveLength(1);
  await w.find('[data-test="rl-none-event:Accidents"]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/readiness/declarations')[0].body)).toMatchObject({dataset_id: 'ds-1', group_id: 'event:Accidents'});
  expect(w.text()).toContain('1 more register is now possible: Form 18');
  expect(w.find('[data-test="rl-group-event:Accidents"]').exists()).toBe(false);
  await w.find('[data-test="rl-req-col:Employees.designation"]').trigger('click'); await settle();
  await w.find('[data-test="rl-req-who-col:Employees.designation"]').setValue('u-hr');
  await w.find('form.r-rl-req').trigger('submit'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/readiness/requests')[0].body)).toMatchObject({group_id: 'col:Employees.designation', assignee_id: 'u-hr'});
  expect(w.text()).toContain('Request req_1 sent in-app');
});

test('ledger: unlock banner lists what became possible', async () => {
  const {w} = mountWith(ReadinessLedger, {unlocked: [{format_id: 'f-13', label: 'Form XIII (CLRA, Tamil Nadu)'}, {format_id: 'f-t', label: 'Form T (S&E, Karnataka)'}]}, {datasetId: 'ds-1'});
  await settle();
  expect(w.find('[data-test=rl-unlock]').text()).toBe('2 more registers are now possible: Form XIII (CLRA, Tamil Nadu), Form T (S&E, Karnataka).');
});

test('chat card: one small group at a time, inline table, then yes/no, then done', async () => {
  const state = {};
  const {w, mock} = mountWith(ReadinessChat, state, {datasetId: 'ds-1'});
  await settle();
  const q = w.find('[data-test=rc-question]');
  expect(q.text()).toContain('For 2 employees at Pune factory I need designation — pick from the list or type it.');
  expect(q.findAll('tbody tr')).toHaveLength(2);
  // "same for everyone" fills both rows from the list
  await q.findAll('.r-chip').find(b => b.text() === 'Fitter').trigger('click');
  expect(w.find('[data-test=rc-save]').text()).toContain('Save 2 answers');
  await w.find('[data-test=rc-save]').trigger('click'); await settle();
  const body = JSON.parse(apiCalls(mock, 'POST', '/readiness/answers')[0].body);
  expect(body).toMatchObject({dataset_id: 'ds-1', group_id: 'col:Employees.designation'});
  expect(body.answers).toEqual([{employee_code: 'E1', location_id: 'loc-p', period: '', value: 'Fitter'}, {employee_code: 'E2', location_id: 'loc-p', period: '', value: 'Fitter'}]);
  expect(w.findAll('[data-test=rc-said]').at(-1).text()).toContain('supplied in chat by Priya Rao');
  expect(w.findAll('[data-test=rc-said]').at(-1).text()).toContain('2 more registers are now possible');
  // next question uses the new dataset version
  expect(apiCalls(mock, 'GET', '/readiness/question').at(-1).url).toContain('dataset_id=ds-2');
  expect(w.find('[data-test=rc-question]').text()).toContain('Any accidents at Pune factory in September 2026?');
  await w.find('[data-test=rc-no]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/readiness/declarations')[0].body)).toMatchObject({group_id: 'event:Accidents', items: [{location_id: 'loc-p', period: '2026-09'}]});
  expect(w.find('[data-test=rc-done]').text()).toContain('5 of 5 outputs are possible');
});

test('chat card: send a request to someone instead of answering', async () => {
  const {w, mock} = mountWith(ReadinessChat, {}, {datasetId: 'ds-1'});
  await settle();
  await w.find('[data-test=rc-ask]').trigger('click'); await settle();
  await w.find('[data-test=rc-req-who]').setValue('u-hr');
  await w.find('[data-test=rc-req-send]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/readiness/requests')[0].body)).toMatchObject({group_id: 'col:Employees.designation', assignee_id: 'u-hr'});
  expect(w.findAll('[data-test=rc-said]').at(-1).text()).toContain('Request req_1 sent to Hari HR');
});

test('MySpace: "Complete my data" opens the ledger and the chat card', async () => {
  const state = {};
  const r = routes(state);
  window.history.replaceState(null, '', '/myspace');
  const {w} = await mountAt('/myspace?complete=ds-1', {routes: {...r, 'GET /myspace/conversation': () => ok(200, {messages: []})}, me: {me: {capabilities: CAPS}}});
  await settle();
  expect(w.find('[data-test=readiness-chat]').exists()).toBe(true);
  expect(w.find('[data-test=readiness-ledger]').exists()).toBe(true);
});
