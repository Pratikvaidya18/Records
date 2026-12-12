import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import FormTSyntheticPreview from '../src/FormTSyntheticPreview.vue';

const FIXTURE = 'form-t-known-synthetic-v1';
const JOB = 'a784ff52-770f-4f99-b281-5fbc28eaf151';
const OTHER_JOB = 'f724ee23-77af-41a9-8252-150d2f9c91bb';
const capabilities = () => ({ enabled: true, mode: 'synthetic-development', fixture_id: FIXTURE, period: '2024-02', parts: ['part-i', 'part-ii'].map(part_id => ({ part_id, formats: ['xlsx', 'pdf'] })) });
const ACKNOWLEDGMENT_VERSION = 'form-t-synthetic-four-file-review-v1';
const ARTIFACT_SET = 'cd'.repeat(32), PREVIEW_SET = 'ef'.repeat(32), SNAPSHOT = '12'.repeat(32);
const manifest = () => {
  const artifacts = ['part-i', 'part-ii'].flatMap(part_id => ['xlsx', 'pdf'].map(format => ({ artifact_id: `${part_id}-${format}`, part_id, format, file_name: `synthetic-form-t-${part_id}.${format}`, mime_type: format === 'pdf' ? 'application/pdf' : 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', byte_length: 1200, sha256: 'ab'.repeat(32) })));
  return { synthetic: true, period: '2024-02', artifacts, artifact_set_sha256: ARTIFACT_SET, preview_set_sha256: PREVIEW_SET,
    set_pins: { period: '2024-02', fixture_id: FIXTURE, renderer: 'development-renderer-v1', source_sha256: '34'.repeat(32) },
    previews: artifacts.map(file => ({ artifact_id: file.artifact_id, file_name: `${file.artifact_id}.png`, mime_type: 'image/png', byte_length: 2400, sha256: '56'.repeat(32), source_artifact_sha256: file.sha256 })),
  };
};
const review = (state = 'pending') => ({ state, revision: state === 'accepted' ? 2 : 1, snapshot_sha256: SNAPSHOT, acknowledgment_version: ACKNOWLEDGMENT_VERSION,
  acknowledgment_text: 'I reviewed all four synthetic files and accept this exact set for development-only export. This is not statutory approval or a signature.',
  ...(state === 'accepted' ? { receipt: { receipt_id: 'd2e60494-c0fd-4754-a0cf-39f67fd2be99', receipt_sha256: '78'.repeat(32), accepted_at: '2026-10-18T09:00:00Z', artifact_set_sha256: ARTIFACT_SET, review_snapshot_sha256: SNAPSHOT, client_partition_sha256: '90'.repeat(32), identity_qualified: false, legal_qualified: false } } : {}),
});
const job = (status = 'running', extra = {}) => ({ job_id: JOB, status, synthetic: true, fixture_id: FIXTURE, period: '2024-02', ...(status === 'ready' ? { manifest: manifest(), review: review() } : {}), ...extra });
const acceptedJob = extra => job('ready', { review: review('accepted'), ...extra });
const response = (body, status = 200) => ({ ok: status >= 200 && status < 300, status, json: async () => structuredClone(body) });
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const wrappers = [];
const mounted = (props = {}) => { const wrapper = mount(FormTSyntheticPreview, { props: { clientId: 'synthetic-demo', ...props } }); wrappers.push(wrapper); return wrapper; };
const dispose = wrapper => { wrappers.splice(wrappers.indexOf(wrapper), 1); wrapper.unmount(); };
const generate = async wrapper => { await button(wrapper, 'Generate').trigger('click'); await flushPromises(); };
const tick = async () => { await vi.advanceTimersByTimeAsync(1000); await flushPromises(); };
const methods = () => fetch.mock.calls.filter(([, options]) => options?.method === 'POST');
const acceptances = () => methods().filter(([url]) => url.includes('/review-acceptance?'));
const exportsFor = wrapper => wrapper.findAll('a[download]');
const markAll = async wrapper => { for (const checkbox of wrapper.findAll('[data-review-artifact]')) await checkbox.setValue(true); };
const declare = async wrapper => wrapper.find('[data-review-declaration]').setValue(true);
const accept = async wrapper => { await button(wrapper, 'Accept reviewed set').trigger('click'); await flushPromises(); };
const reviewAll = async wrapper => { await markAll(wrapper); await declare(wrapper); };
const recheck = async wrapper => { await button(wrapper, 'Recheck reviewed set').trigger('click'); await flushPromises(); };
function mockService(handler = () => response(job('ready'), 202)) {
  vi.stubGlobal('fetch', vi.fn(async (url, options) => url.includes('/capabilities?') ? response(capabilities()) : handler(url, options)));
}
beforeEach(() => { vi.useFakeTimers(); });
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.clearAllTimers(); vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

test('labels the fixed synthetic scope and checks capability without rendering or posting on mount', async () => {
  mockService(); const wrapper = mounted(); await flushPromises();
  expect(fetch).toHaveBeenCalledTimes(1); expect(fetch.mock.calls[0][0]).toBe('/api/form-t-synthetic/capabilities?client_id=synthetic-demo');
  expect(methods()).toHaveLength(0); expect(wrapper.findAll('a')).toHaveLength(0);
  expect(wrapper.text()).toContain('Known synthetic example, one employee, February 2024; not your uploaded batch.');
  expect(wrapper.text()).toContain('Not legally qualified or signed.'); expect(wrapper.text()).toContain('Part I 26%; Part II 34%');
  expect(wrapper.text()).toContain('small text'); expect(button(wrapper, 'Generate').attributes('disabled')).toBeUndefined();
  expect(fetch.mock.calls.every(([url]) => url.startsWith('/api/form-t-synthetic/'))).toBe(true);
});

test('submits only the fixed fixture, period, and a fresh UUID then polls until all four review previews are ready', async () => {
  let reads = 0; mockService((url, options) => response(options?.method === 'POST' ? job() : ++reads === 1 ? job() : job('ready'), options?.method === 'POST' ? 202 : 200));
  const wrapper = mounted({ clientId: 'client & synthetic' }); await flushPromises(); await generate(wrapper);
  const [url, options] = methods()[0]; expect(url).toBe('/api/form-t-synthetic/jobs?client_id=client%20%26%20synthetic');
  expect(options.headers).toEqual({ 'Content-Type': 'application/json' });
  expect(JSON.parse(options.body)).toEqual({ fixture_id: FIXTURE, period: '2024-02', request_id: expect.stringMatching(/^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/i) });
  expect(wrapper.findAll('a')).toHaveLength(0); expect(wrapper.text()).toContain('generating and validating both parts');
  await tick(); expect(wrapper.findAll('a')).toHaveLength(0); await tick();
  expect(reads).toBe(2); expect(wrapper.findAll('a')).toHaveLength(4);
  expect(exportsFor(wrapper)).toHaveLength(0);
  expect(wrapper.findAll('img')).toHaveLength(4);
  for (const link of wrapper.findAll('a')) { expect(link.attributes('href')).toMatch(new RegExp(`^/api/form-t-synthetic/jobs/${JOB}/previews/part-ii?-(xlsx|pdf)\\?client_id=client%20%26%20synthetic$`)); expect(link.attributes('target')).toBe('_blank'); expect(link.attributes('rel')).toBe('noopener noreferrer'); }
  expect(wrapper.text()).toContain('Four synthetic files are ready'); expect(wrapper.text()).toContain('1200 bytes');
  await vi.advanceTimersByTimeAsync(5000); expect(reads).toBe(2); expect(methods()).toHaveLength(1);
});

test('accepts a ready submission and ignores server-provided download URLs', async () => {
  const ready = job('ready'); ready.manifest.artifacts.forEach(file => { file.url = 'https://untrusted.invalid/private'; file.path = '/tmp/private'; });
  mockService(() => response(ready, 202)); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(wrapper.findAll('a')).toHaveLength(4); expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.html()).not.toContain('untrusted.invalid'); expect(wrapper.html()).not.toContain('/tmp/private');
  await tick(); expect(fetch).toHaveBeenCalledTimes(2);
});

test('repeated generation clicks cannot send duplicate POSTs while submission or polling is pending', async () => {
  let resolvePost; mockService((url, options) => options?.method === 'POST' ? new Promise(resolve => { resolvePost = resolve; }) : response(job()));
  const wrapper = mounted(); await flushPromises(); const generateButton = button(wrapper, 'Generate').element;
  generateButton.dispatchEvent(new MouseEvent('click')); generateButton.dispatchEvent(new MouseEvent('click')); await flushPromises();
  expect(methods()).toHaveLength(1); resolvePost(response(job(), 202)); await flushPromises();
  button(wrapper, 'Generating').element.dispatchEvent(new MouseEvent('click')); await flushPromises();
  expect(methods()).toHaveLength(1); await tick(); expect(methods()).toHaveLength(1);
});

test.each([
  ['disabled', { enabled: false }, 'disabled in this environment'],
  ['wrong mode', { ...capabilities(), mode: 'production' }, 'does not advertise'],
  ['wrong fixture', { ...capabilities(), fixture_id: 'uploaded-batch' }, 'does not advertise'],
  ['wrong period', { ...capabilities(), period: '2026-10' }, 'does not advertise'],
  ['missing part', { ...capabilities(), parts: capabilities().parts.slice(0, 1) }, 'does not advertise'],
])('capability %s blocks generation without a fallback', async (_, result, message) => {
  vi.stubGlobal('fetch', vi.fn(async () => response(result))); const wrapper = mounted(); await flushPromises();
  expect(wrapper.text()).toContain(message); expect(button(wrapper, 'Generate').attributes('disabled')).toBeDefined(); expect(wrapper.findAll('a')).toHaveLength(0); expect(methods()).toHaveLength(0);
});

test('an availability failure can be explicitly retried, with no automatic job submission', async () => {
  let failed = true; vi.stubGlobal('fetch', vi.fn(async () => { if (failed) throw Error('Connection interrupted'); return response(capabilities()); }));
  const wrapper = mounted(); await flushPromises(); expect(wrapper.find('[role="alert"]').text()).toContain('Connection interrupted');
  failed = false; await button(wrapper, 'Check availability again').trigger('click'); await flushPromises();
  expect(button(wrapper, 'Generate').attributes('disabled')).toBeUndefined(); expect(methods()).toHaveLength(0);
});

test('empty client has no network requests and disabled prop prevents submission without blocking capability read', async () => {
  mockService(); const wrapper = mounted({ clientId: '', disabled: true }); await flushPromises(); expect(fetch).not.toHaveBeenCalled();
  expect(wrapper.text()).toContain('Choose a development client'); await wrapper.setProps({ clientId: 'new-client' }); await flushPromises();
  expect(fetch).toHaveBeenCalledTimes(1); expect(button(wrapper, 'Generate').attributes('disabled')).toBeDefined();
  await wrapper.setProps({ disabled: false }); await generate(wrapper); expect(methods()).toHaveLength(1);
});

test('a late capability response from an old client is aborted and cannot enable the new context', async () => {
  let releaseOld; vi.stubGlobal('fetch', vi.fn(async url => url.includes('client_id=old') ? new Promise(resolve => { releaseOld = resolve; }) : response({ enabled: false })));
  const wrapper = mounted({ clientId: 'old' }); const oldSignal = fetch.mock.calls[0][1].signal;
  await wrapper.setProps({ clientId: 'new' }); await flushPromises(); expect(oldSignal.aborted).toBe(true);
  releaseOld(response(capabilities())); await flushPromises(); expect(wrapper.text()).toContain('disabled in this environment'); expect(button(wrapper, 'Generate').attributes('disabled')).toBeDefined(); expect(methods()).toHaveLength(0);
});

test('client changes during submission abort and discard old ready files, even if the fetch mock ignores abort', async () => {
  let releasePost; mockService(() => new Promise(resolve => { releasePost = resolve; }));
  const wrapper = mounted({ clientId: 'old' }); await flushPromises(); await generate(wrapper); const oldSignal = methods()[0][1].signal;
  await wrapper.setProps({ clientId: 'new' }); await flushPromises(); expect(oldSignal.aborted).toBe(true);
  releasePost(response(job('ready'), 202)); await flushPromises(); expect(wrapper.findAll('a')).toHaveLength(0); expect(button(wrapper, 'Generate').attributes('disabled')).toBeUndefined(); await tick(); expect(methods()).toHaveLength(1);
});

test('late status from an old client cannot replace a new client job or its exact download ownership', async () => {
  let releaseRead; mockService((url, options) => options?.method === 'POST' ? response(url.includes('client_id=new') ? job('ready', { job_id: OTHER_JOB }) : job(), 202) : new Promise(resolve => { releaseRead = resolve; }));
  const wrapper = mounted({ clientId: 'old' }); await flushPromises(); await generate(wrapper); await tick();
  const oldRead = fetch.mock.calls.find(([url]) => url.includes(`/jobs/${JOB}?`));
  await wrapper.setProps({ clientId: 'new' }); await flushPromises(); expect(oldRead[1].signal.aborted).toBe(true); await generate(wrapper);
  releaseRead(response(job('ready'))); await flushPromises(); expect(wrapper.findAll('a')).toHaveLength(4);
  expect(wrapper.findAll('a').every(link => link.attributes('href').includes(`/jobs/${OTHER_JOB}/`) && link.attributes('href').endsWith('client_id=new'))).toBe(true);
});

test('changing a client clears existing ready links immediately', async () => {
  mockService(); const wrapper = mounted(); await flushPromises(); await generate(wrapper); expect(wrapper.findAll('a')).toHaveLength(4);
  await wrapper.setProps({ clientId: '' }); expect(wrapper.findAll('a')).toHaveLength(0); await tick(); expect(methods()).toHaveLength(1);
});

test('unmount aborts pending submission and prevents any polling after a late running response', async () => {
  let releasePost; mockService(() => new Promise(resolve => { releasePost = resolve; }));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); const signal = methods()[0][1].signal; dispose(wrapper);
  expect(signal.aborted).toBe(true); releasePost(response(job(), 202)); await flushPromises(); await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(2);
});

test('unmount aborts an in-flight status read and never schedules another poll', async () => {
  let releaseRead; mockService((url, options) => options?.method === 'POST' ? response(job(), 202) : new Promise(resolve => { releaseRead = resolve; }));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await tick(); const signal = fetch.mock.calls.at(-1)[1].signal; dispose(wrapper);
  expect(signal.aborted).toBe(true); releaseRead(response(job())); await flushPromises(); await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(3);
});

test('unmount clears a scheduled poll before it can read the job', async () => {
  mockService(() => response(job(), 202)); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  dispose(wrapper); await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(2);
});

test('unmount aborts a pending capability read without accepting its late response', async () => {
  let release; vi.stubGlobal('fetch', vi.fn(async () => new Promise(resolve => { release = resolve; })));
  const wrapper = mounted(); const signal = fetch.mock.calls[0][1].signal; dispose(wrapper); expect(signal.aborted).toBe(true);
  release(response(capabilities())); await flushPromises(); await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(1);
});

test.each([
  ['missing file', value => value.artifacts.pop()],
  ['duplicate pair', value => { value.artifacts[3] = { ...value.artifacts[0] }; }],
  ['wrong part', value => { value.artifacts[0].part_id = 'part-iii'; }],
  ['wrong artifact id', value => { value.artifacts[0].artifact_id = '../../secret'; }],
  ['wrong MIME', value => { value.artifacts[0].mime_type = 'text/html'; }],
  ['zero bytes', value => { value.artifacts[0].byte_length = 0; }],
  ['invalid hash', value => { value.artifacts[0].sha256 = 'unknown'; }],
  ['path filename', value => { value.artifacts[0].file_name = '../private.xlsx'; }],
  ['wrong extension', value => { value.artifacts[0].file_name = 'form.html'; }],
  ['non-synthetic manifest', value => { value.synthetic = false; }],
  ['wrong manifest period', value => { value.period = '2026-10'; }],
])('ready manifest with %s has no partial or unsafe download links', async (_, mutate) => {
  const ready = job('ready'); mutate(ready.manifest); mockService(() => response(ready, 202));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); expect(wrapper.findAll('a')).toHaveLength(0); expect(wrapper.find('[role="alert"]').text()).toContain('Downloads remain blocked');
  expect(button(wrapper, 'Retry status')).toBeDefined(); await vi.advanceTimersByTimeAsync(5000); expect(methods()).toHaveLength(1); expect(fetch).toHaveBeenCalledTimes(2);
});

test.each([
  [409, 'renderer is busy'], [429, 'limit for this local service session was reached'], [503, 'disabled or unavailable'],
])('HTTP %s submission rejection is explicit and never silently retried', async (status, message) => {
  mockService(() => response({ error: 'service rejection' }, status)); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(wrapper.find('[role="alert"]').text()).toContain(message); expect(wrapper.findAll('a')).toHaveLength(0);
  await vi.advanceTimersByTimeAsync(10000); expect(methods()).toHaveLength(1); expect(button(wrapper, 'Check availability again')).toBeDefined();
});

test('the retained-job session cap does not imply that waiting will release capacity', async () => {
  mockService(() => response({ error_code: 'SESSION_JOB_LIMIT' }, 429));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(wrapper.find('[role="alert"]').text()).toBe('The synthetic preview limit for this local service session was reached.');
  expect(wrapper.text()).not.toContain('Try again later'); expect(wrapper.findAll('a')).toHaveLength(0);
  await vi.advanceTimersByTimeAsync(5000); expect(methods()).toHaveLength(1);
});

test('a pipeline-currentness 409 is distinct from renderer busy and blocks downloads without another POST', async () => {
  mockService((url, options) => options?.method === 'POST' ? response(job(), 202) : response({ error_code: 'PIPELINE_NO_LONGER_CURRENT' }, 409));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await tick();
  const alert = wrapper.find('[role="alert"]').text();
  expect(alert).toContain('The synthetic pipeline has changed'); expect(alert).toContain('no longer matches the current pipeline'); expect(alert).toContain('downloads are blocked'); expect(alert).not.toContain('renderer is busy');
  expect(wrapper.findAll('a')).toHaveLength(0); expect(button(wrapper, 'Retry status')).toBeDefined();
  await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(3); expect(methods()).toHaveLength(1);
});

test('a renderer-busy 409 keeps the explicit busy message for the POST rejection', async () => {
  mockService(() => response({ error_code: 'RENDERER_BUSY' }, 409));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(wrapper.find('[role="alert"]').text()).toContain('The synthetic renderer is busy');
  expect(wrapper.text()).not.toContain('pipeline has changed'); expect(wrapper.findAll('a')).toHaveLength(0); expect(methods()).toHaveLength(1);
});

test('a lost POST response offers only a deliberate idempotent submission retry with the same request ID', async () => {
  let lost = true; mockService(() => { if (lost) throw Error('Connection lost'); return response(job('ready'), 202); });
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); const firstRequest = JSON.parse(methods()[0][1].body);
  expect(wrapper.text()).toContain('submission outcome is unknown'); expect(button(wrapper, 'Generate').attributes('disabled')).toBeDefined();
  await vi.advanceTimersByTimeAsync(5000); expect(methods()).toHaveLength(1); lost = false;
  await button(wrapper, 'Retry submission').trigger('click'); await flushPromises(); expect(JSON.parse(methods()[1][1].body)).toEqual(firstRequest); expect(wrapper.findAll('a')).toHaveLength(4);
});

