// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Divya, the Karma vertical head, works a client's month end to end from the
// menu: the run steps, Advisory and Delivery open, and Letters, the Outbox,
// the Karma service queue, the Ops control centre and sign-in security are
// menu items, not addresses to type. A consultant administrator does not
// get the service desk; a preparer does not get the outbox. The Outbox and
// Sign-in security screens call the real routes. Synthetic data only.
import {describe, expect, it, test, afterEach, vi} from 'vitest';
import {session} from '../src/v2/api.js';
import {sidebar, allowed, RUN_STEPS} from '../src/v2/nav.js';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

// Capabilities from backend roleTable after the fix (zz_admin_caps.go).
const VH = ["access.manage","activity.read","advisory.read","advisory.request","alerts.configure","alerts.outbox","alerts.read","alerts.run","applicability.read","approval.decide","approval.read","approval.request","audit.read","audit.signoff","billing.manage","billing.read","client.handoff","client.manage","client.read","collection.read","collection.respond","collection.write","configuration.read","context.set","dataset.delete","delivery.read","delivery.revoke","delivery.send","evidence.write","fact.read","fact.write","insights.configure","insights.read","insights.run","inspection.read","job.read","layout.read","layout.write","location.manage","location.read","mapping.read","mapping.write","mfa.manage","notifications.ack","obligation.read","organization.manage","organization.read","output.create","output.read","pack.lock","policy.write","privacy.manage","release.read","repository.read","return.read","return.write","rule.read","run.read","sandbox.read","sandbox.run","scope.manage","scope.request","scope.review","service.manage","service.read","service.request","source.read","source.write","support.access","support.grant","task.manage","task.read","task.write","tenant.create","validation.read","validation.run","workspace.read"];
const CADM = ["access.manage","activity.read","advisory.read","advisory.request","alerts.configure","alerts.outbox","alerts.read","alerts.run","applicability.read","approval.decide","approval.read","approval.request","audit.read","billing.manage","billing.read","client.handoff","client.manage","client.read","collection.read","collection.respond","collection.write","context.set","dataset.delete","delivery.read","delivery.revoke","delivery.send","evidence.write","fact.read","fact.write","insights.configure","insights.read","insights.run","inspection.read","job.read","location.manage","location.read","mapping.read","mapping.write","mfa.manage","notifications.ack","obligation.read","organization.manage","organization.read","output.create","output.read","pack.lock","policy.write","privacy.manage","repository.read","return.read","return.write","run.read","scope.manage","scope.request","service.request","source.read","source.write","support.access","support.grant","task.manage","task.read","task.write","tenant.create","validation.read","validation.run","workspace.read"];
const CPREP = ["activity.read","advisory.read","advisory.request","alerts.read","applicability.read","approval.read","approval.request","billing.read","client.handoff","client.read","collection.read","collection.respond","collection.write","context.set","delivery.read","delivery.revoke","delivery.send","evidence.write","fact.read","fact.write","insights.read","insights.run","inspection.read","job.read","location.read","mapping.read","mapping.write","mfa.manage","notifications.ack","obligation.read","organization.read","output.create","output.read","policy.write","repository.read","return.read","return.write","run.read","scope.request","service.request","source.read","source.write","task.read","task.write","validation.read","validation.run","workspace.read"];

function as(role, caps) {
  session.user = {id: 'usr_me', name: role, email: role + '@x'}; session.csrf = 't';
  session.org = {id: 'org_karma_desk', name: 'Karma Management', kind: 'consultant'};
  session.access = {role, role_label: role, workspace: 'consultant', org_kind: 'consultant', capabilities: caps, location_ids: []};
}
const items = () => sidebar.value.flatMap(g => g.items.map(i => i.id));

describe('Karma vertical head desk', () => {
  it('opens every run step, Advisory and Delivery included', () => {
    as('karma_vertical_head', VH);
    expect(RUN_STEPS.length).toBe(14);
    for (const s of RUN_STEPS) expect(allowed(s.screenId), s.screenId).toBe(true);
    expect(allowed('RUN10')).toBe(true);
    expect(allowed('RUN15')).toBe(true);
  });
  it('has Letters, Outbox, service queue, ops centre and sign-in security in the menu', () => {
    as('karma_vertical_head', VH);
    const ids = items();
    for (const id of ['CL-MAIL-01', 'CL-OUTBOX-01', 'KAR01', 'OPS-CC-01', 'CL-SEC-01', 'ORG04', 'ORG03', 'CON01', 'GOV01']) expect(ids, id).toContain(id);
  });
  it('a consultant administrator gets the outbox but not the Karma service desk', () => {
    as('consultant_admin', CADM);
    const ids = items();
    expect(ids).toContain('CL-OUTBOX-01');
    expect(ids).not.toContain('KAR01');
    expect(ids).not.toContain('OPS-CC-01');
  });
  it('a consultant preparer gets neither the outbox nor letters', () => {
    as('consultant_preparer', CPREP);
    const ids = items();
    expect(ids).not.toContain('CL-OUTBOX-01');
    expect(ids).not.toContain('CL-MAIL-01');
    expect(ids).toContain('CL-SEC-01');
  });
});

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });
const ok = body => ({status: 200, body});
const me = caps => ({role: 'company_admin', role_label: 'Company administrator', workspace: 'company', org_kind: 'company', capabilities: caps, location_ids: []});
const ADMIN_CAPS = ['workspace.read', 'alerts.outbox', 'alerts.run', 'alerts.read', 'collection.read', 'collection.write', 'mfa.manage', 'activity.read'];

