// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Phase 2 C screens: KAR01 queue, KAR02 case, RET02 workbench, client
// managed-service requests in Help, MySpace intents. Mock API only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';
import {parse} from '../src/v2/assistant.js';
import {setActing} from '../src/v2/api.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); setActing(null); });

const ok = body => ({status: 200, body});
const karma = role => ({role, role_label: role, workspace: 'karma', org_kind: 'karma',
  capabilities: role === 'karma_manager' ? ['service.manage', 'service.read', 'workspace.read'] : ['service.read', 'service.work', 'support.access', 'workspace.read']});
const caseSummary = (over = {}) => ({id: 'svc_1', number: 1, reference: 'SR-0001', client_org_id: 'org-c', client_org_name: 'Client Pvt Ltd (synthetic)', type: 'prepare_returns',
  title: 'Half-yearly CLRA return', status: 'new', priority: 'normal', assignee_id: '', assignee_name: '', due_at: '2026-10-24T09:00:00Z', sla: 'on_track', escalated: false,
  subject: {}, created_at: '2026-10-19T09:00:00Z', updated_at: '2026-10-19T09:00:00Z', created_by_name: 'Asha Admin', attachments: 0, ...over});
const queue = items => ({items, counts: {total: items.length, open: items.length, unassigned: 1, breached: 0, due_soon: 1, escalated: 0, mine: 0},
  by_status: {new: 1}, clients: [{id: 'org-c', name: 'Client Pvt Ltd (synthetic)'}], staff: [{id: 'u-op', name: 'Omkar Operator', role: 'karma_operator', role_label: 'Karma operator'}],
  scope: 'all cases of your Karma team', statuses: [], target_note: 'Service targets are internal working targets.'});

test('KAR01: real counts, SLA badges and bulk triage of selected cases', async () => {
  const {w, mock} = await mountAt('/records/workspace/service', {me: karma('karma_manager'), routes: {
    'GET /service/cases': () => ok(queue([caseSummary()])),
    'POST /service/cases/bulk': () => ok({done: 1, results: [{id: 'svc_1', ok: true}]}),
  }});
  expect(w.find('h1').text()).toBe('Karma service queue');
  expect(w.text()).toContain('Unassigned');
  expect(w.text()).toContain('SR-0001');
  expect(w.text()).toContain('On track');
  await w.find('input[aria-label="Select SR-0001"]').setValue(true);
  await btn(w, 'Mark triaged').trigger('click');
  await settle();
  const call = apiCalls(mock, 'POST', '/service/cases/bulk');
  expect(call).toHaveLength(1);
  expect(JSON.parse(call[0].body)).toEqual({ids: ['svc_1'], action: 'triage'});
  expect(w.text()).toContain('1 of 1 cases updated.');
  w.unmount();
});

test('KAR01: an operator gets no bulk controls', async () => {
  const {w} = await mountAt('/records/workspace/service', {me: karma('karma_operator'), routes: {'GET /service/cases': () => ok({...queue([]), scope: 'cases assigned to you'})}});
  expect(w.text()).toContain('No case is assigned to you yet.');
  expect(w.find('input[aria-label="Select all cases"]').exists()).toBe(false);
  w.unmount();
});

