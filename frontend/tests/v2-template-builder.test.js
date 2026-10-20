// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream T: tailored input template builder on the data upload step and in
// MySpace, the per-client download for portfolios and the upload check against
// the scope. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mount} from '@vue/test-utils';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {createMockApi} from '../src/v2/testing/mockApi.js';
import {session} from '../src/v2/api.js';
import {resetContext} from '../src/v2/workContext.js';
import TemplateBuilder from '../src/v2/components/TemplateBuilder.vue';

afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); });

const ok = (status, body) => ({status, body, headers: {}});

function reqFor(body) {
  const factory = (body.location_ids || []).includes('loc-f');
  const col = (column, cls, extra = {}) => ({sheet: 'Employees', column, label: column, help: '', class: cls, needed_by: cls === 'optional' ? [] : ['Form T (S&E, Karnataka)'], ...extra});
  const sheets = [{name: 'Employees', event: false, columns: [col('employee_code', 'required', {key: true}), col('designation', 'required'), col('dol', 'conditional', {condition: 'only for employees who left'}),
    col('pan', 'optional', {checked_by: ['INTE-010']})]}];
  if (factory) sheets.push({name: 'Accidents', event: true, condition: 'Fill only if an accident happened.', columns: [{sheet: 'Accidents', column: 'date', label: 'Date', class: 'conditional', key: true, needed_by: ['Form 30 (Factories, Maharashtra)']}]});
  return {scope: body, tier: body.tier || 'free', forms: [{format_id: 'f-t', label: 'Form T (S&E, Karnataka)', title: 'Muster roll', columns: []},
    ...(factory ? [{format_id: 'f-30', label: 'Form 30 (Factories, Maharashtra)', title: 'Register of accidents', columns: []}] : [])],
  skipped_by_override: [{format_id: 'f-mb', label: 'Form A (Maternity Benefit, Karnataka)', location_id: 'loc-1', state: 'excluded_by_scope_override', reason: 'x'}],
  sheets, location_fields: [{column: 'manager_name', label: 'Manager / employer name', needed_by: ['Form T'], missing_at: ['Bengaluru HQ office']}],
  counts: {columns: factory ? 5 : 4, key: 1, required: 1, conditional: factory ? 2 : 1, optional: 1, forms: factory ? 2 : 1, complete_columns: 278}};
}

function routes(state = {}) {
  const ctx = {entity_id: '', location_ids: [], period: '2025-10'};
  return {
    'GET /me/context': () => ok(200, {context: ctx, entity: null, org_kind: state.kind || 'company', requires_client: false, client_required: false,
      entities: state.entities || [], locations: [{id: 'loc-1', name: 'Bengaluru HQ office'}, {id: 'loc-f', name: 'Pune plant'}], periods: ['2025-10']}),
    'POST /templates/requirements': ({body}) => ok(200, reqFor(body)),
    'POST /templates/input.xlsx': () => ok(200, 'XLSX'),
    'GET /templates/input.xlsx': () => ok(200, 'XLSX'),
    'POST /templates/check': ({body}) => ok(200, {dataset_id: body.dataset_id, forms: [{format_id: 'f-t'}], ready: [], not_ready: ['Form T (S&E, Karnataka)'],
      gaps: [{format_id: 'f-t', form: 'Form T (S&E, Karnataka)', column: 'designation', blank: 12, message: "Form T (S&E, Karnataka) cannot be produced: 'designation' blank for 12 employees"}], counts: {}}),
    'POST /datasets/upload': () => ok(201, {id: 'ds-up', name: 'tailored.xlsx', employee_count: 12, periods: ['2025-10']}),
    'GET /datasets/:id': ({params}) => ok(200, {id: params.id, name: 'tailored.xlsx', origin: 'upload', periods: ['2025-10'], employees: [], months: [], created_at: '2026-10-19T00:00:00Z'}),
  };
}

async function mountBuilder(state) {
  const mock = createMockApi({routes: routes(state)});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: () => 'blob:x', revokeObjectURL: () => {}}));
  session.csrf = mock.state.csrf;
  const w = mount(TemplateBuilder, {attachTo: document.body});
  await settle();
  return {w, mock};
}

