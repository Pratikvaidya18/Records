// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Journey stage, the one next action, chaser text, and the consultant portfolio.
// Synthetic clients only.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';
import {resetContext} from '../src/v2/workContext.js';
import {assess, factsFromPortfolioRow, stageCounts, loadFilters, saveFilters, clearJourneyFilters, resetPortfolioMonth, setPortfolioMonth} from '../src/v2/journey.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); clearJourneyFilters(); resetPortfolioMonth(); });

const desk = {workspace: 'consultant', roleLabel: 'Consultant preparer'};
function facts(over = {}) {
  return {
    client: {id: 'stx', name: 'Synthetic Textiles'},
    locationCount: 2,
    locationName: 'Tiruppur knitting unit',
    period: '2026-09',
    dataset: {id: 'ds-1', periods: ['2026-09']},
    mapping: null,
    validation: null,
    bundle: null,
    needsClient: false,
    preparerName: 'Kiran',
    viewer: desk,
    ...over,
  };
}

test('stage moves from onboarding to done, and each chaser names who, what, client, location and month', () => {
  let v = assess(facts({locationCount: 0, locationName: '', dataset: null}));
  expect(v.stage).toBe('onboarding');
  expect(v.action).toBe('Add a location');
  expect(v.why).toMatch(/no establishment/i);
  expect(v.chasers[0].text).toBe('Kiran needs to add a location. Synthetic Textiles, no location yet, Sep 2026.');
  expect(v.chasers[0]).toMatchObject({who: 'Kiran', client: 'Synthetic Textiles', location: 'no location yet', period: 'Sep 2026'});
  expect(v.href).toBe('/records/workspace/locations');

  v = assess(facts({dataset: null, viewer: desk, preparerName: ''}));
  expect(v.stage).toBe('awaiting_data');
  expect(v.chasers[0].who).toBe('Client HR');
  expect(v.chasers[0].text).toContain('upload payroll and attendance');
  expect(v.chasers[0].text).toContain('Synthetic Textiles');
  expect(v.chasers[0].text).toContain('Tiruppur knitting unit');
  expect(v.chasers[0].text).toContain('Sep 2026');
  expect(v.href).toContain('/records/workspace/runs/new/sources');

  v = assess(facts({dataset: {id: 'ds-1', periods: ['2026-08']}}));
  expect(v.stage).toBe('awaiting_data');
  expect(v.why).toContain('Sep 2026');

  v = assess(facts({mapping: {open: 3, missing: 1}}));
  expect(v.stage).toBe('mapping');
  expect(v.why).toContain('1 required field');
  expect(v.chasers[0].who).toBe('Kiran');
  expect(v.href).toBe('/records/workspace/runs/new/mapping');
  expect(assess(facts({mapping: {open: 3, missing: 1}}), 'mapping').here).toBe(true);

  v = assess(facts());
  expect(v.stage).toBe('checks');
  expect(v.action).toBe('Run the checks');
  expect(v.chasers[0].missing).toBe('run the checks');

  v = assess(facts({validation: {ran: true, blocking: 2, reviewed: false}}));
  expect(v.stage).toBe('validation_issues');
  expect(v.why).toContain('not been reviewed');
  expect(v.chasers[0].text).toContain('review 2 failed checks');
  expect(v.href).toContain('dataset=ds-1');
  expect(v.href).toContain('period=2026-09');

  v = assess(facts({bundle: {id: 'bdl_run', status: 'running', downloaded: false}}), 'download');
  expect(v.stage).toBe('produce');
  expect(v.action).toBe('Wait for the registers');
  expect(v.here).toBe(true);
  expect(v.chasers[0].text).toContain('wait for the registers');

  v = assess(facts({validation: {ran: true, blocking: 2, reviewed: true}}));
  expect(v.stage).toBe('produce');
  expect(v.action).toBe('Produce the registers');

  v = assess(facts({validation: {ran: true, blocking: 0, reviewed: true}, bundle: {id: 'bdl_syn', status: 'done', downloaded: false, missing: 4}}));
  expect(v.stage).toBe('registers_ready');
  expect(v.action).toBe('Download the registers');
  expect(v.href).toBe('/records/workspace/runs/bdl_syn/preview');
  expect(v.chasers.map(c => c.id)).toEqual(['download', 'missing']);
  expect(v.chasers[1].text).toContain('4 missing facts');
  expect(v.chasers[1].text).toContain('Tiruppur knitting unit');

  v = assess(facts({validation: {ran: true, blocking: 0, reviewed: true}, bundle: {id: 'bdl_syn', status: 'done', downloaded: true, missing: 0}}));
  expect(v.stage).toBe('done');
  expect(v.chasers).toEqual([]);
  expect(v.why).toMatch(/Nothing is waiting/);

  v = assess(facts({needsClient: true, locationCount: null, client: {id: '', name: 'No client chosen'}, viewer: {workspace: 'company'}}));
  expect(v.stage).toBe('choose_client');
  expect(v.chasers[0].who).toBe('You');
  expect(v.chasers[0].text).toContain('choose a client');
  expect(v.href).toBe('/records/workspace/clients');

  expect(assess(facts({locationCount: null, viewer: {workspace: 'company'}}))).toBeNull();
});

