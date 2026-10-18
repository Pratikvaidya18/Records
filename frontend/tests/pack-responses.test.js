import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import PackInputs from '../src/PackInputs.vue';

// Synthetic DOM contracts only: API calls are mocked and no renderer is used.
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => structuredClone(body) });
const pin = id => ({ id, version: '1.0.0' });
const target = { scope: { client_id: 'demo', establishment_id: 'synthetic-site' }, period: { start: '2026-09-01', end: '2026-10-01' } };
const batch = (revision = 4) => ({ id: 'batch-1', revision, validation_version: revision, client_id: 'demo', period: '2026-09', canonical: [], findings: [], tables: [] });
const catalog = () => ({ catalog: pin('synthetic-input-catalog'), test_only: true, packs: [{ pin: pin('synthetic-combined'), label: 'Synthetic combined', registers: [pin('register')] }], registers: [{ pin: pin('register'), label: 'Synthetic register' }] });
const join = () => ['employee_id', 'establishment', 'period'].map(field_id => ({ field_id, state: 'confirmed', reuse_confirmed: true }));
const gap = (field_id, record_key = 'row-1', state = 'missing') => ({ key: { target, grain_id: 'monthly', record_key, field_id }, state, reason: 'No validated value', join_context: join(), required_by: [{ register: pin('register'), target }] });
const collection = (revision = 4, gaps = [gap('attendance_days'), gap('leave_days', 'row-1', 'unmapped')]) => ({
  context: { batch_id: 'batch-1', revision, validation_version: revision, period: '2026-09', mode: 'saved_batch' },
  records: [...new Set(gaps.map(item => item.key.record_key))].map(record_key => ({ record_key, sources: [{ table_id: 'table-1', file_name: 'synthetic.csv', sheet_name: 'CSV', row: 2 }] })),
  plan: { snapshot_id: `snapshot-${revision}`, catalog: pin('synthetic-input-catalog'), test_only: true, validation_version: `validation-${revision}`, summary: { data_ready_applicable: 0, known_applicable: 1, unknown_applicability: 0, applicable_total: null, applicable_outside_selection: 0, applicable_not_purchased: 1 }, registers: [], template_columns: ['employee_id', 'establishment', 'period', 'attendance_days', 'leave_days'].map(field_id => ({ field_id, grain_id: 'monthly', roles: ['employee_id', 'establishment', 'period'].includes(field_id) ? ['join'] : ['required'], required_by: [] })), gaps, alternatives: [], decisions: [], preserve_confirmed: [{ field_id: 'employee_id' }], update_policy: 'fill_unresolved_only_preserve_confirmed' },
});
const saved = (gaps = []) => ({ batch: batch(5), collection: collection(5, gaps), duplicate: false, receipt: { id: 'receipt-1' } });
const wrappers = [];
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });
async function mounted({ plan = collection(), reply = () => response(saved()), props = {} } = {}) {
  const calls = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    calls.push({ url, method: options.method || 'GET', body: options.body ? JSON.parse(options.body) : undefined });
    if (url.includes('/catalog?')) return response(catalog());
    if (url.includes('/responses?')) return reply();
    return response(plan);
  }));
  const wrapper = mount(PackInputs, { props: { clientId: 'demo', period: '2026-09', batch: batch(), ...props } }); wrappers.push(wrapper);
  await button(wrapper, 'Choose pack inputs').trigger('click'); await flushPromises();
  await wrapper.find('input[aria-label="Select Synthetic combined"]').setValue(true);
  await button(wrapper, 'Review missing inputs').trigger('click'); await flushPromises();
  return { wrapper, calls };
}
const entry = (wrapper, field, record = 'row-1') => wrapper.find(`[data-response-record="${record}"][data-response-field="${field}"] input[type="text"]`);
const review = (wrapper, field, record = 'row-1') => wrapper.find(`[data-response-record="${record}"][data-response-field="${field}"] input[type="checkbox"]`);
async function fill(wrapper, field, value) { await entry(wrapper, field).setValue(value); await review(wrapper, field).setValue(true); }

