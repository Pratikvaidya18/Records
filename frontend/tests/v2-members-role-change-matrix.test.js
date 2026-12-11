// E-01 follow-up (staging 85c08f2): on 8 Dec Poonam was changed from
// consultant_admin to consultant_preparer and her access was saved 12 minutes
// later; she kept access.manage and organization.manage. The People and access
// page kept the matrix open with the ticks pre-fed from the OLD role after a
// role change, so "Save access" could store the old role's rights on the new
// role. After a role change the open matrix is read back from the server.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';

if (!Element.prototype.scrollIntoView) Element.prototype.scrollIntoView = () => {};
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'access.manage', 'location.read', 'client.read', 'context.set'];
const PREFED = {
  consultant_admin: {ORG04: {view: true, edit: true}, RUN01: {view: true, edit: true}},
  consultant_preparer: {RUN01: {view: true, edit: true}},
};

test('ORG04: changing a person\'s role reloads their open access matrix with the new role\'s ticks', async () => {
  const members = [
    {id: 'u1', name: 'Priya Rao', email: 'priya@example.test', role: 'platform_admin'},
    {id: 'u-poo', name: 'Poonam (synthetic)', email: 'poonam@example.test', role: 'consultant_admin'},
  ];
  const routes = {
    'GET /members': () => ok(200, {items: members}),
    'PATCH /members/:id': ({params, body}) => { const b = typeof body === 'string' ? JSON.parse(body) : body; const m = members.find(x => x.id === params.id); m.role = b.role; return ok(200, m); },
    'GET /roles': () => ok(200, {roles: [{id: 'platform_admin', label: 'System administrator'}, {id: 'consultant_admin', label: 'Consultant administrator'}, {id: 'consultant_preparer', label: 'Consultant preparer'}]}),
    'GET /uam/roles': () => ok(200, {roles: []}),
    'GET /uam/catalogue': () => ok(200, {actions: [{id: 'view', label: 'View'}, {id: 'edit', label: 'Edit'}],
      rows: [{id: 'RUN01', group: 'Prepare', label: 'Runs'}, {id: 'ORG04', group: 'Organisation', label: 'People and access'}], events: []}),
    'GET /members/:id/grants': ({params}) => { const m = members.find(x => x.id === params.id); const p = PREFED[m.role] || {}; return ok(200, {user_id: m.id, role: m.role, prefed: p, ticks: p, customised: false, notify: {email: true, whatsapp: false, events: []}}); },
  };
  const {w, mock} = await mountAt('/records/workspace/access', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role: 'platform_admin', role_label: 'System administrator', capabilities: CAPS, location_ids: []}});
  await settle();
  const orgView = () => w.find('input[aria-label="People and access View"]').element.checked;
  expect(orgView()).toBe(true); // consultant_admin pre-fed tick
  await w.find('select[aria-label="Role of poonam@example.test"]').setValue('consultant_preparer');
  await settle();
  expect(apiCalls(mock, 'PATCH', '/members/u-poo')).toHaveLength(1);
  expect(apiCalls(mock, 'GET', '/members/u-poo/grants').length).toBeGreaterThanOrEqual(2);
  expect(orgView()).toBe(false); // the old role's access-management tick is gone
  expect(w.text()).toContain('role Consultant preparer');
  expect(w.find('[data-test=save-access]').attributes('disabled')).toBeDefined(); // nothing stale to save
});
