// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream K: Settings and decisions (ADM-SET-01) and the UAT banner. Mocked API.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {resetEnvSettings} from '../src/v2/settings.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetEnvSettings(); });

const json = (status, body) => ({status, body, headers: {}});
const me = (role, caps, org = {id: 'org-p', name: 'Records platform (synthetic)', kind: 'platform'}, workspace = 'administration') => ({
  'GET /me': () => json(200, {user: {id: 'u-' + role, name: role, email: role + '.demo@records.example'}, org, csrf: 'csrf-token-1',
    subscription: {tier: 'free', status: 'trial', trial_bundles_left: 0, entitlements: []}, role, role_label: role, workspace, org_kind: org.kind,
    capabilities: ['workspace.read', ...caps], location_ids: []}),
});

const sla = (over = {}) => ({key: 'tasks.sla_days', area: 'Tasks and SLA', label: 'Task due days by severity', description: 'Days to due.', kind: 'editable', class: 'org_preference',
  sensitive: false, decision: null, scopes: ['platform', 'environment', 'org'], read_by: 'platform/tasks.go', can_edit: {platform: true, environment: true, org: true},
  schema: {type: 'int_map', unit: 'days', min: 1, max: 90, keys: ['critical', 'high', 'medium', 'low']}, default: {critical: 2, high: 5, medium: 10, low: 20},
  effective: {value: {critical: 3, high: 5, medium: 10, low: 20}, source: 'environment', scope_id: 'uat', set_by: 'admin@x', set_at: '2026-10-19T10:00:00Z'},
  layers: {platform: null, environment: {uat: {value: {critical: 3, high: 5, medium: 10, low: 20}}, prod: null}}, scheduled: [], pending: [], ...over});
const tiers = (over = {}) => ({key: 'validation.rule_overrides', area: 'Validation and plans', label: 'Rule tier, severity and on/off overrides', description: 'Moves a rule.', kind: 'editable',
  class: 'business', sensitive: true, decision: {id: 'D-020', title: 'Validation tiers stay as built; recorded departure from BRD R10'}, scopes: ['platform', 'environment'],
  read_by: 'compFor', can_edit: {platform: true, environment: true}, schema: {type: 'rule_overrides', tiers: ['free', 'basic', 'premium', 'platinum'], severities: ['critical', 'error', 'warning', 'info']},
  default: {}, effective: {value: {}, source: 'default'}, layers: {}, scheduled: [], pending: [], ...over});
const regime = {key: 'regime.labour_codes_commencement', area: 'Regime and legal data', label: 'Labour Codes commencement (old-law cut-over)', description: 'Changed only through a release.',
  kind: 'governed', class: 'legal', sensitive: false, decision: {id: 'D-015', title: 'Register format regime'}, scopes: null, can_edit: {}, link: '/records/workspace/governance/rules', link_label: 'Legal sources and rules (GOV02)',
  governed: {available: true, versions: [{jurisdiction: 'Central', category: '', value: '2025-11-21', effective_from: '2025-11-21', effective_to: '', state: 'in_force', provenance: {status: 'corroborated_secondary'}}], how_to_change: 'Propose in GOV02.'}, pending: []};

function platformState(extra = {}) {
  return {environment: 'uat', environments: ['uat', 'prod'], org_id: '', platform: true, can_approve: true, areas: ['Validation and plans', 'Tasks and SLA', 'Regime and legal data'],
    items: [tiers(), sla(), regime], pending: [], ...extra};
}