test('a status failure retains its job and explicit retry sends only a guarded GET', async () => {
  let offline = true, releaseRead; mockService((url, options) => options?.method === 'POST' ? response(job(), 202) : offline ? response({ error: 'Temporarily offline' }, 503) : new Promise(resolve => { releaseRead = resolve; }));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await tick();
  expect(wrapper.text()).toContain('Retry status checks this same job'); expect(button(wrapper, 'Generate').attributes('disabled')).toBeDefined();
  await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(3); offline = false;
  const retry = button(wrapper, 'Retry status').element; retry.dispatchEvent(new MouseEvent('click')); retry.dispatchEvent(new MouseEvent('click')); await flushPromises();
  expect(fetch).toHaveBeenCalledTimes(4); expect(fetch.mock.calls.at(-1)[0]).toBe(`/api/form-t-synthetic/jobs/${JOB}?client_id=synthetic-demo`);
  releaseRead(response(job('ready'))); await flushPromises(); expect(methods()).toHaveLength(1); expect(wrapper.findAll('a')).toHaveLength(4);
});

test('terminal generation failure stops polling and a deliberate new generation uses a new request ID', async () => {
  let attempt = 0; mockService((url, options) => options?.method === 'POST' ? response(++attempt === 1 ? job() : job('ready', { job_id: OTHER_JOB }), 202) : response(job('failed', { error_code: 'artifact_validation_failed' })));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await tick();
  expect(wrapper.text()).toContain('Synthetic generation failed (artifact_validation_failed)'); expect(wrapper.findAll('a')).toHaveLength(0);
  await vi.advanceTimersByTimeAsync(10000); expect(fetch).toHaveBeenCalledTimes(3); await generate(wrapper);
  expect(JSON.parse(methods()[0][1].body).request_id).not.toBe(JSON.parse(methods()[1][1].body).request_id); expect(wrapper.findAll('a')).toHaveLength(4);
});

