// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream U: the shared bulk upload card (template, preview, error report,
// commit) and the supported-input list in Help. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mount} from '@vue/test-utils';
import {settle, apiCalls, btn} from '../src/v2/testing/harness.js';
import {createMockApi} from '../src/v2/testing/mockApi.js';
import {session} from '../src/v2/api.js';
import BulkUploadCard from '../src/v2/components/BulkUploadCard.vue';
import IntakeFormats from '../src/v2/components/IntakeFormats.vue';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; });

const ok = (status, body) => ({status, body, headers: {}});
const kinds = (canCommit = true) => ({items: [{id: 'members', title: 'People and access', screen: 'People and access', capability: 'access.manage', can_commit: canCommit,
  max_rows: 500, prefill: false, template: '/bulk/members/template.xlsx', notes: [],
  columns: [{name: 'Email', required: true}, {name: 'Name', required: true}, {name: 'Role', required: true}, {name: 'Locations', required: false}]}]});
const formats = {formats: [{format: 'Excel workbook', extensions: '.xlsx', status: 'supported', how: 'Read directly.'},
  {format: 'Legacy Excel', extensions: '.xls', status: 'converted', how: 'Converted by the pinned LibreOffice.'},
  {format: 'Scanned PDF or image', extensions: '.pdf, .png', status: 'not_available', how: 'Needs OCR, which is not installed.'}], control_totals: 'Optional at upload: expected_rows.'};

function job(status, extra = {}) {
  return {id: 'blk-1', kind: 'members', status, rows: 3, processed: status === 'validating' ? 1 : 3, file_errors: [], message: '',
    counts: {add: 1, update: 1, unchanged: 0, error: 0}, results: [], ...extra};
}
const preview = [{row: 2, key: 'new@records.example', action: 'add', changes: ['role: preparer']},
  {row: 3, key: 'old@records.example', action: 'update', changes: ['role: auditor → preparer']}];

function routes(state) {
  return {
    'GET /bulk/kinds': () => ok(200, kinds(state.canCommit !== false)),
    'GET /intake/formats': () => ok(200, formats),
    'GET /bulk/members/template.xlsx': () => ok(200, 'XLSX'),
    'POST /bulk/members/imports': () => state.uploadError ? ok(422, state.uploadError) : ok(202, {...job('validating'), intake: {format: 'xlsx', converted_from: 'xls', conversion: 'LibreOffice (pinned), macros disabled', control_totals: {rows: 3, status: 'matched'}}}),
    'GET /bulk/members/imports/:id': () => {
      state.polls = (state.polls || 0) + 1;
      if (state.committed) return ok(200, job('done', {message: 'Saved: 1 added, 1 updated, 0 unchanged.', results: preview}));
      if (state.invalid) return ok(200, job('invalid', {counts: {add: 1, update: 0, unchanged: 0, error: 1}, message: '1 row(s) and 0 file problem(s) to correct; nothing was saved',
        results: [{row: 4, key: 'bad@records.example', action: 'error', messages: ['role "emperor" cannot be assigned in this organisation']}, preview[0]]}));
      return ok(200, job(state.polls > 1 ? 'ready' : 'validating', {message: 'Checked: 1 to add, 1 to update, 0 unchanged. Commit to save.', results: preview}));
    },
    'POST /bulk/members/imports/:id/commit': () => { state.committed = true; return ok(202, job('committing')); },
    'GET /bulk/members/imports/:id/errors.csv': () => ok(200, 'row,key,result\n4,bad,error\n'),
  };
}

async function mountCard(state = {}) {
  const mock = createMockApi({routes: routes(state)});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: () => 'blob:x', revokeObjectURL: () => {}}));
  session.csrf = mock.state.csrf;
  const w = mount(BulkUploadCard, {props: {kind: 'members', pollMs: 5}, attachTo: document.body});
  await settle();
  return {w, mock, state};
}

async function chooseFile(w, name = 'members.xls') {
  const input = w.find('input[type=file]');
  const file = new File(['synthetic'], name);
  Object.defineProperty(input.element, 'files', {value: [file]});
  await input.trigger('change');
}