test('ADM-SET-01: grouped by area with the effective value, its source, the decision link and governed legal data read-only', async () => {
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('platform_admin', ['settings.read', 'settings.propose', 'settings.write', 'settings.approve']),
    'GET /settings': () => json(200, platformState())}});
  await vi.waitFor(() => expect(w.find('[data-key="tasks.sla_days"]').exists()).toBe(true), {timeout: 8000}); // the page is code-split
  expect(w.find('h1').text()).toBe('Settings and decisions');
  expect(w.find('[data-test=env]').text()).toBe('UAT');
  const h2 = w.findAll('h2').map(x => x.text());
  expect(h2).toEqual(expect.arrayContaining(['Validation and plans', 'Tasks and SLA', 'Regime and legal data']));
  const slaCard = w.find('[data-key="tasks.sla_days"]');
  expect(slaCard.find('[data-test=effective]').text()).toContain('critical 3, high 5, medium 10, low 20');
  expect(slaCard.find('[data-test=effective]').text()).toContain('environment UAT');
  expect(w.find('[data-key="validation.rule_overrides"] [data-test=decision]').text()).toContain('D-020');
  const legal = w.find('[data-key="regime.labour_codes_commencement"]');
  expect(legal.text()).toContain('2025-11-21');
  expect(legal.text()).toContain('Legal sources and rules (GOV02)');
  expect(legal.findAll('button').some(b => b.text() === 'Change')).toBe(false);
  // search narrows by decision id
  await w.find('input[aria-label="Search settings"]').setValue('D-015');
  expect(w.find('[data-key="tasks.sla_days"]').exists()).toBe(false);
  expect(w.find('[data-key="regime.labour_codes_commencement"]').exists()).toBe(true);
  w.unmount();
});

test('ADM-SET-01: edit validates the range before sending, previews, and saves with reason and decision note', async () => {
  const puts = [];
  const {w, mock} = await mountAt('/records/workspace/admin/settings', {routes: {...me('platform_admin', ['settings.read', 'settings.propose', 'settings.write']),
    'GET /settings': () => json(200, platformState()),
    'POST /settings/tasks.sla_days/preview': ({body}) => json(200, {valid: true, value: body.value, impact: {due_if_created_today: {critical: '2026-10-27'}, note: 'Applies to new tasks.'}}),
    'PUT /settings/tasks.sla_days': ({body}) => { puts.push(body); return json(200, {id: 'stc_1', status: 'applied'}); }}});
  await settle();
  const card = w.find('[data-key="tasks.sla_days"]');
  await card.findAll('button').find(b => b.text() === 'Change').trigger('click');
  await card.find('input[aria-label="critical"]').setValue(0);
  await btn(w, 'Check and preview').trigger('click'); await settle();
  expect(w.find('[data-test=field-error]').text()).toContain('from 1 to 90');
  expect(apiCalls(mock, 'POST', '/settings/tasks.sla_days/preview')).toHaveLength(0);
  await card.find('input[aria-label="critical"]').setValue(7);
  await btn(w, 'Check and preview').trigger('click'); await settle();
  expect(w.find('[data-test=preview]').text()).toContain('critical 2026-10-27');
  await btn(w, 'Save change').trigger('click'); await settle();
  expect(w.find('[data-test=field-error]').text()).toContain('Say why');
  expect(puts).toHaveLength(0);
  await card.find('input[aria-label="Reason"]').setValue('Weekly team cadence');
  await card.find('select[aria-label="Scope"]').setValue('environment');
  await btn(w, 'Save change').trigger('click'); await settle();
  expect(puts[0]).toMatchObject({scope: 'environment', scope_id: 'uat', reason: 'Weekly team cadence', value: {critical: 7, high: 5, medium: 10, low: 20}});
  expect(w.text()).toContain('change applied');
  w.unmount();
});

