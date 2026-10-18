import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import PackInputs from '../src/PackInputs.vue';

const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => structuredClone(body), blob: async () => new Blob([typeof body === 'string' ? body : JSON.stringify(body)], { type: 'text/csv' }) });
const pin = id => ({ id, version: '1.0.0' });
const target = { scope: { tenant_id: 'synthetic', client_id: 'demo', entity_id: 'test', establishment_id: 'synthetic-site' }, period: { start: '2026-09-01', end: '2026-10-01' } };
const catalog = () => ({ catalog: pin('synthetic-input-catalog'), test_only: true, label: 'Synthetic test catalog', packs: ['payroll', 'attendance', 'leave'].map(name => ({ pin: pin(`synthetic-${name}`), label: `Synthetic ${name}`, registers: [pin(`${name}-register`)] })), registers: ['payroll', 'attendance', 'leave'].map(name => ({ pin: pin(`${name}-register`), label: `Synthetic ${name} register` })), limitations: ['No legal qualification'] });
const batch = () => ({ id: 'batch-1', revision: 4, validation_version: 'validation-v4', client_id: 'demo', period: '2026-09' });
const planned = () => ({ plan: { snapshot_id: 'snapshot-4', catalog: pin('synthetic-input-catalog'), test_only: true, validation_version: 'validation-v4', summary: { data_ready_applicable: 1, known_applicable: 3, unknown_applicability: 0, applicable_total: null, applicable_outside_selection: 1, applicable_not_purchased: 3, unenumerated_applicability_unknown: true }, registers: ['payroll', 'attendance', 'leave'].map((name, index) => ({ register: pin(`${name}-register`), target, law_id: 'synthetic-law', jurisdiction: 'synthetic-only', applicability: 'applicable', data_ready: index === 0 ? 'ready' : 'incomplete', legally_qualified: 'not_qualified', generator: 'unsupported', generatable: false, selected: index < 2, purchased: false })), template_columns: ['employee_id', 'gross_wages', 'attendance_days'].map(field => ({ field_id: field, semantic_version: 'v1', grain_id: 'employee_month', roles: field === 'employee_id' ? ['join'] : ['required'], required_by: [{ register: pin('payroll-register'), target, clause_id: 'facts' }] })), gaps: [{ key: { target, grain_id: 'employee_month', record_key: 'opaque-row-1', field_id: 'attendance_days' }, state: 'missing', reason: 'No validated value', required_by: [{ register: pin('attendance-register'), target, clause_id: 'attendance' }], join_context: [{ field_id: 'employee_id', state: 'confirmed', reuse_confirmed: true }] }], alternatives: [], decisions: [{ code: 'population_unknown', requirement: { register: pin('attendance-register'), target, clause_id: 'attendance' } }], preserve_confirmed: [{ field_id: 'employee_id' }], update_policy: 'preserve_confirmed' }, context: { batch_id: 'batch-1', revision: 4, validation_version: 'validation-v4', period: '2026-09', mode: 'saved_batch', population_scope: 'Known source rows only; complete population is unverified' }, limitations: ['No merge route'] });
const wrappers = [];
function mounted(props = {}) { const wrapper = mount(PackInputs, { props: { clientId: 'demo', period: '2026-09', ...props } }); wrappers.push(wrapper); return wrapper; }
async function choose(wrapper, names = ['payroll']) { await button(wrapper, 'Choose pack inputs').trigger('click'); await flushPromises(); for (const name of names) await wrapper.find(`input[aria-label="Select Synthetic ${name}"]`).setValue(true); }
async function build(wrapper) { await button(wrapper, wrapper.props('batch') ? 'Review missing inputs' : 'Build blank input list').trigger('click'); await flushPromises(); }
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

