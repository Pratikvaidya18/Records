import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, vi } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

// Integration tests use only generated synthetic CSV input. No output renderer is called.
const fetchReal = globalThis.fetch;
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const wrappers = [];
const until = async check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });
async function mountLive() {
  const requests = [], discovered = [], confirmed = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined });
    if (options.body instanceof FormData) {
      const boundary = 'WIDE_SYNTHETIC_BOUNDARY'; let body = '';
      for (const [key, value] of options.body.entries()) {
        body += `--${boundary}\r\nContent-Disposition: form-data; name="${key}"`;
        if (value instanceof File) {
          const content = await new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsText(value); });
          body += `; filename="${value.name}"\r\nContent-Type: text/csv\r\n\r\n${content}\r\n`;
        } else body += `\r\n\r\n${value}\r\n`;
      }
      options = { ...options, body: `${body}--${boundary}--\r\n`, headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
    }
    const result = await fetchReal(`http://127.0.0.1:8080${url}`, options);
    if (result.ok && url.includes('/intakes/discover')) discovered.push(await result.clone().json());
    if (result.ok && url.includes('/confirm?')) confirmed.push(await result.clone().json());
    return result;
  }));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } }); wrappers.push(wrapper);
  await until(() => { expect(wrapper.text()).toContain('Local API connected'); expect(wrapper.text()).toContain('Recent work'); expect(button(wrapper, 'Refresh').attributes('disabled')).toBeUndefined(); });
  return { wrapper, requests, discovered, confirmed };
}
async function upload(wrapper, count, templateOnly = false, invalidIdentity = false) {
  const headers = Array.from({ length: count }, (_, index) => index === 0 ? 'Employee ID' : index === 1 ? 'Establishment' : index === count - 1 ? 'Tail source field' : `Synthetic source ${index + 1}`);
  const values = headers.map((_, index) => index === 0 ? invalidIdentity ? '' : '0000000000000126' : index === 1 ? 'Synthetic Site' : index === count - 1 ? '0000000000000999' : `Raw ${index + 1}`);
  const csv = `${headers.join(',')}\n${templateOnly ? '' : values.join(',') + '\n'}`;
  await button(wrapper, 'New run').trigger('click');
  await wrapper.find('input[placeholder="Client ID"]').setValue(`wide-live-${count}-${templateOnly}-${invalidIdentity}-${Date.now()}`);
  await wrapper.find('input[type="month"]').setValue('2026-10');
  await button(wrapper, 'Continue to source').trigger('click');
  const input = wrapper.find('input[type="file"]');
  Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([csv], `synthetic-${count}.csv`, { type: 'text/csv' })] });
  await input.trigger('change'); await button(wrapper, 'Inspect and map').trigger('click');
  await until(() => { if (wrapper.find('.error').exists()) throw Error(wrapper.find('.error').text()); expect(wrapper.find('[aria-label="Source boundary review"]').exists()).toBe(true); });
}

