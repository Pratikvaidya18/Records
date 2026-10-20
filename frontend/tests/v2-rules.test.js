// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle} from '../src/v2/testing/harness.js';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

test('validation report: rules by family with counts, bucket filter, register blocks and not-checked rules', async () => {
  const {w} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09');
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
  const rows = w.findAll('.r-fam-table tbody tr');
  expect(rows.map(r => r.find('th').text())).toEqual(['Arithmetic', 'Identity and employee master', 'Data quality']);
  expect(w.find('.r-fam-table tfoot').text()).toContain('All rules');
  expect(w.text()).toContain('Registers blocked');
  expect(w.text()).toContain('INTE-016');
  expect(w.text()).toContain('MAPP-022');
  // family filter narrows findings to that family
  await rows[0].find('button').trigger('click');
  expect(w.text()).toContain('Showing 1 of 2 findings');
  // bucket filter
  const chip = w.findAll('.r-bucket-filter button').find(b => b.text().startsWith('Identity/Master'));
  await chip.trigger('click');
  expect(w.findAll('.r-sev-group')).toHaveLength(1);
  expect(w.find('.r-sev-group').text()).toContain('E002');
  w.unmount();
});

test('rule catalogue page lists rules with source and status, filters by origin, shows plan counts', async () => {
  const {w} = await mountAt('/records/help/rules', {authed: false});
  await settle();
  expect(w.find('h1').text()).toBe('Rule catalogue');
  expect(w.findAll('tr[data-rule]')).toHaveLength(3);
  expect(w.find('[data-tier="basic"] strong').text()).toBe('3');
  expect(w.text()).toContain('Not checkable');
  expect(w.text()).toContain('Blocks registers');
  const origin = w.findAll('select').find(s => s.text().includes('Owner rules'));
  await origin.setValue('records_extension');
  expect(w.findAll('tr[data-rule]')).toHaveLength(1);
  expect(w.find('tr[data-rule]').attributes('data-rule')).toBe('DED-002');
  w.unmount();
});

test('pricing shows rule counts per plan from the catalogue', async () => {
  const {w} = await mountAt('/records/pricing', {authed: false});
  await settle();
  const counts = w.findAll('.r-plan-rules').map(p => p.attributes('data-rules'));
  expect(counts.length).toBeGreaterThan(0);
  expect(counts).toContain('3');
  w.unmount();
});

test('categories: validation results filter by category; catalogue and pricing show counts per category and plan', async () => {
  let {w} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09');
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
  const rows = w.findAll('.r-cat-table tbody tr');
  expect(rows.map(r => r.find('th').text())).toEqual(['Arithmetic', 'Data quality / completeness']);
  await rows[1].find('button').trigger('click');
  expect(w.text()).toContain('Showing 1 of 2 findings (Data quality / completeness)');
  expect(w.find('.r-sev-group').text()).toContain('E002');
  w.unmount();
  ({w} = await mountAt('/records/help/rules', {authed: false}));
  await settle();
  expect(w.find('[data-category="statutory"]').text()).toContain('Statutory');
  const cat = w.findAll('select').find(s => s.text().includes('All categories'));
  await cat.setValue('statutory');
  expect(w.findAll('tr[data-rule]').map(r => r.attributes('data-rule'))).toEqual(['DED-002']);
  w.unmount();
  ({w} = await mountAt('/records/pricing', {authed: false}));
  await settle();
  expect(w.find('.r-matrix-cat[data-category="data_quality"]').text()).toContain('Data quality / completeness rules');
  w.unmount();
});

test('a computed finding opens its calculation: operands with source and value state, steps and rounding', async () => {
  const {w} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09');
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
  const tr = w.find('[data-test="trace"]');
  expect(tr.text()).toContain('How this was calculated');
  expect(tr.text()).toContain('gross = Σ earnings = 20000.00');
  expect(tr.text()).toContain('Not yet verified · upload sheet Monthly row 5 · earn.basic');
  expect(tr.text()).toContain('none: exact comparison of supplied amounts');
  w.unmount();
});
