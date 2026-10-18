import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';
import {matchPath, redirectFor} from '../src/v2/router.js';
import {demoReturns} from '../src/v2/testing/mockApi.js';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const navLabels = w => w.findAll('.r-side-nav > *').map(n => n.classes('r-nav-section') ? '§' + n.text() : n.find('.r-nav-label').text());
const navHref = (w, label) => w.findAll('.r-side-nav a').find(a => a.find('.r-nav-label').text() === label)?.attributes('href');
const wide = () => vi.stubGlobal('matchMedia', q => ({matches: /1200px/.test(q), media: q, addEventListener() {}, removeEventListener() {}}));

const BASE = ['Records overview', 'Plans & pricing', 'MySpace', '§Workspace', 'Records', 'Repository', 'Returns & reminders'];
const TAIL = ['Rule & form builder', '§Setup', 'Locations', 'Data', 'Classic mapping'];

test('sidebar: exact labels and order for each organisation kind, with the approved targets', async () => {
  for (const [kind, extra] of [['company', []], ['contractor', []], ['consultant', ['Client workspaces']], ['managed_service', ['Service queue']]]) {
    const {w} = await mountAt('/app', {orgKind: kind});
    expect(navLabels(w)).toEqual([...BASE, ...extra, ...TAIL]);
    if (kind === 'company') {
      expect(['Records overview', 'Plans & pricing', 'MySpace', 'Records', 'Repository', 'Returns & reminders', 'Rule & form builder', 'Locations', 'Data', 'Classic mapping'].map(l => navHref(w, l)))
        .toEqual(['/', '/app/billing', '/app', '/app/records', '/app/repository', '/app/returns', '/app/rules', '/app/locations', '/app/data', '/app/classic']);
      expect(w.find('.r-nav-item.active .r-nav-label').text()).toBe('MySpace');
    }
    if (kind === 'consultant') expect(navHref(w, 'Client workspaces')).toBe('/app/clients');
    if (kind === 'managed_service') expect(navHref(w, 'Service queue')).toBe('/app/service');
    w.unmount();
  }
});

test('sidebar: Records badge counts bundles currently running; top bar shows organisation context', async () => {
  const bundles = [
    {id: 'b-1', status: 'running', done: 1, total: 3, request: {}, created_at: '2026-10-10T00:00:00Z'},
    {id: 'b-2', status: 'queued', done: 0, total: 3, request: {}, created_at: '2026-10-11T00:00:00Z'},
    {id: 'b-3', status: 'done', done: 3, total: 3, request: {}, created_at: '2026-10-09T00:00:00Z'},
  ];
  const {w} = await mountAt('/app/locations', {bundles, orgKind: 'contractor'});
  const rec = w.findAll('.r-side-nav a').find(a => a.find('.r-nav-label').text() === 'Records');
  expect(rec.find('.r-nav-badge').text()).toContain('2');
  expect(rec.find('.r-nav-badge').text()).toContain('bundles currently running');
  const top = w.find('.r-top-org').text();
  expect(top).toContain('Rao Textiles');
  expect(top).toContain('Contractor');
  expect(top).toContain('Free plan');
  expect(top).toContain('Synthetic demo data');
  expect(w.find('.r-nav-item.active .r-nav-label').text()).toBe('Locations');
  w.unmount();
});

test('redirects: old routes land on the Records steps and the Repository, carrying their query', async () => {
  expect(redirectFor('/app/validate', '?dataset=x&period=2026-09')).toBe('/app/records?step=review&dataset=x&period=2026-09');
  expect(redirectFor('/app/bundles/', '?format=f1')).toBe('/app/records?step=forms&format=f1');
  expect(redirectFor('/app/library', '?act_code=clra')).toBe('/app/repository?tab=library&act_code=clra');
  expect(redirectFor('/app/bundles/b-1', '')).toBe(null);
  expect(matchPath('/app/records').name).toBe('records');
  expect(matchPath('/app/returns').auth).toBe(true);

  let {w} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09');
  expect(window.location.pathname + window.location.search).toBe('/app/records?step=review&dataset=ds-demo&period=2026-09');
  expect(w.find('[aria-current=step]').text()).toContain('Review');
  expect(w.find('form[aria-label="Validation settings"]').exists()).toBe(true);
  w.unmount();
  ({w} = await mountAt('/app/bundles'));
  expect(window.location.search).toBe('?step=forms');
  expect(w.find('[aria-current=step]').text()).toContain('Forms');
  w.unmount();
  ({w} = await mountAt('/app/library?act_code=clra'));
  expect(window.location.pathname + window.location.search).toBe('/app/repository?tab=library&act_code=clra');
  expect(w.find('[role=tab][aria-selected=true]').text()).toBe('Format library');
  expect(w.find('[data-test=lib-count]').text()).toBe('1');
  w.unmount();
  ({w} = await mountAt('/app/bundles/b-1', {bundles: [{id: 'b-1', status: 'done', done: 3, total: 3, request: {period_from: '2026-09', period_to: '2026-09'}}], bundleSteps: [['done', 3]]}));
  expect(window.location.pathname).toBe('/app/bundles/b-1');
  expect(w.find('[aria-current=step]').text()).toContain('Preview');
  expect(w.find('.r-nav-item.active .r-nav-label').text()).toBe('Records');
  expect(w.text()).toContain('3 of 3 registers generated');
  w.unmount();
});

