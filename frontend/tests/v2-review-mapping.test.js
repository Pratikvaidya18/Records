// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream B: RUN05 map your own file (with CL-RUN-05 intake) and RUN06
// templates, versions and synonyms.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, apiCalls} from '../src/v2/testing/harness.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });
const ok = body => ({status: 200, body});

const targets = [
  {id: 'employee_code', label: 'employee code', data_type: 'key', required: true}, {id: 'name', label: 'name', data_type: 'employee', required: true},
  {id: 'location_name', label: 'location name', data_type: 'key', required: true}, {id: 'period', label: 'period', data_type: 'key', required: true},
  {id: 'gross', label: 'gross', data_type: 'earnings', required: true}, {id: 'total_deductions', label: 'total deductions', data_type: 'earnings', required: true},
  {id: 'net_paid', label: 'net paid', data_type: 'earnings', required: true}, {id: 'days_payable', label: 'days payable', data_type: 'earnings'}, {id: 'days_worked', label: 'days worked', data_type: 'earnings'},
];
const col = (header, target, source, status, confidence, extra = {}) => ({header, target, source, status, confidence, rationale: source + ' rationale', samples: ['x'], filled: 2, ...extra});
const view = {id: 'map_1', batch_id: 'bat_1', filename: 'client.csv', sheet: 'CSV', header_row: 1, row_count: 2, detected_data_type: 'combined', recognition: {matched: false}, targets, template_matches: [],
  columns: [col('Emp No', 'employee_code', 'dictionary', 'proposed', 0.85), col('Employee Name', 'name', 'dictionary', 'proposed', 0.85), col('Branch', 'location_name', 'suggestion', 'proposed', 0.75),
    col('Salary Month', 'period', 'suggestion', 'proposed', 0.75), col('Gross Salary', 'gross', 'dictionary', 'proposed', 0.85), col('Total Deductions', 'total_deductions', 'dictionary', 'proposed', 0.85),
    col('Net Pay', 'net_paid', 'synonym', 'proposed', 0.9), col('Paid Days', '', 'none', 'ambiguous', 0, {candidates: ['days_payable', 'days_worked']})]};

function attachFile(w) {
  const input = w.find('[data-test=map-file]');
  Object.defineProperty(input.element, 'files', {value: [new File(['a,b'], 'client.csv', {type: 'text/csv'})], configurable: true});
  Object.defineProperty(input.element, 'value', {value: '', writable: true, configurable: true});
}

test('RUN05: distinct sources, keyboard accept, bulk, override, undo, then convert through the parser', async () => {
  let converted = null;
  const {w, mock} = await mountAt('/records/workspace/runs/new/mapping', {routes: {
    'GET /mapping/templates': () => ok({templates: []}),
    'POST /mapping/uploads': () => ({status: 201, body: view}),
    'GET /mapping/batches/bat_1': () => ok({files: [{id: 'map_1', file_name: 'client.csv', file_path: 'client.csv › CSV', file_type: 'CSV', detected_data_type: 'combined', data_type: 'combined', site_tags: ['Bengaluru HQ office'], auto_process_eligible: 'Y', ocr_needed: 'N', notes: '', row_count: 2}],
      pack_status: {packs: [{data_type: 'employee', status: 'uploaded'}, {data_type: 'earnings', status: 'uploaded'}, {data_type: 'attleave', status: 'missing'}, {data_type: 'accident', status: 'missing'}], ready: false}}),
    'POST /mapping/uploads/map_1/convert': ({body}) => { converted = body; return body.dry_run ? ok({valid: true, summary: {employees: 2, month_records: 2, periods: ['2026-09']}}) : {status: 201, body: {dataset: {id: 'ds-new', name: 'client', employee_count: 2, month_record_count: 2}, summary: {}}}; },
  }});
  attachFile(w);
  await btn(w, 'Upload and classify').trigger('click');
  await settle();
  expect(w.find('[data-test=intake-table]').text()).toContain('client.csv');
  expect(w.find('[data-test=pack-status]').text()).toContain('missing');
  const rows = () => w.findAll('[data-header]');
  expect(rows()).toHaveLength(8);
  expect(rows()[0].text()).toContain('Owner dictionary');
  expect(rows()[6].text()).toContain('Org synonym');
  expect(rows()[7].text()).toContain('days_payable');
  // keyboard: Enter accepts the first proposal
  await rows()[0].trigger('focus');
  await w.find('[data-test=mapping-step]').trigger('keydown', {key: 'Enter'});
  expect(rows()[0].text()).toContain('Accepted suggestion');
  // bulk accept ≥ 80% leaves the 75% suggestions open
  await btn(w, 'Accept all proposals').trigger('click');
  expect(rows()[2].text()).toContain('Needs a decision');
  // undo the bulk step
  await btn(w, 'Undo').trigger('click');
  expect(rows()[1].text()).toContain('Needs a decision');
  await btn(w, 'Accept all proposals').trigger('click');
  await rows()[2].findAll('button').find(b => b.text() === 'Accept proposal').trigger('click');
  await rows()[3].findAll('button').find(b => b.text() === 'Accept proposal').trigger('click');
  // override the ambiguous column with a candidate
  await rows()[7].findAll('button').find(b => b.text() === 'days_worked').trigger('click');
  expect(rows()[7].text()).toContain('Your override');
  expect(w.find('[data-test=map-gate]').text()).toContain('Mandatory mapped: 7/7');
  await btn(w, 'Validate').trigger('click');
  await settle();
  expect(converted.dry_run).toBe(true);
  expect(converted.mappings['Paid Days']).toBe('days_worked');
  expect(w.text()).toContain('Valid: 2 employee(s)');
  await btn(w, 'Convert to a dataset').trigger('click');
  await settle();
  expect(converted.dry_run).toBe(false);
  expect(w.text()).toContain('created through the template parser');
  expect(apiCalls(mock, 'POST', '/mapping/uploads/map_1/convert')[1].headers['X-CSRF-Token']).toBe('csrf-token-1');
  w.unmount();
});

