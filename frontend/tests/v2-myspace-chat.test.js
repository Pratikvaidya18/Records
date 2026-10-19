// HOME01 MySpace Records as a conversation: opening message from real data,
// typed intents answered by real API calls with structured cards, explicit
// confirmation before generation, clarifying chips, errors with retry,
// server transcript, and sidebar/right-rail clicks answered inline.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mountAt as mountRaw, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';
import {demoReturns} from '../src/v2/testing/mockApi.js';
import {INLINE_ON_MYSPACE, inlineFor} from '../src/v2/inline.js';

beforeEach(() => { vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 9, 19, 10, 0, 0)}); });
const mounted = [];
afterEach(() => { while (mounted.length) { try { mounted.pop().unmount(); } catch { /* already unmounted */ } } vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const mountAt = async (...a) => { const r = await mountRaw(...a); mounted.push(r.w); return r; };
const wide = () => vi.stubGlobal('matchMedia', q => ({matches: /1200px/.test(q), media: q, addEventListener() {}, removeEventListener() {}}));
const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read'];
const ADMIN = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write'];
const me = (caps, role = 'company_admin', label = 'Company administrator') => ({me: {role, role_label: label, workspace: 'company', capabilities: caps, location_ids: []}});

async function ask(w, text) {
  const ta = w.find('textarea#ms-ask');
  await ta.setValue(text);
  await ta.trigger('keydown', {key: 'Enter'});
  await settle(20);
}
const lastAssistant = w => w.findAll('[data-test=msg-assistant]').at(-1);
const posted = mock => apiCalls(mock, 'POST', '/myspace/messages').map(c => JSON.parse(c.body));

test('opening message from real data; composer, labels and the honest footnote', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  expect(w.find('h1').text()).toBe('Good morning, Priya');
  expect(w.find('[data-test=ms-workspace]').text()).toBe('Company / group workspace');
  const log = w.find('[role=log]');
  expect(log.attributes('aria-live')).toBe('polite');
  const open = w.find('[data-test=ms-opening]').text();
  expect(open).toContain('1 return need attention (1 overdue)');                // PF ECR overdue; ESI filed; PT due after 30 days
  expect(open).toContain('Sep 2026 data ready to prepare');
  expect(open).toContain('4 locations');
  expect(open).toContain('no bundle generated yet');
  expect(apiCalls(mock, 'GET', '/returns')).not.toHaveLength(0);
  expect(w.find('label[for=ms-ask]').text()).toBe('Ask Records');
  expect(w.find('button[aria-label=Send]').exists()).toBe(true);
  expect(w.text()).toContain('Guided assistant: rule-based and scripted for this build. No AI service is connected; every answer comes from your workspace data.');
  expect(w.findAll('.r-ms-sugg button').map(b => b.text())).toContain("What's due this month?");
  expect(w.findAll('.r-ms-sc').map(a => a.text())).toEqual(['New register run', 'Prepare a return', 'Upload data', 'Repository']);
  expect(w.find('.r-ms-hero, .r-hero').exists()).toBe(false);
  w.unmount();
});

test('shortcuts and actions follow capabilities: an auditor sees no run, upload or validation', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(READ, 'auditor', 'Auditor / read only'));
  expect(w.findAll('.r-ms-sc').map(a => a.text())).toEqual(['Prepare a return', 'Repository']);
  await ask(w, 'check my data for September 2026');
  expect(lastAssistant(w).text()).toContain('cannot run validations');
  expect(apiCalls(mock, 'POST', '/validations')).toHaveLength(0);
  w.unmount();
});

