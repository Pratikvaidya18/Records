// Client, contractor, approver and auditor journey gaps (Dec 2026).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {session} from '../src/v2/api.js';
import {matchPath} from '../src/v2/router.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const ok = (status, body) => ({status, body, headers: {}});
const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read', 'collection.read', 'fact.read', 'job.read'];
const contract = {id: 'ctr-1', principal_employer_name: 'Synthetic Auto Components Ltd', principal_employer_address: 'Synthetic address, Chakan', location_id: 'loc-1', location_name: 'Chakan client site', location_city: 'Pune',
  work_order: 'WO/SYN/2026/014', nature_of_work: 'Housekeeping', start_date: '2026-04-01', end_date: '2027-03-31', licences: {}, headcount_cap: 6, assigned: 0, status: 'active', overlaps: [], issues: ['No CLRA licence number recorded'], version: 1};

test('a contract id is a detail page, not the Records home page', () => {
  expect(matchPath('/records/workspace/contracts/ctr-1')).toMatchObject({name: 'contract-detail', params: {contractId: 'ctr-1'}, unknown: false, auth: true});
  expect(matchPath('/records/workspace/contracts/ctr-1/assignments').name).toBe('CTR02');
});

test('contract detail shows the site facts, the missing CLRA licence and the next step', async () => {
  const {w} = await mountAt('/records/workspace/contracts/ctr-1', {orgKind: 'contractor', me: {workspace: 'contractor', role: 'contractor_admin', capabilities: [...READ, 'contract.read', 'contract.write', 'assignment.read']}, routes: {
    'GET /contracts/ctr-1': () => ok(200, contract),
    'GET /contracts/ctr-1/assignments': () => ok(200, {contract, items: [], candidates: [], periods: [], contract_months: ['2026-04', '2027-03']}),
  }});
  expect(window.location.pathname).toBe('/records/workspace/contracts/ctr-1');
  const detail = w.find('[data-test=contract-detail]').text();
  expect(detail).toContain('Synthetic Auto Components Ltd');
  expect(detail).toContain('Synthetic address, Chakan');
  expect(detail).toContain('Chakan client site');
  expect(detail).toContain('WO/SYN/2026/014');
  expect(detail).toContain('Housekeeping');
  expect(detail).toContain('0 used of 6 cap');
  expect(w.find('[data-test=clra-status]').text()).toContain('Missing');
  expect(w.find('[data-test=contract-next]').text()).toContain('Add the CLRA licence');
  expect(w.find('[data-test=clra-add]').exists()).toBe(true);
  w.unmount();
});

test('assignments with no payroll explain the order and link to the site upload', async () => {
  const {w} = await mountAt('/records/workspace/contracts/ctr-1/assignments', {orgKind: 'contractor', me: {workspace: 'contractor', role: 'contractor_admin', capabilities: [...READ, 'contract.read', 'assignment.read', 'assignment.write']}, routes: {
    'GET /contracts/ctr-1/assignments': () => ok(200, {contract, items: [], candidates: [], periods: [], dataset_name: '', contract_months: ['2026-04', '2027-03']}),
  }});
  const guide = w.find('[data-test=assign-guide]').text();
  expect(guide).toContain('Site');
  expect(guide).toContain('Contract');
  expect(guide).toContain('Payroll upload');
  expect(guide).toContain('Assign');
  expect(w.find('[data-test=assign-upload]').attributes('href')).toContain('location=loc-1');
  expect(w.find('#as-from').exists()).toBe(false);
  expect(w.text()).not.toContain('No workers: upload payroll data for your sites first');
  w.unmount();
});

test('a missing CLRA licence on the contract list opens the licence field', async () => {
  const {w} = await mountAt('/records/workspace/contracts', {orgKind: 'contractor', me: {workspace: 'contractor', role: 'contractor_admin', capabilities: [...READ, 'contract.read', 'contract.write']}, routes: {
    'GET /contracts': () => ok(200, {items: [contract], employer: {id: 'ent-a', name: 'Synthetic Facility Services', code: 'SFS'}, sites: [{id: 'loc-1', name: 'Chakan client site', city: 'Pune'}], period: '2026-09', note: ''}),
  }});
  await w.find('[data-test="add-clra-WO/SYN/2026/014"]').trigger('click');
  await settle();
  expect(w.find('#ct-lic-clra_licence').exists()).toBe(true);
  w.unmount();
});

test('weekly off explains itself, and a contractor site explains the two names before save', async () => {
  const {w} = await mountAt('/records/workspace/locations');
  await btn(w, 'Add location').trigger('click');
  await settle();
  expect(w.find('[data-test=weekly-off-help]').text()).toContain('does not guess Sunday');
  expect(w.find('[data-test=clra-parties-help]').exists()).toBe(false);
  await w.find('input[type=checkbox][value=contractor_site]').setValue(true);
  expect(w.find('[data-test=clra-parties-help]').text()).toContain('principal employer');
  expect(w.find('[data-test=clra-parties-help]').text()).toContain('contractor');
  w.unmount();
});

