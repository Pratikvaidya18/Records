import { defineComponent } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import FormTSourceReadiness from '../src/FormTSourceReadiness.vue';

const BASE = '/api/form-t-source-readiness';
const PROFILE = 'synthetic-payroll-literals-v1';
const A = 'Employee,Name,Period,Basic,DA,Currency,Scale,Days,Unit\nSYN-A,Sample Alpha,2026-09,100.25,25.00,INR,2,3.125,days\n';
const B = 'Synthetic title\n\nDA,Employee,Scale,Name,Days,Currency,Basic,Period,Unit\n,SYN-B,2,Sample Beta,2,INR,200.50,2026-09,days\n';
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => structuredClone(body) });
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
const readFile = file => new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsText(file); });
const capabilities = (client = 'demo') => ({ enabled: true, synthetic_only: true, identity_qualified: false, schema: 'form-t-source-readiness-local-v1', semantic_requirements: 44, output_slots: 77, profiles: [{ id: PROFILE, label: 'Reviewed synthetic payroll literals' }], samples: ['a', 'b'].map(id => ({ id, label: `Download synthetic sample ${id.toUpperCase()}`, url: `${BASE}/samples/layout-${id}.csv?client_id=${encodeURIComponent(client)}` })) });
const meanings = { Employee: 'pilot.employee_id', Name: 'pilot.employee_name', Basic: 'pilot.basic_wages', DA: 'pilot.dearness_allowance', Days: 'pilot.payable_days', Period: 'control.reviewed_period', Currency: 'control.declared_currency', Scale: 'control.declared_money_scale', Unit: 'control.declared_quantity_unit' };
function sourceFrom(raw, id, client, period, name) {
  const lines = raw.trimEnd().split('\n').map(line => line.split(','));
  const header = lines.findIndex(row => row.includes('Employee'));
  const labels = lines[header], data = lines[header + 1], cells = Object.fromEntries(labels.map((label, index) => [label, data[index]]));
  return { id, client, period, name, lines, header, labels, cells };
}
const intake = source => ({ id: `intake-${source.id}`, client_id: source.client, period: source.period, version: 1, sources: [{ id: `source-${source.id}`, file_name: source.name, discovery: { sheets: [{ id: 'sheet', name: 'Sheet 1', rows: source.lines }] } }] });
const batch = source => ({ id: source.id, client_id: source.client, period: source.period, revision: 1, validation_version: 0 });
const proposal = source => ({ schema: 'form-t-source-readiness-local-v1', profile_id: PROFILE, profile_label: 'Reviewed synthetic payroll literals', batch_id: source.id, expected_batch_revision: 1, expected_validation_revision: 0, proposal_token: `proposal-${source.id}`, selectors: source.labels.map((label, index) => ({ source_column_id: `column_${index + 1}`, source_label: label, physical_column: index + 1, semantic_id: meanings[label], grain: ['Period', 'Currency', 'Scale', 'Unit'].includes(label) ? 'source_control' : 'employee_establishment_month', unit: label === 'Days' ? 'days' : 'reviewed_literal' })), selected_rows: 1, scope_label: 'Synthetic review site → separate synthetic legal establishment; SYN-A/SYN-B only', synthetic_only: true, identity_qualified: false });
const receipt = source => ({ review_id: `review-${source.id}`, review_digest: `digest-${source.id}`, batch_id: source.id, profile_id: PROFILE, synthetic_only: true, identity_qualified: false });
function readiness(source) {
  const requirements = Array.from({ length: 44 }, (_, index) => ({ semantic_id: ['pilot.serial', 'pilot.employee_id', 'pilot.employee_name', 'pilot.attendance_code', 'pilot.basic_plus_da', 'pilot.payable_days'][index] || `pilot.requirement_${index}`, grain: 'employee_establishment_month', status: index === 4 ? (source.cells.DA ? 'CONFIRMED' : 'MISSING') : index === 5 ? 'CONFIRMED' : 'UNSUPPORTED', reason: index === 4 ? (source.cells.DA ? 'REVIEWED_SOURCE_FACTS' : 'SOURCE_EVIDENCE_MISSING') : 'EXPLICIT_UNSUPPORTED_REQUIREMENT', output_slots: index < 3 ? 2 : index === 3 ? 31 : 1, required_instances: 1, present: index === 4 ? (source.cells.DA ? 1 : 0) : index === 5 ? 1 : 0, missing: index === 4 && !source.cells.DA ? 1 : 0, invalid_issue_count: 0, unsupported: index > 5 || index < 4 ? 1 : 0, not_in_month: 0, unsupported_definition: index > 5 || index < 4 }));
  return { review_id: receipt(source).review_id, review_digest: receipt(source).review_digest, readiness: { schema: 'form-t-reviewed-facts-v1', selected_definition_pin: 'definition-pin', opaque_readiness_token: `readiness-${source.id}`, data_state: 'PARTIAL', population_state: 'COMPLETE_FOR_EXPLICIT_SELECTION', admission_state: 'VERIFIED_SYNTHETIC', compiler_state: 'FIXTURE_ONLY_UNSUPPORTED_FOR_SOURCE', legal_qualified: false, statutory_release_allowed: false, preparation_allowed: false, population_denominator_known: true, resolved_population_count: 1, count_basis: 'COMPLETE_EXPLICIT_SELECTION', requirements, reason_counts: { UNSUPPORTED_DEFINITION: 38 } } };
}
const witness = source => ({ review_id: receipt(source).review_id, review_digest: receipt(source).review_digest, witness_sample: { semantic_id: 'pilot.basic_wages', exact_value: source.cells.Basic, unit: 'declared_currency_major_units', currency: source.cells.Currency, source_row: source.header + 2, physical_column: source.labels.indexOf('Basic') + 1, source_label: 'Basic', raw_value: source.cells.Basic, raw_kind: 'text', formula_status: 'literal', mapping_receipt_id: `mapping-${source.id}` }, reason: 'VERIFIED_SYNTHETIC_LITERAL' });
const GuidedStub = defineComponent({ name: 'GuidedIntake', props: ['intake'], emits: ['confirmed', 'restart'], template: '<section aria-label="Stubbed source boundary review"><p>{{intake.sources[0].file_name}}</p><button @click="$emit(\'confirmed\', {id: intake.id.replace(\'intake-\', \'\'), client_id: intake.client_id, period: intake.period, revision: 1, validation_version: 0})">Confirm source boundaries</button><button @click="$emit(\'restart\')">Restart guided intake</button></section>' });
const wrappers = [];
function mounted(props = {}) { const wrapper = mount(FormTSourceReadiness, { props: { clientId: 'demo', ...props }, global: { stubs: { GuidedIntake: GuidedStub } } }); wrappers.push(wrapper); return wrapper; }
function dispose(wrapper) { wrapper.unmount(); wrappers.splice(wrappers.indexOf(wrapper), 1); }
function service(override = () => undefined) {
  const sources = new Map(), calls = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    calls.push({ url, options });
    const client = new URL(url, 'http://local').searchParams.get('client_id');
    const custom = override(url, options, sources);
    if (custom !== undefined) return custom;
    if (url.includes('/capabilities?')) return response(capabilities(client));
    if (url === '/api/intakes/discover') {
      const file = options.body.get('files[]'), raw = await readFile(file);
      const source = sourceFrom(raw, `batch-${sources.size + 1}`, options.body.get('client_id'), options.body.get('period'), file.name);
      sources.set(source.id, source); return response(intake(source));
    }
    if (url.includes('/proposal?')) return response(proposal(sources.get(decodeURIComponent(url.split('/batches/')[1].split('/')[0]))));
    const body = JSON.parse(options.body);
    const source = sources.get(body.batch_id || body.review_id.replace('review-', ''));
    if (url.includes('/reviews?')) return response(receipt(source), 201);
    if (url.includes('/readiness?')) return response(readiness(source));
    if (url.includes('/witness?')) return response(witness(source));
    throw Error(`Unexpected request: ${url}`);
  }));
  return { calls, sources, matching: part => calls.filter(call => call.url.includes(part)) };
}
async function chooseFile(wrapper, raw = A, name = 'sample-a.csv') {
  const input = wrapper.find('input[type="file"]'); const file = new File([raw], name, { type: name.endsWith('xlsx') ? 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' : 'text/csv' });
  Object.defineProperty(input.element, 'files', { configurable: true, value: [file] }); await input.trigger('change'); return file;
}
async function upload(wrapper, raw = A, name = 'sample-a.csv') {
  await chooseFile(wrapper, raw, name); await button(wrapper, 'Upload and inspect').trigger('click');
  await vi.waitFor(() => expect(wrapper.findComponent(GuidedStub).exists()).toBe(true)); await flushPromises();
}
async function confirm(wrapper) { await button(wrapper, 'Confirm source boundaries').trigger('click'); await flushPromises(); }
async function prepare(wrapper, raw = A, name = 'sample-a.csv') { await flushPromises(); await upload(wrapper, raw, name); await confirm(wrapper); }
async function review(wrapper) { await wrapper.find('input[aria-label="I reviewed the synthetic meanings and scope"]').setValue(true); await button(wrapper, 'Confirm semantic review').trigger('click'); await flushPromises(); }
async function inspect(wrapper) { await button(wrapper, 'Inspect source witness').trigger('click'); await flushPromises(); }
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

test('availability offers exact client-scoped sample downloads and never uploads or generates default facts', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises();
  expect(api.calls).toHaveLength(1); expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(capabilities().samples.map(sample => sample.url));
  expect(wrapper.find('input[type="month"]').element.value).toBe('2026-09'); expect(wrapper.find('input[type="file"]').attributes('accept')).toBe('.csv,.xlsx');
  expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined(); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0);
  expect(wrapper.findAll('button').some(item => /generate|render|fixed.fixture/i.test(item.text()))).toBe(false);
  expect(wrapper.text()).toContain('Identity is not qualified'); expect(wrapper.text()).toContain('template/synthetic compiler cannot compile');
});

