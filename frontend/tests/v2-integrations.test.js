// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream I: Integrations screen, module cards on Home, subscribe prompts
// and MySpace module intents, against the in-memory API mock (synthetic data).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {parse} from '../src/v2/assistant.js';

const json = (status, body) => ({status, body, headers: {}});
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read'];
const ADMIN = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write', 'connector.read', 'connector.manage', 'module.read', 'module.open', 'service.request', 'location.manage', 'organization.manage', 'access.manage'];
const me = caps => ({me: {role: 'company_admin', role_label: 'Company administrator', workspace: 'company', capabilities: caps, location_ids: []}});

const prompt = {title: 'Challans and payments is part of ComplyMgmt.ai Payroll Compliance', item: 'Statutory payments and challans', value: ['PF ECR, ESI, PT and LWF challans.'],
  plan: '', price: '', price_note: 'See plans and prices on the ComplyMgmt.ai pricing page.', pricing_url: 'https://complymgmt.ai/pricing?module=payroll_challans',
  subscribe_url: 'https://complymgmt.ai/subscribe?module=payroll_challans', demo_url: 'https://complymgmt.ai/demo?module=payroll_challans', demo_request: {type: 'other', title: 'Demo request: Challans and payments'}};
const notSub = {id: 'payroll_challans', product: 'ComplyMgmt.ai Payroll Compliance', title: 'Challans and payments', needs: ['challan'], state: 'not_subscribed', prompt};
const sub = {id: 'platform_inspections', product: 'ComplyMgmt.ai experience platform', title: 'Inspections', needs: ['inspection'], state: 'subscribed',
  entitlement: {subscribed: true, plan: 'Synthetic plan', source: 'local_plan'}, open: {available: true}, cards: {configured: true, items: [{id: 'open_inspections', label: 'open inspections', value: 2, status: 'warn'}]}};

async function open(path, opts) {
  const r = await mountAt(path, opts);
  for (let i = 0; i < 40 && !r.w.find('#r-main h1, #r-main [data-unavailable]').exists(); i++) { await new Promise(res => setTimeout(res, 25)); await settle(); }
  await settle();
  return r;
}

