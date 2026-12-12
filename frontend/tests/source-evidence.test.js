import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import SourceEvidenceReview from '../src/SourceEvidenceReview.vue';

const id = 'a'.repeat(32), sourceHash = 'b'.repeat(64), manifestHash = 'c'.repeat(64);
const quarantine = { accepted: false, canonical_admission: 'forbidden_in_this_adapter', mode: 'synthetic-development-review-only' };
const gates = ['formula_cache_freshness_evidence', 'explicit_cache_use_approval', 'mapping_grain_and_period_review', 'existing_canonical_validation_and_legal_qualification'];
const source = () => ({ ...quarantine, schema: 'chunked-source-evidence-v1-review-only', evidence_id: id, source_sha256: sourceHash, manifest_sha256: manifestHash, period: '2026-09', client_id: 'demo', required_review_gates: gates, coverage: { sheet_count: 2, totals: { explicit_cells: 100107, formula_cells: 44, literal_cells: 100063 }, sheets: [{ sheet_index: 1, rows: 1001, columns: 100, counts: { explicit_cells: 100100, formula_cells: 44 } }, { sheet_index: 2, rows: 7, columns: 1, counts: { explicit_cells: 7, formula_cells: 0 } }] }, limits: { existing_application_entry_cap: 100000 } });
const cell = (column, formula = false) => ({ row: 1, column, coordinate: `${String.fromCharCode(64 + column)}1`, accepted: false, origin: formula ? 'formula' : 'literal', value: { kind: 'number', raw_value: formula ? '0.0' : '9007199254740993.00', source_bytes_hex: '00000000' }, formula: formula ? { cache_trusted: false, cache_freshness: 'unknown', formula_semantics_evaluated: false, token_bytes_hex: '1e0100', saved_cache: { raw_value: '0.0' } } : null, style: { style_interpretation: 'not_applied_to_value' }, biff_source: { record_offset: 119, source_record_sha256: 'd'.repeat(64) } });
const page = (offset = 0, sheet = 1) => ({ ...quarantine, evidence_id: id, source_sha256: sourceHash, manifest_sha256: manifestHash, sheet_index: sheet, offset, total: sheet === 1 ? 100100 : 7, returned: 2, next_offset: offset + 2, cells: [cell(1, true), cell(2)] });
const receipt = request => ({ accepted: false, canonical_admission: 'forbidden', status: 'quarantined_mapping_draft', selection_id: 'selection-1', evidence_id: id, client_id: 'demo', period: '2026-09', source_sha256: sourceHash, selection_fingerprint: 'e'.repeat(64), request, receipt: { ...quarantine, source_sha256: sourceHash, manifest_sha256: manifestHash, selected_explicit_cells: 40, selected_formula_cells: 1, cumulative_source_selected_cells: 40, source_total_explicit_cells: 100107, selection_content_sha256: 'f'.repeat(64), required_review_gates: gates } });
const response = (body, status = 200) => ({ ok: status < 400, status, json: async () => structuredClone(body) });
const button = (wrapper, text) => wrapper.findAll('button').find(item => item.text().includes(text));
const wrappers = [];
function setup(handler, props = {}) {
  const calls = []; const fallback = (url, options = {}) => url === '/api/fields' ? response({ fields: [{ key: 'employee_id', label: 'Employee ID' }, { key: 'gross_wages', label: 'Gross wages' }] }) : options.method === 'POST' && url.includes('/selections?') ? response(receipt(JSON.parse(options.body)), 201) : options.method === 'POST' ? response(source(), 201) : url.includes('/cells?') ? response(page(Number(new URL(url, 'http://local').searchParams.get('offset')), Number(new URL(url, 'http://local').searchParams.get('sheet_index')))) : url.includes('/selections?') ? response({ ...quarantine, selections: [] }) : url.includes(`/${id}?`) ? response(source()) : response({ ...quarantine, references: [] });
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => { calls.push({ url, options }); return handler ? handler(url, options, fallback) : fallback(url, options); }));
  const wrapper = mount(SourceEvidenceReview, { props: { clientId: 'demo', period: '2026-09', ...props } }); wrappers.push(wrapper); return { wrapper, calls };
}
async function open(wrapper) { await button(wrapper, 'Open quarantined').trigger('click'); await flushPromises(); }
async function chooseFile(wrapper, name = 'synthetic.xls') { const input = wrapper.find('input[type=file]'); Object.defineProperty(input.element, 'files', { configurable: true, value: [new File(['synthetic-only'], name)] }); await input.trigger('change'); }
async function upload(wrapper) { await open(wrapper); await chooseFile(wrapper); await wrapper.find('[aria-label="Synthetic evidence only"]').setValue(true); await button(wrapper, 'Upload synthetic').trigger('click'); await flushPromises(); }
async function draft(wrapper, lastColumn = 2) {
  await wrapper.find('[aria-label="Evidence domain"]').setValue('earnings'); await wrapper.find('[aria-label="Evidence record grain"]').setValue('monthly'); await wrapper.find('[aria-label="Evidence selected sheet"]').setValue('1');
  for (const [label, value] of [['first row', 1], ['last row', 20], ['first column', 1], ['last column', lastColumn]]) await wrapper.find(`[aria-label="Evidence ${label}"]`).setValue(value);
  await wrapper.find('[aria-label="Evidence selection purpose"]').setValue('Review one synthetic monthly earnings table');
  await wrapper.find('[aria-label="Evidence map column 1"]').setValue('employee_id');
  await button(wrapper, 'Retain all undecided').trigger('click');
  await wrapper.find('[aria-label="Acknowledge quarantined mapping draft"]').setValue(true);
}
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

