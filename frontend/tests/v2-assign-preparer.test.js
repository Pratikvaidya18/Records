// CON01: an administrator assigns a preparer to a client in one step
// (PUT /clients/{id}/preparer) and the screen states the named-preparer rule.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'location.read', 'context.set', 'client.read', 'client.manage', 'client.handoff', 'source.read', 'output.read', 'run.read'];
const RULE = 'A consultant preparer works only on clients whose engagement names them as preparer or reviewer.';
const row = (id, name) => ({client: {id, name, code: id.toUpperCase(), kind: 'client'}, status: 'active', active: false, open_handoffs: 0,
  stats: {locations: 1, employees: 0, missing_facts: null, next_due: null, last_bundle: null}, engagement: {preparer: null, reviewer: null}});

function routes(withPeople = true) {
  const ctx = {entity_id: '', location_ids: [], period: ''};
  return {
    'GET /me/context': () => ok(200, {context: ctx, entity: null, entities: [], locations: [], periods: [], requires_client: true, client_required: true, org_kind: 'consultant'}),
    'GET /clients': () => ok(200, {items: [row('stx', 'Synthetic Textiles'), row('srt', 'Synthetic Retail')], inbox: [], totals: {clients: 2}, services: ['registers'],
      assignable_preparers: withPeople ? [{id: 'u2', name: 'Kiran Preparer', role: 'consultant_preparer', role_label: 'Consultant preparer'}] : [], preparer_rule: RULE}),
    'PUT /clients/:id/preparer': () => ok(200, {preparer_id: 'u2'}),
  };
}

test('one-step assign sends only the preparer and confirms', async () => {
  const {w, mock} = await mountAt('/records/workspace/clients', {routes: routes(), orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_admin', role_label: 'Consultant administrator', capabilities: CAPS, location_ids: []}});
  await settle();
  expect(w.find('[data-test=preparer-rule]').text()).toContain('names them as preparer or reviewer');
  const box = w.find('[data-test=assign-SRT]');
  await box.find('select').setValue('u2');
  await box.find('button').trigger('click'); await settle();
  const calls = apiCalls(mock, 'PUT', '/clients/srt/preparer');
  expect(calls).toHaveLength(1);
  expect(JSON.parse(calls[0].body)).toEqual({preparer_id: 'u2'});
  expect(w.find('[data-test=assigned]').text()).toContain('Kiran Preparer can now work on Synthetic Retail');
});

test('a user without client.manage sees no assign control', async () => {
  const {w} = await mountAt('/records/workspace/clients', {routes: routes(false), orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_preparer', role_label: 'Consultant preparer', capabilities: CAPS.filter(c => c !== 'client.manage'), location_ids: []}});
  await settle();
  expect(w.find('[data-test=assign-SRT]').exists()).toBe(false);
});
