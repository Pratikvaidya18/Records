import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, vi } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

// Synthetic data only. Every catalog, plan, mapping and CSV comes from the real
// disposable API. Only browser file saving and jsdom multipart transport adaptors
// are replaced. No output generator or renderer is invoked.
const fetchReal = globalThis.fetch;
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const wrappers = [];
const until = async check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });
const get = async path => { const response = await fetchReal(`http://127.0.0.1:8080${path}`); expect(response.ok).toBe(true); return response.json(); };
async function mounted() {
  const requests = [], plans = [], confirmed = [], downloads = [];
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
  const CurrentURL = globalThis.URL;
  vi.stubGlobal('URL', class extends CurrentURL { static createObjectURL(blob) { downloads.push(blob); return 'blob:synthetic-download'; } static revokeObjectURL() {} });
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined });
    if (options.body instanceof FormData) {
      const boundary = 'PACK_INPUT_SYNTHETIC_BOUNDARY'; let body = '';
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
    return response;
  }));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } }); wrappers.push(wrapper);
  await until(() => { expect(wrapper.text()).toContain('Local API connected'); expect(button(wrapper, 'Refresh').attributes('disabled')).toBeUndefined(); });
  return { wrapper, requests, plans, confirmed, downloads };
}
async function start(wrapper, client) { await button(wrapper, 'New run').trigger('click'); await wrapper.find('input[placeholder="Client ID"]').setValue(client); await wrapper.find('input[type="month"]').setValue('2026-09'); await button(wrapper, 'Continue to source').trigger('click'); }
async function choose(wrapper, names) { await button(wrapper, 'Choose pack inputs').trigger('click'); await until(() => expect(wrapper.find('input[aria-label="Select Synthetic payroll inputs"]').exists()).toBe(true)); for (const name of names) await wrapper.find(`input[aria-label="Select ${name}"]`).setValue(true); }
async function upload(wrapper, csv, schemaOnly = false) {
  const input = wrapper.find('input[type="file"]'); Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([csv], 'synthetic-pack-source.csv', { type: 'text/csv' })] }); await input.trigger('change'); await button(wrapper, 'Inspect and map').trigger('click');
  await until(() => expect(wrapper.find('[aria-label="Source boundary review"]').exists()).toBe(true));
  if (schemaOnly) { await button(wrapper, 'Use row 1').trigger('click'); await wrapper.find('input[aria-label="CSV table 1 header-only template"]').setValue(true); }
  await button(wrapper, 'Continue to field mapping').trigger('click'); await until(() => expect(wrapper.text()).toContain('Review source mappings'));
}
async function build(wrapper, count, plans) { await button(wrapper, 'Review missing inputs for saved run').trigger('click'); await until(() => { if (wrapper.find('.pack-error').exists()) throw Error(wrapper.find('.pack-error').text()); expect(plans).toHaveLength(count); expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(true); }); }

