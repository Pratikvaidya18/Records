// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream DR: the generic Document Review card in MySpace, for any
// module's submission and for an invited external user, against the
// in-memory API mock (synthetic data only).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {parse} from '../src/v2/assistant.js';

const json = (status, body) => ({status, body, headers: {}});
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const GUEST = {me: {role: 'docreview_guest', role_label: 'Invited document submitter', workspace: 'docreview_portal', capabilities: ['docreview.respond', 'myspace.use'], location_ids: []}};
const AUDITOR = {me: {role: 'company_admin', role_label: 'Company administrator', workspace: 'company', capabilities: ['workspace.read', 'docreview.respond', 'docreview.read', 'docreview.audit'], location_ids: []}};
const card = {type: 'doc_review', submission_id: 'drs_000000000000000000000001', title: 'Synthetic vendor audit', module: 'audit_tool'};
const chat = [{id: 'msg-1', role: 'assistant', text: 'Synthetic vendor audit asks you for 10 document(s).', card, created_at: '2026-10-20T10:00:00Z'}];
const sample = key => `/api/v2/docreview/submissions/${card.submission_id}/items/${key}/sample.xlsx`;

function submission(round, extra = {}) {
  const st = {
    1: {state: 'awaiting_resubmission', compliance: 'pending', round: 1, submitted: 8, format_ok: 5, content_complete: 3,
      remaining: [{key: 'esi_challan', label: 'ESI challan receipt'}, {key: 'clra_licence', label: 'CLRA licence'}],
      items: [{key: 'overtime', status: 'rejected_format'}, {key: 'deductions', status: 'rejected_format'}, {key: 'wage_register', status: 'rejected_format'}],
      incomplete: [{key: 'workmen', label: 'Register of workmen (Form XIII)', reasons: ['“Date of joining” is blank in 1 of 4 row(s)']}], with_auditor: []},
    3: {state: 'with_auditor', compliance: 'with_auditor', round: 3, submitted: 9, format_ok: 7, content_complete: 6,
      remaining: [{key: 'clra_licence', label: 'CLRA licence'}], items: [{key: 'overtime', status: 'with_auditor'}], incomplete: [], with_auditor: [{key: 'overtime', label: 'Register of overtime (Form XXIII)'}]},
  }[round];
  const rejected = round === 1
    ? [{key: 'wage_register', label: 'Register of wages (Form XVII)', file_name: 'wages.xlsx', reasons: ['1 required column(s) of Form XVII (Register of wages) not found: PF'], sample_url: sample('wage_register')},
      {key: 'overtime', label: 'Register of overtime (Form XXIII)', file_name: 'ot.xlsx', reasons: ['3 required column(s) not found'], sample_url: sample('overtime')},
      {key: 'deductions', label: 'Register of deductions (Form XX)', file_name: 'deductions.xlsx', reasons: ['the form number “Form XX” is not printed in the document\'s heading'], sample_url: sample('deductions')}]
    : [{key: 'overtime', label: 'Register of overtime (Form XXIII)', file_name: 'ot.xlsx', reasons: ['3 required column(s) not found'], sample_url: sample('overtime')}];
  return {id: card.submission_id, title: 'Synthetic vendor audit', module: 'audit_tool', period: '2026-09', busy: false, can_respond: true, can_decide: false,
    checklist: [{key: 'esi_challan', sample_url: ''}, {key: 'clra_licence', sample_url: ''}, {key: 'overtime', sample_url: sample('overtime')}],
    rejected, remarks: ['Round ' + round + ' of 3.', round === 1 ? '8 of 10 documents submitted; 2 remaining: ESI challan receipt; CLRA licence.' : '9 of 10 documents submitted; 1 remaining: CLRA licence.'],
    status: {required: 10, max_rounds: 3, limits: {format: 3}, non_compliance_reasons: [],
      reconciliation: {ghost_employees: ['E05 Ghost Worker'], left_out_employees: ['E04 Devi Shah'], checks: [{id: 'attendance_wage', status: 'mismatch'}]},
      figures: {checks: [{id: 'pf_ecr', label: 'PF deductions: wage register against the ECR', status: 'mismatch', detail: 'wage register 5800.00, ECR 4700.00'}]},
      validation: {ran: true, tier: 'free', checks_run: 4, checks_passed: 4, findings: 0}, ...st}, ...extra};
}

async function openMySpace(me, routes) {
  const r = await mountAt('/myspace/records', {...me, chat, routes});
  for (let i = 0; i < 40 && !r.w.find('[data-test=dr-counts]').exists(); i++) { await new Promise(res => setTimeout(res, 20)); await settle(); }
  return r;
}

