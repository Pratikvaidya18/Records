// C-02 regression (staging 85c08f2): the notice-data page went blank with
// "TypeError: Cannot read properties of undefined (reading 'length')" when a
// location's minimum-wage rates are a gap — effective.list_sources.wage_rates
// is "gap: …" while effective.lists has no wage_rates key (MH factory, GJ, TS).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt} from '../src/v2/testing/harness.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const json = (status, body) => ({status, body, headers: {}});

function gapView(effectiveLists) {
  return {
    location_id: 'loc-ts', location: {id: 'loc-ts', name: 'Hitech City Store', state: 'Telangana'}, data: {fields: {}, lists: {}}, stored: false,
    schema: {
      groups: ['Establishment'],
      fields: [{key: 'establishment_name', label: 'Name of the establishment', kind: 'text', group: 'Establishment'}],
      lists: [
        {key: 'wage_rates', label: 'Wage rates per category', columns: [{key: 'category', label: 'Category of employees', kind: 'text'}]},
        {key: 'holidays', label: 'Holidays', columns: [{key: 'date', label: 'Date', kind: 'text'}]},
        {key: 'workers', label: 'Workers', columns: [{key: 'name', label: 'Name', kind: 'text'}]},
      ],
    },
    effective: {
      fields: {},
      lists: effectiveLists,
      list_sources: {wage_rates: 'gap: Set the minimum-wage zone', holidays: 'calendar: Karma calendar 2026', workers: 'dataset ds_1 (active employees at the location)'},
    },
    applicability: {state: 'Telangana', sphere: 'State', employees: 12, items: [{item_id: 'LC-CEN-COW-01', title: 'Code on Wages notice', reason: 'every establishment', languages: []}], gaps: []},
    generator: {available: true, pdf: true},
  };
}

for (const [name, lists] of [
  ['lists without a wage_rates key', {holidays: [{date: '2026-01-26'}], workers: [{name: 'A'}, {name: 'B'}]}],
  ['lists null', null],
  ['wage_rates null', {wage_rates: null, holidays: [{date: '2026-01-26'}], workers: []}],
]) {
  test(`notice data renders with a minimum-wage rate gap (${name})`, async () => {
    const errors = [];
    const onErr = e => errors.push(e);
    window.addEventListener('error', onErr);
    const spy = vi.spyOn(console, 'error').mockImplementation(e => errors.push(e));
    const {w} = await mountAt('/records/workspace/locations/loc-ts/notice-data', {routes: {'GET /locations/:id/notice-data': () => json(200, gapView(lists))}});
    window.removeEventListener('error', onErr);
    spy.mockRestore();
    expect(errors.filter(e => String(e?.message || e).includes("reading 'length'"))).toEqual([]);
    expect(w.text()).toContain('Notices that apply');
    expect(w.find('[data-test="list-gap"]').text()).toBe('No rows to print yet: Set the minimum-wage zone');
    if (lists) {
      expect(w.text()).toContain('Blank uses 1 row(s) from calendar: Karma calendar 2026.');
    }
    expect(w.text()).not.toContain('row(s) from gap:');
  });
}