test('ADM-SET-01: a sensitive tier change shows counts per plan, is requested, and a checker approves it', async () => {
  let state = platformState();
  const decisions = [];
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('compliance_checker', ['settings.read', 'settings.approve', 'settings.propose', 'settings.write']),
    'GET /settings': () => json(200, state),
    'POST /settings/validation.rule_overrides/preview': () => json(200, {valid: true, impact: {rules_per_plan_before: {free: 120, basic: 180, premium: 280, platinum: 287},
      rules_per_plan_after: {free: 121, basic: 181, premium: 280, platinum: 287}, changed_rules: [{id: 'MINW-001'}], note: 'cumulative'}}),
    'PUT /settings/validation.rule_overrides': ({body}) => {
      state = platformState({pending: [{id: 'stc_9', key: 'validation.rule_overrides', scope: 'platform', scope_id: '', old: null, new: body.value, reason: body.reason, decision_note: body.decision_note, requested_by: 'author.demo@records.example', status: 'pending'}]});
      return json(202, {id: 'stc_9', status: 'pending'});
    },
    'POST /settings/changes/stc_9/decision': ({body}) => { decisions.push(body); state = platformState(); return json(200, {id: 'stc_9', status: 'applied'}); }}});
  await settle();
  const card = w.find('[data-key="validation.rule_overrides"]');
  await card.findAll('button').find(b => b.text() === 'Change').trigger('click');
  await btn(w, 'Add rule').trigger('click');
  await card.find('input[aria-label="Rule id 1"]').setValue('MINW-001');
  await card.find('select[aria-label="Tier 1"]').setValue('free');
  await btn(w, 'Check and preview').trigger('click'); await settle();
  const rows = w.find('[data-test=preview]').findAll('tbody tr').map(r => r.text());
  expect(rows[0]).toBe('free120121');
  await card.find('input[aria-label="Reason"]').setValue('UAT trial of MW on Free');
  await card.find('textarea[aria-label="Decision note"]').setValue('Owner asked during UAT');
  expect(card.text()).toContain('Decision note for D-020');
  await btn(w, 'Request change').trigger('click'); await settle();
  expect(w.text()).toContain('waits for approval by a second person');
  expect(w.find('[data-test=pending]').text()).toContain('Owner asked during UAT');
  await btn(w, 'Approve').trigger('click'); await settle();
  expect(decisions[0]).toMatchObject({decision: 'approve'});
  expect(w.text()).toContain('Approved: validation.rule_overrides is now in force.');
  w.unmount();
});

test('ADM-SET-01: history compares two versions and rolls back with a reason', async () => {
  const items = [
    {id: 'stc_2', key: 'tasks.sla_days', scope: 'platform', scope_id: '', action: 'set', old: {critical: 3, high: 5, medium: 10, low: 20}, new: {critical: 4, high: 5, medium: 10, low: 20}, reason: 'second', requested_by: 'a@x', status: 'applied', requested_at: '2026-10-19T10:00:00Z'},
    {id: 'stc_1', key: 'tasks.sla_days', scope: 'platform', scope_id: '', action: 'set', old: null, new: {critical: 3, high: 5, medium: 10, low: 20}, reason: 'first', decision_note: 'pilot', decision: {id: 'D-020'}, requested_by: 'a@x', status: 'applied', requested_at: '2026-10-18T10:00:00Z'},
  ];
  const rb = [];
  vi.stubGlobal('prompt', () => 'pilot feedback');
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('platform_admin', ['settings.read', 'settings.propose', 'settings.write']),
    'GET /settings': () => json(200, platformState()),
    'GET /settings/tasks.sla_days/history': () => json(200, {key: 'tasks.sla_days', items}),
    'POST /settings/changes/stc_2/rollback': ({body}) => { rb.push(body); return json(200, {id: 'stc_3', status: 'applied', rollback_of: 'stc_2'}); }}});
  await settle();
  const card = w.find('[data-key="tasks.sla_days"]');
  await card.findAll('button').find(b => b.text() === 'History').trigger('click'); await settle();
  expect(w.find('[data-test=history]').text()).toContain('first · D-020: pilot');
  await w.find('input[aria-label="Compare stc_1"]').trigger('change');
  await w.find('input[aria-label="Compare stc_2"]').trigger('change');
  const cmp = w.find('[data-test=compare]').findAll('pre').map(p => p.text());
  expect(cmp[0]).toContain('"critical": 3');
  expect(cmp[1]).toContain('"critical": 4');
  await w.find('[data-test=history]').findAll('button').find(b => b.text() === 'Roll back').trigger('click'); await settle();
  expect(rb[0]).toEqual({reason: 'pilot feedback'});
  expect(w.text()).toContain('Rolled back');
  w.unmount();
});