test('each manual value needs renewed review, then one explicit batch POST pins the exact plan and emits the refreshed batch', async () => {
  const { wrapper, calls } = await mounted();
  expect(entry(wrapper, 'attendance_days').exists()).toBe(true);
  expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
  await entry(wrapper, 'attendance_days').setValue('0');
  expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
  await review(wrapper, 'attendance_days').setValue(true);
  await entry(wrapper, 'attendance_days').setValue('21.500000');
  expect(review(wrapper, 'attendance_days').element.checked).toBe(false);
  await review(wrapper, 'attendance_days').setValue(true);
  await fill(wrapper, 'leave_days', '0');
  expect(calls.filter(call => call.url.includes('/responses?'))).toHaveLength(0);
  await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(calls.filter(call => call.url.includes('/responses?'))).toEqual([{ url: '/api/collection/responses?client_id=demo', method: 'POST', body: { catalog: pin('synthetic-input-catalog'), selected_packs: [pin('synthetic-combined')], period: '2026-09', batch_id: 'batch-1', expected_revision: 4, expected_validation_version: 4, expected_snapshot_id: 'snapshot-4', updates: [{ record_key: 'row-1', field_id: 'attendance_days', value: '21.500000' }, { record_key: 'row-1', field_id: 'leave_days', value: '0' }] } }]);
  expect(wrapper.emitted('updated')).toEqual([[batch(5)]]);
  expect(wrapper.text()).toContain('receipt-1'); expect(wrapper.text()).toContain('snapshot-5');
  expect(entry(wrapper, 'attendance_days').exists()).toBe(false);
  await wrapper.setProps({ batch: batch(5) });
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(true);
  expect(wrapper.text()).toContain('snapshot-5');
  await wrapper.setProps({ batch: batch(6) });
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false);
});

test('identity, invalid, unverified, unresolved-join and multi-source gaps never offer a response editor', async () => {
  const gaps = [gap('attendance_days'), gap('leave_days', 'row-2', 'invalid'), gap('gross_wages', 'row-3', 'unverified'), gap('employee_id', 'row-4'), gap('attendance_days', 'row-5'), gap('attendance_days', 'row-6'), gap('attendance_days', 'row-7')];
  gaps[4].join_context[0].reuse_confirmed = false; gaps[6].join_context = [];
  const plan = collection(4, gaps); plan.records[5].sources.push({ table_id: 'table-2', row: 3, file_name: 'another.csv' });
  const { wrapper } = await mounted({ plan });
  expect(wrapper.findAll('[data-response-field] input[type="text"]')).toHaveLength(1);
  expect(wrapper.text()).toContain('Join identities cannot be changed');
  expect(wrapper.text()).toContain('exactly one source row');
  expect(wrapper.text()).toContain('CSV remains review-only');
  await entry(wrapper, 'attendance_days').setValue('   ');
  expect(review(wrapper, 'attendance_days').attributes('disabled')).toBeDefined();
  expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
});

test.each([400, 422])('%s leaves entries and reviews intact and never emits a replacement batch', async status => {
  const { wrapper, calls } = await mounted({ reply: () => response({ error: 'Server rejected this value' }, status) });
  await fill(wrapper, 'attendance_days', '1e2');
  await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(wrapper.find('[role="alert"]').text()).toContain('Server rejected this value');
  expect(entry(wrapper, 'attendance_days').element.value).toBe('1e2');
  expect(review(wrapper, 'attendance_days').element.checked).toBe(true);
  expect(wrapper.emitted('updated')).toBeUndefined();
  expect(calls.filter(call => call.url.includes('/responses?'))).toHaveLength(1);
  expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeUndefined();
});

test('409 keeps the reviewed response visible but locks stale apply and download without retry', async () => {
  const { wrapper, calls } = await mounted({ reply: () => response({ error: 'Snapshot changed' }, 409) });
  await fill(wrapper, 'attendance_days', '20');
  await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(entry(wrapper, 'attendance_days').element.value).toBe('20'); expect(entry(wrapper, 'attendance_days').attributes('disabled')).toBeDefined();
  expect(wrapper.text()).toContain('The plan is stale. Downloads are blocked.');
  expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
  expect(button(wrapper, 'Download blank input CSV').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(calls.filter(call => call.url.includes('/responses?'))).toHaveLength(1);
  expect(wrapper.emitted('updated')).toBeUndefined();
});

test('duplicate clicks send once and a response from an old run never replaces the current batch', async () => {
  let release;
  const { wrapper, calls } = await mounted({ reply: () => new Promise(resolve => { release = () => resolve(response(saved())); }) });
  await fill(wrapper, 'attendance_days', '20');
  await button(wrapper, 'Apply missing-data response').trigger('click'); await button(wrapper, 'Apply missing-data response').trigger('click');
  expect(calls.filter(call => call.url.includes('/responses?'))).toHaveLength(1);
  await wrapper.setProps({ batch: { ...batch(), id: 'another-batch' } }); release(); await flushPromises();
  expect(wrapper.emitted('updated')).toBeUndefined();
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false);
});