test('CL-INT-01 Integrations: catalogue, configure by reference, test, sync now and history', async () => {
  const drop = {id: 'drop_folder', kind: 'hrms', name: 'SFTP / CSV drop folder', category: 'generic', status: 'available', status_label: 'Available', summary: 'CSV exports dropped into a folder.'};
  const keka = {id: 'keka', kind: 'hrms', name: 'Keka HR', category: 'vendor', status: 'shell', status_label: 'Adapter shell', summary: 'Keka.',
    endpoints: [{resource: 'employees', method: 'GET', path: '/hris/employees', docs_status: 'public_docs_unverified'}, {resource: 'payroll', method: 'GET', path: '/payroll/salaries', docs_status: 'needs_vendor_api_spec'}]};
  let configured = false;
  const syncs = [];
  const okSync = {id: 'sync_1', trigger: 'manual', status: 'succeeded', started_at: '2026-10-20T09:00:00Z', reconciled: true, dataset_id: 'ds_1', provenance: 'connector SFTP / CSV drop folder sync_1',
    resources: {employees: {fetched: 2, changed: 2, unchanged: 0, reported: 2}}, validation: {tier: 'free', errors: 0, warnings: 1}, readiness: {forms: 4, ready: 3}};
  const routes = {
    'GET /connectors': () => json(200, {env_prefix: 'RECORDS_CONN_ABCD1234_', note: 'Secrets are given by reference.', items: [
      {connector: drop, status: {state: configured ? 'connected' : 'not_configured', state_label: configured ? 'Configured' : 'Not configured'}},
      {connector: keka, status: {state: 'not_configured', state_label: 'Not configured'}},
      {connector: {id: 'payroll_challans', kind: 'module', name: 'Challans and payments', category: 'module', status_label: 'ComplyMgmt.ai module'}, status: {}, module: notSub}]}),
    'GET /connectors/drop_folder': () => json(200, {connector: drop, env_prefix: 'RECORDS_CONN_ABCD1234_', resources: ['employees', 'attendance', 'payroll'],
      schema: [{key: 'folder', label: 'Drop folder', kind: 'path', required: true}, {key: 'token', label: 'Token', kind: 'secret_ref'}], status: {state: 'not_configured'},
      config: configured ? {name: 'Synthetic drop', settings: {folder: 'hr'}, secret_refs: {}, scopes: ['employees'], schedule: 'daily'} : undefined}),
    'GET /connectors/keka': () => json(200, {connector: keka, schema: [], resources: ['employees'], status: {}}),
    'PUT /connectors/drop_folder/config': () => { configured = true; return json(200, {config: {}}); },
    'POST /connectors/drop_folder/test': () => json(200, {ok: true, status: 'ok', message: 'Drop folder found.', checks: ['employees: 1 file(s)']}),
    'POST /connectors/drop_folder/sync': () => { syncs.unshift(okSync); return json(200, {sync: okSync}); },
    'GET /connectors/drop_folder/syncs': () => json(200, {items: syncs}),
    'GET /modules/prompts': () => json(200, {need: 'challan', module: notSub}),
    'GET /connectors/payroll_challans': () => json(200, {connector: {id: 'payroll_challans', kind: 'module', name: 'Challans and payments', category: 'module', summary: 'x'}, schema: [], status: {}, module: notSub}),
  };
  const {w, mock} = await open('/records/workspace/integrations', {...me(ADMIN), routes});
  expect(w.find('h1').text()).toBe('Integrations');
  expect(w.find('[data-test=int-secrets-note]').text()).toContain('RECORDS_CONN_ABCD1234_');
  expect(w.find('[data-test=int-state-payroll_challans]').text()).toBe('Not subscribed');
  await w.find('[data-test=int-item-keka]').trigger('click'); await settle();
  expect(w.find('[data-test=int-endpoints]').text()).toContain('Needs vendor API spec');
  await w.find('[data-test=int-item-drop_folder]').trigger('click'); await settle();
  await w.find('[data-test=int-set-folder]').setValue('hr');
  await w.find('[data-test=int-ref-token]').setValue('env:RECORDS_CONN_ABCD1234_TOKEN');
  await w.find('[data-test=int-schedule]').setValue('daily');
  await w.find('[data-test=int-save]').trigger('click'); await settle();
  const putCall = apiCalls(mock, 'PUT', '/connectors/drop_folder/config')[0];
  const put = {...putCall, body: JSON.parse(putCall.body)};
  expect(put.body.secret_refs).toEqual({token: 'env:RECORDS_CONN_ABCD1234_TOKEN'});
  expect(put.body.settings).toEqual({folder: 'hr'});
  expect(put.body.schedule).toBe('daily');
  expect(put.headers['X-CSRF-Token']).toBe('csrf-token-1');
  await w.find('[data-test=int-test]').trigger('click'); await settle();
  expect(w.find('[data-test=int-test-result]').text()).toContain('Drop folder found.');
  await w.find('[data-test=int-sync]').trigger('click'); await settle();
  const res = w.find('[data-test=int-sync-result]').text();
  expect(res).toContain('Succeeded');
  expect(res).toContain('connector SFTP / CSV drop folder sync_1');
  expect(res).toContain('3 of 4 outputs ready');
  expect(w.findAll('[data-test=int-history] tbody tr')).toHaveLength(1);
  // Not-subscribed module: the subscribe prompt.
  await w.find('[data-test=int-item-payroll_challans]').trigger('click'); await settle();
  expect(w.find('[data-test=module-prompt-challan]').exists()).toBe(true);
  w.unmount();
});

