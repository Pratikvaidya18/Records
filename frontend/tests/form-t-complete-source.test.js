import { readFileSync } from 'node:fs';
import { defineComponent, h, onBeforeUnmount } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import FormTCompleteSource from '../src/FormTCompleteSource.vue';
import GuidedIntake from '../src/GuidedIntake.vue';

// These are protocol/DOM tests. GuidedIntake is real; only fetch is simulated.
// Sample file bytes are selected by a user action, never inserted by the panel.
const ROOT = '/api/form-t-complete-source';
const CONTRACT = JSON.parse(readFileSync('../backend/formt_complete_profile.v1.json', 'utf8'));
const PROFILE = CONTRACT.profile_id;
const BODY_IDS = [
  "pilot.serial", "pilot.employee_id", "pilot.employee_name", "pilot.attendance_code",
  "pilot.suspension_dates", "pilot.employee_signature", "pilot.basic_plus_da", "pilot.parent_spouse_name",
  "pilot.sex_as_recorded", "pilot.designation_department", "pilot.date_of_joining", "pilot.esic_number",
  "pilot.pf_number", "pilot.uan_number", "pilot.fixed_wages_including_vda", "pilot.payable_days",
  "pilot.overtime_hours", "pilot.vda", "pilot.hra", "pilot.conveyance",
  "pilot.medical_allowance", "pilot.bonus", "pilot.special_allowance", "pilot.overtime_wages",
  "pilot.national_festival_allowance", "pilot.maternity_benefit", "pilot.service_weightage", "pilot.other_earnings",
  "pilot.subsistence_allowance", "pilot.arrears", "pilot.gross", "pilot.esi",
  "pilot.pf", "pilot.professional_tax", "pilot.income_tax", "pilot.society_deduction",
  "pilot.insurance_deduction", "pilot.salary_advance_deduction", "pilot.fines", "pilot.damage_loss_deduction",
  "pilot.other_deductions", "pilot.total_deductions", "pilot.net_payable", "pilot.payment_mode_cheque"
];
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text().includes(label));
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => structuredClone(body) });
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
const readFile = file => new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(reader.result); reader.onerror = reject; reader.readAsText(file); });
const wrappers = [];
const slotsUnmounted = vi.fn();
const OutputStub = defineComponent({ props: ['review', 'complete', 'readiness'], setup(props) { onBeforeUnmount(slotsUnmounted); return () => h('aside', { 'data-output': 'true' }, `${props.review.review_id} ${props.complete} ${props.readiness.definition_pin}`); } });
function mounted(props = {}) {
  const wrapper = mount(FormTCompleteSource, { props: { clientId: 'demo', ...props }, global: { plugins: [[Quasar, { components: { QBtn } }]] }, slots: { output: props => h(OutputStub, props) } });
  wrappers.push(wrapper); return wrapper;
}
function dispose(wrapper) { wrapper.unmount(); wrappers.splice(wrappers.indexOf(wrapper), 1); }
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); slotsUnmounted.mockClear(); });
const capabilities = (client = 'demo') => ({ schema: 'form-t-complete-source-http-v1', enabled: true, synthetic_only: true, identity_qualified: false, profile_id: PROFILE, profile_label: 'Optional September complete synthetic source', period: '2026-09', body_requirement_count: 44, scope_requirement_count: 4, body_slots: 77, planned_cells: 85, samples: ['a', 'b'].map(letter => ({ id: `bundle-${letter}`, label: `Synthetic bundle ${letter.toUpperCase()}`, files: ['payroll', 'attendance'].map(role => ({ role, label: `Download ${role} ${letter.toUpperCase()}`, url: `${ROOT}/samples/bundle-${letter}/${role}.csv?client_id=${encodeURIComponent(client)}` })) })) });
function csvBundle(letter = 'a', change = {}) {
  return ['payroll', 'attendance'].map(role => {
    const columns = [...CONTRACT[role].headers];
    if (letter === 'b') columns.reverse();
    const count = role === 'payroll' ? 1 : 30;
    const rows = Array.from({ length: count }, (_, index) => {
      const values = { ...CONTRACT.literal_policies, ...CONTRACT.fixtures[letter.toUpperCase()], ProfileId: PROFILE, EmployeeKey: 'SYN-COMPLETE-001', Period: '2026-09', Date: `2026-09-${String(index + 1).padStart(2, '0')}`, AttendanceCode: index === 14 ? CONTRACT.fixtures[letter.toUpperCase()].day15 : 'P', ...change };
      return columns.map(column => values[column] ?? `SYNTHETIC_${column}`);
    });
    const all = letter === 'b' ? [['SYNTHETIC TITLE'], [], columns, ...rows] : [columns, ...rows];
    return { role, name: `bundle-${letter}-${role}.csv`, raw: `${all.map(row => row.join(',')).join('\n')}\n` };
  });
}
function parseSource(files, id, client, period) {
  const sources = files.map((file, index) => {
    const rows = file.raw.trimEnd().split('\n').map(row => row.split(','));
    const headerIndex = rows.findIndex(row => row.includes('EmployeeKey'));
    const labels = rows[headerIndex];
    return { role: labels.includes('BasicWages') ? 'payroll' : 'attendance', id: `source-${index + 1}`, name: file.name, rows, headerIndex, labels, cells: Object.fromEntries(labels.map((label, i) => [label, rows[headerIndex + 1][i]])) };
  });
  return { id, client, period, sources };
}
const batch = source => ({ id: source.id, client_id: source.client, period: source.period, revision: 1, validation_version: 0 });
const intake = source => ({ id: `intake-${source.id}`, client_id: source.client, period: source.period, version: 1, sources: source.sources.map(file => ({ id: file.id, file_name: file.name, discovery: { file_hash: `file-${file.id}`, grid_hash: `grid-${file.id}`, sheets: [{ id: 'sheet', name: file.role, grid_hash: `sheet-${file.id}`, row_count: file.rows.length, column_count: file.labels.length, rows: file.rows, candidates: [{ header_row: file.headerIndex + 1, first_data_row: file.headerIndex + 2, labels: file.labels }] }] } })) });
const proposal = source => ({ schema: 'form-t-complete-source-http-v1', profile_id: PROFILE, profile_label: 'Optional September complete synthetic source', batch_id: source.id, expected_batch_revision: 1, expected_validation_revision: 0, proposal_token: `proposal-${source.id}`, selected_rows: 31, scope_label: 'Explicit synthetic payroll member and 30 selected attendance dates', synthetic_only: true, identity_qualified: false, selectors: source.sources.flatMap(file => file.labels.map((label, index) => ({ table_role: file.role, source_column_id: `${file.id}-column-${index + 1}`, source_label: label, physical_column: index + 1, semantic_id: label === 'BasicWages' ? 'pilot.basic_wages' : `synthetic.${label}`, grain: file.role === 'attendance' ? 'employee_establishment_date' : 'employee_establishment_month', unit: 'reviewed_literal' }))) });
const receipt = source => ({ review_id: `review-${source.id}`, review_digest: `digest-${source.id}`, batch_id: source.id, profile_id: PROFILE, synthetic_only: true, identity_qualified: false });
function requirement(id, slots = 1, patch = {}) {
  return { semantic_id: id, grain: 'employee_establishment_month', status: 'PRESENT', reason: '', output_slots: slots, required_instances: 1, present: 1, missing: 0, invalid_issue_count: 0, unsupported: 0, not_in_month: 0, unsupported_definition: false, generated: 0, none_confirmed: 0, capture_required: 0, ...patch };
}
function readiness(source) {
  const requirements = BODY_IDS.map((id, index) => requirement(id, index < 3 ? 2 : index === 3 ? 31 : 1));
  Object.assign(requirements[0], { status: 'GENERATED', present: 0, generated: 1 });
  Object.assign(requirements[3], { required_instances: 30, present: 30, not_in_month: 1 });
  Object.assign(requirements[4], { status: 'NONE_CONFIRMED', present: 0, none_confirmed: 1 });
  Object.assign(requirements[5], { status: 'CAPTURE_REQUIRED', present: 0, capture_required: 1 });
  const basic = source.sources.find(file => file.role === 'payroll').cells.BasicWages;
  if (!basic) Object.assign(requirements[6], { status: 'MISSING', reason: 'SOURCE_EVIDENCE_MISSING', present: 0, missing: 1 });
  return { review_id: receipt(source).review_id, review_digest: receipt(source).review_digest, readiness: { profile_id: PROFILE, period: source.period, definition_pin: 'complete-source-definition-pin', data_state: basic ? 'COMPLETE_SYNTHETIC' : 'BLOCKED', population_state: 'RESOLVED_SYNTHETIC', resolved_population_count: 1, selected_rows: 31, body_requirement_count: 44, scope_requirement_count: 4, body_instances: 73, body_slots: 77, header_writes: 8, planned_cells: 85, present_values: basic ? 70 : 69, generated: 1, none_confirmed: 1, capture_required: 1, issue_count: 0, complete_for_synthetic_preview: !!basic, blocking_reasons: basic ? [] : ['pilot.basic_wages:SOURCE_EVIDENCE_MISSING'], legal_qualified: false, statutory_release_allowed: false, requirements, scope_requirements: ['establishment_name_address', 'employer_name_address', 'location', 'period'].map(label => requirement(`scope.${label}`, 2)) } };
}
const witness = source => {
  const payroll = source.sources.find(file => file.role === 'payroll');
  return { review_id: receipt(source).review_id, review_digest: receipt(source).review_digest, witness_sample: { semantic_id: 'pilot.basic_wages', exact_value: payroll.cells.BasicWages, unit: 'declared_currency_major_units', currency: 'INR', source_row: payroll.headerIndex + 2, physical_column: payroll.labels.indexOf('BasicWages') + 1, source_label: 'BasicWages', raw_value: payroll.cells.BasicWages, raw_kind: 'text', formula_status: 'literal', mapping_receipt_id: `mapping-${source.id}` }, reason: 'VERIFIED_SYNTHETIC_LITERAL' };
};
function service(override = () => undefined) {
  const sources = new Map(), calls = [];
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    calls.push({ url, options });
    const client = new URL(url, 'http://local').searchParams.get('client_id');
    const custom = override(url, options, sources);
    if (custom !== undefined) return custom;
    if (url.includes('/capabilities?')) return response(capabilities(client));
    if (url === '/api/intakes/discover') {
      const files = await Promise.all(options.body.getAll('files[]').map(async file => ({ name: file.name, raw: await readFile(file) })));
      const source = parseSource(files, `batch-${sources.size + 1}`, options.body.get('client_id'), options.body.get('period'));
      sources.set(source.id, source); return response(intake(source));
    }
    if (url.includes('/confirm?')) {
      const source = sources.get(url.split('/intakes/intake-')[1].split('/')[0]);
      return response(batch(source));
    }
    if (url.includes('/proposal?')) return response(proposal(sources.get(decodeURIComponent(url.split('/batches/')[1].split('/')[0]))));
    const body = JSON.parse(options.body);
    const source = sources.get(body.batch_id || body.review_id.replace('review-', ''));
    if (url.includes('/reviews?')) return response(receipt(source), 201);
    if (url.includes('/readiness?')) return response(readiness(source));
    if (url.includes('/witness?')) return response(witness(source));
    throw Error(`Unexpected request ${url}`);
  }));
  return { calls, sources, matching: part => calls.filter(call => call.url.includes(part)) };
}
async function chooseFiles(wrapper, bundle = csvBundle()) {
  const input = wrapper.find('input[type="file"]');
  const files = bundle.map(file => new File([file.raw], file.name, { type: 'text/csv' }));
  Object.defineProperty(input.element, 'files', { configurable: true, value: files }); await input.trigger('change'); return files;
}
async function upload(wrapper, bundle = csvBundle()) {
  await chooseFiles(wrapper, bundle); await button(wrapper, 'Upload and inspect').trigger('click');
  await vi.waitFor(() => expect(wrapper.findComponent(GuidedIntake).exists()).toBe(true)); await flushPromises();
}
async function confirm(wrapper) { await button(wrapper, 'Continue to field mapping').trigger('click'); await flushPromises(); }
async function prepare(wrapper, bundle = csvBundle()) { await flushPromises(); await upload(wrapper, bundle); await confirm(wrapper); }
async function review(wrapper) { await wrapper.find('input[aria-label="I reviewed the complete synthetic meanings and scope"]').setValue(true); await button(wrapper, 'Confirm semantic review').trigger('click'); await flushPromises(); }
async function inspect(wrapper) { await button(wrapper, 'Inspect source witness').trigger('click'); await flushPromises(); }
async function reviewComplexBoundaries(wrapper) {
  for (const section of wrapper.findAll('.sheet-review')) {
    await button(section, 'Use row 3').trigger('click');
    const role = section.find('h3').text();
    await section.find(`input[aria-label="${role} table 1 last data row"]`).setValue(role === 'payroll' ? 4 : 33);
    await section.find(`input[aria-label="${role} exclude row 1"]`).setValue(true);
    await section.find(`input[aria-label="${role} selected row exclusion reason"]`).setValue('Reviewed synthetic title row');
    await button(section, 'Exclude 1 selected rows').trigger('click');
  }
}