test('records stepper: moving between steps keeps dataset, periods, locations and preset; generate opens Preview, then Package', async () => {
  const {w, mock} = await mountAt('/app/records');
  expect(w.find('[aria-current=step]').text()).toContain('Context');
  expect(link(w, 'Manage locations').attributes('href')).toBe('/app/locations');
  await w.find('input[type=checkbox][value="2026-08"]').setValue(true);
  await w.find('input[type=checkbox][value=loc-ggn]').setValue(false);
  expect(w.find('[data-test=run-context]').text()).toContain('3 of 4 locations');
  await btn(w, 'Continue to Sources').trigger('click'); await settle();
  expect(window.location.search).toBe('?step=sources');
  expect(w.find('input[name=run-dataset][value=ds-demo]').element.checked).toBe(true);
  expect(w.find('a[href="/api/v2/templates/input.xlsx"]').exists()).toBe(true);
  expect(link(w, 'Open classic mapping workspace').attributes('href')).toBe('/app/classic');
  await w.find('[data-step=review]').trigger('click'); await settle();
  await w.find('form[aria-label="Validation settings"]').trigger('submit'); await settle();
  const v = JSON.parse(apiCalls(mock, 'POST', '/validations')[0].body);
  expect(v.periods.sort()).toEqual(['2026-08', '2026-09']);
  expect(v.location_ids).toEqual(['loc-blr', 'loc-pune', 'loc-chn']);
  await btn(w, 'Continue to Forms').trigger('click'); await settle();
  await btn(w, 'PF').trigger('click');
  await w.find('[data-step=context]').trigger('click'); await settle();
  expect(w.find('input[type=checkbox][value=loc-ggn]').element.checked).toBe(false);   // kept
  expect(w.find('input[type=checkbox][value="2026-08"]').element.checked).toBe(true);
  await w.find('[data-step=forms]').trigger('click'); await settle();
  expect(btn(w, 'PF').attributes('aria-pressed')).toBe('true');                         // preset kept
  expect(w.findAll('select')[1].element.value).toBe('2026-08');                          // Period from
  expect(w.findAll('select')[2].element.value).toBe('2026-09');                          // Period to
  await btn(w, 'Check applicability').trigger('click'); await settle();
  expect(JSON.parse(apiCalls(mock, 'POST', '/applicability')[0].body)).toMatchObject({dataset_id: 'ds-demo', period_from: '2026-08', period_to: '2026-09', inspection: 'pf', location_ids: ['loc-blr', 'loc-pune', 'loc-chn']});
  await w.find('form[aria-labelledby=r-bb-h]').trigger('submit'); await settle();
  expect(window.location.pathname).toMatch(/^\/app\/bundles\/b-\d+$/);
  const id = window.location.pathname.split('/').pop();
  expect(w.find('[aria-current=step]').text()).toContain('Preview');
  expect(w.find('[data-test=run-context]').text()).toContain(id);
  expect(w.find('[data-test=run-context]').text()).toContain('PF');
  await w.find('[data-step=package]').trigger('click'); await settle();
  expect(window.location.pathname + window.location.search).toBe(`/app/records?step=package&bundle=${id}`);
  expect(w.text()).toContain('What the ZIP contains');
  expect(w.text()).toContain('A generated or downloaded file is not a filed return');
  expect(link(w, 'Open in Repository').attributes('href')).toBe('/app/repository?bundle=' + id);
  w.unmount();
});