test('idempotent receipt replaces state once, and remaining gaps use the fresh source and validation revisions', async () => {
  const next = saved([gap('leave_days')]); next.duplicate = true;
  const { wrapper, calls } = await mounted({ reply: () => response(next) });
  await fill(wrapper, 'attendance_days', '20'); await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(wrapper.text()).toContain('already applied');
  await wrapper.setProps({ batch: batch(5) });
  await fill(wrapper, 'leave_days', '0'); await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(calls.filter(call => call.url.includes('/responses?'))[1].body).toMatchObject({ expected_snapshot_id: 'snapshot-5', expected_revision: 5, expected_validation_version: 5, updates: [{ record_key: 'row-1', field_id: 'leave_days', value: '0' }] });
});

test('an unverifiable success locks the retained response rather than claiming it was saved or allowing a repeat', async () => {
  const malformed = saved(); malformed.collection.context.revision = 999;
  const { wrapper, calls } = await mounted({ reply: () => response(malformed) });
  await fill(wrapper, 'attendance_days', '20'); await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(wrapper.find('[role="alert"]').text()).toContain('may have been saved'); expect(wrapper.emitted('updated')).toBeUndefined();
  expect(entry(wrapper, 'attendance_days').element.value).toBe('20'); expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
  expect(calls.filter(call => call.url.includes('/responses?'))).toHaveLength(1);
});

test('pack changes clear draft reviews and a client change cannot accept a matching revision echo from the old client', async () => {
  const { wrapper, calls } = await mounted(); await fill(wrapper, 'attendance_days', '20');
  await wrapper.find('input[aria-label="Select Synthetic combined"]').setValue(false);
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false); expect(calls.filter(call => call.url.includes('/responses?'))).toHaveLength(0);
  await wrapper.find('input[aria-label="Select Synthetic combined"]').setValue(true); await button(wrapper, 'Review missing inputs').trigger('click'); await flushPromises();
  expect(entry(wrapper, 'attendance_days').element.value).toBe(''); expect(review(wrapper, 'attendance_days').element.checked).toBe(false);
  await fill(wrapper, 'attendance_days', '20'); await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  await wrapper.setProps({ clientId: 'another-client', batch: batch(5) });
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false); expect(wrapper.findAll('.pack-choices input')).toHaveLength(0);
});

test('large missing lists page fifty rows while preserving reviewed entries across pages', async () => {
  const gaps = Array.from({ length: 121 }, (_, index) => gap('leave_days', `record-${index}`));
  const { wrapper, calls } = await mounted({ plan: collection(4, gaps) });
  expect(wrapper.findAll('.pack-gaps > li')).toHaveLength(50);
  await entry(wrapper, 'leave_days', 'record-0').setValue('0'); await review(wrapper, 'leave_days', 'record-0').setValue(true);
  await button(wrapper, 'Next missing requests').trigger('click');
  expect(wrapper.findAll('.pack-gaps > li')).toHaveLength(50);
  await entry(wrapper, 'leave_days', 'record-50').setValue('1'); await review(wrapper, 'leave_days', 'record-50').setValue(true);
  await button(wrapper, 'Next missing requests').trigger('click'); expect(wrapper.findAll('.pack-gaps > li')).toHaveLength(21);
  expect(button(wrapper, 'Next missing requests').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Previous missing requests').trigger('click'); await button(wrapper, 'Previous missing requests').trigger('click');
  expect(entry(wrapper, 'leave_days', 'record-0').element.value).toBe('0'); expect(review(wrapper, 'leave_days', 'record-0').element.checked).toBe(true);
  await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(calls.find(call => call.url.includes('/responses?')).body.updates).toEqual([{ record_key: 'record-0', field_id: 'leave_days', value: '0' }, { record_key: 'record-50', field_id: 'leave_days', value: '1' }]);
});
