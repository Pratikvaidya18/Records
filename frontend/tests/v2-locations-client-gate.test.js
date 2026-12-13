// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// O-7 (Marvel/DC run on d5b734e, 12 Dec 2026): a consultant desk with no client
// chosen (or no location.read) opened /records/workspace/locations and logged a
// 403 from GET /locations?limit=100. The page asks the client-scope gate first,
// as the shared store does (M-03), and makes no call the server would refuse.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mountAt as mountRaw, settle, apiCalls} from '../src/v2/testing/harness.js';

beforeEach(() => { vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 9, 19, 10, 0, 0)}); });
const mounted = [];
afterEach(() => { while (mounted.length) { try { mounted.pop().unmount(); } catch { /* gone */ } } vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });
const mountAt = async (...a) => { const r = await mountRaw(...a); mounted.push(r.w); return r; };

const CAPS = ['workspace.read', 'source.read', 'location.read', 'output.read', 'return.read', 'approval.read', 'repository.read', 'organization.read', 'holiday_calendar.read'];
const me = (caps, role = 'consultant_admin', label = 'Consultant administrator', workspace = 'consultant') => ({me: {role, role_label: label, workspace, capabilities: caps, location_ids: []}});
const ok = (status, body) => ({status, body});
const refused = () => ok(403, {code: 'not_assigned', error: 'Choose a client first.'});
const noClient = extra => ({
  'GET /me/context': () => ok(200, {context: {entity_id: '', location_ids: [], period: ''}, entity: null, entities: [], locations: [], periods: [],
    requires_client: true, client_required: true, not_assigned: '', org_kind: 'consultant', ...extra}),
  'GET /locations': refused, 'GET /datasets': refused,
});

test('O-7: the Locations page makes no /locations call for a consultant desk with no client chosen', async () => {
  const {w, mock} = await mountAt('/records/workspace/locations', {...me(CAPS), orgKind: 'consultant', routes: noClient()}); // the page shows the client chooser
  await settle(40);
  expect(apiCalls(mock, 'GET', '/locations')).toHaveLength(0);
  expect(apiCalls(mock, 'GET', '/datasets')).toHaveLength(0);
  expect(w.text()).toContain('Choose a client');
});

test('O-7: the same for a consultant preparer whose stored client is not assigned', async () => {
  const {mock} = await mountAt('/records/workspace/locations', {...me(CAPS, 'consultant_preparer', 'Consultant preparer'), orgKind: 'consultant', routes: noClient({context: {entity_id: 'ent_other', location_ids: [], period: ''}, not_assigned: 'ent_other'})});
  await settle(40);
  expect(apiCalls(mock, 'GET', '/locations')).toHaveLength(0);
});

test('O-7: a role without location.read makes no /locations call on the Locations page', async () => {
  const {mock} = await mountAt('/records/workspace/locations', me(['workspace.read', 'return.read', 'organization.read'], 'viewer', 'Viewer', 'company'));
  await settle(40);
  expect(apiCalls(mock, 'GET', '/locations')).toHaveLength(0);
});

test('O-7: no regression: a consultant with a client chosen still lists locations (limit=100)', async () => {
  const ent = {id: 'ent-a', name: 'Loom Pvt Ltd', kind: 'client', location_ids: ['loc-pune']};
  const {mock} = await mountAt('/records/workspace/locations', {...me(CAPS), orgKind: 'consultant', routes: {
    'GET /me/context': () => ok(200, {context: {entity_id: 'ent-a', location_ids: [], period: ''}, entity: ent, entities: [ent], locations: [], periods: [], requires_client: true, client_required: false, not_assigned: '', org_kind: 'consultant'}),
  }});
  await settle(40);
  const calls = apiCalls(mock, 'GET', '/locations');
  expect(calls.length).toBeGreaterThan(0);
  expect(calls.some(c => c.url.includes('limit=100'))).toBe(true);
});

test('O-7: no regression: a company administrator lists locations as before', async () => {
  const {mock} = await mountAt('/records/workspace/locations', me([...CAPS, 'location.manage'], 'company_admin', 'Company administrator', 'company'));
  await settle(40);
  expect(apiCalls(mock, 'GET', '/locations').some(c => c.url.includes('limit=100'))).toBe(true);
});
