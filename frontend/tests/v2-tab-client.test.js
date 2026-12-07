// The active client is pinned per browser tab: sessionStorage keeps the
// client the server confirmed and every API call names it in
// X-Records-Client, so another tab switching clients cannot move this one.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle} from '../src/v2/testing/harness.js';
import {wctx, resetContext, saveContext, discardUnsaved} from '../src/v2/workContext.js';
import {setTabClient, getTabClient, api} from '../src/v2/api.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); setTabClient(''); sessionStorage.clear(); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'location.read', 'location.manage', 'context.set', 'client.read', 'source.read', 'output.read', 'run.read', 'applicability.read'];

function routes() {
  const ctx = {entity_id: 'ent-a', location_ids: [], period: ''};
  const ents = [{id: 'ent-a', name: 'Packfora (synthetic)', kind: 'client', status: 'active', location_ids: ['loc-1']}, {id: 'ent-b', name: 'E2E Multi-State (synthetic)', kind: 'client', status: 'active', location_ids: ['loc-2']}];
  const view = () => ok(200, {context: {...ctx}, entity: ents.find(e => e.id === ctx.entity_id) || null, entities: ents, locations: [], periods: [], requires_client: true, client_required: !ctx.entity_id, org_kind: 'consultant'});
  return {
    'GET /me/context': view,
    'PUT /me/context': ({body}) => { Object.assign(ctx, typeof body === 'string' ? JSON.parse(body) : body); return view(); },
  };
}

test('the tab adopts the confirmed client and sends it on every request', async () => {
  const {mock} = await mountAt('/records/workspace/locations', {routes: routes(), orgKind: 'consultant', me: {workspace: 'consultant', role: 'karma_vertical_head', role_label: 'Karma vertical head', capabilities: CAPS, location_ids: []}});
  await settle();
  expect(wctx.context.entity_id).toBe('ent-a');
  expect(getTabClient()).toBe('ent-a');
  expect(sessionStorage.getItem('records.client')).toBe('ent-a');
  await api('/locations');
  const last = mock.calls.filter(c => c.url.startsWith('/api/v2/locations')).at(-1);
  expect(last.headers['X-Records-Client']).toBe('ent-a');

  await saveContext({entity_id: 'ent-b'});
  await settle();
  expect(getTabClient()).toBe('ent-b');
  await api('/locations');
  expect(mock.calls.filter(c => c.url.startsWith('/api/v2/locations')).at(-1).headers['X-Records-Client']).toBe('ent-b');
  // Sign-in calls never carry it.
  await api('/auth/logout', {method: 'POST'}).catch(() => {});
  const lo = mock.calls.filter(c => c.url === '/api/v2/auth/logout').at(-1);
  expect(lo && lo.headers['X-Records-Client']).toBeUndefined();
});