test('Integrations is read-only without connector.manage', async () => {
  const drop = {id: 'drop_folder', kind: 'hrms', name: 'SFTP / CSV drop folder', category: 'generic', status: 'available', status_label: 'Available', summary: 'x'};
  const routes = {
    'GET /connectors': () => json(200, {env_prefix: 'RECORDS_CONN_ABCD1234_', note: 'n', items: [{connector: drop, status: {state: 'not_configured', state_label: 'Not configured'}}]}),
    'GET /connectors/drop_folder': () => json(200, {connector: drop, resources: ['employees'], schema: [{key: 'folder', label: 'Drop folder', kind: 'path'}], status: {}}),
    'GET /connectors/drop_folder/syncs': () => json(200, {items: []}),
  };
  const {w} = await open('/records/workspace/integrations', {...me([...READ, 'connector.read', 'module.read']), routes});
  await w.find('[data-test=int-item-drop_folder]').trigger('click'); await settle();
  expect(w.find('[data-test=int-save]').exists()).toBe(false);
  expect(w.text()).toContain('Administrators configure and sync connectors.');
  w.unmount();
});

test('Returns overview shows the challan prompt; Request a demo files a service request; subscribed module opens with a hand-off', async () => {
  const opened = [];
  vi.stubGlobal('open', (u) => { opened.push(u); return null; });
  const routes = {
    'GET /modules/prompts': ({query}) => json(200, query.need === 'challan' ? {need: 'challan', module: notSub} : {need: query.need, module: sub}),
    'POST /service/requests': () => json(201, {id: 'sr_1', status: 'new'}),
    'POST /modules/platform_inspections/handoff': () => json(200, {url: 'https://complymgmt.ai/records-handoff#token=k.p.s', expires_at: '2026-10-20T09:02:00Z'}),
  };
  const {w, mock} = await open('/records/workspace/returns', {...me(ADMIN), routes});
  const p = w.find('[data-test=module-prompt-challan]');
  expect(p.exists()).toBe(true);
  expect(p.find('[data-test=module-subscribe]').attributes('href')).toBe(prompt.subscribe_url);
  expect(p.find('[data-test=module-price]').text()).toContain('pricing page');
  await p.find('[data-test=module-demo]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/service/requests')[0].body).type).toBe('other');
  expect(w.find('[data-test=module-prompt-challan]').text()).toContain('Demo requested');
  w.unmount();
  const r2 = await open('/records/workspace/inspection-packs/new', {...me(ADMIN), routes});
  const ip = r2.w.find('[data-test=module-prompt-inspection]');
  await ip.find('[data-test=module-open]').trigger('click'); await settle();
  expect(opened[0]).toContain('#token=');
  expect(JSON.parse(apiCalls(r2.mock, 'POST', '/modules/platform_inspections/handoff')[0].body).context).toBe('inspection');
  r2.w.unmount();
});

test('Home shows module cards with counts and subscribe links', async () => {
  const routes = {'GET /modules': () => json(200, {items: [sub, notSub]})};
  const {w} = await open('/records/workspace', {...me(ADMIN), routes});
  const cards = w.find('[data-test=module-cards]');
  expect(cards.exists()).toBe(true);
  expect(cards.find('[data-test=module-card-platform_inspections]').text()).toContain('2 open inspections');
  expect(cards.find('[data-test=module-card-payroll_challans]').text()).toContain('Subscribe');
  w.unmount();
});

test('MySpace module intents', () => {
  expect(parse('file PF challan').intent).toBe('module_challan');
  expect(parse('renew CLRA licence').intent).toBe('module_licence');
  expect(parse('inspection notice received').intent).toBe('module_inspection');
  expect(parse("what's due this week").intent).toBe('due_week');
});

