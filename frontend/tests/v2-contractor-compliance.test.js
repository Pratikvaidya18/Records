// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream Y: CTR04 contractor compliance, CTR05 contract drill-down and
// CTR06 contractor portal, against the in-memory API mock (synthetic data).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';

const ok = (status, body) => ({status, body, headers: {}});
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const pe = {me: {workspace: 'principal_employer', role: 'principal_employer', role_label: 'Principal employer (client site)',
  capabilities: ['workspace.read', 'contract.read', 'audience.read', 'output.audience', 'context.set', 'cc.read', 'cc.review'], location_ids: ['loc-chakan']}};
const cu = {me: {workspace: 'contractor_portal', role: 'contractor_user', role_label: 'Contractor user (invited)', capabilities: ['cc.read', 'cc.portal', 'context.set'], location_ids: []}};
const items = [
  {key: 'wage_proof', label: 'Wage payment proof', status: 'ok', due: '2026-10-07', document_id: 'ccd-1', file_name: 'wages.pdf'},
  {key: 'pf_challan', label: 'PF challan with ECR', status: 'missing', due: '2026-10-15', detail: 'PF challan with ECR not uploaded (due 2026-10-15).'},
  {key: 'clra_licence', label: 'CLRA licence', status: 'invalid', detail: 'CLRA licence does not cover 2026-09.'},
  {key: 'bocw_registration', label: 'BOCW registration', status: 'not_applicable'},
];
const status = {contract_id: 'ctr-1', work_order: 'WO/SYN/1', location_id: 'loc-chakan', location_name: 'Chakan client site', principal_employer_name: 'Synthetic Auto Components Ltd', period: '2026-09',
  licence_no: 'SYN-MH-CLRA-1101', licence_valid_to: '2026-09-15', headcount_cap: 4, deployed: 5, workers_with_wages: 5, paid_late: 0, minimum_wage_findings: 0, minimum_wages_checked: true,
  pf_expected: '7550.00', esi_expected: '1280.00', items, missing: 2, rag: 'red',
  issues: [{check: 'licence_validity', severity: 'critical', message: 'The CLRA licence expired on 2026-09-15, before the end of 2026-09.'},
    {check: 'headcount', severity: 'critical', message: 'Workers deployed (5) exceed the licence limit (4).'}]};
const trend = ['2026-04', '2026-05', '2026-06', '2026-07', '2026-08', '2026-09'];
const dash = period => ({period, counts: {red: 1, amber: 0, green: 0}, trend_periods: trend,
  sites: [{location_id: 'loc-chakan', location_name: 'Chakan client site', rag: 'red', contracts: 1, issues: 2, missing: 2, trend: ['', 'green', 'green', 'amber', 'amber', 'red']}],
  contracts: [status], expiring: [{contract_id: 'ctr-1', location_name: 'Chakan client site', work_order: 'WO/SYN/1', valid_to: '2026-09-15', message: 'The CLRA licence expired on 2026-09-15.'}],
  recommendations: {'ctr-1': 'hold'}, note: 'Advisory status from the documents uploaded and the data kept in Records.'});

async function open(path, opts, sel) {
  const r = await mountAt(path, opts);
  for (let i = 0; i < 40 && !r.w.find(sel).exists(); i++) { await new Promise(res => setTimeout(res, 25)); await settle(); }
  await settle();
  return r;
}

test('CTR04 principal employer: RAG per site and contract, trend, expiring licences, advisory recommendation, reports', async () => {
  vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: () => 'blob:x', revokeObjectURL: () => {}}));
  const routes = {
    'GET /cc/dashboard': ({query}) => ok(200, dash(query.period || '2026-09')),
    'GET /cc/report.pdf': () => ({status: 200, body: '%PDF-1.4', headers: {'Content-Type': 'application/pdf'}}),
    'GET /cc/report.xlsx': () => ({status: 200, body: 'PK', headers: {'Content-Type': 'application/zip'}}),
  };
  const {w, mock} = await open('/records/workspace/contractor-compliance', {routes, ...pe}, '[data-test=cc-contracts]');
  expect(w.find('h1').text()).toBe('Contractor compliance');
  expect(w.find('[data-test=cc-counts]').text()).toContain('1 red');
  expect(w.find('[data-test=cc-expiring]').text()).toContain('expired on 2026-09-15');
  expect(w.findAll('[data-test=cc-sites] .cc-dot')).toHaveLength(6);
  const row = w.find('[data-test=cc-row-ctr-1]').text();
  expect(row).toContain('exceed the licence limit');
  expect(row).toContain('5 / 4');
  expect(w.find('[data-test=cc-rec]').text()).toBe('Hold payment');
  expect(w.find('[data-test=cc-note]').text()).toContain('never holds or releases a payment');
  await w.find('[data-test=cc-xlsx]').trigger('click'); await settle();
  await w.find('[data-test=cc-pdf]').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/cc/report.xlsx')).toHaveLength(1);
  expect(apiCalls(mock, 'GET', '/cc/report.pdf')).toHaveLength(1);
  await w.find('select[aria-label="Month"]').setValue('2026-08'); await settle();
  expect(apiCalls(mock, 'GET', '/cc/dashboard').at(-1).url).toContain('period=2026-08');
  expect(w.find('nav').text()).toContain('Contractor compliance');
});

