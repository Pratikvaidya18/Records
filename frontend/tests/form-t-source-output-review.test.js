import { createHash, webcrypto } from 'node:crypto';
import { mount, flushPromises } from '@vue/test-utils';
import { beforeEach, afterEach, expect, test, vi } from 'vitest';
import FormTSourceOutputReview from '../src/FormTSourceOutputReview.vue';

const ROOT = '/api/form-t-source-output', PROFILE = 'synthetic-september-complete-source-v1';
const JOB = 'a784ff52-770f-4f99-b281-5fbc28eaf151', OTHER = 'f724ee23-77af-41a9-8252-150d2f9c91bb';
const SOURCE = { review_id: 'source-review-a', review_digest: 'ab'.repeat(32), batch_id: 'batch-a', profile_id: PROFILE };
const NEXT = { review_id: 'source-review-b', review_digest: 'bc'.repeat(32), batch_id: 'batch-b', profile_id: PROFILE };
const ENVELOPE = 'de'.repeat(32), SET = 'ef'.repeat(32), PREVIEW_SET = '12'.repeat(32), SNAPSHOT = '23'.repeat(32);
const ACK = 'form-t-source-synthetic-four-file-review-v1';
const IDS = ['part-i-pdf', 'part-i-xlsx', 'part-ii-pdf', 'part-ii-xlsx'];
const PNG = Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=', 'base64'));
const PNG_SHA = createHash('sha256').update(PNG).digest('hex');
const PIN_HASHES = ['compiler_contract_digest', 'template_part_i_sha256', 'template_part_ii_sha256', 'typed_fact_envelope_digest', 'source_review_digest', 'renderer_version_manifest_digest', 'adapter_manifest_sha256', 'source_currentness_reference_sha256', 'source_snapshot_sha256', 'source_selection_sha256', 'parser_admission_sha256', 'mapping_review_sha256', 'crosswalk_sha256', 'catalog_sha256', 'transform_policy_sha256', 'status_policy_sha256', 'profile_sha256', 'population_sha256', 'review_digest', 'compiler_cell_plan_digest', 'compiler_request_digest'];
const capabilities = () => ({ enabled: true, mode: 'reviewed_synthetic_uploads_only', profile_id: PROFILE, period: '2026-09', synthetic: true, employee_count: 1, parts: ['part-i', 'part-ii'].map(part_id => ({ part_id, formats: ['xlsx', 'pdf'] })), limitations: ['Development-only, unsigned synthetic preview.'] });
function manifest(source = SOURCE) {
  const artifacts = IDS.map(id => ({ artifact_id: id, part_id: id.slice(0, id.lastIndexOf('-')), format: id.endsWith('pdf') ? 'pdf' : 'xlsx', file_name: `source-${id}.${id.endsWith('pdf') ? 'pdf' : 'xlsx'}`, mime_type: id.endsWith('pdf') ? 'application/pdf' : 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', byte_length: 1200, sha256: '34'.repeat(32) }));
  return { schema_version: 'form-t-source-synthetic-artifacts-v1', synthetic: true, profile_id: PROFILE, period: '2026-09', employee_count: 1, legal_qualified: false, production_qualified: false, signature_generated: false, compiler_manifest_sha256: '45'.repeat(32), adapter_manifest_sha256: '45'.repeat(32), native_baseline_manifest_sha256: '56'.repeat(32), worker_pins_sha256: '67'.repeat(32), artifact_set_sha256: SET, preview_set_sha256: PREVIEW_SET, artifacts, previews: artifacts.map(file => ({ artifact_id: file.artifact_id, file_name: `${file.artifact_id}.png`, mime_type: 'image/png', byte_length: PNG.byteLength, sha256: PNG_SHA, source_artifact_sha256: file.sha256 })), limitations: ['Unsigned development-only synthetic output.'], set_pins: { ...Object.fromEntries(PIN_HASHES.map(key => [key, '78'.repeat(32)])), selection_id: 'supplied-ka-form-t-pilot', selection_version: '1.0.0', compiler_version: 'form-t-reviewed-source-compiler-1.0.0', source_review_id: source.review_id, source_review_digest: source.review_digest, review_digest: source.review_digest, typed_fact_envelope_digest: ENVELOPE, explicit_period: '2026-09', adapter_manifest_sha256: '45'.repeat(32), renderer_version_manifest_digest: '67'.repeat(32) } };
}
const review = () => ({ state: 'pending', revision: 1, snapshot_sha256: SNAPSHOT, acknowledgment_version: ACK, acknowledgment_text: 'Server-supplied September declaration. I reviewed all four synthetic artifacts and their previews; this remains unsigned and unqualified.', ledger: [{ revision: 1, type: 'generated', at: '2026-10-18T10:00:00Z', artifact_set_sha256: SET, review_snapshot_sha256: SNAPSHOT, previous_event_sha256: '', event_sha256: '89'.repeat(32) }] });
const job = (status = 'ready', source = SOURCE, extra = {}) => ({ job_id: JOB, status, synthetic: true, period: '2026-09', label: 'Reviewed uploaded synthetic source', source_review_id: source.review_id, source_review_digest: source.review_digest, source_envelope_sha256: ENVELOPE, ...(status === 'ready' ? { manifest: manifest(source), review: review() } : {}), ...extra });
function acceptedJob(body, source = SOURCE, client = 'demo') {
  const value = job('ready', source); value.review.state = 'accepted'; value.review.revision = 2;
  value.review.receipt = { receipt_id: 'd2e60494-c0fd-4754-a0cf-39f67fd2be99', receipt_sha256: '90'.repeat(32), accepted_at: '2026-10-18T10:01:00Z', period: '2026-09', job_id: JOB, set_pins: structuredClone(value.manifest.set_pins), artifacts: structuredClone(value.manifest.artifacts), previews: structuredClone(value.manifest.previews), artifact_set_sha256: SET, preview_set_sha256: PREVIEW_SET, review_snapshot_sha256: SNAPSHOT, client_partition_sha256: createHash('sha256').update(client).digest('hex'), acknowledgment_version: ACK, reviewed_artifact_ids: [...IDS], request_id: body.request_id, reviewed_revision: 1, identity_qualified: false, legal_qualified: false };
  return value;
}
const response = (value, status = 200) => ({ ok: status >= 200 && status < 300, status, json: async () => structuredClone(value) });
const imageResponse = () => ({ ok: true, status: 200, headers: new Headers({ 'Content-Type': 'image/png' }), arrayBuffer: async () => PNG.slice().buffer });
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const wrappers = [];
let urlIndex = 0;
function mounted(props = {}) { const wrapper = mount(FormTSourceOutputReview, { props: { clientId: 'demo', sourceReview: { ...SOURCE }, ...props } }); wrappers.push(wrapper); return wrapper; }
function dispose(wrapper) { wrapper.unmount(); wrappers.splice(wrappers.indexOf(wrapper), 1); }
function service(override = () => undefined) {
  const calls = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    calls.push({ url, options }); const body = options.body ? JSON.parse(options.body) : undefined;
    const result = override(url, options, body); if (result !== undefined) return result;
    if (url.includes('/capabilities?')) return response(capabilities());
    if (url.includes('/previews/')) return imageResponse();
    if (url.includes('/review-acceptance?')) return response(acceptedJob(body));
    return response(job(), options.method === 'POST' ? 202 : 200);
  }));
  return { calls, matching: route => calls.filter(call => call.url.includes(route)) };
}
const posts = api => api.calls.filter(call => call.options.method === 'POST');
const exportsFor = wrapper => wrapper.findAll('a[download]');
async function generate(wrapper) { await button(wrapper, 'Generate source-bound').trigger('click'); await flushPromises(); }
async function prepare(wrapper) { await flushPromises(); await generate(wrapper); }
async function view(wrapper, id) {
  const section = wrapper.find(`[data-artifact="${id}"]`); await section.find('button').trigger('click');
  await vi.waitFor(() => expect(section.find('img').exists()).toBe(true)); await section.find('img').trigger('load');
}
async function markAll(wrapper) {
  for (const id of IDS) { await view(wrapper, id); await wrapper.find(`[data-review-artifact="${id}"]`).setValue(true); }
  await wrapper.find('[data-review-declaration]').setValue(true);
}
async function accept(wrapper) { await button(wrapper, 'Accept reviewed source set').trigger('click'); await flushPromises(); }
const until = async check => vi.waitFor(async () => { await flushPromises(); check(); }, { timeout: 1000, interval: 5 });
const tick = async () => { await vi.advanceTimersByTimeAsync(1000); await flushPromises(); };
beforeEach(() => { vi.useFakeTimers(); vi.stubGlobal('crypto', webcrypto); vi.stubGlobal('TextEncoder', globalThis.TextEncoder); vi.stubGlobal('URL', class extends URL { static createObjectURL = vi.fn(() => `blob:verified-${++urlIndex}`); static revokeObjectURL = vi.fn(); }); });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.clearAllTimers(); vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