test('availability exposes two safe two-file bundles without uploading or inventing source results', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises();
  expect(api.calls).toHaveLength(1); expect(wrapper.findAll('.sample-bundle')).toHaveLength(2);
  expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(capabilities().samples.flatMap(sample => sample.files.map(file => file.url)));
  expect(wrapper.text()).toContain('optional finite test contract, not a required format for actual clients');
  expect(wrapper.text()).toContain('unsigned synthetic preview'); expect(wrapper.text()).toContain('Identity is not qualified');
  expect(wrapper.find('input[type="month"]').element.value).toBe('2026-09'); expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
  expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0);
});

test('actual two-file multipart bytes pass through real GuidedIntake and require separate explicit semantic review', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises(); const bundle = csvBundle(), files = await chooseFiles(wrapper, bundle);
  await button(wrapper, 'Upload and inspect').trigger('click'); await vi.waitFor(() => expect(wrapper.findComponent(GuidedIntake).exists()).toBe(true));
  const discovery = api.matching('/discover')[0]; expect(discovery.options.method).toBe('POST'); expect(discovery.options.headers).toBeUndefined();
  expect(Array.from(discovery.options.body.keys())).toEqual(['client_id', 'period', 'files[]', 'files[]']);
  expect(discovery.options.body.getAll('files[]')).toEqual(files); expect(await Promise.all(discovery.options.body.getAll('files[]').map(readFile))).toEqual(bundle.map(file => file.raw));
  expect(discovery.options.body.get('client_id')).toBe('demo'); expect(discovery.options.body.get('period')).toBe('2026-09');
  expect(wrapper.findAll('.source-review')).toHaveLength(2); expect(api.matching('/proposal')).toHaveLength(0); expect(api.matching('/reviews')).toHaveLength(0);
  await confirm(wrapper);
  const boundary = JSON.parse(api.matching('/confirm?')[0].options.body);
  expect(boundary.confirmed).toBe(true); expect(boundary.sources).toHaveLength(2);
  expect(boundary.sources[0].selection.tables[0]).toMatchObject({ header_row: 1, first_data_row: 2, last_data_row: 2, first_column: 1, last_column: 79 });
  expect(boundary.sources[1].selection.tables[0]).toMatchObject({ header_row: 1, first_data_row: 2, last_data_row: 31, first_column: 1, last_column: 14 });
  expect(wrapper.findAll('.semantic-selector')).toHaveLength(93); expect(wrapper.find('[data-source-role="payroll"]').findAll('.semantic-selector')).toHaveLength(79); expect(wrapper.find('[data-source-role="attendance"]').findAll('.semantic-selector')).toHaveLength(14);
  expect(button(wrapper, 'Confirm semantic review').attributes('disabled')).toBeDefined(); await button(wrapper, 'Confirm semantic review').trigger('click'); expect(api.matching('/reviews')).toHaveLength(0);
  await review(wrapper);
  expect(JSON.parse(api.matching('/reviews')[0].options.body)).toEqual({ batch_id: 'batch-1', expected_batch_revision: 1, expected_validation_revision: 0, profile_id: PROFILE, proposal_token: 'proposal-batch-1' });
  expect(JSON.parse(api.matching('/readiness')[0].options.body)).toEqual({ review_id: 'review-batch-1', expected_review_digest: 'digest-batch-1' });
  expect(wrapper.findAll('.body-requirement')).toHaveLength(44); expect(wrapper.findAll('.scope-requirement')).toHaveLength(4);
  expect(wrapper.text()).toContain('85 planned cells'); expect(wrapper.text()).toContain('CAPTURE_REQUIRED'); expect(wrapper.text()).toContain('NONE_CONFIRMED'); expect(wrapper.text()).toContain('GENERATED'); expect(wrapper.text()).toContain('Statutory release: unavailable');
  expect(wrapper.findComponent(OutputStub).props()).toMatchObject({ complete: true, review: { review_id: 'review-batch-1' }, readiness: { complete_for_synthetic_preview: true, body_slots: 77 } });
  expect(api.matching('/witness')).toHaveLength(0); await inspect(wrapper);
  expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('100.25'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('31');
  expect(JSON.parse(api.matching('/witness')[0].options.body)).toEqual({ review_id: 'review-batch-1', expected_review_digest: 'digest-batch-1' });
  expect(api.calls.every(call => call.url === '/api/intakes/discover' || call.url.startsWith(ROOT + '/') || call.url.startsWith('/api/intakes/'))).toBe(true);
});

