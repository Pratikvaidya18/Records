// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Team gaps, nine items (Records Product requirements 9 Dec 2026, defaults
// D1–D12 approved by Pratik). Synthetic data only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';
import {rightsMessage, RIGHT_PHRASES} from '../src/v2/api.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const BASE = ['workspace.read', 'organization.read', 'location.read', 'context.set'];
const me = (caps, role = 'company_user') => ({me: {workspace: 'company', role, role_label: role, capabilities: [...BASE, ...caps], location_ids: []}});
const tenants = canCreate => ({
  'GET /tenants': () => ok(200, {items: [{org_id: 'org-1', name: 'Synthetic Group', role: 'company_user', role_label: 'Company user', current: true, home: true, billing_mode: 'tenant', companies: 1, last_used_at: null}],
    can_create: canCreate, note: ''}),
});

// Item 1 — group creation
test('item 1: disabled Create button names the right, not the wrong roles', async () => {
  const {w} = await mountAt('/records/workspace/groups', {routes: tenants(false), ...me([])});
  await settle();
  const b = w.find('[data-test=create-group-disabled]');
  expect(b.exists()).toBe(true);
  expect(b.attributes('title')).toBe('Your role does not include the right to create a group. Ask an administrator to add it under Access.');
  expect(w.html()).not.toContain('Only group or company administrators');
});

test('item 1: create form shows the name hint and the switch note', async () => {
  const {w} = await mountAt('/records/workspace/groups/new', {routes: tenants(true), ...me(['tenant.create'], 'company_admin')});
  await settle();
  expect(w.find('[data-test=group-name-hint]').text()).toBe('Up to 160 characters. You cannot reuse the name of another group you belong to.');
  expect(w.find('[data-test=group-switch-note]').text()).toBe('You will be switched into the new group and join it as group administrator.');
});

test('items 1 and 6: a 403 names the right in plain words; unknown keys keep the key', () => {
  const msg = cap => rightsMessage(403, {code: 'forbidden', capability: cap, error: 'your role does not allow this action'});
  expect(msg('tenant.create')).toBe('Your role does not include the right to create a group. Ask an administrator to add it under Access.');
  expect(msg('location.manage')).toContain('the right to add or change locations.');
  expect(msg('organization.manage')).toContain('the right to manage companies.');
  expect(msg('client.manage')).toContain('the right to manage clients.');
  expect(msg('source.write')).toContain('the right to upload data.');
  expect(msg('mapping.write')).toContain('the right to map columns.');
  expect(msg('layout.write')).toContain('the right to edit register layouts.');
  expect(msg('billing.manage')).toContain('(billing.manage)');
  expect(Object.keys(RIGHT_PHRASES)).toHaveLength(7);
});

// Items 5, 8, 9 — the pre-print checklist on the bundle preview (advisory)
test('items 5/8/9: bundle preview lists why cells print blank and never blocks', async () => {
  const {mount, flushPromises} = await import('@vue/test-utils');
  const BundleView = (await import('../src/v2/components/BundleView.vue')).default;
  const bundle = {id: 'b1', status: 'done', total: 1, done: 1, failed: 0, request: {period_from: '2026-11', period_to: '2026-11'}, items: [],
    print_note: 'Blank cells are facts not supplied. Nothing was assumed.',
    checklist: [
      {code: 'not_in_upload', severity: 'advisory', message: 'Date of birth: not in your upload. Add column "dob" on the Employees sheet to fill it.'},
      {code: 'lin_blank', severity: 'advisory', message: 'LIN is blank for Synthetic Site. Registers that ask for it print the field empty.'},
      {code: 'signatory_blank', severity: 'advisory', message: 'Signatory name and designation are blank: the signature box prints empty.'},
    ]};
  vi.stubGlobal('fetch', vi.fn(async url => ({ok: true, status: 200, headers: {get: () => 'application/json'}, json: async () => String(url).includes('/locations') ? {locations: []} : bundle})));
  const w = mount(BundleView, {props: {id: 'b1', view: 'preview'}, attachTo: document.body});
  for (let i = 0; i < 10; i++) await flushPromises();
  const sec = w.find('[data-test=print-checklist]');
  expect(sec.exists()).toBe(true);
  expect(w.find('[data-test=print-note]').text()).toBe('Blank cells are facts not supplied. Nothing was assumed.');
  expect(sec.findAll('li').map(l => l.text())).toEqual(bundle.checklist.map(c => c.message));
  expect(sec.text()).toContain('never stop a register from printing');
  w.unmount();
});