test('real selected file is posted as multipart and boundary confirmation precedes an explicit semantic review with exact pins', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises(); const file = await chooseFile(wrapper);
  await button(wrapper, 'Upload and inspect').trigger('click'); await vi.waitFor(() => expect(wrapper.findComponent(GuidedStub).exists()).toBe(true));
  const discovery = api.matching('/discover')[0]; expect(discovery.options.method).toBe('POST'); expect(discovery.options.headers).toBeUndefined();
  expect(Array.from(discovery.options.body.keys())).toEqual(['client_id', 'period', 'files[]']); expect(discovery.options.body.get('files[]')).toBe(file); expect(await readFile(discovery.options.body.get('files[]'))).toBe(A);
  expect(discovery.options.body.get('client_id')).toBe('demo'); expect(discovery.options.body.get('period')).toBe('2026-09');
  expect(api.matching('/proposal')).toHaveLength(0); expect(api.matching('/reviews')).toHaveLength(0);
  await confirm(wrapper); expect(wrapper.findAll('.semantic-selector')).toHaveLength(9); expect(wrapper.text()).toContain('control.declared_money_scale');
  expect(button(wrapper, 'Confirm semantic review').attributes('disabled')).toBeDefined(); await button(wrapper, 'Confirm semantic review').trigger('click'); expect(api.matching('/reviews')).toHaveLength(0);
  await review(wrapper);
  expect(JSON.parse(api.matching('/reviews')[0].options.body)).toEqual({ batch_id: 'batch-1', expected_batch_revision: 1, expected_validation_revision: 0, profile_id: PROFILE, proposal_token: 'proposal-batch-1' });
  expect(JSON.parse(api.matching('/readiness')[0].options.body)).toEqual({ review_id: 'review-batch-1', expected_review_digest: 'digest-batch-1' });
  expect(wrapper.findAll('.readiness-requirement')).toHaveLength(44); expect(wrapper.text()).toContain('44 semantic requirements · 77 output slots'); expect(wrapper.text()).toContain('UNSUPPORTED');
  expect(wrapper.text()).toContain('Preparation: unavailable'); expect(wrapper.text()).toContain('COMPLETE_FOR_EXPLICIT_SELECTION');
  expect(api.matching('/witness')).toHaveLength(0); expect(wrapper.find('[data-witness-field="exact_value"]').exists()).toBe(false);
});

