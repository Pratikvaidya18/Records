import { mount, flushPromises } from '@vue/test-utils';
import { test, expect, vi, afterEach } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';

const clone = value => JSON.parse(JSON.stringify(value));
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => clone(body) });
const button = (wrapper, label) => wrapper.findAll('button').find(item => item.text() === label || item.text().includes(label));
const proposalRow = (wrapper, key) => wrapper.find(`.mapping-proposal[data-source-key="${key}"]`);
const field = (wrapper, label) => wrapper.find(`select[aria-label="Map ${label}"]`);
const fields = { fields: [
  { key: 'employee_id', label: 'Employee ID' },
  { key: 'employee_name', label: 'Employee name' },
  { key: 'gross_wages', label: 'Gross wages' },
  { key: 'attendance_days', label: 'Attendance days' },
] };
const proposal = (source_key, target, overrides = {}) => ({
  source_key, label: source_key, target, status: 'suggested', origin: 'global_alias',
  rule_id: 'employee-code', rule_version: 'mapping-proposals-v1',
  reason: 'An exact reviewed synonym matches this source label.', review_required: true,
  source_selection_fingerprint: 'source-fingerprint', schema_version: 'canonical-schema-v1',
  ...overrides,
});
const fixture = () => ({
  id: 'proposal-batch', client_id: 'demo', revision: 4, period: '2026-10',
  status: 'mapping_required', findings: [], canonical: [], tables: [{
    id: 't', file_name: 'source.csv', sheet_name: 'CSV', headers: ['C001', 'C002', 'C003'],
    source_columns: [
      { key: 'C001', label: 'Employee Code', column: 1 },
      { key: 'C002', label: 'Employee Name', column: 2 },
      { key: 'C003', label: 'Gross Wages', column: 3 },
    ],
    source_selection_fingerprint: 'source-fingerprint', mappings: {}, grain: '',
    collapse_repeated_payroll: false, profile_suggestions: [],
    rows: [{ row_number: 2, values: { C001: 'E001', C002: 'Sample Employee', C003: '100.00' } }],
    mapping_proposals: [
      proposal('C001', 'employee_id'),
      proposal('C002', 'employee_name', { origin: 'canonical_label', rule_id: 'canonical-label' }),
      proposal('C003', 'gross_wages', { origin: 'canonical_label', rule_id: 'canonical-label' }),
    ],
  }],
});
const reader = (url, batch) => url === '/api/health' ? {} : url === '/api/fields' ? fields
  : url.startsWith('/api/batches?') ? { batches: [batch] } : batch;
const wrappers = [];
async function mounted(batch, server = async (url) => response(reader(url, batch))) {
  vi.stubGlobal('fetch', vi.fn(server));
  const wrapper = mount(App, { global: { plugins: [[Quasar, { components: { QBtn } }]] } });
  wrappers.push(wrapper);
  await flushPromises();
  await button(wrapper, 'Open').trigger('click');
  await flushPromises();
  return wrapper;
}
const writes = () => fetch.mock.calls.filter(([, options]) => options?.method && options.method !== 'GET');
const forceClick = async element => {
  // A disabled DOM control and its handler must both guard against stale/repeated events.
  element.element.dispatchEvent(new MouseEvent('click', { bubbles: true }));
  await flushPromises();
};
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals(); });

test('proposals display labels, reasons and provenance without applying, saving, approving or choosing frequency', async () => {
  const wrapper = await mounted(fixture());
  expect(wrapper.find('[aria-label="Field mapping suggestions"]').text()).toContain('Field suggestions need your review');
  const row = proposalRow(wrapper, 'C001');
  expect(row.text()).toContain('Employee Code (A)');
  expect(row.text()).toContain('Proposed field: Employee ID');
  expect(row.text()).toContain('An exact reviewed synonym matches this source label.');
  expect(row.text()).toContain('Global synonym rule');
  expect(row.text()).toContain('employee-code');
  expect(row.text()).toContain('mapping-proposals-v1');
  expect(row.text()).toContain('canonical-schema-v1');
  expect(row.text()).toContain('source-fingerprint');
  expect(proposalRow(wrapper, 'C002').text()).toContain('Canonical field label');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(wrapper.find('.grain select').element.value).toBe('');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  expect(writes()).toHaveLength(0);
});