test('an unavailable job stops polling and allows a deliberate new generation instead of a dead-end retry', async () => {
  mockService((url, options) => options?.method === 'POST' ? response(job(), 202) : response({ error: 'Unavailable' }, 404));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await tick();
  expect(wrapper.text()).toContain('no longer available'); expect(button(wrapper, 'Generate').attributes('disabled')).toBeUndefined(); expect(button(wrapper, 'Retry status')).toBeUndefined();
  await vi.advanceTimersByTimeAsync(5000); expect(methods()).toHaveLength(1); expect(fetch).toHaveBeenCalledTimes(3);
});

test('unavailable secure request IDs fail before POST and do not offer a nonfunctional retry', async () => {
  mockService(); vi.stubGlobal('crypto', {}); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(wrapper.text()).toContain('Secure request IDs are unavailable'); expect(methods()).toHaveLength(0); expect(button(wrapper, 'Retry submission')).toBeUndefined(); expect(button(wrapper, 'Generate').attributes('disabled')).toBeUndefined();
});

test.each([
  ['different job', { job_id: OTHER_JOB }], ['non-UUID job', { job_id: '../other' }], ['wrong period', { period: '2026-10' }], ['real data', { synthetic: false }], ['wrong client', { client_id: 'another-client' }], ['wrong fixture', { fixture_id: 'uploaded-batch' }],
])('a status result for %s cannot publish downloads', async (_, extra) => {
  mockService((url, options) => response(options?.method === 'POST' ? job() : job('ready', extra), options?.method === 'POST' ? 202 : 200));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await tick();
  expect(wrapper.findAll('a')).toHaveLength(0); expect(wrapper.find('[role="alert"]').text()).toContain('did not match this synthetic preview'); expect(button(wrapper, 'Retry status')).toBeDefined(); expect(methods()).toHaveLength(1);
});

