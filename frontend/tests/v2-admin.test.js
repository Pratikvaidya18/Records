// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream E screens: CMS copy (safe rich text, fallback, editor), support
// access (acting header and banner), operations (blockers, confirmed retry),
// pricing policy, credits wallet and the bundle blocker row. Mocked API.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn} from '../src/v2/testing/harness.js';
import {richTokens, copy, COPY_DEFAULTS, escapeHtml} from '../src/v2/content.js';
import {session, setActing} from '../src/v2/api.js';
import {money} from '../src/v2/constants.js';

afterEach(() => { setActing(null); session.actingEnded = false; vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const json = (status, body) => ({status, body, headers: {}});
const me = (role, caps, org = {id: 'org-p', name: 'Records platform (synthetic)', kind: 'platform'}) => ({
  'GET /me': () => json(200, {user: {id: 'u-' + role, name: role, email: role + '.demo@records.example'}, org, csrf: 'csrf-token-1',
    subscription: {tier: 'free', status: 'trial', trial_bundles_left: 0, entitlements: []}, role, role_label: role, workspace: 'administration', org_kind: org.kind,
    capabilities: ['workspace.read', ...caps], location_ids: []}),
});

// ---------- safe rich text ----------

test('rich text: parsed into safe tokens; markup stays text; only http(s) links become links', () => {
  expect(richTokens('<script>alert(1)</script>')).toEqual([{t: 'text', text: '<script>alert(1)</script>'}]);
  expect(richTokens('[click](javascript:alert(1))')).toEqual([{t: 'text', text: '[click](javascript:alert(1))'}]);
  expect(richTokens('[x](data:text/html,hi)').some(t => t.t === 'a')).toBe(false);
  expect(richTokens('[x](https://e.example/"onmouseover="a)').some(t => t.t === 'a')).toBe(false);
  expect(richTokens('**Bold** and *it* and [docs](https://records.example/help)\nnext')).toEqual([
    {t: 'b', text: 'Bold'}, {t: 'text', text: ' and '}, {t: 'i', text: 'it'}, {t: 'text', text: ' and '},
    {t: 'a', text: 'docs', href: 'https://records.example/help'}, {t: 'br'}, {t: 'text', text: 'next'}]);
  expect(escapeHtml(`"'&`)).toBe('&quot;&#39;&amp;');
});

test('copy: published override, else the built-in text', () => {
  expect(copy('landing.hero.eyebrow', {})).toBe('From everyday files to a reviewable record');
  expect(copy('landing.hero.eyebrow', {'landing.hero.eyebrow': '  '})).toBe(COPY_DEFAULTS['landing.hero.eyebrow']);
  expect(copy('landing.hero.eyebrow', {'landing.hero.eyebrow': 'Changed'})).toBe('Changed');
  expect(copy('help.notice', {})).toBe('');
});

test('landing: built-in copy when /content fails; published copy rendered safely when present', async () => {
  let {w} = await mountAt('/records', {authed: false, publicLibrary: true});
  expect(w.find('#r-l-hero-h').text()).toBe('Your data.The right records.One guided workflow.');
  expect(w.text()).toContain('Missing facts stay visible');
  w.unmount();
  const {loadCopy} = await import('../src/v2/content.js');
  ({w} = await mountAt('/records', {routes: {'GET /content': () => json(200, {version: 3, blocks: {
    'landing.hero.title': 'Your data.\nYour registers.', 'landing.faq.1.a': 'No. See **this** <b>x</b>'}})}}));
  await loadCopy(true); await settle();
  expect(w.find('#r-l-hero-h').html()).toContain('Your registers.');
  const faq = w.findAll('.r-faq details p')[0];
  expect(faq.html()).toContain('<strong>this</strong>');
  expect(faq.html()).toContain('&lt;b&gt;x&lt;/b&gt;');
  w.unmount();
  await loadCopy(true);
});

// ---------- CMS editor ----------

test('ADM01: HTML is refused before saving; a valid draft is saved with its revision and previewed', async () => {
  const puts = [];
  const state = {versions: [], draft: null, published: {version: 0, status: 'built-in', data: {blocks: {}}}, builtin: {blocks: {}}, can_write: true};
  const {w} = await mountAt('/records/workspace/admin/content', {routes: {...me('cms_editor', ['content.read', 'content.write']),
    'GET /admin/content': () => json(200, state),
    'PUT /admin/content/draft': ({body}) => { puts.push(body); state.draft = {version: 1, revision: 1, status: 'draft', data: body.data, updated_by: 'cms'}; return json(200, state.draft); }}});
  expect(w.find('h1').text()).toBe('CMS and product labels');
  const sub = w.find('textarea[id="cb-landing.hero.sub"]');
  await sub.setValue('<script>alert(1)</script>');
  expect(w.text()).toContain('HTML is not allowed');
  expect(btn(w, 'Save draft').element.disabled).toBe(true);
  await sub.setValue('Prepared **from your data**.');
  expect(w.find('[data-test=cms-preview]').html()).toContain('<strong>from your data</strong>');
  await btn(w, 'Save draft').trigger('click'); await settle();
  expect(puts).toHaveLength(1);
  expect(puts[0]).toMatchObject({expected_revision: 0, data: {blocks: {'landing.hero.sub': 'Prepared **from your data**.'}}});
  expect(w.text()).toContain('Draft saved');
  w.unmount();
});

// ---------- support access ----------

test('ADM04: a support operator opens a client workspace under a grant; requests carry the acting header and the banner shows', async () => {
  const grant = {id: 'grt_1', org_id: 'org-c', client_org_name: 'Client Co (synthetic)', scope: 'read', status: 'active', reason: 'Help with upload',
    expires_at: '2026-10-20T10:00:00Z', created_by_email: 'admin@client.example'};
  let acting = false;
  const routes = {
    'GET /me': ({headers}) => {
      acting = headers['X-Records-Acting-Org'] === 'org-c';
      return acting
        ? json(200, {user: {id: 'u-s', name: 'Sunil', email: 'support_operator.demo@records.example'}, org: {id: 'org-c', name: 'Client Co (synthetic)', kind: 'company'}, csrf: 'csrf-token-1',
          subscription: {tier: 'free', status: 'trial', entitlements: []}, role: 'support_operator', role_label: 'Support operator · support access (read-only)', workspace: 'company', org_kind: 'company',
          capabilities: ['workspace.read', 'location.read', 'source.read', 'output.read'], location_ids: [], acting: {grant_id: 'grt_1', scope: 'read', client_org_name: 'Client Co (synthetic)', expires_at: grant.expires_at}})
        : me('support_operator', ['support.access', 'audit.read', 'operations.read'])['GET /me']();
    },
    'GET /support/access': () => json(200, {items: [grant], note: 'Open only for the stated reason.'}),
    'GET /audit': () => json(200, {items: [], org_names: {}, cross_org: false}),
  };
  const {w, mock} = await mountAt('/records/workspace/admin/security?tab=support', {routes});
  expect(w.find('h1').text()).toBe('Audit, privacy, retention and support access');
  expect(w.text()).toContain('Client Co (synthetic)');
  await w.find('button[aria-label="Open workspace of Client Co (synthetic)"]').trigger('click'); await settle();
  expect(acting).toBe(true);
  expect(window.location.pathname).toBe('/records/workspace');
  expect(w.find('[data-test=support-banner]').text()).toContain('Support access (read-only)');
  expect(w.find('[data-test=support-banner]').text()).toContain('grt_1');
  const after = mock.calls.filter(c => c.url.includes('/locations'));
  expect(after.length).toBeGreaterThan(0);
  expect(after.every(c => c.headers['X-Records-Acting-Org'] === 'org-c')).toBe(true);
  await btn(w, 'Leave support access').trigger('click'); await settle();
  expect(session.acting).toBe(null);
  w.unmount();
});

test('ADM04: a client administrator grants read access with a reason; field errors from the server are shown', async () => {
  const posts = [];
  const routes = {...me('company_admin', ['support.grant', 'audit.read', 'privacy.manage', 'organization.read'], {id: 'org-1', name: 'Rao Textiles', kind: 'company'}),
    'GET /audit': () => json(200, {items: [], org_names: {}}),
    'GET /support/grants': () => json(200, {items: [], grantees: [{id: 'org-p', name: 'Records platform (synthetic)', kind: 'platform'}], scopes: ['read', 'prepare']}),
    'POST /support/grants': ({body}) => { posts.push(body); return body.reason.length < 5 ? json(422, {error: 'check', code: 'validation_failed', fields: {reason: 'Say why access is needed (5 to 200 characters).'}}) : json(201, {id: 'grt_9', grantee_org_name: 'Records platform (synthetic)', expires_at: '2026-10-19T12:00:00Z'}); }};
  const {w} = await mountAt('/records/workspace/admin/security?tab=support', {routes});
  await w.find('#sg-grantee').setValue('org-p');
  await w.find('#sg-reason').setValue('no');
  await btn(w, 'Grant access').trigger('click'); await settle();
  expect(w.text()).toContain('Say why access is needed');
  await w.find('#sg-reason').setValue('Help with the September upload');
  await btn(w, 'Grant access').trigger('click'); await settle();
  expect(posts[1]).toMatchObject({grantee_org_id: 'org-p', scope: 'read', hours: 24, reason: 'Help with the September upload'});
  expect(w.text()).toContain('Access granted to Records platform (synthetic)');
  w.unmount();
});

// ---------- operations ----------

test('ADM05: failures show error codes and blocker details; retry needs a confirming click', async () => {
  const posts = [];
  const routes = {...me('platform_admin', ['operations.read', 'operations.manage', 'audit.read']),
    'GET /admin/operations': () => json(200, {generated_at: new Date().toISOString(), can_manage: true, intake: {intake_paused: false},
      queues: [{name: 'bundles', label: 'Register bundles', workers: 2, counts: {partial: 1}, item_counts: {done: 3, failed: 1}, durations: {count: 1, p50_ms: 900, p95_ms: 900, max_ms: 900}}],
      per_org: [], objectives: {note: 'Planning requirement, not achieved capacity.', active_jobs_per_org_limit: 3},
      jobs: [{queue: 'bundles', id: 'bdl_1', org_id: 'org-c', org_name: 'Client Co', status: 'partial', done: 3, failed: 1, total: 4, age_ms: 900, cancellable: false, retryable_items: 1}],
      failures: [{queue: 'bundles', job_id: 'bdl_1', org_name: 'Client Co', item: 4, subject: 'Form 12A', status: 'failed', error_code: 'VALUE_TOO_WIDE', error: 'Draft rendering blocked',
        blockers: [{code: 'VALUE_TOO_WIDE', field: 'c02', message: 'This exact value cannot be rendered legibly'}], at: '2026-10-18T09:00:00Z', retryable: true}]}),
    'POST /admin/operations/bundles/:id/retry': ({body, params}) => { posts.push([params.id, body]); return json(202, {id: params.id, retried_items: [4]}); }};
  const {w} = await mountAt('/records/workspace/admin/operations', {routes});
  expect(w.find('h1').text()).toBe('Processing operations');
  expect(w.text()).toContain('VALUE_TOO_WIDE');
  expect(w.text()).toContain('c02 — This exact value cannot be rendered legibly');
  const retry = w.find('button[aria-label="Retry failed items of bdl_1"]');
  await retry.trigger('click'); await settle();
  expect(posts).toHaveLength(0);
  await w.find('button[aria-label="Confirm retry bdl_1"]').trigger('click'); await settle();
  expect(posts).toEqual([['bdl_1', {}]]);
  expect(w.text()).toContain('same pack, same file names');
  w.unmount();
});

test('ADM05: a system administrator turns a client\'s register watermark off; other roles do not see the control', async () => {
  const ops = () => json(200, {generated_at: new Date().toISOString(), can_manage: true, intake: {intake_paused: false}, queues: [], per_org: [],
    objectives: {note: 'n', active_jobs_per_org_limit: 3}, jobs: [], failures: []});
  const puts = [];
  let on = true;
  const routes = {...me('platform_admin', ['operations.read', 'operations.manage', 'branding.manage']),
    'GET /admin/operations': ops,
    'GET /admin/branding': () => json(200, {orgs: [{org_id: 'org-c', name: 'Client Co', kind: 'company', watermark_enabled: on}]}),
    'PUT /admin/orgs/:id/branding': ({body, params}) => { puts.push([params.id, body]); on = body.watermark_enabled; return json(200, {org_id: params.id, watermark_enabled: on}); }};
  let {w} = await mountAt('/records/workspace/admin/operations', {routes});
  expect(w.text()).toContain('Register watermark per client');
  const box = w.find('input[aria-label="Print the watermark for Client Co"]');
  expect(box.element.checked).toBe(true);
  box.element.checked = false;
  await box.trigger('change'); await settle();
  expect(puts).toEqual([['org-c', {watermark_enabled: false}]]);
  expect(w.text()).toContain('Watermark removed for Client Co');
  w.unmount();
  ({w} = await mountAt('/records/workspace/admin/operations', {routes: {...me('support_operator', ['operations.read']), 'GET /admin/operations': ops}}));
  expect(w.text()).not.toContain('Register watermark per client');
  w.unmount();
});

// ---------- pricing ----------

test('ADM02: the new-checkouts-only policy is stated; a read-only role cannot edit', async () => {
  const builtin = {trial_downloads: 3, plans: [{id: 'starter', name: 'Starter', tier: 'free', price_inr_month: '0.00', includes: ['Free checks']}], credit_plans: [], skus: [],
    consumption: {base_per_register: 1, act_multipliers: {}, format_weights: {}, labour_code_multiplier: 1, return_per_instance: 2}};
  const routes = {...me('billing_admin', ['pricing.read', 'billing.read', 'billing.manage_platform']),
    'GET /admin/pricing': () => json(200, {versions: [], draft: null, builtin, published: {version: 0, status: 'built-in', data: builtin}, can_write: false}),
    'GET /admin/pricing/impact': () => json(200, {active_entitlements: 4, orders: 6, policy: 'Publishing applies to new checkouts and new registrations only.'})};
  const {w} = await mountAt('/records/workspace/admin/pricing', {routes});
  expect(w.find('[data-test=pricing-policy]').text()).toContain('new checkouts only');
  expect(w.find('[data-test=pricing-policy]').text()).toContain('4 active entitlement(s)');
  expect(w.text()).toContain('Read only: your role cannot edit prices');
  expect(btn(w, 'Publish to new checkouts')).toBeUndefined();
  expect(w.find('#pr-price-starter').attributes('readonly')).toBeDefined();
  w.unmount();
});

// ---------- credits and bundle blockers ----------

test('CL-BILL-02 wallet and the bundle preview row with blocker details', async () => {
  const wallet = {credits_mode: true, subscription_active: true, available: 88, wallet: {reserved: 4, included: 60, purchased: 32}, rules: {base_per_register: 1, act_multipliers: {factories: 1.5}, return_per_instance: 2},
    microcopy: 'Credits deduct only on successful generation.', expiry: 'Included credits expire at month end.', skus: [], credit_plans: []};
  let {w} = await mountAt('/records/workspace/billing/wallet', {routes: {'GET /billing/wallet': () => json(200, wallet)}});
  expect(w.find('[data-test=wallet]').text()).toContain('88');
  expect(w.text()).toContain('Credits deduct only on successful generation.');
  w.unmount();
  const bundles = [{id: 'b-9', status: 'partial', done: 1, failed: 1, total: 2, request: {period_from: '2026-09', period_to: '2026-09'},
    items: [{n: 1, format_id: 'a', status: 'done', pages: 1}, {n: 2, format_id: 'b', status: 'failed', error: 'Draft rendering blocked: 1 named fields',
      blockers: [{code: 'MISSING_SCOPE', field: 'establishment_name_address', message: 'Establishment name and address are required'}]}]}];
  ({w} = await mountAt('/records/workspace/runs/b-9/preview', {bundles, progressBundles: false}));
  const row = w.find('[aria-label="Blockers of item 2"]');
  expect(row.text()).toContain('MISSING_SCOPE · establishment_name_address — Establishment name and address are required');
  w.unmount();
});

test('CL-BILL-04: the Pay online button is disabled with the reason when the gateway is not configured; bank transfer still raises an invoice', async () => {
  const quote = {label: 'PROFORMA', buyer_name: 'Rao Textiles', lines: [{description: '100 credits', sac: '998314', quantity: 1, unit_price: '2500.00', amount: '2500.00'}], subtotal: '2500.00',
    gst: {kind: 'intra', rate_percent: '18.00', cgst: '225.00', sgst: '225.00'}, total: '2950.00', credits: 100, kind: 'credits'};
  const posts = [];
  const routes = {
    'GET /billing/wallet': () => json(200, {credits_mode: false, available: 0, wallet: {}, skus: [{id: 'cr-100', name: '100 credits', price: '2500.00'}], credit_plans: [], rules: {}}),
    'GET /billing/settings': () => json(200, {settings: {}}),
    'GET /billing/payments/config': () => json(200, {online: false, test_mode: true, bank_transfer: true, reason: 'Online payment not configured'}),
    'POST /billing/credits/quote': () => json(200, {quote}),
    'POST /billing/payments/bank-transfer': ({body}) => { posts.push(body); return json(201, {invoice: {...quote, number: 'TEST-CR-2026-000007', status: 'unpaid'}}); },
  };
  const {w} = await mountAt('/records/workspace/billing/checkout', {routes});
  await settle();
  const pay = w.find('[data-test=pay-online]');
  expect(pay.element.disabled).toBe(true);
  expect(w.find('[data-test=pay-online-reason]').text()).toBe('Online payment not configured');
  await btn(w, 'Invoice me for bank transfer').trigger('click'); await settle();
  expect(posts).toHaveLength(1);
  expect(w.find('[data-test=bank-invoice]').text()).toContain('TEST-CR-2026-000007');
  w.unmount();
});

test('ADM03: the plan total shown before purchase is the server quote and equals the order amount', async () => {
  const {w, mock} = await mountAt('/app/billing?plan=premium');
  await w.find('select').setValue('3'); await settle();
  const quote = w.find('[data-test=plan-quote]');
  expect(quote.text()).toMatch(/\d+ employees? × .+ × 3 months/);
  expect(quote.text()).toContain('GST 18%');
  const shown = w.find('[data-test=plan-quote-total]').text();
  const qcall = mock.calls.filter(c => c.url === '/api/v2/checkout/quote').pop();
  expect(JSON.parse(qcall.body)).toEqual({plan_id: 'premium', tier: 'premium', months: 3});
  await btn(w, 'Confirm test-mode purchase').trigger('click'); await settle();
  const order = mock.state.orders[mock.state.orders.length - 1].public;
  expect(shown).toBe(money(order.amount));
  w.unmount();
});
