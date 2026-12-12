import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, vi } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

const fetchReal = globalThis.fetch;
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const wrappers = [];
const until = async check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });
async function mountLive() {
  const writes = [], confirmed = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    if (options.method) writes.push({ url, method: options.method, body: typeof options.body === 'string' ? JSON.parse(options.body) : null });
    if (options.body instanceof FormData) {
      const boundary = 'NAMED_SYNTHETIC_BOUNDARY'; let body = '';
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
    if (result.ok && url.includes('/confirm?')) confirmed.push(await result.clone().json());
    return result;
  }));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } }); wrappers.push(wrapper);
  await until(() => { expect(wrapper.text()).toContain('Local API connected'); expect(button(wrapper, 'Refresh').attributes('disabled')).toBeUndefined(); });
  return { wrapper, writes, confirmed };
}
async function upload(wrapper, client, csv, schema = false) {
  if (!button(wrapper, 'New run')) { await button(wrapper, 'Back to workspace').trigger('click'); await until(() => { expect(button(wrapper, 'Refresh').attributes('disabled')).toBeUndefined(); expect(wrapper.text()).toContain('Recent work'); }); }
  await button(wrapper, 'New run').trigger('click'); await wrapper.find('input[placeholder="Client ID"]').setValue(client); await wrapper.find('input[type="month"]').setValue('2026-10'); await button(wrapper, 'Continue to source').trigger('click');
  const input = wrapper.find('input[type="file"]'); Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([csv], 'synthetic-named.csv', { type: 'text/csv' })] }); await input.trigger('change'); await button(wrapper, 'Inspect and map').trigger('click');
  await until(() => expect(wrapper.find('[aria-label="Source boundary review"]').exists()).toBe(true));
  if (schema) { await button(wrapper, 'Use row 1').trigger('click'); await wrapper.find('input[aria-label="CSV table 1 header-only template"]').setValue(true); }
  await button(wrapper, 'Continue to field mapping').trigger('click'); await until(() => expect(wrapper.text()).toContain('Review source mappings'));
}
async function mapSource(wrapper) {
  await wrapper.find('select[aria-label="Map Employee ID (A)"]').setValue('employee_id'); await wrapper.find('select[aria-label="Map Establishment (B)"]').setValue('establishment'); await button(wrapper, 'keep remaining unassigned columns unmapped').trigger('click');
  if (wrapper.find('.grain select').exists()) await wrapper.find('.grain select').setValue('monthly');
}
const get = async path => (await fetchReal(`http://127.0.0.1:8080${path}`)).json();
async function browse(wrapper, id) {
  await button(wrapper, 'Browse named templates').trigger('click'); await until(() => expect(wrapper.find('select[aria-label="Choose a named template"]').exists()).toBe(true));
  expect(wrapper.find('select[aria-label="Choose a named template"]').element.value).toBe(''); await wrapper.find('select[aria-label="Choose a named template"]').setValue(id);
}
async function compare(wrapper) { await button(wrapper, 'Compare template with this source').trigger('click'); await until(() => expect(wrapper.find('[aria-label="Template format comparison"]').exists()).toBe(true)); }