test('RUN05: parser errors point at the client file row and column', async () => {
  const {w} = await mountAt('/records/workspace/runs/new/mapping', {routes: {
    'GET /mapping/templates': () => ok({templates: []}),
    'POST /mapping/uploads': () => ({status: 201, body: view}),
    'GET /mapping/batches/bat_1': () => ok({files: [], pack_status: null}),
    'POST /mapping/uploads/map_1/convert': () => ({status: 422, body: {error: 'the mapped file has 1 problem(s)', code: 'invalid_upload', errors: [{sheet: 'CSV', row: 3, column: 'Gross Salary', message: 'money must be an exact decimal (field gross)'}]}}),
  }});
  attachFile(w);
  await btn(w, 'Upload and classify').trigger('click');
  await settle();
  await btn(w, 'Accept all proposals').trigger('click');
  await btn(w, 'Convert to a dataset').trigger('click');
  await settle();
  expect(w.find('[data-test=map-issues]').text()).toContain('CSV row 3 · Gross Salary');
  w.unmount();
});

test('RUN06: template versions compare, restore and approve gate; synonyms share for review; manager grid', async () => {
  vi.spyOn(window, 'confirm').mockReturnValue(true);
  let restored = null; let submitted = false;
  const tpl = {id: 'mpt_1', name: 'Client payroll', version: 2, versions_count: 2, mapped: 7, columns: 8, scope: 'organisation (private)', approved: false,
    gate: {mandatory_mapped: 6, mandatory_total: 7, conflicts: 0, missing: ['name'], can_approve: false}, mappings: {'emp no': 'employee_code'}, transforms: {},
    versions: [{version: 2, saved_at: '2026-10-18T09:00:00Z', saved_by_name: 'Priya', note: 'paid days'}, {version: 1, saved_at: '2026-10-17T09:00:00Z', saved_by_name: 'Priya'}]};
  const {w} = await mountAt('/records/workspace/input-templates', {routes: {
    'GET /mapping/templates': () => ok({templates: [tpl]}),
    'GET /mapping/templates/mpt_1': () => ok(tpl),
    'GET /mapping/templates/mpt_1/compare': ({query}) => ok({from: Number(query.from), to: Number(query.to), changes: [{column: 'paid days', change: 'changed', from: 'days_payable', to: 'days_worked'}]}),
    'POST /mapping/templates/mpt_1/restore': ({body}) => { restored = body; return ok({...tpl, version: 3}); },
    'GET /mapping/manager': () => ok({rows: [{company_code: 'Rao Textiles', data_type: 'earnings', source_file: 'client.csv', source_sheet: 'CSV', source_column: 'gross salary', canonical_field: 'gross', transform: '', is_mandatory: 'Y', mapping_version: 2, effective_from: '2026-09'}], templates: [], tabs: ['employee', 'earnings']}),
    'GET /mapping/synonyms': () => ok({synonyms: [{id: 'syn_1', label: 'pay days', target: 'days_payable', sharing: submitted ? 'submitted_for_review' : 'private', created_by_name: 'Priya'}], note: 'private'}),
    'POST /mapping/synonyms/syn_1/submit': () => { submitted = true; return ok({review_note: 'Submitted for governed review.'}); },
    'GET /mapping/reference': () => ok({synonyms: [{canonical_field: 'emp_code', synonym_header: 'Emp No', domain: 'EMPLOYEE', confidence: 'HIGH', records_target: 'employee_code'}], sources: [{file: 'x.xlsx', sha256: 'abc'}]}),
    'GET /mapping/fields': () => ok({fields: [{id: 'days_payable', label: 'days payable', data_type: 'earnings'}]}),
  }});
  await settle();
  expect(w.find('[data-test=template-list]').text()).toContain('Client payroll');
  await btn(w, 'Open').trigger('click');
  await settle();
  expect(w.find('[data-test=tpl-gate]').text()).toContain('6/7');
  expect(btn(w, 'Approve mapping v2').attributes('disabled')).toBeDefined();
  await btn(w, 'Compare').trigger('click');
  await settle();
  expect(w.find('[data-test=tpl-compare]').text()).toContain('days_payable');
  await btn(w, 'Restore').trigger('click');
  await settle();
  expect(restored).toEqual({version: 1, expected_version: 2});
  await w.findAll('[role=tab]').find(t => t.text() === 'Mapping manager').trigger('click');
  await settle();
  expect(w.find('[data-test=manager-table]').text()).toContain('gross salary');
  await w.findAll('[role=tab]').find(t => t.text() === 'Synonyms dictionary').trigger('click');
  await settle();
  await btn(w, 'Share globally').trigger('click');
  await settle();
  expect(submitted).toBe(true);
  expect(w.find('[data-test=synonym-table]').text()).toContain('Submitted for governed review');
  expect(w.text()).toContain('owner supplied, unverified');
  w.unmount();
});

