// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Returns queue and packs, and the derived/direct path choice in RET02. Mock API only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {rdSortKey} from '../src/v2/managed.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const ok = body => ({status: 200, body});
const me = {capabilities: ['return.read', 'return.write', 'output.create', 'output.read', 'workspace.read', 'location.read'], workspace: 'company', role: 'company_admin'};
const row = (id, over) => ({id, obligation: 'EPF ECR ' + id, location_id: 'loc-1', location_name: 'Pune plant', period: '2026-08', act_code: 'pf', authority: 'EPFO',
  due_date: '2026-09-15', days_to_due: 10, status: 'Not started', filed: false, penalty: 'Damages 5–25% a year', readiness: 'ready', readiness_detail: '', mode: 'online',
  portal: {name: 'EPFO unified portal', url: 'https://unifiedportal-emp.epfindia.gov.in/epfo/'}, paths: ['derived', 'direct'], ...over});

test('urgency key: overdue first, then by due date, filed last', () => {
  const rows = [row('a', {days_to_due: 5}), row('b', {days_to_due: -2}), row('c', {days_to_due: -30, filed: true}), row('d', {days_to_due: -9})];
  expect(rows.sort((x, y) => rdSortKey(x) - rdSortKey(y)).map(r => r.id)).toEqual(['d', 'b', 'a', 'c']);
});

test('returns queue: columns, filters and a pack for the selection', async () => {
  const items = [row('ret_1', {days_to_due: 4, form_status: 'prescribed'}), row('ret_2', {days_to_due: -3, status: 'Overdue', mode: 'offline', portal: null, readiness: 'no_data', authority: 'Licensing Officer'})];
  const {w, mock} = await mountAt('/records/workspace/returns/queue', {me, routes: {
    'GET /returns/queue': () => ok({from: '2026-07', to: '2026-12', items, matched: 2, counts: {overdue: 1, due_30: 1, filed: 0, online: 1, offline: 1, no_data: 1},
      acts: ['pf'], authorities: ['EPFO', 'Licensing Officer'], note: ''}),
    'POST /returns/packs': () => ({status: 201, body: {download_url: '/api/v2/returns/packs/rpk_1/download.zip', note: 'Check each [VERIFY] blank before filing.',
      pack: {id: 'rpk_1', files: ['INDEX.csv'], printed_pdf: false, entries: [{return_id: 'ret_2', name: 'Half-yearly return', location: 'Hosur', mode: 'offline', due_date: '2026-07-30', notes: [], letter: {verify: ['Postal address']}}]}}}),
    'POST /returns/queue/:id/chase': () => ok({sent_to: 'Asha Admin'}),
  }});
  expect(w.find('h1').text()).toBe('Returns queue');
  const rows = w.findAll('tbody tr');
  expect(rows[0].text()).toContain('EPF ECR ret_2'); // overdue first
  expect(rows[0].text()).toContain('3 days overdue');
  expect(rows[0].text()).toContain('No data');
  expect(rows[1].text()).toContain('EPFO unified portal');
  expect(rows[0].find('[data-testid="form-status"]').text()).toBe('Generic form');
  expect(rows[1].find('[data-testid="form-status"]').text()).toBe('Prescribed format ready');
  expect(w.text()).toContain('Damages 5–25% a year');
  const sel = w.findAll('form select');
  await sel[4].setValue('overdue');
  await btn(w, 'Apply').trigger('click');
  await settle();
  expect(apiCalls(mock, 'GET', '/returns/queue').at(-1).url).toContain('status=overdue');
  await w.find('input[aria-label="Select EPF ECR ret_2"]').setValue(true);
  await w.find('[data-testid="build-pack"]').trigger('click');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/returns/packs')[0].body)).toEqual({return_ids: ['ret_2']});
  expect(w.find('[data-testid="pack-result"]').text()).toContain('1 to verify');
  await btn(w, 'Remind').trigger('click');
  await settle();
  expect(w.text()).toContain('Reminder sent to Asha Admin in Records.');
  w.unmount();
});

test('RET02 new: every return offers its paths and the choice is sent', async () => {
  const {w, mock} = await mountAt('/records/workspace/returns/new', {me, routes: {
    'GET /workbench/forms': () => ok({items: [{id: 'C-L-CLRA-XXIV', form: 'Form XXIV', title: 'Half-yearly return', frequency: 'half-yearly', supported: true}]}),
    'GET /workbench/drafts': () => ok({items: [{id: 'wbd_1', form: 'ECR 2.0', title: 'EPF ECR', location_name: 'Pune', period_label: 'Aug 2026', version: 1, path: 'direct', generated: false, updated_at: '2026-10-19T09:00:00Z'}]}),
    'GET /returns/universe': () => ok({items: [
      {id: 'tpl:C-L-CLRA-XXIV', name: 'Half-yearly return', form: 'Form XXIV', mode: 'offline', frequency: 'half-yearly', paths: ['derived', 'direct'], template_form: 'C-L-CLRA-XXIV', form_status: 'researched_unverified', upload_format: 'csv'},
      {id: 'rm:12', name: 'Annual return (generic)', form: 'Form X', mode: 'offline', paths: ['direct'], template_form: '', generic_form: true}]}),
    'GET /locations': () => ok({items: []}),
    'POST /workbench/drafts': () => ({status: 201, body: {id: 'wbd_2'}}),
  }});
  expect(w.text()).toContain('direct'); // path badge on the existing draft
  const s = w.find('select');
  await s.setValue('tpl:C-L-CLRA-XXIV');
  await settle();
  expect(w.find('[data-testid="path-choice"]').text()).toContain('Derived');
  expect(w.find('[data-testid="uni-form-status"]').text()).toBe('Researched, unverified');
  expect(w.text()).toContain('upload: csv');
  await s.setValue('rm:12');
  await settle();
  const choice = w.find('[data-testid="path-choice"]').text();
  expect(choice).not.toContain('Derived —');
  expect(choice).toContain('generic form');
  await w.find('form').trigger('submit');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/workbench/drafts')[0].body)).toMatchObject({form_id: 'rm:12', path: 'direct'});
  w.unmount();
});