test('data upload step: tailored summary, expandable columns, event sheets marked, download posts the scope', async () => {
  vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: () => 'blob:x', revokeObjectURL: () => {}}));
  const {w, mock} = await mountAt('/records/workspace/data', {routes: routes()});
  const tb = w.find('[data-test=template-builder]');
  expect(tb.exists()).toBe(true);
  expect(tb.find('[data-test=tb-summary]').text()).toContain('You need to fill 2 columns for 1 register');
  expect(tb.find('[data-test=tb-counts]').text()).toContain('complete template has 278');
  const first = apiCalls(mock, 'POST', '/templates/requirements')[0];
  expect(JSON.parse(first.body)).toMatchObject({period_from: '2025-10', period_to: '2025-10'});
  expect(tb.find('[data-test=tb-sheet-Employees]').text()).toContain('only for employees who left');
  expect(tb.find('[data-test=tb-sheet-Employees]').text()).toContain('checks INTE-010');
  expect(tb.find('[data-test=tb-skipped]').text()).toContain('excluded');
  expect(tb.find('[data-test=tb-locfields]').text()).toContain('Bengaluru HQ office');
  // narrowing to the factory adds the accident sheet, marked fill-only-if
  await tb.findAll('.r-chip').find(b => b.text() === 'Pune plant').trigger('click');
  await new Promise(r => setTimeout(r, 300)); await settle();
  expect(w.find('[data-test=tb-sheet-Accidents]').text()).toContain('Fill only if this happened');
  expect(w.find('[data-test=tb-summary]').text()).toContain('2 registers');
  await w.find('[data-test=tb-download]').trigger('click'); await settle();
  const dl = apiCalls(mock, 'POST', '/templates/input.xlsx').at(-1);
  expect(JSON.parse(dl.body)).toMatchObject({location_ids: ['loc-f'], period_from: '2025-10'});
  await w.find('[data-test=tb-complete]').trigger('click'); await settle();
  expect(mock.calls.some(c => c.method === 'GET' && c.url.includes('/templates/input.xlsx?complete=1'))).toBe(true);
});

test('upload is checked against the scope: missing required fields per output', async () => {
  const {w, mock} = await mountAt('/records/workspace/data', {routes: routes(), me: {me: {capabilities: ['workspace.read', 'source.read', 'source.write', 'location.read']}}});
  const input = w.find('input[type=file]');
  const file = new File(['PK'], 'tailored.xlsx');
  Object.defineProperty(input.element, 'files', {value: [file]});
  await input.trigger('change');
  await w.find('form.r-up-form').trigger('submit'); await settle();
  const chk = apiCalls(mock, 'POST', '/templates/check');
  expect(chk.length).toBeGreaterThan(0);
  expect(JSON.parse(chk.at(-1).body)).toMatchObject({dataset_id: 'ds-up', period_from: '2025-10', period_to: '2025-10'});
  const sec = w.find('[data-test=upload-readiness]');
  expect(sec.text()).toContain('0 of 1 outputs ready');
  expect(sec.text()).toContain("cannot be produced: 'designation' blank for 12 employees");
});

test('portfolio: one template per client, posted with that client', async () => {
  const entities = [{id: 'cl-a', name: 'Client A Pvt Ltd', location_ids: ['loc-1']}, {id: 'cl-b', name: 'Client B LLP', location_ids: ['loc-f']}];
  const {w, mock} = await mountBuilder({kind: 'consultant', entities});
  expect(w.find('[data-test=tb-portfolio]').text()).toContain('One template per client');
  await w.find('[data-test=tb-dl-cl-b]').trigger('click'); await settle();
  const dl = apiCalls(mock, 'POST', '/templates/input.xlsx').at(-1);
  const b = JSON.parse(dl.body);
  expect(b.entity_id).toBe('cl-b');
  expect(b.location_ids).toBeUndefined();
  // the client picker narrows the location chips
  await w.find('[data-test=tb-entity]').setValue('cl-a'); await settle();
  expect(w.findAll('.r-chip').map(c => c.text())).not.toContain('Pune plant');
});

test('no applicable output: download disabled with a plain explanation', async () => {
  const r = routes();
  r['POST /templates/requirements'] = ({body}) => ok(200, {...reqFor(body), forms: [], sheets: [], counts: {key: 0, required: 0, conditional: 0, optional: 0, complete_columns: 278}});
  const mock = createMockApi({routes: r});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  session.csrf = mock.state.csrf;
  const w = mount(TemplateBuilder, {attachTo: document.body});
  await settle();
  expect(w.find('[data-test=tb-summary]').text()).toContain('No register or return applies');
  expect(w.find('[data-test=tb-download]').attributes('disabled')).toBeDefined();
});
