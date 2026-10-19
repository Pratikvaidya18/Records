import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn, link, apiCalls} from '../src/v2/testing/harness.js';

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

const json = (status, body) => ({status, body, headers: {}});

function noticeView(data = {fields: {sphere: 'State', hours_of_work: '09:30 to 18:30'}, lists: {wage_rates: [{category: 'Unskilled (illustrative)', basic: '16,400'}]}}) {
  return {
    location_id: 'loc-blr', location: {id: 'loc-blr', name: 'Bengaluru HQ office', state: 'Karnataka'}, data, stored: true, origin: 'demo_seed',
    schema: {
      groups: ['Establishment', 'Applicability', 'Hours and holidays'],
      fields: [
        {key: 'establishment_name', label: 'Name of the establishment', kind: 'text', group: 'Establishment', default: 'organisation name — location name'},
        {key: 'sphere', label: 'Appropriate Government', kind: 'enum', enum: ['Central', 'State'], group: 'Applicability', default: 'State'},
        {key: 'women_employed', label: 'Women employed?', kind: 'yes_no', enum: ['Yes', 'No'], group: 'Applicability'},
        {key: 'hours_of_work', label: 'Hours of work', kind: 'text', group: 'Hours and holidays'},
        {key: 'holidays_source', label: 'Holiday list source', kind: 'enum', enum: ['own_list', 'karma_calendar_2026'], group: 'Hours and holidays'},
        {key: 'notice_date', label: 'Date printed on notices', kind: 'date', group: 'Hours and holidays'},
      ],
      lists: [
        {key: 'wage_rates', label: 'Wage rates per category', columns: [{key: 'category', label: 'Category of employees', kind: 'text'}, {key: 'basic', label: 'Basic rate (₹)', kind: 'text'}]},
        {key: 'icc', label: 'Internal Committee (POSH) members', columns: [{key: 'name', label: 'Name', kind: 'text'}, {key: 'role', label: 'Role', kind: 'enum', enum: ['Presiding Officer', 'Member']}]},
      ],
    },
    effective: {fields: {establishment_name: {value: 'Rao Textiles — Bengaluru HQ office', source: 'organisation and location name'}, sphere: {value: 'State', source: 'notice_data'}}, lists: {}, list_sources: {}},
    applicability: {state: 'Karnataka', sphere: 'State', employees: 8, items: [
      {item_id: 'LC-CEN-COW-01', title: 'Notice under section 50(2) of the Code on Wages, 2019', reason: 'Code on Wages s.50(2) — every establishment', languages: [{lang: 'en', lang_name: 'English', text_status: 'Karma format of prescribed particulars'}, {lang: 'hi', lang_name: 'Hindi', text_status: 'Unofficial translation – verify'}]},
    ], gaps: ['Karnataka: S&E Form P / final OSH rules not in pack (official text not retrieved)']},
    holiday_calendar: {value: 'karma_calendar_2026', label: 'Karma calendar 2026 (state) — owner_supplied_unverified', holidays_for_state: 26},
    generator: {available: true, pdf: true},
  };
}

test('notice data editor: shows applicability with verbatim text status, defaults, and saves fields and list rows', async () => {
  let saved = null;
  const routes = {
    'GET /locations/:id/notice-data': () => json(200, noticeView()),
    'PUT /locations/:id/notice-data': ({body}) => { saved = body; return json(200, noticeView(body)); },
  };
  const {w, mock} = await mountAt('/records/workspace/locations/loc-blr/notice-data', {routes});
  expect(w.find('h1').text()).toContain('Notice data — Bengaluru HQ office');
  expect(w.text()).toContain('Code on Wages s.50(2) — every establishment');
  expect(w.text()).toContain('Hindi: Unofficial translation – verify');
  expect(w.text()).toContain('Gap: Karnataka: S&E Form P');
  expect(w.text()).toContain('Blank uses: Rao Textiles — Bengaluru HQ office (from organisation and location name)');
  expect(w.text()).toContain('26 holidays listed for Karnataka');
  const hours = w.findAll('label.r-field').find(l => l.text().startsWith('Hours of work')).find('input');
  expect(hours.element.value).toBe('09:30 to 18:30');
  await hours.setValue('10:00 to 19:00');
  await w.find('[aria-label="Wage rates per category row 1 Basic rate (₹)"]').setValue('16,500');
  await btn(w, 'Add row').trigger('click'); // first "Add row" is wage rates
  await w.find('[aria-label="Wage rates per category row 2 Category of employees"]').setValue('Skilled (illustrative)');
  await w.find('[aria-label="Add a row to Internal Committee (POSH) members"]').trigger('click');
  await w.find('[aria-label="Internal Committee (POSH) members row 1 Name"]').setValue('A. Member (synthetic)');
  await w.find('form[aria-label="Notice data"]').trigger('submit');
  await settle();
  expect(apiCalls(mock, 'PUT', '/locations/loc-blr/notice-data')[0].headers['X-CSRF-Token']).toBe('csrf-token-1');
  expect(saved.fields).toEqual({sphere: 'State', hours_of_work: '10:00 to 19:00'});
  expect(saved.lists.wage_rates).toEqual([{category: 'Unskilled (illustrative)', basic: '16,500'}, {category: 'Skilled (illustrative)'}]);
  expect(saved.lists.icc).toEqual([{name: 'A. Member (synthetic)'}]);
  expect(w.text()).toContain('Notice data saved.');
  w.unmount();
});

