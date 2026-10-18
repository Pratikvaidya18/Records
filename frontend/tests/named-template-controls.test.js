import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

const clone = value => structuredClone(value);
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => clone(body) });
const button = (wrapper, text) => wrapper.findAll('button').find(item => item.text().includes(text));
const field = (wrapper, key) => wrapper.find(`.mapping-table tr[data-source-key="${key}"] select`);
const definitions = { fields: [{ key: 'employee_id', label: 'Employee ID' }, { key: 'establishment', label: 'Establishment' }, { key: 'employee_name', label: 'Employee name' }] };
const fixture = templateOnly => ({ id: 'named-batch', client_id: 'client-a', revision: 4, period: '2026-10', status: templateOnly ? 'template_review_required' : 'mapping_required', findings: [], canonical: [], tables: [{ id: 'table-a', file_name: 'synthetic.csv', sheet_name: 'CSV', template_only: !!templateOnly, approved: false, headers: ['column_1', 'column_2', 'column_3'], source_selection_fingerprint: 'selection-a', source_columns: [{ key: 'column_1', label: 'Employee ID', column: 1 }, { key: 'column_2', label: 'Establishment', column: 2 }, { key: 'column_3', label: 'Unknown source', column: 3 }], mappings: {}, grain: '', rows: templateOnly ? [] : [{ row_number: 2, values: { column_1: '00001', column_2: 'Synthetic Site', column_3: 'raw' } }] }] });
const head = (id = 'template-a', version = 2) => ({ id, version, display_name: 'Same display name', client_id: 'client-a', grain: 'monthly', numeric_policy: 'strict-decimal-v1/no-currency-transform', bindings: [{ label: 'Employee ID', target: 'employee_id' }, { label: 'Establishment', target: 'establishment' }, { label: 'Unknown source', target: '' }], created_at: '2026-10-18T00:00:00Z' });
const comparison = (id = 'template-a', version = 2, overrides = {}) => ({ id, version, display_name: 'Same display name', compatible: true, review_required: true, reasons: ['Review the current source.'], added_headers: [], missing_headers: [], mappings: { column_1: 'employee_id', column_2: 'establishment', column_3: '' }, grain: 'monthly', collapse_repeated_payroll: false, numeric_policy: 'strict-decimal-v1/no-currency-transform', source_selection_fingerprint: 'selection-a', batch_id: 'named-batch', table_id: 'table-a', batch_revision: 4, ...overrides });
const wrappers = [];
async function mounted(batch, special = () => undefined) {
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    const custom = await special(url, options); if (custom !== undefined) return custom;
    return response(url === '/api/health' ? {} : url === '/api/fields' ? definitions : url.startsWith('/api/batches?') ? { batches: [batch] } : batch);
  }));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } }); wrappers.push(wrapper);
  await flushPromises(); await button(wrapper, 'Open').trigger('click'); await flushPromises(); return wrapper;
}
const writes = () => fetch.mock.calls.filter(([, options]) => options?.method && options.method !== 'GET');
async function inspect(wrapper, id = 'template-a') {
  await button(wrapper, 'Browse named templates').trigger('click'); await flushPromises();
  await wrapper.find('select[aria-label="Choose a named template"]').setValue(id);
  await button(wrapper, 'Compare template with this source').trigger('click'); await flushPromises();
}
async function reviewManual(wrapper) {
  await field(wrapper, 'column_1').setValue('employee_id'); await field(wrapper, 'column_2').setValue('establishment');
  await button(wrapper, 'keep remaining unassigned columns unmapped').trigger('click');
  if (wrapper.find('.grain select').exists()) await wrapper.find('.grain select').setValue('monthly');
}
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });

test('named templates require explicit identity selection and review; use-without-change saves the run with no template overwrite', async () => {
  const batch = fixture(false); const wrapper = await mounted(batch, (url, options) => {
    if (url === '/api/mapping-templates?client_id=client-a') return response({ templates: [head(), head('template-b', 3)] });
    if (url.includes('/template-b/review?')) return response(comparison('template-b', 3));
    if (options.method === 'PUT') return response({ ...batch, revision: 5 });
  });
  expect(fetch.mock.calls.some(([url]) => url.startsWith('/api/mapping-templates'))).toBe(false);
  await button(wrapper, 'Browse named templates').trigger('click'); await flushPromises();
  const selector = wrapper.find('select[aria-label="Choose a named template"]'); expect(selector.element.value).toBe('');
  expect(selector.text()).toContain('Same display name · v2 · template-a'); expect(selector.text()).toContain('Same display name · v3 · template-b');
  expect(field(wrapper, 'column_1').element.value).toBe('');
  await selector.setValue('template-b'); await button(wrapper, 'Compare template with this source').trigger('click'); await flushPromises();
  expect(writes()).toHaveLength(0); await button(wrapper, 'Use without changing template').trigger('click');
  expect(field(wrapper, 'column_1').element.value).toBe('employee_id'); expect(field(wrapper, 'column_3').element.value).toBe(''); expect(writes()).toHaveLength(0);
  await field(wrapper, 'column_1').setValue('employee_name');
  await button(wrapper, 'Save mapping').trigger('click'); await flushPromises();
  expect(JSON.parse(writes()[0][1].body)).toMatchObject({ expected_revision: 4, save_profile: false, tables: [{ template_reference: { id: 'template-b', version: 3 }, template_action: { mode: 'none' }, mappings: { column_1: 'employee_name', column_2: 'establishment', column_3: '' } }] });
  expect(writes().filter(([url]) => url.includes('/mapping-templates'))).toHaveLength(0);
});

test('save-as-new remains pending until a name and every source disposition are reviewed, including bulk unmapped choices', async () => {
  const batch = fixture(false); const wrapper = await mounted(batch);
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('save_as_new');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="Template display name"]').setValue('Synthetic payroll mapping');
  await field(wrapper, 'column_1').setValue('employee_id'); await field(wrapper, 'column_2').setValue('establishment'); await wrapper.find('.grain select').setValue('monthly');
  expect(wrapper.find('.unmapped-review-list').text()).toContain('Unknown source (C) · column_3');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await button(wrapper, 'keep remaining unassigned columns unmapped').trigger('click'); expect(writes()).toHaveLength(0);
  await button(wrapper, 'Save mapping').trigger('click'); await flushPromises();
  const payload = JSON.parse(writes()[0][1].body); expect(payload.save_profile).toBe(false);
  expect(payload.tables[0].template_action).toEqual({ mode: 'save_as_new', display_name: 'Synthetic payroll mapping' }); expect(payload.tables[0].template_reference).toBeUndefined(); expect(payload.tables[0].mappings.column_3).toBe('');
});

test('stale named-template update preserves edits and the previous plan; retry needs fresh explicit version and batch revision', async () => {
  const batch = fixture(false), latest = fixture(false); latest.revision = 5; let reads = 0, commits = 0, compared = 0;
  const wrapper = await mounted(batch, (url, options) => {
    if (url === '/api/mapping-templates?client_id=client-a') return response({ templates: [head('template-a', compared ? 3 : 2)] });
    if (url.includes('/template-a/review?')) return response(comparison('template-a', ++compared === 1 ? 2 : 3, { batch_revision: compared === 1 ? 4 : 5 }));
    if (url.startsWith('/api/batches/named-batch?') && !options.method) return response(++reads === 1 ? batch : latest);
    if (options.method === 'PUT') return ++commits === 1 ? response({ error: 'Template changed; refresh and review.', code: 'STALE_TEMPLATE_VERSION' }, 409) : response({ ...latest, revision: 6 });
  });
  await reviewManual(wrapper); await inspect(wrapper);
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('update_existing');
  await wrapper.find('input[aria-label="Template display name"]').setValue('Edited display name');
  await field(wrapper, 'column_1').setValue('employee_name');
  await button(wrapper, 'Save mapping').trigger('click'); await flushPromises();
  expect(commits).toBe(1); expect(wrapper.text()).toContain('Mappings changed. Your edits are preserved.'); expect(field(wrapper, 'column_1').element.value).toBe('employee_name');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Review my edits as manual mapping').trigger('click');
  expect(wrapper.find('.preserved-template-plan').text()).toContain('Edited display name'); expect(field(wrapper, 'column_1').element.value).toBe('employee_name'); expect(commits).toBe(1);
  await inspect(wrapper); await wrapper.find('select[aria-label="Named template save choice"]').setValue('update_existing');
  await wrapper.find('input[aria-label="Template display name"]').setValue('Edited display name');
  await button(wrapper, 'Save mapping').trigger('click'); await flushPromises();
  expect(commits).toBe(2); const payload = JSON.parse(writes().filter(([, options]) => options.method === 'PUT')[1][1].body);
  expect(payload).toMatchObject({ expected_revision: 5, save_profile: false, tables: [{ mappings: { column_1: 'employee_name' }, template_action: { mode: 'update_existing', template_id: 'template-a', expected_template_version: 3, display_name: 'Edited display name' } }] });
});