test('mount checks only source-output capabilities and advertises the reviewed September scope', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises(); expect(api.calls).toHaveLength(1); expect(api.calls[0].url).toBe(`${ROOT}/capabilities?client_id=demo`); expect(posts(api)).toHaveLength(0);
  expect(wrapper.text()).toContain('September 2026'); expect(wrapper.text()).toContain('current explicitly reviewed payroll and attendance sources'); expect(wrapper.text()).toContain('Part I 26%; Part II 34%'); expect(wrapper.findAll('a')).toHaveLength(0);
});

test('generation posts only stored source selectors and UUID then polls; no previews or exports load automatically', async () => {
  let reads = 0; const api = service((url, options) => url.includes('/jobs') && !url.includes('/previews/') ? response(options.method === 'POST' ? job('running') : ++reads === 1 ? job('running') : job(), options.method === 'POST' ? 202 : 200) : undefined);
  const wrapper = mounted(); await prepare(wrapper); expect(JSON.parse(posts(api)[0].options.body)).toEqual({ source_review_id: SOURCE.review_id, expected_review_digest: SOURCE.review_digest, request_id: expect.stringMatching(/^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/) });
  expect(wrapper.findAll('img')).toHaveLength(0); await tick(); await tick(); expect(wrapper.findAll('[data-artifact]')).toHaveLength(4); expect(wrapper.findAll('img')).toHaveLength(0); expect(wrapper.findAll('a')).toHaveLength(0); expect(api.matching('/previews/')).toHaveLength(0); expect(posts(api)).toHaveLength(1);
});