test('KAR02: without a grant the workspace cannot be opened; with one the operator enters it under the acting header', async () => {
  const base = {...caseSummary({status: 'in_progress', assignee_id: 'u1', assignee_name: 'Omkar Operator'}), notes: 'Please prepare', timeline: [
    {id: 'e1', at: '2026-10-19T09:00:00Z', kind: 'created', side: 'client', actor_name: 'Asha Admin', text: 'Asked for help', internal: false},
    {id: 'e2', at: '2026-10-19T10:00:00Z', kind: 'note', side: 'karma', actor_name: 'Omkar', text: 'Check licence', internal: true}],
  handoffs: [], escalation: null, attachments_list: [], next_statuses: ['waiting_client', 'ready_for_review'], support_activity: [], target_note: 't'};
  let withGrant = false;
  const {w, mock} = await mountAt('/records/workspace/service/svc_1', {me: karma('karma_operator'), routes: {
    'GET /service/cases/:id': () => ok(withGrant
      ? {...base, grant: {id: 'grt_1', scope: 'prepare', expires_at: '2026-10-19T12:00:00Z', created_by_email: 'admin@client.test'}, client_context: {datasets: 1, bundles: 0, locations: ['Hosur (Tamil Nadu)']}, can: {manage: false, work: true, enter_workspace: true}}
      : {...base, grant: null, client_context: {grant_needed: 'The client has not granted Karma access.'}, can: {manage: false, work: true, enter_workspace: false}}),
    'GET /service/staff': () => ok({items: []}),
  }});
  expect(w.text()).toContain('No access');
  expect(btn(w, 'Open client workspace')).toBeUndefined();
  expect(w.find('.r-int').text()).toContain('Internal');
  w.unmount();
  const m2 = await mountAt('/records/workspace/service/svc_1', {me: karma('karma_operator'), routes: {
    'GET /service/cases/:id': () => ok({...base, grant: {id: 'grt_1', scope: 'prepare', expires_at: '2026-10-19T12:00:00Z', created_by_email: 'admin@client.test'}, client_context: {datasets: 1, bundles: 0, locations: ['Hosur (Tamil Nadu)']}, can: {manage: false, work: true, enter_workspace: true}}),
    'GET /service/staff': () => ok({items: []}),
  }});
  expect(m2.w.text()).toContain('Access granted');
  await btn(m2.w, 'Open client workspace').trigger('click');
  await settle();
  const me = m2.mock.calls.filter(c => c.url === '/api/v2/me').at(-1);
  expect(me.headers['X-Records-Acting-Org']).toBe('org-c');
  // service routes never carry the acting header
  const svc = m2.mock.calls.filter(c => c.url.startsWith('/api/v2/service/'));
  expect(svc.every(c => !c.headers['X-Records-Acting-Org'])).toBe(true);
  expect(mock.calls.length).toBeGreaterThan(0);
  expect(withGrant).toBe(false);
  m2.w.unmount();
});

test('RET02: workbench shows prefilled fields with their source, saves a version and generates', async () => {
  const draft = (version, values, complete) => ({id: 'wbd_1', form_id: 'C-L-BONUS-D', form: {form: 'FORM D', title: 'Annual Return – Bonus paid', frequency: 'annual', filed_by: 'Employer', due: 'within 30 days', mode: 'paper', reference: 'Bonus Rules r.5'},
    fields: [{id: 'E10', cell: 'E10', label: '4. Total number of employees:', line: '4. Total number of employees:', column: '', section: '', kind: 'number', required: true},
      {id: 'E8', cell: 'E8', label: '2. Name of industry:', line: '', column: '', section: '', kind: 'text', required: true}],
    tables: [], checks: [], location_id: 'loc-blr', location_name: 'Bengaluru HQ office', period: '2025-03', period_label: 'Apr 2024 – 31 Mar 2025', values, table_rows: {}, version,
    prefill: {E10: {value: '3', source: 'From dataset “X”: bonus register, 3 employees'}}, not_prefilled: {}, edited: [], dataset: {id: 'ds', name: 'X', records: 3}, stale: false, stale_fields: [],
    validation: complete ? {complete: true, missing: [], errors: [], filled: 2, required: 2} : {complete: false, missing: [{field: 'E8', label: '2. Name of industry:', message: 'Required', guidance: 'Not in your data: enter it from your records.'}], errors: [], filled: 1, required: 2},
    versions: version ? [{n: 1, saved_at: '2026-10-19T09:00:00Z', saved_by: 'Priya', note: '', hash: 'h'}] : [], generations: [], can: {write: true, generate: true}, label: 'Prepared from your data; Records does not file returns.'});
  const {w, mock} = await mountAt('/records/workspace/returns/wbd_1', {me: {capabilities: ['return.read', 'return.write', 'output.create', 'output.read', 'workspace.read'], workspace: 'company', role: 'preparer'}, routes: {
    'GET /workbench/drafts/:id': () => ok(draft(0, {E10: '3'}, false)),
    'PUT /workbench/drafts/:id': () => ok(draft(1, {E10: '3', E8: 'Retail'}, true)),
    'POST /workbench/drafts/:id/generate': () => ok({...draft(1, {E10: '3', E8: 'Retail'}, true), generated: {id: 'wbg_1', name: 'C-L-BONUS-D_v1.xlsx', version: 1, download_url: '/api/v2/workbench/drafts/wbd_1/files/wbg_1'}}),
  }});
  expect(w.text()).toContain('Prepared from your data; Records does not file returns.');
  expect(w.text()).toContain('From your data');
  expect(w.text()).toContain('Not in your data: enter it from your records.');
  expect(btn(w, 'Generate return').attributes('disabled')).toBeDefined();
  await w.find('input[aria-label="2. Name of industry:"]').setValue('Retail');
  await btn(w, 'Save version').trigger('click');
  await settle();
  const put = apiCalls(mock, 'PUT', '/workbench/drafts/wbd_1');
  expect(JSON.parse(put[0].body)).toMatchObject({values: {E10: '3', E8: 'Retail'}, base_version: 0});
  expect(w.text()).toContain('Saved as version 1.');
  await btn(w, 'Generate return').trigger('click');
  await settle();
  expect(apiCalls(mock, 'POST', '/workbench/drafts/wbd_1/generate')).toHaveLength(1);
  expect(w.text()).toContain('Generated C-L-BONUS-D_v1.xlsx');
  w.unmount();
});