test('bundle B retains reordered physical columns and requires both explicit title exclusions before semantic review', async () => {
  const api = service(); const wrapper = mounted(); await prepare(wrapper); await review(wrapper); await inspect(wrapper);
  const previousUnmounts = slotsUnmounted.mock.calls.length;
  await chooseFiles(wrapper, csvBundle('b')); expect(slotsUnmounted.mock.calls.length).toBe(previousUnmounts + 1);
  expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false);
  await button(wrapper, 'Upload and inspect').trigger('click'); await vi.waitFor(() => expect(wrapper.findComponent(GuidedIntake).exists()).toBe(true));
  expect(button(wrapper, 'Continue to field mapping').attributes('disabled')).toBeDefined(); await confirm(wrapper); expect(api.matching('/confirm?')).toHaveLength(1);
  await reviewComplexBoundaries(wrapper); await confirm(wrapper);
  const boundaries = JSON.parse(api.matching('/confirm?')[1].options.body);
  for (const source of boundaries.sources) expect(source.selection.excluded_rows).toEqual([{ sheet_id: 'sheet', row: 1, reason: 'Reviewed synthetic title row' }]);
  expect(boundaries.sources[0].selection.tables[0]).toMatchObject({ header_row: 3, first_data_row: 4, last_data_row: 4, last_column: 79 });
  expect(boundaries.sources[1].selection.tables[0]).toMatchObject({ header_row: 3, first_data_row: 4, last_data_row: 33, last_column: 14 });
  expect(wrapper.find('input[aria-label="I reviewed the complete synthetic meanings and scope"]').element.checked).toBe(false); expect(api.matching('/reviews')).toHaveLength(1);
  await review(wrapper); await inspect(wrapper); expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('200.50'); expect(wrapper.find('[data-witness-field="source_row"]').text()).toBe('4'); expect(wrapper.find('[data-witness-field="physical_column"]').text()).toBe('49');
  expect(wrapper.findComponent(OutputStub).props('review').review_id).toBe('review-batch-2');
});

