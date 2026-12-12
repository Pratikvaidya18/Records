// Records Workflow live findings on staging db11026, fixed on
// staging-layer1-myspace-20261212:
//   M-01 "Open the holiday calendar" answered with the returns-due card.
//   M-02 "What is the download approval gate?" answered "Nothing waits for your decision".
//   M-03 a consultant preparer with no (assigned) client drew 403s on
//        GET /locations?limit=500 and GET /datasets on MySpace and Processing operations.
import {test, expect, afterEach, beforeEach, vi} from 'vitest';
import {mountAt as mountRaw, settle, apiCalls} from '../src/v2/testing/harness.js';
import {parse} from '../src/v2/assistant.js';
import {holidayAnswer, gateAnswer} from '../src/v2/chat.js';

beforeEach(() => { vi.useFakeTimers({toFake: ['Date'], now: new Date(2026, 9, 19, 10, 0, 0)}); });
const mounted = [];
afterEach(() => { while (mounted.length) { try { mounted.pop().unmount(); } catch { /* gone */ } } vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });
const mountAt = async (...a) => { const r = await mountRaw(...a); mounted.push(r.w); return r; };

const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read', 'applicability.read', 'holiday_calendar.read'];
const ADMIN = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write', 'approval.decide'];
const me = (caps, role = 'company_admin', label = 'Company administrator', workspace = 'company') => ({me: {role, role_label: label, workspace, capabilities: caps, location_ids: []}});
const ok = (status, body) => ({status, body});

async function ask(w, text) {
  const ta = w.find('textarea#ms-ask');
  await ta.setValue(text);
  await ta.trigger('keydown', {key: 'Enter'});
  await settle(20);
}
const lastAssistant = w => w.findAll('[data-test=msg-assistant]').at(-1);

// ---- M-01 ----
test('M-01: holiday calendar prompts parse to the holiday intent, not returns', () => {
  for (const t of ['Open the holiday calendar', 'open holiday calendar', 'Show me the holiday list', 'Which holidays apply?', 'holiday calender']) {
    expect(parse(t).intent, t).toBe('holiday');
  }
  // the status questions keep their intents
  expect(parse("What's due this month?").intent).toBe('returns');
  expect(parse('show the compliance calendar').intent).toBe('returns');
});

test('M-01: "Open the holiday calendar" answers with a working Holiday calendar link, not the returns-due card', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  const returnsBefore = apiCalls(mock, 'GET', '/returns').length;
  await ask(w, 'Open the holiday calendar');
  const msg = lastAssistant(w);
  expect(msg.text()).toContain('Holiday calendar');
  expect(msg.text()).not.toMatch(/returns? (are|is) open/);
  const hrefs = msg.findAll('a').map(a => a.attributes('href'));
  expect(hrefs).toContain('/records/workspace/holiday-calendar');
  expect(hrefs.some(h => /\/returns/.test(h || ''))).toBe(false);
  expect(apiCalls(mock, 'GET', '/returns')).toHaveLength(returnsBefore); // no returns lookup for this turn
  const a = holidayAnswer();
  expect(a.card.links).toEqual([{label: 'Open the Holiday calendar', href: '/records/workspace/holiday-calendar'}]);
});

// ---- M-02 ----
test('M-02: download approval gate questions parse to the gate explainer, not the approvals status', () => {
  for (const t of ['What is the download approval gate?', 'what is the approval gate', 'explain the download gate', 'How does the download approval work?']) {
    expect(parse(t).intent, t).toBe('gate');
  }
  expect(parse('pending approvals').intent).toBe('approvals');
  expect(parse('show my approvals').intent).toBe('approvals');
});

test('M-02: "What is the download approval gate?" explains the gate (different person, exact version, awaiting approval)', async () => {
  const {w, mock} = await mountAt('/myspace/records', me(ADMIN));
  const before = mock.calls.filter(c => c.url.includes('/approvals')).length;
  await ask(w, 'What is the download approval gate?');
  const text = lastAssistant(w).text();
  expect(text).toContain('released only after a different person approves that exact version');
  expect(text).toContain('awaiting approval');
  expect(text).not.toContain('Nothing waits for your decision');
  expect(mock.calls.filter(c => c.url.includes('/approvals')).length).toBe(before); // an explanation, no status lookup
  expect(lastAssistant(w).findAll('a').map(a => a.attributes('href'))).toContain('/records/workspace/approvals');
  expect(gateAnswer().card.title).toBe('Download approval gate');
});