test('incompatible formats cannot be applied and require an explicit reviewed-format update', async () => {
  const batch = fixture(false); const wrapper = await mounted(batch, url => {
    if (url === '/api/mapping-templates?client_id=client-a') return response({ templates: [head()] });
    if (url.includes('/template-a/review?')) return response(comparison('template-a', 2, { compatible: false, mappings: undefined, reasons: ['Source format changed.'], added_headers: ['Unknown source'], missing_headers: ['Old source'] }));
  });
  await reviewManual(wrapper); await inspect(wrapper);
  expect(wrapper.find('[aria-label="Template format comparison"]').text()).toContain('New source headers: Unknown source');
  expect(button(wrapper, 'Use without changing template').attributes('disabled')).toBeDefined();
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('update_existing');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="Confirm changed template format"]').setValue(true);
  await button(wrapper, 'Save mapping').trigger('click'); await flushPromises();
  const payload = JSON.parse(writes()[0][1].body); expect(payload.tables[0].template_action).toMatchObject({ template_id: 'template-a', expected_template_version: 2, review_changed_format: true }); expect(payload.tables[0].template_reference).toBeUndefined();
});

test('schema-template saving is separate, optional, has no inferred grain and does not approve a run', async () => {
  const batch = fixture(true); const wrapper = await mounted(batch, (url, options) => {
    if (url.startsWith('/api/mapping-templates/from-source?')) return response({ template: { ...head('schema-template', 1), display_name: 'Optional source library', schema_only: true, grain: '' }, batch_id: batch.id, batch_revision: 4, processing_approved: false }, 201);
  });
  expect(wrapper.find('.grain select').exists()).toBe(false); expect(field(wrapper, 'column_1').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Prepare a reusable schema template').trigger('click'); await reviewManual(wrapper);
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('save_as_new');
  await wrapper.find('input[aria-label="Template display name"]').setValue('Optional source library');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Save reviewed schema template only').trigger('click'); await flushPromises();
  expect(writes()).toHaveLength(1); expect(writes()[0][0]).toBe('/api/mapping-templates/from-source?client_id=client-a');
  expect(JSON.parse(writes()[0][1].body)).toMatchObject({ batch_id: 'named-batch', table_id: 'table-a', expected_revision: 4, source_selection_fingerprint: 'selection-a', grain: '', review_confirmed: true, mappings: { column_3: '' }, template_action: { mode: 'save_as_new', display_name: 'Optional source library' } });
  expect(wrapper.text()).toContain('no processing mapping or data run was approved'); expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined(); expect(batch.tables[0].approved).toBe(false);
});

test('restore conflict retains draft choices and requires explicit refreshed-history retry with the new expected head', async () => {
  const batch = fixture(false); let historyReads = 0, restores = 0;
  const wrapper = await mounted(batch, (url, options) => {
    if (url === '/api/mapping-templates?client_id=client-a') return response({ templates: [head()] });
    if (url === '/api/mapping-templates/template-a?client_id=client-a') return response({ template_id: 'template-a', versions: Array.from({ length: ++historyReads === 1 ? 2 : 3 }, (_, index) => head('template-a', index + 1)) });
    if (url.includes('/template-a/restore?')) return ++restores === 1 ? response({ error: 'Template changed; reload history.', code: 'STALE_TEMPLATE_VERSION' }, 409) : response({ template: { ...head('template-a', 4), restored_from_version: 1 }, review_required: true }, 201);
  });
  await reviewManual(wrapper); await button(wrapper, 'Browse named templates').trigger('click'); await flushPromises();
  await wrapper.find('select[aria-label="Choose a named template"]').setValue('template-a'); await button(wrapper, 'View template history').trigger('click'); await flushPromises();
  await wrapper.find('select[aria-label="Earlier template version"]').setValue('1'); await button(wrapper, 'Restore version 1').trigger('click'); await flushPromises();
  expect(restores).toBe(1); expect(wrapper.text()).toContain('Your current draft choices are preserved'); expect(field(wrapper, 'column_1').element.value).toBe('employee_id'); expect(button(wrapper, 'Restore version 1').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Refresh template history').trigger('click'); await flushPromises(); expect(restores).toBe(1);
  await button(wrapper, 'Restore version 1').trigger('click'); await flushPromises();
  expect(restores).toBe(2); const payloads = writes().map(([, options]) => JSON.parse(options.body)); expect(payloads).toEqual([{ expected_template_version: 2, source_version: 1 }, { expected_template_version: 3, source_version: 1 }]);
  expect(wrapper.text()).toContain('Restored as version 4'); expect(field(wrapper, 'column_1').element.value).toBe('employee_id'); expect(wrapper.find('select[aria-label="Earlier template version"]').element.value).toBe('');
});

test('schema-save revision conflict preserves field and naming drafts and requires source refresh review', async () => {
  const batch = fixture(true), current = fixture(true); current.revision = 5; let reads = 0, attempts = 0;
  const wrapper = await mounted(batch, (url, options) => {
    if (url.startsWith('/api/batches/named-batch?') && !options.method) return response(++reads === 1 ? batch : current);
    if (url.startsWith('/api/mapping-templates/from-source?')) { attempts++; return response({ error: 'Source batch changed; reload and review.', code: 'STALE_BATCH_REVISION' }, 409); }
  });
  await button(wrapper, 'Prepare a reusable schema template').trigger('click'); await reviewManual(wrapper);
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('save_as_new'); await wrapper.find('input[aria-label="Template display name"]').setValue('Preserved schema name');
  await button(wrapper, 'Save reviewed schema template only').trigger('click'); await flushPromises();
  expect(attempts).toBe(1); expect(wrapper.text()).toContain('Mappings changed. Your edits are preserved.'); expect(field(wrapper, 'column_1').element.value).toBe('employee_id'); expect(wrapper.find('input[aria-label="Template display name"]').element.value).toBe('Preserved schema name');
  expect(button(wrapper, 'Save reviewed schema template only').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Review my edits as manual mapping').trigger('click');
  expect(attempts).toBe(1); expect(wrapper.find('.preserved-template-plan').text()).toContain('Preserved schema name'); expect(field(wrapper, 'column_1').element.value).toBe('employee_id'); expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
});

test('switching tables during a named-template read cannot leave the departed table permanently busy', async () => {
  const batch = fixture(false); batch.tables[0].grain = 'monthly'; batch.tables[0].mappings = { column_1: 'employee_id', column_2: 'establishment', column_3: '' }; batch.tables.push({ ...clone(batch.tables[0]), id: 'table-b', sheet_name: 'Second synthetic sheet' });
  let finish;
  const wrapper = await mounted(batch, url => url === '/api/mapping-templates?client_id=client-a' ? new Promise(resolve => { finish = () => resolve(response({ templates: [head()] })); }) : undefined);
  await button(wrapper, 'Browse named templates').trigger('click'); expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await wrapper.findAll('.source-tabs button')[1].trigger('click');
  finish(); await flushPromises();
  await wrapper.findAll('.source-tabs button')[0].trigger('click');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeUndefined();
});