test('an invited vendor sees the review card in MySpace: counts, remaining, rejected with reasons and the prescribed format', async () => {
  const {w, mock} = await openMySpace(GUEST, {
    'GET /docreview/submissions/:id': () => json(200, submission(1)),
    'GET /docreview/submissions/:id/items/:key/sample.xlsx': () => json(200, {}),
  });
  const c = w.find('[data-test=chat-doc-review]');
  expect(c.exists()).toBe(true);
  expect(c.find('[data-test=dr-round]').text()).toBe('Round 1 of 3');
  expect(c.find('[data-test=dr-counts]').text()).toContain('8/10');
  expect(c.find('[data-test=dr-headline]').text()).toBe('8 of 10 documents submitted; 2 remaining: ESI challan receipt; CLRA licence.');
  expect(c.find('[data-test=dr-remaining]').text()).toContain('CLRA licence');
  expect(c.findAll('[data-test=dr-rejected] > ul > li')).toHaveLength(3);
  expect(c.find('[data-test=dr-rej-deductions]').text()).toContain('the form number “Form XX” is not printed');
  expect(c.find('[data-test=dr-recon]').text()).toContain('E05 Ghost Worker');
  expect(c.find('[data-test=dr-fig-pf_ecr]').text()).toContain('5800.00');
  expect(c.find('[data-test=dr-outcome]').text()).toBe('Waiting for documents');
  expect(c.find('[data-test=dr-decide-overtime]').exists()).toBe(false);
  // download the prescribed format through the API
  vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: () => 'blob:x', revokeObjectURL: () => {}}));
  await c.find('[data-test=dr-sample-overtime]').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', `/docreview/submissions/${card.submission_id}/items/overtime/sample.xlsx`)).toHaveLength(1);
});

