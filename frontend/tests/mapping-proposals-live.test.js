import { mount, flushPromises } from '@vue/test-utils';
import { expect, vi, afterEach } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

const fetchReal = globalThis.fetch;
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const field = (wrapper, label) => wrapper.find(`select[aria-label="Map ${label}"]`);
const wrappers = [];
async function until(check) {
  await vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 });
}
async function workspaceReady(wrapper) {
  await until(() => {
    expect(wrapper.text()).toContain('Local API connected');
    expect(wrapper.text()).toContain('Recent work');
    expect(button(wrapper, 'Refresh').attributes('disabled')).toBeUndefined();
  });
}
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });

test('real guided proposals require explicit draft use and save; next-month client profile preserves its blank choice', async () => {
  const requests = [];
  const confirmed = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined });
    // Transfer jsdom's explicitly synthetic files to the real development API.
    if (options.body instanceof FormData) {
      const boundary = 'PROPOSAL_LIVE_BOUNDARY';
      let body = '';
      for (const [key, value] of options.body.entries()) {
        body += `--${boundary}\r\nContent-Disposition: form-data; name="${key}"`;
        if (value instanceof File) {
          const content = await new Promise((resolve, reject) => {
            const reader = new FileReader();
            reader.onload = () => resolve(reader.result);
            reader.onerror = reject;
            reader.readAsText(value);
          });
          body += `; filename="${value.name}"\r\nContent-Type: ${value.type}\r\n\r\n${content}\r\n`;
        } else body += `\r\n\r\n${value}\r\n`;
      }
      options = { ...options, body: `${body}--${boundary}--\r\n`, headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
    }
    const result = await fetchReal(`http://127.0.0.1:8080${url}`, options);
    if (url.includes('/confirm') && result.ok) confirmed.push(await result.clone().json());
    return result;
  }));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } });
  wrappers.push(wrapper);
  await workspaceReady(wrapper);
  const client = `proposal-live-${Date.now()}`;
  const mappingWrites = () => requests.filter(request => request.method === 'PUT' && request.url.includes('/mapping?'));
  const mutations = () => requests.filter(request => request.method !== 'GET');
  async function uploadSource(period, filename, csv) {
    await button(wrapper, 'New run').trigger('click');
    await wrapper.find('input[placeholder="Client ID"]').setValue(client);
    await wrapper.find('input[type="month"]').setValue(period);
    await button(wrapper, 'Continue to source').trigger('click');
    const input = wrapper.find('input[type="file"]');
    Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([csv], filename, { type: 'text/csv' })] });
    await input.trigger('change');
    await button(wrapper, 'Inspect and map').trigger('click');
    await until(() => {
      expect(wrapper.text()).toContain('One possible table');
      expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeUndefined();
    });
    await button(wrapper, 'Continue to field mapping').trigger('click');
    await until(() => expect(wrapper.text()).toContain('Review source mappings'));
  }
  // These fixtures declare INR and its scale on the monetary source itself.
  await uploadSource('2026-09', 'proposal-september.csv', 'Employee Code,Employee Name,Establishment,Period,Gross Wages,Currency,Money Scale\nE001,Synthetic Employee,Synthetic Site,2026-09,100.00,INR,2\n');
  const first = confirmed[0];
  const source = first.tables[0];
  expect(source.mappings).toEqual({});
  expect(source.grain).toBe('');
  expect(source.approved).toBe(false);
  expect(source.mapping_proposals).toHaveLength(7);
  expect(source.mapping_proposals.every(item => item.review_required && item.schema_version === 'canonical-schema-v1' && item.source_selection_fingerprint === source.source_selection_fingerprint)).toBe(true);
  expect(source.mapping_proposals.find(item => item.label === 'Employee Code')).toMatchObject({ status: 'suggested', origin: 'global_alias', target: 'employee_id' });
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(mappingWrites()).toHaveLength(0);
  const beforeUse = mutations().length;
  await button(wrapper, 'Use suggested fields').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('employee_id');
  expect(field(wrapper, 'Currency (F)').element.value).toBe('currency');
  expect(field(wrapper, 'Money Scale (G)').element.value).toBe('money_scale');
  expect(wrapper.find('.grain select').element.value).toBe('');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  expect(mutations()).toHaveLength(beforeUse);
  const beforeSave = await (await fetchReal(`http://127.0.0.1:8080/api/batches/${first.id}?client_id=${client}`)).json();
  expect(beforeSave.tables[0].mappings).toEqual({});
  expect(beforeSave.tables[0].approved).toBe(false);
  await field(wrapper, 'Employee Name (B)').setValue('');
  await wrapper.find('.grain select').setValue('monthly');
  await button(wrapper, 'Save mapping').trigger('click');
  await until(() => expect(wrapper.text()).toContain('Your data checks are ready'));
  expect(wrapper.text()).not.toContain('CURRENCY_COVERAGE_UNKNOWN');
  expect(mappingWrites()).toHaveLength(1);
  expect(mappingWrites()[0].body).toMatchObject({ expected_revision: first.revision, tables: [{ mappings: { column_2: '' }, grain: 'monthly' }] });
  const saved = await (await fetchReal(`http://127.0.0.1:8080/api/batches/${first.id}?client_id=${client}`)).json();
  expect(saved.tables[0].approved).toBe(true);
  expect(saved.tables[0].saved_profile).toBeDefined();
  expect(saved.findings.some(finding => finding.blocking)).toBe(false);
  await button(wrapper, 'Back to workspace').trigger('click');
  await workspaceReady(wrapper);
  await uploadSource('2026-10', 'proposal-october.csv', 'Gross Wages,Employee Name,Employee Code,Establishment,Period,Currency,Money Scale\n120.00,Synthetic Employee,E001,Synthetic Site,2026-10,INR,2\n');
  const second = confirmed[1];
  const next = second.tables[0];
  expect(next.mappings).toEqual({});
  expect(next.grain).toBe('');
  expect(next.approved).toBe(false);
  expect(next.profile_suggestions).toHaveLength(1);
  expect(next.mapping_proposals.every(item => item.origin === 'client_profile')).toBe(true);
  expect(next.mapping_proposals.find(item => item.label === 'Employee Name')).toMatchObject({ status: 'preserved_blank', origin: 'client_profile' });
  expect(button(wrapper, 'Use suggested fields')).toBeUndefined();
  expect(wrapper.findAll('.mapping-proposal button')).toHaveLength(0);
  expect(field(wrapper, 'Employee Code (C)').element.value).toBe('');
  const beforeProfile = mutations().length;
  await button(wrapper, 'Use saved mapping v1').trigger('click');
  expect(field(wrapper, 'Employee Code (C)').element.value).toBe('employee_id');
  expect(field(wrapper, 'Gross Wages (A)').element.value).toBe('gross_wages');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(mutations()).toHaveLength(beforeProfile);
  expect(mappingWrites()).toHaveLength(1);
  const awaitingReview = await (await fetchReal(`http://127.0.0.1:8080/api/batches/${second.id}?client_id=${client}`)).json();
  expect(awaitingReview.tables[0].approved).toBe(false);
  expect(awaitingReview.tables[0].mappings).toEqual({});
  await button(wrapper, 'Save mapping').trigger('click');
  await until(() => expect(wrapper.text()).toContain('Your data checks are ready'));
  expect(mappingWrites()).toHaveLength(2);
  expect(mappingWrites()[1].body).toMatchObject({ expected_revision: second.revision, tables: [{ mappings: { column_2: '' }, profile_reference: { id: saved.tables[0].saved_profile.id, version: 1 } }] });
});