test('opt-in service stays explicitly disabled without fallback, file input or canonical calls', async () => {
  const { wrapper, calls } = setup(() => response({ code: 'EVIDENCE_BRIDGE_NOT_CONFIGURED', accepted: false }, 503));
  expect(calls).toHaveLength(0); expect(wrapper.text()).toContain('disabled by default'); await open(wrapper);
  expect(wrapper.find('[role=alert]').text()).toContain('disabled or unavailable'); expect(wrapper.text()).toContain('no fallback parser'); expect(wrapper.find('input[type=file]').exists()).toBe(false); expect(calls).toHaveLength(1);
});

test('unsupported XLSX and unacknowledged synthetic file never upload and service retries are deliberate', async () => {
  let offline = true; const { wrapper, calls } = setup((url, options, fallback) => { if (offline) throw Error('Network offline'); return fallback(url, options); });
  await open(wrapper); expect(wrapper.text()).toContain('Network offline'); offline = false; await button(wrapper, 'Retry evidence service').trigger('click'); await flushPromises();
  await chooseFile(wrapper, 'unsupported.xlsx'); expect(wrapper.find('[role=alert]').text()).toContain('ordinary source intake'); expect(button(wrapper, 'Upload synthetic').attributes('disabled')).toBeDefined();
  await chooseFile(wrapper); expect(button(wrapper, 'Upload synthetic').attributes('disabled')).toBeDefined(); expect(calls.filter(call => call.options.method === 'POST')).toHaveLength(0);
});

test('whole-source counts exceed old cap, all sheets and unresolved gates remain visible across bounded explicit-cell paging', async () => {
  const { wrapper, calls } = setup(); await upload(wrapper);
  expect(wrapper.find('[aria-label="Whole-source accounting"]').text()).toContain('100,107 explicit cells · 2 sheets'); expect(wrapper.findAll('.evidence-sheets>li')).toHaveLength(2);
  expect(wrapper.text()).toContain('Formula caches are untrusted; freshness is unknown'); expect(wrapper.find('[aria-label="Unresolved evidence gates"]').text()).toContain('explicit cache use approval');
  expect(wrapper.find('[aria-label="Evidence domain"]').element.value).toBe(''); expect(wrapper.find('[aria-label="Evidence selected sheet"]').element.value).toBe('');
  await wrapper.find('[aria-label="Evidence preview sheet"]').setValue('1'); await flushPromises();
  expect(wrapper.findAll('.evidence-cell')).toHaveLength(2); expect(wrapper.text()).toContain('9007199254740993.00'); expect(wrapper.text()).toContain('Cache trust: untrusted'); expect(wrapper.text()).toContain('row 1, column 1'); expect(wrapper.text()).toContain('Typed value, style, formula and source provenance');
  await button(wrapper, 'Next cells').trigger('click'); await flushPromises();
  expect(calls.at(-1).url).toContain('offset=2&limit=25'); expect(wrapper.text()).toContain('Cell ordinals 3–4 of 100,100');
  await button(wrapper, 'Previous cells').trigger('click'); await flushPromises(); expect(calls.at(-1).url).toContain('offset=0&limit=25');
  await wrapper.find('[aria-label="Evidence preview sheet"]').setValue('2'); await flushPromises(); expect(calls.at(-1).url).toContain('sheet_index=2&offset=0&limit=25');
  expect(wrapper.find('[aria-label="Evidence selected sheet"]').element.value).toBe(''); expect(calls.every(call => call.url.startsWith('/api/source-evidence') || call.url === '/api/fields')).toBe(true);
});