test("typed: what's due → returns card; Enter sends, Shift+Enter does not; both turns saved on the server", async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  const ta = w.find('textarea#ms-ask');
  await ta.setValue('line one');
  await ta.trigger('keydown', {key: 'Enter', shiftKey: true});
  await settle();
  expect(w.findAll('[data-test=msg-user]')).toHaveLength(0);
  await ask(w, "What's due this month?");
  expect(w.findAll('[data-test=msg-user]').at(-1).text()).toContain("What's due this month?");
  const card = lastAssistant(w);
  expect(card.findAll('[data-test=chat-return]').map(r => r.text()).join(' ')).toContain('PF ECR and remittance');
  expect(card.text()).toContain('Overdue');
  expect(card.find('[data-test=chat-understood]').text()).toContain('Oct 2026');
  expect(link(card, 'View all returns').attributes('href')).toBe('/records/workspace/returns');
  const saved = posted(mock);
  expect(saved.map(m => m.role)).toEqual(['user', 'assistant']);
  expect(saved[0]).toMatchObject({role: 'user', source: 'typed', text: "What's due this month?"});
  expect(saved[1].card.type).toBe('returns');
  expect(JSON.stringify(saved[1].card).length).toBeLessThan(16 * 1024);
  expect(document.activeElement?.id).toBe('ms-ask');
  w.unmount();
});

test('prepare: applicability with the BundleBuilder request, nothing generated until the explicit click, then live progress', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  await ask(w, 'Prepare labour inspection registers for Bengaluru for September 2026');
  const req = {dataset_id: 'ds-demo', period_from: '2026-09', period_to: '2026-09', location_ids: ['loc-blr'], inspection: 'labour'};
  expect(JSON.parse(apiCalls(mock, 'POST', '/applicability')[0].body)).toEqual(req);
  const card = lastAssistant(w);
  expect(card.find('[data-test=chat-understood]').text()).toContain('Bengaluru');
  expect(card.text()).toContain('Contractor site with CLRA licence');
  expect(apiCalls(mock, 'POST', '/bundles')).toHaveLength(0);
  await btn(card, 'Generate bundle (1 register)').trigger('click');
  await settle(20);
  expect(JSON.parse(apiCalls(mock, 'POST', '/bundles')[0].body)).toEqual(req);
  expect(card.text()).toContain('Confirmed');
  for (let i = 0; i < 6 && !w.find('[data-test=chat-progress-status]').text().includes('Done'); i++) { await new Promise(r => setTimeout(r, 1600)); await settle(); }
  const progress = w.find('[data-test=chat-progress]');
  expect(progress.find('[data-test=chat-progress-status]').text()).toBe('Done');
  expect(progress.text()).toContain('3 of 3 registers generated');
  expect(link(progress, 'Open preview').attributes('href')).toMatch(/\/records\/workspace\/runs\/b-\d+\/preview/);
  await btn(progress, 'Download ZIP').trigger('click'); await settle();
  expect(progress.text()).toContain('Downloading needs a paid plan');                  // 402 kept, as on Preview
  w.unmount();
}, 30000);

test('clarifying question: no location → chips for each location and All locations', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  await ask(w, 'sept ka PF pack');
  const card = lastAssistant(w);
  expect(card.text()).toContain('Which location');
  const chips = card.findAll('.r-chip').map(b => b.text());
  expect(chips).toEqual(['Bengaluru HQ office', 'Pune plant', 'Chennai contractor site', 'Gurugram sales office', 'All locations']);
  expect(apiCalls(mock, 'POST', '/applicability')).toHaveLength(0);
  await btn(card, 'Pune plant').trigger('click'); await settle(20);
  expect(JSON.parse(apiCalls(mock, 'POST', '/applicability')[0].body)).toMatchObject({location_ids: ['loc-pune'], inspection: 'pf', period_from: '2026-09'});
  expect(lastAssistant(w).find('[data-test=chat-understood]').text()).toContain('Pune');
  w.unmount();
});