test('a missing uploaded field exposes all statuses and blocks the output slot without a fixture fallback', async () => {
  const api = service(); const wrapper = mounted(); await prepare(wrapper, csvBundle('a', { BasicWages: '' })); await review(wrapper);
  expect(wrapper.findAll('.readiness-requirement')).toHaveLength(48); expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toContain('MISSING'); expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.text()).toContain('Blocked:');
  expect(api.matching('/reviews')).toHaveLength(1);
});

test.each(['reviews', 'readiness', 'witness'])('409 at %s clears all derived state and requires manual reinspection and renewed semantic review', async stage => {
  let stale = false; const api = service(url => stale && url.includes(`/${stage}?`) ? response({ error: 'Retained source changed' }, 409) : undefined);
  const wrapper = mounted(); await prepare(wrapper);
  if (stage !== 'reviews') { await review(wrapper); await inspect(wrapper); }
  stale = true;
  if (stage === 'reviews') await review(wrapper); else if (stage === 'readiness') { await button(wrapper, 'Recheck readiness').trigger('click'); await flushPromises(); } else await inspect(wrapper);
  expect(wrapper.text()).toContain('This review is stale'); expect(wrapper.find('.review-receipt').exists()).toBe(false); expect(wrapper.find('.semantic-review').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('[data-output]').exists()).toBe(false);
  const prior = api.matching('/reviews').length; stale = false; await button(wrapper, 'Re-inspect current source').trigger('click'); await flushPromises();
  expect(api.matching('/reviews')).toHaveLength(prior); expect(wrapper.find('input[aria-label="I reviewed the complete synthetic meanings and scope"]').element.checked).toBe(false);
  await review(wrapper); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(48); expect(wrapper.find('[data-output]').exists()).toBe(true);
});

test('readiness failure preserves only the verified receipt; explicit retry never appends another review', async () => {
  let fail = false; const api = service(url => fail && url.includes('/readiness?') ? response({ error: 'Readiness unavailable' }, 503) : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); await inspect(wrapper); fail = true;
  await button(wrapper, 'Recheck readiness').trigger('click'); await flushPromises(); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.find('.review-receipt').exists()).toBe(true);
  fail = false; await button(wrapper, 'Recheck readiness').trigger('click'); await flushPromises(); expect(api.matching('/reviews')).toHaveLength(1); expect(wrapper.find('[data-output]').exists()).toBe(true);
});