test('CTR04 empty state when no contracts are at the caller\'s sites', async () => {
  const routes = {'GET /cc/dashboard': () => ok(200, {period: '2026-09', counts: {red: 0, amber: 0, green: 0}, trend_periods: trend, sites: [], contracts: [], expiring: [], recommendations: {}, note: ''})};
  const {w} = await open('/records/workspace/contractor-compliance', {routes, ...pe}, '.r-empty');
  expect(w.text()).toContain('No contracts at your sites');
});

test('CTR05 drill-down: items, reasons, trend and a rejection with a note', async () => {
  let review = null;
  const doc = {id: 'ccd-1', item_key: 'wage_proof', period: '2026-09', file_name: 'wages.pdf', version: 1, amount: '90000.00', paid_on: '2026-10-06', review: 'pending'};
  const routes = {
    'GET /cc/contracts/:id': () => ok(200, {status, trend: trend.map(p => ({period: p, rag: p === '2026-09' ? 'red' : 'green'})), documents: [doc],
      recommendation: {action: 'hold', label: 'Hold payment', reasons: status.issues.map(i => i.message), advisory: 'Advisory only. Records does not hold or release payments.'},
      contract: {id: 'ctr-1', work_order: 'WO/SYN/1', principal_employer_name: 'Synthetic Auto Components Ltd', start_date: '2026-04-01', end_date: '2027-03-31', location_name: 'Chakan client site'}}),
    'POST /cc/documents/:id/review': ({body}) => { review = body; return ok(200, {...doc, review: 'rejected'}); },
  };
  const {w} = await open('/records/workspace/contractor-compliance/ctr-1?period=2026-09', {routes, ...pe}, '[data-test=cd-items]');
  expect(w.find('h1').text()).toContain('Chakan client site');
  expect(w.find('[data-test=cd-rec]').text()).toContain('Hold payment');
  expect(w.find('[data-test=cd-rec]').text()).toContain('Advisory only');
  expect(w.findAll('[data-test=cd-trend] .cc-dot')).toHaveLength(6);
  expect(w.find('[data-test=cd-item-pf_challan]').text()).toContain('Missing');
  expect(w.find('[data-test=cd-item-bocw_registration]').text()).toContain('Not applicable');
  await w.find('input[aria-label="Note for wages.pdf"]').setValue('Synthetic: wrong month');
  await w.find('[data-test=cd-reject-ccd-1]').trigger('click'); await settle();
  expect(review).toEqual({decision: 'reject', note: 'Synthetic: wrong month'});
});

test('CTR06 invited contractor user: own engagement only, upload with the item\'s fields', async () => {
  const routes = {
    'GET /cc/portal/contracts': () => ok(200, {period: '2026-09', items: [status], max_bytes: 10485760,
      checklist: [{key: 'wage_proof', label: 'Wage payment proof', fields: 'amount_paid'}, {key: 'pf_challan', label: 'PF challan with ECR', fields: 'amount_paid'}, {key: 'clra_licence', label: 'CLRA licence', fields: 'validity'}]}),
    'POST /cc/contracts/:id/documents': () => ok(201, {id: 'ccd-2'}),
  };
  const {w, mock} = await open('/records/workspace/contractor-portal', {routes, ...cu}, '[data-test=cp-form]');
  expect(w.find('h1').text()).toBe('Monthly documents');
  expect(w.find('[data-test=cp-contract-ctr-1]').text()).toContain('Missing');
  expect(w.find('[data-test=cp-invite]').exists()).toBe(false); // only administrators invite
  await w.find('select[aria-label="Item"]').setValue('wage_proof'); await settle();
  await w.find('input[aria-label="Amount"]').setValue('90000.00');
  await w.find('input[aria-label="Paid on"]').setValue('2026-10-12');
  const input = w.find('input[aria-label="File"]');
  Object.defineProperty(input.element, 'files', {value: [new File(['%PDF-1.4'], 'pf.pdf', {type: 'application/pdf'})]});
  await input.trigger('change');
  expect(btn(w, 'Upload').attributes('disabled')).toBeUndefined();
  await w.find('[data-test=cp-form]').trigger('submit'); await settle();
  expect(apiCalls(mock, 'POST', '/cc/contracts/ctr-1/documents')).toHaveLength(1);
  expect(w.find('[data-test=cp-done]').text()).toContain('Uploaded');
  const nav = w.find('nav').text();
  expect(nav).toContain('Contractor portal');
  expect(nav).not.toContain('Audience copies');
});