test('CL-INT-02 wage restructuring: propose, 50% test and PF / ESI effect, approve, apply; manual fallback', async () => {
  const run0 = {id: 'wp1', period: '2026-09', status: 'proposed', proposal_hash: 'h1', provider: 'synthetic-only', engine_version: 'fx-1', rule_version: 'fx-r1',
    changes: [{employee_code: 'SYN001', location_id: 'loc1', field: 'basic_pay', old: '15000.00', new: '18000.00', evidence: 'fixture://synthetic'}], evidence: ['fixture://synthetic']};
  let run = run0;
  const line = (ex, pf) => ({employee: 'SYN001', total_remuneration: '30000.00', wages_as_paid: ex === '0.00' ? '18000.00' : '15000.00', exclusions: ex === '0.00' ? '12000.00' : '15000.00',
    excess_over_50pct: ex, wages_per_code: '18000.00', pf_base_now: '15000.00', pf_base_per_code: pf, employer_pf_delta: ex === '0.00' ? '0.00' : '360.00'});
  const analysis = () => ({proposal: run, period: '2026-09', after_source: run.status === 'applied' ? 'applied dataset version ds_new' : 'proposal laid over the original (not stored)',
    before: {summary: {employees_with_excess: '1', total_excess_over_50pct: '3000.00', total_employer_pf_delta_per_month: '360.00'}, employees: [line('3000.00', '18000.00')]},
    after: {summary: {employees_with_excess: '0', total_excess_over_50pct: '0.00', total_employer_pf_delta_per_month: '0.00'}, employees: [line('0.00', '18000.00')]},
    esi: {wage_ceiling: '21000', basis: 'Today: gross less overtime.', rows: [{employee: 'SYN001', esi_base_now: '30000.00', covered_now: false, esi_base_per_code_before: '18000.00', esi_base_per_code_after: '18000.00', covered_after: true}, {employee: 'SYN002', esi_base_now: '12000.00', covered_now: true, esi_base_per_code_before: '', esi_base_per_code_after: '', covered_after: null}]},
    note: 'For review only.'});
  const view = {module: {id: 'wages_restructuring', state: 'subscribed', needs: ['restructuring']}, mode: 'bridge'};
  const routes = {
    'GET /modules/wages_restructuring/restructure': () => json(200, {...view, runs: run.status ? [run] : []}),
    'GET /datasets': () => json(200, {datasets: [{id: 'ds1', name: 'Synthetic payroll', periods: ['2026-08', '2026-09']}]}),
    'POST /modules/wages_restructuring/proposals': () => json(201, {proposal: run, sent: {rows: 1, note: 'Only opaque row tokens were sent.'}}),
    'GET /modules/wages_restructuring/proposals/wp1/analysis': () => json(200, analysis()),
    'POST /modules/wages_restructuring/proposals/wp1/review': () => { run = {...run, status: 'approved'}; return json(200, {proposal: run}); },
    'POST /modules/wages_restructuring/proposals/wp1/apply': () => { run = {...run, status: 'applied', result_dataset_id: 'ds_new'}; return json(200, {proposal: run}); },
  };
  const {w, mock} = await open('/records/workspace/integrations/wages', {...me([...ADMIN, 'approval.decide']), routes});
  expect(w.find('h1').text()).toBe('Wage restructuring');
  expect(w.find('[data-test=wr-period]').element.value).toBe('2026-09');
  await w.find('[data-test=wr-send]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/modules/wages_restructuring/proposals')[0].body)).toEqual({dataset_id: 'ds1', period: '2026-09', mode: 'restructure'});
  expect(w.find('[data-test=wr-changes]').text()).toContain('18,000.00');
  expect(w.find('[data-test=wr-summary]').text()).toContain('1 → 0');
  expect(w.find('[data-test=wr-test]').text()).toContain('3,000.00 → 0.00');
  expect(w.find('[data-test=wr-detail]').text()).toContain('₹21,000.00');
  expect(w.find('[data-test=wr-esi]').text()).toContain('30,000.00');
  expect(w.find('[data-test=wr-esi]').text()).toContain('Not computed');
  await w.find('[data-test=wr-approve]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/modules/wages_restructuring/proposals/wp1/review')[0].body).proposal_hash).toBe('h1');
  await w.find('[data-test=wr-apply]').trigger('click'); await settle();
  expect(w.find('[data-test=wr-dataset-link]').exists()).toBe(true);
  expect(w.find('[data-test=wr-detail]').text()).toContain('applied dataset version ds_new');
  w.unmount();
  // Without the wages API: the three-step hand-off.
  const r2 = await open('/records/workspace/integrations/wages', {...me(ADMIN), routes: {
    'GET /modules/wages_restructuring/restructure': () => json(200, {module: {state: 'subscribed'}, mode: 'manual', manual: {note: 'The wages API is not configured.'}, runs: []}),
    'GET /datasets': () => json(200, {datasets: []})}});
  expect(r2.w.find('[data-test=wr-manual]').text()).toContain('wages API is not configured');
  r2.w.unmount();
});
