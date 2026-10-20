// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream O1: employee documents screen (applicable formats, generation,
// signing refused without a provider, signed versions and verification) and
// the "Employee documents" quick bundle. Synthetic data.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, apiCalls} from '../src/v2/testing/harness.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const json = (status, body) => ({status, body, headers: {}});
const sent = (mock, method, path, i = 0) => JSON.parse(apiCalls(mock, method, path)[i].body);

const OPTIONS = {
  dataset_id: 'ds-demo', location: {id: 'loc-chn', name: 'Chennai contractor site', state: 'Tamil Nadu'}, period: '2025-10',
  kinds: [{ID: 'wage_slip', Label: 'Wage slips'}, {ID: 'employment_card', Label: 'Employment cards'}, {ID: 'service_certificate', Label: 'Service certificates'}, {ID: 'leave_card', Label: 'Leave cards and leave books'}],
  formats: [
    {format_id: 'otpl-tamil-nadu-clra-form-xix-wage-slip', kind: 'wage_slip', kind_label: 'Wage slips', form_code: 'Form XIX', title: 'Wage slip', act_code: 'clra', form_state: 'Tamil Nadu', employees: 7, reason: 'Contract labour site with 20 or more workmen', location_id: 'loc-chn', period: '2025-10', state: 'applicable'},
    {format_id: 'clra-tamil-nadu-form-xiv-emp-cards', kind: 'employment_card', kind_label: 'Employment cards', form_code: 'Form XIV', title: 'Employment card', act_code: 'clra', form_state: 'Tamil Nadu', employees: 7, reason: 'Contract labour site', location_id: 'loc-chn', period: '2025-10', state: 'applicable'},
  ],
  not_applicable: [{format_id: 'otpl-x', form_code: 'Form XIV', title: 'Employment card', form_state: 'Tamil Nadu', state: 'alternative', reason: 'Same form from another catalogue source; clra-tamil-nadu-form-xiv-emp-cards is used.'}],
  signing: {provider: 'none', available: false, reason: 'No signing provider is configured.', signatory_name: '', signatory_designation: ''},
  pii_note: 'Aadhaar, bank account and PAN are printed as the last four characters only.',
};
const RUN = {id: 'edr_1', location_name: 'Chennai contractor site', period: '2025-10', status: 'done', created_at: '2026-10-20T10:00:00Z', created_by: 'Test User <t@example.com>',
  items: [{format_id: 'otpl-tamil-nadu-clra-form-xix-wage-slip', form_code: 'Form XIX', title: 'Wage slip', status: 'done', employees: 7, missing_facts: 0, combined_path: 'Form XIX - Wage slip/combined.pdf', files: []}],
  versions: [{n: 1, kind: 'generated', created_at: '2026-10-20T10:00:05Z', by: 'Test User', files: {}}]};

function routes(over = {}) {
  return {
    'GET /datasets': () => json(200, {datasets: [{id: 'ds-demo', name: 'Demo (synthetic)', periods: ['2025-10', '2026-09']}]}),
    'GET /locations': () => json(200, {locations: [{id: 'loc-chn', name: 'Chennai contractor site'}]}),
    'GET /employee-docs/runs': () => json(200, {runs: [RUN]}),
    'GET /print/profiles': () => json(200, {selected: 'bound_register', setting: 'print.register_profile', profiles: [{id: 'standard', label: 'Standard (loose sheets)', blurb: 'Nothing added.'}, {id: 'bound_register', label: 'Bound register', blurb: 'Opening certificate, page serials on every page, 18 mm binding margin.'}]}),
    'GET /employee-docs/options': () => json(200, OPTIONS),
    'POST /employee-docs/runs': () => json(202, {...RUN, id: 'edr_2', status: 'running', versions: []}),
    'GET /employee-docs/runs/edr_1/verify': () => json(200, {version: 1, documents: 8, signed: 0, valid: 0, results: []}),
    ...over,
  };
}

async function open(over) {
  const r = await mountAt('/records/workspace/employee-documents', {routes: routes(over)});
  for (let i = 0; i < 5 && !r.w.find('[data-test=ed-formats]').exists(); i++) { await new Promise(res => setTimeout(res, 20)); await settle(); }
  return r;
}

