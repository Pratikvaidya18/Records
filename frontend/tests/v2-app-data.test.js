import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';
import {NOTICE_VERSION} from '../src/v2/privacyNotice.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

test('onboarding: load demo company calls POST /datasets/sample and shows the synthetic chip', async () => {
  const {w, mock} = await mountAt('/app/onboarding', {datasets: [], locations: []});
  expect(w.find('.r-top-org .r-demo-chip').exists()).toBe(false);
  expect(btn(w, 'Continue to locations')).toBeTruthy();
  await btn(w, 'Load demo company').trigger('click');
  await settle();
  const call = apiCalls(mock, 'POST', '/datasets/sample');
  expect(call).toHaveLength(1);
  expect(JSON.parse(call[0].body)).toEqual({template: 'demo'});
  expect(call[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(w.text()).toContain('You are set up');
  expect(w.text()).toContain('4 locations');
  expect(w.find('.r-top-org .r-demo-chip').text()).toBe('Synthetic demo data');
  w.unmount();
});

test('onboarding: location step blocks Continue until a location exists, with the reason shown', async () => {
  const {w} = await mountAt('/app/onboarding', {datasets: [], locations: []});
  await btn(w, 'Continue to locations').trigger('click');
  await settle();
  const cont = btn(w, 'Continue to data');
  expect(cont.attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('Add at least one location to continue.');
  expect(w.findAll('#ob-state option').length).toBeGreaterThanOrEqual(37); // placeholder + 28 states + 8 UTs
  w.unmount();
});

test('data: 422 upload shows the per-row error table and imports nothing', async () => {
  const {w, mock} = await mountAt('/app/data');
  const input = w.find('input[type=file]');
  const file = new File(['x'], 'payroll.xlsx', {type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'});
  Object.defineProperty(input.element, 'files', {value: [file]});
  await input.trigger('change');
  // nothing is sent until the privacy notice is accepted
  expect(btn(w, 'Upload and use this dataset').attributes('disabled')).toBeDefined();
  await w.find('form.r-up-form').trigger('submit');
  await settle();
  expect(apiCalls(mock, 'POST', '/datasets/upload')).toHaveLength(0);
  await w.find('#r-up-consent').setValue(true);
  await w.find('form.r-up-form').trigger('submit');
  await settle();
  const up = apiCalls(mock, 'POST', '/datasets/upload');
  expect(up).toHaveLength(1);
  expect(up[0].body).toBeInstanceOf(FormData);
  expect(up[0].body.get('file').name).toBe('payroll.xlsx');
  expect(up[0].body.get('consent')).toBe('true');
  expect(up[0].body.get('notice_version')).toBe(NOTICE_VERSION);
  expect(up[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(up[0].headers['Content-Type']).toBeUndefined();
  const table = w.find('.r-up-errors table');
  expect(table.text()).toContain('Employees');
  expect(table.text()).toContain('Date of joining is not a date');
  expect(table.findAll('tbody tr')).toHaveLength(2);
  expect(w.text()).toContain('Nothing was imported');
  expect(w.find('a[href="/api/v2/templates/input.xlsx"]').exists()).toBe(true);
  expect(link(w, 'Map your own file').attributes('href')).toBe('/records/workspace/runs/new/mapping');
  w.unmount();
});

test('data: dataset detail lists employees with search and location filter, and months by period', async () => {
  const {w} = await mountAt('/app/data?dataset=ds-demo');
  expect(w.text()).toContain('Karma Demo Manufacturing (synthetic)');
  expect(w.find('h1 .r-demo-chip').exists()).toBe(true);
  expect(w.findAll('tbody tr')).toHaveLength(4);
  expect(w.text()).toContain('ರವಿ ಕುಮಾರ್');
  expect(w.text()).toContain('not supplied');            // missing UAN is visible, not blank
  await w.find('input[aria-label="Search employees"]').setValue('vikram');
  expect(w.findAll('tbody tr')).toHaveLength(1);
  await w.find('input[aria-label="Search employees"]').setValue('');
  await w.find('select[aria-label="Filter by location"]').setValue('loc-chn');
  expect(w.findAll('tbody tr')).toHaveLength(1);
  expect(w.text()).toContain('மீனா ஐயர்');
  await btn(w, 'Months by period').trigger('click');
  await w.find('select[aria-label="Filter by location"]').setValue('');
  expect(w.find('select[aria-label="Wage period"]').element.value).toBe('2026-09');
  expect(w.findAll('tbody tr')).toHaveLength(4);
  expect(w.text()).toContain('18120.00');
  w.unmount();
});

test('workspace overview summarises org, plan and suggests the next validation in the run', async () => {
  const {w} = await mountAt('/records/workspace');
  expect(w.text()).toContain('Rao Textiles');
  expect(w.text()).toContain('Free plan');
  expect(w.find('h1').text()).toBe('Workspace overview');
  expect(w.find('[data-test=ov-ready]').text()).toContain('1');                 // demo dataset: latest period not generated
  expect(w.find('[data-test=ov-review]').text()).toContain('Unavailable');
  expect(w.text()).toContain('Run validation for 2026-09');
  const a = link(w, 'Validate');
  expect(w.findAll('a').some(x => x.attributes('href') === '/records/workspace/runs/new/validation?dataset=ds-demo&period=2026-09')).toBe(true);
  expect(a).toBeTruthy();
  expect(w.find('[data-test=ms-missing]').text()).toContain('No bundle yet');
  w.unmount();
});

test('library: filters are sent to GET /library and the detail marks unbound columns as needs data', async () => {
  const {w, mock} = await mountAt('/app/library');
  expect(w.find('[data-test=lib-count]').text()).toBe('3');
  await w.find('select[aria-label="Act"]').setValue('clra');
  await settle();
  expect(apiCalls(mock, 'GET', '/library').at(-1).url).toBe('/api/v2/library?act_code=clra');
  expect(w.find('[data-test=lib-count]').text()).toBe('1');
  expect(window.location.search).toContain('act_code=clra');
  await w.find('select[aria-label="Regime"]').setValue('labour_code');
  await settle();
  expect(apiCalls(mock, 'GET', '/library').at(-1).url).toBe('/api/v2/library?act_code=clra&regime=labour_code');
  expect(w.text()).toContain('No formats match');
  await btn(w, 'Clear filters').trigger('click');
  await settle();
  await link(w, 'Form XIII').trigger('click', {button: 0});
  await settle();
  expect(window.location.pathname).toBe('/records/workspace/library/clra-karnataka-form-xiii');
  expect(w.text()).toContain('1 need data');
  expect(w.findAll('.r-unbound')).toHaveLength(1);
  const obj = w.find('object.r-pdf');
  expect(obj.attributes('data')).toBe('/api/v2/library/clra-karnataka-form-xiii/preview.pdf');
  expect(w.find('a[target=_blank][href="/api/v2/library/clra-karnataka-form-xiii/preview.pdf"]').exists()).toBe(true);
  w.unmount();
});

test('locations: edit uses PUT and delete needs a confirmation step', async () => {
  const {w, mock} = await mountAt('/app/locations');
  await w.find('button[aria-label="Edit Pune plant"]').trigger('click');
  await w.find('#lf-zone').setValue('West-2');
  await w.find('#lf-weekly_off').setValue('6-day'); // required since 28d71b8; the mock row has none
  await w.find('form[aria-label="Edit location"]').trigger('submit');
  await settle();
  const put = apiCalls(mock, 'PUT', '/locations/loc-pune');
  expect(put).toHaveLength(1);
  expect(JSON.parse(put[0].body).zone).toBe('West-2');
  await w.find('button[aria-label="Delete Gurugram sales office"]').trigger('click');
  expect(apiCalls(mock, 'DELETE', '/locations/loc-ggn')).toHaveLength(0);
  await w.find('button[aria-label="Confirm delete Gurugram sales office"]').trigger('click');
  await settle();
  expect(apiCalls(mock, 'DELETE', '/locations/loc-ggn')).toHaveLength(1);
  expect(w.text()).not.toContain('Cyber City');
  w.unmount();
});