test('explicit domain, grain, range, all-column choices and acknowledgement produce exact hash-pinned quarantine receipt', async () => {
  const { wrapper, calls } = setup(); await upload(wrapper);
  expect(button(wrapper, 'Save mapping draft').attributes('disabled')).toBeDefined(); await draft(wrapper, 42);
  expect(wrapper.findAll('select[aria-label^="Evidence map column"]')).toHaveLength(20); expect(wrapper.text()).toContain('Selected-scope explicit-cell count: not yet counted by the server');
  await button(wrapper, 'Next mapping columns').trigger('click'); await button(wrapper, 'Next mapping columns').trigger('click'); expect(wrapper.find('[aria-label="Evidence map column 42"]').element.value).toBe('');
  await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises();
  const request = JSON.parse(calls.find(call => call.url.includes('/selections?') && call.options.method === 'POST').options.body);
  expect(request).toMatchObject({ expected_source_sha256: sourceHash, expected_manifest_sha256: manifestHash, domain: 'earnings', record_grain: 'monthly', range: { sheet_index: 1, first_row: 1, last_row: 20, first_column: 1, last_column: 42 }, acknowledge_review_only: true }); expect(Object.keys(request.mapping_draft)).toHaveLength(42); expect(request.mapping_draft['1']).toBe('employee_id'); expect(request.mapping_draft['42']).toBe('');
  expect(wrapper.find('[aria-label="Saved quarantine selection receipt"]').text()).toContain('Selected explicit cells: 40'); expect(wrapper.text()).toContain('Entire source: 100,107 explicit cells'); expect(wrapper.text()).toContain('canonical admission: forbidden'); expect(wrapper.find('[aria-label="Unresolved evidence gates"]').exists()).toBe(true); expect(wrapper.emitted('updated')).toBeUndefined(); expect(wrapper.emitted('confirmed')).toBeUndefined();
});

test('invalid bounds, duplicate targets and draft edits clear the acknowledgement and block saving', async () => {
  const { wrapper, calls } = setup(); await upload(wrapper); await draft(wrapper);
  await wrapper.find('[aria-label="Evidence map column 2"]').setValue('employee_id'); expect(wrapper.text()).toContain('Duplicate mapping targets'); expect(wrapper.find('[aria-label="Acknowledge quarantined mapping draft"]').element.checked).toBe(false);
  await wrapper.find('[aria-label="Evidence map column 2"]').setValue('gross_wages'); await wrapper.find('[aria-label="Acknowledge quarantined mapping draft"]').setValue(true); expect(button(wrapper, 'Save mapping draft').attributes('disabled')).toBeUndefined();
  await wrapper.find('[aria-label="Evidence last row"]').setValue('1002'); expect(wrapper.text()).toContain('valid physical range'); expect(button(wrapper, 'Save mapping draft').attributes('disabled')).toBeDefined();
  await wrapper.find('[aria-label="Evidence last row"]').setValue('20'); expect(wrapper.find('[aria-label="Evidence map column 1"]').element.value).toBe('__undecided__'); expect(calls.filter(call => call.options.method === 'POST' && call.url.includes('/selections?'))).toHaveLength(0);
});

test('422 preserves draft, 409 locks it without retry, deliberate refresh resets review and loads saved descriptors', async () => {
  let status = 422; const { wrapper, calls } = setup((url, options, fallback) => url.includes('/selections?') && options.method === 'POST' ? response({ code: status === 422 ? 'CUMULATIVE_SOURCE_SELECTION_CELL_LIMIT' : 'EVIDENCE_SOURCE_CHANGED' }, status) : fallback(url, options));
  await upload(wrapper); await draft(wrapper); await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises();
  expect(wrapper.find('[aria-label="Evidence map column 1"]').element.value).toBe('employee_id'); expect(wrapper.find('[aria-label="Evidence selection purpose"]').element.value).toContain('synthetic'); expect(wrapper.text()).toContain('CUMULATIVE_SOURCE_SELECTION_CELL_LIMIT');
  status = 409; await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises(); expect(wrapper.text()).toContain('evidence review is locked'); expect(button(wrapper, 'Save mapping draft').attributes('disabled')).toBeDefined();
  expect(calls.filter(call => call.options.method === 'POST' && call.url.includes('/selections?'))).toHaveLength(2);
  await button(wrapper, 'Refresh source and reset').trigger('click'); await flushPromises(); expect(wrapper.text()).not.toContain('evidence review is locked'); expect(wrapper.find('[aria-label="Evidence domain"]').element.value).toBe(''); expect(wrapper.find('[aria-label="Evidence selection purpose"]').element.value).toBe('');
});