test('each own verified and decoded preview is required before its explicit mark; all four and server declaration precede acceptance/export', async () => {
  const api = service(); const wrapper = mounted(); await prepare(wrapper);
  expect(wrapper.findAll('[data-review-artifact]').every(input => input.attributes('disabled') !== undefined)).toBe(true);
  const unviewed = wrapper.find('[data-review-artifact]'); unviewed.element.checked = true; unviewed.element.dispatchEvent(new Event('change', { bubbles: true })); await flushPromises(); expect(unviewed.element.checked).toBe(false); expect(button(wrapper, 'Accept reviewed source set').attributes('disabled')).toBeDefined();
  await markAll(wrapper); expect(api.matching('/previews/')).toHaveLength(4); expect(wrapper.findAll('img')).toHaveLength(4); expect(wrapper.findAll('a[target="_blank"]')).toHaveLength(4); expect(wrapper.text()).toContain(review().acknowledgment_text); expect(wrapper.text()).toContain(ACK);
  expect(exportsFor(wrapper)).toHaveLength(0); expect(api.matching('/review-acceptance?')).toHaveLength(0); await accept(wrapper); await until(() => expect(exportsFor(wrapper)).toHaveLength(4));
  const body = JSON.parse(api.matching('/review-acceptance?')[0].options.body); expect(body).toEqual({ request_id: expect.any(String), artifact_set_sha256: SET, review_snapshot_sha256: SNAPSHOT, acknowledgment_version: ACK, reviewed_artifact_ids: IDS, declaration: true });
  expect(wrapper.text()).toContain('development-only export'); expect(exportsFor(wrapper).every(link => link.attributes('href').startsWith(`${ROOT}/jobs/${JOB}/files/`) && link.attributes('href').endsWith('?client_id=demo'))).toBe(true);
  expect(api.matching('/files/')).toHaveLength(0); expect(api.calls.every(call => call.url.startsWith(ROOT))).toBe(true);
});