// Items 8 and 9 — signatory hint on the company form; LIN label, hint and
// placeholder on the location form; D12 zone pick-list
const ADMIN_CAPS = ['organization.manage', 'location.manage', 'tenant.create', 'client.read'];
const ENTS = [{id: 'ent-a', org_id: 'org-1', kind: 'company', name: 'Synthetic Works Pvt Ltd', code: 'SYN01', registrations: {}, status: 'active', is_default: true, version: 1,
  created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z', stats: {locations: 1, employees: 0, open_returns: 0, overdue_returns: 0, children: 0}}];
const LOC1 = {id: 'loc-1', org_id: 'org-1', entity_id: 'ent-a', name: 'Synthetic Shop', address: 'Synthetic', pin: '560001', state: 'Karnataka', city: 'Bengaluru', establishment_types: ['shop'],
  appropriate_government: 'state', registrations: {}, missing_registrations: [],
  profile: {code: 'BLR01', district: '', activity_type: 'office', establishment: 'se', scenario_tags: [], industry_tags: [], contractors: [], registration_valid_to: {}, headcount_band: '', start_date: '', notes: '', mw_zone: '', jurisdiction: {status: 'unmapped'}}};
const orgRoutes = extra => ({
  'GET /entities': () => ok(200, {items: ENTS, default_entity_id: 'ent-a', active_entity_id: '', returns_available: true, note: ''}),
  'GET /entities/:id': () => ok(200, {entity: ENTS[0], stats: {}, parent: null, children: [], active: false, locations: [], datasets: [], bundles: [], history: []}),
  'GET /locations/:id/profile': () => ok(200, {location: LOC1, activity_types: ['office'], establishment_types: ['shop', 'commercial', 'factory'], registration_keys: ['se', 'pf_code', 'esi_code', 'lin'],
    type_registrations: {shop: ['se']}, industry_tags: [], establishments: [], scenario_tags: [], headcount_bands: [], states: ['Karnataka']}),
  'GET /masters/mw_rates': () => ok(200, {name: 'mw_rates', rows: [], log: [], zones: {Karnataka: ['Zone I', 'Zone II', 'Zone III']}, can_edit: true, days_per_month: 26}),
  ...extra,
});

test('item 9 and D12: location form labels LIN, hints its source, and offers the state zones', async () => {
  const {w} = await mountAt('/records/workspace/organizations/ent-a/locations/loc-1', {routes: orgRoutes(), ...me(ADMIN_CAPS, 'company_admin')});
  await settle();
  const lin = w.find('[data-test=lin-input]');
  expect(lin.exists()).toBe(true);
  expect(lin.attributes('placeholder')).toBe('As on your Shram Suvidha registration');
  expect(lin.attributes('maxlength')).toBe('80');
  expect(w.text()).toContain('Labour Identification Number (LIN)');
  expect(w.find('[data-test=lin-hint]').exists()).toBe(true);
  expect(w.findAll('[data-test=mw-zone-option]').map(o => o.attributes('value'))).toEqual(['Zone I', 'Zone II', 'Zone III']);
  expect(w.find('[data-test=mw-zone-helper]').text()).toBe("Use the zone name exactly as the state's notification writes it (for example Zone I, Zone A).");
  w.unmount();
});

test('item 8: company form explains where the signatory prints', async () => {
  const {w} = await mountAt('/records/workspace/organizations/new', {routes: orgRoutes(), ...me(ADMIN_CAPS, 'company_admin')});
  await settle();
  const hints = w.findAll('[data-test=signatory-hint]');
  expect(hints.length).toBeGreaterThan(0);
  expect(hints[0].text()).toBe('Printed under the signature line on registers. Leave blank to sign by hand.');
  w.unmount();
});

// Item 10 — Minimum-wage rates screen
const MW_VIEW = rows => ({name: 'mw_rates', rows, zones: {Karnataka: ['Zone I', 'Zone II']}, days_per_month: 26, can_edit: true,
  log: rows.length ? [{version: 1, at: '2026-12-09T10:00:00Z', by: 'admin@example.com', action: 'add', source: 'rates.xlsx', added: 1, superseded: 0, unchanged: 0, rows: 1}] : []});

test('item 10: empty state, title, lead and helper copy', async () => {
  const {w} = await mountAt('/records/workspace/minimum-wage-rates', {routes: {'GET /masters/mw_rates': () => ok(200, MW_VIEW([]))}, ...me(['organization.manage'], 'company_admin')});
  await settle();
  expect(w.find('[data-test=mw-rates] h1').text()).toBe('Minimum-wage rates');
  expect(w.find('[data-test=mw-lead]').text()).toBe('Rates your registers and checks use. Add a new row when a state revises the rate or the variable dearness allowance; keep the old row so earlier months still check correctly.');
  expect(w.find('[data-test=mw-rate-helper]').text()).toBe('Enter the daily rate, the monthly rate, or both. If you enter only one, the other is worked out on 26 days and marked "derived".');
  expect(w.find('[data-test=mw-empty]').text()).toBe('No rates entered. Registers use the built-in table where one exists; otherwise rate tables print blank and the checklist says why.');
  expect(w.text()).toContain('Upload rates (XLSX)');
  w.unmount();
});

test('item 10: rows show the derived rate marked, and the change log', async () => {
  const rows = [{state: 'Karnataka', zone: 'Zone I', scheduled_employment: 'Shops', skill_category: 'skilled', effective_from: '2026-05-22', effective_to: '', mw_rate_daily: '1000.00', mw_rate_monthly: '',
    source_ref: 'SYN notification', derived: 'monthly', derived_daily: '1000.00', derived_monthly: '26000.00'}];
  const {w} = await mountAt('/records/workspace/minimum-wage-rates', {routes: {'GET /masters/mw_rates': () => ok(200, MW_VIEW(rows))}, ...me([], 'preparer')});
  await settle();
  expect(w.findAll('[data-test=mw-table] th').map(t => t.text())).toEqual(['State', 'Zone', 'Scheduled employment', 'Skill category', 'Effective from', 'Effective to', 'Rate per day', 'Rate per month', 'Source reference']);
  const cells = w.findAll('[data-test=mw-row] td').map(c => c.text());
  expect(cells[7]).toBe('26000.00 derived');
  expect(cells[6]).toBe('1000.00');
  expect(w.find('[data-test=mw-log]').text()).toContain('admin@example.com');
  // viewer without organization.manage: no add or upload
  expect(w.find('[data-test=mw-add]').exists()).toBe(false);
  expect(w.find('[data-test=mw-upload]').exists()).toBe(false);
  w.unmount();
});

test('item 10: adding a row PUTs it and shows the saved count; row errors are listed', async () => {
  let saved = [];
  const routes = {
    'GET /masters/mw_rates': () => ok(200, MW_VIEW(saved)),
    'PUT /masters/mw_rates': ({body}) => {
      if (!body.rows[0].mw_rate_daily && !body.rows[0].mw_rate_monthly) return ok(422, {code: 'validation_failed', error: 'row 1: enter a daily rate or a monthly rate', errors: ['row 1: enter a daily rate or a monthly rate']});
      saved = body.rows; return ok(200, {name: 'mw_rates', rows: body.rows, message: '1 rate row(s) saved.', change: {added: 1}});
    },
  };
  const {w, mock} = await mountAt('/records/workspace/minimum-wage-rates', {routes, ...me(['organization.manage'], 'company_admin')});
  await settle();
  await w.find('[data-test=mw-add]').trigger('click');
  await w.find('[data-test=mw-f-state]').setValue('Karnataka');
  await w.find('[data-test=mw-f-zone]').setValue('Zone I');
  await w.find('[data-test=mw-f-skill]').setValue('skilled');
  await w.find('[data-test=mw-f-from]').setValue('2026-05-22');
  expect(w.find('[data-test=mw-zone-helper]').exists()).toBe(true);
  await w.find('[data-test=mw-draft]').trigger('submit'); await settle();
  expect(w.find('[data-test=mw-errors]').text()).toContain('row 1: enter a daily rate or a monthly rate');
  await w.find('[data-test=mw-f-daily]').setValue('1000.00');
  await w.find('[data-test=mw-draft]').trigger('submit'); await settle();
  expect(w.find('[data-test=mw-notice]').text()).toBe('1 rate row(s) saved.');
  const puts = apiCalls(mock, 'PUT', '/masters/mw_rates');
  expect(JSON.parse(puts[puts.length - 1].body).rows[0]).toMatchObject({state: 'Karnataka', zone: 'Zone I', skill_category: 'skilled', effective_from: '2026-05-22', mw_rate_daily: '1000.00', mw_rate_monthly: ''});
  w.unmount();
});

test('zone keep: blank zone is not a removal; Remove zone sends clear_mw_zone', async () => {
  const loc = {...LOC1, profile: {...LOC1.profile, mw_zone: 'Zone I'}};
  const routes = orgRoutes({
    'GET /locations/:id/profile': () => ok(200, {location: loc, activity_types: ['office'], establishment_types: ['shop', 'commercial', 'factory'], registration_keys: ['se', 'pf_code', 'esi_code', 'lin'],
      type_registrations: {shop: ['se']}, industry_tags: [], establishments: [], scenario_tags: [], headcount_bands: [], states: ['Karnataka']}),
    'PUT /locations/:id/profile': ({body}) => ok(200, {...loc, profile: {...loc.profile, mw_zone: body.clear_mw_zone ? '' : (body.mw_zone || loc.profile.mw_zone)}}),
  });
  const {w, mock} = await mountAt('/records/workspace/organizations/ent-a/locations/loc-1', {routes, ...me(ADMIN_CAPS, 'company_admin')});
  await settle();
  await w.find('[data-test=mw-zone-input]').setValue('');
  await w.find('[data-test=save-location]').trigger('submit'); await settle();
  let puts = apiCalls(mock, 'PUT', '/locations/loc-1/profile');
  expect(JSON.parse(puts[puts.length - 1].body).clear_mw_zone).toBeUndefined();
  await w.find('[data-test=mw-zone-remove]').trigger('click');
  expect(w.find('[data-test=mw-zone-cleared]').exists()).toBe(true);
  await w.find('[data-test=save-location]').trigger('submit'); await settle();
  puts = apiCalls(mock, 'PUT', '/locations/loc-1/profile');
  expect(JSON.parse(puts[puts.length - 1].body)).toMatchObject({mw_zone: '', clear_mw_zone: true});
  w.unmount();
});

// Item 10 — entered notice rows: visible, and clearable
test('item 10: Minimum-wage rates lists locations printing entered rows', async () => {
  const view = {...MW_VIEW([]), entered_rule: 'A re-upload without a sheet for a list keeps the rows already stored.',
    entered_wage_rate_locations: [{location_id: 'loc-v', name: 'Synthetic Vatva', state: 'Gujarat', rows: 4, origin: 'upload', updated_at: '2026-11-02T00:00:00Z'}]};
  const {w} = await mountAt('/records/workspace/minimum-wage-rates', {routes: {'GET /masters/mw_rates': () => ok(200, view)}, ...me(['organization.manage'], 'company_admin')});
  await settle();
  const row = w.find('[data-test=mw-entered-row]');
  expect(row.text()).toContain('Synthetic Vatva');
  expect(row.find('a').attributes('href')).toBe('/records/workspace/locations/loc-v/notice-data');
  expect(w.find('[data-test=mw-entered]').text()).toContain('keeps the rows already stored');
  w.unmount();
});

test('item 10: notice data screen clears entered wage rows with one explicit action', async () => {
  let stored = [{category: 'Unskilled', total_month: '14500'}];
  const nd = () => ({location_id: 'loc-v', location: {id: 'loc-v', name: 'Synthetic Vatva', state: 'Gujarat'}, stored: true, origin: 'upload',
    data: {fields: {}, lists: stored.length ? {wage_rates: stored} : {}},
    schema: {groups: [], fields: [], lists: [{key: 'wage_rates', label: 'Wage rates per category', help: '', columns: [{key: 'category', label: 'Category', kind: 'text'}, {key: 'total_month', label: 'Total per month', kind: 'text'}]}]},
    languages: [], effective: {fields: {}, lists: {}, list_sources: {}}, generator: {available: false}});
  const routes = {
    'GET /locations/:id/notice-data': () => ok(200, nd()),
    'POST /locations/:id/notice-data/clear': () => { stored = []; return ok(200, nd()); },
  };
  const {w, mock} = await mountAt('/records/workspace/locations/loc-v/notice-data', {routes, ...me(['location.manage'], 'company_admin')});
  await settle();
  expect(w.find('[data-test=clear-wage-note]').text()).toContain('printed instead of the minimum-wage rates');
  await w.find('[data-test=clear-wage_rates]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/locations/loc-v/notice-data/clear')[0].body)).toEqual({list: 'wage_rates'});
  expect(w.find('[data-test=clear-wage_rates]').exists()).toBe(false);
  expect(w.text()).toContain('Entered rows cleared.');
  w.unmount();
});
