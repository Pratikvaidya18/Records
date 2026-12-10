// The active client is pinned per browser tab: sessionStorage keeps the
// client the server confirmed and every API call names it in
// X-Records-Client, so another tab switching clients cannot move this one.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, resetApp} from '../src/v2/testing/harness.js';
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

// Staging spot-check t39 (item 3): the server now answers 404 for a tab
// client that does not exist and 403 not_assigned for one the user is not
// named on. A tab left on such a client drops it and reads the session's
// own context instead of losing the context screen.
for (const [label, refuse] of [['unknown', ok(404, {error: 'not found', code: 'not_found'})], ['unassigned', ok(403, {error: 'rule', code: 'not_assigned'})]]) {
  test(`a tab pinned to an ${label} client falls back to the session's client`, async () => {
    resetApp(); await settle(); // the sign-out watcher of the previous test clears the tab first
    setTabClient('ent-gone');
    const r = routes();
    const view = r['GET /me/context'];
    r['GET /me/context'] = ({headers}) => (headers?.['X-Records-Client'] === 'ent-gone' ? refuse : view());
    const {mock} = await mountAt('/records/workspace/locations', {routes: r, orgKind: 'consultant', me: {workspace: 'consultant', role: 'karma_vertical_head', role_label: 'Karma vertical head', capabilities: CAPS, location_ids: []}});
    await settle();
    expect(wctx.available).toBe(true);
    expect(wctx.error).toBeNull();
    expect(wctx.context.entity_id).toBe('ent-a');
    expect(getTabClient()).toBe('ent-a');
    const ctxCalls = mock.calls.filter(c => c.url.startsWith('/api/v2/me/context') && c.method === 'GET');
    expect(ctxCalls[0].headers['X-Records-Client']).toBe('ent-gone');
    expect(ctxCalls.at(-1).headers['X-Records-Client']).toBeUndefined();
  });
}
