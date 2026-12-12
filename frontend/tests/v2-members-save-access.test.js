// ORG04 People and access: the Save access button. It used to bind the idle
// busy flag '' to :disabled, which Vue 3 renders as disabled="" so the button
// was greyed out for every administrator. Synthetic people only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';

if (!Element.prototype.scrollIntoView) Element.prototype.scrollIntoView = () => {}; // jsdom has none
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'access.manage', 'location.read', 'client.read', 'context.set'];

function api() {
  const grants = {}; // user id -> stored grant
  const members = [
    {id: 'u1', name: 'Priya Rao', email: 'priya@example.test', role: 'platform_admin'},
    {id: 'u-tej', name: 'Tejaswi (synthetic)', email: 'tejaswi@example.test', role: 'consultant_preparer'},
  ];
  const routes = {
    'GET /members': () => ok(200, {items: members}),
    'GET /roles': () => ok(200, {roles: [{id: 'platform_admin', label: 'System administrator'}, {id: 'consultant_preparer', label: 'Consultant preparer'}]}),
    'GET /uam/roles': () => ok(200, {roles: []}),
    'GET /uam/catalogue': () => ok(200, {actions: [{id: 'view', label: 'View'}, {id: 'edit', label: 'Edit'}],
      rows: [{id: 'RUN01', group: 'Prepare', label: 'Runs'}, {id: 'GOV01', group: 'Governance', label: 'Register and layout builder'}], events: ['register_ready']}),
    'GET /members/:id/grants': ({params}) => {
      const g = grants[params.id];
      const prefed = {RUN01: {view: true, edit: true}};
      return ok(200, {user_id: params.id, role: 'consultant_preparer', prefed, ticks: g ? g.ticks : prefed, customised: !!g, notify: g ? g.notify : {email: true, whatsapp: false, events: []}});
    },
    'PUT /members/:id/grants': ({params, body}) => { grants[params.id] = typeof body === 'string' ? JSON.parse(body) : body; return ok(200, {user_id: params.id, ...grants[params.id]}); },
  };
  return {routes, grants};
}

for (const role of ['platform_admin', 'karma_vertical_head', 'consultant_admin']) {
  test(`ORG04 ${role}: ticking GOV01 enables Save access, saves through the grant API and the tick survives a reload`, async () => {
    const {routes, grants} = api();
    const {w, mock} = await mountAt('/records/workspace/access', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role, role_label: role, capabilities: CAPS, location_ids: []}});
    await settle();
    expect(w.find('#uam-matrix').exists()).toBe(true);
    const save = () => w.find('[data-test=save-access]');
    // Nothing changed yet: disabled, and the page says why.
    expect(save().attributes('disabled')).toBeDefined();
    expect(w.find('[data-test=no-changes]').exists()).toBe(true);
    const gov = w.find('input[aria-label="Register and layout builder View"]');
    expect(gov.element.checked).toBe(false);
    await gov.trigger('change');
    await w.find('input[aria-label="Register and layout builder Edit"]').trigger('change');
    await settle();
    expect(save().attributes('disabled')).toBeUndefined();
    await save().trigger('click');
    await settle();
    const puts = apiCalls(mock, 'PUT', '/members/u-tej/grants');
    expect(puts).toHaveLength(1);
    expect(JSON.parse(puts[0].body).ticks.GOV01).toEqual({view: true, edit: true});
    expect(grants['u-tej'].ticks.GOV01.view).toBe(true);
    // The matrix is read back from the server after the save.
    expect(apiCalls(mock, 'GET', '/members/u-tej/grants').length).toBeGreaterThanOrEqual(2);
    expect(w.text()).toContain('Access saved.');
    expect(w.find('input[aria-label="Register and layout builder View"]').element.checked).toBe(true);
    expect(save().attributes('disabled')).toBeDefined(); // saved state is clean again
    // A fresh page load shows the stored tick.
    w.unmount(); document.body.innerHTML = '';
    const again = await mountAt('/records/workspace/access', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role, role_label: role, capabilities: CAPS, location_ids: []}});
    await settle();
    expect(again.w.find('input[aria-label="Register and layout builder View"]').element.checked).toBe(true);
    expect(again.w.text()).toContain('already has a customisation');
  });
}

test('ORG04: ticking and unticking the same box is not a change', async () => {
  const {routes} = api();
  const {w} = await mountAt('/records/workspace/access', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role: 'platform_admin', role_label: 'System administrator', capabilities: CAPS, location_ids: []}});
  await settle();
  const box = w.find('input[aria-label="Register and layout builder View"]');
  await box.trigger('change'); await settle();
  expect(w.find('[data-test=save-access]').attributes('disabled')).toBeUndefined();
  await box.trigger('change'); await settle();
  expect(w.find('[data-test=save-access]').attributes('disabled')).toBeDefined();
  expect(btn(w, 'Save as role').attributes('disabled')).toBeUndefined();
});
