// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Phase 2 workstream N: compliance calendar, reminder settings, outbox,
// penalty reference, the "Due and overdue" widget and the MySpace answers,
// against the in-memory API mock (synthetic data only).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';
import {parse} from '../src/v2/assistant.js';

const json = (status, body) => ({status, body, headers: {}});
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read'];
const ADMIN = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write', 'alerts.read', 'alerts.subscribe', 'alerts.configure', 'alerts.outbox', 'alerts.run'];
const LU = [...READ, 'alerts.read', 'alerts.subscribe'];
const me = (caps, role = 'company_admin') => ({me: {role, role_label: role, workspace: 'company', capabilities: caps, location_ids: []}});

const exposure = 'Possible exposure: Damages up to the amount of arrears (s.14B EPF Act). Reference only — verify with your adviser.';
const items = [
  {id: 'ret:epf-1', kind: 'return', title: 'EPF contribution and ECR (monthly)', location_id: 'loc-blr', location_name: 'Bengaluru HQ office', period: '2026-09', due_date: '2026-10-15', status: 'overdue', days_until: -4, done: false, recurrence: 'monthly', penalty_family: 'pf_late', exposure, link: '/records/workspace/returns/epf-1', source: 'Returns calendar'},
  {id: 'pay:2026-09:loc-blr', kind: 'payroll_upload', title: 'Upload payroll and attendance for 2026-09', location_id: 'loc-blr', location_name: 'Bengaluru HQ office', period: '2026-09', due_date: '2026-10-05', status: 'done', days_until: -14, done: true, recurrence: 'monthly', link: '/records/workspace/data', source: 'Datasets', note: 'Records practice default.'},
  {id: 'lic:loc-pune:factory_licence:2026-10-25', kind: 'licence', title: 'Factory licence expires 2026-10-25', location_id: 'loc-pune', location_name: 'Pune plant', due_date: '2026-10-25', status: 'upcoming', days_until: 6, done: false, recurrence: 'once', penalty_family: 'licence_lapsed', link: '/records/workspace/organizations/org-1/locations/loc-pune', source: 'Location registrations'},
];
const settings = {org_id: 'org-1', version: 2, lead_days: [7, 3, 1, 0], overdue_daily: true, escalate_after_days: 3, escalate_roles: [], quiet_start: '21:00', quiet_end: '08:00', timezone: 'Asia/Kolkata',
  channels: {in_app: true, email: true, whatsapp: false}, kinds: {return_due: {enabled: true, roles: []}, licence_expiry: {enabled: true, roles: ['location_user']}}, register_due_day: 10, payroll_upload_day: 5, licence_lead_days: 30};
const channels = [{channel: 'in_app', label: 'In-app', mode: 'live', note: 'Shown in the notifications centre.'}, {channel: 'email', label: 'Email', mode: 'outbox', note: 'Outbox mode: messages are rendered and stored, not sent.'}, {channel: 'whatsapp', label: 'WhatsApp', mode: 'outbox', note: 'Outbox mode.'}];
const penalties = {items: [
  {id: 'pf-s14b', family: 'pf_late', obligation: 'EPF contributions paid after the due date', act_old: "Employees' Provident Funds and Miscellaneous Provisions Act, 1952", provision_old: 's.14B (damages) with EPF Scheme para 32A', act_code: 'Code on Social Security, 2020', provision_code: '',
    penalty_summary: 'Damages up to the amount of arrears', penalty_detail: 'Reported amendment of June 2024.', sources: [{title: 'EPF (Amendment) Scheme, 2024', url: 'https://www.gconnect.in/x'}], provenance: 'records_research_unverified', verify: 'verify with your adviser'},
  {id: 'lwf-states', family: 'lwf_late', obligation: 'Labour welfare fund contribution paid late', act_old: 'State Labour Welfare Fund Acts', provision_old: '', act_code: '', provision_code: '', penalty_summary: '', penalty_detail: 'State-specific.', unsourced: true, unsourced_reason: 'State-specific; not researched.', sources: [], provenance: 'records_research_unverified', verify: 'verify with your adviser'},
], families: [{id: 'lwf_late', label: 'Labour welfare fund paid late'}, {id: 'pf_late', label: 'PF contribution paid late'}], provenance: 'records_research_unverified', verify: 'verify with your adviser', researched_on: '2026-10-19',
disclaimer: 'Reference material from public sources, not legal advice.', owner_matrix: {available: false, rows: [], note: "The owner's penalty matrix is not loaded in this build."}};