const waitFor = async (fn) => { for (let i = 0; i < 60 && !fn(); i++) { await new Promise(r => setTimeout(r, 10)); await settle(2); } };

test('template download, upload with control total, preview, commit', async () => {
  const {w, mock, state} = await mountCard();
  expect(w.text()).toContain('Bulk upload: people and access');
  expect(w.text()).toContain('Required columns: Email, Name, Role');
  expect(w.find('.r-bulk-formats').text()).toContain('Legacy Excel');
  await btn(w, 'Download template').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/bulk/members/template.xlsx')).toHaveLength(1);

  expect(btn(w, 'Check file').attributes('disabled')).toBeDefined();
  await chooseFile(w);
  await w.find('input[aria-label="Expected rows"]').setValue('3');
  await w.find('form').trigger('submit'); await settle();
  const up = apiCalls(mock, 'POST', '/bulk/members/imports')[0];
  expect(up.body instanceof FormData).toBe(true);
  expect(up.body.get('expected_rows')).toBe('3');
  expect(w.find('[data-test=bulk-intake]').text()).toContain('Converted from XLS');
  expect(w.find('[data-test=bulk-intake]').text()).toContain('control total matched');

  await waitFor(() => w.text().includes('Commit 2 changes'));
  expect(w.find('.r-bulk-counts').text()).toContain('1 add');
  expect(w.find('table').text()).toContain('new@records.example');
  expect(w.find('table').text()).toContain('role: auditor → preparer');
  await btn(w, 'Commit 2 changes').trigger('click');
  await waitFor(() => w.text().includes('Saved: 1 added'));
  expect(apiCalls(mock, 'POST', '/bulk/members/imports/blk-1/commit')).toHaveLength(1);
  expect(state.committed).toBe(true);
  expect(w.emitted('committed')).toBeTruthy();
  expect(btn(w, 'Upload another file')).toBeTruthy();
});

test('error rows: errors first, error report download, no commit', async () => {
  const {w, mock} = await mountCard({invalid: true});
  await chooseFile(w, 'members.xlsx');
  await w.find('form').trigger('submit');
  await waitFor(() => w.text().includes('nothing was saved'));
  const rows = w.findAll('tbody tr');
  expect(rows[0].text()).toContain('Error');
  expect(rows[0].text()).toContain('cannot be assigned');
  expect(btn(w, 'Commit')).toBeUndefined();
  await w.find('.r-bulk-toggle input').setValue(true);
  expect(w.findAll('tbody tr')).toHaveLength(1);
  await btn(w, 'Download error report').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/bulk/members/imports/blk-1/errors.csv')).toHaveLength(1);
});

test('named upload errors are shown; read-only callers see why they cannot commit', async () => {
  const {w} = await mountCard({canCommit: false, uploadError: {code: 'password_protected', error: 'the file is password-protected. Records never asks for file passwords'}});
  expect(w.text()).toContain('needs the access.manage permission');
  await chooseFile(w, 'locked.xlsx');
  await w.find('form').trigger('submit'); await settle();
  expect(w.find('[role=alert]').text()).toContain('never asks for file passwords');
});

test('the card stays hidden when the kind is not offered to the caller', async () => {
  const mock = createMockApi({routes: {'GET /bulk/kinds': () => ok(200, {items: []}), 'GET /intake/formats': () => ok(200, formats)}});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  const w = mount(BulkUploadCard, {props: {kind: 'clients'}});
  await settle();
  expect(w.find('[data-test=bulk-card]').exists()).toBe(false);
});

test('Help lists the supported inputs, including what is not available', async () => {
  const mock = createMockApi({routes: {'GET /intake/formats': () => ok(200, formats)}});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  const w = mount(IntakeFormats);
  await settle();
  const t = w.find('[data-test=intake-formats]').text();
  expect(t).toContain('Legacy Excel');
  expect(t).toContain('not available');
  expect(t).toContain('Needs OCR');
});