test('shows the exact four filenames, formats, hashes, sizes, period, provenance pins and set digests without exports', async () => {
  const ready = job('ready'); ready.manifest.previews.forEach(preview => { preview.url = 'https://unsafe.invalid'; preview.path = '/tmp/unsafe'; });
  mockService(() => response(ready)); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(wrapper.findAll('[data-review-artifact]')).toHaveLength(4); expect(wrapper.findAll('img')).toHaveLength(4); expect(exportsFor(wrapper)).toHaveLength(0);
  for (const file of ready.manifest.artifacts) { const article = wrapper.find(`[data-review-artifact="${file.artifact_id}"]`).element.closest('article'); expect(article.textContent).toContain(file.file_name); expect(article.textContent).toContain(file.format.toUpperCase()); expect(article.textContent).toContain(file.sha256); expect(article.textContent).toContain('1200 bytes'); }
  expect(wrapper.text()).toContain(ARTIFACT_SET); expect(wrapper.text()).toContain(PREVIEW_SET); expect(wrapper.text()).toContain(SNAPSHOT); expect(wrapper.text()).toContain('development-renderer-v1'); expect(wrapper.text()).toContain('February 2024 (2024-02)');
  expect(wrapper.text()).toContain(review().acknowledgment_text); expect(wrapper.text()).toContain('does not establish qualified identity, statutory approval or a signature'); expect(wrapper.html()).not.toContain('unsafe.invalid'); expect(wrapper.html()).not.toContain('/tmp/unsafe');
  await vi.advanceTimersByTimeAsync(5000); expect(methods()).toHaveLength(1); expect(acceptances()).toHaveLength(0);
});

