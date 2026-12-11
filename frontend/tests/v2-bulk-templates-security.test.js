// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Decisions 7 and 8 (Pratik, 11 Dec 2026): the two location templates are
// labelled apart, and system administrators see Security & session flags.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle} from '../src/v2/testing/harness.js';
import {session, setActing} from '../src/v2/api.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { setActing(null); session.actingEnded = false; vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'organization.manage', 'location.read', 'location.manage', 'context.set'];
const me = {me: {workspace: 'company', role: 'company_admin', role_label: 'Company administrator', capabilities: CAPS, location_ids: []}};

function routes(extra = {}) {
  const ent = {id: 'ent-a', org_id: 'org-1', kind: 'company', name: 'Synthetic Co', code: 'SYN', is_default: true, status: 'active', version: 1, registrations: {}, stats: {}, location_ids: []};
  return {
    'GET /entities': () => ok(200, {items: [ent], default_entity_id: 'ent-a', active_entity_id: 'ent-a'}),
    'GET /me/context': () => ok(200, {context: {entity_id: 'ent-a', location_ids: [], period: ''}, entity: ent, entities: [ent], locations: [], periods: [], requires_client: false, client_required: false, org_kind: 'company'}),
    'GET /entities/:id/locations': () => ok(200, {entity: ent, items: [], activity_types: ['office'], headcount_bands: ['10-19'], scenario_tags: [], industry_tags: [], establishment_types: ['shop'], location_code_hint: 'x', se_hint: 'y'}),
    ...extra,
  };
}