test('duplicate saves are guarded and late old-context receipts cannot leak into another namespace', async () => {
  let release; const { wrapper, calls } = setup((url, options, fallback) => url.includes('/selections?') && options.method === 'POST' ? new Promise(resolve => { release = () => resolve(response(receipt(JSON.parse(options.body)), 201)); }) : fallback(url, options));
  await upload(wrapper); await draft(wrapper); await button(wrapper, 'Save mapping draft').trigger('click'); await button(wrapper, 'Save mapping draft').trigger('click'); expect(calls.filter(call => call.options.method === 'POST' && call.url.includes('/selections?'))).toHaveLength(1);
  await wrapper.setProps({ clientId: 'other-client' }); release(); await flushPromises(); expect(wrapper.find('[aria-label="Saved quarantine selection receipt"]').exists()).toBe(false); expect(wrapper.find('[aria-label="Whole-source accounting"]').exists()).toBe(false); expect(wrapper.text()).toContain('Context changed');
});

test('late upload and source-page responses are ignored after period change', async () => {
  let release; const { wrapper } = setup((url, options, fallback) => options.method === 'POST' ? new Promise(resolve => { release = () => resolve(response(source(), 201)); }) : fallback(url, options));
  await open(wrapper); await chooseFile(wrapper); await wrapper.find('[aria-label="Synthetic evidence only"]').setValue(true); await button(wrapper, 'Upload synthetic').trigger('click'); await wrapper.setProps({ period: '2026-10' }); release(); await flushPromises(); expect(wrapper.find('[aria-label="Whole-source accounting"]').exists()).toBe(false);
});

test('untrusted or hash-mismatched responses are never used as admitted evidence or selectable cells', async () => {
  let corruptUpload = true; const { wrapper } = setup((url, options, fallback) => options.method === 'POST' ? response({ ...source(), accepted: corruptUpload }) : url.includes('/cells?') ? response({ ...page(), manifest_sha256: '9'.repeat(64) }) : fallback(url, options));
  await upload(wrapper); expect(wrapper.find('[role=alert]').text()).toContain('Unsupported evidence receipt'); expect(wrapper.find('[aria-label="Whole-source accounting"]').exists()).toBe(false);
  corruptUpload = false; await button(wrapper, 'Upload synthetic').trigger('click'); await flushPromises(); await wrapper.find('[aria-label="Evidence preview sheet"]').setValue('1'); await flushPromises(); expect(wrapper.find('[role=alert]').text()).toContain('page could not be verified'); expect(wrapper.findAll('.evidence-cell')).toHaveLength(0);
});

test('an unverifiable success receipt locks review and exposes uncertainty instead of claiming saved', async () => {
  const { wrapper } = setup((url, options, fallback) => url.includes('/selections?') && options.method === 'POST' ? response({ ...receipt(JSON.parse(options.body)), accepted: true }, 201) : fallback(url, options));
  await upload(wrapper); await draft(wrapper); await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises(); expect(wrapper.text()).toContain('Save outcome is unconfirmed'); expect(wrapper.find('[aria-label="Saved quarantine selection receipt"]').exists()).toBe(false); expect(button(wrapper, 'Save mapping draft').attributes('disabled')).toBeDefined();
});

test('source strings and formula evidence render as inert text, never executable markup or external links', async () => {
  const malicious = '<img src=x onerror=alert(1)><script>bad()</script><a href="https://outside.invalid">open</a>';
  const value = page(); value.cells[0].value.raw_value = malicious; value.cells[0].formula.text = malicious; value.cells[0].style.format_code = malicious;
  const { wrapper } = setup((url, options, fallback) => url.includes('/cells?') ? response(value) : fallback(url, options));
  await upload(wrapper); await wrapper.find('[aria-label="Evidence preview sheet"]').setValue('1'); await flushPromises();
  expect(wrapper.find('.evidence-cell').text()).toContain(malicious); expect(wrapper.find('.evidence-cell img').exists()).toBe(false); expect(wrapper.find('.evidence-cell script').exists()).toBe(false); expect(wrapper.find('.evidence-cell a').exists()).toBe(false);
});