test('acceptance needs all four distinct review marks plus an explicit development-only declaration', async () => {
  mockService(); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeDefined(); await declare(wrapper);
  for (const checkbox of wrapper.findAll('[data-review-artifact]').slice(0, 3)) await checkbox.setValue(true);
  expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeDefined(); await wrapper.findAll('[data-review-artifact]')[3].setValue(true);
  expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeUndefined(); await wrapper.find('[data-review-declaration]').setValue(false);
  expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeDefined(); expect(acceptances()).toHaveLength(0); expect(exportsFor(wrapper)).toHaveLength(0);
});

test('explicit acceptance posts the strict snapshot-bound payload and only then publishes four exact export links', async () => {
  mockService((url) => response(url.includes('/review-acceptance?') ? acceptedJob() : job('ready')));
  const wrapper = mounted({ clientId: 'client & synthetic' }); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper);
  expect(acceptances()).toHaveLength(1); const [url, options] = acceptances()[0];
  expect(url).toBe(`/api/form-t-synthetic/jobs/${JOB}/review-acceptance?client_id=client%20%26%20synthetic`); expect(options.headers).toEqual({ 'Content-Type': 'application/json' });
  expect(JSON.parse(options.body)).toEqual({ request_id: expect.stringMatching(/^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/i), artifact_set_sha256: ARTIFACT_SET, review_snapshot_sha256: SNAPSHOT, acknowledgment_version: ACKNOWLEDGMENT_VERSION, reviewed_artifact_ids: ['part-i-xlsx', 'part-i-pdf', 'part-ii-xlsx', 'part-ii-pdf'], declaration: true });
  expect(exportsFor(wrapper)).toHaveLength(4); expect(exportsFor(wrapper).map(link => link.text())).toEqual(['Download Part I XLSX', 'Download Part I PDF', 'Download Part II XLSX', 'Download Part II PDF']);
  for (const link of exportsFor(wrapper)) { expect(link.attributes('href')).toMatch(new RegExp(`^/api/form-t-synthetic/jobs/${JOB}/files/part-ii?-(xlsx|pdf)\\?client_id=client%20%26%20synthetic$`)); expect(link.attributes('download')).toMatch(/^synthetic-form-t-part-ii?\.(xlsx|pdf)$/); }
  expect(wrapper.text()).toContain('accepted for development-only export'); expect(wrapper.text()).toContain('review revision 2'); expect(wrapper.text()).toContain(review('accepted').receipt.receipt_id); expect(wrapper.text()).toContain(review('accepted').receipt.receipt_sha256);
  expect(fetch.mock.calls.every(([url]) => !url.includes('/files/') && !url.includes('/previews/'))).toBe(true); expect(button(wrapper, 'Accept reviewed set')).toBeUndefined();
});