test('returns: list by due month with status chips and provenance, unsupported list, and the not-filed note', async () => {
  const {w, mock} = await mountAt('/app/returns?from=2026-09&to=2026-11');
  expect(apiCalls(mock, 'GET', '/returns')[0].url).toBe('/api/v2/returns?from=2026-09&to=2026-11');
  expect(w.find('[data-test=not-filed-note]').text()).toContain('A generated or downloaded file is not a filed return.');
  expect(w.find('[data-test=returns-note]').text()).toContain('Records does not file returns');
  const items = w.findAll('.r-ret-item');
  expect(items).toHaveLength(3);
  expect(items.map(i => i.find('[data-test=return-status]').text())).toEqual(['Overdue', 'Filed', 'Due']);
  expect(items[0].text()).toContain('PF ECR and remittance');
  expect(items[0].text()).toContain('EPFO');
  expect(items[0].find('.r-badge.r-ok').text()).toContain('Verified');                 // provenance
  expect(items[1].text()).toContain('ESIC-CH-1');
  expect(items[1].text()).toContain('by date: overdue');
  expect(items[2].find('.r-badge.r-warn').text()).toContain('Unverified');
  expect(w.find('[data-test=unsupported]').text()).toContain('CLRA half-yearly return (Form XXIV)');
  expect(w.find('[data-test=unsupported]').text()).toContain('Contractor returns are not computed in this build.');
  await w.find('select[aria-label=Status]').setValue('due');
  expect(w.findAll('.r-ret-item')).toHaveLength(1);
  await w.find('select[aria-label=Status]').setValue('');
  w.unmount();
});