test('two uploaded source bytes produce distinct reviewed readiness and explicit source witnesses without a fixture fallback', async () => {
  const api = service(); const wrapper = mounted(); await prepare(wrapper); await review(wrapper); await inspect(wrapper);
  expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('100.25'); expect(wrapper.find('[data-witness-field="source_row"]').text()).toBe('2'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('4');
  expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toContain('CONFIRMED');
  await chooseFile(wrapper, B, 'sample-b.csv'); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('.semantic-review').exists()).toBe(false);
  await button(wrapper, 'Upload and inspect').trigger('click'); await vi.waitFor(() => expect(wrapper.findComponent(GuidedStub).exists()).toBe(true)); await confirm(wrapper);
  expect(wrapper.find('input[type="checkbox"]').element.checked).toBe(false); expect(api.matching('/reviews')).toHaveLength(1);
  await review(wrapper); expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toContain('MISSING'); expect(api.matching('/witness')).toHaveLength(1);
  await inspect(wrapper); expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('200.50'); expect(wrapper.find('[data-witness-field="source_row"]').text()).toBe('4'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('7');
  expect(JSON.parse(api.matching('/witness')[1].options.body)).toEqual({ review_id: 'review-batch-2', expected_review_digest: 'digest-batch-2' });
  expect(api.calls.every(call => call.url === '/api/intakes/discover' || call.url.startsWith(BASE + '/'))).toBe(true);
});

test.each(['reviews', 'readiness', 'witness'])('a stale %s response clears review, counts and witnesses and requires deliberate proposal inspection plus renewed review', async stage => {
  let stale = false; const api = service(url => stale && url.includes(`/${stage}?`) ? response({ error: 'Retained source changed', code: 'SOURCE_REVIEW_STALE' }, 409) : undefined);
  const wrapper = mounted(); await prepare(wrapper);
  if (stage !== 'reviews') { await review(wrapper); await inspect(wrapper); }
  stale = true;
  if (stage === 'reviews') await review(wrapper); else if (stage === 'readiness') { await button(wrapper, 'Recheck readiness').trigger('click'); await flushPromises(); } else await inspect(wrapper);
  expect(wrapper.find('[role="alert"]').text()).toContain('This review is stale'); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('.review-receipt').exists()).toBe(false); expect(wrapper.find('.semantic-review').exists()).toBe(false);
  const reviewCount = api.matching('/reviews').length; await flushPromises(); expect(api.matching('/reviews')).toHaveLength(reviewCount);
  stale = false; await button(wrapper, 'Re-inspect current source').trigger('click'); await flushPromises(); expect(wrapper.find('input[type="checkbox"]').element.checked).toBe(false); expect(button(wrapper, 'Confirm semantic review').attributes('disabled')).toBeDefined(); expect(api.matching('/reviews')).toHaveLength(reviewCount);
  await review(wrapper); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(44);
});

