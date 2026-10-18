import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import FormTSourceReadiness from '../src/FormTSourceReadiness.vue';

// Opt-in, disposable synthetic-only API. No mocked API result or GuidedIntake.
// The transport adaptor only serializes jsdom File/FormData for Node fetch.
// No output renderer, fixed-fixture job or public deployment is exercised.
const API = process.env.FORM_T_SOURCE_QA_BASE_URL;
const fetchReal = globalThis.fetch;
const ROOT = '/api/form-t-source-readiness';
const wrappers = [];
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const until = check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

async function mounted(client) {
  const requests = [], confirmations = [], readinessResponses = [], witnessResponses = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined });
    if (options.body instanceof FormData) {
      const boundary = 'FORM_T_SOURCE_SYNTHETIC_BOUNDARY'; let body = '';
      for (const [key, value] of options.body.entries()) {
        body += `--${boundary}\r\nContent-Disposition: form-data; name="${key}"`;
        if (value instanceof File) {
          const content = await new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsText(value); });
          body += `; filename="${value.name}"\r\nContent-Type: text/csv\r\n\r\n${content}\r\n`;
        } else body += `\r\n\r\n${value}\r\n`;
      }
      options = { ...options, body: `${body}--${boundary}--\r\n`, headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
    }
    const response = await fetchReal(`${API}${url}`, options);
    if (response.ok && url.includes('/confirm?')) confirmations.push(await response.clone().json());
    if (response.ok && url.includes(`${ROOT}/readiness?`)) readinessResponses.push(await response.clone().json());
    if (response.ok && url.includes(`${ROOT}/witness?`)) witnessResponses.push(await response.clone().json());
    return response;
  }));
  const wrapper = mount(FormTSourceReadiness, { props: { clientId: client }, global: { plugins: [[Quasar, { components: { QBtn } }]] } });
  wrappers.push(wrapper);
  await until(() => expect(wrapper.findAll('.sample-links a')).toHaveLength(2));
  return { wrapper, requests, confirmations, readinessResponses, witnessResponses };
}
async function uploadSample(wrapper, index) {
  const href = wrapper.findAll('.sample-links a')[index].attributes('href');
  const download = await fetch(href); expect(download.ok).toBe(true); const raw = await download.text();
  const input = wrapper.find('input[aria-label="Synthetic source files"]');
  Object.defineProperty(input.element, 'files', { configurable: true, value: [new File([raw], `actual-downloaded-sample-${index}.csv`, { type: 'text/csv' })] });
  await input.trigger('change'); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false);
  await button(wrapper, 'Upload and inspect').trigger('click'); await until(() => expect(wrapper.find('[aria-label="Source boundary review"]').exists()).toBe(true));
  return raw;
}
async function confirmBoundaries(wrapper) {
  const proceed = button(wrapper, 'Continue to field mapping'); expect(proceed.attributes('disabled')).toBeUndefined(); await proceed.trigger('click');
  await until(() => { if (wrapper.find('[role="alert"]').exists()) throw Error(wrapper.find('[role="alert"]').text()); expect(wrapper.findAll('.semantic-selector')).toHaveLength(9); });
  expect(wrapper.find('input[aria-label="I reviewed the synthetic meanings and scope"]').element.checked).toBe(false);
}
async function reviewAndInspect(wrapper) {
  expect(button(wrapper, 'Confirm semantic review').attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="I reviewed the synthetic meanings and scope"]').setValue(true);
  await button(wrapper, 'Confirm semantic review').trigger('click');
  await until(() => { if (wrapper.find('[role="alert"]').exists()) throw Error(wrapper.find('[role="alert"]').text()); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(44); });
  expect(wrapper.find('.witness-values').exists()).toBe(false);
  await button(wrapper, 'Inspect source witness').trigger('click');
  await until(() => { if (wrapper.find('[role="alert"]').exists()) throw Error(wrapper.find('[role="alert"]').text()); expect(wrapper.find('.witness-values').exists()).toBe(true); });
}