test('returns: mark as filed / acknowledged posts status, reference and note with CSRF; acknowledged needs a reference', async () => {
  const {w, mock} = await mountAt('/app/returns?from=2026-09&to=2026-11');
  const pf = () => w.find('[data-return=ret-pf-blr-2026-09]');
  await pf().findAll('button').find(b => b.text() === 'Mark as filed').trigger('click');
  await settle();
  await w.find('#rt-ref').setValue('ECR-12345');
  await w.find('#rt-note').setValue('Paid by NEFT');
  await pf().find('form').trigger('submit'); await settle();
  const post = apiCalls(mock, 'POST', '/returns/ret-pf-blr-2026-09/status');
  expect(post).toHaveLength(1);
  expect(JSON.parse(post[0].body)).toEqual({status: 'filed', reference: 'ECR-12345', note: 'Paid by NEFT'});
  expect(post[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(pf().find('[data-test=return-status]').text()).toBe('Filed');
  expect(pf().text()).toContain('ECR-12345');
  expect(w.text()).toContain('recorded as filed');
  // acknowledged without a reference is stopped locally
  await pf().findAll('button').find(b => b.text() === 'Mark as acknowledged').trigger('click'); await settle();
  await w.find('#rt-ref').setValue('');
  await pf().find('form').trigger('submit'); await settle();
  expect(apiCalls(mock, 'POST', '/returns/ret-pf-blr-2026-09/status')).toHaveLength(1);
  expect(w.text()).toContain('Enter the acknowledgement reference.');
  w.unmount();
});

test('returns: a 404 from another organisation\'s id is shown, not swallowed', async () => {
  const {w} = await mountAt('/app/returns?from=2026-09&to=2026-11', {routes: {'POST /returns/:id/status': () => ({status: 404, body: {error: 'not found', code: 'not_found'}})}});
  await w.find('[data-return=ret-pt-blr-2026-10]').findAll('button').find(b => b.text() === 'Mark as prepared').trigger('click'); await settle();
  await w.find('[data-return=ret-pt-blr-2026-10] form').trigger('submit'); await settle();
  expect(w.find('[data-return=ret-pt-blr-2026-10] [role=alert]').text()).toContain('not found');
  expect(w.find('[data-return=ret-pt-blr-2026-10] [data-test=return-status]').text()).toBe('Due');
  w.unmount();
});

test('right rail (desktop): honest empty states when nothing is due, no bundle and no validation', async () => {
  wide();
  const {w} = await mountAt('/app/locations', {bundles: [], returns: {items: [], unsupported: [], note: ''}});
  const rail = w.find('aside.r-rail');
  expect(rail.exists()).toBe(true);
  expect(rail.find('[data-test=rail-returns-empty]').text()).toContain('Nothing due or overdue this month or next');
  expect(rail.find('[data-test=rail-missing-bundle]').text()).toContain('No bundle generated yet');
  expect(rail.find('[data-test=rail-missing-validation]').text()).toContain('No validation run in this session');
  expect(rail.find('a[href="/app/returns"]').exists()).toBe(true);
  w.unmount();
});

test('right rail: returns unavailable is stated; next due items, latest bundle missing facts and the session validation are linked', async () => {
  wide();
  let r = await mountAt('/app/locations', {routes: {'GET /returns': () => ({status: 404, body: {error: 'not found', code: 'not_found'}})}});
  expect(r.w.find('[data-test=rail-returns-empty]').text()).toContain('not available right now');
  r.w.unmount();
  const bundles = [{id: 'b-4', status: 'done', done: 3, total: 3, request: {period_from: '2026-09', period_to: '2026-09'}, created_at: '2026-10-12T00:00:00Z'}];
  r = await mountAt('/app/records?step=review', {bundles, bundleSteps: [['done', 3]], routes: {'GET /returns': () => ({status: 200, body: demoReturns()})}});
  const rail = r.w.find('aside.r-rail');
  const dates = rail.findAll('.r-rail-date');
  expect(dates).toHaveLength(2);                                                       // filed item is not "upcoming"
  expect(dates[0].text()).toContain('PF ECR and remittance');
  expect(rail.find('[data-test=rail-missing-bundle]').text()).toContain('3 missing facts in bundle b-4');
  expect(rail.find('[data-test=rail-missing-bundle] a').attributes('href')).toBe('/app/bundles/b-4');
  await r.w.find('form[aria-label="Validation settings"]').trigger('submit'); await settle();
  expect(rail.find('[data-test=rail-missing-validation]').text()).toContain('1 blocking findings in the latest validation');
  r.w.unmount();
});

test('below 1200px the right rail is not rendered', async () => {
  const {w} = await mountAt('/app');
  expect(w.find('aside.r-rail').exists()).toBe(false);
  w.unmount();
});

test('repository: bundles and their registers, filtered by location, with PDF and ZIP actions', async () => {
  const bundles = [{id: 'b-8', status: 'done', done: 3, total: 3, request: {period_from: '2026-09', period_to: '2026-09', inspection: 'labour'}, created_at: '2026-10-12T00:00:00Z'}];
  const {w, mock} = await mountAt('/app/repository', {bundles, bundleSteps: [['done', 3]]});
  expect(apiCalls(mock, 'GET', '/bundles/b-8')).toHaveLength(1);
  expect(w.find('[data-test=repo-register-count]').text()).toBe('3 of 3 registers');
  expect(w.find('a[href="/api/v2/bundles/b-8/items/1.pdf"]').exists()).toBe(true);
  expect(w.find('button[aria-label="Download ZIP of b-8"]').attributes('disabled')).toBeUndefined();
  await w.find('select[aria-label=Location]').setValue('loc-chn');
  expect(w.find('[data-test=repo-register-count]').text()).toBe('3 of 3 registers');
  await w.find('select[aria-label=Inspection]').setValue('pf');
  expect(w.find('[data-test=repo-register-count]').text()).toBe('0 of 3 registers');
  expect(window.location.search).toContain('inspection=pf');
  await btn(w, 'Clear filters').trigger('click');
  await w.find('[role=tab]:not([aria-selected=true])').trigger('click'); await settle();
  expect(window.location.search).toContain('tab=library');
  expect(w.find('[data-test=lib-count]').text()).toBe('3');
  w.unmount();
});

test('rule & form builder is read-only: parameters and regime with provenance; publishing disabled with the reason', async () => {
  const {w, mock} = await mountAt('/app/rules');
  expect(apiCalls(mock, 'GET', '/parameters')[0].url).toMatch(/^\/api\/v2\/parameters\?date=\d{4}-\d{2}-\d{2}$/);
  expect(apiCalls(mock, 'GET', '/regime')[0].url).toMatch(/^\/api\/v2\/regime\?period=\d{4}-\d{2}$/);
  expect(w.text()).toContain('pf.wage_ceiling');
  expect(w.text()).toContain('esi.wage_ceiling');
  expect(w.find('[data-test=regime]').text()).toContain('Labour Codes');
  const pub = btn(w, 'Publish a rule version');
  expect(pub.attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('requires an independent platform reviewer — not available in this build');
  w.unmount();
});

test('client workspaces (consultant) lists nothing fake; service queue shows real bundles needing action', async () => {
  let r = await mountAt('/app/clients', {orgKind: 'consultant'});
  expect(r.w.text()).toContain('Each client is a separate organisation account today');
  expect(r.w.find('[data-test=clients-empty]').exists()).toBe(true);
  expect(r.w.text()).toContain('Limited');
  r.w.unmount();
  const bundles = [{id: 'b-f', status: 'failed', done: 0, total: 2, request: {period_from: '2026-09', period_to: '2026-09'}}, {id: 'b-ok', status: 'done', done: 2, total: 2, request: {}}];
  r = await mountAt('/app/service', {orgKind: 'managed_service', bundles});
  const rows = r.w.findAll('[aria-label="Bundles needing action"] tbody tr');
  expect(rows).toHaveLength(1);
  expect(rows[0].text()).toContain('b-f');
  expect(r.w.find('input[type=checkbox][disabled]').exists()).toBe(true);
  expect(r.w.text()).toContain('Assignment is not available in this build');
  r.w.unmount();
});
