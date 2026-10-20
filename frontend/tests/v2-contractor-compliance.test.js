// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream Y: CTR04 contractor compliance status for the principal
// employer of a client site, against the in-memory API mock (synthetic data).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';

const ok = (status, body) => ({status, body, headers: {}});
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const pe = {me: {workspace: 'principal_employer', role: 'principal_employer', role_label: 'Principal employer (client site)',
  capabilities: ['workspace.read', 'contract.read', 'audience.read', 'output.audience', 'context.set', 'cc.read'], location_ids: ['loc-chakan']}};
const dash = period => ({period, counts: {red: 1, amber: 0, green: 0},
  sites: [{location_id: 'loc-chakan', location_name: 'Chakan client site', rag: 'red', contracts: 1, issues: 2}],
  contracts: [{contract_id: 'ctr-1', work_order: 'WO/SYN/1', location_id: 'loc-chakan', location_name: 'Chakan client site', licence_no: 'SYN-MH-CLRA-1101',
    licence_valid_to: '2026-09-15', headcount_cap: 4, deployed: 5, workers_with_wages: 5, paid_late: 0, rag: 'red',
    issues: [{check: 'licence_validity', severity: 'critical', message: 'The CLRA licence expired on 2026-09-15, before the end of 2026-09.'},
      {check: 'headcount', severity: 'critical', message: 'Workers deployed (5) exceed the licence limit (4).'}]}],
  note: 'Status from the data kept in Records.'});

test('CTR04 principal employer: RAG per site and contract with reasons, month switch, menu entry', async () => {
  const routes = {'GET /cc/dashboard': ({query}) => ok(200, dash(query.period || '2026-09'))};
  const {w, mock} = await mountAt('/records/workspace/contractor-compliance', {routes, ...pe});
  for (let i = 0; i < 40 && !w.find('[data-test=cc-contracts]').exists(); i++) { await new Promise(r => setTimeout(r, 25)); await settle(); }
  expect(w.find('h1').text()).toBe('Contractor compliance');
  expect(w.find('[data-test=cc-counts]').text()).toContain('1 red');
  expect(w.find('[data-test=cc-sites]').text()).toContain('Chakan client site');
  const row = w.find('[data-test=cc-row-ctr-1]').text();
  expect(row).toContain('Red');
  expect(row).toContain('exceed the licence limit');
  expect(row).toContain('5 / 4');
  await w.find('select[aria-label="Month"]').setValue('2026-08'); await settle();
  expect(apiCalls(mock, 'GET', '/cc/dashboard').at(-1).url).toContain('period=2026-08');
  expect(w.find('nav').text()).toContain('Contractor compliance');
});

test('CTR04 empty state when no contracts are at the caller\'s sites', async () => {
  const routes = {'GET /cc/dashboard': () => ok(200, {period: '2026-09', counts: {red: 0, amber: 0, green: 0}, sites: [], contracts: [], note: ''})};
  const {w} = await mountAt('/records/workspace/contractor-compliance', {routes, ...pe});
  for (let i = 0; i < 40 && !w.find('.r-empty').exists(); i++) { await new Promise(r => setTimeout(r, 25)); await settle(); }
  await settle();
  expect(w.text()).toContain('No contracts at your sites');
});