test('lists the documents that apply with the reason, generates the chosen ones and explains why Sign is off', async () => {
  const {w, mock} = await open();
  expect(w.text()).toContain('Employee documents');
  const table = w.find('[data-test=ed-formats]');
  expect(table.text()).toContain('Form XIX — Wage slip');
  expect(table.text()).toContain('Contract labour site with 20 or more workmen');
  expect(w.text()).toContain('1 other employee document format(s) not used');
  expect(w.find('[data-test=ed-profile]').text()).toContain('Bound register');
  // Leave out the employment card, then generate.
  await w.find('[data-test="ed-f-clra-tamil-nadu-form-xiv-emp-cards"] input').setValue(false);
  await settle();
  const go = w.find('[data-test=ed-generate]');
  expect(go.text()).toBe('Generate 7 documents');
  await go.trigger('click'); await settle();
  expect(sent(mock, 'POST', '/employee-docs/runs')).toEqual({dataset_id: 'ds-demo', location_id: 'loc-chn', period: '2026-09', format_ids: ['otpl-tamil-nadu-clra-form-xix-wage-slip']});
  // No provider: the button is disabled and the reason is shown.
  expect(w.find('[data-test=ed-sign-btn]').attributes('disabled')).toBeDefined();
  expect(w.find('[data-test=ed-sign-off]').text()).toContain('No signing provider is configured.');
  expect(w.find('[data-test=ed-signing]').text()).toContain('Signing is off');
  await w.find('[data-test=ed-verify-1]').trigger('click'); await settle();
  expect(w.find('[data-test=ed-verified-1]').text()).toContain('0 of 8 PDF(s)');
  expect(w.find('[data-test=ed-verified-1]').text()).toContain('not signed');
});

test('with a test certificate, signing creates a new version that verifies', async () => {
  const signed = {...RUN, versions: [...RUN.versions, {n: 2, kind: 'signed', created_at: '2026-10-20T10:01:00Z', by: 'Test User', files: {},
    signature: {name: 'Asha Rao', designation: 'HR Manager', provider: 'pem', test_only: true, documents: 8}}]};
  let current = RUN;
  const {w, mock} = await open({
    'GET /employee-docs/options': () => json(200, {...OPTIONS, signing: {provider: 'pem', available: true, test_only: true, subject: 'CN=UAT Signatory (SYNTHETIC)', signatory_name: 'Asha Rao', signatory_designation: 'HR Manager'}}),
    'GET /employee-docs/runs': () => json(200, {runs: [current]}),
    'POST /employee-docs/runs/edr_1/sign': () => { current = signed; return json(200, signed); },
    'GET /employee-docs/runs/edr_1/verify': () => json(200, {version: 2, documents: 8, signed: 8, valid: 8, results: []}),
  });
  expect(w.find('[data-test=ed-signing]').text()).toContain('test certificate: not a recognised DSC');
  await w.find('[data-test=ed-sign-btn]').trigger('click'); await settle();
  expect(apiCalls(mock, 'POST', '/employee-docs/runs/edr_1/sign').length).toBe(1);
  expect(w.find('[data-test=ed-msg]').text()).toContain('the unsigned version is kept');
  const v2 = w.find('[data-test=ed-ver-2]');
  expect(v2.text()).toContain('signed');
  expect(v2.text()).toContain('Asha Rao, HR Manager (pem, test certificate) · 8 PDF(s)');
  await w.find('[data-test=ed-verify-2]').trigger('click'); await settle();
  expect(w.find('[data-test=ed-verified-2]').text()).toContain('8 of 8 PDF(s) carry a valid signature');
});

test('a tampered upload is reported as changed after signing', async () => {
  const {w, mock} = await open({
    'POST /signing/verify': () => json(200, {signed: true, all_valid: false, summary: 'At least one signature is invalid or the document changed after signing.',
      trust_note: 'Integrity and signature are checked here.', signatures: [{valid: false, signer: 'CN=UAT Signatory (SYNTHETIC)', self_signed: true, problem: 'the document was changed after it was signed (digest mismatch)'}]}),
  });
  const input = w.find('[data-test=ed-upload]');
  const file = new File(['%PDF-1.7 tampered'], 'slip.pdf', {type: 'application/pdf'});
  Object.defineProperty(input.element, 'files', {value: [file]});
  await input.trigger('change'); await settle();
  const call = apiCalls(mock, 'POST', '/signing/verify')[0];
  expect(call).toBeDefined();
  expect(w.find('[data-test=ed-upload-result]').text()).toContain('changed after it was signed (digest mismatch)');
});

test('the Employee documents quick bundle starts a run for the chosen location', async () => {
  const qb = {
    presets: [{id: 'employee_docs', title: 'Employee documents', blurb: 'One PDF per employee.', kind: 'employee_docs', pick: 'location', location_id: 'loc-chn',
      summary: {available: true, dataset_id: 'ds-demo', period: '2026-09', documents: 11, formats: 2, by_kind: {'Wage slips': 7, 'Leave cards and leave books': 4}}}],
    hidden: [], locations: [{id: 'loc-chn', name: 'Chennai contractor site'}], contractors: [], context: {last_closed_month: '2026-09', period_end: '2026-09'},
  };
  const {w, mock} = await mountAt('/records/workspace', {routes: {
    'GET /quick-bundles': () => json(200, qb), 'GET /bundle-presets': () => json(200, {presets: []}),
    'POST /employee-docs/runs': () => json(202, {id: 'edr_9', location_name: 'Chennai contractor site', status: 'running'}),
  }});
  const card = w.find('[data-test="qb-employee_docs"]');
  expect(card.text()).toContain('11 document(s) for Sep 2026: Wage slips 7, Leave cards and leave books 4');
  await card.find('button.r-primary').trigger('click'); await settle();
  expect(sent(mock, 'POST', '/employee-docs/runs')).toEqual({dataset_id: 'ds-demo', location_id: 'loc-chn', period: '2026-09'});
  expect(card.text()).toContain('Preparing 11 employee document(s) for Chennai contractor site.');
});

