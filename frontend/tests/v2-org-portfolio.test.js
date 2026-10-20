// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream A screens: ORG01/ORG02 and the owner's CL-COMP, CL-PROF,
// CL-POL, CL-LOC and CL-TEN onboarding screens, CON01/CON02, CTR01/CTR02,
// the header context switcher and the consultant client gate. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {wctx, resetContext, markUnsaved, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const ADMIN = ['workspace.read', 'organization.read', 'organization.manage', 'location.read', 'location.manage', 'access.manage', 'source.read', 'output.read', 'return.read', 'billing.read',
  'context.set', 'tenant.create', 'policy.write', 'client.read', 'client.manage', 'client.handoff', 'contract.read', 'contract.write', 'assignment.read', 'assignment.write',
  'run.read', 'mapping.read', 'validation.read', 'repository.read', 'inspection.read', 'obligation.read', 'approval.read', 'applicability.read', 'collection.read', 'fact.read', 'job.read'];
const me = (workspace, role, extra = {}) => ({me: {workspace, role, role_label: role, capabilities: ADMIN, location_ids: [], ...extra}});

const ENT = (id, name, extra = {}) => ({id, org_id: 'org-1', kind: 'company', name, code: '', registrations: {}, status: 'active', is_default: false, version: 1,
  created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z', stats: {locations: 2, employees: 17, open_returns: 3, overdue_returns: 1, children: 0}, ...extra});

function orgApi(state = {}) {
  const ents = state.ents || [ENT('ent-a', 'Rao Textiles Pvt Ltd', {is_default: true, code: 'RAO01', gstin: '33AAACR1234A1Z5', state: 'Tamil Nadu'}),
    ENT('ent-b', 'Rao Exports Ltd', {code: 'RAO02', parent_entity_id: 'ent-a', stats: {locations: 1, employees: 0, open_returns: 0, overdue_returns: 0, children: 0}})];
  const ctx = state.ctx || {entity_id: '', location_ids: [], period: ''};
  const docs = {};
  const routes = {
    'GET /entities': () => ok(200, {items: ents, default_entity_id: 'ent-a', active_entity_id: ctx.entity_id, returns_available: true, note: 'Each entity keeps its own legal identity.'}),
    'POST /entities': ({body}) => body.code === 'RAO01' ? ok(409, {error: 'Company code already exists.', code: 'duplicate_code'}) : ok(201, {...ENT('ent-n', body.name), ...body, id: 'ent-n'}),
    'PUT /entities/:id': ({params, body}) => ok(200, {...ents.find(e => e.id === params.id), ...body, version: body.version + 1}),
    'GET /entities/:id': ({params}) => ok(200, {entity: ents.find(e => e.id === params.id) || ents[0], stats: {}, parent: null, children: [], active: ctx.entity_id === params.id,
      locations: [{id: 'loc-1', name: 'Tiruppur knitting unit', state: 'Tamil Nadu', city: 'Tiruppur', registrations: {factory_licence: 'SYN-F-1'}}],
      datasets: [{id: 'ds-1', name: 'Synthetic payroll', origin: 'sample', periods: ['2026-08', '2026-09'], employees: 17, created_at: '2026-09-01T00:00:00Z'}],
      bundles: [{id: 'bdl_1', status: 'done', done: 3, total: 3, created_at: '2026-09-02T00:00:00Z', period_from: '2026-08', period_to: '2026-09'}],
      history: [{id: 'h2', action: 'updated', version: 2, at: '2026-10-05T00:00:00Z', actor_name: 'Priya Rao', effective_from: '2026-04-01', note: 'PF code re-issued',
        changes: [{field: 'registrations.pf_code', from: 'SYN-PF-1', to: 'SYN-PF-2'}]}, {id: 'h1', action: 'created', version: 1, at: '2026-10-01T00:00:00Z', changes: [{field: 'name', from: '', to: 'Rao Textiles Pvt Ltd'}]}]}),
    'GET /tenants': () => ok(200, {items: [{org_id: 'org-1', name: 'Rao Textiles', role: 'company_admin', role_label: 'Company administrator', current: true, home: true, billing_mode: 'tenant', companies: 2, last_used_at: null},
      {org_id: 'org-2', name: 'Rao Group Two', role: 'group_admin', role_label: 'Group administrator', current: false, home: false, billing_mode: 'company', companies: 1, last_used_at: '2026-10-10T00:00:00Z'}], can_create: true, note: 'A group holds companies.'}),
    'POST /tenants': ({body}) => body.name ? ok(201, {org: {id: 'org-3', name: body.name}, message: 'Group created. Add your first company.'}) : ok(422, {error: 'Group name is required.', errors: ['Group name is required.']}),
    'PUT /me/tenant': ({body}) => ok(200, {org: {id: body.org_id}}),
    'GET /me/context': () => ok(200, {context: ctx, entity: ents.find(e => e.id === ctx.entity_id) || null, entities: ents.map(e => ({id: e.id, name: e.name, kind: e.kind, is_default: e.is_default, status: 'active', location_ids: ['loc-1']})),
      locations: [{id: 'loc-1', name: 'Tiruppur knitting unit', entity_id: 'ent-a', state: 'Tamil Nadu'}], periods: ['2026-08', '2026-09'], requires_client: Boolean(state.consultant), client_required: Boolean(state.consultant) && !ctx.entity_id, org_kind: state.consultant ? 'consultant' : 'company'}),
    'PUT /me/context': ({body}) => { Object.assign(ctx, body); return routes['GET /me/context'](); },
  };
  for (const kind of ['settings', 'profile', 'policies', 'wage-structure']) {
    routes[`GET /entities/:id/${kind}`] = ({params}) => ok(200, {entity: ents.find(e => e.id === params.id) || ents[0], kind, data: docs[kind] || null, version: docs[kind] ? 1 : 0,
      locations: [{id: 'loc-1', name: 'Tiruppur knitting unit', code: 'TPR01'}], members: [{id: 'u9', name: 'Rekha Reviewer', role: 'reviewer', role_label: 'Independent reviewer'}],
      industry_tags: ['manufacturing', 'textiles'], scenario_flags: ['principal_employer', 'contractor', 'bocw', 'multi_state'], ag_choices: ['state', 'central', 'derived'],
      derived: {headcount: 17, women_count: 6, contract_labour_count: 7, apprentices_count: 0, dataset_name: 'Synthetic payroll', period: '2026-09', locations: 2, states: ['Tamil Nadu'], multi_state: false,
        wage_bands: [{label: 'Up to ₹15,000 gross', min: 0, max: 15000, count: 9}]}, gaps: docs[kind] ? [] : ['Industry tags', 'Current headcount'],
      weekly_off_patterns: ['Sunday', 'Rotational'], encashment_modes: ['SeparationOnly', 'AnnualWindow', 'NotAllowed']});
    routes[`PUT /entities/:id/${kind}`] = ({body}) => { docs[kind] = body.data; return ok(200, {kind, data: body.data, version: (body.version || 0) + 1}); };
  }
  return {routes, ctx, docs};
}

test('ORG01 (CL-COMP-01): companies tree with codes, GSTIN, counts, subscription, credits mode and filters', async () => {
  const {routes} = orgApi();
  const {w} = await mountAt('/records/workspace/organizations', {routes, ...me('company', 'company_admin')});
  expect(w.find('h1').text()).toBe('Companies and group');
  const rows = w.findAll('[data-test=companies-table] tbody tr');
  expect(rows).toHaveLength(2);
  expect(rows[0].text()).toContain('RAO01'); expect(rows[0].text()).toContain('33AAACR1234A1Z5'); expect(rows[0].text()).toContain('Own entity');
  expect(rows[1].find('.o-indent').exists()).toBe(true);           // group company under its parent
  expect(rows[0].text()).toContain('Tenant wallet'); expect(rows[0].text()).toContain('Active');
  await w.find('[data-test=company-search]').setValue('exports'); await settle();
  expect(w.findAll('[data-test=companies-table] tbody tr')).toHaveLength(1);
  expect(w.find('[data-test=add-company]').attributes('href')).toBe('/records/workspace/organizations/new');
  w.unmount();
});

test('CL-COMP-02: add company validates code, legal name, PAN, GSTIN and address before saving; a duplicate code is shown on the field', async () => {
  const {routes} = orgApi();
  const {w, mock} = await mountAt('/records/workspace/organizations/new', {routes, ...me('company', 'company_admin')});
  await w.find('#cf-pan').setValue('bad'); await w.find('#cf-gstin').setValue('x');
  await w.find('[data-test=save-company]').trigger('submit'); await settle();
  const t = w.text();
  for (const m of ['Company code is required.', 'Legal name is required.', 'PAN format invalid.', 'GSTIN format invalid.', 'Registered address required.']) expect(t).toContain(m);
  expect(apiCalls(mock, 'POST', '/entities')).toHaveLength(0);
  await w.find('#cf-code').setValue('RAO01'); await w.find('#cf-name').setValue('Rao Dyeing Pvt Ltd'); await w.find('#cf-pan').setValue('AAACR1234Q'); await w.find('#cf-gstin').setValue('');
  await w.find('#cf-address').setValue('Synthetic address 1'); await w.find('#cf-reg-pf_code').setValue('SYN-PF-9');
  await w.find('form').trigger('submit'); await settle();
  expect(w.text()).toContain('Company code already exists.');
  const body = JSON.parse(apiCalls(mock, 'POST', '/entities')[0].body);
  expect(body.registrations).toEqual({pf_code: 'SYN-PF-9'}); expect(body.pan).toBe('AAACR1234Q');
  await w.find('#cf-code').setValue('RAO03'); await w.find('[data-test=save-locations]').trigger('click'); await settle();
  expect(window.location.pathname).toBe('/records/workspace/organizations/ent-n/locations/upload');
  w.unmount();
});

test('ORG02: profile, registrations, locations, datasets and bundles, and the append-only history with the runs a backdated change covers', async () => {
  const {routes} = orgApi();
  const {w} = await mountAt('/records/workspace/organizations/ent-a', {routes, ...me('company', 'company_admin')});
  expect(w.find('h1').text()).toBe('Rao Textiles Pvt Ltd');
  expect(w.text()).toContain('Tiruppur knitting unit'); expect(w.text()).toContain('Synthetic payroll'); expect(w.text()).toContain('bdl_1');
  const h = w.find('[data-test=history]').text();
  expect(h).toContain('PF establishment code'); expect(h).toContain('SYN-PF-1'); expect(h).toContain('SYN-PF-2'); expect(h).toContain('Effective'); expect(h).toContain('PF code re-issued');
  expect(h).toContain('earlier run');                               // bundle bdl_1 covers 2026-04 onwards
  expect(w.findAll('.o-tab').map(t => t.text())).toEqual(['Profile and history', 'Locations', 'Compliance profile', 'Thresholds', 'Policies', 'Wage structure', 'Settings', 'Applicability']);
  w.unmount();
});

test('CL-COMP-03 settings, CL-PROF-01/02 profile and thresholds, CL-POL-01 policies and CL-POL-02 wage notes save versioned documents', async () => {
  const api = orgApi();
  let {w, mock} = await mountAt('/records/workspace/organizations/ent-a/settings', {routes: api.routes, ...me('company', 'company_admin')});
  expect(w.find('h1').text()).toBe('Company settings');
  await btn(w, 'Add override').trigger('click'); await settle();
  await w.find('input[aria-label="Act code 1"]').setValue('clra'); await w.find('input[aria-label="Reason 1"]').setValue('Central PSU (synthetic)');
  await w.find('[data-test=save-settings]').trigger('submit'); await settle();
  expect(api.docs.settings.ag_overrides[0]).toMatchObject({act_code: 'clra', government: 'state', reason: 'Central PSU (synthetic)'});
  expect(w.text()).toContain('Saved (version 1)');
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/organizations/ent-a/compliance-profile', {routes: api.routes, ...me('company', 'company_admin')}));
  expect(w.find('[data-test=profile-gaps]').text()).toContain('Incomplete profile');
  await w.find('#pf-hc-cur').setValue('many'); await w.find('[data-test=save-profile]').trigger('submit'); await settle();
  expect(w.text()).toContain('Headcount must be a number.'); expect(w.text()).toContain('Choose at least one industry tag.');
  expect(apiCalls(mock, 'PUT', '/entities/ent-a/profile')).toHaveLength(0);
  w.unmount();

  ({w} = await mountAt('/records/workspace/organizations/ent-a/thresholds', {routes: api.routes, ...me('company', 'company_admin')}));
  expect(w.find('h1').text()).toBe('Thresholds and applicability inputs');
  expect(w.find('[data-test=derived]').text()).toContain('17');
  await w.find('[data-test=use-derived]').trigger('click'); await settle();
  expect(w.find('#th-women_count').element.value).toBe('6');
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/organizations/ent-a/policies', {routes: api.routes, ...me('company', 'company_admin')}));
  await w.find('#po-due').setValue('7'); await w.find('#po-wo').setValue('Sunday');
  await btn(w, 'Add location override').trigger('click'); await settle();
  await w.find('[data-test=save-policies]').trigger('submit'); await settle();
  const pol = JSON.parse(apiCalls(mock, 'PUT', '/entities/ent-a/policies')[0].body).data;
  expect(pol.default).toMatchObject({wage_payment_due_day: 7, weekly_off_pattern: 'Sunday'});
  expect(pol.location_overrides[0].establishment_code).toBe('TPR01');
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/organizations/ent-a/wage-structure', {routes: api.routes, ...me('company', 'company_admin')}));
  await btn(w, 'Add salary head').trigger('click'); await settle();
  await w.find('input[aria-label="Salary head 1"]').setValue('HRA');
  await w.find('[data-test=save-wage]').trigger('submit'); await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/entities/ent-a/wage-structure')[0].body).data.heads[0]).toMatchObject({salary_head: 'HRA', head_type: 'Earning', pf_includible: 'Review'});
  w.unmount();
});

const LOC = (id, code, status = 'unmapped') => ({id, org_id: 'org-1', entity_id: 'ent-a', name: 'Site ' + code, address: 'Synthetic', pin: '600032', state: 'Tamil Nadu', city: 'Chennai', establishment_types: ['commercial', 'contractor_site'],
  appropriate_government: 'state', registrations: {}, missing_registrations: ['se', 'clra_rc'],
  profile: {code, district: 'Chennai', activity_type: 'office', establishment: 'se', scenario_tags: [], industry_tags: [], contractors: [{name: 'Synthetic Housekeeping Co'}], registration_valid_to: {}, headcount_band: '10-19', start_date: '', notes: '', mw_zone: '', jurisdiction: {status}},
  pin_states: ['Tamil Nadu', 'Puducherry'], jurisdiction_suggestion: {suggested_office: 'Labour office for Chennai district, Tamil Nadu', suggested_circle: 'Chennai', confidence: 55, basis: 'The labour-office directory is not loaded in this build.'}});

test('CL-LOC-01..05: company locations, bulk upload errors, location detail with jurisdiction accept, mapping screen and resolver', async () => {
  const api = orgApi();
  const locs = [LOC('loc-1', 'CHN01'), LOC('loc-2', 'CHN02', 'accepted')];
  Object.assign(api.routes, {
    'GET /entities/:id/locations': () => ok(200, {entity: {id: 'ent-a', name: 'Rao Textiles Pvt Ltd'}, items: locs, activity_types: ['office', 'factory'], establishment_categories: ['se', 'factory'], scenario_tags: ['pe', 'contractor', 'bocw'], headcount_bands: ['10-19']}),
    'POST /onboarding/imports': () => ok(202, {id: 'imp-1', status: 'queued', counts: {}, errors: []}),
    'GET /onboarding/imports/:id': () => ok(200, {id: 'imp-1', status: 'invalid', rows: 3, processed: 3, counts: {}, error_count: 2, message: 'the file has 2 problem(s); nothing was saved',
      errors: ['Locations row 3: Duplicate location code found: CHN01 (rows 2 and 3).', 'Locations row 4: Invalid pincode in row 4.']}),
    'GET /locations/:id/profile': () => ok(200, {location: locs[0], activity_types: ['office', 'factory'], establishment_types: ['shop', 'commercial', 'factory', 'contractor_site', 'bocw_site', 'ismw'],
      registration_keys: ['se', 'clra_rc', 'pf_code', 'esi_code', 'factory_licence'], type_registrations: {commercial: ['se'], contractor_site: ['clra_rc'], factory: ['factory_licence']}, industry_tags: ['textiles'], establishments: [],
      scenario_tags: ['pe', 'contractor', 'bocw'], headcount_bands: ['10-19'], states: ['Tamil Nadu']}),
    'PUT /locations/:id/profile': ({body}) => ok(200, {...locs[0], establishment_types: body.establishment_types, appropriate_government: body.appropriate_government}),
    'GET /locations/:id/history': () => ok(200, {items: [{id: 'lch-2', version: 2, action: 'updated', effective_from: '2026-08-01', source: 'profile', actor_name: 'Asha Admin',
      changes: [{field: 'address', from: '1 Old Synthetic Road', to: '2 New Synthetic Road'}]}, {id: 'lch-1', version: 1, action: 'created', effective_from: '2026-04-01', source: 'import', changes: []}], next: '', total: 2}),
    'POST /locations/:id/jurisdiction': ({body}) => ok(200, {...locs[0], profile: {...locs[0].profile, jurisdiction: {status: body.action === 'accept' ? 'accepted' : body.action, office: 'Labour office for Chennai district, Tamil Nadu'}}}),
    'GET /jurisdictions': () => ok(200, {items: locs.map(l => ({...l, entity_name: 'Rao Textiles Pvt Ltd'})), counts: {unmapped: 1, accepted: 1}, note: 'The labour-office directory is not loaded in this build.'}),
    'GET /location-resolver': ({query}) => ok(200, {unresolved: [{raw_code: 'CHN-HO', norm: 'chnho', count: 2, last_seen: '2026-10-18T00:00:00Z', suggestions: [{location_id: 'loc-1', name: 'Site CHN01', code: 'CHN01', score: 70, why: 'contains the location code'}]}],
      aliases: [], locations: locs.map(l => ({id: l.id, name: l.name, code: l.profile.code})), tested: query.test ? [{raw_code: query.test, resolved: false, suggestions: []}] : [], note: 'Uploads resolve by name, code or alias.'}),
    'POST /location-aliases': ({body}) => ok(201, {id: 'lal-1', ...body}),
  });
  let {w, mock} = await mountAt('/records/workspace/organizations/ent-a/locations', {routes: api.routes, ...me('company', 'company_admin')});
  const t = w.find('[data-test=company-locations]').text();
  expect(t).toContain('CHN01'); expect(t).toContain('Unmapped'); expect(t).toContain('Mapped'); expect(t).toContain('10-19'); expect(t).toContain('Contractor site'); expect(t).toContain('1 contractor');
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/organizations/ent-a/locations/upload', {routes: api.routes, ...me('company', 'company_admin')}));
  expect(w.find('[data-test=loc-upload]').attributes('disabled')).toBeDefined();
  const input = w.find('[data-test=loc-file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['x'], 'locations.xlsx')]});
  await input.trigger('change'); await w.find('[data-test=loc-upload]').trigger('click'); await settle();
  expect(w.find('[data-test=upload-errors]').text()).toContain('Duplicate location code found: CHN01'); expect(w.text()).toContain('Invalid pincode in row 4.');
  expect(w.find('[data-test=error-report]').exists()).toBe(true); expect(w.find('[data-test=import-commit]').exists()).toBe(false);
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/organizations/ent-a/locations/loc-1', {routes: api.routes, ...me('company', 'company_admin')}));
  expect(w.find('#ld-code').attributes('readonly')).toBeDefined();
  expect(w.text()).toContain('Confidence'); expect(w.text()).toContain('not loaded');
  expect(w.find('[data-test=clra-block]').text()).toContain('Contract labour (CLRA)');
  const missing = w.find('[data-test=missing-registrations]').text();
  expect(missing).toContain('Registrations not recorded'); expect(missing).not.toMatch(/\b[a-z]+_[a-z_]+\b/); // labels, never raw keys
  const hist = w.find('[data-test=location-history]').text(); // R03.06: dated history, the old value kept
  expect(hist).toContain('Address'); expect(hist).toContain('1 Old Synthetic Road'); expect(hist).toContain('2 New Synthetic Road'); expect(hist).toContain('v2');
  await w.find('[data-test=effective-from]').setValue('2026-10-01');
  await w.find('[data-test=ag-central]').setChecked(); await w.find('[data-test=save-location]').trigger('submit'); await settle();
  const put = JSON.parse(apiCalls(mock, 'PUT', '/locations/loc-1/profile')[0].body);
  expect(put.effective_from).toBe('2026-10-01');
  expect(put).toMatchObject({appropriate_government: 'central', establishment_types: ['commercial', 'contractor_site']}); expect(put.contractors[0].name).toBe('Synthetic Housekeeping Co'); expect(put.bocw).toBe(null);
  await w.find('[data-test=jur-accept]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/locations/loc-1/jurisdiction')[0].body)).toEqual({action: 'accept', reason: ''});
  expect(w.find('[data-test=jur-status]').text()).toContain('Mapped (accepted)');
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/jurisdictions', {routes: api.routes, ...me('company', 'company_admin')}));
  expect(w.findAll('[data-test=jur-table] tbody tr')).toHaveLength(1);   // "To map" shows the open one
  await w.find('[data-test=accept-all]').trigger('click'); await settle();
  expect(apiCalls(mock, 'POST', '/locations/loc-1/jurisdiction')).toHaveLength(1);
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/location-resolver', {routes: api.routes, ...me('company', 'company_admin')}));
  expect(w.find('[data-test=unresolved]').text()).toContain('CHN-HO');
  await btn(w, 'Map').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/location-aliases')[0].body)).toEqual({raw_code: 'CHN-HO', location_id: 'loc-1'});
  w.unmount();
});

test('CL-TEN-01/02: groups with role and last used, switch group, create group with billing mode', async () => {
  const {routes} = orgApi();
  let {w, mock} = await mountAt('/records/workspace/groups', {routes, ...me('company', 'company_admin')});
  const cards = w.findAll('[data-test=groups] .o-card');
  expect(cards).toHaveLength(2); expect(cards[0].text()).toContain('Current group'); expect(cards[1].text()).toContain('Group administrator');
  await btn(w, 'Switch to this group').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/me/tenant')[0].body)).toEqual({org_id: 'org-2'});
  expect(window.location.pathname).toBe('/records/workspace');
  w.unmount();
  ({w, mock} = await mountAt('/records/workspace/groups/new', {routes, ...me('company', 'company_admin')}));
  await w.find('[data-test=create-group]').trigger('submit'); await settle();
  expect(w.text()).toContain('Group name is required.');
  await w.find('#tg-name').setValue('Rao Group Three'); await w.find('input[value=company]').setChecked(); await w.find('form').trigger('submit'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/tenants')[0].body)).toEqual({name: 'Rao Group Three', billing_mode: 'company'});
  expect(window.location.pathname).toBe('/records/workspace/organizations/new');
  w.unmount();
});

const CLIENT = (id, name, status, extra = {}) => ({client: {id, name, code: id.toUpperCase(), kind: 'client'}, status, active: false, open_handoffs: 0,
  stats: {locations: 2, employees: 17, missing_facts: null, next_due: {obligation: 'PF ECR', due_date: '2026-10-15', status: 'overdue'}, last_bundle: null}, engagement: {preparer: {name: 'Kiran'}, reviewer: null}, ...extra});

test('consultant: client gate, CON01 portfolio, choosing a client switches context, CON02 engagement and handoff', async () => {
  const api = orgApi({consultant: true});
  Object.assign(api.routes, {
    'GET /clients': () => ok(200, {items: [CLIENT('stx', 'Synthetic Textiles Pvt Ltd', 'active'), CLIENT('ssl', 'Synthetic Software LLP', 'expired')],
      inbox: [{id: 'h1', entity_id: 'stx', subject: 'source_data', from_name: 'Chitra', created_at: '2026-10-18T00:00:00Z', note: 'September file'}],
      totals: {clients: 2, active_engagements: 1, open_returns: 4, overdue_returns: 1, missing_facts: 0}, returns_available: true, services: ['registers', 'returns'], note: 'Totals cover only the clients listed here.'}),
    'GET /clients/:id': () => ok(200, {client: {id: 'stx', name: 'Synthetic Textiles Pvt Ltd', code: 'STX01'}, status: 'active', active: false, can_manage: true, can_handoff: true,
      engagement: {version: 1, scope: 'Registers', services: ['registers'], start_date: '2026-04-01', end_date: '', client_contacts: [], preparer_id: 'u2', reviewer_id: '', preparer: {name: 'Kiran Preparer'}, reviewer: null, unassigned: ['reviewer'], status: 'active'},
      members: [{id: 'u1', name: 'Chitra', role: 'consultant_admin', role_label: 'Consultant administrator'}, {id: 'u2', name: 'Kiran Preparer', role: 'consultant_preparer', role_label: 'Consultant preparer'}],
      handoff_targets: [{id: 'u2', name: 'Kiran Preparer', role: 'consultant_preparer', role_label: 'Consultant preparer', has_access: true}, {id: 'u3', name: 'Asha', role: 'consultant_preparer', role_label: 'Consultant preparer', has_access: false}],
      handoffs: [], subjects: ['source_data', 'register_bundle'], services: ['registers', 'returns'], locations: [{id: 'loc-1', name: 'Tiruppur knitting unit', city: 'Tiruppur', state: 'Tamil Nadu'}], history: []}),
    'POST /clients/:id/handoffs': ({body}) => ok(201, {id: 'h9', ...body, to_name: 'Kiran Preparer', status: 'open'}),
    'PUT /clients/:id/engagement': ({body}) => ok(200, body),
  });
  const consultant = {...me('consultant', 'consultant_admin'), orgKind: 'consultant'};
  // scoped screens show the gate until a client is chosen
  let {w, mock} = await mountAt('/records/workspace/queue', {routes: api.routes, ...consultant});
  expect(w.find('[data-test=choose-client-gate]').text()).toContain('Choose a client');
  expect(w.find('[data-test=ctx-entity]').text()).toBe('No client chosen');
  await w.find('[data-test=choose-client-gate] button').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/me/context')[0].body).entity_id).toBe('ent-a');
  expect(w.find('[data-test=choose-client-gate]').exists()).toBe(false);
  expect(w.find('h1').text()).toBe('Work queue and history');
  w.unmount();
  api.ctx.entity_id = '';

  ({w, mock} = await mountAt('/records/workspace/clients', {routes: api.routes, ...consultant}));
  const cards = w.findAll('[data-test=client-cards] .o-card');
  expect(cards).toHaveLength(2);
  expect(cards[0].text()).toContain('Active engagement'); expect(cards[0].text()).toContain('PF ECR'); expect(cards[0].text()).toContain('Overdue'); expect(cards[0].text()).toContain('No bundle yet');
  expect(cards[1].text()).toContain('Engagement expired');
  expect(w.find('[data-test=inbox]').text()).toContain('Source data');
  // unsaved work elsewhere: the switch asks first
  markUnsaved('x', 'Mapping review');
  await w.find('[data-test=work-STX]').trigger('click'); await settle();
  expect(w.text()).toContain('Mapping review'); expect(apiCalls(mock, 'PUT', '/me/context')).toHaveLength(0);
  await w.find('[data-test=work-STX]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/me/context')[0].body).entity_id).toBe('stx');
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/clients/stx', {routes: api.routes, ...consultant}));
  expect(w.text()).toContain('Unassigned reviewer');
  expect(w.find('[data-test=eng-preparer]').text()).toBe('Kiran Preparer');
  await w.find('#ho-to').setValue('u3'); await w.find('[data-test=handoff]').trigger('submit'); await settle();
  expect(w.text()).toContain('cannot open this client yet'); expect(apiCalls(mock, 'POST', '/clients/stx/handoffs')).toHaveLength(0);
  await w.find('#ho-to').setValue('u2'); await w.find('#ho-note').setValue('Please map September'); await w.find('[data-test=handoff]').trigger('submit'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/clients/stx/handoffs')[0].body)).toMatchObject({to_user_id: 'u2', subject: 'source_data', note: 'Please map September'});
  expect(w.text()).toContain('Handed source data to Kiran Preparer');
  await w.find('[data-test=edit-engagement]').trigger('click'); await settle();
  await w.find('#ce-prep').setValue('u1'); await w.find('#ce-rev').setValue('u1'); await w.find('[data-test=save-engagement]').trigger('submit'); await settle();
  expect(w.text()).toContain('maker-checker'); expect(apiCalls(mock, 'PUT', '/clients/stx/engagement')).toHaveLength(0);
  w.unmount();
});

test('contractor: CTR01 contracts with overlap flag, CTR02 assignments and the masked principal-employer audience view', async () => {
  const api = orgApi();
  const contract = {id: 'ctr-1', principal_employer_name: 'Synthetic Auto Components Ltd', principal_employer_address: 'Synthetic address, Chakan', location_id: 'loc-1', location_name: 'Chakan client site', location_city: 'Pune',
    work_order: 'WO/SYN/2026/014', nature_of_work: 'Housekeeping', start_date: '2026-04-01', end_date: '2027-03-31', licences: {clra_licence: 'SYN-L-1'}, headcount_cap: 6, assigned: 5, status: 'active', overlaps: ['ctr-2'], issues: [], version: 1};
  Object.assign(api.routes, {
    'GET /contracts': () => ok(200, {items: [contract], employer: {id: 'ent-a', name: 'Synthetic Facility Services', code: 'SFS01', registrations: {pf_code: 'SYN-PF'}}, sites: [{id: 'loc-1', name: 'Chakan client site', city: 'Pune'}], period: '2026-09', note: 'Saving a contract prints its principal employer on the site.'}),
    'POST /contracts': ({body}) => ok(201, {...contract, ...body, id: 'ctr-3'}),
    'GET /contracts/:id/assignments': () => ok(200, {contract, items: [{id: 'a1', employee_code: 'KD009', employee_name: 'Sachin Patil', period_from: '2026-08', period_to: '2026-09'}],
      candidates: [{code: 'KD009', name: 'Sachin Patil', at_site: true, assigned_periods: ['2026-08..2026-09 WO/SYN/2026/014'], location_id: 'loc-1'}, {code: 'KD015', name: 'Free Worker', at_site: true, assigned_periods: [], location_id: 'loc-1'},
        {code: 'KD020', name: 'Guindy Worker', at_site: false, assigned_periods: ['2026-09..2026-09 WO/SYN/2026/027'], location_id: 'loc-2'}],
      dataset_name: 'Synthetic payroll', periods: ['2025-10', '2026-08', '2026-09'], contract_months: ['2026-04', '2027-03']}),
    'POST /contracts/:id/assignments': ({body}) => ok(201, {items: body.employee_codes.map(c => ({employee_code: c}))}),
    'GET /contracts/:id/audience': ({query}) => ok(200, query.view === 'principal_employer'
      ? {view: 'principal_employer', label: 'Convenience preview for the principal employer — not the statutory register.', redacted_fields: ['date of birth'], items: [{code: 'KD009', name: 'Sachin Patil', uan: 'XXXXXXXX4110', days_worked: '26', net_paid: '18000.00'}]}
      : {view: 'contractor', label: "Contractor's own view.", redacted_fields: [], items: [{code: 'KD009', name: 'Sachin Patil', uan: '100900004110', dob: '1984-07-09', days_worked: '26', gross: '20000.00', net_paid: '18000.00'}]}),
  });
  const contractor = {...me('contractor', 'contractor_admin'), orgKind: 'contractor'};
  let {w, mock} = await mountAt('/records/workspace/contracts', {routes: api.routes, ...contractor});
  const t = w.find('[data-test=contracts]').text();
  expect(t).toContain('Synthetic Auto Components Ltd'); expect(t).toContain('5 / 6'); expect(t).toContain('Overlaps 1 contract');
  await w.find('[data-test=add-contract]').trigger('click'); await settle();
  await w.find('[data-test=save-contract]').trigger('submit'); await settle();
  expect(w.text()).toContain('are required'); expect(apiCalls(mock, 'POST', '/contracts')).toHaveLength(0);
  w.unmount();

  ({w, mock} = await mountAt('/records/workspace/contracts/ctr-1/assignments', {routes: api.routes, ...contractor}));
  expect(w.find('[data-test=assigned]').text()).toContain('Sachin Patil');
  expect(w.find('[data-test=cand-KD009]').attributes('disabled')).toBeDefined();   // already on this contract in Sep
  expect(w.find('[data-test=cand-KD020]').attributes('disabled')).toBeDefined();   // on another contract in Sep
  await w.find('[data-test=cand-KD015]').setChecked(); await w.find('[data-test=assign]').trigger('submit'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/contracts/ctr-1/assignments')[0].body)).toEqual({employee_codes: ['KD015'], period_from: '2026-09', period_to: '2026-09'});
  expect(w.find('[data-test=aud-label]').text()).toContain('not the statutory register');
  expect(w.find('[data-test=aud-table]').text()).toContain('XXXXXXXX4110');
  expect(w.find('[data-test=aud-table]').text()).not.toContain('1984-07-09');
  w.unmount();
});

test('header context switcher: entity → location scope → period, saved on the server, warns before discarding unsaved work', async () => {
  const api = orgApi();
  const {w, mock} = await mountAt('/records/workspace', {routes: api.routes, ...me('company', 'company_admin')});
  expect(w.find('[data-test=ctx-entity]').text()).toBe('All companies');
  await w.find('[data-test=ctx-switch]').trigger('click'); await settle();
  await w.find('[data-test=ctx-entity-select]').setValue('ent-b'); await w.find('[data-test=ctx-period-select]').setValue('2026-09');
  markUnsaved('f', 'Policies');
  await w.find('[data-test=ctx-apply]').trigger('click'); await settle();
  expect(w.text()).toContain('Unsaved changes will be discarded.'); expect(apiCalls(mock, 'PUT', '/me/context')).toHaveLength(0);
  await w.find('[data-test=ctx-apply]').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/me/context')[0].body)).toEqual({entity_id: 'ent-b', location_ids: [], period: '2026-09'});
  expect(w.find('[data-test=ctx-entity]').text()).toBe('Rao Exports Ltd');
  expect(w.find('[data-test=ctx-period]').text()).toBe('Sep 2026');
  expect(wctx.version).toBeGreaterThan(0);
  expect(apiCalls(mock, 'GET', '/datasets').length).toBeGreaterThan(1);           // lists reloaded for the new context
  w.unmount();
});

// Onboarding at scale: the Locations list and every location picker page
// through GET /locations (search, filters, show more, select all matching).
const manyLocations = n => Array.from({length: n}, (_, i) => ({id: `loc-${String(i).padStart(4, '0')}`, org_id: 'org-1', name: `Synthetic site ${String(i).padStart(4, '0')}`,
  address: 'Synthetic road', pin: '641604', state: i % 2 ? 'Tamil Nadu' : 'Karnataka', city: 'Synthetic city', establishment_types: [i % 3 ? 'shop' : 'factory'], registrations: {}}));

test('Locations list pages 100 at a time, searches and filters on the server', async () => {
  const {w, mock} = await mountAt('/records/workspace/locations', {locations: manyLocations(130), ...me('company', 'company_admin')});
  await settle();
  expect(w.findAll('tbody tr')).toHaveLength(100);
  expect(w.find('[data-test=locations-count]').text()).toContain('130');
  await w.find('[data-test=locations-more]').trigger('click'); await settle();
  expect(w.findAll('tbody tr')).toHaveLength(130);
  expect(w.find('[data-test=locations-more]').exists()).toBe(false);
  vi.useFakeTimers();
  await w.find('[data-test=locations-search]').setValue('site 012');
  await vi.advanceTimersByTimeAsync(300); vi.useRealTimers(); await settle();
  expect(w.findAll('tbody tr')).toHaveLength(10); // 0120-0129
  expect(apiCalls(mock, 'GET', '/locations').some(c => c.url.includes('q=site+012'))).toBe(true);
  w.unmount();
});

test('location picker: select all matching a filter, then labels the selection by name', async () => {
  const {w, mock} = await mountAt('/records/workspace/runs/new/context', {locations: manyLocations(80), ...me('company', 'company_admin')});
  await settle();
  const picker = w.find('[data-test=location-picker]');
  expect(picker.exists()).toBe(true);
  expect(picker.findAll('input[type=checkbox]')).toHaveLength(50); // first page only
  await picker.find('button.r-link-btn').trigger('click'); await settle(); // Select all
  expect(picker.find('[data-test=location-picker-count]').text()).toContain('80 of 80');
  await picker.findAll('button.r-link-btn')[1].trigger('click'); await settle(); // Clear
  await picker.find('select[aria-label=State]').setValue('Karnataka'); await settle();
  await picker.find('[data-test=location-select-all]').trigger('click'); await settle();
  expect(picker.find('[data-test=location-picker-count]').text()).toContain('40 of 80');
  expect(apiCalls(mock, 'GET', '/locations').some(c => c.url.includes('fields=id') && c.url.includes('state=Karnataka'))).toBe(true);
  w.unmount();
});

// R04.05: the principal employer's own workspace shows only its audience
// copies and contracts; copies are labelled as not the statutory register.
test('CTR03 principal employer: audience copies only, labelled, masked worker list', async () => {
  vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: () => 'blob:x', revokeObjectURL: () => {}}));
  const pe = {me: {workspace: 'principal_employer', role: 'principal_employer', role_label: 'Principal employer (client site)',
    capabilities: ['workspace.read', 'contract.read', 'audience.read', 'output.audience', 'context.set'], location_ids: ['loc-chakan']}};
  const routes = {
    'GET /contracts': () => ok(200, {items: [{id: 'ctr-1', location_name: 'Chakan client site', work_order: 'WO/SYN/1', principal_employer_name: 'Synthetic Auto Components Ltd'}]}),
    'GET /audience/bundles': () => ok(200, {items: [{id: 'bdl-1', status: 'done', period: '2026-09', items: 3, sites: ['Chakan client site'], created_at: '2026-10-01T00:00:00Z'}]}),
    'GET /audience/bundles/:id': () => ({status: 200, body: 'PK', headers: {'Content-Type': 'application/zip'}}),
    'GET /contracts/:id/audience': () => ok(200, {view: 'principal_employer', items: [{code: 'KD011', name: 'Ganesh Jadhav', designation: 'Machine Operator', uan: 'XXXXXXXX0011', esi_no: '', days_worked: '26', net_paid: '18000.00'}], redacted_fields: ['date of birth', 'father or spouse']}),
  };
  const {w, mock} = await mountAt('/records/workspace/audience', {routes, ...pe});
  await settle();
  expect(w.find('[data-test=audience-notice]').text()).toContain('not the statutory register');
  expect(w.find('[data-test=audience-bundles]').text()).toContain('Chakan client site');
  expect(w.find('[data-test=audience-workers]').text()).toContain('XXXXXXXX0011');
  expect(w.find('[data-test=audience-workers]').text()).not.toContain('Date of birth');
  await w.find('[data-test=audience-zip]').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/audience/bundles/bdl-1.zip')).toHaveLength(1);
  const nav = w.find('nav').text();
  expect(nav).toContain('Audience copies'); expect(nav).not.toContain('Worker assignments');
  w.unmount();
});

