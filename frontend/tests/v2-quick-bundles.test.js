// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const json = (status, body) => ({status, body, headers: {}});
const sent = (mock, method, path, i = 0) => JSON.parse(apiCalls(mock, method, path)[i].body);

function summary(over = {}) {
  return {request: {dataset_id: 'ds-1', period_from: '2026-09', period_to: '2026-09'}, registers: 12, locations: 4, location_names: ['Bengaluru HQ office', 'Chennai contractor site', 'Gurugram sales office', 'Pune plant'],
    period_from: '2026-09', period_to: '2026-09', periods: 1, by_act: {CODE_WAGES: 8, SE: 4}, not_rendered: 0, blocked_layouts: 2,
    credits: {credits_mode: true, required: 12, available: 40, sufficient: true, subscription_active: true}, ...over};
}

function catalogue() {
  return {
    presets: [
      {id: 'month_registers', title: "This month's registers", blurb: 'Every register for the last closed month.', kind: 'registers', period_rule: 'last_closed_month', summary: summary()},
      {id: 'labour', title: 'Labour inspection pack', blurb: 'One location.', kind: 'registers', pick: 'location', location_id: 'loc-blr', summary: summary({registers: 5, locations: 1, location_names: ['Bengaluru HQ office']})},
      {id: 'bocw', title: 'BOCW site pack', kind: 'registers', pick: 'location', unavailable: 'None of your locations is set up as a building or construction site, so this pack has nothing to contain.'},
      {id: 'notices', title: 'Notices and abstracts for display', kind: 'notices', summary: {locations: 2, location_ids: ['loc-blr', 'loc-pune'], location_names: ['Bengaluru HQ office', 'Pune plant'], available: true}},
    ],
    hidden: [{id: 'pt', title: 'Professional Tax', reason: 'Professional Tax has no inspection registers in the format library: it is a return and a challan. Prepare it under Returns.', link: '/records/workspace/returns/reminders'}],
    locations: [{id: 'loc-blr', name: 'Bengaluru HQ office'}, {id: 'loc-pune', name: 'Pune plant'}],
    contractors: [], context: {last_closed_month: '2026-09', period_end: '2026-09'},
  };
}

test('Home shows each quick bundle with its contents and credits, and one click generates it', async () => {
  const routes = {
    'GET /quick-bundles': () => json(200, catalogue()),
    'GET /bundle-presets': () => json(200, {presets: []}),
    'POST /quick-bundles/run': ({body}) => json(202, {id: 'b-quick', status: 'queued', total: body.preset === 'labour' ? 5 : 12}),
    'POST /notices/packs': () => json(202, {id: 'np-1', status: 'queued'}),
  };
  const {w, mock} = await mountAt('/records/workspace', {routes});
  const qb = w.find('[data-test="quick-bundles"]');
  expect(qb.exists()).toBe(true);
  const month = w.find('[data-test="qb-month_registers"]');
  expect(month.find('[data-test="qb-what"]').text()).toBe('12 registers · 4 locations · Sep 2026');
  expect(month.text()).toContain('2 of these formats have no data bindings yet');
  expect(month.find('[data-test="qb-credits"]').text()).toBe('Estimated credits: 12 of 40 available.');
  // A preset with nothing to contain says why and cannot be generated.
  const bocw = w.find('[data-test="qb-bocw"]');
  expect(bocw.find('[data-test="qb-why"]').text()).toContain('building or construction site');
  expect(bocw.find('button.r-primary').attributes('disabled')).toBeDefined();
  // PT/LWF are explained, not offered (PG-18).
  expect(qb.text()).toContain('Professional Tax: Professional Tax has no inspection registers');
  // The location preset sends the chosen location.
  await w.find('[data-test="qb-labour"] button.r-primary').trigger('click');
  await settle();
  expect(sent(mock, 'POST', '/quick-bundles/run')).toEqual({preset: 'labour', location_id: 'loc-blr'});
  expect(window.location.pathname).toBe('/records/workspace/runs/b-quick/processing');
});

test('notices preset starts a notices pack for the listed locations', async () => {
  const routes = {
    'GET /quick-bundles': () => json(200, catalogue()),
    'GET /bundle-presets': () => json(200, {presets: []}),
    'POST /notices/packs': () => json(202, {id: 'np-1', status: 'queued'}),
  };
  const {w, mock} = await mountAt('/records/workspace', {routes});
  await w.find('[data-test="qb-notices"] button.r-primary').trigger('click');
  await settle();
  expect(sent(mock, 'POST', '/notices/packs')).toEqual({location_ids: ['loc-blr', 'loc-pune']});
  expect(w.find('[data-test="qb-notices"]').text()).toContain('Notices pack np-1 started for 2 location(s).');
});