test('inconsistent whole-source accounting and malformed persisted descriptors block source review', async () => {
  let malformedCounts = true; const { wrapper } = setup((url, options, fallback) => options.method === 'POST' ? response(malformedCounts ? { ...source(), coverage: { ...source().coverage, totals: { explicit_cells: 50 } } } : source()) : url.includes('/selections?') ? response({ ...quarantine, selections: [{ accepted: false, status: 'quarantined_mapping_draft' }] }) : fallback(url, options));
  await upload(wrapper); expect(wrapper.text()).toContain('Whole-source and sheet counts disagree'); expect(wrapper.find('[aria-label="Whole-source accounting"]').exists()).toBe(false);
  malformedCounts = false; await button(wrapper, 'Upload synthetic').trigger('click'); await flushPromises(); expect(wrapper.text()).toContain('Saved quarantine selections could not be verified'); expect(wrapper.find('[aria-label="Whole-source accounting"]').exists()).toBe(false);
});

test('pending page data is discarded when the current period changes', async () => {
  let release; const { wrapper } = setup((url, options, fallback) => url.includes('/cells?') ? new Promise(resolve => { release = () => resolve(response(page())); }) : fallback(url, options));
  await upload(wrapper); await wrapper.find('[aria-label="Evidence preview sheet"]').setValue('1'); await wrapper.setProps({ period: '2026-10' }); release(); await flushPromises();
  expect(wrapper.findAll('.evidence-cell')).toHaveLength(0); expect(wrapper.find('[aria-label="Whole-source accounting"]').exists()).toBe(false);
});

test('immutable at-save count stays separate from larger current union, and an older response cannot silently reuse that current count', async () => {
  let includeCurrent = true;
  const { wrapper } = setup((url, options, fallback) => url.includes('/selections?') && options.method === 'POST' ? response({ ...receipt(JSON.parse(options.body)), ...(includeCurrent ? { current_cumulative_source_selected_cells: 80, receipt_sha256: '8'.repeat(64) } : {}) }, 200) : fallback(url, options));
  await upload(wrapper); await draft(wrapper); await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises();
  const saved = wrapper.find('[aria-label="Saved quarantine selection receipt"]');
  expect(saved.text()).toContain('Cumulative selected cells at save: 40'); expect(saved.find('[aria-label="Current source selection union"]').text()).toContain('Current union across all review selections: 80 explicit cells'); expect(saved.text()).toContain('not continuously refreshed'); expect(saved.text()).toContain(`Receipt SHA-256: ${'8'.repeat(64)}`);
  expect(wrapper.find('.evidence-saved').text()).toContain('40 cumulative at save'); expect(wrapper.find('.evidence-saved').text()).not.toContain('80');
  includeCurrent = false; await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises();
  expect(wrapper.find('[aria-label="Current source selection union"]').text()).toContain('unavailable in this response'); expect(wrapper.find('[aria-label="Current source selection union"]').text()).toContain('40-cell count at save'); expect(wrapper.find('[aria-label="Saved quarantine selection receipt"]').text()).not.toContain('80 explicit cells');
});

test.each([39, 40.5, 100001, '80', null])('invalid current cumulative source count %s locks review instead of presenting a stale or unsupported union', async current => {
  const { wrapper } = setup((url, options, fallback) => url.includes('/selections?') && options.method === 'POST' ? response({ ...receipt(JSON.parse(options.body)), current_cumulative_source_selected_cells: current }, 200) : fallback(url, options));
  await upload(wrapper); await draft(wrapper); await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises();
  expect(wrapper.text()).toContain('Save outcome is unconfirmed'); expect(wrapper.find('[aria-label="Saved quarantine selection receipt"]').exists()).toBe(false); expect(button(wrapper, 'Save mapping draft').attributes('disabled')).toBeDefined();
});

test('a subsequent rejected save clears the previously reported current union while retaining immutable history', async () => {
  let reject = false; const { wrapper } = setup((url, options, fallback) => url.includes('/selections?') && options.method === 'POST' ? reject ? response({ code: 'CUMULATIVE_SOURCE_SELECTION_CELL_LIMIT' }, 422) : response({ ...receipt(JSON.parse(options.body)), current_cumulative_source_selected_cells: 80 }, 200) : fallback(url, options));
  await upload(wrapper); await draft(wrapper); await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises(); expect(wrapper.find('[aria-label="Current source selection union"]').text()).toContain('80 explicit cells');
  reject = true; await button(wrapper, 'Save mapping draft').trigger('click'); await flushPromises(); expect(wrapper.find('[aria-label="Current source selection union"]').exists()).toBe(false); expect(wrapper.find('.evidence-saved').text()).toContain('40 cumulative at save');
});