test('ADM-SET-01: export, compare and apply an import into production', async () => {
  const doc = {format: 'records.settings.v1', values: {'tasks.due_soon_days': 2}};
  const imports = [];
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('platform_admin', ['settings.read', 'settings.propose', 'settings.write']),
    'GET /settings': () => json(200, platformState()),
    'GET /settings/export': () => json(200, doc),
    'POST /settings/import': ({body}) => { imports.push(body); return json(200, {applied: body.apply, invalid: 0, items: [{key: 'tasks.due_soon_days', status: body.apply ? 'applied' : 'change', current: null, incoming: 2}]}); }}});
  await settle();
  const io = w.find('[data-test=io]');
  await io.findAll('button').find(b => b.text() === 'Export JSON').trigger('click'); await settle();
  expect(io.find('textarea[aria-label="Import JSON"]').element.value).toContain('records.settings.v1');
  await io.findAll('button').find(b => b.text() === 'Compare').trigger('click'); await settle();
  expect(imports[0]).toMatchObject({scope: 'environment', scope_id: 'prod', apply: false});
  expect(w.find('[data-test=import-result]').text()).toContain('change');
  const apply = io.findAll('button').find(b => b.text() === 'Apply import');
  expect(apply.element.disabled).toBe(true);
  await io.find('input[aria-label="Import reason"]').setValue('Promote UAT decisions');
  await apply.trigger('click'); await settle();
  expect(imports[1]).toMatchObject({apply: true, reason: 'Promote UAT decisions', document: doc});
  w.unmount();
});

test('tenant administrator: sees only per-organisation settings, no export; UAT banner lists differences', async () => {
  const state = {environment: 'uat', environments: ['uat', 'prod'], org_id: 'org-a', platform: false, can_approve: false, areas: ['Tasks and SLA'],
    items: [sla({can_edit: {org: true}, layers: {org: null}, effective: {value: {critical: 2, high: 5, medium: 10, low: 20}, source: 'default'}})], pending: []};
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('company_admin', ['settings.read', 'settings.propose', 'task.manage'], {id: 'org-a', name: 'Synthetic Co', kind: 'company'}, 'company'),
    'GET /settings': () => json(200, state),
    'GET /settings/environment': () => json(200, {environment: 'uat', public: {}, banner: {text: 'UAT environment: synthetic test data only.', differs: [{key: 'tasks.sla_days', label: 'Task due days by severity', value: {critical: 3}, prod_value: {critical: 2}}]}})}});
  await settle();
  expect(w.find('[data-test=io]').exists()).toBe(false);
  expect(w.find('[data-key="tasks.sla_days"] [data-test=effective]').text()).toContain('platform default');
  const banner = w.find('[data-test=uat-banner]');
  expect(banner.text()).toContain('UAT environment: synthetic test data only.');
  await banner.find('button').trigger('click');
  expect(banner.text()).toContain('production {"critical":2}');
  await w.find('[data-key="tasks.sla_days"]').findAll('button').find(b => b.text() === 'Change').trigger('click');
  expect(w.find('select[aria-label="Scope"]').findAll('option').map(o => o.text())).toEqual(['This organisation']);
  w.unmount();
});

test('a role without settings.read gets the no-access state; no banner outside UAT', async () => {
  const {w, mock} = await mountAt('/records/workspace/admin/settings', {routes: {...me('company_user', ['task.read'], {id: 'org-a', name: 'Synthetic Co', kind: 'company'}, 'company'),
    'GET /settings/environment': () => json(200, {environment: 'prod', public: {}, banner: null})}});
  await settle();
  expect(apiCalls(mock, 'GET', '/settings')).toHaveLength(0);
  expect(w.find('[data-test=io]').exists()).toBe(false);
  expect(w.find('[data-test=uat-banner]').exists()).toBe(false);
  w.unmount();
});

const emailProvider = {key: 'providers.email', area: 'Providers', label: 'Email', description: 'Sends reminders.', kind: 'editable', class: 'business', sensitive: true, decision: null,
  scopes: ['platform', 'environment'], read_by: 'the Email adapter', can_edit: {platform: true, environment: true}, default: {enabled: false, mode: 'smtp', fields: {}},
  effective: {value: {enabled: false, mode: 'smtp', fields: {}}, source: 'default'}, layers: {}, scheduled: [], pending: [],
  schema: {type: 'provider', secret_reference_help: 'A reference, never the secret.', provider: {id: 'email', label: 'Email', modes: ['smtp', 'api'], adapter: 'wired',
    where: 'From your email service.', decision: 'Owner approval of live sending.', test: 'Connects to the SMTP host.',
    fields: [{name: 'host', label: 'SMTP host', kind: 'host', env: 'RECORDS_SMTP_HOST', modes: ['smtp'], required: true, help: 'Host.'},
      {name: 'password', label: 'SMTP password', kind: 'secret', env: 'RECORDS_SMTP_PASSWORD', modes: ['smtp'], required: true, help: 'Reference.'},
      {name: 'api_key', label: 'Email API key', kind: 'secret', modes: ['api'], required: true, help: 'Reference.'},
      {name: 'from', label: 'From address', kind: 'email', env: 'RECORDS_SMTP_FROM', required: true, help: 'Sender.'}]}}};