const companyAdmin = {me: {workspace: 'company', role: 'company_admin', role_label: 'Company administrator', capabilities: ['workspace.read', 'organization.read', 'cc.pe', 'cc.pe.manage'], location_ids: []}};

test('CTR07 principal employer across tenants: contractors, contracts, link code and revocation', async () => {
  let revoked = false;
  const routes = {
    'GET /cc/pe/dashboard': () => ok(200, {period: '2026-09', trend_periods: trend, counts: {red: 1, amber: 0, green: 0}, sites: [], expiring: [], note: 'Only contracts each contractor has chosen to share are shown.',
      contractors: [{link_id: 'ccl-1', name: 'Synthetic Facility Services', rag: 'red', contracts: 1, missing: 2, expiring: 1, trend: ['', '', 'green', 'amber', 'amber', 'red']}],
      contracts: [{...status, link_id: 'ccl-1', contractor_name: 'Synthetic Facility Services', recommendation: 'hold'}]}),
    'GET /cc/pe/links': () => ok(200, {items: [{id: 'ccl-1', contractor_name: 'Synthetic Facility Services', contract_ids: ['ctr-1'], consented_at: '2026-10-19T10:00:00Z', revoked_at: revoked ? '2026-10-20T10:00:00Z' : null}]}),
    'POST /cc/pe/link-codes': () => ok(201, {code: 'PE-SYNTHCODE1', expires_at: '2026-10-27T10:00:00Z'}),
    'DELETE /cc/pe/links/:id': () => { revoked = true; return ok(200, {}); },
  };
  const {w, mock} = await open('/records/workspace/contractors-linked', {routes, ...companyAdmin}, '[data-test=pe-contractors]');
  expect(w.find('h1').text()).toBe('Contractors across tenants');
  expect(w.find('[data-test=pe-contractors]').text()).toContain('Synthetic Facility Services');
  expect(w.find('[data-test=pe-contracts]').text()).toContain('Hold payment');
  await w.find('[data-test=pe-issue]').trigger('click'); await settle();
  expect(w.find('[data-test=pe-code]').text()).toContain('PE-SYNTHCODE1');
  await btn(w, 'Revoke').trigger('click'); await settle();
  expect(apiCalls(mock, 'DELETE', '/cc/pe/links/ccl-1')).toHaveLength(1);
  expect(w.find('[data-test=pe-link-list]').text()).toContain('Revoked');
  expect(w.find('nav').text()).toContain('Contractors across tenants');
});

test('CTR06 contractor administrator: PF challan needs the ECR file, and consent to share', async () => {
  const admin = {me: {workspace: 'contractor', role: 'contractor_admin', role_label: 'Contractor administrator', capabilities: ['workspace.read', 'contract.read', 'cc.read', 'cc.portal', 'cc.invite'], location_ids: []}};
  let shared = null;
  const routes = {
    'GET /cc/portal/contracts': () => ok(200, {period: '2026-09', items: [status], max_bytes: 10485760,
      checklist: [{key: 'pf_challan', label: 'PF challan with ECR', fields: 'amount_paid'}, {key: 'wage_proof', label: 'Wage payment proof', fields: 'amount_paid'}]}),
    'GET /cc/links': () => ok(200, {items: []}),
    'POST /cc/links': ({body}) => { shared = body; return ok(201, {id: 'ccl-1'}); },
  };
  const {w} = await open('/records/workspace/contractor-portal', {routes, ...admin}, '[data-test=cp-form]');
  await w.find('select[aria-label="Item"]').setValue('pf_challan'); await settle();
  expect(w.find('input[aria-label="Amount"]').exists()).toBe(false);
  expect(w.find('[data-test=cp-stat-note]').text()).toContain('EPFO ECR 2.0 text file');
  const main = w.find('input[aria-label="File"]');
  Object.defineProperty(main.element, 'files', {value: [new File(['%PDF-1.4'], 'trrn.pdf', {type: 'application/pdf'})]});
  await main.trigger('change'); await settle();
  expect(btn(w, 'Upload').attributes('disabled')).toBeDefined(); // the ECR is still missing
  await w.find('input[aria-label="Link code"]').setValue('PE-SYNTHCODE1');
  await w.find('[data-test=cp-share] input[type=checkbox]').setValue(true);
  await w.find('[data-test=cp-share]').trigger('submit'); await settle();
  expect(shared).toEqual({code: 'PE-SYNTHCODE1', contract_ids: ['ctr-1']});
});