test('save a quick bundle as a monthly preset, then rerun a saved preset in one click', async () => {
  let presets = [];
  const routes = {
    'GET /quick-bundles': () => json(200, catalogue()),
    'GET /bundle-presets': () => json(200, {presets}),
    'POST /bundle-presets': ({body}) => { presets = [{id: 'bps-1', ...body, base_title: "This month's registers", editable: true, runs: []}]; return json(201, presets[0]); },
    'POST /bundle-presets/:id/run': () => json(202, {id: 'b-saved', status: 'queued', total: 12}),
  };
  const {w, mock} = await mountAt('/records/workspace', {routes});
  const month = w.find('[data-test="qb-month_registers"]');
  await btn(month, 'Save as preset').trigger('click');
  const form = w.find('form[aria-label="Save This month\'s registers as a preset"]');
  await form.find('input[type="checkbox"]').setValue(true);
  await form.find('input[type="number"]').setValue('5');
  await form.trigger('submit');
  await settle();
  expect(sent(mock, 'POST', '/bundle-presets')).toEqual({name: "This month's registers", base: 'month_registers', visibility: 'org', period_rule: 'last_closed_month', schedule: {monthly: true, day: 5}});
  const saved = w.find('[data-test="qb-saved-bps-1"]');
  expect(saved.text()).toContain('Every month on day 5, after the month closes');
  await btn(saved, 'Run now').trigger('click');
  await settle();
  expect(apiCalls(mock, 'POST', '/bundle-presets/bps-1/run')).toHaveLength(1);
  expect(window.location.pathname).toBe('/records/workspace/runs/b-saved/processing');
});

test('MySpace: a quick bundle started there is followed in the conversation, not by leaving the page', async () => {
  const routes = {
    'GET /quick-bundles': () => json(200, catalogue()),
    'GET /bundle-presets': () => json(200, {presets: []}),
    'POST /quick-bundles/run': () => json(202, {id: 'b-ms', status: 'queued', total: 12}),
  };
  const {w, mock} = await mountAt('/myspace/records', {routes});
  const compact = w.find('.r-qb-compact');
  expect(compact.exists()).toBe(true);
  await compact.find('[data-test="qb-month_registers"] .r-qb-row').trigger('click');
  expect(compact.find('[data-test="qb-month_registers"] [data-test="qb-what"]').text()).toBe('12 registers · 4 locations · Sep 2026');
  await compact.find('[data-test="qb-month_registers"] button.r-primary').trigger('click');
  await settle();
  expect(sent(mock, 'POST', '/quick-bundles/run')).toEqual({preset: 'month_registers'});
  expect(window.location.pathname).toBe('/myspace/records');
  expect(w.text()).toContain("Generating This month's registers: bundle b-ms, 12 registers.");
});

test('register builder hides the PT and LWF presets with the reason (PG-18)', async () => {
  const {w} = await mountAt('/records/workspace/runs/new/documents');
  const chips = w.findAll('[aria-label="Inspection presets"] button').map(b => b.text());
  expect(chips).not.toContain('PT');
  expect(chips).not.toContain('LWF');
  expect(chips).toContain('PF');
  expect(w.find('[data-test="no-register-presets"]').text()).toContain('Professional Tax is a return and a challan');
});

test('bundle preview: blocked items say why, reused items are marked, and View opens the stored PDF inline', async () => {
  const items = [
    {n: 1, format_id: 'se-karnataka-form-t', form_code: 'Form T', location_id: 'loc-blr', location_name: 'Bengaluru HQ office', period: '2026-09', status: 'done', pages: 2, missing_count: 0,
      pdf_path: 'Bengaluru HQ office/SE/2026-09/Form T - Muster roll.pdf', xlsx_path: 'Bengaluru HQ office/SE/2026-09/Form T - Muster roll.xlsx', pdf_sha256: 'abc123', xlsx_sha256: 'def456', reused_from: 'b-old'},
    {n: 2, format_id: 'karma-lc-bihar-x', form_code: 'Form IV', location_id: 'loc-blr', location_name: 'Bengaluru HQ office', period: '2026-09', status: 'failed', pages: 0, missing_count: 0,
      error: 'blocked', blocked: 'blocked — layout has no data bindings: no column of this format is linked to employee or wage data, so it would print an empty register. It was not generated.'},
  ];
  const bundle = {id: 'b-1', status: 'partial', done: 1, failed: 1, total: 2, items, not_rendered: [], request: {period_from: '2026-09', period_to: '2026-09'}, origin: {reused: 1, preset_title: "This month's registers"}, zip_sha256: 'z'};
  vi.stubGlobal('URL', Object.assign(globalThis.URL, {createObjectURL: () => 'blob:pdf-1', revokeObjectURL: () => {}}));
  const routes = {
    'GET /bundles/:id/progress': () => json(200, {...bundle, fingerprint: 'f1'}),
    'GET /bundles/:id/files/:n': () => ({status: 200, body: '%PDF-1.4', headers: {'content-type': 'application/pdf', 'x-content-sha256': 'abc123'}}),
  };
  const {w, mock} = await mountAt('/records/workspace/runs/b-1/preview', {routes});
  expect(w.find('[data-test="bundle-progress"]').text()).toContain('1 blocked');
  expect(w.find('[data-test="bundle-progress"]').text()).toContain('1 reused unchanged from the previous version');
  expect(w.find('[data-test="item-blocked"]').text()).toMatch(/^blocked — layout has no data bindings/);
  expect(w.text()).toContain('Bengaluru HQ office/SE/2026-09/Form T - Muster roll.pdf');
  await btn(w, 'View').trigger('click');
  await settle();
  const dlg = w.find('[role="dialog"]');
  expect(dlg.exists()).toBe(true);
  expect(apiCalls(mock, 'GET', '/bundles/b-1/files/1')[0].url).toContain('type=pdf&disposition=inline');
  expect(dlg.find('iframe').attributes('src')).toBe('blob:pdf-1');
  expect(dlg.text()).toContain('matches the index');
  await btn(dlg, 'Close').trigger('click');
  expect(w.find('[role="dialog"]').exists()).toBe(false);
});