// ---- M-03 ----
const PREPARER = ['workspace.read', 'source.read', 'location.read', 'output.read', 'return.read', 'approval.read', 'repository.read', 'holiday_calendar.read'];
const refused = () => ok(403, {client_id: 'ent_unassigned', code: 'not_assigned', error: 'A consultant preparer works only on clients whose engagement names them.'});
const noClientCtx = extra => ({
  'GET /me/context': () => ok(200, {context: {entity_id: 'ent_unassigned', location_ids: [], period: ''}, entity: null, entities: [], locations: [], periods: [],
    requires_client: true, client_required: true, not_assigned: 'ent_unassigned', org_kind: 'consultant', ...extra}),
  'GET /locations': refused, 'GET /datasets': refused,
});

for (const path of ['/myspace/records', '/records/workspace/admin/operations']) {
  test('M-03: a consultant preparer with no assigned client makes zero /locations or /datasets calls on ' + path, async () => {
    const {w, mock} = await mountAt(path, {...me(PREPARER, 'consultant_preparer', 'Consultant preparer', 'consultant'), orgKind: 'consultant', routes: noClientCtx()});
    await settle(30);
    if (path === '/myspace/records') { await ask(w, "What's due this month?"); await ask(w, 'Open the holiday calendar'); }
    expect(apiCalls(mock, 'GET', '/locations')).toHaveLength(0);
    expect(apiCalls(mock, 'GET', '/datasets')).toHaveLength(0);
  });
}

test('M-03: a consultant desk with no client chosen makes zero /locations or /datasets calls', async () => {
  const {mock} = await mountAt('/myspace/records', {...me(PREPARER, 'consultant_admin', 'Consultant administrator', 'consultant'), orgKind: 'consultant',
    routes: noClientCtx({context: {entity_id: '', location_ids: [], period: ''}, not_assigned: ''})});
  await settle(30);
  expect(apiCalls(mock, 'GET', '/locations')).toHaveLength(0);
  expect(apiCalls(mock, 'GET', '/datasets')).toHaveLength(0);
});

test('M-03: a role without location.read / source.read makes zero /locations or /datasets calls', async () => {
  const caps = ['workspace.read', 'return.read', 'organization.read'];
  const {w, mock} = await mountAt('/myspace/records', me(caps, 'viewer', 'Viewer'));
  await settle(30);
  await ask(w, "What's due this month?");
  expect(apiCalls(mock, 'GET', '/locations')).toHaveLength(0);
  expect(apiCalls(mock, 'GET', '/datasets')).toHaveLength(0);
});

test('M-03: no regression: an authorised consultant with a client chosen still loads locations and datasets', async () => {
  const ent = {id: 'ent-a', name: 'Loom Pvt Ltd', kind: 'client', location_ids: ['loc-pune']};
  const {mock} = await mountAt('/myspace/records', {...me(ADMIN, 'consultant_admin', 'Consultant administrator', 'consultant'), orgKind: 'consultant', routes: {
    'GET /me/context': () => ok(200, {context: {entity_id: 'ent-a', location_ids: [], period: ''}, entity: ent, entities: [ent], locations: [], periods: [], requires_client: true, client_required: false, not_assigned: '', org_kind: 'consultant'}),
  }});
  await settle(30);
  expect(apiCalls(mock, 'GET', '/locations').length).toBeGreaterThan(0);
  expect(apiCalls(mock, 'GET', '/datasets').length).toBeGreaterThan(0);
});

test('M-03: no regression: a company administrator loads locations and datasets as before', async () => {
  const {mock} = await mountAt('/myspace/records', me(ADMIN));
  expect(apiCalls(mock, 'GET', '/locations').length).toBeGreaterThan(0);
  expect(apiCalls(mock, 'GET', '/datasets').length).toBeGreaterThan(0);
});