test.skipIf(!API)('real downloaded source A and reordered source B require actual GuidedIntake and semantic review, then expose different counts and physical witnesses', async () => {
  const client = `form-t-source-live-${Date.now()}`;
  const { wrapper, requests, confirmations, readinessResponses, witnessResponses } = await mounted(client);
  const firstRaw = await uploadSample(wrapper, 0); expect(firstRaw).toContain('100.25,25.00');
  expect(requests.some(request => request.url.includes('/reviews?'))).toBe(false);
  await confirmBoundaries(wrapper); expect(requests.some(request => request.url.includes('/reviews?'))).toBe(false);
  await reviewAndInspect(wrapper);
  expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toContain('CONFIRMED');
  expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('100.25'); expect(wrapper.find('[data-witness-field="source_row"]').text()).toBe('2'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('4');
  expect(wrapper.text()).toContain('FIXTURE_ONLY_UNSUPPORTED_FOR_SOURCE'); expect(wrapper.text()).toContain('Statutory release: unavailable');
  const secondRaw = await uploadSample(wrapper, 1); expect(secondRaw).toContain('Synthetic title'); expect(secondRaw).toContain('200.50');
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Use row 3').trigger('click');
  await wrapper.find('input[aria-label="CSV table 1 last data row"]').setValue('4');
  await wrapper.find('input[aria-label="CSV exclude row 1"]').setValue(true);
  await wrapper.find('input[aria-label="CSV selected row exclusion reason"]').setValue('Reviewed synthetic report title, not an employee row');
  await button(wrapper, 'Exclude 1 selected rows').trigger('click');
  await confirmBoundaries(wrapper); expect(requests.filter(request => request.url.includes('/reviews?'))).toHaveLength(1);
  await reviewAndInspect(wrapper);
  expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toContain('MISSING');
  expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('200.50'); expect(wrapper.find('[data-witness-field="source_row"]').text()).toBe('4'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('7');
  expect(confirmations).toHaveLength(2); expect(readinessResponses).toHaveLength(2); expect(witnessResponses).toHaveLength(2);
  const secondConfirmation = requests.filter(request => request.url.includes('/confirm?'))[1].body.sources[0].selection;
  expect(secondConfirmation.tables[0]).toMatchObject({ header_row: 3, first_data_row: 4, last_data_row: 4, first_column: 1, last_column: 9 });
  expect(secondConfirmation.excluded_rows).toEqual([expect.objectContaining({ row: 1, reason: 'Reviewed synthetic report title, not an employee row' })]);
  for (const result of readinessResponses) {
    expect(result.readiness.requirements).toHaveLength(44); expect(result.readiness.requirements.reduce((sum, row) => sum + row.output_slots, 0)).toBe(77);
    expect(result.readiness).toMatchObject({ legal_qualified: false, preparation_allowed: false, statutory_release_allowed: false });
  }
  expect(readinessResponses[0].review_id).not.toBe(readinessResponses[1].review_id);
  const secondReview = requests.filter(request => request.url.includes('/reviews?'))[1];
  expect(Object.keys(secondReview.body).sort()).toEqual(['batch_id', 'expected_batch_revision', 'expected_validation_revision', 'profile_id', 'proposal_token'].sort());
  expect(secondReview.body.expected_validation_revision).toBe(0);
  expect(requests.filter(request => request.url.includes('/witness?'))[1].body).toEqual({ review_id: readinessResponses[1].review_id, expected_review_digest: readinessResponses[1].review_digest });
  // A real source validation revision change must invalidate the prior receipt.
  const changed = await fetchReal(`${API}/api/batches/${confirmations[1].id}/validate?client_id=${client}`, { method: 'POST' }); expect(changed.ok).toBe(true);
  await button(wrapper, 'Recheck readiness').trigger('click'); await until(() => expect(wrapper.text()).toContain('This review is stale'));
  expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('.semantic-review').exists()).toBe(false);
  expect(requests.filter(request => request.url.includes('/reviews?'))).toHaveLength(2);
  expect(requests.some(request => /\/outputs|\/preview\?|\/form-t-synthetic\/|\/jobs/.test(request.url))).toBe(false);
});