// R07.14: transfer history, registers per site and month, dated correction as a new dataset version.
test('EMP-TR-01 employee transfers: history, registers per site and month, correction saves a new version', async () => {
  const view = (ds, from) => ({employee: {code: 'W1', name: 'Synthetic mover', doj: '2026-01-01', location_id: 'loc-blr'},
    assignments: [{location_id: 'loc-blr', location_name: 'Bengaluru HQ office', from: '2026-01-01', to: '2026-08-14', reason: 'joined'}, {location_id: 'loc-pune', location_name: 'Pune plant', from, reason: 'Transfer'}],
    periods: [{period: '2026-08', sites: [{location_id: 'loc-blr', location_name: 'Bengaluru HQ office', wages: true, employment_register: true, register_doj: '2026-01-01', register_dol: '2026-08-14'},
      {location_id: 'loc-pune', location_name: 'Pune plant', wages: true, employment_register: true, register_doj: from}]}],
    dataset: ds});
  let body = null;
  const routes = {
    'GET /datasets/:id/transfers': () => ok(200, {items: [{code: 'W1', name: 'Synthetic mover', transfers: 1, current_site: 'Pune plant'}]}),
    'GET /datasets/:id/employees/:code/transfers': () => ok(200, view({id: 'ds-demo', name: 'Demo'}, '2026-08-15')),
    'POST /datasets/:id/employees/:code/transfers': ({body: b}) => { body = b; return ok(201, view({id: 'ds-v2', name: 'Demo', parent_id: 'ds-demo', provenance: 'transfer correction for employee W1: Order'}, '2026-08-20')); },
  };
  const {w} = await mountAt('/records/workspace/transfers?dataset=ds-demo', {routes, ...me('company', 'company_admin', {capabilities: [...ADMIN, 'source.read', 'source.write']})});
  await settle();
  await w.find('[data-test=tr-employees] button').trigger('click'); await settle();
  expect(w.find('[data-test=tr-assignments]').text()).toContain('Pune plant');
  const regs = w.find('[data-test=tr-registers]').text();
  expect(regs).toContain('left 14 Aug 2026'); expect(regs).toContain('joined 15 Aug 2026');
  await w.find('[data-test=tr-correct]').trigger('click');
  await w.find('[data-test=tr-from-1]').setValue('2026-08-20'); await w.find('[data-test=tr-to-0]').setValue('2026-08-19');
  await w.find('[data-test=tr-reason]').setValue('Transfer order dated 20 Aug');
  await w.find('form[aria-label="Correct transfers"]').trigger('submit'); await settle();
  expect(body).toMatchObject({reason: 'Transfer order dated 20 Aug', assignments: [{location_id: 'loc-blr', to: '2026-08-19'}, {location_id: 'loc-pune', from: '2026-08-20'}]});
  expect(w.text()).toContain('Saved as a new dataset version');
  expect(w.find('[data-test=tr-detail]').text()).toContain('Corrected version');
  w.unmount();
});