test('notice data is read-only without location.manage', async () => {
  const routes = {'GET /locations/:id/notice-data': () => json(200, noticeView())};
  const me = {role: 'auditor', workspace: 'audit', capabilities: ['location.read', 'output.read', 'workspace.read']};
  const {w} = await mountAt('/records/workspace/locations/loc-blr/notice-data', {routes, me});
  expect(w.text()).toContain('Read only: changing notice data needs an administrator');
  expect(btn(w, 'Save notice data').attributes('disabled')).toBeDefined();
  w.unmount();
});

test('locations list links each location to its notice data', async () => {
  const {w} = await mountAt('/records/workspace/locations');
  const a = w.find('a[aria-label="Notice data for Pune plant"]');
  expect(a.exists()).toBe(true);
  expect(a.attributes('href')).toBe('/records/workspace/locations/loc-pune/notice-data');
  w.unmount();
});

test('inspection pack builder: notices section generates a pack, shows progress, reasons and gaps, and downloads', async () => {
  vi.useFakeTimers({shouldAdvanceTime: true});
  let polls = 0;
  let created = null;
  const done = {
    id: 'ntp_1', status: 'done', done: 2, failed: 0, total: 2, zip_sha256: 'abc', charged: false,
    locations: [
      {location_id: 'loc-blr', location_name: 'Bengaluru HQ office', state: 'Karnataka', status: 'done', notices: 2, pdf: true,
        report: [
          {n: 1, item_id: 'LC-CEN-COW-01', title: 'Notice under section 50(2)', lang: 'en', text_status: 'Karma format of prescribed particulars', reason: 'Code on Wages s.50(2) — every establishment · English (every notice)', status: 'generated', blank_fields: ''},
          {n: 0, item_id: 'LC-CEN-COW-01', lang: 'hi', status: 'skipped', note: 'font Noto Sans Devanagari is not installed (fonts-noto-core)'},
        ], gaps: ['Karnataka: S&E Form P / final OSH rules not in pack']},
      {location_id: 'loc-pune', location_name: 'Pune plant', state: 'Maharashtra', status: 'done', notices: 1, pdf: true, report: [], gaps: []},
    ],
    files: [{n: 1, path: 'Bengaluru HQ office/01_LC-CEN-COW-01_x_EN_A4.pdf', kind: 'pdf', item_id: 'LC-CEN-COW-01', lang: 'en', display_order: 1, location_id: 'loc-blr', sha256: 'x', size: 10},
      {n: 2, path: 'Bengaluru HQ office/GENERATION_REPORT.csv', kind: 'report', location_id: 'loc-blr', sha256: 'y', size: 5}],
  };
  const routes = {
    'GET /notices/packs': () => json(200, {packs: []}),
    'POST /notices/packs': ({body}) => { created = body; return json(202, {id: 'ntp_1', status: 'queued', total: 2}); },
    'GET /notices/packs/:id': () => { polls++; return json(200, polls < 2 ? {...done, status: 'running', done: 1, locations: [], files: []} : done); },
    'GET /notices/packs/:id/download.zip': () => json(200, 'ZIP'),
    'GET /notices/packs/:id/files/:n': () => json(200, 'PDF'),
  };
  URL.createObjectURL = vi.fn(() => 'blob:x'); URL.revokeObjectURL = vi.fn();
  const {w, mock} = await mountAt('/records/workspace/inspection-packs/new', {routes});
  expect(w.find('#r-ntc-h').text()).toBe('Notices and abstracts');
  const gen = btn(w, 'Generate notices pack');
  expect(gen.attributes('disabled')).toBeDefined();
  await w.find('input[aria-label="Notices for Bengaluru HQ office"]').setValue(true);
  await w.find('input[aria-label="Notices for Pune plant"]').setValue(true);
  await w.find('input[name="ntc-lang"][value="true"]').setValue(true);
  await w.findAll('[aria-label="Notice languages"] label').find(l => l.text().includes('Kannada')).find('input').setValue(true);
  await w.find('form[aria-label="Notices pack settings"]').trigger('submit');
  await settle();
  expect(created).toEqual({location_ids: ['loc-blr', 'loc-pune'], languages: ['en', 'kn']});
  expect(w.find('[data-test=notices-status]').text()).toBe('Running');
  await vi.advanceTimersByTimeAsync(1600);
  await settle();
  expect(w.find('[data-test=notices-status]').text()).toBe('Done');
  expect(w.text()).toContain('2 of 2 location(s) generated');
  expect(w.text()).toContain('Code on Wages s.50(2) — every establishment · English (every notice)');
  expect(w.text()).toContain('Karma format of prescribed particulars');
  expect(w.text()).toContain('font Noto Sans Devanagari is not installed');
  expect(w.text()).toContain('Gap: Karnataka: S&E Form P');
  await btn(w, 'Download notices ZIP').trigger('click');
  await settle();
  expect(apiCalls(mock, 'GET', '/notices/packs/ntp_1/download.zip')).toHaveLength(1);
  await btn(w, '01 LC-CEN-COW-01 English PDF').trigger('click');
  await settle();
  expect(apiCalls(mock, 'GET', '/notices/packs/ntp_1/files/1')).toHaveLength(1);
  expect(link(w, 'Edit notice data on Locations').attributes('href')).toBe('/records/workspace/locations');
  w.unmount();
});
