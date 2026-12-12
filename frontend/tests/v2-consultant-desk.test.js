// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Consultant portfolio month, next action, filters, CSV and the chaser outbox.
// Synthetic clients only. Nothing in these tests is delivered.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext} from '../src/v2/workContext.js';
import {resetPortfolioMonth} from '../src/v2/journey.js';
import {overdueDays, snapWorkspacePeriod, filterClients, sortClients, portfolioCsv, localQueue, chaserDraft, DELIVERY_QUEUED, pinPeriod} from '../src/v2/consultantDesk.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); resetPortfolioMonth(); pinPeriod(''); });

const ok = (status, body) => ({status, body, headers: {}});
const ADMIN = ['workspace.read', 'client.read', 'client.manage', 'client.handoff', 'context.set', 'organization.read', 'location.read', 'run.read', 'output.read', 'source.read', 'mapping.read', 'validation.read'];

test('a saved month that has no payroll snaps to the latest month that does, and an explicit pin stays', () => {
  expect(snapWorkspacePeriod('2026-09', ['2025-09'], '')).toBe('2025-09');
  expect(snapWorkspacePeriod('2025-09', ['2025-09', '2025-12'], '')).toBe('');
  expect(snapWorkspacePeriod('2026-09', ['2025-09'], '2026-09')).toBe('');
  expect(snapWorkspacePeriod('', ['2025-09'], '')).toBe('');
  const end = new Date(Date.UTC(2026, 9, 18));
  expect(overdueDays('2025-09', end)).toBeGreaterThan(300);
  expect(overdueDays('2026-10', end)).toBe(0);
});

test('filters, sort and CSV use the portfolio columns', () => {
  const rows = [
    {client: {id: 'a', name: 'Alpha Mills', code: 'A', industry: 'Textiles'}, stats: {locations: 2}, journey: {stage: 'awaiting_data', label: 'Awaiting data', action: 'Upload September 2025 payroll'}, month: '2025-09', overdueDays: 40, engagement: {preparer: {name: 'Kiran'}}, lastActivity: '2025-10-02'},
    {client: {id: 'b', name: 'Beta Retail', code: 'B', industry: ''}, stats: {locations: 1}, journey: {stage: 'checks', label: 'Checks not run', action: 'Run the checks'}, month: '2025-09', overdueDays: 0, engagement: {preparer: {name: 'Asha'}}, lastActivity: ''},
  ];
  expect(filterClients(rows, {overdue: 'yes'})).toHaveLength(1);
  expect(filterClients(rows, {vertical: 'Not set'})[0].client.name).toBe('Beta Retail');
  expect(filterClients(rows, {consultant: 'Kiran', q: 'alpha'})).toHaveLength(1);
  expect(sortClients(rows, 'overdue', 'desc')[0].client.id).toBe('a');
  const csv = portfolioCsv(rows);
  expect(csv.split('\n')[0]).toBe('Client,Locations,Month,Stage,Next action,Overdue days,Owner,Last activity');
  expect(csv).toContain('Alpha Mills');
  expect(csv).toContain('Upload September 2025 payroll');
  expect(csv).toContain('Kiran');
  const queued = localQueue(rows[0], '2025-09', new Date(Date.UTC(2026, 9, 18)));
  expect(queued[0].kind).toBe('missing_upload');
  const draft = chaserDraft(queued[0], {name: 'Synthetic HR', email: 'hr@loom.example'}, 'email');
  expect(draft.body).toContain('Synthetic HR');
  expect(draft.body).toContain('not delivered');
  expect(DELIVERY_QUEUED).toBe('Queued (delivery provider not connected)');
});