test('Outbox lists queued messages, filters by channel, and runs reminders and repeat chasers now', async () => {
  const msg = {id: 'obx_1', channel: 'email', message_type: 'chase', stage: 'first', to_name: 'Meena (client HR)', to_masked: 'me***@example.invalid', subject: 'Still needed for September',
    body: 'Dear Meena', status: 'not_sent_channel_not_configured', status_label: 'not sent — channel not configured', created_at: '2026-11-10T03:00:00Z'};
  const routes = {
    'GET /alerts/outbox': () => ok({items: [msg], total: 1, next_offset: 0, counts: {email: 1}, note: 'Outbox mode: nothing here has been sent.',
      channels: [{channel: 'in_app', label: 'In-app', mode: 'live'}, {channel: 'email', label: 'Email', mode: 'outbox'}]}),
    'GET /alerts/runs': () => ok({items: [], scheduler: {enabled: false, interval: '', note: 'x'}}),
    'GET /chases/scheduler': () => ok({scheduler: {enabled: false, interval: '', note: 'y'}, email: {mode: 'outbox'}}),
    'POST /reminders/run': () => ok({run: {counts: {in_app: 2, email: 1}}, note: 'Email and WhatsApp messages are in the Outbox, not sent.'}),
    'POST /chases/run': () => ok({queued: 1, series: [{action: 'chased'}], email: {note: 'Email is not configured.'}}),
  };
  const {w, mock} = await mountAt('/records/workspace/alerts/outbox', {me: me(ADMIN_CAPS), routes});
  await settle();
  expect(w.find('[data-test=outbox-table]').text()).toContain('Still needed for September');
  expect(w.find('[data-test=outbox-table]').text()).toContain('not sent');
  expect(w.find('[data-test=outbox-chase-scheduler]').text()).toContain('off');
  await w.find('[data-test=outbox-channel]').setValue('email');
  await settle();
  expect(apiCalls(mock, 'GET', '/alerts/outbox').some(c => c.url.includes('channel=email'))).toBe(true);
  await w.find('[data-test=outbox-run-reminders]').trigger('click');
  await settle();
  expect(apiCalls(mock, 'POST', '/reminders/run').length).toBe(1);
  expect(w.text()).toContain('Reminder rules ran');
  await w.find('[data-test=outbox-run-chases]').trigger('click');
  await settle();
  expect(apiCalls(mock, 'POST', '/chases/run').length).toBe(1);
  expect(w.text()).toContain('1 chase(s) queued');
});

test('Outbox is No access without alerts.outbox', async () => {
  const {w} = await mountAt('/records/workspace/alerts/outbox', {me: me(['workspace.read', 'mfa.manage'])});
  await settle();
  expect(w.find('[data-test=outbox-table]').exists()).toBe(false);
  expect(w.find('[data-test=outbox-run-reminders]').exists()).toBe(false);
});

test('Sign-in security: setup shows the key, a wrong code is refused, the right code turns it on', async () => {
  let enabled = false;
  const routes = {
    'GET /me': () => ok({user: {id: 'u1', name: 'Priya', email: 'priya@example.test'}, org: {id: 'org-1', name: 'Rao', kind: 'company'}, csrf: 'csrf-token-1', ...me(ADMIN_CAPS), mfa_enabled: enabled}),
    'POST /me/mfa/setup': () => ok({secret: 'JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP', otpauth: 'otpauth://totp/Records:priya?secret=JBSWY3DP', note: 'Not on until you confirm.'}),
    'POST /me/mfa/confirm': ({body}) => body.code === '123456' ? (enabled = true, ok({enabled: true})) : {status: 400, body: {error: 'that code is not right', code: 'bad_code'}},
  };
  const {w, mock} = await mountAt('/records/workspace/account/security', {routes});
  await settle();
  expect(w.find('[data-test=mfa-state]').text()).toContain('Off');
  await w.find('[data-test=mfa-start]').trigger('click');
  await settle();
  expect(w.find('[data-test=mfa-secret]').text()).toContain('JBSW Y3DP');
  await w.find('[data-test=mfa-code]').setValue('000000');
  await w.find('[data-test=mfa-setup]').trigger('submit');
  await settle();
  expect(w.text()).toContain('that code is not right');
  await w.find('[data-test=mfa-code]').setValue('123456');
  await w.find('[data-test=mfa-setup]').trigger('submit');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/me/mfa/confirm')[1].body)).toEqual({code: '123456'});
  expect(w.find('[data-test=mfa-state]').text()).toContain('On');
});
