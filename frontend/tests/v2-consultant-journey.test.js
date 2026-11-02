// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Consultant journey across many clients: the portfolio shows what is overdue
// and what is unknown per client, switching client parks and restores each
// client's own run selection, unsaved mapping decisions warn before a switch,
// and the overview counts overdue returns from earlier months. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, markUnsaved, discardUnsaved, saveContext, hasUnsaved, unsaved, forgetParkedRuns} from '../src/v2/workContext.js';
import {run, refreshDatasets, setRunDataset} from '../src/v2/store.js';
import {navigate} from '../src/v2/router.js';
import {P} from '../src/v2/nav.js';
import {monthOf} from '../src/v2/constants.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); forgetParkedRuns(); });
const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'location.read', 'source.read', 'source.upload', 'output.read', 'output.create', 'return.read', 'context.set', 'client.read', 'client.manage',
  'client.handoff', 'run.read', 'mapping.read', 'mapping.write', 'validation.read', 'fact.read', 'job.read', 'billing.read'];
const consultant = {me: {me: {workspace: 'consultant', role: 'consultant_admin', role_label: 'Consultant administrator', capabilities: CAPS, location_ids: []}}, orgKind: 'consultant'};

const CLIENT = (id, name, stats, extra = {}) => ({client: {id, name, code: id.toUpperCase(), kind: 'client', status: 'active'}, status: 'active', active: false, open_handoffs: 0,
  stats: {locations: 2, employees: 17, open_returns: 0, overdue_returns: 0, missing_facts: null, next_due: null, last_bundle: null, ...stats}, engagement: {preparer: {name: 'Kiran'}, reviewer: null}, ...extra});

function consultantApi() {
  const ctx = {entity_id: '', location_ids: [], period: ''};
  const ents = [{id: 'stx', name: 'Synthetic Textiles', kind: 'client', status: 'active', location_ids: ['loc-1']}, {id: 'srl', name: 'Synthetic Retail', kind: 'client', status: 'active', location_ids: ['loc-2']},
    {id: 'sss', name: 'Synthetic Software Services', kind: 'client', status: 'active', location_ids: []}];
  const DS = {stx: [{id: 'ds-a1', name: 'Textiles Aug', origin: 'upload', periods: ['2026-08'], employee_count: 17, created_at: '2026-09-01T00:00:00Z'},
    {id: 'ds-a2', name: 'Textiles Sep', origin: 'upload', periods: ['2026-08', '2026-09'], employee_count: 17, created_at: '2026-10-01T00:00:00Z'}],
  srl: [{id: 'ds-b', name: 'Retail Sep', origin: 'upload', periods: ['2026-09'], employee_count: 11, created_at: '2026-10-01T00:00:00Z'}], sss: []};
  const routes = {
    'GET /me/context': () => ok(200, {context: ctx, entity: ents.find(e => e.id === ctx.entity_id) || null, entities: ents, locations: [{id: 'loc-1', name: 'Tiruppur unit', entity_id: 'stx'}, {id: 'loc-2', name: 'Thane warehouse', entity_id: 'srl'}],
      periods: ['2026-08', '2026-09'], requires_client: true, client_required: !ctx.entity_id, org_kind: 'consultant', org_name: 'Synthetic Advisory LLP'}),
    'PUT /me/context': ({body}) => { Object.assign(ctx, body); return routes['GET /me/context'](); },
    'GET /datasets': () => ok(200, DS[ctx.entity_id] || []),
    'GET /bundles': () => ok(200, []),
    'GET /clients': () => ok(200, {items: [
      CLIENT('stx', 'Synthetic Textiles', {open_returns: 60, overdue_returns: 26, next_due: {obligation: 'PF ECR', due_date: '2026-08-15', status: 'overdue'}}),
      CLIENT('srl', 'Synthetic Retail', {open_returns: 72, overdue_returns: 30}),
      CLIENT('sss', 'Synthetic Software Services', {employees: 0, open_returns: 34, overdue_returns: 15}, {status: 'expired'})],
    inbox: [], totals: {clients: 3, active_engagements: 2, open_returns: 166, overdue_returns: 71}, returns_available: true, services: ['registers'], note: 'Totals cover only the clients listed here.'}),
  };
  return {routes, ctx};
}

test('CON01 portfolio: per-client open and overdue returns, unknown missing facts shown as unknown, table view warns before switching', async () => {
  const api = consultantApi();
  const {w, mock} = await mountAt('/records/workspace/clients', {routes: api.routes, ...consultant});
  const cards = w.findAll('[data-test=client-cards] .o-card');
  expect(cards).toHaveLength(3);
  expect(cards[0].find('[data-test=client-returns]').text()).toContain('60');
  expect(cards[0].find('[data-test=client-returns]').text()).toContain('26 overdue');
  expect(cards[2].find('[data-test=client-returns]').text()).toContain('15 overdue');
  expect(cards[2].text()).toContain('no data yet');
  // no client has a bundle: the missing-facts total is unknown, not zero
  expect(w.find('[data-test=missing-total]').text()).toBe('—');
  expect(w.text()).toContain('No client has a bundle yet');

  await w.find('input[name=cv][value=table]').setValue(true); await settle();
  const row = w.findAll('tbody tr')[0];
  expect(row.text()).toContain('26 overdue'); expect(row.text()).toContain('Overdue');
  markUnsaved('m', 'Field mapping decisions not saved as a draft');
  await w.find('[data-test=work-row-STX]').trigger('click'); await settle();
  expect(w.find('tbody').text()).toContain('Field mapping decisions not saved as a draft');
  expect(w.find('[data-test=work-row-STX]').text()).toBe('Discard and switch');
  expect(apiCalls(mock, 'PUT', '/me/context')).toHaveLength(0);
  await w.find('[data-test=work-row-STX]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/me/context')[0].body).entity_id).toBe('stx');
  w.unmount();
});