test('preview network completion alone does not count as viewing before image decode succeeds', async () => {
  service(); const wrapper = mounted(); await prepare(wrapper); const section = wrapper.find('[data-artifact="part-i-pdf"]'); await section.find('button').trigger('click'); await until(() => expect(section.find('img').exists()).toBe(true));
  expect(section.find('input').attributes('disabled')).toBeDefined(); await section.find('img').trigger('load'); expect(section.find('input').attributes('disabled')).toBeUndefined();
});

test.each(['bad MIME', 'bad bytes', 'bad digest', 'decode error', 'HTTP error'])('a failed preview (%s) clears every mark, declaration and export until fresh status verification', async kind => {
  let fail = false; const api = service(url => fail && url.includes('/previews/') ? kind === 'HTTP error' ? response({ error_code: 'CURRENTNESS_CHECK_INTERRUPTED' }, 503) : kind === 'bad MIME' ? { ...imageResponse(), headers: new Headers({ 'Content-Type': 'text/html' }) } : kind === 'bad bytes' ? { ...imageResponse(), arrayBuffer: async () => new Uint8Array([1, 2]).buffer } : kind === 'bad digest' ? { ...imageResponse(), arrayBuffer: async () => { const data = PNG.slice(); data[data.length - 1]++; return data.buffer; } } : undefined : undefined);
  const wrapper = mounted(); await prepare(wrapper); await markAll(wrapper); fail = true; const section = wrapper.find('[data-artifact="part-i-pdf"]');
  if (kind === 'decode error') await section.find('img').trigger('error'); else { await section.find('button').trigger('click'); await until(() => expect(wrapper.findAll('[data-review-artifact]')).toHaveLength(0)); }
  expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('img')).toHaveLength(0); expect(api.matching('/review-acceptance?')).toHaveLength(0); expect(button(wrapper, 'Recheck this job')).toBeDefined();
  fail = false; await button(wrapper, 'Recheck this job').trigger('click'); await flushPromises(); expect(wrapper.findAll('[data-review-artifact]').every(input => !input.element.checked && input.attributes('disabled') !== undefined)).toBe(true);
});

test('source change during preview bytes aborts reading and late bytes/decode cannot mark a new source', async () => {
  const old = deferred(); let hold = true; const api = service(url => url.includes('/previews/') && hold ? { ...imageResponse(), arrayBuffer: () => old.promise } : undefined);
  const wrapper = mounted(); await prepare(wrapper); await wrapper.find('[data-artifact] button').trigger('click'); await flushPromises(); const call = api.matching('/previews/')[0];
  await wrapper.setProps({ sourceReview: NEXT }); await flushPromises(); expect(call.options.signal.aborted).toBe(true); hold = false; old.resolve(PNG.slice().buffer); await flushPromises(); expect(wrapper.findAll('img')).toHaveLength(0); expect(wrapper.findAll('[data-review-artifact]')).toHaveLength(0); expect(exportsFor(wrapper)).toHaveLength(0);
});

test('duplicate generation and acceptance clicks each issue only one POST while pending', async () => {
  const submit = deferred(), accepted = deferred(); const api = service((url, options) => url.includes('/review-acceptance?') ? accepted.promise : options.method === 'POST' ? submit.promise : undefined);
  const wrapper = mounted(); await flushPromises(); const start = button(wrapper, 'Generate source-bound').element; start.dispatchEvent(new MouseEvent('click')); start.dispatchEvent(new MouseEvent('click')); await flushPromises(); expect(posts(api)).toHaveLength(1); submit.resolve(response(job(), 202)); await flushPromises(); await markAll(wrapper);
  const save = button(wrapper, 'Accept reviewed source set').element; save.dispatchEvent(new MouseEvent('click')); save.dispatchEvent(new MouseEvent('click')); await flushPromises(); expect(api.matching('/review-acceptance?')).toHaveLength(1); expect(exportsFor(wrapper)).toHaveLength(0); const body = JSON.parse(api.matching('/review-acceptance?')[0].options.body); accepted.resolve(response(acceptedJob(body))); await until(() => expect(exportsFor(wrapper)).toHaveLength(4));
});

