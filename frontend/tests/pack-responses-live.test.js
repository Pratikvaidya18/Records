import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, vi } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

// Synthetic-only mounted UI with the real disposable API. No browser, renderer,
// generated document, public deployment, credentials or production data is used.
const fetchReal = globalThis.fetch;
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const wrappers = [];
const until = async check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });
const get = async path => { const response = await fetchReal(`http://127.0.0.1:8080${path}`); expect(response.ok).toBe(true); return response.json(); };
async function mounted() {
  const requests = [], plans = [], confirmed = [], responses = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined });
    if (options.body instanceof FormData) {
      const boundary = 'PACK_RESPONSE_SYNTHETIC_BOUNDARY'; let body = '';
      for (const [key, value] of options.body.entries()) {
        body += `--${boundary}\r\nContent-Disposition: form-data; name="${key}"`;
        if (value instanceof File) {
          const content = await new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsText(value); });
          body += `; filename="${value.name}"\r\nContent-Type: text/csv\r\n\r\n${content}\r\n`;
        } else body += `\r\n\r\n${value}\r\n`;
      }
      options = { ...options, body: `${body}--${boundary}--\r\n`, headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
    }
    const response = await fetchReal(`http://127.0.0.1:8080${url}`, options);
    if (response.ok && url.includes('/collection/plan?')) plans.push(await response.clone().json());
    if (response.ok && url.includes('/confirm?')) confirmed.push(await response.clone().json());
    if (url.includes('/collection/responses?')) responses.push({ status: response.status, body: await response.clone().json() });
    return response;
  }));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } }); wrappers.push(wrapper);
  await until(() => { expect(wrapper.text()).toContain('Local API connected'); expect(button(wrapper, 'Refresh').attributes('disabled')).toBeUndefined(); });
  return { wrapper, requests, plans, confirmed, responses };
}
async function prepare(wrapper, client) {
  await button(wrapper, 'New run').trigger('click'); await wrapper.find('input[placeholder="Client ID"]').setValue(client); await wrapper.find('input[type="month"]').setValue('2026-09'); await button(wrapper, 'Continue to source').trigger('click');
  await button(wrapper, 'Choose pack inputs').trigger('click'); await until(() => expect(wrapper.find('input[aria-label="Select Synthetic combined inputs"]').exists()).toBe(true));
  await wrapper.find('input[aria-label="Select Synthetic combined inputs"]').setValue(true);
  const csv = 'Employee ID,Employee Name,Establishment,Period,Gross Wages,Currency,Money Scale,Attendance Days\nE001,Synthetic Employee,Synthetic Site,2026-09,100.00,INR,2,\n';
  const input = wrapper.find('input[type="file"]'); Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([csv], 'synthetic-response-source.csv', { type: 'text/csv' })] }); await input.trigger('change'); await button(wrapper, 'Inspect and map').trigger('click');
  await until(() => expect(wrapper.find('[aria-label="Source boundary review"]').exists()).toBe(true));
  await button(wrapper, 'Continue to field mapping').trigger('click'); await until(() => expect(wrapper.text()).toContain('Review source mappings'));
  for (const [label, key] of [['Employee ID (A)', 'employee_id'], ['Employee Name (B)', 'employee_name'], ['Establishment (C)', 'establishment'], ['Period (D)', 'period'], ['Gross Wages (E)', 'gross_wages'], ['Currency (F)', 'currency'], ['Money Scale (G)', 'money_scale'], ['Attendance Days (H)', 'attendance_days']]) await wrapper.find(`select[aria-label="Map ${label}"]`).setValue(key);
  await wrapper.find('.grain select').setValue('monthly'); await button(wrapper, 'Save mapping').trigger('click');
  await until(() => expect(wrapper.text()).toContain('MISSING_VALUE'));
  await button(wrapper, 'Review missing inputs for saved run').trigger('click');
  await until(() => { if (wrapper.find('.pack-error').exists()) throw Error(wrapper.find('.pack-error').text()); expect(wrapper.find('[data-response-field="attendance_days"] input[type="text"]').exists()).toBe(true); });
}
const entry = (wrapper, field) => wrapper.find(`[data-response-field="${field}"] input[type="text"]`);
const review = (wrapper, field) => wrapper.find(`[data-response-field="${field}"] input[type="checkbox"]`);
async function fill(wrapper, field, value) { await entry(wrapper, field).setValue(value); await review(wrapper, field).setValue(true); }

