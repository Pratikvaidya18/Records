import { mount, flushPromises } from '@vue/test-utils';
import { test, expect, vi, afterEach } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

const clone = value => JSON.parse(JSON.stringify(value));
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const row = (wrapper, key) => wrapper.find(`.mapping-proposal[data-source-key="${key}"]`);
const field = (wrapper, label) => wrapper.find(`select[aria-label="Map ${label}"]`);
const proposal = (source_key, target, overrides = {}) => ({
  source_key, label: source_key, target, status: 'suggested', origin: 'global_alias',
  rule_id: 'independent-rule', rule_version: 'mapping-proposals-v1',
  reason: 'Reviewed alias.', review_required: true,
  source_selection_fingerprint: 'selection-a', schema_version: 'canonical-schema-v1', ...overrides,
});
const fixture = proposals => ({
  id: 'qa-batch', client_id: 'demo', revision: 1, period: '2026-10', status: 'mapping_required',
  findings: [], canonical: [], tables: [{
    id: 'qa-table', file_name: 'synthetic.csv', sheet_name: 'CSV', headers: ['C001', 'C002'],
    source_columns: [{ key: 'C001', label: 'Employee Code', column: 1 }, { key: 'C002', label: 'Staff ID', column: 2 }],
    source_selection_fingerprint: 'selection-a', mappings: {}, grain: '', rows: [],
    mapping_proposals: proposals, profile_suggestions: [],
  }],
});
const wrappers = [];
async function mounted(batch) {
  vi.stubGlobal('fetch', vi.fn(async url => ({ ok: true, status: 200, json: async () => clone(
    url === '/api/health' ? {} : url === '/api/fields' ? { fields: [{ key: 'employee_id', label: 'Employee ID' }, { key: 'employee_name', label: 'Employee name' }] }
      : url.startsWith('/api/batches?') ? { batches: [batch] } : batch,
  ) })));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } });
  wrappers.push(wrapper);
  await flushPromises();
  await button(wrapper, 'Open').trigger('click');
  await flushPromises();
  return wrapper;
}
const writes = () => fetch.mock.calls.filter(([, options]) => options?.method && options.method !== 'GET');
const forceClick = async element => { element.element.dispatchEvent(new MouseEvent('click', { bubbles: true })); await flushPromises(); };
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });

test('independent QA: competing proposed targets cannot pick an order-dependent winner', async () => {
  const wrapper = await mounted(fixture([proposal('C001', 'employee_id'), proposal('C002', 'employee_id')]));
  await forceClick(button(wrapper, 'Use suggested fields'));
  await forceClick(button(row(wrapper, 'C001'), 'Use suggestion'));
  await forceClick(button(row(wrapper, 'C002'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Staff ID (B)').element.value).toBe('');
  expect(writes()).toHaveLength(0);
});

test('independent QA: unreviewable and unknown-origin suggestions never enter a draft', async () => {
  const wrapper = await mounted(fixture([proposal('C001', 'employee_id', { review_required: false }), proposal('C002', 'employee_name', { origin: 'unqualified_ai' })]));
  await forceClick(button(wrapper, 'Use suggested fields'));
  await forceClick(button(row(wrapper, 'C001'), 'Use suggestion'));
  await forceClick(button(row(wrapper, 'C002'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Staff ID (B)').element.value).toBe('');
  expect(writes()).toHaveLength(0);
});

test('independent QA: unknown source and unsupported target remain display-only', async () => {
  const wrapper = await mounted(fixture([proposal('UNKNOWN', 'employee_id'), proposal('C002', 'retired_schema_target')]));
  await forceClick(button(wrapper, 'Use suggested fields'));
  await forceClick(button(row(wrapper, 'UNKNOWN'), 'Use suggestion'));
  await forceClick(button(row(wrapper, 'C002'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Staff ID (B)').element.value).toBe('');
  expect(writes()).toHaveLength(0);
});