test('repeated acceptance clicks do not duplicate its POST and cannot edit the bound review while pending', async () => {
  let release; mockService(url => url.includes('/review-acceptance?') ? new Promise(resolve => { release = resolve; }) : response(job('ready')));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper);
  const acceptButton = button(wrapper, 'Accept reviewed set').element; acceptButton.dispatchEvent(new MouseEvent('click')); acceptButton.dispatchEvent(new MouseEvent('click')); await flushPromises();
  expect(acceptances()).toHaveLength(1); expect(exportsFor(wrapper)).toHaveLength(0); expect(button(wrapper, 'Generate').attributes('disabled')).toBeDefined(); expect(button(wrapper, 'Recheck reviewed set').attributes('disabled')).toBeDefined(); expect(wrapper.findAll('input').every(input => input.attributes('disabled') !== undefined)).toBe(true);
  release(response(acceptedJob())); await flushPromises(); expect(exportsFor(wrapper)).toHaveLength(4);
});

test('a lost acceptance response retries the identical body and secure request ID without automatic retry', async () => {
  let lost = true; mockService(url => { if (url.includes('/review-acceptance?')) { if (lost) throw Error('Connection interrupted'); return response(acceptedJob()); } return response(job('ready')); });
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper);
  const firstBody = acceptances()[0][1].body; expect(wrapper.text()).toContain('Acceptance is unconfirmed'); expect(exportsFor(wrapper)).toHaveLength(0); expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeDefined();
  await vi.advanceTimersByTimeAsync(10000); expect(acceptances()).toHaveLength(1); lost = false; await button(wrapper, 'Retry acceptance').trigger('click'); await flushPromises();
  expect(acceptances()).toHaveLength(2); expect(acceptances()[1][1].body).toBe(firstBody); expect(exportsFor(wrapper)).toHaveLength(4);
});

test('an unreadable acceptance response preserves the same request identity for explicit retry', async () => {
  let unreadable = true; mockService(url => url.includes('/review-acceptance?') ? unreadable ? { ok: true, status: 200, json: async () => { throw Error('incomplete body'); } } : response(acceptedJob()) : response(job('ready')));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); const firstBody = acceptances()[0][1].body;
  expect(exportsFor(wrapper)).toHaveLength(0); unreadable = false; await button(wrapper, 'Retry acceptance').trigger('click'); await flushPromises(); expect(acceptances()[1][1].body).toBe(firstBody); expect(exportsFor(wrapper)).toHaveLength(4);
});

test('status can establish an interrupted acceptance only for the identical reviewed snapshot and next revision', async () => {
  mockService((url, options) => { if (url.includes('/review-acceptance?')) throw Error('lost'); return response(options?.method === 'POST' ? job('ready') : acceptedJob()); });
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); expect(exportsFor(wrapper)).toHaveLength(0);
  await recheck(wrapper); expect(exportsFor(wrapper)).toHaveLength(4); expect(acceptances()).toHaveLength(1); expect(button(wrapper, 'Retry acceptance')).toBeUndefined();
});

test('an interrupted status recheck does not discard an interrupted acceptance request identity', async () => {
  let offline = true, acceptLost = true;
  mockService((url, options) => { if (url.includes('/review-acceptance?')) { if (acceptLost) throw Error('lost acceptance'); return response(acceptedJob()); } if (options?.method !== 'POST' && offline) throw Error('lost status'); return response(job('ready')); });
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); const body = acceptances()[0][1].body;
  await recheck(wrapper); expect(exportsFor(wrapper)).toHaveLength(0); offline = false; await button(wrapper, 'Retry status').trigger('click'); await flushPromises();
  acceptLost = false; await button(wrapper, 'Retry acceptance').trigger('click'); await flushPromises(); expect(acceptances()[1][1].body).toBe(body); expect(exportsFor(wrapper)).toHaveLength(4);
});

test.each([
  ['review revision', ready => { ready.review.revision++; }],
  ['review snapshot', ready => { ready.review.snapshot_sha256 = 'aa'.repeat(32); }],
  ['artifact digest', ready => { ready.manifest.artifact_set_sha256 = 'aa'.repeat(32); }],
  ['preview digest', ready => { ready.manifest.preview_set_sha256 = 'aa'.repeat(32); }],
  ['provenance pin', ready => { ready.manifest.set_pins.renderer = 'changed-renderer'; }],
  ['file metadata', ready => { ready.manifest.artifacts[0].byte_length++; }],
  ['preview metadata', ready => { ready.manifest.previews[0].byte_length++; }],
  ['declaration text', ready => { ready.review.acknowledgment_text += ' New revision.'; }],
])('a changed %s clears all local review marks and declaration without accepting the replacement', async (_, mutate) => {
  const changed = job('ready'); mutate(changed); mockService((url, options) => response(options?.method === 'POST' ? job('ready') : changed));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await recheck(wrapper);
  expect(wrapper.findAll('input').every(input => input.element.checked === false)).toBe(true); expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeDefined(); expect(wrapper.text()).toContain('Review all four files and the declaration again'); expect(exportsFor(wrapper)).toHaveLength(0); expect(acceptances()).toHaveLength(0);
});

test('a changed snapshot after interrupted acceptance cannot reuse the old approval or request identity', async () => {
  const changed = job('ready'); changed.review.snapshot_sha256 = 'aa'.repeat(32); changed.review.revision = 3;
  mockService((url, options) => { if (url.includes('/review-acceptance?')) throw Error('lost'); return response(options?.method === 'POST' ? job('ready') : changed); });
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); const oldBody = JSON.parse(acceptances()[0][1].body);
  await recheck(wrapper); expect(button(wrapper, 'Retry acceptance')).toBeUndefined(); expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('input').every(input => !input.element.checked)).toBe(true);
  await reviewAll(wrapper); await accept(wrapper); const newBody = JSON.parse(acceptances()[1][1].body); expect(newBody.request_id).not.toBe(oldBody.request_id); expect(newBody.review_snapshot_sha256).toBe(changed.review.snapshot_sha256);
});