test('real API reviewed missing and unmapped values apply atomically after a rejected response, preserve source evidence and refresh App checks and plan', async () => {
  const { wrapper, requests, plans, confirmed, responses } = await mounted(); const client = `pack-response-live-${Date.now()}`;
  await prepare(wrapper, client);
  const batchPath = `/api/batches/${confirmed[0].id}?client_id=${client}`, original = await get(batchPath);
  expect(plans).toHaveLength(1); expect(plans[0].plan.gaps.map(gap => [gap.key.field_id, gap.state])).toEqual([['attendance_days', 'missing'], ['leave_days', 'unmapped']]);
  expect(entry(wrapper, 'gross_wages').exists()).toBe(false);
  expect(wrapper.find('[aria-label="Missing input requests"]').text()).toContain('Read-only source references: synthetic-response-source.csv');
  await fill(wrapper, 'attendance_days', '20.500000'); await fill(wrapper, 'leave_days', 'NaN');
  expect(requests.filter(item => item.url.includes('/responses?'))).toHaveLength(0);
  await button(wrapper, 'Apply missing-data response').trigger('click');
  await until(() => { expect(responses).toHaveLength(1); expect(wrapper.find('.pack-error').exists()).toBe(true); });
  expect(responses[0].status).toBe(422); expect(await get(batchPath)).toEqual(original);
  expect(entry(wrapper, 'attendance_days').element.value).toBe('20.500000'); expect(review(wrapper, 'attendance_days').element.checked).toBe(true); expect(entry(wrapper, 'leave_days').element.value).toBe('NaN');
  await entry(wrapper, 'leave_days').setValue('0'); expect(review(wrapper, 'leave_days').element.checked).toBe(false); expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
  await review(wrapper, 'leave_days').setValue(true); await button(wrapper, 'Apply missing-data response').trigger('click');
  await until(() => { expect(responses).toHaveLength(2); expect(wrapper.text()).toContain('Applied 2 reviewed missing values'); });
  expect(responses[1].status).toBe(201); const saved = await get(batchPath);
  expect(saved.revision).toBe(original.revision + 1); expect(saved.validation_version).toBe(original.validation_version + 1);
  expect(saved.tables).toEqual(original.tables); expect(saved.canonical[0].exact_values.gross_wages).toBe('100.00'); expect(saved.canonical[0].attendance_days).toBe(20.5); expect(saved.canonical[0].leave_days).toBe(0);
  expect(saved.collection_responses).toHaveLength(1);
  expect(wrapper.text()).toContain(`Uses this run’s saved API state: revision ${saved.revision} · validation ${saved.validation_version}`);
  expect(wrapper.find('[aria-label="Pack input plan"]').text()).toContain('0 unresolved field requests'); expect(wrapper.find('[aria-label="Pack input plan"]').text()).toContain(responses[1].body.collection.plan.snapshot_id);
  expect(wrapper.findAll('.pack-obligation')).toHaveLength(4); expect(wrapper.text()).toContain('Total legally applicable denominator: unknown');
  expect(wrapper.findAll('.pack-response-entry')).toHaveLength(0); expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
  expect(wrapper.findAll('.finding code').map(item => item.text())).toEqual(saved.findings.map(item => item.code));
  expect(wrapper.find('.acknowledgement input').exists() && wrapper.find('.acknowledgement input').element.checked).toBe(false);
  const writes = requests.filter(item => item.url.includes('/responses?')); expect(writes).toHaveLength(2);
  expect(writes[1].body).toMatchObject({ expected_snapshot_id: plans[0].plan.snapshot_id, expected_revision: original.revision, expected_validation_version: original.validation_version, updates: [{ record_key: plans[0].plan.gaps[0].key.record_key, field_id: 'attendance_days', value: '20.500000' }, { record_key: plans[0].plan.gaps[1].key.record_key, field_id: 'leave_days', value: '0' }] });
  expect(requests.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});

test('real API stale response locks retained entries without retry or mutating the newer batch', async () => {
  const { wrapper, requests, confirmed, responses } = await mounted(); const client = `pack-response-stale-${Date.now()}`;
  await prepare(wrapper, client); await fill(wrapper, 'attendance_days', '20');
  const batchPath = `/api/batches/${confirmed[0].id}?client_id=${client}`;
  const changed = await fetchReal(`http://127.0.0.1:8080/api/batches/${confirmed[0].id}/validate?client_id=${client}`, { method: 'POST' }); expect(changed.ok).toBe(true);
  const newer = await get(batchPath);
  await button(wrapper, 'Apply missing-data response').trigger('click');
  await until(() => expect(wrapper.text()).toContain('The plan is stale. Downloads are blocked.'));
  expect(responses[0].status).toBe(409); expect(await get(batchPath)).toEqual(newer);
  expect(entry(wrapper, 'attendance_days').element.value).toBe('20'); expect(entry(wrapper, 'attendance_days').attributes('disabled')).toBeDefined();
  expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined(); expect(button(wrapper, 'Download blank input CSV').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Apply missing-data response').trigger('click'); await flushPromises();
  expect(requests.filter(item => item.url.includes('/responses?'))).toHaveLength(1); expect(requests.filter(item => item.url.includes('/collection/plan?'))).toHaveLength(1);
  expect(requests.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});
