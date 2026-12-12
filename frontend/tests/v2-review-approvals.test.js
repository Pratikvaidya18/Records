// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream B: RUN12 exact-version approval, HOME04 My approvals, CL-REP-03.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const HASH = 'a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2';
const bundle = {id: 'b-9', status: 'done', done: 2, total: 2, items: [], request: {dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-01T00:00:00Z'};
const approval = (over = {}) => ({id: 'apr_1', subject_type: 'bundle', subject_id: 'b-9', title: 'Bundle b-9 · 2026-09 · 2 register(s)', version_hash: HASH, current_version_hash: HASH,
  stale: false, state: 'pending', status: 'pending', requested_by: 'u7', requested_by_name: 'Pranav Preparer', requested_at: '2026-10-18T09:00:00Z', request_note: 'Please review',
  history: [], can_decide: true, cannot_decide_reason: '', for_me: true, mine: false, ...over});
const subject = (over = {}) => ({subject_type: 'bundle', subject_id: 'b-9', version_hash: HASH, artefact_sha256: 'ffee' + HASH.slice(4), review_state: 'submitted', ready: true,
  current_approval_id: 'apr_1', approvals: [approval()], require_approval_before_download: false,
  subject: {dataset: {name: 'Demo', source_hash: 'sha256:abc'}, request: bundle.request, items: [{status: 'done'}, {status: 'done'}], not_rendered: 0, missing_total: 5, missing_by_binding: {'emp.blood_group': 5}}, ...over});

test('RUN12: shows the exact snapshot and records a decision with a note against the version hash', async () => {
  let decided = null;
  const {w, mock} = await mountAt('/records/workspace/runs/b-9/approval', {bundles: [bundle], progressBundles: false, routes: {
    'GET /review/subjects/bundle/b-9': () => ({status: 200, body: decided ? subject({review_state: 'approved', approvals: [approval({status: 'approved', state: 'approved'})]}) : subject()}),
    'GET /approvals/apr_1': () => ({status: 200, body: decided ? approval({status: 'approved', state: 'approved', decided_by: 'u3', decided_by_name: 'Rekha Reviewer', note: 'Checked'}) : approval()}),
    'GET /review/reviewers': () => ({status: 200, body: {members: []}}),
    'POST /approvals/apr_1/decision': ({body}) => { decided = body; return {status: 200, body: approval({status: 'approved'})}; },
  }});
  await settle();
  expect(w.find('[data-test=review-state]').text()).toBe('Submitted');
  expect(w.text()).toContain('emp.blood_group');
  expect(w.text()).toContain('a1b2c3d4e5f6…');
  const submit = btn(w, 'Approve version');
  expect(submit.attributes('disabled')).toBeDefined();
  await w.find('[data-test=approval-decision] textarea').setValue('Checked registers and missing facts');
  expect(btn(w, 'Approve version').attributes('disabled')).toBeUndefined();
  await w.find('[data-test=approval-decision]').trigger('submit');
  await settle();
  expect(decided).toEqual({decision: 'approve', note: 'Checked registers and missing facts', expected_version_hash: HASH});
  expect(apiCalls(mock, 'POST', '/approvals/apr_1/decision')[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(w.find('[data-test=review-state]').text()).toBe('Approved');
  expect(w.text()).toContain('Go to Delivery');
  w.unmount();
});

test('RUN12: a stale approval is flagged and the maker cannot decide; review can be requested of the new version', async () => {
  let requested = null;
  const stale = approval({stale: true, state: 'stale', current_version_hash: 'ff' + HASH.slice(2), can_decide: false, cannot_decide_reason: 'the artefact changed after this request; request approval of the new version'});
  const {w} = await mountAt('/records/workspace/runs/b-9/approval', {bundles: [bundle], progressBundles: false, routes: {
    'GET /review/subjects/bundle/b-9': () => ({status: 200, body: subject({review_state: 'preview', current_approval_id: undefined, stale_approval_id: 'apr_1', approvals: [stale]})}),
    'GET /approvals/apr_1': () => ({status: 200, body: stale}),
    'GET /review/reviewers': () => ({status: 200, body: {members: [{id: 'u3', name: 'Rekha Reviewer', role_label: 'Independent reviewer', can_decide: true, self: false}, {id: 'u1', name: 'Me', can_decide: true, self: true}]}}),
    'POST /approvals': ({body}) => { requested = body; return {status: 201, body: approval()}; },
  }});
  await settle();
  expect(w.text()).toContain('Stale: the bundle changed after this request');
  expect(w.text()).toContain('You cannot decide this approval');
  const opts = w.findAll('select option').map(o => o.text());
  expect(opts.some(o => o.includes('Rekha Reviewer'))).toBe(true);
  expect(opts.some(o => o.startsWith('Me'))).toBe(false);
  await w.find('select').setValue('u3');
  await w.findAll('form').at(-1).trigger('submit');
  await settle();
  expect(requested).toMatchObject({subject_type: 'bundle', subject_id: 'b-9', reviewer_id: 'u3'});
  expect(w.text()).toContain('nothing is emailed');
  w.unmount();
});

test('HOME04: pending for me with filters; deciding opens the form; requests addressed to me are listed', async () => {
  const seen = [];
  const {w} = await mountAt('/records/workspace/approvals', {routes: {
    'GET /approvals': ({query}) => { seen.push(query); return {status: 200, body: {approvals: query.status === 'approved' ? [] : [approval()], counts: {pending_for_me: 1, requested_by_me: 0}}}; },
    'GET /approvals/apr_1': () => ({status: 200, body: approval()}),
    'GET /requests': () => ({status: 200, body: {requests: [{id: 'req_1', title: 'Blood groups', status: 'open', bundle_id: 'b-9', created_by_name: 'Pranav', item_count: 3, answered_count: 0}]}}),
  }});
  await settle();
  expect(seen[0].box).toBe('for_me');
  expect(w.find('[data-test=approval-list]').text()).toContain('Bundle b-9');
  expect(w.find('a[href="/records/workspace/runs/b-9/approval"]').exists()).toBe(true);
  await btn(w, 'Decide').trigger('click');
  await settle();
  expect(w.find('[data-test=approval-decision]').exists()).toBe(true);
  expect(w.find('[data-test=my-requests]').text()).toContain('Blood groups');
  await w.findAll('.rv-filters select')[0].setValue('approved');
  await settle();
  expect(seen.at(-1).status).toBe('approved');
  expect(w.find('[data-test=approvals-empty]').exists()).toBe(true);
  w.unmount();
});

test('CL-REP-03: pack review lists bundle approvals', async () => {
  const seen = [];
  const {w} = await mountAt('/records/workspace/approvals/packs', {routes: {
    'GET /approvals': ({query}) => { seen.push(query); return {status: 200, body: {approvals: [approval({status: 'approved', state: 'approved'})], counts: {}}}; },
    'GET /requests': () => ({status: 200, body: {requests: []}}),
  }});
  await settle();
  expect(w.find('h1').text()).toBe('Pack review and approval');
  expect(seen[0].subject_type).toBe('bundle');
  expect(w.text()).toContain('Approved');
  w.unmount();
});
