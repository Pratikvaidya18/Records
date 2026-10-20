// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream V: Data freshness screen (platform org), the freshness badges on
// validation results and the coverage page panel. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mount} from '@vue/test-utils';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import FreshnessBadges from '../src/v2/components/FreshnessBadges.vue';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'admin.dashboard', 'freshness.read', 'freshness.review', 'notifications.ack', 'activity.read'];
const me = {me: {workspace: 'administration', role: 'platform_admin', role_label: 'Platform administrator', capabilities: CAPS, location_ids: [], org: {kind: 'platform'}}};
const F = (id, status, extra = {}) => ({id, family: id.split('/')[0], family_label: 'Minimum wages', jurisdiction: id.split('/')[1], as_of: '2026-10-01', last_verified: '2026-10-19',
  next_expected_revision: '2027-04-01', status, label: `Minimum wages ${id.split('/')[1]}: as of 1 Oct 2026, verified 19 Oct 2026; next revision expected Apr 2027`,
  research_result: 'newer_found', conflicts: [], stale_for_period: false, ...extra});
const ADMIN = {as_of_day: '2026-10-19', built: '2026-10-19', counts: {fresh: 1, due: 0, stale: 1, unknown: 0},
  items: [{freshness: F('min_wage/Gujarat', 'fresh'), revision_cycle: 'half-yearly', owner_rows: 243, research_rows: 6, param_rows: 0, note: '', sources: ['mw_gj_oct26']},
    {freshness: F('min_wage/Delhi', 'stale', {as_of: '2025-10-01'}), revision_cycle: 'half-yearly', owner_rows: 12, research_rows: 0, param_rows: 0, note: 'No April 2026 order found', sources: []}],
  conflicts: [{id: 'VC-001', family: 'min_wage', jurisdiction: 'Karnataka', date: '2026-05-22', subject: 'Zone -1 / unskilled', owner_value: [24407.23], owner_source: 'params.minwage.v2.json', research_value: 23376.43, research_source: 'https://example.org/ka'}],
  sources: [{id: 'mw_gj_oct26', url: 'https://example.org/gj', publisher: 'Synthetic', kind: 'secondary', document_date: '2026-10-05', retrieved: '2026-10-19', sha256: 'a'.repeat(64), title: 'Gujarat Oct 2026'}],
  unreachable: [{url: 'https://clc.gov.in/', result: 'connection reset', tried: '2026-10-19'}], reachable: ['https://www.pib.gov.in/ (200)'],
  research_note: 'Researched rows.', owner_reference_access: 'Owner folders not readable.', research_min_wage_rows: 187, research_parameter_rows: 12, research_code_rule_rows: 22, notifications_posted: 0};
const MW = s => ({jurisdiction: s.j, cycle: 'apr_oct', cycle_label: '1 April and 1 October', cycle_basis: 'VDA practice', last_notification: null, effective_as_of: s.asOf, expected: s.exp, status: s.st, item_id: 'mw:' + s.j + ':' + s.exp});
const REV = {as_of_day: '2026-10-19', settings: {upcoming_days: 30, overdue_days: 45, quarter_start_months: [1, 4, 7, 10]}, settings_note: 'settings',
  min_wage: [MW({j: 'Gujarat', asOf: '2026-10-01', exp: '2027-04-01', st: 'current'}), MW({j: 'Delhi', asOf: '2025-10-01', exp: '2026-04-01', st: 'overdue'})],
  min_wage_counts: {current: 1, overdue: 1}, quarterly: [{item: {id: 'q:2026-10-01:pt/Karnataka', quarter: '2026-10-01', family_label: 'Professional tax', jurisdiction: 'Karnataka', as_of: '2025-04-01'}, status: 'open'}],
  quarterly_open: 1, closures: []};

test('Data freshness lists every family with status, the revision calendar and the owner conflicts; closing a cycle sends the source', async () => {
  const {w, mock} = await mountAt('/records/workspace/admin/freshness', {...me, routes: {
    'GET /admin/freshness': () => ok(200, ADMIN), 'GET /admin/freshness/reviews': () => ok(200, REV),
    'POST /admin/freshness/reviews/close': () => ok(200, {closure: {}, view: {...REV, min_wage: [REV.min_wage[0]]}}),
  }});
  await settle();
  for (let i = 0; i < 5 && !w.find("[data-test=fresh-table]").exists(); i++) { await new Promise(r => setTimeout(r, 20)); await settle(); }
  expect(w.text()).toContain("Data freshness");
  expect(w.find('[data-test="fresh-min_wage/Delhi"]').text()).toContain('Stale');
  expect(w.find('[data-test="fresh-min_wage/Gujarat"]').text()).toContain('1 Oct 2026');
  const tab = label => w.findAll('[role=tab]').find(b => b.text().includes(label));
  await tab('Minimum-wage calendar').trigger('click'); await settle();
  const delhi = w.find('[data-test="mw-Delhi"]');
  expect(delhi.text()).toContain('Overdue');
  await delhi.find('button').trigger('click'); await settle();
  const f = w.find('[data-test=close-form]');
  await f.find('select').setValue('no_revision');
  await f.find('input[type=url]').setValue('https://example.org/delhi-no-order');
  await f.find('form').trigger('submit'); await settle();
  const calls = apiCalls(mock, 'POST', '/admin/freshness/reviews/close');
  expect(calls.length).toBe(1);
  expect(JSON.parse(calls[0].body)).toMatchObject({item_id: 'mw:Delhi:2026-04-01', outcome: 'no_revision', source_url: 'https://example.org/delhi-no-order'});
  await tab('Conflicts').trigger('click'); await settle();
  expect(w.find('[data-test=conflicts]').text()).toContain('24407.23');
});

test('Validation results show the freshness of the parameters used and warn when the period is after the data held', () => {
  const w = mount(FreshnessBadges, {props: {items: [F('min_wage/Gujarat', 'fresh'),
    F('min_wage/Haryana', 'due', {stale_for_period: true, warning: 'Minimum wages Haryana: a revision was expected from 1 Oct 2026 and none is held; the value used is as of 1 Apr 2026'})]}});
  expect(w.find('[data-test="fresh-badge-min_wage/Gujarat"]').text()).toContain('as of 1 Oct 2026, verified 19 Oct 2026; next revision expected Apr 2027');
  expect(w.find('[data-test=freshness-stale]').text()).toContain('revision was expected from 1 Oct 2026');
  expect(mount(FreshnessBadges, {props: {items: []}}).find('[data-test=freshness-badges]').exists()).toBe(false);
});