test('Save & add locations makes the new company the active client', async () => {
  const ctx = {entity_id: 'ent-old', location_ids: [], period: '2026-09'};
  const {w, mock} = await mountAt('/records/workspace/organizations/new', {routes: {
    'GET /entities': () => ok(200, {items: [{id: 'ent-old', name: 'Old Client', code: 'OLD', kind: 'client', status: 'active'}]}),
    'POST /entities': ({body}) => ok(201, {id: 'ent-new', name: body.name, code: body.code, version: 1}),
    'GET /me/context': () => ok(200, {context: {...ctx}, entity: null, entities: [], locations: [], periods: ['2026-09'], org_kind: 'consultant', requires_client: true, client_required: false}),
    'PUT /me/context': ({body}) => { Object.assign(ctx, body); return ok(200, {context: {...ctx}, entity: {id: ctx.entity_id, name: 'New Client'}, entities: [], locations: [], periods: ['2026-09'], org_kind: 'consultant'}); },
  }, orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_admin', capabilities: [...READ, 'organization.manage', 'context.set', 'client.manage']}});
  await w.find('#cf-code').setValue('NEW01');
  await w.find('#cf-name').setValue('New Client Pvt Ltd');
  await w.find('#cf-address').setValue('Synthetic address');
  await w.find('[data-test=save-locations]').trigger('click');
  await settle();
  const put = apiCalls(mock, 'PUT', '/me/context');
  expect(put.length).toBeGreaterThan(0);
  expect(JSON.parse(put.at(-1).body).entity_id).toBe('ent-new');
  expect(window.location.pathname).toBe('/records/workspace/organizations/ent-new/locations/upload');
  w.unmount();
});

test('client approver menu is the inbox, not upload or a register run', async () => {
  const caps = [...READ, 'approval.decide', 'activity.read', 'task.read', 'insights.read'];
  const {w} = await mountAt('/records/workspace/approvals', {me: {workspace: 'review', role: 'client_approver', role_label: 'Client approver', capabilities: caps}, routes: {
    'GET /approvals': () => ok(200, {approvals: [], counts: {pending_for_me: 0}}),
    'GET /requests': () => ok(200, {requests: []}),
  }});
  const labels = w.findAll('.r-nav-label').map(n => n.text());
  expect(labels).toContain('My approvals');
  expect(labels.join(' ')).not.toContain('Upload');
  expect(labels).not.toContain('Run details and scope');
  expect(w.findAll('.r-ms-sc, .r-nav-label').map(n => n.text()).join(' ')).not.toContain('Prepare a return');
  w.unmount();
});

test('an auditor does not get Run the checks, Continue to Source review or Continue to Processing', async () => {
  const me = {workspace: 'audit', role: 'auditor', role_label: 'Auditor / read only', capabilities: READ};
  let {w} = await mountAt('/records/workspace/runs/new/sources', {me});
  expect(w.text()).not.toContain('Continue to Source review');
  expect(w.find('button[data-step=source-review]').attributes('disabled')).toBeDefined();
  expect(w.find('button[data-step=validation]').attributes('disabled')).toBeDefined();
  expect(w.find('button[data-step=processing]').attributes('disabled')).toBeDefined();
  w.unmount();
  ({w} = await mountAt('/records/workspace/runs/b-9/approval', {me, bundles: [{id: 'b-9', status: 'done', request: {}, created_at: '2026-10-01T00:00:00Z'}]}));
  expect(w.text()).not.toContain('Continue to Processing');
  w.unmount();
  ({w} = await mountAt('/records/workspace/runs/new/validation', {me}));
  expect(w.find('[data-test=checks-readonly]').exists()).toBe(true);
  expect(w.find('button[type=submit]').exists()).toBe(false);
  w.unmount();
});

test('sign out fetches a CSRF token when the tab has none, then posts logout with it', async () => {
  const {w, mock} = await mountAt('/records/workspace');
  session.csrf = '';
  await btn(w, 'Sign out').trigger('click');
  await settle();
  const out = apiCalls(mock, 'POST', '/auth/logout');
  expect(out).toHaveLength(1);
  expect(out[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(window.location.pathname).toBe('/records');
  w.unmount();
});

test('admin lists show an error with retry, then the loaded list', async () => {
  let fail = true;
  const {w} = await mountAt('/records/workspace/admin/dashboard', {me: {workspace: 'administration', role: 'platform_admin', capabilities: [...READ, 'admin.dashboard']}, routes: {
    'GET /admin/dashboard': () => fail ? ok(500, {error: 'dashboard unavailable', code: 'internal'}) : ok(200, {coverage: {formats: 2, acts: 1, states: 1, unbound_columns: 0}, missing_templates: [], releases: {pending: [], published: 0}, operations: {active_jobs: 0, failed_items_24h: 0, intake: {intake_paused: false}}, privacy: {pending_delete_requests: 0, legal_holds: 0, active_support_grants: 0}, configs: {}, tenants: {by_kind: {}, users: 0}, audit: {chain_ok: true, files: 0}, note: ''}),
  }});
  expect(w.find('[data-test=dash-error]').text()).toContain('could not be loaded');
  fail = false;
  await w.find('[data-test=dash-retry]').trigger('click');
  await settle();
  expect(w.find('[data-test=dash-error]').exists()).toBe(false);
  expect(w.text()).toContain('formats in the library');
  w.unmount();
});