test('register bundle Sign step signs in the prescribed capacities and lists forms for another signatory', async () => {
  const {mount} = await import('@vue/test-utils');
  const {createMockApi} = await import('../src/v2/testing/mockApi.js');
  const {settle: s2} = await import('../src/v2/testing/harness.js');
  const BundleSign = (await import('../src/v2/components/BundleSign.vue')).default;
  let versions = [];
  const mock = createMockApi({routes: {
    'GET /bundles/b-1/signed': () => json(200, {versions, signing: {available: true, provider: 'pem', test_only: true}, plan: [
      {n: 1, form_code: 'Form XIII', signatory: {party: 'employer', capacity: 'Employer'}, signable: true},
      {n: 2, form_code: 'Form XXIII', signatory: {party: 'manager', capacity: 'Manager'}, signable: true},
      {n: 3, form_code: 'Form XVI', signatory: {party: 'contractor', capacity: 'Contractor'}, signable: false, reason: "The form prescribes the contractor's signature; the contractor signs it in its own workspace."},
    ]}),
    'POST /bundles/b-1/sign': () => { versions = [{n: 1, signed: 2, unsigned: 1, name: 'Asha Rao', designation: 'HR Manager', provider: 'pem', test_only: true}]; return json(200, {n: 1, signed: 2, unsigned: 1}); },
    'GET /bundles/b-1/signed/1/verify': () => json(200, {version: 1, signed: 2, valid: 2}),
    'GET /bundles/b-1/signatures': () => json(200, {enforcement: 'enforce', blocked: false, unsigned: 0, registers: []}),
  }});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  const w = mount(BundleSign, {props: {bundleId: 'b-1'}});
  await s2();
  expect(w.text()).toContain('Employer (1), Manager (1)');
  expect(w.find('[data-test=bs-others]').text()).toContain("Form XVI — The form prescribes the contractor's signature");
  await w.find('[data-test=bs-sign]').trigger('click'); await s2();
  expect(apiCalls(mock, 'POST', '/bundles/b-1/sign').length).toBe(1);
  expect(w.find('[data-test=bs-msg]').text()).toBe('Signed 2 register(s) as version 1. 1 left for another signatory.');
  await w.find('[data-test=bs-verify-1]').trigger('click'); await s2();
  expect(w.find('[data-test=bs-ver-1]').text()).toContain('2 of 2 valid');
});

test('unsigned registers show as a blocker and a hand-signed scan can be uploaded', async () => {
  const {mount} = await import('@vue/test-utils');
  const {createMockApi} = await import('../src/v2/testing/mockApi.js');
  const {settle: s2} = await import('../src/v2/testing/harness.js');
  const BundleSign = (await import('../src/v2/components/BundleSign.vue')).default;
  let signedN = [];
  const mock = createMockApi({routes: {
    'GET /bundles/b-2/signed': () => json(200, {versions: [], signing: {available: false, reason: 'No signing provider is configured.'}, plan: [{n: 1, form_code: 'Form I', signatory: {capacity: 'Employer'}, signable: true}]}),
    'GET /bundles/b-2/signatures': () => json(200, {enforcement: 'enforce', blocked: !signedN.includes(1), unsigned: signedN.includes(1) ? 0 : 1,
      registers: [{n: 1, form_code: 'Form I', title: 'Employee register', location: 'Pune plant', capacity: 'Employer', signed: signedN.includes(1) ? 'hand' : ''}]}),
    'POST /bundles/b-2/items/1/hand-signed': () => { signedN = [1]; return json(201, {n: 1}); },
  }});
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  const w = mount(BundleSign, {props: {bundleId: 'b-2'}});
  await s2();
  expect(w.find('[data-test=bs-blocker]').text()).toContain('cannot be locked as final, delivered or shared');
  expect(w.find('[data-test=bs-off]').text()).toContain('No signing provider');
  await w.find('[data-test=bs-hand] input[type=text]').setValue('Asha Rao');
  const input = w.find('[data-test=bs-scan-1]');
  Object.defineProperty(input.element, 'files', {value: [new File(['%PDF-1.7 scan'], 'scan.pdf', {type: 'application/pdf'})]});
  await input.trigger('change'); await s2();
  expect(apiCalls(mock, 'POST', '/bundles/b-2/items/1/hand-signed').length).toBe(1);
  expect(w.find('[data-test=bs-msg]').text()).toContain('Register 1 recorded as signed by hand.');
  expect(w.find('[data-test=bs-blocker]').exists()).toBe(false);
});