async function open(path, opts) {
  const r = await mountAt(path, opts);
  for (let i = 0; i < 40 && !r.w.find('#r-main h1, #r-main [data-unavailable]').exists(); i++) { await new Promise(res => setTimeout(res, 25)); await settle(); }
  await settle();
  return r;
}

test('CL-CAL-01 calendar: month view with exposure on overdue items, filters, manual run and the feed link', async () => {
  let feed = {active: false};
  const routes = {
    'GET /alerts/calendar': ({query}) => json(200, {from: query.from || '2026-10', to: query.from || '2026-10', today: '2026-10-19', items: items.filter(i => !query.kind || i.kind === query.kind), counts: {overdue: 1, done: 1, upcoming: 1}, notes: [], disclaimer: 'Practice defaults.'}),
    'GET /alerts/feed': () => json(200, feed),
    'POST /alerts/feed': () => { feed = {active: true, hint: 'abcd'}; return json(201, {url: 'https://records.example/api/v2/alerts/calendar.ics?token=synthetic-token-abcd', hint: 'abcd'}); },
    'DELETE /alerts/feed': () => { feed = {active: false}; return json(200, {revoked: 1}); },
    'POST /reminders/run': () => json(200, {run: {counts: {in_app: 3, email: 2}, deferred_quiet_hours: 0}}),
  };
  const {w, mock} = await open('/records/workspace/alerts/calendar', {...me(ADMIN), routes});
  expect(w.find('h1').text()).toBe('Compliance calendar');
  expect(w.find('[data-test=cal-title]').text()).toContain('October 2026');
  expect(w.find('[data-test=cal-counts]').text()).toContain('1 overdue');
  expect(w.findAll('[data-test=cal-exposure]')).toHaveLength(1);
  expect(w.find('[data-test=cal-exposure]').text()).toContain('verify with your adviser');
  await w.find('select[aria-label="Status"]').setValue('overdue'); await settle();
  expect(w.findAll('[data-test^=cal-item-]')).toHaveLength(1);
  await w.find('select[aria-label="Type"]').setValue('licence'); await settle();
  expect(apiCalls(mock, 'GET', '/alerts/calendar').at(-1).url).toContain('kind=licence');
  await btn(w, 'Year').trigger('click'); await settle();
  expect(apiCalls(mock, 'GET', '/alerts/calendar').at(-1).url).toContain('view=year');
  await btn(w, 'Run reminders now').trigger('click'); await settle();
  expect(w.find('[data-test=cal-notice]').text()).toContain('3 in-app, 2 email and 0 WhatsApp messages in the outbox (not sent)');
  expect(apiCalls(mock, 'POST', '/reminders/run')[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  await btn(w, 'Create feed link').trigger('click'); await settle();
  expect(w.find('input[aria-label="Feed link"]').element.value).toContain('calendar.ics?token=');
  expect(w.find('[data-test=feed-status]').text()).toContain('…abcd');
  await btn(w, 'Revoke link').trigger('click'); await settle();
  expect(w.find('[data-test=feed-status]').text()).toContain('No feed link yet');
  w.unmount();
});

test('CL-CAL-01 a location user sees no run button; service failure shows an error', async () => {
  const {w} = await open('/records/workspace/alerts/calendar', {...me(LU, 'location_user'), routes: {'GET /alerts/calendar': () => json(500, {error: 'storage error', code: 'storage'}), 'GET /alerts/feed': () => json(200, {active: false})}});
  expect(btn(w, 'Run reminders now')).toBeUndefined();
  expect(w.text()).toMatch(/storage error|went wrong|try again/i);
  w.unmount();
});

test('CL-CAL-02 reminder settings: channels in outbox mode, save rules and my preferences', async () => {
  let put = null, prefs = null;
  const routes = {
    'GET /alerts/settings': () => json(200, {settings, kinds: {return_due: 'Returns and remittances due', licence_expiry: 'Licences and registrations expiring'}, roles: [{id: 'company_admin', label: 'Company administrator'}, {id: 'location_user', label: 'Location user'}], channels, can_configure: true, note: 'Outbox mode.'}),
    'GET /alerts/preferences': () => json(200, {preferences: {email: false, whatsapp: false, phone_masked: '', has_phone: false, language: 'en', opt_out: {}, email_masked: 'p•••@example.test'}}),
    'PUT /alerts/settings': ({body}) => { put = body; return json(200, {settings: {...settings, ...body, version: 3}}); },
    'PUT /alerts/preferences': ({body}) => { prefs = body; return json(200, {preferences: {email: body.email, whatsapp: body.whatsapp, phone_masked: '•••• 0001', has_phone: true, language: body.language, opt_out: body.opt_out, email_masked: 'p•••@example.test'}}); },
  };
  const {w} = await open('/records/workspace/alerts/settings', {...me(ADMIN), routes});
  expect(w.find('h1').text()).toBe('Reminder settings');
  expect(w.find('[data-test=channel-whatsapp]').text()).toContain('Outbox mode');
  await w.find('input[aria-label="Lead times"]').setValue('14, 7, 1, 0');
  await w.find('input[aria-label="Returns and remittances due: Location user"]').setValue(true);
  await btn(w, 'Save rules').trigger('click'); await settle();
  expect(put.lead_days).toEqual([14, 7, 1, 0]);
  expect(put.kinds.return_due.roles).toContain('location_user');
  expect(put.channels.email).toBe(true);
  expect(w.find('[data-test=settings-saved]').text()).toContain('version 3');
  await w.find('input[aria-label="WhatsApp me"]').setValue(true);
  await w.find('input[aria-label="Mobile number"]').setValue('+919800000001');
  await w.find('select[aria-label="Language"]').setValue('hi');
  await btn(w, 'Save my preferences').trigger('click'); await settle();
  expect(prefs).toMatchObject({whatsapp: true, phone: '+919800000001', language: 'hi'});
  expect(w.text()).toContain('saved: •••• 0001');
  w.unmount();
});

test('CL-CAL-02 non-administrators cannot edit the organisation rules', async () => {
  const routes = {
    'GET /alerts/settings': () => json(200, {settings, kinds: {return_due: 'Returns and remittances due'}, roles: [], channels, can_configure: false}),
    'GET /alerts/preferences': () => json(200, {preferences: {email: false, whatsapp: false, language: 'en', opt_out: {}, email_masked: 'l•••@example.test'}}),
  };
  const {w} = await open('/records/workspace/alerts/settings', {...me(LU, 'location_user'), routes});
  expect(w.text()).toContain('Only administrators change these rules.');
  expect(btn(w, 'Save rules')).toBeUndefined();
  expect(btn(w, 'Save my preferences')).toBeDefined();
  w.unmount();
});

test('CL-CAL-03 outbox: every message reads not sent, addresses masked, message body on demand', async () => {
  const msg = {id: 'obx-1', channel: 'whatsapp', message_type: 'return_due_overdue', template: 'records_return_due_overdue_v1', language: 'en', to_user_id: 'u1', to_name: 'Priya Rao', to_masked: '•••• 0001',
    body: 'Records: EPF contribution and ECR (monthly) for Bengaluru HQ office was due on 2026-10-15 and is overdue by 4 day(s). Reply STOP to opt out.', variables: ['EPF contribution and ECR (monthly)', 'Bengaluru HQ office', '2026-10-15', 'overdue by 4 day(s)', 'https://records.example/records/workspace/returns/1'],
    status: 'not_sent_channel_not_configured', status_label: 'not sent — channel not configured', created_at: '2026-10-19T09:00:00Z'};
  const routes = {
    'GET /alerts/outbox': () => json(200, {items: [msg], total: 1, next_offset: 0, counts: {whatsapp: 1}, channels, note: 'Outbox mode: nothing here has been sent.'}),
    'GET /alerts/runs': () => json(200, {items: [{id: 'rmr-1', at: '2026-10-19T09:00:00Z', by: 'u1', counts: {in_app: 2, whatsapp: 1}, deferred_quiet_hours: 0}], scheduler: {enabled: false, note: 'Runs are idempotent.'}}),
  };
  const {w} = await open('/records/workspace/alerts/outbox', {...me(ADMIN), routes});
  expect(w.find('h1').text()).toBe('Outbox');
  expect(w.find('[data-test=outbox-status]').text()).toBe('not sent — channel not configured');
  expect(w.text()).toContain('•••• 0001');
  expect(w.text()).not.toContain('919800000001');
  await btn(w, 'Show message').trigger('click'); await settle();
  expect(w.text()).toContain('Reply STOP to opt out');
  expect(w.text()).toContain('Scheduler off');
  w.unmount();
});

test('CL-CAL-03 outbox is hidden from roles without alerts.outbox', async () => {
  const {w} = await open('/records/workspace/alerts/outbox', me(LU, 'location_user'));
  expect(w.find('[data-unavailable]').exists() || w.text().includes('not allow')).toBe(true);
  w.unmount();
});

test('CL-CAL-04 penalty reference: provisions with sources, unsourced entries show no figure', async () => {
  const {w, mock} = await open('/records/workspace/alerts/penalties', {...me(ADMIN), routes: {'GET /alerts/penalties': () => json(200, penalties)}});
  expect(w.find('h1').text()).toBe('Penalty reference');
  expect(w.find('[data-test=penalty-disclaimer]').text()).toContain('records_research_unverified');
  expect(w.find('[data-test=penalty-pf-s14b]').text()).toContain('s.14B');
  expect(w.find('[data-test=penalty-pf-s14b] a').attributes('rel')).toContain('noopener');
  expect(w.find('[data-test=penalty-unsourced]').text()).toContain('not researched');
  expect(w.text()).toContain("The owner's penalty matrix is not loaded");
  await w.find('select[aria-label="Obligation family"]').setValue('pf_late'); await settle();
  expect(apiCalls(mock, 'GET', '/alerts/penalties').at(-1).url).toContain('family=pf_late');
  w.unmount();
});

test('HOME02 due and overdue widget', async () => {
  const routes = {'GET /alerts/summary': () => json(200, {today: '2026-10-19', until: '2026-10-26', days: 7, due: [items[2]], overdue: [items[0]], counts: {due: 1, overdue: 1}})};
  const {w} = await open('/records/workspace', {...me(ADMIN), routes});
  const wd = w.find('[data-test=due-overdue-widget]');
  expect(wd.exists()).toBe(true);
  expect(wd.find('[data-test=widget-overdue]').text()).toBe('1 overdue');
  expect(wd.text()).toContain('Factory licence expires 2026-10-25');
  expect(wd.text()).toContain('Possible exposure');
  w.unmount();
});

test('MySpace intents: due this week, overdue, penalty for late PF', async () => {
  expect(parse("what's due this week").intent).toBe('due_week');
  expect(parse("what's overdue").intent).toBe('overdue_all');
  expect(parse('What is overdue').intent).toBe('returns');
  const p = parse('penalty for late PF');
  expect(p.intent).toBe('penalty');
  expect(p.entities.inspection).toBe('pf');
  const routes = {
    'GET /alerts/summary': () => json(200, {today: '2026-10-19', until: '2026-10-26', days: 7, due: [items[2]], overdue: [items[0]], counts: {due: 1, overdue: 1}}),
    'GET /alerts/penalties': () => json(200, {...penalties, items: penalties.items.filter(i => i.family === 'pf_late')}),
  };
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), routes});
  const ask = async text => { const ta = w.find('textarea#ms-ask'); await ta.setValue(text); await ta.trigger('keydown', {key: 'Enter'}); await settle(20); };
  await ask("what's due this week");
  expect(w.find('[data-test=chat-alerts-due]').text()).toContain('Factory licence expires 2026-10-25');
  await ask("what's overdue");
  expect(w.find('[data-test=chat-alerts-overdue]').text()).toContain('Possible exposure');
  await ask('penalty for late PF');
  expect(apiCalls(mock, 'GET', '/alerts/penalties').at(-1).url).toContain('family=pf_late');
  expect(w.find('[data-test=chat-alerts-penalty]').text()).toContain('s.14B');
  expect(w.find('[data-test=chat-alerts-penalty]').text()).toContain('verify with your adviser');
  w.unmount();
});