test('CON01 portfolio: the missing-facts total counts clients that have a bundle', async () => {
  const api = consultantApi();
  const base = api.routes['GET /clients']();
  base.body.items[0].stats.missing_facts = 4; base.body.items[0].stats.last_bundle = {id: 'bdl_1', status: 'partial', created_at: '2026-10-30T00:00:00Z'};
  api.routes['GET /clients'] = () => base;
  const {w} = await mountAt('/records/workspace/clients', {routes: api.routes, ...consultant});
  expect(w.find('[data-test=missing-total]').text()).toBe('4');
  w.unmount();
});

test('switching client parks the run selection of the client left and restores it on return; no selection crosses clients', async () => {
  const api = consultantApi();
  api.ctx.entity_id = 'stx';
  const {w} = await mountAt('/records/workspace/clients', {routes: api.routes, ...consultant});
  await refreshDatasets();
  setRunDataset('ds-a1'); run.printAnyway = true; run.mappingBatch = 'bat_stx';
  expect(run.datasetId).toBe('ds-a1');

  await saveContext({entity_id: 'srl', location_ids: [], period: ''}); await settle();
  expect(run.datasetId).toBe('ds-b');          // the other client's own dataset, never ds-a1
  expect(run.printAnyway).toBe(false); expect(run.mappingBatch).toBe('');
  setRunDataset('ds-b');

  await saveContext({entity_id: 'stx', location_ids: [], period: ''}); await settle();
  expect(run.datasetId).toBe('ds-a1');
  expect(run.printAnyway).toBe(true); expect(run.mappingBatch).toBe('bat_stx');

  await saveContext({entity_id: 'sss', location_ids: [], period: ''}); await settle();
  expect(run.datasetId).toBe('');              // a client with no data gets no dataset from another client
  expect(run.mappingBatch).toBe('');
  w.unmount();
});

const targets = [{id: 'employee_code', label: 'employee code', data_type: 'key', required: true}, {id: 'name', label: 'name', data_type: 'employee', required: true},
  {id: 'location_name', label: 'location name', data_type: 'key', required: true}];
const col = (header, target, source, status, confidence) => ({header, target, source, status, confidence, rationale: source, samples: ['x'], filled: 2});
const view = {id: 'map_1', batch_id: 'bat_1', filename: 'client.csv', sheet: 'CSV', header_row: 1, row_count: 2, detected_data_type: 'combined', recognition: {matched: false}, targets, template_matches: [],
  columns: [col('Emp No', 'employee_code', 'dictionary', 'proposed', 0.85), col('Employee Name', 'name', 'dictionary', 'proposed', 0.85), col('Branch', 'location_name', 'suggestion', 'proposed', 0.75)]};