test('unknown submission outcome retries the exact body and never silently submits another render', async () => {
  let lost = true; const api = service((url, options) => options.method === 'POST' && lost ? Promise.reject(Error('Connection lost')) : undefined);
  const wrapper = mounted(); await prepare(wrapper); const body = posts(api)[0].options.body; expect(wrapper.text()).toContain('submission outcome is unknown'); await vi.advanceTimersByTimeAsync(10000); expect(posts(api)).toHaveLength(1); lost = false;
  await button(wrapper, 'Retry same submission').trigger('click'); await flushPromises(); expect(posts(api)[1].options.body).toBe(body); expect(wrapper.findAll('[data-artifact]')).toHaveLength(4);
});

test('unknown acceptance outcome retries the identical reviewed body; status can also establish only that same receipt', async () => {
  let lost = true; const api = service(url => url.includes('/review-acceptance?') && lost ? Promise.reject(Error('Lost response')) : undefined);
  const wrapper = mounted(); await prepare(wrapper); await markAll(wrapper); await accept(wrapper); const body = api.matching('/review-acceptance?')[0].options.body;
  expect(wrapper.text()).toContain('Acceptance is unconfirmed'); expect(exportsFor(wrapper)).toHaveLength(0); await vi.advanceTimersByTimeAsync(10000); expect(api.matching('/review-acceptance?')).toHaveLength(1); lost = false;
  await button(wrapper, 'Retry same acceptance').trigger('click'); await until(() => expect(exportsFor(wrapper)).toHaveLength(4)); expect(api.matching('/review-acceptance?')[1].options.body).toBe(body);
});

test.each(['capability', 'submission', 'status', 'acceptance'])('client/source switch aborts pending %s and ignores its late old-context result', async phase => {
  const wait = deferred(); let hold = phase === 'capability', oldResult;
  const api = service((url, options, body) => {
    if (!hold) return;
    const matched = phase === 'capability' ? url.includes('/capabilities?') && url.endsWith('client_id=demo') : phase === 'submission' ? url.includes('/jobs?') : phase === 'status' ? url.includes(`/jobs/${JOB}?`) : url.includes('/review-acceptance?');
    if (!matched) return;
    oldResult = phase === 'capability' ? capabilities() : phase === 'acceptance' ? acceptedJob(body) : job(); return wait.promise;
  });
  const wrapper = mounted();
  if (phase !== 'capability') { await flushPromises(); if (phase === 'submission') { hold = true; await generate(wrapper); } else { await generate(wrapper); if (phase === 'status') { hold = true; await button(wrapper, 'Recheck this job').trigger('click'); } else { await markAll(wrapper); hold = true; await accept(wrapper); } } }
  const oldCall = api.calls.at(-1); hold = false; await wrapper.setProps({ clientId: 'next', sourceReview: NEXT }); await flushPromises(); expect(oldCall.options.signal.aborted).toBe(true);
  wait.resolve(response(oldResult, phase === 'submission' ? 202 : 200)); await flushPromises(); expect(wrapper.findAll('[data-artifact]')).toHaveLength(0); expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('img')).toHaveLength(0);
});

test.each(['review_id', 'review_digest', 'batch_id', 'profile_id'])('changing source %s clears ready state immediately', async key => {
  service(); const wrapper = mounted(); await prepare(wrapper); await markAll(wrapper); await wrapper.setProps({ sourceReview: { ...SOURCE, [key]: key === 'review_digest' ? 'ac'.repeat(32) : 'changed' } });
  expect(wrapper.findAll('[data-artifact]')).toHaveLength(0); expect(exportsFor(wrapper)).toHaveLength(0); expect(URL.revokeObjectURL).toHaveBeenCalled();
});

