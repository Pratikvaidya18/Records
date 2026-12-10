// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Owner-sitemap screens of phase 2 workstream H: scope, evidence and records,
// insights and tasks, against the in-memory API mock (synthetic data only).
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';

const json = (status, body, headers = {}) => ({status, body, headers});
beforeEach(() => { URL.createObjectURL = vi.fn(() => 'blob:mock'); URL.revokeObjectURL = vi.fn(); });
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const why = {act_rule: 'Karnataka Shops & Establishments Act — Rule 24', triggers: ['location state Karnataka', 'establishment type shop/commercial'], variant: 'Form T (pre_code, Karnataka format)', regime_basis: 'Old law: wage period ends on or before 20-11-2025', regime: 'pre_code', sources: ['REGISTER_MASTER row 900 (owner_supplied_unverified)']};
function item(id, extra = {}) {
  return {id, key: 'loc-blr|owner|' + id, obligation_key: 'owner|' + id, location_id: 'loc-blr', location_name: 'Bengaluru HQ office', state: 'Karnataka', item_type: 'register',
    act: 'Karnataka Shops & Establishments Act', act_code: 'se', name: 'Muster Roll cum Register of Wages', form_id: 'Form T', format_id: 'se-karnataka-form-t', state_scope: 'Karnataka',
    frequency: 'Monthly', appropriate_government: 'State', maintained_by: 'Employer', sla_days: 7, retention: '3 years', labour_code_ready: 'Y', auto_generation: 'Y',
    template_status: 'mapped', data_domains: ['Employee', 'Earnings'], status: 'applicable', source: 'owner_library', source_row: 900, why, ...extra};
}
const version = {id: 'scv-1', version: 2, period: '2025-10', library_release: 'owner-rr-2026-10-19', generated_at: '2026-10-19T08:00:00Z', generated_by: 'Priya Rao', item_count: 3};
const items = [item('obl-t'), item('obl-lic', {item_type: 'record', name: 'Shops & Establishments registration certificate', form_id: '', format_id: '', act_code: 'se', auto_generation: 'N', template_status: 'not_found'}),
  item('obl-ismw', {name: 'Displacement Allowance Register', act: 'ISMW Act, 1979', act_code: 'ismw', status: 'insufficient_evidence', format_id: ''})];
const matrix = () => ({version, items: items.map(i => ({item: i, effective_status: i.status, override: null, open_requests: 0})), counts: {applicable: 2, insufficient_evidence: 1, 'type:record': 1}});
const dataReq = {item_id: 'obl-t', name: 'Muster Roll cum Register of Wages', domains: ['Employee', 'Earnings'], mandatory_count: 2, format_id: 'se-karnataka-form-t',
  fields: [{domain: 'Employee', field: 'emp_code', mandatory: true, type: 'VARCHAR(50)', description: 'Employee unique identifier', registers: 'ALL'}, {domain: 'Earnings', field: 'basic', mandatory: true, type: 'DECIMAL', description: 'Basic wage', registers: 'Wage registers'}, {domain: 'Employee', field: 'pan_no', mandatory: false, type: 'VARCHAR', description: 'PAN', registers: '-'}],
  register_bindings: [{column: 'Name of employee', number: '2', binding: 'emp.name'}], source: 'INPUT_SCHEMA'};
const scopeRoutes = (extra = {}) => ({
  'GET /scope/matrix': () => json(200, matrix()),
  'GET /scope/items/:id/why': ({params}) => json(200, {item_id: params.id, name: 'Muster Roll cum Register of Wages', location_name: 'Bengaluru HQ office', status: 'applicable', why, facts: {headcount: 8, headcount_source: 'location record', establishment_types: ['shop'], scenarios: ['women_employees']}, period: '2025-10', regime: 'pre_code'}),
  'GET /scope/items/:id/data-required': () => json(200, dataReq),
  ...extra,
});
const input = (w, label) => w.find(`[aria-label="${label}"]`);
// Owner-sitemap pages are code-split (dynamic import), so the shell renders
// before the page module resolves: wait until the page heading is in the DOM.
async function open(path, opts) {
  const r = await mountAt(path, opts);
  for (let i = 0; i < 40 && !r.w.find('#r-main h1, #r-main [data-unavailable]').exists(); i++) { await new Promise(res => setTimeout(res, 25)); await settle(); }
  return r;
}
async function pickFile(w, label, name = 'proof.pdf') {
  const el = input(w, label);
  Object.defineProperty(el.element, 'files', {value: [new File(['%PDF-1.4'], name, {type: 'application/pdf'})], configurable: true});
  await el.trigger('change');
}