test('explainer: PF ceiling from GET /parameters with provenance and the legal line', async () => {
  // Shaped like the real GET /parameters: the value depends on the date asked.
  const pf = date => date >= '2026-09-17'
    ? {key: 'epf.wage_ceiling', value: '25000.00', effective_from: '2026-09-17', provenance: {source: 'S.O. 5109(E) dated 17 Sep 2026', status: 'corroborated_secondary'}}
    : {key: 'epf.wage_ceiling', value: '15000.00', effective_from: '2014-09-01', provenance: {source: 'EPF Scheme para 2(f)', status: 'corroborated_secondary'}};
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), routes: {'GET /parameters': ({query}) => ({status: 200, body: {date: query.date, parameters: [pf(query.date)]}})}});
  await ask(w, 'What is the PF wage ceiling?');
  const card = lastAssistant(w);
  expect(apiCalls(mock, 'GET', '/parameters').length).toBeGreaterThan(0);
  expect(card.text()).toContain('₹15,000');
  expect(card.text()).toContain('until 16 Sep 2026');
  expect(card.text()).toContain('₹25,000');
  expect(card.text()).toContain('from 17 Sep 2026');
  expect(apiCalls(mock, 'GET', '/parameters').map(c => new URL(c.url, 'http://x').searchParams.get('date'))).toEqual(['2026-10-19', '2026-09-16']);
  expect(card.text()).toContain('S.O. 5109(E)');
  expect(card.text()).toContain('Corroborated');
  expect(card.text()).toContain('Legal certification remains with your compliance reviewer');
  w.unmount();
});

test('an API error shows inline in the bubble with Retry', async () => {
  let fail = true;
  const {w} = await mountAt('/myspace/records', {...me(ADMIN), routes: {'POST /validations': () => (fail ? {status: 500, body: {error: 'compliance engine unavailable'}} : {status: 200, body: {tier: 'free', checks_run: 3, checks_passed: 2, findings: [{check: 'arith.gross', severity: 'error', blocking: true, employee: 'E004', period: '2026-09', message: 'Gross does not equal the sum of earnings.'}]}})}});
  await ask(w, 'validate september');
  expect(lastAssistant(w).find('[role=alert]').text()).toContain('compliance engine unavailable');
  fail = false;
  await btn(lastAssistant(w), 'Retry').trigger('click'); await settle(20);
  const card = lastAssistant(w);
  expect(card.text()).toContain('arith.gross');
  expect(link(card, 'Open full checks').attributes('href')).toBe('/records/workspace/runs/new/validation');
  w.unmount();
});

test('unrecognised text: a polite fallback with what it can do, as buttons', async () => {
  const {w} = await mountAt('/myspace/records', me(ADMIN));
  await ask(w, 'asdf qwerty');
  const card = lastAssistant(w);
  expect(card.text()).toContain('did not recognise');
  expect(card.findAll('button.r-chip').length).toBeGreaterThan(3);
  w.unmount();
});

test('history from the server; Clear history deletes only after confirming', async () => {
  const chat = [{id: 'msg-a', role: 'user', source: 'typed', text: 'earlier question', created_at: '2026-10-18T09:00:00Z'}, {id: 'msg-b', role: 'assistant', text: 'earlier answer', created_at: '2026-10-18T09:00:01Z'}];
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), chat});
  expect(w.text()).toContain('earlier question');
  expect(w.text()).toContain('Earlier');
  await btn(w, 'Clear history').trigger('click');
  expect(apiCalls(mock, 'DELETE', '/myspace/conversation')).toHaveLength(0);
  await btn(w, 'Delete').trigger('click'); await settle();
  expect(apiCalls(mock, 'DELETE', '/myspace/conversation')).toHaveLength(1);
  expect(w.text()).not.toContain('earlier question');
  w.unmount();
});

test('inline on MySpace: the map covers the sidebar items with a chat equivalent; unavailable items never', () => {
  expect(Object.keys(INLINE_ON_MYSPACE).sort()).toEqual(['HOME02', 'HOME03', 'REP01', 'REP02', 'RET01', 'RET03', 'RUN01', 'RUN03']);
  expect(inlineFor('RET01')).toMatchObject({intent: 'returns', source: 'menu'});
  expect(inlineFor('RUN11')).toBe(null);
  expect(inlineFor('HOME04', 'unavailable')).toBe(null);
});