test('cancel during submission preserves retry identity but ignores the canceled late result', async () => {
  const wait = deferred(); let hold = true; const api = service((url, options) => hold && options.method === 'POST' ? wait.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); const original = posts(api)[0]; await button(wrapper, 'Stop checking').trigger('click'); expect(original.options.signal.aborted).toBe(true); wait.resolve(response(job(), 202)); await flushPromises(); expect(wrapper.findAll('[data-artifact]')).toHaveLength(0); hold = false;
  await button(wrapper, 'Retry same submission').trigger('click'); await flushPromises(); expect(posts(api)[1].options.body).toBe(original.options.body); expect(wrapper.findAll('[data-artifact]')).toHaveLength(4);
});

test('cancel during image loading clears every preview and ignores its late decode event', async () => {
  service(); const wrapper = mounted(); await prepare(wrapper); const section = wrapper.find('[data-artifact]'); await section.find('button').trigger('click'); await until(() => expect(section.find('img').exists()).toBe(true)); const image = section.find('img');
  await button(wrapper, 'Stop checking').trigger('click'); await image.trigger('load'); expect(wrapper.findAll('[data-review-artifact]')).toHaveLength(0); expect(exportsFor(wrapper)).toHaveLength(0); expect(URL.revokeObjectURL).toHaveBeenCalled();
});

test('unmount cancels polling and in-flight acceptance; late results cannot start work', async () => {
  const wait = deferred(); const api = service(url => url.includes('/review-acceptance?') ? wait.promise : undefined); const wrapper = mounted(); await prepare(wrapper); await markAll(wrapper); await accept(wrapper); const pending = api.matching('/review-acceptance?')[0]; dispose(wrapper); expect(pending.options.signal.aborted).toBe(true); const amount = api.calls.length; wait.resolve(response(acceptedJob(JSON.parse(pending.options.body)))); await flushPromises(); await vi.advanceTimersByTimeAsync(10000); expect(api.calls).toHaveLength(amount);
});

test.each(['SOURCE_REVIEW_NO_LONGER_CURRENT', 'SOURCE_NO_LONGER_COMPLETE', 'SOURCE_PROFILE_UNSUPPORTED', 'REVIEW_NO_LONGER_CURRENT'])('%s invalidates source output until a new explicit source review arrives', async code => {
  let stale = false; const api = service(url => stale && url.includes(`/jobs/${JOB}?`) ? response({ error_code: code }, 409) : undefined);
  const wrapper = mounted(); await prepare(wrapper); await markAll(wrapper); stale = true; await button(wrapper, 'Recheck this job').trigger('click'); await flushPromises(); expect(wrapper.findAll('[data-artifact]')).toHaveLength(0); expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.text()).toContain('Re-inspect'); expect(button(wrapper, 'Generate source-bound').attributes('disabled')).toBeDefined(); await vi.advanceTimersByTimeAsync(5000); expect(posts(api)).toHaveLength(1);
});

test('unavailable currentness does not falsely claim mutation; explicit status retry never creates a new job', async () => {
  let unavailable = true; const api = service((url, options) => options.method !== 'POST' && url.includes(`/jobs/${JOB}?`) && unavailable ? response({ error_code: 'SOURCE_CURRENTNESS_UNAVAILABLE' }, 503) : undefined);
  const wrapper = mounted(); await prepare(wrapper); await button(wrapper, 'Recheck this job').trigger('click'); await flushPromises(); expect(wrapper.text()).toContain('could not be checked'); expect(wrapper.text()).not.toContain('no longer current'); expect(wrapper.findAll('[data-artifact]')).toHaveLength(0); unavailable = false; await button(wrapper, 'Recheck this job').trigger('click'); await flushPromises(); expect(wrapper.findAll('[data-artifact]')).toHaveLength(4); expect(posts(api)).toHaveLength(1);
});