test('Providers: inline help, secrets as references only, test connection, then a change that waits for approval', async () => {
  const tests = [], puts = [];
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('platform_admin', ['settings.read', 'settings.propose', 'settings.write', 'settings.approve']),
    'GET /settings': () => json(200, {...platformState(), areas: ['Providers'], items: [emailProvider]}),
    'POST /settings/providers/email/test': ({body}) => { tests.push(body); return json(200, {ok: true, sent: false, checks: [{name: 'connect', ok: true, detail: 'reached smtp.records.example:587'}, {name: 'send', ok: true, detail: 'not sent: live sending is not approved'}]}); },
    'PUT /settings/providers.email': ({body}) => { puts.push(body); return json(202, {id: 'stc_p', status: 'pending'}); }}});
  await vi.waitFor(() => expect(w.find('[data-key="providers.email"]').exists()).toBe(true), {timeout: 8000});
  const card = w.find('[data-key="providers.email"]');
  expect(card.find('[data-test=provider-help]').text()).toContain('Owner approval of live sending.');
  expect(card.find('[data-test=provider-help]').text()).toContain('Adapter in this build');
  await card.findAll('button').find(b => b.text() === 'Change').trigger('click');
  await card.find('input[aria-label="Provider on"]').setValue(true);
  await card.find('input[aria-label="SMTP host"]').setValue('smtp.records.example');
  await card.find('input[aria-label="From address"]').setValue('records@records.example');
  expect(card.find('input[aria-label="Email API key"]').exists()).toBe(false); // fields follow the mode
  await card.find('input[aria-label="SMTP password"]').setValue('plain-secret');
  await btn(w, 'Test connection').trigger('click'); await settle();
  expect(w.find('[data-test=field-error]').text()).toContain('never the secret itself');
  expect(tests).toHaveLength(0);
  await card.find('input[aria-label="SMTP password"]').setValue('env:RECORDS_SMTP_PASSWORD');
  await btn(w, 'Test connection').trigger('click'); await settle();
  expect(tests[0].value).toEqual({enabled: true, mode: 'smtp', fields: {host: 'smtp.records.example', password: 'env:RECORDS_SMTP_PASSWORD', from: 'records@records.example'}});
  expect(card.find('[data-test=provider-test]').text()).toContain('not sent: live sending is not approved');
  await card.find('select[aria-label="Scope"]').setValue('environment');
  await card.find('select[aria-label="Environment"]').setValue('prod');
  await card.find('input[aria-label="Reason"]').setValue('Go-live email');
  await btn(w, 'Request change').trigger('click'); await settle();
  expect(puts[0]).toMatchObject({scope: 'environment', scope_id: 'prod', value: {enabled: true, mode: 'smtp'}});
  expect(w.text()).toContain('waits for approval by a second person');
  w.unmount();
});