test('a company user is told to act themselves, and a named preparer is named on later steps', () => {
  const company = assess(facts({dataset: null, viewer: {workspace: 'company'}, preparerName: ''}));
  expect(company.chasers[0].text.startsWith('You need to upload payroll and attendance.')).toBe(true);
  const mapped = assess(facts({mapping: {open: 1}, preparerName: 'Kiran'}));
  expect(mapped.chasers[0].text.startsWith('Kiran needs to decide 1 unmatched column.')).toBe(true);
});

test('portfolio rows share the stage function and the counts add up', () => {
  const rows = [
    {client: {id: 'a', name: 'A Mill'}, stats: {locations: 0, employees: 0}, engagement: {preparer: {name: 'Kiran'}}},
    {client: {id: 'b', name: 'B Mill'}, stats: {locations: 1, employees: 4, employees_dataset_id: 'ds-b', dataset_periods: ['2026-09']}, engagement: {preparer: {name: 'Kiran'}}},
    {client: {id: 'c', name: 'C Mill'}, stats: {locations: 2, employees: 9, dataset_periods: ['2026-09'], missing_facts: 3, last_bundle: {id: 'bdl_c', status: 'done', downloaded: false, period_from: '2026-09', period_to: '2026-09'}}, engagement: {}},
    {client: {id: 'd', name: 'D Mill'}, stats: {locations: 1, employees: 2, dataset_periods: ['2026-09'], missing_facts: 2, last_bundle: {id: 'bdl_d', status: 'partial', downloaded: true, period_from: '2026-09', period_to: '2026-09'}}, engagement: {preparer: {name: 'Kiran'}}},
  ];
  const stages = rows.map(r => assess(factsFromPortfolioRow(r, '2026-09')).stage);
  expect(stages).toEqual(['onboarding', 'checks', 'registers_ready', 'validation_issues']);
  const counts = stageCounts(rows, '2026-09');
  expect(counts.reduce((n, s) => n + s.count, 0)).toBe(4);
  expect(counts.find(s => s.id === 'onboarding').count).toBe(1);
  expect(counts.find(s => s.id === 'registers_ready').count).toBe(1);
  const ready = assess(factsFromPortfolioRow(rows[2], '2026-09'));
  expect(ready.href).toBe('/records/workspace/runs/bdl_c/preview');
  expect(ready.chasers[0].who).toBe('The preparer');
  expect(ready.chasers[0].text).toContain('C Mill');
  expect(ready.chasers[0].text).toContain('Sep 2026');
  expect(ready.chasers.some(c => c.text.includes('3 missing facts'))).toBe(true);
});

test('a pack from another month does not decide this month, and an unfinished map is its own stage', () => {
  const packed = {
    client: {id: 'c', name: 'C Mill'},
    stats: {
      locations: 2, employees: 9, employees_dataset_id: 'ds-c', dataset_periods: ['2026-09'], missing_facts: 0,
      last_bundle: {id: 'bdl_c', status: 'done', downloaded: false, period_from: '2026-09', period_to: '2026-09'},
    },
    engagement: {preparer: {name: 'Kiran'}},
  };
  const sep = assess(factsFromPortfolioRow(packed, '2026-09'));
  expect(sep.stage).toBe('registers_ready');
  const oct = assess(factsFromPortfolioRow(packed, '2026-10'));
  expect(oct.stage).toBe('awaiting_data');
  expect(oct.action).toBe('Upload the file');
  expect(oct.why).toContain('Oct 2026');
  expect(oct.chasers[0].text).toContain('Oct 2026');

  const open = assess(facts({dataset: null, mapping: {pendingFile: true}}));
  expect(open.stage).toBe('mapping');
  expect(open.label).toBe('Mapping');
  expect(open.action).toBe('Finish the column map');
  expect(open.why).toMatch(/uploaded and has not been reviewed/i);

  const mapped = {
    client: {id: 'm', name: 'Map Mill'},
    stats: {locations: 1, employees: 0, mapping: {pendingFile: true}},
    engagement: {preparer: {name: 'Kiran'}},
  };
  const row = assess(factsFromPortfolioRow(mapped, '2026-10'));
  expect(row.stage).toBe('mapping');
  expect(row.action).toBe('Finish the column map');
  expect(row.href).toBe('/records/workspace/runs/new/mapping');
});