test('CL-SCOPE-01 scope builder: inputs summary, generate a version for the chosen period', async () => {
  let posted = null;
  const routes = {
    'GET /scope/inputs': () => json(200, {locations: [{id: 'loc-blr', name: 'Bengaluru HQ office', state: 'Karnataka', establishment_types: ['shop']}], facts: {'loc-blr': {headcount: 8, headcount_source: 'location record', scenarios: ['women_employees'], registrations: ['se']}},
      dataset_id: 'ds-demo', default_period: '2026-10', regime_now: 'labour_code', library: {release: 'owner-rr-2026-10-19', registers: 1519, source: {file: 'Registers Returns Engine Complete Repository.xlsx', status: 'owner_supplied_unverified', sha256: '09e50cb972ca7b17'}}}),
    'GET /scope/versions': () => json(200, {items: posted ? [version] : []}),
    'POST /scope/versions': ({body}) => { posted = body; return json(201, {version, counts: {applicable: 40, insufficient_evidence: 3}, items: []}); },
  };
  const {w, mock} = await open('/records/workspace/scope/build', {routes});
  expect(w.find('h1').text()).toBe('Scope builder');
  expect(w.text()).toContain('women_employees');
  expect(w.text()).toContain('Scope recomputation applies to the next period');
  await input(w, 'Effective period').setValue('2025-10');
  await btn(w, 'Generate scope now').trigger('click'); await settle();
  expect(posted.period).toBe('2025-10');
  expect(apiCalls(mock, 'POST', '/scope/versions')[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(w.text()).toContain('Scope version 2 generated: 3 obligations (40 applicable, 3 need facts)');
  w.unmount();
});

test('CL-SCOPE-02 scope matrix with DRW-WHY-01 and DRW-REQ-01 drawers and a hold override', async () => {
  let saved = null;
  const routes = scopeRoutes({'POST /scope/overrides': ({body}) => { saved = body; return json(201, {id: 'sov-1', action: body.action, name: 'Muster Roll — Bengaluru HQ office'}); }});
  const {w} = await open('/records/workspace/scope/matrix', {routes});
  expect(w.find('h1').text()).toBe('Scope matrix');
  expect(w.find('[data-test=matrix-count]').text()).toBe('3 of 3 obligations');
  await w.find('[aria-label="Why applicable: Muster Roll cum Register of Wages at Bengaluru HQ office"]').trigger('click'); await settle();
  expect(w.find('[data-test=why]').text()).toContain('Old law: wage period ends on or before 20-11-2025');
  expect(w.text()).toContain('establishment type shop/commercial');
  await btn(w, 'Close').trigger('click'); await settle();
  await w.find('[aria-label="Data required: Muster Roll cum Register of Wages at Bengaluru HQ office"]').trigger('click'); await settle();
  expect(w.text()).toContain('emp_code');
  expect(w.text()).not.toContain('pan_no');
  expect(w.text()).toContain('emp.name');
  await btn(w, 'Close').trigger('click'); await settle();
  await w.find('[aria-label="Hold or exclude: Muster Roll cum Register of Wages at Bengaluru HQ office"]').trigger('click'); await settle();
  expect(btn(w, 'Confirm hold').attributes('disabled')).toBeDefined();
  await input(w, 'Reason').setValue('under_dispute');
  await input(w, 'Notes').setValue('Awaiting the inspector');
  await btn(w, 'Confirm hold').trigger('click'); await settle();
  expect(saved).toMatchObject({item_id: 'obl-t', action: 'hold', reason: 'under_dispute', evidence_id: ''});
  expect(w.text()).toContain('Held: Muster Roll');
  w.unmount();
});

test('CL-SCOPE-04 exclude needs evidence: the file is uploaded first and bound to the override', async () => {
  let saved = null;
  const routes = scopeRoutes({'POST /evidence': () => json(201, {id: 'evd-9', version: 1}), 'POST /scope/overrides': ({body}) => { saved = body; return json(201, {id: 'sov-2', action: 'exclude', name: 'x'}); }});
  const {w, mock} = await open('/records/workspace/scope/matrix', {routes});
  await w.find('[aria-label="Hold or exclude: Muster Roll cum Register of Wages at Bengaluru HQ office"]').trigger('click'); await settle();
  await w.find('input[type=radio][value=exclude]').setValue(true);
  await input(w, 'Reason').setValue('exempt');
  await input(w, 'Notes').setValue('Exemption order (synthetic)');
  expect(btn(w, 'Confirm exclude').attributes('disabled')).toBeDefined();
  await pickFile(w, 'Evidence file');
  await btn(w, 'Confirm exclude').trigger('click'); await settle();
  expect(apiCalls(mock, 'POST', '/evidence')).toHaveLength(1);
  expect(saved).toMatchObject({action: 'exclude', reason: 'exempt', evidence_id: 'evd-9'});
  w.unmount();
});

test('CL-SCOPE-03 obligation detail: metadata, why, and create a task linked to the obligation', async () => {
  let task = null;
  const routes = scopeRoutes({
    'GET /scope/items/:id': ({params}) => json(200, {item: item(params.id), version, overrides: [], requests: [], evidence: [], tasks: [], other_locations: [{id: 'obl-x', location_name: 'Pune plant', status: 'not_applicable'}], data_required: dataReq}),
    'POST /tasks': ({body}) => { task = body; return json(201, {task: {id: 'tsk-1', title: body.title}}); },
  });
  const {w} = await open('/records/workspace/scope/obligations/obl-t', {routes});
  expect(w.find('h1').text()).toBe('Muster Roll cum Register of Wages');
  expect(w.text()).toContain('owner_library row 900');
  expect(w.text()).toContain('Pune plant');
  await btn(w, 'Create task').trigger('click'); await settle();
  expect(task.link).toEqual({type: 'scope_item', id: 'obl-t', label: 'Muster Roll cum Register of Wages'});
  expect(w.text()).toContain('Task created');
  w.unmount();
});

test('CL-SCOPE-04 overrides list keeps history and revokes with a note', async () => {
  let note = null;
  const o = {id: 'sov-1', name: 'Form T — Bengaluru HQ office', action: 'exclude', reason: 'exempt', notes: 'Order 12', evidence_id: 'evd-1', status: 'active', created_at: '2026-10-19T08:00:00Z'};
  const routes = {'GET /scope/overrides': () => json(200, {items: [o], reasons: {exempt: 'Exempt (exemption order or notification)'}}), 'POST /scope/overrides/:id/revoke': ({body}) => { note = body.note; return json(200, {...o, status: 'revoked'}); }};
  const {w} = await open('/records/workspace/scope/overrides', {routes});
  expect(w.text()).toContain('Exempt (exemption order or notification)');
  await w.find('[aria-label="Revoke override Form T — Bengaluru HQ office"]').trigger('click'); await settle();
  await input(w, 'Why is it revoked').setValue('Exemption lapsed');
  await btn(w, 'Revoke override').trigger('click'); await settle();
  expect(note).toBe('Exemption lapsed');
  w.unmount();
});

test('CL-SCOPE-05 change requests: timeline, and a reviewer records a decision', async () => {
  let decision = null;
  const c = {id: 'scr-1', name: 'Form T — Bengaluru HQ office', kind: 'should_not_apply', message: 'Closed in September', status: 'open', created_by: 'u9', history: [{at: '2026-10-19T08:00:00Z', by_name: 'Asha', action: 'opened', note: 'Closed in September'}]};
  const routes = {'GET /scope/requests': () => json(200, {items: [c], kinds: {should_not_apply: 'Should not apply to this location'}, can_review: true}),
    'POST /scope/requests/:id/decision': ({body}) => { decision = body; return json(200, {...c, status: body.status}); }};
  const {w} = await open('/records/workspace/scope/requests', {routes});
  expect(w.text()).toContain('Should not apply to this location — Closed in September');
  await btn(w, 'Review').trigger('click'); await settle();
  await input(w, 'Decision note').setValue('Site closure confirmed');
  await btn(w, 'Record decision').trigger('click'); await settle();
  expect(decision).toEqual({status: 'accepted', note: 'Site closure confirmed'});
  w.unmount();
});

test('CL-RUN-03 applicability config: rows needing facts block finalising until decided', async () => {
  let body = null;
  const row = (id, status) => ({item_id: id, location_id: 'loc-blr', location_name: 'Bengaluru HQ office', register_key: 'owner|' + id, state_scope: 'Karnataka', applicable_act: 'S&E', act_code: 'se', register_name: 'Register ' + id, form_id: 'Form T', frequency: 'Monthly', template_status: 'HIGH', auto_generation_pro: 'Y', data_domains_required: ['Employee'], status, format_id: 'fmt-' + id});
  const routes = {'GET /scope/applicability': () => json(200, {version, rows: [row('a', 'applicable'), row('b', 'insufficient_evidence')], reasons: {exempt: 'Exempt', other: 'Other'}}),
    'POST /scope/applicability': ({body: b}) => { body = b; return json(201, {location_ids: [], format_ids: ['fmt-a', 'fmt-b'], counts: {included: 2, excluded: 0, overridden: 0}}); }};
  const {w} = await open('/records/workspace/applicability-config', {routes});
  expect(w.find('h1').text()).toBe('Applicability config');
  expect(btn(w, 'Finalize applicability').attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('1 need a decision');
  await input(w, 'Include Register b at Bengaluru HQ office').setValue(true); await settle();
  expect(btn(w, 'Finalize applicability').attributes('disabled')).toBeUndefined();
  await btn(w, 'Finalize applicability').trigger('click'); await settle();
  expect(body).toMatchObject({scope_version_id: 'scv-1', include: ['b'], exclude: []});
  expect(w.text()).toContain('2 library formats to generate');
  w.unmount();
});

test('CL-EVD-01 evidence vault: upload → dataset → bundle → items with hashes', async () => {
  const routes = {'GET /evidence/vault': () => json(200, {note: 'Hashes are SHA-256 of the stored bytes.', evidence: [{id: 'evd-1', file_name: 'licence.pdf', kind: 'pdf', size: 2048, subject_type: 'record', version: 2, superseded: false, scan_result: 'clean: type pdf verified, no active content', sha256: 'abcdef0123456789', uploaded_at: '2026-10-19T08:00:00Z', uploaded_by: 'Priya'}],
    uploads: [{dataset_id: 'ds-1', name: 'Hyderabad Sep 2026', origin: 'upload', source_hash: 'sha256:1234567890abcdef', parse_status: 'parsed', periods: ['2026-09'], employee_count: 3, created_at: '2026-10-19T08:00:00Z', mapping_version: 'Records input template (fixed columns, no mapping)',
      bundles: [{bundle_id: 'b-8', status: 'done', period_from: '2026-09', period_to: '2026-09', zip_sha256: 'feedfacecafebeef', items: [{n: 1, form_code: 'Form T', title: 'Muster roll', location_name: 'Hyderabad', period: '2026-09', status: 'done', pdf_sha256: '0011223344556677'}]}]}]})};
  const {w} = await open('/records/workspace/evidence', {routes});
  expect(w.find('h1').text()).toBe('Evidence vault');
  expect(w.text()).toContain('sha256:1234567890abcdef');
  expect(w.text()).toContain('Records input template (fixed columns, no mapping)');
  expect(w.text()).toContain('001122334455…');
  expect(w.text()).toContain('clean: type pdf verified');
  w.unmount();
});

const recordRows = () => ({version, counts: {missing: 1, uploaded: 1}, items: [
  {item: items[1], evidence_status: 'missing', versions: 0, effective_status: 'applicable'},
  {item: item('obl-disp', {item_type: 'record', name: 'Display proof — Notice under section 50(2)'}), evidence_status: 'uploaded', versions: 2, effective_status: 'applicable', latest: {id: 'evd-2', version: 2, uploaded_at: '2026-10-18T08:00:00Z'}}]});

test('CL-REC-01 records workspace: evidence status and the binder ZIP', async () => {
  const routes = {'GET /records': () => json(200, recordRows()), 'GET /records/binder.zip': () => json(200, 'PK', {'x-content-sha256': 'abc'})};
  const {w, mock} = await open('/records/workspace/maintain-records', {routes});
  expect(w.find('h1').text()).toBe('Records workspace');
  expect(w.text()).toContain('Shops & Establishments registration certificate');
  expect(w.find('[data-status=missing]').exists()).toBe(true);
  expect(w.find('[aria-label="Upload or replace evidence: Shops & Establishments registration certificate at Bengaluru HQ office"]').attributes('href')).toBe('/records/workspace/maintain-records/upload?item=obl-lic');
  await btn(w, 'Download records binder (ZIP)').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/records/binder.zip')).toHaveLength(1);
  w.unmount();
});

test('CL-REC-02 upload evidence: versioned upload, and a refused file shows the reason', async () => {
  let n = 0;
  const routes = {'GET /records': () => json(200, recordRows()),
    'GET /scope/items/:id': ({params}) => json(200, {item: item(params.id, {item_type: 'record'}), evidence: [], overrides: [], requests: [], tasks: [], other_locations: [], data_required: dataReq}),
    'POST /evidence': () => (++n === 1 ? json(422, {error: 'macros, embedded objects or external links are not accepted (word/vbaProject.bin)', code: 'rejected_file'}) : json(201, {id: 'evd-3', version: 3, sha256: 'aaaabbbbccccdddd', scan_result: 'clean: type pdf verified, no active content'}))};
  const {w} = await open('/records/workspace/maintain-records/upload?item=obl-lic', {routes});
  expect(w.find('h1').text()).toBe('Upload or replace evidence');
  expect(btn(w, 'Upload').attributes('disabled')).toBeDefined();
  await pickFile(w, 'Evidence file', 'policy.docx');
  await w.find('form[aria-label="Upload evidence"]').trigger('submit'); await settle();
  expect(w.text()).toContain('Upload refused.');
  expect(w.text()).toContain('word/vbaProject.bin');
  await pickFile(w, 'Evidence file', 'licence.pdf');
  await w.find('form[aria-label="Upload evidence"]').trigger('submit'); await settle();
  expect(w.text()).toContain('Stored as version 3');
  w.unmount();
});

test('CL-REC-03 records binder: choose locations and download', async () => {
  const routes = {'GET /records': () => json(200, recordRows()), 'GET /records/binder.zip': () => json(200, 'PK', {'x-content-sha256': 'abcdef1234567890'})};
  const {w, mock} = await open('/records/workspace/maintain-records/binder', {routes});
  expect(w.text()).toContain('2 records, 1 with evidence');
  await w.find('input[type=checkbox][value=loc-blr]').setValue(true);
  await btn(w, 'Download records binder (ZIP)').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/records/binder.zip')[0].url).toBe('/api/v2/records/binder.zip?location_ids=loc-blr');
  expect(w.text()).toContain('Binder downloaded');
  w.unmount();
});

test('CL-REP-02 register viewer: binder tree by period, location and Act; opens the PDF', async () => {
  const tree = {periods: [{period: '2026-09', locations: [{location_id: 'loc-blr', location_name: 'Bengaluru HQ office', generated: 1, blocked: 1, acts: [{act_code: 'se', registers: [
    {bundle_id: 'b-8', n: 1, format_id: 'se-karnataka-form-t', form_code: 'Form T', title: 'Muster roll', status: 'generated', pages: 2, missing_count: 1, missing_by_binding: {'emp.uan': 1}, pdf_sha256: 'aa11', pack_version: 2, locked: true, frequency: 'Monthly', data_domains: ['Employee']},
    {bundle_id: 'b-8', format_id: 'se-x', form_code: 'Form X', title: 'Leave', status: 'skipped', reason: 'excluded_by_scope_override: Order', pack_version: 2}]}]}]}]};
  const routes = {'GET /binder/tree': () => json(200, tree), 'GET /bundles/:id/items/:file': () => json(200, '%PDF')};
  const {w, mock} = await open('/records/workspace/register-viewer', {routes});
  expect(w.find('h1').text()).toBe('Register viewer');
  expect(w.text()).toContain('Locked');
  await w.find('[aria-label="Open Form T Muster roll, Bengaluru HQ office, 2026-09"]').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/bundles/b-8/items/1.pdf')).toHaveLength(1);
  expect(w.find('iframe').attributes('src')).toBe('blob:mock');
  expect(w.text()).toContain('emp.uan: 1');
  await w.find('[aria-label="Open Form X Leave, Bengaluru HQ office, 2026-09"]').trigger('click'); await settle();
  expect(w.text()).toContain('excluded_by_scope_override');
  w.unmount();
});

test('CL-REP-04 binder export centre: registers + returns + records for a scope', async () => {
  const routes = {'GET /binder/export.zip': () => json(200, 'PK', {'x-records-files': '12', 'x-content-sha256': 'abcdef123456'})};
  const {w, mock} = await open('/records/workspace/binder-export', {routes});
  await input(w, 'From month').setValue('2026-08');
  await input(w, 'To month').setValue('2026-09');
  await w.find('form[aria-label="Download centre"]').trigger('submit'); await settle();
  const url = apiCalls(mock, 'GET', '/binder/export.zip')[0].url;
  expect(url).toContain('period_from=2026-08');
  expect(url).toContain('include=registers%2Creturns%2Crecords');
  expect(w.text()).toContain('Binder downloaded: 12 files');
  w.unmount();
});

test('CL-REP-01 repository: lock a generated pack as final; a locked version shows as locked', async () => {
  let lock = null;
  const bundles = [{id: 'b-8', status: 'done', done: 3, total: 3, request: {period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-12T00:00:00Z'}];
  let packs = [{bundle_id: 'b-8', version: 1, versions: 1, status: 'generated', lock: null}];
  const routes = {'GET /packs': () => json(200, {items: packs}), 'POST /bundles/:id/lock': ({body}) => { lock = body; packs = [{...packs[0], status: 'locked', lock: {locked_at: '2026-10-19T09:00:00Z', locked_name: 'Priya', comment: body.comment}}]; return json(201, {}); }};
  const {w} = await open('/records/workspace/repository', {bundles, bundleSteps: [['done', 3]], routes});
  await w.find('[aria-label="Lock pack as final b-8"]').trigger('click'); await settle();
  expect(w.text()).toContain('Any changes will create a new version.');
  expect(btn(w, 'Lock pack').attributes('disabled')).toBeDefined();
  await w.find('.h-drawer input[type=checkbox]').setValue(true);
  await input(w, 'Lock comment').setValue('Final for September');
  await btn(w, 'Lock pack').trigger('click'); await settle();
  expect(lock).toEqual({confirm: true, comment: 'Final for September'});
  expect(w.find('.h-lock .r-badge').text()).toBe('Locked');
  w.unmount();
});

const snapshot = {snapshot: {id: 'scs-1', period: '2026-09', tier: 'free', config_version: 0, checks_run: 40, checks_passed: 37, locked_by_tier: {premium: 4}, unchecked: [], computed_at: '2026-10-19T08:00:00Z', computed_by: 'Priya',
  company: {entity_type: 'company', entity_id: 'org-1', entity_name: 'Rao Textiles', score: 40, raw: 78, open_critical: 1, open_high: 2, open_medium: 0, open_low: 0, capped_by: 'stop_run',
    components: [{label: 'Open critical findings', kind: 'findings', count: 1, each: 10, points: 10}, {label: 'Open high findings', kind: 'findings', count: 2, each: 5, points: 10}, {label: 'Overdue returns', kind: 'overdue_returns', count: 1, each: 3, points: 3}, {label: 'Capped at 40: a stop-run (blocking) finding is unresolved', kind: 'cap', points: 38}]},
  locations: [{entity_type: 'location', entity_id: 'loc-blr', entity_name: 'Bengaluru HQ office', score: 40, open_critical: 1, open_high: 2, components: [{label: 'Open critical findings', points: 10}]}],
  acts: [{entity_type: 'act', entity_id: 'wages', entity_name: 'WAGES', score: 80, open_critical: 1, open_high: 0, components: []}], domains: [{entity_type: 'domain', entity_id: 'Earnings', entity_name: 'Earnings', score: 70, open_critical: 1, open_high: 2, components: []}],
  findings: [{key: 'fk1', check: 'FREE_GROSS_SUM', severity: 'critical', blocking: true, location_id: 'loc-blr', employee: 'KD013', period: '2026-09', act: 'wages', domain: 'Earnings', rule_group: 'Arithmetic', message: 'Gross does not equal the sum of earnings.', remedy: 'Correct the gross.', rule: 'Payment of Wages Act'}],
  previous: {period: '2026-08', score: 85}, previous_scores: {'location:loc-blr': 85}},
  periods: ['2026-09', '2026-08'], sparkline: [{period: '2026-08', score: 85}, {period: '2026-09', score: 40}], config: {start: 100}};

test('CL-INS-01 compliance score: a critical finding is never hidden; components and a task from a finding', async () => {
  let task = null;
  const routes = {'GET /insights/score': () => json(200, snapshot), 'POST /tasks': ({body}) => { task = body; return json(201, {task: {id: 't1', title: body.title}}); }};
  const {w} = await open('/records/workspace/insights/score', {routes});
  expect(w.find('[data-test=critical-banner]').text()).toContain('1 critical finding(s) open.');
  expect(w.find('[data-test=company-score]').text()).toBe('40/100');
  expect(w.find('[aria-label="Score components"]').text()).toContain('Open high findings (2 × 5)−10');
  expect(w.text()).toContain('Capped at 40');
  expect(w.text()).toContain('-45');
  await btn(w, 'Create task').trigger('click'); await settle();
  expect(task).toMatchObject({severity: 'critical', link: {type: 'finding', id: 'fk1'}, period: '2026-09'});
  w.unmount();
});

test('CL-INS-01 compute the score when none is stored; auditors without insights.read have no access', async () => {
  let stored = false;
  const routes = {'GET /insights/score': () => json(200, stored ? snapshot : {snapshot: null, periods: [], config: {start: 100}}), 'POST /insights/score': () => { stored = true; return json(201, {items: []}); }};
  let {w} = await open('/records/workspace/insights/score', {routes});
  expect(w.text()).toContain('No score yet');
  await btn(w, 'Compute score').trigger('click'); await settle();
  expect(w.find('[data-test=company-score]').exists()).toBe(true);
  w.unmount();
  ({w} = await open('/records/workspace/insights/score', {routes, me: {workspace: 'audit', role: 'auditor', capabilities: ['workspace.read', 'repository.read']}}));
  expect(w.find('[data-unavailable="CL-INS-01"]').text()).toContain('You do not have access to this screen.');
  w.unmount();
});

test('ADM-SCORE-01 score configuration: saved as a new version; critical stays critical', async () => {
  let saved = null;
  const cur = {id: 'default', version: 0, start: 100, deductions: {critical: 10, high: 5, medium: 2, low: 1}, severity_map: {critical: 'critical', error: 'high', warning: 'medium', info: 'low'}, stop_run_cap: 40, critical_cap: 59, overdue_return: 3, overdue_cap: 15, missing_record: 2, missing_cap: 10};
  const routes = {'GET /insights/score/config': () => json(200, {current: cur, versions: [], default: cur}), 'POST /insights/score/config': ({body}) => { saved = body; return json(201, {...body, version: 1}); }};
  const {w} = await open('/records/workspace/settings/score', {routes});
  expect(input(w, 'Score severity for Critical (stop-run)').attributes('disabled')).toBeDefined();
  await input(w, 'Deduction per open high finding').setValue('3');
  await btn(w, 'Save as new version').trigger('click'); await settle();
  expect(saved.deductions.high).toBe(3);
  expect(w.text()).toContain('Saved as version 1');
  w.unmount();
});

test('CL-INS-02 anomalies: warnings with impacted rows, tasks and acknowledgement', async () => {
  let task = null;
  const an = {key: 'ot', label: 'OT hours vs OT wages mismatch', severity: 'medium', what_we_found: '2 employee-months where overtime hours and overtime wages do not go together.', recommended_fix: 'Pay overtime at the statutory rate.', source: 'computed', rule_id: 'H-ANOM-OT-1',
    rows: [{emp_code: 'KD004', employee_name: 'Synthetic Four', location_id: 'loc-pune', location_name: 'Pune plant', period: '2026-09', fields: {ot_hours: '4', ot_wages: ''}, rule_id: 'H-ANOM-OT-1'}]};
  const rep = {id: 'anr-1', dataset_id: 'ds-demo', periods: ['2026-09'], config_version: 0, anomalies: [an], not_checked: ['PF/ESI base: needs the Basic tier'], computed_at: '2026-10-19T08:00:00Z', computed_by: 'Priya'};
  const routes = {'GET /insights/anomalies': () => json(200, {report: rep}), 'POST /tasks': ({body}) => { task = body; return json(201, {task: {id: 't', title: body.title}}); },
    'POST /insights/anomalies/:id/ack': () => json(200, {...rep, anomalies: [{...an, acknowledged: true}]})};
  const {w} = await open('/records/workspace/insights/anomalies', {routes});
  expect(w.text()).toContain('2 employee-months where overtime hours');
  expect(w.text()).toContain('warning');
  expect(w.text()).toContain('Not checked: PF/ESI base');
  await btn(w, 'View impacted rows').trigger('click'); await settle();
  expect(w.find('[aria-label="Impacted rows"]').text()).toContain('KD004');
  await btn(w, 'Close').trigger('click'); await settle();
  await btn(w, 'Create tasks').trigger('click'); await settle();
  expect(task.link).toEqual({type: 'anomaly', id: 'anr-1|ot', label: 'OT hours vs OT wages mismatch'});
  await btn(w, 'Mark as acknowledged').trigger('click'); await settle();
  expect(w.text()).toContain('Acknowledged');
  w.unmount();
});

test('ADM-ANOM-01 anomaly categories: thresholds and severities saved as a version', async () => {
  let saved = null;
  const cur = {id: 'default', version: 0, categories: [{key: 'pay_variance', label: 'Month-over-month pay variance', enabled: true, severity: 'low', threshold: 25, unit: '% change in gross', help: 'Gross pay changed'}]};
  const routes = {'GET /insights/anomalies/config': () => json(200, {current: cur, versions: [], default: cur}), 'POST /insights/anomalies/config': ({body}) => { saved = body; return json(201, {...body, version: 1}); }};
  const {w} = await open('/records/workspace/settings/anomalies', {routes});
  await input(w, 'Threshold of Month-over-month pay variance').setValue('30');
  await btn(w, 'Save as new version').trigger('click'); await settle();
  expect(saved.categories[0].threshold).toBe(30);
  w.unmount();
});

test('CL-INS-03 recommendations: create tasks for all P0 items', async () => {
  let ids = null;
  const rec = (id, priority, task_id = '') => ({id, priority, type: 'Data mapping fix', title: 'Arithmetic at Bengaluru HQ office (2026-09) ' + id, detail: '1 finding', rule_ids: ['FREE_GROSS_SUM'], locations: ['Bengaluru HQ office'], suggested_owner_role: 'Payroll', suggested_due_date: '2026-10-21', task_id});
  const routes = {'GET /insights/recommendations': () => json(200, {items: [rec('r1', 'P0'), rec('r2', 'P0', 't9'), rec('r3', 'P2')], counts: {P0: 2, P2: 1}, note: 'Derived'}),
    'POST /insights/recommendations/tasks': ({body}) => { ids = body.ids; return json(201, {created: [{}], skipped: []}); }};
  const {w} = await open('/records/workspace/insights/recommendations', {routes});
  expect(w.text()).toContain('Open task');
  await btn(w, 'Create tasks for all P0 items').trigger('click'); await settle();
  expect(ids).toEqual(['r1']);
  expect(w.text()).toContain('1 task(s) created');
  w.unmount();
});

test('CL-INS-04 trends: month over month from stored snapshots and hotspots', async () => {
  const routes = {'GET /insights/trends': () => json(200, {note: 'Only stored score snapshots are shown.', series: [{period: '2026-08', company: 85, critical: 0, high: 1, locations: {'Pune plant': 90}}, {period: '2026-09', company: 40, delta: -45, critical: 1, high: 2, locations: {'Pune plant': 60}}],
    hotspots: [{location_id: 'loc-pune', location_name: 'Pune plant', latest: 60, periods_below_75: 1, open_critical: 1, open_high: 3}]})};
  const {w} = await open('/records/workspace/insights/trends', {routes});
  expect(w.find('[aria-label="Scores by month"]').text()).toContain('-45');
  expect(w.find('[aria-label="Risk hotspots"]').text()).toContain('Pune plant');
  expect(w.find('svg[role=img]').attributes('aria-label')).toBe('Score trend: 2026-08 85, 2026-09 40');
  w.unmount();
});

const taskObj = (extra = {}) => ({id: 'tsk-1', title: 'Fix gross for KD013', type: 'audit_fix', severity: 'critical', status: 'new', owner_id: 'u1', owner_name: 'Priya Rao', due_date: '2026-10-20', sla_days: 2, escalation_level: 1,
  link: {type: 'finding', id: 'fk1', label: 'FREE_GROSS_SUM KD013'}, checklist: ['Correct the gross'], comments: [], attachments: [], history: [{at: '2026-10-19T08:00:00Z', by_name: 'Priya Rao', action: 'created'}], ...extra});

test('CL-TASK-01 tasks home: my tasks, overdue badge and a new task', async () => {
  let created = null;
  const routes = {'GET /tasks': () => json(200, {items: [{task: taskObj(), overdue: true, days_overdue: 2}], counts: {mine: 1, overdue: 1, all: 1}, types: {audit_fix: 'Audit fix', other: 'Other'}, members: [{id: 'u1', name: 'Priya Rao'}]}),
    'POST /tasks': ({body}) => { created = body; return json(201, {task: {id: 'tsk-2', title: body.title}}); }};
  const {w, mock} = await open('/records/workspace/tasks', {routes});
  expect(apiCalls(mock, 'GET', '/tasks')[0].url).toBe('/api/v2/tasks?view=mine');
  expect(w.text()).toContain('2d overdue');
  expect(w.text()).toContain('finding: FREE_GROSS_SUM KD013');
  await btn(w, 'New task').trigger('click'); await settle();
  await input(w, 'Title').setValue('Upload attendance for Pune');
  await btn(w, 'Create task').trigger('click'); await settle();
  expect(created).toMatchObject({title: 'Upload attendance for Pune', severity: 'medium'});
  w.unmount();
});

test('CL-TASK-02 task detail: comment, attachment and close rules', async () => {
  let comment = null, attached = null;
  const routes = {'GET /tasks/:id': () => json(200, {task: taskObj(), overdue: true, days_overdue: 2, attachments: [], can_close: false, members: []}),
    'POST /tasks/:id/comments': ({body}) => { comment = body.text; return json(201, {}); }, 'POST /evidence': () => json(201, {id: 'evd-5'}),
    'POST /tasks/:id/attachments': ({body}) => { attached = body.evidence_id; return json(200, {}); }};
  const {w} = await open('/records/workspace/tasks/tsk-1', {routes});
  expect(w.find('h1').text()).toBe('Fix gross for KD013');
  expect(w.text()).toContain('Only owner or admin can close this task.');
  expect(w.find('option[value=done]').attributes('disabled')).toBeDefined();
  await input(w, 'Comment').setValue('Corrected in the source');
  await btn(w, 'Add comment').trigger('click'); await settle();
  expect(comment).toBe('Corrected in the source');
  await pickFile(w, 'Attachment file');
  await btn(w, 'Attach').trigger('click'); await settle();
  expect(attached).toBe('evd-5');
  w.unmount();
});

test('CL-TASK-03 SLA and escalations: policy, attention list and in-app chasers', async () => {
  let read = 0;
  const routes = {
    'GET /tasks/sla': () => json(200, {policy: {days_by_severity: {critical: 2, high: 5, medium: 10, low: 20}, due_soon_days: 1, escalate_after_days_overdue: 3}, attention: [{task: taskObj({escalation_level: 2}), overdue: true, days_overdue: 3}], chasers: [{id: 'c1', day: '2026-10-22', level: 2, kind: 'escalated', message: 'Escalated: Fix gross'}], note: 'Chasers are in-app only: no email or SMS is sent.'}),
    'GET /tasks/chasers': () => json(200, {items: [{id: 'c2', task_id: 'tsk-1', at: '2026-10-22T09:00:00Z', message: 'Overdue by 3 day(s): Fix gross'}], unread: 1}),
    'POST /tasks/sla/run': () => json(200, {sent: {overdue: 1}}), 'POST /tasks/chasers/:id/read': () => { read++; return json(200, {ok: true}); },
  };
  const {w} = await open('/records/workspace/tasks/sla', {routes});
  expect(w.find('h1').text()).toBe('SLA and escalations');
  expect(w.text()).toContain('no email or SMS is sent');
  expect(w.text()).toContain('Escalated to administrators');
  await btn(w, 'Send due chasers now').trigger('click'); await settle();
  expect(w.text()).toContain('Chasers sent: 1 overdue');
  await btn(w, 'Mark read').trigger('click'); await settle();
  expect(read).toBe(1);
  w.unmount();
});

test('owner sitemap screens appear in the workspace menu groups and are live', async () => {
  const {w} = await open('/records/workspace/scope/matrix', {routes: scopeRoutes()});
  const nav = id => w.find(`.r-nav-item[data-nav="${id}"]`);
  expect(nav('CL-SCOPE-02').classes()).toContain('active');
  for (const id of ['CL-SCOPE-01', 'CL-EVD-01', 'CL-REP-02', 'CL-INS-01', 'CL-TASK-01', 'ADM-SCORE-01']) {
    expect(nav(id).exists()).toBe(true);
    expect(nav(id).find('.r-nav-tag').exists()).toBe(false);
  }
  w.unmount();
});