test('sign-in: a second step for enrolled users; a wrong code stays on the step, a recovery code signs in', async () => {
  const verifies = [];
  let signedIn = false;
  let mockRef = null;
  const user = {user: {id: 'u1', name: 'Asha', email: 'asha@example.com'}, org: {id: 'org-a', name: 'Synthetic Co', kind: 'company'}, csrf: 'c1',
    subscription: {tier: 'free', status: 'trial', entitlements: []}, role: 'company_admin', workspace: 'company', org_kind: 'company', capabilities: ['workspace.read'], location_ids: []};
  const {w, mock} = await mountAt('/records/sign-in', {authed: false, routes: {
    'GET /me': () => (signedIn ? json(200, user) : json(401, {code: 'unauthenticated', error: 'sign in required'})),
    'POST /auth/login': () => json(200, {mfa_required: true, challenge: 'a'.repeat(48), methods: ['totp', 'recovery', 'email_otp']}),
    'POST /auth/mfa/verify': ({body}) => { verifies.push(body); if (body.code === '1a2b-3c4d-5e6f') { signedIn = true; mockRef.state.authed = true; return json(200, {...user, mfa_method: 'recovery'}); } return json(401, {code: 'mfa_invalid_code', error: 'the code is not correct'}); }}});
  mockRef = mock;
  await w.find('#li-email').setValue('asha@example.com');
  await w.find('#li-password').setValue('correct horse battery');
  await w.find('form').trigger('submit'); await settle();
  expect(w.find('[data-test=mfa-step]').exists()).toBe(true);
  expect(w.text()).toContain('Email me a code');
  await w.find('[data-test=mfa-step] form, [data-test=mfa-step]').trigger('submit'); await settle();
  expect(w.text()).toContain('Enter the 6-digit code.');
  await w.find('#li-mfa').setValue('123456');
  await w.find('[data-test=mfa-step]').trigger('submit'); await settle();
  expect(w.text()).toContain('The code is not correct.');
  await btn(w, 'Use a recovery code').trigger('click');
  await w.find('#li-mfa').setValue('1a2b-3c4d-5e6f');
  await w.find('[data-test=mfa-step]').trigger('submit'); await settle(20);
  expect(verifies.map(v => v.code)).toEqual(['123456', '1a2b-3c4d-5e6f']);
  expect(verifies[0].challenge).toHaveLength(48);
  expect(window.location.pathname).not.toBe('/records/sign-in');
  w.unmount();
});

test('CL-SEC-01: enrol by QR or key, confirm, keep recovery codes; the prompt shows while required and not enrolled', async () => {
  let st = {enrolled: false, required: true, enforced: false, policy: 'required_for_sensitive', recovery_remaining: 0, methods: ['totp', 'recovery']};
  const confirms = [];
  const {w} = await mountAt('/records/workspace/account/security', {routes: {...me('company_admin', ['account.security'], {id: 'org-a', name: 'Synthetic Co', kind: 'company'}, 'company'),
    'GET /auth/mfa': () => json(200, st),
    'POST /auth/mfa/enrol': () => json(200, {secret: 'JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP', otpauth_uri: 'otpauth://totp/x', qr_svg: '<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0h1v1h-1z"/></svg>', issuer: 'ComplyMgmt Records', account: 'company_admin.demo@records.example'}),
    'POST /auth/mfa/enrol/confirm': ({body}) => { confirms.push(body); if (body.code !== '492039') return json(422, {code: 'mfa_invalid_code', error: 'bad', fields: {code: 'bad'}}); st = {...st, enrolled: true, recovery_remaining: 10}; return json(200, {enrolled: true, recovery_codes: ['aaaa-bbbb-cccc', 'dddd-eeee-ffff']}); }}});
  await vi.waitFor(() => expect(w.find('[data-test=mfa-status]').exists()).toBe(true), {timeout: 8000});
  expect(w.find('[data-test=mfa-prompt]').text()).toContain('requires two-factor sign-in');
  await btn(w, 'Set up an authenticator app').trigger('click'); await settle();
  expect(w.find('[data-test=mfa-qr]').attributes('src')).toMatch(/^data:image\/svg\+xml/);
  expect(w.find('[data-test=mfa-key]').text()).toBe('JBSW Y3DP EHPK 3PXP JBSW Y3DP EHPK 3PXP');
  await w.find('input[aria-label="Code from the app"]').setValue('12');
  await btn(w, 'Turn on').trigger('click'); await settle();
  expect(confirms).toHaveLength(0);
  await w.find('input[aria-label="Code from the app"]').setValue('111111');
  await btn(w, 'Turn on').trigger('click'); await settle();
  expect(w.text()).toContain('The code is not correct');
  await w.find('input[aria-label="Code from the app"]').setValue('492039');
  await btn(w, 'Turn on').trigger('click'); await settle();
  expect(w.find('[data-test=mfa-codes]').text()).toContain('aaaa-bbbb-cccc');
  expect(w.find('[data-test=mfa-status]').text()).toContain('On');
  expect(w.text()).toContain('cannot be turned off');
  w.unmount();
});

