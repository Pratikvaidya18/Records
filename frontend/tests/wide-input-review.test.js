import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import GuidedIntake from '../src/GuidedIntake.vue';
import App from '../src/App.vue';

// Synthetic names and values only; no customer workbook contents are used here.
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => structuredClone(body) });
const letters = n => { let value = ''; while (n > 0) { n--; value = String.fromCharCode(65 + n % 26) + value; n = Math.floor(n / 26); } return value; };
const headers = count => Array.from({ length: count }, (_, index) => index === count - 1 ? 'Tail field' : `Synthetic field ${index + 1}`);
const intake = (count, data = true) => {
  const labels = headers(count);
  const rows = [labels, ...(data ? [Array.from({ length: count }, (_, index) => index === count - 1 ? '0000000000126001' : `Value ${index + 1}`)] : [])];
  return { id: 'wide-intake', client_id: 'synthetic', period: '2026-10', version: 1, limits: { max_columns: 512 }, sources: [{
    id: 'wide-source', file_name: 'synthetic-wide.csv', discovery: { file_hash: 'file-hash', grid_hash: 'grid-hash', requires_confirmation: true, sheets: [{
      id: 'sheet-1', name: 'CSV', source_kind: 'csv', column_count: count, row_count: rows.length, offset: 0, rows, grid_hash: 'sheet-hash',
      candidates: [{ header_row: 1, first_data_row: 2, last_possible_row: rows.length, labels }],
    }] },
  }] };
};
const wrappers = [];
const mounted = source => {
  const wrapper = mount(GuidedIntake, { props: { intake: source }, global: { plugins: [[Quasar, { components: { QBtn } }]] } });
  wrappers.push(wrapper); return wrapper;
};
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });

for (const count of [118, 126]) test(`${count} source columns remain reviewable and the complete positional range is confirmed`, async () => {
  let submitted;
  vi.stubGlobal('fetch', vi.fn(async (url, options) => { submitted = JSON.parse(options.body); return response({ id: 'wide-batch', tables: [] }); }));
  const wrapper = mounted(intake(count));
  const lastColumn = wrapper.find('input[aria-label="CSV table 1 last column"]');
  expect(lastColumn.attributes('max')).toBe(String(count));
  expect(lastColumn.element.value).toBe(String(count));
  expect(wrapper.text()).toContain(`${count} source columns`);
  expect(wrapper.findAll('.source-grid [data-source-column]')).toHaveLength(40);
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeUndefined();
  for (let offset = 20; offset < count; offset += 20) await button(wrapper, 'Next columns').trigger('click');
  const tail = wrapper.findAll(`.source-grid [data-source-column="${count}"]`);
  expect(tail).toHaveLength(2);
  expect(tail[0].text()).toContain(`${letters(count)} Tail field`);
  expect(tail[1].text()).toContain('0000000000126001');
  expect(button(wrapper, 'Next columns').attributes('disabled')).toBeDefined();
  await lastColumn.setValue(count + 1);
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  await lastColumn.setValue(count);
  await button(wrapper, 'Continue to field mapping').trigger('click'); await flushPromises();
  expect(submitted.sources[0].selection.tables).toEqual([{ sheet_id: 'sheet-1', header_row: 1, first_data_row: 2, last_data_row: 2, first_column: 1, last_column: count }]);
  expect(wrapper.emitted('confirmed')).toHaveLength(1);
});

test('header-only 126-column schema needs an explicit template choice and sends a boolean, never invented data rows', async () => {
  let submitted;
  vi.stubGlobal('fetch', vi.fn(async (url, options) => { submitted = JSON.parse(options.body); return response({ id: 'template-batch', status: 'template_review_required', tables: [] }); }));
  const wrapper = mounted(intake(126, false));
  expect(wrapper.findAll('fieldset.range-editor')).toHaveLength(0);
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Use row 1').trigger('click');
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="CSV table 1 header-only template"]').setValue(true);
  expect(wrapper.find('input[aria-label="CSV table 1 first data row"]').element.value).toBe('2');
  expect(wrapper.find('input[aria-label="CSV table 1 last data row"]').element.value).toBe('1');
  expect(wrapper.text()).toContain('zero data records');
  await button(wrapper, 'Continue to field mapping').trigger('click'); await flushPromises();
  expect(submitted.sources[0].selection.tables[0]).toMatchObject({ template_only: true, first_data_row: 2, last_data_row: 1, first_column: 1, last_column: 126 });
  expect(typeof submitted.sources[0].selection.tables[0].template_only).toBe('boolean');
});

