// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Layer 1 (security & DPDP): the DPDP & session controls card on Processing
// operations, beside Security & session flags, for security.manage holders.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle} from '../src/v2/testing/harness.js';
import {setActing} from '../src/v2/api.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { setActing(null); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const deskMe = caps => ({me: {workspace: 'administration', role: 'platform_admin', role_label: 'System administrator', org_kind: 'consultant', capabilities: ['workspace.read', ...caps], location_ids: []}});
const sec = () => ({secure_cookies: false, secure_cookies_source: 'environment', secure_cookies_env: false, same_site: 'strict', same_site_options: ['strict', 'lax'], request_is_https: true, env_var: 'RECORDS_SECURE_COOKIES'});
const pol = (o = {}) => ({source: 'default', erasure_modes: ['anonymize'], min_retention_days: 1095, max_retention_days: 3650, legal_hold: false, note: 'Statutory registers and wage records must be kept at least three years.',
  policy: {org_id: 'org_desk', payroll_retention_days: 1825, register_retention_days: 1825, erasure_mode: 'anonymize', dpo_email: '', ...o}});
const sessions = () => ({sessions: [
  {id: 'ses_a', current: true, device: 'Chrome on Windows', ip_prefix: '203.0.113.x', created_at: '2026-12-12T03:00:00Z', last_seen_at: '2026-12-12T04:00:00Z'},
  {id: 'ses_b', current: false, device: 'Safari on iOS', ip_prefix: '198.51.100.x', created_at: '2026-12-11T03:00:00Z', last_seen_at: '2026-12-11T05:00:00Z'}]});

test('DPDP & session controls: sessions, sign out others, policy save and validation, export and erase', async () => {
  const calls = [];
  let list = sessions();
  const anchors = [];
  vi.stubGlobal('URL', Object.assign(URL, {createObjectURL: () => 'blob:x', revokeObjectURL: () => {}}));
  const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function () { anchors.push(this.download); });
  const {w} = await mountAt('/records/workspace/admin/operations', {routes: {
    'GET /admin/operations': () => ok(403, {error: 'platform only', code: 'platform_org_only'}),
    'GET /admin/security-settings': () => ok(200, sec()),
    'GET /auth/sessions': () => ok(200, list),
    'POST /auth/sessions/revoke-all': ({body}) => { calls.push(['revoke', body]); list = {sessions: [list.sessions[0]]}; return ok(200, {revoked: 1, signed_out: false}); },
    'GET /admin/dpdp-policy': () => ok(200, pol()),
    'PUT /admin/dpdp-policy': ({body}) => { calls.push(['put', body]); return body.payroll_retention_days < 1095
      ? ok(422, {error: 'check the highlighted DPDP settings', code: 'validation_failed', fields: {payroll_retention_days: 'Must be between 1095 and 3650 days.'}})
      : ok(200, {...pol(body), source: 'setting'}); },
    'GET /admin/dpdp/export': ({query}) => { calls.push(['export', query.employee_code]); return ok(200, {format: 'records.dpdp.export.v1', subject_ref: 'dsr_abc', counts: {datasets: 1, wage_rows: 3}}); },
    'POST /admin/dpdp/erase': ({body}) => { calls.push(['erase', body]); return ok(200, {pseudonym: 'ERASED-abc', subject_ref: 'dsr_abc', counts: {datasets: 1, employee_records: 1, wage_rows: 3}}); },
  }, ...deskMe(['operations.read', 'security.manage'])});
  await settle();
  const box = w.find('[data-test=dpdp-session-controls]');
  expect(box.text()).toContain('DPDP & session controls');
  expect(box.text()).toContain('Safari on iOS');
  expect(box.text()).toContain('This session');
  expect(box.text()).not.toContain('ses_');

  await w.find('[data-test=revoke-others]').trigger('click'); await settle();
  expect(calls[0]).toEqual(['revoke', {}]);
  expect(w.find('[data-test=dpdp-notice]').text()).toContain('Signed out 1 other session');
  expect(w.text()).not.toContain('Safari on iOS');
  expect(w.find('[data-test=revoke-others]').element.disabled).toBe(true);

  await w.find('[data-test=dpdp-payroll-days]').setValue('100');
  await w.find('[data-test=dpdp-policy]').trigger('submit'); await settle();
  expect(w.text()).toContain('Must be between 1095 and 3650 days.');
  await w.find('[data-test=dpdp-payroll-days]').setValue('2555');
  await w.find('[data-test=dpdp-dpo]').setValue('dpo@example.com');
  await w.find('[data-test=dpdp-policy]').trigger('submit'); await settle();
  expect(calls.at(-1)).toEqual(['put', {payroll_retention_days: 2555, register_retention_days: 1825, dpo_email: 'dpo@example.com'}]);
  expect(w.find('[data-test=dpdp-notice]').text()).toContain('DPDP policy saved');

  expect(w.find('[data-test=dpdp-export]').element.disabled).toBe(true);
  await w.find('[data-test=dpdp-code]').setValue('E 001');
  await w.find('[data-test=dpdp-export]').trigger('click'); await settle();
  expect(calls.at(-1)[0]).toBe('export');
  expect(calls.at(-1)[1]).toBe('E 001');
  expect(anchors).toEqual(['dpdp-export-dsr_abc.json']);
  expect(w.find('[data-test=dpdp-notice]').text()).toContain('3 wage row(s)');

  const erase = w.find('[data-test=dpdp-erase]');
  expect(erase.element.disabled).toBe(true);
  await w.find('[data-test=dpdp-confirm]').setValue('ERASE E 001');
  expect(w.find('[data-test=dpdp-erase]').element.disabled).toBe(false);
  await w.find('[data-test=dpdp-erase]').trigger('click'); await settle();
  expect(calls.at(-1)).toEqual(['erase', {employee_code: 'E 001', confirm: 'ERASE E 001'}]);
  expect(w.find('[data-test=dpdp-notice]').text()).toContain('ERASED-abc');
  click.mockRestore();
});

test('DPDP & session controls: without security.manage nothing is requested and the card is absent', async () => {
  const calls = [];
  const trace = (k, s) => () => { calls.push(k); return ok(s, {error: 'forbidden', code: 'forbidden'}); };
  const {w} = await mountAt('/records/workspace/admin/operations', {routes: {
    'GET /admin/operations': () => ok(403, {error: 'platform only', code: 'platform_org_only'}),
    'GET /auth/sessions': trace('sessions', 403), 'GET /admin/dpdp-policy': trace('policy', 403)},
    ...deskMe(['operations.read'])});
  await settle();
  expect(calls).toEqual([]);
  expect(w.find('[data-test=dpdp-session-controls]').exists()).toBe(false);
});