const uploadCap = (over = {}) => ({key: 'uploads.max_bytes', area: 'Uploads', label: 'Payroll upload size', description: 'Largest file.', kind: 'editable', class: 'business', sensitive: true,
  decision: {id: 'D-028', title: 'Upload size: 50 MB default; only Karma raises it for an organisation'}, scopes: ['platform', 'environment', 'org'], read_by: 'uploads',
  schema: {type: 'int', unit: 'bytes', min: 1048576, max: 209715200}, default: 52428800, layers: {}, scheduled: [], pending: [], ...over});

test('D-028 tenant: sees the cap Karma set for the organisation, cannot change it, can ask Karma for more', async () => {
  const requests = [];
  const state = {environment: '', environments: ['uat', 'prod'], org_id: 'org-a', platform: false, can_approve: false, areas: ['Uploads'],
    items: [uploadCap({can_edit: {}, effective: {value: 104857600, source: 'org', scope_id: 'org-a'}})], pending: []};
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('company_admin', ['settings.read', 'settings.propose', 'service.request'], {id: 'org-a', name: 'Synthetic Co', kind: 'company'}, 'company'),
    'GET /settings': () => json(200, state),
    'POST /service/requests': ({body}) => { requests.push(body); return json(201, {id: 'sr1', status: 'new'}); }}});
  await vi.waitFor(() => expect(w.find('[data-key="uploads.max_bytes"]').exists()).toBe(true), {timeout: 8000});
  const card = w.find('[data-key="uploads.max_bytes"]');
  expect(card.find('[data-test=effective]').text()).toContain('100 MB');
  expect(card.find('[data-test=effective]').text()).toContain('set by Karma for your organisation');
  expect(card.findAll('button').some(b => b.text() === 'Change')).toBe(false);
  await card.findAll('button').find(b => b.text() === 'Request a higher limit').trigger('click');
  await card.find('textarea[aria-label="Why a higher limit"]').setValue('Our March workbook is 140 MB.');
  await card.findAll('button').find(b => b.text() === 'Send to Karma').trigger('click'); await settle();
  expect(requests[0]).toMatchObject({type: 'other'});
  expect(requests[0].notes).toContain('Our March workbook is 140 MB.');
  expect(card.text()).toContain('Request sent to Karma');
  w.unmount();
});

test('D-028 platform: Karma picks an organisation and requests its higher cap (sent for approval)', async () => {
  const puts = [];
  const state = {environment: 'uat', environments: ['uat', 'prod'], org_id: '', platform: true, can_approve: true, areas: ['Uploads'],
    items: [uploadCap({can_edit: {platform: true, environment: true, org: true}, effective: {value: 52428800, source: 'default'}})], pending: []};
  const {w} = await mountAt('/records/workspace/admin/settings', {routes: {...me('platform_admin', ['settings.read', 'settings.propose', 'settings.write', 'settings.approve']),
    'GET /settings': () => json(200, state),
    'GET /settings/orgs': () => json(200, {items: [{id: 'org-a', name: 'Synthetic Co', kind: 'company'}]}),
    'PUT /settings/uploads.max_bytes': ({body}) => { puts.push(body); return json(202, {id: 'stc_o', status: 'pending'}); }}});
  await vi.waitFor(() => expect(w.find('[data-key="uploads.max_bytes"]').exists()).toBe(true), {timeout: 8000});
  const card = w.find('[data-key="uploads.max_bytes"]');
  expect(card.find('[data-test=effective]').text()).toContain('50 MB');
  await card.findAll('button').find(b => b.text() === 'Change').trigger('click');
  await card.find('select[aria-label="Scope"]').setValue('org');
  await card.find('input[aria-label="Value"]').setValue(104857600);
  await card.find('input[aria-label="Reason"]').setValue('Large monthly workbook');
  await btn(w, 'Request change').trigger('click'); await settle();
  expect(w.find('[data-test=field-error]').text()).toContain('Choose the organisation.');
  await card.find('input[aria-label="Find an organisation"]').setValue('Synthetic');
  await card.find('input[aria-label="Find an organisation"]').trigger('change'); await settle();
  await card.find('select[aria-label="Organisation"]').setValue('org-a');
  await btn(w, 'Request change').trigger('click'); await settle();
  expect(puts[0]).toMatchObject({scope: 'org', scope_id: 'org-a', value: 104857600, reason: 'Large monthly workbook'});
  expect(w.text()).toContain('waits for approval by a second person');
  w.unmount();
});