test('RUN05 mapping: undecided changes register as unsaved work, a saved draft clears it, and the intake batch reopens when the step is revisited', async () => {
  const {w, mock} = await mountAt('/records/workspace/runs/new/mapping', {routes: {
    'GET /mapping/templates': () => ok(200, {templates: []}),
    'POST /mapping/uploads': () => ok(201, view),
    'PATCH /mapping/uploads/map_1': () => ok(200, view),
    'GET /mapping/batches/bat_1': () => ok(200, {files: [{id: 'map_1', file_name: 'client.csv', file_path: 'client.csv › CSV', file_type: 'CSV', detected_data_type: 'combined', data_type: 'combined', site_tags: [], auto_process_eligible: 'Y', ocr_needed: 'N', notes: '', row_count: 2}],
      pack_status: {packs: [], ready: false}}),
  }});
  const input = w.find('[data-test=map-file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['a,b'], 'client.csv', {type: 'text/csv'})], configurable: true});
  Object.defineProperty(input.element, 'value', {value: '', writable: true, configurable: true});
  await btn(w, 'Upload and match').trigger('click'); await settle();
  expect(run.mappingBatch).toBe('bat_1');
  expect(hasUnsaved.value).toBe(false);        // opening a file is not unsaved work
  await w.get('select[aria-label="Show"]').setValue('all'); await settle();
  const branch = w.findAll('[data-header]').find(r => r.text().includes('Branch'));
  await branch.findAll('button').find(b => b.text() === 'Accept proposal').trigger('click'); await settle();
  expect(hasUnsaved.value).toBe(true);
  expect(unsaved.mapping.label).toContain('Field mapping');
  await btn(w, 'Save draft').trigger('click'); await settle();
  expect(apiCalls(mock, 'PATCH', '/mapping/uploads/map_1')).toHaveLength(1);
  expect(hasUnsaved.value).toBe(false);

  const before = apiCalls(mock, 'GET', '/mapping/batches/bat_1').length;
  navigate(P.run('sources')); await settle();
  navigate(P.run('mapping')); await settle();
  expect(apiCalls(mock, 'GET', '/mapping/batches/bat_1').length).toBe(before + 1);
  expect(w.find('[data-test=intake-table]').text()).toContain('client.csv');
  w.unmount();
});

test('HOME02 overview: overdue returns from earlier months are counted and listed as a next step linked to Returns', async () => {
  const late = monthOf(new Date(), -2), now = monthOf();
  const items = [
    {id: 'r1', obligation: 'PF ECR', period: late, due_date: late + '-15', status: 'overdue', location_name: 'Tiruppur unit'},
    {id: 'r2', obligation: 'ESI return', period: now, due_date: now + '-15', status: 'due', location_name: 'Tiruppur unit'},
    {id: 'r3', obligation: 'PT return', period: late, due_date: late + '-20', status: 'filed', location_name: 'Tiruppur unit'}];
  const {w, mock} = await mountAt('/records/workspace', {routes: {'GET /returns': () => ok(200, {from: late, to: now, items, unsupported: [], note: ''})}});
  const q = apiCalls(mock, 'GET', '/returns').map(c => new URL('http://x' + c.url).searchParams.get('from'));
  expect(q).toContain(monthOf(new Date(), -3));
  expect(w.find('[data-test=ms-returns]').text()).toContain('1 overdue');
  expect(w.find('[data-test=ms-returns] strong').text()).toBe('2');
  const step = w.findAll('a').find(a => a.text().includes('Open returns'));
  expect(step?.attributes('href')).toBe('/records/workspace/returns');
  expect(w.text()).toContain('1 return is overdue');
  w.unmount();
});

const REPORT = {disclaimer: 'Advisory, not legal advice.', guide: null, summary: {findings: 1}, mandatory: {blocking: 1}, tier: 'premium', period: '2026-09', locations: ['Bengaluru HQ office'],
  dataset: {name: 'Synthetic payroll'}, generated_at: '2026-11-02T05:00:00Z', expert_review: '', restructure: null, assumptions: [], classification_decisions: [], unchecked: [],
  themes: [{code: 'UAN', title: 'UAN missing', severity: 'high', tier: 'premium', count: 1, employees: ['E001'], examples: ['E001 has no UAN'], remedy: 'Collect the UAN', rule: {source: 'EPF Scheme', status: 'sourced'}}]};

test('RUN10 advisory: "correct and upload again" returns to Sources keeping the client and dataset; "print anyway" carries print_anyway into the bundle request', async () => {
  const {buildBundleRequest} = await import('../src/v2/store.js');
  const {w, mock} = await mountAt('/records/workspace/runs/new/advisory', {tier: 'premium', routes: {'GET /advisory': () => ok(200, REPORT), 'GET /service/requests': () => ok(200, {requests: []})}});
  await settle();
  const ds = run.datasetId;
  expect(ds).not.toBe('');
  expect(w.text()).toContain('Still needed from the client: UAN missing (E001)');
  await btn(w, 'Correct the file and upload again').trigger('click'); await settle();
  expect(window.location.pathname).toBe('/records/workspace/runs/new/sources');
  expect(run.datasetId).toBe(ds);
  expect(apiCalls(mock, 'PUT', '/me/context')).toHaveLength(0);   // the client context is not touched
  navigate(P.run('advisory')); await settle();
  await btn(w, 'Open the mapping').trigger('click'); await settle();
  expect(window.location.pathname).toBe('/records/workspace/runs/new/mapping');
  navigate(P.run('advisory')); await settle();
  expect(run.printAnyway).toBe(false);
  await btn(w, 'I have read this. Print the registers').trigger('click'); await settle();
  expect(window.location.pathname).toBe('/records/workspace/runs/new/documents');
  expect(run.printAnyway).toBe(true);
  expect(buildBundleRequest({datasetId: ds, from: '2026-09', to: '2026-09', printAnyway: run.printAnyway}).print_anyway).toBe(true);
  expect(buildBundleRequest({datasetId: ds, from: '2026-09', to: '2026-09'}).print_anyway).toBeUndefined();
  w.unmount();
});

test('RUN10 advisory on the free tier: a 402 shows the upgrade note and the Mandatory checks link, not the advisory actions', async () => {
  const {w} = await mountAt('/records/workspace/runs/new/advisory', {routes: {'GET /advisory': () => ok(402, {error: 'Advisory needs Premium', code: 'payment_required', required_tier: 'premium'}), 'GET /service/requests': () => ok(200, {requests: []})}});
  await settle();
  expect(w.text()).toContain('Advisory needs Premium or Platinum');
  expect(btn(w, 'Correct the file and upload again')).toBeUndefined();
  expect(btn(w, 'I have read this. Print the registers')).toBeUndefined();
  w.unmount();
});