test('bulk upload screen tells the Onboarding workbook from the single-company Locations & Weekly offs sheet', async () => {
  const posts = [];
  const {w} = await mountAt('/records/workspace/organizations/ent-a/locations/upload', {routes: routes({
    'POST /entities/:id/locations/upload': ({params}) => { posts.push(params.id); return ok(201, {message: 'Locations uploaded. Confirm jurisdiction mapping next.', items: [], counts: {added: 1}}); }}), ...me});
  await settle();
  expect(w.find('[data-test=onboarding-template]').text()).toBe('Download Onboarding workbook template');
  expect(w.text()).toContain('Onboarding workbook (many companies)');
  const one = w.find('[data-test=single-company-upload]');
  expect(one.text()).toContain('Single company: Locations & Weekly offs sheet');
  expect(one.text()).toContain('2nd-4th-sat');
  expect(one.text()).toContain('cannot add contractors');
  expect(w.find('[data-test=locations-template]').text()).toContain('Locations & Weekly offs template');
  expect(w.find('[data-test=one-upload]').element.disabled).toBe(true);
  const input = w.find('[data-test=one-file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['x'], 'locs.xlsx')], configurable: true});
  await input.trigger('change'); await settle();
  expect(w.find('[data-test=one-upload]').element.disabled).toBe(false);
  await w.find('[data-test=one-upload]').trigger('click'); await settle();
  expect(posts).toEqual(['ent-a']);
  expect(w.find('[data-test=one-result]').text()).toContain('Locations uploaded');
});

test('single-company upload shows the server\'s row errors', async () => {
  const {w} = await mountAt('/records/workspace/organizations/ent-a/locations/upload', {routes: routes({
    'POST /entities/:id/locations/upload': () => ok(422, {error: '1 problem', code: 'invalid_upload', errors: ['Locations row 2, Weekly Off: Weekly Off "2nd-4th-sat" is not accepted on the Locations sheet']})}), ...me});
  await settle();
  const input = w.find('[data-test=one-file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['x'], 'locs.xlsx')], configurable: true});
  await input.trigger('change'); await settle();
  await w.find('[data-test=one-upload]').trigger('click'); await settle();
  expect(w.find('[data-test=one-errors]').text()).toContain('not accepted on the Locations sheet');
});

test('onboarding page labels the single-company template apart from the bulk upload', async () => {
  const {w} = await mountAt('/records/workspace/onboarding', {routes: routes(), ...me});
  await settle();
  const t = w.text();
  expect(t).not.toContain('Download location template');
  if (w.find('[data-test=onb-loc-template]').exists()) expect(w.find('[data-test=onb-loc-template]').text()).toContain('single-company Locations & Weekly offs template');
});

const platformMe = caps => ({me: {workspace: 'administration', role: 'platform_admin', role_label: 'System administrator', org_kind: 'platform', capabilities: ['workspace.read', ...caps], location_ids: []}});
const ops = () => ok(200, {generated_at: new Date().toISOString(), can_manage: true, intake: {intake_paused: false}, queues: [], per_org: [], objectives: {note: 'n', active_jobs_per_org_limit: 3}, jobs: [], failures: []});
const sec = (o = {}) => ({secure_cookies: false, secure_cookies_source: 'environment', secure_cookies_env: false, same_site: 'strict', same_site_options: ['strict', 'lax'], request_is_https: true, env_var: 'RECORDS_SECURE_COOKIES', updated_by: '', updated_at: null, ...o});

test('Admin Settings: a system administrator toggles secure cookies and SameSite, and can reset', async () => {
  const puts = [];
  let state = sec();
  const {w} = await mountAt('/records/workspace/admin/operations', {routes: {
    'GET /admin/operations': ops, 'GET /admin/branding': () => ok(200, {orgs: []}),
    'GET /admin/security-settings': () => ok(200, state),
    'PUT /admin/security-settings': ({body}) => {
      puts.push(body);
      state = body.reset ? sec() : sec({secure_cookies: body.secure_cookies ?? state.secure_cookies, same_site: body.same_site ?? state.same_site, secure_cookies_source: 'setting', updated_by: 'sys@records.example', updated_at: new Date().toISOString()});
      return ok(200, state);
    }}, ...platformMe(['operations.read', 'operations.manage', 'branding.manage', 'security.manage'])});
  await settle();
  const box = w.find('[data-test=security-settings]');
  expect(box.text()).toContain('Security & session flags');
  expect(box.find('[data-test=sec-https-note]').text()).toContain('Secure cookies work only over HTTPS');
  expect(box.find('[data-test=sec-source]').text()).toContain('RECORDS_SECURE_COOKIES=false');
  const sw = box.find('[data-test=sec-secure]');
  expect(sw.element.checked).toBe(false);
  sw.element.checked = true; await sw.trigger('change'); await settle();
  expect(puts[0]).toEqual({secure_cookies: true});
  expect(w.find('[data-test=sec-notice]').text()).toContain('Secure cookies are on');
  expect(w.find('[data-test=sec-source]').text()).toContain('Set here by sys@records.example');
  const sel = w.find('[data-test=sec-samesite]');
  sel.element.value = 'lax'; await sel.trigger('change'); await settle();
  expect(puts[1]).toEqual({same_site: 'lax'});
  await w.find('[data-test=sec-reset]').trigger('click'); await settle();
  expect(puts[2]).toEqual({reset: true});
  expect(w.find('[data-test=sec-source]').text()).toContain('Default from the server');
});

test('Admin Settings: the server\'s HTTPS refusal is shown; roles without security.manage do not see the section', async () => {
  const {w} = await mountAt('/records/workspace/admin/operations', {routes: {
    'GET /admin/operations': ops, 'GET /admin/security-settings': () => ok(200, sec({request_is_https: false})),
    'PUT /admin/security-settings': () => ok(422, {error: 'Secure cookies need HTTPS. This request arrived over plain HTTP.', code: 'secure_cookies_needs_https', fields: {secure_cookies: 'Open Records on https:// to turn this on.'}})},
    ...platformMe(['operations.read', 'security.manage'])});
  await settle();
  expect(w.find('[data-test=sec-https-note]').text()).toContain('plain HTTP');
  const sw = w.find('[data-test=sec-secure]');
  sw.element.checked = true; await sw.trigger('change'); await settle();
  expect(w.text()).toContain('Secure cookies need HTTPS');
  expect(w.find('[data-test=sec-secure]').element.checked).toBe(false);
  w.unmount();
  const r = await mountAt('/records/workspace/admin/operations', {routes: {'GET /admin/operations': ops}, ...platformMe(['operations.read'])});
  await settle();
  expect(r.w.text()).not.toContain('Security & session flags');
});

// G-03: the drop zone is a <label>; inline, its padding does not make room and it
// painted over the heading above it. It must be a block box.
test('bulk upload drop zones are block boxes, so they cannot overlap their headings', async () => {
  const {readFileSync} = await import('node:fs');
  const css = readFileSync('src/v2/org/org.css', 'utf8'); // vitest runs from frontend/
  const rule = css.match(/\.o-drop\{([^}]*)\}/);
  expect(rule).toBeTruthy();
  expect(rule[1]).toMatch(/display:\s*block/);
});

// G-02: the Karma desk's system administrator and vertical head sign in under a
// consultant organisation. They get the working session flags and no request
// to a platform-only route (those answer 403 outside the platform org).
const deskMe = caps => ({me: {workspace: 'administration', role: 'platform_admin', role_label: 'System administrator', org_kind: 'consultant', capabilities: ['workspace.read', ...caps], location_ids: []}});

test('Admin Settings: a security.manage holder in a consultant org sees working flags and makes no platform-only request', async () => {
  const calls = [];
  const trace = (key, fn) => (req) => { calls.push(key); return fn(req); };
  const {w} = await mountAt('/records/workspace/admin/operations', {routes: {
    'GET /admin/operations': trace('ops', () => ok(403, {error: 'this view is for the platform organisation\'s administrators', code: 'platform_org_only'})),
    'GET /admin/branding': trace('branding', () => ok(403, {error: 'this view is for the platform organisation\'s administrators', code: 'platform_org_only'})),
    'GET /admin/security-settings': trace('security', () => ok(200, sec()))},
    ...deskMe(['operations.read', 'operations.manage', 'branding.manage', 'security.manage'])});
  await settle();
  expect(calls).toEqual(['security']);
  expect(w.find('[data-test=security-settings]').text()).toContain('Security & session flags');
  expect(w.find('[data-test=sec-secure]').exists()).toBe(true);
  expect(w.find('[data-test=ops-platform-only]').exists()).toBe(true);
  expect(w.text()).not.toContain('platform_org_only');
  expect(w.text()).not.toContain('Register watermark per client');
});

test('Admin Settings: without security.manage nothing is requested from /admin/security-settings, in any organisation', async () => {
  for (const meFor of [deskMe, platformMe]) {
    const calls = [];
    const {w} = await mountAt('/records/workspace/admin/operations', {routes: {
      'GET /admin/operations': () => { calls.push('ops'); return ops(); },
      'GET /admin/security-settings': () => { calls.push('security'); return ok(403, {error: 'forbidden', code: 'forbidden'}); }},
      ...meFor(['operations.read'])});
    await settle();
    expect(calls).not.toContain('security');
    expect(w.text()).not.toContain('Security & session flags');
    w.unmount();
  }
});