test('empty input and data-containing selections cannot masquerade as header-only templates', async () => {
  vi.stubGlobal('fetch', vi.fn());
  const empty = intake(0, false); const sheet = empty.sources[0].discovery.sheets[0]; sheet.rows = []; sheet.row_count = 0; sheet.candidates = [];
  const blank = mounted(empty);
  await button(blank, '+ Add table range').trigger('click');
  await blank.find('input[aria-label="CSV table 1 header-only template"]').setValue(true);
  expect(button(blank, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  expect(blank.text()).toContain('0–0 of 0');
  const populated = mounted(intake(126));
  expect(populated.find('input[aria-label="CSV table 1 header-only template"]').attributes('disabled')).toBeDefined();
  await populated.find('input[aria-label="CSV table 1 last data row"]').setValue(1);
  expect(button(populated, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  expect(fetch).not.toHaveBeenCalled();
});

const fieldDefinitions = [{ key: 'employee_id', label: 'Employee ID' }, { key: 'employee_name', label: 'Employee name' }, { key: 'establishment', label: 'Establishment' }, ...Array.from({ length: 25 }, (_, index) => ({ key: `test_field_${index}`, label: `Test canonical ${index}` }))];
const wideBatch = (templateOnly = false) => ({
  id: 'wide-batch', client_id: 'synthetic', revision: 1, period: '2026-10', status: templateOnly ? 'template_review_required' : 'mapping_required', findings: [], canonical: [],
  tables: [{ id: 'wide-table', file_name: 'synthetic-wide.csv', sheet_name: 'CSV', template_only: templateOnly, grain: '', mappings: {},
    headers: headers(126).map((_, index) => `column_${index + 1}`),
    source_columns: headers(126).map((label, index) => ({ key: `column_${index + 1}`, label: index === 114 || index === 115 ? 'Repeated label' : label, column: index + 1 })),
    rows: templateOnly ? [] : [{ row_number: 2, values: Object.fromEntries(headers(126).map((_, index) => [`column_${index + 1}`, index === 125 ? '0000000000126001' : `Value ${index + 1}`])) }],
  }],
});
async function mappingMounted(batch, onWrite) {
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    if (options.method) return onWrite(url, options);
    return response(url === '/api/health' ? {} : url === '/api/fields' ? { fields: fieldDefinitions } : url.startsWith('/api/batches?') ? { batches: [batch] } : batch);
  }));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } }); wrappers.push(wrapper);
  await flushPromises(); await button(wrapper, 'Open').trigger('click'); await flushPromises(); return wrapper;
}