test('Help: a client asks Karma for help and grants time-bound access', async () => {
  const requests = [];
  const {w, mock} = await mountAt('/records/help', {me: {capabilities: ['service.request', 'support.grant', 'workspace.read', 'location.read'], workspace: 'company', role: 'company_admin'}, routes: {
    'GET /service/requests': () => ok({items: requests, open: requests.length, total: requests.length, provider_available: true, note: 'Karma works only while you grant access.', target_note: ''}),
    'POST /service/requests': ({body}) => { const r = caseSummary({title: body.title || 'Prepare returns'}); requests.push(r); return {status: 201, body: r}; },
    'GET /service/requests/:id': () => ok({...caseSummary(), notes: 'n', timeline: [], attachments_list: [], support_activity: [], grant: null}),
    'GET /support/grants': () => ok({items: [], grantees: [{id: 'org-k', name: 'Karma Management (synthetic)', kind: 'karma'}]}),
    'POST /support/grants': () => ({status: 201, body: {id: 'grt_1'}}),
  }});
  expect(w.text()).toContain('Managed service requests');
  await btn(w, 'Request help from Karma').trigger('click');
  await w.find('form[aria-label="Request help from Karma"] textarea').setValue('Please prepare the CLRA half-yearly return for Hosur.');
  await w.find('form[aria-label="Request help from Karma"]').trigger('submit');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/service/requests')[0].body)).toMatchObject({type: 'prepare_returns', notes: 'Please prepare the CLRA half-yearly return for Hosur.'});
  expect(w.text()).toContain('Request SR-0001 sent to Karma');
  await w.find('form[aria-label="Grant Karma access"] input[placeholder^="e.g."]').setValue('Karma prepares the CLRA return');
  await w.find('form[aria-label="Grant Karma access"]').trigger('submit');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/support/grants')[0].body)).toEqual({grantee_org_id: 'org-k', scope: 'prepare', hours: 48, reason: 'Karma prepares the CLRA return'});
  w.unmount();
});

test('Returns overview links calendar items to their workspace and to the workbench', async () => {
  const ret = {items: [{id: 'ret_00000000000000000001', location_id: 'loc-chn', location_name: 'Chennai contractor site', state: 'Tamil Nadu', obligation: 'Return (Form XXIV)', authority: 'ALC', act_code: 'clra', period: '2026-06', due_date: '2026-07-30', status: 'overdue', computed_status: 'overdue', provenance: {source: 'pack', status: 'owner_supplied_unverified'}, format_note: 'pack format(s): C-L-CLRA-XXIV'}], unsupported: [], note: ''};
  const {w} = await mountAt('/records/workspace/returns?from=2026-06&to=2026-07', {returns: ret});
  expect(link(w, 'Open the return workbench').attributes('href')).toBe('/records/workspace/returns/new');
  expect(link(w, 'Open workbench (C-L-CLRA-XXIV)').attributes('href')).toContain('/records/workspace/returns/new?form=C-L-CLRA-XXIV&location=loc-chn&period=2026-06');
  expect(link(w, 'Open workspace').attributes('href')).toBe('/records/workspace/returns/ret_00000000000000000001');
  w.unmount();
});

test('MySpace understands "request help from Karma" and "status of my service requests"', () => {
  const ctx = {locations: [], datasetPeriods: [], today: new Date('2026-10-19')};
  expect(parse('request help from Karma', ctx).intent).toBe('karma_help');
  expect(parse('status of my service requests', ctx).intent).toBe('karma_status');
  expect(parse("what's due this month", ctx).intent).toBe('returns');
});