test('sidebar on MySpace: a plain click opens the work inline (source menu); ctrl-click is left to the browser', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  const item = w.find('.r-nav-item[data-nav=RET01]');
  expect(item.attributes('href')).toBe('/records/workspace/returns');
  const ctrl = new MouseEvent('click', {bubbles: true, cancelable: true, button: 0, ctrlKey: true});
  item.element.dispatchEvent(ctrl); await settle();
  expect(ctrl.defaultPrevented).toBe(false);                                      // the browser opens a new tab
  expect(w.findAll('[data-test=msg-user]')).toHaveLength(0);
  await item.trigger('click', {button: 0}); await settle(20);
  expect(window.location.pathname).toBe('/myspace/records');
  expect(w.findAll('[data-test=msg-user]').at(-1).text()).toContain('Returns overview');
  expect(lastAssistant(w).findAll('[data-test=chat-return]').length).toBeGreaterThan(0);
  expect(posted(mock)[0]).toMatchObject({role: 'user', source: 'menu', text: 'Returns overview'});
  expect(w.find('.r-nav-item.active').attributes('data-nav')).toBe('HOME01');
  // Inspection pack builder → type chips → applicability
  await w.find('.r-nav-item[data-nav=REP02]').trigger('click', {button: 0}); await settle(20);
  await btn(lastAssistant(w), 'PF').trigger('click'); await settle(20);
  expect(JSON.parse(apiCalls(mock, 'POST', '/applicability').at(-1).body)).toMatchObject({inspection: 'pf', period_from: '2026-09', location_ids: ['loc-blr', 'loc-pune', 'loc-chn', 'loc-ggn']});
  expect(lastAssistant(w).text()).toContain('Generate bundle');
  w.unmount();
});

test('off MySpace the same sidebar click navigates as before', async () => {
  const {w} = await mountAt('/records/workspace/locations', me(ADMIN));
  await w.find('.r-nav-item[data-nav=RET01]').trigger('click', {button: 0}); await settle();
  expect(window.location.pathname).toBe('/records/workspace/returns');
  w.unmount();
});

test('right rail on MySpace: a return opens inline and is marked filed with its reference; acknowledged needs one', async () => {
  wide();
  const {w, mock} = await mountAt('/myspace/records', {...me(ADMIN), routes: {'GET /returns': () => ({status: 200, body: demoReturns()})}});
  await w.find('aside.r-rail [data-test=rail-return]').trigger('click', {button: 0}); await settle(20);
  expect(window.location.pathname).toBe('/myspace/records');
  expect(posted(mock)[0]).toMatchObject({source: 'rail', text: 'PF ECR and remittance · Bengaluru HQ office · Sep 2026'});
  const card = lastAssistant(w);
  await btn(card, 'Mark as acknowledged').trigger('click'); await settle();
  await card.find('form.r-cc-mark').trigger('submit'); await settle();
  expect(card.text()).toContain('Enter the acknowledgement reference.');
  expect(apiCalls(mock, 'POST', '/returns/ret-pf-blr-2026-09/status')).toHaveLength(0);
  await btn(card, 'Cancel').trigger('click'); await settle();
  await btn(card, 'Mark as filed').trigger('click'); await settle();
  await card.find('form.r-cc-mark input').setValue('SYN-ESI-2026-0002');
  await card.find('form.r-cc-mark').trigger('submit'); await settle(20);
  expect(JSON.parse(apiCalls(mock, 'POST', '/returns/ret-pf-blr-2026-09/status')[0].body)).toMatchObject({status: 'filed', reference: 'SYN-ESI-2026-0002'});
  expect(card.text()).toContain('Filed');
  expect(w.text()).toContain('marked as filed, reference SYN-ESI-2026-0002');
  w.unmount();
});