test('witness failure also removes completeness and output until an explicit successful readiness recheck', async () => {
  let fail = false; service(url => fail && url.includes('/witness?') ? response({ error: 'Witness unavailable' }, 503) : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); await inspect(wrapper); fail = true; await inspect(wrapper);
  expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.text()).toContain('Recheck readiness before continuing');
});

test('pending repeated review and witness clicks issue one request and unmount output while checking', async () => {
  const reviewWait = deferred(), witnessWait = deferred(); let pauseReview = true, pauseWitness = false;
  const api = service(url => pauseReview && url.includes('/reviews?') ? reviewWait.promise : pauseWitness && url.includes('/witness?') ? witnessWait.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); await wrapper.find('input[aria-label="I reviewed the complete synthetic meanings and scope"]').setValue(true);
  const save = button(wrapper, 'Confirm semantic review').element; save.dispatchEvent(new MouseEvent('click')); save.dispatchEvent(new MouseEvent('click')); await flushPromises(); expect(api.matching('/reviews')).toHaveLength(1);
  pauseReview = false; reviewWait.resolve(response(receipt(api.sources.get('batch-1')))); await flushPromises(); await inspect(wrapper);
  pauseWitness = true; const see = button(wrapper, 'Inspect source witness').element; see.dispatchEvent(new MouseEvent('click')); see.dispatchEvent(new MouseEvent('click')); await flushPromises(); expect(api.matching('/witness')).toHaveLength(2); expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.find('.witness-values').exists()).toBe(false);
  witnessWait.resolve(response(witness(api.sources.get('batch-1')))); await flushPromises(); expect(wrapper.find('[data-output]').exists()).toBe(true); expect(wrapper.find('.witness-values').exists()).toBe(true);
});

test.each(['discover', 'proposal', 'reviews', 'readiness', 'witness'])('client switch during %s aborts and discards its late response', async stage => {
  const old = deferred(); let paused = false, oldResult;
  const api = service((url, options, sources) => {
    if (!paused || !url.includes(stage === 'discover' ? '/discover' : `/${stage}?`)) return;
    const source = sources.get('batch-1');
    oldResult = stage === 'discover' ? intake(parseSource(csvBundle(), 'batch-old', 'demo', '2026-09')) : stage === 'proposal' ? proposal(source) : stage === 'reviews' ? receipt(source) : stage === 'readiness' ? readiness(source) : witness(source);
    return old.promise;
  });
  const wrapper = mounted(); await flushPromises();
  if (stage === 'discover') { await chooseFiles(wrapper); paused = true; await button(wrapper, 'Upload and inspect').trigger('click'); }
  else { await upload(wrapper); if (stage === 'proposal') paused = true; await confirm(wrapper); if (['reviews', 'readiness'].includes(stage)) { paused = true; await review(wrapper); } if (stage === 'witness') { await review(wrapper); paused = true; await inspect(wrapper); } }
  const call = api.calls.at(-1); await wrapper.setProps({ clientId: 'new-client' }); await flushPromises(); expect(call.options.signal.aborted).toBe(true);
  old.resolve(response(oldResult)); await flushPromises(); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.semantic-review').exists()).toBe(false); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.findComponent(GuidedIntake).exists()).toBe(false);
  expect(wrapper.findAll('a').every(link => link.attributes('href').endsWith('client_id=new-client'))).toBe(true);
});

test('old capability response cannot replace newer client links even when the transport ignores abort', async () => {
  const old = deferred(); const api = service(url => url.endsWith('client_id=demo') ? old.promise : undefined);
  const wrapper = mounted(); const signal = api.calls[0].options.signal; await wrapper.setProps({ clientId: 'new-client' }); await flushPromises(); expect(signal.aborted).toBe(true); old.resolve(response(capabilities('demo'))); await flushPromises(); expect(wrapper.findAll('a')).toHaveLength(4); expect(wrapper.findAll('a').every(link => link.attributes('href').endsWith('client_id=new-client'))).toBe(true);
});

test('a newer two-file selection wins over a late proposal from a previous upload', async () => {
  const old = deferred(); const api = service(url => url.includes('/batches/batch-1/proposal?') ? old.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); const signal = api.matching('/proposal')[0].options.signal;
  await upload(wrapper, csvBundle('b')); expect(signal.aborted).toBe(true); await reviewComplexBoundaries(wrapper); await confirm(wrapper);
  old.resolve(response(proposal(api.sources.get('batch-1')))); await flushPromises(); expect(wrapper.text()).toContain('Confirmed run: batch-2'); expect(wrapper.find('[data-source-role="payroll"] .semantic-selector').text()).toContain('SignatureCaptureState'); expect(api.matching('/reviews')).toHaveLength(0);
});

test.each(['month', 'restart', 'cancel', 'unmount'])('%s clears current state and cannot resurrect a pending witness', async action => {
  const old = deferred(); let paused = false; const api = service(url => paused && url.includes('/witness?') ? old.promise : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); await inspect(wrapper); paused = true; await inspect(wrapper); const signal = api.matching('/witness').at(-1).options.signal;
  if (action === 'month') await wrapper.find('input[type="month"]').setValue('2026-10');
  else if (action === 'unmount') dispose(wrapper);
  else await button(wrapper, action === 'restart' ? 'Restart source inspection' : 'Cancel current check').trigger('click');
  expect(signal.aborted).toBe(true); old.resolve(response(witness(api.sources.get('batch-1')))); await flushPromises();
  if (action !== 'unmount') { expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('.witness-values').exists()).toBe(false); expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.find('.semantic-review').exists()).toBe(false); }
  if (action === 'month') { expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined(); expect(wrapper.text()).toContain('September 2026 only'); }
});

