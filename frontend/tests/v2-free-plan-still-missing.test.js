// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Still missing and chasing are free on every plan (records-product-gaps,
// 10 Nov 2026): on a free plan the Advisory step shows the plan gate for the
// paid report AND the Still missing panel with its chase form; before a
// bundle exists the Requests step shows what the run already shows is
// missing and points to Documents; the return workbench lists the PT
// statement and opens its PT item. Synthetic data only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {run} from '../src/v2/store.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });
const ok = body => ({status: 200, body});
const bundle = {id: 'b-9', status: 'done', done: 1, total: 1, items: [], request: {dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-01T00:00:00Z'};
const item = {key: 'check:MINI-077', kind: 'check', label: 'Minimum-wage category not mapped', fix_hint: 'Map designations to skill levels.', outstanding: 4, received: 0, employees: ['E1'], location_ids: ['loc-1'], periods: ['2026-09'],
  status: 'missing', owner_name: 'Meena (client HR)', owner_kind: 'client_contact', overdue: false, chase_count: 0, requestable: false};
const smRoutes = {
  'GET /advisory': () => ({status: 402, body: {error: 'the premium tier requires an active premium entitlement (current: free)', code: 'payment_required', required_tier: 'premium', current_tier: 'free'}}),
  'GET /service/requests': () => ok({requests: []}),
  'GET /bundles/b-9/still-missing': () => ok({bundle_id: 'b-9', dataset_id: 'ds-demo', current_dataset_id: 'ds-demo', periods: ['2026-09'], location_ids: ['loc-1'],
    client_contacts: [{name: 'Meena (client HR)', email: 'meena@example.invalid'}], items: [item], counts: {open: 1, overdue: 0, received: 0}, next_step: 'Chase the client.'}),
  'GET /bundles/b-9/chases': () => ok({chases: [], email: {mode: 'outbox', live: false}, scheduler: {enabled: false}}),
  'GET /bundles/b-9/request-links': () => ok({links: []}),
};

test('free plan: Advisory shows the paid-report gate and the free Still missing panel with chase form', async () => {
  const {w, mock} = await mountAt('/records/workspace/runs/b-9/advisory', {bundles: [bundle], progressBundles: false, routes: smRoutes});
  run.datasetId = 'ds-demo'; run.periods = ['2026-09'];
  await settle(20);
  expect(w.find('[data-test=advisory-plan-gate]').text()).toContain('Advisory needs Premium or Platinum');
  expect(w.find('[data-test=advisory-plan-gate]').text()).toContain('free on every plan');
  const panel = w.find('[data-test=still-missing]');
  expect(panel.exists()).toBe(true);
  expect(panel.text()).toContain('Minimum-wage category not mapped');
  expect(panel.find('[data-test=sm-chase]').exists()).toBe(true);
  expect(apiCalls(mock, 'GET', '/bundles/b-9/still-missing').length).toBeGreaterThan(0);
  // the paid report part stays locked
  expect(w.text()).not.toContain('Findings and suggested remediation');
});

test('Requests before a bundle: preview of what is missing and a link to Documents', async () => {
  const routes = {'GET /still-missing/preview': () => ok({preview: true, bundle_id: '', items: [{...item, key: 'month:loc-1', kind: 'month', label: 'Payroll and attendance rows for Bengaluru', no_upload: true}],
    counts: {open: 1}, next_step: 'Generate the registers in Documents to track and chase these items.'})};
  const {w, mock} = await mountAt('/records/workspace/runs/new/requests', {progressBundles: false, routes});
  run.datasetId = 'ds-demo'; run.periods = ['2026-09']; run.bundleId = '';
  await settle(20);
  const p = w.find('[data-test=still-missing-preview]');
  expect(p.exists()).toBe(true);
  expect(p.text()).toContain('Payroll and attendance rows for Bengaluru');
  expect(p.find('[data-test=smp-needs-bundle]').text()).toContain('generated bundle');
  expect(p.text()).toContain('Go to Documents');
  const calls = mock.calls.filter(c => c.url.startsWith('/api/v2/still-missing/preview'));
  expect(calls.length).toBeGreaterThan(0);
  expect(calls.at(-1).url).toContain('dataset_id=ds-demo');
});

test('return workbench lists the PT statement and opens its PT item', async () => {
  const routes = {
    'GET /workbench/forms': () => ok({items: [{id: 'form_x', form: 'Form X', title: 'Annual return', frequency: 'annual', supported: true},
      {id: 'pt_statement', kind: 'statement', form: 'PT statement', title: 'Professional tax deduction statement (state PT return) prepared from the wage rows', frequency: 'monthly', supported: true, note: 'Computed from the dataset.'}]}),
    'GET /workbench/drafts': () => ok({items: []}),
    'POST /workbench/statements': () => ok({return_id: 'ret_pt1', generator: 'pt_karnataka', period: '2026-09'}),
  };
  const {w, mock} = await mountAt('/records/workspace/returns/new?form=pt_statement&location=loc-1&period=2026-09', {progressBundles: false, routes});
  await settle(20);
  const opts = w.findAll('select option').map(o => o.text());
  expect(opts.some(t => t.startsWith('PT statement'))).toBe(true);
  expect(w.find('[data-test=wb-statement-note]').exists()).toBe(true);
  await w.find('form[aria-label="Open a return"]').trigger('submit');
  await settle(20);
  const sent = apiCalls(mock, 'POST', '/workbench/statements');
  expect(sent.length).toBe(1);
  expect(JSON.parse(sent[0].body)).toMatchObject({form_id: 'pt_statement', location_id: 'loc-1', period: '2026-09'});
  expect(window.location.pathname).toBe('/records/workspace/returns/ret_pt1');
});