test('portfolio defaults to the latest payroll month and queues a chaser to the client contact', async () => {
  pinPeriod('');
  const items = [{
    client: {id: 'loom', name: 'Synthetic Loom', code: 'LOOM', industry: 'Textiles'},
    status: 'active', active: true,
    stats: {locations: 1, employees: 0, missing_facts: null, last_bundle: null},
    engagement: {preparer: {name: 'Kiran'}, client_contacts: [{name: 'Synthetic HR', role: 'HR', email: 'hr@loom.example', phone: '+91 90000 00001'}]},
  }];
  let ctx = {entity_id: 'loom', location_ids: [], period: '2026-09'};
  const routes = {
    'GET /clients': () => ok(200, {items, inbox: [], totals: {clients: 1, active_engagements: 1, open_returns: 0, overdue_returns: 0, missing_facts: 0}, returns_available: true, services: ['registers'], note: 'Totals cover only the clients listed here.'}),
    'GET /me/context': () => ok(200, {context: ctx, entity: {id: 'loom', name: 'Synthetic Loom'}, entities: [{id: 'loom', name: 'Synthetic Loom', kind: 'client', status: 'active', location_ids: ['loc-1']}], locations: [], periods: ['2025-09'], requires_client: true, client_required: false, org_kind: 'consultant'}),
    'PUT /me/context': ({body}) => { ctx = {...ctx, ...body}; return routes['GET /me/context'](); },
    'GET /clients/desk': () => ok(200, {
      period: '2025-09', suggested_period: '2025-09',
      clients: [{id: 'loom', latest_period: '2025-09', review_state: '', last_activity: ''}],
      open: [{client_id: 'loom', client_name: 'Synthetic Loom', location_id: 'loc-1', location_name: 'Tiruppur unit', period: '2025-09', days: 400, kind: 'missing_upload', summary: 'Payroll for September 2025 has not been uploaded for Tiruppur unit.'}],
      history: [], snoozed: [], delivery_note: DELIVERY_QUEUED,
    }),
    'POST /clients/chasers': ({body}) => ok(201, {id: 'chs_1', status: 'queued', delivery: DELIVERY_QUEUED, ...body, to_name: 'Synthetic HR'}),
  };
  const {w, mock} = await mountAt('/records/workspace/clients', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_admin', role_label: 'Consultant administrator', capabilities: ADMIN, location_ids: []}});
  expect(w.find('[data-test=portfolio-month-select]').element.value).toBe('2025-09');
  expect(w.find('[data-test=journey-stage]').text()).toBe('Awaiting data');
  expect(w.find('[data-test=client-cards]').text()).toContain('Upload September 2025 payroll');
  expect(w.find('[data-test=current-client]').text()).toBe('Current client');
  const puts = apiCalls(mock, 'PUT', '/me/context').map(c => JSON.parse(c.body).period);
  expect(puts).toContain('2025-09');
  expect(w.find('[data-test=chaser-queue]').text()).toContain('Tiruppur unit');
  expect(w.find('[data-test=delivery-state]').text()).toContain(DELIVERY_QUEUED);
  expect(w.find('[data-test=chaser-history]').text()).toContain('Nothing has been queued yet.');
  await w.find('[data-test=chaser-preview]').trigger('click');
  await settle();
  expect(w.find('[data-test=chaser-dialog]').text()).toContain('hr@loom.example');
  expect(w.find('[data-test=chaser-dialog]').text()).toContain('not delivered');
  await w.find('[data-test=chaser-send]').trigger('click');
  await settle();
  const sent = JSON.parse(apiCalls(mock, 'POST', '/clients/chasers')[0].body);
  expect(sent.to_email).toBe('hr@loom.example');
  expect(sent.channel).toBe('email');
  expect(sent.client_id).toBe('loom');
  expect(w.find('[data-test=chase-note]').text()).toContain('Queued');
  expect(w.find('[data-test=chase-note]').text()).not.toContain('Delivered');
  w.unmount();
});

test('no engagement recorded offers a way to record one', async () => {
  const routes = {
    'GET /me/context': () => ok(200, {context: {entity_id: '', location_ids: [], period: ''}, entity: null, entities: [], locations: [], periods: [], requires_client: true, client_required: true, org_kind: 'consultant'}),
    'GET /clients/none': () => ok(200, {client: {id: 'none', name: 'Synthetic New Co', code: 'NEW'}, status: 'no_engagement', active: false, can_manage: true, can_handoff: false, engagement: null, members: [], handoff_targets: [], handoffs: [], subjects: [], services: ['registers'], locations: [], history: []}),
  };
  const {w} = await mountAt('/records/workspace/clients/none', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_admin', role_label: 'Consultant administrator', capabilities: ADMIN, location_ids: []}});
  expect(w.find('[data-test=no-engagement]').text()).toContain('No engagement recorded.');
  await w.find('[data-test=record-engagement]').trigger('click');
  await settle();
  expect(w.find('#ce-scope').exists()).toBe(true);
  expect(w.find('[data-test=save-engagement]').text()).toContain('Save engagement');
  w.unmount();
});
