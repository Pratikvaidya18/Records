// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream P: company applicability defaults, a location's effective values
// (inherited from company / overridden here) and the applicability view
// grouped Company-level / Location / Contractor. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'organization.manage', 'location.read', 'location.manage', 'context.set', 'policy.write'];
const me = {me: {workspace: 'company', role: 'company_admin', role_label: 'Company administrator', capabilities: CAPS, location_ids: []}};
const ENT = {id: 'ent-p', org_id: 'org-1', kind: 'company', name: 'Synthetic Engineering Ltd', code: 'SYN01', registrations: {}, status: 'active', is_default: true, version: 1,
  created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z', stats: {locations: 3, employees: 4, open_returns: 0, overdue_returns: 0, children: 0}};
const INDUSTRIES = [{key: 'manufacturing', label: 'Manufacturing', central_sphere: false}, {key: 'retail', label: 'Retail and trade', central_sphere: false},
  {key: 'major_ports', label: 'Major port', central_sphere: true}, {key: 'banking', label: 'Banking company', central_sphere: true}];
const LISTS = {industries: INDUSTRIES, establishment_types: ['shop', 'commercial', 'factory', 'contractor_site'], ag_choices: ['derived', 'state', 'central'], headcount_bands: ['1-9', '20-49']};
const E = (value, source) => ({value, source});
const EFF = {establishment_types: E(['commercial', 'contractor_site'], 'location_record'), industry: E('major_ports', 'location_override'), appropriate_government: E('derived', 'company_default'),
  central_sphere: E(false, 'company_default'), central_sphere_basis: '', multi_state_branches: E(false, 'derived'),
  headcount: {direct: E('3', 'location_override'), contract: E('25', 'location_override'), migrant: E('', 'not_set'), women: E('', 'not_set')}};
const GOV = (act_code, act, government, reason) => ({act_code, act, government, decided_by: 'industry', reason, section: 's.2', basis: 'Synthetic basis text', source_url: 'https://example.org/act', checked: 'definition located in session search'});
const LOC = {id: 'loc-port', name: 'Port berth', state: 'Maharashtra', city: 'Navi Mumbai', address: 'Synthetic dock road', establishment_types: ['commercial', 'contractor_site'], appropriate_government: 'state', registrations: {},
  profile: {code: 'PRT01', contractors: [], scenario_tags: [], industry_tags: [], registration_valid_to: {}, jurisdiction: {status: 'unmapped'}}};

function routes(state = {}) {
  const docs = state.docs || {};
  return {
    'GET /entities': () => ok(200, {items: [ENT], default_entity_id: 'ent-p', active_entity_id: '', returns_available: true}),
    'GET /me/context': () => ok(200, {context: {entity_id: '', location_ids: [], period: ''}, entity: null, entities: [{id: 'ent-p', name: ENT.name, kind: 'company', is_default: true, status: 'active', location_ids: ['loc-port']}],
      locations: [{id: 'loc-port', name: 'Port berth', entity_id: 'ent-p', state: 'Maharashtra'}], periods: [], requires_client: false, client_required: false, org_kind: 'company'}),
    'GET /entities/:id/settings': () => ok(200, {entity: ENT, kind: 'settings', data: null, version: 0, locations: [{id: 'loc-port', name: 'Port berth', code: 'PRT01'}], members: []}),
    'GET /entities/:id/applicability-defaults': () => ok(200, {entity: ENT, data: docs.defaults || null, version: docs.defaults ? 1 : 0, lists: LISTS,
      effective: {industry: E('manufacturing', 'company_profile'), headcount: {direct: E('110', 'derived'), contract: E('', 'not_set'), migrant: E('', 'not_set'), women: E('', 'not_set')}, multi_state_branches: E(false, 'derived')}}),
    'PUT /entities/:id/applicability-defaults': ({body}) => { docs.defaults = body.data; return ok(200, {data: body.data, version: (body.version || 0) + 1}); },
    'GET /locations/:id/profile': () => ok(200, {location: LOC, activity_types: [], establishment_types: ['shop', 'commercial', 'factory', 'contractor_site'], registration_keys: [], type_registrations: {}, industry_tags: [], establishments: [],
      scenario_tags: [], headcount_bands: [], states: ['Maharashtra']}),
    'GET /locations/:id/history': () => ok(200, {items: [], next: '', total: 0}),
    'GET /locations/:id/applicability-settings': () => ok(200, {location: LOC, entity: ENT, version: 1, data: docs.loc || {industry: 'major_ports', headcount: {direct: '3', contract: '25'}, engagements: []},
      company_defaults: {industry: 'manufacturing'}, lists: LISTS,
      view: {effective: EFF, governments: [GOV('mw', 'Minimum Wages Act, 1948', 'central', 'Major port is named'), GOV('se', 'State Shops and Establishments Acts', 'state', 'State rules for every employer')],
        mw_default: {act: 'mw', government: 'central', scheduled_employment: 'Major port', scheduled_source: 'location_industry'}, engagements: [], contractors: []}}),
    'PUT /locations/:id/applicability-settings': ({body}) => { docs.loc = body.data; return ok(200, {data: body.data, version: 2}); },
    'GET /entities/:id/applicability-layers': ({query}) => ok(200, LAYERS(query.period)),
  };
}

const R = (key, name, status, extra = {}) => ({key, source: 'owner_library', name, form_id: 'Form X', act_code: 'mw', act: 'Synthetic Act', jurisdiction: 'Maharashtra', format_ids: [], status, level: 'location',
  why: [{factor: 'threshold', outcome: status === 'not_applicable' ? 'not_met' : 'met', text: 'Threshold 20 contract labour; headcount used 25 (overridden at this location)', source: 'owner library'}], provenance: 'owner_supplied_unverified', ...extra});
const LAYERS = period => ({entity_id: 'ent-p', entity_name: ENT.name, period, regime: period < '2025-11' ? 'pre_code' : 'labour_code',
  regime_note: period < '2025-11' ? 'Old-law period: the wage month ends on or before 20-11-2025.' : 'Labour Code period: Code registers apply.',
  sphere_provenance: 'records_research_unverified', library_provenance: 'owner_supplied_unverified', notes: ['Not legal advice.'], counts: {},
  locations: [{location_id: 'loc-port', name: 'Port berth', state: 'Maharashtra', effective: EFF, governments: [GOV('mw', 'MW', 'central', 'x')], engagements: [],
    employees: [{employee_code: 'P003', government: 'state', government_source: 'employee'}], mw_default: {}}],
  groups: [
    {level: 'company', key: 'company', title: 'Company-level', counts: {applicable: 1}, registers: [R('Common|EPF|PF Register', 'PF Contribution Register', 'applicable', {level: 'company', locations: ['Port berth', 'Pune factory']})]},
    {level: 'location', key: 'location:loc-port', title: 'Location: Port berth (Maharashtra)', location_id: 'loc-port', counts: {applicable: 1, not_applicable: 1},
      registers: [R('central-mw-x', 'Register of wages', 'applicable', {jurisdiction: 'Central', government: {government: 'central'}}), R('Maharashtra|MW|Form I', 'Register of Fines (MW)', 'not_applicable')]},
    {level: 'contractor', key: 'contractor:loc-port:Synthetic Port Services', title: 'Contractor: Synthetic Port Services at Port berth', location_id: 'loc-port', counts: {applicable: 1},
      registers: [R('central-clra-xiii', 'Register of workmen employed by contractor', 'applicable', {level: 'contractor', jurisdiction: 'Central'})]},
  ]});

test('Company settings: applicability defaults are saved with industry, central-sphere basis and headcount bands', async () => {
  const st = {docs: {}};
  const {w, mock} = await mountAt('/records/workspace/organizations/ent-p/settings', {routes: routes(st), ...me});
  const card = w.find('[data-test=applicability-defaults]');
  expect(card.exists()).toBe(true);
  expect(card.text()).toContain('Using 110 (Derived)');
  await w.find('[data-test=ad-industry]').setValue('banking');
  await w.find('[data-test=ad-central]').setValue(true);
  await w.find('[data-test=ad-hc-contract]').setValue('20-49');
  await w.find('[data-test=save-defaults]').trigger('submit'); await settle();
  const put = JSON.parse(apiCalls(mock, 'PUT', '/entities/ent-p/applicability-defaults')[0].body);
  expect(put.data).toMatchObject({industry: 'banking', central_sphere: true, headcount: {contract: '20-49'}});
  expect(put.version).toBe(0);
  expect(w.text()).toContain('Saved (version 1)');
});

test('Location detail: effective values say inherited from company or overridden here, with the per-Act government and engagements', async () => {
  const st = {docs: {}};
  const {w, mock} = await mountAt('/records/workspace/organizations/ent-p/locations/loc-port', {routes: routes(st), ...me});
  const t = w.find('[data-test=effective-table]').text();
  expect(t).toContain('Major port'); expect(t).toContain('Overridden here'); expect(t).toContain('Inherited from company'); expect(t).toContain('Set on this location');
  expect(w.find('[data-test=act-governments]').text()).toContain('Minimum Wages Act, 1948');
  expect(w.find('[data-test=location-applicability]').text()).toContain('Minimum wages default here: Central');
  await w.find('[data-test=add-engagement]').trigger('click');
  await w.find('[aria-label="Contractor 1"]').setValue('Synthetic Port Services');
  await w.find('[data-test=save-location-applicability]').trigger('submit'); await settle();
  const put = JSON.parse(apiCalls(mock, 'PUT', '/locations/loc-port/applicability-settings')[0].body);
  expect(put.version).toBe(1);
  expect(put.data.engagements[0]).toMatchObject({name: 'Synthetic Port Services', appropriate_government: ''});
  expect(put.data.industry).toBe('major_ports');
});

test('CL-APP-01: registers grouped Company-level / Location / Contractor, why on demand, not-applicable on request, period drives the regime', async () => {
  const {w, mock} = await mountAt('/records/workspace/organizations/ent-p/applicability', {routes: routes(), ...me});
  const titles = w.findAll('h2').map(h => h.text());
  expect(titles).toEqual(expect.arrayContaining(['Company-level', 'Location: Port berth (Maharashtra)', 'Contractor: Synthetic Port Services at Port berth']));
  expect(w.find('[data-test=group-company]').text()).toContain('Locations: Port berth, Pune factory');
  expect(w.findAll('[data-test=reg-not_applicable]')).toHaveLength(0);
  await w.find('[data-test=layers-show-all]').setValue(true); await settle();
  expect(w.findAll('[data-test=reg-not_applicable]')).toHaveLength(1);
  const why = w.find('[data-test=group-location]').findAll('button').find(b => b.text() === 'Why');
  await why.trigger('click');
  expect(w.find('[data-test=group-location]').text()).toContain('headcount used 25');
  expect(w.find('[data-test=group-location]').text()).toContain('P003 state (Employee record)');
  await w.find('[data-test=layers-period]').setValue('2025-10');
  await w.find('form[aria-label="Wage month"]').trigger('submit'); await settle();
  expect(apiCalls(mock, 'GET', '/entities/ent-p/applicability-layers').at(-1).url).toContain('period=2025-10');
  expect(w.find('[data-test=layers-regime]').text()).toContain('Old-law period');
});