test('an old GuidedIntake event after restart cannot inspect or review a batch', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises(); await upload(wrapper); const old = wrapper.findComponent(GuidedIntake);
  await button(wrapper, 'Choose different files').trigger('click'); old.vm.$emit('confirmed', batch(api.sources.get('batch-1'))); await flushPromises(); expect(api.matching('/proposal')).toHaveLength(0); expect(wrapper.findComponent(GuidedIntake).exists()).toBe(false); expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
});

test('unmount during pending review aborts it and cannot initiate readiness from a late receipt', async () => {
  const old = deferred(); const api = service(url => url.includes('/reviews?') ? old.promise : undefined); const wrapper = mounted(); await prepare(wrapper); await review(wrapper); const signal = api.matching('/reviews')[0].options.signal; dispose(wrapper); expect(signal.aborted).toBe(true); old.resolve(response(receipt(api.sources.get('batch-1')))); await flushPromises(); expect(api.matching('/readiness')).toHaveLength(0);
});

test.each([
  ['unaccounted required instance', result => { result.readiness.requirements[6].present = 0; }],
  ['unreported source issue', result => { result.readiness.issue_count = 1; }],
  ['unrecognized data state', result => { result.readiness.data_state = 'UNRECOGNIZED'; }],
  ['unrecognized population state', result => { result.readiness.population_state = 'UNRECOGNIZED'; }],
  ['unrecognized status', result => { result.readiness.requirements[6].status = 'UNRECOGNIZED'; }],
  ['incorrect body denominator', result => { result.readiness.body_instances = 0; }],
  ['wrong header writes', result => { result.readiness.header_writes = 0; }],
  ['missing source issue count', result => { delete result.readiness.issue_count; }],
  ['wrong present total', result => { result.readiness.present_values = 0; }],
  ['wrong generated total', result => { result.readiness.generated = 0; }],
  ['wrong none-confirmed total', result => { result.readiness.none_confirmed = 0; }],
  ['wrong capture total', result => { result.readiness.capture_required = 0; }],
  ['invented body ID', result => { result.readiness.requirements[6].semantic_id = 'pilot.invented'; }],
  ['invented scope ID', result => { result.readiness.scope_requirements[0].semantic_id = 'scope.invented'; }],
  ['swapped outcome roles', result => { const rows = result.readiness.requirements; Object.assign(rows[0], { status: 'PRESENT', present: 1, generated: 0 }); Object.assign(rows[6], { status: 'GENERATED', present: 0, generated: 1 }); }],
  ['daily denominator distortion', result => { result.readiness.requirements[3].required_instances--; result.readiness.requirements[3].present--; result.readiness.requirements[6].required_instances++; result.readiness.requirements[6].present++; }],
  ['slot redistribution', result => { result.readiness.requirements[0].output_slots--; result.readiness.requirements[6].output_slots++; }],
  ['incorrect not-in-month count', result => { result.readiness.requirements[3].not_in_month = 0; }],
  ['complete scope missing', result => { Object.assign(result.readiness.scope_requirements[0], { status: 'MISSING', present: 0, missing: 1 }); }],
  ['missing row', result => result.readiness.requirements.pop()],
  ['missing scope row', result => result.readiness.scope_requirements.pop()],
  ['duplicate row', result => { result.readiness.requirements[43] = result.readiness.requirements[0]; }],
  ['missing generated count', result => { delete result.readiness.requirements[0].generated; }],
  ['mismatched selected rows', result => { result.readiness.selected_rows = 30; }],
  ['body/scope duplicate', result => { result.readiness.scope_requirements[0].semantic_id = result.readiness.requirements[0].semantic_id; }],
  ['wrong profile', result => { result.readiness.profile_id = 'other'; }],
  ['wrong period', result => { result.readiness.period = '2026-10'; }],
  ['missing blocker array', result => { delete result.readiness.blocking_reasons; }],
  ['non-array blockers', result => { result.readiness.blocking_reasons = {}; }],
  ['blank blocker', result => { result.readiness.blocking_reasons = [' ']; }],
  ['oversized blocker', result => { result.readiness.blocking_reasons = ['a'.repeat(513)]; }],
  ['too many blockers', result => { result.readiness.blocking_reasons = Array.from({ length: 257 }, (_, i) => `reason-${i}`); }],
  ['duplicate blocker', result => { result.readiness.blocking_reasons = ['duplicate', 'duplicate']; }],
  ['contradictory blocker', result => { result.readiness.blocking_reasons = ['control.currency:MISSING']; }],
  ['missing completeness flag', result => { delete result.readiness.complete_for_synthetic_preview; }],
  ['wrong planned cells', result => { result.readiness.planned_cells = 84; }],
  ['legal qualification', result => { result.readiness.legal_qualified = true; }],
  ['release allowed', result => { result.readiness.statutory_release_allowed = true; }],
  ['mismatched review', result => { result.review_digest = 'wrong'; }],
  ['malformed record', result => { result.readiness.scope_requirements[0] = null; }],
  ['missing slots', result => { delete result.readiness.scope_requirements[0].output_slots; }],
  ['contradictory complete', result => { result.readiness.requirements[6].missing = 1; }],
])('malformed readiness: %s fails closed with no fallback counts or output', async (_, mutate) => {
  const api = service((url, options, sources) => { if (!url.includes('/readiness?')) return; const result = readiness(sources.get('batch-1')); mutate(result); return response(result); });
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(0); expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.find('.source-witness').exists()).toBe(false); expect(wrapper.find('[role="alert"]').exists()).toBe(true); expect(api.matching('/reviews')).toHaveLength(1);
});