test('failed readiness preserves only its verified receipt and explicit recheck never resubmits review or exposes an old witness', async () => {
  let fail = false; const pending = deferred(); let wait = false;
  const api = service(url => url.includes('/readiness?') && fail ? response({ error: 'Readiness unavailable' }, 503) : url.includes('/readiness?') && wait ? pending.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); await inspect(wrapper);
  fail = true; await button(wrapper, 'Recheck readiness').trigger('click'); await flushPromises();
  expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.review-receipt').exists()).toBe(true); expect(wrapper.find('[role="alert"]').text()).toContain('same reviewed source');
  fail = false; wait = true; await button(wrapper, 'Recheck readiness').trigger('click'); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(button(wrapper, 'Recheck readiness')).toBeUndefined();
  pending.resolve(response(readiness(api.sources.get('batch-1')))); await flushPromises(); expect(api.matching('/reviews')).toHaveLength(1); expect(api.matching('/readiness')).toHaveLength(3); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(44); expect(wrapper.find('.witness-values').exists()).toBe(false);
});

test('repeated review and witness clicks send one request while pending and hide previous witness during a fresh inspection', async () => {
  const reviewWait = deferred(), witnessWait = deferred(); let pauseReview = true, pauseWitness = false;
  const api = service(url => pauseReview && url.includes('/reviews?') ? reviewWait.promise : pauseWitness && url.includes('/witness?') ? witnessWait.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); await wrapper.find('input[type="checkbox"]').setValue(true);
  const reviewButton = button(wrapper, 'Confirm semantic review').element; reviewButton.dispatchEvent(new MouseEvent('click')); reviewButton.dispatchEvent(new MouseEvent('click')); await flushPromises(); expect(api.matching('/reviews')).toHaveLength(1);
  pauseReview = false; reviewWait.resolve(response(receipt(api.sources.get('batch-1')))); await flushPromises(); await inspect(wrapper); expect(wrapper.find('.witness-values').exists()).toBe(true);
  pauseWitness = true; const witnessButton = button(wrapper, 'Inspect source witness').element; witnessButton.dispatchEvent(new MouseEvent('click')); witnessButton.dispatchEvent(new MouseEvent('click')); await flushPromises(); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(api.matching('/witness')).toHaveLength(2);
  witnessWait.resolve(response(witness(api.sources.get('batch-1')))); await flushPromises(); expect(wrapper.find('.witness-values').exists()).toBe(true);
});

