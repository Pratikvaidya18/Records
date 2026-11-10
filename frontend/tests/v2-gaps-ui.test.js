// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Closing the journey gaps in the UI: chase delivery state (queued in outbox
// vs sent), repeating chases with stop, client request links (create, list,
// revoke) and the public contact page, no-upload months, run diff/sign-off/
// trail, mapping undo and dataset month coverage. Synthetic data only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });
const ok = body => ({status: 200, body});
const bundle = {id: 'b-9', status: 'done', done: 1, total: 1, items: [], request: {dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-01T00:00:00Z'};

function chaseApi(email = {mode: 'outbox', live: false}) {
  const st = {chases: [], links: [], stopped: false, revoked: false};
  const item = {key: 'field:emp.blood_group', kind: 'field', label: 'Blood group', field: 'emp.blood_group', outstanding: 3, received: 0, employees: ['E1'], location_ids: ['loc-1'], periods: ['2026-09'],
    status: 'requested', request_id: 'irq_1', owner_name: 'Meena (client HR)', owner_kind: 'client_contact', overdue: false, chase_count: 0, requestable: true};
  const month = {key: 'month:2026-09:loc-1', kind: 'month', label: 'No rows for September 2026', outstanding: 1, received: 0, employees: [], location_ids: ['loc-1'], periods: ['2026-09'],
    status: 'missing', no_upload: true, owner_name: 'Meena (client HR)', owner_kind: 'client_contact', overdue: false, chase_count: 0, requestable: false};
  const routes = {
    'GET /bundles/b-9/still-missing': () => ok({bundle_id: 'b-9', dataset_id: 'ds-demo', current_dataset_id: 'ds-demo', periods: ['2026-09'], location_ids: ['loc-1'],
      client_contacts: [{name: 'Meena (client HR)', email: 'meena@example.invalid'}], items: [item, month], counts: {open: 2, overdue: 0, received: 0, no_upload_months: 1}, next_step: 'Chase the client.'}),
    'GET /bundles/b-9/chases': () => ok({chases: st.chases, email, scheduler: {enabled: false, interval: '', max_repeats: 4}}),
    'GET /bundles/b-9/request-links': () => ok({links: st.links}),
    'POST /bundles/b-9/chases': ({body}) => {
      const delivery = email.live ? 'sent' : 'queued_in_outbox';
      const c = {id: 'chs_1', bundle_id: 'b-9', item_keys: ['field:emp.blood_group'], to_name: body.to_name, to_email: body.to_email, outstanding: 3, created_at: '2026-10-18T09:00:00Z',
        delivery, delivery_label: delivery, repeat_every_days: body.repeat_every_days || 0, repeating: Boolean(body.repeat_every_days), stage: 'first', sequence: 1};
      st.chases.unshift(c);
      if (body.with_link) st.links.push({id: 'rql_1', contact_name: body.to_name, status: 'active', expires_at: '2026-11-01T00:00:00Z', uploads: [{mapping_session_id: 'map_9', filename: 'hr.xlsx', rows: 3}], events: []});
      return {status: 201, body: {chase: c, message: {to_name: body.to_name, to_email: body.to_email, subject: 'Still needed', body: 'Dear Meena', filename: 'chase-chs_1.txt'}, sent: email.live, delivery,
        delivery_label: delivery, note: 'x', ...(body.with_link ? {link: {id: 'rql_1', url: 'https://records.example/records/r/tok-abc', token: 'tok-abc'}} : {})}};
    },
    'POST /bundles/b-9/chases/chs_1/stop': () => { st.stopped = true; st.chases[0] = {...st.chases[0], repeating: false, stop_reason: 'stopped by Priya'}; return ok({}); },
    'POST /request-links/rql_1/revoke': () => { st.revoked = true; st.links[0] = {...st.links[0], status: 'revoked'}; return ok({}); },
    'POST /chases/run': () => ok({queued: 0, series: [], email: {mode: 'outbox', note: 'Email is not configured.'}}),
    'GET /requests': () => ok({requests: []}),
    'GET /requests/candidates': () => ok({groups: [], not_requestable: []}),
    'GET /review/reviewers': () => ok({members: []}),
  };
  return {routes, st};
}

test('Still missing: no-upload month flagged; with no SMTP a chase shows “Queued in outbox — not sent”; repeat, client link, stop and revoke', async () => {
  const {routes, st} = chaseApi();
  const {w, mock} = await mountAt('/records/workspace/runs/b-9/requests', {bundles: [bundle], progressBundles: false, routes});
  await settle();
  const panel = () => w.find('[data-test=still-missing]');
  expect(panel().find('[data-test=sm-no-upload]').exists()).toBe(true);
  expect(panel().find('[data-test=sm-no-upload-count]').text()).toContain('1 month(s) with no upload');
  expect(panel().find('[data-test=sm-email-mode]').text()).toContain('not sent');
  await panel().find('[data-test=sm-repeat]').setValue('7');
  expect(panel().find('[data-test=sm-scheduler-off]').exists()).toBe(true);
  await panel().find('[data-test=sm-with-link]').setValue(true);
  await panel().find('[data-test=sm-chase]').trigger('submit');
  await settle();
  const sent = JSON.parse(apiCalls(mock, 'POST', '/bundles/b-9/chases')[0].body);
  expect(sent).toMatchObject({repeat_every_days: 7, with_link: true, to_email: 'meena@example.invalid'});
  expect(w.find('[data-test=sm-delivery]').text()).toBe('Queued in outbox — not sent');
  expect(w.find('[data-test=sm-new-link]').text()).toContain(window.location.origin + '/records/r/tok-abc');
  expect(w.find('[data-test=sm-history]').text()).toContain('repeats every 7 day(s)');
  expect(w.find('[data-test=sm-links]').text()).toContain('hr.xlsx');
  // a repeating series offers “Run reminders now” (POST /chases/run)
  await w.find('[data-test=sm-run-now]').trigger('click'); await settle();
  expect(apiCalls(mock, 'POST', '/chases/run').length).toBe(1);
  expect(w.find('[data-test=sm-run-note]').text()).toContain('0 chase(s) queued');
  await btn(w.find('[data-test=sm-history]'), 'Stop repeating').trigger('click'); await settle();
  expect(st.stopped).toBe(true);
  expect(w.find('[data-test=sm-history]').text()).toContain('stopped');
  await btn(w.find('[data-test=sm-links]'), 'Revoke').trigger('click'); await settle();
  expect(st.revoked).toBe(true);
  expect(w.find('[data-test=sm-links]').text()).toContain('Revoked');
  w.unmount();
});

test('Still missing: with email configured the chase shows Sent', async () => {
  const {routes} = chaseApi({mode: 'live', live: true});
  const {w} = await mountAt('/records/workspace/runs/b-9/requests', {bundles: [bundle], progressBundles: false, routes});
  await settle();
  expect(w.find('[data-test=sm-email-mode]').text()).toContain('Email is configured');
  await w.find('[data-test=sm-chase]').trigger('submit'); await settle();
  expect(w.find('[data-test=sm-delivery]').text()).toBe('Sent');
  w.unmount();
});

test('client request link page: answer, upload, and expired / revoked / invalid / rate-limited states', async () => {
  let answered = null;
  const info = {from_org: 'Rao Textiles', from: 'Priya', contact_name: 'Meena', expires_at: '2026-11-01T00:00:00Z', uploads: [], note: 'Answer what you can and press Send.',
    requests: [{id: 'irq_1', title: 'Blood group', message: 'Please fill', due_date: '2026-10-25', status: 'open', open: true,
      items: [{index: 0, label: 'Blood group', employee_code: 'E1', employee_name: 'Asha', period: '2026-09', value: '', enum: ['A+', 'B+']}, {index: 1, label: 'Blood group', employee_code: 'E2', value: ''}]}]};
  let {w, mock} = await mountAt('/records/r/tok-abcdefghijklmnopqrstuvwx', {authed: false, routes: {
    'GET /public/request-links/:token': () => ok(info),
    'POST /public/request-links/:token/requests/irq_1/answer': ({body}) => { answered = body; return ok({status: 'answered', note: 'Thank you. Your answers were saved.'}); },
    'POST /public/request-links/:token/upload': () => ({status: 201, body: {filename: 'hr.csv', rows: 2, note: 'Received.'}}),
  }});
  await settle();
  const page = w.find('[data-test=client-link]');
  expect(page.text()).toContain('Priya · Rao Textiles');
  expect(page.text()).toContain('E1 Asha');
  await page.find('select').setValue('B+');
  await page.findAll('input:not([type=file])')[0].setValue('O+');
  await page.find('[data-request=irq_1] form').trigger('submit'); await settle();
  expect(answered).toEqual({answers: [{index: 0, value: 'B+'}, {index: 1, value: 'O+'}], submit: true});
  expect(w.find('[data-test=client-link-notice]').text()).toContain('Thank you');
  const input = w.find('input[type=file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['a,b'], 'hr.csv', {type: 'text/csv'})], configurable: true});
  await input.trigger('change');
  await input.element.form.dispatchEvent(new Event('submit')); await settle();
  expect(apiCalls(mock, 'POST', '/public/request-links/tok-abcdefghijklmnopqrstuvwx/upload')).toHaveLength(1);
  expect(w.find('[data-test=client-link-notice]').text()).toContain('hr.csv: 2 row(s)');
  w.unmount();
  for (const [status, code, text] of [[404, 'link_expired', 'expired'], [404, 'link_revoked', 'withdrawn'], [404, 'not_found', 'not valid'], [429, 'rate_limited', 'Too many attempts']]) {
    ({w} = await mountAt('/records/r/tok-zzzzzzzzzzzzzzzzzzzzzzzz', {authed: false, routes: {'GET /public/request-links/:token': () => ({status, body: {error: 'x', code}})}}));
    await settle();
    expect(w.find('[data-test=client-link-error]').text()).toContain(text);
    w.unmount();
  }
});

test('run review on Approval: changed since last run, sign-off and trail', async () => {
  let signed = null;
  const {w} = await mountAt('/records/workspace/runs/b-9/approval', {bundles: [bundle], progressBundles: false, routes: {
    'GET /review/subjects/bundle/b-9': () => ok({review_state: 'preview', version_hash: 'abc', ready: true, approvals: []}),
    'GET /review/reviewers': () => ok({members: []}),
    'GET /bundles/b-9/diff': () => ok({bundle_id: 'b-9', against: {id: 'b-8'}, dataset_changed: true, unchanged: 3, note: '1 changed, 0 added, 0 removed since run b-8.',
      changed: [{title: 'Form XVII wages', location_name: 'Tiruppur', period: '2026-09', changes: ['missing values 3 → 0', 'input data changed']}], added: [], removed: []}),
    'GET /bundles/b-9/signoffs': () => ok({signoffs: [], current: signed && {decision: signed.decision, decision_label: 'Signed off with exceptions', by_name: 'Anu Auditor', by_role: 'auditor', at: '2026-10-19T00:00:00Z', note: signed.note}, can_sign: true, note: 'A sign-off records a decision.'}),
    'POST /bundles/b-9/signoffs': ({body}) => { signed = body; return {status: 201, body: {}}; },
    'GET /bundles/b-9/trail': () => ok({events: [{at: '2026-10-18T09:00:00Z', kind: 'chase', action: 'queued_in_outbox', by_name: 'Priya', detail: 'Meena'}]}),
  }});
  await settle();
  const rr = w.find('[data-test=run-review]');
  expect(rr.find('[data-test=rr-diff-note]').text()).toContain('since run b-8');
  expect(rr.find('[data-test=rr-diff]').text()).toContain('missing values 3 → 0');
  expect(rr.find('[data-test=rr-current]').text()).toContain('Not signed off yet');
  await rr.find('[data-test=rr-sign] select').setValue('exceptions');
  const submit = btn(rr, 'Record sign-off');
  expect(submit.attributes('disabled')).toBeDefined();
  await rr.find('[data-test=rr-sign] input').setValue('Blood group for E1 still estimated');
  await rr.find('[data-test=rr-sign]').trigger('submit'); await settle();
  expect(signed).toEqual({decision: 'exceptions', note: 'Blood group for E1 still estimated'});
  expect(w.find('[data-test=rr-current]').text()).toContain('Anu Auditor');
  expect(w.find('[data-test=rr-trail]').text()).toContain('queued_in_outbox');
  w.unmount();
});

test('CON01: no-upload months are flagged and filterable', async () => {
  const row = (period, extra) => ({client_id: 'stx', client_name: 'Synthetic Textiles', location_id: 'loc-1', location_name: 'Tiruppur', period, stage: 'awaiting_data', stage_label: 'Awaiting data',
    missing_count: 0, overdue: [], overdue_count: 0, chase_count: 0, next_step: 'Ask the client', link: '/records/workspace/runs/new/sources', ...extra});
  const {w, mock} = await mountAt('/records/workspace/clients?view=status', {orgKind: 'consultant', routes: {
    'GET /clients': () => ok({items: [{client: {id: 'stx', name: 'Synthetic Textiles', code: 'STX'}, status: 'active', stats: {locations: 1}, engagement: {}}], inbox: [], totals: {clients: 1}, returns_available: true, services: ['registers'], note: ''}),
    'GET /portfolio/status': () => ok({items: [row('2026-08', {no_upload: true, gap_month: true}), row('2026-09', {no_upload: true})], total: 2, totals: {no_upload: 2, gap_months: 1}, clients: [], periods: ['2026-08', '2026-09'], stages: {}, note: ''}),
    'GET /me/context': () => ok({context: {}, entities: [], locations: [], periods: [], requires_client: false, org_kind: 'consultant'}),
  }, me: {me: {workspace: 'consultant', role: 'consultant_admin', capabilities: ['workspace.read', 'client.read', 'client.manage', 'context.set', 'run.read', 'output.read'], location_ids: []}}});
  await settle();
  expect(w.find('[data-test=ps-no-upload-total]').text()).toContain('2 with no upload (1 gap month(s))');
  expect(w.find('[data-test=ps-gap]').exists()).toBe(true);
  expect(w.find('[data-test=ps-none]').exists()).toBe(true);
  await w.find('[data-test=ps-no-upload]').setValue(true); await settle();
  expect(apiCalls(mock, 'GET', '/portfolio/status').at(-1).url).toContain('no_upload=1');
  w.unmount();
});

test('dataset detail: month coverage flags months with no upload', async () => {
  const {w} = await mountAt('/records/workspace/data?dataset=ds-demo', {routes: {
    'GET /datasets/ds-demo/coverage': () => ok({dataset_id: 'ds-demo', periods: ['2026-08', '2026-09'], no_upload_count: 1, note: 'A month with no rows is a gap.',
      sites: [{location_id: 'loc-pune', location_name: 'Pune plant', no_upload: 1, months: [{period: '2026-08', status: 'no_upload', rows: 0}, {period: '2026-09', status: 'uploaded', rows: 4, employees: 4}]}]}),
  }});
  await settle();
  const cov = w.find('[data-test=ds-coverage]');
  expect(cov.find('[data-test=ds-no-upload]').text()).toContain('1 site-month(s) with no upload');
  expect(cov.find('[data-cov="loc-pune|2026-08"]').text()).toBe('No upload');
  expect(cov.find('[data-cov="loc-pune|2026-09"]').text()).toBe('4 rows');
  w.unmount();
});

test('mapping: undo the last saved change from the server history', async () => {
  let undone = false;
  const targets = [{id: 'employee_code', label: 'employee code', data_type: 'key', required: true}];
  const view = {id: 'map_1', batch_id: 'bat_1', filename: 'client.csv', sheet: 'CSV', header_row: 1, row_count: 2, detected_data_type: 'employee', recognition: {matched: false}, targets, template_matches: [],
    columns: [{header: 'Emp No', target: 'employee_code', source: 'dictionary', status: 'proposed', confidence: 0.9, samples: ['x'], filled: 2}]};
  const {w, mock} = await mountAt('/records/workspace/runs/new/mapping', {routes: {
    'GET /mapping/templates': () => ok({templates: []}),
    'POST /mapping/uploads': () => ({status: 201, body: view}),
    'GET /mapping/uploads/map_1': () => ok(view),
    'GET /mapping/batches/bat_1': () => ok({files: [], pack_status: {packs: [], ready: false}}),
    'GET /mapping/uploads/map_1/history': () => ok({id: 'map_1', can_undo: !undone, changes: undone ? [] : [{step: 1, summary: 'mapping of Emp No', changed_by_name: 'Priya', changed_at: '2026-10-18T09:00:00Z'}]}),
    'POST /mapping/uploads/map_1/undo': () => { undone = true; return ok({id: 'map_1', undone: 'mapping of Emp No', changes: []}); },
  }});
  const input = w.find('[data-test=map-file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['a,b'], 'client.csv', {type: 'text/csv'})], configurable: true});
  Object.defineProperty(input.element, 'value', {value: '', writable: true, configurable: true});
  await btn(w, 'Upload and match').trigger('click'); await settle();
  expect(w.find('[data-test=map-saved-history]').text()).toContain('mapping of Emp No');
  await w.find('[data-test=map-undo-saved]').trigger('click'); await settle();
  expect(apiCalls(mock, 'POST', '/mapping/uploads/map_1/undo')).toHaveLength(1);
  expect(w.text()).toContain('Undid the saved change: mapping of Emp No.');
  expect(w.find('[data-test=map-undo-saved]').exists()).toBe(false);
  w.unmount();
});