test.each([
  ['mode', value => { value.mode = 'synthetic-development'; }], ['profile', value => { value.profile_id = 'fixed'; }], ['period', value => { value.period = '2024-02'; }], ['synthetic', value => { value.synthetic = false; }], ['employee count', value => { value.employee_count = 2; }], ['malformed part', value => { value.parts[0] = null; }], ['missing limitations', value => { delete value.limitations; }],
])('unsupported capability %s has no fallback', async (_, mutate) => {
  const value = capabilities(); mutate(value); const api = service(url => url.includes('/capabilities?') ? response(value) : undefined); const wrapper = mounted(); await flushPromises(); expect(button(wrapper, 'Generate source-bound').attributes('disabled')).toBeDefined(); expect(posts(api)).toHaveLength(0); expect(wrapper.find('[role="alert"]').exists()).toBe(true);
});

test.each([
  ['wrong source review', value => { value.source_review_id = 'other'; }], ['wrong source digest', value => { value.source_review_digest = 'ab'; }], ['missing envelope', value => { delete value.source_envelope_sha256; }], ['bad job', value => { value.job_id = '../path'; }], ['wrong period', value => { value.period = '2024-02'; }], ['wrong schema', value => { value.manifest.schema_version = 'form-t-synthetic-artifacts-v1'; }], ['wrong profile', value => { value.manifest.profile_id = 'fixed'; }], ['legal qualified', value => { value.manifest.legal_qualified = true; }], ['production qualified', value => { value.manifest.production_qualified = true; }], ['signature generated', value => { value.manifest.signature_generated = true; }], ['missing artifact', value => value.manifest.artifacts.pop()], ['duplicate artifact', value => { value.manifest.artifacts[3] = value.manifest.artifacts[0]; }], ['malformed artifact', value => { value.manifest.artifacts[0] = null; }], ['bad filename', value => { value.manifest.artifacts[0].file_name = '../private.pdf'; }], ['oversized artifact', value => { value.manifest.artifacts[0].byte_length = 17 * 1024 * 1024; }], ['bad MIME', value => { value.manifest.artifacts[0].mime_type = 'text/html'; }], ['missing preview', value => value.manifest.previews.pop()], ['wrong preview binding', value => { value.manifest.previews[0].source_artifact_sha256 = 'ff'.repeat(32); }], ['malformed preview', value => { value.manifest.previews[0] = null; }], ['wrong review pin', value => { value.manifest.set_pins.source_review_digest = 'ac'.repeat(32); }], ['wrong envelope pin', value => { value.manifest.set_pins.typed_fact_envelope_digest = 'ac'.repeat(32); }], ['wrong period pin', value => { value.manifest.set_pins.explicit_period = '2024-02'; }], ['missing currentness pin', value => { delete value.manifest.set_pins.source_currentness_reference_sha256; }], ['wrong renderer binding', value => { value.manifest.worker_pins_sha256 = 'ac'.repeat(32); }], ['bad native manifest', value => { value.manifest.native_baseline_manifest_sha256 = 'bad'; }], ['missing review', value => { delete value.review; }], ['bad revision', value => { value.review.revision = 0; }], ['wrong ack version', value => { value.review.acknowledgment_version = 'fixed-v1'; }], ['missing ack text', value => { value.review.acknowledgment_text = ''; }], ['malformed ledger', value => { value.review.ledger = [null]; }],
])('malformed job: %s cannot expose partial previews or acceptance', async (_, mutate) => {
  const value = job(); mutate(value); service((url, options) => options.method === 'POST' ? response(value, 202) : undefined); const wrapper = mounted(); await prepare(wrapper); expect(wrapper.findAll('[data-artifact]')).toHaveLength(0); expect(wrapper.findAll('a')).toHaveLength(0); expect(wrapper.find('[role="alert"]').exists()).toBe(true);
});