for (const [count, invalidIdentity] of [[126, false], [118, true]]) test(`real API ${count}-column input retains raw tail cells and reviewed blanks without bypassing data checks`, async () => {
  const { wrapper, requests, discovered, confirmed } = await mountLive();
  await upload(wrapper, count, false, invalidIdentity);
  expect(discovered[0].limits.max_columns).toBe(512);
  const sheet = discovered[0].sources[0].discovery.sheets[0];
  expect(sheet.column_count).toBe(count); expect(sheet.source_kind).toBe('csv');
  expect(sheet.rows[1][count - 1]).toBe('0000000000000999');
  expect(sheet.raw_cells[`2:${count}`].lexical_value).toBe('0000000000000999');
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeUndefined();
  for (let offset = 20; offset < count; offset += 20) await button(wrapper, 'Next columns').trigger('click');
  expect(wrapper.findAll(`[data-source-column="${count}"]`)[1].text()).toContain('0000000000000999');
  await button(wrapper, 'Continue to field mapping').trigger('click');
  await until(() => expect(wrapper.text()).toContain('Review source mappings'));
  const table = confirmed[0].tables[0]; expect(table.headers).toHaveLength(count);
  expect(table.source_columns.at(-1)).toMatchObject({ key: `column_${count}`, column: count, label: 'Tail source field' });
  expect(wrapper.text()).toContain('28 canonical fields');
  await wrapper.find('select[aria-label="Map Employee ID (A)"]').setValue('employee_id');
  await wrapper.find('select[aria-label="Map Establishment (B)"]').setValue('establishment');
  await wrapper.find('.grain select').setValue('monthly');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  expect(wrapper.findAll('.unmapped-review-list li')).toHaveLength(count - 2);
  await button(wrapper, 'keep remaining unassigned columns unmapped').trigger('click');
  await button(wrapper, 'Save mapping').trigger('click');
  await until(() => expect(wrapper.text()).toContain('UNMAPPED_COLUMN'));
  const b = confirmed[0]; const stored = await (await fetchReal(`http://127.0.0.1:8080/api/batches/${b.id}?client_id=${encodeURIComponent(b.client_id)}`)).json();
  expect(Object.keys(stored.tables[0].mappings)).toHaveLength(count);
  expect(stored.tables[0].mappings[`column_${count}`]).toBe('');
  expect(stored.tables[0].rows[0].values[`column_${count}`]).toBe('0000000000000999');
  expect(stored.tables[0].raw_cells[`2:${count}`]).toMatchObject({ lexical_value: '0000000000000999', cell_type: 'csv_text', presence: 'value' });
  expect(stored.findings.filter(item => item.code === 'UNMAPPED_COLUMN')).toHaveLength(count - 2);
  if (invalidIdentity) {
    expect(stored.findings.some(item => item.code === 'MISSING_IDENTITY' && item.blocking)).toBe(true);
    expect(button(wrapper, 'Prepare preview').attributes('disabled')).toBeDefined();
  } else {
    expect(stored.canonical[0].employee_id).toBe('0000000000000126');
    expect(stored.findings.some(item => item.code === 'MISSING_PAYROLL' && item.blocking)).toBe(true);
    expect(button(wrapper, 'Prepare preview').attributes('disabled')).toBeDefined();
  }
  expect(requests.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});

for (const count of [118, 126, 331]) test(`real API ${count}-column header library remains explicit schema-only review without mandatory data-entry or grain`, async () => {
  const { wrapper, requests, confirmed } = await mountLive();
  await upload(wrapper, count, true);
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Use row 1').trigger('click');
  await wrapper.find('input[aria-label="CSV table 1 header-only template"]').setValue(true);
  await button(wrapper, 'Continue to field mapping').trigger('click');
  await until(() => expect(wrapper.text()).toContain('Header-only template · 0 data records'));
  const b = confirmed[0]; expect(b.status).toBe('template_review_required'); expect(b.tables[0].headers).toHaveLength(count); expect(b.tables[0].rows).toHaveLength(0); expect(b.tables[0].template_only).toBe(true);
  expect(wrapper.find('.grain select').exists()).toBe(false); expect(wrapper.find('.unmapped-review').exists()).toBe(false);
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  expect(wrapper.text()).toContain('not a mandatory client form');
  expect(requests.filter(item => item.method === 'PUT')).toHaveLength(0);
  // A direct validation attempt independently remains blocked by the server.
  const result = await fetchReal(`http://127.0.0.1:8080/api/batches/${b.id}/validate?client_id=${encodeURIComponent(b.client_id)}`, { method: 'POST' });
  const checked = await result.json(); expect(checked.findings.some(item => item.code === 'TEMPLATE_NO_DATA' && item.blocking)).toBe(true); expect(checked.canonical).toHaveLength(0);
  expect(requests.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});