test('upload screens read the live upload caps from the settings registry', async () => {
  const {loadEnvSettings, resetEnvSettings} = await import('../src/v2/settings.js');
  resetEnvSettings();
  const env = {public: {'uploads.max_bytes': 1048576, 'uploads.max_columns': 300, 'uploads.max_rows': 2000}};
  const mock = createMockApi({routes: {...routes({}), 'GET /settings/environment': () => ok(200, {environment: 'test', banner: null, public: env.public})}});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  session.csrf = mock.state.csrf;
  const w = mount(BulkUploadCard, {props: {kind: 'members', pollMs: 5}, attachTo: document.body});
  await settle();
  expect(w.text()).toContain('Up to 500 rows and 1 MB');
  const input = w.find('input[type=file]');
  Object.defineProperty(input.element, 'files', {value: [new File([new Uint8Array(2 * 1048576)], 'big.xlsx')]});
  await input.trigger('change');
  expect(w.find('[data-test=bulk-too-big]').text()).toContain('larger than 1 MB');
  expect(btn(w, 'Check file').attributes('disabled')).toBeDefined();
  // an approved settings change raises the caps; the screen follows without a reload
  env.public = {'uploads.max_bytes': 50 * 1048576, 'uploads.max_columns': 512, 'uploads.max_rows': 100000};
  await loadEnvSettings(true); await settle();
  expect(w.find('[data-test=bulk-too-big]').exists()).toBe(false);
  expect(w.text()).toContain('Up to 500 rows and 50 MB');
  expect(btn(w, 'Check file').attributes('disabled')).toBeUndefined();
  // the data upload screen shows the per-sheet caps in force
  const {default: DatasetUpload} = await import('../src/v2/components/DatasetUpload.vue');
  env.public = {'uploads.max_bytes': 20 * 1048576, 'uploads.max_columns': 300, 'uploads.max_rows': 2000};
  await loadEnvSettings(true);
  const d = mount(DatasetUpload, {attachTo: document.body});
  await settle();
  expect(d.find('[data-test=upload-limits]').text()).toContain('Up to 20 MB, 300 columns and 2,000 rows per sheet');
  resetEnvSettings();
});

test('OCR review: flagged values are listed with confidence, corrected and confirmed', async () => {
  const {default: OcrReview} = await import('../src/v2/components/OcrReview.vue');
  const state = {status: 'pending'};
  const rec = {id: 'ocr_1', filename: 'scan.png', engine: 'tesseract', flagged: 2, confirmed: 0, status: 'pending', cells: [
    {sheet: 'Page 1', row: 2, col: 4, value: '23O56', confidence: 61.5, engine: 'tesseract', needs_confirmation: true},
    {sheet: 'Page 1', row: 3, col: 1, value: 'Divya Patil', confidence: 70, engine: 'tesseract', needs_confirmation: true},
    {sheet: 'Page 1', row: 3, col: 4, value: '11062', confidence: 96, engine: 'tesseract', needs_confirmation: false}]};
  let posted = null;
  const mock = createMockApi({routes: {
    'GET /intake/ocr': () => ok(200, {items: state.status === 'pending' ? [{id: 'ocr_1', filename: 'scan.png', engine: 'tesseract', needs_confirmation: 2, confirmed: 0, mean_confidence: 88.4}] : []}),
    'GET /intake/ocr/:id': () => ok(200, rec),
    'POST /intake/ocr/:id/confirm': ({body}) => { posted = body; state.status = 'confirmed'; return ok(200, {...rec, confirmed: 2, status: 'confirmed'}); },
  }});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  session.csrf = mock.state.csrf;
  const w = mount(OcrReview, {attachTo: document.body});
  await settle();
  expect(w.text()).toContain('scan.png — 2 to confirm');
  await btn(w, 'Review').trigger('click'); await settle();
  const rows = w.findAll('tbody tr');
  expect(rows).toHaveLength(2);
  expect(rows[0].text()).toContain('62%');
  await rows[0].find('input').setValue('23056');
  await btn(w, 'Confirm these values').trigger('click'); await settle();
  expect(posted.cells).toEqual([{sheet: 'Page 1', row: 2, col: 4, value: '23056'}, {sheet: 'Page 1', row: 3, col: 1, value: 'Divya Patil'}]);
  expect(w.text()).toContain('All 2 value(s) confirmed');
});