test.each([
  ['client partition', value => { value.review.receipt.client_partition_sha256 = 'aa'.repeat(32); }], ['job', value => { value.review.receipt.job_id = OTHER; }], ['period', value => { value.review.receipt.period = '2024-02'; }], ['source pin', value => { value.review.receipt.set_pins.source_review_id = 'other'; }], ['preview pin', value => { value.review.receipt.preview_set_sha256 = 'aa'.repeat(32); }], ['request identity', value => { value.review.receipt.request_id = OTHER; }], ['reviewed revision', value => { value.review.receipt.reviewed_revision = 0; }], ['revision jump', value => { value.review.revision = 3; }], ['reviewed IDs', value => { value.review.receipt.reviewed_artifact_ids.pop(); }], ['artifact bytes', value => { value.review.receipt.artifacts[0].byte_length++; }], ['preview bytes', value => { value.review.receipt.previews[0].byte_length++; }], ['identity qualification', value => { value.review.receipt.identity_qualified = true; }], ['legal qualification', value => { value.review.receipt.legal_qualified = true; }], ['receipt digest', value => { value.review.receipt.receipt_sha256 = ''; }],
])('mismatched acceptance %s cannot authorize exports', async (_, mutate) => {
  service((url, options, body) => { if (!url.includes('/review-acceptance?')) return; const value = acceptedJob(body); mutate(value); return response(value); }); const wrapper = mounted(); await prepare(wrapper); await markAll(wrapper); await accept(wrapper); await until(() => expect(wrapper.text()).toContain('Acceptance is unconfirmed')); expect(exportsFor(wrapper)).toHaveLength(0);
});

test('server-provided file paths/URLs never control preview or export destinations and text stays inert', async () => {
  service((url, options) => { if (options.method !== 'POST') return; const value = job(); value.manifest.artifacts.forEach(file => { file.path = '/private/file'; file.url = 'https://untrusted.invalid'; }); value.review.acknowledgment_text = '<img src=x onerror=alert(1)> Server declaration.'; return response(value, 202); });
  const wrapper = mounted(); await prepare(wrapper); expect(wrapper.html()).not.toContain('untrusted.invalid'); expect(wrapper.html()).not.toContain('/private/file'); expect(wrapper.findAll('img')).toHaveLength(0); expect(wrapper.text()).toContain('<img src=x onerror=alert(1)>');
});

test('an accepted response without an explicit local four-file acceptance cannot authorize export', async () => {
  service((url, options) => options.method === 'POST' ? response(acceptedJob({ request_id: OTHER }), 202) : undefined); const wrapper = mounted(); await prepare(wrapper); expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('[data-artifact]')).toHaveLength(0); expect(wrapper.text()).toContain('explicitly reviewed source set');
});

test('changed snapshot resets viewed states, marks and declaration without accepting replacement', async () => {
  service((url, options) => { if (options.method || !url.includes(`/jobs/${JOB}?`)) return; const value = job(); value.review.snapshot_sha256 = 'fa'.repeat(32); value.review.revision = 3; return response(value); });
  const wrapper = mounted(); await prepare(wrapper); await markAll(wrapper); await button(wrapper, 'Recheck this job').trigger('click'); await flushPromises(); expect(wrapper.findAll('[data-review-artifact]').every(input => !input.element.checked && input.attributes('disabled') !== undefined)).toBe(true); expect(wrapper.find('[data-review-declaration]').element.checked).toBe(false); expect(wrapper.text()).toContain('review snapshot changed'); expect(exportsFor(wrapper)).toHaveLength(0);
});

test('failed and disabled service outcomes stay explicit, never invoke the fixed fixture path, and stop polling', async () => {
  let failed = false; const api = service((url, options) => options.method === 'POST' ? response({ error_code: 'SOURCE_OUTPUT_DISABLED' }, 503) : failed && url.includes(`/jobs/${JOB}?`) ? response(job('failed')) : undefined);
  const wrapper = mounted(); await prepare(wrapper); expect(wrapper.text()).toContain('disabled in this environment'); expect(exportsFor(wrapper)).toHaveLength(0); await vi.advanceTimersByTimeAsync(5000); expect(posts(api)).toHaveLength(1); expect(api.calls.every(call => call.url.startsWith(ROOT))).toBe(true);
});