test('unknown scope and invalid body statuses remain visible as blockers; null witness has an explicit reason', async () => {
  service((url, options, sources) => {
    if (url.includes('/readiness?')) { const result = readiness(sources.get('batch-1')); Object.assign(result.readiness, { complete_for_synthetic_preview: false, data_state: 'BLOCKED', issue_count: 1, blocking_reasons: ['pilot.basic_plus_da:INVALID_SOURCE', 'scope.establishment_name_address:UNKNOWN_SCOPE'] }); Object.assign(result.readiness.scope_requirements[0], { status: 'MISSING', present: 0, missing: 1, reason: 'UNKNOWN_SCOPE' }); Object.assign(result.readiness.requirements[6], { status: 'BLOCKED', invalid_issue_count: 1, reason: 'INVALID_SOURCE' }); return response(result); }
    if (url.includes('/witness?')) return response({ review_id: 'review-batch-1', review_digest: 'digest-batch-1', witness_sample: null, reason: 'NO_CONFIRMED_SOURCE_WITNESS' });
  });
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); expect(wrapper.findAll('.readiness-requirement')).toHaveLength(48); expect(wrapper.find('[data-semantic-id="scope.establishment_name_address"]').text()).toContain('UNKNOWN'); expect(wrapper.find('[data-semantic-id="pilot.basic_plus_da"]').text()).toContain('INVALID'); expect(wrapper.find('[data-output]').exists()).toBe(false); await inspect(wrapper); expect(wrapper.text()).toContain('NO_CONFIRMED_SOURCE_WITNESS'); expect(wrapper.find('.witness-values').exists()).toBe(false);
});

test.each([null, [], 'wrong', {}, { table_role: 'payroll' }])('malformed selector %j cannot produce a semantic review', async entry => {
  service((url, options, sources) => { if (!url.includes('/proposal?')) return; const result = proposal(sources.get('batch-1')); result.selectors[0] = entry; return response(result); });
  const wrapper = mounted(); await prepare(wrapper); expect(wrapper.find('.semantic-review').exists()).toBe(false); expect(wrapper.text()).toContain('mapping proposal is incomplete');
});

test.each([null, [], 'wrong', {}, { sources: [null, null] }])('malformed discovery %j cannot crash actual GuidedIntake or produce source state', async result => {
  service(url => url === '/api/intakes/discover' ? response(result) : undefined); const wrapper = mounted(); await flushPromises(); await chooseFiles(wrapper); await button(wrapper, 'Upload and inspect').trigger('click'); await flushPromises(); expect(wrapper.findComponent(GuidedIntake).exists()).toBe(false); expect(wrapper.find('[role="alert"]').exists()).toBe(true); expect(wrapper.find('[data-output]').exists()).toBe(false);
});

test.each(['synthetic_only', 'identity_qualified', 'period', 'body_requirement_count', 'scope_requirement_count', 'body_slots', 'planned_cells', 'samples'])('missing capability %s keeps optional feature closed', async key => {
  const value = capabilities(); delete value[key]; service(url => url.includes('/capabilities?') ? response(value) : undefined); const wrapper = mounted(); await flushPromises(); expect(wrapper.find('input[type="file"]').exists()).toBe(false); expect(wrapper.find('[role="alert"]').text()).toContain('supported optional synthetic-only contract');
});

test('sample bundles reject unsafe, wrong-client and malformed file URLs without rewriting valid links', async () => {
  const value = capabilities();
  const bad = ['https://evil.invalid/file', '//evil.invalid/file', `${ROOT}/../private?client_id=demo`, `${ROOT}/a/../samples/a?client_id=demo`, `${ROOT}/%2e%2e/a?client_id=demo`, `${ROOT}/samples/%252e/a?client_id=demo`, `${ROOT}/samples/a?client_id=other`, `${ROOT}/samples/a?client_id=demo&client_id=other`, `${ROOT}/samples/a?client_id=demo&extra=yes`, `${ROOT}/samples/a?client_id=demo#fragment`];
  value.samples.push(...bad.map((url, index) => ({ id: `unsafe-${index}`, label: 'Unsafe bundle', files: [{ role: 'payroll', label: 'Payroll', url }, capabilities().samples[0].files[1]] })), null, [], 'bad', { id: 'bad', label: 'Bad', files: [null, {}] });
  service(url => url.includes('/capabilities?') ? response(value) : undefined); const wrapper = mounted(); await flushPromises(); expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(capabilities().samples.flatMap(sample => sample.files.map(file => file.url))); expect(wrapper.text()).toContain('Some sample bundles were rejected');
});

test('exact strings stay inert and witness money is never converted through floating point', async () => {
  service((url, options, sources) => {
    if (url.includes('/proposal?')) { const value = proposal(sources.get('batch-1')); value.selectors[0].source_label = '<img src=x onerror=alert(1)>'; return response(value); }
    if (url.includes('/witness?')) { const value = witness(sources.get('batch-1')); value.witness_sample.exact_value = '9007199254740993.25'; return response(value); }
  });
  const wrapper = mounted(); await prepare(wrapper); expect(wrapper.find('.semantic-review img').exists()).toBe(false); expect(wrapper.text()).toContain('<img src=x onerror=alert(1)>'); await review(wrapper); await inspect(wrapper); expect(wrapper.find('[data-witness-field="exact_value"]').text()).toBe('9007199254740993.25');
});


