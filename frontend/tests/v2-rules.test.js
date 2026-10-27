// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle} from '../src/v2/testing/harness.js';
import {demoReport} from '../src/v2/testing/mockApi.js';

// The demo report with one finding replaced by the given ones.
const demoReportWith = extra => { const r = demoReport('free'); return {...r, findings: [r.findings[0], ...extra]}; };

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

test('grouped findings (PG-L08): one row per rule, location and period with a count, column-not-mapped cause and a full export', async () => {
  const members = Array.from({length: 12}, (_, i) => ({employee: 'S' + String(i + 1).padStart(3, '0'), location_id: 'loc-blr', period: '2026-09', observed: '(blank)', expected: 'YYYY-MM-DD', message: 'Date of joining missing.'}));
  const grouped = {id: 'group:INTE-005', tier: 'free', check: 'INTE-005', rule_id: 'INTE-005', family: 'identity_master', category: 'data_quality', severity: 'error', blocking: false,
    location_id: 'loc-blr', period: '', field: 'emp.doj', observed: '12 employees', expected: 'YYYY-MM-DD', count: 12, employees: members.map(m => m.employee), members, cause: 'column_empty',
    message: 'Column not mapped or empty: no record in this upload has doj, so Date of joining missing applies to all 12 employees here. For example S001, S002, S003, S004, S005 and 7 more (full list in the export).', rule: {source: 'Owner rule', status: 'owner_supplied_unverified'}};
  const {w} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09', {routes: {'POST /validations': () => ({status: 200, body: {...demoReportWith([grouped]), findings_before_grouping: 13}})}});
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
  expect(w.find('[data-test="grouped-note"]').text()).toContain('13 findings, shown as 2');
  const row = w.findAll('tr').find(r => r.text().includes('12 employees'));
  expect(row.text()).toContain('Column not mapped');
  expect(row.text()).toContain('and 7 more (full list in the export)');
  let saved = null;
  const created = [];
  const prev = [URL.createObjectURL, URL.revokeObjectURL];
  URL.createObjectURL = b => { created.push(b); return 'blob:x'; }; URL.revokeObjectURL = () => {};
  await w.find('[data-test="export-findings"]').trigger('click');
  saved = await created[0].text();
  [URL.createObjectURL, URL.revokeObjectURL] = prev;
  const lines = saved.trim().split('\n');
  expect(lines[0]).toBe('rule_id,check,severity,tier,category,location_id,period,employee,field,observed,expected,message,cause');
  expect(lines.filter(l => l.startsWith('INTE-005,'))).toHaveLength(12);
  expect(lines.some(l => l.includes(',S012,emp.doj,(blank),YYYY-MM-DD,'))).toBe(true);
  w.unmount();
});

test('with an export_id the findings export streams from the server (every employee of every group)', async () => {
  const {w, mock} = await mountAt('/app/validate?dataset=ds-demo&period=2026-09', {routes: {
    'POST /validations': () => ({status: 200, body: {...demoReportWith([]), export_id: 'a'.repeat(32), findings_before_grouping: 400}}),
    'GET /validations/exports/:id': () => ({status: 200, body: 'rule_id,check\n'}),
  }});
  await w.find('form[aria-label="Validation settings"]').trigger('submit');
  await settle();
  const prev = [URL.createObjectURL, URL.revokeObjectURL];
  URL.createObjectURL = () => 'blob:x'; URL.revokeObjectURL = () => {};
  await w.find('[data-test="export-findings"]').trigger('click');
  await settle();
  [URL.createObjectURL, URL.revokeObjectURL] = prev;
  expect(mock.calls.some(c => c.url.startsWith('/api/v2/validations/exports/' + 'a'.repeat(32) + '.csv'))).toBe(true);
  w.unmount();
});