test('explicit server pack selection pins union plan and displays all unpaid and unselected obligations with unknown legal denominator', async () => {
  const calls = []; vi.stubGlobal('fetch', vi.fn(async (url, options) => { calls.push({ url, options }); return response(url.includes('/catalog?') ? catalog() : planned()); }));
  const wrapper = mounted({ batch: batch() }); expect(calls).toHaveLength(0); expect(wrapper.text()).toContain('331-source-column reference library');
  await choose(wrapper, ['payroll', 'attendance']); await build(wrapper);
  expect(JSON.parse(calls[1].options.body)).toEqual({ catalog: pin('synthetic-input-catalog'), selected_packs: [pin('synthetic-payroll'), pin('synthetic-attendance')], period: '2026-09', batch_id: 'batch-1', expected_revision: 4, expected_validation_version: 'validation-v4' });
  expect(wrapper.text()).toContain('3 distinct field-and-row-family columns'); expect(wrapper.text()).toContain('Total legally applicable denominator: unknown');
  expect(wrapper.findAll('.pack-obligation')).toHaveLength(3); expect(wrapper.find('[data-register-id="leave-register"]').text()).toContain('Not selected');
  expect(wrapper.findAll('.pack-obligation').every(item => item.text().includes('Not purchased') && item.text().includes('not qualified') && item.text().includes('unsupported'))).toBe(true);
  expect(wrapper.text()).toContain('Reuse confirmed context; do not overwrite'); expect(wrapper.text()).toContain('1 confirmed field identities are preserved');
  expect(wrapper.text()).toContain('Unsaved mappings, suggestions, source headers and named templates are not validated values');
  expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
});

test('blank and missing-only downloads POST the exact plan snapshot, never a readiness or purchase claim', async () => {
  const calls = [], blobs = []; const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
  vi.stubGlobal('URL', { createObjectURL: blob => { blobs.push(blob); return 'blob:synthetic'; }, revokeObjectURL: vi.fn() });
  vi.stubGlobal('fetch', vi.fn(async (url, options) => { calls.push({ url, options }); return response(url.includes('/catalog?') ? catalog() : url.includes('.csv?') ? 'employee_id,gross_wages\r\n' : planned()); }));
  const wrapper = mounted({ batch: batch() }); await choose(wrapper); await build(wrapper);
  await button(wrapper, 'Download blank input CSV').trigger('click'); await flushPromises(); await button(wrapper, 'Download missing-only requests').trigger('click'); await flushPromises();
  expect(click).toHaveBeenCalledTimes(2); expect(blobs).toHaveLength(2);
  for (const call of calls.filter(call => call.url.includes('.csv?'))) { expect(call.options.method).toBe('POST'); expect(JSON.parse(call.options.body)).toMatchObject({ expected_snapshot_id: 'snapshot-4', expected_revision: 4, selected_packs: [pin('synthetic-payroll')] }); expect(Object.keys(JSON.parse(call.options.body))).not.toEqual(expect.arrayContaining(['qualified', 'purchased_packs', 'fields', 'complete'])); }
  expect(wrapper.text()).toContain('cannot merge a returned request file');
});

test('catalog failure stays explicit without any fallback pack and supports deliberate retry', async () => {
  let failure = true; vi.stubGlobal('fetch', vi.fn(async () => { if (failure) throw Error('Catalog service offline'); return response(catalog()); }));
  const wrapper = mounted(); await button(wrapper, 'Choose pack inputs').trigger('click'); await flushPromises();
  expect(wrapper.find('[role="alert"]').text()).toContain('Catalog service offline'); expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(0); expect(button(wrapper, 'Build blank input list')).toBeUndefined();
  failure = false; await button(wrapper, 'Refresh pack catalog').trigger('click'); await flushPromises(); expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(3); expect(wrapper.find('[role="alert"]').exists()).toBe(false);
});

test('unsupported catalog cannot be mistaken for a production-ready or empty legal catalog', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => response({ ...catalog(), test_only: false })));
  const wrapper = mounted(); await button(wrapper, 'Choose pack inputs').trigger('click'); await flushPromises();
  expect(wrapper.text()).toContain('synthetic pack catalog is unavailable or unsupported'); expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(0);
});