test('one file, extra files and unsupported types cannot start an upload; query uses only the exact encoded client', async () => {
  const api = service(); const wrapper = mounted({ clientId: 'sample +&? /client' }); await flushPromises();
  expect(api.calls[0].url).toBe(`${ROOT}/capabilities?client_id=sample%20%2B%26%3F%20%2Fclient`);
  const bundle = csvBundle(); await chooseFiles(wrapper, bundle.slice(0, 1)); expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
  await chooseFiles(wrapper, [...bundle, bundle[0]]); expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
  await chooseFiles(wrapper, [{ ...bundle[0], name: 'unsupported.txt' }, bundle[1]]); expect(wrapper.text()).toContain('Choose the two synthetic CSV source files for this optional test profile'); expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
  expect(api.matching('/discover')).toHaveLength(0);
});

test('disabled and temporarily unavailable capability responses are recoverable without displaying invented sources', async () => {
  let mode = 'disabled'; const api = service(url => url.includes('/capabilities?') ? mode === 'disabled' ? response({ enabled: false }) : mode === 'failed' ? response({ error: 'Service offline' }, 503) : undefined : undefined);
  const wrapper = mounted(); await flushPromises(); expect(wrapper.text()).toContain('disabled in this environment'); expect(wrapper.find('input[type="file"]').exists()).toBe(false);
  mode = 'failed'; await button(wrapper, 'Check availability again').trigger('click'); await flushPromises(); expect(wrapper.text()).toContain('Service offline');
  mode = 'ready'; await button(wrapper, 'Check availability again').trigger('click'); await flushPromises(); expect(wrapper.findAll('a')).toHaveLength(4); expect(api.matching('/discover')).toHaveLength(0);
});

test('unreadable HTTP 409 still invalidates all reviewed state by status', async () => {
  let stale = false; service(url => stale && url.includes('/readiness?') ? { ok: false, status: 409, json: async () => { throw Error('Unreadable body'); } } : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); stale = true; await button(wrapper, 'Recheck readiness').trigger('click'); await flushPromises();
  expect(wrapper.text()).toContain('This review is stale'); expect(wrapper.find('.semantic-review').exists()).toBe(false); expect(wrapper.find('.review-receipt').exists()).toBe(false); expect(wrapper.find('[data-output]').exists()).toBe(false);
});

test('a mismatched receipt cannot initiate completeness checks or mount output', async () => {
  const api = service((url, options, sources) => url.includes('/reviews?') ? response({ ...receipt(sources.get('batch-1')), batch_id: 'other-batch' }) : undefined);
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper); expect(api.matching('/readiness')).toHaveLength(0); expect(wrapper.text()).toContain('review receipt does not match'); expect(wrapper.find('[data-output]').exists()).toBe(false);
});


test('shared currency, unit and control blockers are actionable even when all 48 output requirements appear present', async () => {
  service((url, options, sources) => {
    if (!url.includes('/readiness?')) return;
    const result = readiness(sources.get('batch-1'));
    Object.assign(result.readiness, { complete_for_synthetic_preview: false, data_state: 'BLOCKED', issue_count: 3, blocking_reasons: ['control.currency:SOURCE_EVIDENCE_MISSING', 'control.gross:CONTROL_MISMATCH', 'control.payable_unit:UNKNOWN_UNIT'] });
    return response(result);
  });
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper);
  expect(wrapper.findAll('.readiness-requirement')).toHaveLength(48);
  expect(wrapper.findAll('.source-blocker').map(item => item.text())).toEqual(['control.currency:SOURCE_EVIDENCE_MISSING', 'control.gross:CONTROL_MISMATCH', 'control.payable_unit:UNKNOWN_UNIT']);
  expect(wrapper.text()).toContain('Shared currency, units and controls'); expect(wrapper.find('[data-output]').exists()).toBe(false);
});


test('blank scope evidence keeps its empty optional detail and explicit blocking reason without an output slot', async () => {
  service((url, options, sources) => {
    if (!url.includes('/readiness?')) return;
    const result = readiness(sources.get('batch-1'));
    Object.assign(result.readiness, { complete_for_synthetic_preview: false, data_state: 'BLOCKED', blocking_reasons: ['scope.establishment_name_address:REQUIRED_FACT_MISSING'] });
    Object.assign(result.readiness.scope_requirements[0], { present: 0, missing: 1, status: 'MISSING', reason: '' });
    return response(result);
  });
  const wrapper = mounted(); await prepare(wrapper); await review(wrapper);
  expect(wrapper.findAll('.readiness-requirement')).toHaveLength(48); expect(wrapper.find('[data-semantic-id="scope.establishment_name_address"]').text()).toContain('MISSING');
  expect(wrapper.find('.source-blocker').text()).toBe('scope.establishment_name_address:REQUIRED_FACT_MISSING'); expect(wrapper.find('[data-output]').exists()).toBe(false); expect(wrapper.find('[role="alert"]').exists()).toBe(false);
});

test('the optional complete profile offers only admitted CSV files while generic intake stays separate', async () => {
  const api = service(); const wrapper = mounted(); await flushPromises();
  expect(wrapper.find('input[type="file"]').attributes('accept')).toBe('.csv');
  const bundle = csvBundle(); bundle[0].name = 'unsupported-for-this-profile.xlsx';
  await chooseFiles(wrapper, bundle);
  expect(wrapper.text()).toContain('Choose the two synthetic CSV source files for this optional test profile.');
  expect(button(wrapper, 'Upload and inspect').attributes('disabled')).toBeDefined();
  expect(api.matching('/api/intakes/discover')).toHaveLength(0);
});