test('a status refresh with unchanged content preserves marks even when arrays and provenance keys reorder', async () => {
  const reordered = job('ready'); reordered.manifest.artifacts.reverse(); reordered.manifest.previews.reverse(); reordered.manifest.set_pins = Object.fromEntries(Object.entries(reordered.manifest.set_pins).reverse());
  mockService((url, options) => response(options?.method === 'POST' ? job('ready') : reordered)); const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await recheck(wrapper);
  expect(wrapper.findAll('input').every(input => input.element.checked)).toBe(true); expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeUndefined(); expect(exportsFor(wrapper)).toHaveLength(0);
});

test.each(['acceptance', 'status'])('REVIEW_NO_LONGER_CURRENT from %s clears review and exports permanently until new generation', async (route) => {
  mockService((url, options) => response((route === 'acceptance' && url.includes('/review-acceptance?')) || (route === 'status' && options?.method !== 'POST') ? { error_code: 'REVIEW_NO_LONGER_CURRENT' } : job('ready'), (route === 'acceptance' && url.includes('/review-acceptance?')) || (route === 'status' && options?.method !== 'POST') ? 409 : 200));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); if (route === 'acceptance') await accept(wrapper); else await recheck(wrapper);
  expect(wrapper.text()).toContain('Review marks and exports have been cleared'); expect(wrapper.text()).toContain('Generate a new synthetic example'); expect(wrapper.findAll('input')).toHaveLength(0); expect(wrapper.findAll('a')).toHaveLength(0); expect(button(wrapper, 'Retry status')).toBeUndefined(); expect(button(wrapper, 'Retry acceptance')).toBeUndefined(); expect(button(wrapper, 'Generate').attributes('disabled')).toBeUndefined();
});

test('ready plus invalidated review clears an existing accepted set and never revives it by polling', async () => {
  mockService((url, options) => response(options?.method === 'POST' ? acceptedJob() : job('ready', { review: { ...review(), state: 'invalidated', revision: 3, invalidation_reason: 'changed pipeline' } })));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); expect(exportsFor(wrapper)).toHaveLength(4); await recheck(wrapper);
  expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('input')).toHaveLength(0); expect(wrapper.text()).toContain('no longer current'); const calls = fetch.mock.calls.length; await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(calls);
});

test.each([
  ['different snapshot', ready => { ready.review.snapshot_sha256 = 'aa'.repeat(32); ready.review.receipt.review_snapshot_sha256 = ready.review.snapshot_sha256; }],
  ['different revision', ready => { ready.review.revision = 4; }],
  ['different file set', ready => { ready.manifest.artifact_set_sha256 = 'aa'.repeat(32); ready.review.receipt.artifact_set_sha256 = ready.manifest.artifact_set_sha256; }],
  ['different file metadata', ready => { ready.manifest.artifacts[0].byte_length++; }],
  ['different preview metadata', ready => { ready.manifest.previews[0].byte_length++; }],
])('acceptance response with %s cannot silently accept a refreshed set', async (_, mutate) => {
  const changed = acceptedJob(); mutate(changed); mockService(url => response(url.includes('/review-acceptance?') ? changed : job('ready')));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper);
  expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.text()).toContain('no longer current'); expect(wrapper.findAll('input')).toHaveLength(0); expect(button(wrapper, 'Retry acceptance')).toBeUndefined();
});

test.each([
  ['missing receipt', ready => { delete ready.review.receipt; }],
  ['wrong artifact digest', ready => { ready.review.receipt.artifact_set_sha256 = 'aa'.repeat(32); }],
  ['wrong snapshot digest', ready => { ready.review.receipt.review_snapshot_sha256 = 'aa'.repeat(32); }],
  ['qualified identity', ready => { ready.review.receipt.identity_qualified = true; }],
  ['legal qualification', ready => { ready.review.receipt.legal_qualified = true; }],
  ['missing qualification flags', ready => { delete ready.review.receipt.identity_qualified; }],
  ['invalid receipt ID', ready => { ready.review.receipt.receipt_id = '../private'; }],
  ['invalid receipt hash', ready => { ready.review.receipt.receipt_sha256 = 'bad'; }],
  ['invalid client partition', ready => { ready.review.receipt.client_partition_sha256 = ''; }],
  ['invalid acceptance date', ready => { ready.review.receipt.accepted_at = 'unknown'; }],
])('an accepted job with %s has no export links', async (_, mutate) => {
  const invalid = acceptedJob(); mutate(invalid); mockService(() => response(invalid)); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('a')).toHaveLength(0); expect(wrapper.text()).toContain('receipt does not match');
});

