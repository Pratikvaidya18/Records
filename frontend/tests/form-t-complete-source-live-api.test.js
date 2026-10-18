import { defineComponent, h } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import FormTCompleteSource from '../src/FormTCompleteSource.vue';
import GuidedIntake from '../src/GuidedIntake.vue';

// Explicit opt-in against a disposable synthetic-only local API. API results,
// downloaded bytes and GuidedIntake are real. No App hook or renderer is used.
const API = process.env.FORM_T_COMPLETE_SOURCE_QA_BASE_URL;
const realFetch = globalThis.fetch;
const ROOT = '/api/form-t-complete-source';
const wrappers = [];
const button = (wrapper, text) => wrapper.findAll('button').find(item => item.text().includes(text));
const until = check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 10000, interval: 25 });
const noError = wrapper => { if (wrapper.find('[role="alert"]').exists()) throw Error(wrapper.find('[role="alert"]').text()); };
const OutputProbe = defineComponent({ props: ['review', 'complete', 'readiness'], setup: props => () => h('aside', { 'data-output-ready': 'true' }, `${props.review.review_id} ${props.complete} ${props.readiness.definition_pin}`) });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

async function mounted(clientId) {
  const requests = [], confirmations = [], proposals = [], readinessResponses = [], witnesses = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    requests.push({ url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined });
    if (options.body instanceof FormData) {
      // Transport bridge for jsdom File/FormData: retain exact selected UTF-8 CSV bytes.
      const boundary = 'COMPLETE_SOURCE_DOM_MULTIPART_BOUNDARY'; let data = '';
      for (const [key, value] of options.body.entries()) {
        data += `--${boundary}\r\nContent-Disposition: form-data; name="${key}"`;
        if (value instanceof File) {
          const raw = await new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsText(value); });
          data += `; filename="${value.name}"\r\nContent-Type: text/csv\r\n\r\n${raw}\r\n`;
        } else data += `\r\n\r\n${value}\r\n`;
      }
      options = { ...options, body: `${data}--${boundary}--\r\n`, headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
    }
    const result = await realFetch(`${API}${url}`, options);
    if (result.ok && url.includes('/confirm?')) confirmations.push(await result.clone().json());
    if (result.ok && url.includes('/proposal?')) proposals.push(await result.clone().json());
    if (result.ok && url.includes(`${ROOT}/readiness?`)) readinessResponses.push(await result.clone().json());
    if (result.ok && url.includes(`${ROOT}/witness?`)) witnesses.push(await result.clone().json());
    return result;
  }));
  const wrapper = mount(FormTCompleteSource, { props: { clientId }, global: { plugins: [[Quasar, { components: { QBtn } }]] }, slots: { output: props => h(OutputProbe, props) } });
  wrappers.push(wrapper); await until(() => { noError(wrapper); expect(wrapper.findAll('.sample-links a')).toHaveLength(4); });
  return { wrapper, requests, confirmations, proposals, readinessResponses, witnesses };
}
function parseCsv(text) {
  const rows = []; let row = [], value = '', quoted = false;
  for (let index = 0; index < text.length; index++) {
    const char = text[index];
    if (char === '"') { if (quoted && text[index + 1] === '"') { value += '"'; index++; } else quoted = !quoted; }
    else if (char === ',' && !quoted) { row.push(value); value = ''; }
    else if (char === '\n' && !quoted) { row.push(value.replace(/\r$/, '')); rows.push(row); row = []; value = ''; }
    else value += char;
  }
  if (value || row.length) { row.push(value); rows.push(row); }
  return rows;
}
const writeCsv = rows => rows.map(row => row.map(cell => /[",\r\n]/.test(cell) ? `"${cell.replaceAll('"', '""')}"` : cell).join(',')).join('\n') + '\n';
async function selectBundle(wrapper, letter, missingDA = false) {
  const links = wrapper.find(`[data-bundle="bundle-${letter}"]`).findAll('a');
  const downloaded = [];
  for (const link of links) {
    const response = await fetch(link.attributes('href')); expect(response.ok).toBe(true);
    const role = link.attributes('data-role'); let raw = await response.text();
    if (missingDA && role === 'payroll') {
      const rows = parseCsv(raw); const index = rows[0].indexOf('DearnessAllowance'); expect(index).toBeGreaterThan(-1); rows[1][index] = ''; raw = writeCsv(rows);
    }
    downloaded.push({ role, raw, file: new File([raw], `actual-bundle-${letter}-${role}.csv`, { type: 'text/csv' }) });
  }
  const input = wrapper.find('input[aria-label="Complete synthetic source files"]');
  Object.defineProperty(input.element, 'files', { configurable: true, value: downloaded.map(item => item.file) });
  await input.trigger('change'); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('[data-output-ready]').exists()).toBe(false);
  await button(wrapper, 'Upload and inspect').trigger('click'); await until(() => { noError(wrapper); expect(wrapper.findComponent(GuidedIntake).exists()).toBe(true); });
  return downloaded;
}
async function confirmBoundaries(wrapper, letter) {
  for (const source of wrapper.findAll('.source-review')) {
    const role = source.find('.source-review-heading h3').text().includes('payroll') ? 'payroll' : 'attendance';
    const sheet = source.find('.sheet-review'), sheetName = sheet.find('h3').text();
    const header = letter === 'b' ? 3 : 1, last = letter === 'b' ? role === 'payroll' ? 4 : 33 : role === 'payroll' ? 2 : 31;
    if (!sheet.find('fieldset.range-editor').exists()) await button(sheet, `Use row ${header}`).trigger('click');
    await sheet.find(`input[aria-label="${sheetName} table 1 last data row"]`).setValue(last);
    if (letter === 'b') {
      await sheet.find(`input[aria-label="${sheetName} exclude row 1"]`).setValue(true);
      await sheet.find(`input[aria-label="${sheetName} selected row exclusion reason"]`).setValue('Reviewed synthetic example title, not a data record');
      await button(sheet, 'Exclude 1 selected rows').trigger('click');
    }
  }
  const next = button(wrapper, 'Continue to field mapping'); expect(next.attributes('disabled')).toBeUndefined(); await next.trigger('click');
  await until(() => { noError(wrapper); expect(wrapper.findAll('.semantic-selector')).toHaveLength(93); });
  expect(wrapper.find('input[aria-label="I reviewed the complete synthetic meanings and scope"]').element.checked).toBe(false);
}
async function review(wrapper) {
  expect(button(wrapper, 'Confirm semantic review').attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="I reviewed the complete synthetic meanings and scope"]').setValue(true); await button(wrapper, 'Confirm semantic review').trigger('click');
  await until(() => { noError(wrapper); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(48); });
}
async function inspect(wrapper) {
  expect(wrapper.find('.witness-values').exists()).toBe(false); await button(wrapper, 'Inspect source witness').trigger('click');
  await until(() => { noError(wrapper); expect(wrapper.find('.witness-values').exists()).toBe(true); });
}

test.skipIf(!API)('actual A/B two-file bundles require source and semantic reviews; missing DA blocks the complete preview slot', async () => {
  const client = `complete-source-live-dom-${Date.now()}`;
  const { wrapper, requests, confirmations, proposals, readinessResponses, witnesses } = await mounted(client);
  expect(requests).toHaveLength(1);
  const a = await selectBundle(wrapper, 'a'); expect(a).toHaveLength(2); expect(a.find(file => file.role === 'payroll').raw).toContain('100.25');
  expect(requests.some(request => request.url.includes('/reviews?'))).toBe(false); await confirmBoundaries(wrapper, 'a');
  expect(requests.some(request => request.url.includes('/reviews?'))).toBe(false); await review(wrapper);
  expect(wrapper.findAll('.body-requirement')).toHaveLength(44); expect(wrapper.findAll('.scope-requirement')).toHaveLength(4); expect(wrapper.find('[data-output-ready]').exists()).toBe(true);
  expect(wrapper.findComponent(OutputProbe).props('complete')).toBe(true); await inspect(wrapper);
  expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('100.25'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('31'); expect(wrapper.find('[data-witness-field="source_row"]').text()).toBe('2');
  const firstReview = readinessResponses[0].review_id;

  const b = await selectBundle(wrapper, 'b'); expect(b.every(file => file.raw.includes('REVIEW AND EXCLUDE THIS TITLE ROW'))).toBe(true); expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeDefined();
  await confirmBoundaries(wrapper, 'b'); expect(requests.filter(request => request.url.includes('/reviews?'))).toHaveLength(1); await review(wrapper); await inspect(wrapper);
  expect(wrapper.find('[data-output-ready]').exists()).toBe(true); expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('200.50'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('49'); expect(wrapper.find('[data-witness-field="source_row"]').text()).toBe('4');
  const secondReview = readinessResponses[1].review_id; expect(secondReview).not.toBe(firstReview);
  const secondSelection = requests.filter(request => request.url.includes('/confirm?'))[1].body.sources;
  expect(secondSelection).toHaveLength(2); secondSelection.forEach(source => expect(source.selection.excluded_rows).toEqual([expect.objectContaining({ row: 1, reason: 'Reviewed synthetic example title, not a data record' })]));
  expect(proposals[1].selectors).toHaveLength(93); expect(proposals[1].selectors.filter(item => item.table_role === 'payroll')).toHaveLength(79); expect(proposals[1].selectors.filter(item => item.table_role === 'attendance')).toHaveLength(14);
  for (const result of readinessResponses) {
    expect(result.readiness).toMatchObject({ body_requirement_count: 44, scope_requirement_count: 4, body_slots: 77, planned_cells: 85, complete_for_synthetic_preview: true, legal_qualified: false, statutory_release_allowed: false, blocking_reasons: [] });
    expect(result.readiness.requirements.reduce((sum, item) => sum + item.output_slots, 0)).toBe(77); expect(result.readiness.scope_requirements.reduce((sum, item) => sum + item.output_slots, 0)).toBe(8);
    expect(typeof result.readiness.definition_pin).toBe('string');
  }
  expect(witnesses.map(result => result.witness_sample.exact_value)).toEqual(['100.25', '200.50']);
  expect(confirmations).toHaveLength(2);

  await selectBundle(wrapper, 'a', true); await confirmBoundaries(wrapper, 'a'); await review(wrapper);
  expect(wrapper.find('[data-output-ready]').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(48); expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toMatch(/MISSING|INVALID/);
  const missing = readinessResponses[2]; expect(missing.readiness.complete_for_synthetic_preview).toBe(false); expect(missing.readiness.blocking_reasons.length).toBeGreaterThan(0); expect(wrapper.findAll('.source-blocker').length).toBeGreaterThan(0);
  expect(missing.review_id).not.toBe(secondReview); await inspect(wrapper); expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('100.25');
  for (const item of requests.filter(request => request.url.includes('/reviews?'))) expect(Object.keys(item.body).sort()).toEqual(['batch_id', 'expected_batch_revision', 'expected_validation_revision', 'profile_id', 'proposal_token'].sort());
  requests.filter(request => request.url.includes('/readiness?')).forEach((item, index) => expect(item.body).toEqual({ review_id: readinessResponses[index].review_id, expected_review_digest: readinessResponses[index].review_digest }));
  expect(requests.every(request => request.url === '/api/intakes/discover' || new URL(request.url, 'http://local').searchParams.get('client_id') === client)).toBe(true);
  expect(requests.some(request => /\/outputs|\/preview\?|\/form-t-synthetic\/|\/jobs/.test(request.url))).toBe(false);
}, 40000);