test('selecting another source aborts old proposal and out-of-order response cannot replace the newer upload', async () => {
  const old = deferred(); const api = service(url => url.includes('/batches/batch-1/proposal?') ? old.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); const oldCall = api.matching('/proposal')[0];
  await upload(wrapper, B, 'second.csv'); expect(oldCall.options.signal.aborted).toBe(true); await confirm(wrapper);
  old.resolve(response(proposal(api.sources.get('batch-1')))); await flushPromises();
  expect(wrapper.text()).toContain('Confirmed run: batch-2'); expect(wrapper.findAll('.semantic-selector')[0].text()).toContain('DA'); expect(api.matching('/reviews')).toHaveLength(0);
});

test.each(['discover', 'proposal', 'reviews', 'readiness', 'witness'])('client change during %s aborts and discards the late old response', async stage => {
  const old = deferred(); let paused = false, oldResult;
  const api = service((url, options, sources) => {
    if (!paused || !url.includes(stage === 'discover' ? '/discover' : `/${stage}?`)) return;
    const source = sources.get('batch-1');
    oldResult = stage === 'discover' ? intake(sourceFrom(A, 'batch-old', 'demo', '2026-09', 'old.csv')) : stage === 'proposal' ? proposal(source) : stage === 'reviews' ? receipt(source) : stage === 'readiness' ? readiness(source) : witness(source);
    return old.promise;
  });
  const wrapper = mounted(); await flushPromises();
  if (stage === 'discover') { await chooseFile(wrapper); paused = true; await button(wrapper, 'Upload and inspect').trigger('click'); }
  else {
    await upload(wrapper); if (stage === 'proposal') paused = true; await confirm(wrapper);
    if (['reviews', 'readiness'].includes(stage)) { paused = true; await review(wrapper); }
    if (stage === 'witness') { await review(wrapper); paused = true; await inspect(wrapper); }
  }
  const call = api.calls.at(-1); await wrapper.setProps({ clientId: 'new-client' }); await flushPromises(); expect(call.options.signal.aborted).toBe(true);
  old.resolve(response(oldResult)); await flushPromises();
  expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.semantic-review').exists()).toBe(false); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.findComponent(GuidedStub).exists()).toBe(false);
  expect(wrapper.findAll('a').every(link => link.attributes('href').endsWith('client_id=new-client'))).toBe(true); expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
});

test('late capability response is ignored after a client switch even when fetch ignores AbortSignal', async () => {
  const old = deferred(); const api = service(url => url.endsWith('client_id=demo') ? old.promise : undefined);
  const wrapper = mounted(); const signal = api.calls[0].options.signal; await wrapper.setProps({ clientId: 'new-client' }); await flushPromises(); expect(signal.aborted).toBe(true);
  old.resolve(response(capabilities('demo'))); await flushPromises(); expect(wrapper.findAll('a').every(link => link.attributes('href').endsWith('client_id=new-client'))).toBe(true);
});

test('changing month invalidates current review and aborts a pending witness without replacing its exact scope', async () => {
  const old = deferred(); let paused = false; const api = service(url => paused && url.includes('/witness?') ? old.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); paused = true; await inspect(wrapper); const signal = api.calls.at(-1).options.signal;
  await wrapper.find('input[type="month"]').setValue('2026-10'); expect(signal.aborted).toBe(true); old.resolve(response(witness(api.sources.get('batch-1')))); await flushPromises();
  expect(wrapper.find('.semantic-review').exists()).toBe(false); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0);
});