test('real API named-template create, explicit use, changed-format update, history and restore preserve identity and unmapped evidence', async () => {
  const { wrapper, writes, confirmed } = await mountLive(); const client = `named-live-${Date.now()}`;
  await upload(wrapper, client, 'Employee ID,Establishment,Review note\n00001,Synthetic Site,Synthetic Person\n'); await mapSource(wrapper);
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('save_as_new'); await wrapper.find('input[aria-label="Template display name"]').setValue('Synthetic team mapping');
  await button(wrapper, 'Save mapping').trigger('click'); await until(() => expect(wrapper.text()).toContain('MISSING_PAYROLL'));
  const list = await get(`/api/mapping-templates?client_id=${client}`); expect(list.templates).toHaveLength(1); const original = list.templates[0];
  expect(original).toMatchObject({ version: 1, display_name: 'Synthetic team mapping', client_id: client, grain: 'monthly' }); expect(original.bindings.find(item => item.label === 'Review note').target).toBe('');
  expect(original.rows).toBeUndefined(); expect(original.raw_cells).toBeUndefined();
  await upload(wrapper, client, 'Review note,Establishment,Employee ID\nSynthetic Person,Synthetic Site,00001\n');
  await browse(wrapper, original.id); await compare(wrapper); expect(wrapper.text()).toContain('Compatible source structure');
  const beforeUse = writes.length; await button(wrapper, 'Use without changing template').trigger('click'); expect(writes).toHaveLength(beforeUse);
  expect(wrapper.find('select[aria-label="Map Employee ID (C)"]').element.value).toBe('employee_id');
  await wrapper.find('select[aria-label="Map Review note (A)"]').setValue('employee_name'); await button(wrapper, 'Save mapping').trigger('click'); await until(() => expect(wrapper.text()).toContain('MISSING_PAYROLL'));
  const unchanged = await get(`/api/mapping-templates/${original.id}?client_id=${client}`); expect(unchanged.versions).toHaveLength(1); expect(unchanged.versions[0].bindings.find(item => item.label === 'Review note').target).toBe('');
  const reused = await get(`/api/batches/${confirmed[1].id}?client_id=${client}`); expect(reused.tables[0].template_origin).toEqual({ id: original.id, version: 1 }); expect(reused.tables[0].mappings.column_1).toBe('employee_name');
  await upload(wrapper, client, 'Employee ID,Establishment,Review note,Extra source\n00001,Synthetic Site,Note,Raw retained\n'); await mapSource(wrapper); await browse(wrapper, original.id); await compare(wrapper);
  expect(button(wrapper, 'Use without changing template').attributes('disabled')).toBeDefined(); expect(wrapper.text()).toContain('New source headers: Extra source');
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('update_existing'); await wrapper.find('input[aria-label="Template display name"]').setValue('Synthetic team mapping revised'); expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="Confirm changed template format"]').setValue(true); await button(wrapper, 'Save mapping').trigger('click'); await until(() => expect(wrapper.text()).toContain('MISSING_PAYROLL'));
  const updated = await get(`/api/mapping-templates/${original.id}?client_id=${client}`); expect(updated.versions).toHaveLength(2); expect(updated.versions[0]).toEqual(original); expect(updated.versions[1]).toMatchObject({ id: original.id, version: 2, parent_version: 1, display_name: 'Synthetic team mapping revised' }); expect(updated.versions[1].bindings).toHaveLength(4);
  await button(wrapper, 'Review mappings').trigger('click'); await browse(wrapper, original.id); await button(wrapper, 'View template history').trigger('click'); await until(() => expect(wrapper.find('.template-history').exists()).toBe(true));
  await wrapper.find('select[aria-label="Earlier template version"]').setValue('1'); await button(wrapper, 'Restore version 1').trigger('click'); await until(() => expect(wrapper.text()).toContain('Restored as version 3'));
  const restored = await get(`/api/mapping-templates/${original.id}?client_id=${client}`); expect(restored.versions).toHaveLength(3); expect(restored.versions[2]).toMatchObject({ id: original.id, version: 3, parent_version: 2, restored_from_version: 1, display_name: 'Synthetic team mapping' }); expect(restored.versions[2].bindings).toEqual(original.bindings);
  const batchAfterRestore = await get(`/api/batches/${confirmed[2].id}?client_id=${client}`); expect(batchAfterRestore.tables[0].headers).toHaveLength(4); expect(batchAfterRestore.tables[0].mappings.column_4).toBe('');
  const other = await get(`/api/mapping-templates?client_id=${client}-other`); expect(other.templates).toEqual([]);
  const mappingWrites = writes.filter(item => item.method === 'PUT'); expect(mappingWrites).toHaveLength(3); expect(mappingWrites.every(item => item.body.save_profile === false)).toBe(true); expect(mappingWrites[2].body.tables[0].template_action).toMatchObject({ mode: 'update_existing', template_id: original.id, expected_template_version: 1, review_changed_format: true });
  expect(writes.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});

test('real API optional 331-column schema-template save keeps the batch unapproved and grain undeclared', async () => {
  const { wrapper, writes, confirmed } = await mountLive(); const client = `schema-live-${Date.now()}`;
  const headers = Array.from({ length: 331 }, (_, index) => index === 0 ? 'Employee ID' : index === 1 ? 'Establishment' : `Synthetic reference ${index + 1}`);
  await upload(wrapper, client, headers.join(',') + '\n', true);
  expect(wrapper.find('.grain select').exists()).toBe(false); expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Prepare a reusable schema template').trigger('click'); await mapSource(wrapper);
  expect(wrapper.text()).toContain('2 mapped · 329 unmapped · 0 awaiting a choice');
  await wrapper.find('select[aria-label="Named template save choice"]').setValue('save_as_new'); await wrapper.find('input[aria-label="Template display name"]').setValue('Optional synthetic reference library');
  await button(wrapper, 'Save reviewed schema template only').trigger('click'); await until(() => expect(wrapper.text()).toContain('no processing mapping or data run was approved'));
  const templates = (await get(`/api/mapping-templates?client_id=${client}`)).templates; expect(templates).toHaveLength(1); expect(templates[0]).toMatchObject({ schema_only: true, grain: '', version: 1 }); expect(templates[0].bindings).toHaveLength(331);
  expect(templates[0].bindings.filter(item => item.target === '')).toHaveLength(329);
  const stored = await get(`/api/batches/${confirmed[0].id}?client_id=${client}`); expect(stored.revision).toBe(confirmed[0].revision); expect(stored.tables[0].approved).toBe(false); expect(stored.tables[0].rows).toHaveLength(0); expect(stored.tables[0].grain).toBe(''); expect(stored.status).toBe('template_review_required');
  expect(writes.filter(item => item.method === 'PUT')).toHaveLength(0); expect(writes.filter(item => item.url.includes('/mapping-templates/from-source'))).toHaveLength(1); expect(writes.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});