test('CL-CAL-01 return priority badge shows band, score, readiness and mode', async () => {
  const ret = {...items[0], priority: {score: 88, band: 'high', readiness: 'data_pending', mode: 'offline', components: {urgency: 1, exposure: 1, readiness: 1, mode: 1}}};
  const routes = {'GET /alerts/calendar': () => json(200, {from: '2026-10', to: '2026-10', today: '2026-10-19', items: [ret], counts: {overdue: 1}, notes: []}), 'GET /alerts/feed': () => json(200, {active: false})};
  const {w} = await open('/records/workspace/alerts/calendar', {...me(ADMIN), routes});
  expect(w.find('[data-test=cal-priority]').text()).toBe('Priority high · 88 · data pending · offline');
  w.unmount();
});

test('HOME02 minimum-wage notice with one-click re-validation', async () => {
  let posted = 0;
  const routes = {
    'GET /alerts/summary': () => json(200, {today: '2026-11-05', until: '2026-11-12', days: 7, due: [], overdue: [], counts: {due: 0, overdue: 0}}),
    'GET /alerts/mw-notices': () => json(200, {items: [{id: 'mwn-1', state: 'Karnataka', effective_date: '2026-11-01', period: '2026-11', location_ids: ['loc-blr']}]}),
    'POST /alerts/mw-notices/:id/revalidate': () => { posted++; return json(200, {result: '12 checks run, 12 passed, 0 findings'}); },
  };
  const {w} = await open('/records/workspace', {...me([...ADMIN, 'validation.run']), routes});
  const n = w.find('[data-test=mw-notice]');
  expect(n.text()).toContain('Revised minimum wages for Karnataka');
  await btn(w, 'Re-validate 2026-11').trigger('click'); await settle();
  expect(posted).toBe(1);
  expect(w.find('[data-test=mw-notice]').text()).toContain('Done: 12 checks run');
  w.unmount();
});