test('restart ignores old GuidedIntake events and clears file selection', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises(); await upload(wrapper); const oldIntake = wrapper.findComponent(GuidedStub);
  await button(wrapper, 'Restart guided intake').trigger('click'); oldIntake.vm.$emit('confirmed', batch(api.sources.get('batch-1'))); await flushPromises();
  expect(api.matching('/proposal')).toHaveLength(0); expect(wrapper.findComponent(GuidedStub).exists()).toBe(false); expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
});

test('unmount aborts pending review and its late receipt cannot initiate readiness', async () => {
  const old = deferred(); const api = service(url => url.includes('/reviews?') ? old.promise : undefined); const wrapper = mounted(); await prepare(wrapper); await review(wrapper); const signal = api.matching('/reviews')[0].options.signal;
  dispose(wrapper); expect(signal.aborted).toBe(true); old.resolve(response(receipt(api.sources.get('batch-1')))); await flushPromises(); expect(api.matching('/readiness')).toHaveLength(0);
});

test.each([
  ['disabled', { enabled: false }, 'disabled in this environment'],
  ['not synthetic', { ...capabilities(), synthetic_only: false }, 'supported synthetic-only contract'],
  ['qualified identity', { ...capabilities(), identity_qualified: true }, 'supported synthetic-only contract'],
  ['wrong requirement count', { ...capabilities(), semantic_requirements: 43 }, 'supported synthetic-only contract'],
  ['unavailable', null, 'Service offline'],
])('capability %s remains closed with no invented source results', async (_, value, expected) => {
  vi.stubGlobal('fetch', vi.fn(async () => { if (value === null) throw Error('Service offline'); return response(value); })); const wrapper = mounted(); await flushPromises();
  expect(wrapper.text()).toContain(expected); expect(wrapper.findAll('a')).toHaveLength(0); expect(wrapper.find('input[type="file"]').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0);
});

test('sample links reject external, normalized traversal, encoded traversal and different client URLs without rewriting valid URLs', async () => {
  const value = capabilities(); value.samples.push(...['https://evil.invalid/collect', '//evil.invalid/collect', `${BASE}/../private?client_id=demo`, `${BASE}/%2e%2e/private?client_id=demo`, `${BASE}/samples/a.csv?client_id=other`, `${BASE}/samples/a.csv?client_id=demo&client_id=other`, `${BASE}/samples/%252e%252e/private?client_id=demo`].map((url, index) => ({ id: `bad-${index}`, label: 'Unsafe sample', url })));
  service(url => url.includes('/capabilities?') ? response(value) : undefined); const wrapper = mounted(); await flushPromises(); expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(capabilities().samples.map(sample => sample.url)); expect(wrapper.text()).toContain('Some sample links were rejected');
});

test.each([
  ['missing row', result => result.readiness.requirements.pop()],
  ['duplicate row', result => { result.readiness.requirements[43] = result.readiness.requirements[0]; }],
  ['preparation allowed', result => { result.readiness.preparation_allowed = true; }],
  ['mismatched receipt', result => { result.review_digest = 'another-digest'; }],
  ['wrong slot count', result => { result.readiness.requirements[0].output_slots++; }],
])('malformed readiness with %s cannot create partial or fallback statuses', async (_, mutate) => {
  const api = service((url, options, sources) => { if (!url.includes('/readiness?')) return; const value = readiness(sources.get('batch-1')); mutate(value); return response(value); });
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.source-witness').exists()).toBe(false); expect(wrapper.find('[role="alert"]').text()).toContain('incomplete or does not match'); expect(api.matching('/reviews')).toHaveLength(1); expect(button(wrapper, 'Recheck readiness')).toBeDefined();
});

test('unknown population and a missing witness remain explicit without a made-up denominator or zero', async () => {
  service((url, options, sources) => {
    if (url.includes('/readiness?')) { const value = readiness(sources.get('batch-1')); Object.assign(value.readiness, { population_denominator_known: false, resolved_population_count: 0, population_state: 'UNKNOWN', count_basis: 'LOWER_BOUND_ONLY' }); value.readiness.requirements.forEach(item => { item.required_instances = 0; item.present = 0; item.missing = 0; if (!item.unsupported_definition) item.status = 'UNKNOWN'; }); return response(value); }
    if (url.includes('/witness?')) return response({ review_id: 'review-batch-1', review_digest: 'digest-batch-1', witness_sample: null, reason: 'NO_CONFIRMED_SOURCE_WITNESS' });
  });
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(44); expect(wrapper.text()).toContain('LOWER_BOUND_ONLY'); expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toContain('UNKNOWN'); await inspect(wrapper); expect(wrapper.text()).toContain('NO_CONFIRMED_SOURCE_WITNESS'); expect(wrapper.find('.witness-values').exists()).toBe(false);
});

