// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream B: RUN09 requests, RUN15 delivery, RUN07 facts, RUN10 advisory,
// the public shared link and the MySpace intents.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {parse} from '../src/v2/assistant.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const bundle = {id: 'b-9', status: 'done', done: 1, total: 1, items: [], request: {dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-01T00:00:00Z'};
const ok = body => ({status: 200, body});

test('RUN09: groups missing facts by field, prepares a request, and the assignee answers with validation', async () => {
  let created = null; let answered = null;
  const detail = {id: 'req_1', title: 'Missing information for bundle b-9', status: 'open', assignee_id: 'u1', assignee_name: 'Priya Rao', created_by_name: 'Pranav', item_count: 2, answered_count: 0,
    items: [{field: 'emp.blood_group', label: 'blood_group', kind: 'text', employee_code: 'E1', employee_name: 'Asha'}, {field: 'earn.washing_allowance', label: 'Washing allowance', kind: 'money', employee_code: 'E1', employee_name: 'Asha', period: '2026-09'}],
    note: 'In-app only: nothing was emailed.'};
  const {w} = await mountAt('/records/workspace/runs/b-9/requests', {bundles: [bundle], progressBundles: false, routes: {
    'GET /requests': () => ok({requests: created ? [{...detail}] : []}),
    'GET /requests/candidates': () => ok({groups: [{field: 'emp.blood_group', label: 'blood_group', kind: 'text', missing_in_registers: 4, items: [{}, {}]}, {field: 'earn.washing_allowance', label: 'Washing allowance', kind: 'money', missing_in_registers: 2, items: [{}], already_requested_in: 'req_0'}],
      not_requestable: [{binding: 'calc.age', missing_in_registers: 1, reason: 'computed'}]}),
    'GET /review/reviewers': () => ok({members: [{id: 'u1', name: 'Priya Rao', role_label: 'Admin', can_respond: true, self: true}, {id: 'u3', name: 'Rekha', role_label: 'Reviewer', can_respond: true}]}),
    'POST /requests': ({body}) => { created = body; return {status: 201, body: {...detail, id: 'req_1'}}; },
    'GET /requests/req_1': () => ok(detail),
    'POST /requests/req_1/answer': ({body}) => { answered = body; return body.answers.some(a => a.value === 'abc') ? {status: 422, body: {error: '1 answer(s) need correcting', code: 'invalid_answers', errors: [{row: 1, column: 'earn.washing_allowance', message: 'money must be an exact decimal'}]}} : ok({...detail, status: 'answered', answered_count: 2}); },
  }});
  await settle();
  const boxes = w.findAll('[data-test=requests-step] input[type=checkbox]');
  expect(boxes).toHaveLength(2);
  expect(boxes[1].attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('already requested in req_0');
  await boxes[0].setValue(true);
  await w.find('select').setValue('u3');
  await w.findAll('form').at(-1).trigger('submit');
  await settle();
  expect(created).toMatchObject({bundle_id: 'b-9', fields: ['emp.blood_group'], assignee_id: 'u3'});
  expect(w.text()).toContain('nothing was emailed');
  await btn(w, 'Open').trigger('click');
  await settle();
  const inputs = w.findAll('[data-test=request-detail] tbody input');
  expect(inputs).toHaveLength(2);
  await inputs[0].setValue('O+');
  await inputs[1].setValue('abc');
  await w.find('[data-test=request-detail] form').trigger('submit');
  await settle();
  expect(answered.submit).toBe(true);
  expect(w.text()).toContain('money must be an exact decimal');
  await inputs[1].setValue('150');
  await w.find('[data-test=request-detail] form').trigger('submit');
  await settle();
  expect(w.text()).toContain('Answers submitted');
  w.unmount();
});

test('RUN15: shares the approved version by link (shown once, no email), lists links and receipts, revokes', async () => {
  let link = null; let revoked = false;
  vi.spyOn(window, 'confirm').mockReturnValue(true);
  const {w} = await mountAt('/records/workspace/runs/b-9/delivery', {bundles: [bundle], progressBundles: false, routes: {
    'GET /review/subjects/bundle/b-9': () => ok({review_state: 'approved', version_hash: 'abcdef0123456789', artefact_sha256: 'ff00', ready: true, approvals: []}),
    'GET /review/reviewers': () => ok({members: []}),
    'GET /delivery/links': () => ok({links: link ? [{id: 'dlv_1', subject_type: 'bundle', subject_id: 'b-9', version_hash: 'abcdef0123456789', recipient: {kind: 'external', name: 'Client HR'}, created_at: '2026-10-18T09:00:00Z', created_by_name: 'Priya', expires_at: '2026-10-21T09:00:00Z', status: revoked ? 'revoked' : 'active', downloads: 1}] : []}),
    'GET /delivery/receipts': () => ok({receipts: link ? [{id: 'rcp_1', link_id: 'dlv_1', at: '2026-10-18T10:00:00Z', who_label: 'Client HR (external, by link)', channel: 'link', artefact_sha256: 'ff00aa', ip_hash: '0123456789abcdef', approved: true}] : []}),
    'POST /delivery/links': ({body}) => { link = body; return {status: 201, body: {id: 'dlv_1', recipient: {kind: 'external', name: 'Client HR'}, expires_at: '2026-10-21T09:00:00Z', url: '/records/shared/tok123', token: 'tok123', no_email_sent: 'No email was sent.'}}; },
    'POST /delivery/links/dlv_1/revoke': () => { revoked = true; return ok({}); },
  }});
  await settle();
  const step = w.find('[data-test=delivery-step]');
  await step.find('input[autocomplete=off]').setValue('Client HR');
  await step.find('form').trigger('submit');
  await settle();
  expect(link).toMatchObject({subject_type: 'bundle', subject_id: 'b-9', recipient: {kind: 'external', name: 'Client HR'}, expires_in_hours: 72});
  expect(w.find('[data-test=share-url]').element.value).toContain('/records/shared/tok123');
  expect(w.text()).toContain('No email was sent.');
  expect(w.find('[data-test=receipt-table]').text()).toContain('Client HR (external, by link)');
  await btn(w, 'Revoke').trigger('click');
  await settle();
  expect(revoked).toBe(true);
  expect(w.find('[data-test=link-table]').text()).toContain('Revoked');
  w.unmount();
});

test('RUN15: an unapproved bundle cannot be shared', async () => {
  const {w} = await mountAt('/records/workspace/runs/b-9/delivery', {bundles: [bundle], progressBundles: false, routes: {
    'GET /review/subjects/bundle/b-9': () => ok({review_state: 'preview', version_hash: 'abc', ready: true, approvals: []}),
    'GET /review/reviewers': () => ok({members: []}), 'GET /delivery/links': () => ok({links: []}), 'GET /delivery/receipts': () => ok({receipts: []}),
  }});
  await settle();
  expect(w.text()).toContain('Only an approved version can be shared');
  expect(btn(w, 'Create share link')).toBeUndefined();
  w.unmount();
});

test('RUN07: fact views with tiles, missing-required filter, export; classification decision needs a note', async () => {
  let put = null; const views = [];
  const {w, mock} = await mountAt('/records/workspace/runs/new/facts', {routes: {
    'GET /facts/views/:view': ({params, query}) => { views.push({view: params.view, missing: query.missing_required}); return ok({view: params.view, columns: [{id: 'employee_code', required: true}, {id: 'gross', required: true}, {id: 'earn_hra', required: false}],
      rows: [{values: {employee_code: 'E1', gross: '1000.00'}, missing_required: [], lineage: 'upload row 2'}, {values: {employee_code: 'E2'}, missing_required: ['gross'], lineage: 'upload row 3'}],
      tiles: {rows: 2, employees: 2, rows_missing_required: 1, required_columns: 2}, note: 'Values exactly as stored'}); },
    'GET /facts/views/:view/export.xlsx': () => ok('XLSX'),
    'GET /facts/classification': () => ok({components: [{key: 'hra', label: 'House rent allowance', status: 'not_classified', default_treatment: 'counted as excluded: s.2(y)(f)', records: 4, total: '4000.00'}],
      deductions: [{key: 'pf', label: 'Provident fund'}], clauses: [{clause: 'f', text: 'house rent allowance', counts_towards_50pct: true}], component_master: {enums: {head_type: ['Earning'], includible: ['Include', 'Exclude'], yn: ['Y', 'N']}}, note: 'never inferred'}),
    'PUT /facts/classification/hra': ({body}) => { put = body; return ok({}); },
  }});
  await settle();
  expect(views[0]).toEqual({view: 'earnings', missing: undefined});
  expect(w.find('[data-test=facts-earnings]').text()).toContain('E2');
  expect(w.findAll('.rv-miss').length).toBe(1);
  await w.find('[data-test=facts-step] input[type=checkbox]').setValue(true);
  await settle();
  expect(views.at(-1).missing).toBe('1');
  await btn(w, 'Export standardised Excel').trigger('click');
  await settle();
  expect(apiCalls(mock, 'GET', '/facts/views/earnings/export.xlsx')).toHaveLength(1);
  await w.find('[data-tab=classification]').trigger('click');
  await settle();
  expect(w.find('[data-test=classification-table]').text()).toContain('Not classified');
  await btn(w, 'Decide').trigger('click');
  const form = w.find('form[aria-label="Decision for House rent allowance"]');
  await form.find('select').setValue('excluded');
  await form.findAll('select')[1].setValue('f');
  expect(btn(w, 'Save decision').attributes('disabled')).toBeDefined();
  await form.find('textarea').setValue('Policy P-2');
  await form.trigger('submit');
  await settle();
  expect(put).toMatchObject({class: 'excluded', clause: 'f', note: 'Policy P-2', head_type: 'Earning'});
  w.unmount();
});

test('RUN10: advisory is labelled not legal advice; 402 keeps mandatory checks reachable; advisor request goes to the service queue', async () => {
  let svc = null;
  const report = {label: 'Advisory, not legal advice', disclaimer: 'This report is advisory and is not legal advice.', tier: 'premium', dataset: {name: 'Demo'}, period: '2026-09', locations: ['Bengaluru'],
    generated_at: '2026-10-18T09:00:00Z', summary: {findings: 2}, themes: [{code: 'PREM_MW', title: 'Minimum wage', severity: 'error', tier: 'premium', count: 2, employees: ['E1'], examples: ['E1 below'], remedy: 'Pay the difference', rule: {source: 'notification', status: 'official'}}],
    mandatory: {blocking: 1}, classification_decisions: [], assumptions: ['Scope'], unchecked: [], expert_review: 'Not reviewed by an expert.'};
  let {w} = await mountAt('/records/workspace/runs/new/advisory', {routes: {
    'GET /advisory': () => ({status: 402, body: {error: 'needs premium', code: 'payment_required', required_tier: 'premium'}}), 'GET /service/requests': () => ok({requests: []}),
  }});
  await settle();
  expect(w.find('[data-test=advisory-label]').text()).toBe('Advisory, not legal advice');
  expect(w.text()).toContain('Mandatory checks stay free');
  w.unmount();
  ({w} = await mountAt('/records/workspace/runs/new/advisory', {tier: 'premium', routes: {
    'GET /advisory': () => ok(report), 'GET /service/requests': () => ok({requests: []}),
    'POST /service/requests': ({body}) => { svc = body; return {status: 201, body: {id: 'svc_1', status: 'new'}}; },
  }}));
  await settle();
  expect(w.text()).toContain('Pay the difference');
  expect(w.text()).toContain('mandatory blockers (not advisory)');
  await w.find('[data-test=advisory-step] form').trigger('submit');
  await settle();
  expect(svc).toMatchObject({type: 'advisory'});
  expect(w.text()).toContain('A request is not a review');
  w.unmount();
});

test('shared link page: info, download, and an indistinguishable invalid link', async () => {
  let {w} = await mountAt('/records/shared/tok-abcdefghijklmnopqrstuv', {routes: {
    'GET /shared/:token': () => ok({title: 'Bundle b-9', subject_type: 'bundle', file_name: 'records-bundle-b-9.zip', artefact_sha256: 'ff', version_hash: 'aa', recipient: {name: 'Client HR'}, from: 'Priya', from_org: 'Rao Textiles', expires_at: '2026-10-21T09:00:00Z', note: 'Delivery is not a filing.'}),
  }});
  await settle();
  expect(w.find('[data-test=shared-info]').text()).toContain('Client HR');
  expect(w.text()).toContain('Delivery is not a filing.');
  w.unmount();
  ({w} = await mountAt('/records/shared/bad-token-xxxxxxxxxxxxxxxxxx', {routes: {'GET /shared/:token': () => ({status: 404, body: {error: 'not found', code: 'not_found'}})}}));
  await settle();
  expect(w.find('[data-test=shared-error]').text()).toContain('This link is not valid');
  w.unmount();
});

test('MySpace intents: approvals, approve <bundle> and unanswered requests', () => {
  expect(parse('show my approvals').intent).toBe('approvals');
  expect(parse('approve bdl_0123456789abcdef01234567').intent).toBe('approve');
  expect(parse("who hasn't answered missing info").intent).toBe('unanswered');
  expect(parse('what is missing in my bundle').intent).toBe('missing');
});