test('PG-L01/03/04: sheet and header row on upload, header picker on the mapping step, columns that add into one field', async () => {
  let header = null; let converted = null;
  const sumTargets = [...targets, {id: 'earn_other_allowance', label: 'other allowance', data_type: 'earnings', summable: true}];
  const v = {...view, sheet: ' Salary Register ', header_row: 3, header_chosen: false, targets: sumTargets,
    header_candidates: [{row: 1, preview: ['Synthetic Industries'], current: false}, {row: 2, preview: ['For the month of September 2026'], current: false}, {row: 3, preview: ['Emp No', 'Employee Name'], current: true}],
    columns: [...view.columns.slice(0, 7), col('Washing Allowance', 'earn_other_allowance', 'dictionary', 'proposed', 0.85), col('Uniform Allowance', 'earn_other_allowance', 'dictionary', 'proposed', 0.85)]};
  const {w, mock} = await mountAt('/records/workspace/runs/new/mapping', {routes: {
    'GET /mapping/templates': () => ok({templates: []}),
    'POST /mapping/uploads': () => ({status: 201, body: v}),
    'POST /mapping/uploads/map_1/header': ({body}) => { header = body; return ok({...v, header_row: 2, header_chosen: true}); },
    'GET /mapping/batches/bat_1': () => ok({files: [{id: 'map_1', file_name: 'register.xlsx', file_path: 'register.xlsx › Salary Register', file_type: 'XLSX', detected_data_type: 'combined', data_type: 'combined', site_tags: [], auto_process_eligible: 'Y', ocr_needed: 'N', notes: '', row_count: 2}], pack_status: {packs: [], ready: false}}),
    'POST /mapping/uploads/map_1/convert': ({body}) => { converted = body; return ok({valid: true, summary: {employees: 2, month_records: 2, periods: ['2026-09'], sums: [{trace: 'earn_other_allowance = Washing Allowance + Uniform Allowance'}]}}); },
  }});
  attachFile(w);
  await w.find('[data-test=upload-sheet]').setValue(' Salary Register ');
  await w.find('[data-test=upload-header-row]').setValue('3');
  await btn(w, 'Upload and classify').trigger('click');
  await settle();
  const up = apiCalls(mock, 'POST', '/mapping/uploads')[0].body;
  expect(up.get('sheet')).toBe('Salary Register');
  expect(up.get('header_row')).toBe('3');
  const pick = w.find('[data-test=header-row] select');
  expect(pick.text()).toContain('Row 1: Synthetic Industries');
  await btn(w, 'Accept all proposals').trigger('click');
  const rows = () => w.findAll('[data-header]');
  const accept = async i => { const b = rows()[i].findAll('button').find(x => x.text() === 'Accept proposal'); if (b) await b.trigger('click'); };
  for (let i = 0; i < rows().length; i++) await accept(i);
  expect(w.findAll('[data-test=sum-badge]')).toHaveLength(2);
  expect(w.text()).not.toContain('Duplicate field');
  expect(w.find('[data-test=map-gate]').text()).toContain('Conflicts: 0');
  await btn(w, 'Validate').trigger('click');
  await settle();
  expect(converted.mappings['Washing Allowance']).toBe('earn_other_allowance');
  expect(converted.mappings['Uniform Allowance']).toBe('earn_other_allowance');
  await pick.setValue('2');
  await settle();
  expect(header).toEqual({header_row: 2});
  w.unmount();
});