test('the portfolio month filter overrides the passed period', () => {
  const packed = {
    client: {id: 'c', name: 'C Mill'},
    stats: {locations: 1, employees: 4, employees_dataset_id: 'ds', dataset_periods: ['2026-09'], last_bundle: {id: 'b', status: 'done', downloaded: true, period_from: '2026-09', period_to: '2026-09'}},
  };
  setPortfolioMonth('2026-10');
  expect(assess(factsFromPortfolioRow(packed, '2026-09')).stage).toBe('awaiting_data');
  setPortfolioMonth('2026-09');
  expect(assess(factsFromPortfolioRow(packed, '2026-10')).stage).toBe('done');
});

test('location filters stay with the client they were set on', () => {
  saveFilters('locations', 'client-a', {q: 'mill', state: 'Tamil Nadu', type: ''});
  saveFilters('locations', 'client-b', {q: 'plant', state: '', type: 'factory'});
  expect(loadFilters('locations', 'client-a')).toEqual({q: 'mill', state: 'Tamil Nadu', type: ''});
  expect(loadFilters('locations', 'client-b').q).toBe('plant');
  expect(loadFilters('locations', 'client-c')).toBeNull();
});

const ok = (status, body) => ({status, body, headers: {}});
const ADMIN = ['workspace.read', 'client.read', 'client.manage', 'context.set', 'organization.read', 'location.read', 'run.read', 'output.read', 'source.read', 'mapping.read', 'validation.read'];