test('re-upload and send for the next round; the counter moves on', async () => {
  let round = 1;
  const {w, mock} = await openMySpace(GUEST, {
    'GET /docreview/submissions/:id': () => json(200, submission(round)),
    'POST /docreview/submissions/:id/documents': () => json(201, {id: 'drd_1', version: 2}),
    'POST /docreview/submissions/:id/review': () => { round = 3; return json(202, {id: 'drj_1', status: 'queued'}); },
    'GET /docreview/jobs/:id': () => json(200, {id: 'drj_1', status: 'done'}),
  });
  const c = () => w.find('[data-test=chat-doc-review]');
  const input = c().find('input[aria-label="Re-upload Register of wages (Form XVII)"]');
  const file = new File(['synthetic'], 'wages-v2.xlsx', {type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
  Object.defineProperty(input.element, 'files', {value: [file]});
  await input.trigger('change'); await settle();
  const up = apiCalls(mock, 'POST', `/docreview/submissions/${card.submission_id}/documents`);
  expect(up).toHaveLength(1);
  expect(up[0].body.get('label')).toBe('wage_register');
  expect(c().find('[data-test=dr-send]').text()).toBe('Send for review (round 2 of 3)');
  await c().find('[data-test=dr-send]').trigger('click');
  for (let i = 0; i < 20 && !c().find('[data-test=dr-round]').text().includes('3 of 3'); i++) { await new Promise(r => setTimeout(r, 20)); await settle(); }
  expect(c().find('[data-test=dr-round]').text()).toBe('Round 3 of 3');
  expect(c().find('[data-test=dr-outcome]').text()).toBe('With the auditor');
  expect(c().find('[data-test=dr-final]').text()).toContain('after 3 rounds are with a human auditor');
  expect(c().find('[data-test=dr-send]').exists()).toBe(false);
});

test('the auditor accepts or rejects an escalated document from the card; the final outcome shows', async () => {
  let decided = null;
  const {w, mock} = await openMySpace(AUDITOR, {
    'GET /docreview/submissions/:id': () => json(200, submission(3, {can_decide: true})),
    'POST /docreview/submissions/:id/items/:key/decision': ({body}) => { decided = body; return json(200, submission(3, {status: {...submission(3).status, state: 'completed', compliance: 'non_compliant', with_auditor: [], items: [{key: 'overtime', status: 'auditor_rejected'}], non_compliance_reasons: ['CLRA licence: not submitted']}, rejected: []})); },
  });
  const c = () => w.find('[data-test=chat-doc-review]');
  expect(c().find('[data-test=dr-decide-overtime]').exists()).toBe(true);
  await c().find('input[aria-label="Note for Register of overtime (Form XXIII)"]').setValue('Not the prescribed Form XXIII');
  await btn(c(), 'Reject').trigger('click'); await settle();
  expect(decided).toEqual({decision: 'reject', note: 'Not the prescribed Form XXIII'});
  expect(apiCalls(mock, 'POST', `/docreview/submissions/${card.submission_id}/items/overtime/decision`)).toHaveLength(1);
  expect(c().find('[data-test=dr-outcome]').text()).toBe('Non-compliant');
  expect(c().find('[data-test=dr-final]').text()).toContain('CLRA licence: not submitted');
});

test('a review the user may not open says so, with retry; "my document reviews" is understood', async () => {
  const {w} = await openMySpace(GUEST, {'GET /docreview/submissions/:id': () => json(404, {error: 'not found', code: 'not_found'})});
  for (let i = 0; i < 20 && !w.find('[data-test=chat-doc-review] [role=alert]').exists(); i++) { await new Promise(r => setTimeout(r, 20)); await settle(); }
  expect(w.find('[data-test=chat-doc-review] [role=alert]').text()).toContain('not a participant');
  expect(parse('show my document reviews').intent).toBe('doc_reviews');
  expect(parse('how do I resubmit in the prescribed format').intent).toBe('doc_reviews');
});

// ---- DR-01: opening a review by hand ----
const ADMIN_DR = {me: {role: 'company_admin', role_label: 'Company administrator', workspace: 'company', capabilities: ['workspace.read', 'docreview.respond', 'docreview.read', 'docreview.open', 'docreview.audit'], location_ids: []}};
const templates = {templates: [
  {id: 'contractor_monthly', label: "Contractor's monthly documents (CLRA)", description: 'Registers, files and challans.', items: [
    {key: 'wage_register', label: 'Register of wages (Form XVII)', kind: 'table', format: 'Form XVII · Register of wages · Central'},
    {key: 'pf_ecr', label: 'PF ECR 2.0 file', kind: 'ecr'},
    {key: 'clra_licence', label: 'CLRA licence', kind: 'proof'}]},
  {id: 'vendor_onboarding', label: 'Vendor onboarding', description: 'Registrations.', items: [{key: 'pf_registration', label: 'EPFO establishment code allotment', kind: 'proof'}]}]};

async function openPage(me, routes) {
  const r = await mountAt('/records/workspace/document-reviews', {...me, routes});
  for (let i = 0; i < 40 && !r.w.find('#r-main h1').exists(); i++) { await new Promise(res => setTimeout(res, 20)); await settle(); }
  await settle();
  return r;
}

test('DR-01: an administrator opens a review from a template, chooses the documents and invites the vendor', async () => {
  const created = [];
  const {w, mock} = await openPage(ADMIN_DR, {
    'GET /docreview/submissions': () => json(200, {submissions: created.map(s => ({id: s.id, title: s.title, module: 'records', period: '2026-09', round: 0, max_rounds: 3, submitted: 0, required: 2, compliance: 'pending', updated_at: '2026-10-20T10:00:00Z'})), total: created.length}),
    'GET /docreview/templates': () => json(200, templates),
    'POST /docreview/submissions': ({body}) => { const s = {id: 'drs_000000000000000000000002', title: "Contractor's monthly documents (CLRA) · " + body.period, checklist: body.items, participants_invited: body.participants}; created.push(s); return json(201, s); },
  });
  expect(w.find('h1').text()).toBe('Document reviews');
  expect(w.find('[data-test=dr-empty]').exists()).toBe(true);
  expect(w.find('[data-test=dr-open]').text()).toContain('Register of wages (Form XVII)');
  await w.find('input[type=checkbox][value=clra_licence]').setValue(false);
  await w.find('input[aria-label="Vendor name"]').setValue('Synthetic vendor');
  await w.find('input[aria-label="Vendor email"]').setValue('vendor@example.com');
  await w.find('input[aria-label="Initial password"]').setValue('correct horse battery');
  await w.find('form').trigger('submit'); await settle();
  const post = apiCalls(mock, 'POST', '/docreview/submissions');
  expect(post).toHaveLength(1);
  const body = JSON.parse(post[0].body);
  expect(body.template_id).toBe('contractor_monthly');
  expect(body.items).toEqual(['wage_register', 'pf_ecr']);
  expect(body.participants).toEqual([{email: 'vendor@example.com', name: 'Synthetic vendor', initial_password: 'correct horse battery'}]);
  expect(w.find('[data-test=dr-opened]').text()).toContain('2 documents');
  expect(w.find('[data-test=dr-table]').text()).toContain('Waiting for documents');
});

test('DR-01: a reader sees the reviews but no form to open one', async () => {
  const READER = {me: {...ADMIN_DR.me, role: 'auditor', capabilities: ['workspace.read', 'docreview.respond', 'docreview.read']}};
  const {w, mock} = await openPage(READER, {'GET /docreview/submissions': () => json(200, {submissions: [], total: 0})});
  expect(w.find('h1').text()).toBe('Document reviews');
  expect(w.find('[data-test=dr-open]').exists()).toBe(false);
  expect(apiCalls(mock, 'GET', '/docreview/templates')).toHaveLength(0);
});