test('individual application fills only that absent draft field with no request, approval or grain change', async () => {
  const wrapper = await mounted(fixture());
  await button(proposalRow(wrapper, 'C001'), 'Use suggestion').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('employee_id');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(wrapper.find('.grain select').element.value).toBe('');
  expect(button(wrapper, 'Save mapping').attributes('disabled')).toBeDefined();
  expect(button(proposalRow(wrapper, 'C001'), 'Use suggestion').attributes('disabled')).toBeDefined();
  expect(proposalRow(wrapper, 'C001').text()).toContain('Your draft choice is kept');
  expect(writes()).toHaveLength(0);
});

test('bulk use preserves existing edits and explicit blanks, and a deliberate manual selector may still change them', async () => {
  const batch = fixture();
  batch.tables[0].mappings = { C001: '', C002: 'attendance_days' };
  const wrapper = await mounted(batch);
  expect(button(proposalRow(wrapper, 'C001'), 'Use suggestion').attributes('disabled')).toBeDefined();
  expect(proposalRow(wrapper, 'C001').text()).toContain('Your Do not use choice is kept');
  await button(wrapper, 'Use suggested fields').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('attendance_days');
  expect(field(wrapper, 'Gross Wages (C)').element.value).toBe('gross_wages');
  expect(button(wrapper, 'Use suggested fields').attributes('disabled')).toBeDefined();
  await forceClick(button(proposalRow(wrapper, 'C001'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  await field(wrapper, 'Employee Code (A)').setValue('employee_id');
  await field(wrapper, 'Employee Name (B)').setValue('employee_name');
  await field(wrapper, 'Gross Wages (C)').setValue('');
  await forceClick(button(wrapper, 'Use suggested fields'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('employee_id');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('employee_name');
  expect(field(wrapper, 'Gross Wages (C)').element.value).toBe('');
  expect(writes()).toHaveLength(0);
});

test('using proposals sends mapping choices only after the explicit Save action and retains its revision contract', async () => {
  const batch = fixture();
  const requests = [];
  const wrapper = await mounted(batch, async (url, options = {}) => {
    if (options.method) requests.push({ url, method: options.method, body: options.body && JSON.parse(options.body) });
    return response(reader(url, batch));
  });
  await button(wrapper, 'Use suggested fields').trigger('click');
  expect(requests).toEqual([]);
  expect(wrapper.find('.grain select').element.value).toBe('');
  await wrapper.find('.grain select').setValue('monthly');
  await button(wrapper, 'Save mapping').trigger('click');
  await flushPromises();
  expect(requests).toHaveLength(2);
  expect(requests[0]).toEqual({
    url: '/api/batches/proposal-batch/mapping?client_id=demo', method: 'PUT', body: {
      expected_revision: 4, save_profile: true,
      tables: [{ table_id: 't', mappings: { C001: 'employee_id', C002: 'employee_name', C003: 'gross_wages' }, grain: 'monthly', collapse_repeated_payroll: false }],
    },
  });
  expect(requests[1]).toEqual({ url: '/api/batches/proposal-batch/validate?client_id=demo', method: 'POST', body: undefined });
});

test('unresolved, ambiguous and collision proposals show candidate context without use controls', async () => {
  const batch = fixture();
  batch.tables[0].mapping_proposals = [
    proposal('C001', undefined, { status: 'unresolved', origin: 'none', reason: 'No approved synonym matches.' }),
    proposal('C002', undefined, { status: 'ambiguous', candidate_targets: ['employee_id', 'employee_name'], reason: 'This label has more than one meaning.' }),
    proposal('C003', 'gross_wages', { status: 'conflict', reason: 'Two source fields compete for this target.' }),
  ];
  const wrapper = await mounted(batch);
  expect(proposalRow(wrapper, 'C001').text()).toContain('Unresolved · choose manually');
  expect(proposalRow(wrapper, 'C002').text()).toContain('Ambiguous · choose manually');
  expect(proposalRow(wrapper, 'C002').text()).toContain('Possible fields: Employee ID, Employee name');
  expect(proposalRow(wrapper, 'C003').text()).toContain('Target collision · choose manually');
  expect(wrapper.findAll('.mapping-proposal button')).toHaveLength(0);
  expect(button(wrapper, 'Use suggested fields')).toBeUndefined();
  expect(writes()).toHaveLength(0);
});

test('client profile proposals stay display-only and the existing profile path preserves blank dispositions and reference', async () => {
  const batch = fixture();
  const profile = { id: 'profile-a', version: 2, mappings: { C001: 'employee_id', C002: '', C003: 'gross_wages' }, grain: 'daily', collapse_repeated_payroll: true, numeric_policy: 'strict-decimal-v1', review_required: true };
  batch.tables[0].profile_suggestions = [profile];
  batch.tables[0].mapping_proposals = [
    proposal('C001', 'employee_id', { status: 'client_profile', origin: 'client_profile', profile_reference: { id: 'profile-a', version: 2 } }),
    proposal('C002', undefined, { status: 'preserved_blank', origin: 'client_profile', profile_reference: { id: 'profile-a', version: 2 } }),
    proposal('C003', 'gross_wages', { status: 'client_profile', origin: 'client_profile', profile_reference: { id: 'profile-a', version: 2 } }),
  ];
  const wrapper = await mounted(batch);
  expect(proposalRow(wrapper, 'C001').text()).toContain('profile-a v2');
  expect(proposalRow(wrapper, 'C002').text()).toContain('Blank choice preserved');
  expect(wrapper.findAll('.mapping-proposal button')).toHaveLength(0);
  expect(button(wrapper, 'Use suggested fields')).toBeUndefined();
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(wrapper.find('.grain select').element.value).toBe('');
  await button(wrapper, 'Use saved mapping v2').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('employee_id');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(wrapper.find('.grain select').element.value).toBe('daily');
  expect(wrapper.find('.profile-review-note').text()).toContain('Saved mapping v2 is a suggestion');
  expect(writes()).toHaveLength(0);
});

test('global application cannot bypass a compatible client profile even if mixed proposals are returned', async () => {
  const batch = fixture();
  batch.tables[0].profile_suggestions = [{ id: 'profile-a', version: 2, mappings: { C001: '', C002: '', C003: '' }, grain: 'monthly' }];
  const wrapper = await mounted(batch);
  expect(button(wrapper, 'Use suggested fields').attributes('disabled')).toBeDefined();
  expect(proposalRow(wrapper, 'C001').text()).toContain('Global suggestions cannot fill its blank choices');
  await forceClick(button(wrapper, 'Use suggested fields'));
  await forceClick(button(proposalRow(wrapper, 'C001'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(wrapper.find('.grain select').element.value).toBe('');
  expect(writes()).toHaveLength(0);
});

test('existing mapping and preserved blank proposals are read-only', async () => {
  const batch = fixture();
  batch.tables[0].mappings = { C001: 'employee_name', C002: '' };
  batch.tables[0].mapping_proposals = [
    proposal('C001', 'employee_name', { status: 'existing_mapping', origin: 'existing_mapping' }),
    proposal('C002', undefined, { status: 'preserved_blank', origin: 'existing_mapping' }),
  ];
  const wrapper = await mounted(batch);
  expect(proposalRow(wrapper, 'C001').text()).toContain('Existing mapping preserved');
  expect(proposalRow(wrapper, 'C002').text()).toContain('Blank choice preserved');
  expect(wrapper.findAll('.mapping-proposal button')).toHaveLength(0);
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('employee_name');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(writes()).toHaveLength(0);
});

test('suggestions cannot introduce a target collision with a manual draft field', async () => {
  const batch = fixture();
  batch.tables[0].mappings = { C002: 'employee_id' };
  const wrapper = await mounted(batch);
  expect(proposalRow(wrapper, 'C001').text()).toContain('Another draft field already uses this target');
  await button(wrapper, 'Use suggested fields').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('employee_id');
  expect(field(wrapper, 'Gross Wages (C)').element.value).toBe('gross_wages');
  expect(writes()).toHaveLength(0);
});

test('stale source or unsupported schema suggestions require manual review; legacy schema fingerprint stays bound', async () => {
  const batch = fixture();
  batch.tables[0].schema_fingerprint = batch.tables[0].source_selection_fingerprint;
  delete batch.tables[0].source_selection_fingerprint;
  batch.tables[0].mapping_proposals[0].source_selection_fingerprint = 'old-source';
  batch.tables[0].mapping_proposals[1].schema_version = 'unknown-schema';
  const wrapper = await mounted(batch);
  expect(button(proposalRow(wrapper, 'C001'), 'Use suggestion').attributes('disabled')).toBeDefined();
  expect(button(proposalRow(wrapper, 'C002'), 'Use suggestion').attributes('disabled')).toBeDefined();
  expect(proposalRow(wrapper, 'C001').text()).toContain('does not match the current source selection or supported schema');
  await button(wrapper, 'Use suggested fields').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(field(wrapper, 'Gross Wages (C)').element.value).toBe('gross_wages');
  await field(wrapper, 'Employee Code (A)').setValue('employee_id');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('employee_id');
  expect(writes()).toHaveLength(0);
});

test('stale or absent global rule versions cannot fill the draft while the supported version remains usable', async () => {
  const batch = fixture();
  batch.tables[0].mapping_proposals[0].rule_version = 'mapping-proposals-v0';
  delete batch.tables[0].mapping_proposals[1].rule_version;
  const wrapper = await mounted(batch);
  expect(proposalRow(wrapper, 'C001').text()).toContain('unsupported rule version');
  expect(button(proposalRow(wrapper, 'C001'), 'Use suggestion').attributes('disabled')).toBeDefined();
  expect(button(proposalRow(wrapper, 'C002'), 'Use suggestion').attributes('disabled')).toBeDefined();
  await button(wrapper, 'Use suggested fields').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(field(wrapper, 'Gross Wages (C)').element.value).toBe('gross_wages');
  expect(writes()).toHaveLength(0);
});

test('missing source snapshots cannot make proposals usable or materialize draft choices', async () => {
  const batch = fixture();
  delete batch.tables[0].source_selection_fingerprint;
  delete batch.tables[0].mapping_proposals[0].source_selection_fingerprint;
  const wrapper = await mounted(batch);
  expect(button(wrapper, 'Use suggested fields').attributes('disabled')).toBeDefined();
  expect(button(proposalRow(wrapper, 'C001'), 'Use suggestion').attributes('disabled')).toBeDefined();
  expect(proposalRow(wrapper, 'C001').text()).toContain('Source selection: Not supplied');
  expect(proposalRow(wrapper, 'C002').text()).toContain('does not match the current source selection or supported schema');
  await forceClick(button(wrapper, 'Use suggested fields'));
  await forceClick(button(proposalRow(wrapper, 'C001'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(wrapper.find('.grain select').element.value).toBe('');
  expect(writes()).toHaveLength(0);
});

test('busy Save disables proposal controls and guards already queued click handlers', async () => {
  const batch = fixture();
  batch.tables[0].grain = 'monthly';
  let finishSave;
  const wrapper = await mounted(batch, async (url, options = {}) => {
    if (options.method === 'PUT') return new Promise(resolve => { finishSave = () => resolve(response(batch)); });
    return response(reader(url, batch));
  });
  await button(wrapper, 'keep remaining unassigned columns unmapped').trigger('click');
  await button(wrapper, 'Save mapping').trigger('click');
  expect(button(wrapper, 'Use suggested fields').attributes('disabled')).toBeDefined();
  expect(button(proposalRow(wrapper, 'C001'), 'Use suggestion').attributes('disabled')).toBeDefined();
  await forceClick(button(wrapper, 'Use suggested fields'));
  await forceClick(button(proposalRow(wrapper, 'C001'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(writes()).toHaveLength(1);
  finishSave();
  await flushPromises();
});

test('409 conflict preserves manual blanks and blocks proposal application until deliberate conflict review', async () => {
  const batch = fixture();
  batch.tables[0].grain = 'monthly';
  const latest = clone(batch);
  latest.revision = 5;
  let gets = 0;
  const wrapper = await mounted(batch, async (url, options = {}) => {
    if (options.method === 'PUT') return response({ error: 'Stale expected_revision' }, 409);
    if (url.startsWith('/api/batches/proposal-batch') && !options.method) return response(++gets === 1 ? batch : latest);
    return response(reader(url, batch));
  });
  await field(wrapper, 'Employee Name (B)').setValue('employee_name');
  await field(wrapper, 'Employee Name (B)').setValue('');
  await button(wrapper, 'keep remaining unassigned columns unmapped').trigger('click');
  await button(wrapper, 'Save mapping').trigger('click');
  await flushPromises();
  expect(wrapper.text()).toContain('Mappings changed. Your edits are preserved.');
  expect(button(wrapper, 'Use suggested fields').attributes('disabled')).toBeDefined();
  await forceClick(button(wrapper, 'Use suggested fields'));
  await forceClick(button(proposalRow(wrapper, 'C001'), 'Use suggestion'));
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(writes()).toHaveLength(1);
  await button(wrapper, 'Review my edits as manual mapping').trigger('click');
  await button(wrapper, 'Use suggested fields').trigger('click');
  expect(field(wrapper, 'Employee Code (A)').element.value).toBe('');
  expect(field(wrapper, 'Employee Name (B)').element.value).toBe('');
  expect(field(wrapper, 'Gross Wages (C)').element.value).toBe('');
  await field(wrapper, 'Employee Code (A)').setValue('employee_id');
  await field(wrapper, 'Gross Wages (C)').setValue('gross_wages');
  expect(writes()).toHaveLength(1);
});
