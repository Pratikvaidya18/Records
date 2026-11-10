import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';
import {matchPath, redirectFor} from '../src/v2/router.js';
import {statusOf} from '../src/v2/nav.js';
import {demoReturns} from '../src/v2/testing/mockApi.js';
import cfg from '../../docs/design/Records_UI_UX/MENU_CONFIG.json';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const SCREEN = Object.fromEntries(cfg.screens.map(s => [s.id, s]));
const MENU = Object.fromEntries(cfg.menus.map(m => [m.id, m]));
// The MENU_CONFIG part of the sidebar, in order. Phase-2 workstreams append owner-sitemap items
// (admin-nav.js, review-nav.js, gov-nav.js); sidebarAll shows everything.
const CORE_TITLES = new Set(cfg.screens.map(s => s.title));
const CORE_GROUPS = new Set(cfg.menus.flatMap(m => m.groups.map(g => g.label)));
const sidebarAll = w => w.findAll('.r-nav-group').map(g => [g.find('.r-nav-section').text(), g.findAll('.r-nav-label').map(l => l.text())]);
const sidebar = w => sidebarAll(w).filter(([g]) => CORE_GROUPS.has(g)).map(([g, items]) => [g, items.filter(t => CORE_TITLES.has(t))]).filter(([, items]) => items.length);
const expected = (ws, drop = []) => [...MENU.myspace.groups, ...MENU[ws].groups]
  .map(g => [g.label, g.screenIds.filter(id => !drop.includes(id)).map(id => SCREEN[id].title)]).filter(([, items]) => items.length);
const navHref = (w, id) => w.find(`.r-nav-item[data-nav="${id}"]`).attributes('href');
const wide = () => vi.stubGlobal('matchMedia', q => ({matches: /1200px/.test(q), media: q, addEventListener() {}, removeEventListener() {}}));
const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read', 'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read'];

test('sidebar: groups and labels exactly from MENU_CONFIG for the workspace (fallback from org kind until /me sends roles)', async () => {
  let {w} = await mountAt('/records/workspace');
  expect(sidebar(w)).toEqual(expected('company'));
  expect(sidebar(w)).toEqual([
    ['MySpace', ['MySpace Records']],
    ['Work', ['Workspace overview', 'Work queue and history', 'My approvals']],
    ['Prepare', ['Run details and scope', 'Upload or connect source', 'Input templates and synonyms', 'Returns overview']],
    ['Records', ['Documents and evidence repository', 'Inspection pack builder', 'Obligations, reminders and filing evidence']],
    ['Organization', ['Companies and group', 'Company profile and history', 'Establishments and locations', 'People and access']],
    ['Account', ['Billing, checkout and invoices', 'Help and product status']],
  ]);
  expect(navHref(w, 'RUN01')).toBe('/records/workspace/runs/new/context');
  expect(navHref(w, 'RUN03')).toBe('/records/workspace/runs/new/sources');
  expect(navHref(w, 'ORG02')).toBe('/records/workspace/organizations/org-1');
  expect(navHref(w, 'REP02')).toBe('/records/workspace/inspection-packs/new');
  expect(navHref(w, 'RET03')).toBe('/records/workspace/returns/reminders');
  expect(w.find('.r-nav-item[data-nav=HOME04] .r-nav-tag').exists()).toBe(false); // live (phase 2 B)
  expect(w.find('.r-nav-item[data-nav=HOME02]').classes()).toContain('active');
  w.unmount();
  for (const kind of ['consultant', 'contractor']) {
    ({w} = await mountAt('/records/workspace', {orgKind: kind}));
    expect(sidebar(w)).toEqual(expected(kind));
    w.unmount();
  }
});