test('stale download 409 discards the plan and requires refresh, selection and a new build without automatic retry', async () => {
  const calls = []; vi.stubGlobal('fetch', vi.fn(async (url, options) => { calls.push({ url, options }); return url.includes('.csv?') ? response({ error: 'Snapshot changed' }, 409) : response(url.includes('/catalog?') ? catalog() : planned()); }));
  const wrapper = mounted({ batch: batch() }); await choose(wrapper); await build(wrapper); await button(wrapper, 'Download missing-only').trigger('click'); await flushPromises();
  expect(wrapper.text()).toContain('Snapshot changed'); expect(wrapper.text()).toContain('The plan is stale. Downloads are blocked.'); expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false); expect(calls).toHaveLength(3);
  expect(button(wrapper, 'Review missing inputs').attributes('disabled')).toBeDefined(); await button(wrapper, 'Refresh pack catalog').trigger('click'); await flushPromises();
  expect(calls).toHaveLength(4); expect(wrapper.findAll('input:checked')).toHaveLength(0); expect(button(wrapper, 'Review missing inputs').attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="Select Synthetic payroll"]').setValue(true); await build(wrapper); expect(calls).toHaveLength(5);
});

test('selection and source revision changes invalidate prior plans while pending old responses cannot restore them', async () => {
  let release; const calls = []; vi.stubGlobal('fetch', vi.fn(async (url, options) => { calls.push({ url, options }); return url.includes('/catalog?') ? response(catalog()) : await new Promise(resolve => { release = () => resolve(response(planned())); }); }));
  const wrapper = mounted({ batch: batch() }); await choose(wrapper);
  await button(wrapper, 'Review missing inputs').trigger('click'); await button(wrapper, 'Review missing inputs').trigger('click'); expect(calls).toHaveLength(2);
  await wrapper.setProps({ batch: { ...batch(), revision: 5, validation_version: 'validation-v5' } }); release(); await flushPromises();
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false); expect(wrapper.text()).toContain('Run context changed');
  await button(wrapper, 'Review missing inputs').trigger('click'); expect(JSON.parse(calls[2].options.body)).toMatchObject({ expected_revision: 5, expected_validation_version: 'validation-v5' }); release(); await flushPromises();
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(true);
  await wrapper.find('input[aria-label="Select Synthetic leave"]').setValue(true); expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false); expect(wrapper.text()).toContain('Pack selection changed');
});

test('switching client during catalog load ignores the old scope response and never keeps old selections', async () => {
  let release; const calls = []; vi.stubGlobal('fetch', vi.fn(async url => { calls.push(url); return await new Promise(resolve => { release = () => resolve(response(catalog())); }); }));
  const wrapper = mounted(); await button(wrapper, 'Choose pack inputs').trigger('click'); await wrapper.setProps({ clientId: 'new scope' }); release(); await flushPromises();
  expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(0); await button(wrapper, 'Refresh pack catalog').trigger('click'); release(); await flushPromises();
  expect(calls[1]).toContain('client_id=new%20scope'); expect(wrapper.findAll('input:checked')).toHaveLength(0);
});

test('plan failure removes previous download and a blank-only flow never offers missing-row apply', async () => {
  let failure = false; vi.stubGlobal('fetch', vi.fn(async url => url.includes('/catalog?') ? response(catalog()) : failure ? response({ error: 'Population unavailable' }, 503) : response(planned())));
  const wrapper = mounted(); await choose(wrapper); await build(wrapper); expect(button(wrapper, 'Download blank input CSV')).toBeDefined(); expect(button(wrapper, 'Download missing-only')).toBeUndefined(); expect(button(wrapper, 'Apply missing-data')).toBeUndefined();
  failure = true; await build(wrapper); expect(wrapper.find('[role="alert"]').text()).toContain('Population unavailable'); expect(button(wrapper, 'Download blank input CSV')).toBeUndefined();
});