test('consultant portfolio lists each client stage, the count, and a link to that client’s next step', async () => {
  const items = [
    {client: {id: 'new', name: 'New Loom Pvt Ltd', code: 'NEW'}, status: 'active', active: false, stats: {locations: 0, employees: 0, missing_facts: null, last_bundle: null}, engagement: {preparer: {name: 'Kiran'}}},
    {client: {id: 'wait', name: 'Waiting Yarn LLP', code: 'WAIT'}, status: 'active', active: true, stats: {locations: 1, employees: 6, employees_dataset_id: 'ds-w', dataset_periods: ['2026-09'], missing_facts: null, last_bundle: null}, engagement: {preparer: {name: 'Kiran'}}},
    {client: {id: 'ready', name: 'Ready Cloth Pvt Ltd', code: 'READY'}, status: 'active', active: false, stats: {locations: 3, employees: 20, employees_dataset_id: 'ds-r', dataset_periods: ['2026-09'], missing_facts: 0, last_bundle: {id: 'bdl_ready', status: 'done', downloaded: false, period_from: '2026-09', period_to: '2026-09', created_at: '2026-10-02T00:00:00Z'}}, engagement: {preparer: {name: 'Kiran'}}},
  ];
  const routes = {
    'GET /clients': () => ok(200, {items, inbox: [], totals: {clients: 3, active_engagements: 3, open_returns: 0, overdue_returns: 0, missing_facts: 0}, returns_available: true, services: ['registers'], note: 'Totals cover only the clients listed here.'}),
    'GET /me/context': () => ok(200, {context: {entity_id: 'wait', location_ids: [], period: '2026-09'}, entity: {id: 'wait', name: 'Waiting Yarn LLP'}, entities: items.map(r => ({id: r.client.id, name: r.client.name, kind: 'client', status: 'active', location_ids: []})), locations: [], periods: ['2026-09'], requires_client: true, client_required: false, org_kind: 'consultant'}),
    'PUT /me/context': ({body}) => ok(200, {context: body, entity: {id: body.entity_id, name: 'Ready Cloth Pvt Ltd'}, entities: [], locations: [], periods: ['2026-09'], requires_client: true, client_required: false, org_kind: 'consultant'}),
  };
  const {w, mock} = await mountAt('/records/workspace/clients', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_preparer', role_label: 'Consultant preparer', capabilities: ADMIN, location_ids: []}});
  expect(w.find('[data-test=stage-counts]').text()).toContain('Onboarding 1');
  expect(w.find('[data-test=stage-counts]').text()).toContain('Checks not run 1');
  expect(w.find('[data-test=stage-counts]').text()).toContain('Registers ready 1');
  const cards = w.findAll('[data-test=client-cards] .o-card');
  expect(cards).toHaveLength(3);
  expect(cards[0].find('[data-test=journey-stage]').text()).toBe('Onboarding');
  expect(cards[0].find('[data-test=journey-chaser]').text()).toContain('Kiran needs to add a location');
  expect(cards[0].find('[data-test=journey-chaser]').text()).toContain('New Loom Pvt Ltd');
  expect(cards[1].find('[data-test=journey-stage]').text()).toBe('Checks not run');
  expect(cards[2].find('[data-test=journey-chaser]').text()).toContain('download the registers');
  expect(cards[2].find('[data-test=journey-chaser]').text()).toContain('Ready Cloth Pvt Ltd');
  expect(cards[2].find('[data-test=journey-chaser]').text()).toContain('Sep 2026');
  await w.find('[data-stage=registers_ready]').trigger('click');
  await settle();
  expect(w.findAll('[data-test=client-cards] .o-card')).toHaveLength(1);
  expect(w.find('[data-test=client-cards]').text()).toContain('Ready Cloth Pvt Ltd');
  await w.find('[data-test=next-READY]').trigger('click');
  await settle();
  expect(JSON.parse(apiCalls(mock, 'PUT', '/me/context')[0].body).entity_id).toBe('ready');
  expect(window.location.pathname).toBe('/records/workspace/runs/bdl_ready/preview');
  w.unmount();
});

test('the portfolio month filter and the current-client label follow the open client', async () => {
  const items = [
    {client: {id: 'wait', name: 'Waiting Yarn LLP', code: 'WAIT'}, status: 'active', active: true, stats: {locations: 1, employees: 6, employees_dataset_id: 'ds-w', dataset_periods: ['2026-09'], missing_facts: null, last_bundle: null}, engagement: {preparer: {name: 'Kiran'}}},
    {client: {id: 'ready', name: 'Ready Cloth Pvt Ltd', code: 'READY'}, status: 'active', active: false, stats: {locations: 3, employees: 20, employees_dataset_id: 'ds-r', dataset_periods: ['2026-09'], missing_facts: 0, last_bundle: {id: 'bdl_ready', status: 'done', downloaded: false, period_from: '2026-09', period_to: '2026-09', created_at: '2026-10-02T00:00:00Z'}}, engagement: {preparer: {name: 'Kiran'}}},
  ];
  const routes = {
    'GET /clients': () => ok(200, {items, inbox: [], totals: {clients: 2, active_engagements: 2, open_returns: 0, overdue_returns: 0, missing_facts: 0}, returns_available: true, services: ['registers'], note: 'Totals cover only the clients listed here.'}),
    'GET /me/context': () => ok(200, {context: {entity_id: 'wait', location_ids: [], period: '2026-09'}, entity: {id: 'wait', name: 'Waiting Yarn LLP'}, entities: items.map(r => ({id: r.client.id, name: r.client.name, kind: 'client', status: 'active', location_ids: []})), locations: [], periods: ['2026-09'], requires_client: true, client_required: false, org_kind: 'consultant'}),
  };
  const {w} = await mountAt('/records/workspace/clients', {routes, orgKind: 'consultant', me: {workspace: 'consultant', role: 'consultant_preparer', role_label: 'Consultant preparer', capabilities: ADMIN, location_ids: []}});
  expect(w.find('[data-test=portfolio-month-select]').element.value).toBe('2026-09');
  expect(w.find('[data-test=stage-counts]').text()).toContain('Checks not run 1');
  expect(w.find('[data-test=stage-counts]').text()).toContain('Registers ready 1');
  const current = w.find('.o-card.active');
  expect(current.attributes('aria-current')).toBe('true');
  expect(current.find('[data-test=current-client]').text()).toBe('Current client');
  await w.find('[data-test=portfolio-month-select]').setValue('2026-10');
  await settle();
  expect(w.find('[data-test=stage-counts]').text()).toContain('Awaiting data 2');
  expect(w.find('[data-test=stage-counts]').text()).not.toContain('Registers ready');
  expect(w.find('[data-client=ready] [data-test=journey-stage]').text()).toBe('Awaiting data');
  await w.find('input[value=table]').setValue(true);
  await settle();
  const row = w.findAll('tbody tr').find(tr => tr.text().includes('Waiting Yarn LLP'));
  expect(row.classes()).toContain('is-current-client');
  expect(row.attributes('aria-current')).toBe('true');
  expect(row.find('[data-test=current-client]').text()).toBe('Current client');
  w.unmount();
});
