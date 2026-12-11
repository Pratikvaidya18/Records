// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Settings → Holiday calendar (Pratik, 11 Dec 2026: users enter the calendar
// themselves, import Excel or .ics, no year built in). Synthetic data only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); window.localStorage.clear(); window.sessionStorage.clear(); });

const ok = (status, body) => ({status, body, headers: {}});
const BASE = ['workspace.read', 'organization.read', 'location.read', 'context.set', 'holiday_calendar.read'];
const me = (caps, role = 'company_user') => ({me: {workspace: 'company', role, role_label: role, capabilities: [...BASE, ...caps], location_ids: []}});
const PATH = '/records/workspace/holiday-calendar';
const H = (id, date, name, extra = {}) => ({id, date, name, type: 'state', scope: 'state', state: 'Karnataka', source: 'manual', ...extra});
const VIEW = (items, extra = {}) => ({year: 2031, items, total: items.length, years: [2030, 2031, 2032], configured_years: items.length ? [2031] : [], pack_years: [],
  status: items.length ? {source: 'settings', note: `${items.length} holidays entered for 2031.`, gap: ''} : {source: 'none', note: 'Holiday calendar for 2031 not configured.', gap: 'holiday calendar for 2031 not configured'},
  facets: {states: [{value: 'Karnataka', count: 2}], scopes: [{value: 'global', count: 1}, {value: 'state', count: 2}], types: [{value: 'national', count: 1}, {value: 'state', count: 2}]}, scopes: ['global', 'state', 'client', 'establishment'],
  types: ['national', 'state', 'festival', 'local', 'restricted'], states: ['Karnataka', 'Kerala'], can_manage: true, store: 'file', ...extra});
const ROWS = [H('h1', '2031-01-26', 'SYN Day One', {scope: 'global', state: '', type: 'national'}), H('h2', '2031-03-14', 'SYN Day Two'), H('h3', '2031-11-01', 'SYN Day Three')];
const refs = {'GET /locations': () => ok(200, {locations: []}), 'GET /entities': () => ok(200, {items: []})};

test('a year with no entries says so and offers add and import to a manager', async () => {
  window.localStorage.clear();
  const {w} = await mountAt(PATH, {routes: {'GET /holiday-calendar': () => ok(200, VIEW([])), ...refs}, ...me(['holiday_calendar.manage'], 'company_admin')});
  await settle();
  expect(w.find('h1').text()).toBe('Holiday calendar');
  expect(w.find('[data-test=hc-empty]').text()).toContain('No holidays entered for');
  expect(w.find('[data-test=hc-status]').text()).toContain('not configured');
  for (const k of ['hc-add', 'hc-import-xlsx', 'hc-import-ics', 'hc-template']) expect(w.find(`[data-test=${k}]`).exists()).toBe(true);
  expect(w.find('[data-test=hc-template]').attributes('href')).toBe('/api/v2/holiday-calendar/template.xlsx');
  expect(w.findAll('[data-test=hc-year] option').map(o => o.text())).toEqual(['2030', '2031', '2032']);
});

test('rows are listed and filtered; a read-only user sees no manage actions', async () => {
  const {w} = await mountAt(PATH, {routes: {'GET /holiday-calendar': () => ok(200, VIEW(ROWS, {can_manage: false})), ...refs}, ...me([], 'preparer')});
  await settle();
  expect(w.findAll('[data-test=hc-row]')).toHaveLength(3);
  expect(w.find('[data-test=hc-row]').text()).toContain('26-01-2031');
  expect(w.find('[data-test=hc-add]').exists()).toBe(false);
  expect(w.find('[data-test=hc-delete]').exists()).toBe(false);
  await w.find('[data-test=hc-search]').setValue('two'); await settle();
  expect(w.findAll('[data-test=hc-row]')).toHaveLength(1);
  expect(w.find('[data-test=hc-count]').text()).toContain('1 of 3');
  await w.find('[data-test=hc-search]').setValue(''); await w.find('[data-test=hc-filter-scope]').setValue('global'); await settle();
  expect(w.findAll('[data-test=hc-row]').map(r => r.text().includes('SYN Day One'))).toEqual([true]);
});