test('PG-L11/L13/L06: sheet switcher re-stages another sheet, attendance code table, drift with renamed and empty columns', async () => {
  let put = null;
  const choices = [{sheet: 'Leave', score: 3, matched_columns: 3, payroll_columns: 0, rows: 5020, chosen: false}, {sheet: 'Payroll', score: 30, matched_columns: 12, payroll_columns: 9, rows: 90, chosen: true}];
  const v = {...view, sheet: 'Payroll', sheet_choices: choices,
    template: {id: 'mpt_1', name: 'C1', version: 1, drift: {changed: true, new_in_file: [], missing_in_file: [], renamed: [{from: 'basic pay', to: 'Basic Salary', field: 'earn_basic'}], new_empty_columns: 110}}};
  const {w, mock} = await mountAt('/records/workspace/runs/new/mapping', {routes: {
    'GET /mapping/templates': () => ok({templates: []}),
    'GET /mapping/attendance-codes': () => ok({codes: {P: 'P', CL: 'L', OD: 'P'}, defaults: {}, organisation: {}, records_codes: ['P', 'A', 'L', 'WO', 'H', 'HD']}),
    'PUT /mapping/attendance-codes': ({body}) => { put = body; return ok({codes: {P: 'P', CL: 'L', OD: 'P', SH: 'P'}, organisation: {SH: 'P'}, records_codes: ['P', 'A', 'L', 'WO', 'H', 'HD']}); },
    'POST /mapping/uploads': () => ({status: 201, body: v}),
    'GET /mapping/batches/bat_1': () => ok({files: [], pack_status: {packs: [], ready: false}}),
  }});
  attachFile(w);
  await btn(w, 'Upload and classify').trigger('click');
  await settle();
  const sw = w.find('[data-test=sheet-switch] select');
  expect(sw.text()).toContain('Payroll');
  expect(sw.text()).toContain('Leave');
  await sw.setValue('Leave');
  await settle();
  const ups = apiCalls(mock, 'POST', '/mapping/uploads');
  expect(ups).toHaveLength(2);
  expect(ups[1].body.get('sheet')).toBe('Leave');
  expect(w.find('[data-test=drift]').text()).toContain('renamed basic pay → Basic Salary');
  expect(w.find('[data-test=drift-empty]').text()).toContain('110 new column(s) have no values');
  expect(w.find('[data-test=att-codes]').text()).toContain('CL → L');
  await w.find('[data-test=att-code]').setValue('sh');
  await btn(w, 'Add code').trigger('click');
  await settle();
  expect(put).toEqual({codes: {SH: 'P'}});
  expect(w.find('[data-test=att-codes]').text()).toContain('SH → P (yours)');
  w.unmount();
});
