import { createHash, webcrypto } from 'node:crypto';
import { h } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import FormTCompleteSource from '../src/FormTCompleteSource.vue';
import FormTSourceOutputReview from '../src/FormTSourceOutputReview.vue';
import GuidedIntake from '../src/GuidedIntake.vue';

// Opt-in only against a separately authorized, disposable, synthetic-only native
// worker. This file does not launch a server or renderer. No API result, manifest,
// source file, preview or output file is replaced with a fixture.
//
// DOM boundary: jsdom cannot decode/display PNGs or perform browser downloads.
// After the actual fetched PNG passes byte-length/signature/SHA-256 checks (also
// enforced by the component), this test dispatches an image load event. Explicit
// download clicks are bridged to real GETs and verified bytes. This is an actual
// API + DOM state test, not browser visual or human-readable-layout verification.
//
// Prepared but not executed at handoff: native LibreOffice exited 137 with no
// PDFs; the cause is unknown. Do not enable this test until the native worker is
// separately approved and available. No renderer retry is authorized by this file.
const API = process.env.FORM_T_SOURCE_OUTPUT_QA_BASE_URL;
const realFetch = globalThis.fetch;
const SOURCE_ROOT = '/api/form-t-complete-source';
const OUTPUT_ROOT = '/api/form-t-source-output';
const IDS = ['part-i-pdf', 'part-i-xlsx', 'part-ii-pdf', 'part-ii-xlsx'];
const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/;
const sha256 = value => createHash('sha256').update(value).digest('hex');
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const wrappers = [];
function noError(wrapper) {
  const alerts = wrapper.findAll('[role="alert"]');
  if (alerts.length) throw Error(alerts.map(alert => alert.text()).join('\n'));
}
async function until(wrapper, check, timeout = 15000) {
  const deadline = Date.now() + timeout;
  for (;;) {
    await flushPromises(); noError(wrapper);
    try { check(); return; } catch (error) { if (Date.now() >= deadline) throw error; }
    await new Promise(resolve => setTimeout(resolve, 25));
  }
}
afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount());
  vi.restoreAllMocks(); vi.unstubAllGlobals();
});