function pick(input, name) {
  const file = new File(['x'], name);
  Object.defineProperty(input.element, 'files', {value: [file], configurable: true});
  return input.trigger('change');
}

test('an Excel import is previewed; commit is blocked while rows have errors', async () => {
  const preview = {mode: 'preview', file: 'synthetic.xlsx', message: '1 new, 1 error.', counts: {new: 1, duplicate: 0, duplicate_in_file: 0, error: 1},
    rows: [{line: 2, date: '2031-05-01', name: 'SYN New', type: 'state', scope: 'state', state: 'Kerala', status: 'new'},
      {line: 3, date: '', name: 'SYN Bad', type: 'state', scope: 'state', state: 'Kerala', status: 'error', errors: ['31-02-2031 does not exist']}], skipped: [{line: 5, reason: 'formula cell skipped'}]};
  const routes = {'GET /holiday-calendar': () => ok(200, VIEW(ROWS)), 'POST /holiday-calendar/import': () => ok(200, preview), ...refs};
  const {w, mock} = await mountAt(PATH, {routes, ...me(['holiday_calendar.manage'], 'company_admin')});
  await settle();
  await pick(w.find('[data-test=hc-import-xlsx]'), 'synthetic.xlsx'); await settle();
  expect(apiCalls(mock, 'POST', '/holiday-calendar/import')).toHaveLength(1);
  expect(w.findAll('[data-test=hc-preview-row]')).toHaveLength(2);
  expect(w.find('[data-test=hc-preview-blocked]').exists()).toBe(true);
  expect(w.find('[data-test=hc-preview-skipped]').text()).toContain('formula cell skipped');
  expect(w.find('[data-test=hc-commit]').attributes('disabled')).toBeDefined();
  await w.find('[data-test=hc-cancel]').trigger('click'); await settle();
  expect(w.find('[data-test=hc-preview]').exists()).toBe(false);
});

test('a clean .ics preview commits the same file and reloads the year', async () => {
  let committed = false;
  const preview = {mode: 'preview', file: 'synthetic.ics', message: '1 new.', counts: {new: 1, duplicate: 1, duplicate_in_file: 0, error: 0},
    rows: [{date: '2031-08-15', name: 'SYN Yearly', type: 'festival', scope: 'state', state: 'Karnataka', status: 'new'},
      {date: '2031-03-14', name: 'SYN Day Two', type: 'festival', scope: 'state', state: 'Karnataka', status: 'duplicate'}], skipped: []};
  const routes = {
    'GET /holiday-calendar': () => ok(200, VIEW(committed ? [...ROWS, H('h4', '2031-08-15', 'SYN Yearly', {source: 'ics'})] : ROWS)),
    'POST /holiday-calendar/import': () => committed ? ok(200, {mode: 'commit', message: '1 holiday imported.', counts: preview.counts, rows: [], skipped: []}) : ok(200, preview), ...refs,
  };
  const {w, mock} = await mountAt(PATH, {routes, ...me(['holiday_calendar.manage'], 'company_admin')});
  await settle();
  await w.find('[data-test=hc-import-ics]').trigger('click'); await settle();
  expect(w.find('[data-test=hc-ics-setup]').exists()).toBe(true);
  await w.find('[data-test=hc-ics-state]').setValue('Karnataka');
  await pick(w.find('[data-test=hc-ics-file]'), 'synthetic.ics'); await settle();
  const first = apiCalls(mock, 'POST', '/holiday-calendar/import');
  expect(first).toHaveLength(1);
  expect(w.find('[data-test=hc-commit]').attributes('disabled')).toBeUndefined();
  expect(w.find('[data-test=hc-commit]').text()).toContain('Import 1 new holiday');
  committed = true;
  await w.find('[data-test=hc-commit]').trigger('click'); await settle();
  expect(apiCalls(mock, 'POST', '/holiday-calendar/import')).toHaveLength(2);
  expect(w.find('[data-test=hc-notice]').text()).toContain('1 holiday imported.');
  expect(w.findAll('[data-test=hc-row]')).toHaveLength(4);
});
