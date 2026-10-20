// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Phase 2 workstream O2 screens: amendments after lock (repository), notice
// display proof and year-end consolidation, against the in-memory API mock
// (synthetic data only).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';

const json = (status, body) => ({status, body, headers: {}});
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });
async function open(path, opts) {
  const r = await mountAt(path, opts);
  for (let i = 0; i < 40 && !r.w.find('#r-main h1, #r-main [data-unavailable]').exists(); i++) { await new Promise(res => setTimeout(res, 25)); await settle(); }
  return r;
}
const input = (w, label) => w.find(`[aria-label="${label}"]`);

test('amend a locked pack: dialog with reason, ground, reference and changed data; version history with approval and flagged returns', async () => {
  const bundles = [{id: 'b-9', status: 'done', done: 3, total: 3, request: {dataset_id: 'ds-old', period_from: '2026-08', period_to: '2026-08'}, created_at: '2026-09-05T00:00:00Z'}];
  const packs = [{bundle_id: 'b-9', version: 1, versions: 1, status: 'locked', lock: {locked_at: '2026-09-06T09:00:00Z', locked_name: 'Priya', comment: 'Final August'}}];
  let amendBody = null, approval = null;
  const version = status => ({kind: 'amendment', id: 'amd-1', number: 1, amended_bundle_id: 'b-10', original_bundle_id: 'b-9', status, reason: 'Arrears of DA', reference_kind: 'arrears',
    reference_label: 'Arrears', reference: 'HR circular 14', printed_as: 'Amended version 1 of b-9, dated 2026-10-20, reason: Arrears of DA', created_name: 'Priya', created_at: '2026-10-20T08:00:00Z',
    changes: {rows_changed: 8, rows_added: 0, rows_removed: 0, fields_changed: {gross: 8}}, deliveries: []});
  let status = 'ready_for_approval';
  const routes = {
    'GET /packs': () => json(200, {items: packs, can_lock: true}),
    'GET /datasets': () => json(200, {datasets: [{id: 'ds-old', name: 'August payroll', created_at: '2026-09-01T00:00:00Z'}, {id: 'ds-new', name: 'August payroll with arrears', created_at: '2026-10-19T00:00:00Z'}]}),
    'POST /packs/:id/amend': ({body}) => { amendBody = body; return json(202, {...version('generating'), changes: {rows_changed: 8, rows_added: 0, rows_removed: 0, fields_changed: {gross: 8}}}); },
    'GET /packs/:id/amendments': () => json(200, {original_bundle_id: 'b-9', note: 'The original locked pack is never changed.', versions: [
      {kind: 'original', bundle_id: 'b-9', status: 'locked', created_at: '2026-09-05T00:00:00Z', deliveries: []}, version(status)],
    delivery_target: status === 'approved' ? {subject_type: 'pack_amendment', subject_id: 'amd-1', label: 'Amended version 1', approved: true} : {subject_type: 'bundle', subject_id: 'b-9', label: 'Original', approved: false},
    flagged_returns: [{return_id: 'ret-1', obligation: 'ECR', location_name: 'Pune plant', period: '2026-08', status: 'filed', reference: 'ACK-1', link: '/records/workspace/returns/reminders?return=ret-1'}]}),
    'POST /approvals': ({body}) => { approval = body; status = 'pending_approval'; return json(201, {id: 'apr-1', status: 'pending'}); },
  };
  const {w, mock} = await open('/records/workspace/repository', {bundles, bundleSteps: [['done', 3]], routes});
  await w.find('[aria-label="Amend locked pack b-9"]').trigger('click'); await settle();
  expect(w.text()).toContain('The locked pack stays as it is');
  expect(btn(w, 'Create amended version').attributes('disabled')).toBeDefined();
  const options = input(w, 'Changed source data').findAll('option').map(o => o.attributes('value'));
  expect(options).toEqual(['', 'ds-new']); // the original's own dataset is not offered
  await input(w, 'Amendment reason').setValue('Arrears of DA');
  await input(w, 'Amendment ground').setValue('arrears');
  await input(w, 'Amendment reference').setValue('HR circular 14');
  await input(w, 'Changed source data').setValue('ds-new');
  await btn(w, 'Create amended version').trigger('click'); await settle();
  expect(amendBody).toEqual({reason: 'Arrears of DA', reference_kind: 'arrears', reference: 'HR circular 14', dataset_id: 'ds-new'});
  expect(apiCalls(mock, 'POST', '/packs/b-9/amend')[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(w.text()).toContain('Amended version 1 started (b-10): 8 row(s) changed');
  expect(w.text()).toContain('gross (8)');
  await btn(w, 'Close').trigger('click'); await settle();

  await w.find('[aria-label="Version history b-9"]').trigger('click'); await settle();
  expect(w.text()).toContain('Locked original');
  expect(w.text()).toContain('Printed as "Amended version 1 of b-9, dated 2026-10-20, reason: Arrears of DA"');
  expect(w.find('[data-test="o2-target"]').text()).toContain('Original');
  expect(w.text()).toContain('May need revision');
  expect(w.text()).toContain('ECR · Pune plant · 2026-08');
  await btn(w, 'Request approval').trigger('click'); await settle();
  expect(approval).toMatchObject({subject_type: 'pack_amendment', subject_id: 'amd-1'});
  expect(w.text()).toContain('Awaiting approval');
  w.unmount();
});

const coverage = (status = 'missing') => ({today: '2026-10-20', policy: {cycle_days: 365, reminder_days: 30}, can_upload: true, can_review: true, note: 'Photographs are stored without metadata except the capture date.',
  totals: {[status]: 1, proven: 1},
  locations: [{location_id: 'loc-pune', location_name: 'Pune plant', state: 'Maharashtra', counts: {[status]: 1, proven: 1}, items: [
    {item_id: 'MH-MW-01', title: 'Minimum wages abstract', act: 'Minimum Wages Act', languages: ['en', 'mr'], status, reason: 'No photograph of this notice on display has been uploaded.'},
    {item_id: 'CEN-HOL-01', title: 'Holiday list', act: 'Factories Act', languages: ['en'], status: 'proven', reason: 'Accepted photograph', expires_on: '2027-04-01', proof: {displayed_on: '2026-04-01'}},
  ]}]});

test('notice display proof: coverage, upload a JPG for one notice, review queue with reject reason', async () => {
  let posted = null, reviewed = null;
  const queue = [{id: 'ntp-1', title: 'Minimum wages abstract', lang: 'mr', displayed_on: '2026-10-01', uploaded_name: 'Site user', uploaded_at: '2026-10-19T10:00:00Z', status: 'pending'}];
  const routes = {
    'GET /notices/proofs/coverage': () => json(200, coverage(posted ? 'pending_review' : 'missing')),
    'GET /notices/proofs': () => json(200, {items: reviewed ? [] : queue}),
    'POST /notices/proofs': () => { posted = true; return json(201, {id: 'ntp-2', title: 'Minimum wages abstract', width: 1600, height: 1200, displayed_on: '2026-10-18'}); },
    'POST /notices/proofs/:id/review': ({body, params}) => { reviewed = {id: params.id, ...body}; return json(200, {}); },
  };
  const {w, mock} = await open('/records/workspace/notices/proof', {routes});
  expect(w.find('h1').text()).toBe('Notice display proof');
  expect(w.text()).toContain('A proof lasts 365 days and shows as expiring 30 days before');
  expect(w.text()).toContain('Minimum wages abstract');
  expect(w.find('[aria-label="Upload photograph CEN-HOL-01 loc-pune"]').exists()).toBe(false); // proven: nothing to upload
  await w.find('[aria-label="Upload photograph MH-MW-01 loc-pune"]').trigger('click'); await settle();
  const el = input(w, 'Photograph');
  Object.defineProperty(el.element, 'files', {value: [new File(['%PDF'], 'notice.pdf', {type: 'application/pdf'})], configurable: true});
  await el.trigger('change'); await settle();
  expect(w.text()).toContain('Only JPG or PNG photographs.');
  Object.defineProperty(el.element, 'files', {value: [new File([new Uint8Array([0xff, 0xd8, 0xff])], 'notice.jpg', {type: 'image/jpeg'})], configurable: true});
  await el.trigger('change');
  await input(w, 'Language').setValue('mr');
  await input(w, 'Photographed on').setValue('2026-10-18');
  await w.find('form[aria-label="Upload display photograph"]').trigger('submit'); await settle();
  const sent = apiCalls(mock, 'POST', '/notices/proofs')[0].body;
  expect(posted).toBe(true);
  expect(sent).toBeInstanceOf(FormData);
  expect(sent.get('item_id')).toBe('MH-MW-01');
  expect(sent.get('location_id')).toBe('loc-pune');
  expect(sent.get('lang')).toBe('mr');
  expect(sent.get('displayed_on')).toBe('2026-10-18');
  expect(w.text()).toContain('It now waits for review.');
  expect(w.text()).toContain('Awaiting review');
  // review: reject needs a reason
  expect(w.find('[aria-label="Reject ntp-1"]').attributes('disabled')).toBeDefined();
  await input(w, 'Reject reason ntp-1').setValue('Photo is blurred');
  await w.find('[aria-label="Reject ntp-1"]').trigger('click'); await settle();
  expect(reviewed).toEqual({id: 'ntp-1', decision: 'reject', note: 'Photo is blurred'});
  w.unmount();
});

test('year-end consolidation: completeness grid with a missing month, year-on-year bars, build and open a return in the workbench', async () => {
  const months = ['2025-04', '2025-05', '2025-06', '2025-07', '2025-08', '2025-09', '2025-10', '2025-11', '2025-12', '2026-01', '2026-02', '2026-03'];
  const mk = p => p === '2025-09' ? {period: p, rows: 0, source: 'none', pack: 'none', amendments: 0}
    : {period: p, rows: 2, dataset_id: 'ds-' + p, dataset_name: 'Payroll ' + p, source: p === '2025-05' ? 'locked_pack' : 'newest_dataset', pack: p === '2025-05' ? 'locked' : 'generated', amendments: p === '2025-06' ? 1 : 0};
  const overview = {basis: 'fy', year: 2025, label: 'FY 2025-26', months, complete: false, summary: {missing_months: 1, unlocked_months: 10, amended_months: 1, never_generated: 1},
    locations: [{location_id: 'loc-pune', location_name: 'Pune plant', months: months.map(mk), missing_months: ['2025-09'], unlocked_months: [], amended_months: ['2025-06'], never_generated: ['Form II Muster roll']}],
    current: {label: 'FY 2025-26', headcount: 2, average_headcount: '2.0', wages: '277005.50', ot_hours: '22.00', leave_days: '11.0', findings: 3},
    previous: {label: 'FY 2024-25', headcount: 1, average_headcount: '1.0', wages: '27000.00', ot_hours: '0.00', leave_days: '0.0', findings: 5},
    changes: {wages: {change: '250005.50', percent: '925.9'}, headcount: {change: '1.00', percent: '100.0'}, findings: {change: '-2.00', percent: '-40.0'}},
    annual_registers: [{format_id: 'bonus-c', form_code: 'Form C', title: 'Bonus paid to employees', location_id: 'loc-pune', location_name: 'Pune plant'}],
    year_end_returns: [{form_id: 'mh-se-annual', form: 'Form R', title: 'Annual return', frequency: 'annual', period: '2025-12', period_label: 'Jan 2025 – 31 Dec 2025', year_basis: 'calendar year', applicable: 'Shops'}]};
  let built = null, draft = null;
  const routes = {
    'GET /yearend/overview': () => json(200, {overview, builds: built ? [{id: 'yeb-1', created_at: '2026-10-20T09:00:00Z', created_name: 'Priya', dataset_id: 'ds-cons', bundle_id: 'b-ye'}] : [], can_build: true, note: 'Nothing is filed.'}),
    'POST /yearend/builds': ({body}) => { built = body; return json(201, {build: {id: 'yeb-1', dataset_id: 'ds-cons', bundle_id: 'b-ye', missing: ['loc-pune|2025-09']}, overview}); },
    'POST /workbench/drafts': ({body}) => { draft = body; return json(201, {id: 'wbd-1'}); },
    'GET /workbench/drafts/:id': () => json(404, {error: 'not found', code: 'not_found'}),
  };
  const {w, mock} = await open('/records/workspace/year-end?basis=fy&year=2025&preset=yearend_registers', {routes});
  expect(w.find('h1').text()).toBe('Year-end consolidation');
  expect(w.text()).toContain('Annual registers: check completeness');
  expect(w.find('[data-test="ye-summary"]').text()).toContain('1 month(s) without data');
  expect(w.find('[aria-label="Pune plant 2025-09 missing"]').text()).toBe('No data');
  expect(w.find('[aria-label="Pune plant 2025-05 locked"]').text()).toBe('Locked');
  expect(w.find('[aria-label="Pune plant 2025-06 amended"]').exists()).toBe(true);
  expect(w.text()).toContain('never generated (1): Form II Muster roll');
  const wages = w.find('[data-test="yoy-wages"]');
  expect(wages.text()).toContain('change 250005.50 (925.9%)');
  expect(wages.find('svg').attributes('aria-label')).toBe('Wages (gross, INR): 27000.00 then 277005.50');
  expect(wages.findAll('rect')[1].attributes('width')).toBe('100');
  expect(wages.findAll('rect')[0].attributes('width')).toBe('10');
  await btn(w, 'Build year-end pack').trigger('click'); await settle();
  expect(built).toEqual({basis: 'fy', year: 2025});
  expect(w.text()).toContain('annual registers bundle b-ye');
  expect(w.text()).toContain('1 location-month(s) without data');
  await input(w, 'Return location').setValue('loc-pune');
  await w.find('[aria-label="Open in workbench mh-se-annual 2025-12"]').trigger('click'); await settle();
  expect(draft).toEqual({form_id: 'mh-se-annual', location_id: 'loc-pune', period: '2025-12'});
  expect(apiCalls(mock, 'POST', '/workbench/drafts')).toHaveLength(1);
  w.unmount();
});