test('CL-CAL-05 internal alerts: revision cycles, quarterly progress, settings for the platform administrator', async () => {
  let put = null;
  const overview = {today: '2026-10-19', settings: {version: 1, recipients: ['compliance_author', 'karma_manager', 'karma_operator', 'platform_admin'], escalate_roles: ['karma_manager', 'platform_admin'], lead_days: [30, 14, 7, 1, 0], escalate_after_days: 3, state_assignees: {}, freshness_owner: '', freshness_close_days: 15, channels: {in_app: true}},
    min_wage: [{cycle: {item_id: 'mw:Karnataka:2027-04-01', state: 'Karnataka', label: 'MW/VDA revision', expected: '2027-04-01', status: 'upcoming'}, days_until: 164}],
    quarters: [{quarter: '2026-10-01', due_date: '2026-10-16', total: 2, closed: 1, items: [{id: 'q1', state: 'Karnataka', family: 'Professional tax slabs', closed: true}, {id: 'q2', state: 'Delhi', family: 'Labour welfare fund rates', closed: false}]}],
    tasks: {}, people: [{id: 'u-author', name: 'Anita Author (synthetic)', role: 'compliance_author'}], review_link: '/records/admin/freshness?tab=reviews', links: {rates: '/records/workspace/governance/rules', release: '/records/workspace/governance/releases'}, note: 'Alerts are in-app.'};
  const routes = {'GET /alerts/internal': () => json(200, overview), 'PUT /alerts/internal/settings': ({body}) => { put = body; return json(200, {settings: {...body, version: 2}}); },
    'POST /alerts/internal/run': () => json(200, {run: {counts: {in_app: 4}}})};
  const caps = ['workspace.read', 'alerts.internal', 'alerts.internal.configure', 'alerts.subscribe', 'task.read'];
  const {w} = await open('/records/workspace/alerts/internal', {...me(caps, 'platform_admin'), orgKind: 'platform', routes});
  expect(w.find('h1').text()).toBe('Internal alerts');
  expect(w.find('[data-test=mw-row]').text()).toContain('Karnataka');
  expect(w.find('[data-test=quarter]').text()).toContain('1 of 2 closed');
  await w.find('select[aria-label="Rate owner Karnataka"]').setValue('u-author');
  await btn(w, 'Save settings').trigger('click'); await settle();
  expect(put.state_assignees).toEqual({Karnataka: 'u-author'});
  await btn(w, 'Run alerts now').trigger('click'); await settle();
  expect(w.find('[data-test=int-notice]').text()).toContain('4 in-app alerts');
  w.unmount();
});
