// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// The "Still missing" panel on RUN09/RUN10 (owner, due date, status, chase
// with a ready message and history; nothing emailed) and the CON01 "Month
// status" view across clients (filters, sort, open switches context). Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = body => ({status: 200, body});
const bundle = {id: 'b-9', status: 'done', done: 1, total: 1, items: [], request: {dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-01T00:00:00Z'};

function missingApi() {
  const st = {chases: [], received: false};
  const items = () => [
    {key: 'field:emp.blood_group', kind: 'field', label: 'Blood group', field: 'emp.blood_group', outstanding: st.received ? 0 : 3, received: st.received ? 3 : 0, employees: ['E1', 'E2', 'E3'], location_ids: ['loc-1'], periods: ['2026-09'],
      status: st.received ? 'received' : st.chases.length ? 'chased' : 'missing', owner_name: st.chases.length ? 'Meena (client HR)' : 'Meena (client HR)', owner_kind: 'client_contact',
      due_date: st.chases.length ? '2026-10-01' : '', overdue: Boolean(st.chases.length) && !st.received, last_chased_at: st.chases.length ? '2026-10-18T09:00:00Z' : null, chase_count: st.chases.length, requestable: true},
    {key: 'month:2026-09:loc-1', kind: 'month', label: 'No rows for September 2026', detail: 'Tiruppur knitting unit', outstanding: 1, received: 0, employees: [], location_ids: ['loc-1'], periods: ['2026-09'],
      status: st.chases.length ? 'chased' : 'missing', owner_name: 'Meena (client HR)', owner_kind: 'client_contact', overdue: false, chase_count: st.chases.length, requestable: false},
  ];
  const report = () => {
    const it = items(); const open = it.filter(i => i.status !== 'received');
    return {bundle_id: 'b-9', dataset_id: 'ds-demo', current_dataset_id: st.received ? 'ds-v2' : 'ds-demo', data_newer: st.received, periods: ['2026-09'], location_ids: ['loc-1'],
      client_contacts: [{name: 'Meena (client HR)', role: 'HR', email: 'meena@example.invalid'}], items: it,
      counts: {open: open.length, overdue: it.filter(i => i.overdue).length, received: it.length - open.length}, next_step: open.length ? 'Chase the client for the items below.' : 'Nothing is missing.', note: ''};
  };
  const routes = {
    'GET /bundles/b-9/still-missing': () => ok(report()),
    'GET /bundles/b-9/chases': () => ok({chases: st.chases, note: 'Nothing was emailed.'}),
    'POST /bundles/b-9/chases': ({body}) => {
      const c = {id: 'chs_1', bundle_id: 'b-9', item_keys: body.item_keys || items().map(i => i.key), to_name: body.to_name, to_email: body.to_email, due_date: body.due_date, outstanding: 4, created_at: '2026-10-18T09:00:00Z'};
      st.chases.unshift(c);
      return {status: 201, body: {chase: c, message: {to_name: body.to_name, to_email: body.to_email, subject: 'Still needed for September 2026 registers', body: 'Dear Meena,\n\nPlease send: Blood group for E1, E2, E3.', filename: 'chase-chs_1.txt'}, sent: false,
        note: 'Nothing was emailed. Copy or download the message and send it yourself.'}};
    },
    'GET /bundles/b-9/chases/chs_1/message.txt': () => ({status: 200, body: 'Subject: x', headers: {'Content-Type': 'text/plain'}}),
    'GET /requests': () => ok({requests: []}),
    'GET /requests/candidates': () => ok({groups: [], not_requestable: []}),
    'GET /review/reviewers': () => ok({members: []}),
  };
  return {routes, st};
}

test('Still missing: lists items with owner, due and status; a chase records history and prepares a message; nothing is emailed; received items drop out', async () => {
  const {routes, st} = missingApi();
  const writeText = vi.fn(() => Promise.resolve());
  vi.stubGlobal('navigator', {...navigator, clipboard: {writeText}});
  const {w, mock} = await mountAt('/records/workspace/runs/b-9/requests', {bundles: [bundle], progressBundles: false, routes});
  await settle();
  const panel = w.find('[data-test=still-missing]');
  expect(panel.exists()).toBe(true);
  const rows = panel.findAll('tbody tr');
  expect(rows).toHaveLength(2);
  expect(rows[0].text()).toContain('Blood group'); expect(rows[0].text()).toContain('Missing'); expect(rows[0].text()).toContain('Meena (client HR)'); expect(rows[0].text()).toContain('never');
  expect(rows[1].text()).toContain('Month');
  expect(panel.find('[data-test=sm-email-mode]').text()).toContain('queued in the outbox and not sent');
  // chase only the blood group
  await rows[0].find('input[type=checkbox]').setValue(true);
  await panel.find('[data-test=sm-chase] input[type=date]').setValue('2026-10-01');
  await panel.find('[data-test=sm-chase]').trigger('submit');
  await settle();
  const sent = JSON.parse(apiCalls(mock, 'POST', '/bundles/b-9/chases')[0].body);
  expect(sent).toMatchObject({item_keys: ['field:emp.blood_group'], to_name: 'Meena (client HR)', to_email: 'meena@example.invalid', due_date: '2026-10-01'});
  const msg = w.find('[data-test=sm-message]');
  expect(msg.text()).toContain('Still needed for September 2026 registers');
  expect(msg.text()).toContain('Nothing was emailed');
  expect(w.find('[data-test=sm-body]').text()).toContain('Blood group for E1, E2, E3');
  await btn(msg, 'Copy').trigger('click'); await settle();
  expect(writeText).toHaveBeenCalledWith(expect.stringContaining('Subject: Still needed for September 2026 registers'));
  const after = w.find('[data-test=still-missing]');
  expect(after.find('tbody tr').text()).toContain('Chased');
  expect(after.find('[data-test=sm-overdue]').exists()).toBe(true);
  expect(after.find('[data-test=sm-history]').text()).toContain('Chase history (1)');
  // the data arrives in a newer dataset: the item shows as received
  st.received = true;
  w.unmount();
  const again = await mountAt('/records/workspace/runs/b-9/requests', {bundles: [bundle], progressBundles: false, routes});
  await settle();
  const p2 = again.w.find('[data-test=still-missing]');
  expect(p2.findAll('tbody tr')).toHaveLength(1);
  expect(p2.text()).toContain('1 received');
  expect(p2.text()).toContain('ds-v2');
  again.w.unmount();
});

const CAPS = ['workspace.read', 'organization.read', 'location.read', 'source.read', 'output.read', 'return.read', 'context.set', 'client.read', 'client.manage', 'run.read', 'collection.read', 'collection.write'];
const ROW = (cid, cname, loc, period, stage, extra = {}) => ({client_id: cid, client_name: cname, location_id: loc, location_name: loc === 'loc-1' ? 'Tiruppur knitting unit' : 'Mumbai flagship store', state: 'Tamil Nadu', period, stage,
  stage_label: {awaiting_data: 'Awaiting data', missing_info: 'Missing information', complete: 'Registers ready'}[stage], employees: 9, missing_count: 0, open_requests: 0, overdue_count: 0, overdue: [], chase_count: 0,
  next_due: '2026-10-10', next_due_what: 'registers due', next_step: 'Generate the registers', link: '/records/workspace/runs/new/sources', preparer_name: 'Kiran', engagement_status: 'active', ...extra});

test('CON01 Month status: rows across clients with stage, missing, overdue, last chased and next due; filters and sort go to the API; Open switches context', async () => {
  const all = [
    ROW('stx', 'Synthetic Textiles Pvt Ltd', 'loc-1', '2026-09', 'missing_info', {missing_count: 4, overdue_count: 2, overdue: ['registers were due 2026-10-10', 'chase reply was due 2026-10-01'], last_chased_at: '2026-10-18T09:00:00Z', chase_count: 1, bundle_id: 'b-9', next_step: 'Chase the client', link: '/records/workspace/runs/b-9/requests'}),
    ROW('srl', 'Synthetic Retail Ltd', 'loc-2', '2026-09', 'awaiting_data', {employees: 0, next_due: '2026-10-05', overdue_count: 1, overdue: ['payroll file was due 2026-10-05']}),
    ROW('srl', 'Synthetic Retail Ltd', 'loc-2', '2026-08', 'complete', {next_due: ''}),
  ];
  const ctx = {entity_id: '', location_ids: [], period: ''};
  const routes = {
    'GET /clients': () => ok({items: [{client: {id: 'stx', name: 'Synthetic Textiles Pvt Ltd', code: 'STX'}, status: 'active', stats: {locations: 1, employees: 9, missing_facts: 4}, engagement: {}},
      {client: {id: 'srl', name: 'Synthetic Retail Ltd', code: 'SRL'}, status: 'active', stats: {locations: 1, employees: 4, missing_facts: null}, engagement: {}}],
      inbox: [], totals: {clients: 2, active_engagements: 2, open_returns: 0, overdue_returns: 0, missing_facts: 4}, returns_available: true, services: ['registers'], note: ''}),
    'GET /portfolio/status': ({query}) => {
      const p = {get: k => query[k] || ''};
      let items = all.filter(r => (!p.get('stage') || r.stage === p.get('stage')) && (!p.get('overdue_only') || r.overdue_count > 0) && (!p.get('client_id') || r.client_id === p.get('client_id')));
      if (p.get('sort') === 'missing') items = [...items].sort((a, b) => p.get('order') === 'desc' ? b.missing_count - a.missing_count : a.missing_count - b.missing_count);
      return ok({items, total: items.length, offset: 0, next_offset: 0, totals: {rows: items.length, clients: new Set(items.map(r => r.client_id)).size, rows_overdue: items.filter(r => r.overdue_count).length, missing: 4, missing_info: 1, awaiting_data: 1, complete: 1},
        clients: [{id: 'stx', name: 'Synthetic Textiles Pvt Ltd'}, {id: 'srl', name: 'Synthetic Retail Ltd'}], periods: ['2026-07', '2026-08', '2026-09'],
        stages: {awaiting_data: 'Awaiting data', missing_info: 'Missing information', complete: 'Registers ready'}, today: '2026-10-18', note: 'Rows cover only the clients and sites your role can see.'});
    },
    'GET /me/context': () => ok({context: ctx, entity: null, entities: [], locations: [], periods: [], requires_client: true, client_required: !ctx.entity_id, org_kind: 'consultant'}),
    'PUT /me/context': ({body}) => { Object.assign(ctx, body); return ok({context: ctx, entity: null, entities: [], locations: [], periods: [], requires_client: true, client_required: false, org_kind: 'consultant'}); },
    'GET /bundles/b-9/still-missing': () => ok({bundle_id: 'b-9', items: [], counts: {}, client_contacts: [], next_step: 'Nothing is missing.'}),
    'GET /bundles/b-9/chases': () => ok({chases: []}),
    'GET /requests': () => ok({requests: []}),
    'GET /requests/candidates': () => ok({groups: []}),
    'GET /review/reviewers': () => ok({members: []}),
  };
  const {w, mock} = await mountAt('/records/workspace/clients?view=status', {routes, orgKind: 'consultant', bundles: [bundle], progressBundles: false,
    me: {me: {workspace: 'consultant', role: 'consultant_admin', role_label: 'Consultant administrator', capabilities: CAPS, location_ids: []}}});
  await settle();
  const view = w.find('[data-test=portfolio-status]');
  expect(view.exists()).toBe(true);
  let rows = view.findAll('[data-test=ps-table] tbody tr');
  expect(rows).toHaveLength(3);
  expect(rows[0].text()).toContain('Synthetic Textiles Pvt Ltd'); expect(rows[0].text()).toContain('Tiruppur knitting unit'); expect(rows[0].text()).toContain('Missing information');
  expect(rows[0].text()).toContain('4'); expect(rows[0].text()).toContain('registers were due');
  expect(rows[1].text()).toContain('Awaiting data'); expect(rows[1].text()).toContain('never');
  expect(view.find('[data-test=ps-totals]').text()).toContain('2 overdue');
  // filters
  await view.find('[data-test=ps-overdue]').setValue(true); await settle();
  expect(w.findAll('[data-test=ps-table] tbody tr')).toHaveLength(2);
  expect(apiCalls(mock, 'GET', '/portfolio/status').at(-1).url).toContain('overdue_only=1');
  await w.find('[data-test=ps-stage]').setValue('awaiting_data'); await settle();
  rows = w.findAll('[data-test=ps-table] tbody tr');
  expect(rows).toHaveLength(1); expect(rows[0].text()).toContain('Synthetic Retail Ltd');
  await w.find('[data-test=ps-stage]').setValue(''); await w.find('[data-test=ps-overdue]').setValue(false); await settle();
  // sort by missing (descending first)
  await w.find('[data-sort=missing]').trigger('click'); await settle();
  const last = apiCalls(mock, 'GET', '/portfolio/status').at(-1).url;
  expect(last).toContain('sort=missing'); expect(last).toContain('order=desc');
  expect(w.findAll('[data-test=ps-table] tbody tr')[0].text()).toContain('Synthetic Textiles');
  // open switches the work context to the row's client, site and period and goes to its next step
  await btn(w.findAll('[data-test=ps-table] tbody tr')[0], 'Open').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/me/context').at(-1).body)).toMatchObject({entity_id: 'stx', location_ids: ['loc-1'], period: '2026-09'});
  expect(window.location.pathname).toBe('/records/workspace/runs/b-9/requests');
  w.unmount();
});