test('sidebar: workspace and capabilities from /me; items the role cannot use are hidden', async () => {
  let {w} = await mountAt('/records/workspace/repository', {me: {workspace: 'review', role: 'reviewer', role_label: 'Independent reviewer', capabilities: [...READ, 'approval.decide']}});
  expect(sidebar(w)).toEqual(expected('review'));
  expect(w.find('.r-top-who').text()).toContain('Independent reviewer');
  w.unmount();
  ({w} = await mountAt('/records/workspace', {me: {workspace: 'audit', role: 'auditor', capabilities: READ}}));
  expect(sidebar(w)).toEqual(expected('audit'));
  w.unmount();
  const userCaps = [...READ, 'source.write', 'validation.run', 'output.create', 'return.write'];
  ({w} = await mountAt('/records/workspace', {me: {workspace: 'company', role: 'company_user', capabilities: userCaps}}));
  expect(sidebar(w)).toEqual(expected('company', ['ORG04']));                      // access.manage needed
  w.unmount();
  ({w} = await mountAt('/records/workspace/access', {me: {workspace: 'company', role: 'company_user', capabilities: userCaps}}));
  expect(w.find('[data-unavailable=ORG04]').text()).toContain('You do not have access to this screen.');
  w.unmount();
});

test('top bar shows organisation context; the work queue badge counts runs generating now', async () => {
  const bundles = [
    {id: 'b-1', status: 'running', done: 1, total: 3, request: {}, created_at: '2026-10-10T00:00:00Z'},
    {id: 'b-2', status: 'queued', done: 0, total: 3, request: {}, created_at: '2026-10-11T00:00:00Z'},
    {id: 'b-3', status: 'done', done: 3, total: 3, request: {}, created_at: '2026-10-09T00:00:00Z'},
  ];
  const {w} = await mountAt('/records/workspace/locations', {bundles, orgKind: 'contractor'});
  expect(w.find('.r-nav-item[data-nav=HOME03] .r-nav-badge').text()).toContain('2');
  const top = w.find('.r-top-org').text();
  expect(top).toContain('Rao Textiles');
  expect(top).toContain('Contractor · Contractor workspace');
  expect(top).toContain('Free plan');
  expect(top).toContain('Synthetic demo data');
  expect(w.find('.r-nav-item.active').attributes('data-nav')).toBe('ORG03');
  expect(w.find('.r-crumbs').text()).toContain('Establishments and locations');
  w.unmount();
});

test('redirects: every earlier route lands on its MENU_CONFIG route, carrying the query', async () => {
  expect(redirectFor('/', '')).toBe('/records');
  expect(redirectFor('/login', '?next=/app/data')).toBe('/records/sign-in?next=%2Fapp%2Fdata');
  expect(redirectFor('/app', '')).toBe('/myspace/records');
  expect(redirectFor('/app/validate', '?dataset=x&period=2026-09')).toBe('/records/workspace/runs/new/validation?dataset=x&period=2026-09');
  expect(redirectFor('/app/bundles/', '?format=f1')).toBe('/records/workspace/runs/new/documents?format=f1');
  expect(redirectFor('/app/bundles/b-1', '')).toBe('/records/workspace/runs/b-1/preview');
  expect(redirectFor('/app/records', '?step=package&bundle=b-2')).toBe('/records/workspace/runs/b-2/delivery');
  expect(redirectFor('/app/library', '?act_code=clra')).toBe('/records/workspace/repository?act_code=clra&tab=library');
  expect(redirectFor('/app/returns', '')).toBe('/records/workspace/returns/reminders');
  expect(redirectFor('/app/classic', '')).toBe('/records/workspace/classic-mapping');
  expect(redirectFor('/records/workspace', '')).toBe(null);
  expect(matchPath('/records/workspace/classic-mapping').name).toBe('classic');

  let {w} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09');
  expect(window.location.pathname + window.location.search).toBe('/records/workspace/runs/new/validation?dataset=ds-demo&period=2026-09');
  expect(w.find('[aria-current=step]').text()).toContain('Mandatory checks');
  expect(w.find('form[aria-label="Validation settings"]').exists()).toBe(true);
  w.unmount();
  ({w} = await mountAt('/app/library?act_code=clra'));
  expect(window.location.pathname).toBe('/records/workspace/repository');
  expect(w.find('[role=tab][aria-selected=true]').text()).toBe('Format library');
  expect(w.find('[data-test=lib-count]').text()).toBe('1');
  w.unmount();
  ({w} = await mountAt('/app/bundles/b-1', {bundles: [{id: 'b-1', status: 'done', done: 3, total: 3, request: {period_from: '2026-09', period_to: '2026-09'}}], bundleSteps: [['done', 3]]}));
  expect(window.location.pathname).toBe('/records/workspace/runs/b-1/preview');
  expect(w.find('[aria-current=step]').text()).toContain('Preview');
  expect(w.find('.r-nav-item.active').attributes('data-nav')).toBe('RUN01');
  expect(w.text()).toContain('3 of 3 registers generated');
  w.unmount();
});