const formView = (over = {}) => ({return_id: 'ru:abc', template_locked: false, generic_form: true, applied_version: 0, versions: [], review: null,
  current: {name: 'Annual return', form: 'Form T', authority: 'Inspector', mode: 'offline', portal: null, steps: ['Sign'], documents: [], copies: '', signatures: '', due: '', due_formula: '',
    fields: [{id: 'G1', label: 'Name', kind: 'text', required: true, binding: '', calc: ''}], tables: [], layout: {orientation: 'portrait', header_lines: [], footer_lines: [], font_pt: 9}, verified: false},
  options: {fields: [{binding: 'month.gross', label: 'Gross'}, {binding: 'emp.name', label: 'Name'}], operations: [], kinds: ['text', 'number', 'money', 'date'], modes: ['online', 'offline', 'hybrid']}, ...over});

test('returns form editor: edits fields, layout and verification, saves a version and asks for review', async () => {
  let saved = null;
  const {w, mock} = await mountAt('/records/workspace/returns/forms/ru%3Aabc', {me: {...me, capabilities: [...me.capabilities, 'approval.request']}, routes: {
    'GET /returns/forms/:id': () => ok(saved ? formView({latest: saved, latest_version: 1, versions: [{n: 1, saved_at: '2026-10-20T09:00:00Z', saved_name: 'Asha', note: '', verified: true}]}) : formView()),
    'PUT /returns/forms/:id': ({body}) => { saved = body.spec; return ok(formView({latest: saved, latest_version: 1, versions: [{n: 1, saved_at: '2026-10-20T09:00:00Z', saved_name: 'Asha', note: '', verified: true}]})); },
    'POST /returns/forms/:id/submit': () => ({status: 201, body: {approval_id: 'apr_1', status: 'pending', version: 1}}),
    'GET /review/reviewers': () => ok({members: [{id: 'u-r', name: 'Ravi Reviewer', can_decide: true, self: false}]}),
  }});
  expect(w.find('h1').text()).toBe('Annual return');
  expect(w.text()).toContain('Generic form');
  await btn(w, 'Add field').trigger('click');
  await w.find('input[aria-label="Field label 2"]').setValue('Wages paid');
  await w.find('select[aria-label="Field kind 2"]').setValue('money');
  await w.find('select[aria-label="Dataset field 2"]').setValue('month.gross');
  await w.find('section[aria-label="Printed layout"] select').setValue('landscape');
  await w.find('section[aria-label="Verification"] input[type="checkbox"]').setValue(true);
  const vin = w.findAll('section[aria-label="Verification"] input');
  await vin[1].setValue('Test Rules 1960, Form T');
  await vin[3].setValue('2026-10-01');
  await btn(w, 'Save version').trigger('click');
  await settle();
  const body = JSON.parse(apiCalls(mock, 'PUT', '/returns/forms/ru%3Aabc')[0].body);
  expect(body.base_version).toBe(0);
  expect(body.spec.fields[1]).toMatchObject({id: 'F1', label: 'Wages paid', kind: 'money', binding: 'month.gross'});
  expect(body.spec.layout.orientation).toBe('landscape');
  expect(body.spec).toMatchObject({verified: true, verified_source: 'Test Rules 1960, Form T', verified_on: '2026-10-01'});
  expect(w.text()).toContain('Saved as version 1');
  expect(w.find('[data-testid="version-state"]').text()).toContain('version 1 awaiting review');
  await btn(w, 'Ask for review').trigger('click');
  await settle();
  expect(apiCalls(mock, 'POST', '/returns/forms/ru%3Aabc/submit')).toHaveLength(1);
  w.unmount();
});

test('returns form editor: an approved version is applied; a template keeps its fields', async () => {
  const v = formView({template_locked: true, latest_version: 1, approved: true, versions: [{n: 1, saved_at: '2026-10-20T09:00:00Z', saved_name: 'Asha', note: '', verified: false}]});
  const {w, mock} = await mountAt('/records/workspace/returns/forms/tpl%3AX', {me, routes: {
    'GET /returns/forms/:id': () => ok(v), 'GET /review/reviewers': () => ok({members: []}),
    'POST /returns/forms/:id/apply': () => ok({...v, applied_version: 1}),
  }});
  expect(btn(w, 'Add field')).toBeUndefined();
  expect(w.find('input[aria-label="Field id 1"]').attributes('disabled')).toBeDefined();
  await w.find('[data-testid="apply"]').trigger('click');
  await settle();
  expect(apiCalls(mock, 'POST', '/returns/forms/tpl%3AX/apply')).toHaveLength(1);
  expect(w.text()).toContain('The reviewed version is now in use.');
  w.unmount();
});