test('wide mapping search and paging preserve all positional keys; unknown choices and required-field blockers are explicit', async () => {
  const batch = wideBatch(); const writes = [];
  const wrapper = await mappingMounted(batch, async (url, options) => {
    writes.push({ url, ...options });
    if (options.method === 'PUT') { batch.tables[0].mappings = JSON.parse(options.body).tables[0].mappings; batch.tables[0].grain = 'monthly'; batch.revision++; }
    else batch.findings = [{ code: 'REQUIRED_MAPPING', blocking: true, message: 'Required mapping missing: employee_id', next_step: 'Map the source column' }];
    return response(batch);
  });
  expect(wrapper.text()).toContain('126 source columns are retained');
  expect(wrapper.text()).toContain('28 canonical fields');
  expect(wrapper.findAll('.mapping-table tbody tr')).toHaveLength(40);
  await wrapper.find('.grain select').setValue('monthly');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  for (let page = 0; page < 3; page++) await button(wrapper, 'Next fields').trigger('click');
  expect(wrapper.text()).toContain('Fields 121–126 of 126');
  expect(wrapper.findAll('.mapping-table tbody tr')).toHaveLength(6);
  const tail = wrapper.find('tr[data-source-key="column_126"]');
  expect(tail.text()).toContain('Tail field (DV)'); expect(tail.text()).toContain('0000000000126001');
  await tail.find('select').setValue('employee_name');
  await wrapper.find('input[aria-label="Find a source column"]').setValue('Repeated label');
  expect(wrapper.findAll('.mapping-table tbody tr')).toHaveLength(2);
  expect(wrapper.find('select[aria-label="Map Repeated label (DK)"]').exists()).toBe(true);
  expect(wrapper.find('select[aria-label="Map Repeated label (DL)"]').exists()).toBe(true);
  await wrapper.find('input[aria-label="Find a source column"]').setValue('column_126');
  expect(wrapper.findAll('.mapping-table tbody tr')).toHaveLength(1);
  expect(wrapper.find('.mapping-table select').element.value).toBe('employee_name');
  await wrapper.find('input[aria-label="Find a source column"]').setValue('');
  expect(wrapper.text()).toContain('Fields 1–40 of 126');
  button(wrapper, 'Save mapping').element.dispatchEvent(new MouseEvent('click', { bubbles: true })); await flushPromises();
  expect(writes).toHaveLength(0);
  expect(wrapper.find('.unmapped-review-list summary').text()).toBe('Review 125 columns to retain unmapped');
  expect(wrapper.findAll('.unmapped-review-list li')).toHaveLength(125);
  expect(wrapper.find('.unmapped-review-list').text()).toContain('column_125');
  await button(wrapper, 'keep remaining unassigned columns unmapped').trigger('click');
  expect(wrapper.text()).toContain('1 mapped · 125 unmapped · 0 awaiting a choice');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeUndefined();
  await button(wrapper, 'Save mapping').trigger('click'); await flushPromises();
  const submitted = JSON.parse(writes[0].body); const mappings = submitted.tables[0].mappings;
  expect(Object.keys(mappings)).toHaveLength(126); expect(mappings.column_126).toBe('employee_name'); expect(mappings.column_125).toBe('');
  expect(submitted.expected_revision).toBe(1);
  expect(wrapper.text()).toContain('REQUIRED_MAPPING'); expect(button(wrapper, 'Prepare preview').attributes('disabled')).toBeDefined();
});

test('unsupported and duplicate mapping targets remain blocked even after unmapped review', async () => {
  const batch = wideBatch(); batch.tables[0].grain = 'monthly'; batch.tables[0].mappings = Object.fromEntries(batch.tables[0].headers.map(key => [key, '']));
  batch.tables[0].mappings.column_1 = 'unsupported_target'; const writes = [];
  const wrapper = await mappingMounted(batch, async (...args) => { writes.push(args); return response(batch); });
  expect(wrapper.text()).toContain('unsupported field target'); expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await wrapper.find('tr[data-source-key="column_1"] select').setValue('employee_id');
  await wrapper.find('tr[data-source-key="column_2"] select').setValue('employee_id');
  expect(wrapper.text()).toContain('Multiple source columns use the same field target'); expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  button(wrapper, 'Save mapping').element.dispatchEvent(new MouseEvent('click', { bubbles: true })); await flushPromises(); expect(writes).toHaveLength(0);
});

test('header-only reference schema has zero records, no forced row frequency and no mapping or output action', async () => {
  const batch = wideBatch(true); const writes = [];
  const wrapper = await mappingMounted(batch, async (...args) => { writes.push(args); return response(batch); });
  expect(wrapper.text()).toContain('Header-only template · 0 data records');
  expect(wrapper.text()).toContain('not a mandatory client form');
  expect(wrapper.find('.mapping-table').text()).toContain('No data: schema only');
  expect(wrapper.find('.grain select').exists()).toBe(false);
  expect(wrapper.find('.unmapped-review').exists()).toBe(false);
  expect(wrapper.find('.mapping-table select').attributes('disabled')).toBeDefined();
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  button(wrapper, 'Save mapping').element.dispatchEvent(new MouseEvent('click', { bubbles: true })); await flushPromises();
  expect(writes).toHaveLength(0); expect(button(wrapper, 'Prepare preview')).toBeUndefined();
});