test('run stepper: the 14 steps of runStepper (RUN09 Requests and RUN10 Advisory after the checks); moving between them keeps dataset, periods, locations and preset; generate opens Processing', async () => {
  const {w, mock} = await mountAt('/records/workspace/runs/new/context');
  expect(w.findAll('.r-run-steps button').map(b => b.text().replace(/Unavailable|Partly available/, '').replace(/^\d+/, ''))).toEqual(cfg.runStepper.map(s => s.label));
  expect(w.find('[data-step=facts]').text()).not.toContain('Unavailable'); // live (phase 2 B)
  expect(w.find('[data-step=approval]').text()).not.toContain('Unavailable');
  expect(link(w, 'Manage locations').attributes('href')).toBe('/records/workspace/locations');
  await w.find('input[type=checkbox][value="2026-08"]').setValue(true);
  await w.find('input[type=checkbox][value=loc-ggn]').setValue(false);
  expect(w.find('[data-test=run-context]').text()).toContain('3 of 4 locations');
  await btn(w, 'Continue to Applicability').trigger('click'); await settle();
  expect(window.location.pathname).toBe('/records/workspace/runs/new/applicability');
  expect(apiCalls(mock, 'GET', '/regime').map(c => c.url).sort()).toEqual(['/api/v2/regime?period=2026-08', '/api/v2/regime?period=2026-09']);
  expect(btn(w, 'Generate bundle')).toBeUndefined();                            // applicability only
  await w.find('[data-step=sources]').trigger('click'); await settle();
  expect(w.find('input[name=run-dataset][value=ds-demo]').element.checked).toBe(true);
  expect(w.find('a[href="/api/v2/templates/input.xlsx"]').exists()).toBe(true);
  await w.find('[data-step=source-review]').trigger('click'); await settle();
  expect(w.text()).toContain('ರವಿ ಕುಮಾರ್');
  await w.find('[data-step=mapping]').trigger('click'); await settle();
  expect(w.find('[data-test=mapping-step]').exists()).toBe(true); // map your own file (phase 2 B)
  await w.find('[data-step=facts]').trigger('click'); await settle();
  expect(w.find('[data-test=facts-step]').exists()).toBe(true);
  await w.find('[data-step=validation]').trigger('click'); await settle();
  await w.find('form[aria-label="Validation settings"]').trigger('submit'); await settle();
  const v = JSON.parse(apiCalls(mock, 'POST', '/validations')[0].body);
  expect(v.periods.sort()).toEqual(['2026-08', '2026-09']);
  expect([...v.location_ids].sort()).toEqual(['loc-blr', 'loc-chn', 'loc-pune']); // a set: the paged picker orders by name
  expect(cfg.runStepper.map(s => s.screenId).slice(6, 9)).toEqual(['RUN08', 'RUN09', 'RUN10']);
  await btn(w, 'Continue to Requests').trigger('click'); await settle();
  expect(window.location.pathname).toBe('/records/workspace/runs/new/requests');
  expect(w.find('[aria-current=step]').text()).toContain('Requests');
  expect(btn(w, 'Continue to Advisory')).toBeDefined();                          // optional: no bundle yet, still continues
  await w.find('[data-step=documents]').trigger('click'); await settle();
  await btn(w, 'PF').trigger('click');
  await w.find('[data-step=context]').trigger('click'); await settle();
  expect(w.find('input[type=checkbox][value=loc-ggn]').element.checked).toBe(false);   // kept
  await w.find('[data-step=documents]').trigger('click'); await settle();
  expect(btn(w, 'PF').attributes('aria-pressed')).toBe('true');                         // preset kept
  expect(w.findAll('select')[1].element.value).toBe('2026-08');
  expect(w.findAll('select')[2].element.value).toBe('2026-09');
  await w.find('form[aria-labelledby=r-bb-h]').trigger('submit'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/bundles')[0].body)).toMatchObject({dataset_id: 'ds-demo', period_from: '2026-08', period_to: '2026-09', inspection: 'pf', location_ids: ['loc-blr', 'loc-chn', 'loc-pune']});
  expect(window.location.pathname).toMatch(/^\/records\/workspace\/runs\/b-\d+\/processing$/);
  const id = window.location.pathname.split('/')[4];
  expect(w.find('[aria-current=step]').text()).toContain('Processing');
  expect(w.find('[data-test=run-context]').text()).toContain(id);
  expect(w.find('[data-test=run-context]').text()).toContain('PF');
  await w.find('[data-step=approval]').trigger('click'); await settle();
  expect(w.find('[data-test=approval-step]').exists()).toBe(true);
  await w.find('[data-step=delivery]').trigger('click'); await settle();
  expect(window.location.pathname).toBe(`/records/workspace/runs/${id}/delivery`);
  expect(w.text()).toContain('What the ZIP contains');
  expect(w.text()).toContain('A generated or downloaded file is not a filed return');
  expect(link(w, 'Open in Repository').attributes('href')).toBe('/records/workspace/repository?bundle=' + id);
  w.unmount();
});

test('screens without a backend render Unavailable with title, goal and reason — never data', async () => {
  // Screens still pending in this build (computed, so it stays honest as workstreams land).
  const pending = Object.values(SCREEN).filter(s => statusOf(s.id) === 'unavailable' && s.scopePolicy !== 'public' && !s.proposedRoute.includes(':') && s.id !== 'GOV02').slice(0, 3).map(s => [s.proposedRoute, s.id]);
  for (const [path, id] of pending) {
    const {w} = await mountAt(path, {orgKind: 'consultant'});
    const u = w.find(`[data-unavailable=${id}]`);
    expect(u.find('h1').text()).toBe(SCREEN[id].title);
    expect(u.text()).toContain(SCREEN[id].goal);
    expect(u.text()).toContain('Not available in this build.');
    expect(u.find('[data-test=unavailable-reason]').text().length).toBeGreaterThan(20);
    expect(u.findAll('table')).toHaveLength(0);
    w.unmount();
  }
});

test('GOV02 (built in phase 2 D) is the governance menu\'s screen: a company administrator has no access, a rule.read user gets the screen', async () => {
  let {w} = await mountAt('/records/workspace/governance/rules');
  expect(w.text()).toContain('You do not have access to this screen.');
  w.unmount();
  ({w} = await mountAt('/records/workspace/governance/rules', {me: {role: 'compliance_author', role_label: 'Compliance author', workspace: 'governance', capabilities: ['workspace.read', 'rule.read'], location_ids: []}}));
  expect(w.find('#r-main').text()).toContain('Legal sources and effective-dated rules');
  expect(w.text()).not.toContain('You do not have access to this screen.');
  w.unmount();
});

test('returns: RET01 overview and RET03 filing evidence share /returns; the not-filed note and unsupported list are shown', async () => {
  let {w, mock} = await mountAt('/records/workspace/returns?from=2026-09&to=2026-11');
  expect(w.find('h1').text()).toBe('Returns overview');
  expect(apiCalls(mock, 'GET', '/returns')[0].url).toBe('/api/v2/returns?from=2026-09&to=2026-11');
  expect(w.text()).toContain('Prepare a return directly');
  expect(w.findAll('.r-ret-item')).toHaveLength(3);
  expect(btn(w, 'Mark as filed')).toBeUndefined();
  w.unmount();
  ({w, mock} = await mountAt('/records/workspace/returns/reminders?from=2026-09&to=2026-11'));
  expect(w.find('h1').text()).toBe('Obligations, reminders and filing evidence');
  expect(w.find('[data-test=not-filed-note]').text()).toContain('A generated or downloaded file is not a filed return.');
  expect(w.find('[data-test=returns-note]').text()).toContain('Records does not file returns');
  const items = w.findAll('.r-ret-item');
  expect(items.map(i => i.find('[data-test=return-status]').text())).toEqual(['Overdue', 'Filed', 'Due']);
  expect(items[0].find('.r-badge.r-ok').text()).toContain('Verified');
  expect(items[1].text()).toContain('by date: overdue');
  expect(w.find('[data-test=unsupported]').text()).toContain('CLRA half-yearly return (Form XXIV)');
  await w.find('select[aria-label=Status]').setValue('due');
  expect(w.findAll('.r-ret-item')).toHaveLength(1);
  w.unmount();
});

test('returns: mark as filed / acknowledged posts status, reference and note with CSRF; acknowledged needs a reference; reopen as due', async () => {
  const {w, mock} = await mountAt('/records/workspace/returns/reminders?from=2026-09&to=2026-11');
  const pf = () => w.find('[data-return=ret-pf-blr-2026-09]');
  await pf().findAll('button').find(b => b.text() === 'Mark as filed').trigger('click'); await settle();
  await w.find('#rt-ref').setValue('ECR-12345');
  await w.find('#rt-note').setValue('Paid by NEFT');
  await pf().find('form').trigger('submit'); await settle();
  const post = () => apiCalls(mock, 'POST', '/returns/ret-pf-blr-2026-09/status');
  expect(JSON.parse(post()[0].body)).toEqual({status: 'filed', reference: 'ECR-12345', note: 'Paid by NEFT'});
  expect(post()[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(pf().find('[data-test=return-status]').text()).toBe('Filed');
  expect(w.text()).toContain('recorded as filed');
  await pf().findAll('button').find(b => b.text() === 'Mark as acknowledged').trigger('click'); await settle();
  await w.find('#rt-ref').setValue('');
  await pf().find('form').trigger('submit'); await settle();
  expect(post()).toHaveLength(1);
  expect(w.text()).toContain('Enter the acknowledgement reference.');
  await pf().find('form button.r-ghost').trigger('click'); await settle();
  await btn(pf(), 'Reopen as due').trigger('click'); await settle();
  await pf().find('form').trigger('submit'); await settle();
  expect(JSON.parse(post()[1].body).status).toBe('due');
  expect(pf().find('[data-test=return-status]').text()).toBe('Overdue');
  w.unmount();
});

test('returns: a 404 from another organisation\'s id is shown, not swallowed', async () => {
  const {w} = await mountAt('/records/workspace/returns/reminders?from=2026-09&to=2026-11', {routes: {'POST /returns/:id/status': () => ({status: 404, body: {error: 'not found', code: 'not_found'}})}});
  await w.find('[data-return=ret-pt-blr-2026-10]').findAll('button').find(b => b.text() === 'Mark as prepared').trigger('click'); await settle();
  await w.find('[data-return=ret-pt-blr-2026-10] form').trigger('submit'); await settle();
  expect(w.find('[data-return=ret-pt-blr-2026-10] [role=alert]').text()).toContain('not found');
  expect(w.find('[data-return=ret-pt-blr-2026-10] [data-test=return-status]').text()).toBe('Due');
  w.unmount();
});

test('right rail (desktop): honest empty states for returns, missing information, jobs and approvals', async () => {
  wide();
  const {w} = await mountAt('/records/workspace/locations', {bundles: [], returns: {items: [], unsupported: [], note: ''}});
  const rail = w.find('aside.r-rail');
  expect(rail.find('[data-test=rail-returns-empty]').text()).toContain('Nothing due or overdue this month or next');
  expect(rail.find('[data-test=rail-missing-bundle]').text()).toContain('No bundle generated yet');
  expect(rail.find('[data-test=rail-missing-validation]').text()).toContain('No validation run in this session');
  expect(rail.find('[data-test=rail-jobs-empty]').text()).toContain('Nothing generating now');
  expect(rail.find('[data-test=rail-approvals]').text()).toContain('Unavailable');
  w.unmount();
});

test('right rail: returns unavailable is stated; next due items, latest bundle missing facts and the session validation are linked', async () => {
  wide();
  let r = await mountAt('/records/workspace/locations', {routes: {'GET /returns': () => ({status: 404, body: {error: 'not found', code: 'not_found'}})}});
  expect(r.w.find('[data-test=rail-returns-empty]').text()).toContain('not available right now');
  r.w.unmount();
  const bundles = [{id: 'b-4', status: 'done', done: 3, total: 3, request: {period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-12T00:00:00Z'}];
  r = await mountAt('/records/workspace/runs/new/validation', {bundles, bundleSteps: [['done', 3]], routes: {'GET /returns': () => ({status: 200, body: demoReturns()})}});
  const rail = r.w.find('aside.r-rail');
  expect(rail.findAll('.r-rail-date')).toHaveLength(2);                              // the filed item is not upcoming
  expect(rail.find('[data-test=rail-missing-bundle]').text()).toContain('3 missing facts in bundle b-4');
  expect(rail.find('[data-test=rail-missing-bundle] a').attributes('href')).toBe('/records/workspace/runs/b-4/preview');
  await r.w.find('form[aria-label="Validation settings"]').trigger('submit'); await settle();
  expect(rail.find('[data-test=rail-missing-validation]').text()).toContain('1 blocking findings in the latest validation');
  r.w.unmount();
});

test('below 1200px the right rail is not rendered', async () => {
  const {w} = await mountAt('/myspace/records');
  expect(w.find('aside.r-rail').exists()).toBe(false);
  w.unmount();
});

test('MySpace Records (HOME01): workspace, role fallback and an opening message from real data', async () => {
  const bundles = [{id: 'b-f', status: 'failed', done: 0, total: 2, request: {}, created_at: '2026-10-12T00:00:00Z'}];
  const {w} = await mountAt('/myspace/records', {bundles, bundleSteps: [['failed', 0]], routes: {'GET /returns': () => ({status: 200, body: demoReturns()})}});
  expect(w.find('[data-test=ms-workspace]').text()).toBe('Company / group workspace');
  expect(w.text()).toContain('roles not reported by the server yet');
  expect(w.find('[data-test=ms-opening]').text()).toContain('latest bundle failed');
  expect(w.find('[data-test=tile-bundle]').text()).toContain('b-f');
  expect(w.find('[role=log]').exists()).toBe(true);
  expect(link(w, 'Workspace overview').attributes('href')).toBe('/records/workspace');
  w.unmount();
});

test('work queue (HOME03): runs with server status, filter by status in the URL, assignment disabled with reason', async () => {
  const bundles = [{id: 'b-f', status: 'failed', done: 0, total: 2, request: {period_from: '2026-09', period_to: '2026-09'}}, {id: 'b-ok', status: 'done', done: 2, total: 2, request: {}}];
  const {w} = await mountAt('/records/workspace/queue', {bundles});
  expect(w.find('[data-test=queue-count]').text()).toContain('2 of 2 runs');
  expect(w.find('[data-test=queue-count]').text()).toContain('1 need action');
  await w.find('select[aria-label=Status]').setValue('failed');
  expect(w.findAll('[aria-label="Work queue"] tbody tr')).toHaveLength(1);
  expect(window.location.search).toContain('status=failed');
  expect(w.find('input[type=checkbox][disabled]').exists()).toBe(true);
  expect(w.text()).toContain('no per-person assignment yet');
  w.unmount();
});

test('repository (REP01): bundles and their registers, filtered, with PDF and ZIP actions; library tab', async () => {
  const bundles = [{id: 'b-8', status: 'done', done: 3, total: 3, request: {period_from: '2026-09', period_to: '2026-09', inspection: 'labour'}, created_at: '2026-10-12T00:00:00Z'}];
  const {w, mock} = await mountAt('/records/workspace/repository', {bundles, bundleSteps: [['done', 3]]});
  expect(w.find('h1').text()).toBe('Documents and evidence repository');
  expect(apiCalls(mock, 'GET', '/bundles/b-8')).toHaveLength(1);
  expect(w.find('[data-test=repo-register-count]').text()).toBe('3 of 3 registers');
  expect(w.find('a[href="/api/v2/bundles/b-8/items/1.pdf"]').exists()).toBe(true);
  await w.find('select[aria-label=Inspection]').setValue('pf');
  expect(w.find('[data-test=repo-register-count]').text()).toBe('0 of 3 registers');
  await btn(w, 'Clear filters').trigger('click');
  await w.find('[role=tab]:not([aria-selected=true])').trigger('click'); await settle();
  expect(w.find('[data-test=lib-count]').text()).toBe('3');
  w.unmount();
});

test('inspection pack builder (REP02) requires an inspection preset, then generates', async () => {
  const {w, mock} = await mountAt('/records/workspace/inspection-packs/new');
  expect(btn(w, 'Generate inspection pack').attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('Choose the inspection this pack is for.');
  await btn(w, 'ESI').trigger('click');
  await w.find('form[aria-labelledby=r-bb-h]').trigger('submit'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/bundles')[0].body).inspection).toBe('esi');
  expect(window.location.pathname).toMatch(/\/processing$/);
  w.unmount();
});

test('people and access (ORG04): Unavailable until the members API exists; then lists and adds people', async () => {
  let {w} = await mountAt('/records/workspace/access');
  expect(w.find('[data-unavailable=ORG04]').text()).toContain('members API is not deployed');
  w.unmount();
  const members = [{id: 'u1', email: 'priya@example.test', name: 'Priya Rao', role: 'company_admin', role_label: 'Company administrator', location_ids: [], created_at: '2026-10-01T00:00:00Z'}];
  const roles = {roles: [{id: 'company_admin', label: 'Company administrator'}, {id: 'location_user', label: 'Location user'}]};
  let mock;
  ({w, mock} = await mountAt('/records/workspace/access', {routes: {
    'GET /members': () => ({status: 200, body: {items: members}}),
    'GET /roles': () => ({status: 200, body: roles}),
    'POST /members': ({body}) => { members.push({...body, id: 'u9', role_label: 'Location user'}); return {status: 201, body: {id: 'u9', email: body.email}}; },
  }}));
  expect(w.text()).toContain('priya@example.test');
  await btn(w, 'Add a person').trigger('click');
  await w.find('#mb-name').setValue('Site Clerk');
  await w.find('#mb-email').setValue('clerk@example.test');
  await w.find('#mb-role').setValue('location_user');
  await w.find('#mb-pw').setValue('initial-pass-123');
  await w.find('form[aria-label="Add a person"]').trigger('submit'); await settle();
  expect(w.text()).toContain('Choose at least one location.');
  await w.find('form[aria-label="Add a person"] input[type=checkbox][value=loc-blr]').setValue(true);
  await w.find('form[aria-label="Add a person"]').trigger('submit'); await settle();
  const post = apiCalls(mock, 'POST', '/members');
  expect(JSON.parse(post[0].body)).toEqual({name: 'Site Clerk', email: 'clerk@example.test', role: 'location_user', location_ids: ['loc-blr'], initial_password: 'initial-pass-123'});
  expect(post[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(w.text()).toContain('no email is sent');
  expect(w.text()).toContain('clerk@example.test');
  w.unmount();
});

test('help is signed-in only', async () => {
  const locked = await mountAt('/records/help', {authed: false});
  expect(locked.w.find('h1').text()).not.toBe('Help and product status');
  locked.w.unmount();
  const {w} = await mountAt('/records/help', {me: {capabilities: ['workspace.read'], workspace: 'company', role: 'company_admin'}});
  expect(w.find('h1').text()).toBe('Help and product status');
  const pendingId = Object.values(SCREEN).find(s => statusOf(s.id) === 'unavailable')?.id;
  if (pendingId) expect(w.find(`[data-screen=${pendingId}]`).text()).toContain('Unavailable');
  expect(w.find('[data-test=diag]').text()).toContain('/records/help');
  w.unmount();
});
