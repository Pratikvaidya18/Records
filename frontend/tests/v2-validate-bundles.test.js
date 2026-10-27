import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

test('validation report: grouped findings with observed/expected, provenance, locked upsell and unchecked list', async () => {
  const {w, mock} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09');
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
  const req = JSON.parse(apiCalls(mock, 'POST', '/validations')[0].body);
  expect(req).toEqual({dataset_id: 'ds-demo', periods: ['2026-09'], location_ids: ['loc-blr', 'loc-pune', 'loc-chn', 'loc-ggn'], tier: 'free'});
  expect(apiCalls(mock, 'POST', '/validations')[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  const groups = w.findAll('.r-sev-group');
  expect(groups.map(g => g.find('h3').text())).toEqual(['Error 1 finding', 'Warning 1 finding']);
  const errRow = groups[0].find('tbody tr');
  expect(errRow.text()).toContain('E004');
  expect(errRow.text()).toContain('Gurugram sales office');
  expect(errRow.text()).toContain('20500.00');
  expect(errRow.text()).toContain('20000.00');
  expect(errRow.text()).toContain('Correct the gross or the earning components.');
  expect(errRow.text()).toContain('Blocking');
  expect(errRow.find('.r-badge.r-outline').text()).toContain('Default');
  expect(groups[1].find('.r-badge.r-ok').text()).toContain('Verified');
  expect(w.text()).toContain('12 premium findings available');
  expect(w.text()).not.toContain('0 basic');
  expect(link(w, 'Upgrade in Billing').attributes('href')).toBe('/records/workspace/billing');
  expect(w.text()).toContain('Minimum wage: table not loaded for Haryana');
  expect(w.text()).toContain('pf.wage_ceiling');
  expect(w.find('.r-badge.r-teal').text()).toContain('Corroborated');
  // severity filter
  await w.findAll('.r-sev-filter button').find(b => b.text().startsWith('Warning')).trigger('click');
  expect(w.findAll('.r-sev-group')).toHaveLength(1);
  w.unmount();
});

test('validation: a tier above the plan gets 402 and a graceful upgrade path', async () => {
  const {w, mock} = await mountAt('/app/validate');
  await w.find('input[type=radio][value=premium]').setValue(true);
  expect(w.text()).toContain('not in your current plan');
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
  expect(w.text()).toContain('Premium checks need an upgrade');
  expect(w.find('.r-sev-group').exists()).toBe(false);
  await btn(w, 'Run Free checks instead').trigger('click');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/validations').at(-1).body).tier).toBe('free');
  expect(w.findAll('.r-sev-group')).toHaveLength(2);
  w.unmount();
});

test('restructure is visibly disabled below Platinum, and renders per-employee proposals on Platinum', async () => {
  let {w, mock} = await mountAt('/app/validate');
  expect(btn(w, 'Run restructure analysis').attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('Restructuring analysis is part of the Platinum plan.');
  w.unmount();
  ({w, mock} = await mountAt('/app/validate', {tier: 'platinum'}));
  await btn(w, 'Run restructure analysis').trigger('click');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/restructure')[0].body)).toEqual({dataset_id: 'ds-demo', period: '2026-09'});
  expect(w.text()).toContain('Proposals only.');
  expect(w.text()).toContain('Raise basic + DA to 25,000.00');
  expect(w.text()).toContain('Proposal only; legal review required.');
  w.unmount();
});

test('bundles: applicability shows applicable / format not supplied / insufficient evidence with reasons, then generate', async () => {
  const {w, mock} = await mountAt('/app/bundles');
  await btn(w, 'Labour inspection').trigger('click');
  expect(btn(w, 'Labour inspection').attributes('aria-pressed')).toBe('true');
  await w.find('input[type=checkbox][value=clra]').setValue(true);
  await btn(w, 'Check applicability').trigger('click');
  await settle();
  const req = JSON.parse(apiCalls(mock, 'POST', '/applicability')[0].body);
  expect(req).toMatchObject({dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09', act_codes: ['clra'], inspection: 'labour', location_ids: ['loc-blr', 'loc-pune', 'loc-chn', 'loc-ggn']});
  const text = w.find('[aria-labelledby=r-app-h]').text();
  expect(text).toContain('Applicable');
  expect(text).toContain('Format not supplied');
  expect(text).toContain('Insufficient evidence');
  expect(text).toContain('No Tamil Nadu S&E format in the library');
  // zone scope
  await w.find('input[type=radio][value=zones]').setValue(true);
  expect(w.find('[aria-labelledby=r-app-h]').exists()).toBe(false); // results cleared when the request changes
  expect(btn(w, 'Generate bundle').attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('Choose at least one zone.');
  await w.find('input[type=checkbox][value=South]').setValue(true);
  await w.find('form[aria-labelledby=r-bb-h]').trigger('submit');
  await settle();
  const create = JSON.parse(apiCalls(mock, 'POST', '/bundles')[0].body);
  expect(create.zones).toEqual(['South']);
  expect(create.location_ids).toBeUndefined();
  expect(window.location.pathname).toMatch(/^\/records\/workspace\/runs\/b-\d+\/processing$/);
  w.unmount();
});

test('bundle detail polls GET /bundles/:id until done, then stops; preview links and download appear', async () => {
  vi.useFakeTimers();
  const bundles = [{id: 'b-9', status: 'queued', done: 0, total: 3, items: [], request: {dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09'}}];
  const {w, mock} = await mountAt('/app/bundles/b-9', {bundles, tier: 'basic'});
  const polls = () => apiCalls(mock, 'GET', '/bundles/b-9').length;
  expect(polls()).toBe(1);
  expect(btn(w, 'Download ZIP').attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('Available when generation finishes.');
  await vi.advanceTimersByTimeAsync(1500); await settle();
  expect(polls()).toBe(2);
  expect(w.find('[data-test=bundle-progress]').text()).toContain('1 of 3');
  expect(w.find('[role=progressbar]').attributes('aria-valuenow')).toBe('1');
  await vi.advanceTimersByTimeAsync(1500); await settle();
  await vi.advanceTimersByTimeAsync(1500); await settle();
  expect(polls()).toBe(4);
  expect(w.text()).toContain('Final status');
  await vi.advanceTimersByTimeAsync(10000); await settle();
  expect(polls()).toBe(4);                          // stopped on done
  expect(w.findAll('a').filter(a => a.attributes('href') === '/api/v2/bundles/b-9/items/1.pdf')).toHaveLength(1);
  expect(btn(w, 'Download ZIP').attributes('disabled')).toBeUndefined();
  w.unmount();
});

test('bundle detail stops polling on failed and when the page is left', async () => {
  vi.useFakeTimers();
  const bundles = [{id: 'b-7', status: 'queued', done: 0, total: 3, request: {}}];
  let r = await mountAt('/app/bundles/b-7', {bundles, bundleSteps: [['running', 0], ['failed', 0]]});
  await vi.advanceTimersByTimeAsync(1500); await settle();
  await vi.advanceTimersByTimeAsync(10000); await settle();
  expect(apiCalls(r.mock, 'GET', '/bundles/b-7')).toHaveLength(2);
  expect(r.w.text()).toContain('Generation failed.');
  r.w.unmount();
  r = await mountAt('/app/bundles/b-7', {bundles: [{id: 'b-7', status: 'queued', total: 3, request: {}}], bundleSteps: [['running', 0]]});
  r.w.unmount();
  await vi.advanceTimersByTimeAsync(10000);
  expect(apiCalls(r.mock, 'GET', '/bundles/b-7')).toHaveLength(1);
});

test('download ZIP: 402 is shown with a link to billing, not a broken file', async () => {
  vi.useFakeTimers();
  const bundles = [{id: 'b-5', status: 'done', done: 3, total: 3, request: {}}];
  const {w, mock} = await mountAt('/app/bundles/b-5', {bundles, bundleSteps: [['done', 3]]});
  await btn(w, 'Download ZIP').trigger('click');
  await settle();
  expect(apiCalls(mock, 'GET', '/bundles/b-5/download.zip')).toHaveLength(1);
  const alert = w.find('[role=alert]');
  expect(alert.text()).toContain('This needs the Basic plan or higher.');
  expect(alert.find('a').attributes('href')).toBe('/records/workspace/billing');
  w.unmount();
});

test('billing: test-mode checkout sends a fresh Idempotency-Key per attempt and updates the plan', async () => {
  const {w, mock} = await mountAt('/app/billing?plan=premium');
  expect(w.text()).toContain('Test mode – no real payment.');
  expect(w.find('input[type=radio][value=premium]').element.checked).toBe(true);
  await w.find('select').setValue('3'); await settle(); // the server quote reloads before purchase
  await btn(w, 'Confirm test-mode purchase').trigger('click');
  await settle();
  const first = apiCalls(mock, 'POST', '/checkout');
  expect(first).toHaveLength(1);
  expect(JSON.parse(first[0].body)).toEqual({plan_id: 'premium', tier: 'premium', months: 3});
  const k1 = first[0].headers['Idempotency-Key'];
  expect(k1).toBeTruthy();
  expect(first[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(w.text()).toContain('No money was charged.');
  expect(w.find('.r-plan-now').text()).toContain('Premium');
  expect(w.find('[aria-labelledby=r-ord-h]').text()).toContain('Paid (test)');
  await w.find('input[type=radio][value=platinum]').setValue(true); await settle();
  await btn(w, 'Confirm test-mode purchase').trigger('click');
  await settle();
  const k2 = apiCalls(mock, 'POST', '/checkout')[1].headers['Idempotency-Key'];
  expect(k2).toBeTruthy();
  expect(k2).not.toBe(k1);
  w.unmount();
});

test('billing: a network failure keeps the same Idempotency-Key for the retry', async () => {
  let fail = true;
  const {w, mock} = await mountAt('/app/billing?plan=basic', {routes: {'POST /checkout': () => fail ? (fail = false, {status: 503, body: {error: 'gateway timeout'}}) : {status: 201, body: {id: 'ord-x', amount: 2999, status: 'paid_test'}}}});
  await btn(w, 'Confirm test-mode purchase').trigger('click'); await settle();
  expect(w.text()).toContain('gateway timeout');
  await btn(w, 'Confirm test-mode purchase').trigger('click'); await settle();
  const calls = apiCalls(mock, 'POST', '/checkout');
  expect(calls).toHaveLength(2);
  expect(calls[1].headers['Idempotency-Key']).toBe(calls[0].headers['Idempotency-Key']);
  expect(w.text()).toContain('ord-x');
  w.unmount();
});

test('D-025: with signed registers the in-app ZIP is labelled the unsigned working copy (bundle detail and repository)', async () => {
  vi.useFakeTimers();
  const bundles = [{id: 'b-s', status: 'done', done: 2, total: 2, signed_pack: true, created_at: '2026-10-01T09:00:00Z', request: {period_from: '2026-09', period_to: '2026-09'}},
    {id: 'b-u', status: 'done', done: 2, total: 2, signed_pack: false, created_at: '2026-10-02T09:00:00Z', request: {period_from: '2026-09', period_to: '2026-09'}}];
  let r = await mountAt('/app/bundles/b-s', {bundles, bundleSteps: [['done', 2]]});
  expect(btn(r.w, 'Download ZIP (unsigned working copy)').exists()).toBe(true);
  expect(r.w.text()).toContain('delivery links and e-mailed pack links carry the signed pack');
  r.w.unmount();
  r = await mountAt('/app/bundles/b-u', {bundles, bundleSteps: [['done', 2]]});
  expect(btn(r.w, 'Download ZIP').exists()).toBe(true);
  expect(r.w.text()).not.toContain('unsigned working copy');
  r.w.unmount();
  r = await mountAt('/records/workspace/repository', {bundles});
  const labels = r.w.findAll('button').filter(b => (b.attributes('aria-label') || '').includes(' ZIP of ')).map(b => [b.attributes('aria-label'), b.text()]);
  expect(labels).toContainEqual(['Download the unsigned working copy ZIP of b-s', 'Download ZIP (unsigned working copy)']);
  expect(labels).toContainEqual(['Download ZIP of b-u', 'Download ZIP']);
  r.w.unmount();
});