test('upload failure and unsupported source proposal cannot expose previous counts or permit semantic review', async () => {
  let failUpload = false, failProposal = false; const api = service(url => failUpload && url === '/api/intakes/discover' ? response({ error: 'Upload rejected' }, 422) : failProposal && url.includes('/proposal?') ? response({ error: 'Synthetic profile unsupported' }, 422) : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); await inspect(wrapper); failUpload = true; await chooseFile(wrapper, B); await button(wrapper, 'Upload and inspect').trigger('click'); await flushPromises();
  expect(wrapper.text()).toContain('Upload rejected'); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false);
  failUpload = false; failProposal = true; await upload(wrapper, B); await confirm(wrapper); expect(wrapper.text()).toContain('Synthetic profile unsupported'); expect(wrapper.find('.semantic-review').exists()).toBe(false); expect(api.matching('/reviews')).toHaveLength(1);
});

test('an unreadable stale error still invalidates the review by HTTP status', async () => {
  let stale = false; service(url => stale && url.includes('/readiness?') ? { ok: false, status: 409, json: async () => { throw Error('bad json'); } } : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); stale = true; await button(wrapper, 'Recheck readiness').trigger('click'); await flushPromises(); expect(wrapper.text()).toContain('This review is stale'); expect(wrapper.find('.review-receipt').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0);
});

test('untrusted source text stays inert and large exact witness decimals are displayed without conversion', async () => {
  service((url, options, sources) => {
    if (url.includes('/proposal?')) { const value = proposal(sources.get('batch-1')); value.selectors[0].source_label = '<img src=x onerror=alert(1)>'; return response(value); }
    if (url.includes('/witness?')) { const value = witness(sources.get('batch-1')); value.witness_sample.exact_value = '9007199254740993.25'; value.witness_sample.raw_value = '9007199254740993.25'; return response(value); }
  });
  const wrapper = mounted(); await prepare(wrapper); expect(wrapper.find('.semantic-review img').exists()).toBe(false); expect(wrapper.text()).toContain('<img src=x onerror=alert(1)>'); await review(wrapper); await inspect(wrapper); expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('9007199254740993.25');
});

test('malformed sample entries are rejected without rendering errors or losing valid sample links', async () => {
  const value = capabilities(); value.samples.push(null, undefined, [], 'unexpected', 42, {}, { id: 'missing-url', label: 'Missing URL' });
  service(url => url.includes('/capabilities?') ? response(value) : undefined); const wrapper = mounted(); await flushPromises();
  expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(capabilities().samples.map(sample => sample.url));
  expect(wrapper.text()).toContain('Some sample links were rejected'); expect(wrapper.find('input[type="file"]').exists()).toBe(true);
});

test.each([null, undefined, [], 'unexpected', 42, {}])('malformed profile entry %j fails closed with a recoverable availability error', async entry => {
  const value = capabilities(); value.profiles.push(entry);
  service(url => url.includes('/capabilities?') ? response(value) : undefined); const wrapper = mounted(); await flushPromises();
  expect(wrapper.find('[role="alert"]').text()).toContain('supported synthetic-only contract'); expect(wrapper.findAll('a')).toHaveLength(0);
  expect(wrapper.find('input[type="file"]').exists()).toBe(false); expect(button(wrapper, 'Check availability again')).toBeDefined();
});

test.each([null, undefined, [], 'unexpected', 42, {}])('malformed selector entry %j fails closed before semantic review', async entry => {
  const api = service((url, options, sources) => {
    if (!url.includes('/proposal?')) return;
    const value = proposal(sources.get('batch-1')); value.selectors.push(entry); return response(value);
  });
  const wrapper = mounted(); await prepare(wrapper);
  expect(wrapper.find('[role="alert"]').text()).toContain('mapping proposal is incomplete'); expect(wrapper.find('.semantic-review').exists()).toBe(false);
  expect(api.matching('/reviews')).toHaveLength(0); expect(button(wrapper, 'Re-inspect current source')).toBeDefined();
});