function verifiedBase() {
  const base = new URL(API);
  expect(base.protocol).toBe('http:');
  expect(['127.0.0.1', 'localhost', '[::1]']).toContain(base.hostname);
  expect(base.username + base.password + base.search + base.hash).toBe('');
  expect(base.pathname).toBe('/');
  return base.origin;
}
async function fileBytes(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(Buffer.from(reader.result));
    reader.onerror = () => reject(reader.error || Error('Could not read selected CSV bytes'));
    reader.readAsArrayBuffer(file);
  });
}
async function multipart(options, uploads) {
  const boundary = `SOURCE_OUTPUT_DOM_${webcrypto.randomUUID().replaceAll('-', '')}`;
  const chunks = [], fields = [], files = [];
  for (const [key, value] of options.body.entries()) {
    if (value instanceof File) {
      expect(key).toBe('files[]'); expect(value.name).toMatch(/^[a-z0-9-]+\.csv$/);
      const bytes = await fileBytes(value); files.push({ name: value.name, sha256: sha256(bytes), bytes });
      chunks.push(Buffer.from(`--${boundary}\r\nContent-Disposition: form-data; name="${key}"; filename="${value.name}"\r\nContent-Type: text/csv\r\n\r\n`), bytes, Buffer.from('\r\n'));
    } else {
      fields.push([key, value]);
      chunks.push(Buffer.from(`--${boundary}\r\nContent-Disposition: form-data; name="${key}"\r\n\r\n${value}\r\n`));
    }
  }
  chunks.push(Buffer.from(`--${boundary}--\r\n`)); uploads.push({ fields: Object.fromEntries(fields), files });
  return { ...options, body: Buffer.concat(chunks), headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}` } };
}
async function mounted(clientId) {
  const base = verifiedBase(), requests = [], uploads = [];
  let blobSequence = 0;
  // Environment bridges only. Every network request below reaches the actual API.
  vi.stubGlobal('crypto', webcrypto);
  vi.stubGlobal('URL', class extends URL {
    static createObjectURL = () => `blob:actual-api-png-${++blobSequence}`;
    static revokeObjectURL = () => {};
  });
  vi.stubGlobal('fetch', async (url, options = {}) => {
    expect(typeof url).toBe('string');
    expect(url).toMatch(/^\/api\/(?:form-t-complete-source|form-t-source-output|intakes)(?:\/|\?)/);
    const target = new URL(url, base); expect(target.origin).toBe(base);
    if (target.pathname !== '/api/intakes/discover') expect([...target.searchParams.entries()]).toEqual([['client_id', clientId]]);
    const item = { url, method: options.method || 'GET', body: typeof options.body === 'string' ? JSON.parse(options.body) : undefined };
    requests.push(item);
    if (options.body instanceof FormData) options = await multipart(options, uploads);
    const response = await realFetch(target.href, options);
    item.status = response.status; item.headers = response.headers;
    const mime = response.headers.get('Content-Type') || '';
    if (mime.includes('application/json')) item.response = await response.clone().json();
    else if (url.includes('/previews/') || url.includes('/files/')) item.bytes = Buffer.from(await response.clone().arrayBuffer());
    return response;
  });
  const wrapper = mount(FormTCompleteSource, {
    props: { clientId }, global: { plugins: [[Quasar, { components: { QBtn } }]] },
    slots: { output: ({ review, complete }) => complete ? h(FormTSourceOutputReview, { key: review.review_id, clientId, sourceReview: review }) : null },
  });
  wrappers.push(wrapper);
  await until(wrapper, () => expect(wrapper.findAll('.sample-links a')).toHaveLength(4));
  return { wrapper, requests, uploads, matching: route => requests.filter(item => item.url.includes(route)) };
}
async function selectBundle(flow, letter) {
  const { wrapper } = flow, selected = [];
  for (const link of wrapper.find(`[data-bundle="bundle-${letter}"]`).findAll('a')) {
    const response = await fetch(link.attributes('href')); expect(response.status).toBe(200);
    const bytes = Buffer.from(await response.arrayBuffer()), role = link.attributes('data-role');
    selected.push({ role, bytes, file: new File([bytes], `native-live-${letter}-${role}.csv`, { type: 'text/csv' }) });
  }
  expect(selected.map(item => item.role).sort()).toEqual(['attendance', 'payroll']);
  expect(selected.find(item => item.role === 'payroll').bytes.toString('utf8')).toContain(letter === 'a' ? '100.25' : '200.50');
  if (letter === 'b') selected.forEach(item => expect(item.bytes.toString('utf8')).toContain('REVIEW AND EXCLUDE THIS TITLE ROW'));
  const input = wrapper.find('input[aria-label="Complete synthetic source files"]');
  Object.defineProperty(input.element, 'files', { configurable: true, value: selected.map(item => item.file) });
  await input.trigger('change');
  expect(wrapper.findComponent(FormTSourceOutputReview).exists()).toBe(false);
  expect(wrapper.findAll('a[download]').filter(link => link.attributes('href').includes('/files/'))).toHaveLength(0);
  await button(wrapper, 'Upload and inspect').trigger('click');
  await until(wrapper, () => expect(wrapper.findComponent(GuidedIntake).exists()).toBe(true));
  const uploaded = flow.uploads.at(-1);
  expect(uploaded.fields).toEqual({ client_id: wrapper.props('clientId'), period: '2026-09' });
  expect(uploaded.files).toHaveLength(2);
  selected.forEach(item => expect(uploaded.files.find(file => file.name === item.file.name).bytes.equals(item.bytes)).toBe(true));
}
async function reviewSources(flow, letter) {
  const { wrapper } = flow;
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
  await until(wrapper, () => expect(wrapper.findAll('.semantic-selector')).toHaveLength(93));
  expect(wrapper.findComponent(FormTSourceOutputReview).exists()).toBe(false);
  const confirm = button(wrapper, 'Confirm semantic review'); expect(confirm.attributes('disabled')).toBeDefined();
  await wrapper.find('input[aria-label="I reviewed the complete synthetic meanings and scope"]').setValue(true);
  await confirm.trigger('click');
  await until(wrapper, () => {
    expect(wrapper.findAll('.body-requirement')).toHaveLength(44); expect(wrapper.findAll('.scope-requirement')).toHaveLength(4);
    expect(wrapper.findComponent(FormTSourceOutputReview).exists()).toBe(true);
    expect(button(wrapper.findComponent(FormTSourceOutputReview), 'Generate source-bound').attributes('disabled')).toBeUndefined();
  });
  const source = flow.matching(`${SOURCE_ROOT}/readiness?`).at(-1).response;
  expect(source.readiness).toMatchObject({ profile_id: 'synthetic-september-complete-source-v1', period: '2026-09', complete_for_synthetic_preview: true, legal_qualified: false, statutory_release_allowed: false, blocking_reasons: [] });
  return source;
}
function assertBytes(item, file, signature) {
  expect(item.status).toBe(200); expect(item.headers.get('Content-Type')?.split(';')[0]).toBe(file.mime_type);
  expect(item.bytes.length).toBe(file.byte_length); expect(sha256(item.bytes)).toBe(file.sha256);
  expect(item.bytes.subarray(0, signature.length).equals(signature)).toBe(true);
}
async function generateReviewAndDownload(flow, source) {
  const { wrapper } = flow, output = wrapper.findComponent(FormTSourceOutputReview);
  const jobsBefore = flow.requests.filter(item => item.method === 'POST' && item.url.startsWith(`${OUTPUT_ROOT}/jobs?`)).length;
  const previewsBefore = flow.matching(`${OUTPUT_ROOT}/jobs/`).filter(item => item.url.includes('/previews/')).length;
  const filesBefore = flow.matching('/files/').length;
  expect(output.text()).toContain('September 2026'); expect(output.findAll('a[download]')).toHaveLength(0);
  await button(output, 'Generate source-bound').trigger('click');
  await until(wrapper, () => expect(output.findAll('[data-artifact]')).toHaveLength(4), 240000);
  const submitted = flow.requests.filter(item => item.method === 'POST' && item.url.startsWith(`${OUTPUT_ROOT}/jobs?`));
  expect(submitted).toHaveLength(jobsBefore + 1);
  expect(submitted.at(-1).body).toEqual({ source_review_id: source.review_id, expected_review_digest: source.review_digest, request_id: expect.stringMatching(UUID) });
  expect(submitted.at(-1).status).toBe(202);
  const ready = flow.requests.filter(item => item.url.startsWith(OUTPUT_ROOT) && item.response?.status === 'ready').at(-1).response;
  expect(ready).toMatchObject({ source_review_id: source.review_id, source_review_digest: source.review_digest, synthetic: true, period: '2026-09', review: { state: 'pending' } });
  expect(ready.manifest).toMatchObject({ schema_version: 'form-t-source-synthetic-artifacts-v1', profile_id: 'synthetic-september-complete-source-v1', legal_qualified: false, production_qualified: false, signature_generated: false });
  expect(ready.manifest.set_pins).toMatchObject({ source_review_id: source.review_id, source_review_digest: source.review_digest, typed_fact_envelope_digest: ready.source_envelope_sha256, explicit_period: '2026-09' });
  expect(flow.matching('/previews/')).toHaveLength(previewsBefore); expect(flow.matching('/files/')).toHaveLength(filesBefore);
  expect(output.findAll('img')).toHaveLength(0); expect(output.findAll('[data-review-artifact]').every(input => input.attributes('disabled') !== undefined)).toBe(true);
  expect(button(output, 'Accept reviewed source set').attributes('disabled')).toBeDefined();
  for (const id of IDS) {
    const section = output.find(`[data-artifact="${id}"]`);
    await section.find('button').trigger('click');
    await until(wrapper, () => expect(section.find('img').exists()).toBe(true));
    const preview = ready.manifest.previews.find(item => item.artifact_id === id);
    const fetched = flow.matching(`/previews/${id}?`).at(-1);
    assertBytes(fetched, preview, Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]));
    expect(preview.source_artifact_sha256).toBe(ready.manifest.artifacts.find(item => item.artifact_id === id).sha256);
    expect(section.find('[data-review-artifact]').attributes('disabled')).toBeDefined();
    // jsdom boundary only: real PNG bytes and hashes passed; no decoder/visual claim.
    await section.find('img').trigger('load');
    expect(section.find('[data-review-artifact]').attributes('disabled')).toBeUndefined();
    expect(section.find('a[target="_blank"]').attributes('href')).toBe(fetched.url);
    await section.find('[data-review-artifact]').setValue(true);
  }
  expect(flow.matching('/previews/')).toHaveLength(previewsBefore + 4);
  expect(output.findAll('[data-review-artifact]').every(input => input.element.checked)).toBe(true);
  expect(output.text()).toContain(ready.review.acknowledgment_version);
  expect(output.find('[data-review-declaration]').element.checked).toBe(false);
  expect(output.find('[data-review-declaration]').element.closest('label').textContent).toContain(ready.review.acknowledgment_text);
  expect(button(output, 'Accept reviewed source set').attributes('disabled')).toBeDefined();
  await output.find('[data-review-declaration]').setValue(true);
  expect(output.findAll('a[download]')).toHaveLength(0);
  await button(output, 'Accept reviewed source set').trigger('click');
  await until(wrapper, () => expect(output.findAll('a[download]')).toHaveLength(4));
  const acceptance = flow.matching('/review-acceptance?').at(-1);
  expect(acceptance.body).toEqual({ request_id: expect.stringMatching(UUID), artifact_set_sha256: ready.manifest.artifact_set_sha256, review_snapshot_sha256: ready.review.snapshot_sha256, acknowledgment_version: ready.review.acknowledgment_version, reviewed_artifact_ids: IDS, declaration: true });
  expect(acceptance.status).toBe(200);
  const receipt = acceptance.response.review.receipt;
  expect(acceptance.response.review.state).toBe('accepted');
  expect(receipt).toMatchObject({ identity_qualified: false, legal_qualified: false, request_id: acceptance.body.request_id, client_partition_sha256: sha256(wrapper.props('clientId')), artifact_set_sha256: ready.manifest.artifact_set_sha256 });
  expect(flow.matching('/files/')).toHaveLength(filesBefore);
  for (const link of output.findAll('a[download]')) {
    const href = link.attributes('href'), id = new URL(href, 'http://local').pathname.split('/').at(-1);
    const file = ready.manifest.artifacts.find(item => item.artifact_id === id); expect(file).toBeDefined();
    expect(link.attributes('download')).toBe(file.file_name);
    // Explicit click intent; prevent jsdom navigation and bridge only this click.
    let clicked = false;
    link.element.addEventListener('click', event => { event.preventDefault(); clicked = true; }, { once: true });
    await link.trigger('click'); expect(clicked).toBe(true);
    const response = await fetch(href); expect(response.status).toBe(200);
    await response.arrayBuffer();
    const downloaded = flow.matching(`/files/${id}?`).at(-1);
    assertBytes(downloaded, file, Buffer.from(file.format === 'pdf' ? '%PDF-' : 'PK\x03\x04', 'binary'));
    expect(downloaded.headers.get('Content-Disposition')).toMatch(/^attachment;/);
    expect(downloaded.headers.get('X-Artifact-SHA256')).toBe(file.sha256);
    expect(downloaded.headers.get('X-Review-Receipt-SHA256')).toBe(receipt.receipt_sha256);
  }
  expect(flow.matching('/files/')).toHaveLength(filesBefore + 4);
  return ready;
}

test.skipIf(!API)('actual two-file A/B sources pass explicit intake, meanings, native generation, four-preview review, acceptance and explicit verified downloads (jsdom load boundary)', async () => {
  const clientId = `source-output-live-dom-${Date.now()}`;
  const flow = await mounted(clientId);
  expect(flow.requests).toHaveLength(1);
  expect(flow.wrapper.findComponent(FormTSourceOutputReview).exists()).toBe(false);
  const sources = [], jobs = [];
  for (const letter of ['a', 'b']) {
    const jobsBefore = flow.requests.filter(item => item.method === 'POST' && item.url.startsWith(`${OUTPUT_ROOT}/jobs?`)).length;
    await selectBundle(flow, letter);
    const source = await reviewSources(flow, letter); sources.push(source);
    // Completing source review mounts availability only; it does not generate.
    expect(flow.requests.filter(item => item.method === 'POST' && item.url.startsWith(`${OUTPUT_ROOT}/jobs?`))).toHaveLength(jobsBefore);
    jobs.push(await generateReviewAndDownload(flow, source));
  }
  expect(sources[1].review_id).not.toBe(sources[0].review_id);
  expect(sources[1].review_digest).not.toBe(sources[0].review_digest);
  expect(jobs[1].job_id).not.toBe(jobs[0].job_id);
  expect(jobs[1].source_envelope_sha256).not.toBe(jobs[0].source_envelope_sha256);
  expect(jobs[1].manifest.artifact_set_sha256).not.toBe(jobs[0].manifest.artifact_set_sha256);
  expect(flow.matching('/confirm?')).toHaveLength(2);
  flow.matching('/confirm?')[1].body.sources.forEach(source => expect(source.selection.excluded_rows).toEqual([expect.objectContaining({ row: 1, reason: 'Reviewed synthetic example title, not a data record' })]));
  expect(flow.matching(`${SOURCE_ROOT}/reviews?`)).toHaveLength(2);
  flow.matching(`${SOURCE_ROOT}/reviews?`).forEach(item => expect(Object.keys(item.body).sort()).toEqual(['batch_id', 'expected_batch_revision', 'expected_validation_revision', 'profile_id', 'proposal_token'].sort()));
  expect(flow.matching('/review-acceptance?')).toHaveLength(2);
  expect(flow.requests.some(item => item.url.includes('/form-t-synthetic/'))).toBe(false);
}, 600000);
