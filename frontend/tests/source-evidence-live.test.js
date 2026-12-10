import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, vi } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

// Real disposable synthetic-only API with the operator-configured evidence bridge.
// No browser, source client file, canonical admission or renderer is exercised.
const fetchReal = globalThis.fetch;
const fixture = readFileSync('tests/fixtures/synthetic-review-only.xls');
const fixtureHash = '02f70ed1326bad2a813a0d7c972ef3f56a25449ba4590108278989c9158d2dd0';
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const until = async check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 15000, interval: 25 });
let wrapper;
afterEach(() => { wrapper?.unmount(); wrapper = null; vi.unstubAllGlobals(); });
async function get(path) { const response = await fetchReal(`http://127.0.0.1:8080${path}`); expect(response.ok).toBe(true); return response.json(); }

test('real mounted workspace retains synthetic XLS evidence, pages physical cells and saves only hash-bound quarantined descriptors with stale recovery', async () => {
  expect(createHash('sha256').update(fixture).digest('hex')).toBe(fixtureHash);
  const client = `evidence-ui-${Date.now()}`, calls = [], selections = [];
  let staleNextSave = false;
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    calls.push({ url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined });
    if (options.body instanceof FormData) {
      const parts = [], boundary = 'SYNTHETIC_EVIDENCE_UI_BOUNDARY';
      for (const [key, file] of options.body.entries()) {
        const content = await new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsArrayBuffer(file); });
        parts.push(Buffer.from(`--${boundary}\r\nContent-Disposition: form-data; name="${key}"; filename="synthetic-review-only.xls"\r\nContent-Type: application/vnd.ms-excel\r\n\r\n`), Buffer.from(content), Buffer.from('\r\n'));
      }
      parts.push(Buffer.from(`--${boundary}--\r\n`));
      options = { ...options, body: Buffer.concat(parts), headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
    }
    if (url.includes('/selections?') && options.method === 'POST' && staleNextSave) { staleNextSave = false; options = { ...options, body: JSON.stringify({ ...JSON.parse(options.body), expected_manifest_sha256: '0'.repeat(64) }) }; }
    const response = await fetchReal(`http://127.0.0.1:8080${url}`, options);
    if (url.includes('/selections?') && options.method === 'POST') selections.push({ status: response.status, body: await response.clone().json() });
    return response;
  }));
  wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } });
  await until(() => { expect(wrapper.text()).toContain('Local API connected'); expect(button(wrapper, 'Refresh').attributes('disabled')).toBeUndefined(); });
  await button(wrapper, 'New run').trigger('click'); await wrapper.find('input[placeholder="Client ID"]').setValue(client); await wrapper.find('input[type="month"]').setValue('2026-09'); await button(wrapper, 'Continue to source').trigger('click');
  const panel = wrapper.find('[aria-label="Quarantined evidence review"]'); expect(panel.exists()).toBe(true);
  const before = await get(`/api/batches?client_id=${client}`);
  await button(panel, 'Open quarantined').trigger('click'); await until(() => expect(panel.find('input[type=file]').exists()).toBe(true));
  const input = panel.find('input[type=file]'); Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([fixture], 'synthetic-review-only.xls', { type: 'application/vnd.ms-excel' })] }); await input.trigger('change');
  await panel.find('[aria-label="Synthetic evidence only"]').setValue(true); await button(panel, 'Upload synthetic').trigger('click');
  await until(() => { if (panel.find('[role=alert]').exists()) throw Error(panel.find('[role=alert]').text()); expect(panel.find('[aria-label="Whole-source accounting"]').exists()).toBe(true); expect(panel.attributes('aria-busy')).toBe('false'); });
  expect(panel.text()).toContain('1,001 explicit cells · 1 sheets'); expect(panel.text()).toContain(fixtureHash); expect(panel.text()).toContain('44 formula cells');
  await panel.find('[aria-label="Evidence preview sheet"]').setValue('1'); await until(() => expect(panel.findAll('.evidence-cell')).toHaveLength(25));
  expect(panel.find('.evidence-cell').text()).toContain('A1 · row 1, column 1'); expect(panel.find('.evidence-cell').text()).toContain('Formula cache evidence (untrusted)'); expect(panel.find('.evidence-cell').text()).toContain('Cache trust: untrusted · Freshness: unknown');
  await button(panel, 'Next cells').trigger('click'); await until(() => expect(panel.text()).toContain('Cell ordinals 26–50 of 1,001')); expect(calls.at(-1).url).toContain('offset=25&limit=25');
  await panel.find('[aria-label="Evidence domain"]').setValue('earnings'); await panel.find('[aria-label="Evidence record grain"]').setValue('monthly'); await panel.find('[aria-label="Evidence selected sheet"]').setValue('1');
  for (const [label, value] of [['first row', 1], ['last row', 2], ['first column', 1], ['last column', 10]]) await panel.find(`[aria-label="Evidence ${label}"]`).setValue(value);
  await panel.find('[aria-label="Evidence selection purpose"]').setValue('Synthetic earnings range for quarantine review'); await panel.find('[aria-label="Evidence map column 1"]').setValue('employee_id'); await button(panel, 'Retain all undecided').trigger('click'); await panel.find('[aria-label="Acknowledge quarantined mapping draft"]').setValue(true);
  await button(panel, 'Save mapping draft').trigger('click'); await until(() => expect(panel.find('[aria-label="Saved quarantine selection receipt"]').exists()).toBe(true));
  expect(selections).toHaveLength(1); expect(selections[0].status).toBe(201);
  const selected = selections[0].body; expect(selected.accepted).toBe(false); expect(selected.status).toBe('quarantined_mapping_draft'); expect(selected.receipt.selected_explicit_cells).toBe(20); expect(selected.receipt.cumulative_source_selected_cells).toBe(20); expect(selected.receipt.source_total_explicit_cells).toBe(1001); expect(selected.receipt.required_review_gates).toContain('explicit_cache_use_approval');
  expect(panel.text()).toContain('Selected explicit cells: 20'); expect(panel.text()).toContain('Entire source: 1,001 explicit cells'); expect(await get(`/api/batches?client_id=${client}`)).toEqual(before);
  await button(panel, 'Save mapping draft').trigger('click'); await until(() => expect(selections).toHaveLength(2)); expect(selections[1].status).toBe(200); expect(selections[1].body).toEqual(selected);
  await panel.find('[aria-label="Evidence selection purpose"]').setValue('Same synthetic scope with a revised review purpose'); await panel.find('[aria-label="Acknowledge quarantined mapping draft"]').setValue(true); staleNextSave = true;
  await button(panel, 'Save mapping draft').trigger('click'); await until(() => expect(panel.text()).toContain('evidence review is locked')); expect(selections).toHaveLength(3); expect(selections[2].status).toBe(409);
  await button(panel, 'Refresh source and reset').trigger('click'); await until(() => { expect(panel.text()).toContain('Saved review-only selections (1)'); expect(panel.attributes('aria-busy')).toBe('false'); });
  expect(panel.find('[aria-label="Evidence domain"]').element.value).toBe(''); expect(await get(`/api/batches?client_id=${client}`)).toEqual(before);
  const sourceWrites = calls.filter(call => call.method === 'POST'); expect(sourceWrites.every(call => call.url.startsWith('/api/source-evidence'))).toBe(true);
  expect(calls.some(call => /\/intakes|\/outputs|\/preview|\/collection\/responses/.test(call.url))).toBe(false);
}, 30000);