test('real API multi-pack blank download connects to saved-source missing-only review without overwriting confirmed values or hiding unpaid obligations', async () => {
  const { wrapper, requests, plans, confirmed, downloads } = await mounted(); const client = `pack-live-${Date.now()}`;
  await start(wrapper, client); await choose(wrapper, ['Synthetic payroll inputs', 'Synthetic attendance inputs']);
  await button(wrapper, 'Build blank input list').trigger('click'); await until(() => expect(plans).toHaveLength(1));
  expect(plans[0].plan.template_columns).toHaveLength(8); expect(plans[0].plan.summary.applicable_total).toBeNull(); expect(plans[0].plan.registers).toHaveLength(4);
  await button(wrapper, 'Download blank input CSV').trigger('click'); await until(() => expect(downloads).toHaveLength(1));
  const template = (await downloads[0].text()).trim().split(/\r?\n/); expect(template).toHaveLength(1); const columns = template[0].split(','); expect(columns).toHaveLength(8); expect(new Set(columns).size).toBe(8); expect(columns).toEqual(expect.arrayContaining(['employee_id', 'establishment', 'period', 'employee_name', 'gross_wages', 'currency', 'money_scale', 'attendance_days'])); expect(columns).not.toContain('leave_days');
  await upload(wrapper, 'Employee ID,Employee Name,Establishment,Period,Gross Wages,Currency,Money Scale\nE001,Synthetic Employee,Synthetic Site,2026-09,100.00,INR,2\n');
  expect(wrapper.findAll('.pack-choices input:checked')).toHaveLength(2); expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false);
  // A source header and unapproved mapping are not confirmed row values.
  await build(wrapper, 2, plans); expect(plans[1].plan.preserve_confirmed || []).toHaveLength(0); expect(plans[1].plan.summary.data_ready_applicable).toBe(0);
  for (const [label, key] of [['Employee ID (A)', 'employee_id'], ['Employee Name (B)', 'employee_name'], ['Establishment (C)', 'establishment'], ['Period (D)', 'period'], ['Gross Wages (E)', 'gross_wages'], ['Currency (F)', 'currency'], ['Money Scale (G)', 'money_scale']]) await wrapper.find(`select[aria-label="Map ${label}"]`).setValue(key);
  await wrapper.find('.grain select').setValue('monthly'); await button(wrapper, 'Save mapping').trigger('click');
  await until(() => expect(wrapper.text()).toContain('Your data checks are ready'));
  const batch = await get(`/api/batches/${confirmed[0].id}?client_id=${client}`); expect(batch.canonical[0].exact_values.gross_wages).toBe('100.00');
  await build(wrapper, 3, plans); const plan = plans[2].plan;
  expect(plan.gaps.map(gap => gap.key.field_id)).toEqual(['attendance_days']); expect(plan.preserve_confirmed.map(key => key.field_id)).toEqual(expect.arrayContaining(['gross_wages', 'employee_id', 'currency']));
  expect(plan.summary.applicable_total).toBeNull(); expect(plan.summary.applicable_outside_selection).toBe(1); expect(plan.summary.applicable_not_purchased).toBe(3);
  expect(wrapper.findAll('.pack-obligation')).toHaveLength(4); expect(wrapper.find('[data-register-id="synthetic-leave-register"]').text()).toContain('Not selected'); expect(wrapper.find('[data-register-id="synthetic-leave-register"]').text()).toContain('Not purchased'); expect(wrapper.text()).toContain('Total legally applicable denominator: unknown');
  expect(wrapper.find('[aria-label="Missing input requests"]').text()).toContain('Read-only source references: synthetic-pack-source.csv'); expect(wrapper.find('[aria-label="Missing input requests"]').text()).toContain('row 2'); expect(button(wrapper, 'Apply missing-data response').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Download missing-only requests CSV').trigger('click'); await until(() => expect(downloads).toHaveLength(2)); const missingCSV = await downloads[1].text();
  expect(missingCSV).toContain('requested_value'); expect(missingCSV).toContain('attendance_days'); expect(missingCSV).not.toContain('100.00'); expect(missingCSV).not.toContain('Synthetic Employee'); expect(missingCSV).not.toContain(',gross_wages,'); expect(missingCSV.trim().split(/\r?\n/)).toHaveLength(2);
  expect(await get(`/api/batches/${batch.id}?client_id=${client}`)).toEqual(batch);
  const downloadBody = requests.find(item => item.url.includes('/collection/missing.csv')).body; expect(downloadBody).toMatchObject({ expected_snapshot_id: plan.snapshot_id, expected_revision: batch.revision, expected_validation_version: batch.validation_version });
  expect(requests.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});

test('real API header-only pack planning remains unknown and stale batch download is refused without a retry', async () => {
  const { wrapper, requests, plans, confirmed, downloads } = await mounted(); const client = `pack-schema-live-${Date.now()}`;
  await start(wrapper, client); await choose(wrapper, ['Synthetic combined inputs', 'Synthetic applicability-unknown example']);
  await upload(wrapper, 'Employee ID,Establishment,Gross Wages\n', true); await build(wrapper, 1, plans);
  expect(plans[0].plan.summary.data_ready_applicable).toBe(0); expect(plans[0].plan.summary.applicable_total).toBeNull(); expect(plans[0].plan.decisions.length).toBeGreaterThan(0); expect(plans[0].plan.preserve_confirmed || []).toHaveLength(0); expect(wrapper.text()).toContain('Header-only template · 0 data records');
  // A separate legitimate validation action changes the server snapshot while the
  // mounted planner still holds its older reviewed revision.
  const original = confirmed[0]; const changed = await fetchReal(`http://127.0.0.1:8080/api/batches/${original.id}/validate?client_id=${client}`, { method: 'POST' }); expect(changed.ok).toBe(true);
  await button(wrapper, 'Download blank input CSV').trigger('click'); await until(() => expect(wrapper.text()).toContain('The plan is stale. Downloads are blocked.'));
  expect(wrapper.find('[aria-label="Pack input plan"]').exists()).toBe(false); expect(downloads).toHaveLength(0); expect(requests.filter(item => item.url.includes('/collection/template.csv'))).toHaveLength(1); expect(requests.filter(item => item.url.includes('/collection/plan?'))).toHaveLength(1);
  expect(button(wrapper, 'Review missing inputs').attributes('disabled')).toBeDefined(); expect(requests.some(item => item.url.includes('/outputs') || item.url.includes('/preview?'))).toBe(false);
});
