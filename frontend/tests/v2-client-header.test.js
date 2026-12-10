// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Stale client header handling and the in-progress state while a client opens.
// Synthetic clients only. The 404/403 decision itself lives with the API.
import {test, expect, afterEach, vi} from 'vitest';
import {flushPromises} from '@vue/test-utils';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, wctx, saveContext, installClientHeaderGuard, isStaleClientResponse} from '../src/v2/workContext.js';
import {session, setTabClient, getTabClient} from '../src/v2/api.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); setTabClient(''); });

const ok = (status, body) => ({status, body, headers: {}});

function jsonResponse(status, body) {
  const res = {
    ok: status >= 200 && status < 300,
    status,
    json: async () => body,
  };
  res.clone = () => ({json: async () => body});
  return res;
}

test('not_assigned and an unknown client on a list clear the client and open the portfolio', async () => {
  expect(isStaleClientResponse(403, {code: 'not_assigned', client_id: 'ent_old', error: 'rule'}, '/api/v2/datasets')).toBe(true);
  expect(isStaleClientResponse(403, {code: 'not_assigned', error: 'this approval is assigned to another reviewer'}, '/api/v2/approvals/1')).toBe(false);
  expect(isStaleClientResponse(404, {code: 'not_found', error: 'not found'}, '/api/v2/datasets')).toBe(true);
  expect(isStaleClientResponse(404, {code: 'not_found', error: 'not found'}, '/api/v2/datasets/ds-1')).toBe(false);
  expect(isStaleClientResponse(404, {code: 'not_found', error: 'no route GET /datasets'}, '/api/v2/datasets')).toBe(false);

  setTabClient('ent_old');
  wctx.requiresClient = true;
  wctx.context = {entity_id: 'ent_old', location_ids: [], period: '2026-09'};
  wctx.entity = {id: 'ent_old', name: 'Old Mill'};
  window.history.replaceState(null, '', '/records/workspace/runs/new/context');
  const inner = vi.fn(async () => jsonResponse(403, {code: 'not_assigned', client_id: 'ent_old', error: 'A consultant preparer works only on clients whose engagement names them as preparer or reviewer.'}));
  vi.stubGlobal('fetch', inner);
  installClientHeaderGuard();
  await fetch('/api/v2/datasets');
  expect(getTabClient()).toBe('');
  expect(wctx.entity).toBeNull();
  expect(wctx.context.entity_id).toBe('');
  expect(wctx.clientNotice).toContain('names them as preparer or reviewer');
  expect(wctx.clientNotice).toContain('Choose a client from the portfolio');
  expect(window.location.pathname).toBe('/records/workspace/clients');

  setTabClient('ent_missing');
  window.history.replaceState(null, '', '/records/workspace/locations');
  const missing = vi.fn(async () => jsonResponse(404, {code: 'not_found', error: 'not found'}));
  vi.stubGlobal('fetch', missing);
  installClientHeaderGuard();
  await fetch('/api/v2/locations?limit=500');
  expect(getTabClient()).toBe('');
  expect(wctx.clientNotice).toBe('That client could not be found. Choose a client from the portfolio.');
  expect(window.location.pathname).toBe('/records/workspace/clients');
});

test('a missing pack is not treated as a missing client', () => {
  expect(isStaleClientResponse(404, {code: 'not_found', error: 'not found'}, '/api/v2/bundles/bdl_missing')).toBe(false);
  expect(isStaleClientResponse(404, {code: 'not_found', error: 'not found'}, '/api/v2/locations/loc-1')).toBe(false);
});

test('opening a client shows progress and a second call waits on the same switch', async () => {
  session.user = {id: 'u1', name: 'Priya'};
  session.csrf = 'csrf-token-1';
  session.org = {id: 'org-1', kind: 'consultant'};
  session.checked = true;
  let release;
  const gate = new Promise(r => { release = r; });
  const calls = [];
  vi.stubGlobal('fetch', vi.fn(async (url, init) => {
    const method = (init?.method || 'GET').toUpperCase();
    calls.push(method + ' ' + url);
    if (method === 'PUT') await gate;
    return jsonResponse(200, {
      context: {entity_id: 'c1', location_ids: [], period: '2026-09'},
      entity: {id: 'c1', name: 'Mill'},
      entities: [], locations: [], periods: ['2026-09'],
      datasets: [], bundles: [],
      requires_client: true, org_kind: 'consultant',
    });
  }));
  const first = saveContext({entity_id: 'c1', location_ids: [], period: '2026-09'});
  expect(wctx.switching).toBe('Opening this client…');
  const second = saveContext({entity_id: 'c2', location_ids: [], period: '2026-09'});
  expect(second).toBe(first);
  expect(calls.filter(c => c.startsWith('PUT'))).toHaveLength(1);
  release();
  await first;
  expect(wctx.switching).toBe('');
  expect(wctx.context.entity_id).toBe('c1');
});

test('Work on this client disables the click and shows that it is opening', async () => {
  let release;
  const gate = new Promise(r => { release = r; });
  const items = [
    {client: {id: 'new', name: 'New Loom Pvt Ltd', code: 'NEW'}, status: 'active', active: false, stats: {locations: 1, employees: 0, missing_facts: null, last_bundle: null}, engagement: {preparer: {name: 'Kiran'}}},
  ];
  const routes = {
    'GET /clients': () => ok(200, {items, inbox: [], totals: {clients: 1, active_engagements: 1, open_returns: 0, overdue_returns: 0, missing_facts: 0}, returns_available: true, services: ['registers'], note: ''}),
    'GET /me/context': () => ok(200, {context: {entity_id: '', location_ids: [], period: ''}, entity: null, entities: [], locations: [], periods: [], requires_client: true, client_required: true, org_kind: 'consultant'}),
    'PUT /me/context': async ({body}) => { await gate; return ok(200, {context: body, entity: {id: body.entity_id, name: 'New Loom Pvt Ltd'}, entities: [], locations: [], periods: [], requires_client: true, client_required: false, org_kind: 'consultant'}); },
  };
  const caps = ['workspace.read', 'client.read', 'context.set', 'organization.read', 'location.read', 'run.read', 'output.read', 'source.read', 'mapping.read', 'validation.read'];
  const {w, mock} = await mountAt('/records/workspace/clients', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_preparer', role_label: 'Consultant preparer', capabilities: caps, location_ids: []}});
  const click = w.find('[data-test=work-NEW]').trigger('click');
  await flushPromises();
  expect(w.find('[data-test=client-switch]').text()).toContain('Opening this client');
  expect(w.find('[data-test=work-NEW]').attributes('disabled')).toBeDefined();
  expect(w.find('[data-test=work-NEW]').text()).toContain('Setting');
  await w.find('[data-test=work-NEW]').trigger('click');
  expect(apiCalls(mock, 'PUT', '/me/context')).toHaveLength(1);
  release();
  await click;
  await settle();
  expect(w.find('[data-test=client-switch]').exists()).toBe(false);
  w.unmount();
});