test.each([
  ['missing previews', ready => { delete ready.manifest.previews; }],
  ['missing preview', ready => { ready.manifest.previews.pop(); }],
  ['duplicate preview', ready => { ready.manifest.previews[3] = { ...ready.manifest.previews[0] }; }],
  ['unsafe preview ID', ready => { ready.manifest.previews[0].artifact_id = '../private'; }],
  ['unsafe preview filename', ready => { ready.manifest.previews[0].file_name = '../preview.png'; }],
  ['preview MIME', ready => { ready.manifest.previews[0].mime_type = 'text/html'; }],
  ['preview bytes', ready => { ready.manifest.previews[0].byte_length = 0; }],
  ['preview hash', ready => { ready.manifest.previews[0].sha256 = 'unknown'; }],
  ['preview source binding', ready => { ready.manifest.previews[0].source_artifact_sha256 = 'aa'.repeat(32); }],
  ['missing pins', ready => { delete ready.manifest.set_pins; }],
  ['non-string pin', ready => { ready.manifest.set_pins.renderer = { url: 'https://unsafe.invalid' }; }],
  ['artifact set hash', ready => { ready.manifest.artifact_set_sha256 = 'unknown'; }],
  ['preview set hash', ready => { ready.manifest.preview_set_sha256 = 'unknown'; }],
  ['missing review', ready => { delete ready.review; }],
  ['invalid revision', ready => { ready.review.revision = 0; }],
  ['invalid snapshot', ready => { ready.review.snapshot_sha256 = 'unknown'; }],
  ['unknown acknowledgment version', ready => { ready.review.acknowledgment_version = 'another-version'; }],
  ['empty acknowledgment', ready => { ready.review.acknowledgment_text = ''; }],
])('ready metadata with %s cannot expose previews, acceptance or exports', async (_, mutate) => {
  const invalid = job('ready'); mutate(invalid); mockService(() => response(invalid)); const wrapper = mounted(); await flushPromises(); await generate(wrapper);
  expect(wrapper.findAll('a')).toHaveLength(0); expect(wrapper.findAll('input')).toHaveLength(0); expect(button(wrapper, 'Accept reviewed set')).toBeUndefined(); expect(wrapper.text()).toContain('Downloads remain blocked');
});

test('client switch aborts pending acceptance and its late receipt cannot publish exports for another client', async () => {
  let release; mockService(url => url.includes('/review-acceptance?') ? new Promise(resolve => { release = resolve; }) : response(job('ready')));
  const wrapper = mounted({ clientId: 'old' }); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); const signal = acceptances()[0][1].signal;
  await wrapper.setProps({ clientId: 'new' }); await flushPromises(); expect(signal.aborted).toBe(true); release(response(acceptedJob())); await flushPromises();
  expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('input')).toHaveLength(0); await generate(wrapper); expect(wrapper.findAll('input').every(input => !input.element.checked)).toBe(true); expect(exportsFor(wrapper)).toHaveLength(0);
});

test('unmount aborts pending acceptance and never follows a late receipt with any request', async () => {
  let release; mockService(url => url.includes('/review-acceptance?') ? new Promise(resolve => { release = resolve; }) : response(job('ready')));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); const signal = acceptances()[0][1].signal; dispose(wrapper);
  expect(signal.aborted).toBe(true); const calls = fetch.mock.calls.length; release(response(acceptedJob())); await flushPromises(); await vi.advanceTimersByTimeAsync(5000); expect(fetch).toHaveBeenCalledTimes(calls);
});

test('disabled context cannot accept or edit marked review state', async () => {
  mockService(); const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await wrapper.setProps({ disabled: true });
  expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeDefined(); expect(wrapper.findAll('input').every(input => input.attributes('disabled') !== undefined)).toBe(true); expect(acceptances()).toHaveLength(0);
});

test('secure-ID failure before acceptance does not post or offer an invalid retry', async () => {
  mockService(); const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); vi.stubGlobal('crypto', {}); await accept(wrapper);
  expect(wrapper.text()).toContain('Secure request IDs are unavailable'); expect(acceptances()).toHaveLength(0); expect(button(wrapper, 'Retry acceptance')).toBeUndefined(); expect(exportsFor(wrapper)).toHaveLength(0);
});

test('deliberately generating again clears acceptance, reviewed marks, declaration and export links', async () => {
  let created = 0; mockService(url => response(url.includes('/review-acceptance?') ? acceptedJob() : ++created === 1 ? job('ready') : job('ready', { job_id: OTHER_JOB })));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); expect(exportsFor(wrapper)).toHaveLength(4);
  await generate(wrapper); expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.findAll('input').every(input => !input.element.checked)).toBe(true); expect(wrapper.findAll('a').every(link => link.attributes('href').includes(OTHER_JOB))).toBe(true);
});

test('exports disappear during status revalidation and return only after current receipt is checked', async () => {
  let release; mockService((url, options) => options?.method === 'POST' ? response(acceptedJob()) : new Promise(resolve => { release = resolve; }));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); expect(exportsFor(wrapper)).toHaveLength(4); await recheck(wrapper);
  expect(exportsFor(wrapper)).toHaveLength(0); release(response(acceptedJob())); await flushPromises(); expect(exportsFor(wrapper)).toHaveLength(4);
});

test('an acceptance response without HTTP 200 remains unconfirmed and retains its exact retry identity', async () => {
  let status = 202; mockService(url => response(url.includes('/review-acceptance?') ? acceptedJob() : job('ready'), url.includes('/review-acceptance?') ? status : 200));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await reviewAll(wrapper); await accept(wrapper); const body = acceptances()[0][1].body;
  expect(exportsFor(wrapper)).toHaveLength(0); expect(wrapper.text()).toContain('did not confirm the acceptance result'); status = 200; await button(wrapper, 'Retry acceptance').trigger('click'); await flushPromises(); expect(acceptances()[1][1].body).toBe(body); expect(exportsFor(wrapper)).toHaveLength(4);
});

test('generation polling survives temporary disabling of UI actions', async () => {
  mockService((url, options) => response(options?.method === 'POST' ? job() : job('ready')));
  const wrapper = mounted(); await flushPromises(); await generate(wrapper); await wrapper.setProps({ disabled: true }); await tick();
  expect(wrapper.findAll('img')).toHaveLength(4); expect(button(wrapper, 'Accept reviewed set').attributes('disabled')).toBeDefined(); expect(exportsFor(wrapper)).toHaveLength(0);
});
